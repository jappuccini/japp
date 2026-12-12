// Package exercises turns remote branch names into the exercise list shown by
// japp.
//
// Exercises live on exe/<topic>-NN branches and solutions on the matching
// sol/<topic>-NN branches. Exam exercises use exe/exams/<name> and
// sol/exams/<name>.
package exercises

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	// ExercisePrefix is the branch namespace for exercise scaffolds.
	ExercisePrefix = "exe/"
	// SolutionPrefix is the branch namespace for solutions.
	SolutionPrefix = "sol/"
	// ExamsTopic is the special topic used for exam exercises.
	ExamsTopic = "exams"
)

// Exercise is one scaffold branch on the remote.
type Exercise struct {
	// ID is the branch suffix below exe/, for example "oo-08" or
	// "exams/wds125-java-2".
	ID string
	// Topic is the group the exercise belongs to, for example "oo".
	Topic string
	// Number is the lecture exercise number. It is zero for exams.
	Number int
	// HasSolution reports whether a matching sol/ branch exists.
	HasSolution bool
}

// Branch is the exercise branch name, for example "exe/oo-08".
func (e Exercise) Branch() string { return ExercisePrefix + e.ID }

// SolutionBranch is the solution branch name for this exercise.
func (e Exercise) SolutionBranch() string { return SolutionPrefix + e.ID }

// Name is the part of the id shown inside a topic group.
func (e Exercise) Name() string {
	if e.Topic == ExamsTopic {
		return strings.TrimPrefix(e.ID, ExamsTopic+"/")
	}
	return e.ID
}

// Topic is an alphabetical group of exercises.
type Topic struct {
	Slug      string
	Name      string
	Exercises []Exercise
}

// ParseExerciseBranch parses an exercise branch name. It accepts both the
// short form ("exe/oo-08") and the full ref form
// ("refs/heads/exe/oo-08").
func ParseExerciseBranch(ref string) (Exercise, error) {
	suffix, ok := strings.CutPrefix(strings.TrimPrefix(ref, "refs/heads/"), ExercisePrefix)
	if !ok || suffix == "" {
		return Exercise{}, fmt.Errorf("not an exercise branch: %q", ref)
	}

	if name, ok := strings.CutPrefix(suffix, ExamsTopic+"/"); ok {
		if name == "" {
			return Exercise{}, fmt.Errorf("exam exercise has no name: %q", ref)
		}
		return Exercise{ID: suffix, Topic: ExamsTopic}, nil
	}

	idx := strings.LastIndex(suffix, "-")
	if idx <= 0 || idx == len(suffix)-1 {
		return Exercise{}, fmt.Errorf("exercise branch needs a -NN suffix: %q", ref)
	}
	topic, numberPart := suffix[:idx], suffix[idx+1:]
	if !isDigits(numberPart) {
		return Exercise{}, fmt.Errorf("exercise number is not numeric: %q", ref)
	}
	number, err := strconv.Atoi(numberPart)
	if err != nil {
		return Exercise{}, fmt.Errorf("exercise number is not numeric: %q", ref)
	}
	return Exercise{ID: suffix, Topic: topic, Number: number}, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Build pairs exercise branches with solution branches and groups the result
// by topic. Malformed exercise branches are ignored so a stray branch on the
// remote cannot break the tool.
func Build(exerciseRefs, solutionRefs []string) []Topic {
	solutions := make(map[string]bool, len(solutionRefs))
	for _, ref := range solutionRefs {
		suffix, ok := strings.CutPrefix(strings.TrimPrefix(ref, "refs/heads/"), SolutionPrefix)
		if ok && suffix != "" {
			solutions[suffix] = true
		}
	}

	byID := make(map[string]Exercise)
	for _, ref := range exerciseRefs {
		ex, err := ParseExerciseBranch(ref)
		if err != nil {
			continue
		}
		ex.HasSolution = solutions[ex.ID]
		byID[ex.ID] = ex
	}

	groups := make(map[string]*Topic)
	for _, ex := range byID {
		topic, ok := groups[ex.Topic]
		if !ok {
			topic = &Topic{Slug: ex.Topic, Name: Humanize(ex.Topic)}
			groups[ex.Topic] = topic
		}
		topic.Exercises = append(topic.Exercises, ex)
	}

	topics := make([]Topic, 0, len(groups))
	for _, topic := range groups {
		sortExercises(topic.Exercises)
		topics = append(topics, *topic)
	}
	sort.Slice(topics, func(i, j int) bool { return topics[i].Slug < topics[j].Slug })
	return topics
}

func sortExercises(list []Exercise) {
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Topic == ExamsTopic {
			return a.Name() < b.Name()
		}
		if a.Number != b.Number {
			return a.Number < b.Number
		}
		return a.ID < b.ID
	})
}

var acronyms = map[string]string{
	"api": "API",
	"io":  "I/O",
	"oo":  "OO",
	"uml": "UML",
}

// Humanize converts a topic slug to a display name, for example
// "class-diagrams" becomes "Class Diagrams".
func Humanize(slug string) string {
	parts := strings.Split(slug, "-")
	for i, part := range parts {
		if display, ok := acronyms[strings.ToLower(part)]; ok {
			parts[i] = display
			continue
		}
		if part == "" {
			continue
		}
		parts[i] = strings.ToUpper(part[:1]) + part[1:]
	}
	return strings.Join(parts, " ")
}

// Find returns the exercise with the given id.
func Find(topics []Topic, id string) (Exercise, bool) {
	for _, topic := range topics {
		for _, ex := range topic.Exercises {
			if ex.ID == id {
				return ex, true
			}
		}
	}
	return Exercise{}, false
}

// Count returns the number of exercises across all topics.
func Count(topics []Topic) int {
	n := 0
	for _, topic := range topics {
		n += len(topic.Exercises)
	}
	return n
}
