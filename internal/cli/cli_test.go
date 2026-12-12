package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/git"
	"github.com/jappuccini/japp/internal/state"
)

func TestCLIWorkflow(t *testing.T) {
	if err := git.CheckAvailable(); err != nil {
		t.Skip(err)
	}
	root := t.TempDir()
	source := filepath.Join(root, "source")
	clonePath := filepath.Join(root, "clone")
	initExerciseRepo(t, source)

	cfgDir := filepath.Join(root, "config")
	t.Setenv("JAPP_CONFIG_DIR", cfgDir)
	cfg := &config.Config{RepoURL: source, ClonePath: clonePath}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}

	code, out, errOut := invoke("list")
	if code == 0 {
		t.Fatalf("list before clone succeeded: %s", out)
	}
	if !strings.Contains(errOut, "japp clone") {
		t.Fatalf("missing clone hint: %s", errOut)
	}

	code, out, errOut = invoke("clone")
	if code != 0 {
		t.Fatalf("clone = %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if !strings.Contains(out, "Cloned to") {
		t.Errorf("clone output = %q", out)
	}
	if got := currentBranch(t, clonePath); got != "main" {
		t.Errorf("branch after clone = %q, want main", got)
	}

	code, out, errOut = invoke("list")
	if code != 0 {
		t.Fatalf("list = %d: %s", code, errOut)
	}
	for _, want := range []string{"OO", "oo-01", "oo-02", "Exams", "test-java-1"} {
		if !strings.Contains(out, want) {
			t.Errorf("list output is missing %q:\n%s", want, out)
		}
	}

	code, out, errOut = invoke("checkout", "oo-01")
	if code != 0 {
		t.Fatalf("checkout = %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if got := currentBranch(t, clonePath); got != "exe/oo-01" {
		t.Errorf("branch after checkout = %q, want exe/oo-01", got)
	}
	st, err := state.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !st.IsOpened("oo-01") || st.IsDone("oo-01") {
		t.Errorf("progress after checkout = %+v", st.ProgressFor("oo-01"))
	}

	code, out, errOut = invoke("list")
	if code != 0 {
		t.Fatalf("list = %d: %s", code, errOut)
	}
	if !strings.Contains(out, "•") {
		t.Errorf("list does not show the opened marker:\n%s", out)
	}

	code, _, errOut = invoke("done", "oo-01")
	if code != 0 {
		t.Fatalf("done = %d: %s", code, errOut)
	}
	code, out, _ = invoke("list")
	if code != 0 || !strings.Contains(out, "✓") {
		t.Errorf("list does not show the done marker (code %d):\n%s", code, out)
	}

	code, out, errOut = invoke("diff", "oo-01")
	if code != 0 {
		t.Fatalf("diff = %d: %s", code, errOut)
	}
	if !strings.Contains(out, "int solution") {
		t.Errorf("reference diff missing solution content:\n%s", out)
	}
	code, out, errOut = invoke("diff", "oo-01", "--mine")
	if code != 0 {
		t.Fatalf("diff --mine = %d: %s", code, errOut)
	}
	if !strings.Contains(out, "int solution") {
		t.Errorf("mine diff missing solution content:\n%s", out)
	}

	code, out, errOut = invoke("status")
	if code != 0 {
		t.Fatalf("status = %d: %s", code, errOut)
	}
	if !strings.Contains(out, "branch: exe/oo-01") || !strings.Contains(out, "working tree: clean") {
		t.Errorf("status output:\n%s", out)
	}

	if err := os.WriteFile(filepath.Join(clonePath, "Exercise.java"), []byte("class Exercise { int dirty; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = invoke("checkout", "oo-02")
	if code == 0 {
		t.Fatalf("checkout with dirty tree succeeded: %s", out)
	}
	if !strings.Contains(errOut, "uncommitted") {
		t.Errorf("dirty tree error = %q", errOut)
	}
	if got := currentBranch(t, clonePath); got != "exe/oo-01" {
		t.Errorf("branch changed despite dirty tree: %q", got)
	}
	runGit(t, clonePath, "checkout", "--", ".")

	code, _, errOut = invoke("solution", "oo-01")
	if code != 0 {
		t.Fatalf("solution = %d: %s", code, errOut)
	}
	if got := currentBranch(t, clonePath); got != "sol/oo-01" {
		t.Errorf("branch after solution = %q", got)
	}

	code, _, errOut = invoke("checkout", "exams/test-java-1")
	if code != 0 {
		t.Fatalf("exam checkout = %d: %s", code, errOut)
	}
	if got := currentBranch(t, clonePath); got != "exe/exams/test-java-1" {
		t.Errorf("branch after exam checkout = %q", got)
	}

	code, _, errOut = invoke("checkout", "nope-99")
	if code == 0 || !strings.Contains(errOut, "does not exist") {
		t.Errorf("missing exercise: code %d, stderr %q", code, errOut)
	}

	code, _, errOut = invoke("refresh")
	if code != 0 {
		t.Fatalf("refresh = %d: %s", code, errOut)
	}

	code, _, errOut = invoke("reset", "oo-01")
	if code != 0 {
		t.Fatalf("reset = %d: %s", code, errOut)
	}
	st, err = state.Load()
	if err != nil {
		t.Fatal(err)
	}
	if st.IsDone("oo-01") {
		t.Error("reset did not clear the done marker")
	}

	code, out, _ = invoke("clone")
	if code != 0 || !strings.Contains(out, "already cloned") {
		t.Errorf("second clone: code %d, output %q", code, out)
	}

	code, _, _ = invoke("checkout", "not an id")
	if code == 0 {
		t.Error("invalid id was accepted")
	}
	code, _, _ = invoke("frobnicate")
	if code == 0 {
		t.Error("unknown command was accepted")
	}
}

func invoke(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func initExerciseRepo(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "config", "user.name", "Japp Test")
	runGit(t, dir, "config", "user.email", "japp@example.com")
	writeFile(t, filepath.Join(dir, "README.md"), "exercise repository\n")
	runGit(t, dir, "add", "--all")
	runGit(t, dir, "commit", "--message", "initial")

	makeBranch := func(branch, file, content string) {
		t.Helper()
		runGit(t, dir, "switch", "main")
		runGit(t, dir, "switch", "-c", branch)
		writeFile(t, filepath.Join(dir, file), content)
		runGit(t, dir, "add", "--all")
		runGit(t, dir, "commit", "--message", branch)
	}

	makeBranch("exe/oo-01", "Exercise.java", "class Exercise {}\n")
	makeBranch("sol/oo-01", "Exercise.java", "class Exercise { int solution; }\n")
	makeBranch("exe/oo-02", "Exercise.java", "class Exercise {}\n")
	makeBranch("exe/exams/test-java-1", "Exam.java", "class Exam {}\n")
	makeBranch("sol/exams/test-java-1", "Exam.java", "class Exam { int solution; }\n")
	runGit(t, dir, "switch", "main")
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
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

func currentBranch(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("current branch: %v", err)
	}
	return strings.TrimSpace(string(out))
}
