---
slug: handoff-artifact-names
status: implementing
created: "2026-11-10"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-10T21:28:46Z"
effort: easy
---

# Make handoff transcripts unmistakable

## Context

A phase handoff is a short Markdown note in the change folder. The worker turn that writes it also leaves a full
transcript in the run folder for debugging. Those are different artifacts with different readers, but the transcript is
named `handoff-p4.log`. Its name makes it look like the handoff itself.

This caused a real context leak in the November 9 `focus-gate` run. An agent looking for the phase 4 handoff printed the
first part of one worker log and then read all of `handoff-p4.log`. That one transcript was 521 lines and 27,650 bytes
of terminal output, including status lines, formatting, and thinking. The agent wanted the handoff note, not the process
that produced it.

The implement and close instructions already point to the right Markdown folder. The missing piece is not another longer
instruction. The artifact name still invites exactly the mistake the instruction is meant to prevent, especially when an
agent searches or globs for files containing "handoff".

## Goals and non-goals

### Goals

- Make a handoff note and the worker transcript that wrote it self-identifying by name and in the docs.
- A future agent investigating the same run can find and read the phase handoff without ingesting a raw turn transcript.
- An agent that does need debugging output can still find the complete handoff-worker transcript.
- Preserve the existing canonical handoff location, run history, debugging output, and log-based observability.
- Make the reading guidance explicit: handoff readers use the change's Markdown notes; run logs are for diagnosing
  turns.

### Non-goals

- Truncating, summarizing, or deleting raw transcripts.
- Moving every run artifact into a new directory hierarchy or changing the run state format.
- Changing handoff contents, handoff reviews, or how prompts include handoffs.
- Building a new artifact-discovery command; the existing status output already identifies the latest handoff.
- Renaming historical run artifacts.

## Decision

```mermaid
flowchart LR
  subgraph Before
    agent1[Agent needs a handoff] --> search1[Search run artifacts]
    search1 --> note1[Small handoff note]
    search1 --> transcript1["handoff-p4.log"]
    transcript1 --> waste1[Raw terminal output fills context]
  end
```

```mermaid
flowchart LR
  subgraph After
    agent2[Agent needs a handoff] --> guidance2[Read the change's handoff note]
    agent3[Agent debugs a worker turn] --> transcript2["worker-handoff-p4.log (renamed)"]
    guidance2 --> note2[Small handoff note]
    transcript2 --> debug2[Complete debugging transcript]
  end
```

Rename the handoff-worker's transcript so it starts with the worker role, like task-worker transcripts already do. Keep
it in the run folder and keep its full contents. Clarify the artifact vocabulary and the implement and close guidance so
"handoff" means the Markdown note and "transcript" means debugging output.

This beats a guideline-only fix because the existing guidelines were already correct and the misleading name still won.
It beats moving all logs into a separate tree because that would disturb run readers and external tooling without making
this artifact's role any clearer. It beats replacing the transcript with a summary because raw output is valuable when a
turn fails.

The effort is easy: the change applies one naming rule through an existing logging seam and nearby guidance, with no new
state, concurrency, or cross-package behavior to reason through.
