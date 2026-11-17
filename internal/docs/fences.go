package docs

import (
	"fmt"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// lintFenceMarkers reports a good-vibes:unchecked marker that cannot do its
// job: one with no reason, or one with no fence below it. The rule runs without
// a fence check, and whether or not the fence's language is configured, so a
// marker is valid before a project turns a language on.
func lintFenceMarkers(doc *Doc, add func(rule, message string)) {
	fences, stray := markdown.Fences(doc.Body)
	for _, fence := range fences {
		if fence.Marker == nil || fence.Marker.Reason != "" {
			continue
		}
		add("fence-marker", fmt.Sprintf(
			"line %d: good-vibes:unchecked marker has no reason",
			fileLine(doc, fence.Marker.Line),
		))
	}
	for _, marker := range stray {
		add("fence-marker", fmt.Sprintf(
			"line %d: good-vibes:unchecked marker has no fence below it",
			fileLine(doc, marker.Line),
		))
	}
}
