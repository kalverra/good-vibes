# Design: Retry the webhook

## Context

Retries need a queue.

## Approach

Add the queue, then the worker.

## Verification

Run the worker tests.

## Risks

Duplicates are worse than misses.

## TODO

### Phase 1: Queue

- [x] Add the table
- [ ] Add the worker
