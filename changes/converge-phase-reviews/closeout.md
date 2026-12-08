# Close-out

## Overview

Task and phase reviews now follow the same review shape the final gate already used: a saved per-scope history, follow-up rounds built from the last judged tree, and late-round narrowing. The change that shipped:

```mermaid
flowchart LR
  subgraph Before
    B1["Round 1: fresh reviewer<br/>over the whole diff"] --> B2["Later round: whole diff again,<br/>every category blocks"]
    B2 -->|max rounds| B3["Stop and resume: round resets,<br/>reviewer session dropped, findings lost"]
    B3 --> B1
  end
  subgraph After
    A1["Round 1: whole diff,<br/>save reviewed tree + findings"] --> A2["Later round or post-resume:<br/>prior findings + fix-only diff"]
    A2 --> A3{"Cumulative rounds<br/>past blocking_after?"}
    A3 -->|no| A2
    A3 -->|"yes: non-blocking finding"| A4["Approve; finding becomes a follow-up<br/>in summary and close-out"]
    A3 -->|"yes: correctness or uncategorized"| A2
    A5["Integration review:<br/>always fresh, keeps no history"]
  end
```

## Consequences

- Easier: a resumed task or phase review continues from saved findings and a fix-only diff instead of cold-auditing the whole diff, so resume no longer resets convergence.
- Easier: a late style or test nit no longer holds a task or phase open forever. Past `blocking_after`, only correctness and docs block, and the rest land in the close-out and summary.
- Easier: one `splitFindings` rule and one `reviewFollowUp` type serve task, phase, and final reviews, so there is one mental model to change.
- Harder: `Cursor.Review` is lifecycle state that every approval and phase boundary must clear. A missed seam is not cosmetic; it makes the next scope silently run in follow-up mode, which is exactly what happened to integration reviews before the round-2 fix.
- Harder: two more git processes per review read the judged tree, so the git budget moved from 66 to 70.
- Harder: a project that overrides `implement.prompts.reviewer` keeps late-round narrowing but loses the follow-up block until its template renders `.FollowUp`.
- Revisit: `AllFollowUps` ignores unlanded group lanes, so a run that stops before landing keeps those findings only in lane state.
- Revisit: the summary still heads its follow-up list under `## Final gate`, even when the gate never ran.
- Revisit: a review round that produces no verdicts still approves, so a no-diff or all-reviewers-blocked round skips narrowing rather than staying open.

## Alternatives considered

- **Raise `max_rounds` globally.** Rejected. It burns more tokens without fixing the cold-audit loop on a resume, and still lets style or test nits block a phase indefinitely.
- **Keep Herdr conversations alive across a stopped run.** Rejected. Herdr tokens live in the old process, so this would couple review convergence to one runner. Saved review state in `state.json` works the same for Herdr and headless runs.
- **Reuse `implement.final.blocking_after` and `implement.final.late_blocking`.** Rejected. Shared keys would tie the task/phase budget to the final gate's, so a project could not tighten one without the other. Parallel `implement.*` keys keep the same defaults without surprising existing final-gate configs.
- **Build a phase-only follow-up path.** Rejected in favor of reusing the final gate's follow-up struct, verdict parser, and splitting rule, which avoids the two implementations drifting.
- **Require a commit for the reviewed point.** Rejected. Task reviews run before approval commits the checkpoint; `worktree.Tree()` already powers the final gate and works on an uncommitted tree.
- **Bring integration reviews fully into the follow-up lifecycle** (clear the saved review and apply the split). Rejected in round 2 as the larger change. Keeping integration outside the mechanism, via an explicit `reviewHistory` value, is smaller and leaves its approve callback unchanged.

## Implementation notes

- Review state is recorded on the cursor, but the round loop does the save. Saving inside the recorder emitted an extra `state` event and broke the round-trace goldens; the existing save after a rejection or approval persists the same state.
- The verdict split lives in one policy pass rather than filtering verdicts afterward. That keeps saved findings, the approval decision, and `feedback.md` from ever disagreeing about a category.
- The saved `late_blocking` list omits no field, unlike the design's tag, so an empty saved list survives a save instead of falling back to config on resume.
- The new config checks moved into an existing review validation function because inline checks pushed `Config.Validate` over the cyclomatic-complexity limit.
- Integration reviews were the seam the plan missed: `lane.review` is shared by task, phase, and integration reviews, so the first cut saved integration history on the run cursor, and later integration rounds followed up their own findings. The fix makes the history an explicit argument at each call site; integration still shares one verdict path across rounds, a pre-existing quirk that the follow-up decision does not depend on.
- A documented invariant now carries weight: every approval clears the saved review. Saves at phase boundaries rely on the existing step save rather than an extra one, so a future change that removes that save would also drop review state.

## Follow-ups

- Split the run summary's follow-up list into its own section, so a run with no final gate does not head the list under `## Final gate`.
- Make `AllFollowUps` read unlanded group lanes, or state why a stopped-before-landing run drops those findings from the summary and close-out.
- Decide whether a review round with no verdicts should stay open, instead of approving the way an empty verdict list always has.
- Give integration reviews their own verdict path per group attempt instead of the run cursor's attempt, so separate rounds do not overwrite each other's files.
- Consider profile mirroring for `implement.blocking_after` and `implement.late_blocking` if per-profile narrowing is wanted; they are top-level settings today.
