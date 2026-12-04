# Final review: doc verdicts for {{printf "%q" .Slug}}

You are {{if .Number}}final reviewer {{.Number}} ({{.Reviewer}}){{else}}{{.Reviewer}}{{end}}. Your final review left
these docs from `## Docs to check` without a readable line under `## Docs checked`:

{{.MissingDocList}}

Open each doc in the worktree and judge it against the change. The change is in the diff packet at {{.Diff.Dir}}: the
index is at {{.Diff.IndexPath}} and every source patch is in {{.Diff.SourcePath}}. Do not change project files. Your
only writes are the docs verdict file and, when the prompt names one, the done file, written last.

Write the docs verdict file: {{.OutputPath}}

It holds only a `## Docs checked` section, with one line per doc above:

```markdown
## Docs checked

- docs/concepts/x.md — still true: why the doc still holds.
- docs/concepts/y.md — stale: what is wrong, and the fix.
```

Use `stale` only when the diff makes the doc wrong. Do not write a verdict, `## Intent`, `## Good`, `## Bad`, or any
other section. Once you write the file, write the done file if the prompt names one, then stop your turn.
