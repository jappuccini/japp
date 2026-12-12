package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("12"))
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("14"))
	subtleStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	doneStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	openedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	noticeStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	dialogStyle   = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)

func (m *Model) View() string {
	switch m.screen {
	case screenLoading:
		return strings.Join([]string{
			m.header(),
			"",
			subtleStyle.Render("Loading exercises…"),
		}, "\n")
	case screenClone:
		return m.cloneView()
	}

	body := ""
	switch m.screen {
	case screenTopics:
		body = m.topicsView()
	case screenExercises:
		body = m.exercisesView()
	case screenActions:
		body = m.actionsView()
	case screenDiff:
		body = m.diffView()
	case screenDirty:
		body = m.dirtyView()
	case screenDiscard:
		body = m.discardView()
	case screenRestore:
		body = m.restoreView()
	}
	return strings.Join([]string{m.header(), "", body, "", m.footer()}, "\n")
}

func (m *Model) header() string {
	status := "no repository yet"
	if m.screen != screenClone {
		branch := m.currentBranch
		if branch == "" {
			branch = "(unknown)"
		}
		dirty := "clean"
		switch len(m.dirty) {
		case 0:
		case 1:
			dirty = "1 uncommitted file"
		default:
			dirty = fmt.Sprintf("%d uncommitted files", len(m.dirty))
		}
		if m.statusErr != nil {
			dirty = "status unavailable"
		}
		status = fmt.Sprintf("branch: %s · %s", branch, dirty)
	}
	line := titleStyle.Render("japp") + "  " + subtleStyle.Render("·") + "  " + status
	if m.loading && m.screen != screenLoading {
		line += "  " + subtleStyle.Render("· refreshing…")
	}
	path := subtleStyle.Render(m.repo.Path())
	width := m.width
	if width < 20 {
		width = 20
	}
	rule := subtleStyle.Render(strings.Repeat("─", width))
	return line + "\n" + path + "\n" + rule
}

func (m *Model) footer() string {
	var lines []string
	if m.errMsg != "" {
		lines = append(lines, errorStyle.Render("Error: "+m.errMsg))
	} else if m.notice != "" {
		lines = append(lines, noticeStyle.Render(m.notice))
	}
	if m.filtering {
		lines = append(lines, m.filterInput.View())
	} else if m.filter != "" {
		lines = append(lines, subtleStyle.Render("filter: "+m.filter+" · / edit"))
	}
	lines = append(lines, subtleStyle.Render(m.helpLine()))
	return strings.Join(lines, "\n")
}

func (m *Model) helpLine() string {
	if m.filtering {
		return "type to filter · enter apply · esc clear"
	}
	switch m.screen {
	case screenTopics:
		return "↑/↓ move · enter open · / filter · r refresh · q quit"
	case screenExercises:
		return "↑/↓ move · enter actions · / filter · esc back · r refresh · q quit"
	case screenActions:
		return "↑/↓ move · enter run · esc back · q quit"
	case screenDiff:
		return "↑/↓ scroll · esc back · q quit"
	case screenDirty:
		return "↑/↓ move · enter choose · esc cancel · q quit"
	case screenDiscard, screenRestore:
		return "↑/↓ move · enter choose · esc cancel · q quit"
	case screenLoading:
		return "q quit"
	case screenClone:
		return "enter clone · esc quit"
	}
	return "q quit"
}

func (m *Model) topicsView() string {
	topics := m.visibleTopics()
	var b strings.Builder
	b.WriteString(titleStyle.Render("Topics"))
	b.WriteString("\n\n")
	if len(topics) == 0 {
		b.WriteString(subtleStyle.Render("No topics loaded. Press r to refresh."))
		return b.String()
	}

	start, end := windowRange(len(topics), m.topicCursor, m.listPageSize())
	if start > 0 {
		b.WriteString(subtleStyle.Render("  …"))
		b.WriteString("\n")
	}
	for i := start; i < end; i++ {
		topic := topics[i]
		done := 0
		for _, ex := range topic.Exercises {
			if m.state.IsDone(ex.ID) {
				done++
			}
		}
		line := fmt.Sprintf("%s%s  %d/%d done", cursorPrefix(i == m.topicCursor), topic.Name, done, len(topic.Exercises))
		if i == m.topicCursor {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	if end < len(topics) {
		b.WriteString(subtleStyle.Render("  …"))
	}
	return b.String()
}

func (m *Model) exercisesView() string {
	exercises := m.visibleExercises()
	var b strings.Builder
	title := "Exercises"
	if m.hasCurrentTopic {
		title = m.currentTopic.Name
	}
	b.WriteString(titleStyle.Render(title))
	b.WriteString("\n\n")
	if len(exercises) == 0 {
		b.WriteString(subtleStyle.Render("No exercises. Press esc to go back or r to refresh."))
		return b.String()
	}

	start, end := windowRange(len(exercises), m.exerciseCursor, m.listPageSize())
	if start > 0 {
		b.WriteString(subtleStyle.Render("  …"))
		b.WriteString("\n")
	}
	for i := start; i < end; i++ {
		ex := exercises[i]
		marker := progressMarker(m.state.IsDone(ex.ID), m.state.IsOpened(ex.ID))
		line := fmt.Sprintf("%s%s %s", cursorPrefix(i == m.exerciseCursor), marker, ex.ID)
		if !ex.HasSolution {
			line += subtleStyle.Render("  (no solution)")
		}
		if i == m.exerciseCursor {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	if end < len(exercises) {
		b.WriteString(subtleStyle.Render("  …"))
	}
	return b.String()
}

func progressMarker(done, opened bool) string {
	switch {
	case done:
		return doneStyle.Render("✓")
	case opened:
		return openedStyle.Render("•")
	default:
		return " "
	}
}

func cursorPrefix(selected bool) string {
	if selected {
		return "› "
	}
	return "  "
}

func (m *Model) actionsView() string {
	options := m.actionOptions()
	var b strings.Builder
	label := "Actions"
	if m.hasSelectedExercise {
		label = "Exercise " + m.selectedExercise.ID
	}
	b.WriteString(titleStyle.Render(label))
	b.WriteString("\n\n")

	start, end := windowRange(len(options), m.actionCursor, m.listPageSize())
	for i := start; i < end; i++ {
		option := options[i]
		line := cursorPrefix(i == m.actionCursor) + option.label
		if option.detail != "" {
			line += "  " + subtleStyle.Render(option.detail)
		}
		if i == m.actionCursor {
			line = selectedStyle.Render(cursorPrefix(true) + option.label)
			if option.detail != "" {
				line += "  " + subtleStyle.Render(option.detail)
			}
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

func (m *Model) diffView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render(m.diffTitle))
	b.WriteString("  ")
	b.WriteString(subtleStyle.Render(m.diffSubtitle))
	b.WriteString("\n")
	b.WriteString(m.viewport.View())
	return b.String()
}

func (m *Model) dirtyView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Uncommitted changes"))
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "You are on %s and have %d uncommitted file(s).\n", m.currentBranch, len(m.dirty))
	fmt.Fprintf(&b, "Switch to %s anyway?\n\n", m.pendingBranch)

	limit := 8
	for i, file := range m.dirty {
		if i == limit {
			b.WriteString(subtleStyle.Render(fmt.Sprintf("  … and %d more", len(m.dirty)-limit)))
			b.WriteString("\n")
			break
		}
		b.WriteString("  " + file + "\n")
	}
	b.WriteString("\n")

	id := m.currentWorkID()
	options := []string{
		"Commit my changes (WIP: " + id + ")",
		"Stash my changes (restore when you come back)",
		"Discard my changes…",
		"Cancel",
	}
	b.WriteString(m.optionList(options, m.dialogCursor))
	return dialogStyle.Render(b.String())
}

func (m *Model) discardView() string {
	var b strings.Builder
	b.WriteString(errorStyle.Render("Discard all uncommitted changes?"))
	b.WriteString("\n\n")
	b.WriteString("This removes every local change, including new files. It cannot be undone.\n\n")
	b.WriteString(m.optionList([]string{"No, keep my changes", "Yes, discard everything"}, m.dialogCursor))
	return dialogStyle.Render(b.String())
}

func (m *Model) restoreView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Stashed changes found"))
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "Restore the changes you stashed for %s?\n\n", m.stashBranch)
	b.WriteString(m.optionList([]string{"Restore my changes", "Keep the stash for later"}, m.dialogCursor))
	return dialogStyle.Render(b.String())
}

func (m *Model) optionList(options []string, cursor int) string {
	var b strings.Builder
	for i, option := range options {
		line := cursorPrefix(i == cursor) + option
		if i == cursor {
			line = selectedStyle.Render(line)
		}
		b.WriteString(line)
		if i < len(options)-1 {
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (m *Model) cloneView() string {
	var b strings.Builder
	b.WriteString(m.header())
	b.WriteString("\n\n")
	b.WriteString(titleStyle.Render("No exercise repository found"))
	b.WriteString("\n\n")
	fmt.Fprintf(&b, "Clone %s to:\n\n", m.cfg.RepoURL)
	b.WriteString(m.cloneInput.View())
	b.WriteString("\n\n")
	if m.cloning {
		b.WriteString(subtleStyle.Render("Cloning…"))
	} else if m.cloneErr != "" {
		b.WriteString(errorStyle.Render("Error: " + m.cloneErr))
	} else {
		b.WriteString(subtleStyle.Render("Press enter to clone, or edit the path. esc quits."))
	}
	return b.String()
}

func (m *Model) listPageSize() int {
	size := m.bodyHeight() - 2
	if size < 1 {
		size = 1
	}
	return size
}

// windowRange keeps the selected item visible in a fixed-height list.
func windowRange(count, cursor, pageSize int) (start, end int) {
	if count <= 0 {
		return 0, 0
	}
	if pageSize < 1 {
		pageSize = 1
	}
	cursor = clamp(cursor, 0, count-1)
	start = cursor - pageSize/2
	if start < 0 {
		start = 0
	}
	end = start + pageSize
	if end > count {
		end = count
		start = end - pageSize
		if start < 0 {
			start = 0
		}
	}
	return start, end
}
