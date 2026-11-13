package change_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

const proposalText = `---
slug: rate-limit-api
status: proposed
created: 2026-10-28
---
# Rate limit the API

## Context

Clients hammer the API. One client can starve everyone else.

## Goals and non-goals

Prevent starvation and set per-key limits. Non-goal: cross-region replication.

## Decision

Add per-key limits.
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, fsx.WriteFile(path, []byte(content)))
}

func TestStoreCreateAndGet(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())

	created, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(created.Dir, change.ProposalFile))

	got, err := store.Get("rate-limit-api")
	require.NoError(t, err)
	assert.Equal(t, created.Dir, got.Dir)
}

func TestStoreCreateRejectsDuplicate(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())

	_, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)

	_, err = store.Create("rate-limit-api", []byte(proposalText))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
}

func TestStoreListSkipsArchiveAndFiles(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := change.NewStore(root)
	require.NoError(t, fsx.MkdirAll(filepath.Join(root, change.ArchiveDir)))
	require.NoError(t, fsx.MkdirAll(filepath.Join(root, "not a slug")))
	writeFile(t, filepath.Join(root, "stray.md"), "hello")

	_, err := store.Create("zebra", []byte(proposalText))
	require.NoError(t, err)
	_, err = store.Create("alpha", []byte(proposalText))
	require.NoError(t, err)

	got, err := store.List()
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "alpha", got[0].Slug)
	assert.Equal(t, "zebra", got[1].Slug)
}

func TestStoreListMissingRoot(t *testing.T) {
	t.Parallel()
	store := change.NewStore(filepath.Join(t.TempDir(), "missing"))

	got, err := store.List()
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestStoreGetMissing(t *testing.T) {
	t.Parallel()
	store := change.NewStore(t.TempDir())

	_, err := store.Get("nope")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not found")
}

func TestValidateSlug(t *testing.T) {
	t.Parallel()
	tests := []struct {
		slug string
		ok   bool
	}{
		{slug: "rate-limit-api", ok: true},
		{slug: "phase2", ok: true},
		{slug: "", ok: false},
		{slug: "Rate-Limit", ok: false},
		{slug: "rate--limit", ok: false},
		{slug: "-rate", ok: false},
		{slug: "rate-", ok: false},
		{slug: "rate_limit", ok: false},
		{slug: "../escape", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.slug, func(t *testing.T) {
			t.Parallel()
			err := change.ValidateSlug(tt.slug)
			if tt.ok {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
		})
	}
}

func TestProposalRoundTrip(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, proposalText)

	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, "rate-limit-api", proposal.Meta.Slug)
	assert.Equal(t, change.StatusProposed, proposal.Meta.Status)
	assert.Equal(t, "2026-10-28", proposal.Meta.Created)
	assert.True(t, markdown.HasSection(proposal.Body, "context"))
	assert.Equal(t, "Rate limit the API", markdown.Title(proposal.Body))

	require.NoError(t, proposal.Save())
	again, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, proposal.Body, again.Body)
	assert.Equal(t, proposal.Meta, again.Meta)
}

func TestProposalEffort(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\neffort: MEDIUM\n---\n# Demo\n")

	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, change.EffortMedium, proposal.Meta.Effort, "LoadProposal folds the rating case")

	require.NoError(t, proposal.Save())
	again, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, change.EffortMedium, again.Meta.Effort)
}

func TestProposalTicketsRoundTrip(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\n"+
		"tickets: [jira:PLAT-123, linear:ENG-1]\n---\n# Demo\n")

	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, []string{"jira:PLAT-123", "linear:ENG-1"}, proposal.Meta.Tickets)
	assert.Empty(t, proposal.Meta.TicketProblems())

	require.NoError(t, proposal.Save())
	again, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, proposal.Meta, again.Meta)
}

func TestProposalWithoutTicketsOmitsKey(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, proposalText)
	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Empty(t, proposal.Meta.Tickets)

	require.NoError(t, proposal.Save())
	content, err := os.ReadFile(path) //nolint:gosec // fixed temp path
	require.NoError(t, err)
	assert.NotContains(t, string(content), "tickets")
}

func TestProposalKeepsBadEffortForCheck(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\neffort: extreme\n---\n# Demo\n")

	proposal, err := change.LoadProposal(path)
	require.NoError(t, err, "an unknown rating is check's problem, not the loader's")
	assert.Equal(t, change.Effort("extreme"), proposal.Meta.Effort)
}

func TestProposalRejectsUnknownFrontMatter(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, "---\nslug: demo\nstatus: proposed\ncreated: 2026-10-28\nstatuss: proposed\n---\n# Demo\n")

	_, err := change.LoadProposal(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "statuss")
}

func TestProposalRequiresFrontMatter(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, "# No front matter\n")

	_, err := change.LoadProposal(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "front matter")
}

func TestProposalAccept(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, proposalText)
	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)

	at := time.Date(2026, 10, 28, 15, 4, 5, 0, time.FixedZone("local", -7*60*60))
	require.NoError(t, proposal.Accept([]string{" adam ", "sam", "adam", ""}, "https://github.com/o/r/pull/7", at))

	again, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, change.StatusAccepted, again.Meta.Status)
	assert.Equal(t, []string{"adam", "sam"}, again.Meta.AcceptedBy)
	assert.Equal(t, "2026-10-28T22:04:05Z", again.Meta.AcceptedAt)
	assert.Equal(t, "https://github.com/o/r/pull/7", again.Meta.AcceptedIn)
}

func TestProposalAcceptWithoutLink(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), change.ProposalFile)
	writeFile(t, path, proposalText)
	proposal, err := change.LoadProposal(path)
	require.NoError(t, err)

	at := time.Date(2026, 10, 28, 15, 4, 5, 0, time.UTC)
	require.NoError(t, proposal.Accept([]string{"adam"}, "", at))

	again, err := change.LoadProposal(path)
	require.NoError(t, err)
	assert.Equal(t, change.StatusAccepted, again.Meta.Status)
	assert.Equal(t, []string{"adam"}, again.Meta.AcceptedBy)
	assert.Empty(t, again.Meta.AcceptedIn)
	assert.Empty(t, again.Meta.AcceptanceProblems())
}

func TestAmendedDocsRequiresAcceptance(t *testing.T) {
	t.Parallel()
	meta := change.Meta{
		Status:     change.StatusAccepted,
		AcceptedBy: []string{"adam"},
		AcceptedAt: "2026-10-28T22:04:05Z",
		Amends:     []string{"architecture", "glossary"},
	}
	assert.Equal(t, []string{"architecture", "glossary"}, meta.AmendedDocs())

	meta.Status = change.StatusProposed
	assert.Nil(t, meta.AmendedDocs(), "a proposed change unlocks no doc")

	meta.Status = change.StatusAccepted
	meta.AcceptedBy = nil
	assert.Nil(t, meta.AmendedDocs(), "missing audit fields unlock no doc")
}

func TestProposalAcceptRejects(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		status change.Status
		by     []string
		in     string
	}{
		{name: "no people", status: change.StatusProposed, by: nil, in: "https://example.com/pr/1"},
		{name: "bad url", status: change.StatusProposed, by: []string{"adam"}, in: "pull/1"},
		{name: "wrong status", status: change.StatusDesigned, by: []string{"adam"}, in: "https://example.com/pr/1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			proposal := &change.Proposal{Meta: change.Meta{Status: tt.status}}
			require.Error(t, proposal.Accept(tt.by, tt.in, at))
		})
	}
}
