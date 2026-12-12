package exercises

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseExerciseBranch(t *testing.T) {
	tests := []struct {
		name    string
		ref     string
		want    Exercise
		wantErr bool
	}{
		{
			name: "short form",
			ref:  "exe/oo-08",
			want: Exercise{ID: "oo-08", Topic: "oo", Number: 8},
		},
		{
			name: "full ref",
			ref:  "refs/heads/exe/arrays-05",
			want: Exercise{ID: "arrays-05", Topic: "arrays", Number: 5},
		},
		{
			name: "topic with dashes",
			ref:  "exe/inner-classes-03",
			want: Exercise{ID: "inner-classes-03", Topic: "inner-classes", Number: 3},
		},
		{
			name: "exam",
			ref:  "exe/exams/wds125-java-2",
			want: Exercise{ID: "exams/wds125-java-2", Topic: "exams"},
		},
		{name: "missing prefix", ref: "sol/oo-08", wantErr: true},
		{name: "no suffix", ref: "exe/oo", wantErr: true},
		{name: "empty", ref: "exe/", wantErr: true},
		{name: "non numeric", ref: "exe/oo-abc", wantErr: true},
		{name: "empty topic", ref: "exe/-01", wantErr: true},
		{name: "empty exam name", ref: "exe/exams/", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseExerciseBranch(tt.ref)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseExerciseBranch(%q) = %+v, want error", tt.ref, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseExerciseBranch(%q): %v", tt.ref, err)
			}
			if got != tt.want {
				t.Errorf("ParseExerciseBranch(%q) = %+v, want %+v", tt.ref, got, tt.want)
			}
		})
	}
}

func TestBuildGroupsSortsAndPairs(t *testing.T) {
	exercises := []string{
		"exe/oo-10",
		"exe/oo-02",
		"exe/arrays-02",
		"exe/arrays-01",
		"exe/inner-classes-03",
		"exe/exams/wds125-java-2",
		"exe/exams/abcd-java-1",
		"exe/broken",
	}
	solutions := []string{
		"sol/oo-02",
		"sol/arrays-01",
		"sol/inner-classes-03",
		"sol/exams/wds125-java-2",
		"sol/has-no-exercise-01",
	}

	topics := Build(exercises, solutions)

	var slugs []string
	for _, topic := range topics {
		slugs = append(slugs, topic.Slug)
	}
	wantSlugs := []string{"arrays", "exams", "inner-classes", "oo"}
	if len(slugs) != len(wantSlugs) {
		t.Fatalf("topics = %v, want %v", slugs, wantSlugs)
	}
	for i := range wantSlugs {
		if slugs[i] != wantSlugs[i] {
			t.Fatalf("topics = %v, want %v", slugs, wantSlugs)
		}
	}

	if got := Count(topics); got != 7 {
		t.Errorf("Count = %d, want 7 (malformed branch should be ignored)", got)
	}

	arrays := topics[0]
	if got := []string{arrays.Exercises[0].ID, arrays.Exercises[1].ID}; got[0] != "arrays-01" || got[1] != "arrays-02" {
		t.Errorf("arrays order = %v, want [arrays-01 arrays-02]", got)
	}
	if !arrays.Exercises[0].HasSolution || arrays.Exercises[1].HasSolution {
		t.Errorf("solution pairing wrong: %+v", arrays.Exercises)
	}

	oo := topics[3]
	if oo.Exercises[0].ID != "oo-02" || oo.Exercises[1].ID != "oo-10" {
		t.Errorf("oo order = %v, want numeric [oo-02 oo-10]", oo.Exercises)
	}

	exams := topics[1]
	if exams.Name != "Exams" {
		t.Errorf("exam group name = %q, want Exams", exams.Name)
	}
	if got := []string{exams.Exercises[0].Name(), exams.Exercises[1].Name()}; got[0] != "abcd-java-1" || got[1] != "wds125-java-2" {
		t.Errorf("exam order = %v, want alphabetical names", got)
	}
	if !exams.Exercises[1].HasSolution || exams.Exercises[0].HasSolution {
		t.Errorf("exam solution pairing wrong: %+v", exams.Exercises)
	}

	if ex, ok := Find(topics, "inner-classes-03"); !ok || ex.Topic != "inner-classes" || !ex.HasSolution {
		t.Errorf("Find(inner-classes-03) = %+v, %v", ex, ok)
	}
	if _, ok := Find(topics, "missing-01"); ok {
		t.Error("Find returned an exercise that does not exist")
	}
}

func TestHumanize(t *testing.T) {
	tests := map[string]string{
		"oo":             "OO",
		"class-diagrams": "Class Diagrams",
		"stream-api":     "Stream API",
		"exams":          "Exams",
	}
	for slug, want := range tests {
		if got := Humanize(slug); got != want {
			t.Errorf("Humanize(%q) = %q, want %q", slug, got, want)
		}
	}
}

// TestRealRepositoryDiscovery reads the branches of the real exercise repo.
// It skips when the checkout or the network is unavailable.
func TestRealRepositoryDiscovery(t *testing.T) {
	repo := filepath.Join("..", "..", "..", "jappuccini", "exercises")
	if _, err := os.Stat(repo); err != nil {
		t.Skipf("real exercise checkout not available: %v", err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	exeOut, err := exec.CommandContext(ctx, "git", "-C", repo, "ls-remote", "--heads", "origin", "refs/heads/exe/*").Output()
	if err != nil {
		t.Skipf("cannot reach exercise remote: %v", err)
	}
	solOut, err := exec.CommandContext(ctx, "git", "-C", repo, "ls-remote", "--heads", "origin", "refs/heads/sol/*").Output()
	if err != nil {
		t.Skipf("cannot reach exercise remote: %v", err)
	}

	topics := Build(parseLines(string(exeOut)), parseLines(string(solOut)))
	if Count(topics) < 70 {
		t.Fatalf("only %d exercises discovered from the real repo", Count(topics))
	}
	for _, id := range []string{"oo-08", "arrays-05", "class-diagrams-01", "exams/wds125-java-2"} {
		ex, ok := Find(topics, id)
		if !ok {
			t.Errorf("real repo is missing %q", id)
			continue
		}
		if !ex.HasSolution {
			t.Errorf("real repo has no solution branch for %q", id)
		}
	}
}

func parseLines(out string) []string {
	var refs []string
	for _, line := range strings.Split(out, "\n") {
		if _, ref, ok := strings.Cut(line, "\t"); ok {
			refs = append(refs, ref)
		}
	}
	return refs
}
