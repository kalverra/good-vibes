---
id: adr-site-starters
title: Site starters and a Pages workflow
type: decision
summary: Add `--site mkdocs|starlight` to `good-vibes init`.
area: release
closed: "2026-10-29"
---

# Site starters and a Pages workflow

## Context

good-vibes keeps living docs as plain CommonMark so any static site generator can publish them. But a team still has to
pick a generator, wire its content folder to `docs/`, and write a GitHub Pages workflow before the docs are online. That
setup is the same in every repo, and getting it wrong is easy: the site builds from the wrong folder, the workflow lacks
the Pages permissions, or the generated site is committed.

`good-vibes init` creates the docs tree but nothing that publishes it. There is no supported path from a fresh project
to a live docs site, and no reference for how the front matter maps onto a generator.

## Goals and non-goals

Scaffold documentation site configurations and GitHub Pages publishing workflows. Non-goals: creating custom site
themes.

## Decision

Add `--site mkdocs|starlight` to `good-vibes init`. It writes starter generator config that points at the existing
`docs/` folder, a GitHub Pages workflow, and the ignore entries the build needs. The binary stays generator-agnostic:
the starter is a set of files to edit, not a runtime dependency, and `docs/` remains plain CommonMark.
