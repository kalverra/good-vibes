# Task 2 note

## Done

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

## Deviations

None.

## Open issues

- The mise and verification commands cannot run until a signed release exists. `mise use -g github:kalverra/good-vibes`
  should be tried against the first release that ships `checksums.txt` and the attestations.

## Next-phase notes

- mise trusts the GitHub attestation and `checksums.txt`, not `checksums.txt.sigstore.json`. The cosign bundle is for
  people who verify by hand or with cosign; keep publishing it even if mise covers the common path.
- The install guide and runbook use the same identity regexp. If `release.yml` moves or is renamed, both must change,
  and so must the identity in any consumer's verification script.
- `gh attestation verify` checks one file per call, so keep the "once per downloaded archive" wording.

## Commit

docs: document signed releases and mise install

Readers had no way to install a prebuilt binary without a Go toolchain, or to check that a download came from this
repo's release workflow. The install and release docs now show the mise GitHub backend and the attestation and cosign
checks that make those downloads verifiable.
