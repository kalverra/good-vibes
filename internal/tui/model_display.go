package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/kalverra/good-vibes/internal/harness"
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

// styledModelNamed renders a model id with a human name when one is known. The
// provider tag keeps the source visible, and the model name takes its vendor's
// color so Claude, GPT, and Gemini rows are easy to tell apart.
func styledModelNamed(id, name string) string {
	parts := parseModelID(id)
	display := strings.TrimSpace(name)
	if display == "" {
		display = parts.Name
	}
	if display == "" {
		return ""
	}
	label := lipgloss.NewStyle().
		Foreground(modelColor(id, display)).
		Render(display)
	if parts.Provider == "" {
		return label
	}
	label = providerTag(parts.Provider) + " " + label
	if parts.Kind == "routers" {
		label += " " + kindTag("router")
	}
	return label
}

// styledModelName renders only the model's identity: its human name when one
// is known, else a readable id. Provider and router tags belong to the model
// menu, not the role identity.
func styledModelName(id, name string) string {
	display := strings.TrimSpace(name)
	if display == "" {
		display = parseModelID(id).plain()
	}
	if display == "" {
		return ""
	}
	return lipgloss.NewStyle().Foreground(modelColor(id, display)).Render(display)
}

// model table columns keep IQ, speed, and price in the same place on every
// row. The name column is capped so the stats stay near the left edge instead
// of drifting to the far right of a wide terminal.
const (
	modelNameColumnMax = 48
	modelColumnGap     = 2
	modelIQWidth       = 8
	modelSpeedWidth    = 9
	modelPriceWidth    = 16
)

// modelRowLabel renders one model row as a small table: a padded name column,
// then aligned IQ, speed, and price columns. showQuality and showPrice reserve
// a column even when one model has no data, so rows stay lined up. A narrow
// row falls back to the compact right edge layout.
func modelRowLabel(
	label string,
	price *pricing.Price,
	score *quality.Score,
	width int,
	showQuality, showPrice bool,
) string {
	if width <= 0 {
		return fit(label, width)
	}
	showQuality = showQuality || score != nil
	showPrice = showPrice || price != nil
	statsWidth := modelStatsWidth(showQuality, showPrice)
	if statsWidth == 0 {
		return fit(label, width)
	}
	nameWidth := min(modelNameColumnMax, width-statsWidth-modelColumnGap)
	if nameWidth < 12 {
		return compactModelRow(label, price, score, width)
	}
	name := padCell(fit(label, nameWidth), nameWidth)
	stats := modelStats(price, score, showQuality, showPrice)
	return strings.TrimRight(name+strings.Repeat(" ", modelColumnGap)+stats, " ")
}

// modelStatsWidth is the room the reserved stat columns take.
func modelStatsWidth(showQuality, showPrice bool) int {
	width := 0
	if showQuality {
		width += modelIQWidth + modelColumnGap + modelSpeedWidth + modelColumnGap
	}
	if showPrice {
		width += modelPriceWidth
	}
	return width
}

// modelStats renders the aligned stat columns. Empty cells stay blank so a
// row without a score still puts its price under the price column.
func modelStats(price *pricing.Price, score *quality.Score, showQuality, showPrice bool) string {
	var b strings.Builder
	if showQuality {
		iq, speed := "", ""
		if score != nil {
			iq = score.IntelligenceLabel()
			speed = score.SpeedLabel()
		}
		b.WriteString(padCell(subtleStyle.Render(iq), modelIQWidth))
		b.WriteString(strings.Repeat(" ", modelColumnGap))
		b.WriteString(padCell(subtleStyle.Render(speed), modelSpeedWidth))
		b.WriteString(strings.Repeat(" ", modelColumnGap))
	}
	if showPrice && price != nil {
		b.WriteString(subtleStyle.Render(price.Compact()))
	}
	return strings.TrimRight(b.String(), " ")
}

// padCell pads text to a visible width, measuring styled text correctly.
func padCell(text string, width int) string {
	if gap := width - lipgloss.Width(text); gap > 0 {
		return text + strings.Repeat(" ", gap)
	}
	return text
}

// compactModelRow is the narrow fallback: it aligns a short detail string at
// the right edge and drops the score before the price.
func compactModelRow(label string, price *pricing.Price, score *quality.Score, width int) string {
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

// shownEffort is the effort a role's label should name. A harness that encodes
// effort in its model slug (agy) has no separate level to show, and an unknown
// harness cannot apply one, so neither adds a suffix.
func shownEffort(role orchestrate.Role) string {
	if !harness.SupportsEffort(role.Harness) {
		return ""
	}
	return role.Effort
}

// roleEffortLabel appends a role's reasoning effort to an identity. render
// styles the suffix for the calling screen.
func roleEffortLabel(identity, effort string, render func(...string) string) string {
	if effort == "" {
		return identity
	}
	return identity + render(" · "+effort)
}

// roleIdentityLabel renders a role identity with its effort suffix. A harness
// default says "default" unless the role names an effort, which replaces it.
// render styles the suffix for the calling screen.
func roleIdentityLabel(identity, effort string, harnessDefault bool, render func(...string) string) string {
	if effort == "" && harnessDefault {
		effort = "default"
	}
	return roleEffortLabel(identity, effort, render)
}

// plainSuffix renders a label suffix as plain text.
func plainSuffix(text ...string) string { return strings.Join(text, "") }

// styledRoleLabel renders a role's picker identity: the harness and the
// concrete model a person will run. A tier resolves through the catalog; an
// unknown name falls back to a readable id, an unresolved tier says so, and a
// harness default stays explicit unless an effort names the level instead.
func styledRoleLabel(role orchestrate.Role, catalog Catalog) string {
	identity := styledHarness(role.Harness)
	effort := shownEffort(role)
	harnessDefault := false
	switch {
	case role.Model != "":
		identity += " · " + styledModelName(role.Model, catalog.NameFor(role.Harness, role.Model))
	case role.Tier != "":
		model := catalog.ModelFor(role)
		if model == "" {
			identity += " · " + subtleStyle.Render("model unavailable")
		} else {
			identity += " · " + styledModelName(model, catalog.NameFor(role.Harness, model))
		}
	default:
		harnessDefault = true
	}
	return roleIdentityLabel(identity, effort, harnessDefault, subtleStyle.Render)
}

// styledHarness colors a harness name with its vendor's brand color.
func styledHarness(name string) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(providerColor(name)).
		Render(name)
}

// providerTag colors a provider name consistently across screens.
func providerTag(provider string) string {
	return tag(provider, providerColor(provider))
}

// kindTag marks a non-default model kind such as a router.
func kindTag(kind string) string {
	return tag(kind, colorWarn)
}

// tag renders a bracketed label. The brackets keep it readable when the
// terminal has no color.
func tag(text string, c color.Color) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(c).
		Render("[" + text + "]")
}

// Vendor brand colors. They stay readable on both dark and light terminals and
// make a harness or model family recognizable before a person reads the name.
var (
	colorClaude    = lipgloss.Color("#D97757") // Anthropic terracotta
	colorOpenAI    = lipgloss.Color("#10A37F")
	colorGoogle    = lipgloss.Color("#4285F4")
	colorFireworks = lipgloss.Color("#FF6D00")
	colorOpenCode  = lipgloss.Color("#9D7CFF")
	colorGitHub    = lipgloss.Color("#8957E5")
	colorDeepSeek  = lipgloss.Color("#4D6BFE")
	colorMistral   = lipgloss.Color("#FF7000")
	colorMeta      = lipgloss.Color("#0866FF")
	colorQwen      = lipgloss.Color("#615CED")
	colorKimi      = lipgloss.Color("#16A085")
	colorGLM       = lipgloss.Color("#3B82F6")
	colorXAI       = lipgloss.Color("#C9C9C9")
)

// brandColors maps a provider or harness name to its vendor color.
var brandColors = map[string]color.Color{
	"claude":         colorClaude,
	"anthropic":      colorClaude,
	"openai":         colorOpenAI,
	"gpt":            colorOpenAI,
	"codex":          colorOpenAI,
	"google":         colorGoogle,
	"gemini":         colorGoogle,
	"agy":            colorGoogle,
	"fireworks-ai":   colorFireworks,
	"fireworks":      colorFireworks,
	"opencode":       colorOpenCode,
	"github-copilot": colorGitHub,
	"github":         colorGitHub,
	"deepseek":       colorDeepSeek,
	"mistral":        colorMistral,
	"mistralai":      colorMistral,
	"meta":           colorMeta,
	"llama":          colorMeta,
	"qwen":           colorQwen,
	"alibaba":        colorQwen,
	"kimi":           colorKimi,
	"moonshot":       colorKimi,
	"moonshotai":     colorKimi,
	"z-ai":           colorGLM,
	"zai":            colorGLM,
	"glm":            colorGLM,
	"xai":            colorXAI,
	"grok":           colorXAI,
}

// tagPalette is the fallback set of provider tag colors. Bright colors stay
// readable on both dark and light terminals.
var tagPalette = []color.Color{
	lipgloss.Color("#F7768E"),
	lipgloss.Color("#9ECE6A"),
	lipgloss.Color("#E0AF68"),
	lipgloss.Color("#BB9AF7"),
	lipgloss.Color("#B388FF"),
	lipgloss.Color("#FF9E64"),
	lipgloss.Color("#7AA2F7"),
	lipgloss.Color("#73DACA"),
}

// providerColor picks a vendor brand color when one is known, then a stable
// palette color for everyone else.
func providerColor(provider string) color.Color {
	if c, ok := brandColors[strings.ToLower(strings.TrimSpace(provider))]; ok {
		return c
	}
	var hash int
	for _, r := range provider {
		hash = (hash*31 + int(r)) & 0x7fffffff
	}
	return tagPalette[hash%len(tagPalette)]
}

// familyKeywords maps a lower-case token to the model family it names. Color
// and family both read this one table, so a new vendor needs one row.
var familyKeywords = []struct {
	keyword string
	family  string
}{
	{"claude", "claude"},
	{"anthropic", "claude"},
	{"gemini", "gemini"},
	{"google", "gemini"},
	{"gpt", "gpt"},
	{"openai", "gpt"},
	{"deepseek", "deepseek"},
	{"glm", "glm"},
	{"z-ai", "glm"},
	{"zai", "glm"},
	{"qwen", "qwen"},
	{"alibaba", "qwen"},
	{"kimi", "kimi"},
	{"moonshot", "kimi"},
	{"llama", "llama"},
	{"meta", "llama"},
	{"mistral", "mistral"},
	{"grok", "grok"},
	{"xai", "grok"},
}

// Family names a model's family: the quality source's creator when it has one,
// else the first keyword in the model name, else the harness. An empty result
// means no family is known.
func Family(harness, model string, score *quality.Score) string {
	if score != nil {
		if family := familyFor(score.Creator); family != "" {
			return family
		}
	}
	if family := familyFor(model); family != "" {
		return family
	}
	return familyFor(harness)
}

// familyFor finds the first family keyword in a piece of text.
func familyFor(text string) string {
	haystack := strings.ToLower(text)
	for _, entry := range familyKeywords {
		if strings.Contains(haystack, entry.keyword) {
			return entry.family
		}
	}
	return ""
}

// modelColor picks a vendor color from the model family first, because a
// marketplace such as fireworks-ai serves models from many vendors.
func modelColor(id, name string) color.Color {
	if family := Family("", name+" "+id, nil); family != "" {
		return providerColor(family)
	}
	if parts := parseModelID(id); parts.Provider != "" {
		return providerColor(parts.Provider)
	}
	return colorText
}
