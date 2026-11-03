# Review task: {{.Task}}

You are reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}, mode {{.Mode}}. You may read files in
the worktree. Do not change project files. Your only write is the verdict file below.

The diff below is the complete change since the last checkpoint. Do not run git diff, git log, or git status.
Verification has already run on this exact worktree (output below). Do not re-run tests or linters.
{{if .Context}}

## Review standards

Apply these standards to your findings. They are instructions, not a document to summarize.

{{.Context}}
{{end}}

## Verify output

```text
{{.Verify}}
```

{{if .Diff}}## Diff since the last approved checkpoint

```diff
{{.Diff}}
```

{{else}}## Diff

No changes since the last approved checkpoint.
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

Use `verdict: changes` when the task is not done. Then add one line per finding:

```markdown
## Findings

- blocker: what is wrong and where
- nit: optional improvement
```

Each finding may wrap across indented continuation lines. Only blockers send the task back. A nit is recorded for the
phase handoff. If there is nothing to change, use `verdict: approve` with no findings.
