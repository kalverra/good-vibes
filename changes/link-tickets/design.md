# Design: Link changes to tickets and fetch their context

## Context

- `change.Meta` (`internal/change/proposal.go`) is the proposal front matter. It decodes with `KnownFields(true)`, so a
  new key must be added to the struct. `depends_on` is the model to copy: a list on `Meta`, a `--depends-on` flag on
  `propose`, a `templates.Data` field that omits the key when empty, a `check` rule, and a line in `status`.
- `design.md` has no front matter. The status lives on the proposal. So tickets live on the proposal only, and the
  design reads them from there. This narrows the proposal's "design inherits" line: there is nothing to inherit into.
- Config is layered TOML in `internal/config` with embedded `defaults.toml`. Docs list every key in
  `docs/reference/config.md`.
- Agents get context through the skills in `.agents/skills/`, which tell them which `good-vibes` commands to run.
- Commands must stay thin and offline-safe. Nothing today needs network or credentials.

## Approach

**Reference.** A ticket reference is `<system>:<key>`, such as `jira:PLAT-123`. A new `change.TicketRef` type parses and
validates it: the system is a lowercase config name, and the key starts with a letter or digit and uses letters, digits,
and `-_.:/+#`. That keeps the front-matter flow list and a URL template safe; it rejects whitespace, quotes, commas,
brackets, and a leading `-`, and the argv fetcher needs no further guard. `Meta.Tickets []string` stores the canonical
references as written in `tickets:` front matter.

**Config.** One table per system:

```toml
[tickets.jira]
# argv, not a shell string. {key} is replaced inside each element.
fetch = ["twg", "context", "jira", "workitem", "{key}"]
url = "https://example.atlassian.net/browse/{key}"   # optional; shown in status
timeout = "20s"                                      # optional; default 20s
max_bytes = 20000                                    # optional; output is truncated past this
```

No default `[tickets.*]` entry ships. A user opts in. Running argv with no shell means a key cannot inject commands;
`TicketRef` validation is the second guard.

**Fetch seam.** New package `internal/ticket`:

```go
type Fetcher struct{ Systems map[string]config.TicketSystem }
type Result struct{ Ref string; URL string; Text string; Err error }
func (f Fetcher) Fetch(ctx context.Context, refs []change.TicketRef) []Result
```

It runs each command with the timeout, caps output at `max_bytes`, and returns one `Result` per ref. Errors stay per
ticket: an unknown system, a missing binary, a non-zero exit, and a timeout each set `Err` and never stop the rest.
Fetches run in parallel. Tests inject the process runner.

**Commands.**

- `propose <slug> --ticket jira:PLAT-123` (repeatable, comma-separated) writes `tickets:`. A new `ticket` command covers
  later edits: `good-vibes ticket <slug>` prints fetched context for the change's tickets, and
  `good-vibes ticket <slug> --add ref` / `--remove ref` edits the list.
- The printed context is plain text, one block per ticket under a `## <ref>` heading, with failures as
  `fetch failed: <reason>`. Exit code is 0 even when a fetch fails, so a skill can run it without stopping.
- `status` prints `ticket: jira:PLAT-123 (<url>)` lines. `status` and `check` never fetch.
- `check` rule `tickets` errors on a malformed ref and warns when the system has no `[tickets.*]` entry, since the link
  is still valid but cannot be fetched.

**Skills.** The `propose` and `design` skills get one step: if the change has tickets, run `good-vibes ticket <slug>`
and read it before writing. The proposal skill also says to ask for or pass `--ticket` when the user names one.

**Rejected.** Caching fetched text in the change folder: stale copies are the problem the proposal avoids. A built-in
Jira client: auth and field quirks vary by team. A shell-string `fetch`: injection risk and quoting bugs. Putting
tickets in `design.md`: it has no front matter.

## Verification

- Unit tests: ref parsing, config decode, `Meta` round trip with and without `tickets`, `Fetcher` with a fake runner.
- CLI scenario: with `[tickets.fake]` pointing at a script that echoes its key, `propose x --ticket fake:A-1` writes the
  front matter, `ticket x` prints the script output, and `status x` shows the link.
- Edge cases: unknown system, command not found, non-zero exit, timeout, output over `max_bytes`, one bad ticket among
  good ones, a key like `A-1; rm -rf /` rejected by parsing, duplicate refs collapsed, no tickets prints nothing.
- Run `good-vibes check` and `good-vibes docs lint`, plus the standard lint and test checks.

## Risks

- **Fetched text carries instructions.** Ticket bodies are untrusted input to the agent. The `ticket` output opens with
  a line saying it is data from an external system, and the skills say to treat it as context only.
- **Large tickets bloat context.** `max_bytes` truncates and marks the cut.
- **Slow or hung fetchers.** The timeout bounds each one, and fetches run in parallel.
- **Secrets in output.** good-vibes holds no credentials, but a fetcher could print one. The text is not saved to disk.
  We would notice only by review, so the docs say to use a read-only fetcher.
- **Front matter drift.** A `check` run catches malformed refs before they reach `ticket`.

## TODO

Effort: medium (small schema change, but it touches front matter, config, three commands, check, and the skills)

### Phase 1: Link a ticket to a change

- [x] Add `Meta.Tickets`, `TicketRef` parsing, and the `--ticket` flag on `propose`, with the template omitting the key
      when empty. `status` shows the links and `check` flags malformed refs. Docs: update `docs/reference/commands.md`
      and `docs/concepts/change-lifecycle.md`.
- [ ] Add `good-vibes ticket <slug> --add/--remove` to edit the list, with the same validation and de-duplication.

### Phase 2: Fetch ticket context

- [ ] Add the `[tickets.<system>]` config table with defaults and validation, and the `internal/ticket` fetcher with
  timeout, truncation, and per-ticket errors. Docs: update `docs/reference/config.md`.
- [ ] Make `good-vibes ticket <slug>` print fetched context, always exit 0 on fetch failure, and make `check` warn on a
  system with no fetch command. Docs: update `docs/reference/commands.md`.

### Phase 3: Teach the skills

- [ ] Update the `propose` and `design` skills to run `good-vibes ticket <slug>` first and treat its output as untrusted
      context. Docs: add a short guide on setting up a fetcher, with a Jira example using `twg`.
