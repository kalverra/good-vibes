## Commit

Cover the cross-phase handoff no-op

The design promised a replace row for a handoff on another phase, and without it the guard that keeps a phase's handoff from folding into another phase's checkpoint went untested. The forecast doc also still claimed every checkpoint refreshes, so it now says a base sync clears the forecast instead.
