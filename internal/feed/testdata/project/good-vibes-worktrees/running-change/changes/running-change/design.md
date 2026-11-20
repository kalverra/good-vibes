# Design: Add parallel storage

## Context

The store and the API can land together.

## Approach

Run the phases as one group.

## Verification

Run the package tests.

## Risks

The lanes may touch the same file.

## TODO

### Phase 1: Setup

Complexity: high (the lanes touch the same file)
Risk: medium (shared branch setup)

- [x] Create the branch
- [x] Add the tool

### Phase 2: Store

Complexity: high (the lanes touch the same file)
Risk: medium (shared branch setup)

- [ ] Add the store
- [ ] Docs: none (fixture)

### Phase 3: API

Complexity: high (the lanes touch the same file)
Risk: medium (shared branch setup)

- [ ] Add the route
