# Design: E2E smoke change

## Context

This variant has every task ticked. `implement` should refuse to start and say all tasks are done.

## Approach

Same fixture as `design.md`, with both phases complete.

## Verification

Check scratch file creation, edits, and deletion under `tmp/e2e`.

## Risks

- None. This file is only installed by `reset.sh done`.

## TODO

### Phase 1: Write a scratch file

- [x] Create `tmp/e2e/hello.txt` with the single line `hello from good-vibes`
- [x] Read `tmp/e2e/hello.txt` back and confirm the line matches
- [x] Docs: none (E2E fixture; no product behavior changes)

### Phase 2: Edit and remove the scratch file

- [x] Append a second line `phase 2 reached` to `tmp/e2e/hello.txt`
- [x] Delete `tmp/e2e/hello.txt` and confirm `tmp/e2e` is empty
- [x] Docs: none (E2E fixture; no product behavior changes)
