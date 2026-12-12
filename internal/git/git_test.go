package git

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseLSRemoteRefs(t *testing.T) {
	out := "28d8353\trefs/heads/exe/oo-08\n" +
		"e33434b\trefs/heads/exe/arrays-01\n" +
		"not a ref line\n" +
		"\n"
	refs := ParseLSRemoteRefs(out)
	want := []string{"exe/oo-08", "exe/arrays-01"}
	if len(refs) != len(want) {
		t.Fatalf("refs = %v, want %v", refs, want)
	}
	for i := range want {
		if refs[i] != want[i] {
			t.Fatalf("refs = %v, want %v", refs, want)
		}
	}
}

func TestClientWorktreeOperations(t *testing.T) {
	if err := CheckAvailable(); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.name", "Japp Test")
	runGit(t, dir, "config", "user.email", "japp@example.com")

	if err := os.WriteFile(filepath.Join(dir, "Hello.java"), []byte("class Hello {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := New(dir)
	if !c.IsRepository() {
		t.Fatal("IsRepository = false")
	}
	dirty, err := c.DirtyFiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(dirty) != 1 || dirty[0] != "Hello.java" {
		t.Fatalf("DirtyFiles = %v, want [Hello.java]", dirty)
	}

	if err := c.CommitAll("initial"); err != nil {
		t.Fatalf("CommitAll: %v", err)
	}
	if dirty, err = c.DirtyFiles(); err != nil || len(dirty) != 0 {
		t.Fatalf("after commit DirtyFiles = %v, %v", dirty, err)
	}
	if branch, err := c.CurrentBranch(); err != nil || branch != "main" {
		t.Fatalf("CurrentBranch = %q, %v", branch, err)
	}

	if err := os.WriteFile(filepath.Join(dir, "Hello.java"), []byte("class Hello { int x; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stash, err := c.StashPush("japp:test")
	if err != nil {
		t.Fatalf("StashPush: %v", err)
	}
	if stash == "" {
		t.Fatal("StashPush returned an empty ref")
	}
	if dirty, err = c.DirtyFiles(); err != nil || len(dirty) != 0 {
		t.Fatalf("after stash DirtyFiles = %v, %v", dirty, err)
	}
	if err := c.StashApply(stash); err != nil {
		t.Fatalf("StashApply: %v", err)
	}
	if dirty, err = c.DirtyFiles(); err != nil || len(dirty) != 1 {
		t.Fatalf("after stash apply DirtyFiles = %v, %v", dirty, err)
	}

	if err := c.DiscardChanges(); err != nil {
		t.Fatalf("DiscardChanges: %v", err)
	}
	if dirty, err = c.DirtyFiles(); err != nil || len(dirty) != 0 {
		t.Fatalf("after discard DirtyFiles = %v, %v", dirty, err)
	}
}

func TestErrorIncludesStderr(t *testing.T) {
	if err := CheckAvailable(); err != nil {
		t.Skip(err)
	}
	c := New(t.TempDir())
	_, err := c.Output("rev-parse", "--show-toplevel")
	if err == nil {
		t.Fatal("expected an error outside a repository")
	}
	var gitErr *Error
	if !errors.As(err, &gitErr) {
		t.Fatalf("error type = %T, want *git.Error", err)
	}
	if gitErr.Stderr == "" {
		t.Fatal("git.Error should carry stderr")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
