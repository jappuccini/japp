package tui

import (
	"bytes"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/exercises"
	"github.com/jappuccini/japp/internal/state"
)

type fakeRepo struct {
	mu sync.Mutex

	cloned    bool
	path      string
	topics    []exercises.Topic
	branch    string
	dirty     []string
	diff      string
	fetchErr  error
	switched  []string
	commits   []string
	stashes   []string
	applied   []string
	discarded int
}

func newFakeRepo(topics []exercises.Topic) *fakeRepo {
	return &fakeRepo{cloned: true, path: "/home/student/japp", topics: topics, branch: "main", diff: "diff --git a/Exercise.java b/Exercise.java\n+solution\n"}
}

func (f *fakeRepo) Path() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.path
}

func (f *fakeRepo) IsClone() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cloned
}

func (f *fakeRepo) Clone(_, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cloned = true
	f.path = path
	return nil
}

func (f *fakeRepo) Topics() ([]exercises.Topic, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.topics, nil
}

func (f *fakeRepo) Fetch() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetchErr
}

func (f *fakeRepo) CurrentBranch() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.branch, nil
}

func (f *fakeRepo) DirtyFiles() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dirty...), nil
}

func (f *fakeRepo) Switch(branch string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.switched = append(f.switched, branch)
	f.branch = branch
	f.dirty = nil
	return nil
}

func (f *fakeRepo) CommitAll(message string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits = append(f.commits, message)
	f.dirty = nil
	return nil
}

func (f *fakeRepo) StashPush(message string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stashes = append(f.stashes, message)
	f.dirty = nil
	return "fake-stash-sha", nil
}

func (f *fakeRepo) StashApply(ref string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied = append(f.applied, ref)
	return nil
}

func (f *fakeRepo) DiscardChanges() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.discarded++
	f.dirty = nil
	return nil
}

func (f *fakeRepo) Diff(string, bool) (string, error) { return f.diff, nil }

func (f *fakeRepo) snapshot() (switched, commits, stashes, applied []string, discarded int, branch string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.switched...),
		append([]string(nil), f.commits...),
		append([]string(nil), f.stashes...),
		append([]string(nil), f.applied...),
		f.discarded,
		f.branch
}

func testState(t *testing.T) *state.State {
	t.Helper()
	t.Setenv("JAPP_CONFIG_DIR", t.TempDir())
	st, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func testConfig() *config.Config {
	return &config.Config{RepoURL: config.DefaultRepoURL, ClonePath: "/home/student/japp"}
}

func sampleTopics() []exercises.Topic {
	return []exercises.Topic{
		{
			Slug: "arrays",
			Name: "Arrays",
			Exercises: []exercises.Exercise{
				{ID: "arrays-01", Topic: "arrays", Number: 1, HasSolution: true},
				{ID: "arrays-02", Topic: "arrays", Number: 2, HasSolution: true},
			},
		},
		{
			Slug: "oo",
			Name: "OO",
			Exercises: []exercises.Exercise{
				{ID: "oo-08", Topic: "oo", Number: 8, HasSolution: true},
			},
		},
	}
}

func waitFor(t *testing.T, tm *teatest.TestModel, text string) {
	t.Helper()
	teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
		return bytes.Contains(out, []byte(text))
	}, teatest.WithDuration(3*time.Second), teatest.WithCheckInterval(10*time.Millisecond))
}

func pressKey(k tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: k}
}

func pressRune(r rune) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
}

func TestTUINavigateCheckoutAndMarkDone(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	st := testState(t)
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "Topics")
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "oo-08")

	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checkout exercise")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checked out exe/oo-08")

	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Mark as done")
	for range 4 {
		tm.Send(pressKey(tea.KeyDown))
	}
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Marked oo-08 as done")

	tm.Send(pressRune('q'))
	final := tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))
	if finalModel, ok := final.(*Model); ok && !strings.Contains(finalModel.View(), "✓") {
		t.Error("final view does not show the done checkmark")
	}

	switched, _, _, _, _, _ := repo.snapshot()
	if len(switched) != 1 || switched[0] != "exe/oo-08" {
		t.Errorf("switch calls = %v, want [exe/oo-08]", switched)
	}
	if !st.IsDone("oo-08") || !st.IsOpened("oo-08") {
		t.Errorf("state after flow = %+v", st.ProgressFor("oo-08"))
	}
}

func TestTUIDirtyTreeStash(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	repo.branch = "exe/arrays-01"
	repo.dirty = []string{"Exercise.java"}
	st := testState(t)
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "Topics")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "arrays-01")
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checkout exercise")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Uncommitted changes")

	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checked out exe/arrays-02")

	tm.Send(pressRune('q'))
	tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))

	switched, _, stashes, _, _, _ := repo.snapshot()
	if len(stashes) != 1 || stashes[0] != "japp:arrays-01" {
		t.Errorf("stash messages = %v, want [japp:arrays-01]", stashes)
	}
	if len(switched) != 1 || switched[0] != "exe/arrays-02" {
		t.Errorf("switch calls = %v", switched)
	}
	if ref, ok := st.StashRef("exe/arrays-01"); !ok || ref != "fake-stash-sha" {
		t.Errorf("recorded stash = %q, %v", ref, ok)
	}
}

func TestTUIDiscardNeedsConfirmation(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	repo.branch = "exe/arrays-01"
	repo.dirty = []string{"Exercise.java"}
	st := testState(t)
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "Topics")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "arrays-01")
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checkout exercise")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Uncommitted changes")

	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Discard all uncommitted changes?")

	// The safe choice is selected first; moving down to "Yes" is required.
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checked out exe/arrays-02")

	tm.Send(pressRune('q'))
	tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))

	switched, _, _, _, discarded, _ := repo.snapshot()
	if discarded != 1 {
		t.Errorf("DiscardChanges calls = %d, want 1", discarded)
	}
	if len(switched) != 1 || switched[0] != "exe/arrays-02" {
		t.Errorf("switch calls = %v", switched)
	}
}

func TestTUIRestoresStashOnReturn(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	repo.branch = "exe/arrays-01"
	st := testState(t)
	st.SetStash("exe/arrays-02", "saved-stash-sha")
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "Topics")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "arrays-01")
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Checkout exercise")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Stashed changes found")

	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Restored stashed changes")

	tm.Send(pressRune('q'))
	tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))

	_, _, _, applied, _, _ := repo.snapshot()
	if len(applied) != 1 || applied[0] != "saved-stash-sha" {
		t.Errorf("applied stashes = %v", applied)
	}
	if _, ok := st.StashRef("exe/arrays-02"); ok {
		t.Error("stash entry was not cleared after restore")
	}
}

func TestTUIDiffView(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	st := testState(t)
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "Topics")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "arrays-01")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Reference diff")
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyDown))
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "diff --git")

	tm.Send(pressKey(tea.KeyEsc))
	tm.Send(pressRune('q'))
	tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))
}

func TestTUIFilterTopics(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	st := testState(t)
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "Topics")
	tm.Send(pressRune('/'))
	tm.Type("oo")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "filter: oo")

	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "oo-08")

	tm.Send(pressRune('q'))
	tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))
}

func TestTUIFirstRunClone(t *testing.T) {
	repo := newFakeRepo(sampleTopics())
	repo.cloned = false
	st := testState(t)
	m := New(repo, testConfig(), st)
	tm := teatest.NewTestModel(t, m, teatest.WithInitialTermSize(100, 30))

	waitFor(t, tm, "No exercise repository found")
	tm.Send(pressKey(tea.KeyEnter))
	waitFor(t, tm, "Topics")

	tm.Send(pressRune('q'))
	tm.FinalModel(t, teatest.WithFinalTimeout(3*time.Second))

	if !strings.Contains(repo.Path(), "/home/student/japp") {
		t.Errorf("clone path = %q", repo.Path())
	}
	if !repo.IsClone() {
		t.Error("repository was not marked as cloned")
	}
}
