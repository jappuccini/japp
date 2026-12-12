package tui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resize()
		m.clampCursors()
		return m, nil
	case loadedMsg:
		return m.handleLoaded(msg)
	case cloneDoneMsg:
		return m.handleCloneDone(msg)
	}

	keyMsg, isKey := msg.(tea.KeyMsg)
	if isKey && keyMsg.String() == "ctrl+c" {
		return m, tea.Quit
	}

	switch m.screen {
	case screenLoading:
		if isKey && (keyMsg.String() == "q" || keyMsg.String() == "esc") {
			return m, tea.Quit
		}
		return m, nil
	case screenClone:
		if isKey {
			return m.updateClone(keyMsg)
		}
		var cmd tea.Cmd
		m.cloneInput, cmd = m.cloneInput.Update(msg)
		return m, cmd
	}

	if m.filtering && isKey {
		return m.updateFilter(keyMsg)
	}
	if !isKey {
		if m.filtering {
			var cmd tea.Cmd
			m.filterInput, cmd = m.filterInput.Update(msg)
			m.filter = m.filterInput.Value()
			m.clampCursors()
			return m, cmd
		}
		return m, nil
	}
	if keyMsg.String() == "q" {
		return m, tea.Quit
	}

	switch m.screen {
	case screenTopics:
		return m.updateTopics(keyMsg)
	case screenExercises:
		return m.updateExercises(keyMsg)
	case screenActions:
		return m.updateActions(keyMsg)
	case screenDiff:
		return m.updateDiff(keyMsg)
	case screenDirty:
		return m.updateDirty(keyMsg)
	case screenDiscard:
		return m.updateDiscard(keyMsg)
	case screenRestore:
		return m.updateRestore(keyMsg)
	}
	return m, nil
}

func (m *Model) handleLoaded(msg loadedMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	m.refreshing = false

	if msg.branchErr != nil {
		m.statusErr = msg.branchErr
	} else {
		m.currentBranch = msg.branch
	}
	if msg.dirtyErr != nil {
		m.statusErr = msg.dirtyErr
	} else {
		m.dirty = msg.dirty
	}
	if msg.branchErr == nil && msg.dirtyErr == nil {
		m.statusErr = nil
	}

	if msg.topicsErr != nil {
		m.setError(fmt.Errorf("load exercises: %w", msg.topicsErr))
		if m.screen == screenLoading {
			m.screen = screenTopics
		}
		m.clampCursors()
		return m, nil
	}

	m.topics = msg.topics
	m.currentTopicFromTopics()
	if m.screen == screenLoading {
		m.screen = screenTopics
	}
	if (m.screen == screenExercises || m.screen == screenActions) && !m.hasCurrentTopic {
		m.screen = screenTopics
	}
	if msg.fetchErr != nil {
		m.setError(fmt.Errorf("fetch from origin: %w", msg.fetchErr))
	} else if msg.refresh {
		m.setNotice("Refreshed exercise list.")
	}
	m.clampCursors()
	return m, nil
}

func (m *Model) handleCloneDone(msg cloneDoneMsg) (tea.Model, tea.Cmd) {
	m.cloning = false
	if msg.err != nil {
		m.cloneErr = msg.err.Error()
		m.screen = screenClone
		return m, nil
	}
	m.cloneErr = ""
	m.cfg.ClonePath = msg.path
	if err := m.cfg.Save(); err != nil {
		m.setNotice("Cloned to %s, but saving config failed: %v", msg.path, err)
	} else {
		m.setNotice("Cloned to %s.", msg.path)
	}
	m.cloneInput.Blur()
	m.screen = screenLoading
	m.loading = true
	return m, m.loadCmd(false)
}

func (m *Model) updateClone(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.cloning {
		return m, nil
	}
	switch msg.String() {
	case "esc":
		return m, tea.Quit
	case "enter":
		path, err := resolveClonePath(strings.TrimSpace(m.cloneInput.Value()))
		if err != nil {
			m.cloneErr = err.Error()
			return m, nil
		}
		m.cloneErr = ""
		m.cloning = true
		return m, m.cloneCmd(path)
	}
	var cmd tea.Cmd
	m.cloneInput, cmd = m.cloneInput.Update(msg)
	return m, cmd
}

func (m *Model) updateFilter(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.resetFilter()
		m.clampCursors()
		return m, nil
	case "enter":
		m.filtering = false
		m.filterInput.Blur()
		m.clampCursors()
		return m, nil
	}
	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filter = m.filterInput.Value()
	m.clampCursors()
	return m, cmd
}

func (m *Model) resetFilter() {
	m.filtering = false
	m.filter = ""
	m.filterInput.SetValue("")
	m.filterInput.Blur()
}

func (m *Model) startFilter() tea.Cmd {
	m.filtering = true
	m.filterInput.SetValue(m.filter)
	m.filterInput.CursorEnd()
	return m.filterInput.Focus()
}

func (m *Model) startRefresh() tea.Cmd {
	if m.loading {
		return nil
	}
	m.loading = true
	m.refreshing = true
	m.setNotice("Refreshing exercise list…")
	return m.loadCmd(true)
}

func (m *Model) updateTopics(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		return m, tea.Quit
	case "/":
		return m, m.startFilter()
	case "r":
		return m, m.startRefresh()
	case "up", "k":
		m.topicCursor = clamp(m.topicCursor-1, 0, len(m.visibleTopics())-1)
	case "down", "j":
		m.topicCursor = clamp(m.topicCursor+1, 0, len(m.visibleTopics())-1)
	case "enter":
		if topic, ok := m.selectedTopic(); ok {
			m.currentTopic = topic
			m.hasCurrentTopic = true
			m.exerciseCursor = 0
			m.screen = screenExercises
			m.resetFilter()
		}
	}
	return m, nil
}

func (m *Model) updateExercises(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.screen = screenTopics
		m.resetFilter()
		m.notice = ""
		m.errMsg = ""
	case "/":
		return m, m.startFilter()
	case "r":
		return m, m.startRefresh()
	case "up", "k":
		m.exerciseCursor = clamp(m.exerciseCursor-1, 0, len(m.visibleExercises())-1)
	case "down", "j":
		m.exerciseCursor = clamp(m.exerciseCursor+1, 0, len(m.visibleExercises())-1)
	case "enter":
		if ex, ok := m.selectedExerciseFromList(); ok {
			m.selectedExercise = ex
			m.hasSelectedExercise = true
			m.actionCursor = 0
			m.screen = screenActions
			m.notice = ""
			m.errMsg = ""
		}
	}
	return m, nil
}

func (m *Model) updateActions(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	options := m.actionOptions()
	switch msg.String() {
	case "esc":
		m.screen = screenExercises
		m.notice = ""
		m.errMsg = ""
	case "up", "k":
		m.actionCursor = clamp(m.actionCursor-1, 0, len(options)-1)
	case "down", "j":
		m.actionCursor = clamp(m.actionCursor+1, 0, len(options)-1)
	case "enter":
		if len(options) == 0 {
			return m, nil
		}
		return m, m.runAction(options[clamp(m.actionCursor, 0, len(options)-1)])
	}
	return m, nil
}

func (m *Model) updateDiff(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "esc" {
		m.screen = screenActions
		return m, nil
	}
	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m *Model) updateDirty(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.screen = screenActions
		m.notice = ""
		m.errMsg = ""
	case "up", "k":
		m.dialogCursor = clamp(m.dialogCursor-1, 0, 3)
	case "down", "j":
		m.dialogCursor = clamp(m.dialogCursor+1, 0, 3)
	case "enter":
		switch m.dialogCursor {
		case 0:
			m.commitDirty()
		case 1:
			m.stashDirty()
		case 2:
			m.dialogCursor = 0
			m.screen = screenDiscard
		default:
			m.screen = screenActions
			m.notice = ""
			m.errMsg = ""
		}
	}
	return m, nil
}

func (m *Model) updateDiscard(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.dialogCursor = 0
		m.screen = screenDirty
	case "up", "k":
		m.dialogCursor = clamp(m.dialogCursor-1, 0, 1)
	case "down", "j":
		m.dialogCursor = clamp(m.dialogCursor+1, 0, 1)
	case "enter":
		if m.dialogCursor == 1 {
			m.discardDirty()
		} else {
			m.dialogCursor = 0
			m.screen = screenDirty
		}
	}
	return m, nil
}

func (m *Model) updateRestore(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.keepStash()
	case "up", "k":
		m.dialogCursor = clamp(m.dialogCursor-1, 0, 1)
	case "down", "j":
		m.dialogCursor = clamp(m.dialogCursor+1, 0, 1)
	case "enter":
		if m.dialogCursor == 0 {
			m.restoreStash()
		} else {
			m.keepStash()
		}
	}
	return m, nil
}
