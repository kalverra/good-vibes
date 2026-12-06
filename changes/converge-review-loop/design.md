# Design: Review where the risk is, and make each final round build on the last

## Context

Three seams carry this change.

**Cadence resolution.** A phase's review cadence is set while the start plan is built. `buildPairRoster` in
`internal/orchestrate/startplan.go` copies `implement.risk.<level>.review_cadence` onto each phase's
`PhaseLineup.Cadence` when the phase's risk has an entry. Otherwise the lineup inherits the run default,
`Draft.defaultCadence`, which falls back to `config.CadenceChange`. The embedded defaults set no `implement.risk`
cadence, so ratings change nothing unless a project opts in. `PlanReview` and `ReviewLabel` in `roster.go` turn the
roster into the `Review:` line that the start screen (`internal/tui/form.go`), `--print`, `status`, and the feed show.
`PhaseLineup` saves `Cadence` and `Profile`, but not why a cadence was chosen.

**The final gate loop.** `finalGate` in `internal/orchestrate/final.go` drives `runRounds` (`round.go`) with `GateState`
(`state.go`) as its saved stage. Each review round:

1. writes a diff packet of `DiffSince(run.Base)`;
2. renders `prompts/final-reviewer.md` once per reviewer;
3. runs the reviewers, then `finalDocsPass`.

Any issue from either one starts a fix round. `checkRoundEntry` stops with "max rounds (N) reached" once
`GateState.Round > maxRounds`, and a resume resets `Round`. Verdict findings are lines shaped
`- [Category] path:line — … Fix: …`. Closeout already has a `## Follow-ups` section, written by `gv-close` and the
closeout prompt.

**Sessions and hosted agents.**

- `promptDocs` (`lane.go:1202`) sends the slim resume prompt whenever `cur.Sessions[sessionKey]` is set. The slim prompt
  has no proposal, standards, or docs map.
- `resolveRoles` builds one adapter per reviewer. `finalDocsPass` borrows `reviewerAdapters()[0]`, so the docs pass and
  reviewer 1 run on one runner `roleAdapter`.
- `roleAdapter.keep` (`internal/runner/runner.go:568`) holds one session token. A request with another token stops the
  live agent and starts a fresh one. So every switch between `reviewer-1-final` and `docs-final` restarts the agent,
  while orchestrate still believes both sessions are live.
- `claudeArgs` (`internal/harness/claude.go`) passes `--model`, `--resume`, permissions, and `--settings`. The installed
  Claude Code also accepts `--append-system-prompt`, `--exclude-dynamic-system-prompt-sections`, and `--effort`, at
  agent start and in print mode.

```mermaid
flowchart LR
  FG[finalReview] -->|reviewer-1-final| A0[roleAdapter 0]
  FD[finalDocsPass] -->|docs-final| A0
  A0 -->|token differs: stop agent, start fresh| PANE[one Herdr pane]
  PD[promptDocs] -->|Sessions has key: slim prompt| FG
```

## Approach

### 1. Sessions that survive

**The docs pass gets its own role.** `resolveRoles` adds a `docs` adapter whenever the final gate's docs pass is on. It
uses reviewer 1's spec, under the agent name `finalAgentRole("docs")`, in its own wall slot. `finalDocsPass` and
`reaskFinalDocs` use `l.docsAdapter` instead of `reviewerAdapters()[0]`. `retireDroppedRoles` treats the docs role like
any other final role.

**A fresh agent always gets the full prompt.** Add an optional harness interface:

```go
// SessionProbe reports whether a request carrying session would continue that
// conversation rather than start a new one.
type SessionProbe interface{ Resumes(session string) bool }
```

- The runner's `roleAdapter` answers true only when its live agent holds that token. That is the same rule `keep`
  applies.
- The headless Claude and OpenCode adapters answer true, because `--resume` and `--session` restore the conversation in
  a new process.
- An adapter without the interface keeps today's behavior.

`promptDocs` takes the adapter. When the adapter reports `!Resumes`, `promptDocs` clears `Sessions[sessionKey]` and
returns a fresh `promptDocs`, so the turn sends the full prompt and starts a new session.

```mermaid
sequenceDiagram
  participant L as lane
  participant A as adapter (SessionProbe)
  participant R as runner roleAdapter
  L->>A: Resumes(Sessions[key])?
  alt live agent holds the token
    A-->>L: true
    L->>R: slim prompt, Session=token
  else agent gone or other token
    A-->>L: false
    L->>L: clear Sessions[key]
    L->>R: full prompt, no Session
  end
```

**Stable review text goes in the system prompt.**

- Add `Request.System`: role text that is byte-identical for every turn of one agent in a run. For a final reviewer,
  that is the role rules, the verdict format, and the review standards (`review_context`).
- The final reviewer template splits into a system part and a turn part. The proposal, design, docs map, packet paths,
  and findings stay in the turn part.
- Claude passes `--append-system-prompt <System>` and `--exclude-dynamic-system-prompt-sections`. A hosted agent gets
  them in `Start`, and print mode gets them on every run.
- Every other adapter prepends `System` to the prompt of a fresh session, and sends nothing extra on a resumed one.
- The runner restarts a live agent whose system text differs from the request's, the same way a different model does.

This puts the standards inside the prefix that every new conversation reads from the cache. The 24k-token Claude Code
prefix already shows the effect in the `hold-blocked-turns` transcripts.

Rejected options:

- **Keeping a stable first user message.** The cache only hits at a breakpoint an earlier request wrote, and Claude Code
  places that breakpoint at the end of the user message. A stable first user message therefore never hits across
  conversations.
- **One shared session for the docs pass and the reviewer.** It would mix two verdict contracts in one conversation.

### 2. Final rounds that converge

`GateState` gains:

| Field | Meaning |
| --- | --- |
| `Reviewed` | Tree id of the worktree the last review round judged, from the same snapshot checkpoints use |
| `Findings` | The last round's findings, each with its category and reviewer |
| `FollowUps` | Findings deferred out of the gate, carried to the close-out |

**Round 1** (`Reviewed` empty): today's whole-change review. Final reviewers start with
`Request.Effort = implement.final.effort` (default `high`). Claude maps it to `--effort`, and other adapters ignore it.
Effort is fixed when the session starts, and later rounds are narrower, so the one setting serves the whole gate.

**Later rounds** (`Reviewed` set) render a follow-up section in the final reviewer prompt:

- the previous findings, and the path of each previous round's verdict file;
- a second diff packet, `final-r<k>-fix`, built from the `Reviewed` tree to the current tree;
- the full-change packet, still written, but only for reference;
- these rules:
  - confirm each previous finding is fixed;
  - review the fix diff in full;
  - raise a new issue in code the fix diff does not touch only when it is a Correctness bug.

The docs pass gets the same fix packet and judges only the impact docs the fix touched, or whose covered code the fix
touched. The rest keep their last verdict. `Reviewed` is set after each review round, before the fix round starts.

```mermaid
stateDiagram-v2
  [*] --> Round1: Reviewed empty
  Round1 --> Fix: blocking findings
  Round1 --> Approved: none
  Fix --> FollowUp: verify passes
  FollowUp --> Fix: blocking findings
  FollowUp --> Approved: none blocking, rest to FollowUps
  Fix --> Spent: Round > max_rounds
  Spent --> Approved: person runs implement --accept-findings
  Spent --> [*]: stop, as today
```

**Blocking.**

- `implement.final.blocking_after` (default `2`) and `implement.final.late_blocking` (default `["Correctness", "Docs"]`)
  decide which findings block once a round number passes `blocking_after`. A non-blocking finding moves to `FollowUps`.
- When every finding in a round is non-blocking, the gate approves.
- The category comes from the `[Category]` prefix. A finding without a readable category blocks, so a parse miss costs a
  round, never a lost bug.

**Spent budget.**

- When the round budget is spent, the stop reason lists the open findings and names the remedy:
  `good-vibes implement <slug> --accept-findings`.
- That resume flag moves `Findings` to `FollowUps`, approves the gate without another review, and continues to the
  close-out.
- The stop record and `status` already show a stop's remedy.
- The feed carries the exact accept command beside the resume command when the stop is a spent final budget with open
  findings. The Herdr panel's stop banner then offers **Accept findings** next to **Resume**. Like **Resume**, it sends
  the feed's command to an idle run shell or a new tab, so the panel still only reads status and never changes a run
  itself.

**Follow-ups reach the close-out.**

- The closeout prompt lists `FollowUps` and asks for each one under `## Follow-ups`.
- The run summary's "Open issues" becomes "Follow-ups" when the gate approved with deferred findings.
- `keep-review-rounds` naming is unchanged.

### 3. Suggested cadence and final worker

One pure function in `orchestrate` holds the rule:

```go
type CadenceSuggestion struct {
    Phase   int
    Cadence string // change, phase, or task
    Reason  string // "risk high, complexity high"
}
func SuggestCadence(rule config.SuggestConfig, change change.Ratings, phases []change.Phase) []CadenceSuggestion
```

The rule lives in the embedded defaults, so a project can retune it:

```toml
[implement.suggest]
# Cadence per phase risk; high complexity raises it one step.
cadence = { low = "change", medium = "phase", high = "phase" }
# Above this many phases left at `change`, the highest-rated ones move to `phase`.
defer_limit = 2
```

- A phase starts from its risk's entry.
- `high` complexity raises it one step (`change` to `phase`, `phase` to `task`), so a `high`/`high` phase reviews per
  task.
- An unrated phase uses the change's ratings.
- When more than `defer_limit` phases stay at `change`, the highest-rated ones, compared by max level then phase order,
  move to `phase` until `defer_limit` remain.
- The reason names the ratings and, when it applies, "N phases would defer to the final gate".

**Precedence**, highest first. `PhaseLineup` gains `CadenceSource` and `CadenceReason`, saved with the roster, and
display reads them:

1. A person's edit on the start screen (`edit`).
2. `implement.risk.<level>.review_cadence` (`risk`).
3. `implement.review_cadence` or a profile's cadence set above the embedded defaults (`config`). The config origin
   tracking already in `config.Loaded` tells this apart from the default.
4. The suggestion (`suggested`).
5. The embedded default.

```mermaid
flowchart TD
  R[phase ratings + change ratings + phase count] --> S[SuggestCadence]
  E{person edit?} -->|yes| OUT[lineup cadence + source + reason]
  E -->|no| K{risk entry sets cadence?}
  K -->|yes| OUT
  K -->|no| C{review_cadence set above defaults?}
  C -->|yes| OUT
  C -->|no| S --> OUT
  OUT --> TUI[start screen row]
  OUT --> PRINT[--print]
  OUT --> ST[status and feed review plan]
```

**Where it shows.**

- On the start screen, a phase row shows its cadence with `suggested · <reason>`. Cycling the cadence makes the source
  `edit`.
- `--print` and `status` print the same suffix.
- The feed carries `cadence_source` and `cadence_reason` for each phase.
- `good-vibes design <slug>` prints the suggested review plan once the TODO validates, so the planner sees it while
  rating and splitting phases. The `gv-design` skill gains one line asking the planner to read that plan.

**Final worker suggestion.** When `implement.final.worker` is unset at every layer and the change's pair rating is
`high`, the final gate's worker is suggested as the run's first phase reviewer role. The final row says
`suggested · high-rated change`. A risk `final.worker` overlay or an edit wins.

## Verification

Run the gate's checks: `go run ./cmd/good-vibes fix`, `golangci-lint run ./...`, `go test ./...`, and
`go run ./cmd/good-vibes docs lint`.

Behavior:

- **Docs pass keeps its own agent.** A fake hosted runner runs a three-round final gate with the docs pass on.
  - Reviewer 1 starts one agent and resumes it in rounds 2 and 3.
  - The docs pass starts its own agent once.
  - No agent is stopped between rounds.
  - Rounds 2 and 3 send the slim prompt.
- **A lost agent gets the full prompt.** The fake runner drops reviewer 1's agent before round 2. Round 2 sends the full
  prompt, with standards and proposal, and no `Session`, and `Sessions["reviewer-1-final"]` holds the new token.
- **System text.**
  - A Claude argv test checks `--append-system-prompt` and `--exclude-dynamic-system-prompt-sections` in `Start` and in
    print mode.
  - The same system text renders byte-identically across rounds.
  - An OpenCode fresh session gets the system text prepended to its prompt; a resumed one does not.
- **Follow-up round.** Round 2's prompt names round 1's verdict file and the fix packet. The fix packet holds only the
  files the fix turn changed. The docs pass in round 2 judges only the touched impact docs and keeps the others' round-1
  verdicts.
- **Late findings defer.**
  - With `blocking_after = 2`, round 3 returns one `[Naming/Comments]` and one `[Architecture/Design]` finding. The gate
    approves, `FollowUps` holds both, and the closeout prompt lists them.
  - A round-3 `[Correctness]` finding still starts a fix round.
  - A finding without a category blocks.
- **Accepting findings.** The budget runs out with two open findings. The stop reason names `--accept-findings`. The
  feed carries the accept command, and a panel test expects **Accept findings** beside **Resume** on that stop banner
  and on no other. Resuming with that flag approves without a reviewer turn and carries both findings to `FollowUps`.
- **Suggestion table cases.**
  - A `high`/`high` phase suggests `task`, and a `medium`/`medium` phase suggests `phase`.
  - A `low`/`low` phase suggests `change`.
  - Four `low`/`low` phases with `defer_limit = 2` move the first two to `phase`.
  - An unrated phase uses the change's ratings.
- **Precedence.** A risk entry beats the suggestion, and a project `review_cadence` beats it too. A start-screen edit
  beats everything and records `edit`.
- **Replay `hold-blocked-turns`.** Its saved ratings (phases 1–2 `high`/`high`, 3–4 `medium`/`medium`) produce
  `task, task, phase, phase` on the start screen, in `--print`, and in `status`.
- **Resume.** A resumed run keeps its saved `CadenceSource` and reason even after the config changes.

## Risks

- **A second final pane changes the wall.** The run tab gains a slot, and Herdr layouts sized for two final panes may
  crowd.
  - *We would notice:* in the herdr grid tests, and by watching one real run.
- **A system text that drifts between turns restarts the agent.** That throws away the cache this change is for. Typical
  causes are a timestamp or a round number in the text.
  - *Prevention:* keep only run-constant fields in it.
  - *We would notice:* a test asserts the system text is identical across rounds.
- **Category parsing defers a real bug.** A reviewer could label a correctness bug as Design.
  - *Mitigation:* the gate blocks every category through round 2, and a missing category blocks.
  - *We would notice:* the deferred findings are listed in the close-out and the ADR, where a person sees them.
- **A narrow follow-up round misses a bug in untouched code.** That bug was there in round 1, so the deep first pass
  owns it.
  - *We would notice:* `good-vibes analyze` tracks findings that later runs or people raise.
- **The suggestion surprises a project that relied on the `change` default.** Such a project now gets phase reviews it
  did not configure.
  - *Mitigation:* the start screen shows the source and reason, and setting `implement.review_cadence` in any layer
    turns the suggestion off.
- **`--effort` is Claude-only.** Other harnesses ignore it, so round 1 is not deeper there, and the round rules still
  apply.

## TODO

### Phase 1: Keep reviewer conversations across final rounds

Complexity: high (session ownership spans the runner's live-agent rule, the lane's saved session map, and prompt
freshness; a mismatch silently sends the wrong prompt, as the bug this fixes did)

Risk: medium (a mistake costs money or drops review context but leaves the run's code and git state alone; fake hosted
runners cover agent starts, resumes, and the prompt sent)

- [x] Give the final docs pass its own role and agent, and make `promptDocs` ask the adapter whether a saved session
      will resume: add `harness.SessionProbe`, implement it on the runner's `roleAdapter` and the headless Claude and
      OpenCode adapters, and clear the saved session and send the full prompt when it will not. Cover a three-round
      hosted final gate where reviewer 1 and the docs pass each keep one agent, and a round whose agent was lost. Update
      the final gate and reviewer prompt paragraphs of `docs/concepts/orchestrated-runs.md`.
- [x] Add `Request.System` and split the final reviewer and docs pass prompts into run-constant system text (role rules,
      verdict format, review standards) and per-round turn text. Claude passes it with `--append-system-prompt` and
      `--exclude-dynamic-system-prompt-sections` at start and in print mode; other adapters prepend it to a fresh
      session's prompt; the runner restarts an agent whose system text changed. Cover argv, byte-identical system text
      across rounds, and the prepend fallback. Describe where review standards go in "Reviewer prompts" in
      `docs/concepts/orchestrated-runs.md`.

### Phase 2: Make final rounds converge

Complexity: high (the round loop, resume, and saved gate stages interact; deferral must never drop a correctness
finding, and a resumed gate must rebuild the fix diff from saved state)

Risk: medium (a wrong rule lets a finding through the last review, but every deferred finding is listed in the close-out
and ADR, and fake reviewers drive each path)

- [x] Add follow-up rounds: save `Reviewed` and `Findings` on `GateState` after each review round. From round 2, render
      the previous findings, their verdict paths, and a `final-r<k>-fix` packet from the reviewed tree to the current
      tree, with the confirm-fix, review-the-fix, and Correctness-only-elsewhere rules. Have the docs pass judge only
      the impact docs the fix touched. Add `implement.final.effort` (default `high`) passed as `Request.Effort`, which
      Claude maps to `--effort`. Update the final gate section of `docs/concepts/orchestrated-runs.md`.
- [x] Defer late findings: add `implement.final.blocking_after` and `implement.final.late_blocking`, move non-blocking
      findings to `GateState.FollowUps`, approve a round with none blocking, and treat a finding without a category as
      blocking. On a spent budget, name `good-vibes implement <slug> --accept-findings` as the remedy; the flag moves
      open findings to follow-ups and approves. Carry the accept command in the feed and offer **Accept findings** in
      the panel's stop banner beside **Resume**, sent the same way, and describe it in `docs/guides/herdr.md`. List
      follow-ups in the closeout prompt and the run summary. Add **Follow-up** to `GLOSSARY.md`, and document the keys
      and the flag where the final gate and commands are described.

### Phase 3: Suggest review cadence and the final worker

Complexity: medium (a pure rule function plus precedence across config origins, the draft, and the saved roster; the
display surfaces follow existing pair-suggestion patterns)

Risk: medium (it changes which reviews a run performs by default and touches the start screen and feed, which golden and
TUI tests cover only in part)

- [x] Add `SuggestCadence` with `[implement.suggest]` defaults (cadence per risk, a one-step raise for high complexity,
      `defer_limit`), apply it below person edits, risk entries, and an explicit `review_cadence`, and save
      `CadenceSource` and `CadenceReason` on each `PhaseLineup`. Show `suggested · <reason>` on the start screen, in
      `--print`, `status`, and the feed. Cover the rule cases, precedence, a resume that keeps the saved source, and the
      `hold-blocked-turns` ratings yielding `task, task, phase, phase`. Add **Suggested cadence** to `GLOSSARY.md` and
      update "Review cadence" in `docs/concepts/orchestrated-runs.md`.
- [x] Suggest the final worker from the change's pair rating when `implement.final.worker` is unset, shown on the final
      gate row with its reason. Have `good-vibes design <slug>` print the suggested review plan after the TODO
      validates, and add one line to the `gv-design` skill template asking the planner to read it before settling
      phases.

## Reviews

- [x] Final review: claude@claude-opus-5-5
