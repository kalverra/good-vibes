# Design: Keep a duplicate heading out of the ADR

## Context

One function writes an ADR's sections: `renderADR` in `internal/change/done.go`. `PlanDone` calls it after every other
close check passes, and the closing package reaches it only through `PlanDone`, so `good-vibes done` and a run's
auto-close share it. It appends to one list, in this order:

1. The proposal's standard sections: Context, Goals and non-goals, Decision.
2. Every other level-two proposal section, in document order, such as a lens or a hand-written Alternatives considered.
3. The close-out's sections, as many as the close-out supplied: Overview, Consequences, Alternatives considered,
   Implementation notes, Follow-ups.
4. Docs checked, when the run summary has one.

`docs.RenderDecision` then writes each entry as `## <heading>` and does not look at the list. The close-out's headings
come from `docshape.CloseoutSections`, and `markdown.HasSection` already compares headings without case, so the repo
treats `Alternatives considered` and `alternatives Considered` as one heading.

```mermaid
flowchart LR
  P1[proposal: Context, Goals, Decision] --> L[section list]
  P2[proposal: every other ## section] --> L
  C[close-out: five sections] --> L
  D[summary: Docs checked] --> L
  L --> R[RenderDecision: one ## per entry]
```

Nothing in that path compares two headings. A proposal section named like step 3 or step 4 produces two sections with
one heading, and the Markdown fixer later reports it as MD024. `fix-command`'s ADR is the live example. A close with
`--force` and no close-out supplies no step 3 headings, so a proposal's own Alternatives considered must stay as it is
there.

## Approach

Step 2 stops copying a proposal section that a later step will write. It holds the text aside, and step 3 or 4 writes
the heading once with the held text first. A final guard catches every other duplicate.

```mermaid
flowchart TD
  X[proposal extras in document order] --> Q{heading matches a later heading?}
  Q -->|no| S2[append at its own position]
  Q -->|yes| HOLD[hold the text by heading, ignoring case]
  C[close-out sections that were supplied] --> W[append one at a time]
  D[Docs checked, when present] --> W
  HOLD --> W
  W --> M[body = held text, blank line, close-out text]
  S2 --> G{any heading twice, ignoring case?}
  M --> G
  G -->|no| OUT[RenderDecision]
  G -->|yes| ERR[error names the heading and proposal.md]
```

The "later headings" are only the ones this close will write: the close-out headings for the sections actually supplied,
and `Docs checked` when `docsChecked` is not empty. That keeps a `--force` close, with no close-out, copying the
proposal section unchanged.

The merged section takes the close-out's heading text, so the ADR's headings stay in the canonical case. It sits at the
close-out's position, which keeps the ADR order the docs describe: the standard three, any other proposal sections, then
the five close-out sections. When a close-out body is a bare `None.` the merged text still reads right, because the
proposal's text comes first and `None.` ends it.

Sketch of the shape, not final code:

```go
// laterHeadings are the headings steps 3 and 4 will write, by lowercase text.
later := laterHeadings(closeout, docsChecked != "")
held := map[string]string{}
for _, name := range extras {
    if later[strings.ToLower(name)] {
        held[strings.ToLower(name)] = body
        continue
    }
    sections = append(sections, docs.Section{Heading: name, Body: body})
}
// when appending a close-out or Docs checked section:
body = joinHeld(held[strings.ToLower(heading)], body)
// before RenderDecision:
if dup := duplicateHeading(sections); dup != "" {
    return nil, fmt.Errorf("%s: the ADR would have two %q sections; rename one", c.ProposalPath(), dup)
}
```

Rejected options:

- **Merge in `docs.RenderDecision`.** It holds no knowledge of which entries came from the proposal, and the position of
  the merged section depends on that.
- **Put the collision rule in `check`.** A proposal section named like a close-out section is valid until close, so the
  check would reject a file that is fine on its own.
- **Make the guard a skippable close check.** A duplicate heading is never intended, so `--force` has nothing to skip.
  The guard returns a plain error, like the missing-section error beside it.

The glossary and `ARCHITECTURE.md` need no edit: no term changes and no module's role changes.

## Verification

End to end, through `good-vibes done` on a fixture change:

- A proposal with its own `## Alternatives considered` and a full close-out produces an ADR whose level-two headings are
  exactly Context, Goals and non-goals, Decision, Overview, Consequences, Alternatives considered, Implementation notes,
  Follow-ups. The one Alternatives considered section starts with the proposal's text and ends with the close-out's.
- `rumdl check` and `docs lint` on that ADR report no duplicate-heading error.
- A proposal with a lens section and no collision keeps it after Decision and before Overview, as today.
- A proposal heading that differs only in case (`Alternatives Considered`) merges into the close-out's.
- A proposal with its own `## Docs checked` and a run summary with that section merges the same way, proposal text
  first.
- A `--force` close with no close-out keeps the proposal's Alternatives considered as its own section.
- A proposal with two copies of one extra heading fails the close with an error that names the heading and the proposal
  path, and writes no ADR and no deletion.

Edge cases:

- A proposal section whose body is only hint comments merges as empty: the held text is blank, so the section holds the
  close-out's text alone and has no leading blank line.
- A merged section whose proposal text has `###` subsections keeps them as written.

The existing done tests keep passing unchanged, since none of them has a collision. For `fix-command`'s ADR:
`rumdl check docs/decisions/docs/fix-command.md` and `good-vibes fix` both finish with no error, and
`good-vibes docs lint` reports nothing new. Then the standard `go test`, `golangci-lint`, and `good-vibes check`
commands.

## Risks

- **A merged section reads as two blocks.** The proposal's alternatives and the close-out's are written for different
  moments, so the join can repeat an item. We accept that over losing text; a reader can tidy it in the next edit.
- **The guard stops a close that worked before.** A proposal with two identical extra headings used to close and now
  fails. We would notice at the next `done`; the error names the heading and the file, and the fix is a rename. No ADR
  is half written, because the error comes before `WriteADR`.
- **The held text outlives the loop.** A held section whose heading no later step writes would vanish. The later
  headings are computed once, before the loop, from the same lists the writing steps read, so the two cannot disagree. A
  test with `--force` pins the one case where they differ.
- **Hand-merging a closed ADR.** The edit changes only the section structure, but an ADR is the lasting record. The
  merge moves text and drops no line, and `git diff` shows it.

## TODO

### Phase 1: Merge or refuse a repeated ADR heading

Complexity: low (one function in one package, a clear existing pattern, no cross-package invariant)

Risk: low (the output is one generated document that git can revert, and tests over rendered ADR text pin each case)

- [x] Hold back a proposal section that a later close step writes, merge it into the close-out or `Docs checked` section
      of the same name with the proposal text first, and fail the close with an error that names the heading and
      `proposal.md` when any other heading repeats, ignoring case. Tests cover the merge, a case-only difference, a
      `Docs checked` collision, a `--force` close that keeps the proposal's section, an unmerged duplicate, an
      all-comment proposal section, and a lens section that keeps its place. Docs: the `Decisions` paragraph of
      `docs/concepts/change-lifecycle.md` and the section-copy sentence in the `done` text of
      `docs/reference/commands.md`.
- [x] Merge the two `Alternatives considered` sections in `docs/decisions/docs/fix-command.md` into one at the
  close-out's position, proposal text first, dropping no line, so `rumdl check` and `good-vibes fix` pass on it.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
