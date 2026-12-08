# Final fix note

## Done

- `.github/workflows/release.yml` now ends after `dist/checksums.txt` with a single newline; the trailing blank line the
  attestation step left is gone.
- `docs/runbooks/release.md` Verify now keeps one bullet for the download checks that links to the install guide's
  "Check your work" section and names what must pass: the Cosign signature over `checksums.txt`,
  one build provenance attestation per archive, and the `shasum` comparison.
- The runbook no longer repeats the `cosign verify-blob` command, its identity regexp and OIDC issuer, the per-archive
  `gh attestation verify` command, the `shasum` command, or mise's own explanation of what it verifies. The release-page
  asset list stays, the release body check stays, and `mise use -g github:kalverra/good-vibes` stays as one short line.
- The install guide still owns the only copy of the commands. The runbook says to update them there and in `release.yml`
  together, so the identity regexp cannot drift between the two docs.

## Checks

- `good-vibes docs lint` passes with its three existing warnings (short summary, missing generated region, area cap).
- `good-vibes docs names`, `good-vibes docs fences`, `good-vibes docs generate --check`, and `actionlint` pass.

## Commit

docs(release): dedupe verification steps

The install guide and the release runbook carried byte-identical cosign, attestation, and checksum commands, so a
workflow identity change meant editing both and hoping nobody missed one. The runbook now points at the install guide
for the commands and states only what must pass, and the release workflow ends with one newline.
