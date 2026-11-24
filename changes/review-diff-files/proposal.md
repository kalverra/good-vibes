---
slug: review-diff-files
status: implementing
created: "2026-11-24"
accepted_by:
    - adam
accepted_at: "2026-11-24T19:30:14Z"
complexity: medium
risk: medium
---

# Hand reviewers the diff as files, not prompt text

## Context

Reviewers get the diff pasted into their prompt. Final reviewers get it inline up to 200 KB, and above that they get a
diff stat and the path to one big `final.diff`. Task and phase reviewers get it inline with no limit at all. The rules
for the verdict (where to write it, what format) come after the diff, at the end of the prompt.

A large prompt is fragile on every path it takes. The binary passes it as one argv string (`hc send`, `agy -p=`,
`claude`, `opencode`), and Linux rejects any single argv string over 128 KiB. Herdr pastes it into the agent's terminal
UI, and that UI can cut it. When it gets cut, the part lost is often the part that matters most: the instructions at the
end.

That is what happened in parlay-club run `20261124-175506-dynamic-nfl-schedule-slips`. Its `final.diff` was 201,276
bytes, 3.5 KB under the inline limit, so it went in the prompt. Antigravity's UI dropped 12,365 bytes from the middle of
the paste. The reviewer decided the verdict path and format were gone, refused to write a verdict, and every resume
re-sent the same prompt and hit the same cut. The run stalled.

```mermaid
flowchart LR
  DIFF[git diff since base] -->|up to 200 KB, or no cap for task and phase| PROMPT[one prompt: rules, diff, verdict contract last]
  PROMPT -->|one argv string| SEND[hc send or harness CLI]
  SEND -->|paste into TUI| AGENT[reviewer]
  SEND -. Linux: over 128 KiB fails .-> X1[E2BIG]
  AGENT -. TUI truncates the middle .-> X2[verdict contract seems lost, run stalls]
```

The best review tools avoid this. Codex `/review`, Claude Code `/code-review`, and `claude-code-action` keep the diff
out of the prompt. The prompt holds the target, the rubric, and the output contract, and the agent reads the diff with
its own tools. Qodo PR-Agent, which makes one-shot API calls, does inline, but it adds whole files largest first, never
cuts a file in half, and lists by name every file it left out, so the model knows what it did not see. Cursor Bugbot,
CodeRabbit, and Greptile split large reviews by file. Anthropic's long-context guidance puts documents first and the
question last; OpenAI's puts instructions at both ends.

The `change-review-cadence` ADR already lists the open question: how to review a whole-change diff above the inline
limit without the review going shallow.

## Goals and non-goals

Every run where review is the main gate now hangs on prompt size. A larger change is exactly the one that most needs a
good review, and today it is the one most likely to stall or get a shallow read.

Goals:

- A reviewer prompt stays small whatever the diff size, so no harness, terminal, or OS limit can cut it.
- The verdict contract always reaches the reviewer, no matter what else in the prompt gets cut.
- A reviewer can see the whole change at a glance and read any file's patch on its own, without paging through one huge
  file.
- Task, phase, and final reviewers all get the diff the same way, whatever its size. There is no size cutoff to guess.
- Generated files do not crowd out source. A lockfile, vendored package, or file marked generated in git attributes sits
  apart from the patches the reviewer reads. The reviewer still sees that it changed and can open its diff when it
  matters.

Non-goals:

- Splitting one review across several reviewer agents by file group. Per-file patches make that possible later; this
  change does not do it.
- Changing how the worker's prompts carry the proposal, design, and handoffs. They can also grow, but that is a separate
  problem.
- Passing prompts by file or stdin instead of argv. Small prompts make it less urgent; it can follow if a harness still
  needs it.
- Smarter diff content beyond the generated split, such as dropping delete-only hunks or adding line numbers to hunks.
- Changing the rule that skips review for a diff of only tests and docs. Generated files do not join that rule.

## Decision

Write every reviewed diff into the run folder as a **diff packet**: one patch file per changed source file, a diff of
the source files, a separate diff of the generated files, and an index that lists every file with its status and line
counts. The prompt always carries the index and the packet's path, never patch text, whatever the diff size. The
reviewer reads the patches. A tiny diff costs one extra read, and in return every reviewer works the same way and no
cutoff has to be guessed.

A file counts as generated when git attributes say so (`linguist-generated`, `linguist-vendored`, `gitlab-generated`,
from `.gitattributes`, `.git/info/attributes`, or `core.attributesFile`), when it matches a short built-in list of
common lockfiles, vendored folders, and generated extensions, when it matches a project's own list, or when its header
says so (Go's `Code generated … DO NOT EDIT.`, `@generated`). An attribute set to false wins over the built-in list, so
a project can always pull a file back into review. Generated files appear in the index, marked with the reason, and
their diff sits in its own file the reviewer opens when a source change should have regenerated them.

The verdict path and format move up, near the top of the prompt, and are repeated briefly at the end. If anything in the
middle is lost, the reviewer still knows where to write and in what shape.

```mermaid
flowchart LR
  subgraph Before
    D1[git diff] -->|inline, maybe 200 KB+| P1[prompt: rules, diff, verdict contract last]
    P1 --> A1[reviewer]
  end
```

```mermaid
flowchart LR
  subgraph After
    D2[git diff] --> CL{generated?}:::new
    GA[git attributes, built-in and project lists, headers]:::new --> CL
    CL -->|no| SRC[source patches + source diff]:::new
    CL -->|yes| GEN[generated diff]:::new
    SRC & GEN --> IDX[index: every file, generated ones marked]:::new
    IDX -->|index and packet path, always| P2[small prompt: verdict contract first and last]:::new
    P2 --> A2[reviewer]
    A2 -->|reads source patches| SRC
    A2 -.->|opens when it matters| GEN
  end
  classDef new fill:#d4f7d4,stroke:#2a2
```

This beats the alternatives:

- **Raise or lower the inline limit.** Any fixed cap is a guess about every harness's paste and argv limits. This run
  failed 3.5 KB under one.
- **Let the reviewer run `git diff` itself.** That is what Codex and Claude Code do, but it hands the base commit to the
  agent and lets it diff against the wrong thing. The binary already owns the base, so it should hand over the exact
  diff it means.
- **Keep one big diff file and point at it.** That is today's large-diff fallback. A reviewer has to page through a 200
  KB file to find one patch, and the stat alone does not say where to look.
- **Inline small diffs.** It saves one read on a tiny change, but it means two paths to keep correct and one more cutoff
  to guess. Codex and Claude Code never inline, even for small changes.
- **Drop generated files entirely, or tell the reviewer to run git for them.** Dropping them hides a missed regeneration
  or a surprise dependency bump. Running git hands the base to the agent, as above. A separate file keeps them one read
  away.
- **Fan out one reviewer per file group now.** That changes how verdicts merge and how the gate counts approvals. It is
  a bigger change, and the packet is the step it needs first.

`complexity: medium` because the change spans the three reviewer prompt kinds, their templates, the run folder, and a
generated-file rule with a clear precedence order, and must keep resumed reviewer sessions and the doc re-ask turn
pointing at the right packet. `risk: medium` because a broken prompt does not fail a test. It quietly makes reviews
worse or stalls a run, and the unit and golden tests only check prompt text, not review quality.
