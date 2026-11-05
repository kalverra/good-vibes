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

Effort: hard (the lanes touch the same file)

### Phase 1: Setup

- [ ] Create the branch
- [ ] Add the tool

### Phase 2: Store

- [ ] Add the store
- [ ] Docs: none (fixture)

### Phase 3: API

- [ ] Add the route
