package docs

import (
	"fmt"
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
