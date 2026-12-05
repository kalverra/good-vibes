package docs

// Front-matter reference prose. tools/docgen doc-front-matter renders this
// block and fills each table placeholder from the FrontMatter struct, the
// embedded doc defaults, and LintRules.
//
// docgen:doc-front-matter-begin
// Every Markdown file under `docs/` starts with YAML front matter. Keys are strict: an unknown key fails to load, so a
// typo cannot hide. A blank line separates the closing `---` from the body; the templates and `good-vibes done` write one,
// and the Markdown linter requires it.
//
// ## Adopting existing docs
//
// `good-vibes docs adopt [path...] [--dry-run]` adds the header to docs that have none. It writes only a header: it never
// moves a file, never touches a doc that already has front matter, and skips high-level docs. A path limits the work to
// those files and folders, and each must sit under the docs root.
//
// The guesses are a review aid, and every printed line names the type and why it was chosen:
//
// | Field | Rule |
// | --- | --- |
// | `id` | the file stem as a lowercase slug; on a clash, the parent folders joined by a hyphen come first |
// | `title` | the first `#` heading, else the stem in title case |
// | `type` | the configured type whose folder holds the file, else a stem or heading keyword (`runbook`, `reference`, `concept`), else `guide`; never `decision` |
// | `summary` | the first prose sentence that passes the summary rule, else the title as a sentence |
//
// `--dry-run` prints the plan and writes nothing. Review every guessed type and summary in `git diff`, then run
// `good-vibes docs index`. An adopted doc outside its type's folder still gets the type and section warnings, which stay
// warnings until the doc changes; moving docs is out of scope.
//
// ## Fields
//
// {{FRONT_MATTER_FIELDS}}
//
// ```yaml
// ---
// id: change-lifecycle
// title: Change lifecycle
// type: concept
// summary: A change moves from a proposal through a design and a close-out to an ADR, the only record it leaves.
// tags: [flow, changes]
// ---
// ```
//
// ## Doc types
//
// Types live in `good-vibes.toml`. The defaults follow Diátaxis:
//
// {{DOC_TYPES}}
//
// A decision doc sits directly in `decisions/` when the repo declares no areas. Once `docs.areas` declares areas, it lives
// in its area's folder at `decisions/<area>/<slug>.md`, and an ADR that another one replaces adds a `replaced/` level
// under that area. An ADR with no declared area goes under `decisions/unsorted/`, with the same optional `replaced/`
// level. `good-vibes docs area sync` moves each ADR to its folder and rewrites relative links to follow it. The type's
// folder rule admits these subfolders.
//
// The built-in budgets give each type a shape:
//
// {{DOC_BUDGETS}}
//
// A type also names an embedded `template`, which `good-vibes docs template <type>` prints. A type's `diagram_sections`
// each need a fenced `mermaid` block: a missing section is a `section` finding, and one without a Mermaid fence is a
// `diagram` finding. The `concept` default names Overview, so every concept doc opens with a diagram; the other defaults
// require none. A [`budget` override](#budget-overrides) cannot lift this rule, because a doc that cannot draw its parts
// belongs in another type.
//
// `generate_first` marks a type whose docs should come from a generator. The default sets it on `reference`. A doc of that
// type with no generated region warns [`hand-reference`](#lint-rules), and it may say why it has no source of truth in a
// [`handwritten`](#fields) reason.
//
// ## High-level docs
//
// Three docs are single files outside `docs.root`: `README.md` (`readme`), the architecture doc at `ARCHITECTURE.md`, and
// the glossary at `GLOSSARY.md`. A project can rename them, turn one off, or add another with `[docs.high_level.<name>]`.
// The table name is also the doc's type, so when a high-level doc carries YAML front matter the same rules apply:
//
// ```yaml
// ---
// id: architecture
// title: Architecture
// type: architecture
// summary: The system's parts, their boundaries, and the rules that hold across them.
// ---
// ```
//
// YAML front matter is optional on high-level docs so files like `README.md` can omit it without GitHub rendering a
// metadata table at the top of the repository. When a high-level doc has no leading `---` block, lint skips
// front-matter-only checks (`id`, `title`, `type`, `summary`, `related`, `covers`, and duplicate `id`), and `llms.txt` and
// `good-vibes docs list` exclude it; shape and body checks (`names-path`, `names-<vocab>`, `hand-table`, `hand-list`,
// `generated-prose`, `fence-marker`, `fences-<lang>`, and `generated`) still run. If a high-level doc starts with `---`,
// strict front matter rules apply.
//
// `README.md` ships with `guard = "file"` and no `template`, and follows two rules: act as a Diátaxis front door and
// signpost into `docs/`, and use an inverted pyramid (what it is, why it matters, and a bare-bones quickstart first).
//
// A high-level doc skips the folder rule, because its path is the file itself. Lint checks the shape from its config
// table: every `required_sections` heading exists, every `diagram_sections` section holds at least one fenced `mermaid`
// block, and no section exceeds `max_prose_lines` non-blank lines outside code fences. A missing file is not a finding; a
// `path = ""` turns the doc off.
//
// With `guard = "entries"`, as the glossary uses, the file is one `##` heading per term. The body is the definition, then
// an optional avoid line:
//
// ```markdown
// ## Run
//
// One orchestrated execution of a change's TODO in its own worktree.
//
// _Avoid:_ job, session
// ```
//
// Lint checks that terms are unique ignoring case and that each has a definition. A guard also decides which edits need an
// accepted change that amends the doc. See [configuration](config.md#high-level-docs) for the table keys.
//
// ## Budget overrides
//
// A doc that needs more room than its type allows carries a `budget` block:
//
// ```yaml
// budget:
//   max_lines: 1150
//   max_spans_per_100_lines: 70
//   extra_fences: [toml, sh, markdown]
//   reason: The run loop has many knobs and no reference doc yet.
// ```
//
// `max_lines` and `max_spans_per_100_lines` replace the type's caps for this doc; set one to `0` to lift it.
// `extra_fences` adds to the type's allowed list, so the block names only the exceptions; a type that allows any language
// stays open. `reason` is required.
//
// Lint reports an override with no reason, and one the doc no longer needs: a doc that fits its type budget without the
// override gets a `budget-override` finding that says to remove it. So an override only loosens a cap the type sets; with
// no type budget, the doc already fits. A [`generated: true`](#whole-doc-generation) doc skips budgets and override
// findings entirely, because its generator owns its size. The block travels with the doc through a rename, and a reviewer
// sees it in the same diff as the doc that needs it.
//
// ## Markers
//
// A fence that is right by construction or foreign on purpose opts out of the fence checks with a `good-vibes:unchecked`
// HTML comment on the nearest non-blank line above it:
//
// ````markdown
// <!-- good-vibes:unchecked a mise.toml, not good-vibes config -->
//
// ```toml
// [tools]
// ```
// ````
//
// The comment must give a reason and sit above a fence. A marker with no reason or with no fence below it is a
// `fence-marker` finding. The marker exempts the fence whether or not its language has a configured check, so it stays
// valid before a project turns a check on.
//
// ## Whole-doc generation
//
// A doc whose entire body comes from a generator sets `generated: true`. The generator prints the intro and every section;
// the doc keeps its front matter, and its H1 may sit outside a region. Lint reports any other hand-written line outside a
// generated region as `generated-prose`, and skips the doc's budgets because the generator owns its size. The impact list
// skips the doc too: the drift check already proves it true, so nobody spends a turn judging it. The markers and their
// `docs.generated` tables work as in [generated regions](../concepts/living-docs.md#generated-regions).
//
// ## Lint rules
//
// `good-vibes docs lint` checks:
//
// {{LINT_RULES}}
//
// The built-in types set these budgets; a new type starts with them off until it sets `max_lines`,
// `max_spans_per_100_lines`, or `allowed_fences`; see [configuration](config.md#doc-types). A doc can loosen them with a
// [`budget` override](#budget-overrides). The diagram rule follows `diagram_sections`, which the `concept` default sets.
// High-level docs use their own `max_prose_lines` and `diagram_sections` instead.
//
// See [code fences](../concepts/living-docs.md#code-fences) for the fence checks a marker opts out of.
//
// `docs lint --fix` rewrites a decision doc's summary when the summary rule fails: it uses the first sentence of the
// Decision section, or the title when that sentence fails too. A `summary-short` finding is left alone, because code
// cannot write a better sentence than the one it has. Other doc types are reported and left alone for the same reason.
//
// For a high-level doc, the folder rule is replaced by its configured path, and the diagram, prose, and entries rules
// above apply too.
//
// Severity comes from the config. Changed files use `docs.lint.changed` and everything else uses `docs.lint.existing`.
// Both accept `off`, `warn`, or `error`. A missing `covers` entry uses the changed level when the entry, or a path under
// it, changed, so a change that deletes code fails until the doc covering it drops the entry. `covers-overlap` and
// `root-doc` use `docs.lint.covers_overlap` and `docs.lint.root_docs` (both default to `warn` and accept `off`, `warn`, or
// `error`). `area-size` and `summary-short` are always warnings: splitting an area and writing a fuller sentence are
// advice, and `docs lint --fix` cannot write a better summary than the one it has.
// docgen:doc-front-matter-end
