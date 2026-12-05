# Task 2 notes

## Done

- Added `harness.Request.System` and `harness.SystemPrompt`. Claude passes system text with `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` at start and in print mode; OpenCode, Antigravity, and generic prepend it to a fresh session's first prompt, and a hosted runner does the same for adapters that do not carry it in the start command.
- Split the final reviewer and docs pass prompts into embedded run-constant system templates (role rules, verdict format, ranking, review standards, doc rules) and per-round turn templates (proposal, design, docs map, packet paths, verify, findings).
- Final reviewer turns, the docs pass, both doc re-asks, and reviewer doc re-asks all send the matching system text, so a resumed agent never sees its system change between rounds.
- The runner saves the live agent's system text, restarts an agent when a turn's system text differs, and includes system text in warm-spare start specs so an adopted spare matches.
- Added tests for Claude argv in start and print mode, OpenCode's fresh-versus-resumed prepend, byte-identical system text across three final rounds, a lost reviewer getting the same system text, and the runner restart. Updated `docs/concepts/orchestrated-runs.md` to say where review standards live.

## Deviations

- A custom `implement.prompts.final_reviewer` is now turn text only; the review standards always come from the embedded system template. I removed the load-time check that a final reviewer override render `.Context`, since the override can no longer drop the standards. The turn render still receives `.Context` for compatibility with existing overrides that reference it.
- The docs pass still sends its docs map, impact list, and diff on every round. This task splits system from turn text; slimming later doc rounds is phase 2 work.

## Open issues

- The runner compares system text by exact string. The final reviewer and docs helpers therefore pass only run-constant fields; adding a round number, timestamp, or findings count to those templates would restart the agent and lose the cache.
- `--append-system-prompt` is Claude-only. A hosted OpenCode or Antigravity agent reads the system text in its first prompt, so its first turn is larger; resumed turns and later rounds carry no extra system text.

## Next-phase notes

- Phase 2's follow-up rounds must keep all new round-specific material (previous findings, verdict paths, fix packet, rules about the fix diff) in the turn template, never `final-reviewer-system.md` or `final-docs-system.md`.
- Reuse `l.finalReviewerSystem` and `l.finalDocsSystem` for the follow-up turns so the resumed reviewer and docs agents keep their exact system text.
- `turnSpec.system` is the seam that carries system text through `runReviewers` to the adapter.

## Commit

feat(review): cache stable review system text

Reviewers rebuilt the same role rules, verdict format, and standards into every round's prompt, so a harness could not reuse a cached prefix and a slim follow-up turn still lacked them. Passing that text as run-constant system text keeps the cache warm and gives every fresh agent the rules.
