---
slug: converge-review-loop
run: 20261205-191216-converge-review-loop
outcome: done
generated: 2026-12-06T02:09:17Z
---

# Run summary: converge-review-loop

## Outcome

- Status: done
- Branch: converge-review-loop
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 1h44m
- Cost: $4.79
- Fresh input tokens: 2567432
- Cache read tokens: 168929543
- Cache write tokens: 274445
- Output tokens: 446790

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 3824326 | $2.52 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 168393884 | $2.27 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 2h39m | 51% |
| Worker commands | 2h19m | 45% |
| Gate checks | 10m11s | 3% |
| Review | 4m11s | 1% |
| Overlap | 3h29m | 67% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 4 | 17m53s |
| `go test ./internal/orchestrate/` | test | 3 | 16m47s |
| `go test ./internal/orchestrate/ -run 'TestRunFinalFollowUpRoundReadsFixDiff` | test | 2 | 16m29s |
| `go test ./internal/config/ ./internal/orchestrate/ ./internal/runview/ ./internal/feed/ ./internal/tui/ ./internal/cli/` | test | 1 | 16m3s |
| `go test ./internal/tui/ -run TestRoleFormShowsSuggestedCadence -count=1 >/dev/null` | test | 1 | 15m2s |

Duplicate work:

- `go test ./internal/orchestrate/ ./internal/cli/`: 4 runs, 17m53s; the gate ran `test-runs` 6 times, 9m22s.
- `go test -short ./...`: 6 runs, 1m21s; the gate ran `test` 6 times, 6m33s.
- `go test -race ./...`: 1 run, 33s; the gate ran `race` 3 times, 5m15s.
## Phases

### Phase 1: Keep reviewer conversations across final rounds

Tasks:

- [x] Give the final docs pass its own role and agent, and make `promptDocs` ask the adapter whether a saved session will resume: add `harness.SessionProbe`, implement it on the runner's `roleAdapter` and the headless Claude and OpenCode adapters, and clear the saved session and send the full prompt when it will not. Cover a three-round hosted final gate where reviewer 1 and the docs pass each keep one agent, and a round whose agent was lost. Update the final gate and reviewer prompt paragraphs of `docs/concepts/orchestrated-runs.md`.
- [x] Add `Request.System` and split the final reviewer and docs pass prompts into run-constant system text (role rules, verdict format, review standards) and per-round turn text. Claude passes it with `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` at start and in print mode; other adapters prepend it to a fresh session's prompt; the runner restarts an agent whose system text changed. Cover argv, byte-identical system text across rounds, and the prepend fallback. Describe where review standards go in "Reviewer prompts" in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 22m8s, $0.48, 34093355 input / 105603 output / 33575874 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Give the final docs pass its own role and agent, and make `promptDocs` ask the adapter whether a saved session will resume: add `harness.SessionProbe`, implement it on the runner's `roleAdapter` and the headless Claude and OpenCode adapters, and clear the saved session and send the full prompt when it will not. Cover a three-round hosted final gate where reviewer 1 and the docs pass each keep one agent, and a round whose agent was lost. Update the final gate and reviewer prompt paragraphs of `docs/concepts/orchestrated-runs.md`.

- Added `harness.SessionProbe`; the runner's `roleAdapter` reports a session only while its live agent holds it, and the headless Claude and OpenCode adapters always resume.
- `promptDocs` now takes its adapter, clears a saved session the adapter cannot resume, and falls back to the full prompt for that turn.
- The final docs pass now runs on its own `docs` role and adapter built from reviewer 1's harness and model, including its own wall slot and retirement.
- Added a three-round hosted final-gate test where reviewer 1 and the docs pass each keep one agent, plus a lost-agent case that starts reviewer 1 fresh with the full prompt and standards.
- Updated the reviewer-prompt and final-gate sections of `docs/concepts/orchestrated-runs.md`.

### Task 2: Add `Request.System` and split the final reviewer and docs pass prompts into run-constant system text (role rules, verdict format, review standards) and per-round turn text. Claude passes it with `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` at start and in print mode; other adapters prepend it to a fresh session's prompt; the runner restarts an agent whose system text changed. Cover argv, byte-identical system text across rounds, and the prepend fallback. Describe where review standards go in "Reviewer prompts" in `docs/concepts/orchestrated-runs.md`.

- Added `harness.Request.System` and `harness.SystemPrompt`. Claude passes system text with `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` at start and in print mode; OpenCode, Antigravity, and generic prepend it to a fresh session's first prompt, and a hosted runner does the same for adapters that do not carry it in the start command.
- Split the final reviewer and docs pass prompts into embedded run-constant system templates (role rules, verdict format, ranking, review standards, doc rules) and per-round turn templates (proposal, design, docs map, packet paths, verify, findings).
- Final reviewer turns, the docs pass, both doc re-asks, and reviewer doc re-asks all send the matching system text, so a resumed agent never sees its system change between rounds.
- The runner saves the live agent's system text, restarts an agent when a turn's system text differs, and includes system text in warm-spare start specs so an adopted spare matches.
- Added tests for Claude argv in start and print mode, OpenCode's fresh-versus-resumed prepend, byte-identical system text across three final rounds, a lost reviewer getting the same system text, and the runner restart. Updated `docs/concepts/orchestrated-runs.md` to say where review standards live.

### Phase 2: Make final rounds converge

Tasks:

- [x] Add follow-up rounds: save `Reviewed` and `Findings` on `GateState` after each review round. From round 2, render the previous findings, their verdict paths, and a `final-r<k>-fix` packet from the reviewed tree to the current tree, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules. Have the docs pass judge only the impact docs the fix touched. Add `implement.final.effort` (default `high`) passed as `Request.Effort`, which Claude maps to `--effort`. Update the final gate section of `docs/concepts/orchestrated-runs.md`.
- [x] Defer late findings: add `implement.final.blocking_after` and `implement.final.late_blocking`, move non-blocking findings to `GateState.FollowUps`, approve a round with none blocking, and treat a finding without a category as blocking. On a spent budget, name `good-vibes implement <slug> --accept-findings` as the remedy; the flag moves open findings to follow-ups and approves. Carry the accept command in the feed and offer **Accept findings** in the panel's stop banner beside **Resume**, sent the same way, and describe it in `docs/guides/herdr.md`. List follow-ups in the closeout prompt and the run summary. Add **Follow-up** to `GLOSSARY.md`, and document the keys and the flag where the final gate and commands are described.

Phase totals: 2 checkpoints, 32m59s, $0.87, 72661308 input / 132821 output / 71731958 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add follow-up rounds: save `Reviewed` and `Findings` on `GateState` after each review round. From round 2, render the previous findings, their verdict paths, and a `final-r<k>-fix` packet from the reviewed tree to the current tree, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules. Have the docs pass judge only the impact docs the fix touched. Add `implement.final.effort` (default `high`) passed as `Request.Effort`, which Claude maps to `--effort`. Update the final gate section of `docs/concepts/orchestrated-runs.md`.

- `GateState` now saves `Reviewed`, the tree the last review round judged, and `Findings`, each with its bracketed category and the reviewer that raised it; `GateVerdict` also saves its verdict file path.
- From round 2 the gate writes a `final-r<k>-fix` packet from `Reviewed` to the current tree and renders the previous findings, their verdict files, and the fix packet in both the reviewer and docs pass turns, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules.
- The docs pass in a follow-up round computes impact from the fix diff only, re-judges the docs the fix touched or whose covered code it touched, and carries the previous still-true verdict for every other doc. A resumed docs pass now sends its docs map only on a fresh session.
- Added `implement.final.effort` (default `high`), saved it on the run, passed it as `Request.Effort`, and mapped it to Claude's `--effort` in both start and print mode.
- Added tests for the follow-up prompt, narrow fix packet, docs carry-forward, default effort, Claude argv, and config validation; updated the final gate sections of `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and `internal/config/defaults.toml`.

### Task 4: Defer late findings: add `implement.final.blocking_after` and `implement.final.late_blocking`, move non-blocking findings to `GateState.FollowUps`, approve a round with none blocking, and treat a finding without a category as blocking. On a spent budget, name `good-vibes implement <slug> --accept-findings` as the remedy; the flag moves open findings to follow-ups and approves. Carry the accept command in the feed and offer **Accept findings** in the panel's stop banner beside **Resume**, sent the same way, and describe it in `docs/guides/herdr.md`. List follow-ups in the closeout prompt and the run summary. Add **Follow-up** to `GLOSSARY.md`, and document the keys and the flag where the final gate and commands are described.

- Added `implement.final.blocking_after` (default `2`) and `implement.final.late_blocking` (default `Correctness` and `Docs`), with validation and a resume that keeps the rules the run saved.
- A final review round now splits its findings. Through `blocking_after` every finding blocks; later only a `late_blocking` category blocks, a finding with no readable `[Category]` always blocks, and a round with nothing blocking approves.
- Deferred findings move to `GateState.FollowUps`, which the close-out prompt lists under `## Follow-ups` and the run summary shows as `- Follow-ups:` instead of `- Open issues:`.
- A spent final review budget stops with every open finding in the reason and names `good-vibes implement <slug> --accept-findings`. That resume flag (`--accept-findings`, which implies a resume) moves the findings to follow-ups and approves without another reviewer turn.
- The feed carries `accept_findings` only for that stop, and the Herdr stop banner shows **Accept findings** beside **Resume**, sending the feed's command the same way. Documented the keys, flag, feed field, glossary term, and panel behavior.

### Phase 3: Suggest review cadence and the final worker

Tasks:

- [x] Add `SuggestCadence` with `[implement.suggest]` defaults (cadence per risk, a one-step raise for high complexity, `defer_limit`), apply it below person edits, risk entries, and an explicit `review_cadence`, and save `CadenceSource` and `CadenceReason` on each `PhaseLineup`. Show `suggested · <reason>` on the start screen, in `--print`, `status`, and the feed. Cover the rule cases, precedence, a resume that keeps the saved source, and the `hold-blocked-turns` ratings yielding `task, task, phase, phase`. Add **Suggested cadence** to `GLOSSARY.md` and update "Review cadence" in `docs/concepts/orchestrated-runs.md`.
- [x] Suggest the final worker from the change's pair rating when `implement.final.worker` is unset, shown on the final gate row with its reason. Have `good-vibes design <slug>` print the suggested review plan after the TODO validates, and add one line to the `gv-design` skill template asking the planner to read it before settling phases.

Phase totals: 3 checkpoints, 48m22s, $3.42, 64613054 input / 201578 output / 63258855 cache read / 274445 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `SuggestCadence` with `[implement.suggest]` defaults (cadence per risk, a one-step raise for high complexity, `defer_limit`), apply it below person edits, risk entries, and an explicit `review_cadence`, and save `CadenceSource` and `CadenceReason` on each `PhaseLineup`. Show `suggested · <reason>` on the start screen, in `--print`, `status`, and the feed. Cover the rule cases, precedence, a resume that keeps the saved source, and the `hold-blocked-turns` ratings yielding `task, task, phase, phase`. Add **Suggested cadence** to `GLOSSARY.md` and update "Review cadence" in `docs/concepts/orchestrated-runs.md`.

- Added `implement.suggest` with per-risk cadence defaults, a high-complexity one-step raise, and `defer_limit`, plus validation and generated config docs.
- Implemented `SuggestCadence` and applied it below a person's edit, risk entries, and an explicit `review_cadence`, saving `CadenceSource` and `CadenceReason` on every `PhaseLineup`.
- Showed `suggested · <reason>` on the start screen, in `--print`, in `status`, and carried `cadence_source` and `cadence_reason` in the feed.
- Kept the saved source through run-time roster writes, so an agent edit after a resume does not lose it.
- Covered the rule cases, precedence, a resume that keeps the saved source, and the `hold-blocked-turns` ratings yielding `task, task, phase, phase`.
- Added **Suggested cadence** to `GLOSSARY.md` and updated **Review cadence** in `docs/concepts/orchestrated-runs.md`.

### Task 6: Suggest the final worker from the change's pair rating when `implement.final.worker` is unset, shown on the final gate row with its reason. Have `good-vibes design <slug>` print the suggested review plan after the TODO validates, and add one line to the `gv-design` skill template asking the planner to read it before settling phases.

- Added `SuggestFinalWorker`: a `high` pair rating with `implement.final.worker` unset suggests the first phase's first reviewer as the final worker, with the reason `high-rated change`.
- Saved the suggestion source and reason on `FinalLineup`, so the start screen's final row, `--print`, and `status` show `suggested · high-rated change`.
- Kept config, a risk `final.worker` overlay, and a person's final-worker edit ahead of the suggestion; a phase edit no longer cancels it, while a run-wide reviewer edit moves it with the first phase reviewer.
- `good-vibes design <slug>` now prints the suggested review cadence per phase once the TODO grammar validates.
- Added the planner line to the `gv-design` skill template and documented the final-worker suggestion in the concept and config reference.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it describes the layer order, env naming, and profile overlay, none of which the diff changes. The new keys (`implement.suggest.*`, `final.blocking_after`, `final.late_blocking`, `final.effort`) are listed in the config reference, which the doc links to and which the change regenerated. Profiles still overlay `implement.*` by key, so the new final keys follow the same rule. (docs:claude@claude-opus-5-5)
- docs/concepts/implement-sessions.md — updated
- docs/guides/agent-access.md — still true: it covers how `guide` and the skill stubs deliver embedded skills, not what each skill says. The design skill only gains a sentence about reading the suggested cadence that `good-vibes design` prints, and the guide's account of `guide design`, the `Next:` hint, and stubs still holds. (docs:claude@claude-opus-5-5)
