# Close-out

## Overview

```mermaid
flowchart TD
  subgraph runner["Runner: send without tags"]
    R1["hc run --no-notify"] --> R2["Child agents stay attached to the run terminal"]
    R3["hc send / hc wait drop HC_TERMINAL_ID"] --> R4["herdr-core sees a parent-process caller: no hc sender tag, wait still tracks the send"]
  end
  subgraph prompts["Prompts: stable-first"]
    P1["Static role rules, note guidance, project checks"] --> P2["Change context: change header, proposal, design, handoffs, diff index"] --> P3["Per-session tail: current task, verdict path, note path"]
    P4["Reviewers carry no number, name, or saved-prompt path"] --> P2
  end
```

## Consequences

- **Easier:** parallel reviewers on one diff share a byte-identical prefix through the shared sections, and the final reviewer and docs-pass system text is identical across reviewer slots. Consecutive worker tasks in a change share everything through `## Design`, and tasks in different changes share the static rules, note, and checks prefix.
- **Easier:** a run resumed in a new terminal no longer changes byte 0, so a warm cross-session prefix survives the terminal change.
- **Easier:** reviewers no longer have to echo their own identity; the binary fills the verdict's `reviewer:` field from the reviewer it assigned.
- **Easier:** the cache property is pinned by tests that assert byte-prefix sharing and full system-text equality, so a regression fails loudly instead of quietly costing full input rates.
- **Harder:** prompt order is now a cache contract. Adding per-session text above the tail, or moving a path back to the top, breaks prefix reuse without failing a build.
- **Harder:** custom prompt overrides still receive every template field, but they own their own ordering. An override can reintroduce the misses the embedded templates avoid.
- **Harder:** `hc wait` now relies on herdr-core falling back to `ppid:<pid>` when `HC_TERMINAL_ID` is absent, and on `last_send` being keyed the same way as `hc send`. A future herdr-core change to that fallback or keying would break turn waiting.
- **Harder:** a saved prompt archive is less self-describing because the body no longer names the reviewer; the archive's file name still identifies it.
- **Revisit:** whether real harness runs actually show cache reads. This change removes good-vibes-side breakers only; a harness that injects its own dynamic prefix still caps cross-session reuse.

## Alternatives considered

- **Fix only the herdr sender tags and keep the prompt layout.** Rejected because parallel reviewers and later review rounds would still miss cache on line 1, where the reviewer number, name, and paths sat ahead of the shared proposal and design.
- **Set `notes = false` in the herdr-core config.** Rejected because it disables notes for every unrelated agent session on the machine and fails out of the box for every new user. Stripping `HC_TERMINAL_ID` only from the two runner commands keeps the fix local.
- **Remove `Number`, `Reviewer`, and `PromptPath` from the Go template structs.** Rejected because custom templates configured through `implement.prompts.*` would break for no caching benefit. The fields stay populated even though the embedded templates stop rendering them.
- **Move the proposal and design out of prompts into files.** Rejected because it trades prompt tokens on turn 1 for extra tool calls and round trips in every fresh session. Stable-first ordering gets the same cache reuse with no added turns.

## Implementation notes

- The design treated the prompt work as turn-template reordering. Reviewer cache equality also required the final reviewer and docs-pass **system** templates: after the turn prompts were reordered, system text still rendered the reviewer number and name, so parallel reviewers shared a turn prefix but not system text. The final fix removed both fields and pinned full system-text equality in tests.
- `final-reviewer.md` and `final-docs.md` had no verdict-format block in the turn prompt to move, because that format lives in their system text. Their turn prompts now lead with the static packet-reading instructions and put the verdict or output path in the `## Before you stop` tail.
- The phase-fix note instruction was reworded to say "Describe the final state of the phase" instead of naming the phase number, and the final worker's title dropped the slug. Both go beyond the design's literal section moves, but they keep the leading bytes stable across phases and changes.
- The worker prefix is not global. Different changes stop sharing at the change header, which carries the slug and design path. Only the rules, note guidance, and checks are shared across changes.
- The change removes prompt-side dynamic bytes; it cannot remove a harness's own dynamic system prefix. Cross-session hits on a given harness remain an empirical question.
- Custom `final-worker` overrides keep every field but render their own order; the embedded template does not constrain them.
- Prompt archives are still saved beside the verdict for post-run debugging; only the in-prompt reference to the saved path was removed.

## Follow-ups

- Run the design's manual two-session check on a primary harness: start two fresh sessions on one model, then inspect the run's `state.json` and logs for `cache_read_tokens > 0` on turn 1 of the second session and confirm no `<hc from="...">` wrapper. If a harness injects its own dynamic prefix, document it in the herdr guide or a cache note.
- Mark `docs/decisions/orchestration/worker-task-context.md` as superseded by the new ADR, or add a pointer to it, so a planner does not follow its old prompt-order diagram.
- Add a line to the config reference's prompt-override section telling custom template authors to keep per-session content in the tail. The fields are documented today, but not the ordering they must preserve for cache reuse.
