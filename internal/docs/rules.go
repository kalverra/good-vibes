package docs

// LintRule is one rule `docs lint` can report. The reference documents these in
// order, so a rule and its description have one home.
type LintRule struct {
	// Name is the rule id a finding carries.
	Name string
	// Description says what the rule checks and how to fix it.
	Description string
}

// LintRules lists every fixed lint rule in the order the front-matter
// reference documents it. A family with a generated name, such as names-<vocab>
// or fences-<lang>, is listed once.
var LintRules = []LintRule{
	{"front-matter", "required front matter fields are present"},
	{
		"summary",
		"summary is one plain sentence: no code fence, no second line, no trailing colon or list marker such as `1.` or `a.`, and no more than `docs.lint.summary_max` characters (240 by default; `0` turns the cap off)",
	},
	{
		"summary-short",
		"summary reaches `docs.lint.summary_min` characters (40 by default, and `0` turns the warning off)",
	},
	{"type", "`type` is configured and the doc lives in that type's folder"},
	{"section", "every required section for the type exists"},
	{"diagram", "every section in the type's `diagram_sections` holds a fenced `mermaid` block"},
	{
		"prose",
		"no high-level doc section exceeds `max_prose_lines` visible prose lines under one heading, and the doc stays within `max_prose_words` visible prose words; headings, fences, HTML comments, generated regions, and indented code do not count",
	},
	{
		"entries",
		"a high-level doc with `guard = \"entries\"` has one `##` heading per term, each unique ignoring case and defined",
	},
	{
		"entries-length",
		"a term's definition, not counting its `_Avoid:_` line, stays within `max_entry_words`; always a warning",
	},
	{
		"entries-unused",
		"a term in a `guard = \"entries\"` doc is named in some non-ADR, non-generated doc or linked by its anchor from any doc; always a warning",
	},
	{"budget-lines", "a doc stays within its type's line budget"},
	{"budget-spans", "a doc stays within its type's code-span density budget"},
	{"budget-fences", "every fence uses a language its type allows; a bare fence counts as `text`"},
	{"budget-override", "a `budget` override gives a reason and is still needed"},
	{
		"generated-prose",
		"a `generated: true` doc has no hand-written line outside a generated region other than its H1, and its type budgets are skipped",
	},
	{"id", "ids are unique"},
	{
		"related",
		"every `related` id resolves on non-decision docs (decision docs keep historical ids even after a living doc is retired)",
	},
	{
		"anchor",
		"a link into another Markdown file's heading names an anchor that heading produces (GitHub style, case ignored); always a warning in decision docs",
	},
	{
		"covers",
		"every `covers` entry is a plain project-relative path, listed once, and exists; a decision doc carries none",
	},
	{
		"covers-overlap",
		"non-decision docs do not have overlapping `covers` entries: same-type docs with identical or nested `covers` always report, and cross-type docs report unless either names the other in `related`",
	},
	{
		"touched",
		"only decision docs carry `touched`; each entry is a plain, unique project-relative path and is never checked for disk existence",
	},
	{
		"area",
		"when `docs.areas` declares any areas, a decision doc has an `area` that is declared there; a repo with no declared areas skips the rule",
	},
	{
		"replaces",
		"only decision docs carry `replaces`, and every entry resolves to another decision doc, so an ADR never replaces itself or a living doc",
	},
	{"closed", "only decision docs carry `closed`, and every decision doc carries one as a `YYYY-MM-DD` date"},
	{"tickets", "only decision docs carry `tickets`"},
	{"builds_on", "only decision docs carry `builds_on`, and every entry resolves to another decision doc"},
	{"breaking", "only decision docs carry `breaking`"},
	{
		"adr-folder",
		"a decision doc sits where its `area` and `replaces` fields put it; a wrong folder names the expected path and `good-vibes docs area sync`",
	},
	{
		"area-size",
		"no declared area holds more live ADRs than `docs.lint.area_max_live` (25 by default, and `0` turns the cap off)",
	},
	{
		"hand-table",
		"a table of three or more names from one configured vocabulary is hand-written; make it a generated region",
	},
	{
		"hand-list",
		"a bullet list of three or more names from one configured vocabulary is hand-written; make it a generated region",
	},
	{
		"hand-reference",
		"a doc of a generate-first type has a generated region or a `generated: true` flag, or records why in `handwritten`; always a warning",
	},
	{"handwritten", "a `handwritten` reason on a doc that now has a generated region is reported; remove it"},
	{"fence-marker", "every `good-vibes:unchecked` marker gives a reason and sits above a fence"},
	{"fences-<lang>", "a fenced sample passes the check configured for its language"},
	{"names-path", "a path named in prose exists"},
	{"names-<vocab>", "a name in prose matches its configured vocabulary"},
	{
		"root-doc",
		"top-level Markdown files outside `docs.root` are configured under `[docs.high_level.<name>]`, are standard repository meta-files, or match `docs.lint.root_doc_ignore`",
	},
}
