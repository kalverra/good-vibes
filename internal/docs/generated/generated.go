// Package generated checks the marked doc regions whose body a generator
// command produces. A region is two HTML comments on their own lines, so the
// markers vanish when the doc renders:
//
//	<!-- good-vibes:generated commands-setup -->
//	| Command | What it does |
//	<!-- good-vibes:end commands-setup -->
//
// Find reads the regions, Render runs their generators, Compare reports drift,
// and Write replaces a stale body without touching the bytes around it. A
// marker inside a code fence or an indented code block is an example, not a
// region.
package generated

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// stderrLines is how much of a failed generator's stderr a finding keeps.
const stderrLines = 20

var (
	startMarker   = regexp.MustCompile(`^<!--\s*good-vibes:generated\s+(\S+)\s*-->$`)
	endMarker     = regexp.MustCompile(`^<!--\s*good-vibes:end(?:\s+(\S+))?\s*-->$`)
	generatedName = regexp.MustCompile(`^[a-z0-9-]+$`)
)

// validName reports whether a region name can have a config table.
func validName(name string) bool {
	return generatedName.MatchString(name)
}

// sortedNames lists configured generator names in a stable order.
func sortedNames(cfg map[string]config.Generated) []string {
	names := make([]string, 0, len(cfg))
	for name := range cfg {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Region is one marked span in a doc.
type Region struct {
	// Name ties the region to its docs.generated table and its end marker.
	Name string
	// Path is the project-relative doc path, with forward slashes.
	Path string
	// File is the absolute doc path.
	File string
	// StartLine is the 1-based line of the start marker.
	StartLine int
	// EndLine is the 1-based line of the end marker.
	EndLine int
	// Body is the text between the markers, including its final newline.
	Body string
}

// Problem is one broken marker, unused generator, or failed comparison.
type Problem struct {
	// Path is the absolute file path. It is empty for a project-wide problem.
	Path string
	// Rel is the project-relative path, with forward slashes.
	Rel string
	// Name is the region or generator the problem is about.
	Name string
	// Line is the 1-based line of the marker. Zero means no single line.
	Line int
	// Severity is docs.SeverityError or docs.SeverityWarn.
	Severity docs.Severity
	// Message says what is wrong and how to fix it.
	Message string
}

// String renders a problem for a terminal: place, then message. The message
// already names the line, so a caller can print findings without one.
func (p Problem) String() string {
	place := p.Rel
	if place == "" {
		place = p.Name
	}
	if place == "" {
		return p.Message
	}
	return fmt.Sprintf("%s: %s", place, p.Message)
}

// Result is one region and the body its generator produced.
type Result struct {
	Region Region
	// Expected is the generator's output, normalized.
	Expected string
	// Err is set when the region has no generator or the generator failed.
	Err error
}

// Outdated reports whether the generator succeeded and its output differs from
// the body on disk.
func (r Result) Outdated() bool {
	return r.Err == nil && Normalize(r.Region.Body) != r.Expected
}

// Find returns every region in the docs tree, in path order, along with a
// problem for each broken marker, duplicate name, or name with no
// docs.generated table. A configured generator that no region uses is a
// warning, so a renamed region does not silently stop being checked.
func Find(scan docs.Scan, cfg map[string]config.Generated) ([]Region, []Problem) {
	var regions []Region
	var problems []Problem
	seen := make(map[string]Region, len(cfg))
	for _, doc := range scan.Docs {
		content, err := os.ReadFile(doc.Path)
		if err != nil {
			problems = append(problems, Problem{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Severity: docs.SeverityError,
				Message:  fmt.Sprintf("read doc: %v", err),
			})
			continue
		}
		found, docProblems := findIn(doc, content, cfg, seen)
		regions = append(regions, found...)
		problems = append(problems, docProblems...)
	}
	for _, name := range sortedNames(cfg) {
		if _, ok := seen[name]; !ok {
			problems = append(problems, Problem{
				Name:     name,
				Severity: docs.SeverityWarn,
				Message: fmt.Sprintf(
					"generator %q is configured but no doc region uses it",
					name,
				),
			})
		}
	}
	sort.SliceStable(regions, func(i, j int) bool {
		if regions[i].Path != regions[j].Path {
			return regions[i].Path < regions[j].Path
		}
		return regions[i].StartLine < regions[j].StartLine
	})
	return regions, problems
}

// findIn reads one doc's markers. A name counts as used once its start marker
// parses, so an unclosed region does not also warn as unused.
func findIn(
	doc *docs.Doc,
	content []byte,
	cfg map[string]config.Generated,
	seen map[string]Region,
) ([]Region, []Problem) {
	lines := strings.Split(string(content), "\n")
	starts := lineStarts(content)
	var regions []Region
	var problems []Problem
	type openRegion struct {
		name      string
		line      int
		duplicate bool
	}
	var open *openRegion

	inFence := false
	var fenceChar byte
	fenceLen := 0
	for i, raw := range lines {
		line := i + 1
		trimmed := strings.TrimSpace(raw)
		if open != nil {
			// Inside a region only its markers count. A fence in the body is
			// generated output, not an example.
			if match := startMarker.FindStringSubmatch(trimmed); match != nil {
				name := match[1]
				problems = append(problems, markerProblem(
					doc,
					line,
					name,
					"region %q opens before region %q is closed",
					name,
					open.name,
				))
				if validName(name) {
					if _, ok := seen[name]; !ok {
						seen[name] = Region{Name: name, Path: doc.Rel, File: doc.Path, StartLine: line}
					}
				}
				continue
			}
			if match := endMarker.FindStringSubmatch(trimmed); match != nil {
				name := match[1]
				if name != "" && name != open.name {
					problems = append(problems, markerProblem(
						doc,
						line,
						name,
						"end marker names %q but region %q is open",
						name,
						open.name,
					))
					continue
				}
				region := Region{
					Name:      open.name,
					Path:      doc.Rel,
					File:      doc.Path,
					StartLine: open.line,
					EndLine:   line,
					Body:      string(content[starts[open.line]:starts[line-1]]),
				}
				duplicate := open.duplicate
				open = nil
				if duplicate || !validName(region.Name) {
					continue
				}
				if _, ok := cfg[region.Name]; !ok {
					continue
				}
				regions = append(regions, region)
			}
			continue
		}
		if strings.HasPrefix(raw, "\t") || len(raw)-len(strings.TrimLeft(raw, " ")) > 3 {
			continue // indented code block, so the line is an example
		}
		if char, length, rest, ok := fenceLine(raw); ok {
			switch {
			case !inFence:
				inFence, fenceChar, fenceLen = true, char, length
			case char == fenceChar && length >= fenceLen && rest == "":
				inFence = false
			}
			continue
		}
		if inFence {
			continue
		}
		if match := startMarker.FindStringSubmatch(trimmed); match != nil {
			name := match[1]
			duplicate := false
			if validName(name) {
				if first, ok := seen[name]; ok {
					problems = append(problems, markerProblem(
						doc,
						line,
						name,
						"region %q is already defined at %s:%d",
						name,
						first.Path,
						first.StartLine,
					))
					duplicate = true
				} else {
					seen[name] = Region{Name: name, Path: doc.Rel, File: doc.Path, StartLine: line}
				}
			}
			open = &openRegion{name: name, line: line, duplicate: duplicate}
			if !validName(name) {
				problems = append(problems, markerProblem(
					doc,
					line,
					name,
					"region name %q must use lowercase letters, digits, and hyphens",
					name,
				))
				continue
			}
			if _, ok := cfg[name]; !ok {
				problems = append(problems, markerProblem(
					doc,
					line,
					name,
					"region %q has no docs.generated.%s table",
					name,
					name,
				))
			}
			continue
		}
		if match := endMarker.FindStringSubmatch(trimmed); match != nil {
			problems = append(problems, markerProblem(
				doc,
				line,
				match[1],
				"end marker has no start marker",
			))
		}
	}
	if open != nil {
		problems = append(problems, markerProblem(
			doc,
			open.line,
			open.name,
			"region %q is never closed",
			open.name,
		))
	}
	return regions, problems
}

// fenceLine recognizes a code fence. The character and length identify the
// fence, and rest is the info string on an opening fence or empty on a closing
// one. Up to three leading spaces are allowed, as in CommonMark.
func fenceLine(line string) (char byte, length int, rest string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" {
		return 0, 0, "", false
	}
	char = trimmed[0]
	if char != '`' && char != '~' {
		return 0, 0, "", false
	}
	for length < len(trimmed) && trimmed[length] == char {
		length++
	}
	if length < 3 {
		return 0, 0, "", false
	}
	return char, length, strings.TrimSpace(trimmed[length:]), true
}

// markerProblem builds an error problem at one marker.
func markerProblem(doc *docs.Doc, line int, name, format string, args ...any) Problem {
	return Problem{
		Path:     doc.Path,
		Rel:      doc.Rel,
		Name:     name,
		Line:     line,
		Severity: docs.SeverityError,
		Message:  fmt.Sprintf(format, args...) + fmt.Sprintf(" (line %d)", line),
	}
}

// Render runs each distinct generator once and returns one result per region in
// region order. A generator failure is a result error, not a fatal error; only
// a cancelled context stops rendering.
func Render(
	ctx context.Context,
	dir string,
	cfg map[string]config.Generated,
	regions []Region,
) ([]Result, error) {
	type cached struct {
		output string
		err    error
	}
	outputs := make(map[string]cached, len(regions))
	results := make([]Result, 0, len(regions))
	for _, region := range regions {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		generator, ok := cfg[region.Name]
		if !ok {
			results = append(results, Result{
				Region: region,
				Err:    fmt.Errorf("no docs.generated.%s table", region.Name),
			})
			continue
		}
		key := strings.Join(generator.Run, "\x00")
		if output, ok := outputs[key]; ok {
			results = append(results, resultFor(region, output.output, output.err))
			continue
		}
		output, err := render(ctx, dir, generator)
		outputs[key] = cached{output: output, err: err}
		results = append(results, resultFor(region, output, err))
	}
	return results, nil
}

// resultFor builds one result from a generator's output.
func resultFor(region Region, output string, err error) Result {
	result := Result{Region: region, Err: err}
	if err == nil {
		result.Expected = Normalize(output)
	}
	return result
}

// render runs one generator and returns its stdout.
func render(ctx context.Context, dir string, generator config.Generated) (string, error) {
	if len(generator.Run) == 0 {
		return "", errors.New("run is empty")
	}
	runCtx, cancel := context.WithTimeout(ctx, generator.TimeoutDuration())
	defer cancel()
	//nolint:gosec // the project's own configured command
	command := exec.CommandContext(runCtx, generator.Run[0], generator.Run[1:]...)
	command.Dir = dir
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	if runCtx.Err() != nil {
		message := fmt.Sprintf("stopped: %v", runCtx.Err())
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			message = fmt.Sprintf("timed out after %s", generator.TimeoutDuration())
		}
		if tail := stderrTail(stderr.String()); tail != "" {
			message += "\nstderr:\n" + tail
		}
		return "", errors.New(message)
	}
	if err != nil {
		if tail := stderrTail(stderr.String()); tail != "" {
			return "", fmt.Errorf("failed: %w\nstderr:\n%s", err, tail)
		}
		return "", fmt.Errorf("failed: %w", err)
	}
	return stdout.String(), nil
}

// stderrTail keeps the end of stderr, where the useful line usually is.
func stderrTail(stderr string) string {
	trimmed := strings.TrimRight(stderr, "\n")
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) > stderrLines {
		lines = lines[len(lines)-stderrLines:]
	}
	return strings.Join(lines, "\n")
}

// Normalize puts a body in the shape regions are compared and written: every
// line trimmed of trailing whitespace, no trailing blank lines, and one final
// newline. An empty body stays empty.
func Normalize(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// Compare reports an error problem for every region that failed to render or
// whose body no longer matches its generator.
func Compare(results []Result) []Problem {
	problems := make([]Problem, 0, len(results))
	for _, result := range results {
		region := result.Region
		problem := Problem{
			Path:     region.File,
			Rel:      region.Path,
			Name:     region.Name,
			Line:     region.StartLine,
			Severity: docs.SeverityError,
		}
		switch {
		case result.Err != nil:
			problem.Message = fmt.Sprintf(
				"region %q could not render: %v (line %d)",
				region.Name,
				result.Err,
				region.StartLine,
			)
		case result.Outdated():
			problem.Message = fmt.Sprintf(
				"region %q is out of date; run `good-vibes docs generate %s` (line %d)",
				region.Name,
				region.Name,
				region.StartLine,
			)
		default:
			continue
		}
		problems = append(problems, problem)
	}
	return problems
}

// Write replaces the body of every region that rendered and differs, leaving
// every byte outside the markers alone. It returns the project-relative paths
// it changed, sorted, and writes nothing when no region moved.
func Write(results []Result) ([]string, error) {
	byFile := make(map[string][]Result, len(results))
	for _, result := range results {
		if !result.Outdated() {
			continue
		}
		byFile[result.Region.File] = append(byFile[result.Region.File], result)
	}
	files := make([]string, 0, len(byFile))
	for file := range byFile {
		files = append(files, file)
	}
	sort.Strings(files)
	changed := make([]string, 0, len(files))
	for _, file := range files {
		results := byFile[file]
		wrote, err := writeFile(file, results)
		if err != nil {
			return changed, err
		}
		if wrote {
			changed = append(changed, results[0].Region.Path)
		}
	}
	sort.Strings(changed)
	return changed, nil
}

// writeFile rewrites the regions of one doc from the bottom up, so an earlier
// replacement never moves a later region. It reports whether it wrote at all,
// which lets a repeated write find nothing to change.
func writeFile(file string, results []Result) (bool, error) {
	content, err := os.ReadFile(file) //nolint:gosec // path comes from the docs scan
	if err != nil {
		return false, fmt.Errorf("read %s: %w", file, err)
	}
	sort.SliceStable(results, func(i, j int) bool {
		return results[i].Region.StartLine > results[j].Region.StartLine
	})
	lines := strings.Split(string(content), "\n")
	starts := lineStarts(content)
	wrote := false
	for _, result := range results {
		region := result.Region
		switch {
		case region.StartLine < 1 || region.EndLine > len(lines):
			return false, fmt.Errorf("%s: region %q is outside the file; rerun", region.Path, region.Name)
		case region.EndLine <= region.StartLine:
			return false, fmt.Errorf(
				"%s: region %q has an end marker before its start marker",
				region.Path,
				region.Name,
			)
		}
		startLine := lines[region.StartLine-1]
		if match := startMarker.FindStringSubmatch(strings.TrimSpace(startLine)); match == nil ||
			match[1] != region.Name {
			return false, fmt.Errorf("%s: start marker for region %q moved; rerun", region.Path, region.Name)
		}
		if match := endMarker.FindStringSubmatch(strings.TrimSpace(lines[region.EndLine-1])); match == nil ||
			(match[1] != "" && match[1] != region.Name) {
			return false, fmt.Errorf("%s: end marker for region %q moved; rerun", region.Path, region.Name)
		}
		bodyStart := starts[region.StartLine]
		bodyEnd := starts[region.EndLine-1]
		if bodyStart > bodyEnd || bodyEnd > len(content) {
			return false, fmt.Errorf("%s: region %q has an invalid span", region.Path, region.Name)
		}
		current := string(content[bodyStart:bodyEnd])
		if Normalize(current) == result.Expected {
			// A repeated write, or another writer that already landed the
			// body, leaves these bytes alone.
			continue
		}
		if current != region.Body {
			return false, fmt.Errorf("%s: region %q changed on disk; rerun", region.Path, region.Name)
		}
		body := result.Expected
		if strings.HasSuffix(startLine, "\r") {
			body = strings.ReplaceAll(body, "\n", "\r\n")
		}
		next := make([]byte, 0, len(content)-(bodyEnd-bodyStart)+len(body))
		next = append(next, content[:bodyStart]...)
		next = append(next, body...)
		next = append(next, content[bodyEnd:]...)
		content = next
		wrote = true
	}
	if !wrote {
		return false, nil
	}
	if err := fsx.WriteFileAtomic(file, content); err != nil {
		return false, fmt.Errorf("write %s: %w", filepath.ToSlash(file), err)
	}
	return true, nil
}

// lineStarts returns the byte offset where each line begins, so line i
// (1-based) starts at starts[i-1] and ends at starts[i].
func lineStarts(content []byte) []int {
	starts := make([]int, 1, bytes.Count(content, []byte("\n"))+2)
	starts[0] = 0
	for i, b := range content {
		if b == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}
