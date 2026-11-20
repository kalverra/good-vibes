package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestParseLevel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		in    string
		want  change.Level
		valid bool
	}{
		{name: "low", in: "low", want: change.LevelLow, valid: true},
		{name: "medium", in: "medium", want: change.LevelMedium, valid: true},
		{name: "high", in: "high", want: change.LevelHigh, valid: true},
		{name: "case folded", in: "HIGH", want: change.LevelHigh, valid: true},
		{name: "trimmed", in: "  Low  ", want: change.LevelLow, valid: true},
		{name: "unrated", in: "", want: "", valid: true},
		{name: "blank is unrated", in: "   ", want: "", valid: true},
		{name: "unknown", in: "extreme", want: change.Level("extreme")},
		{name: "unknown keeps case", in: "EPIC", want: change.Level("EPIC")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := change.ParseLevel(tt.in)
			assert.Equal(t, tt.valid, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLevelBadge(t *testing.T) {
	t.Parallel()
	tests := []struct {
		level change.Level
		want  string
	}{
		{level: change.LevelLow, want: "low"},
		{level: change.LevelMedium, want: "med"},
		{level: change.LevelHigh, want: "high"},
		{level: "", want: ""},
		{level: change.Level("extreme"), want: ""},
	}
	for _, tt := range tests {
		t.Run(string(tt.level), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.level.Badge())
		})
	}
}

func TestLevelRankAndMaxLevel(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 0, change.Level("").Rank())
	assert.Equal(t, 0, change.Level("extreme").Rank())
	assert.Equal(t, 1, change.LevelLow.Rank())
	assert.Equal(t, 2, change.LevelMedium.Rank())
	assert.Equal(t, 3, change.LevelHigh.Rank())

	assert.Equal(t, change.Level(""), change.MaxLevel("", ""))
	assert.Equal(t, change.Level(""), change.MaxLevel(change.Level("bad"), ""))
	assert.Equal(t, change.LevelLow, change.MaxLevel("", change.LevelLow))
	assert.Equal(t, change.LevelLow, change.MaxLevel(change.LevelLow, ""))
	assert.Equal(t, change.LevelMedium, change.MaxLevel(change.LevelLow, change.LevelMedium))
	assert.Equal(t, change.LevelHigh, change.MaxLevel(change.LevelHigh, change.LevelMedium))
	assert.Equal(t, change.LevelHigh, change.MaxLevel(change.Level("bad"), change.LevelHigh))
}
