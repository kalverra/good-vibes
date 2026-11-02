package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
)

// modelID is a model id split into the parts a person reads: who serves it,
// what it is called, and whether it is a router.
type modelID struct {
	// Provider is the first path segment, the service that serves the model.
	Provider string
	// Name is the readable model name, without the provider's path noise.
	Name string
	// Kind is "models" or "routers" when the id carries that path segment.
	Kind string
}

// parseModelID splits an OpenCode-style id such as
// "fireworks-ai/accounts/fireworks/models/glm-5p3". A plain id with no slash
// keeps its whole value as the name.
func parseModelID(id string) modelID {
	id = strings.TrimSpace(id)
	provider, rest, found := strings.Cut(id, "/")
	if !found {
		return modelID{Name: id}
	}
	parts := strings.Split(rest, "/")
	kind := ""
	name := rest
	if len(parts) >= 2 {
		switch parts[len(parts)-2] {
		case "models", "routers":
			kind = parts[len(parts)-2]
			name = parts[len(parts)-1]
		}
	}
	return modelID{Provider: provider, Name: name, Kind: kind}
}

// plain is the id as a short, unstyled label: "provider/name" or "name".
func (m modelID) plain() string {
	if m.Provider == "" {
		return m.Name
	}
	return m.Provider + "/" + m.Name
}

// styledModel renders a model id with a colored provider tag and, for router
// ids, a tag that says so. The tags make the source readable at a glance.
func styledModel(id string) string {
	parts := parseModelID(id)
	if parts.Provider == "" {
		return parts.Name
	}
	label := providerTag(parts.Provider) + " " + parts.Name
	if parts.Kind == "routers" {
		label += " " + kindTag("router")
	}
	return label
}

// styledModelChoice renders a menu row for one model choice.
func styledModelChoice(choice ModelChoice) string {
	if choice.Model == "" || choice.Model == "custom" {
		return choice.Label
	}
	label := styledModel(choice.Model)
	if choice.Tier != "" {
		label = tierTag(choice.Tier) + " " + label
	}
	return label
}

// modelRowLabel aligns a compact score and price at the right edge of a model
// row. It drops the score first and then the price when the row is too narrow
// to keep everything readable.
func modelRowLabel(label string, price *pricing.Price, score *quality.Score, width int) string {
	if width <= 0 {
		return fit(label, width)
	}
	right := rowDetail(price, score)
	if right == "" {
		return fit(label, width)
	}
	rightWidth := lipgloss.Width(right)
	labelWidth := width - rightWidth - 1
	if labelWidth < 12 && score != nil {
		right = rowDetail(price, nil)
		rightWidth = lipgloss.Width(right)
		labelWidth = width - rightWidth - 1
	}
	if labelWidth < 12 || rightWidth == 0 {
		return fit(label, width)
	}
	label = fit(label, labelWidth)
	gap := max(width-lipgloss.Width(label)-rightWidth, 1)
	return label + strings.Repeat(" ", gap) + right
}

// rowDetail renders the compact score and price for the right edge of a row.
func rowDetail(price *pricing.Price, score *quality.Score) string {
	var parts []string
	if score != nil {
		if compact := score.Compact(); compact != "" {
			parts = append(parts, subtleStyle.Render(compact))
		}
	}
	if price != nil {
		parts = append(parts, subtleStyle.Render(price.Compact()))
	}
	return strings.Join(parts, "  ")
}

// styledRoleLabel renders a role with the same tags as the model list. The
// model argument is the resolved model for a tier role.
func styledRoleLabel(role orchestrate.Role, model string) string {
	switch {
	case role.Model != "":
		return role.Harness + " · " + styledModel(role.Model)
	case role.Tier != "":
		label := role.Harness + " · " + tierTag(role.Tier)
		if model != "" {
			label += " " + styledModel(model)
		}
		return label
	default:
		return role.Harness + " · default"
	}
}

// providerTag colors a provider name consistently across screens.
func providerTag(provider string) string {
	return tag(provider, providerColor(provider))
}

// tierTag marks a configured favorite tier.
func tierTag(tier string) string {
	return tag(tier, tierColor(tier))
}

// kindTag marks a non-default model kind such as a router.
func kindTag(kind string) string {
	return tag(kind, colorYellow)
}

// tag renders a bracketed label. The brackets keep it readable when the
// terminal has no color.
func tag(text string, c color.Color) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(c).
		Render("[" + text + "]")
}

// tagPalette is the set of provider tag colors. Bright colors stay readable on
// both dark and light terminals.
var tagPalette = []color.Color{
	colorCyan,
	colorPink,
	colorGreen,
	colorYellow,
	lipgloss.Color("#B388FF"),
	lipgloss.Color("#FF9E64"),
	lipgloss.Color("#7AA2F7"),
	lipgloss.Color("#73DACA"),
}

// providerColor picks a stable tag color for a provider name.
func providerColor(provider string) color.Color {
	var hash int
	for _, r := range provider {
		hash = (hash*31 + int(r)) & 0x7fffffff
	}
	return tagPalette[hash%len(tagPalette)]
}

// tierColor gives the well-known tiers a fixed color and hashes the rest.
func tierColor(tier string) color.Color {
	switch strings.ToLower(tier) {
	case "top":
		return colorGreen
	case "mid":
		return colorCyan
	case "fast":
		return colorYellow
	default:
		return providerColor(tier)
	}
}
