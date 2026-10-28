---
name: docs
description: Write or update good-vibes living docs in docs/. Use when a change touches behavior, and when the user asks for documentation.
---

# Write living docs

`docs/` describes the system as it is now, not its history. A change updates the
docs it invalidates.

## Doc types

The folders are configured in `good-vibes.toml`. The default split follows
Diátaxis:

- `concepts/` — how a part of the system works, and why
- `guides/` — task-oriented steps for a person using the system
- `runbooks/` — operating procedures, including rollback
- `reference/` — exact behavior: flags, endpoints, schemas
- `decisions/` — one ADR per significant decision, written by `good-vibes done`

## Steps

1. Find the doc the change invalidates. Search with `rg` over `docs/`.
2. Update it in the same change as the code. Keep the front matter current:
   `summary` is one sentence, and `sources` lists the code globs that justify
   the doc.
3. If no doc covers new behavior, add one in the right folder.
4. Set `last_verified` to today once you have checked the doc against the code.
5. Run `good-vibes check`.

## Rules

- Update the doc in place. Do not append a changelog; history lives in git.
- Short paragraphs, one idea each. Code samples must run.
- If a doc describes behavior that no longer exists, delete or rewrite it. A
  stale doc is worse than no doc.
