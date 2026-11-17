# Design: Guide agents to write focused project config

## Context

`internal/templates` discovers embedded skills by walking the embedded skill folders. No registry maps the five
lifecycle steps one by one: `init`, harness linking, `guide`, legacy migration, and user-level stubs all consume
`SkillNames()`. Adding a skill therefore reaches every distribution surface automatically, but hardcoded skill counts
and expected names in template and CLI tests must move with it.

The starter config is `internal/templates/files/config.toml`, with a tested golden copy. Its active defaults are small,
but its commented gate examples prescribe Go tools before the agent examines a repository. Configuration reference
material and getting-started docs also point people to those examples. The configuration schema and verify gate already
provide all needed behavior; this change supplies guidance, not new settings or execution rules.

## Approach

Add `skills/configure/SKILL.md` with the harness-facing name `gv-configure`. Its description explicitly triggers on
good-vibes setup, project config editing, and choosing verify or final-gate checks. Its body uses this procedure:

```mermaid
flowchart TD
  READ[Read project config and merged origins] --> INSPECT[Inspect manifests, scripts, tools, and CI]
  INSPECT --> EVIDENCE{Commands and ownership clear?}
  EVIDENCE -->|no| ASK[Ask the person or report the unknown]
  EVIDENCE -->|yes| WRITE[Write minimal project overrides]
  WRITE --> FAST[Fast per-turn verify checks]
  WRITE --> FINAL[Slow or thorough final-gate checks]
  FAST --> VALIDATE[config show and verify]
  FINAL --> VALIDATE
  VALIDATE -->|failure| FIX[Fix config and rerun]
  VALIDATE -->|pass| REPORT[Report settings and checks]
```

The skill's contract is specific:

1. Read the existing project file and `good-vibes config show --origin`. Preserve unrelated settings and comments, edit
   only project config, and do not flatten user, local, environment, or profile layers into it.
2. Discover actual commands from manifests, lockfiles, scripts, tool config, and CI. Do not assume a language or blindly
   copy starter or reference examples. Active `run` values must be executable project commands, not placeholders.
3. Write only intentional overrides. Keep repeated worker turns fast and deterministic; put broad suites, race checks,
   expensive builds, and other slow work in the final gate. Do not enable an empty or redundant gate by default.
4. Give every check a unique name and full `run`. Add `quick` only when there is a useful fast form for the worker; it
   is guidance and may contain a location the worker adapts, but must otherwise be a real command. Add `paths` only when
   they can state the real dependency boundary, including all inputs, outputs, config, and fixtures. Empty or omitted
   paths mean always run, not a guessed filter.
5. Set `fix = true` on every check that may write, keep fixers ordered before readers, and verify that its paths cover
   everything it reads or writes. Do not mark a read-only check as a fixer.
6. Validate loading with `good-vibes config show`, then run `good-vibes verify` for per-turn checks. Exercise final-only
   commands directly or with `good-vibes verify --exec` when appropriate. Never report a command as tested when it was
   not run, and leave real project failures visible instead of weakening a check to make it pass.

Replace the starter's long Go example with a short comment directing agents to `gv-configure` and readers to the config
reference. Keep its existing active starter settings. Refresh the checked-in config golden; do not rewrite this repo's
own hand-maintained project config.

No new command or flow step is needed. `good-vibes guide configure` and `guide gv-configure` work through the existing
skill lookup. The managed five-step lifecycle text remains unchanged.

## Verification

- Assert skill discovery includes `configure` with the prefixed name and a nonempty trigger description; generic guide,
  prefix, front-matter, repository override, and stub tests must cover it alongside the existing skills.
- Update init, harness-link, migration, and user-level stub expectations for the additional distributed skill. Confirm a
  fresh init creates and links `gv-configure` without adding it to the lifecycle instructions.
- Add focused content assertions for repository inspection, preservation of existing config, minimal overrides, per-turn
  versus final checks, complete fixer paths, and validation commands. Avoid asserting the whole prose.
- Render the starter config and config golden; verify it no longer contains the commented Go toolchain commands and does
  point at `gv-configure` and the reference.
- Run `go test ./...`, `golangci-lint run ./...`, template golden/lint checks, `good-vibes docs lint`, and
  `good-vibes check configure-skill`.

## Risks

Automatic discovery can silently widen user-level installs and migration loops; the count and end-to-end distribution
tests make that visible and intended. Content-only tests cannot prove an agent chooses good project commands, so the
skill must require evidence and validation rather than matching a particular language. Removing examples without leaving
a pointer would make setup less discoverable; starter, guide, and getting-started checks cover the new route.

## TODO

Effort: easy (mostly one instruction document and template guidance, using existing discovery and distribution seams)

### Phase 1: Add focused configuration guidance

- [x] Add the `gv-configure` skill with repository inspection, focused TOML, gate selection, check ownership, and
  validation guidance; replace the Go-specific starter example with its pointer and update discovery, golden, init,
  guide, linking, migration, and user-stub tests.
- [x] Docs: update `docs/reference/config.md`, `docs/guides/getting-started.md`, and any agent-access wording that lists
  distributed skills, refresh generated indexes, and run the full checks.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
