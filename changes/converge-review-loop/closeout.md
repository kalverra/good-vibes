# Close-out

## Overview

Review now follows the risk, and later final rounds build on the round before instead of restarting. The start plan
suggests a cadence for each phase and a final worker from the ratings; the docs pass runs on its own agent; run-constant
review text lives in the harness's cached prefix; and the gate reviews the fix, not the whole change, after round 1.

```mermaid
flowchart LR
  subgraph Before
    B1[ratings] -->|pick pair only| B2[every phase: change cadence]
    B2 --> B3[final round: whole diff, every round]
    B3 --> B4[reviewer and docs pass share one agent]
    B4 -->|agent stop and restart| B5[new conversation, slim prompt]
    B3 -->|any finding blocks| B3
  end

  subgraph After
    A1[change and phase ratings + phase count] --> A2[suggested cadence per phase, with reason]
    A2 --> A3[phase or task review where risk is high]
    A3 --> A4[final round 1: whole diff, high effort]
    A5[docs pass: own agent] -.-> A4
    A6[system text and effort in the cached prefix] -.-> A4
    A4 --> A7[later rounds: prior findings + fix diff, resumed agent]
    A7 -->|late non-blocking finding| A8[follow-up in the close-out]
    A7 -->|Correctness or Docs finding| A7
    A7 -->|budget spent| A9[accept findings, or stop]
  end
```

## Consequences

- **Easier:** high-risk phases get their own review before the final gate, so the gate meets a smaller diff and fewer
  rounds.
- **Easier:** the reviewer and docs pass keep separate agents, and stable review text sits in the prompt cache, so later
  rounds resume instead of paying to rebuild context.
- **Easier:** a late naming or design finding no longer forces another round; it lands in the close-out with the rest of
  the follow-ups.
- **Easier:** a spent review budget has one visible remedy, `--accept-findings`, in the stop reason, the CLI, and the
  Herdr panel.
- **Easier:** a planner sees the suggested review plan while rating phases, and a person sees the suggestion and its
  reason on the start screen before accepting it.
- **Harder:** the run wall now holds a second final agent, and layouts sized for two final panes may crowd.
- **Harder:** final agents are long-lived, so a changed system text or effort level silently restarts one and loses the
  cache. Keeping those fields run-constant is now a design constraint, not a detail.
- **Harder:** the cadence suggestion changes the default review behavior of projects that relied on `change`, and a
  suggestion that moves every phase off `change` can leave the final gate with no reviewers.
- **Harder:** deferral trusts the bracketed category, so a correctness bug labeled Design can wait for the close-out.
- **Revisit:** the final round number is `FinalReviews` in prompts and file names but `GateState.Round` in the loop, and
  the two diverge on resume.
- **Revisit:** follow-ups dedupe by exact text and category, so a reviewer that rephrases a deferred finding adds a
  second entry.
- **Revisit:** a spent-budget stop embeds the full finding text, which can make the one-line stop reason multi-line.

## Alternatives considered

- **A fixed cadence default, or one derived from the change's max risk.** Rejected: it is all-or-nothing and fits
  neither a one-phase docs edit nor a four-phase concurrency change, and leaving it off by default is what let
  `hold-blocked-turns` build unreviewed.
- **Capping final rounds.** Rejected: the late rounds in `hold-blocked-turns` found real correctness bugs, so a cap alone
  would ship them.
- **Fixing caching only.** Rejected: it makes each round cheaper but does not reduce the number of rounds.
- **A stable first user message instead of system text.** Rejected: Claude Code places its cache breakpoint at the end of
  the user message, so a stable first message never hits across conversations.
- **One shared session for the docs pass and the reviewer.** Rejected: the two write different verdict contracts, and
  sharing one agent is what stopped the reviewer conversation on every switch.
- **Asking an LLM to choose the cadence.** Rejected: a small deterministic table covers the rule and stays inspectable
  in config.
- **A hidden checkpoint ref for the last reviewed tree.** Rejected in favor of the `write-tree` id, which uses the same
  snapshot path and feeds `DiffSince` directly.

## Implementation notes

- `SuggestCadence` takes `[]change.Phase`, not the `[]implement.PhaseBrief` the design named; the type never existed.
- Effort, `blocking_after`, and `late_blocking` are saved in `RunSettings`, not only read from config, so a resume keeps
  the rules the run started with. `blocking_after` is a pointer so an explicit zero survives.
- The final-worker suggestion needed fields the design did not name: `FinalLineup` gained `WorkerSource` and
  `WorkerReason`.
- `roleAdapter.Resumes` adopts a saved token when this process has no token but a live agent holds one, matching
  `keep`. A different live token or a missing agent still reports no resume.
- A custom `implement.prompts.final_reviewer` is now turn text only; the review standards always come from the embedded
  system template, so the override can no longer drop them.
- `defer_limit = 0` means no cap. Unrated phases stay at `change`, so a project with no phase ratings is not pushed into
  phase reviews.
- The late-round test counts the visible review round as `GateState.Round + 1`, because `Round` counts fix rounds and
  resets on resume.
- A run-wide reviewer edit moves the suggested final worker with the first phase reviewer; a phase edit does not cancel
  it. A person who edits the final worker back to the suggested role keeps the `suggested` source.
- Limits a maintainer will hit: `status` and the feed show the saved cadence source and never recompute it after a config
  change; `--accept-findings` is a resume choice and is ignored on a new run; `--effort` only reaches Claude; OpenCode and
  Antigravity read the system text in the first prompt, so their first turn is larger; and the `resolveFinalLineup`
  fallback applies the final-worker suggestion only when the run saved a pair rating.

## Follow-ups

- **Pick one final round number.** Use `FinalReviews` or the loop round consistently in prompts, verdict file names, and
  the blocking rule, so a resumed run and its late-blocking threshold cannot disagree.
- **Dedupe follow-ups by location.** Match deferred findings by file and category, or fuzzy text, so a rephrased finding
  does not appear twice in the close-out.
- **Shorten the spent-budget stop reason.** Use the first finding line plus its path, or a count and a pointer to the
  verdict file, so status and the feed keep a one-line reason.
- **Make the final-worker rule one path.** Apply risk `final.worker` overlays on the plain orchestrated lineup path and
  cover the `resolveFinalLineup` suggestion fallback, so the documented precedence holds everywhere.
- **Warn when the suggestion turns the gate off.** On the start screen and in `--print`, flag a cadence plan with no
  `change` phase and no explicit final reviewers or verify turns, since that combination produces no final gate.
- **Extend deep round-1 effort beyond Claude.** Pass a reasoning level to OpenCode and Antigravity where their harness
  exposes one, so the first, deepest review is not Claude-only.
