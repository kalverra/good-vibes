---
id: write-a-proposal
title: Write a proposal
type: guide
summary: Answer the proposal's questions in a plain terminal, and know when to step away and ask for help.
tags: [flow, propose]
related: [getting-started, change-lifecycle, change-files]
covers:
  - internal/interview
  - internal/consult
---

# Write a proposal

A proposal says why a change is worth making. You answer five questions: what hurts today, why now, what done looks
like, what is out of scope, and which way you will go. A lens adds its own question.

`good-vibes propose <slug>` scaffolds `changes/<slug>/proposal.md` and, on a terminal, asks those questions one at a
time. Each answer lands in the file before the next question shows, so a crash or a quit loses at most the answer you
were typing.

## Answer the questions

Run the command and type into the box:

```sh
good-vibes propose rate-limit-api
```

| Key | What it does |
|---|---|
| `ctrl+s` | Saves the answer and moves to the next question |
| `ctrl+e` | Opens `$VISUAL` or `$EDITOR` on the answer |
| `esc` | Skips the question and keeps it open for next time |
| `ctrl+o` | Asks for a consult on this question before you answer |
| `ctrl+c` | Quits the questions; saved answers stay saved |

The last questions pick front matter from a list. When the repo declares [ADR areas](../reference/config.md#adr-areas),
area offers each name with its summary. Amends offers the configured high-level docs, and depends-on offers the active
changes. Space toggles a multi-select choice, and enter confirms. A repo with no choices simply skips that picker.

Write a sentence or two per answer. The question text above the box is the only guidance the file needs; the scaffold's
HTML comments never count as prose and disappear when `done` writes the ADR.

## Resume and skip

Rerun `good-vibes propose <slug>` on a change that is still `proposed`. It asks only the questions that are open, so you
can stop after two answers and finish later. A question you skip stays open. Writing a section by hand also counts as an
answer, so an agent or an editor can fill part of the proposal and the questions skip what is already there.

The command refuses to reopen a change once it is `accepted` or further along.

## Let an agent write it

Agents and scripts pass `--no-prompt`:

```sh
good-vibes propose rate-limit-api --no-prompt
```

That scaffolds the file and prints the next step, exactly as earlier versions did. The `gv-propose` skill uses this
path. Ask the agent to fill the proposal when you would rather not answer the questions yourself; the file is the same
either way.

## Ask for a consult

When one decision still feels open, ask a strong model a single question:

```sh
good-vibes consult rate-limit-api "Should limits be per client or per key?"
```

The command opens an interactive session with the role in `plan.advisor`. Its brief holds the role rules, the high-level
docs, the ADRs in the change's area, the docs for each `--path`, your proposal, the design's Key decisions, the
question, and the notes path. The session writes its answer to `changes/<slug>/consults/NN-<topic>.md`, numbered in
order. Add `--path internal/api` when the answer depends on a part of the code; the brief includes that part's docs and
ADRs. `--role` and `--effort` override `plan.advisor` and `plan.advisor_effort` for one session.

The session runs with edit permission because a read-only one cannot write the notes file. After it ends, the command
compares `git status` and warns about any file other than the notes that changed. The warning never reverts anything, so
read the diff if it appears.

Use `--print` to see the brief without starting a session. It changes nothing, and you can paste the text into any
harness yourself.

## After the questions

Run `good-vibes check <slug>` to see the findings. Then ask for a critique before acceptance:

```sh
good-vibes consult rate-limit-api "What is missing or weakly argued?" --critique
```

A critique lists the gaps as questions and does not rewrite the proposal unless you ask for diagrams. It writes its
notes under `consults/` like any consult. Fix what matters, then record who agreed:

```sh
good-vibes accept rate-limit-api --by adam,sam
```

Acceptance is a person's decision. The binary never records it on its own. See the
[change lifecycle](../concepts/change-lifecycle.md) for what each status means.
