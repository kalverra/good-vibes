package docs

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// anchorSet is the result of looking up one link target: its heading anchors,
// and false when the target is not a readable Markdown file. The scan caches a
// set per target so a file read once serves every link into it.
type anchorSet struct {
	anchors []string
	ok      bool
}

// lintAnchors reports a relative link into another Markdown file whose fragment
// names no heading anchor the target produces. A bare fragment stays with
// rumdl's MD051, a missing target with MD057, and a target outside the project
// root is not this rule's business. A decision doc's finding is always a
// warning, so history never fails lint; a living doc's finding uses its own
// lint level.
func (s Scan) lintAnchors(cfg config.DocsConfig, opts LintOptions) []Finding {
	scanned := make(map[string]*Doc, len(s.Docs))
	for _, doc := range s.Docs {
		scanned[doc.Rel] = doc
	}
	cache := make(map[string]anchorSet, len(scanned))
	var findings []Finding
	for _, doc := range s.Docs {
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if severity == SeverityOff {
			continue
		}
		if IsADR(doc) {
			severity = SeverityWarn
		}
		for _, link := range markdown.Links(doc.Body) {
			destination := doc.Body[link.Start:link.End]
			target, fragment, ok := anchorLink(doc.Rel, destination)
			if !ok {
				continue
			}
			anchors, ok := s.anchorSetFor(target, scanned, cache)
			if !ok || anchorMatches(anchors, fragment) {
				continue
			}
			findings = append(findings, Finding{
				Path:     doc.Path,
				Rel:      doc.Rel,
				Rule:     "anchor",
				Severity: severity,
				Message: fmt.Sprintf(
					"link %q: %s has no heading with anchor %q",
					destination,
					target,
					fragment,
				),
			})
		}
	}
	return findings
}

// anchorLink reads one destination as a cross-file heading link. It returns the
// target's project-relative path and the decoded fragment, or ok == false for a
// link this rule leaves alone: a scheme, a root-relative path, a bare fragment,
// a non-Markdown target, no fragment, or a target outside the project root.
func anchorLink(fromRel, destination string) (string, string, bool) {
	if !relativeDestination(destination) {
		return "", "", false
	}
	linkPath, suffix := splitLinkSuffix(destination)
	if linkPath == "" || !strings.HasSuffix(strings.ToLower(linkPath), ".md") {
		return "", "", false
	}
	hash := strings.IndexByte(suffix, '#')
	if hash < 0 || hash == len(suffix)-1 {
		return "", "", false
	}
	fragment := suffix[hash+1:]
	if decoded, err := url.PathUnescape(fragment); err == nil {
		fragment = decoded
	}
	if fragment == "" {
		return "", "", false
	}
	target := path.Clean(path.Join(path.Dir(fromRel), linkPath))
	if path.IsAbs(target) || target == "." || target == ".." || strings.HasPrefix(target, "../") {
		return "", "", false
	}
	return target, fragment, true
}

// anchorSetFor returns the anchors a target file produces. A scanned doc
// already has its front matter stripped; any other file, such as AGENTS.md or a
// file under changes/, is read from disk once and split the same way docs
// loads a doc.
func (s Scan) anchorSetFor(target string, scanned map[string]*Doc, cache map[string]anchorSet) ([]string, bool) {
	if set, ok := cache[target]; ok {
		return set.anchors, set.ok
	}
	set := anchorSet{}
	if doc, ok := scanned[target]; ok {
		set.anchors = markdown.Anchors(doc.Body)
		set.ok = true
	} else if content, err := os.ReadFile(filepath.Join(s.ProjectDir, filepath.FromSlash(target))); err == nil {
		_, body, _ := frontmatter.Split(content)
		set.anchors = markdown.Anchors(string(body))
		set.ok = true
	}
	cache[target] = set
	return set.anchors, set.ok
}

// anchorMatches reports whether fragment names one of anchors, ignoring case
// the way rumdl's MD051 runs with ignore-case = true.
func anchorMatches(anchors []string, fragment string) bool {
	for _, anchor := range anchors {
		if strings.EqualFold(anchor, fragment) {
			return true
		}
	}
	return false
}
