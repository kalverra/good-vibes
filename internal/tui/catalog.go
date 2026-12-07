// Package tui renders the interactive parts of the implement flow: the agent
// picker and the live run dashboard.
package tui

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/discover"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/quality"
)

// ModelChoice is one exact model a harness can run.
type ModelChoice struct {
	// Label is the menu text, for example "opus".
	Label string
	// Tier is the configured tier name, empty for a custom model.
	Tier string
	// Model is the exact harness model id.
	Model string
	// Name is a human-readable model name from the price or quality source,
	// empty when neither source knows one.
	Name string
	// Price is the published models.dev price, or nil when none is known.
	Price *pricing.Price
	// Quality is the Artificial Analysis score, or nil when the source is off
	// or the model has no confident match.
	Quality *quality.Score
}

// HarnessChoice is one harness and the models a person can pick.
type HarnessChoice struct {
	Name   string
	Models []ModelChoice
	// Installed reports whether discovery found the harness binary.
	Installed bool
	// Checked reports that discovery probed for this harness. A config-only
	// catalog is unchecked, so nothing is marked as missing.
	Checked bool
	// DefaultModel is the harness's own configured default model when known.
	DefaultModel string
}

// Missing reports a configured harness whose binary discovery did not find.
func (h HarnessChoice) Missing() bool {
	return h.Checked && !h.Installed
}

// Catalog is the set of harnesses and models a person can pick from.
type Catalog struct {
	Harnesses []HarnessChoice
	// tiers, prices, and quality keep data the menu may hide, so a role can
	// still name its tier, price, and score.
	tiers   map[string]map[string]string
	prices  *pricing.Catalog
	quality *quality.Catalog
}

// Catalog is the machine the start plan and pair warnings read: its probed
// harnesses, each role's exact model, and the models suggestions rank.
var _ orchestrate.Machine = Catalog{}

// NewCatalog merges discovery into the picker catalog. Configured tiers come
// first as pinned favorites, then discovered models. Ignore lists hide
// choices. A nil discovered slice keeps the config-only behavior.
func NewCatalog(cfg config.Config, discovered []discover.HarnessInfo) Catalog {
	byName := make(map[string]discover.HarnessInfo, len(discovered))
	for _, info := range discovered {
		byName[info.Name] = info
	}
	ignored := stringSet(cfg.Implement.IgnoreHarnesses)
	discovering := discovered != nil

	catalog := Catalog{
		Harnesses: make([]HarnessChoice, 0, len(harness.Names())),
		tiers:     make(map[string]map[string]string, len(cfg.Harness)),
	}
	for name, settings := range cfg.Harness {
		if len(settings.Tiers) == 0 {
			continue
		}
		catalog.tiers[name] = maps.Clone(settings.Tiers)
	}
	for _, name := range harness.Names() {
		if name == "generic" && len(cfg.Harness[name].Command) == 0 {
			continue
		}
		if ignored[name] {
			continue
		}
		info, probed := byName[name]
		if discovering && !info.Installed && !harnessConfigured(cfg, name) {
			continue
		}
		catalog.Harnesses = append(catalog.Harnesses, HarnessChoice{
			Name:      name,
			Models:    harnessModels(cfg, name, info, probed && info.Installed),
			Installed: probed && info.Installed,
			Checked:   probed,
		})
	}
	return catalog
}

// harnessConfigured reports whether a person configured a harness, either by
// naming it in a harness table or by choosing it as a default.
func harnessConfigured(cfg config.Config, name string) bool {
	if name == cfg.DefaultHarness {
		return true
	}
	settings, ok := cfg.Harness[name]
	if !ok {
		return false
	}
	return len(settings.Tiers) > 0 ||
		len(settings.Command) > 0 ||
		settings.ReadOnlyAgent != "" ||
		len(settings.Ignore) > 0
}

// harnessModels lists configured tiers first, then discovered models, minus
// the ignore list and duplicates. addDiscovered is false when the harness is
// not installed, so a stale cache cannot offer models for a missing binary.
func harnessModels(
	cfg config.Config,
	name string,
	info discover.HarnessInfo,
	addDiscovered bool,
) []ModelChoice {
	settings := cfg.Harness[name]
	ignored := stringSet(settings.Ignore)
	tierNames := make([]string, 0, len(settings.Tiers))
	for tier := range settings.Tiers {
		tierNames = append(tierNames, tier)
	}
	sort.Strings(tierNames)

	models := make([]ModelChoice, 0, len(tierNames)+len(info.Models))
	seen := make(map[string]bool, len(tierNames)+len(info.Models))
	for _, tier := range tierNames {
		model := settings.Tiers[tier]
		if ignored[strings.TrimSpace(model)] || seen[model] {
			continue
		}
		models = append(models, ModelChoice{
			Label: model,
			Tier:  tier,
			Model: model,
		})
		seen[model] = true
	}
	if !addDiscovered {
		return models
	}

	found := slices.Clone(info.Models)
	sort.Strings(found)
	for _, model := range found {
		model = strings.TrimSpace(model)
		if model == "" || ignored[model] || seen[model] {
			continue
		}
		models = append(models, ModelChoice{Label: model, Model: model})
		seen[model] = true
	}
	return models
}

// stringSet trims and drops empty values from an ignore list.
func stringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			set[value] = true
		}
	}
	return set
}

// Harness returns one harness choice by name.
func (c Catalog) Harness(name string) (HarnessChoice, bool) {
	for _, choice := range c.Harnesses {
		if choice.Name == name {
			return choice, true
		}
	}
	return HarnessChoice{}, false
}

// ModelFor resolves a role to its exact model. An exact model wins; otherwise
// a configured tier names one. An unknown tier or the harness default returns
// an empty string.
func (c Catalog) ModelFor(role orchestrate.Role) string {
	if role.Model != "" {
		return role.Model
	}
	if role.Tier == "" {
		return ""
	}
	if model := c.tiers[role.Harness][role.Tier]; model != "" {
		return model
	}
	choice, ok := c.Harness(role.Harness)
	if !ok {
		return ""
	}
	for _, model := range choice.Models {
		if model.Tier == role.Tier {
			return model.Model
		}
	}
	return ""
}

// WithDefaultModels returns a copy of the catalog with per-harness default
// models recorded.
func (c Catalog) WithDefaultModels(defaults map[string]string) Catalog {
	if len(defaults) == 0 {
		return c
	}
	c.Harnesses = slices.Clone(c.Harnesses)
	for i := range c.Harnesses {
		if model, ok := defaults[c.Harnesses[i].Name]; ok {
			c.Harnesses[i].DefaultModel = model
		}
	}
	return c
}

// WithPrices attaches models.dev prices to the menu. Every choice keeps its
// price, and the whole catalog stays available for roles whose model an ignore
// list hides.
func (c Catalog) WithPrices(prices *pricing.Catalog) Catalog {
	c.prices = prices
	if prices == nil {
		return c
	}
	harnesses := make([]HarnessChoice, len(c.Harnesses))
	for i, choice := range c.Harnesses {
		models := make([]ModelChoice, len(choice.Models))
		copy(models, choice.Models)
		for j, model := range models {
			models[j].Price = nil
			if name, ok := prices.Name(choice.Name, model.Model); ok {
				models[j].Name = name
			}
			if price, ok := prices.Price(choice.Name, model.Model); ok {
				p := price
				models[j].Price = &p
			}
		}
		choice.Models = models
		harnesses[i] = choice
	}
	c.Harnesses = harnesses
	return c
}

// PriceFor resolves a role's model and returns its published price.
func (c Catalog) PriceFor(role orchestrate.Role) (pricing.Price, bool) {
	if c.prices == nil {
		return pricing.Price{}, false
	}
	model := c.ModelFor(role)
	if model == "" {
		return pricing.Price{}, false
	}
	return c.prices.Price(role.Harness, model)
}

// NameFor resolves a model id to a human-readable name. The provider price
// source wins because it names the exact model a harness runs; the quality
// source covers models the price catalog does not know. An empty result means
// the id is the best label.
func (c Catalog) NameFor(harness, model string) string {
	if model == "" || model == "custom" {
		return ""
	}
	if c.prices != nil {
		if name, ok := c.prices.Name(harness, model); ok {
			return name
		}
	}
	if c.quality != nil {
		if score, ok := c.quality.Score(harness, model); ok {
			if name := strings.TrimSpace(score.Name); name != "" {
				return name
			}
		}
	}
	return ""
}

// HasPrices reports whether the catalog has any pricing data. It lets the UI
// say "no published price" instead of implying pricing failed.
func (c Catalog) HasPrices() bool {
	return c.prices != nil && c.prices.Len() > 0
}

// Prices returns the price catalog attached to the menu. Nil means no prices
// were loaded.
func (c Catalog) Prices() *pricing.Catalog {
	return c.prices
}

// WithQuality attaches Artificial Analysis scores to the menu. Every choice
// keeps its score, and the whole catalog stays available for roles whose model
// an ignore list hides.
func (c Catalog) WithQuality(scores *quality.Catalog) Catalog {
	c.quality = scores
	if scores == nil {
		return c
	}
	harnesses := make([]HarnessChoice, len(c.Harnesses))
	for i, choice := range c.Harnesses {
		models := make([]ModelChoice, len(choice.Models))
		copy(models, choice.Models)
		for j, model := range models {
			models[j].Quality = nil
			if score, ok := scores.Score(choice.Name, model.Model); ok {
				found := score
				models[j].Quality = &found
				if models[j].Name == "" {
					if name := strings.TrimSpace(score.Name); name != "" {
						models[j].Name = name
					}
				}
			}
		}
		choice.Models = models
		harnesses[i] = choice
	}
	c.Harnesses = harnesses
	return c
}

// QualityFor resolves a role's model and returns its Artificial Analysis score.
func (c Catalog) QualityFor(role orchestrate.Role) (quality.Score, bool) {
	if c.quality == nil {
		return quality.Score{}, false
	}
	model := c.ModelFor(role)
	if model == "" {
		return quality.Score{}, false
	}
	return c.quality.Score(role.Harness, model)
}

// HasQuality reports whether the catalog has any quality data. It lets the UI
// credit the source only when a score can appear.
func (c Catalog) HasQuality() bool {
	return c.quality != nil && c.quality.Len() > 0
}

// Blended price weights. A coding turn reads far more input than it writes, so
// the input rate carries most of the cost. The two shares sum to one.
const (
	priceInputShare  = 0.75
	priceOutputShare = 0.25
)

// PairCandidates returns the installed models pair suggestions may rank:
// configured tier favorites, plus discovered models that have both a price and
// a quality score. A catalog that never probed discovery keeps its configured
// favorites so an offline screen still suggests something.
func (c Catalog) PairCandidates() []orchestrate.PairCandidate {
	out := make([]orchestrate.PairCandidate, 0, len(c.Harnesses))
	for _, choice := range c.Harnesses {
		if choice.Missing() {
			continue
		}
		for _, model := range choice.Models {
			if model.Tier == "" && (!choice.Installed || model.Price == nil || model.Quality == nil) {
				continue
			}
			candidate := orchestrate.PairCandidate{
				Role:   roleFromChoice(choice.Name, model),
				Name:   model.Name,
				Family: Family(choice.Name, model.Model, model.Quality),
				Tier:   model.Tier,
			}
			if model.Quality != nil {
				candidate.IQ, _ = model.Quality.Intelligence()
			}
			if model.Price != nil {
				candidate.Price = blendedPrice(*model.Price)
			}
			out = append(out, candidate)
		}
	}
	return out
}

// blendedPrice folds a published input and output rate into one $/Mtok value
// the ranking can compare.
func blendedPrice(price pricing.Price) float64 {
	return price.Input*priceInputShare + price.Output*priceOutputShare
}

// PairHarnesses reports what discovery found for every harness it probed. A
// harness that was never probed is absent, so neither a warning nor a used
// lineup claims an unchecked harness is missing.
func (c Catalog) PairHarnesses() map[string]orchestrate.PairHarness {
	out := make(map[string]orchestrate.PairHarness, len(c.Harnesses))
	for _, choice := range c.Harnesses {
		if !choice.Checked {
			continue
		}
		models := make([]string, 0, len(choice.Models))
		for _, model := range choice.Models {
			if model.Model != "" {
				models = append(models, model.Model)
			}
		}
		out[choice.Name] = orchestrate.PairHarness{
			Installed: choice.Installed,
			Models:    models,
		}
	}
	return out
}

// First returns the first installed harness, or the first harness when
// discovery found nothing installed, or a claude fallback for an empty
// catalog.
func (c Catalog) First() HarnessChoice {
	for _, choice := range c.Harnesses {
		if choice.Installed {
			return choice
		}
	}
	if len(c.Harnesses) > 0 {
		return c.Harnesses[0]
	}
	return HarnessChoice{Name: "claude"}
}

// DefaultReviewer returns a reviewer role to start from: a strong configured
// tier of the worker's harness, or the harness default.
func (c Catalog) DefaultReviewer(worker orchestrate.Role) orchestrate.Role {
	choice, ok := c.Harness(worker.Harness)
	if !ok {
		return orchestrate.Role{Harness: worker.Harness}
	}
	for _, preferred := range []string{"top", "mid", "fast"} {
		for _, model := range choice.Models {
			if model.Tier == preferred {
				return orchestrate.Role{Harness: choice.Name, Tier: model.Tier}
			}
		}
	}
	if len(choice.Models) > 0 && choice.Models[0].Tier != "" {
		return orchestrate.Role{Harness: choice.Name, Tier: choice.Models[0].Tier}
	}
	return orchestrate.Role{Harness: choice.Name}
}

// RoleLabel renders a role for menus and cards. A provider-prefixed model id
// is shortened to "provider/name"; the editor shows the exact id. A role's
// effort follows the model, and a harness default named with an effort shows
// the level instead of "default".
func RoleLabel(role orchestrate.Role) string {
	effort := shownEffort(role)
	switch {
	case role.Model != "":
		return joinEffort(role.Harness+" · "+parseModelID(role.Model).plain(), effort)
	case role.Tier != "":
		return joinEffort(role.Harness+" · "+role.Tier, effort)
	case effort != "":
		return role.Harness + " · " + effort
	default:
		return role.Harness + " · default"
	}
}

// joinEffort appends an effort level to a plain role label.
func joinEffort(label, effort string) string {
	if effort == "" {
		return label
	}
	return label + " · " + effort
}

// PhaseLabel renders a phase without repeating a name that already starts with
// "Phase".
func PhaseLabel(number int, name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Sprintf("Phase %d", number)
	}
	if strings.HasPrefix(strings.ToLower(name), "phase ") {
		return name
	}
	return fmt.Sprintf("Phase %d: %s", number, name)
}

// roleFromChoice builds a role from a harness and an exact model.
func roleFromChoice(harnessName string, model ModelChoice) orchestrate.Role {
	if model.Model != "" {
		return orchestrate.Role{Harness: harnessName, Model: model.Model}
	}
	if model.Tier != "" {
		return orchestrate.Role{Harness: harnessName, Tier: model.Tier}
	}
	return orchestrate.Role{Harness: harnessName}
}

// roleInCatalog reports whether a role's harness is in the catalog.
func roleInCatalog(role orchestrate.Role, catalog Catalog) bool {
	_, ok := catalog.Harness(role.Harness)
	return ok
}
