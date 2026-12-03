# Final review: {{printf "%q" .Slug}}

You are final reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}. Every phase is finished, and
the whole change is in front of you. You may read files in the worktree. Do not change project files. Your only writes
are the verdict file below and, when the prompt names one, the done file, written last.

Decide whether the change as a whole meets the proposal's goals. Look for problems that cross phases: duplicated
helpers, a seam added in one phase and bypassed in a later one, docs that contradict each other, or a result that drifts
from the proposal. A task-level review would miss these, so call them out here.

This prompt is saved in full at {{.Diff.PromptPath}}. If any part of it looks cut, read it there.

Read every source patch under {{.Diff.Dir}}/files/, or all of them at once in {{.Diff.SourcePath}}. Do not run git diff,
git log, or git status. The final verify has already run on this exact worktree. Do not re-run test suites, linters, or
check commands.
{{if .Diff.Generated}}
{{.Diff.Generated}} generated files are marked in the index and left out of the patches. Their diff is in
{{.Diff.GeneratedPath}}. Open it when a source change should have regenerated them, or a dependency change looks wrong.
{{end}}

## Verdict

Write the verdict file: {{.VerdictPath}}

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

When `## Docs to check` names docs, add `## Docs checked` with exactly one line per doc, as `still true: <why>` or
`stale: <what is wrong and the fix>`:

```markdown
## Docs checked

- docs/concepts/x.md — still true: why the doc still holds.
```

This section records your check. It is not a finding list: a stale doc belongs here, not repeated under `## Bad`.

Use `verdict: changes` when the change as a whole is not ready. Keep `## Intent` and `## Good`, and add:

```markdown
## Bad

- [Category] path/to/file.go:42 — Violated rule or defect. Fix: concrete change to make.
```

Rank findings in this order: Correctness, Architecture/Design, Tests, Docs, Performance, Naming/Comments.

Every finding is mandatory. There is no optional or nit tier. If an issue is worth writing down, it goes under `## Bad`
and the final worker must fix it; otherwise omit it. Each finding may wrap across indented continuation lines. Omit
`## Bad` when you approve.

Do not narrate the diff, restate these rules, or paste code blocks unless a single inline expression is the shortest way
to name the fix.
{{if .Context}}

## Review standards

Apply these standards to your findings. They are instructions, not a document to summarize.

{{.Context}}
{{end}}

## Final verify

{{if .VerifySkipped}}No final verify commands are configured for this project.{{else}}{{.Verify}}{{end}}

## Diff since the run base

{{.Diff.Files}} files changed, {{.Diff.Generated}} marked generated. The index names every file, source files first, and
the patch beside each line is under the packet. Read each source patch, or all of them at once in {{.Diff.SourcePath}}.

```text
{{.Diff.Index}}
```
{{if .Diff.More}}
{{.Diff.More}} more files are listed in {{.Diff.IndexPath}}.
{{end}}
{{if .ImpactDocs}}

## Docs to check

Each doc below covers code this diff changed, and the diff did not edit it. Open every one and judge it against the
diff. Give each one line under `## Docs checked` in your verdict file, `still true: <why>` or
`stale: <what is wrong and the fix>`. Do not repeat a stale doc under `## Bad`.

{{.ImpactDocList}}
{{end}}
{{if .DocsMap}}

## Docs

The docs map lists every living doc and its summary. This change touched: {{.TouchedDocList}}.

{{.DocsMap}}
Each doc on the impact list above already has its own line. For any other doc whose summary covers behavior this diff
changes, open it and check whether it is still true. A doc the change makes wrong and does not update is a finding:

- [Docs] docs/concepts/x.md — Says <old behavior>; the change now <new behavior>. Fix: update `<section>`.

An added or raised `budget` override is a `[Docs]` finding unless its reason holds: the doc still needs the room, and
the reason says what for.

Also flag as `[Docs]` findings:

- **Cross-doc duplication:** a touched doc restates rules already owned by another living doc instead of linking to it.
- **Code-retelling in `docs/`:** a touched doc explains local function-level invariants, constants, or branch-by-branch
  control flow that belong in code comments next to the code.
- **Glossary scope:** `GLOSSARY.md` adds internal helper or struct names that are not domain vocabulary.

Do not ask for docs on internal refactors with no visible behavior change. ADRs under decisions/ are history; never ask
to edit them.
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

## Before you stop

Write {{.VerdictPath}} with front matter `verdict: approve` or `verdict: changes` and `reviewer: {{.Reviewer}}`. A cut
prompt is never a reason to skip the verdict: read the saved copy at {{.Diff.PromptPath}} and write it anyway. Then stop
your turn, after writing the done file if the prompt names one. Do not call read_file or run commands to inspect the
files you just wrote.
