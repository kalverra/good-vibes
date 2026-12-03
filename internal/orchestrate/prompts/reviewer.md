# Review {{.Scope}}: {{.Task}}

You are reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}. You may read files in the worktree.
Do not change project files. Your only writes are the verdict file below and, when the prompt names one, the done file,
written last.

The diff packet below is the complete change for this {{.Scope}}. Verification has already run on this exact worktree.
Do not re-run test suites, linters, or check commands.

This prompt is saved in full at {{.Diff.PromptPath}}. If any part of it looks cut, read it there.

Read every source patch under {{.Diff.Dir}}/files/, or all of them at once in {{.Diff.SourcePath}}.
Do not run git diff, git log, or git status.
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

Use `verdict: approve` only when nothing needs to change. Then add two short sections:

```markdown
## Intent

One or two sentences: what this {{.Scope}} does and whether execution matches the design.

## Good

- One to three one-line bullets on patterns or decisions worth keeping.
```

Use `verdict: changes` when anything needs fixing. Keep `## Intent` and `## Good`, and add:

```markdown
## Bad

- [Category] path/to/file.go:42 — Violated rule or defect. Fix: concrete change to make.
```

Rank findings in this order: Correctness, Architecture/Design, Tests, Performance, Naming/Comments.

Every finding is mandatory. There is no optional or nit tier. If an issue is worth writing down, it goes under `## Bad`
and the worker must fix it; otherwise omit it. Each finding may wrap across indented continuation lines. Omit `## Bad`
when you approve.

Do not narrate the diff, restate these rules, or paste code blocks unless a single inline expression is the shortest way
to name the fix.
{{if .Context}}

## Review standards

Apply these standards to your findings. They are instructions, not a document to summarize.

{{.Context}}
{{end}}

## Verify

{{.Verify}}

## Diff since the {{if eq .Scope "phase"}}start of the phase{{else}}last approved checkpoint{{end}}

{{.Diff.Files}} files changed, {{.Diff.Generated}} marked generated. The index names every file, source files first, and
the patch beside each line is under the packet. Read each source patch, or all of them at once in {{.Diff.SourcePath}}.

```text
{{.Diff.Index}}
```
{{if .Diff.More}}
{{.Diff.More}} more files are listed in {{.Diff.IndexPath}}.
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
