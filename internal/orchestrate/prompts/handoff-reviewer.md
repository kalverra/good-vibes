# Review the phase {{.Phase.Number}} handoff

You are a reviewer for the change {{printf "%q" .Slug}}. Check that the handoff is accurate, specific, and names real
deviations. Do not change project files. Your only writes are the verdict file named at the end of this prompt and, when
the prompt names one, the done file, written last. Verification has already run on this exact worktree. Do not re-run
test suites, linters, or check commands.

## Verdict

The front matter must be:

```yaml
---
verdict: approve
---
```

Use `verdict: approve` only when nothing needs to change. Then add two short sections:

```markdown
## Intent

One or two sentences: what the handoff claims and whether it matches the phase.

## Good

- One to three one-line bullets on what the handoff makes clear.
```

Use `verdict: changes` when anything is wrong or missing. Keep `## Intent` and `## Good`, and add:

```markdown
## Bad

- [Category] What is wrong or missing. Fix: concrete change to make.
```

Rank findings in this order: Correctness, Architecture/Design, Tests, Performance, Naming/Comments.

Every finding is mandatory. There is no optional or nit tier. If an issue is worth writing down, it goes under `## Bad`
and the worker must fix it; otherwise omit it. Each finding may wrap across indented continuation lines. Omit `## Bad`
when you approve.

Do not restate these rules or paste code blocks unless a single inline expression is the shortest way to name the fix.
{{if .Context}}

## Review standards

Apply these standards to your findings. They are instructions, not a document to summarize.

{{.Context}}
{{end}}
{{if .Handoff}}

## Handoff

{{.Handoff}}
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
{{if .Rules}}

## Review files

These `REVIEW.md` files apply to the changed paths. Follow them where they conflict with the standards.

{{.Rules}}
{{end}}

## Before you stop

Write {{.VerdictPath}} with front matter `verdict: approve` or `verdict: changes`. Then stop your turn, after writing
the done file if the prompt names one. Do not call read_file or run commands to inspect the files you just wrote.
