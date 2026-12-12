package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jappuccini/japp/internal/config"
)

func (m *Model) beginSwitch(branch, id string) {
	m.refreshStatus()
	if m.statusErr != nil {
		m.setError(fmt.Errorf("check working tree: %w", m.statusErr))
		return
	}

	if branch == m.currentBranch {
		m.state.MarkOpened(id)
		if !m.saveState() {
			return
		}
		m.screen = screenExercises
		m.setNotice("Already on %s.", branch)
		if ref, ok := m.state.StashRef(branch); ok {
			m.openRestorePrompt(branch, ref)
		}
		return
	}

	if len(m.dirty) > 0 {
		m.pendingBranch = branch
		m.pendingID = id
		m.dialogCursor = 0
		m.notice = ""
		m.errMsg = ""
		m.screen = screenDirty
		return
	}
	m.doSwitch(branch, id)
}

func (m *Model) doSwitch(branch, id string) {
	if err := m.repo.Switch(branch); err != nil {
		m.setError(fmt.Errorf("switch to %s: %w", branch, err))
		m.refreshStatus()
		m.screen = screenActions
		return
	}
	m.state.MarkOpened(id)
	m.refreshStatus()
	m.dirty = nil
	m.screen = screenExercises
	if !m.saveState() {
		return
	}
	m.setNotice("Checked out %s.", branch)
	if ref, ok := m.state.StashRef(branch); ok {
		m.openRestorePrompt(branch, ref)
	}
}

func (m *Model) openRestorePrompt(branch, ref string) {
	m.stashBranch = branch
	m.stashRef = ref
	m.dialogCursor = 0
	m.screen = screenRestore
}

func (m *Model) currentWorkID() string {
	if id := workID(m.currentBranch); id != "" {
		return id
	}
	return m.pendingID
}

func (m *Model) commitDirty() {
	id := m.currentWorkID()
	if err := m.repo.CommitAll("WIP: " + id); err != nil {
		m.setError(fmt.Errorf("commit changes: %w", err))
		m.screen = screenDirty
		return
	}
	m.dirty = nil
	m.doSwitch(m.pendingBranch, m.pendingID)
}

func (m *Model) stashDirty() {
	branch := m.currentBranch
	if branch == "" {
		m.setError(fmt.Errorf("cannot stash: the current branch is unknown"))
		m.screen = screenDirty
		return
	}
	id := m.currentWorkID()
	ref, err := m.repo.StashPush("japp:" + id)
	if err != nil {
		m.setError(fmt.Errorf("stash changes: %w", err))
		m.screen = screenDirty
		return
	}
	m.state.SetStash(branch, ref)
	if !m.saveState() {
		m.screen = screenDirty
		return
	}
	m.dirty = nil
	m.doSwitch(m.pendingBranch, m.pendingID)
}

func (m *Model) discardDirty() {
	if err := m.repo.DiscardChanges(); err != nil {
		m.setError(fmt.Errorf("discard changes: %w", err))
		m.screen = screenDirty
		return
	}
	m.dirty = nil
	m.doSwitch(m.pendingBranch, m.pendingID)
}

func (m *Model) openDiff(mine bool) {
	if !m.hasSelectedExercise {
		return
	}
	ex := m.selectedExercise
	diff, err := m.repo.Diff(ex.ID, mine)
	if err != nil {
		m.setError(fmt.Errorf("show diff: %w", err))
		return
	}
	if strings.TrimSpace(diff) == "" {
		diff = "No differences between these branches.\n"
	}

	m.diffTitle = "Reference diff"
	m.diffSubtitle = "origin/" + ex.Branch() + " → origin/" + ex.SolutionBranch()
	if mine {
		m.diffTitle = "My work vs solution"
		m.diffSubtitle = ex.Branch() + " → origin/" + ex.SolutionBranch()
	}

	height := m.bodyHeight() - 3
	if height < 3 {
		height = 3
	}
	m.viewport = viewport.New(m.width, height)
	m.viewport.SetContent(diff)
	m.viewport.GotoTop()
	m.screen = screenDiff
}

func (m *Model) toggleDone() {
	if !m.hasSelectedExercise {
		return
	}
	id := m.selectedExercise.ID
	done := m.state.ToggleDone(id)
	if !m.saveState() {
		return
	}
	m.screen = screenExercises
	if done {
		m.setNotice("Marked %s as done.", id)
	} else {
		m.setNotice("Marked %s as not done.", id)
	}
}

func (m *Model) restoreStash() {
	if err := m.repo.StashApply(m.stashRef); err != nil {
		m.setError(fmt.Errorf("restore stashed changes: %w", err))
		m.screen = screenExercises
		return
	}
	m.state.ClearStash(m.stashBranch)
	if !m.saveState() {
		return
	}
	m.refreshStatus()
	m.screen = screenExercises
	m.setNotice("Restored stashed changes for %s.", m.stashBranch)
}

func (m *Model) keepStash() {
	branch := m.stashBranch
	m.screen = screenExercises
	m.setNotice("Stash for %s kept for later.", branch)
}

func (m *Model) runAction(a action) tea.Cmd {
	ex := m.selectedExercise
	switch a.kind {
	case actionCheckout:
		m.beginSwitch(ex.Branch(), ex.ID)
	case actionSolution:
		m.beginSwitch(ex.SolutionBranch(), ex.ID)
	case actionReferenceDiff:
		m.openDiff(false)
	case actionMineDiff:
		m.openDiff(true)
	case actionToggleDone:
		m.toggleDone()
	case actionBack:
		m.screen = screenExercises
	}
	return nil
}

func (m *Model) cloneCmd(path string) tea.Cmd {
	repo := m.repo
	url := m.cfg.RepoURL
	return func() tea.Msg {
		return cloneDoneMsg{path: path, err: repo.Clone(url, path)}
	}
}

func resolveClonePath(path string) (string, error) {
	if path == "" {
		path = config.DefaultClonePath()
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home directory: %w", err)
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, path[2:])
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", path, err)
	}
	return abs, nil
}
