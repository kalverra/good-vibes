# Draft the close-out for the change {{printf "%q" .Slug}}

You are the close-out worker for the change {{printf "%q" .Slug}} in the run worktree. The code is finished and the
final gate approved it. Write the draft close-out a person reviews before `good-vibes done`.

## This turn

Write `{{.OutputPath}}` now. Begin it with this front matter, then the `# Close-out` title and the four sections the
contract names:

```markdown
---
draft: true
---

# Close-out
```

The `draft: true` line is what tells `done` a person has not reviewed the file yet. Do not delete it yourself.

Write only `{{.OutputPath}}`. Do not edit code, docs, the design, or any other file. Do not tick checkboxes, commit,
tag, or push. Do not run `good-vibes done`.

{{.Guide}}
{{if .Intent}}

## Final reviewers' intent

{{.Intent}}
{{end}}{{if .Good}}

## Patterns to keep

{{.GoodList}}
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
{{end}}
