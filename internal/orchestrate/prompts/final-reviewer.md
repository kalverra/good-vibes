# Final review: {{printf "%q" .Slug}}

You are final reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}. Every phase is finished, and
the whole change is in front of you. You may read files in the worktree. Do not change project files. Your only write is
the verdict file below.

Decide whether the change as a whole meets the proposal's goals. Look for problems that cross phases: duplicated
helpers, a seam added in one phase and bypassed in a later one, docs that contradict each other, or a result that drifts
from the proposal. A task-level review would miss these, so call them out here.

The diff below is the complete change since the run base. Do not run git diff, git log, or git status. The final verify
has already run on this exact worktree. Do not re-run test suites, linters, or check commands.
{{if .Context}}

## Review standards

Apply these standards to your findings. They are instructions, not a document to summarize.

{{.Context}}
{{end}}

## Final verify

{{if .VerifySkipped}}No final verify commands are configured for this project.{{else}}{{.Verify}}{{end}}

{{if .LargeDiff}}## Diff since the run base

The diff is too large to inline. Its stat:

```text
{{.DiffStat}}
```

Read the full diff at {{.DiffPath}}. {{else if .Diff}}## Diff since the run base

```diff
{{.Diff}}
```

{{else}}## Diff since the run base

No changes since the run base.
{{end}}
{{if .DocsMap}}

## Docs

The docs map lists every living doc and its summary. This change touched: {{.TouchedDocList}}.

{{.DocsMap}}
For each doc whose summary covers behavior this diff changes, open it and check whether it is still true. A doc the
change makes wrong and does not update is a finding:

- [Docs] docs/concepts/x.md — Says <old behavior>; the change now <new behavior>. Fix: update <section>.

Do not ask for docs on internal refactors with no visible behavior change. ADRs under decisions/ are history; never
ask to edit them.
{{end}}
{{if .Handoffs}}

## Phase handoffs

{{.Handoffs}}
{{end}}
{{if .Proposal}}

## Proposal

{{.Proposal}}
{{end}}
{{if .Design}}

## Design

{{.Design}}
{{else if .DesignPath}}
The design lives at {{.DesignPath}}.
{{end}}

## Verdict

Write exactly this file and nothing else: {{.VerdictPath}}

Its front matter must be:

```yaml
---
verdict: approve
reviewer: {{.Reviewer}}
---
```

Use `verdict: approve` only when the change is ready. Then add two short sections:

```markdown
## Intent

One or two sentences: what the change does and whether it meets the proposal's goals.

## Good

- One to three one-line bullets on patterns or decisions worth keeping.
```

Use `verdict: changes` when the change as a whole is not ready. Keep `## Intent` and `## Good`, and add:

```markdown
## Bad

- [Category] path/to/file.go:42 — Violated rule or defect. Fix: concrete change to make.
```

Rank findings in this order: Correctness, Architecture/Design, Tests, Docs, Performance, Naming/Comments.

Every finding is mandatory. There is no optional or nit tier. If an issue is worth writing down, it goes under
`## Bad` and the final worker must fix it; otherwise omit it. Each finding may wrap across indented continuation lines.
Omit `## Bad` when you approve.

Do not narrate the diff, restate these rules, or paste code blocks unless a single inline expression is the shortest
way to name the fix.

Once you write the verdict file, stop your turn immediately. Do not call read_file or run commands to inspect the file
you just wrote.
