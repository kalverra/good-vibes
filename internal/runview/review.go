package runview

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Review is the newest reviewer verdict found in the run folder.
type Review struct {
	File     string
	Path     string
	Reviewer string
	Verdict  string
	Approved bool
	// Intent summarizes what the change does and whether it matches the design.
	Intent string
	// Good names patterns or decisions worth keeping.
	Good []string
	// Issues counts the findings the worker must fix.
	Issues int
	// Broken is set when the file has no readable verdict.
	Broken bool
}

// reviewIndex is one read of a run folder, newest first. A view asks it for
// every phase's verdict instead of scanning the folder again per phase.
type reviewIndex struct {
	files []reviewFile
}

// reviewFile is one verdict-shaped file in the run folder.
type reviewFile struct {
	name    string
	path    string
	modTime time.Time
}

// newReviewIndex reads a run folder once. A missing folder is an empty index.
func newReviewIndex(dir string) *reviewIndex {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return &reviewIndex{}
	}
	index := &reviewIndex{files: make([]reviewFile, 0, len(entries))}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		index.files = append(index.files, reviewFile{
			name:    entry.Name(),
			path:    filepath.Join(dir, entry.Name()),
			modTime: info.ModTime(),
		})
	}
	sort.Slice(index.files, func(i, j int) bool {
		if index.files[i].modTime.Equal(index.files[j].modTime) {
			ri, rj := finalReviewRound(index.files[i].name), finalReviewRound(index.files[j].name)
			if ri > 0 && rj > 0 && ri != rj {
				return ri > rj
			}
			return index.files[i].name > index.files[j].name
		}
		return index.files[i].modTime.After(index.files[j].modTime)
	})
	return index
}

// finalReviewRound reads the run-wide review number from a final verdict name,
// final-review-r<k>-<n>.md. A legacy name has no number and returns 0.
func finalReviewRound(name string) int {
	rest, ok := strings.CutPrefix(name, "final-review-r")
	if !ok {
		return 0
	}
	digits, _, ok := strings.Cut(rest, "-")
	if !ok {
		return 0
	}
	round, err := strconv.Atoi(digits)
	if err != nil || round <= 0 {
		return 0
	}
	return round
}

// newest returns the name and path of the newest file that matches.
func (i *reviewIndex) newest(match func(string) bool) (string, string) {
	if i == nil {
		return "", ""
	}
	for _, file := range i.files {
		if match(file.name) {
			return file.name, file.path
		}
	}
	return "", ""
}

// review parses the newest reviewer verdict in the run folder.
func (i *reviewIndex) review() *Review {
	name, path := i.newest(func(name string) bool {
		return (strings.HasPrefix(name, "review-") || strings.HasPrefix(name, "handoff-")) &&
			strings.HasSuffix(name, ".md")
	})
	return parseReview(name, path)
}

// finalReview parses the newest whole-change final verdict in the run folder.
// A doc re-ask file, final-review-r<k>-<n>-docs.md, is not a verdict and never
// counts as one.
func (i *reviewIndex) finalReview() *Review {
	name, path := i.newest(func(name string) bool {
		return strings.HasPrefix(name, "final-review-") &&
			strings.HasSuffix(name, ".md") &&
			!strings.HasSuffix(name, "-docs.md")
	})
	return parseReview(name, path)
}

// laneReview parses the newest review or handoff verdict for one phase.
// Review files are named review-t<task>-a<attempt>-<reviewer>.md or
// review-p<phase>-a<attempt>-<reviewer>.md, and handoff reviews are named
// handoff-p<phase>-<reviewer>.md, so the phase prefix picks a lane's own
// verdict out of a shared run folder.
func (i *reviewIndex) laneReview(phase int) *Review {
	if phase <= 0 {
		return nil
	}
	reviewPrefix := fmt.Sprintf("review-p%d-", phase)
	handoffPrefix := fmt.Sprintf("handoff-p%d-", phase)
	name, path := i.newest(func(name string) bool {
		return (strings.HasPrefix(name, reviewPrefix) || strings.HasPrefix(name, handoffPrefix)) &&
			strings.HasSuffix(name, ".md")
	})
	return parseReview(name, path)
}

// phaseReview parses the newest verdict for one phase. It matches phase
// reviews, handoff reviews, and task reviews whose global task number belongs
// to the phase, so a sequential run can count its reviews per phase.
func (i *reviewIndex) phaseReview(phase int, tasks []int) *Review {
	if phase <= 0 {
		return nil
	}
	prefixes := []string{
		fmt.Sprintf("review-p%d-", phase),
		fmt.Sprintf("handoff-p%d-", phase),
	}
	for _, task := range tasks {
		prefixes = append(prefixes, fmt.Sprintf("review-t%d-", task))
	}
	name, path := i.newest(func(name string) bool {
		if !strings.HasSuffix(name, ".md") {
			return false
		}
		for _, prefix := range prefixes {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
		return false
	})
	return parseReview(name, path)
}

// parseReview reads one verdict file. A missing file has no review, and an
// unreadable verdict marks the review broken instead of failing the load.
func parseReview(name, path string) *Review {
	if path == "" {
		return nil
	}
	verdict, err := orchestrate.ParseVerdict(path, "")
	review := &Review{File: name, Path: path}
	if err != nil {
		review.Broken = true
		return review
	}
	review.Reviewer = verdict.Reviewer
	review.Verdict = verdictWord(verdict)
	review.Approved = verdict.Approved
	review.Intent = verdict.Intent
	review.Good = verdict.Good
	review.Issues = len(verdict.Issues)
	return review
}

// verdictWord names the verdict the way reviewers write it in front matter.
func verdictWord(verdict orchestrate.Verdict) string {
	if verdict.Approved {
		return "approve"
	}
	return "changes"
}
