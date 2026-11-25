package docs

import (
	"fmt"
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
	if doc.Meta.Type != "decision" {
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
	area := strings.TrimSpace(doc.Meta.Area)
	if area == "" {
		add("area", fmt.Sprintf(
			"missing area; declare one of %s in docs.areas",
			strings.Join(cfg.AreaNames(), ", "),
		))
		return
	}
	if _, ok := cfg.Areas[area]; !ok {
		add("area", fmt.Sprintf(
			"area %q is not declared in docs.areas; declared areas: %s",
			area,
			strings.Join(cfg.AreaNames(), ", "),
		))
	}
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
		case !slices.Contains(idTypes[id], "decision"):
			add("replaces", fmt.Sprintf("replaced doc %q is not a decision", id))
		}
	}
}
