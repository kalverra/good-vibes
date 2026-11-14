---
name: docs
description: Write or update good-vibes living docs in docs/. Use when a change touches behavior, and when the user asks for documentation.
---

# Write living docs

`docs/` describes the system as it is now, not its history. A change updates the docs it invalidates.

## Doc types

The folders are configured in `good-vibes.toml`. The default split follows Diátaxis:

- `concepts/` — how a part of the system works, and why
- `guides/` — task-oriented steps for a person using the system
- `runbooks/` — operating procedures, including rollback
- `reference/` — exact behavior: flags, endpoints, schemas
- `decisions/` — one ADR per significant decision, written by `good-vibes done`

Two single files sit outside `docs/` and are read first: `ARCHITECTURE.md` shows the system as diagrams, and
`GLOSSARY.md` fixes the words the code and docs use. Both are configured under `[docs.high_level.<name>]`.

## Steps

1. Read `ARCHITECTURE.md` and `GLOSSARY.md` before writing. A doc that contradicts the code map or renames a glossary
   term is wrong even if its own page reads well.
2. Find the docs the change invalidates from the docs map and the diff. `docs/llms.txt` lists every doc with its
   one-sentence summary. Read the map, compare it with the paths the change touches, and open each doc whose summary
   covers behavior the change alters.
3. Update each in the same change as the code. Read it with `good-vibes docs get <id>#<heading>` when you only need one
   section.
4. If no doc covers new behavior, add one in the right folder. Start from the type's template:

   ```sh
   good-vibes docs template reference --id config --title "Configuration"
   ```

5. Fill in the front matter. `summary` is one sentence, and it is what the docs map shows a reader searching for the
   doc.
6. Update the high-level docs in the same change. Add a term to `GLOSSARY.md` as you coin it. Edit `ARCHITECTURE.md`
   only when the change alters a module's responsibility, an invariant, or a cross-cutting concern, and only with an
   accepted change that lists `architecture` in `amends`.
7. Run `good-vibes docs lint`, then `good-vibes docs index` so `llms.txt` matches.

## Rules

- Every `concepts/` doc keeps a high-level Mermaid diagram in its Overview: the parts and how they relate. Add more in
  How it works when the flow needs them. Update the diagram in the same change as the behavior. Other doc types use
  diagrams only where they clarify.
- `ARCHITECTURE.md` is a map, not an essay: each section leads with a diagram and prose only adds what the diagram
  cannot carry. Keep one idea per diagram and split the code map by layer.
- `GLOSSARY.md` holds one `##` heading per term: the definition, then an optional `_Avoid:_` line. Adding a term is
  free. Never reword or remove an existing term without an accepted change that amends `glossary`.
- Update the doc in place. Do not append a changelog; history lives in git.
- Short paragraphs, one idea each. Code samples must run.
- If a doc describes behavior that no longer exists, delete or rewrite it. A stale doc is worse than no doc.
- A doc whose summary covers behavior the change altered belongs in the same change as the code, even when no task names
  it.
