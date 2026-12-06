# Task 1 note

## Done

- Added `--no-notify` to the `hc run` argument list in `coreHost.startWith`, so child agents no longer cause herdr-core to type parent notes into the run terminal.
- Added `envWithout` and a small `hcEnviron` selector; `execHC` now strips `HC_TERMINAL_ID` for `hc send` and `hc wait` while keeping it for `run`, `get`, `read`, `kill`, `rm`, `ls`, `label`, and empty arg lists.
- Added unit tests for the `--no-notify` flag, for `envWithout` removing every matching entry, and for the per-command `HC_TERMINAL_ID` strip/preserve decision.
- Updated the two existing exact-argument `hc run` assertions.

## Deviations

None. The environment decision lives in `hcEnviron` so the send/wait branch is testable without spawning `hc`; `envWithout` keeps the signature the design named.

## Open issues

None.

## Next-phase notes

- `hc run --help` on this machine confirms `--no-notify` is supported.
- Phase 2 owns the reviewer prompt reordering and must leave the Go template fields populated even though the embedded templates stop rendering them.

## Commit

feat(runner): send prompts without hc sender tags

Child agents launched with `--no-notify` no longer queue parent notes into the run terminal, and stripping `HC_TERMINAL_ID` from `hc send`/`hc wait` keeps herdr-core from wrapping pasted prompts in an `<hc from="...">` tag. The tag was per-session noise that broke prompt-prefix cache reuse.
