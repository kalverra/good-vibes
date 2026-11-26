---
id: adr-optional-accept-link
title: Make the acceptance link optional
type: decision
summary: Make `--in` optional and record the acceptance link only when someone supplies one.
area: changes
closed: "2026-11-01"
---

# Make the acceptance link optional

## Context

`good-vibes accept` refuses to run without `--in`, and the value must be an `http(s)` URL. Many proposals are accepted
in conversation, in a meeting, or by a single maintainer, so there is no review link to record.

Today the command has no valid input for that case. People either leave the proposal unaccepted, paste a placeholder
URL, or edit the front matter by hand, as happened when this change was accepted.

The tool demands an audit field that often does not exist. The result is missing or false acceptance data, and the
accept flow cannot record the common case of a linkless acceptance.

## Goals and non-goals

Allow accepting proposals without requiring a review URL. Non-goals: removing the acceptance step or signer requirement.

## Decision

Make `--in` optional. Record who accepted and when, and record the link only when someone provides one. Keep checking a
link when it is present, so a typo still fails. Describe the link as optional in the command help, docs, and the
templates and skills that show the accept command.

## Consequences

A person can accept a proposal with just their name. The audit record always carries `accepted_by` and `accepted_at`,
and carries `accepted_in` when there is a review to link. `flow.require_accept` still gates design and implement on the
who and when fields, so a linkless acceptance is a complete acceptance.

A malformed link still fails, so a typo cannot hide in the audit trail. The cost is context: without a link, a future
reader knows who accepted and when, but not where the discussion lives. That is better than a placeholder URL.

## Alternatives considered

- **Keep the link required and tell people to paste a placeholder.** Rejected: it records false audit data and trains
  people to ignore the field.
- **Drop `accepted_in` entirely.** Rejected: the link is useful when a review exists, and existing proposals carry one.
- **Require a written reason when there is no link.** Rejected as extra ceremony. `accepted_by` and `accepted_at` are
  what the gate needs, and the proposer can put the context in the Decision.

## Implementation notes

- `Proposal.Accept` trims `--in` and validates it only when non-empty.
- `Meta.AcceptanceProblems` no longer reports an empty `accepted_in`; it still reports a value that is not an absolute
  `http(s)` URL.
- The accept confirmation drops the parentheses when there is no link. `status` already showed the link only when set.
- Gate error messages show `[--in <url>]`, so they no longer imply the flag is required.

## Follow-ups

- Add an optional note field for a linkless acceptance, if people start asking where the discussion happened.
