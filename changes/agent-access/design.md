# Design: Use good-vibes in repos without init

## Context

Skills live in one place: the embedded `internal/templates/files/skills/<name>/SKILL.md` files. `templates.SkillNames()`
lists them (`close`, `design`, `docs`, `implement`, `propose`), and `templates.Render` returns the text. Only `init`
consumes them: `writeSkills` copies each into `.agents/skills/`, and `linkSkills` symlinks them into `.claude/skills/`
when `--harness claude` is set. `init` supports only the `claude` harness link today.

The flow overview is the embedded `agents.md` template. `init` wraps it in a managed block in `AGENTS.md`. Its first
paragraph says each step has "a skill in `.agents/skills/`", which is false in a bare repo.

The commands the flow needs already run without `init`: `config.Load` falls back to embedded defaults, and the
scaffolding commands create `changes/` on demand. Nothing tests that. `implement` and the `docs` commands are the
unknowns; `implement --print` builds a prompt without launching a harness, so it is testable bare.

Seams to respect:

- `cli.App` is the only place process facts enter. Tests inject `Getwd`, `Now`, `UserConfig`. The user home is read
  directly with `os.UserHomeDir` elsewhere, so a user-level install needs a new injectable seam.
- `templates.Render` parses with `missingkey=error`, so a new `Data` field must exist on every render.
- Golden tests render every embedded file with one fixed `Data`. New `Data` fields default to the old output, or the
  goldens change.
- `internal/frontmatter` parses YAML front matter and can read a skill's `name` and `description`.
- Commands stay thin: parse flags, call a package, print.

```mermaid
flowchart LR
  skills[(embedded skills)] --> render[templates.Render]
  render --> initw["init: writeSkills, linkSkills"]
  initw --> repo[".agents/skills in repo"]
  agentsmd[(embedded agents.md)] --> merge[mergeAgentsBlock]
  merge --> agentsfile[AGENTS.md block]
  render -. no other reader .-> nothing[binary cannot hand skills to an agent]
```

## Approach

Three additions, all reading the embedded text:

1. `good-vibes guide [step]`: print the flow or one step's skill.
2. Next-step hints on the scaffolding commands.
3. `good-vibes skills install|remove`: write and delete thin stub skills in the user's harness folders.

```mermaid
flowchart LR
  subgraph templates
    skills[(skills/*/SKILL.md)]
    agentsmd[(agents.md)]
    bare[(guide/bare.md)]
  end
  skills --> body[SkillBody: strip front matter]
  skills --> desc[SkillDescription]
  agentsmd --> flow["Render with Data.Guide=true"]
  body --> guidecmd["guide [step]"]
  flow --> guidecmd
  bare --> guidecmd
  desc --> stub[StubSkill]
  stub --> install["skills install"]
  skills --> init["init (unchanged)"]
```

### One source for the flow text

`Data` gains `Guide bool`. The first paragraph of `agents.md` becomes conditional:

```text
{{if .Guide}}Run `good-vibes guide <step>` for the rules of each step.{{else}}...each with a skill in
`.agents/skills/`:{{end}}
```

The golden render uses `Guide: false`, so `AGENTS.md` and its goldens do not change. `guide` with no argument renders
the same file with `Guide: true`, so the overview cannot drift from the block `init` writes. No flow text is copied.

### Templates package additions

```go
// SkillBody is the skill text without its front matter.
func SkillBody(skill string) ([]byte, error)

// SkillDescription is the trigger description from the skill's front matter.
func SkillDescription(skill string) (string, error)

// StubSkill renders the user-level stub for one step. It carries a managed
// marker so install and remove touch only files they wrote.
func StubSkill(skill string) ([]byte, error)

// StubName is the folder and skill name of a stub: "good-vibes-" + step.
func StubName(skill string) string
```

The stub text:

```markdown
---
name: good-vibes-propose
description: <the embedded skill's description, unchanged>
---

<!-- Managed by `good-vibes skills install`. Do not edit. -->

Run `good-vibes guide propose` and follow its output. If this repo has `.agents/skills/propose/SKILL.md`, read that
instead: the repo's own rules win.
```

The description comes from the embedded skill, so trigger text stays in one place. The `good-vibes-` prefix avoids a
name clash with a repo's own `propose` skill.

### `guide`

```text
good-vibes guide            # the flow overview (agents.md with Guide=true)
good-vibes guide propose    # the propose skill body
```

Output goes to stdout as Markdown. An unknown step fails and lists `SkillNames()`. Two additions to a step's output:

- **Repo override note.** When `.agents/skills/<step>/SKILL.md` exists in the project, the guide prints a first line
  naming it and saying it takes precedence. The guide still prints the embedded text below it.
- **Bare note.** When no `good-vibes.toml` exists, the guide appends `guide/bare.md`: what differs without `init`. Phase
  1 decides its text from what the bare-repo test finds, and it may be empty.

`guide` needs no config and does not call `c.load()`. It only needs the project dir for the override check and the bare
check, so it works outside a repo too and skips both notes there.

Root help gets one line in `Long`: "Agents: run `good-vibes guide` first." `guide` joins the flow group.

### Next-step hints

After a successful scaffold, `propose` and `design` print one line. `design` prints it only when it scaffolds or
confirms. The hint appears only when `.agents/skills/<step>/SKILL.md` is absent, so repos that ran `init` see the same
output as today.

| Command | Hint |
| --- | --- |
| `propose` | `Next: fill it in (good-vibes guide propose), then good-vibes check <slug>` |
| `design` scaffold | `Next: fill it in (good-vibes guide design), then run design again` |
| `design` confirmed | `Next: after review, good-vibes guide implement` |

The override check is one helper, `hasRepoSkill(dir, step)`, shared by `guide` and the hints.

### User-level install

```text
good-vibes skills install [--harness claude,codex] [--dir <path>] [--force]
good-vibes skills remove  [--harness claude,codex] [--dir <path>]
```

`--harness` defaults to every harness whose user folder already exists, and fails with guidance when none does. `--dir`
writes into an explicit skills folder, for harnesses the table does not cover; it is the escape hatch that keeps the
command harness-agnostic. `--harness` and `--dir` are mutually exclusive, so neither silently wins.

The table of user folders lives in one Go map next to the command:

```go
// userSkillDirs maps a harness to its user-level skills folder, relative to home.
var userSkillDirs = map[string]string{
	"claude":   ".claude/skills",
	"codex":    ".agents/skills",
	"opencode": ".config/opencode/skills",
	"agy":      ".gemini/config/skills",
}
```

Each path is confirmed against the harness's own documentation, and the table comment records the source URL. A path the
docs do not support stays out of the table.

`App` gains `Home func() (string, error)`. A nil value uses `os.UserHomeDir`. Tests inject a temp dir.

Install writes `<root>/good-vibes-<step>/SKILL.md` for each skill. Per file:

```mermaid
stateDiagram-v2
  [*] --> Missing: file absent
  [*] --> Managed: has managed marker
  [*] --> Foreign: exists, no marker
  Missing --> Written: write
  Managed --> Written: rewrite, report unchanged if equal
  Foreign --> Skipped: skip, say why
  Foreign --> Written: --force
  Written --> [*]
  Skipped --> [*]
```

`remove` deletes only managed stubs and prunes empty `good-vibes-*` folders. A foreign file is left and reported.
Because stubs contain no flow text, a binary upgrade never makes them wrong. Rerunning `install` only refreshes
descriptions.

### Call sequence in a bare repo

```mermaid
sequenceDiagram
  participant P as Person
  participant A as Agent
  participant S as Stub skill (user-level)
  participant B as good-vibes binary
  P->>A: use good-vibes to propose x
  A->>S: skill matches the description
  S-->>A: run `good-vibes guide propose`
  A->>B: guide propose
  B-->>A: propose skill text (+ bare note)
  A->>B: propose x
  B-->>A: created changes/x/proposal.md + hint
  A->>B: check x
  B-->>A: ok
  A-->>P: proposal ready for accept
```

Without the stub, the person's sentence names good-vibes and the agent finds the flow through `good-vibes --help`, which
now points to `guide`.

## Verification

- **No-init loop test** in `internal/cli`: a temp `git init` dir with no `good-vibes.toml`, `changes/`, or `docs/`. Run
  `propose`, `check`, `accept`, `design` (scaffold, fill a valid TODO, confirm), `check`, `docs lint`, `docs index`,
  `implement --print`, `done` with a closeout file. Assert no command writes outside `changes/`, `docs/`, or the
  expected `llms.txt`, and the repo gains no `AGENTS.md`, `.agents/`, or `good-vibes.toml`.
- **Guide:** `guide` output equals the `agents.md` render with `Guide: true`. Each `guide <step>` equals the embedded
  skill minus front matter. An unknown step fails and names the valid ones. A repo skill adds the override line. A bare
  repo with a non-empty `bare.md` gets it appended; an init'd repo does not.
- **Single source:** a test renders `AGENTS.md` through `init` and asserts the managed block still equals the existing
  golden. A second test asserts every stub description equals its skill's description.
- **Hints:** `propose` and `design` print the hint in a bare repo and print nothing extra in a repo with
  `.agents/skills/<step>/SKILL.md`.
- **Install:** with an injected home, `install --harness claude` writes five stubs; a second run reports unchanged; a
  foreign `good-vibes-propose/SKILL.md` is skipped, and replaced with `--force`; `remove` deletes stubs and leaves the
  foreign file. `--dir` writes to the given path. An unknown harness fails and lists the supported ones. The command
  never writes under the project dir.
- **Real harness check, by hand:** install, then in an empty repo ask Claude Code "use good-vibes to write a proposal
  for x". It should load the stub, run the guide, scaffold, and stop at accept. Record the result in the Phase 2
  handoff. This is the success test from the proposal.
- `go test ./...` and the repo lint run clean; `good-vibes docs lint` passes.

## Risks

- **Bare `implement` or `docs` may fail.** They may need config or folders that `init` creates. Phase 1 ran both from
  embedded defaults and found no gap; the only fix was pointing the implement prompt at `good-vibes guide implement`.
  `bare.md` therefore stays empty. The no-init loop test proves the commands work, so the guide never claims more than
  that test shows.
- **Guessed harness paths.** A wrong user folder installs stubs nobody reads. The table only holds paths confirmed from
  harness docs, and `--dir` covers the rest. A silent failure shows up in the by-hand harness check.
- **Stub triggers fire in repos that do not want the flow.** The description says "Use when the user wants to propose a
  change" and an agent might offer it unprompted. The embedded descriptions already say when to use each skill; the hand
  check watches for stray triggers. `remove` is the escape.
- **Guide drift if someone copies text.** The conditional paragraph is the only fork. The single-source tests fail if a
  second copy of the flow appears.
- **Hint noise in scripts.** Output now carries one extra line. Hints are stdout lines starting with `Next:`, and
  existing tests that match whole output will show it. Orchestrated runs call the same commands; the override check
  silences hints in any `init`'d repo, which is where runs happen.
- **Foreign file collisions.** A person's own `good-vibes-propose` skill is never overwritten without `--force`.

## TODO

Effort: medium (two new commands and a small renderer over existing embedded text; the unknown is how bare `implement`
and `docs` behave)

### Phase 1: Prove the bare repo and add the guide

- [x] Add the no-init loop test and fix what it finds. Run propose through done in a git repo with no config,
      `changes/`, or `docs/`, and `implement --print` for the phase prompt. Fix small gaps in code; collect larger ones
      for the bare note. Assert nothing is written outside the expected folders.
- [x] Add `good-vibes guide [step]`. Add `Data.Guide` and the conditional `agents.md` paragraph, `SkillBody`, the repo
      override line, and the bare note from `guide/bare.md` (empty if Phase 1 finds no gap). Add the root help line and
      put `guide` in the flow group. Test the overview, each step, the unknown step, the override line, and that the
      `init` `AGENTS.md` block is unchanged.
- [x] Docs: update `docs/reference/commands.md` and `docs/guides/getting-started.md` with `guide` and the no-init path.

### Phase 2: Hints and the user-level install

- [x] Add the next-step hints to `propose` and `design`, silenced when the repo has its own skill. Test both cases with
  the `hasRepoSkill` helper.
- [x] Add `good-vibes skills install` and `remove`. Add `StubSkill`, `StubName`, `SkillDescription`, `App.Home`, the
      `userSkillDirs` table confirmed against each harness's docs, `--harness`, `--dir`, and `--force`. Test the file
      state machine, the managed marker, the description match, and that nothing lands in the project dir.
- [x] Docs: update `docs/reference/commands.md` and `docs/guides/getting-started.md`, and add
      `docs/guides/agent-access.md` covering the guide, the install, how a repo's own skills win, and removal.
