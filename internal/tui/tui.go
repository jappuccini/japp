// Package tui implements japp's interactive terminal UI.
package tui

import (
	"io"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/exercises"
	"github.com/jappuccini/japp/internal/state"
)

// Repo is the slice of repository behaviour the UI needs. Keeping it an
// interface lets the tests drive the UI without git or the network.
type Repo interface {
	Path() string
	IsClone() bool
	Clone(url, path string) error
	Topics() ([]exercises.Topic, error)
	Fetch() error
	CurrentBranch() (string, error)
	DirtyFiles() ([]string, error)
	Switch(branch string) error
	CommitAll(message string) error
	StashPush(message string) (string, error)
	StashApply(ref string) error
	DiscardChanges() error
	Diff(id string, mine bool) (string, error)
}

// Run starts the interactive UI. It blocks until the user quits.
func Run(repo Repo, cfg *config.Config, st *state.State, in io.Reader, out io.Writer) error {
	model := New(repo, cfg, st)
	opts := []tea.ProgramOption{tea.WithAltScreen()}
	if in != nil {
		opts = append(opts, tea.WithInput(in))
	}
	if out != nil {
		opts = append(opts, tea.WithOutput(out))
	}
	_, err := tea.NewProgram(model, opts...).Run()
	return err
}

// New builds the initial model. It does not perform any git or network work;
// Init starts loading.
func New(repo Repo, cfg *config.Config, st *state.State) *Model {
	m := &Model{
		repo:  repo,
		cfg:   cfg,
		state: st,

		width:  80,
		height: 24,
		screen: screenLoading,

		cloneInput:  newCloneInput(repo.Path()),
		filterInput: newFilterInput(),
	}
	if !repo.IsClone() {
		m.screen = screenClone
		m.cloneInput.Focus()
	}
	return m
}

const (
	screenLoading = iota
	screenClone
	screenTopics
	screenExercises
	screenActions
	screenDiff
	screenDirty
	screenDiscard
	screenRestore
)
