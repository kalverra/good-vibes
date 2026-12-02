package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/provenance"
)

const (
	whyLabelWidth  = 9
	whyLineWidth   = 100
	whyFetchWindow = 50
)

var whyTrailerLineRe = regexp.MustCompile(
	`^(?:[-*+]|[0-9]+[.)])?[ \t]*(?:` +
		provenance.KeyChange + `|` + provenance.KeyADR + `|` + provenance.KeyPhase + `|` +
		provenance.KeyTask + `|` + provenance.KeyTicket + `):[ \t]`,
)

// whyResult is everything docs why learned about one line.
type whyResult struct {
	Path       string
	Line       int
	Commit     whyCommit
	Changes    []string
	Tasks      []whyTask
	ADRs       []whyADR
	Design     *whyDesign
	Fallback   *docs.LookupResult
	ReplacedBy map[string][]*docs.Doc
	Fetch      *whyFetch
}

// whyFetch records what --fetch tried, so the answer can name the task commit
// it reached or the reason the offline answer still stands.
type whyFetch struct {
	PR     int
	Remote string
	Commit string // FETCH_HEAD
	Task   string // task commit the line resolved to
	Reason string // why the offline answer stands
}

type whyCommit struct {
	Hash    string
	Subject string
	Why     string
}

type whyTask struct {
	Number int
	Text   string
}

type whyADR struct {
	ID         string
	Path       string
	Summary    string
	ReplacedBy []string
}

type whyDesign struct {
	Commit string
	Path   string
}

type whyJSONOutput struct {
	Path     string            `json:"path"`
	Line     int               `json:"line"`
	Commit   whyJSONCommit     `json:"commit"`
	Changes  []string          `json:"changes"`
	Tasks    []whyJSONTask     `json:"tasks"`
	ADRs     []whyJSONADR      `json:"adrs"`
	Design   *whyJSONDesign    `json:"design,omitempty"`
	Fallback *lookupJSONOutput `json:"fallback,omitempty"`
	Fetch    *whyJSONFetch     `json:"fetch,omitempty"`
}

type whyJSONCommit struct {
	Hash    string `json:"hash"`
	Short   string `json:"short"`
	Subject string `json:"subject"`
	Why     string `json:"why"`
}

type whyJSONTask struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

type whyJSONADR struct {
	ID         string   `json:"id"`
	Path       string   `json:"path"`
	Summary    string   `json:"summary"`
	ReplacedBy []string `json:"replaced_by,omitempty"`
}

type whyJSONDesign struct {
	Commit string `json:"commit"`
	Path   string `json:"path"`
}

type whyJSONFetch struct {
	PR     int    `json:"pr"`
	Remote string `json:"remote"`
	Commit string `json:"commit,omitempty"`
	Task   string `json:"task,omitempty"`
	Reason string `json:"reason,omitempty"`
}

func (c *command) docsWhyCmd() *cobra.Command {
	var asJSON, fetch bool
	var remote string
	cmd := &cobra.Command{
		Use:   "why <path>:<line>",
		Short: "Explain the commit and change behind a line",
		Long: "Blames one line at HEAD and prints the commit, its body, and the\n" +
			"provenance trailers that link it to a change, task, and ADR. A design\n" +
			"line appears when the blamed commit or its first parent still holds the\n" +
			"change folder. A commit with no change or ADR trailers falls back to the\n" +
			"docs for matches for that path. With --fetch, a squash commit whose\n" +
			"subject names a pull request is followed to the task commit behind it.\n" +
			"On a miss or fetch error the answer says why and prints the offline one.",
		Example: `good-vibes docs why internal/gitx/history.go:51
good-vibes docs why internal/gitx/history.go:51 --fetch --remote origin
good-vibes docs why internal/gitx/history.go:51 --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			relPath, line, err := parseWhyTarget(args[0])
			if err != nil {
				return err
			}
			tree, loaded, dir, err := c.docsTree()
			if err != nil {
				return err
			}
			resolved, err := resolveProjectPaths(dir, []string{relPath})
			if err != nil {
				return err
			}
			relPath = resolved[0]

			scan, err := tree.Scan()
			if err != nil {
				return err
			}
			for _, broken := range scan.Broken {
				writef(c.app.Stderr, "warning: %s: %v\n", broken.Rel, broken.Err)
			}

			repo := gitx.New(dir)
			if !repo.IsRepo() {
				return fmt.Errorf("not a git repository: %s", dir)
			}
			hit, err := repo.BlameLine("HEAD", relPath, line)
			if err != nil {
				return fmt.Errorf("blame %s:%d: %w", relPath, line, err)
			}
			changesRel := relSlash(dir, loaded.Config.ChangesDir(dir))
			if changesRel == "" || changesRel == "." {
				changesRel = "changes"
			}
			result, err := whyResultFor(repo, scan, changesRel, relPath, line, hit.Commit)
			if err != nil {
				return err
			}
			if fetch {
				result = followWhy(repo, scan, changesRel, relPath, line, hit, remote, result)
			}

			if asJSON {
				return writeWhyJSON(c.app.Stdout, result)
			}
			return writeWhyText(c.app.Stdout, result)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "output as JSON")
	cmd.Flags().BoolVar(&fetch, "fetch", false,
		"fetch the pull request head to follow a squash commit to its task")
	cmd.Flags().StringVar(&remote, "remote", "",
		"remote to fetch the pull request head from (default origin)")
	return cmd
}

// whyResultFor reads one commit and the trailers it carries, then resolves them
// against the docs scan. It reports the committed design folder when the commit
// or its first parent still holds it.
func whyResultFor(
	repo *gitx.Repo, scan docs.Scan, changesRel, relPath string, line int, commit string,
) (whyResult, error) {
	subject, body, err := repo.CommitMessage(commit)
	if err != nil {
		return whyResult{}, fmt.Errorf("read commit %s: %w", commit, err)
	}
	trailers := provenance.Parse(subject + "\n\n" + body)

	result := whyResult{
		Path:    relPath,
		Line:    line,
		Commit:  whyCommit{Hash: commit, Subject: subject, Why: commitWhy(body)},
		Changes: trailers.Changes,
		Tasks:   whyTasks(trailers.Tasks),
	}
	slugs := whySlugs(trailers)
	if len(slugs) > 0 {
		var lookup docs.LookupResult
		err = scan.AddHistoryMatches(&lookup, func([]string) ([]string, error) {
			return slugs, nil
		})
		if err != nil {
			return whyResult{}, err
		}
		result.ReplacedBy = scan.ReplacedBy()
		result.ADRs = whyADRs(lookup.Decisions, result.ReplacedBy)
	}
	if !hasDocTrailer(trailers) {
		fallback := scan.ForPaths([]string{relPath})
		result.Fallback = &fallback
		result.ReplacedBy = scan.ReplacedBy()
	}
	result.Design, err = designFor(repo, changesRel, commit, trailers.Changes)
	if err != nil {
		return whyResult{}, err
	}
	return result, nil
}

// followWhy follows a squash commit to the task commit behind its pull request.
// It returns the offline result with Fetch carrying the reason when the commit
// names no pull request, the fetch fails, or the line has no unique match.
func followWhy(
	repo *gitx.Repo, scan docs.Scan, changesRel, relPath string, line int,
	hit gitx.BlameHit, remote string, offline whyResult,
) whyResult {
	if strings.TrimSpace(remote) == "" {
		remote = "origin"
	}
	info := &whyFetch{Remote: remote}
	offline.Fetch = info

	pr, ok := provenance.PRNumber(offline.Commit.Subject)
	if !ok {
		info.Reason = "the blamed commit names no pull request"
		return offline
	}
	info.PR = pr

	head, err := repo.FetchRef(remote, fmt.Sprintf("refs/pull/%d/head", pr))
	if err != nil {
		info.Reason = err.Error()
		return offline
	}
	info.Commit = head

	base, err := repo.MergeBase(hit.Commit+"^", head)
	if err != nil {
		info.Reason = fmt.Sprintf("merge-base %s^ and the fetched head: %v", shortHash(hit.Commit), err)
		return offline
	}
	task, err := repo.BlameNear(base, head, hit.Path, hit.Line, hit.Text, whyFetchWindow)
	if err != nil {
		info.Reason = err.Error()
		return offline
	}
	followed, err := whyResultFor(repo, scan, changesRel, relPath, line, task.Commit)
	if err != nil {
		info.Reason = err.Error()
		return offline
	}
	info.Task = task.Commit
	followed.Fetch = info
	return followed
}

// parseWhyTarget splits a <path>:<line> argument. The last colon wins so a
// path that carries one still parses.
func parseWhyTarget(raw string) (string, int, error) {
	target := strings.TrimSpace(raw)
	idx := strings.LastIndex(target, ":")
	if idx <= 0 || idx == len(target)-1 {
		return "", 0, fmt.Errorf("invalid target %q: use <path>:<line>", raw)
	}
	line, err := strconv.Atoi(target[idx+1:])
	if err != nil || line < 1 {
		return "", 0, fmt.Errorf("invalid line %q: use a positive number", target[idx+1:])
	}
	return target[:idx], line, nil
}

// whySlugs returns the ADR slugs a commit's change and ADR trailers name. An
// ADR path contributes its file stem because a moved ADR keeps that key.
func whySlugs(trailers provenance.Trailers) []string {
	slugs := append([]string(nil), trailers.Changes...)
	for _, adr := range trailers.ADRs {
		if !strings.HasSuffix(adr, ".md") {
			continue
		}
		if slug := strings.TrimSuffix(path.Base(adr), ".md"); slug != "" {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

// hasDocTrailer reports whether a commit names a change or ADR, so a lookup
// with neither can fall back to the path-based docs for matches.
func hasDocTrailer(trailers provenance.Trailers) bool {
	return len(trailers.Changes) > 0 || len(trailers.ADRs) > 0
}

func whyTasks(tasks []provenance.Task) []whyTask {
	out := make([]whyTask, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, whyTask{Number: task.Number, Text: task.Text})
	}
	return out
}

func whyADRs(matches []docs.LookupMatch, replacedBy map[string][]*docs.Doc) []whyADR {
	out := make([]whyADR, 0, len(matches))
	for _, match := range matches {
		out = append(out, whyADR{
			ID:         match.Doc.Meta.ID,
			Path:       match.Doc.Rel,
			Summary:    match.Doc.Meta.Summary,
			ReplacedBy: replacerIDs(match.Doc, replacedBy),
		})
	}
	return out
}

// designFor returns the design a commit still holds, checking the commit and
// then its first parent so a close commit that removed the folder still points
// at the last tree that had it.
func designFor(repo *gitx.Repo, changesRel, commit string, changes []string) (*whyDesign, error) {
	for _, slug := range changes {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		rel := path.Join(changesRel, slug, "design.md")
		for _, rev := range []string{commit, commit + "^"} {
			data, err := repo.ShowAt(rev, rel)
			if err != nil {
				return nil, err
			}
			if data != nil {
				resolved, ok, err := repo.RefHash(rev)
				if err != nil {
					return nil, err
				}
				if !ok {
					resolved = rev
				}
				return &whyDesign{Commit: resolved, Path: rel}, nil
			}
		}
	}
	return nil, nil
}

// commitWhy keeps the prose of a commit body and drops provenance trailer lines
// so the answer does not print the same facts twice.
func commitWhy(body string) string {
	var kept []string
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if whyTrailerLineRe.MatchString(strings.TrimSpace(line)) {
			continue
		}
		if strings.TrimSpace(line) == "" {
			if len(kept) == 0 || kept[len(kept)-1] == "" {
				continue
			}
			kept = append(kept, "")
			continue
		}
		kept = append(kept, line)
	}
	for len(kept) > 0 && kept[len(kept)-1] == "" {
		kept = kept[:len(kept)-1]
	}
	return strings.Join(kept, "\n")
}

func writeWhyText(w io.Writer, result whyResult) error {
	writef(w, "%s:%d\n", result.Path, result.Line)
	if result.Fetch != nil && result.Fetch.Reason != "" {
		writeWhyField(w, "fetch", result.Fetch.Reason)
	}
	commit := shortHash(result.Commit.Hash)
	if result.Commit.Subject != "" {
		commit += "  " + result.Commit.Subject
	}
	writeWhyField(w, "commit", commit)
	writeWhyField(w, "why", result.Commit.Why)
	for _, change := range result.Changes {
		writeWhyField(w, "change", change)
	}
	for _, task := range result.Tasks {
		value := strconv.Itoa(task.Number)
		if task.Text != "" {
			value += "  " + task.Text
		}
		writeWhyField(w, "task", value)
	}
	for _, adr := range result.ADRs {
		writeWhyField(w, "ADR", adrValue(adr))
		if adr.Summary != "" {
			writeWhyContinuation(w, adr.Summary)
		}
	}
	if result.Design != nil {
		writeWhyField(w, "design", shortHash(result.Design.Commit)+":"+result.Design.Path)
	}
	if result.Fallback != nil {
		writef(w, "\nfallback docs for\n")
		return writeLookupTables(w, *result.Fallback, result.ReplacedBy)
	}
	return nil
}

func adrValue(adr whyADR) string {
	value := adr.Path
	var labels []string
	if adr.ID != "" {
		labels = append(labels, adr.ID)
	}
	if len(adr.ReplacedBy) > 0 {
		labels = append(labels, "replaced by "+strings.Join(adr.ReplacedBy, ", "))
	}
	if len(labels) > 0 {
		value += "  (" + strings.Join(labels, ", ") + ")"
	}
	return value
}

func writeWhyField(w io.Writer, label, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	lines := wrapWhyText(value, whyLineWidth-whyLabelWidth)
	for i, line := range lines {
		if i == 0 {
			writef(w, "%-*s%s\n", whyLabelWidth, label, line)
			continue
		}
		writef(w, "%*s%s\n", whyLabelWidth, "", line)
	}
}

func writeWhyContinuation(w io.Writer, value string) {
	for _, line := range wrapWhyText(strings.TrimSpace(value), whyLineWidth-whyLabelWidth) {
		writef(w, "%*s%s\n", whyLabelWidth, "", line)
	}
}

// wrapWhyText wraps text to width runes on word boundaries, keeping explicit
// line breaks.
func wrapWhyText(text string, width int) []string {
	var out []string
	for paragraph := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			continue
		}
		line := words[0]
		for _, word := range words[1:] {
			if utf8.RuneCountInString(line)+1+utf8.RuneCountInString(word) > width {
				out = append(out, line)
				line = word
				continue
			}
			line += " " + word
		}
		out = append(out, line)
	}
	return out
}

func writeWhyJSON(w io.Writer, result whyResult) error {
	out := whyJSONOutput{
		Path: result.Path,
		Line: result.Line,
		Commit: whyJSONCommit{
			Hash:    result.Commit.Hash,
			Short:   shortHash(result.Commit.Hash),
			Subject: result.Commit.Subject,
			Why:     result.Commit.Why,
		},
		Changes: append([]string{}, result.Changes...),
		Tasks:   make([]whyJSONTask, 0, len(result.Tasks)),
		ADRs:    make([]whyJSONADR, 0, len(result.ADRs)),
	}
	for _, task := range result.Tasks {
		out.Tasks = append(out.Tasks, whyJSONTask(task))
	}
	for _, adr := range result.ADRs {
		out.ADRs = append(out.ADRs, whyJSONADR(adr))
	}
	if result.Design != nil {
		out.Design = &whyJSONDesign{Commit: result.Design.Commit, Path: result.Design.Path}
	}
	if result.Fetch != nil {
		out.Fetch = &whyJSONFetch{
			PR:     result.Fetch.PR,
			Remote: result.Fetch.Remote,
			Commit: result.Fetch.Commit,
			Task:   result.Fetch.Task,
			Reason: result.Fetch.Reason,
		}
	}
	if result.Fallback != nil {
		fallback := lookupJSONOutput{
			Living:    make([]lookupJSONMatch, 0, len(result.Fallback.Living)),
			Decisions: make([]lookupJSONMatch, 0, len(result.Fallback.Decisions)),
		}
		for _, match := range result.Fallback.Living {
			fallback.Living = append(fallback.Living, lookupJSONMatch{
				ID:      match.Doc.Meta.ID,
				Path:    match.Doc.Rel,
				Type:    match.Doc.Meta.Type,
				Match:   match.Match,
				Summary: match.Doc.Meta.Summary,
			})
		}
		for _, match := range result.Fallback.Decisions {
			fallback.Decisions = append(fallback.Decisions, lookupJSONMatch{
				ID:         match.Doc.Meta.ID,
				Path:       match.Doc.Rel,
				Type:       match.Doc.Meta.Type,
				Area:       strings.TrimSpace(match.Doc.Meta.Area),
				Closed:     strings.TrimSpace(match.Doc.Meta.Closed),
				Match:      match.Match,
				Summary:    match.Doc.Meta.Summary,
				ReplacedBy: replacerIDs(match.Doc, result.ReplacedBy),
			})
		}
		out.Fallback = &fallback
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(out)
}
