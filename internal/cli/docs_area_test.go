package cli_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeAreaConfig(t *testing.T, h *harness) {
	t.Helper()
	writeTestFile(t, h.path("good-vibes.toml"),
		"[docs.areas.herdr]\nsummary = \"The Herdr app and its core.\"\n"+
			"[docs.areas.runs]\nsummary = \"Orchestrated runs and their worktrees.\"\n")
}

func writeAreaADRs(t *testing.T, h *harness) {
	t.Helper()
	writeTestFile(t, h.path("docs", "decisions", "base.md"), `---
id: adr-base
title: Base
type: decision
summary: Chose base.
area: herdr
---
# Base
`)
	writeTestFile(t, h.path("docs", "decisions", "next.md"), `---
id: adr-next
title: Next
type: decision
summary: Replaced base.
area: herdr
replaces: [adr-base]
---
# Next
`)
	writeTestFile(t, h.path("docs", "decisions", "run.md"), `---
id: adr-run
title: Run
type: decision
summary: Chose the run.
area: runs
---
# Run
`)
	writeTestFile(t, h.path("docs", "decisions", "tool.md"), `---
id: adr-tool
title: Tool
type: decision
summary: Chose a tool.
area: tools
---
# Tool
`)
	writeTestFile(t, h.path("docs", "decisions", "lone.md"), `---
id: adr-lone
title: Lone
type: decision
summary: Chose nothing.
---
# Lone
`)
}

func TestDocsAreaStatus(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeAreaConfig(t, h)
	writeAreaADRs(t, h)

	out := h.mustRun("docs", "area")
	assert.Contains(t, out, "AREA")
	assert.Contains(t, out, "herdr")
	assert.Contains(t, out, "runs")
	assert.Contains(t, out, "Unsorted")
	assert.Contains(t, out, "adr-lone")
	assert.Contains(t, out, "Undeclared tools")
	assert.Contains(t, out, "adr-tool")

	jsonOut := h.mustRun("docs", "area", "--json")
	var parsed struct {
		Areas []struct {
			Name     string `json:"name"`
			Summary  string `json:"summary"`
			Live     int    `json:"live"`
			Replaced int    `json:"replaced"`
		} `json:"areas"`
		Unsorted   []string `json:"unsorted"`
		Undeclared []struct {
			Name string   `json:"name"`
			IDs  []string `json:"ids"`
		} `json:"undeclared"`
	}
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	require.Len(t, parsed.Areas, 2)
	assert.Equal(t, "herdr", parsed.Areas[0].Name)
	assert.Equal(t, 1, parsed.Areas[0].Live)
	assert.Equal(t, 1, parsed.Areas[0].Replaced)
	assert.Equal(t, "runs", parsed.Areas[1].Name)
	assert.Equal(t, 1, parsed.Areas[1].Live)
	assert.Equal(t, []string{"adr-lone"}, parsed.Unsorted)
	require.Len(t, parsed.Undeclared, 1)
	assert.Equal(t, "tools", parsed.Undeclared[0].Name)
	assert.Equal(t, []string{"adr-tool"}, parsed.Undeclared[0].IDs)
}

func TestDocsAreaStatusFlagsOversizeArea(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeTestFile(t, h.path("good-vibes.toml"),
		"[docs.lint]\narea_max_live = 1\n"+
			"[docs.areas.herdr]\nsummary = \"The Herdr app and its core.\"\n"+
			"[docs.areas.runs]\nsummary = \"Orchestrated runs and their worktrees.\"\n")
	writeAreaADRs(t, h)
	writeTestFile(t, h.path("docs", "decisions", "panel.md"), `---
id: adr-panel
title: Panel
type: decision
summary: Chose the panel.
area: herdr
---
# Panel
`)

	out := h.mustRun("docs", "area")
	herdr := ""
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "herdr") {
			herdr = line
		}
	}
	require.NotEmpty(t, herdr, "the herdr row should be in the table:\n%s", out)
	assert.Contains(t, herdr, "over")
	assert.Contains(t, herdr, "2")

	jsonOut := h.mustRun("docs", "area", "--json")
	var parsed struct {
		Areas []struct {
			Name    string `json:"name"`
			Live    int    `json:"live"`
			OverCap bool   `json:"over_cap"`
		} `json:"areas"`
	}
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &parsed))
	require.Len(t, parsed.Areas, 2)
	assert.True(t, parsed.Areas[0].OverCap)
	assert.False(t, parsed.Areas[1].OverCap)
}

func TestDocsAreaStatusWithoutDeclaredAreas(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeTestFile(t, h.path("docs", "decisions", "lone.md"), `---
id: adr-lone
title: Lone
type: decision
summary: Chose nothing.
---
# Lone
`)

	out := h.mustRun("docs", "area")
	assert.Contains(t, out, "no areas declared")
	assert.Contains(t, out, "adr-lone")
}

func TestDocsAreaSet(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeAreaConfig(t, h)
	writeAreaADRs(t, h)

	out := h.mustRun("docs", "area", "set", "runs", "adr-base")
	assert.Contains(t, out, "updated docs/decisions/base.md")

	content, err := os.ReadFile(h.path("docs", "decisions", "base.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "area: runs")
	assert.NotContains(t, string(content), "area: herdr")

	out = h.mustRun("docs", "area", "set", "runs", "adr-base")
	assert.Equal(t, "no changes\n", out)

	before, err := os.ReadFile(h.path("docs", "decisions", "next.md"))
	require.NoError(t, err)
	err = h.run("docs", "area", "set", "runs", "adr-next", "adr-missing")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `doc "adr-missing" not found`)
	after, err := os.ReadFile(h.path("docs", "decisions", "next.md"))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after), "a bad id writes nothing")

	err = h.run("docs", "area", "set", "tools", "adr-run")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `area "tools" is not declared`)
}

func TestDocsAreaRename(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	writeAreaConfig(t, h)
	writeAreaADRs(t, h)

	out := h.mustRun("docs", "area", "rename", "herdr", "runs")
	assert.Contains(t, out, "updated docs/decisions/base.md")
	assert.Contains(t, out, "updated docs/decisions/next.md")

	for _, file := range []string{"base.md", "next.md", "run.md"} {
		content, err := os.ReadFile(h.path("docs", "decisions", file))
		require.NoError(t, err)
		assert.Contains(t, string(content), "area: runs", file)
	}

	before, err := os.ReadFile(h.path("docs", "decisions", "run.md"))
	require.NoError(t, err)
	err = h.run("docs", "area", "rename", "runs", "tools")
	require.Error(t, err)
	assert.Contains(t, err.Error(), `area "tools" is not declared`)
	after, err := os.ReadFile(h.path("docs", "decisions", "run.md"))
	require.NoError(t, err)
	assert.Equal(t, string(before), string(after))

	// Bodies stay byte for byte apart from the area line.
	content, err := os.ReadFile(h.path("docs", "decisions", "base.md"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "# Base\n")
	assert.NotContains(t, string(content), "area: herdr")
}
