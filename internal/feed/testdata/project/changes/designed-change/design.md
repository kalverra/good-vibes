# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

Effort: medium (the store and the handler share one model)

### Phase 1: Storage

- [x] Add the table
- [ ] Add the store

### Phase 2: API

Effort: hard (the handler rewrite touches every route)

- [ ] Add the handler
