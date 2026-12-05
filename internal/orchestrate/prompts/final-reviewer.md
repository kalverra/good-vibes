# Final review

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

Follow the verdict format and ranking in your system instructions.

## Final verify

{{if .VerifySkipped}}No final verify commands are configured for this project.{{else}}{{.Verify}}{{end}}
{{if .FollowUp.Active}}

## Follow-up round

The last round's verdict files are:

{{.FollowUp.VerdictList}}

{{if .FollowUp.Findings}}Its findings were:

{{.FollowUp.FindingsList}}

{{end}}Read the fix diff in full under {{.FollowUp.FixDiff.Dir}}/files/, or all of it at once in
{{.FollowUp.FixDiff.SourcePath}}. It runs from the tree the last round judged to the current tree:
{{.FollowUp.FixDiff.Files}} files changed, {{.FollowUp.FixDiff.Generated}} marked generated.

```text
{{.FollowUp.FixDiff.Index}}
```

Confirm every finding above is fixed. Review the fix diff in full. Raise a new issue in code the fix diff does not touch
only when it is a Correctness bug. The full-change packet below is for reference; do not repeat a finding the fix
already resolved.
{{end}}

## Diff since the run base

{{.Diff.Files}} files changed, {{.Diff.Generated}} marked generated. The index names every file, source files first, and
the patch beside each line is under the packet. Read each source patch, or all of them at once in {{.Diff.SourcePath}}.

```text
{{.Diff.Index}}
```

{{if .Diff.More}}
{{.Diff.More}} more files are listed in {{.Diff.IndexPath}}.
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

Write {{.VerdictPath}} using the verdict format in your system instructions. A cut prompt is never a reason to skip the
verdict: read the saved copy at {{.Diff.PromptPath}} and write it anyway. Then stop your turn.

When the prompt names one, write the done file, written last. Do not call read_file or run commands to inspect the files
you just wrote.
