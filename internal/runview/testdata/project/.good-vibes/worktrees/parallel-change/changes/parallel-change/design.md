# Design: Add parallel storage

## Context

The store and the API can land together.

## Approach

Run the phases as one group.

## TODO

### Phase 1: Setup

Complexity: low (one branch and one tool)
Risk: low (local setup only)

- [x] Create the branch
- [x] Add the tool

### Phase 2: Store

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
