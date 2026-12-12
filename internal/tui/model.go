package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/exercises"
	"github.com/jappuccini/japp/internal/state"
)

type Model struct {
	repo  Repo
	cfg   *config.Config
	state *state.State

	width, height int
	screen        int

	topics         []exercises.Topic
	topicCursor    int
	exerciseCursor int
	actionCursor   int
	dialogCursor   int

	currentTopic        exercises.Topic
	hasCurrentTopic     bool
	selectedExercise    exercises.Exercise
	hasSelectedExercise bool

	currentBranch string
	dirty         []string
	statusErr     error

	loading    bool
	refreshing bool

	cloneInput textinput.Model
	cloning    bool
	cloneErr   string

	filterInput textinput.Model
	filtering   bool
	filter      string

	diffTitle    string
	diffSubtitle string
	viewport     viewport.Model

	notice string
	errMsg string

	pendingBranch string
	pendingID     string
	stashBranch   string
	stashRef      string
}

type loadedMsg struct {
	topics    []exercises.Topic
	topicsErr error
	fetchErr  error
	branch    string
	branchErr error
	dirty     []string
	dirtyErr  error
	refresh   bool
}

type cloneDoneMsg struct {
	path string
	err  error
}

func (m *Model) Init() tea.Cmd {
	switch m.screen {
	case screenLoading:
		m.loading = true
		return m.loadCmd(false)
	case screenClone:
		return textinput.Blink
	default:
		return nil
	}
}

func (m *Model) loadCmd(fetch bool) tea.Cmd {
	repo := m.repo
	return func() tea.Msg {
		msg := loadedMsg{refresh: fetch}
		if fetch {
			msg.fetchErr = repo.Fetch()
		}
		msg.topics, msg.topicsErr = repo.Topics()
		msg.branch, msg.branchErr = repo.CurrentBranch()
		msg.dirty, msg.dirtyErr = repo.DirtyFiles()
		return msg
	}
}

func newCloneInput(path string) textinput.Model {
	input := textinput.New()
	input.Prompt = "> "
	input.Placeholder = config.DefaultClonePath()
	input.CharLimit = 500
	input.Width = 60
	input.SetValue(path)
	input.CursorEnd()
	return input
}

func newFilterInput() textinput.Model {
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "type to filter"
	input.CharLimit = 100
	input.Width = 50
	return input
}

func (m *Model) setNotice(format string, args ...any) {
	m.notice = fmt.Sprintf(format, args...)
	m.errMsg = ""
}

func (m *Model) setError(err error) {
	if err == nil {
		return
	}
	m.errMsg = err.Error()
	m.notice = ""
}

func (m *Model) saveState() bool {
	if err := m.state.Save(); err != nil {
		m.setError(fmt.Errorf("save progress: %w", err))
		return false
	}
	return true
}

func (m *Model) refreshStatus() {
	branch, err := m.repo.CurrentBranch()
	if err != nil {
		m.statusErr = err
		return
	}
	m.currentBranch = branch
	dirty, err := m.repo.DirtyFiles()
	if err != nil {
		m.statusErr = err
		return
	}
	m.statusErr = nil
	m.dirty = dirty
}

func (m *Model) visibleTopics() []exercises.Topic {
	q := strings.ToLower(strings.TrimSpace(m.filter))
	if q == "" {
		return m.topics
	}
	var out []exercises.Topic
	for _, topic := range m.topics {
		if strings.Contains(strings.ToLower(topic.Name), q) || strings.Contains(strings.ToLower(topic.Slug), q) {
			out = append(out, topic)
		}
	}
	return out
}

func (m *Model) visibleExercises() []exercises.Exercise {
	if !m.hasCurrentTopic {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(m.filter))
	if q == "" {
		return m.currentTopic.Exercises
	}
	var out []exercises.Exercise
	for _, ex := range m.currentTopic.Exercises {
		if strings.Contains(strings.ToLower(ex.ID), q) || strings.Contains(strings.ToLower(ex.Name()), q) {
			out = append(out, ex)
		}
	}
	return out
}

func (m *Model) clampCursors() {
	switch m.screen {
	case screenTopics:
		m.topicCursor = clamp(m.topicCursor, 0, len(m.visibleTopics())-1)
	case screenExercises:
		m.exerciseCursor = clamp(m.exerciseCursor, 0, len(m.visibleExercises())-1)
	case screenActions:
		m.actionCursor = clamp(m.actionCursor, 0, len(m.actionOptions())-1)
	case screenDirty:
		m.dialogCursor = clamp(m.dialogCursor, 0, 3)
	case screenDiscard, screenRestore:
		m.dialogCursor = clamp(m.dialogCursor, 0, 1)
	}
}

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

type actionKind int

const (
	actionCheckout actionKind = iota
	actionSolution
	actionReferenceDiff
	actionMineDiff
	actionToggleDone
	actionBack
)

type action struct {
	label  string
	detail string
	kind   actionKind
}

func (m *Model) actionOptions() []action {
	if !m.hasSelectedExercise {
		return []action{{label: "Back", kind: actionBack}}
	}
	ex := m.selectedExercise
	options := []action{{
		label:  "Checkout exercise",
		detail: ex.Branch(),
		kind:   actionCheckout,
	}}
	if ex.HasSolution {
		options = append(options,
			action{label: "View solution", detail: ex.SolutionBranch(), kind: actionSolution},
			action{label: "Reference diff", detail: "origin/" + ex.Branch() + " → origin/" + ex.SolutionBranch(), kind: actionReferenceDiff},
			action{label: "My work vs solution", detail: ex.Branch() + " → origin/" + ex.SolutionBranch(), kind: actionMineDiff},
		)
	}
	label := "Mark as done"
	if m.state.IsDone(ex.ID) {
		label = "Mark as not done"
	}
	options = append(options,
		action{label: label, kind: actionToggleDone},
		action{label: "Back", kind: actionBack},
	)
	return options
}

func (m *Model) bodyHeight() int {
	h := m.height - 6
	if h < 5 {
		h = 5
	}
	return h
}

func (m *Model) resize() {
	w := m.width
	if w < 20 {
		w = 20
	}
	m.viewport.Width = w
	height := m.bodyHeight() - 3
	if height < 3 {
		height = 3
	}
	m.viewport.Height = height
	m.cloneInput.Width = w - 4
	if m.cloneInput.Width < 10 {
		m.cloneInput.Width = 10
	}
	m.filterInput.Width = w - 4
	if m.filterInput.Width < 10 {
		m.filterInput.Width = 10
	}
}

func (m *Model) selectedTopic() (exercises.Topic, bool) {
	topics := m.visibleTopics()
	if len(topics) == 0 {
		return exercises.Topic{}, false
	}
	return topics[clamp(m.topicCursor, 0, len(topics)-1)], true
}

func (m *Model) selectedExerciseFromList() (exercises.Exercise, bool) {
	list := m.visibleExercises()
	if len(list) == 0 {
		return exercises.Exercise{}, false
	}
	return list[clamp(m.exerciseCursor, 0, len(list)-1)], true
}

func (m *Model) currentTopicFromTopics() {
	if slug := m.currentTopic.Slug; slug != "" {
		for _, topic := range m.topics {
			if topic.Slug == slug {
				m.currentTopic = topic
				m.hasCurrentTopic = true
				return
			}
		}
	}
	m.hasCurrentTopic = false
}

// workID derives the exercise id from a branch name for WIP commit and stash
// messages.
func workID(branch string) string {
	for _, prefix := range []string{exercises.ExercisePrefix, exercises.SolutionPrefix} {
		if strings.HasPrefix(branch, prefix) {
			return strings.TrimPrefix(branch, prefix)
		}
	}
	return ""
}
