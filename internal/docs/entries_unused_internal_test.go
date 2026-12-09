package docs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEntryUsePattern(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		term string
		text string
		want bool
	}{
		{name: "exact word", term: "Phase", text: "one phase ends", want: true},
		{name: "case ignored", term: "Phase", text: "one PHASE ends", want: true},
		{name: "plural s", term: "Phase", text: "two phases end", want: true},
		{name: "plural es", term: "Batch", text: "two batches run", want: true},
		{name: "hyphen matches a space", term: "Close-out", text: "a close out note", want: true},
		{name: "space matches a hyphen", term: "Close out", text: "a close-out note", want: true},
		{name: "multi word plural", term: "Turn guard", text: "two turn guards run", want: true},
		{name: "no match inside a word", term: "Run", text: "the runner reruns", want: false},
		{name: "no match inside a longer word", term: "Step", text: "the stepper", want: false},
		{name: "quoted metacharacters", term: "C++", text: "the C++ tool", want: true},
		{name: "punctuation before the term", term: "Run", text: "a run.", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pattern := entryUsePattern(tt.term)
			require.NotNil(t, pattern)
			assert.Equal(t, tt.want, pattern.MatchString(tt.text))
		})
	}
}

func TestEntryUsePatternWithoutWords(t *testing.T) {
	t.Parallel()
	assert.Nil(t, entryUsePattern(" - "))
}
