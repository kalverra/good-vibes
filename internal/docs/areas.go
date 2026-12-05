package docs

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// lintAreas checks the decision-only area and replaces fields. A project that
// declares no areas turns the feature off, so none of these rules run.
func lintAreas(
	doc *Doc,
	cfg config.DocsConfig,
	idTypes map[string][]string,
	add func(rule, message string),
) {
	if len(cfg.Areas) == 0 {
		return
	}
	if !IsADR(doc) {
		if strings.TrimSpace(doc.Meta.Area) != "" {
			add("area", "only decision docs carry an area")
		}
		if len(doc.Meta.Replaces) > 0 {
			add("replaces", "only decision docs carry replaces")
		}
		return
	}
	lintArea(doc, cfg, add)
	lintReplaces(doc, idTypes, add)
}

// lintArea requires a decision doc to name one declared area.
func lintArea(doc *Doc, cfg config.DocsConfig, add func(rule, message string)) {
	if problem := AreaProblem(doc.Meta.Area, cfg.AreaNames()); problem != "" {
		add("area", problem)
	}
}

// lintADRFolders reports each ADR whose file is not where its area and replaces
// fields put it. The resolver comes from the caller so a trial-mode root keeps
// working. A project with no decision type has no resolver and skips the rule.
func (s Scan) lintADRFolders(cfg config.DocsConfig, opts LintOptions) []Finding {
	if opts.Decisions.Root == "" {
		return nil
	}
	rootRel, err := projectRel(s.ProjectDir, opts.Decisions.Root)
	if err != nil {
		return nil
	}
	replaced := s.ReplacedBy()
	findings := make([]Finding, 0)
	for _, doc := range s.ADRs() {
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if severity == SeverityOff {
			continue
		}
		slug := strings.TrimSuffix(path.Base(doc.Rel), ".md")
		if slug == "" {
			continue
		}
		want, err := s.placeRel(opts.Decisions, slug, doc.Meta.Area, len(replaced[doc.Meta.ID]) > 0)
		if err != nil || want == "" || doc.Rel == want {
			continue
		}
		// A flat ADR in a repo with declared areas is the pre-migration state.
		// Report it at the existing level so docs lint stays green until
		// `docs area sync` files it. Once an ADR is in a folder, any mismatch is
		// an error.
		if len(opts.Decisions.Areas) > 0 && path.Dir(doc.Rel) == rootRel {
			severity = lintSeverity(cfg.Lint.Existing)
			if severity == SeverityOff {
				continue
			}
		} else {
			severity = SeverityError
		}
		findings = append(findings, Finding{
			Path:     doc.Path,
			Rel:      doc.Rel,
			Rule:     "adr-folder",
			Severity: severity,
			Message:  fmt.Sprintf("ADR %q belongs at %s; run good-vibes docs area sync", doc.Meta.ID, want),
			Fix:      "good-vibes docs area sync",
		})
	}
	return findings
}

// lintAreaSizes warns once for each declared area whose live count passes
// docs.lint.area_max_live. The finding anchors to the config file, and it is
// always a warning: a split is advice, not a defect. A zero cap turns it off.
func (s Scan) lintAreaSizes(cfg config.DocsConfig) []Finding {
	limit := cfg.Lint.AreaMaxLive
	if len(cfg.Areas) == 0 || limit <= 0 {
		return nil
	}
	status := s.AreaStatus()
	findings := make([]Finding, 0, len(status.Areas))
	for _, area := range status.Areas {
		if area.Live <= limit {
			continue
		}
		findings = append(findings, Finding{
			Path:     filepath.Join(s.ProjectDir, config.ProjectFile),
			Rel:      config.ProjectFile,
			Rule:     "area-size",
			Severity: SeverityWarn,
			Message: fmt.Sprintf(
				"area %q has %d live ADRs, over the %d cap; split it in docs.areas",
				area.Name,
				area.Live,
				limit,
			),
		})
	}
	return findings
}

// lintReplaces requires every replaced id to resolve to another decision doc.
func lintReplaces(doc *Doc, idTypes map[string][]string, add func(rule, message string)) {
	for _, id := range doc.Meta.Replaces {
		switch {
		case strings.TrimSpace(id) == "":
			add("replaces", "replaces holds a blank id")
		case id == doc.Meta.ID:
			add("replaces", fmt.Sprintf("doc %q cannot replace itself", id))
		case len(idTypes[id]) == 0:
			add("replaces", fmt.Sprintf("replaced doc %q does not exist", id))
		case !slices.Contains(idTypes[id], DecisionType):
			add("replaces", fmt.Sprintf("replaced doc %q is not a decision", id))
		}
	}
}
