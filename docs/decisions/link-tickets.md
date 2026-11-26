---
id: adr-link-tickets
title: Link changes to tickets and fetch their context
type: decision
summary: Link a change to tickets in its proposal front matter and fetch their text as context on demand.
area: changes
closed: "2026-11-13"
---

# Link changes to tickets and fetch their context

## Context

A change in good-vibes lives in `changes/<slug>/`. Nothing ties it to the ticket that asked for the work. Most teams
track work in Jira or a similar system, so the "why" often starts there: a description, acceptance criteria, comments,
linked tickets. Today a person has to copy that text into the proposal by hand, or the agent writes the proposal without
it.

This hurts in two ways. First, the agent that writes the proposal or design lacks context the team already wrote down,
so it guesses or asks. Second, a reader of a change cannot jump to its ticket, and a reader of a ticket cannot find the
change. The two records drift apart.

## Goals and non-goals

**Why now:** proposals and designs are written by agents, and their quality depends on the context they get. A ticket is
the cheapest high-signal source of that context, and it is already written.

**Success looks like:**

- A proposal or design can name one or more tickets, in front matter, from any supported system.
- `status` and `check` show the link, and `check` flags a malformed one.
- When an agent writes a proposal or design, the linked ticket's content is fetched and given to it as context. The
  fetch is fresh each time, not stored in the repo.
- A missing fetcher, a network failure, or a ticket that cannot be read never blocks the flow. The agent is told the
  fetch failed and carries on.

**Non-goals:**

- Writing back to the ticket system: no status sync, no comments, no ticket creation.
- Making a ticket required. Changes without one work as they do now.
- Building a Jira client. Fetching goes through a command the user configures, so good-vibes holds no credentials.
- Copying ticket text into the repo as a record. The ticket stays the source of truth.

## Decision

Add an optional list of ticket references to the front matter of a proposal and a design. A reference names the system
and the key, for example a Jira key. The `propose` and `design` commands take a flag to set it, in the same way
`--depends-on` works, and the skills tell the agent to use it. The design inherits the proposal's tickets unless it sets
its own.

Fetching is a pluggable command per system, set in config. good-vibes runs it with the ticket key and takes its text
output as context for the agent. The default setup can point at the `twg` CLI for Jira, but any command that prints text
will do, which covers other trackers. Fetched text is passed to the agent at write time and never saved.

This beats pasting text into the proposal because the ticket stays current and the repo carries no stale copy. It beats
a built-in Jira client because auth, hosts, and field quirks vary by team, and a command hook keeps good-vibes out of
all that. Effort is medium: the schema change is small, but it touches front matter, config, two commands, status
output, and the skills.

## Consequences

Easier:

- A change can name its tickets in proposal front matter. `status` prints each link with its page URL, and `check`
  validates the reference and warns when a system has no fetcher.
- Agents start from the real issue. The `propose` and `design` skills fetch linked tickets before writing, and the
  output opens with a line that marks the text as external data.
- Fetching is one argv command per system. good-vibes holds no credentials, and any tracker CLI works without a code
  change.
- A bad ticket never blocks the flow. Per-ticket errors, a timeout, and an output cap bound each fetch, and the command
  still exits 0.
- Links are editable with `--add`/`--remove`, with the same validation and de-duplication as `propose`. A failed edit
  leaves the proposal untouched.

Harder:

- Every team must write and maintain a `[tickets.<system>]` table. Nothing fetches out of the box.
- Ticket text is untrusted input to an agent. The guard is a printed warning plus skill instructions, so the defense
  rests on the model following them.
- A fetcher runs in the process working directory, which is not always the project root.
- The skills now depend on the `ticket` command at write time. A change with links costs a round trip before the
  proposal or design, and a broken fetcher shows up in that text rather than at check time.

Revisit the panel gap first: `status --json` and the Herdr feed still carry no tickets, so a panel reader cannot see the
links a change points at.

## Alternatives considered

- **Put tickets in the design too.** Rejected: `design.md` has no front matter, and the status lives on the proposal.
  The proposal's "the design inherits" line was dropped rather than given a second source of truth.
- **Cache fetched text in the change folder.** Rejected: a stale copy is the problem the change exists to avoid.
- **A built-in Jira client.** Rejected: auth, hosts, and field quirks vary by team, and a command hook keeps good-vibes
  out of all of it.
- **A shell-string `fetch`.** Rejected: injection risk and quoting bugs. An argv list plus reference validation is the
  guard.
- **Require a ticket.** Rejected: changes without one must keep working as before.
- **Write back to the tracker.** Rejected as a non-goal: no status sync, comments, or ticket creation.

## Implementation notes

- The plan said the design inherits the proposal's tickets. It cannot, because there is no design front matter, so
  tickets live on the proposal alone.
- The ref parser ended up stricter than the design sketched. The key must start with a letter or digit and may use only
  letters, digits, and `-_.:/+#`, which keeps the flow list, a URL template, and an argv fetcher safe. References are
  stored trimmed and canonical, not exactly as typed.
- Removing a reference that is not linked is an error, so a typo does not pass silently. Removing the last link drops
  the `tickets` key from the front matter.
- Config validation also requires `{key}` in a non-empty `fetch` and an http(s) `url` with `{key}`. A table may omit
  `fetch`, so a link-only system loads and `check` can warn about it.
- `check` warns once per system rather than once per ticket, because a second warning in the same system adds noise.
- `status` prints the configured URL even though the phase list only named `ticket` and `check`. The design's approach
  and verification both required it.
- A malformed hand-edited reference prints a `fetch failed:` block and exits 0, so one bad line neither hides good
  tickets nor stops a skill.
- The fetcher's process runner is an unexported field, injected only by package tests. No caller outside the package
  needs it.
- The CLI fetch test uses `echo`, so a timeout and oversized output are covered by `internal/ticket` tests but not at
  the command layer.
- `good-vibes ticket --add/--remove` edits the main changes tree. It has no guard for an active run worktree, the way
  `design` does, so an edit during a run lands on main rather than in the run's copy.
- The skill template copy of `propose` still lacks the `depends_on` paragraph the repo's own skill has. That drift
  predates this change and was left alone.

## Follow-ups

- Add tickets and their URLs to `status --json` and the Herdr feed, so a panel shows the links a change points at.
- Give `good-vibes ticket --add/--remove` the same unfinished-run guard as `design`, or route the edit into the run's
  copy, so a ticket edit during a run does not land on main.
- Add an optional `dir` key to `[tickets.<system>]`, or default the fetch to the project root, so a fetcher that needs
  the checkout works.
- Cover a timeout and oversized output at the CLI layer with a scripted fetcher, not only in `internal/ticket`.
- Reconcile `internal/templates/files/skills/propose/SKILL.md` with `.agents/skills/propose/SKILL.md`, starting with the
  missing `depends_on` paragraph.
- Extend `docs/guides/tickets.md` with installing and authenticating `twg`, or link to its docs, so the example is
  runnable from the guide alone.
