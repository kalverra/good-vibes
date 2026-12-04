# Close-out

## Overview

A new orchestrated run now refuses to start when neither gate has a project check, and the same refusal appears in `--print` and on the start screen. One predicate, `GateChecksProblem`, feeds all three surfaces, and each start choice evaluates it against the final-gate config that choice will actually run.

```mermaid
flowchart LR
  subgraph Before
    B1[new orchestrated start] --> B2[run with gv-fix only]
  end
  subgraph After
    A1[new orchestrated start] --> P{GateChecksProblem}
    P -->|a check in either gate| A2[run]
    P -->|none, require_checks true| A3["refuse at Start\nno record, claim, or worktree"]
    P --> A4["--print: blocked: remedy"]
    P --> A5["start screen: ⛔ per choice"]
    P -.->|resume keeps saved settings| A2
  end
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** A newcomer learns about missing checks before a run spends money, and the plan, screen, and `Start` give the same answer.
- **Easier:** A person who wants an unverified run sets `implement.require_checks = false` in config, a profile, `--set`, or the environment, the same way as other readiness settings.
- **Easier:** The refusal reuses the existing built-in check list, so it combines with failed configured pre-checks and leaves no partial run behind.
- **Harder:** Existing repos without project checks will have their next new orchestrated run refused until they configure a check or opt out. This is the intended break for a PoC.
- **Harder:** Tests and fixtures that start runs with a bare config now need the opt-out; the shared helpers set it, so a surface test must deliberately turn the gate back on.
- **Revisit:** Whether a check in either gate is enough, or whether an empty verify gate with a final-only check should still warn.

## Alternatives considered

- **Warn only, never refuse.** Rejected because the warning is one line among many in a plan most people never print, and a run that starts is hard to stop before it costs money.
- **Hard error in `PrepareStart`.** Rejected because it would stop `--print` from showing the rest of the plan and prevent the start screen from opening, hiding the profile and final-gate choices that might add the missing check.
- **Count the built-in `gv-fix` step as a check.** Rejected because it formats and regenerates; it tests nothing.
- **Guess checks from the repo.** Rejected because that is `gv-configure`'s job, and guessing would hide setup gaps rather than surface them.
- **Invent a `[implement.pre_checks.project_checks]` entry with `disabled`.** Rejected because built-in checks have no config entry, and a fake entry would need a `run` command and confuse the merge rules. A dedicated `implement.require_checks` key is simpler.
- **Refuse interactive sessions too.** Rejected because interactive sessions run no gate, their prompt already tells the agent to run the tests, and blocking them removes the cheapest way to try the flow.

## Implementation notes

- The design planned one `PreparedStart.Gate` evaluated against the base config. That went stale the moment a profile, rating overlay, or risk overlay added a final-verify check: the plan and screen warned about a refusal that `Start` would not make. The shipped version puts `Gate` on each `StartChoice`, evaluated with that choice's applied `FinalConfig`, and the plan prints the default choice's gate. The design's stated risk was real and is fixed rather than left as a known limitation.
- `RequireChecks` lives on `ProfileConfig` as well as `ImplementConfig`, because the design promises a profile can set it. It follows the normal layering, including `--set` and `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS`.
- Limits a user or maintainer will hit:
  - The check asks only that some check exists in either gate. A single final-verify check passes even if the verify gate stays empty, so per-task verification can still be absent.
  - A resume never re-evaluates the gate; it keeps the settings the run saved, even if the project later removes all checks.
  - Interactive and single-session choices are unaffected and hide the `⛔` line by design.
  - The shared CLI test harness injects `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false`, so a test of the default-on behavior must override it explicitly.

## Follow-ups

- **Require a per-task check:** Propose a change that refuses or warns when `implement.verify` is empty but `implement.final.verify` has a check, so a run cannot pass the gate while every task goes untested.
- **Make the harness default match production:** Propose replacing the CLI test harness's injected `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false` with per-fixture opt-outs, so new tests exercise the default-on gate unless they say otherwise.
- **Teach the configure skill to verify the gate:** Propose having `gv-configure` end by checking that at least one gate has a check, so a repo that runs the skill cannot finish setup in the state the new refusal rejects.
