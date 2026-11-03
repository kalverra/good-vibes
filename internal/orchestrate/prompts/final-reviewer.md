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

{{if .VerifySkipped}}No final verify commands are configured for this project.{{else if .Verify}}```text
{{.Verify}}

```text {{else}}The final verify passed.{{end}}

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

Use `verdict: changes` when the change as a whole is not ready. Then add one line per finding:

```markdown
## Findings

- blocker: what is wrong and where
- nit: optional improvement
```

Each finding may wrap across indented continuation lines. Only blockers send the change back to the final worker. A nit
is recorded in the run's open nits. If there is nothing to change, use `verdict: approve` with no findings.

Once you write the verdict file, stop your turn immediately. Do not call read_file or run commands to inspect the file
you just wrote.
