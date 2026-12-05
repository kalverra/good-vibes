# Design: Retry the call

## Context

The API rate-limits a fast caller.

## Approach

Wait, then try once more.

## Verification

Run the retry tests.

## Risks

A real failure could hide behind a retry.

## TODO

### Phase 1: Retry

- [ ] Retry the call
