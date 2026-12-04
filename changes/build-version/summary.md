---
slug: build-version
run: 20261204-141435-build-version
outcome: done
generated: 2026-12-04T14:20:29Z
---

# Run summary: build-version

## Outcome

- Status: done
- Branch: build-version
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 2
- Duration: 3m39s
- Cost: $0.08
- Fresh input tokens: 158254
- Cache read tokens: 2003848
- Cache write tokens: 0
- Output tokens: 19663

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 2181765 | $0.08 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 2m5s | 57% |
| Worker commands | 10s | 5% |
| Worker other | 44s | 20% |
| Gate checks | 40s | 18% |
| Other | 1s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go run ./cmd/good-vibes docs for cmd/good-vibes/main.go` | other | 1 | 2s |
| `go run ./cmd/good-vibes verify --exec -- golangci-lint run ./cmd/... ./internal/config/...` | other | 1 | 2s |
| `d=$(mktemp -d)` | other | 1 | 2s |
| `tmpbin=$(mktemp -d) && GOBIN="$tmpbin" go install ./cmd/good-vibes && "$tmpbin/good-vibes" --version && rm -rf "$tmpbin"` | other | 1 | 1s |
| `gofmt -l ./cmd ./internal/config` | lint | 1 | 1s |

Duplicate work:

- `go run ./cmd/good-vibes docs lint`: 2 runs, 1s; the gate ran `docs` 2 times, 0s.
## Phases

### Phase 1: Resolve the version from build info

Tasks:

- [x] Add `resolveVersion` in `cmd/good-vibes/main.go` with the ldflags, module version, VCS revision, `dev` order, call it once in `main` for both `cli.App.Version` and `fang.WithVersion`, and table-test every branch in `cmd/good-vibes/main_test.go`. Add the pseudo-version and `dev-<hash>` cases to the `RequireVersion` table test in `internal/config/config_test.go`.
- [x] Drop `-ldflags` from the `install:local` task in `mise.toml` so local installs carry Go's pseudo-version, and update `docs/guides/install.md` ("Check your work": `go install @tag` prints the tag, a checkout build prints a pseudo-version with its commit, `dev` only without VCS), `docs/reference/commands.md` (`--version` line), and the Pinning section of `docs/reference/config.md` (which builds the guard skips and that local builds are now checked), and add a `go install ...@<tag>` check to the verify list in `docs/runbooks/release.md`.

Phase totals: 2 checkpoints, 3m5s, $0.08, 2061380 input / 17177 output / 1913226 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `resolveVersion` in `cmd/good-vibes/main.go` with the ldflags, module version, VCS revision, `dev` order, call it once in `main` for both `cli.App.Version` and `fang.WithVersion`, and table-test every branch in `cmd/good-vibes/main_test.go`. Add the pseudo-version and `dev-<hash>` cases to the `RequireVersion` table test in `internal/config/config_test.go`.

- Added `resolveVersion(stamped, info, ok)` in `cmd/good-vibes/main.go`. The ldflags value wins; otherwise it reads
  `Main.Version`, then the 12-char `vcs.revision` as `dev-<hash>` (with `-dirty` when `vcs.modified` is true), then
  `dev`.
- `main` calls `debug.ReadBuildInfo` once and passes the resolved string to both `cli.App.Version` and
  `fang.WithVersion`.
- Table test `TestResolveVersion` in `cmd/good-vibes/main_test.go` covers every branch in the design's verification
  list: ldflags, unreadable build info, tag, pseudo-version, `+dirty`, `(devel)` with and without a revision, a short
  revision, a modified tree, and an empty `Main.Version`.
- Added `RequireVersion` cases in `internal/config/config_test.go`: a pseudo-version above the minimum passes, a
  `dev-<hash>` value is skipped, and a pseudo-version with an older base fails.

### Task 2: Drop `-ldflags` from the `install:local` task in `mise.toml` so local installs carry Go's pseudo-version, and update `docs/guides/install.md` ("Check your work": `go install @tag` prints the tag, a checkout build prints a pseudo-version with its commit, `dev` only without VCS), `docs/reference/commands.md` (`--version` line), and the Pinning section of `docs/reference/config.md` (which builds the guard skips and that local builds are now checked), and add a `go install ...@<tag>` check to the verify list in `docs/runbooks/release.md`.

- Dropped `-ldflags` from the `install:local` task in `mise.toml`, so `mise run install:local` takes Go's own version
  stamp. Verified with a temp `GOBIN`: `go install ./cmd/good-vibes` reports
  `v0.0.0-20261204022022-4884d2d6bb74+dirty`.
- Rewrote "Check your work" in `docs/guides/install.md` to name what each path prints: a GoReleaser tag without `v`, the
  `go install @<tag>` tag verbatim, a checkout pseudo-version with its commit and `+dirty`, and `dev` only when Go
  cannot stamp a version.
- Updated the `--version` line in `docs/reference/commands.md` to describe the resolved version instead of the release
  stamp.
- Expanded the Pinning section of `docs/reference/config.md` to say that local builds are checked and that `dev` and
  `dev-<hash>` are skipped because they are not valid semver.
- Added a `go install ...@<tag>` check to the Verify list in `docs/runbooks/release.md`, and corrected the stale
  `RequireVersion` comment in `internal/config/config.go` that said local builds are unversioned.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
