package tui

import (
	"math"
	"time"
)

// sparklineBars are the Unicode bars from lowest to highest. Five levels keep
// the sparkline readable in a narrow card.
var sparklineBars = []rune{'▁', '▂', '▄', '▆', '█'}

// sparklineWindow is how many throughput samples a sparkline shows.
const sparklineWindow = 5

// throughputSample is one cumulative output-token reading at a point in time.
type throughputSample struct {
	at     time.Time
	tokens int
}

// throughputTracker keeps a rolling window of cumulative output-token counts
// and turns them into per-second rates for a card sparkline.
type throughputTracker struct {
	samples []throughputSample
}

// add records the agent's cumulative output-token count. A counter that moves
// backwards resets the window, and old samples fall off the front.
func (t *throughputTracker) add(at time.Time, tokens int) {
	if n := len(t.samples); n > 0 && tokens < t.samples[n-1].tokens {
		t.samples = nil
	}
	if n := len(t.samples); n > 0 && at.Before(t.samples[n-1].at) {
		t.samples = nil
	}
	t.samples = append(t.samples, throughputSample{at: at, tokens: tokens})
	if limit := sparklineWindow + 1; len(t.samples) > limit {
		t.samples = t.samples[len(t.samples)-limit:]
	}
}

// rates returns output tokens per second between the buffered samples.
func (t *throughputTracker) rates() []float64 {
	return throughputRates(t.samples)
}

// render draws the tracker as a five-bar sparkline.
func (t *throughputTracker) render() string {
	return sparkline(t.rates())
}

// throughputRates turns cumulative token counts into tokens-per-second deltas.
// A sample with no elapsed time or no new tokens contributes a zero rate.
func throughputRates(samples []throughputSample) []float64 {
	rates := make([]float64, 0, max(len(samples)-1, 0))
	for i := 1; i < len(samples); i++ {
		seconds := samples[i].at.Sub(samples[i-1].at).Seconds()
		if seconds <= 0 {
			continue
		}
		delta := samples[i].tokens - samples[i-1].tokens
		rate := 0.0
		if delta > 0 {
			rate = float64(delta) / seconds
		}
		rates = append(rates, rate)
	}
	return rates
}

// sparkline renders the newest values as five Unicode bars scaled to the
// window's peak. Zero speeds sit at the baseline and missing samples pad the
// left, so a card's sparkline keeps a stable width.
func sparkline(values []float64) string {
	if len(values) > sparklineWindow {
		values = values[len(values)-sparklineWindow:]
	}
	peak := 0.0
	for _, value := range values {
		peak = max(peak, value)
	}
	bars := make([]rune, 0, sparklineWindow)
	for range sparklineWindow - len(values) {
		bars = append(bars, sparklineBars[0])
	}
	for _, value := range values {
		bars = append(bars, sparklineBar(value, peak))
	}
	return string(bars)
}

// sparklineBar picks the bar for one value against the window's peak.
func sparklineBar(value, peak float64) rune {
	if value <= 0 || peak <= 0 {
		return sparklineBars[0]
	}
	level := int(math.Ceil(value / peak * float64(len(sparklineBars))))
	level = min(max(level, 1), len(sparklineBars))
	return sparklineBars[level-1]
}
