# Final fix handoff

## Done

- `renderPlaceholder` now writes the handoff's `## Done` heading from `docshape.HandoffDone`, so the placeholder
  writer and its readers (`CheckTaskNote`, `IsPlaceholderNote`, `AssembleHandoff`) share one source.
- `orchestrate/summary.go`'s two fallback messages build `"## Done"` from `docshape.HandoffDone` as well.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- None.

## Commit

Use docshape constant for handoff Done heading

A placeholder note still wrote `## Done` as a literal, so renaming the constant would have silently stopped the note
parsing as a placeholder. The writer and the summary's fallback messages now read the same constant as the readers.
