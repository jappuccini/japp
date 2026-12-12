package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProgressAndStashesSurviveReload(t *testing.T) {
	t.Setenv("JAPP_CONFIG_DIR", t.TempDir())
	st, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	st.MarkOpened("oo-08")
	st.SetDone("oo-08", true)
	st.SetStash("exe/arrays-05", "abc123")
	if err := st.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	reloaded, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reloaded.IsDone("oo-08") || !reloaded.IsOpened("oo-08") {
		t.Errorf("progress lost: %+v", reloaded.ProgressFor("oo-08"))
	}
	if ref, ok := reloaded.StashRef("exe/arrays-05"); !ok || ref != "abc123" {
		t.Errorf("stash lost: %q, %v", ref, ok)
	}
	if reloaded.IsDone("arrays-05") {
		t.Error("unrelated exercise marked done")
	}
}

func TestToggleAndReset(t *testing.T) {
	t.Setenv("JAPP_CONFIG_DIR", t.TempDir())
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !st.ToggleDone("oo-01") {
		t.Error("first toggle should mark done")
	}
	if !st.IsOpened("oo-01") {
		t.Error("marking done should also mark opened")
	}
	if st.ToggleDone("oo-01") {
		t.Error("second toggle should unmark done")
	}
	st.SetDone("oo-01", true)
	st.SetDone("oo-01", false)
	if st.IsDone("oo-01") {
		t.Error("SetDone(false) did not reset")
	}

	st.SetStash("exe/oo-01", "def456")
	st.ClearStash("exe/oo-01")
	if _, ok := st.StashRef("exe/oo-01"); ok {
		t.Error("ClearStash did not remove the stash")
	}
}

func TestMissingStateFileIsEmpty(t *testing.T) {
	t.Setenv("JAPP_CONFIG_DIR", t.TempDir())
	st, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Progress) != 0 || len(st.Stashes) != 0 {
		t.Errorf("new state is not empty: %+v", st)
	}
	if _, ok := st.StashRef("exe/oo-01"); ok {
		t.Error("unexpected stash")
	}
}

func TestCorruptState(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("JAPP_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil {
		t.Fatal("expected an error for corrupt state")
	}
}
