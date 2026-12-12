// Package git is a small wrapper around the system git command line tool.
//
// japp deliberately shells out to git instead of linking a git library: the
// student already needs git, and the real command behaves exactly like the
// documentation they may encounter elsewhere.
package git

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// ErrGitNotFound is returned when the git executable cannot be found.
var ErrGitNotFound = errors.New("git is not installed or not on PATH")

// Error describes a failed git invocation. It keeps git's stderr so callers
// can show a useful message instead of a bare "exit status 1".
type Error struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	cmd := "git " + strings.Join(e.Args, " ")
	if e.Stderr != "" {
		return fmt.Sprintf("%s: %s", cmd, e.Stderr)
	}
	return fmt.Sprintf("%s: %v", cmd, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

// Client runs git commands in a fixed working directory.
type Client struct {
	Dir string
}

// New returns a client operating in dir.
func New(dir string) *Client {
	return &Client{Dir: dir}
}

// CheckAvailable reports whether git can be executed.
func CheckAvailable() error {
	if _, err := exec.LookPath("git"); err != nil {
		return ErrGitNotFound
	}
	return nil
}

func (c *Client) command(args ...string) *exec.Cmd {
	cmd := exec.Command("git", args...)
	cmd.Dir = c.Dir
	return cmd
}

func (c *Client) output(args ...string) (string, error) {
	cmd := c.command(args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return "", ErrGitNotFound
		}
		return "", &Error{Args: args, Stderr: strings.TrimSpace(stderr.String()), Err: err}
	}
	return stdout.String(), nil
}

// Output runs git and returns trimmed stdout.
func (c *Client) Output(args ...string) (string, error) {
	out, err := c.output(args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Run runs git and discards stdout.
func (c *Client) Run(args ...string) error {
	_, err := c.output(args...)
	return err
}

// Clone clones url into dir.
func Clone(url, dir string) error {
	if err := CheckAvailable(); err != nil {
		return err
	}
	cmd := exec.Command("git", "clone", "--quiet", url, dir)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			return ErrGitNotFound
		}
		return &Error{Args: []string{"clone", url, dir}, Stderr: strings.TrimSpace(stderr.String()), Err: err}
	}
	return nil
}

// IsRepository reports whether the client directory is inside a git work tree.
func (c *Client) IsRepository() bool {
	_, err := c.Output("rev-parse", "--is-inside-work-tree")
	return err == nil
}

// TopLevel returns the root of the work tree containing the client directory.
func (c *Client) TopLevel() (string, error) {
	return c.Output("rev-parse", "--show-toplevel")
}

// RemoteURL returns the configured URL for a remote.
func (c *Client) RemoteURL(remote string) (string, error) {
	return c.Output("remote", "get-url", remote)
}

// LSRemoteHeads lists remote heads matching pattern and returns their short
// names, for example "exe/oo-08".
func (c *Client) LSRemoteHeads(remote, pattern string) ([]string, error) {
	out, err := c.Output("ls-remote", "--heads", remote, pattern)
	if err != nil {
		return nil, err
	}
	return ParseLSRemoteRefs(out), nil
}

// ParseLSRemoteRefs extracts short branch names from ls-remote output.
func ParseLSRemoteRefs(out string) []string {
	var refs []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		_, ref, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		ref = strings.TrimPrefix(ref, "refs/heads/")
		if ref != "" {
			refs = append(refs, ref)
		}
	}
	return refs
}

// Fetch updates remote-tracking branches.
func (c *Client) Fetch(remote string) error {
	return c.Run("fetch", "--prune", remote)
}

// Switch checks out branch, creating a local tracking branch if needed.
func (c *Client) Switch(branch string) error {
	err := c.Run("switch", branch)
	if err == nil {
		return nil
	}
	// The branch may have been added to the remote since the last fetch. A
	// fetch plus retry makes switching from a stale clone "just work".
	if fetchErr := c.Fetch("origin"); fetchErr != nil {
		return err
	}
	return c.Run("switch", branch)
}

// CurrentBranch returns the checked out branch name.
func (c *Client) CurrentBranch() (string, error) {
	branch, err := c.Output("rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return "", err
	}
	if branch == "HEAD" {
		return "detached HEAD", nil
	}
	return branch, nil
}

// DirtyFiles returns paths reported by git status, including untracked files.
func (c *Client) DirtyFiles() ([]string, error) {
	out, err := c.Output("status", "--porcelain")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 {
			continue
		}
		path := strings.TrimSpace(line[3:])
		// Renames are shown as "old -> new"; report the new path.
		if _, after, ok := strings.Cut(path, " -> "); ok {
			path = after
		}
		files = append(files, path)
	}
	return files, nil
}

// CommitAll stages every change and creates a commit.
func (c *Client) CommitAll(message string) error {
	if err := c.Run("add", "--all"); err != nil {
		return err
	}
	return c.Run("commit", "--quiet", "--message", message)
}

// StashPush saves the working tree, including untracked files, and returns the
// commit id of the stash.
func (c *Client) StashPush(message string) (string, error) {
	if err := c.Run("stash", "push", "--include-untracked", "--message", message); err != nil {
		return "", err
	}
	return c.Output("rev-parse", "refs/stash")
}

// StashApply applies a stash commit and drops it when possible.
func (c *Client) StashApply(ref string) error {
	if err := c.Run("stash", "apply", ref); err != nil {
		return err
	}
	// Dropping is best effort: some git versions dislike dropping by SHA, and
	// leaving the stash behind is harmless.
	_ = c.Run("stash", "drop", ref)
	return nil
}

// DiscardChanges throws away tracked and untracked changes in the work tree.
func (c *Client) DiscardChanges() error {
	if err := c.Run("reset", "--hard", "HEAD"); err != nil {
		return err
	}
	return c.Run("clean", "-fd")
}

// Diff returns a colorized diff between two revisions.
func (c *Client) Diff(from, to string) (string, error) {
	return c.output("diff", "--color=always", "--no-ext-diff", from, to)
}
