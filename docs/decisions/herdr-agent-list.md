---
id: adr-herdr-agent-list
title: Show how to find a run's agents
type: decision
summary: Add a short section to the Herdr guide that shows `herdr agent list`, explains the role prefix in an agent name, and points out that the stop reason uses the same name.
area: herdr
closed: "2026-10-29"
---

# Show how to find a run's agents

## Context

The Herdr guide names the agents a run creates (`gv-w-3f2a1c`, `gv-r1-3f2a1c`) but never says how to find or focus them.
A person who comes back to a run later, or who has several runs in one Herdr session, has to guess which pane is which.

The guide explains what the panes are for and how to answer a blocked turn, but not how to list the agents or find the
one the stop reason names.

## Goals and non-goals

Document how to find, list, and interact with a run's helper agents in Herdr. Non-goals: modifying Herdr core command
syntax.

## Decision

Add a short section to the Herdr guide that shows `herdr agent list`, explains the role prefix in an agent name, and
points out that the stop reason uses the same name. Keep it to a few lines; the Herdr CLI owns the rest.
