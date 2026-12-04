# Design: Tell a repo when its good-vibes skills are out of date

## Context

`internal/cli/init.go` writes two kinds of copies into a repo:

- **Repo skills.** `writeSkills` renders each embedded skill (`templates.SkillNames`, `templates.SkillFile`) to
  `.agents/skills/<gv-name>/SKILL.md`. `init` creates missing files, and `update` (`runUpdate`) replaces stale ones
  through `refreshFileBytes`. `linkSkills` then links or copies the folders into a harness folder such as
  `.claude/skills/`.
- **The `AGENTS.md` managed block.** `ensureAgents` renders the `agents.md` template and `mergeAgentsBlock` places it
  between `<!-- good-vibes:begin -->` and `<!-- good-vibes:end -->`, after the `agentsNotice` comment.

Neither copy records which binary wrote it, and nothing compares a copy with the binary. A repo with no skill folders
uses the user-level stubs and `good-vibes guide`, which always serve the running binary's text.

The version arrives as `cli.App.Version` from `resolveVersion` (`cmd/good-vibes/main.go`). It takes one of three forms:

- a release tag such as `v0.5.0`;
- a Go pseudo-version from `go install` at a commit;
- a short commit hash or `dev` for a local build. The binary on this machine reports `b5d7e92e`.

`config.RequireVersion` already compares with `golang.org/x/mod/semver` and lets a non-semver build pass.

`herdr/install.go` solves the same problem for the Herdr mod. It keeps a record of the version and per-file hashes
outside the repo, and a `ModState` of missing, current, outdated, or edited. A record file does not fit here:
`.good-vibes/` is gitignored, and these copies are committed.

```mermaid
flowchart LR
  BIN[binary: embedded skills + agents.md] -->|init: create| SK[.agents/skills/gv-*/SKILL.md]
  BIN -->|update: replace| SK
  BIN -->|init/update| AG[AGENTS.md managed block]
  SK -->|link or copy| HS[.claude/skills]
  CHECK[check] -.->|never reads| SK
  CHECK -.->|never reads| AG
```

## Approach

### A `managed` package

A new package, `internal/managed`, owns the copies good-vibes writes into a repo. `cli` uses it to write them, and
`check` and `implement` use it to judge them, so the rule lives in one place.

```go
// Copy is one file or block good-vibes writes into a repo.
type Copy struct {
    Path   string // project-relative slash path
    Kind   Kind   // KindSkill or KindAgentsBlock
    Want   []byte // this binary's rendering, without a stamp
}

// Copies lists every copy this binary would write. The AGENTS.md block is the
// block body, not the whole file.
func Copies() ([]Copy, error)

// Stamp returns content with this version's stamp line.
func Stamp(content []byte, version string) []byte

// Inspect compares the repo's copies with this binary.
func Inspect(dir, version string) (Report, error)
```

`init` and `update` call `Copies` and `Stamp` in place of their own template rendering. `Inspect` reads the repo copies
and sorts each into one state:

```mermaid
stateDiagram-v2
  [*] --> absent: no gv- skill folder and no block
  [*] --> compare: some copy exists
  compare --> current: body equals this binary's copy
  compare --> missing: a skill this binary ships is not there
  compare --> older: body differs, stamp older or absent
  compare --> newer: body differs, stamp newer than binary
  compare --> differs: body differs, stamp or binary not semver
  compare --> edited: body differs, stamp equals binary
```

- **Body first.** `Inspect` strips the stamp line and compares the body with `Want`. An equal body is current, whatever
  the stamp says. A commit-hash build and a release that ship the same text never warn.
- **Stamp second.** Only a differing body reads the stamp, to say which side is newer. Both sides are compared with
  `semver.Compare` after adding a `v` prefix. A pseudo-version is valid semver and compares correctly.
- **Not comparable.** If either side is not semver (`dev`, a commit hash), the state is `differs`. The message asks the
  person to run `update` only if this binary is the newer one.
- **Missing.** A repo with at least one `gv-` skill folder that lacks a skill this binary ships is `missing`. A repo
  with none uses the guide stubs and reports `absent`.
- **Edited.** A differing body with a stamp equal to the binary means someone edited a copy. `update` overwrites it, and
  the message says so.

### The stamp

Each copy carries one HTML comment, which renders as nothing:

- **Skill:** on the first line after the front matter, `<!-- good-vibes v0.5.0 -->`. The template carries no stamp, so
  `good-vibes guide` and `SkillBody` print the same text as today.
- **`AGENTS.md` block:** the notice line gains the version, as
  `<!-- Managed by good-vibes v0.5.0. Edits inside this block are overwritten. -->`. `mergeAgentsBlock` keys on the
  begin and end markers, which do not change.

A copy with no stamp, written before this change, counts as older when its body differs.

### Where it shows

```mermaid
flowchart LR
  INS[managed.Inspect] --> CHK[check: one warning per state]
  INS --> IMP[implement: same lines on stderr before the plan]
  INS --> UPD[update: refuse when any copy is newer]
  CHK --> HOOK[hooks and CI see it]
```

- **`check`.** `check.Options` gains `Version`. A new `check.Managed(opts)` runs in both the slug and the full path,
  including `--fast`, because it only reads a few files. It returns one `Warn` finding per non-current state, not one
  per file. For example:
  `rule managed-older: 9 skills and the AGENTS.md block are older than this binary (v0.4.2 < v0.5.0); run good-vibes update`.
  The finding's path is the first file. The other paths follow in the message, capped at five plus a count.
- **`implement`.** Before the plan or the start screen, `implement` prints the same lines on stderr as `note:` lines. It
  never blocks.
- **`update`.** When `Inspect` finds any `newer` copy, `update` refuses with
  `repo copies were written by v0.5.0, newer than this binary (v0.4.2); upgrade good-vibes, or pass --allow-downgrade`.
  `differs` and `edited` do not block, because the direction is unknown or the edit is local.

### Harness copies

`linkSkills` symlinks where it can. A copied folder (the fallback) is a copy of a copy. `Inspect` follows a symlink and
skips it. It inspects a copied `SKILL.md` under a harness folder only when that folder is not a link, and reports it
under the same states. `update --harness` already refreshes it.

### Rejected

- **A record file with hashes, like the Herdr mod.** It must be committed to be shared, which adds a file every repo
  carries and every merge touches. An inline stamp travels with the file it describes.
- **Comparing stamps alone.** A commit-hash build would warn on every repo whose text already matches. The body compare
  makes the common case quiet.
- **A front matter key for the stamp.** Harnesses parse skill front matter, and an unknown key risks a harness rejecting
  the skill. A comment is inert.
- **Warning per file.** Nine skills would print nine lines in every hook. One line per state says the same thing.

## Verification

- **`managed.Inspect`.** Table tests over a temp repo:
  - Every copy equal to the binary is current, whatever the stamps say.
  - An unstamped, differing skill is older.
  - Stamp `v0.4.0` against binary `v0.5.0` is older, and the reverse is newer.
  - A differing body with an equal stamp is edited.
  - A binary of `dev` or `b5d7e92e` with a differing body is differs.
  - A pseudo-version compares as semver.
  - One `gv-` folder missing a shipped skill is missing. No `gv-` folders and no block is absent.
  - A symlinked harness folder is skipped, and a copied one is inspected.
- **Stamp round-trip.** `init`, then `Inspect`, gives current. `good-vibes guide design` output carries no stamp. A
  second `update` reports `unchanged` for every file.
- **`update`.** A repo stamped `v9.0.0` refuses under binary `v0.5.0` and proceeds with `--allow-downgrade`. Differs and
  edited states do not block. The `AGENTS.md` merge still wraps and replaces old unstamped blocks. A matching copy with
  no stamp gains one and reports `updated`; a second update reports `unchanged`.
- **`check`.**
  - A stale repo prints one `managed-older` warning, exits 0, and names `good-vibes update`.
  - `--fast` prints it too.
  - A current repo prints nothing new.
  - A repo with no skills and no block prints nothing.
- **`implement --print`** on a stale repo prints the `note:` line and still prints the plan.
- **End to end.**
  - In this repo, `go run ./cmd/good-vibes update` stamps every copy, and `good-vibes check` is quiet.
  - In a throwaway copy of `testrig` (5 of 9 skills), `good-vibes check` built from this branch reports `missing` and
    `older`. `good-vibes update` clears both.
- `go test ./...`, `golangci-lint run ./...`, `good-vibes docs lint`.

## Risks

- **Every repo warns once after the first release with stamps.** Their copies are unstamped and differ, so all of them
  report `older` until someone runs `update`. That is the point, and it is one warning line.
- **A stamp-only diff on every update.** A new release with unchanged skill text still rewrites the stamp line, so
  `update` touches nine files with one-line diffs. Write a new stamp when the body changes, the copy is missing, or a
  matching copy has no stamp. An existing stamp stays on an unchanged body, so a release never rewrites all nine files
  just to record its version.
- **Teams on mixed binaries.** Two people on different releases can flip a repo's copies back and forth. The `newer`
  refusal stops the downgrade half of that loop.
- **A harness that rejects HTML comments in skills.** None of the supported harnesses do today. The harness adapter
  tests that load repo skills would catch it.

## TODO

### Phase 1: Stamp the copies good-vibes writes

Complexity: medium (a new package over init and update, with version ordering across release, pseudo-version, and
commit-hash builds)

Risk: low (files good-vibes already owns; table tests cover every state, and `update` tests cover the rewrite)

- [x] Add `internal/managed` with `Copies`, `Stamp`, and `Inspect`. Have `init` and `update` write stamped skills and a
      stamped `AGENTS.md` notice, restamping only when the body changes. Docs: add the **Managed copy** term to
      `GLOSSARY.md`, and describe the stamp in `docs/guides/agent-access.md`.
- [x] Make `update` refuse when any copy is newer than the binary, with `--allow-downgrade` to override. Docs: update
      the `update` entry in `docs/reference/commands.md` and the "Update an existing repo" section of
      `docs/guides/getting-started.md`.

### Phase 2: Report drift in check and implement

Complexity: low (one more finding source in check and one stderr note in implement, both reading `Inspect`)

Risk: low (warnings only; check and implement CLI tests cover stale, current, and guide-only repos)

- [x] Add `check.Options.Version` and `check.Managed`, run it in both `check` paths including `--fast`, and print one
      `managed-*` warning per state. Docs: update the `check` entry in `docs/reference/commands.md` and the hooks
      section of `docs/guides/git-hooks.md`.
- [x] Print the same lines as `note:` from `implement` before the plan or start screen. Run `update` in this repo so its
      copies are stamped. Docs: update `docs/concepts/implement-sessions.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
