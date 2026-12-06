---
slug: review-doc-suggestions
status: proposed
created: 2026-11-25
area: review
complexity: low
risk: low
depends_on: [default-review-standards, review-and-security-docs]
---

# Suggest REVIEW.md rules from review analysis

## Context

`REVIEW.md` (see `default-review-standards`) gives a repo one place to tell reviewers what to look for. A file like that
only stays useful if someone keeps it short and current. Codex's own advice is to add a few rules, test them, and
"narrow or remove guidance that repeatedly produces noise." Nobody has the time to do that from memory.

`gv-analyze` already holds the evidence. It reads every finished run, groups reviewer findings into clusters, and tells
a person which guard would stop each recurring one. But its ladder of guards has no rung for "tell the reviewers":

1. a linter rule
2. a verify check
3. a test helper
4. a line in `AGENTS.md`
5. a repo lens
6. a reviewer or worker prompt edit

So a theme that reviewers should catch earlier, or should stop reporting, gets one of two wrong answers. It becomes a
lens, which makes `check` fail every later change in its stage until someone fills it in. Or it becomes a prompt edit,
which lives in config, not in a file the repo's people read.

The inventory is also blind to the new files. It lists known guard files (linter configs, hooks) so the agent does not
propose what already exists. `REVIEW.md` and `SECURITY.md` are not on the list, so the agent could draft a rule the repo
already has.

One caveat about this repo. Today's history is thin: 87 findings in 20 clusters across 14 of 81 runs, and none recur at
the default line (three findings in two runs). This feature would produce little here yet. It pays off in a repo with a
longer review history, and the report already says so when the sample is too small.

```mermaid
flowchart LR
  RUNS[finished runs] --> DIGEST[analyze digest: clusters, levers, inventory]
  DIGEST --> SKILL[gv-analyze]
  SKILL -->|linter, check, helper, AGENTS.md line, lens, prompt| PERSON[person]
  REVIEW[REVIEW.md] -.->|unknown to the inventory| SKILL
```

## Goals and non-goals

**Why now:** `REVIEW.md` lands in the first change. Without a feedback loop, it starts as a good draft and rots. Adding
the loop at the same time costs little: one skill, one inventory list, one guide.

**Success looks like:**

- For a recurring cluster, the report can say "add this rule to `REVIEW.md`," with a ready-to-paste rule written the way
  that file wants: short, imperative, and stated as the invariant and the safe path.
- The report tells apart the two jobs a rule can do. It can make reviewers look for something (a theme caught late), or
  make them stop reporting something (a theme that is noise).
- The skill sends a worker-side repeat to the worker (a prompt line or a fixing check), not to `REVIEW.md`. A reviewer
  rule cannot fix a worker that ignores feedback.
- The inventory lists `REVIEW.md` and `SECURITY.md`, so the agent reads what is there and tightens a rule instead of
  adding a second one.
- When an existing `REVIEW.md` rule is vague or overlaps a cluster, the report names it and suggests a sharper form.

**Non-goals:**

- Editing `REVIEW.md`. Like every other suggestion, the skill writes the report and a person applies it.
- Suggesting `SECURITY.md` edits. Its promises are a person's call and are guarded for that reason.
- Deciding whether a finding was valid. The digest counts and groups findings; it does not know which ones a person
  would have dismissed. A "noise" suggestion is a judgment the report labels as one.
- Measuring whether a past rule worked. That needs before-and-after comparison across runs, which the history is too
  thin to support. It can come later.
- Changing how clusters are built or which levers fire.

## Decision

Teach `gv-analyze` that `REVIEW.md` is a guard, and put it on the ladder between the `AGENTS.md` line and a lens.

```mermaid
flowchart LR
  subgraph Before
    BD[digest] --> BS[gv-analyze]
    BS --> BL["ladder: linter, check, helper, AGENTS.md, lens, prompt"]
  end
  subgraph After
    AD[digest + REVIEW.md and SECURITY.md in inventory]:::new --> AS[gv-analyze]
    AS --> AL["ladder: linter, check, helper, AGENTS.md, REVIEW.md rule, lens, prompt"]:::new
    AL --> AR[report: rule to paste, or existing rule to sharpen]:::new
  end
  classDef new stroke-width:3px
```

**Why the rung sits there.** An `AGENTS.md` line tells the worker to avoid a mistake. A `REVIEW.md` rule tells reviewers
to look for it. Both are cheap and neither blocks a later change. A lens is the costliest rung, because it makes `check`
fail every later change in its stage. Most clusters that look like lens candidates are really "reviewers should look for
this," so the cheaper rung should come first. The skill keeps its rule that a lens is for a recurring, cross-change
concern.

**Why not a new command.** The digest already holds everything this needs, and a rule is judgment: pick the cluster,
write the sentence. That is the skill's job. Code adds only the inventory entries so the agent can see what exists.

**Why this way.** Letting the skill propose `REVIEW.md` edits directly would break the rule that analysis writes a
report only. Adding a separate analyze pass for review rules would repeat the digest. Leaving `REVIEW.md` out of the
loop keeps the simpler skill but lets the file rot, which is the failure the first change tries to avoid.

**Why `low` complexity.** It extends one skill, one short list in the inventory, and one guide, all of which follow
existing patterns. No new state, command, or cross-package contract. The one hard part, writing a good rule, is the
agent's judgment.

**Why `low` risk.** Analysis is read-only and writes a report to a gitignored folder. A wrong suggestion costs a person
a minute to reject. The inventory list is a plain data change that existing tests pin. The advice quality has no
automated check, but nothing acts on it without a person.
