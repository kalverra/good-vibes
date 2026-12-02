package change_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
)

const recordSlug = "rate-limit-api"

const recordProposalBody = `# Rate limit the API

## Context

Clients hammer the API.

## Goals and non-goals

Prevent starvation.

## Decision

Add per-key limits.
`

const recordProposal = `---
slug: rate-limit-api
status: designed
created: 2026-10-28
---

` + recordProposalBody

const recordCloseout = `# Close-out

## Overview

` + "```mermaid\nflowchart LR\n  API --> Limiter\n```" + `

## Consequences

Limits are per key.

## Alternatives considered

None.

## Implementation notes

None.

## Follow-ups

None.
`

const recordSummary = `---
slug: rate-limit-api
---

# Run summary: rate-limit-api

## Phases

### Phase 1: Limits

- [x] add per-key limits
`

const recordADR = `---
id: adr-rate-limit-api
title: Rate limit the API
type: decision
---

# Rate limit the API

## Context

Clients hammer the API.

## Goals and non-goals

Prevent starvation.

## Decision

Add per-key limits.

## Overview

` + "```mermaid\nflowchart LR\n  API --> Limiter\n```" + `

## Consequences

Limits are per key.
`

var recordLayout = change.Layout{
	ChangesDir: "changes",
	Decisions:  docs.Decisions{Root: "docs/decisions"},
}

func activeRecordSource() change.MemSource {
	return change.MemSource{
		"changes/rate-limit-api/proposal.md": recordProposal,
		"changes/rate-limit-api/closeout.md": recordCloseout,
		"changes/rate-limit-api/summary.md":  recordSummary,
	}
}

func TestReadRecord(t *testing.T) {
	t.Parallel()

	t.Run("closed change reads its ADR", func(t *testing.T) {
		t.Parallel()
		rec, err := change.ReadRecord(
			change.MemSource{"docs/decisions/rate-limit-api.md": recordADR},
			recordLayout,
			recordSlug,
		)
		require.NoError(t, err)

		assert.True(t, rec.Closed)
		assert.Equal(t, "Rate limit the API", rec.Title)
		assert.Equal(t, "Clients hammer the API.", rec.Context)
		assert.Equal(t, "Add per-key limits.", rec.Decision)
		assert.Contains(t, rec.Overview, "```mermaid")
		assert.Equal(t, "Limits are per key.", rec.Consequences)
		assert.Empty(t, rec.Phases, "an ADR has no run summary")
		assert.Equal(t, change.RecordPaths{
			Proposal: "changes/rate-limit-api/proposal.md",
			Design:   "changes/rate-limit-api/design.md",
			ADR:      "docs/decisions/rate-limit-api.md",
		}, rec.Paths)
	})

	t.Run("active change reads proposal, close-out, and summary", func(t *testing.T) {
		t.Parallel()
		rec, err := change.ReadRecord(activeRecordSource(), recordLayout, recordSlug)
		require.NoError(t, err)

		assert.False(t, rec.Closed)
		assert.Equal(t, "Rate limit the API", rec.Title)
		assert.Equal(t, "Clients hammer the API.", rec.Context)
		assert.Equal(t, "Add per-key limits.", rec.Decision)
		assert.Contains(t, rec.Overview, "```mermaid")
		assert.Equal(t, "Limits are per key.", rec.Consequences)
		assert.Contains(t, rec.Phases, "add per-key limits")
	})

	t.Run("active change with only a proposal", func(t *testing.T) {
		t.Parallel()
		rec, err := change.ReadRecord(change.MemSource{
			"changes/rate-limit-api/proposal.md": recordProposal,
		}, recordLayout, recordSlug)
		require.NoError(t, err)

		assert.False(t, rec.Closed)
		assert.Equal(t, "Rate limit the API", rec.Title)
		assert.Equal(t, "Clients hammer the API.", rec.Context)
		assert.Empty(t, rec.Overview)
		assert.Empty(t, rec.Consequences)
		assert.Empty(t, rec.Phases)
	})

	t.Run("no decisions folder leaves the ADR path empty", func(t *testing.T) {
		t.Parallel()
		layout := change.Layout{ChangesDir: "changes"}
		src := activeRecordSource()
		src["docs/decisions/rate-limit-api.md"] = recordADR
		rec, err := change.ReadRecord(src, layout, recordSlug)
		require.NoError(t, err)

		assert.False(t, rec.Closed, "without a decisions folder there is no ADR to read")
		assert.Empty(t, rec.Paths.ADR)
		assert.Equal(t, "changes/rate-limit-api/design.md", rec.Paths.Design)
	})

	t.Run("ADR wins over a stale active folder", func(t *testing.T) {
		t.Parallel()
		src := activeRecordSource()
		src["docs/decisions/rate-limit-api.md"] = recordADR
		rec, err := change.ReadRecord(src, recordLayout, recordSlug)
		require.NoError(t, err)

		assert.True(t, rec.Closed)
		assert.Empty(t, rec.Phases, "a closed record does not read the stale summary")
		assert.Equal(t, "Limits are per key.", rec.Consequences)
	})

	t.Run("nested ADR keeps its path in the record", func(t *testing.T) {
		t.Parallel()
		src := change.MemSource{"docs/decisions/docs/rate-limit-api.md": recordADR}
		rec, err := change.ReadRecord(src, recordLayout, recordSlug)
		require.NoError(t, err)

		assert.True(t, rec.Closed)
		assert.Equal(t, "docs/decisions/docs/rate-limit-api.md", rec.Paths.ADR,
			"the link follows the ADR into its folder")
	})

	t.Run("one slug in two folders fails", func(t *testing.T) {
		t.Parallel()
		src := change.MemSource{
			"docs/decisions/rate-limit-api.md":      recordADR,
			"docs/decisions/docs/rate-limit-api.md": recordADR,
		}
		_, err := change.ReadRecord(src, recordLayout, recordSlug)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "more than one place")
	})

	t.Run("missing ADR falls back to the predicted place", func(t *testing.T) {
		t.Parallel()
		rec, err := change.ReadRecord(change.MemSource{
			"changes/rate-limit-api/proposal.md": recordProposal,
		}, recordLayout, recordSlug)
		require.NoError(t, err)

		assert.False(t, rec.Closed)
		assert.Equal(t, "docs/decisions/rate-limit-api.md", rec.Paths.ADR)
	})

	t.Run("missing ADR predicts the proposal's area folder", func(t *testing.T) {
		t.Parallel()
		layout := change.Layout{
			ChangesDir: "changes",
			Decisions:  docs.Decisions{Root: "docs/decisions", Areas: []string{"api"}},
		}
		proposal := strings.Replace(recordProposal, "created: 2026-10-28\n", "created: 2026-10-28\narea: api\n", 1)
		rec, err := change.ReadRecord(change.MemSource{
			"changes/rate-limit-api/proposal.md": proposal,
		}, layout, recordSlug)
		require.NoError(t, err)

		assert.False(t, rec.Closed)
		assert.Equal(t, "docs/decisions/api/rate-limit-api.md", rec.Paths.ADR)
	})

	t.Run("proposal Goals alias still reads the record", func(t *testing.T) {
		t.Parallel()
		proposal := strings.Replace(recordProposal, "## Goals and non-goals", "## Goals", 1)
		rec, err := change.ReadRecord(change.MemSource{
			"changes/rate-limit-api/proposal.md": proposal,
		}, recordLayout, recordSlug)
		require.NoError(t, err)

		assert.Equal(t, "Rate limit the API", rec.Title)
		assert.Equal(t, "Clients hammer the API.", rec.Context)
		assert.Equal(t, "Add per-key limits.", rec.Decision)
	})

	t.Run("neither ADR nor proposal", func(t *testing.T) {
		t.Parallel()
		_, err := change.ReadRecord(change.MemSource{}, recordLayout, recordSlug)
		require.Error(t, err)
		assert.Equal(t, `no ADR or active change found for "rate-limit-api"`, err.Error())
	})

	t.Run("invalid slug", func(t *testing.T) {
		t.Parallel()
		_, err := change.ReadRecord(change.MemSource{}, recordLayout, "Not A Slug")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "must be lowercase")
	})

	t.Run("list error from the source", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("disk on fire")
		_, err := change.ReadRecord(errorSource{err: boom}, recordLayout, recordSlug)
		require.Error(t, err)
		require.ErrorIs(t, err, boom)
		assert.Contains(t, err.Error(), "list ADRs under docs/decisions")
	})

	t.Run("read error from the source", func(t *testing.T) {
		t.Parallel()
		boom := errors.New("disk on fire")
		_, err := change.ReadRecord(listThenFailSource{err: boom}, recordLayout, recordSlug)
		require.Error(t, err)
		require.ErrorIs(t, err, boom)
		assert.Contains(t, err.Error(), "read ADR docs/decisions/rate-limit-api.md")
	})
}

// TestDirSourceReadFile pins the source contract: a missing file is not an
// error, and any other read failure must not be mistaken for one.
func TestDirSourceReadFile(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "changes"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "changes", "proposal.md"),
		[]byte(recordProposal),
		0o600,
	))
	require.NoError(t, os.WriteFile(filepath.Join(root, "plain-file"), []byte("not a dir"), 0o600))
	src := change.DirSource(root)

	t.Run("present file", func(t *testing.T) {
		t.Parallel()
		data, ok, err := src.ReadFile("changes/proposal.md")
		require.NoError(t, err)
		assert.True(t, ok)
		assert.Equal(t, recordProposal, string(data))
	})

	t.Run("missing file", func(t *testing.T) {
		t.Parallel()
		data, ok, err := src.ReadFile("changes/missing.md")
		require.NoError(t, err)
		assert.False(t, ok)
		assert.Nil(t, data)
	})

	t.Run("read failure that is not not-exist", func(t *testing.T) {
		t.Parallel()
		// plain-file is a regular file, so its "child" fails with ENOTDIR
		// rather than fs.ErrNotExist.
		data, ok, err := src.ReadFile("plain-file/child.md")
		require.Error(t, err)
		assert.False(t, ok)
		assert.Nil(t, data)
	})
}

// TestDirSourceList pins that a working-tree listing is recursive, sorted, and
// empty rather than an error for a missing folder.
func TestDirSourceList(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "docs", "decisions", "api"), 0o750))
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "docs", "decisions", "api", "rate-limit-api.md"),
		[]byte(recordADR),
		0o600,
	))
	require.NoError(t, os.WriteFile(
		filepath.Join(root, "docs", "decisions", "llms.txt"),
		[]byte("index\n"),
		0o600,
	))
	src := change.DirSource(root)

	files, err := src.List("docs/decisions")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"docs/decisions/api/rate-limit-api.md",
		"docs/decisions/llms.txt",
	}, files)

	files, err = src.List("docs/missing")
	require.NoError(t, err)
	assert.Empty(t, files)
}

// TestMemSourceList pins the in-memory double's prefix match.
func TestMemSourceList(t *testing.T) {
	t.Parallel()

	src := change.MemSource{
		"docs/decisions/api/rate-limit-api.md": recordADR,
		"docs/decisions/llms.txt":              "index\n",
		"docs/other.md":                        "other\n",
	}
	files, err := src.List("docs/decisions")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"docs/decisions/api/rate-limit-api.md",
		"docs/decisions/llms.txt",
	}, files)
}

// errorSource fails every read, so a test can tell a read error from a missing
type errorSource struct {
	err error
}

func (s errorSource) ReadFile(string) ([]byte, bool, error) {
	return nil, false, s.err
}

func (s errorSource) List(string) ([]string, error) {
	return nil, s.err
}

// listThenFailSource lists one ADR so the read is attempted, then fails it.
type listThenFailSource struct {
	err error
}

func (s listThenFailSource) ReadFile(string) ([]byte, bool, error) {
	return nil, false, s.err
}

func (s listThenFailSource) List(string) ([]string, error) {
	return []string{"docs/decisions/rate-limit-api.md"}, nil
}

// TestReadRecordRoundTripsThroughADR renders an ADR from an active change and
// checks that reading it back gives the same record, minus the phases that only
// the run summary holds.
func TestReadRecordRoundTripsThroughADR(t *testing.T) {
	t.Parallel()

	active, err := change.ReadRecord(activeRecordSource(), recordLayout, recordSlug)
	require.NoError(t, err)
	require.NotEmpty(t, active.Overview)
	require.NotEmpty(t, active.Consequences)
	require.NotEmpty(t, active.Phases)

	closeout := &change.Closeout{Path: "changes/rate-limit-api/closeout.md", Body: recordCloseout}
	sections, err := closeout.Sections()
	require.NoError(t, err)

	c := &change.Change{Slug: recordSlug, Dir: "changes/rate-limit-api"}
	adr, err := change.RenderADR(
		c,
		&change.Proposal{Body: recordProposalBody},
		sections,
		"",
		change.DoneProvenance{},
		time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC),
	)
	require.NoError(t, err)

	closed, err := change.ReadRecord(
		change.MemSource{"docs/decisions/rate-limit-api.md": string(adr)},
		recordLayout,
		recordSlug,
	)
	require.NoError(t, err)
	require.True(t, closed.Closed)

	active.Phases = ""
	closed.Closed = false
	assert.Equal(t, active, closed, "the ADR carries every active record field but Phases")
}
