---
id: adr-human-led-planning
title: Let people write the proposal and the design's key decisions
type: decision
summary: A person writes the proposal and the design's key decisions through a guided terminal flow, consulting a strong model on bounded questions, while agents shift from authors to advisors, critics, and expanders.
area: changes
touched:
    - .agents/skills/gv-close
    - .agents/skills/gv-design
    - .agents/skills/gv-propose
    - ARCHITECTURE.md
    - GLOSSARY.md
    - README.md
    - changes/converge-phase-reviews
    - changes/first-change-tutorial
    - changes/release-cadence
    - changes/trial-mode
    - go.sum
    - internal/change
    - internal/check
    - internal/cli
    - internal/config
    - internal/consult
    - internal/docshape
    - internal/interview
    - internal/templates
    - internal/templates/files
    - internal/templates/files/skills/close
    - internal/templates/files/skills/design
    - internal/templates/files/skills/propose
    - internal/templates/testdata
    - internal/tui
related:
    - agent-access
    - architecture
    - change-files
    - change-lifecycle
    - commands
    - config
    - configuration
    - getting-started
    - git-hooks
    - glossary
    - herdr
    - write-a-proposal
closed: "2026-12-07"
---

# Let people write the proposal and the design's key decisions

## Context

Agents write almost every proposal and design today. A person describes an idea, an agent explores the repo, and the
agent writes the files. That was fine while AI budgets were loose. They are about to get tight, and planning is now the
expensive part of the flow.

From Nov 11 to Dec 7 in this repo, priced at API list rates:

| Where | Cost |
|---|---|
| 93 orchestrated `implement` runs | $93, about $1 a run |
| Claude Code planning sessions alone | about $171 |

The Claude Code figure leaves out planning done in OpenCode and agy, so planning costs at least twice what implementing
does. Inside those planning sessions, the agent spent most of the money reading, not writing:

```mermaid
pie showData
  title Claude Code planning spend, Nov 11 to Dec 7 (USD)
  "Loading context (cache writes)" : 72
  "Re-reading context each turn (cache reads)" : 55
  "Writing (output)" : 44
```

Explore subagents launched from those sessions cost $80, the largest single line. An agent that writes a proposal first
has to rebuild what the person already knows: why the change matters, what's out of scope, and which direction they
want. Then the person reads the draft, corrects it, and the agent re-reads everything to apply the fix.

The flow also asks a lot of a person who wants to write the proposal themselves:

- The template guidance is written for agents: terse HTML comments, "blast radius and automated verification coverage,"
  and a Mermaid Before and After pair.
- The front matter is a block of commented-out keys. `area` must name a declared area, and `complexity` and `risk` use a
  rubric built around agent failure modes.
- The rules that `check` and `accept` enforce live in a skill and a reference doc a person has no reason to read.
- The design has no place for a person's decisions. `gv-design` makes the key choices and the mechanics in one pass, so
  the person can only correct a finished draft.
- A person who wants a strong model's help with exploration or a trade-off today opens a long, open-ended session. That
  session explores, drafts, and redrafts, and it re-reads its whole context on every turn. Nothing scopes the session to
  the question the person actually had.

## Goals and non-goals

**Why now:** AI budgets are being cut, and planning is the largest cost we control. The decisions in a proposal are the
ones AGENTS.md already gives to people ("Humans decide WHAT"), so writing them is not extra work for the person. They
make those decisions anyway; today they explain them to an agent instead of writing them down.

**Goals:**

- **Writing a proposal is easy and fast for a person.** Someone who has never read the docs can go from an idea to a
  proposal `accept` takes in about 15 minutes, in a plain terminal or their editor.
- **Plain questions, not agent rubrics.** Each section asks a question a person can answer from what they know, with a
  short example. Diagrams are optional for people.
- **Pick, don't type YAML.** Area, dependencies, tickets, and the docs a change amends are chosen from lists the binary
  already knows. Ratings are optional in a proposal, because the design rates each phase.
- **Stop and come back.** Answers land in the proposal as they are given. Running the flow again asks only what is still
  empty.
- **A strong model is one question away.** People often want a powerful model to explore the code, lay out options, and
  weigh trade-offs before they choose a direction. That stays easy. The person asks one bounded question at a time, such
  as "where would this hook in?" or "what are the options for X, and what does each cost?" The model starts from what
  the person has already written. It returns findings and options, and the person makes the call and writes it down.
- **Every harness works.** A consult runs in whatever the person uses (Claude Code, OpenCode, agy, or another), on
  whatever model they pick.
- **Agents critique, they don't rewrite.** An agent pass over a person's draft returns a short list of gaps and
  questions, reads only the docs the draft points at, and runs on a cheap model.
- **The design starts from the person's decisions.** The person writes the few choices that matter (the approach, the
  seams, what must not change), and `gv-design` treats them as fixed while it writes the mechanics and the TODO.
- **Planning costs less.** A human-led change costs much less in planning than today's agent-written ones, with no drop
  in review findings or rework rounds in its runs.

**Non-goals:**

- Measuring planning cost across harnesses. That needs its own proposal; this one uses the numbers above as its
  baseline.
- Scaling review rounds or reviewers to change size, the other big lever from the same analysis.
- Removing agent-written proposals. Agents keep the non-interactive path, and a person can still ask an agent to draft.
- Changing `accept`, the status gates, or the TODO grammar.
- A web or herdr-app form. The flow must work in a plain terminal first.

## Decision

A person authors the proposal and the design's key decisions. The binary guides them with questions. Agents move from
author to three narrower jobs:

- **Advisor.** When the person asks, a strong model explores and weighs trade-offs for one question.
- **Critic.** A cheap model reviews the finished draft.
- **Expander.** An agent turns the settled decisions into the design's mechanics and TODO.

The strong model stays in the loop where judgment pays. It stops paying to rebuild the person's intent and to write
prose the person then rewrites.

### Before

```mermaid
flowchart LR
  P[person] -->|describes an idea| A1[agent explores repo]
  A1 -->|writes| PR[proposal.md]
  P -->|corrects draft| PR
  PR -->|accept| A2[agent explores repo again]
  A2 -->|makes key choices and writes mechanics| DS[design.md]
  P -->|corrects draft| DS
```

### After

```mermaid
flowchart LR
  P[person] -->|answers guided questions| PR[proposal.md]
  P -.->|"one bounded question + draft so far"| ADV["consult (new): strong model, any harness"]
  ADV -.->|options, trade-offs, findings| NOTES["consult notes (new)"]
  NOTES -.->|person decides| P
  PR -.->|optional| CR["agent critique (new): gaps as questions, cheap model"]
  CR -.->|questions| P
  PR -->|accept| KD["key decisions in design.md (new): written by the person"]
  KD -->|fixed input| A2[agent expands mechanics and TODO]
  A2 -->|reads only named docs and paths| DS[design.md]
```

Six parts make this work:

1. **A guided `propose`.** In a terminal, `propose` asks a few plain questions in order: what's wrong today, why now,
   what done looks like, what's out of scope, and which direction and why not the obvious alternative. It writes each
   answer into its section as it goes. Lists such as area and amended docs are picked, not typed. Any question can be
   skipped or marked "consult", and a flag skips the questions for agents and scripts.
2. **A template a person can read.** The sections keep their names, so `check`, `accept`, and the ADR work as before.
   The guidance under each heading turns into the same plain question and a one-line example. Someone who opens the file
   in an editor gets the same experience as the guided flow.
3. **Consult.** Code builds the brief. The binary assembles one: the person's question, the answers they have written so
   far, and the docs, ADRs, and code areas the change touches. Any harness can take the brief, whether the person pastes
   it into a session or the binary launches one. The brief asks the model to explore and to come back with options,
   trade-offs, and evidence. It must not write the proposal or design. Findings land as notes beside the change. The
   person reads them, chooses, and writes the decision in their own words, and the alternatives they turned down are
   already written for the ADR. One question per fresh session keeps each consult's context small. The person picks the
   model and the effort level.
4. **A critique mode for `gv-propose`.** Given a person's draft, the skill reports missing non-goals, vague success
   criteria, and conflicts with ADRs it is pointed to. It asks questions and does not rewrite. On request, it adds the
   diagrams, which is cheap once the prose exists.
5. **A key decisions section in the design.** `design` scaffolds it first and asks for it the same way `propose` asks
   its questions, with the same consult option for design trade-offs. `gv-design` reads it as settled and spends its
   effort on file-level mechanics and phases.
6. **Docs that describe the new split.** The architecture invariant, the glossary's Planner, and the README flow say a
   person or an agent writes the prose, with the person writing the decisions.

**Why this over the alternatives:**

- *Cheaper planning models alone* cut the price per token but not the exploration. The agent still rebuilds the person's
  intent from the repo, and a weaker model gives worse advice on exactly the trade-offs a person wants help with.
- *Keeping today's open-ended sessions with a strong model* keeps the best advice but also the cost: one long session
  that explores, drafts, and redrafts re-reads its whole context on every turn.
- *A person writing free-form notes for an agent to convert* keeps both the read cost and the write cost, and the
  person's reasoning still reaches the file second-hand.
- *A person writing the whole design* spends their time on file paths and task lists, work agents do well and cheaply
  once the decisions are fixed.
- *A web or herdr-app form* is friendlier in some ways, but it breaks the plain-terminal rule and can come later on top
  of the same questions.

**Ratings:** `complexity` is medium because the change spans the propose and design commands, the template, two skills,
and `check`'s view of a section, and it needs a resumable ask-and-write flow, but it touches no concurrency or git
state. `risk` is medium because a mistake reaches only newly scaffolded files and agents keep their existing path, but
the interactive prompts and the skills' new behavior are only partly covered by automated tests.

**Amended docs:** `architecture` and `glossary` change because the invariant "agents write prose" and the Planner
definition ("the agent that writes a proposal or design") become false. `readme` changes because its flow diagram and
Propose section show an agent drafting the proposal.

## Overview

A person now writes the proposal and the design's Key decisions at the terminal. `propose` and `design` ask plain
questions, save each answer into the file before the next question shows, and resume at whatever is still open;
`--no-prompt` keeps the old path for agents and scripts. `consult` builds a stable-first brief for one bounded question,
runs it in any harness, and stores the answer under the change's `consults/` folder. A git-status guard warns when the
session edits anything else.

```mermaid
flowchart LR
  subgraph Before
    bp[person] -->|describes an idea| ba[agent explores and writes]
    ba --> bpr[(proposal.md)]
    bp -->|corrects the draft| bpr
    bpr -->|accept| bd[agent explores again, chooses, writes]
    bd --> bds[(design.md)]
  end
  subgraph After
    ap[person] -->|"answers five plain questions"| ag["propose guided form"]
    ag -->|"interview.Fill, one answer at a time"| apr[(proposal.md)]
    ap -.->|"--no-prompt"| agt["agent drafts proposal as before"]
    agt --> apr
    ag -.->|"ctrl+o on one question"| ac["consult: brief + one harness session"]
    ac --> an[("consults/NN-topic.md")]
    an -.->|"person decides and writes"| ap
    ac -.-> agd["git-status guard: warns on stray edits"]
    apr -->|accept| ad["design guided form"]
    ad -->|"Approach, Touches, Done when"| ak[Key decisions]
    ak --> ads[(design.md)]
    ads -->|settled input| aa["gv-design: mechanics and TODO"]
    aa --> ads
    apr -.->|"--critique"| ac
  end
  classDef new stroke-width:3px
  class ag,ac,an,agd,ad,ak new
```

## Consequences

- **Easier:** A person can write a proposal without opening an agent session, and finish it in several short sittings.
  Answers are on disk as they are given, and a rerun asks only what is open.
- **Easier:** A strong model is one question away. The brief carries only the question, the draft, and the docs the
  change names, so each session starts small, works in any harness, and costs less than one long session that re-reads
  its context every turn.
- **Easier:** The ADR gets its alternatives from the notes. The options and trade-offs the person turned down are
  already written, and `gv-close` distills them.
- **Easier:** The design starts from settled decisions. `gv-design` treats Key decisions as fixed input and limits
  exploration to the docs and paths they name.
- **Easier:** The scaffold and the form share one question table, so a person who opens the file in an editor sees the
  same plain questions as the guided flow.
- **Harder:** Key decisions is a required design section, so every design in any repo fails `check` until it holds
  prose. This repo backfilled five active designs; other repos get one missing-section finding per open design.
- **Harder:** The guided flow runs only when both stdin and stdout are terminals. A misdetected terminal blocks on
  input, and agents and scripts must pass `--no-prompt`.
- **Harder:** Consult sessions run with edit permission so they can write their notes, and the guard warns without
  blocking or reverting an edit. A person has to read the warning and the diff.
- **Harder:** The form has no back step. Changing a saved answer means editing the file, because a rerun skips answered
  questions.
- **Revisit:** Whether the guard should block or revert a stray edit, and whether a failed consult should return to the
  open question instead of ending the flow.
- **Revisit:** Whether the guided proposal should offer the tickets picker. It was left out because the task named only
  area, amends, and depends-on.

## Alternatives considered

- **Keeping the template-and-skill flow.** Rejected: a person would still write inside an agent session, the agent would
  still rebuild their intent, and control would not return cleanly to the terminal.
- **Cheaper planning models alone.** Rejected: it cuts the price per token but not the exploration, and a weaker model
  gives the worst advice on exactly the trade-offs a person wants help with.
- **Long open-ended sessions with a strong model.** Rejected: it keeps the best advice but also the cost, since one
  session that explores, drafts, and redrafts re-reads its whole context on every turn.
- **A person writing free-form notes for an agent to convert.** Rejected: it keeps both the read and write costs, and
  the person's reasoning still reaches the file second-hand.
- **A person writing the whole design.** Rejected: it spends the person's time on file paths and task lists, work agents
  do well once the decisions are fixed.
- **A web or herdr-app form.** Rejected: it breaks the plain-terminal rule. It can be built later on the same questions.
- **Questions in a config file.** Rejected: that adds a schema and a doc to keep in step for copy that rarely changes.
  Lens guidance already covers repo-specific questions.
- **A read-only consult that prints its answer for the binary to capture.** Rejected: hosted and interactive sessions
  give the binary no reliable way to capture the answer. A notes file works in every harness and in `--print` mode.
- **Making Key decisions optional.** Rejected: an optional section gets skipped, and the design would keep making the
  person's choices. A required section with an agent fallback keeps both paths working.

## Implementation notes

- **The terminal did not need suspending.** The design expected the CLI to restore the terminal around a consult. Each
  question is a fresh Bubble Tea program, so exiting it restores the terminal; the consult starts cleanly and the form
  reopens as another program.
- **Model-level tests hid a form that never closed.** `Update` set the result but returned no `tea.Quit`, and the text
  area was copied before it was focused, so typed answers never landed. Both showed up only when the form ran through a
  real `tea.Program`. That program test now guards the path.
- **The guard's first version watched only new files.** It could not see an advisor edit a `proposal.md` that was
  already dirty, which is the normal case while planning. It now hashes already-dirty files and takes allowed paths, so
  a critique's diagram edit does not warn.
- **A picker cannot consult.** A picker has no prose and its cursor is not a confirmed answer, so `ctrl+o` is not
  offered there. A consult launched from a picker reopens it with the notes path but saves no draft.
- **Key decisions labels are a convention, not a rule.** Any prose in the section counts as an answer, labeled or not.
  The form writes `Approach`, `Touches`, and `Done when`, but `check` accepts a section a person wrote in their own
  shape.
- **Skill paths are prose.** Nothing beyond template lint and guide rendering asserts which of `gv-propose`'s three
  paths an agent takes; a wrong choice shows up in the next planning session.
- **The 15-minute check was not made.** No one recorded a real proposal written end to end with a consult and a
  critique, or its harness cost against the proposal's baseline. Unit and CLI tests cover the parts; the end-to-end
  claim rests on the next real use.

## Follow-ups

- Run the manual check the design asked for: one real proposal in a plain terminal with one consult and one critique,
  timed against the 15-minute goal, with the harness cost recorded against the proposal's baseline.
- List `changes/<slug>/consults/` in `docs/reference/change-files.md` beside `handoffs/` and `summary.md`; the reference
  still names only those two.
- Decide whether the stray-edit guard should block, revert, or print the offending diff. Today it warns, and a person
  has to notice.
- Return to the open question after a consult failure instead of ending the guided flow. A missing harness or an empty
  `plan.advisor` currently aborts it.
- Offer the tickets picker in the guided proposal, or state in the guide why tickets stay a flag and a hand edit.
- Give the form a way to revisit an answered question, or document that changing an answer means editing the file.
- Measure planning cost per harness against the old flow. The proposal made that a non-goal here, so it needs its own
  proposal.

## Docs checked

- docs/concepts/configuration.md — still true: it describes config layers, env mapping, and profiles. The new `[plan]`
  table is an ordinary key in the same layers, and the key table lives in `reference/config.md`, which the diff updated.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it covers the `Next:` hint after `propose`/`design`, which agents see
  unchanged under `--no-prompt` or off a terminal (the new guided `Next:` lines print only on a terminal). The skill
  stubs and `guide` output work as described, and the doc names no skill text that changed.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: the diff touches `check_test.go` only, to fit the new `## Key decisions` design
  section. The doc describes `check` generically (proposals, designs, TODO grammar) and holds either way.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the fix only makes the plain-terminal question form return `tea.Quit` and reorders
  a focus call in `internal/tui/question.go`. The Herdr panel, run card, and run wall behavior in the guide is
  untouched. (docs:claude@claude-sonnet-5-5)
