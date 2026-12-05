// Package pricing reads model pricing from models.dev and resolves it for a
// harness model id. A catalog is cached under the user cache directory so the
// picker stays fast and offline-safe.
package pricing

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Price is one model's published cost in USD per million tokens.
type Price struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
	// CacheWrite1h is the 1-hour cache write rate. Zero means the provider
	// publishes none, so Estimate falls back to CacheWrite.
	CacheWrite1h float64
	// Mode names the service tier the price belongs to, such as "priority",
	// "fast", or "flex". Empty means the standard price.
	Mode string
}

// Tokens is one spend's token counts. CacheWrite1h is the part of CacheWrite
// written at the 1-hour lifetime.
type Tokens struct {
	Input        int
	CacheRead    int
	CacheWrite   int
	CacheWrite1h int
	Output       int
}

// Compact renders the input and output price for a narrow menu column.
func (p Price) Compact() string {
	return "$" + formatUSD(p.Input) + "/$" + formatUSD(p.Output)
}

// Detail renders the full price, including cache and tier details.
func (p Price) Detail() string {
	text := "$" + formatUSD(p.Input) + " in · $" + formatUSD(p.Output) + " out per 1M"
	if p.CacheRead > 0 {
		text += " · cache read $" + formatUSD(p.CacheRead)
	}
	if p.CacheWrite > 0 {
		text += " · cache write $" + formatUSD(p.CacheWrite)
	}
	if p.Mode != "" {
		text += " · " + p.Mode + " pricing"
	}
	return text
}

// Estimate prices token counts at this rate. Fresh input is input minus both
// cache parts. A zero cache rate falls back to the input rate. The 1-hour part
// of the writes prices at CacheWrite1h, falling back to CacheWrite and then
// input; the rest prices at CacheWrite.
func (p Price) Estimate(t Tokens) float64 {
	fresh := max(t.Input-t.CacheRead-t.CacheWrite, 0)
	readRate := p.CacheRead
	if readRate == 0 {
		readRate = p.Input
	}
	writeRate := p.CacheWrite
	if writeRate == 0 {
		writeRate = p.Input
	}
	write1hRate := p.CacheWrite1h
	if write1hRate == 0 {
		write1hRate = writeRate
	}
	write5m := max(t.CacheWrite-t.CacheWrite1h, 0)
	return (float64(fresh)*p.Input +
		float64(t.CacheRead)*readRate +
		float64(write5m)*writeRate +
		float64(t.CacheWrite1h)*write1hRate +
		float64(t.Output)*p.Output) / 1_000_000
}

// formatUSD keeps at least two decimals and trims floating-point noise for
// sub-cent prices such as a $0.125 cache read.
func formatUSD(value float64) string {
	text := strconv.FormatFloat(math.Round(value*1e6)/1e6, 'f', -1, 64)
	dot := strings.IndexByte(text, '.')
	if dot < 0 {
		return text + ".00"
	}
	for len(text)-dot-1 < 2 {
		text += "0"
	}
	return text
}

// Catalog is the pricing data for every provider models.dev knows.
type Catalog struct {
	providers map[string]map[string]model
}

// model is the pricing fields kept for one provider model.
type model struct {
	name      string
	canonical string
	cost      *cost
	modes     map[string]cost
}

// cost is a raw price block. Missing fields stay nil so a half-published price
// does not look free.
type cost struct {
	input        *float64
	output       *float64
	cacheRead    *float64
	cacheWrite   *float64
	cacheWrite1h *float64
}

// New builds a catalog from provider -> model -> standard price. Mode-specific
// variants come from models.dev; tests and future config overrides use the
// standard price path.
func New(entries map[string]map[string]Price) *Catalog {
	catalog := &Catalog{providers: make(map[string]map[string]model, len(entries))}
	for provider, models := range entries {
		out := make(map[string]model, len(models))
		for id, price := range models {
			input := price.Input
			output := price.Output
			raw := cost{input: &input, output: &output}
			if price.CacheRead > 0 {
				cacheRead := price.CacheRead
				raw.cacheRead = &cacheRead
			}
			if price.CacheWrite > 0 {
				cacheWrite := price.CacheWrite
				raw.cacheWrite = &cacheWrite
			}
			if price.CacheWrite1h > 0 {
				cacheWrite1h := price.CacheWrite1h
				raw.cacheWrite1h = &cacheWrite1h
			}
			out[id] = model{cost: &raw}
		}
		catalog.providers[strings.ToLower(provider)] = out
	}
	return catalog
}

// Len reports how many provider models the catalog holds.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	count := 0
	for _, models := range c.providers {
		count += len(models)
	}
	return count
}

// Price resolves a harness model id. An id with a provider prefix uses that
// provider exactly. A bare id uses the harness's home provider, then a unique
// match across providers. An ambiguous or unknown id returns false instead of
// guessing.
func (c *Catalog) Price(harness, model string) (Price, bool) {
	if c == nil || len(c.providers) == 0 {
		return Price{}, false
	}
	model = strings.TrimSpace(model)
	if model == "" || model == "custom" {
		return Price{}, false
	}
	if provider, rest, found := strings.Cut(model, "/"); found {
		return c.lookup(provider, rest)
	}
	if provider := harnessProvider(harness); provider != "" {
		if price, found := c.lookup(provider, model); found {
			return price, true
		}
	}
	return c.unique(model)
}

// Name resolves a harness model id to the human name models.dev publishes. It
// uses the same matching rules as Price, so a name and a price never disagree
// about which model an id means.
func (c *Catalog) Name(harness, model string) (string, bool) {
	if c == nil || len(c.providers) == 0 {
		return "", false
	}
	model = strings.TrimSpace(model)
	if model == "" || model == "custom" {
		return "", false
	}
	if provider, rest, found := strings.Cut(model, "/"); found {
		return c.lookupName(provider, rest)
	}
	if provider := harnessProvider(harness); provider != "" {
		if name, found := c.lookupName(provider, model); found {
			return name, true
		}
	}
	return c.uniqueName(model)
}

// harnessProvider maps a harness whose model ids do not carry a provider to
// the provider that serves it.
func harnessProvider(harness string) string {
	switch strings.ToLower(harness) {
	case "claude":
		return "anthropic"
	case "agy":
		return "google"
	default:
		return ""
	}
}

// lookupName finds one provider model's human name, falling back to a service
// tier variant when the id ends with a known mode suffix.
func (c *Catalog) lookupName(provider, model string) (string, bool) {
	models, ok := c.providers[strings.ToLower(provider)]
	if !ok {
		return "", false
	}
	if entry, ok := models[model]; ok {
		if name := entry.humanName(); name != "" {
			return name, true
		}
	}
	for _, suffix := range modeSuffixes {
		base, found := strings.CutSuffix(model, suffix.suffix)
		if !found {
			continue
		}
		if entry, ok := models[base]; ok {
			if name := entry.humanName(); name != "" {
				return name, true
			}
		}
	}
	return "", false
}

// uniqueName returns a name only when exactly one provider publishes the bare
// model id with a usable name.
func (c *Catalog) uniqueName(model string) (string, bool) {
	var found string
	matches := 0
	for _, models := range c.providers {
		entry, ok := models[model]
		if !ok {
			continue
		}
		name := entry.humanName()
		if name == "" {
			continue
		}
		found = name
		matches++
	}
	if matches == 1 {
		return found, true
	}
	return "", false
}

// humanName prefers the display name models.dev publishes and falls back to a
// canonical id when the display name is missing.
func (m model) humanName() string {
	if name := strings.TrimSpace(m.name); name != "" {
		return name
	}
	return strings.TrimSpace(m.canonical)
}

// lookup finds one provider model, falling back to a service-tier variant when
// the id ends with a known mode suffix.
func (c *Catalog) lookup(provider, model string) (Price, bool) {
	models, ok := c.providers[strings.ToLower(provider)]
	if !ok {
		return Price{}, false
	}
	if found, ok := models[model]; ok {
		if price, ok := found.price(""); ok {
			return withCacheWrite1h(provider, price), true
		}
	}
	for _, suffix := range modeSuffixes {
		base, found := strings.CutSuffix(model, suffix.suffix)
		if !found {
			continue
		}
		if entry, ok := models[base]; ok {
			if price, ok := entry.price(suffix.mode); ok {
				return withCacheWrite1h(provider, price), true
			}
		}
	}
	return Price{}, false
}

// anthropicCacheWrite1hRate is Anthropic's published 1-hour cache write
// multiplier on the input rate. models.dev publishes only the 5-minute rate.
const anthropicCacheWrite1hRate = 2

// withCacheWrite1h derives the 1-hour cache write rate for an Anthropic price
// that publishes none. Only the Claude harness reports the split today, and
// every other provider leaves the rate zero so Estimate falls back to
// CacheWrite.
func withCacheWrite1h(provider string, price Price) Price {
	if strings.EqualFold(provider, "anthropic") && price.CacheWrite1h == 0 {
		price.CacheWrite1h = anthropicCacheWrite1hRate * price.Input
	}
	return price
}

// modeSuffixes are model id suffixes that select a models.dev service tier.
var modeSuffixes = []struct {
	suffix string
	mode   string
}{
	{"-priority", "priority"},
	{"-ultrafast", "ultrafast"},
	{"-flex", "flex"},
	{"-fast", "fast"},
	{"-pro", "pro"},
}

// unique returns a price only when exactly one provider publishes the bare
// model id.
func (c *Catalog) unique(model string) (Price, bool) {
	var found Price
	matches := 0
	for provider, models := range c.providers {
		entry, ok := models[model]
		if !ok {
			continue
		}
		price, ok := entry.price("")
		if !ok {
			continue
		}
		found = withCacheWrite1h(provider, price)
		matches++
	}
	if matches == 1 {
		return found, true
	}
	return Price{}, false
}

// price converts a stored cost block to a Price. A mode selects the variant
// cost; without a published variant the id is left unpriced rather than billed
// at the standard rate.
func (m model) price(mode string) (Price, bool) {
	raw := m.cost
	if mode != "" {
		variant, ok := m.modes[mode]
		if !ok {
			return Price{}, false
		}
		raw = &variant
	}
	if raw == nil || raw.input == nil || raw.output == nil {
		return Price{}, false
	}
	price := Price{
		Input:  *raw.input,
		Output: *raw.output,
		Mode:   mode,
	}
	if raw.cacheRead != nil {
		price.CacheRead = *raw.cacheRead
	}
	if raw.cacheWrite != nil {
		price.CacheWrite = *raw.cacheWrite
	}
	if raw.cacheWrite1h != nil {
		price.CacheWrite1h = *raw.cacheWrite1h
	}
	return price, true
}

// apiProvider is the models.dev provider shape.
type apiProvider struct {
	Models map[string]apiModel `json:"models"`
}

// apiModel is the models.dev model shape. Only the pricing fields are kept.
type apiModel struct {
	Name         string   `json:"name"`
	Canonical    string   `json:"canonical_model_id"`
	Cost         *apiCost `json:"cost"`
	Experimental struct {
		Modes map[string]struct {
			Cost *apiCost `json:"cost"`
		} `json:"modes"`
	} `json:"experimental"`
}

// apiCost is a models.dev price block in USD per million tokens.
type apiCost struct {
	Input      *float64 `json:"input"`
	Output     *float64 `json:"output"`
	CacheRead  *float64 `json:"cache_read"`
	CacheWrite *float64 `json:"cache_write"`
}

// Parse reads a models.dev catalog from JSON.
func Parse(r io.Reader) (*Catalog, error) {
	return parseAPI(r)
}

// parseAPI reads the models.dev catalog. Models without a usable price are
// dropped, so a lookup miss means "no published price", not zero.
func parseAPI(r io.Reader) (*Catalog, error) {
	var raw map[string]apiProvider
	if err := json.NewDecoder(r).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode models.dev catalog: %w", err)
	}
	catalog := &Catalog{providers: make(map[string]map[string]model, len(raw))}
	for provider, entry := range raw {
		models := make(map[string]model, len(entry.Models))
		for id, item := range entry.Models {
			base := convertCost(item.Cost)
			modes := make(map[string]cost, len(item.Experimental.Modes))
			for mode, variant := range item.Experimental.Modes {
				if converted := convertCost(variant.Cost); converted != nil {
					modes[mode] = *converted
				}
			}
			if base == nil && len(modes) == 0 {
				continue
			}
			models[id] = model{
				name:      item.Name,
				canonical: item.Canonical,
				cost:      base,
				modes:     modes,
			}
		}
		if len(models) > 0 {
			catalog.providers[strings.ToLower(provider)] = models
		}
	}
	return catalog, nil
}

// convertCost copies an API price block. A block without both input and output
// is unusable for a display price.
func convertCost(raw *apiCost) *cost {
	if raw == nil || raw.Input == nil || raw.Output == nil {
		return nil
	}
	return &cost{
		input:      raw.Input,
		output:     raw.Output,
		cacheRead:  raw.CacheRead,
		cacheWrite: raw.CacheWrite,
	}
}
