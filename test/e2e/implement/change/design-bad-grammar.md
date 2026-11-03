# Design: E2E smoke change

## Context

This variant breaks the TODO grammar. `implement` should refuse to start and name the phase that has no tasks.

## Approach

Same fixture as `design.md`, with the tasks removed from phase 1.

## Verification

Check scratch file creation and reads under `tmp/e2e`.

## Risks

- None. This file is only installed by `reset.sh broken`.

## TODO

### Phase 1: Write a scratch file

Parallel: scratch

### Phase 2: Write a second scratch file

Parallel: scratch

- [ ] Create `tmp/e2e/second.txt` with the single line `second lane reached`
- [ ] Read `tmp/e2e/second.txt` back and confirm the line matches
- [ ] Docs: none (E2E fixture; no product behavior changes)
