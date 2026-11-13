---
slug: link-tickets
status: implementing
created: "2026-11-05"
accepted_by:
    - Adam
accepted_at: "2026-11-06T01:04:42Z"
effort: medium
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
