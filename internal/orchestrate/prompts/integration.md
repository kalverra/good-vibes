# Integrate the parallel group {{printf "%q" .Group.Name}}

You are the worker for the change {{printf "%q" .Slug}} in the run worktree. The phases in this group ran in separate
lane worktrees. The binary has combined their work in this worktree, and the combination needs one fix turn before the
run can continue.

## Phases in this group

{{range .Group.Phases}}- Phase {{.Number}}: {{.Name}}
{{end}}

## Problem

{{if .Conflicts}}The merge conflicted in these files:

{{range .Conflicts}}- {{.}}
{{end}}
Resolve every conflict marker. Keep the intent of both sides; do not drop a phase's work. {{end}}{{if .Verify}}Combined
verify failed after the group's phases landed:

```text
{{.Verify}}
```

Fix the combined result.
{{end}}

## Rules

- Fix only the combination. Do not start, reword, or tick a task.
- Do not commit, tag, or push. The binary records the integration checkpoint.
- Do not run `good-vibes done`, `commit`, or `sign`.
- Keep the worktree green. Run the tests yourself before you finish.
- Run only the package tests you touch while iterating, for example `go test ./internal/tui/`. Do not run
  `go test ./...` or pass `-count=1`; the binary runs full verify after you finish. {{if .VerifyCommands}}- The binary
  will also run: {{range $index, $command := .VerifyCommands}}{{if $index}}; {{end}}{{$command}}{{end}} {{else}}- The
  binary has no verify commands for this project. {{end}}- The design lives at {{.DesignPath}}. {{if .Feedback}}

## Feedback from the last integration round

{{.Feedback}}
{{end}}{{if .Handoffs}}

## Handoffs from the group's phases

{{.Handoffs}}
{{end}}{{if .Proposal}}

## Proposal

{{.Proposal}}
{{end}}{{if .Design}}

## Design

{{.Design}}
{{end}}
