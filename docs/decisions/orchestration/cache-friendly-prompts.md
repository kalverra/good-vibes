---
id: adr-cache-friendly-prompts
title: Make agent prompts cache-friendly across sessions
type: decision
summary: Put shared prompt content first, drop redundant per-session metadata, and strip dynamic Herdr sender tags so separate agent sessions reuse prompt caches.
area: orchestration
touched:
    - internal/config
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/runner
related:
    - config
    - configuration
    - herdr
    - orchestrated-runs
closed: "2026-12-06"
---

# Make agent prompts cache-friendly across sessions

## Context

Every major AI provider keys prompt caching on the exact leading token sequence, not on a conversation ID. Two fresh
agent sessions on the same model share a warm prefix cache as long as their opening tokens match byte-for-byte.

Today, good-vibes busts cross-session prompt caches at the start of User Message 1 in three ways:

1. **Herdr sender tags at byte 0.** Good-vibes reports run progress on its own terminal through OSC 7501, which makes
   herdr-core treat good-vibes as another coding agent. Every prompt sent through `hc send` gets wrapped in
   `<hc from="t4j6">...</hc>`. The tag is noise—good-vibes is not an agent waiting for `hc send` replies—and whenever a
   run resumes in a new terminal, the terminal ID changes at byte 0 and invalidates the cached static prefix.
2. **Per-reviewer identity and paths at the top of reviewer prompts.** Reviewer prompts open with the reviewer number,
   harness/model name, saved prompt file path, and verdict file path—all before the shared review rules, proposal, and
   design (often 25–50 KB). Parallel reviewers running on the same model cannot reuse each other's cached prefix, and
   subsequent rounds miss it too.
3. **Redundant dynamic fields.** Asking a reviewer to echo its own reviewer identity in verdict front matter is
   unnecessary: the orchestrator already knows which reviewer wrote each verdict file and falls back to that identity.
   Likewise, naming a per-reviewer saved prompt file inside the prompt exists only as a workaround for truncated PTY
   pastes; if a paste is cut, the tail is what disappears, while putting a unique path near the top breaks prefix
   sharing for every reviewer.

Worker prompts already place rules, checks, and design ahead of the current task, so tasks in the same run share a
prefix—except for the change slug on line 1 and the `<hc>` wrapper at byte 0.

```mermaid
flowchart LR
  TAG["hc from=t4j6 (changes on new terminal)"] --> META["Reviewer # / model / prompt path / verdict path"]
  META --> SHARED["Shared rules, checks, Proposal, Design (25-50 KB)"]
  SHARED --> TASK["Diff / Current task"]
  style TAG fill:#fdd,stroke:#c33
  style META fill:#fdd,stroke:#c33
```

## Goals and non-goals

**Why now:** Runs spawn fresh sessions per task and multiple reviewers in parallel. Every unnecessary cache miss at turn
1 pays full input or cache-write rates on the same proposal, design, and rules over and over.

**Goals:**

- Order every agent prompt from most stable to most specific: generic rules and checks first, change-scoped context
  (proposal, design, shared diff index) next, and per-session instructions (current task, verdict path, done-file path)
  last.
- Remove dynamic fields that do not earn their keep: stop telling reviewers their number or model identity or asking
  them to echo it in front matter, and stop embedding a per-reviewer saved prompt path in the prompt body.
- Stop orchestrator prompts sent through herdr-core from carrying a dynamic `<hc from="...">` wrapper at byte 0, without
  breaking turn waiting or child lifecycle.
- Verify with a real two-session check on a primary harness that turn 1 of session 2 actually reads from cache (or
  document any harness-injected prefix that prevents it).

**Non-goals:**

- Replacing herdr-core or changing how interactive panes, holds, or done files work.
- Changing what information reviewers or workers receive (verdict format, diff packets, or task context stay intact).
- Deleting saved prompt archives on disk if they remain useful for post-run debugging; only the per-reviewer path inside
  the prompt body is dropped.

## Decision

Reorder worker and reviewer prompts into stable-first layers, drop redundant per-reviewer identity and prompt-path
lines, and prevent dynamic Herdr sender tags from wrapping orchestrator prompts.

### Before

```mermaid
flowchart TD
  B1["Byte 0: hc sender tag (per terminal)"] --> B2["Per-session header (slug, reviewer #, model, paths)"]
  B2 --> B3["Shared rules, checks, Proposal, Design"]
  B3 --> B4["Task or diff tail"]
  style B1 fill:#fdd,stroke:#c33
  style B2 fill:#fdd,stroke:#c33
```

### After

```mermaid
flowchart TD
  A1["Generic rules and checks (shared across runs)"] --> A2["Change context: Proposal, Design, shared diff index"]
  A2 --> A3["Per-session tail: current task, verdict path, done path"]
  style A1 fill:#dfd,stroke:#2a2
  style A2 fill:#dfd,stroke:#2a2
```

**What gets dropped vs. kept:**

- **Drop reviewer number and model identity from prompts and verdict front matter.** The binary already assigns each
  verdict file to a specific reviewer and uses that identity as its fallback. Removing the echo eliminates both a cache
  breaker and a formatting failure mode.
- **Drop the per-reviewer saved prompt path from the prompt body.** Diffs already live in files, so prompts no longer
  carry raw patches. Keeping a saved copy on disk for debugging is fine, but naming a unique file per reviewer inside
  the prompt hurts caching without reliably rescuing a truncated paste.
- **Keep the verdict path, note path, and done-file path, moved to the end.** The agent needs these to write its output,
  and placing them last leaves everything above them cacheable.
- **Suppress the `<hc from="...">` wrapper on orchestrator sends.** Good-vibes is a deterministic runner, not an agent
  expecting replies over `hc send`; keeping byte 0 clean protects cross-session prefixes across terminal resumes and
  avoids misleading agents that follow `hc --skill`.

**Why this beats alternatives:**

- *Keep the current layout and only fix `<hc>` tags:* leaves parallel reviewers and multi-round reviews busting cache on
  line 1 because of reviewer numbers and file paths.
- *Move Proposal and Design out of prompts into files:* saves prompt tokens on turn 1, but forces every fresh session to
  spend extra tool calls and round trips reading the same files anyway. Ordering the prompt stable-first gets cache hits
  with zero extra tool turns.

**Ratings:**

- **Complexity: medium** — Coordinating prompt reordering, redundant-field removal, and tag-free `hc send` spans
  orchestration templates, verdict parsing, and the Herdr runner's send/wait contract, requiring care not to regress
  turn tracking or custom prompt templates.
- **Risk: low** — Blast radius is limited to prompt text and send options, with no persistent state or worktree changes,
  and unit plus golden tests catch template, verdict, and runner regressions loudly.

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

- **Easier:** parallel reviewers on one diff share a byte-identical prefix through the shared sections, and the final
  reviewer and docs-pass system text is identical across reviewer slots. Consecutive worker tasks in a change share
  everything through `## Design`, and tasks in different changes share the static rules, note, and checks prefix.
- **Easier:** a run resumed in a new terminal no longer changes byte 0, so a warm cross-session prefix survives the
  terminal change.
- **Easier:** reviewers no longer have to echo their own identity; the binary fills the verdict's `reviewer:` field from
  the reviewer it assigned.
- **Easier:** the cache property is pinned by tests that assert byte-prefix sharing and full system-text equality, so a
  regression fails loudly instead of quietly costing full input rates.
- **Harder:** prompt order is now a cache contract. Adding per-session text above the tail, or moving a path back to the
  top, breaks prefix reuse without failing a build.
- **Harder:** custom prompt overrides still receive every template field, but they own their own ordering. An override
  can reintroduce the misses the embedded templates avoid.
- **Harder:** `hc wait` now relies on herdr-core falling back to `ppid:<pid>` when `HC_TERMINAL_ID` is absent, and on
  `last_send` being keyed the same way as `hc send`. A future herdr-core change to that fallback or keying would break
  turn waiting.
- **Harder:** a saved prompt archive is less self-describing because the body no longer names the reviewer; the
  archive's file name still identifies it.
- **Revisit:** whether real harness runs actually show cache reads. This change removes good-vibes-side breakers only; a
  harness that injects its own dynamic prefix still caps cross-session reuse.

## Alternatives considered

- **Fix only the herdr sender tags and keep the prompt layout.** Rejected because parallel reviewers and later review
  rounds would still miss cache on line 1, where the reviewer number, name, and paths sat ahead of the shared proposal
  and design.
- **Set `notes = false` in the herdr-core config.** Rejected because it disables notes for every unrelated agent session
  on the machine and fails out of the box for every new user. Stripping `HC_TERMINAL_ID` only from the two runner
  commands keeps the fix local.
- **Remove `Number`, `Reviewer`, and `PromptPath` from the Go template structs.** Rejected because custom templates
  configured through `implement.prompts.*` would break for no caching benefit. The fields stay populated even though the
  embedded templates stop rendering them.
- **Move the proposal and design out of prompts into files.** Rejected because it trades prompt tokens on turn 1 for
  extra tool calls and round trips in every fresh session. Stable-first ordering gets the same cache reuse with no added
  turns.

## Implementation notes

- The design treated the prompt work as turn-template reordering. Reviewer cache equality also required the final
  reviewer and docs-pass **system** templates: after the turn prompts were reordered, system text still rendered the
  reviewer number and name, so parallel reviewers shared a turn prefix but not system text. The final fix removed both
  fields and pinned full system-text equality in tests.
- `final-reviewer.md` and `final-docs.md` had no verdict-format block in the turn prompt to move, because that format
  lives in their system text. Their turn prompts now lead with the static packet-reading instructions and put the
  verdict or output path in the `## Before you stop` tail.
- The phase-fix note instruction was reworded to say "Describe the final state of the phase" instead of naming the phase
  number, and the final worker's title dropped the slug. Both go beyond the design's literal section moves, but they
  keep the leading bytes stable across phases and changes.
- The worker prefix is not global. Different changes stop sharing at the change header, which carries the slug and
  design path. Only the rules, note guidance, and checks are shared across changes.
- The change removes prompt-side dynamic bytes; it cannot remove a harness's own dynamic system prefix. Cross-session
  hits on a given harness remain an empirical question.
- Custom `final-worker` overrides keep every field but render their own order; the embedded template does not constrain
  them.
- Prompt archives are still saved beside the verdict for post-run debugging; only the in-prompt reference to the saved
  path was removed.

## Follow-ups

- Run the design's manual two-session check on a primary harness: start two fresh sessions on one model, then inspect
  the run's `state.json` and logs for `cache_read_tokens > 0` on turn 1 of the second session and confirm no
  `<hc from="...">` wrapper. If a harness injects its own dynamic prefix, document it in the herdr guide or a cache
  note.
- Mark `docs/decisions/orchestration/worker-task-context.md` as superseded by the new ADR, or add a pointer to it, so a
  planner does not follow its old prompt-order diagram.
- Add a line to the config reference's prompt-override section telling custom template authors to keep per-session
  content in the tail. The fields are documented today, but not the ordering they must preserve for cache reuse.

## Docs checked

- docs/concepts/configuration.md — still true: the fix to `internal/config/defaults.toml` only re-wraps comment lines
  and makes `reviewer:` optional in the verdict-format comment. It adds no key, default, or layer rule. The doc covers
  the config layers, their order, env naming, and profile overlay, and all of that is unchanged.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — updated
