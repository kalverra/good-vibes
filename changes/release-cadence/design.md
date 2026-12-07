# Design: A steady, safe release cadence

## Key decisions

**Approach:** Add a PR-time release config check, a scheduled and dispatchable cut workflow that calls the existing
release workflow, a tested `tools/nexttag`, a breaking-change policy, `min_version` written from the real version by
`init`, and a cached upgrade notice. Calling `release.yml` directly beats a personal access token or a copied release
step, and needs no second secret.

**Touches:** `.github/workflows`, `.goreleaser.yaml`, a new `tools/nexttag`, version checks in `internal/config`, the
config template, a new `internal/upgrade` package, `cli` hooks, and the release runbook. The existing tag-push release
path and every command's output must keep working.

**Done when:** A `dry_run` dispatch prints the next tag and pushes nothing, the first real cut publishes a release with
ADR notes and a cask commit, and a range holding a breaking ADR refuses a scheduled patch cut.

## Context

Release plumbing today:

- `.github/workflows/release.yml` runs GoReleaser on a pushed `v*` tag. `release-notes-from-adrs` (a dependency) changes
  its body to pass `good-vibes release notes` output as the release notes. This change only adds a trigger and the tag
  input around that step.
- `.goreleaser.yaml` builds darwin and linux for amd64 and arm64, stamps `main.version`, and pushes a cask to
  `kalverra/homebrew-tap` with `HOMEBREW_TAP_GITHUB_TOKEN`. Nothing checks it outside a release.
- `test.yml` and `lint.yml` run on every PR and on push to `main`. No tag exists yet.
- `config.Config.RequireVersion` (in `internal/config/config.go`) fails a command when the binary is older than
  `min_version`, and passes any non-semver version such as `dev`. `cli.loadFrom` calls it on every config load.
- `good-vibes init` renders `internal/templates/files/config.toml` with an empty `templates.Data`. The template ships
  `# min_version = "0.1.0"` commented out.
- `build-version` (a dependency) makes `cli.App.Version` a real tag for `go install` builds, a VCS-based value for local
  builds, and `dev` only as a last resort.
- `internal/pricing` and `internal/discover` already hold the pattern for a cached, timed network read under
  `os.UserCacheDir()/good-vibes/`. `cli` already answers "is this a terminal" with `isTerminal` and `isTerminalReader`.
- `cli.App.Environ` is nil for library and test callers, and `herdr` uses that to stay silent outside the real binary.

```mermaid
flowchart LR
  TAG[person pushes v* tag] --> REL[release.yml]
  REL --> GR[GoReleaser + ADR notes]
  GR --> GH[GitHub release]
  GR --> TAP[homebrew-tap cask]
  INIT[init] -->|commented out| MV[min_version]
  MV --> RV[RequireVersion on every load]
```

Constraint: a tag pushed with `GITHUB_TOKEN` does not start other workflows. A scheduled job that pushes a tag cannot
rely on the `push: tags` trigger in `release.yml`.

## Approach

### Release workflows

Three workflow changes, one seam each.

```mermaid
flowchart TD
  PR[pull request or push to main] --> RC[release-check.yml: goreleaser check, snapshot build]:::new
  CRON[schedule: weekly] --> CUT[cut-release.yml]:::new
  DISP[workflow_dispatch: bump, dry_run] --> CUT
  CUT --> NEXT[go run ./tools/nexttag]:::new
  NEXT -->|no commits since last tag| SKIP[exit, no release]
  NEXT -->|tag| GREEN{test, lint, release-check green on HEAD?}
  GREEN -->|no| STOP[skip on schedule, fail on dispatch]
  GREEN -->|yes, dry_run| DRY[print tag only]
  GREEN -->|yes| PUSH[push annotated tag with GITHUB_TOKEN]
  PUSH --> CALL[job: uses ./.github/workflows/release.yml with tag]
  HAND[person pushes v* tag] --> RELY[release.yml]
  CALL --> RELY
  RELY --> GR[GoReleaser + ADR notes]
  classDef new stroke-width:3px
```

- **`release-check.yml`** runs on `pull_request` and push to `main`, with no path filter, since a Go change can break
  the build. It runs `goreleaser check`, then `goreleaser build --snapshot --clean`. It never needs a secret.
- **`release.yml`** gains `workflow_call` with one required `tag` input. Checkout uses
  `ref: ${{ inputs.tag || github.ref }}`, and GoReleaser gets
  `GORELEASER_CURRENT_TAG: ${{ inputs.tag || github.ref_name }}`, so both triggers release the same way. The notes step
  from `release-notes-from-adrs` reads the same tag value. A person pushing a tag still starts it through `push: tags`.
- **`cut-release.yml`** runs on `schedule` (weekly, Tuesday 14:00 UTC) and `workflow_dispatch` with `bump`
  (`patch|minor`, default `patch`) and `dry_run` (default `false`). Permissions: `contents: write`, `actions: read`.
  `concurrency: release` keeps two cuts from racing. Job `tag` checks out `main` with full history, runs `nexttag`,
  gates on CI, and pushes the tag. Job `release` runs only when `tag` produced a tag, calls `release.yml` with
  `secrets: inherit`, and inherits the caller's `contents: write`.

Calling `release.yml` directly beats the alternatives. A personal access token or GitHub App token to push the tag would
add a second secret and a second actor. Running GoReleaser inside `cut-release.yml` would copy the release steps that
`release-notes-from-adrs` owns.

The CI gate reads `gh run list --commit <sha> --workflow <file> --json status,conclusion` for `test.yml`, `lint.yml`,
and `release-check.yml`, and passes only when the latest run of each is `completed` and `success`. A pending run counts
as not green: the schedule skips with a notice and tries again next week, and a dispatch fails so the person knows.

### `tools/nexttag`

The version math is code with tests, not shell. It follows the `tools/docgen` pattern: a repo-only Go command.

```go
// next returns the tag to cut, or "" when HEAD is the last tag.
func next(tags []string, commitsSince int, bump string) (string, error)
```

```mermaid
stateDiagram-v2
  [*] --> ReadTags: git tag --list v* --merged HEAD
  ReadTags --> First: no semver release tag
  ReadTags --> Count: latest = highest semver, no prerelease
  First --> Emit: v0.1.0
  Count --> Nothing: git rev-list latest..HEAD is 0
  Count --> Bump: commits since > 0
  Bump --> Emit: patch: v0.X.Y+1, minor: v0.X+1.0
  Nothing --> [*]: prints nothing, exit 0
  Emit --> [*]: prints tag
```

It reads git through `os/exec`, sorts with `golang.org/x/mod/semver`, ignores prerelease and malformed tags, and refuses
a `major` bump: a 1.0 promise is a non-goal.

### Breaking-change policy

The policy lives in two places, one sentence apart from the proposal's flag:

- `docs/runbooks/release.md` gets a **Breaking changes** section: a change marked `breaking` (the field from
  `release-notes-from-adrs`) ships in a manual `minor` dispatch, not a scheduled patch; its notes say whether
  `good-vibes update` migrates it or list the manual steps; and the release raises this repo's own `min_version`.
- `AGENTS.md`, outside the managed block, keeps "break compatibility freely" and adds: mark the proposal `breaking`, and
  give `update` the migration or the notes the manual steps.

The scheduled cut cannot tell patch from minor on its own. It stays `patch`. A breaking ADR in a scheduled range would
mislabel the release, so `cut-release.yml` runs `good-vibes release notes` for the range and fails when the output has a
Breaking section, telling the person to dispatch a `minor` instead.

### `min_version` from init

```mermaid
flowchart LR
  V[cli.App.Version] --> RVF["config.ReleaseVersion(v)"]:::new
  RVF -->|v0.4.2| FLOOR["0.4.0: minor floor"]
  RVF -->|dev, pseudo, dirty| NONE[none]
  FLOOR --> TPL["config.toml template: min_version = 0.4.0"]
  NONE --> TPLC["config.toml template: commented example"]
  classDef new stroke-width:3px
```

- `config.ReleaseVersion(have string) (string, bool)` returns the `vX.Y.Z` form only for a clean release: valid semver,
  no prerelease, no build metadata. It is the one rule for "is this a release build", shared by init and the upgrade
  notice. `RequireVersion` keeps its own looser rule (any valid semver).
- `templates.Data` gains `MinVersion string`. The template writes `min_version = "{{ .MinVersion }}"` when it is set,
  and the current commented line otherwise.
- `runInit` passes the minor floor `X.Y.0`, not the exact patch. Pre-1.0 a minor bump is the breaking boundary, so a
  teammate one patch behind still works, and one on an older minor fails fast.
- `RequireVersion`'s error names the file and the fix:
  `this repo needs good-vibes 0.4.0 or newer (min_version in good-vibes.toml); you have 0.3.2. Upgrade good-vibes, then run good-vibes update.`

### Upgrade notice

A new leaf package `internal/upgrade` owns the cached read of the latest release, following `internal/pricing`.

```go
type Options struct {
    CachePath string        // "" uses os.UserCacheDir()/good-vibes/upgrade.json
    URL       string        // "" uses the GitHub latest-release API for kalverra/good-vibes
    Client    *http.Client
    Now       func() time.Time
    Timeout   time.Duration // 0 uses 2s
}

// Cached returns the last known latest tag and whether a refresh is due (24h).
func Cached(opts Options) (latest string, due bool)
// Refresh fetches the latest tag and writes the cache, recording the attempt even on failure.
func Refresh(ctx context.Context, opts Options) (string, error)
// Notify reports whether a notice is due today and records that it was shown.
func Notify(current, latest string, opts Options) bool
```

The cache file holds `checked_at`, `latest`, and `notified_at`. A failed fetch still sets `checked_at`, so an offline
laptop tries once a day, not once a command.

`cli` decides when to ask, through root `PersistentPreRun` and `PersistentPostRun`:

```mermaid
sequenceDiagram
  participant Root as cli root
  participant Up as upgrade
  participant GH as GitHub API
  Root->>Root: PreRun: eligible?
  Note right of Root: real binary (Environ set), stdout and stderr terminals,<br/>no CI or GITHUB_ACTIONS env, upgrade_notice true,<br/>ReleaseVersion(version) ok
  Root->>Up: Cached()
  alt refresh due
    Root-)Up: go Refresh(ctx, 2s timeout)
    Up-)GH: GET releases/latest
  end
  Root->>Root: run the command
  Root->>Root: PostRun: wait at most 300ms for Refresh
  Root->>Up: Notify(current, latest)
  Up-->>Root: true once a day when latest > current
  Root->>Root: print one line to stderr
```

- The notice line: `good-vibes v0.5.0 is out (you have v0.4.2). Upgrade, then run good-vibes update in each repo.`
- `cli.App` gains `Latest func(context.Context) (string, error)` for tests. Nil uses `upgrade.Refresh`. Like `herdr`, a
  nil `Environ` turns the notice off, so library and test callers never touch the network.
- A new top-level config key `upgrade_notice = true` in `internal/config/defaults.toml`.
  `GOOD_VIBES_UPGRADE_NOTICE=false` or the user config turns it off. Eligibility loads config with the normal layers and
  treats a load error as "off", so a broken config never gains a second error.
- Cobra skips `PersistentPostRun` on a failed command, and `--version` and `--help` never reach the hooks. A failed
  command shows no notice, which keeps error output clean.
- Rejected: checking synchronously before the command (adds latency to every first command of the day); a detached
  helper process (hard to test and to make portable); polling the Homebrew tap (misses `go install` users).

## Verification

- `go test ./...`, `go test -race ./...`, `golangci-lint run`, `actionlint`, `rumdl check .`, `good-vibes docs lint`,
  and `good-vibes check release-cadence` pass.
- `tools/nexttag` table tests over temp git repos: no tags gives `v0.1.0`; HEAD at the latest tag prints nothing; patch
  and minor bumps; prerelease and malformed tags ignored; a tag on an unmerged branch ignored; `major` refused.
- `goreleaser check` and `goreleaser build --snapshot --clean` pass locally, and `release-check.yml` passes on the PR
  that adds it.
- Dispatch `cut-release.yml` with `dry_run: true` on `main`: it prints the next tag, pushes nothing, and skips the
  `release` job. Dispatch again with HEAD still at the last tag: it exits with "nothing to release".
- First real cut: dispatch `patch` (or `minor`) without dry run. The tag appears, the `release` job runs through
  `workflow_call`, the GitHub release body is the ADR notes, and the tap gets a cask commit. No second `release.yml` run
  starts from the tag push.
- A range holding an ADR marked `breaking` makes a scheduled or `patch` cut fail with the dispatch-`minor` message.
- `config.ReleaseVersion` table tests: `v0.4.2`, `0.4.2`, `dev`, `v0.0.0-20261201-abc123`, `v0.4.2+dirty`, `""`.
- Init tests: a release-version `App` writes `min_version = "0.4.0"`; a `dev` `App` writes the commented line; `--force`
  rewrites it. A `RequireVersion` test pins the new message.
- Upgrade tests with an `httptest` server and a fixed clock: fresh cache skips the fetch; stale cache fetches once;
  failed fetch records the attempt; notice shows once per day and only when latest is newer; a malformed tag is ignored.
- CLI tests: notice off when `Environ` is nil, when `CI=true`, when stdout is a buffer, when `upgrade_notice=false`, for
  a `dev` version, and after a failed command; a slow injected `Latest` past the 300ms grace adds no notice and no extra
  delay beyond the grace.

## Risks

- **A bad scheduled release reaches every teammate.** The gate needs green `test`, `lint`, and `release-check` on the
  exact SHA, and the PR-time check removes release-config surprises. We would notice through a failed `release` job or a
  bug report; rollback stays in the runbook.
- **The schedule silently stops.** GitHub disables schedules after 60 days without repo activity, and a pending CI run
  skips the week. The skip writes a job summary, and the runbook says to check the last `cut-release` run.
- **Tag protection or rulesets block `GITHUB_TOKEN` from pushing tags.** The `tag` job fails loudly; the fix is a
  ruleset bypass for GitHub Actions, noted in the runbook.
- **`workflow_call` drift.** If `release-notes-from-adrs` reads `github.ref_name` instead of the tag input, a called
  release gets notes for `main`. The dry run cannot catch it; the first real cut shows it in the release body.
- **The notice slows or breaks a command.** The fetch runs in the background with a 2s cap, the wait is bounded at
  300ms, and every failure is swallowed. Tests pin the grace bound.
- **A strict `min_version` locks out teammates.** The minor floor keeps patch-level skew working.

## TODO

### Phase 1: Check the release config on every PR

Complexity: low (one workflow file and a runbook edit that follow existing workflow patterns)

Risk: low (the check only reads the config and builds locally, and actionlint plus the PR's own run verify it)

- [x] Add `.github/workflows/release-check.yml` that runs `goreleaser check` and `goreleaser build --snapshot --clean`
      on every pull request and push to `main`, and update `docs/runbooks/release.md` to say CI now runs step 1 and to
      add `covers` for `.goreleaser.yaml` and `.github/workflows`.

### Phase 2: Cut releases on a schedule and by hand

Parallel: release-and-init

Complexity: medium (joins version math, the CI gate, the breaking check, and a cross-workflow call whose tag must reach
the notes step owned by another change)

Risk: high (a mistake publishes to every teammate's Homebrew, and workflow behavior is only verified by actionlint, a
dry run, and the first real cut)

- [x] Add `tools/nexttag` with table tests over temp git repos, printing the next `v*` tag for `patch` or `minor` and
  nothing when HEAD is already tagged.
- [x] Add `workflow_call` with a `tag` input to `release.yml`, and add `.github/workflows/cut-release.yml` with the
      weekly schedule, the `bump` and `dry_run` dispatch inputs, the CI gate, the breaking-notes check, the tag push,
      and the `release` job that calls `release.yml`.
- [x] Docs: rewrite `docs/runbooks/release.md` around the scheduled and dispatched cut, add its Breaking changes
      section, the `GITHUB_TOKEN` tag note, and the stalled-schedule check, and add the breaking-change rule to
      `AGENTS.md` outside the managed block.

### Phase 3: Write `min_version` from init

Parallel: release-and-init

Complexity: low (a template field, one shared helper, and an error message, each following existing patterns)

Risk: medium (every new repo's config and every version failure message change, though unit tests cover each path)

- [x] Add `config.ReleaseVersion`, pass its minor floor as `templates.Data.MinVersion` from `runInit` into the config
  template, and reword `RequireVersion`'s error to name `good-vibes.toml` and the upgrade-then-`update` fix; update
  `docs/reference/config.md` and `docs/guides/getting-started.md` to say init sets the floor.

### Phase 4: Tell people a newer release exists

Complexity: medium (adds a package with a cache and network seam, plus cobra hooks whose eligibility spans terminals,
env, config, and version)

Risk: medium (it runs on every interactive command, and a bug could slow or clutter output, though httptest and injected
clocks cover the decisions)

- [x] Add `internal/upgrade` with the cached latest-release read, the once-a-day refresh and notice rules, and their
  tests.
- [x] Add the `upgrade_notice` config key, `App.Latest`, and the root pre-run and post-run hooks with the eligibility
  rules and bounded wait, with CLI tests for each silent case.
- [x] Docs: add an Upgrade section to `docs/guides/install.md` that covers `internal/upgrade` and says how to turn the
  notice off, regenerate the config keys table, and add the term "Upgrade notice" to `GLOSSARY.md`.

## Reviews

- [x] Phase 2 review: claude@claude-sonnet-5-5
- [x] Phase 3 review: claude@claude-sonnet-5-5
- [x] Phase 4 review: claude@claude-sonnet-5-5
- [x] Final review: claude@claude-sonnet-5-5
