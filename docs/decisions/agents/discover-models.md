---
id: adr-discover-models
title: Auto-discover models and harnesses
type: decision
summary: Discover harnesses and models automatically and feed them to the preview screen.
area: agents
closed: "2026-11-02"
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

## Consequences

The picker now reflects the machine instead of the config file. A harness that is installed appears, a model a provider
added appears, and a configured harness whose binary is missing is marked instead of failing later. The config keeps
only the jobs a person actually expresses: saved defaults, pinned favorites, and ignores.

Easier: onboarding a new harness is installing its binary, and a new model needs no TOML edit. `good-vibes models` gives
scripts and bug reports the same catalog the picker uses, and `--refresh` makes stale data a one-flag fix.

Harder: two things now feed the catalog, so the ordering rule (tiers first, discovered models sorted by id) has to hold
in every caller. The claude list is hand-maintained and will age. Discovery adds a timeout, a goroutine, and a
user-level cache whose corruption has to stay harmless. An ignore entry is invisible at the point it hides something, so
a person can forget why a model does not show up.

Revisit: whether a role that points at a missing harness should move itself, and whether the generic harness ever gains
a list command worth discovering.

## Alternatives considered

- **Ship built-in model lists for every harness.** Rejected: it moves the staleness into code and still misses new
  models. Only claude gets a list because it has no list command.
- **Probe and ask on every picker open, with no cache.** Rejected: a slow or hung harness would delay or freeze the
  screen. The cache makes the first frame instant and the refresh runs behind it.
- **Keep model data under the project's `.good-vibes/`.** Rejected: models belong to the machine and the person, not the
  repository, so the cache lives in the user cache directory.
- **Hide a configured harness whose binary is missing.** Rejected: it would silently drop a deliberate default and leave
  the person with an empty or different list. Marking it keeps the intent visible.
- **Require tier config for a model to be selectable.** Rejected: it restores the prescriptive TOML this change set out
  to remove. Tiers stay as favorites and preset resolution; discovery supplies the rest.
- **Apply the ignore lists during discovery.** Rejected: a preference change would need a cache refresh. Discovery
  probes everything and the catalog filters, so preferences stay instant.

## Implementation notes

- The design did not name a PATH helper. `harness.Binary` was added so discovery and the adapters share one
  executable-name rule.
- `Refresh` fails only when every installed harness that can discover fails. Partial failures keep the working models
  and are cached; a total failure is not cached, so the next run retries.
- The picker's first frame comes from `discover.Cached`; the background refresh is what may report
  `discovery unavailable`. The dashboard's picker uses the catalog computed at run start and does not refresh on its
  own, which keeps its loop free of extra state.
- An empty discovery result is treated like a failure. Claiming success with nothing to show would blank the picker.
- `unknown` means discovery did not run or did not know the harness. It is used on the config-only fallback, where
  `installed` would be a false claim.
- Ignore entries are trimmed for matching, so `" claude "` and `"claude"` agree. Validation still rejects an entry that
  is only whitespace.
- `config` imports `internal/harness` to validate harness names. There is no cycle and it keeps one list of names.
- Antigravity later gained `agy models`, so its adapter now lists models too. Rows pair a slug with a display name; the
  parser keeps the slug and skips progress lines, which the CLI writes to stderr.

## Follow-ups

- Refresh claude's built-in list on a schedule or find a CLI source, so a new Anthropic model does not need a code
  change.
- Move a role off a harness that is not installed, or offer a one-key fix from the missing-binary marker.
- Name the failing harness in the `discovery unavailable` hint, so a broken adapter is easier to report.
