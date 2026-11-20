# Design: Add parallel storage

## Context

The store and the API can land together.

## Approach

Run the phases as one group.

## TODO

Effort: medium (the store and the API share one model)

### Phase 1: Setup

Effort: easy (one branch and one tool)
Complexity: low (one branch and one tool)
Risk: low (local setup only)

- [x] Create the branch
- [x] Add the tool

### Phase 2: Store

Effort: hard (the store rewrite touches every query)
Complexity: high (the store rewrite touches every query)
Risk: medium (migration is reversible)

Parallel: surfaces

- [ ] Add the store
- [ ] Docs: none (fixture)

### Phase 3: API

Parallel: surfaces

- [ ] Add the route

### Phase 4: Finish

- [ ] Write the handoff
