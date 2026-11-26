---
id: adr-artificial-analysis
title: Show Artificial Analysis data in the model picker
type: decision
summary: Add Artificial Analysis as an optional quality data source.
area: agents
closed: "2026-11-02"
---

# Show Artificial Analysis data in the model picker

## Context

The model picker now shows model ids and per-provider pricing, but it still gives no quality signal. OpenCode alone
lists 141 models on this machine, and choosing among them is guesswork: a person has to leave the picker, open
[Artificial Analysis](https://artificialanalysis.ai/leaderboards/models), search for the same model there, and come
back.

Artificial Analysis publishes independent benchmarks for these models. Their free data API covers model identity, the
Intelligence Index, six capability indexes, median speed and latency, and model-level token prices. It does not expose a
current Coding Index: Artificial Analysis retired it, and their Coding Agent Index has no public API. Their free tier
also lacks individual benchmark scores, which need a Pro key.

Adding the free data would let a person compare models where they choose them, without pretending a general or
engineering score is a programming score.

A price alone does not answer "which model should do this work?". The picker needs a quality signal beside the price,
and it needs to be honest about what the source measures. Artificial Analysis calls three different things useful here:

- the Intelligence Index, a composite that includes coding work but is not a coding score;
- an Engineering capability index, which measures engineering knowledge rather than coding-agent performance;
- the Coding Agent Index, which is the closest thing to a programming score but is not available through the public API.

Mapping is the other problem. Harness model ids such as `fireworks-ai/accounts/fireworks/models/glm-5p3` do not match
Artificial Analysis names or slugs directly. A wrong match would put a credible benchmark next to the wrong model, which
is worse than showing nothing.

## Goals and non-goals

Display quality and speed data in the model picker alongside prices. Non-goals: benchmarking models locally or hosting
an external metrics API.

## Decision

Add Artificial Analysis as an optional quality data source. It turns on when a person supplies an API key, fetches the
free model list at most once per day, and shows only what that source actually publishes: the Intelligence Index, the
capability indexes including Engineering, median output speed and latency, and Artificial Analysis's model-level price
where it adds context. The picker credits Artificial Analysis with a visible link wherever the data appears.

Per-provider costs stay with models.dev, which is more accurate about the provider that will actually run the model.
Models that cannot be matched confidently show no score. No surface calls the Intelligence Index or the Engineering
index a "programming score"; a coding-specific number is a separate decision that needs Pro per-benchmark data or
another benchmark source.

## Consequences

Model rows now show an Intelligence Index and median output speed, and the selected-model detail adds time to first
token and the six capability indexes. Choosing a model needs fewer trips to an external leaderboard, and the source is
credited wherever its data appears.

The source stays opt-in. With no key there is no request, no cache read, and no UI noise. Matching is conservative, so
some real ids will show no score rather than borrow a plausible one. Artificial Analysis prices never replace provider
prices; they appear only as labeled context when models.dev has none.

A secret now lives in configuration. `config show` redacts it, but a key written into a committed project file can still
leak. The docs push people toward user config or `GOOD_VIBES_QUALITY__API_KEY`.

## Alternatives considered

- **Use the Coding Index or Coding Agent Index.** Rejected: the free API returns null for the retired Coding Index and
  the Coding Agent Index has no public endpoint. Showing either would misstate the measurement.
- **Fuzzy-match harness ids to published names.** Rejected: a credible score on the wrong model is worse than no score.
  Normalization is limited to provider paths, routing suffixes, punctuation, and the `5p3` version form, and ambiguity
  falls back to no match.
- **Fill the models.dev price column with Artificial Analysis prices.** Rejected: a provider price answers which
  provider will bill the work, while the Artificial Analysis number is a model-level list price.
- **Bundle a snapshot or fetch without a key.** Rejected: the free API requires a key and attribution, and a bundled
  snapshot ages quickly.
- **Read the key only from a fixed environment variable.** Rejected in favor of the normal config layers, so user
  config, project config, env, and `--set` all work with one redacted path.

## Implementation notes

- The source is the free `/api/v2/language/models/free` endpoint. The parser pages through `has_more`, keeps the
  `evaluations` map open for future indexes, and treats an empty key as off.
- Matching strips provider path noise, `:free`/`:nitro` suffixes, and punctuation, and reads a `p` between digits as a
  decimal point. A match must be unique, or the provider prefix must identify the creator.
- Quality refresh runs beside discovery and pricing and never fails the picker. `good-vibes models` reports a refresh
  error on stderr.
- Scores are cached for 24 hours at `<user-cache-dir>/good-vibes/quality.json`; the cache contains public data only and
  a failed refresh keeps the stale copy.
- Capability indexes are industry knowledge, not coding-agent performance. No surface calls the Intelligence or
  Engineering index a programming score.

## Follow-ups

- Link to a per-model Artificial Analysis page if the site exposes a stable slug URL. One leaderboard link credits the
  source today.
- Extend the normalization only when real harness ids show a repeatable miss, with a test for each new rule.
- Add a way to keep a key configured but hide scores on request, if people ask for it. An empty key is the only off
  switch now.
- Propose a separate change if Artificial Analysis publishes a coding-specific API. Do not relabel the Intelligence
  Index.
