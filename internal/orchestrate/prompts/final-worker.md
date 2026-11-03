# Fix the final gate for the change {{printf "%q" .Slug}}

You are the final worker for the change {{printf "%q" .Slug}} in the run worktree. Every phase is finished. The binary
ran the final verify commands on the whole change, or the final reviewers asked for changes.

## Problem

{{if .Verify}}Final verify failed:

```text
{{.Verify}}
```

Fix the whole change. Do not stop at the file the first failure names.
{{end}}
{{if .Blockers}}The final review found blockers:

{{.BlockerList}}

Fix every blocker across the whole change.
{{end}}

## Rules

- Fix only the final gate failures. Do not start, reword, or tick a task.
- Do not commit, tag, or push. The binary records the final checkpoint.
- Do not run `good-vibes done`, `commit`, or `sign`.
- Keep the worktree green. Run the tests yourself before you finish.
- Run only the package tests you touch while iterating, for example `go test ./internal/tui/`. Do not run
  `go test ./...` or pass `-count=1`; the binary runs the final verify commands after you finish.
- {{.VerifyRule}}
- The design lives at {{.DesignPath}}.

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
{{end}}
