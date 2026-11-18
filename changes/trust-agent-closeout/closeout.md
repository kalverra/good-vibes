---
draft: true
---

# Close-out

## Consequences

- **Easier:** Closing a change no longer pauses for human review of `closeout.md` or manual deletion of a `draft: true` marker. Both orchestrated runs and `gv-close` produce a close-out ready for `good-vibes done`, and `good-vibes land` points straight to `good-vibes done <slug>`. Run state and config naming (`implement.closeout.enabled`, `CloseoutWritten`) now match what the step actually does.
- **Harder:** Without a pre-`done` human gate, weak close-out prose goes straight into `docs/decisions/<slug>.md`. Section validation, the orchestrator's repair turn, and editing the generated ADR afterward mitigate this. Removing `implement.closeout.draft` without an alias also breaks any existing config that set `draft = false`.
- **Revisit:** Because there is no longer a marker distinguishing human edits from run output, a fresh run (`!resuming`) skips the close-out turn whenever `closeout.md` already exists. If re-runs ever need to regenerate a prior run's close-out automatically, we will need a way to tell them apart.

## Alternatives considered

- **Opt-in config toggle for the draft gate:** Rejected because keeping two sets of prompts, landing hints, and validation paths for a review step we want gone adds complexity with no lasting benefit.
- **Keeping `implement.closeout.draft` as a config key or alias:** Rejected because a key named `draft` is misleading once close-outs are final, and breaking the config key aligns with the repo's PoC policy.
- **Unconditionally overwriting `closeout.md` on a fresh run:** Rejected because a person may have written or edited `closeout.md` beforehand; keeping any pre-existing file when `!resuming` preserves that work while `gv-close` remains available to update it.

## Implementation notes

- **Cross-package removal order:** The design placed removal of `CloseoutIsDraft` in Phase 1 before its caller in `internal/orchestrate` was updated in Phase 2. Removing it first would have broken compilation and failed Phase 1 verification, so `CloseoutIsDraft` and `closeoutDraftProblem` stayed in place until `internal/orchestrate` was updated, then were removed in the final pass.
- **Legacy `draft: true` files:** `good-vibes done` still accepts older `closeout.md` files that carry `draft: true` front matter, validates the four required sections, and strips the marker when writing the ADR.
- **Config migration:** Existing configs that set `implement.closeout.draft` must switch to `implement.closeout.enabled`.

## Follow-ups

None.
