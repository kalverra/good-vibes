package docs

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// pathSuffix matches a trailing line number or anchor on a path span, such as
// internal/cli/cli.go:42 or docs/reference/config.md#keys.
var pathSuffix = regexp.MustCompile(`(?:#.*|:\d+(?::\d+)?)$`)

// lintNames checks the paths named in code spans against the tree. A span is a
// candidate only when it looks like a path and its first segment exists at the
// project root, which keeps prose examples such as owner/repo or llms.txt out.
func lintNames(
	doc *Doc,
	projectDir string,
	cfg config.DocsConfig,
	changeDir string,
	add func(rule, message string),
) {
	if excludedPath(doc.Rel, cfg.Names.Exclude) {
		return
	}
	ignores := cfg.Names.PathIgnores(changeDir)
	for _, span := range markdown.CodeSpans(doc.Body) {
		candidate := pathCandidate(span.Text)
		if candidate == "" {
			continue
		}
		rel, ok := resolveDocPath(projectDir, doc.Rel, candidate)
		if !ok || excludedPath(rel, ignores) {
			continue
		}
		if _, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(rel))); err == nil {
			continue
		}
		add("names-path", fmt.Sprintf("line %d: path %q does not exist", span.Line, candidate))
	}
}

// pathCandidate returns the path a span names, or an empty string when the
// span is not path-shaped. Placeholders, globs, URLs, home paths, flags, and
// prose with spaces are not paths.
func pathCandidate(span string) string {
	candidate := strings.TrimSpace(span)
	switch {
	case candidate == "",
		strings.ContainsAny(candidate, " \t\n"),
		strings.ContainsAny(candidate, "<>*{}$~,"),
		strings.Contains(candidate, "://"),
		strings.HasPrefix(candidate, "mailto:"),
		strings.HasPrefix(candidate, "www."),
		strings.HasPrefix(candidate, "/"),
		strings.HasPrefix(candidate, "-"):
		return ""
	}
	candidate = pathSuffix.ReplaceAllString(candidate, "")
	if candidate == "" || candidate == "." || candidate == ".." {
		return ""
	}
	if !strings.Contains(candidate, "/") && !hasExtension(candidate) {
		return ""
	}
	return candidate
}

// hasExtension reports whether the last segment of a path has a file
// extension. A leading dot is not an extension, so .good-vibes is not a file.
func hasExtension(candidate string) bool {
	base := path.Base(candidate)
	dot := strings.LastIndexByte(base, '.')
	return dot > 0 && dot < len(base)-1
}

// resolveDocPath returns the project-relative path a candidate names. It tries
// the project root first, then the doc's folder for a candidate that starts
// with ./ or ../. The bool is false when neither resolution is plausible,
// because the first segment does not exist or the path escapes the project.
func resolveDocPath(projectDir, docRel, candidate string) (string, bool) {
	slash := filepath.ToSlash(candidate)
	rootRel := path.Clean(slash)
	if !escapesRoot(rootRel) && rootSegmentExists(projectDir, rootRel) {
		return rootRel, true
	}
	if strings.HasPrefix(slash, "./") || strings.HasPrefix(slash, "../") {
		docRelPath := path.Clean(path.Join(path.Dir(docRel), slash))
		if !escapesRoot(docRelPath) && rootSegmentExists(projectDir, docRelPath) {
			return docRelPath, true
		}
	}
	return "", false
}

// escapesRoot reports whether a project-relative path leaves the project.
func escapesRoot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel)
}

// rootSegmentExists reports whether the first segment of a path exists at the
// project root. It is the heuristic that tells internal/cli/cli.go from
// owner/repo without a list of known paths.
func rootSegmentExists(projectDir, rel string) bool {
	first, _, _ := strings.Cut(rel, "/")
	if first == "" || first == "." || first == ".." {
		return false
	}
	_, err := os.Stat(filepath.Join(projectDir, first))
	return err == nil
}

// excludedPath reports whether a project-relative path matches one of the
// globs. A bad glob cannot match; config validation rejects one first.
func excludedPath(rel string, patterns []string) bool {
	for _, pattern := range patterns {
		matched, err := doublestar.Match(pattern, rel)
		if err == nil && matched {
			return true
		}
	}
	return false
}

// vocabRule is one compiled vocabulary. A rule with failed set reports its own
// finding and checks no spans, so a broken list command never floods the output
// with one finding per doc.
type vocabRule struct {
	name   string
	re     *regexp.Regexp
	vocab  config.Vocab
	listed []string
	failed bool
}

// LintVocab checks the code spans in every doc against the configured
// vocabularies. It runs each list command once, before any doc is checked. A
// span belongs to the first vocabulary whose pattern matches it, in name order,
// so overlapping patterns stay predictable. A list command that fails gives one
// finding for that vocabulary. Severity follows the doc's lint level, the same
// way the path rule does.
func (s Scan) LintVocab(
	ctx context.Context,
	cfg config.DocsConfig,
	opts LintOptions,
) []Finding {
	rules := compileVocabs(cfg.Names.Vocab)
	if len(rules) == 0 {
		return nil
	}
	findings := make([]Finding, 0)
	for i := range rules {
		if rules[i].re == nil {
			findings = append(findings, vocabProblem(s.ProjectDir, &rules[i]))
			continue
		}
		output, err := RunArgv(ctx, s.ProjectDir, rules[i].vocab.List, rules[i].vocab.TimeoutDuration())
		if err != nil {
			rules[i].failed = true
			findings = append(findings, vocabProblem(s.ProjectDir, &rules[i], err))
			continue
		}
		rules[i].listed = listNames(output)
	}
	for _, doc := range s.Docs {
		if excludedPath(doc.Rel, cfg.Names.Exclude) {
			continue
		}
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if severity == SeverityOff {
			continue
		}
		findings = append(findings, lintDocVocab(doc, rules, severity)...)
	}
	return findings
}

// compileVocabs compiles each pattern and keeps the rules in name order. A bad
// pattern is already rejected at config load, so a rule with a nil regexp only
// guards a zero config.
func compileVocabs(vocab map[string]config.Vocab) []vocabRule {
	names := config.SortedVocabNames(vocab)
	rules := make([]vocabRule, 0, len(names))
	for _, name := range names {
		entry := vocab[name]
		re, err := regexp.Compile(entry.Pattern)
		rules = append(rules, vocabRule{name: name, re: re, vocab: entry, failed: err != nil})
	}
	return rules
}

// vocabProblem is the one finding a vocabulary reports for itself: a pattern
// that does not compile or a list command that failed or timed out.
func vocabProblem(projectDir string, rule *vocabRule, err ...error) Finding {
	message := fmt.Sprintf("vocab %q: pattern %q does not compile", rule.name, rule.vocab.Pattern)
	if len(err) > 0 {
		message = fmt.Sprintf("vocab %q: list command failed: %v", rule.name, err[0])
	}
	return Finding{
		Path:     filepath.Join(projectDir, config.ProjectFile),
		Rule:     "names-" + rule.name,
		Severity: SeverityError,
		Message:  message,
	}
}

// lintDocVocab checks one doc's spans against the compiled vocabularies.
func lintDocVocab(doc *Doc, rules []vocabRule, severity Severity) []Finding {
	var findings []Finding
	for _, span := range markdown.CodeSpans(doc.Body) {
		for _, rule := range rules {
			if rule.re == nil {
				continue
			}
			match := rule.re.FindStringSubmatch(span.Text)
			if match == nil {
				continue
			}
			// The first pattern that matches owns the span, even when its list
			// command failed, so a broken vocabulary never pushes its names
			// onto a later one.
			if rule.failed || nameInVocab(rule.vocab, matchName(match), rule.listed) {
				break
			}
			findings = append(findings, Finding{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Rule:     "names-" + rule.name,
				Severity: severity,
				Message: fmt.Sprintf(
					"line %d: name %q is not in the %s vocabulary",
					span.Line,
					matchName(match),
					rule.name,
				),
			})
			break
		}
	}
	return findings
}

// matchName returns the name a pattern's match names: its first capture group
// when it has a non-empty one, otherwise the whole match.
func matchName(match []string) string {
	if len(match) > 1 && match[1] != "" {
		return match[1]
	}
	return match[0]
}

// listNames reads one name per non-empty line and trims the rest.
func listNames(output string) []string {
	var names []string
	for line := range strings.SplitSeq(output, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line != "" {
			names = append(names, line)
		}
	}
	return names
}

// nameInVocab reports whether a name is listed. Exact mode requires a listed
// name. Prefix mode also accepts a listed name followed by its arguments at a
// word boundary. A `<...>` or `*` segment is a wildcard on both sides, so
// tickets.jira.fetch matches tickets.<system>.fetch.
func nameInVocab(vocab config.Vocab, name string, listed []string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, candidate := range listed {
		if candidate == name || wildcardNamesEqual(candidate, name) {
			return true
		}
		if vocab.MatchMode() == config.VocabMatchPrefix && prefixNameMatches(candidate, name) {
			return true
		}
	}
	return false
}

// wildcardNamesEqual compares two names segment by segment, with a placeholder
// segment matching any one segment on the other side.
func wildcardNamesEqual(listed, name string) bool {
	listedSegs := strings.Split(listed, ".")
	nameSegs := strings.Split(name, ".")
	if len(listedSegs) != len(nameSegs) {
		return false
	}
	for i := range listedSegs {
		if listedSegs[i] == nameSegs[i] || placeholderSegment(listedSegs[i]) || placeholderSegment(nameSegs[i]) {
			continue
		}
		return false
	}
	return true
}

// prefixNameMatches reports whether name is a listed name followed by its
// arguments, or a listed key's own prefix path. The first form accepts a
// command such as `docs lint --all` and the argument boundary must not be a
// letter or digit, so docsx does not pass on docs. The second accepts a table
// name such as `implement.verify` or `implement.profiles.<name>.*` when the
// list holds only leaf keys.
func prefixNameMatches(listed, name string) bool {
	return literalPrefixMatches(listed, name) || wildcardPrefixMatches(listed, name)
}

// literalPrefixMatches is the command form: the listed path, then arguments.
func literalPrefixMatches(listed, name string) bool {
	if !strings.HasPrefix(name, listed) {
		return false
	}
	at := len(listed)
	if at == len(name) {
		return true
	}
	next, _ := utf8.DecodeRuneInString(name[at:])
	return !unicode.IsLetter(next) && !unicode.IsDigit(next)
}

// wildcardPrefixMatches accepts a name that stops at any dot boundary in a
// listed key, comparing segments with placeholders. So implement.verify covers
// implement.verify.checks, and implement.profiles.<name>.* covers every key
// under that table.
func wildcardPrefixMatches(listed, name string) bool {
	listedSegs := strings.Split(listed, ".")
	nameSegs := strings.Split(name, ".")
	if len(nameSegs) > len(listedSegs) {
		return false
	}
	for i, segment := range nameSegs {
		if segment == listedSegs[i] || placeholderSegment(segment) || placeholderSegment(listedSegs[i]) {
			continue
		}
		return false
	}
	return true
}

// placeholderSegment reports whether one dot segment is a wildcard: `<name>`
// from a doc or `*` from config.Keys.
func placeholderSegment(segment string) bool {
	return segment == "*" ||
		(len(segment) > 2 && strings.HasPrefix(segment, "<") && strings.HasSuffix(segment, ">"))
}
