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

### Phase 1: Storage

Complexity: medium (the store and the handler share one model)
Risk: low (the schema is additive)

- [x] Add the table
- [ ] Add the store

### Phase 2: API

Complexity: high (the handler rewrite touches every route)
Risk: high (rate limits can drop live traffic)

- [ ] Add the handler
