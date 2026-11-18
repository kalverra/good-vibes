# Design: Run standard doc checks on README.md

## Context

`docs.Tree.Scan()` in `internal/docs/tree.go` walks `docs.root` (`docs/`) and then calls `scanHighLevel`, which reads
each configured `[docs.high_level.<name>]` entry (`ARCHITECTURE.md` and `GLOSSARY.md` by default). Every scanned doc
lands in `Scan.Docs`, which feeds all standard documentation checks, while `highLevelFindings` in
`internal/check/check.go` and the final gate in `internal/orchestrate/final.go` enforce each entry's `guard`:

```mermaid
flowchart LR
  TREE[docs.Tree.Scan] -->|walk docs/| LOAD[docs.Load: requires YAML front matter]
  TREE -->|scanHighLevel| LOAD
  LOAD --> DOCS[Scan.Docs]
  DOCS --> LINT[Scan.Lint: front-matter, shape, names-path, hand-table, fence-marker, covers]
  DOCS --> VOCAB[Scan.LintVocab: names-vocab]
  DOCS --> FENCES[Scan.CheckFences: fences-lang]
  DOCS --> GEN[generated.Find: generated regions]
  DOCS --> INDEX[Scan.Maps / docs list]
  HIGH[Config.Docs.HighLevel] --> GUARD[docs.GuardOnDisk: file / entries / off]
```

Key constraints in the current codebase:

- `internal/config/defaults.toml` defines `[docs.high_level.architecture]` (`guard = "file"`) and
  `[docs.high_level.glossary]` (`guard = "entries"`), but not `[docs.high_level.readme]`.
- `scanHighLevel` calls `docs.Load(full)`, which returns `<path> has no YAML front matter` when a file has no leading
  `---` block. Repository `README.md` files omit YAML front matter because GitHub renders front matter as a table at the
  top of the repository home page.
- `lintDoc` in `internal/docs/lint.go` unconditionally requires `id`, `title`, `type`, and `summary` in `doc.Meta`.
- `Scan.highLevelDocs()` in `internal/docs/index.go` and `docsListCmd()` in `internal/cli/docs_cmds.go` assume every
  scanned doc has front-matter `id`, `title`, and `summary` fields; listing a front-matter-free `README.md` there would
  emit `(no summary)` in `docs/llms.txt` and blank `ID`/`SUMMARY` columns in `good-vibes docs list`.
- `initWriter.writeHighLevelDocs` in `internal/cli/init.go` already skips any high-level doc whose `template` is empty
  (`if doc.Path == "" || doc.Template == "" { continue }`), and `docs.GuardOnDisk` in `internal/docs/highlevel.go`
  already enforces `guard = "file"` across both `good-vibes check` and the orchestrated final gate unless an accepted
  change lists the doc name in `amends`.

## Approach

Add a default `[docs.high_level.readme]` table (`path = "README.md"`, `template = ""`, `required_sections = []`,
`diagram_sections = []`, `max_prose_lines = 0`, `guard = "file"`) and teach `internal/docs` to load high-level docs with
optional YAML front matter via `docs.LoadHighLevel`.

### Module seams and data flow

```mermaid
flowchart TD
  CFG["defaults.toml: [docs.high_level.readme]<br/>path = README.md, guard = file"] --> SCAN[Tree.scanHighLevel]
  CFG --> GUARD["docs.GuardOnDisk (check & final gate):<br/>requires accepted proposal with amends: [readme]"]
  SCAN --> LHL[docs.LoadHighLevel]
  LHL -->|has front matter| FM["Doc{Meta, Body, BodyLine, NoFrontMatter: false}"]
  LHL -->|no front matter| NOFM["Doc{Meta.Type: name, Body, BodyLine: 1, NoFrontMatter: true}"]
  FM --> LINT_ALL[lintDoc: front-matter + high-level shape + body checks]
  NOFM --> LINT_BODY[lintDoc: high-level shape + body checks only]
  FM --> IDX[llms.txt High-level section & docs list]
  NOFM -.->|skipped| IDX
  FM --> EXTRA[LintVocab, CheckFences, generated.Find]
  NOFM --> EXTRA
```

### Details

1. **`docs.LoadHighLevel(path, docType string) (*Doc, error)` in `internal/docs/doc.go`:**
   - Add `NoFrontMatter bool` to `docs.Doc`.
   - Read the file and call `frontmatter.Split(content)`.
   - When `ok` is `true` (the file starts with a `---` front matter block), decode `FrontMatter` strictly with
     `KnownFields(true)` just like `Load(path)`. If YAML decoding fails, return the parse error so `scan.Broken` reports
     a `front-matter` finding.
   - When `ok` is `false` (no front matter block), return
     `&Doc{Path: path, Meta: FrontMatter{Type: docType}, Body: string(content), BodyLine: 1, NoFrontMatter: true}`.
   - `Tree.scanHighLevel` in `internal/docs/tree.go` calls `LoadHighLevel(full, name)` instead of `Load(full)`. Files
     under `docs/` continue calling `Load(path)` and require front matter.
2. **Linting front-matter-free high-level docs in `internal/docs/lint.go`:**
   - In `lintDoc`, when `doc.NoFrontMatter` is `true`, skip the front-matter field presence check (`id`, `title`,
     `type`, `summary`), `lintSummary`, duplicate `id`, `related`, and `lintCovers`.
   - Run `lintHighLevelDoc(doc, highLevel, add)` and all body checks (`lintNames`, `lintHandTables`,
     `lintFenceMarkers`).
   - `Scan.LintVocab`, `Scan.CheckFences`, and `generated.Find` already iterate `scan.Docs` and use `fileLine(doc, ...)`
     (`BodyLine: 1`), so they check `README.md` with no special cases.
3. **Index and listing behavior (`internal/docs/index.go`, `internal/cli/docs_cmds.go`):**
   - In `Scan.highLevelDocs()`, skip docs where `doc.NoFrontMatter` is `true` so `docs/llms.txt` lists only high-level
     docs that carry front matter (`ARCHITECTURE.md` and `GLOSSARY.md` by default).
   - In `docsListCmd()`, skip docs where `doc.NoFrontMatter` is `true` so `good-vibes docs list` only prints docs with
     an `id` and `summary`.
4. **Default configuration and file guard (`internal/config/defaults.toml`):**
   - Add `[docs.high_level.readme]` with `path = "README.md"`, `template = ""`, `required_sections = []`,
     `diagram_sections = []`, `max_prose_lines = 0`, and `guard = "file"`.
   - Because `template` is empty, `good-vibes init` will not create or overwrite `README.md`.
   - Because `guard` is `"file"`, both `good-vibes check` (including `--fast`) and the orchestrated final gate reject
     any edit to `README.md` unless an accepted proposal lists `readme` in `amends`. Projects can turn off the guard
     with `docs.high_level.readme.guard = "off"` or turn off all README checks with `docs.high_level.readme.path = ""`.
5. **Agent instructions, skills, and living docs:**
   - Update `internal/templates/files/agents.md`, `AGENTS.md`, `internal/templates/files/skills/propose/SKILL.md`,
     `internal/templates/files/skills/implement/SKILL.md`, `internal/templates/files/skills/docs/SKILL.md` (plus the
     matching `.agents/skills/gv-*/SKILL.md` and `internal/templates/testdata/golden/` files) so agents know `README.md`
     is a guarded high-level doc (`amends: [readme]`) that only changes when a change alters the project's top-level
     overview, positioning, or quickstart, and follows two rules:
     - **Diátaxis front door and signpost:** orient the reader and route into `docs/` instead of duplicating concepts,
       guides, runbooks, or reference manuals.
     - **Inverted pyramid:** lead above the fold with what the project is, why it matters, and a bare-bones quickstart
       before linking out to deeper docs.
   - Update `GLOSSARY.md` (`Living docs` term), `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`,
     `docs/reference/change-files.md`, and `docs/reference/config.md`.

## Verification

- `docs.LoadHighLevel` loads a `README.md` without front matter (`NoFrontMatter: true`, `BodyLine: 1`,
  `Meta.Type: "readme"`) and still fails on a high-level doc that has malformed YAML front matter.
- `Scan.Lint`, `Scan.LintVocab`, `Scan.CheckFences`, and `generated.Find` report `names-path`, `names-<vocab>`,
  `hand-table`, `fence-marker`, `fences-<lang>`, and `generated` findings at the exact 1-based line numbers in
  `README.md`.
- Editing `README.md` without an accepted change that lists `readme` in `amends` fails `good-vibes check` (`high-level`
  rule: `README.md is guarded; an accepted change must list readme in amends`) and fails the final gate, while an
  accepted change with `amends: [readme]` passes.
- `Scan.LLMSTxt` and `good-vibes docs list` exclude front-matter-free high-level docs while keeping `ARCHITECTURE.md`
  and `GLOSSARY.md`.
- `good-vibes init` does not write or overwrite `README.md` when `template = ""`.
- This repository's own `README.md` passes `good-vibes check`, `good-vibes docs lint --all`, `good-vibes docs names`,
  `good-vibes docs fences`, and `good-vibes docs generate --check`.

## Risks

- **Tests that modify `README.md` without `amends: [readme]`:** Existing tests in `internal/check/check_test.go`,
  `internal/gate/gate_test.go`, and `internal/orchestrate/retire_internal_test.go` write `README.md` only in the initial
  base commit (not in `Changed`). Any test that puts `README.md` in `Changed` under `config.Default()` will need an
  accepted change amending `readme` or `guard = "off"`.
- **Line numbers in findings on `README.md`:** With no front matter, `BodyLine` is `1`, so `fileLine(doc, line)` returns
  `1 + line - 1 = line`, matching the editor line in `README.md`.

## TODO

Effort: medium (threads optional front-matter loading and default file-guard enforcement for README.md across config
defaults, docs scan/lint/index, CLI docs list, agent/skill templates, and living-docs reference docs)

### Phase 1: Scan, guard, and check README.md as a front-matter-free high-level doc

- [x] Add `NoFrontMatter` and `LoadHighLevel` in `internal/docs/doc.go`, wire `Tree.scanHighLevel` in
      `internal/docs/tree.go` to use it, skip front-matter-only checks and `llms.txt`/`docs list` entries when
      `NoFrontMatter` is true in `internal/docs/lint.go`, `internal/docs/index.go`, and `internal/cli/docs_cmds.go`, add
      `[docs.high_level.readme]` (`guard = "file"`) to `internal/config/defaults.toml` (and add `readme` to `amends` in
      `changes/readme-doc-checks/proposal.md`), with unit tests in `internal/config/config_test.go`,
      `internal/docs/docs_test.go`, and `internal/check/check_test.go`.
- [x] Update `internal/templates/files/agents.md`, `AGENTS.md`, and the `propose`, `implement`, and `docs` skill
      templates (`internal/templates/files/skills/*/SKILL.md`, `.agents/skills/gv-*/SKILL.md`, and
      `internal/templates/testdata/golden/`) with the `readme` high-level guard and the Diátaxis front-door and
      inverted-pyramid rules, with template tests in `internal/templates/templates_test.go`.
- [x] Docs: update `GLOSSARY.md` (`Living docs`), `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`,
      `docs/reference/change-files.md`, and `docs/reference/config.md` to document `[docs.high_level.readme]`, its file
      guard, optional high-level front matter, and the README principles.

## Reviews

- [x] Final review: agy@gemini-4-argon-high
