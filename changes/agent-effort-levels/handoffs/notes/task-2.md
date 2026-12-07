# Task 2: Harness effort forwarding

## Done

- Added `harness.SupportsEffort`, true for `claude`, `opencode`, and `generic`, false for `agy` and unknown names.
- OpenCode batch maps `Request.Effort` onto `--model <model>#<effort>`, falls back to `OpencodeDefaultModel` when the role names no model, warns when no model is available, and leaves a model id that already names a variant alone. Interactive mode warns that effort is ignored.
- Added `{effort}` to the generic adapter's placeholders; Claude keeps its `--effort`; Antigravity still ignores separate effort and relies on its model slugs.
- Added adapter tests for batch and interactive OpenCode effort, default-model resolution, missing-model and existing-variant cases, generic `{effort}` (set and empty), Antigravity ignoring effort, and `SupportsEffort`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Turn builders can now set `harness.Request.Effort` from `Role.Effort`; the adapters forward it without further plumbing.
- The TUI still renders OpenCode interactive model warnings through `OpencodeInteractiveModelWarning`. The UI task should also surface `OpencodeInteractiveEffortWarning` when a role has an effort in interactive mode.
- `OpencodeDefaultModel` reads the process environment in the adapter, matching its existing behavior; callers with a custom environment are unaffected because the adapter resolves the fallback itself.

## Commit

feat(harness): Forward effort to adapters

OpenCode can now apply a role's reasoning level as a model variant in batch mode, and generic templates can name `{effort}`. Antigravity keeps its slug-encoded effort so a separate level never conflicts with the selected model.
