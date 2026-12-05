# Final docs review

This prompt is saved in full at {{.Diff.PromptPath}}. If any part of it looks cut, read it there.

Read every source patch under {{.Diff.Dir}}/files/, or all of them at once in {{.Diff.SourcePath}}. Do not run git diff,
git log, or git status. Do not re-run test suites, linters, or check commands.
{{if .Diff.Generated}}
{{.Diff.Generated}} generated files are marked in the index and left out of the patches. Their diff is in
{{.Diff.GeneratedPath}}. Open it when a doc names a generated file.
{{end}}

## Verdict

Write the verdict file: {{.VerdictPath}}

Follow the verdict format and doc rules in your system instructions.
{{if .FollowUp.Active}}

## Follow-up round

The fix changed only part of the change. Judge only the impact docs the fix touched, or whose covered code the fix
touched. Every other doc keeps its previous verdict.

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

Confirm any previous docs finding is fixed, then judge the docs below against the fix. The full-change diff below is for
reference.
{{end}}

## Docs to check

Each doc below covers code this diff changed, and the diff did not edit it. Open every one and judge it against the
diff. Give each one line under `## Docs checked`.

{{if .ImpactDocs}}{{.ImpactDocList}}{{else}}No doc covers the changed code. Judge the docs the diff touched and the docs
map below.{{end}}

{{if .Fresh}}

## Docs

The docs map lists every living doc and its summary. This change touched: {{.TouchedDocList}}.

{{if .DocsMap}}{{.DocsMap}}{{else}}The docs map is unavailable because the scan failed; judge the touched docs from the
worktree.{{end}} An added or raised `budget` override is a `[Docs]` finding unless its reason holds: the doc still needs
the room, and the reason says what for. A doc the change makes wrong and does not update is a finding.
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

## Before you stop

Write {{.VerdictPath}} using the verdict format and doc rules in your system instructions. A cut prompt is never a
reason to skip the verdict: read the saved copy at {{.Diff.PromptPath}} and write it anyway. Then stop your turn.

When the prompt names one, write the done file, written last. Do not call read_file or run commands to inspect the files
you just wrote.
