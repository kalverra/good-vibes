---
slug: release-signing
run: 20261208-004241-release-signing
outcome: done
generated: 2026-12-08T00:49:46Z
---

# Run summary: release-signing

## Outcome

- Status: done
- Branch: release-signing
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 2 of 2
- Phases: 1
- Checkpoints: 3
- Duration: 6m46s
- Cost: $0.77
- Fresh input tokens: 162098
- Cache read tokens: 3367861
- Cache write tokens: 123321
- Output tokens: 37744

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1103074 | $0.67 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 2587950 | $0.10 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 3m34s | 53% |
| Worker commands | 24s | 6% |
| Worker other | 1m14s | 18% |
| Gate checks | 1s | 0% |
| Review | 49s | 12% |
| Other | 44s | 11% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go run ./cmd/good-vibes check release-signing` | other | 1 | 6s |
| `goreleaser build --snapshot --clean` | other | 1 | 5s |
| `go run ./cmd/good-vibes docs lint && go run ./cmd/good-vibes docs names && go run ./cmd/good-vibes docs fences && go run ./cmd/good-vibes docs generate --check` | other | 1 | 5s |
| `good-vibes check release-signing` | other | 1 | 4s |
| `for r in sigstore/cosign-installer actions/attest-build-provenance actions/attest` | other | 1 | 1s |

Duplicate work:

- `actionlint`: 1 run, 0s; the gate ran `actionlint` 1 time, 0s.
- `go run ./cmd/good-vibes docs lint`: 1 run, 0s; the gate ran `docs` 1 time, 0s.
## Phases

### Phase 1: Add keyless Cosign signing, GitHub attestations, and mise/verification docs

Tasks:

- [x] Add keyless Cosign signing of `checksums.txt` (`signs:` with `--bundle=${signature}`) to `.goreleaser.yaml`, add `id-token: write`, `attestations: write`, `sigstore/cosign-installer@v3`, and `actions/attest-build-provenance@v2` (covering `dist/*.tar.gz` and `dist/checksums.txt`) to `.github/workflows/release.yml`, grant `id-token: write` and `attestations: write` on `jobs.release` in `.github/workflows/cut-release.yml`, and verify with `goreleaser check`, `goreleaser build --snapshot --clean`, and `actionlint`.
- [x] Update `docs/guides/install.md` to document `mise` prebuilt binary installation (`github:kalverra/good-vibes`) alongside Homebrew and Go plus `gh attestation verify` and `cosign verify-blob` verification steps, and update `docs/runbooks/release.md` to include the signed bundle and attestation verification checks; verify with `good-vibes docs lint` and `rumdl check`.

Phase totals: 3 checkpoints, 5m58s, $0.75, 3522535 input / 33124 output / 3254053 cache read / 123321 cache write tokens

Checkpoints: task-1, task-2, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add keyless Cosign signing of `checksums.txt` (`signs:` with `--bundle=${signature}`)…

- `.goreleaser.yaml` now has a `signs:` block that runs `cosign sign-blob --bundle=${signature}` over
  `artifacts: checksum` and writes `checksums.txt.sigstore.json` as a published asset.
- `.github/workflows/release.yml` grants `id-token: write` and `attestations: write`, installs cosign with
  `sigstore/cosign-installer@v4` before GoReleaser, and attests `dist/*.tar.gz` plus `dist/checksums.txt` with
  `actions/attest-build-provenance@v4`.
- `.github/workflows/cut-release.yml` grants `id-token: write` and `attestations: write` on `jobs.release`, so the
  `workflow_call` path does not lose the OIDC token.
- `goreleaser check`, `goreleaser build --snapshot --clean`, and `actionlint` all pass.

### Task 2: Update `docs/guides/install.md` to document `mise` prebuilt binary installation…

- `docs/guides/install.md` now leads the mise path with `mise use -g github:kalverra/good-vibes`, which installs the
  prebuilt archive and verifies it with mise, and keeps the `go:` backend as the build-from-source option.
- The install guide's "Check your work" section verifies a manual download three ways: `gh attestation verify` per
  archive, `cosign verify-blob --bundle` over `checksums.txt` with the release workflow identity regexp, and
  `shasum -a 256 -c`.
- `docs/runbooks/release.md` names `checksums.txt.sigstore.json` and the build provenance attestations in Purpose, the
  tag-push steps, and Preconditions (the OIDC and attestation permissions shared with `cut-release.yml`).
- The runbook's Verify section adds the cosign bundle check, the per-archive `gh attestation verify` check, a checksum
  check, and the `mise` install check.
- `good-vibes verify docs` and `good-vibes verify markdown` pass; the docs lint reports only its three existing
  warnings. `good-vibes fix` refreshed `docs/llms.txt` to the new install summary.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
