# Design: Lead readers from code to the change behind it

## Context

Five places own a piece of the path from code to its record today, and none of them shares a vocabulary.

- `orchestrate` writes the trailers. `formatTrailers` in the commit formatter emits `Change`, `ADR`, `Phase`, and
  `Ticket` lines from the run record. `CommitPlans` builds every commit for the `task`, `phase`, and `squash` commit
  groupings, and `Materialize` replays them. `Checkpoint.Task` holds the 1-based task number across the change, and
  `Checkpoint.Message` holds the task text at approval time, so the facts a `Task` trailer needs are already saved.
- `gitx` reads history. `DecisionSlugsForPaths` lists up to 200 commits touching the lookup paths with `%H\t%s`, then
  matches an ADR file added in the same commit or a known slug in the subject. It never reads a body.
- `docs` owns the ADR record. `Scan.AddHistoryMatches` takes a `HistorySlugs` function so `docs` never imports `gitx`,
  and keys ADRs by file stem only. Each ADR also carries `id: adr-<slug>`.
- `change` renders the pull request body. `RenderPRBody` writes `## Intent`, `## Changes`, `## Notes`, and a footer of
  Proposal, Design, and ADR links. `cli/publish.go` calls it at the pushed revision and has the run.
- `publish` is the forge port. `GitHubProvider` shells out to `gh` for PR create, edit, view, and stack links. It never
  reads repo settings.

```mermaid
flowchart LR
  subgraph write
    ORCH["orchestrate<br/>formatTrailers"] --> COMMIT[run commits]
    CHG["change<br/>RenderPRBody"] --> PRB[PR body, no trailers]
  end
  subgraph read
    GITX["gitx<br/>DecisionSlugsForPaths<br/>%H %s only"] --> DOCS["docs<br/>AddHistoryMatches<br/>file stem only"]
    DOCS --> FOR[docs for --git]
  end
  COMMIT -.->|subject or same-commit ADR| GITX
```

Constraints the design respects:

- Layers point down. `docs` must not import `gitx`; `cli` composes them.
- `good-vibes check` runs as a commit hook (`--fast`) and in CI. It must stay offline and must not call `gh`.
- A replay is deterministic. New trailers must come only from the run record, so the same grouping still writes the same
  history.
- Old runs and old commits must keep working: no `Task` trailer, an ADR path that moved, or GitHub's default squash
  message.

## Approach

### One owner for the trailer vocabulary

A new leaf package, `internal/provenance`, owns the keys, the writer, and the reader. It imports nothing from the repo.

```go
package provenance

const (
    KeyChange = "Change"
    KeyADR    = "ADR"
    KeyPhase  = "Phase"
    KeyTask   = "Task"
    KeyTicket = "Ticket"
)

// Trailers is what a commit says about its change.
type Trailers struct {
    Changes []string // slugs, deduped, in order
    ADRs    []string // paths as written
    Phases  []string
    Tasks   []Task
    Tickets []string
}

type Task struct {
    Number int
    Text   string // first sentence of the task, capped
}

func Format(t Trailers) string          // the block orchestrate and pr-body write
func Parse(message string) Trailers     // scans every line, not only the last block
func PRNumber(subject string) (int, bool) // "(#123)" at the end of a squash subject
```

`Parse` matches `^\s*(Change|ADR|Phase|Task|Ticket):\s+(.+)$` on any line, after removing a leading list marker. That
reads git's own trailer block, GitHub's default squash message (every commit message one after another, with
`Co-authored-by:` lines last), and the `PR_BODY` squash message alike. Values are deduped in order, so a squash of
twelve task commits yields one `Change`. A body line that looks like a trailer but names nothing real is harmless: the
reader keeps only slugs that resolve.

```mermaid
flowchart TD
  P[provenance<br/>keys, Format, Parse, PRNumber]
  ORCH[orchestrate<br/>commit formatter] --> P
  CHG[change<br/>RenderPRBody] --> P
  GITX[gitx<br/>history and blame] --> P
  CLI[cli<br/>docs for, docs why, publish] --> P
```

### The `Task` trailer

`orchestrate` builds `provenance.Trailers` from the run and passes it to `provenance.Format` in place of
`formatTrailers`. A task commit gains one line:

```text
Change: commit-provenance
ADR: docs/decisions/commit-provenance.md
Phase: 2 (Read trailers in history)
Task: 4 (Scan commit bodies for provenance trailers)
```

The number is `Checkpoint.Task`. The text is the first sentence of `Checkpoint.Message`, with backticks removed and
whitespace collapsed, capped at 60 runes on a word boundary with `...`. That way the task text survives the deleted
design. A phase commit lists one `Task` line per constituent task, and a squash commit lists every task. Final and close
commits carry none. Checkpoints with `Task == 0`, from older runs, write none.

### Reading history: `docs for --git`

`DecisionSlugsForPaths` changes its log format to `%H%x00%s%x00%B%x1e` and returns change slugs from three sources: an
ADR added in the same commit (today), a known slug in the subject (today), and `provenance.Parse(body).Changes` plus the
file stems of `.ADRs` (new).

`Scan.AddHistoryMatches` resolves each slug to an ADR by file stem first, then by `id` equal to `adr-<slug>`. A slug
that names an ADR later replaced still resolves to it, and the existing `replacedBy` column shows the newer one. So a
renamed or moved ADR still resolves: the slug is the key, and the path is only a hint.

### Line lookup: `good-vibes docs why`

```text
good-vibes docs why <path>:<line> [--fetch] [--remote <name>] [--json]
```

`gitx` gains two reads: `BlameLine(rev, path, line) (BlameHit, error)`, using `git blame --porcelain -L n,n`, and
`CommitMessage(hash)`. `cli` composes them with `provenance` and `docs`.

```mermaid
sequenceDiagram
  participant CLI as cli docs why
  participant G as gitx
  participant P as provenance
  participant D as docs Scan
  CLI->>G: BlameLine(HEAD, path, line)
  G-->>CLI: commit, original path and line, line text
  CLI->>G: CommitMessage(commit)
  CLI->>P: Parse(message), PRNumber(subject)
  P-->>CLI: changes, ADRs, tasks, PR number
  CLI->>D: resolve each change to an ADR
  D-->>CLI: ADR doc (summary, id, replaced by)
  CLI->>G: design at commit? (tree has changes/slug/design.md)
  CLI-->>CLI: print answer
```

The answer is plain text, or JSON with `--json`:

```text
internal/gitx/history.go:51
commit   3f2a91c  Scan commit bodies for provenance trailers
why      DecisionSlugsForPaths read only subjects, so per-task runs never
         linked to their ADR.
change   commit-provenance
task     4  Scan commit bodies for provenance trailers
ADR      docs/decisions/commit-provenance.md  (adr-commit-provenance)
         Make the change and ADR trailers ...
design   3f2a91c:changes/commit-provenance/design.md
```

The `design` line appears only when the commit's tree, or its first parent's for a close commit, still holds the change
folder. That is true for merged and rebased run branches and false after a squash. A commit with no trailers prints the
commit and its body, plus the per-path `docs for` matches as a fallback, labeled as such.

### Squash merges

```mermaid
flowchart TD
  BL[blame line] --> MSG[squash commit message]
  MSG --> PARSE{trailers found?}
  PARSE -->|yes| ADR[change and ADR]
  PARSE -->|no, but PR number| NOTE["say: PR #N, rerun with --fetch"]
  ADR --> FETCHQ{--fetch and PR number?}
  FETCHQ -->|no| OUT[print]
  FETCHQ -->|yes| FETCH["git fetch remote refs/pull/N/head<br/>FETCH_HEAD only, no refs written"]
  FETCH -->|fails| WARN[warn, print offline answer] --> OUT
  FETCH --> RANGE["blame merge-base(squash^, FETCH_HEAD)..FETCH_HEAD<br/>on the same path"]
  RANGE --> MATCH{"one line with the same text<br/>within ±50 lines?"}
  MATCH -->|yes| TASK[task commit: why, Task, design at that commit]
  MATCH -->|no| OUT
  TASK --> OUT
```

The squash commit's tree is the pull request merged onto a newer base, so line numbers can shift. The design matches by
line content near the original number and gives up, saying so, when the text is missing or appears more than once. The
fetch writes only `FETCH_HEAD`, never a branch or remote ref.

### Writing the squash commit we want

`RenderPRBody` gains a `Trailers provenance.Trailers` input and ends the body with the block after the footer, separated
by a blank line. `cli/publish.go` fills it from the run (`Change`, `ADR`, `Ticket`) or, with no run, from the change
record and proposal front matter. With the repo's squash message set to `PR_BODY`, the squash commit ends in exactly
that block, so git's own trailer parser reads it too.

The `publish` provider interface gains `SquashSettings(ctx, dir) (SquashSettings, bool, error)`. `GitHubProvider`
implements it with `gh api repos/{owner}/{repo}` and reads `allow_squash_merge`, `squash_merge_commit_title`, and
`squash_merge_commit_message`. `good-vibes publish` calls it once per run and prints one warning to stderr when squash
is allowed and the settings are not `PR_TITLE` and `PR_BODY`, with the `gh api -X PATCH` command that fixes them. Any
error, or a provider with no answer, prints nothing.

**Deviation from the proposal.** The proposal named `good-vibes check` as the place for this warning. `check` runs as an
offline commit hook and in CI, and must not call `gh`. `publish` already talks to GitHub, so the warning lives there.

### Rejected options

- **Parse with `git interpret-trailers --parse`.** It reads only the final block, which GitHub's default squash message
  buries.
- **Use `gh` to map a squash commit to its PR.** `git fetch refs/pull/N/head` needs no `gh` and works with any GitHub
  remote the user can fetch.
- **Keep task text only in phase-commit bullets.** Bullets are prose that change with wording, and a task commit has
  none. A keyed trailer is parseable everywhere.
- **List every `Task` trailer in the pull request body.** A reviewer reads that body first, and dozens of task lines
  would bury the intent. The squash commit keeps change-level keys, and `--fetch` recovers the task.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes docs lint`, and `good-vibes check`.
- `provenance`: round trip `Format` then `Parse`; parse a git-style block, a GitHub default squash message with three
  concatenated task messages and trailing `Co-authored-by:` lines, a `PR_BODY` message, list-marked lines, and prose
  that contains `Change:` mid-sentence (no match). `PRNumber` on `Subject (#12)`, `Subject (#12) (#13)`, and none.
- Formatter: golden messages for `task`, `phase`, and `squash` groupings carry the right `Task` lines; a checkpoint with
  `Task == 0` writes none; final and close commits write none; replaying twice gives identical messages.
- `gitx` fixture repos built in tests, one per merge style:
  - `--per task` run merged with a merge commit: `docs for --git <code path>` finds the ADR; `docs why` on a task line
    prints the task, why, ADR, and a `design` line.
  - Same run rebased: same answers.
  - Same run squashed with GitHub's default message: `docs why` prints change and ADR, no `design` line, and the PR
    hint.
  - Same run squashed with `PR_BODY`: same, and the trailers are the last block.
  - `--fetch` against a local bare "remote" that holds `refs/pull/7/head`: the line resolves to its task commit. Then a
    shifted line, a duplicated line, and a fetch failure each fall back with a message.
  - An ADR moved to a new folder after the run: `docs for --git` and `docs why` still resolve it by slug.
- `publish`: a fake `ExecFunc` returns each squash setting combination; the warning prints only for squash allowed and
  settings not `PR_TITLE`/`PR_BODY`; an API error prints nothing; `pr-body` output ends with the trailer block.
- By hand: run `good-vibes docs why` on a line in this repo from a `--per task` run, such as `start-plan-inputs`, and
  confirm the answer.

## Risks

- **False links.** A commit body that mentions `Change: foo` in prose could link the wrong ADR. Only slugs that resolve
  to a real ADR or active change are kept, and the trailer must be the whole line. Fixture tests cover prose.
- **Slow history scans.** Reading bodies for 200 commits costs more than subjects. Still bounded by the existing limit;
  watch `docs for --git` time on this repo before and after.
- **Blame on a moved line.** The squash fallback can miss when the line changed during review. It says so instead of
  guessing.
- **`gh api` permission.** A token without repo read scope cannot read settings. The call fails quietly; nothing blocks.
- **Trailer noise in squash commits.** A large squash lists every task. That is the plan, kept on purpose; if it grows
  past usefulness, cap it in a later change.

## TODO

### Phase 1: Write provenance trailers from one place

Complexity: medium (adds a leaf package that two writers and later readers share, and must keep replay byte-stable)

Risk: medium (every run commit's message changes; golden formatter tests catch drift, but the format lands in permanent
history)

- [x] Add `internal/provenance` with the trailer keys, `Format`, `Parse` (every line, list markers allowed, deduped),
  and `PRNumber`, and switch the orchestrate commit formatter to build `provenance.Trailers` and call `Format`, with
  byte-identical output for existing goldens.
- [x] Write a `Task: <n> (<first sentence>)` trailer on task commits, one per task on phase and squash commits, none on
  final and close commits or when `Checkpoint.Task` is 0. Update the commit section of
  `docs/concepts/orchestrated-runs.md` and add a **Provenance trailers** term to `GLOSSARY.md`.

### Phase 2: Read trailers in history lookups

Complexity: medium (spans gitx, docs, and cli across the docs-must-not-import-gitx seam)

Risk: medium (`docs for` feeds agents before they edit code; fixture repos cover each grouping but not every real
history)

- [x] Make `DecisionSlugsForPaths` read commit bodies and add slugs from `provenance.Parse` (changes and ADR file
      stems), and make `AddHistoryMatches` resolve a slug by file stem, then by `adr-<slug>` id. Cover per-task,
      per-phase, squash-merged, and moved-ADR fixture repos, and update the `docs for` entry in
      `docs/reference/commands.md`.

### Phase 3: Answer why a line exists

Parallel: surfaces

Complexity: medium (new command composing blame, message parsing, and ADR resolution, with a no-trailer fallback)

Risk: low (read-only command; fixture repos exercise every path offline)

- [x] Add `gitx.BlameLine` and `gitx.CommitMessage`, and add `good-vibes docs why <path>:<line> [--json]` printing the
      commit, why, change, task, ADR (with summary, id, and replaced-by), and a `design` line when the commit's tree or
      its first parent's still holds the change folder; fall back to `docs for` matches with no trailers. Document it in
      `docs/reference/commands.md`.

### Phase 4: Make the squash commit carry the record

Parallel: surfaces

Complexity: medium (touches the pr-body renderer, the publish wiring, and the forge provider interface)

Risk: medium (GitHub settings and `gh api` output are external; covered only by a fake exec)

- [x] End `RenderPRBody` output with a `provenance.Format` block filled from the run or the change record and proposal
  front matter, in both `pr-body` and `publish`.
- [x] Add `SquashSettings` to the publish provider, implement it for GitHub with `gh api`, and have `publish` warn once
      with the fix command when squash is allowed and the title and message are not `PR_TITLE` and `PR_BODY`. Document
      the recommended settings, and that merge and rebase keep the full per-task history, in the publish section of
      `docs/reference/commands.md` and in `docs/concepts/orchestrated-runs.md`.

### Phase 5: Follow a squash commit to its task

Complexity: high (git range blame, line matching across a moved base, and network failure paths)

Risk: medium (opt-in network fetch; a local bare remote in tests covers the happy and failure paths, not GitHub itself)

- [x] Add `--fetch` and `--remote` to `docs why`: when the blamed commit has a PR number, fetch `refs/pull/N/head` into
      `FETCH_HEAD` only, blame the path over `merge-base..FETCH_HEAD`, match the line by text within 50 lines, and print
      the task commit's why, `Task`, and design; on any miss or fetch error, say why and print the offline answer.
      Document the flag in `docs/reference/commands.md`.

## Reviews

- [x] Final review: claude@claude-opus-5-5
