package cli

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAppendBareNoteAddsNonEmptyNote(t *testing.T) {
	t.Parallel()
	out := &bytes.Buffer{}

	appendBareNote(out, "This repo has no good-vibes.toml.\n")

	assert.Equal(t, "\nThis repo has no good-vibes.toml.\n", out.String())
}

func TestAppendBareNoteSkipsEmptyNote(t *testing.T) {
	t.Parallel()
	out := &bytes.Buffer{}

	appendBareNote(out, "  \n")

	assert.Empty(t, out.String())
}
