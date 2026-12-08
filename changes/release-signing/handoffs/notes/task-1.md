# Task 1 note

## Done

- `.goreleaser.yaml` now has a `signs:` block that runs `cosign sign-blob --bundle=${signature}` over
  `artifacts: checksum` and writes `checksums.txt.sigstore.json` as a published asset.
- `.github/workflows/release.yml` grants `id-token: write` and `attestations: write`, installs cosign with
  `sigstore/cosign-installer@v4` before GoReleaser, and attests `dist/*.tar.gz` plus `dist/checksums.txt` with
  `actions/attest-build-provenance@v4`.
- `.github/workflows/cut-release.yml` grants `id-token: write` and `attestations: write` on `jobs.release`, so the
  `workflow_call` path does not lose the OIDC token.
- `goreleaser check`, `goreleaser build --snapshot --clean`, and `actionlint` all pass.

## Deviations

The design names `sigstore/cosign-installer@v3` and `actions/attest-build-provenance@v2`. Both are stale: the current
majors are cosign-installer v4 and attest-build-provenance v4, and every other action in this repo tracks the latest
major (checkout@v7, setup-go@v7, goreleaser-action@v7). Used v4 for both. The v4 attest action takes the same
`subject-path` input and accepts a newline-delimited list, so the two paths go in one step.

cosign v3 (what v4 of the installer ships) only emits signatures through `--bundle`, which the config already uses;
there is no separate `.sig`/`.pem` output anymore, matching the single-file design.

## Open issues

- None of this can be exercised until a real tagged release runs: keyless signing needs a GitHub OIDC token and network
  access to Fulcio/Rekor.
- The attestation action can also consume `dist/checksums.txt` via `subject-checksums`, which would skip per-file glob
  expansion. Left the explicit glob list because the design asks for the archives and the checksum file as subjects.

## Next-phase notes

- `cosign verify-blob` in cosign v3 requires `--bundle`; `--signature`/`--certificate` are gone. Task 2's docs should
  pass `--bundle checksums.txt.sigstore.json` with `--certificate-identity-regexp` and `--certificate-oidc-issuer`.
- The release asset is named `checksums.txt.sigstore.json` (no `.sig` or `.pem` alongside it).
- `gh attestation verify <archive> --repo kalverra/good-vibes` works per file, so say "run it once per downloaded
  archive" rather than implying one call covers all four.

## Commit

build(release): sign checksums with keyless cosign

Downloads could not be traced to the workflow that built them, so a tampered
archive looked identical to a real one. Signing the checksum file covers every
archive through its hash, and build provenance attestations tie each asset to
the release run.
