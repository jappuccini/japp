package cli

import (
	"fmt"
	"os"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/exercises"
	"github.com/jappuccini/japp/internal/git"
	"github.com/jappuccini/japp/internal/tui"
)

func launchInteractive(a *app) error {
	backend := newTUIBackend(a.cfg)
	if err := tui.Run(backend, a.cfg, a.state, os.Stdin, os.Stdout); err != nil {
		return fmt.Errorf("interactive UI: %w", err)
	}
	return nil
}

// tuiBackend adapts the git layer to tui.Repo. It can exist without a clone so
// the first-run screen can offer to create one.
type tuiBackend struct {
	url    string
	path   string
	client *git.Client
}

func newTUIBackend(cfg *config.Config) *tuiBackend {
	path := cfg.ClonePath
	if path == "" {
		path = config.DefaultClonePath()
	}
	backend := &tuiBackend{url: cfg.RepoURL, path: path, client: git.New(path)}
	if found, err := resolveRepo(cfg); err == nil {
		backend.path = found.path
		backend.client = found.client
	}
	return backend
}

func (b *tuiBackend) Path() string { return b.path }

func (b *tuiBackend) IsClone() bool {
	if b.client == nil || !b.client.IsRepository() {
		return false
	}
	url, err := b.client.RemoteURL("origin")
	if err != nil {
		return false
	}
	return isExerciseRemote(url, b.url)
}

func (b *tuiBackend) Clone(url, path string) error {
	if err := git.Clone(url, path); err != nil {
		return fmt.Errorf("clone exercise repository: %w", err)
	}
	b.path = path
	b.client = git.New(path)
	return nil
}

func (b *tuiBackend) Topics() ([]exercises.Topic, error) {
	exeRefs, err := b.client.LSRemoteHeads("origin", "refs/heads/exe/*")
	if err != nil {
		return nil, fmt.Errorf("read exercise branches from origin (check your network connection): %w", err)
	}
	solRefs, err := b.client.LSRemoteHeads("origin", "refs/heads/sol/*")
	if err != nil {
		return nil, fmt.Errorf("read solution branches from origin (check your network connection): %w", err)
	}
	return exercises.Build(exeRefs, solRefs), nil
}

func (b *tuiBackend) Fetch() error { return b.client.Fetch("origin") }

func (b *tuiBackend) CurrentBranch() (string, error) { return b.client.CurrentBranch() }

func (b *tuiBackend) DirtyFiles() ([]string, error) { return b.client.DirtyFiles() }

func (b *tuiBackend) Switch(branch string) error { return b.client.Switch(branch) }

func (b *tuiBackend) CommitAll(message string) error { return b.client.CommitAll(message) }

func (b *tuiBackend) StashPush(message string) (string, error) { return b.client.StashPush(message) }

func (b *tuiBackend) StashApply(ref string) error { return b.client.StashApply(ref) }

func (b *tuiBackend) DiscardChanges() error { return b.client.DiscardChanges() }

func (b *tuiBackend) Diff(id string, mine bool) (string, error) {
	from, to := "origin/"+exercises.ExercisePrefix+id, "origin/"+exercises.SolutionPrefix+id
	if mine {
		from = exercises.ExercisePrefix + id
	}
	return b.client.Diff(from, to)
}
