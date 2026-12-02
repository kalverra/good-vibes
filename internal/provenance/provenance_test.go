package provenance_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/provenance"
)

func TestFormatRoundTripsThroughParse(t *testing.T) {
	t.Parallel()
	want := provenance.Trailers{
		Changes: []string{"commit-provenance"},
		ADRs:    []string{"docs/decisions/commit-provenance.md"},
		Phases:  []string{"2 (Read trailers in history)"},
		Tasks: []provenance.Task{
			{Number: 4, Text: "Scan commit bodies for provenance trailers"},
		},
		Tickets: []string{"ENG-101"},
	}

	message := provenance.Format(want)
	assert.Equal(t, "Change: commit-provenance\n"+
		"ADR: docs/decisions/commit-provenance.md\n"+
		"Phase: 2 (Read trailers in history)\n"+
		"Task: 4 (Scan commit bodies for provenance trailers)\n"+
		"Ticket: ENG-101", message)
	assert.Equal(t, want, provenance.Parse(message))
}

func TestFormatSkipsEmptyValuesAndDropsDuplicates(t *testing.T) {
	t.Parallel()
	got := provenance.Format(provenance.Trailers{
		Changes: []string{" one ", "", "one", "two"},
		ADRs:    []string{"", "docs/decisions/one.md"},
		Phases:  []string{"1 (Storage)", "1 (Storage)"},
		Tasks: []provenance.Task{
			{Number: 2, Text: "Add the index"},
			{Number: 1, Text: "Add the table"},
			{Number: 2, Text: "Duplicate number"},
		},
		Tickets: []string{"ENG-1", "ENG-1", " "},
	})

	assert.Equal(t, "Change: one\n"+
		"Change: two\n"+
		"ADR: docs/decisions/one.md\n"+
		"Phase: 1 (Storage)\n"+
		"Task: 2 (Add the index)\n"+
		"Task: 1 (Add the table)\n"+
		"Ticket: ENG-1", got)
}

func TestParseReadsEveryTrailerBlockInASquashMessage(t *testing.T) {
	t.Parallel()
	message := `Add the table

Change: rate-limit-api
ADR: docs/decisions/rate-limit-api.md
Phase: 1 (Storage)
Task: 1 (Add the table)

Add the index

Change: rate-limit-api
ADR: docs/decisions/rate-limit-api.md
Phase: 1 (Storage)
Task: 2 (Add the index)

Add the handler

Change: rate-limit-api
ADR: docs/decisions/rate-limit-api.md
Phase: 2 (API)
Task: 3 (Add the handler)

Co-authored-by: Ada <ada@example.com>
Co-authored-by: Grace <grace@example.com>
`

	assert.Equal(t, provenance.Trailers{
		Changes: []string{"rate-limit-api"},
		ADRs:    []string{"docs/decisions/rate-limit-api.md"},
		Phases:  []string{"1 (Storage)", "2 (API)"},
		Tasks: []provenance.Task{
			{Number: 1, Text: "Add the table"},
			{Number: 2, Text: "Add the index"},
			{Number: 3, Text: "Add the handler"},
		},
	}, provenance.Parse(message))
}

func TestParseReadsPRBodyMessage(t *testing.T) {
	t.Parallel()
	message := `Rate limit the API (#12)

## Intent

Protect the downstream handlers from burst traffic.

## Changes

- Add a token bucket limiter

## Notes

None.

Proposal: changes/rate-limit-api/proposal.md
Design: changes/rate-limit-api/design.md

Change: rate-limit-api
ADR: docs/decisions/rate-limit-api.md
Task: 4 (Add the token bucket limiter)
`

	assert.Equal(t, provenance.Trailers{
		Changes: []string{"rate-limit-api"},
		ADRs:    []string{"docs/decisions/rate-limit-api.md"},
		Tasks:   []provenance.Task{{Number: 4, Text: "Add the token bucket limiter"}},
	}, provenance.Parse(message))
}

func TestParseAllowsListMarkers(t *testing.T) {
	t.Parallel()
	message := `- Change: rate-limit-api
* ADR: docs/decisions/rate-limit-api.md
+ Phase: 1 (Storage)
1. Task: 2 (Add the index)
2) Ticket: ENG-101
`

	assert.Equal(t, provenance.Trailers{
		Changes: []string{"rate-limit-api"},
		ADRs:    []string{"docs/decisions/rate-limit-api.md"},
		Phases:  []string{"1 (Storage)"},
		Tasks:   []provenance.Task{{Number: 2, Text: "Add the index"}},
		Tickets: []string{"ENG-101"},
	}, provenance.Parse(message))
}

func TestParseIgnoresProseThatMentionsATrailer(t *testing.T) {
	t.Parallel()
	message := `This body explains the Change: rate-limit-api trailer in prose.
The line starts with prose, so it is not a trailer.
  Change: rate-limit-api
Change: this one is real
`

	assert.Equal(t, provenance.Trailers{
		Changes: []string{"rate-limit-api", "this one is real"},
	}, provenance.Parse(message))
}

func TestParseReadsBareTaskNumbers(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []provenance.Task{
		{Number: 1},
		{Number: 2, Text: "Add the index"},
	}, provenance.Parse("Task: 1\nTask: 2 (Add the index)\nTask: not a number\n").Tasks)
}

func TestIsTrailerLine(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line string
		want bool
	}{
		{line: "Change: rate-limit-api", want: true},
		{line: "- Change: rate-limit-api", want: true},
		{line: "2) Ticket: ENG-101", want: true},
		{line: "Task: 4 (Add the index)", want: true},
		{line: "Change:", want: false},
		{line: "Change:   ", want: false},
		{line: "-Change: rate-limit-api", want: false},
		{line: "This body explains the Change: rate-limit-api trailer.", want: false},
		{line: "  ADR: docs/decisions/rate-limit-api.md  ", want: true},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, provenance.IsTrailerLine(tc.line))
		})
	}
}

func TestSlugs(t *testing.T) {
	t.Parallel()
	trailers := provenance.Trailers{
		Changes: []string{" one ", "one", "two"},
		ADRs: []string{
			"docs/decisions/two.md",
			"docs/decisions/three.md",
			"docs/decisions/notes.txt",
			"docs/decisions/.md",
		},
	}

	assert.Equal(t, []string{"one", "two", "three"}, trailers.Slugs())
}

func TestPRNumber(t *testing.T) {
	t.Parallel()
	cases := []struct {
		subject string
		want    int
		ok      bool
	}{
		{subject: "Rate limit the API (#12)", want: 12, ok: true},
		{subject: "Rate limit the API (#12) (#13)", want: 13, ok: true},
		{subject: "Rate limit the API", ok: false},
		{subject: "Rate limit the API (#12) trailing", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.subject, func(t *testing.T) {
			t.Parallel()
			got, ok := provenance.PRNumber(tc.subject)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
