# Design: Recover a crashed retry

## Context

The process can die between tries.

## Approach

Keep the saved hold until resume clears it.

## Verification

Run the crash recovery tests.

## Risks

A stale hold could hide a live process.

## TODO

### Phase 1: Recover

- [ ] Recover the retry
