---
id: change-lifecycle
title: Change lifecycle
type: concept
summary: A change moves from a proposal through a design to an ADR and the archive.
tags: [flow, changes]
sources: ["internal/change/*.go", "internal/check/*.go"]
last_verified: 2026-10-28
---
# Change lifecycle

A change is one folder under `changes/`. It holds a proposal, a design, and the phase handoffs.
The binary owns structure, status, and the archive. People and agents own the prose.

## Statuses

`proposal.md` front matter carries the status:

| Status | Meaning |
|---|---|
| `proposed` | Someone wrote the why and the problem |
| `accepted` | A person or team agreed to it |
| `designed` | The design passes the TODO grammar |
| `implementing` | A session started; unfinished tasks remain |
| `done` | The ADR is written and the folder is archived |
| `rejected` | The change will not happen |

`good-vibes status` lists active changes. The archive is not listed.

## Steps

1. **Propose.** `good-vibes propose <slug>` writes the template. Fill in Why, Problem, and Decision.
2. **Accept.** `good-vibes accept <slug> --by a,b --in <url>` records who agreed, when, and where the
   review lives. With `flow.require_accept` on, `design` and `implement` refuse an unaccepted change.
3. **Design.** `good-vibes design <slug>` writes the template. Run it again once the TODO section is
   valid to move the status to `designed`.
4. **Implement.** `good-vibes implement <slug>` starts one harness session for the next phase. The prompt
   carries the design, the latest handoff, and that phase's tasks. Manual runs work the phases in order
   and update the docs each phase invalidates.
5. **Done.** `good-vibes done <slug>` writes `docs/decisions/<slug>.md` from the proposal, marks the
   proposal `done`, and moves the folder to `changes/archive/<slug>`.

## The TODO contract

`design.md` ends with a `## TODO` section. Each `###` heading is a phase and each checkbox is a task.
Every phase needs a `Docs:` task, or `Docs: none (reason)`. Phases run in order.

```markdown
## TODO

### Phase 1: Storage

- [ ] Add the rate_limits migration
- [ ] Docs: update docs/reference/schema.md
```

`good-vibes check` enforces this grammar. `good-vibes done` refuses to close a change while any task
is unchecked, unless `--force` is passed.

## Decisions

`done` copies the proposal's Why, Problem, and Decision sections into the ADR, so the decision record
never drifts from what was agreed. The ADR's summary is the first sentence of Decision. Its doc id is
`adr-<slug>`, so it cannot collide with a doc named after the change; `done` refuses to run when that
id is already taken.
