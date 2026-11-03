// Package quality reads model quality and speed data from the free Artificial
// Analysis API and resolves it for a harness model id. A catalog is cached
// under the user cache directory so the picker stays fast and offline-safe.
package quality

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const (
	// Attribution credits Artificial Analysis wherever its data appears.
	Attribution = "Artificial Analysis · https://artificialanalysis.ai/leaderboards/models"
	// intelligenceIndex is the composite score the picker shows first.
	intelligenceIndex = "artificial_analysis_intelligence_index"
)

// capability is one published capability index and the short label the UI uses.
type capability struct {
	key   string
	label string
}

// capabilities fixes the order of the six capability indexes.
var capabilities = []capability{
	{"artificial_analysis_finance_and_accounting_index", "finance"},
	{"artificial_analysis_strategy_and_ops_index", "strategy"},
	{"artificial_analysis_legal_index", "legal"},
	{"artificial_analysis_healthcare_and_medical_index", "healthcare"},
	{"artificial_analysis_engineering_index", "engineering"},
	{"artificial_analysis_economics_index", "economics"},
}

// Price is one model's published price in USD per million tokens. It is the
// model-level Artificial Analysis price, not a provider price.
type Price struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

// Compact renders the input and output price for a narrow column.
func (p Price) Compact() string {
	return "$" + formatUSD(p.Input) + "/$" + formatUSD(p.Output)
}

// Detail renders the full model-level price.
func (p Price) Detail() string {
	text := "$" + formatUSD(p.Input) + " in · $" + formatUSD(p.Output) + " out per 1M"
	if p.CacheRead > 0 {
		text += " · cache read $" + formatUSD(p.CacheRead)
	}
	if p.CacheWrite > 0 {
		text += " · cache write $" + formatUSD(p.CacheWrite)
	}
	return text
}

// Score is one model's published quality, speed, and list price.
type Score struct {
	ID                      string             `json:"id,omitempty"`
	Name                    string             `json:"name,omitempty"`
	Slug                    string             `json:"slug,omitempty"`
	Creator                 string             `json:"creator,omitempty"`
	Evaluations             map[string]float64 `json:"evaluations,omitempty"`
	Price                   *Price             `json:"price,omitempty"`
	OutputTokensPerSecond   *float64           `json:"output_tokens_per_second,omitempty"`
	TimeToFirstTokenSeconds *float64           `json:"time_to_first_token_seconds,omitempty"`
}

// Intelligence returns the Intelligence Index when the source published it.
// It is a general composite, not a programming score.
func (s Score) Intelligence() (float64, bool) {
	return s.evaluation(intelligenceIndex)
}

// CapabilityScore is one published capability index.
type CapabilityScore struct {
	Label string
	Score float64
}

// Capabilities returns the six capability indexes in a fixed order, skipping
// the ones the source left null.
func (s Score) Capabilities() []CapabilityScore {
	out := make([]CapabilityScore, 0, len(capabilities))
	for _, item := range capabilities {
		if value, ok := s.evaluation(item.key); ok {
			out = append(out, CapabilityScore{Label: item.label, Score: value})
		}
	}
	return out
}

// IntelligenceLabel renders the short intelligence score for a column, or an
// empty string when the source did not publish one.
func (s Score) IntelligenceLabel() string {
	if value, ok := s.Intelligence(); ok {
		return "IQ " + formatScore(value)
	}
	return ""
}

// SpeedLabel renders the short output speed for a column, or an empty string
// when the source did not publish one.
func (s Score) SpeedLabel() string {
	if s.OutputTokensPerSecond != nil {
		return fmt.Sprintf("%.0f t/s", *s.OutputTokensPerSecond)
	}
	return ""
}

// Compact renders the shortest useful quality signal for a model row.
func (s Score) Compact() string {
	var parts []string
	if label := s.IntelligenceLabel(); label != "" {
		parts = append(parts, label)
	}
	if label := s.SpeedLabel(); label != "" {
		parts = append(parts, label)
	}
	return strings.Join(parts, " · ")
}

// Detail renders the full quality line without claiming a programming score.
func (s Score) Detail() string {
	var parts []string
	if value, ok := s.Intelligence(); ok {
		parts = append(parts, "Intelligence "+formatScore(value))
	}
	if s.OutputTokensPerSecond != nil {
		parts = append(parts, fmt.Sprintf("%.0f tok/s", *s.OutputTokensPerSecond))
	}
	if s.TimeToFirstTokenSeconds != nil {
		parts = append(parts, "TTFT "+formatSeconds(*s.TimeToFirstTokenSeconds))
	}
	return strings.Join(parts, " · ")
}

// CapabilityLine renders the published capability indexes, including
// Engineering, as short labels.
func (s Score) CapabilityLine() string {
	scores := s.Capabilities()
	if len(scores) == 0 {
		return ""
	}
	parts := make([]string, 0, len(scores))
	for _, item := range scores {
		parts = append(parts, item.Label+" "+formatScore(item.Score))
	}
	return strings.Join(parts, " · ")
}

// evaluation reads one published index.
func (s Score) evaluation(key string) (float64, bool) {
	if s.Evaluations == nil {
		return 0, false
	}
	value, ok := s.Evaluations[key]
	return value, ok
}

// Catalog indexes every model by normalized slug and name.
type Catalog struct {
	models []Score
	index  map[string][]int
}

// New builds a catalog from parsed scores.
func New(models []Score) *Catalog {
	catalog := &Catalog{
		models: models,
		index:  make(map[string][]int, len(models)*2),
	}
	for i, model := range models {
		seen := make(map[string]bool, 2)
		for _, raw := range []string{model.Slug, model.Name} {
			key := normalize(raw)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			catalog.index[key] = append(catalog.index[key], i)
		}
	}
	return catalog
}

// Len reports how many models the catalog holds.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	return len(c.models)
}

// Score resolves a harness model id. It matches a normalized slug or name only
// when the result is unique, or when the provider prefix identifies the
// creator. An unknown or ambiguous id returns false instead of guessing.
func (c *Catalog) Score(harness, model string) (Score, bool) {
	if c == nil || len(c.models) == 0 {
		return Score{}, false
	}
	model = strings.TrimSpace(model)
	if model == "" || model == "custom" {
		return Score{}, false
	}
	provider, name := splitModel(model)
	key := normalize(name)
	if key == "" {
		return Score{}, false
	}
	indexes, ok := c.index[key]
	if !ok {
		return Score{}, false
	}
	if len(indexes) == 1 {
		return c.models[indexes[0]], true
	}
	provider = providerAlias(provider, harness)
	if provider == "" {
		return Score{}, false
	}
	matches := c.byCreator(indexes, provider)
	if len(matches) == 1 {
		return c.models[matches[0]], true
	}
	return Score{}, false
}

// splitModel separates the provider prefix and the readable model name, using
// the same path rules as the picker.
func splitModel(model string) (provider, name string) {
	provider, rest, found := strings.Cut(model, "/")
	if !found {
		return "", model
	}
	parts := strings.Split(rest, "/")
	if len(parts) >= 2 {
		switch parts[len(parts)-2] {
		case "models", "routers":
			return provider, parts[len(parts)-1]
		}
	}
	return provider, rest
}

// providerAlias maps a harness to its home provider when the id has no prefix.
func providerAlias(provider, harness string) string {
	if provider != "" {
		return provider
	}
	switch strings.ToLower(harness) {
	case "claude":
		return "anthropic"
	case "agy":
		return "google"
	default:
		return ""
	}
}

// byCreator keeps only candidates whose creator matches the provider.
func (c *Catalog) byCreator(indexes []int, provider string) []int {
	want := normalize(provider)
	if len(want) < 3 {
		return nil
	}
	var matches []int
	for _, index := range indexes {
		creator := normalize(c.models[index].Creator)
		if creator == "" {
			continue
		}
		if creator == want || strings.Contains(creator, want) || strings.Contains(want, creator) {
			matches = append(matches, index)
		}
	}
	return matches
}

// normalize turns a harness id or a published name into a comparison key. It
// removes provider path noise, routing suffixes, and punctuation, and reads a
// "p" between digits as a decimal point so "glm-5p3" meets "glm-5-3".
func normalize(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if cut := strings.IndexByte(raw, ':'); cut >= 0 {
		switch raw[cut:] {
		case ":free", ":nitro", ":floor", ":online":
			raw = raw[:cut]
		}
	}
	var decimal strings.Builder
	decimal.Grow(len(raw))
	for i := range len(raw) {
		ch := raw[i]
		if ch == 'p' && i > 0 && i+1 < len(raw) && isDigit(raw[i-1]) && isDigit(raw[i+1]) {
			decimal.WriteByte('.')
			continue
		}
		decimal.WriteByte(ch)
	}
	var key strings.Builder
	key.Grow(decimal.Len())
	for _, r := range decimal.String() {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			key.WriteRune(r)
		}
	}
	return key.String()
}

// isDigit reports whether a byte is an ASCII digit.
func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

// formatScore keeps one decimal place and trims a trailing ".0".
func formatScore(value float64) string {
	text := strconv.FormatFloat(value, 'f', 1, 64)
	return strings.TrimSuffix(text, ".0")
}

// formatSeconds keeps one decimal place for latency.
func formatSeconds(value float64) string {
	return strconv.FormatFloat(value, 'f', 1, 64) + "s"
}

// formatUSD keeps at least two decimals and trims floating-point noise.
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

// apiResponse is the free language-model list response.
type apiResponse struct {
	Data       []apiModel `json:"data"`
	Pagination struct {
		Page       int  `json:"page"`
		TotalPages int  `json:"total_pages"`
		HasMore    bool `json:"has_more"`
	} `json:"pagination"`
}

// apiModel is the free-tier model shape. Unknown evaluation keys are kept, so a
// new index does not need a parser change.
type apiModel struct {
	ID           string              `json:"id"`
	Name         string              `json:"name"`
	Slug         string              `json:"slug"`
	ModelCreator apiCreator          `json:"model_creator"`
	Evaluations  map[string]*float64 `json:"evaluations"`
	Pricing      *apiPricing         `json:"pricing"`
	Performance  *apiPerformance     `json:"performance"`
	// Older documented responses put speed and latency at the top level.
	MedianOutputTokensPerSecond   *float64 `json:"median_output_tokens_per_second"`
	MedianTimeToFirstTokenSeconds *float64 `json:"median_time_to_first_token_seconds"`
}

// apiCreator is the model creator block.
type apiCreator struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}

// apiPricing is the free-tier model-level price block.
type apiPricing struct {
	Input      *float64 `json:"price_1m_input_tokens"`
	Output     *float64 `json:"price_1m_output_tokens"`
	CacheRead  *float64 `json:"price_1m_cache_hit_tokens"`
	CacheWrite *float64 `json:"price_1m_cache_write_tokens"`
}

// apiPerformance is the free-tier median performance block.
type apiPerformance struct {
	MedianOutputTokensPerSecond   *float64 `json:"median_output_tokens_per_second"`
	MedianTimeToFirstTokenSeconds *float64 `json:"median_time_to_first_token_seconds"`
}

// Parse reads one free-API page into a catalog.
func Parse(r io.Reader) (*Catalog, error) {
	response, err := parseResponse(r)
	if err != nil {
		return nil, err
	}
	return New(convertModels(response.Data)), nil
}

// parseResponse decodes one page.
func parseResponse(r io.Reader) (*apiResponse, error) {
	var response apiResponse
	if err := json.NewDecoder(r).Decode(&response); err != nil {
		return nil, fmt.Errorf("decode Artificial Analysis quality: %w", err)
	}
	return &response, nil
}

// convertModels keeps the fields the picker uses and drops records with nothing
// to show.
func convertModels(items []apiModel) []Score {
	scores := make([]Score, 0, len(items))
	for _, item := range items {
		if strings.TrimSpace(item.Slug) == "" && strings.TrimSpace(item.Name) == "" {
			continue
		}
		score := Score{
			ID:      item.ID,
			Name:    item.Name,
			Slug:    item.Slug,
			Creator: item.ModelCreator.Slug,
		}
		if score.Creator == "" {
			score.Creator = item.ModelCreator.Name
		}
		if len(item.Evaluations) > 0 {
			score.Evaluations = make(map[string]float64, len(item.Evaluations))
			for key, value := range item.Evaluations {
				if value != nil {
					score.Evaluations[key] = *value
				}
			}
		}
		score.OutputTokensPerSecond = item.MedianOutputTokensPerSecond
		score.TimeToFirstTokenSeconds = item.MedianTimeToFirstTokenSeconds
		if item.Performance != nil {
			if item.Performance.MedianOutputTokensPerSecond != nil {
				score.OutputTokensPerSecond = item.Performance.MedianOutputTokensPerSecond
			}
			if item.Performance.MedianTimeToFirstTokenSeconds != nil {
				score.TimeToFirstTokenSeconds = item.Performance.MedianTimeToFirstTokenSeconds
			}
		}
		score.Price = convertPrice(item.Pricing)
		if len(score.Evaluations) == 0 &&
			score.OutputTokensPerSecond == nil &&
			score.TimeToFirstTokenSeconds == nil &&
			score.Price == nil {
			continue
		}
		scores = append(scores, score)
	}
	return scores
}

// convertPrice copies a model-level price. A block without both input and
// output is unusable for a display price.
func convertPrice(raw *apiPricing) *Price {
	if raw == nil || raw.Input == nil || raw.Output == nil {
		return nil
	}
	price := &Price{Input: *raw.Input, Output: *raw.Output}
	if raw.CacheRead != nil {
		price.CacheRead = *raw.CacheRead
	}
	if raw.CacheWrite != nil {
		price.CacheWrite = *raw.CacheWrite
	}
	return price
}
