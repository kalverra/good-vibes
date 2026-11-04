package runview

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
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
	Blockers int
	Nits     int
	// Broken is set when the file has no readable verdict.
	Broken bool
}

// loadReview parses the newest reviewer verdict in the run folder.
func loadReview(runDir string) *Review {
	name, path := newest(runDir, func(name string) bool {
		return (strings.HasPrefix(name, "review-") || strings.HasPrefix(name, "handoff-")) &&
			strings.HasSuffix(name, ".md")
	})
	return parseReview(name, path)
}

// loadLaneReview parses the newest review or handoff verdict for one phase.
// Review files are named review-p<phase>-t<task>-r<round>-<reviewer>.md or
// review-p<phase>-r<round>-<reviewer>.md, and handoff reviews are named
// handoff-p<phase>-r<round>-<reviewer>.md, so the phase prefix picks a lane's
// own verdict out of a shared run folder.
func loadLaneReview(runDir string, phase int) *Review {
	if phase <= 0 {
		return nil
	}
	reviewPrefix := fmt.Sprintf("review-p%d-", phase)
	handoffPrefix := fmt.Sprintf("handoff-p%d-", phase)
	name, path := newest(runDir, func(name string) bool {
		return (strings.HasPrefix(name, reviewPrefix) || strings.HasPrefix(name, handoffPrefix)) &&
			strings.HasSuffix(name, ".md")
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
	review.Blockers = len(verdict.Blockers)
	review.Nits = len(verdict.Nits)
	return review
}

// verdictWord names the verdict the way reviewers write it in front matter.
func verdictWord(verdict orchestrate.Verdict) string {
	if verdict.Approved {
		return "approve"
	}
	return "changes"
}

// newest returns the name and path of the newest file in dir that matches. It
// walks only the top level; a missing folder has no files.
func newest(dir string, match func(string) bool) (string, string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", ""
	}
	type candidate struct {
		name    string
		path    string
		modTime time.Time
	}
	var found []candidate
	for _, entry := range entries {
		if entry.IsDir() || !match(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		found = append(found, candidate{
			name:    entry.Name(),
			path:    filepath.Join(dir, entry.Name()),
			modTime: info.ModTime(),
		})
	}
	if len(found) == 0 {
		return "", ""
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].modTime.Equal(found[j].modTime) {
			return found[i].name > found[j].name
		}
		return found[i].modTime.After(found[j].modTime)
	})
	return found[0].name, found[0].path
}
