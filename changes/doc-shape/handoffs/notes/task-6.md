# Task 6 handoff

## Done

- Added the `docshape` box to ARCHITECTURE.md's `### Storage and read models` diagram, labelled "flow headings and hint
  rule", with edges to config, docs, change, check, lens, and orchestrate.
- Split the combined `docs and change` node into separate `docs` and `change` nodes, both still fed by the frontmatter
  and markdown node, so `docshape` can point at each one.
- Added a sentence beside the diagram saying `docshape` names the flow's headings and one hint rule for those six
  packages.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- None. This is the last task in the change.

## Commit

Add docshape to the storage diagram

The architecture's storage view did not show the leaf module that now names the flow's headings and holds the single
hint rule. The diagram and its note now record that config, docs, change, check, lens, and orchestrate share it.
