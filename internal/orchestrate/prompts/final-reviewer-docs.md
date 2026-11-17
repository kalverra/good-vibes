# Final review: doc verdicts for {{printf "%q" .Slug}}

You are final reviewer {{.Number}} ({{.Reviewer}}). Your final review left these docs from `## Docs to check` without a
readable line under `## Docs checked`:

{{.MissingDocList}}

Open each doc in the worktree and judge it against the change. The full diff is at {{.DiffPath}}. Do not change project
files.

Write exactly this file and nothing else: {{.OutputPath}}

It holds only a `## Docs checked` section, with one line per doc above:

```markdown
## Docs checked

- docs/concepts/x.md — still true: why the doc still holds.
- docs/concepts/y.md — stale: what is wrong, and the fix.
```

Use `stale` only when the diff makes the doc wrong. Do not write a verdict, `## Intent`, `## Good`, `## Bad`, or any
other section. Once you write the file, stop your turn immediately.
