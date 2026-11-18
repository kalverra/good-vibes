---
draft: true
---

# Close-out

## Consequences

**What got easier:**

- `README.md` is now checked automatically for dead paths, stale vocabulary names, broken or unmarked fences, hand-written vocabulary tables, and drifted generated regions during `good-vibes check` and `good-vibes docs` commands.
- Unintended edits to `README.md` during routine feature work are blocked by default (`guard = "file"`).
- Reusing `scanHighLevel`, `GuardOnDisk`, and `init`'s empty-template skip avoided a parallel guard or scanner path.

**What got harder:**

- Any edit to `README.md` now requires an accepted proposal that lists `readme` in `amends`, or an explicit config opt-out (`docs.high_level.readme.guard = "off"`).
- Tests or workflows that modify `README.md` under default config must declare `amends: [readme]` in an accepted change or disable the guard.

**What we would revisit:**

- If projects want `README.md` listed in `docs/llms.txt` or `good-vibes docs list` without adding YAML front matter, we would need a fallback summary or opt-in metadata rather than skipping `NoFrontMatter` docs.

## Alternatives considered

- **Require YAML front matter on `README.md`:** Rejected because GitHub renders leading YAML front matter as a table at the top of the repository home page.
- **Enforce fixed section headings:** Rejected because projects structure landing pages differently; `required_sections` and `diagram_sections` stay empty by default.
- **Create or overwrite `README.md` during `good-vibes init`:** Rejected because most repositories already have a README; leaving `template` empty lets `init` skip it.
- **Build a separate README checker and guard:** Rejected because extending high-level doc loading with optional front matter (`LoadHighLevel`) reuses the existing guard, body checks, and 1-based line reporting.

## Implementation notes

- Updating the generated `AGENTS.md` block in templates also required updating `TestInitCreatesProject` alongside the template golden files.
- `proposal.md` originally lacked `readme` in `amends` and had to be updated once the default `readme` file guard became active.
- Front-matter-free high-level docs skip front-matter checks (`id`, `title`, `type`, `summary`, `related`, `covers`) and are excluded from `docs/llms.txt` and `good-vibes docs list`.
- Projects can disable only the edit guard with `docs.high_level.readme.guard = "off"`, or disable README scanning entirely with `docs.high_level.readme.path = ""`.

## Follow-ups

None.
