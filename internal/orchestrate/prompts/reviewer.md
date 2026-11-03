# Review task: {{.Task}}

You are reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}, mode {{.Mode}}. You may read files in
the worktree. Do not change project files. Your only write is the verdict file below.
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

## Proposal

{{.Proposal}}

## Design

{{.Design}}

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

Only blockers send the task back. A nit is recorded for the phase handoff. If there is nothing to change, use
`verdict: approve` with no findings.
