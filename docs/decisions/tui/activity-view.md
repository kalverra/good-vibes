---
id: adr-activity-view
title: Show what agents are doing, and let a person step in
type: decision
summary: Add a small narration seam in the harness layer.
area: tui
closed: "2026-11-03"
---

# Show what agents are doing, and let a person step in

## Context

The live dashboard's activity section copies each harness's batch stream verbatim. OpenCode writes one long JSON object
per line, so the screen fills with lines that start the same way: `{"type":"step_start"...}`, `{"type":"tool_use"...}`.
The useful part — which file was read or which command ran — sits past the 300-character cut. Claude Code and
Antigravity print a single JSON result object at the end of a turn, so the section stays empty while they work and then
shows one unreadable blob.

The agent cards say who is working and for how long, but not what they are doing. A person who wants the real
conversation has to find the session id in the run state or transcript and start the harness themselves. The screen
gives them no way to look closer.

## Goals and non-goals

Make the activity feed a short, scannable timeline: what each agent read, changed, searched, or ran, plus a brief line
of what it said. Show the current action on the agent card too. Let a person open the harness's own UI on an agent's
conversation from the dashboard and come back to the frame when they leave. Keep the full transcript on disk, unchanged,
for debugging and review after the run.

Non-goals:

- Rebuilding a chat or transcript viewer inside the dashboard. The harness already has the good one.
- Changing the run loop, permissions, verification, or how sessions are resumed.
- Letting the dashboard send prompts or otherwise drive a session.
- Teaching the display every event a harness can emit. Unknown events collapse to a quiet, short line.
- Making `--ui plain` output prettier. Raw streams remain the escape hatch for scripts and external log tools.
- Attaching through the `generic` harness, which has no session contract.

## Decision

Add a small narration seam in the harness layer. Each built-in adapter knows how to turn its own batch stream into
compact notes — a tool call becomes `read internal/tui/dashboard.go`, `$ go test ./...`, or `edit …`, and assistant text
becomes a one-line excerpt. The runner forwards those notes through run events, and the dashboard renders them. Harness
format knowledge stays with the adapter; the display gets one small vocabulary.

Switch Claude Code and Antigravity batch turns to their streaming JSON formats, which expose the session id and tool
activity as the turn runs. OpenCode already streams JSON. A harness with no structured contract still works: its output
falls back to trimmed text instead of JSON.

Each adapter also names the command that opens its own UI on a session. Pressing the attach key in the dashboard hands
the terminal to the harness, then restores the dashboard when that process exits. An agent whose session id is not known
yet says so instead of failing. The full stream still goes to the transcript file, so nothing is lost.

The alternatives are weaker. A built-in transcript viewer would duplicate three harness UIs and need a renderer per
format. Pretty-printing the raw JSON still shows every step and tool result, so the feed stays noisy. Showing only one
"now" line per agent loses the thread of what led there. Sending raw events to `watch` is a separate, read-only problem
that can reuse the same notes later.

## Consequences

The live dashboard now shows what each agent is doing instead of the harness's raw batch stream. Tool calls, assistant
text, errors, and plain output have distinct styles, and the newest line becomes the agent card's current action. A
person can press `a` or `1`-`9` to open the harness's own UI on that conversation and come back to the frame when it
exits.

Harness format knowledge stays inside each adapter. A line that a narrator cannot decode falls back to plain text, so a
harness change makes the feed quieter rather than broken, and the transcript still holds the full stream. That safety
has a cost: Claude and Antigravity batch turns now use streaming JSON, so their transcripts are larger.

Agent cards also show running token, cost, and output-speed totals. The numbers are live-only; a resumed run starts them
at zero. A phase boundary keeps totals when a role's lineup stays the same and starts fresh when it changes.

Attach depends on a session id, which is only known after the turn's first stream line. Attaching while Claude or
Antigravity is still working in that conversation may be refused or may copy the conversation; the error lands in the
feed and the run continues. OpenCode handles concurrent clients best.

## Alternatives considered

- **Build a transcript viewer into the dashboard.** Rejected: it would duplicate three harness UIs and need a renderer
  for every stream format. The harness already has the better view.
- **Pretty-print the raw JSON.** Rejected: it still shows every step and tool result, so the feed stays noisy.
- **Show only a single "now" line per agent.** Rejected: it loses the thread of what led to the current action.
- **Send raw events to `watch` and improve that display first.** Deferred: `watch` is a separate, read-only problem and
  can reuse the same notes later.
- **Give `orchestrate` its own note-kind enum.** Rejected: the display would translate between two vocabularies that
  mean the same thing.
- **Report absolute usage totals from narrators.** Rejected: OpenCode reports per-step values and Claude reports
  per-message tokens, so additive deltas fit both without a second running-total protocol.
- **Pass positional display arguments to `callHarness`.** Rejected: the new session, note, and usage fields would make
  the parameter list unreadable, so the turn is one struct.

## Implementation notes

- The narrator receives the turn directory so absolute paths in Claude and Antigravity tool input can render as
  project-relative paths.
- Switching Antigravity to `--output-format stream-json -p=<prompt>` fixed an existing failure: the old
  `agy -p --output-format json` made `-p` consume `--output-format` as its prompt.
- Claude's turn cost is the only total-shaped value. Its narrator remembers the last reported total and emits only the
  difference; the final usage block is ignored because the assistant messages already carried those tokens.
- `OpenSession` is a callback on `DashboardOptions`, not a method on the run observer, because the dashboard is built
  before `orchestrate.Start` and cannot see the runner. The CLI keeps config and adapter lookup.
- A failed turn reads the transcript and adds its last lines and path to the stop reason. That helps the person see why
  a reviewer exited non-zero, but the whole file is read; a capped tail read is a later tidy.
- A live session id is not written to the run record until the turn ends. A crash during a turn loses it, which the
  existing resume flow already expects.
- `--ui plain` prints the full stream. For Claude and Antigravity that is now stream-json, which is more verbose for
  scripts but keeps the raw data.

## Follow-ups

- Teach `good-vibes watch` to use the adapter narrators instead of showing the raw transcript tail.
- Add a detail view that splits fresh and cached prompt tokens; the card shows only their sum.
- Decide whether Antigravity spend should be estimated from `models.dev`. Mixing reported and guessed numbers on one
  card was rejected for now.
- Run the manual smoke test with all three harnesses: watch the feed, press `a`, quit the harness, and confirm the
  dashboard returns with the run still live.
