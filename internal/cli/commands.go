package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/exercises"
	"github.com/jappuccini/japp/internal/git"
)

func (a *app) cmdClone(args []string) error {
	if len(args) > 1 {
		return fmt.Errorf("usage: japp clone [path]")
	}
	path := a.cfg.ClonePath
	if len(args) == 1 {
		path = args[0]
	}
	if path == "" {
		path = config.DefaultClonePath()
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve clone path %q: %w", path, err)
	}

	client := git.New(abs)
	if client.IsRepository() {
		url, urlErr := client.RemoteURL("origin")
		if urlErr != nil {
			return fmt.Errorf("%s is already a git repository but has no origin remote", abs)
		}
		if !isExerciseRemote(url, a.cfg.RepoURL) {
			return fmt.Errorf("%s is a git repository for %s, not the exercise repository", abs, url)
		}
		a.cfg.ClonePath = abs
		if err := a.cfg.Save(); err != nil {
			return err
		}
		fmt.Fprintf(a.stdout, "Exercise repository is already cloned at %s.\n", abs)
		return nil
	}

	if info, statErr := os.Stat(abs); statErr == nil {
		if !info.IsDir() {
			return fmt.Errorf("clone destination %s is a file", abs)
		}
		entries, readErr := os.ReadDir(abs)
		if readErr != nil {
			return fmt.Errorf("read clone destination %s: %w", abs, readErr)
		}
		if len(entries) > 0 {
			return fmt.Errorf("clone destination %s already exists and is not empty", abs)
		}
	} else if !os.IsNotExist(statErr) {
		return fmt.Errorf("check clone destination %s: %w", abs, statErr)
	} else if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return fmt.Errorf("create clone parent directory: %w", err)
	}

	fmt.Fprintf(a.stdout, "Cloning %s to %s...\n", a.cfg.RepoURL, abs)
	if err := git.Clone(a.cfg.RepoURL, abs); err != nil {
		return fmt.Errorf("clone exercise repository: %w", err)
	}
	a.cfg.ClonePath = abs
	if err := a.cfg.Save(); err != nil {
		return fmt.Errorf("clone succeeded, but saving config failed: %w", err)
	}
	fmt.Fprintf(a.stdout, "Cloned to %s.\n", abs)
	return nil
}

func (a *app) cmdList() error {
	r, err := a.repoOrErr()
	if err != nil {
		return err
	}
	topics, err := r.Topics()
	if err != nil {
		return err
	}
	if len(topics) == 0 {
		fmt.Fprintln(a.stdout, "No exercises found on origin.")
		return nil
	}
	for i, topic := range topics {
		if i > 0 {
			fmt.Fprintln(a.stdout)
		}
		fmt.Fprintln(a.stdout, topic.Name)
		for _, ex := range topic.Exercises {
			line := "  " + ex.ID
			switch {
			case a.state.IsDone(ex.ID):
				line += "  ✓"
			case a.state.IsOpened(ex.ID):
				line += "  •"
			}
			fmt.Fprintln(a.stdout, line)
		}
	}
	return nil
}

func (a *app) cmdCheckout(args []string) error {
	id, err := singleArg(args, "checkout <id>")
	if err != nil {
		return err
	}
	id, err = normalizeID(id)
	if err != nil {
		return err
	}
	r, err := a.repoOrErr()
	if err != nil {
		return err
	}
	topics, err := r.Topics()
	if err != nil {
		return err
	}
	ex, ok := exercises.Find(topics, id)
	if !ok {
		return fmt.Errorf("exercise %q does not exist on origin", id)
	}
	return a.switchTo(r, ex.Branch(), ex.ID)
}

func (a *app) cmdSolution(args []string) error {
	id, err := singleArg(args, "solution <id>")
	if err != nil {
		return err
	}
	id, err = normalizeID(id)
	if err != nil {
		return err
	}
	r, err := a.repoOrErr()
	if err != nil {
		return err
	}
	topics, err := r.Topics()
	if err != nil {
		return err
	}
	ex, ok := exercises.Find(topics, id)
	if !ok {
		return fmt.Errorf("exercise %q does not exist on origin", id)
	}
	if !ex.HasSolution {
		return fmt.Errorf("exercise %q has no solution branch", id)
	}
	return a.switchTo(r, ex.SolutionBranch(), ex.ID)
}

func (a *app) switchTo(r *repo, branch, id string) error {
	current, _ := r.client.CurrentBranch()
	if current == branch {
		a.state.MarkOpened(id)
		if err := a.state.Save(); err != nil {
			return fmt.Errorf("save progress: %w", err)
		}
		fmt.Fprintf(a.stdout, "Already on %s.\n", branch)
		return nil
	}

	dirty, err := r.client.DirtyFiles()
	if err != nil {
		return fmt.Errorf("check working tree: %w", err)
	}
	if len(dirty) > 0 {
		return fmt.Errorf("working tree has %d uncommitted file(s); commit, stash or discard them first (the interactive UI offers all three)", len(dirty))
	}

	if err := r.client.Switch(branch); err != nil {
		return fmt.Errorf("switch to %s: %w", branch, err)
	}
	a.state.MarkOpened(id)
	if err := a.state.Save(); err != nil {
		return fmt.Errorf("switched to %s, but saving progress failed: %w", branch, err)
	}

	if ref, ok := a.state.StashRef(branch); ok {
		if err := r.client.StashApply(ref); err != nil {
			fmt.Fprintf(a.stderr, "japp: warning: could not restore stashed changes for %s: %v\n", branch, err)
		} else {
			a.state.ClearStash(branch)
			if saveErr := a.state.Save(); saveErr != nil {
				fmt.Fprintf(a.stderr, "japp: warning: restored changes but could not update state: %v\n", saveErr)
			}
			fmt.Fprintf(a.stdout, "Restored stashed changes for %s.\n", branch)
		}
	}

	fmt.Fprintf(a.stdout, "Checked out %s.\n", branch)
	return nil
}

func (a *app) cmdDiff(args []string) error {
	mine := false
	idArg := ""
	for _, arg := range args {
		switch arg {
		case "--mine":
			mine = true
		case "-h", "--help":
			fmt.Fprintln(a.stdout, "usage: japp diff <id> [--mine]")
			return nil
		default:
			if strings.HasPrefix(arg, "-") {
				return fmt.Errorf("unknown diff option %q (usage: japp diff <id> [--mine])", arg)
			}
			if idArg != "" {
				return fmt.Errorf("usage: japp diff <id> [--mine]")
			}
			idArg = arg
		}
	}
	if idArg == "" {
		return fmt.Errorf("usage: japp diff <id> [--mine]")
	}
	id, err := normalizeID(idArg)
	if err != nil {
		return err
	}

	r, err := a.repoOrErr()
	if err != nil {
		return err
	}
	topics, err := r.Topics()
	if err != nil {
		return err
	}
	ex, ok := exercises.Find(topics, id)
	if !ok {
		return fmt.Errorf("exercise %q does not exist on origin", id)
	}
	if !ex.HasSolution {
		return fmt.Errorf("exercise %q has no solution branch", id)
	}

	from, to := "origin/"+ex.Branch(), "origin/"+ex.SolutionBranch()
	if mine {
		from = ex.Branch()
		if _, err := r.client.Output("rev-parse", "--verify", "--quiet", "refs/heads/"+from); err != nil {
			return fmt.Errorf("local branch %s does not exist; check out the exercise with 'japp checkout %s' first", from, id)
		}
	}
	for _, ref := range []string{from, to} {
		if _, err := r.client.Output("rev-parse", "--verify", "--quiet", ref); err != nil {
			return fmt.Errorf("revision %s is not available locally; run 'japp refresh' to fetch it", ref)
		}
	}

	diff, err := r.client.Diff(from, to)
	if err != nil {
		return fmt.Errorf("diff %s and %s: %w", from, to, err)
	}
	if strings.TrimSpace(diff) == "" {
		fmt.Fprintln(a.stdout, "No differences.")
		return nil
	}
	return a.pageDiff(diff)
}

func (a *app) pageDiff(diff string) error {
	out, isFile := a.stdout.(*os.File)
	if isFile && isTerminal(out) {
		cmd := pagerCommand()
		if cmd != nil {
			cmd.Stdin = strings.NewReader(diff)
			cmd.Stdout = a.stdout
			cmd.Stderr = a.stderr
			if err := cmd.Run(); err == nil {
				return nil
			}
			// A pager failure should not hide the diff; fall through.
		}
	}
	_, err := io.WriteString(a.stdout, diff)
	if err != nil {
		return fmt.Errorf("write diff: %w", err)
	}
	if !strings.HasSuffix(diff, "\n") {
		fmt.Fprintln(a.stdout)
	}
	return nil
}

func pagerCommand() *exec.Cmd {
	if pager := strings.TrimSpace(os.Getenv("PAGER")); pager != "" {
		fields := strings.Fields(pager)
		if path, err := exec.LookPath(fields[0]); err == nil {
			return exec.Command(path, fields[1:]...)
		}
		return nil
	}
	if path, err := exec.LookPath("less"); err == nil {
		return exec.Command(path, "-R")
	}
	return nil
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

func (a *app) cmdRefresh() error {
	r, err := a.repoOrErr()
	if err != nil {
		return err
	}
	if err := r.client.Fetch("origin"); err != nil {
		return fmt.Errorf("fetch from origin (check your network connection): %w", err)
	}
	fmt.Fprintln(a.stdout, "Fetched the latest exercise branches from origin.")
	return nil
}

func (a *app) cmdDone(command string, args []string) error {
	id, err := singleArg(args, command+" <id>")
	if err != nil {
		return err
	}
	id, err = normalizeID(id)
	if err != nil {
		return err
	}
	done := command == "done"
	a.state.SetDone(id, done)
	if err := a.state.Save(); err != nil {
		return fmt.Errorf("save progress: %w", err)
	}
	if done {
		fmt.Fprintf(a.stdout, "Marked %s as done.\n", id)
	} else {
		fmt.Fprintf(a.stdout, "Marked %s as not done.\n", id)
	}
	return nil
}

func (a *app) cmdStatus() error {
	r, err := a.repoOrErr()
	if err != nil {
		return err
	}
	branch, err := r.client.CurrentBranch()
	if err != nil {
		return fmt.Errorf("read current branch: %w", err)
	}
	dirty, err := r.client.DirtyFiles()
	if err != nil {
		return fmt.Errorf("check working tree: %w", err)
	}

	fmt.Fprintf(a.stdout, "repository: %s\n", r.path)
	fmt.Fprintf(a.stdout, "branch: %s\n", branch)
	if len(dirty) == 0 {
		fmt.Fprintln(a.stdout, "working tree: clean")
	} else {
		fmt.Fprintf(a.stdout, "working tree: %d uncommitted file(s)\n", len(dirty))
		for _, file := range dirty {
			fmt.Fprintf(a.stdout, "  %s\n", file)
		}
	}
	if ref, ok := a.state.StashRef(branch); ok {
		short := ref
		if len(short) > 8 {
			short = short[:8]
		}
		fmt.Fprintf(a.stdout, "stash: saved for this branch (%s)\n", short)
	}
	return nil
}
