// Package state persists local progress and stashed work.
package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jappuccini/japp/internal/config"
)

// Progress is the local status of one exercise.
type Progress struct {
	Opened bool `json:"opened,omitempty"`
	Done   bool `json:"done,omitempty"`
}

// State is the contents of state.json.
type State struct {
	// Progress is keyed by exercise id, for example "oo-08". IDs survive
	// re-clones, unlike branch-specific data.
	Progress map[string]Progress `json:"progress"`
	// Stashes maps a branch name to the commit id of a japp-created stash.
	Stashes map[string]string `json:"stashes,omitempty"`

	path string
}

// New returns empty state at the standard location.
func New() *State {
	return &State{
		Progress: map[string]Progress{},
		Stashes:  map[string]string{},
		path:     defaultPath(),
	}
}

func defaultPath() string {
	dir, err := config.Dir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "state.json")
}

// Load reads state.json. A missing file yields empty state.
func Load() (*State, error) {
	st := New()
	data, err := os.ReadFile(st.path)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, fmt.Errorf("read state %s: %w", st.path, err)
	}
	if err := json.Unmarshal(data, st); err != nil {
		return nil, fmt.Errorf("parse state %s: %w", st.path, err)
	}
	st.normalize()
	return st, nil
}

func (s *State) normalize() {
	if s.Progress == nil {
		s.Progress = map[string]Progress{}
	}
	if s.Stashes == nil {
		s.Stashes = map[string]string{}
	}
	if s.path == "" {
		s.path = defaultPath()
	}
}

// Path returns the state file location.
func (s *State) Path() string { return s.path }

// Save writes state.json, creating the directory when needed.
func (s *State) Save() error {
	if s.path == "" {
		return fmt.Errorf("state location is unavailable")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return fmt.Errorf("write state %s: %w", s.path, err)
	}
	return nil
}

// ProgressFor returns the stored progress for an exercise.
func (s *State) ProgressFor(id string) Progress {
	return s.Progress[id]
}

// IsDone reports whether an exercise is marked done.
func (s *State) IsDone(id string) bool { return s.Progress[id].Done }

// IsOpened reports whether an exercise has been checked out before.
func (s *State) IsOpened(id string) bool { return s.Progress[id].Opened }

// MarkOpened records that an exercise has been opened.
func (s *State) MarkOpened(id string) {
	p := s.Progress[id]
	p.Opened = true
	s.Progress[id] = p
}

// SetDone marks an exercise done or not done.
func (s *State) SetDone(id string, done bool) {
	p := s.Progress[id]
	p.Opened = p.Opened || done
	p.Done = done
	s.Progress[id] = p
}

// ToggleDone flips an exercise's done marker and returns the new value.
func (s *State) ToggleDone(id string) bool {
	done := !s.IsDone(id)
	s.SetDone(id, done)
	return done
}

// StashRef returns a stashed commit for a branch, if any.
func (s *State) StashRef(branch string) (string, bool) {
	ref, ok := s.Stashes[branch]
	return ref, ok
}

// SetStash records a stash for a branch.
func (s *State) SetStash(branch, ref string) {
	s.Stashes[branch] = ref
}

// ClearStash forgets a branch's stash.
func (s *State) ClearStash(branch string) {
	delete(s.Stashes, branch)
}
