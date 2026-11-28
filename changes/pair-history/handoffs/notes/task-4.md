# Task 4 note

## Done

- Replaced `PairInput.Installed map[string]bool` with `Harnesses map[string]PairHarness` in `PairInput`,
  `StartInput`, and `PlanStart`.
- Exported `tui.Catalog.harnessChecks` as `PairHarnesses` and wired both `cli` start paths to
  `catalog.PairHarnesses()`; removed the now-unused `Catalog.InstalledHarnesses` and pointed its test at
  `PairHarnesses`.
- Renamed `pairInstalled` to `pairAvailable`, which drops a used lineup when a probed harness is not installed or when a
  role names an exact model that is absent from a non-empty model list. A harness never probed, an empty model list, and
  a nil map keep the lineup.
- Added a table test covering listed models, an absent worker or reviewer model, an uninstalled harness, a never-probed
  harness, an empty model list, and a nil map.

## Deviations

None.

## Open issues

- Tier roles (`claude:mid` with no `Model`) still skip the model check until `PairInput.Resolve` reads the resolved
  model in the next task.

## Next-phase notes

- Add `PairInput.Resolve` from `Catalog.ModelFor`, use it for both the group key and the availability check, and add the
  spelling-grouping test the design lists.
- The docs task still owns the note in `docs/concepts/orchestrated-runs.md` that a used lineup is offered only while its
  harness and exact model are available.

## Commit

Check installed harnesses and models in history

History only knew that a harness name was installed, so it could offer a lineup whose binary or model was gone, and it
never checked a model at all. Passing the catalog's probed harnesses and model lists lets the start screen drop a lineup
this machine cannot run.
