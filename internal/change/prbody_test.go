package change_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
)

func TestRenderPRBody(t *testing.T) {
	t.Parallel()

	fullADR := `---
id: adr-pr-body
title: Draft a concise PR body from a change's ADR
type: decision
summary: Add a deterministic ADR-to-PR-body renderer.
touched:
  - internal/change
  - internal/cli
---

# Draft a concise PR body from a change's ADR

## Context

Opening a pull request still leaves the author to write the PR description by hand. Pasting the whole ADR is too long for a quick review. It includes goals, non-goals, and doc checklists.

` + "```mermaid\nflowchart LR\n  A --> B\n```" + `

## Goals and non-goals

- Keep it fast.

## Decision

**Why this way.** Reusing the ADR in code costs zero LLM tokens.

**Why ` + "`easy`" + `.** Pure markdown transformation.

Before:

` + "```mermaid\nflowchart LR\n  Old --> Manual\n```" + `

After:

` + "```mermaid\nflowchart LR\n  ADR --> PR\n```" + `

Add a deterministic renderer in ` + "`internal/change`" + ` that formats the ADR into the compact PR template.

## Consequences

- **What got easier:** ` + "`good-vibes pr-body`" + ` drafts a ready-to-paste PR description offline.
- **Touched command ` + "`pr-body`" + ` is standalone.** It pipes cleanly into ` + "`gh pr create`" + `.
- **What got harder:** Shallow clones without parent commits omit deleted proposal links.
- **Revisit:** Add multi-forge permalink support if GitLab remotes become common.
`

	tests := []struct {
		name     string
		in       change.PRBodyInput
		wantErr  string
		contains []string
		absent   []string
		check    func(t *testing.T, got string)
	}{
		{
			name: "closed ADR without Overview falls back to Decision mermaid and omits Touched areas",
			in: change.PRBodyInput{
				Slug:    "pr-body",
				ADRBody: fullADR,
				Links: change.PRBodyLinks{
					Proposal: "https://github.com/org/repo/blob/abc123/changes/pr-body/proposal.md",
					Design:   "https://github.com/org/repo/blob/abc123/changes/pr-body/design.md",
					ADR:      "https://github.com/org/repo/blob/def456/docs/decisions/pr-body.md",
				},
			},
			contains: []string{
				"## Intent\n\nOpening a pull request still leaves the author to write the PR description by hand. Pasting the whole ADR is too long for a quick review. Add a deterministic renderer in `internal/change` that formats the ADR into the compact PR template.",
				"## Changes\n\nBefore:\n```mermaid\nflowchart LR\n  Old --> Manual\n```",
				"After:\n```mermaid\nflowchart LR\n  ADR --> PR\n```",
				"- `good-vibes pr-body` drafts a ready-to-paste PR description offline.",
				"<details>\n<summary>Touched command <code>pr-body</code> is standalone</summary>\n\n- It pipes cleanly into `gh pr create`.\n\n</details>",
				"## Notes\n\n- **What got harder:** Shallow clones without parent commits omit deleted proposal links.\n- **Revisit:** Add multi-forge permalink support if GitLab remotes become common.",
				"---\n\nDocs: [Proposal](https://github.com/org/repo/blob/abc123/changes/pr-body/proposal.md) · [Design](https://github.com/org/repo/blob/abc123/changes/pr-body/design.md) · [ADR](https://github.com/org/repo/blob/def456/docs/decisions/pr-body.md)",
			},
			absent: []string{
				"Why this way.",
				"Goals and non-goals",
				"It includes goals, non-goals, and doc checklists.",
				"Touched areas",
			},
		},
		{
			name: "closed ADR prefers Overview mermaid over Decision mermaid and omits Touched areas",
			in: change.PRBodyInput{
				Slug: "overview-priority",
				ADRBody: `---
id: adr-overview
touched:
  - internal/change
  - internal/cli
---

# Overview Priority

## Context

Need post-implementation diagram first.

## Decision

Proposed design.

` + "```mermaid\nflowchart LR\n  Proposal --> Design\n```" + `

## Overview

Shipped architecture:

` + "```mermaid\nflowchart LR\n  Overview --> PR\n```" + `

## Consequences

- **Easier:** Reviewers see what actually shipped.
`,
			},
			contains: []string{
				"## Changes\n\nShipped architecture:\n```mermaid\nflowchart LR\n  Overview --> PR\n```",
			},
			absent: []string{
				"Proposal --> Design",
				"Touched areas",
			},
		},
		{
			name: "ADR with prose-only Overview falls back to Decision mermaid",
			in: change.PRBodyInput{
				Slug: "overview-no-fence",
				ADRBody: `---
id: adr-overview-no-fence
---

## Context

Need diagram fallback.

## Decision

` + "```mermaid\nflowchart LR\n  Fallback --> Diagram\n```" + `

## Overview

Prose-only overview without a fence.

## Consequences

- **Easier:** Still shows a diagram.
`,
			},
			contains: []string{
				"Fallback --> Diagram",
			},
		},
		{
			name: "active change prefers Closeout Overview mermaid over Proposal Decision mermaid",
			in: change.PRBodyInput{
				Slug: "active-overview",
				Proposal: `---
slug: active-overview
---

## Context

Active context.

## Decision

` + "```mermaid\nflowchart LR\n  Prop --> Old\n```" + `
`,
				Closeout: `## Overview

` + "```mermaid\nflowchart LR\n  Closeout --> Shipped\n```" + `

## Consequences

- **Easier:** Accurate diagram.
`,
			},
			contains: []string{
				"Closeout --> Shipped",
			},
			absent: []string{
				"Prop --> Old",
			},
		},
		{
			name: "caps mermaid diagrams at 2 and notes at 3",
			in: change.PRBodyInput{
				Slug: "caps",
				ADRBody: `---
id: adr-caps
---

## Context

One sentence context.

## Decision

Add three diagrams.

` + "```mermaid\ngraph TD\n  A1-->B1\n```\n\n```mermaid\ngraph TD\n  A2-->B2\n```\n\n```mermaid\ngraph TD\n  A3-->B3\n```" + `

## Consequences

**What got harder:**

- First hard thing.
- Second hard thing.
- Third hard thing.
- Fourth hard thing.
`,
			},
			contains: []string{
				"A1-->B1",
				"A2-->B2",
				"- First hard thing.",
				"- Second hard thing.",
				"- Third hard thing.",
			},
			absent: []string{
				"A3-->B3",
				"Fourth hard thing.",
			},
			check: func(t *testing.T, got string) {
				t.Helper()
				assert.Equal(t, 2, strings.Count(got, "```mermaid"))
			},
		},
		{
			name: "zero mermaid charts and no trade-offs omits fences and Notes",
			in: change.PRBodyInput{
				Slug: "minimal",
				ADRBody: `---
id: adr-minimal
---

## Context

Simple context.

## Decision

Simple decision.

## Consequences

- **Easier:** Everything is simpler.
`,
			},
			contains: []string{
				"## Intent\n\nSimple context. Simple decision.",
				"## Changes\n\n- Everything is simpler.",
			},
			absent: []string{
				"```mermaid",
				"<details>",
				"## Notes",
				"Docs:",
			},
		},
		{
			name: "active change fallback uses proposal, closeout, and partial links",
			in: change.PRBodyInput{
				Slug: "active-change",
				Proposal: `---
slug: active-change
status: implementing
---

# Active change

## Context

Active context.

## Decision

Active decision.
`,
				Closeout: `# Close-out

## Consequences

- **New helper ` + "`Render`" + `.** Simplifies formatting.
- **Harder:** Must keep tests in sync.
`,
				Links: change.PRBodyLinks{
					Proposal: "changes/active-change/proposal.md",
					ADR:      "",
					Design:   "changes/active-change/design.md",
				},
			},
			contains: []string{
				"## Intent\n\nActive context. Active decision.",
				"<summary>New helper <code>Render</code></summary>",
				"## Notes\n\n- **Harder:** Must keep tests in sync.",
				"Docs: [Proposal](changes/active-change/proposal.md) · [Design](changes/active-change/design.md)",
			},
			absent: []string{
				"[ADR]",
			},
		},
		{
			name: "active change fallback without closeout summarizes completed phases from summary",
			in: change.PRBodyInput{
				Slug: "summary-fallback",
				Proposal: `---
slug: summary-fallback
status: implementing
---

## Context

Need phase summary fallback.

## Decision

Render from summary when closeout is absent.
`,
				Summary: `---
slug: summary-fallback
outcome: done
---

## Phases

### Phase 1: ` + "`core`" + ` renderer

Tasks:

- [x] Add renderer

#### Done

Added the pure renderer.

### Phase 2: CLI wiring

Tasks:

- [x] Wire command
`,
			},
			contains: []string{
				"<details>\n<summary>Phase 1: <code>core</code> renderer</summary>\n\n- Added the pure renderer.\n\n</details>",
				"<details>\n<summary>Phase 2: CLI wiring</summary>\n\n- Wire command\n\n</details>",
			},
			absent: []string{
				"## Notes",
			},
		},
		{
			name: "skips complexity and risk meta paragraphs in Decision",
			in: change.PRBodyInput{
				Slug: "rating-meta",
				Proposal: `---
slug: rating-meta
status: proposed
---

## Context

Old parser is brittle.

## Decision

Complexity is low; risk is medium.

Complexity and risk are both low.

Risk is high because it changes auth.

Replace the parser with a strict decoder.
`,
			},
			contains: []string{
				"## Intent\n\nOld parser is brittle. Replace the parser with a strict decoder.",
			},
			absent: []string{
				"Complexity is low",
				"Complexity and risk",
				"Risk is high",
			},
		},
		{
			name: "plain-text standalone category headers route into Notes without gluing (pr-triage #68)",
			in: change.PRBodyInput{
				Slug: "pr-triage-68",
				ADRBody: `---
id: adr-68
---

## Context

Plain-text category headers failed to switch categories.

## Decision

Parse plain-text standalone category headers.

## Consequences

Easier:
- Plain-text Easier header keeps bullets in Changes.

Harder:
- Plain-text Harder header routes to Notes instead of gluing onto the previous bullet.

Revisit:
- Plain-text Revisit header routes to Notes.

Risks:
- Plain-text Risks header routes to Notes.
`,
			},
			contains: []string{
				"## Changes\n\n- Plain-text Easier header keeps bullets in Changes.",
				"## Notes\n\n- Plain-text Harder header routes to Notes instead of gluing onto the previous bullet.\n- Plain-text Revisit header routes to Notes.\n- Plain-text Risks header routes to Notes.",
			},
			absent: []string{
				"<details>",
				"Easier:\n",
				"Harder:",
			},
		},
		{
			name: "zero-duplication details and plain bullets for un-splittable items (pr-triage #69)",
			in: change.PRBodyInput{
				Slug: "pr-triage-69",
				ADRBody: `---
id: adr-69
---

## Context

Collapsible details previously duplicated the summary sentence.

## Decision

Strip the summary sentence from collapsible bodies and render un-splittable items as plain bullets.

## Consequences

- ` + "`prbody.go`" + ` strips the opening sentence. It keeps only the remaining sentences inside the body.
- Easier: Generic inline prefix is stripped too. Only the follow-up stays in the body.
- Single-sentence consequence stays a plain bullet without details.
- This opening sentence is intentionally much longer than eighty characters so it cannot fit cleanly inside a compact summary element. Second sentence stays with it as a plain bullet.
- **Only bold lead.**
`,
			},
			contains: []string{
				"<details>\n<summary><code>prbody.go</code> strips the opening sentence</summary>\n\n- It keeps only the remaining sentences inside the body.\n\n</details>",
				"<details>\n<summary>Generic inline prefix is stripped too</summary>\n\n- Only the follow-up stays in the body.\n\n</details>",
				"- Single-sentence consequence stays a plain bullet without details.\n- This opening sentence is intentionally much longer than eighty characters so it cannot fit cleanly inside a compact summary element. Second sentence stays with it as a plain bullet.\n- **Only bold lead.**",
			},
			absent: []string{
				"...",
				"- `prbody.go` strips the opening sentence.",
				"- Generic inline prefix is stripped too.",
			},
			check: func(t *testing.T, got string) {
				t.Helper()
				assert.Equal(t, 2, strings.Count(got, "<details>"))
			},
		},
		{
			name:    "empty ADR and proposal returns error",
			in:      change.PRBodyInput{Slug: "missing"},
			wantErr: `change "missing" has neither ADR nor proposal content`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := change.RenderPRBody(tt.in)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			for _, want := range tt.contains {
				assert.Contains(t, got, want)
			}
			for _, unwanted := range tt.absent {
				assert.NotContains(t, got, unwanted)
			}
			if tt.check != nil {
				tt.check(t, got)
			}
		})
	}
}

func TestPRTitle(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		in       change.PRBodyInput
		fallback string
		want     string
	}{
		{
			name: "prefers ADR H1 over proposal and fallback",
			in: change.PRBodyInput{
				Slug: "my-slug",
				ADRBody: `---
id: adr-1
title: Frontmatter Title
---

# ADR Heading Title

## Context
`,
				Proposal: "# Proposal Heading Title\n",
			},
			fallback: "Run Title",
			want:     "ADR Heading Title",
		},
		{
			name: "falls back to proposal H1 when ADR is absent",
			in: change.PRBodyInput{
				Slug: "my-slug",
				Proposal: `---
slug: my-slug
---

# Proposal Heading Title

## Context
`,
			},
			fallback: "Run Title",
			want:     "Proposal Heading Title",
		},
		{
			name: "falls back to fallback string when neither ADR nor proposal has H1",
			in: change.PRBodyInput{
				Slug:     "my-slug",
				Proposal: "## Context\n\nNo H1 here.\n",
			},
			fallback: "Run Title",
			want:     "Run Title",
		},
		{
			name: "falls back to slug when fallback is empty",
			in: change.PRBodyInput{
				Slug: "my-slug",
			},
			fallback: "",
			want:     "my-slug",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, change.PRTitle(tt.in, tt.fallback))
		})
	}
}
