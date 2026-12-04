# Design: Report the real version from every install

## Context

The version lives in one place: `var version = "dev"` in `cmd/good-vibes/main.go`. `main` passes it to `cli.App.Version`
and to `fang.WithVersion`, so `--version` and the `min_version` guard already read the same string. Nothing else in the
module knows how the binary was built.

Three install paths set that string today:

| Path                           | How it sets `version`                                  | Result today                   |
| ------------------------------ | ------------------------------------------------------ | ------------------------------ |
| GoReleaser                     | `-X main.version={{ .Version }}`                       | `0.2.0` (no `v`)               |
| `go install ...@v0.2.0`        | nothing                                                | `dev`                          |
| `mise run install:local`       | `-X main.version=$(git describe --tags --always --dirty)` | `v0.2.0-3-gabc1234-dirty` or a bare hash |

`config.Config.RequireVersion(have)` in `internal/config/config.go` adds a `v`, and returns nil when `have` is not valid
semver. So `dev` and a bare hash always pass the guard.

Go stamps build info into every binary it builds from a module. `runtime/debug.ReadBuildInfo` returns it:

- `Main.Version` is the module version. `go install pkg@v0.2.0` and `go get -tool` record the tag. Since Go 1.24, a
  `go build` or `go install ./...` inside a git checkout records a pseudo-version such as
  `v0.2.1-0.20261201195411-bb781e028b5b`, with `+dirty` when the tree has changes. It is `(devel)` when Go has no
  version to record, for example `-buildvcs=false` or a tree without VCS.
- `Settings` holds `vcs.revision` and `vcs.modified` when Go stamped VCS data.

The repo has no tags yet, so a local install records `v0.0.0-<time>-<hash>` today.

One existing bug sits next to this change. `git describe` output like `v0.2.0-3-gabc1234` is valid semver, but as a
pre-release it sorts *below* `v0.2.0`. A local build three commits past a release fails `min_version = "0.2.0"`. Go's
pseudo-version `v0.2.1-0.<time>-<hash>` sorts above `v0.2.0`, which is the right answer.

## Approach

Resolve the version once in `main`, before anything reads it. Keep the ldflags value when it is set. Otherwise read
build info in a fixed order.

```mermaid
flowchart TD
  START[main starts] --> LD{version var != dev?}
  LD -->|yes: GoReleaser| USE[use it]
  LD -->|no| BI{ReadBuildInfo ok?}
  BI -->|no| DEV[dev]
  BI -->|yes| MV{Main.Version set and not devel?}
  MV -->|yes: tag or pseudo-version| USE
  MV -->|no| REV{vcs.revision set?}
  REV -->|yes| HASH["dev-<12-char revision>, plus -dirty when vcs.modified"]
  REV -->|no| DEV
  USE --> APP[cli.App.Version and fang.WithVersion]
  HASH --> APP
  DEV --> APP
```

The resolver is a pure function in `cmd/good-vibes`, so a table test covers every branch without building a binary:

```go
// resolveVersion picks the version to print. stamped is the ldflags value.
func resolveVersion(stamped string, info *debug.BuildInfo, ok bool) string
```

`main` calls `debug.ReadBuildInfo()` once and passes the result in. `version` keeps its `dev` default so the ldflags
contract with GoReleaser does not change.

The VCS fallback reads `dev-<hash>` on purpose. `RequireVersion` turns it into `vdev-...`, which is not valid semver, so
the guard skips it the same way it skips `dev` today. A bare hash such as `abc1234` would also be skipped, but `dev-`
tells a reader the build is not a release.

`mise run install:local` drops its `-ldflags` flag. Go's own stamp then gives a pseudo-version that carries the commit
hash, marks a dirty tree with `+dirty`, and sorts correctly against `min_version`. This fixes the `git describe`
ordering bug above with no new code.

```mermaid
sequenceDiagram
  participant U as user
  participant G as go toolchain
  participant B as binary
  participant C as config.RequireVersion
  U->>G: go install ...@v0.2.0
  G->>B: build info Main.Version = v0.2.0
  U->>B: good-vibes status
  B->>B: resolveVersion("dev", info, true) = v0.2.0
  B->>C: RequireVersion("v0.2.0")
  C-->>B: nil or "older than min_version"
```

**Rejected options.**

- *Strip the `v` so every path prints `0.2.0` like GoReleaser.* The proposal asks the binary to print the tag, and
  `RequireVersion` already ignores the `v`. Normalizing would also rewrite pseudo-versions into a form Go tooling does
  not use. Keep Go's form verbatim.
- *Keep `git describe` in `install:local`.* It sorts wrong against `min_version` and duplicates what Go already stamps.
- *Move the resolver into an `internal/` package.* Only `main` reads build info, and `release-cadence` will read the
  resolved string from `cli.App.Version`. A package adds a seam with one caller.

## Verification

- Table test for `resolveVersion`: ldflags set wins over build info; `ok=false` gives `dev`; `Main.Version` tag gives
  the tag; pseudo-version and `+dirty` pass through; `(devel)` with `vcs.revision` gives `dev-<12 chars>`; a short
  revision is not sliced past its length; `vcs.modified=true` adds `-dirty`; `(devel)` and no revision gives `dev`; an
  empty `Main.Version` acts like `(devel)`.
- Add a `RequireVersion` case each for a pseudo-version above the minimum (passes), a `dev-<hash>` value (skipped), and
  a pseudo-version of an older base (fails).
- End to end, in a temp `GOBIN`: `go install ./cmd/good-vibes` then `good-vibes --version` prints a `v0.0.0-...-<hash>`
  pseudo-version; `go build -buildvcs=false` prints `dev`; `mise run install:local` prints the pseudo-version.
- `goreleaser build --snapshot --clean` still prints the GoReleaser version, proving ldflags still win.
- After the first tag ships, `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>` prints that tag. This
  needs a published tag, so it is a release-runbook check, not a test.
- `go test ./...`, `golangci-lint run`, `good-vibes docs lint`.

## Risks

- **A local build now fails `min_version` where `dev` used to pass.** A checkout behind the pinned version gets a
  pseudo-version older than the pin and refuses to run. That is the guard working, but it can surprise a contributor.
  The error already names the version and says to upgrade. The docs say so too.
- **Pseudo-versions before the first tag are `v0.0.0-...`.** Any repo pinning `min_version` rejects them until a tag
  exists. No repo pins today, and `release-cadence` writes the pin only after releases exist.
- **Go changes its VCS stamping.** The resolver reads only documented fields and falls back to `dev`, so the worst case
  is today's behavior.
- **Bug reports quote two forms**, `0.2.0` from GoReleaser and `v0.2.0` from `go install`. Both name the same tag, and
  `RequireVersion` treats them the same.

## TODO

### Phase 1: Resolve the version from build info

Complexity: low (one pure function in one file, a standard Go pattern with a clear fallback order)

Risk: low (only the printed version and the min_version input change; table tests cover every branch and ldflags still
win for releases)

- [x] Add `resolveVersion` in `cmd/good-vibes/main.go` with the ldflags, module version, VCS revision, `dev` order, call
  it once in `main` for both `cli.App.Version` and `fang.WithVersion`, and table-test every branch in
  `cmd/good-vibes/main_test.go`. Add the pseudo-version and `dev-<hash>` cases to the `RequireVersion` table test in
  `internal/config/config_test.go`.
- [x] Drop `-ldflags` from the `install:local` task in `mise.toml` so local installs carry Go's pseudo-version, and
      update `docs/guides/install.md` ("Check your work": `go install @tag` prints the tag, a checkout build prints a
      pseudo-version with its commit, `dev` only without VCS), `docs/reference/commands.md` (`--version` line), and the
      Pinning section of `docs/reference/config.md` (which builds the guard skips and that local builds are now
      checked), and add a `go install ...@<tag>` check to the verify list in `docs/runbooks/release.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
