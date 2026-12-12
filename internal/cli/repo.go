package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/jappuccini/japp/internal/config"
	"github.com/jappuccini/japp/internal/exercises"
	"github.com/jappuccini/japp/internal/git"
)

// repo is a local clone of the exercise repository.
type repo struct {
	path   string
	client *git.Client
}

// resolveRepo finds the clone to use:
//  1. the current directory, when it is inside an exercise clone,
//  2. the path remembered in config.
func resolveRepo(cfg *config.Config) (*repo, error) {
	var candidates []string
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, wd)
	}
	if cfg.ClonePath != "" {
		candidates = append(candidates, cfg.ClonePath)
	}

	for _, candidate := range candidates {
		client := git.New(candidate)
		if !client.IsRepository() {
			continue
		}
		top, err := client.TopLevel()
		if err != nil {
			continue
		}
		topClient := git.New(top)
		url, err := topClient.RemoteURL("origin")
		if err != nil || !isExerciseRemote(url, cfg.RepoURL) {
			continue
		}
		return &repo{path: top, client: topClient}, nil
	}

	path := cfg.ClonePath
	if path == "" {
		path = config.DefaultClonePath()
	}
	return nil, fmt.Errorf("no exercise repository found (checked the current directory and %s); run 'japp clone' first", path)
}

func isExerciseRemote(url, configured string) bool {
	if strings.Contains(url, "java-exercises") {
		return true
	}
	normalize := func(s string) string {
		s = strings.TrimSpace(s)
		s = strings.TrimSuffix(s, "/")
		s = strings.TrimSuffix(s, ".git")
		return s
	}
	return configured != "" && normalize(url) == normalize(configured)
}

// Topics discovers the current exercise branches from the remote.
func (r *repo) Topics() ([]exercises.Topic, error) {
	exeRefs, err := r.client.LSRemoteHeads("origin", "refs/heads/exe/*")
	if err != nil {
		return nil, fmt.Errorf("read exercise branches from origin (check your network connection): %w", err)
	}
	solRefs, err := r.client.LSRemoteHeads("origin", "refs/heads/sol/*")
	if err != nil {
		return nil, fmt.Errorf("read solution branches from origin (check your network connection): %w", err)
	}
	return exercises.Build(exeRefs, solRefs), nil
}

func (a *app) repoOrErr() (*repo, error) {
	if a.repo != nil {
		return a.repo, nil
	}
	r, err := resolveRepo(a.cfg)
	if err != nil {
		return nil, err
	}
	a.repo = r
	return r, nil
}

// normalizeID validates an exercise id from the command line.
func normalizeID(id string) (string, error) {
	id = trimPrefixFold(id, exercises.ExercisePrefix)
	ex, err := exercises.ParseExerciseBranch(exercises.ExercisePrefix + id)
	if err != nil {
		return "", fmt.Errorf("invalid exercise id %q (expected something like oo-08): %w", id, err)
	}
	return ex.ID, nil
}
