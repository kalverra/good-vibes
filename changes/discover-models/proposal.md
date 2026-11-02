---
slug: discover-models
status: designed
created: "2026-11-02"
---

# Auto-discover models and harnesses

## Context

The implement preview screen only shows what's written in the TOML config. If a tier isn't mapped, the picker has
nothing to offer but free-text entry. If a provider ships a new model, nobody sees it until they edit a config file. If
a harness binary isn't installed, the config doesn't know — the run fails later instead of being flagged up front. The
config file has become a prescriptive list of the whole universe, when it should only hold personal defaults.

Model and harness choices should come from what's actually available — the CLIs on PATH and the models those harnesses
can run — not from a hand-maintained TOML list. Today there is no discovery at all, so the picker can't show it.

## Goals and non-goals

Automatically discover available harnesses and models from the host environment to populate the picker dynamically.
Non-goals: managing harness installations or network downloads.

## Decision

Discover harnesses and models automatically and feed them to the preview screen. Probe PATH for known harness binaries,
ask each harness for its model list, cache the results so the picker stays fast, and fall back to the configured tiers
when discovery fails. TOML shrinks to three jobs: saved defaults, favorite models pinned to the top of the list, and an
ignore list for models or harnesses the user never wants to see.
