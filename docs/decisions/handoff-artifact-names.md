---
id: adr-handoff-artifact-names
title: Make handoff transcripts unmistakable
type: decision
summary: Rename the handoff-worker transcript to worker-handoff-p<n>.log so handoff notes and debugging transcripts have distinct names.
area: runs
closed: "2026-11-10"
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

## Consequences

Handoff content now has an obvious name: the Markdown note in `changes/<slug>/handoffs/phase-<n>.md`. The worker turn
that writes it leaves a complete transcript at `.good-vibes/runs/<id>/worker-handoff-p<n>.log`, so its name says it is a
worker transcript rather than a handoff. An agent that searches for "handoff" finds the note it wants, while a person
debugging a failed handoff still gets the full terminal output and a failure hint that names the new file.

The cost is a one-time transition for anything outside this repository that matched `handoff-p*.log`. Such a script must
accept `worker-handoff-p<n>.log` for new runs and the old name for historical runs. No alias hides that change.

Nothing needs revisiting yet. The flat run folder, the canonical handoff path, and the raw transcript all stay as they
were.

## Alternatives considered

- **Guidance alone.** The implement and close skills already pointed at the change's handoff folder, yet the misleading
  artifact name still won in the November 9 run. A clearer name fixes the trap instead of repeating the instruction.
- **A transcript subdirectory.** `watch`, failure hints, and existing debugging habits use the flat run folder. Moving
  handoff transcripts would add compatibility surface without clarifying their role.
- **A compact replacement log.** The complete raw stream is what makes a failed harness turn diagnosable, so replacing
  it with a summary would remove the artifact's value.
- **Renaming every handoff-related artifact.** Review verdicts are already small Markdown outputs. Widening the rename
  would create churn without addressing the context leak.
- **A legacy symlink or fallback reader.** New runs write only the new name and old runs keep only the name they already
  have. Avoiding mixed copies keeps the change limited to new output.

## Implementation notes

The code change is one call-site rename in `lane.endPhase`. The log name is opaque metadata to the turn pipeline, so
transcript creation, Herdr output, `watch`, and failure hints all follow without a branch or conversion. Historical run
folders are intentionally not rewritten.

The implement and close skills now separate handoff content from debugging transcripts in both their embedded sources
and this repository's installed copies. The installed implement skill had drifted from its template on the orchestrated
command wording; syncing that line kept each pair identical.

The change makes the safe reading choice obvious, but it cannot stop an agent from opening a transcript on purpose. That
remains an investigative choice, not a naming problem.

## Follow-ups

None.
