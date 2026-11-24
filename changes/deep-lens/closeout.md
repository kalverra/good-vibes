# Close-out

## Overview

`lens` now answers the three stage questions itself. `Load` returns a `Set`, and `Sections`, `Unfilled`, and
`ReviewGuidance` replace the copies that lived in the CLI, `check`, and the prompt loader.

```mermaid
flowchart LR
  subgraph Before
    BL["lens: Load, For"] --> BC["cli: lensSections x2<br/>Lens -> templates.LensSection"]
    BL --> BK["check: lensSectionFindings<br/>+ stripComments, htmlComment"]
    BL --> BO["orchestrate: appendLensGuidance<br/>### Lens block"]
  end
  subgraph After
    CFG[config: lenses] --> AL["lens: Load -> Set"]:::new
    AL -->|"what sections does this stage add?"| AC["cli: render scaffold<br/>Sections(stage)"]
    AL -->|"is each lens section filled?"| AK["check: status gate,<br/>Gap -> Finding"]
    AL -->|"what guidance do reviewers get?"| AO["orchestrate: join with<br/>review_context, .Context guard"]
  end
  classDef new stroke-width:3px
```

Each caller keeps the part that is its own: the CLI renders the template, `check` gates by status and shapes findings,
the prompt loader guards the `.Context` override. `lens` stays a leaf that imports `config`, `frontmatter`, `markdown`,
and `templates`, and imports neither `change` nor `check`. Scaffold output, `check` messages, and reviewer `.Context`
are unchanged, including the no-lens case.

## Consequences

- **Easier:** the filled rule, the scaffold sections, and the reviewer block each have one home. Changing what "filled"
  means, or how a `### Lens:` block reads, is one edit with direct tests in `lens`.
- **Easier:** name order is set once. `New` sorts, `Load` goes through it, and every stage's list comes back the same way.
- **Easier:** a new reader of lenses asks a question instead of rebuilding an answer. The next one, review-analysis's
  guard inventory, can port with `Set.All()`.
- **Harder:** `lens` now depends on the renderer's `templates.LensSection` type, so a change to that type reaches
  `lens`. It is still a leaf, but no longer a dependency-free one.
- **Harder:** `Set.All()` is an escape hatch. A caller that reaches for the raw lenses can still rebuild a rule and
  drift from `Sections`, `Unfilled`, and `ReviewGuidance`; reviewers have to ask whether the question belongs on `Set`.
- **Harder:** a lens finding still needs two places read to understand: `check` for the status gate and message shape,
  `lens` for what counts as unfilled.
- **Revisit:** whether `Sections` should return a `lens`-owned section type so the package stops importing `templates`.
- **Revisit:** whether `All()` should stay exported once the later reader lands and the three questions cover every
  caller.

## Alternatives considered

- **Leave the rules with the callers.** It is today's state, and it keeps three packages in step by hand. The rule has
  to be found in the right caller before it can change, and its tests live in three other packages.
- **Move the whole stage flow into `lens`.** Status gating, finding shape, and template rendering would all sit in the
  package, which would then import `change`, `check`, and `templates`, and pull policy into a mechanism. Only the lens
  rules move, so `lens` stays a leaf.
- **Have `Unfilled` return `check.Finding`.** It would make `lens` import `check` and decide finding rules. `Gap` carries
  data and `check` keeps the messages and the gate.
- **Put the status gate in `lens`.** The gate needs `change.Status`, which is check policy, not a lens rule, and `lens`
  must not import `change`.
- **Give `templates.Data` a `[]lens.Lens` field.** `templates` would import `lens` and `config` and become a consumer of
  the domain instead of a renderer. The CLI converts the answer into template data.
- **Keep `[]Lens` with free functions.** It works, but every caller passes the slice and a stage, and the name-order
  invariant has no single owner. A zero-value `Set` also makes the empty case fall out.

## Implementation notes

- The design left `For` as "unexported or gone"; it became `forStage`, and the design's risk mitigation added
  `All()`. So `Set` exposes four things, not three, and `All()` is its one raw accessor.
- `Load` sorts config names and then `New` sorts the assembled lenses. The second sort is redundant, but it keeps the
  order invariant in `New`, including for hand-built sets.
- The `### Lens:` block text now lives in `ReviewGuidance`, including "A point it fails is a `## Bad` issue". A reviewer
  prompt change is a `lens` change, not an `orchestrate` change.
- `Unfilled` takes one stage and one body, so `check` asks twice for a change: once for the proposal while proposed and
  once for the design while accepted or designed. Merging those into one call would move the status gate into `lens`.
- `check.LoadLenses` still turns a load error into a config finding, and a broken guidance file still fails at `check`
  and at scaffold time rather than at design confirm. That behavior is unchanged.
- Verify needed an unrelated gate fix: a gosec directory-mode finding in `internal/change/record_test.go` moved from
  `0o755` to `0o750`. No behavior change.
- Byte-identical output is pinned by the existing goldens and prompt tests, and the new `lens` tests cover the empty set,
  an unclosed comment, and a one-line "Not relevant: why".

## Follow-ups

- Port review-analysis's guard inventory to `lens.Set` and then decide whether `All()` stays exported. Propose the port
  as part of that change, with a test that it reads lenses in name order.
- Unify HTML-comment stripping with the copy in `change` (close-out and PR body), where the same unclosed-comment rule
  is still written twice. This change deliberately moved only the `check` copy.
- Consider a `lens`-owned section type so `lens` stops importing `templates`, and propose it only when a second renderer
  or a non-template caller needs the sections.
