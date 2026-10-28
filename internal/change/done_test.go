package change_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/markdown"
)

const finishedDesign = "# Design\n\n## Context\n\nA.\n\n## Approach\n\nB.\n\n## Risks\n\nC.\n\n" +
	"## TODO\n\n### Phase 1: One\n- [x] task\n- [x] Docs: none (n/a)\n"

var doneDate = time.Date(2026, 10, 28, 0, 0, 0, 0, time.UTC)

// doneFixture creates a store with one finished change.
func doneFixture(t *testing.T, design string) (*change.Store, *change.Change, string) {
	t.Helper()
	root := t.TempDir()
	store := change.NewStore(root)
	c, err := store.Create("rate-limit-api", []byte(proposalText))
	require.NoError(t, err)
	if design != "" {
		writeFile(t, c.DesignPath(), design)
	}
	return store, c, filepath.Join(root, "docs", "decisions", "rate-limit-api.md")
}

func TestDoneArchivesAndWritesADR(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)

	result, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
	require.NoError(t, err)

	assert.Equal(t, adrPath, result.ADRPath)
	assert.Equal(t, filepath.Join(store.Root, change.ArchiveDir, "rate-limit-api"), result.ArchivePath)
	assert.NoDirExists(t, c.Dir)
	assert.DirExists(t, result.ArchivePath)

	archived, err := change.LoadProposal(filepath.Join(result.ArchivePath, change.ProposalFile))
	require.NoError(t, err)
	assert.Equal(t, change.StatusDone, archived.Meta.Status)

	doc, err := docs.Load(adrPath)
	require.NoError(t, err)
	assert.Equal(t, change.ADRID("rate-limit-api"), doc.Meta.ID)
	assert.Equal(t, "Rate limit the API", doc.Meta.Title)
	assert.Equal(t, "decision", doc.Meta.Type)
	assert.Equal(t, "Add per-key limits.", doc.Meta.Summary)
	assert.Equal(t, "2026-10-28", doc.Meta.LastVerified)
	assert.True(t, markdown.HasSection(doc.Body, "Why"))
	assert.True(t, markdown.HasSection(doc.Body, "Problem"))
	assert.True(t, markdown.HasSection(doc.Body, "Decision"))
	why, ok := markdown.SectionBody(doc.Body, "Why")
	require.True(t, ok)
	assert.Equal(t, "Clients hammer the API.", why)
}

func TestDoneRefusesUnfinishedTasks(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	store, c, adrPath := doneFixture(t, design)

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "0 of 2 tasks done")
	assert.DirExists(t, c.Dir)
	assert.NoFileExists(t, adrPath)
}

func TestDoneForceClosesUnfinished(t *testing.T) {
	t.Parallel()
	design := "# Design\n\n## Context\n\n## Approach\n\n## Risks\n\n" +
		"## TODO\n\n### Phase 1: One\n- [ ] task\n- [ ] Docs: none (n/a)\n"
	store, c, adrPath := doneFixture(t, design)

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate, Force: true})
	require.NoError(t, err)
	assert.NoDirExists(t, c.Dir)
	assert.FileExists(t, adrPath)
}

func TestDoneRequiresDesign(t *testing.T) {
	t.Parallel()
	store, _, adrPath := doneFixture(t, "")

	_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no design.md")
}

func TestDoneRejectsRejectedChange(t *testing.T) {
	t.Parallel()
	store, c, adrPath := doneFixture(t, finishedDesign)
	proposal, err := c.LoadProposal()
	require.NoError(t, err)
	proposal.Meta.Status = change.StatusRejected
	require.NoError(t, proposal.Save())

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rejected")
}

func TestDoneRefusesExistingOutputs(t *testing.T) {
	t.Parallel()
	t.Run("adr", func(t *testing.T) {
		t.Parallel()
		store, _, adrPath := doneFixture(t, finishedDesign)
		writeFile(t, adrPath, "# existing\n")

		_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already exists")

		_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate, Force: true})
		require.NoError(t, err)
	})
	t.Run("archive", func(t *testing.T) {
		t.Parallel()
		store, _, adrPath := doneFixture(t, finishedDesign)
		require.NoError(t, fsx.MkdirAll(filepath.Join(store.Root, change.ArchiveDir, "rate-limit-api")))

		_, err := store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "archive")
	})
}

func TestDoneRequiresProposalSections(t *testing.T) {
	t.Parallel()
	store, _, adrPath := doneFixture(t, finishedDesign)
	c, err := store.Get("rate-limit-api")
	require.NoError(t, err)
	writeFile(t, c.ProposalPath(), "---\nslug: rate-limit-api\nstatus: proposed\ncreated: 2026-10-28\n---\n"+
		"# Title\n\n## Why\n\nA.\n\n## Problem\n\nB.\n")

	_, err = store.Done("rate-limit-api", change.DoneOptions{ADRPath: adrPath, Today: doneDate})
	require.Error(t, err)
	assert.Contains(t, err.Error(), `missing the "Decision" section`)
	assert.NoFileExists(t, adrPath)
}
