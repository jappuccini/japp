// Package cli implements japp's command line interface and wires the
// interactive UI together with the git, config and state layers.
package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/git"
	"github.com/jappuccini/japp/internal/state"
)

// Version is shown by "japp version".
const Version = "0.1.0"

// app carries the loaded configuration and state for one invocation.
type app struct {
	cfg    *config.Config
	state  *state.State
	repo   *repo
	stdout io.Writer
	stderr io.Writer
}

// Run executes a japp command and returns a process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	a := &app{stdout: stdout, stderr: stderr}

	if len(args) > 0 {
		switch args[0] {
		case "help", "-h", "--help":
			printHelp(stdout)
			return 0
		case "version", "-v", "--version":
			fmt.Fprintf(stdout, "japp %s\n", Version)
			return 0
		}
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "japp: %v\n", err)
		return 1
	}
	a.cfg = cfg

	st, err := state.Load()
	if err != nil {
		fmt.Fprintf(stderr, "japp: %v\n", err)
		return 1
	}
	a.state = st

	command := ""
	if len(args) > 0 {
		command = args[0]
		args = args[1:]
	}

	if command == "clone" {
		if err := a.ensureGit(); err != nil {
			fmt.Fprintf(stderr, "japp: %v\n", err)
			return 1
		}
		if err := a.cmdClone(args); err != nil {
			return a.fail(err)
		}
		return 0
	}

	if command != "done" && command != "reset" {
		if err := a.ensureGit(); err != nil {
			fmt.Fprintf(stderr, "japp: %v\n", err)
			return 1
		}
	}

	switch command {
	case "":
		if err := launchInteractive(a); err != nil {
			return a.fail(err)
		}
	case "list":
		if err := a.cmdList(); err != nil {
			return a.fail(err)
		}
	case "checkout":
		if err := a.cmdCheckout(args); err != nil {
			return a.fail(err)
		}
	case "solution":
		if err := a.cmdSolution(args); err != nil {
			return a.fail(err)
		}
	case "diff":
		if err := a.cmdDiff(args); err != nil {
			return a.fail(err)
		}
	case "refresh":
		if err := a.cmdRefresh(); err != nil {
			return a.fail(err)
		}
	case "done", "reset":
		if err := a.cmdDone(command, args); err != nil {
			return a.fail(err)
		}
	case "status":
		if err := a.cmdStatus(); err != nil {
			return a.fail(err)
		}
	default:
		fmt.Fprintf(stderr, "japp: unknown command %q\nRun 'japp help' for usage.\n", command)
		return 1
	}
	return 0
}

func (a *app) fail(err error) int {
	fmt.Fprintf(a.stderr, "japp: %v\n", err)
	return 1
}

func (a *app) ensureGit() error {
	if err := git.CheckAvailable(); err != nil {
		return fmt.Errorf("%w — install git from https://git-scm.com/downloads", err)
	}
	return nil
}

func singleArg(args []string, usage string) (string, error) {
	if len(args) != 1 {
		return "", fmt.Errorf("usage: japp %s", usage)
	}
	return args[0], nil
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `japp — Java exercise helper

Usage:
  japp                     launch the interactive UI
  japp list                list topics and exercises
  japp checkout <id>       check out an exercise   (e.g. japp checkout oo-08)
  japp solution <id>       check out the solution
  japp diff <id>           show exercise vs solution diff
  japp diff <id> --mine    show your work vs solution
  japp clone               clone the exercises repository (optionally: japp clone <path>)
  japp refresh             fetch the latest exercise branches
  japp done <id>           mark an exercise as done
  japp reset <id>          unmark an exercise
  japp status              show the current branch and dirty state
  japp version             print the version

Exercise ids are branch suffixes such as oo-08 or exams/wds125-java-2.
`)
}

func trimPrefixFold(s, prefix string) string {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):]
	}
	return s
}
