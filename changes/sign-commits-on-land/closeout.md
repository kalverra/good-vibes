# Close-out

## Consequences

- **Easier:** Users can check commit signature status (`signed` or `unsigned`) and sign all commits on the run branch directly from the landing screen before merging or switching, instead of picking `keep`, exiting `implement`, running `good-vibes sign`, and landing by hand. Changing commit grouping (`p`) after signing preserves signatures.
- **Harder:** Signing suspends Bubble Tea's alt-screen and raw mode via `tea.Exec` so `gpg` (`pinentry`) or SSH passphrase prompts can use the terminal, even when signing is non-interactive. Signing an `unsigned` run also removes the run worktree before replaying so `git update-ref` can update the checked-out branch.
- **What we would revisit:** `landSession.canSign()` only checks `implement.commit` mode and checkpoint presence, so `opts.Sign` stays non-nil after signing and the TUI must gate on `!m.signed`. We would also revisit whether to allow changing grouping on the signing confirmation screen instead of requiring `p` before `s`.

## Alternatives considered

- **Keep signing as a standalone post-run command (`good-vibes sign`):** Rejected because it forces extra CLI round trips after `implement` exits and makes it easy to accidentally merge unsigned commits from the landing screen.
- **Run `opts.Sign` in a plain goroutine instead of `tea.Exec`:** Rejected because `git commit-tree -S` can invoke interactive `gpg` or `ssh-keygen` passphrase prompts on the TTY, which conflict with Bubble Tea holding raw mode on `stdin`.

## Implementation notes

- `opts.Sign` remains non-nil after a successful signing; `landModel` must gate the `Sign every commit` option on `!m.signed` rather than `opts.Sign != nil`.
- In the recovery view (`m.problem != nil`), `s` remains bound to `LandStash`, so signing is only offered in the ready view.
- `go test` cannot drive `tea.Exec` end-to-end. The TUI tests call `signRequest().Run()` and feed `signDoneMsg` into `Update`, so regressions in Bubble Tea's `tea.Exec` callback wiring are not covered by unit tests.
- CLI signing tests check for a `gpgsig` commit header rather than verifying cryptographic trust (no `gpg.ssh.allowedSignersFile` is configured), and skip when `ssh-keygen` is missing.
- `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` are at or near their line-count budgets (`good-vibes docs lint`), leaving little room for future additions without trimming nearby prose.

## Follow-ups

None.
