# Close-out

## Overview

```mermaid
flowchart LR
  subgraph Before
    B1[Run starts] -->|pre-open 2..6 placeholder panes| B2["Static 'slot N' grid<br/>always open"]
    B3[Turn starts] -->|swap agent into slot| B2
    B4[Turn ends] -->|revert to placeholder| B2
  end
  subgraph After
    A1[Run starts] -->|OpenWall: locate run pane only| A2["Run terminal<br/>full tab width"]:::new
    A3[Turn starts] -->|Grid.Show: split RunPane right,<br/>extra agents down, cap 6| A4["Ephemeral agent pane(s)"]:::new
    A5[Turn settles cleanly] -->|Grid.Hide: detach + kill placeholder| A2
    A6[Turn blocks] -->|pane stays open| A4
    A4 -->|Answered settles| A5
    A7[Run finishes cleanly] -->|Grid.Close| A2
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

## Consequences

- Easier: The dashboard keeps the full tab width whenever no agent runs. Verify gates, handoffs, and pauses show no blank panes, and nobody closes panes by hand.
- Easier: Pane code is smaller. The matrix shape, dead-slot repair, and recorded-tab reuse are gone. Concurrent agents just stack down from the last open pane.
- Easier: Agent panes always open in the run's tab, even if the person has switched to another tab. This works because `Show` splits the explicit `RunPane` ID.
- Harder: Pane open and close now happen on every turn, not once per swap. Each one touches the live Herdr window and its focus. A brief focus flicker happens on each open, with best-effort restore.
- Harder: Correctness leans on `terminal.show {pane}` with no terminal detaching the agent, and on killing the placeholder closing the pane without killing the agent. Tests use fakes; the real app is unverified (see Follow-ups).
- Revisit: The 6-agent cap. Agents past it run hidden and get no pane. Nothing tells the person this beyond the guide.
- Revisit: Cleanly finished panes close right away. A person who wants to read a finished reviewer's output must use the run folder transcripts.

## Alternatives considered

- Keep static placeholder slots with quieter text: rejected. Empty panes still take half the tab during verify, handoffs, and single-agent turns.
- Open agents in a separate space: rejected. The person loses the side-by-side view of the dashboard and the active agent.
- `terminal.keep {place: "right"}` and `terminal.park`: rejected. `keep` acts on the focused pane or tab, so a person who switches tabs mid-run would get agents in the wrong tab. `pane.split` on the explicit `RunPane` ID avoids this.
- A 2-column matrix for concurrent panes: rejected. Concurrent agents are rare, so plain stacking (`right` first, `down` after, cap 6) removes all shape and neighbor-repair code.

## Implementation notes

- The design's resume-and-clean behavior grew beyond `finish` and `Answered`. A resumed turn that settles cleanly also hides its pane, so a cleared dialog hold leaves no stale pane.
- `Grid.Close` runs from `Start`'s success path, not from `finish`. This covers both the normal and the resync completion paths. A stop or blocker leaves panes open on purpose.
- `NewGrid` does not receive a terminal from `ensureWall`. For the stale-`RunPane` retry, the grid reads the run terminal from `WallOptions.Terminal` or `HC_TERMINAL_ID` in its environment.
- A failed split or show no longer disables the grid. It cleans up its placeholder, warns, and the next activation retries. Only a missing `herdr-app` disables it.
- Stale cleanup at `OpenWall` lists with `hc ls --all`. It removes finished placeholders but kills only live ones, matching `gv.run` plus `gv.role=slot` so agents and user terminals are never touched. `hc rm` right after `hc kill` stays best-effort.
- `docs/decisions/herdr/herdr-agent-grid.md` still describes the old static grid. It is history; this ADR supersedes it.

## Follow-ups

- Run the manual desktop Herdr pass the design called for. Watch one change through work, verify, review, fix, and approve. Confirm panes open on active turns, close on clean ones, stay open for a blocked agent, and that the detached worker survives its placeholder being killed.
- Decide what to do at the 6-agent cap. Options: show a warning in the dashboard, or queue panes as others close.
- Consider a way to keep a finished agent's pane open on request (for example a config flag), for people who want to read output after the turn.
