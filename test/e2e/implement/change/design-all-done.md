# Design: E2E smoke change

## Context

This variant has every task ticked. `implement` should refuse to start and say all tasks are done.

## Approach

Same fixture as `design.md`, with both lanes complete.

## Verification

Check scratch file creation and reads under `tmp/e2e`.

## Risks

- None. This file is only installed by `reset.sh done`.

## TODO

### Phase 1: Write a scratch file

Parallel: scratch

- [x] Create `tmp/e2e/hello.txt` with the single line `hello from good-vibes`
- [x] Read `tmp/e2e/hello.txt` back and confirm the line matches
- [x] Docs: none (E2E fixture; no product behavior changes)

### Phase 2: Write a second scratch file

Parallel: scratch

- [x] Create `tmp/e2e/second.txt` with the single line `second lane reached`
- [x] Read `tmp/e2e/second.txt` back and confirm the line matches
- [x] Docs: none (E2E fixture; no product behavior changes)
