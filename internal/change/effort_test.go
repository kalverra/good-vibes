package change_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestParseEffort(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		in    string
		want  change.Effort
		valid bool
	}{
		{name: "easy", in: "easy", want: change.EffortEasy, valid: true},
		{name: "medium", in: "medium", want: change.EffortMedium, valid: true},
		{name: "hard", in: "hard", want: change.EffortHard, valid: true},
		{name: "case folded", in: "HARD", want: change.EffortHard, valid: true},
		{name: "trimmed", in: "  Easy  ", want: change.EffortEasy, valid: true},
		{name: "unrated", in: "", want: "", valid: true},
		{name: "blank is unrated", in: "   ", want: "", valid: true},
		{name: "unknown", in: "extreme", want: change.Effort("extreme")},
		{name: "unknown keeps case", in: "EPIC", want: change.Effort("EPIC")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := change.ParseEffort(tt.in)
			assert.Equal(t, tt.valid, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestEffortBadge(t *testing.T) {
	t.Parallel()
	tests := []struct {
		effort change.Effort
		want   string
	}{
		{effort: change.EffortEasy, want: "easy"},
		{effort: change.EffortMedium, want: "med"},
		{effort: change.EffortHard, want: "hard"},
		{effort: "", want: ""},
		{effort: change.Effort("extreme"), want: ""},
	}
	for _, tt := range tests {
		t.Run(string(tt.effort), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.effort.Badge())
		})
	}
}
