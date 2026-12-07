// Package consult builds the brief for a planning consult and reports files a
// session changed outside the files the command allows. It never starts a
// session and writes only the notes folder.
package consult

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// NotesDir is the folder inside a change that holds consult notes.
const NotesDir = "consults"

// noteFile matches the numbered notes the command writes.
var noteFile = regexp.MustCompile(`^(\d+)-`)

// Doc names one document the brief points at without carrying its body.
type Doc struct {
	Title   string
	Path    string
	Summary string
}

// PathDocs groups the docs-for matches for one requested path.
type PathDocs struct {
	Path      string
	Living    []Doc
	Decisions []Doc
}

// Brief is the prompt one consult session receives plus the notes file it must
// write.
type Brief struct {
	Text      string
	NotesPath string
}

// Input holds everything the brief renders. The fields are already ordered by
// the caller, so the rendered text keeps the same stable-first order.
type Input struct {
	Slug         string
	Critique     bool
	HighLevel    []Doc
	Decisions    []Doc
	DocsFor      []PathDocs
	Proposal     string
	KeyDecisions string
	Question     string
	NotesPath    string
}

// NextNotesPath returns the next numbered notes file under the change folder.
// The topic comes from the question, shortened to a readable slug.
func NextNotesPath(changeDir, question string) (string, error) {
	dir := filepath.Join(changeDir, NotesDir)
	next := 1
	entries, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("read %s: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		match := noteFile.FindStringSubmatch(entry.Name())
		if match == nil {
			continue
		}
		number, convErr := strconv.Atoi(match[1])
		if convErr != nil {
			continue
		}
		if number >= next {
			next = number + 1
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%02d-%s.md", next, Topic(question))), nil
}

// Topic shortens a question into a filename fragment. An empty or unusable
// question becomes "question".
func Topic(question string) string {
	var words []string
	for word := range strings.FieldsSeq(strings.ToLower(question)) {
		var b strings.Builder
		for _, r := range word {
			switch {
			case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
				b.WriteRune(r)
			default:
				if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
					b.WriteByte('-')
				}
			}
		}
		cleaned := strings.Trim(b.String(), "-")
		if cleaned != "" {
			words = append(words, cleaned)
		}
		if len(words) == 6 {
			break
		}
	}
	topic := strings.Join(words, "-")
	if len(topic) > 48 {
		topic = strings.Trim(topic[:48], "-")
	}
	if topic == "" {
		return "question"
	}
	return topic
}

// Render returns the brief text in the stable-first order that lets a harness
// reuse its cached prefix: role, high-level docs, area decisions, docs-for
// matches, the proposal, Key decisions, the question, and the notes path.
func (in Input) Render() Brief {
	var b strings.Builder
	b.WriteString("# Planning consult: " + in.Slug + "\n\n")
	b.WriteString(roleRules(in.Critique))
	writeDocs(&b, "High-level docs", in.HighLevel, "No high-level docs are configured.")
	writeDocs(&b, "Area decisions", in.Decisions, "No decision docs are in this change's area.")
	for _, group := range in.DocsFor {
		writePathDocs(&b, group)
	}
	b.WriteString("## Proposal\n\n")
	b.WriteString(stripped(in.Proposal))
	b.WriteString("\n\n## Key decisions\n\n")
	keyDecisions := stripped(in.KeyDecisions)
	if keyDecisions == "" {
		keyDecisions = "The design has no Key decisions section yet."
	}
	b.WriteString(keyDecisions)
	b.WriteString("\n\n## Question\n\n")
	b.WriteString(strings.TrimSpace(in.Question))
	b.WriteString("\n\n## Notes\n\n")
	fmt.Fprintf(&b,
		"Write your notes to `%s`. Keep the sections this brief asks for. "+
			"Do not edit any other file.\n",
		in.NotesPath,
	)
	return Brief{Text: b.String(), NotesPath: in.NotesPath}
}

// roleRules returns the instructions that keep a session inside its job.
func roleRules(critique bool) string {
	if critique {
		return "## Role\n\n" +
			"You are a critic reviewing a change proposal before a person accepts it. Explore read-only. " +
			"List the gaps as questions the person should answer, grouped by the proposal's sections. " +
			"Do not rewrite the proposal. If the person asks for diagrams, you may add Mermaid diagrams to " +
			"proposal.md; make no other edits. Write your critique to the notes file named at the end.\n\n"
	}
	return "## Role\n\n" +
		"You are an advisor helping a person settle one question about a change. Explore read-only: read " +
		"files and run safe read commands, and do not edit the repository. Answer in four sections: " +
		"Findings, Options (each with its trade-offs and a rough cost estimate), Recommendation, and " +
		"Evidence (project-relative paths). Write only the notes file named at the end. Never edit " +
		"proposal.md or design.md.\n\n"
}

// writeDocs renders one list of documents by title and path.
func writeDocs(b *strings.Builder, heading string, docs []Doc, empty string) {
	b.WriteString("## " + heading + "\n\n")
	if len(docs) == 0 {
		b.WriteString(empty + "\n\n")
		return
	}
	for _, doc := range docs {
		line := "- " + titleOf(doc)
		if doc.Path != "" {
			line += " — `" + doc.Path + "`"
		}
		if doc.Summary != "" {
			line += ": " + doc.Summary
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
}

// writePathDocs renders the docs-for matches for one path.
func writePathDocs(b *strings.Builder, group PathDocs) {
	b.WriteString("## Docs for `" + group.Path + "`\n\n")
	if len(group.Living) == 0 && len(group.Decisions) == 0 {
		b.WriteString("No docs match this path.\n\n")
		return
	}
	for _, doc := range group.Living {
		b.WriteString("- living · " + docsLine(doc) + "\n")
	}
	for _, doc := range group.Decisions {
		b.WriteString("- decision · " + docsLine(doc) + "\n")
	}
	b.WriteString("\n")
}

// docsLine renders one living or decision match.
func docsLine(doc Doc) string {
	line := titleOf(doc)
	if doc.Path != "" {
		line += " — `" + doc.Path + "`"
	}
	if doc.Summary != "" {
		line += ": " + doc.Summary
	}
	return line
}

// titleOf falls back to the path when a doc has no title.
func titleOf(doc Doc) string {
	if strings.TrimSpace(doc.Title) != "" {
		return doc.Title
	}
	if doc.Path != "" {
		return path.Base(doc.Path)
	}
	return "untitled"
}

// stripped removes hint comments and trims the result.
func stripped(text string) string {
	return strings.TrimSpace(docshape.StripHints(text))
}

// Guard remembers the repository state before a consult so the command can
// report edits made outside the files the consult allows.
type Guard struct {
	repo    *gitx.Repo
	dir     string
	before  map[string]string
	allowed map[string]bool
}

// Begin snapshots the changed files in dir. allowed lists project-relative
// slash paths a session may edit: the notes file, plus the proposal for a
// critique. A changed file that was already dirty is remembered by content
// hash, so a session that edits it is reported too. Outside a git repository
// the guard records nothing and reports nothing.
func Begin(dir string, allowed []string) (*Guard, error) {
	guard := &Guard{
		repo:    gitx.New(dir),
		dir:     dir,
		allowed: make(map[string]bool, len(allowed)),
	}
	for _, file := range allowed {
		guard.allowed[path.Clean(filepath.ToSlash(file))] = true
	}
	if !guard.repo.IsRepo() {
		guard.repo = nil
		return guard, nil
	}
	before, err := guard.repo.ChangedFiles()
	if err != nil {
		return nil, fmt.Errorf("read git status: %w", err)
	}
	guard.before = make(map[string]string, len(before))
	for file := range before {
		hash, hashErr := fileHash(dir, file)
		if hashErr != nil {
			return nil, fmt.Errorf("hash %s: %w", file, hashErr)
		}
		guard.before[file] = hash
	}
	return guard, nil
}

// Stray returns the changed files that are not allowed and whose content
// differs from what Begin saw, sorted. A file that was already dirty before the
// session is reported when the session edits it, and a file that the session
// reverts or deletes is reported too.
func (g *Guard) Stray() ([]string, error) {
	if g == nil || g.repo == nil {
		return nil, nil
	}
	after, err := g.repo.ChangedFiles()
	if err != nil {
		return nil, fmt.Errorf("read git status: %w", err)
	}
	paths := make(map[string]bool, len(after)+len(g.before))
	for file := range after {
		paths[file] = true
	}
	for file := range g.before {
		paths[file] = true
	}
	var stray []string
	for file := range paths {
		if g.allowed[file] {
			continue
		}
		hash, err := fileHash(g.dir, file)
		if err != nil {
			return nil, fmt.Errorf("hash %s: %w", file, err)
		}
		if before, wasDirty := g.before[file]; wasDirty && before == hash {
			continue
		}
		stray = append(stray, file)
	}
	sort.Strings(stray)
	return stray, nil
}

// fileHash returns a content hash for one project-relative file. A file that is
// gone hashes as empty, so a deletion still differs from what Begin saw.
func fileHash(dir, rel string) (string, error) {
	//nolint:gosec // rel comes from git status inside the project.
	content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(content)), nil
}
