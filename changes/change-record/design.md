# Design: Read a change's record through one module

## Context

Three packages share the knowledge of what a change's record is:

- `internal/change/done.go` `renderADR` builds an ADR from `ProposalSections` (with the `Goals` alias), the repo's extra
  proposal sections, `CloseoutSections`, and the summary's `Docs checked`.
- `internal/change/prbody.go` `parsePRBodySource` takes `PRBodyInput{ADRBody, Proposal, Closeout, Summary}`. It reads
  Context, Decision, Overview, and Consequences from the ADR, or reads Context and Decision from the proposal, Overview
  and Consequences from the close-out, and Phases from the summary. `PRTitle` repeats the ADR-then-proposal choice.
- `internal/cli/prbody.go` `loadPRBodySourceAt` builds the four paths, and `readPRFileAt` reads each from disk or from
  `gitx.Repo.ShowAt(rev, rel)`. `cli/publish.go` `renderPRForRevision` calls it at the pushed revision.

The ADR file name `slug + ".md"` is joined by hand in `cli/prbody.go` (twice), `cli/done.go` (twice),
`change/depends.go`, `orchestrate/autoclose.go`, and `orchestrate/run.go`.

```mermaid
flowchart TD
  PRCMD[cli: pr-body] --> LOAD[cli: loadPRBodySourceAt]
  PUB[cli: publish renderPRForRevision] --> LOAD
  LOAD -->|disk or ShowAt| IN[PRBodyInput: 4 raw strings]
  IN --> PARSE[change: parsePRBodySource]
  IN --> TITLE[change: PRTitle]
  PARSE --> RENDER[change: RenderPRBody]
  DONE[change: renderADR] -.->|same headings, kept in step by hand| PARSE
```

Constraints: `change` must not import `gitx` or `config` (layers point down, and `change` sits below both today). The
link resolver (`resolvePRBodyLinksAt`, `ghRepoViewURL`) stays in `cli`; `github-host-port` reworks it next. Output must
not change.

## Approach

### Interface

All new names live in `internal/change`.

```go
// ADRFile is the file name of the ADR a change produces.
func ADRFile(slug string) string // slug + ".md"
// ADRPath is the ADR's path under a decisions folder.
func ADRPath(decisionsDir, slug string) string // filepath.Join(decisionsDir, ADRFile(slug))

// FileSource reads a project-relative, slash-separated path. A missing file
// returns ok == false and no error.
type FileSource interface {
    ReadFile(rel string) (data []byte, ok bool, err error)
}
func DirSource(projectDir string) FileSource // working tree
type MemSource map[string]string             // tests

// Layout says where changes and ADRs live, as project-relative slash paths.
// DecisionsDir is "" when no decision doc type is configured.
type Layout struct{ ChangesDir, DecisionsDir string }

// Record is what a change says about itself, closed or active.
type Record struct {
    Slug   string
    Closed bool // read from the ADR
    Title  string
    Context, Decision, Overview, Consequences, Phases string
    Paths  RecordPaths
}
// RecordPaths are project-relative slash paths for links. ADR is "" without
// a decisions folder. Paths are set whether or not the file exists.
type RecordPaths struct{ Proposal, Design, ADR string }

func ReadRecord(src FileSource, layout Layout, slug string) (Record, error)
func RenderPRBody(rec Record, links PRBodyLinks) (string, error)
func PRTitle(rec Record, fallback string) string
```

The git adapter lives in `gitx`, which `change` does not import; it satisfies `FileSource` by shape:

```go
func (r *Repo) FilesAt(rev string) RevFiles // RevFiles.ReadFile wraps ShowAt
```

### Shared section table

Heading names become constants in `change` in `sections.go` (`SectionContext`, `SectionGoals`,
`SectionGoalsAlias`, `SectionDecision`, `SectionOverview`, `SectionConsequences`, `SectionAlternatives`,
`SectionImplementationNotes`, `SectionFollowUps`, `SummaryPhasesHeading`, and `SummaryDocsHeading`).
`ProposalSections` and `CloseoutSections` are built from them, and `renderADR` and `isStandardProposalSection` use them.
One unexported table maps each `Record` field to its heading and the active file that holds it:

| Record field | Heading      | Active source | Closed source |
| ------------ | ------------ | ------------- | ------------- |
| Context      | Context      | proposal      | ADR           |
| Decision     | Decision     | proposal      | ADR           |
| Overview     | Overview     | close-out     | ADR           |
| Consequences | Consequences | close-out     | ADR           |
| Phases       | Phases       | summary       | none          |

Because `renderADR` copies each section under its own heading, the ADR heading equals the source heading. A round-trip
test holds that: for any active change, the record read from the rendered ADR equals the active record, minus Phases.

### Read flow

```mermaid
flowchart TD
  START[ReadRecord src, layout, slug] --> V{ValidateSlug}
  V -->|bad| ERR1[error]
  V --> HASDEC{layout.DecisionsDir set?}
  HASDEC -->|yes| ADR[src.ReadFile ADR path]
  ADR -->|read error| ERR2[error: read ADR]
  ADR -->|found| CLOSED[fill fields from ADR, Closed = true]
  ADR -->|missing| PROP
  HASDEC -->|no| PROP[src.ReadFile proposal]
  PROP -->|missing| ERR3[error: no ADR or active change found]
  PROP -->|found| ACTIVE[Context, Decision from proposal]
  ACTIVE --> CO[close-out if present: Overview, Consequences]
  CO --> SUM[summary if present: Phases]
  CLOSED --> T[Title = H1 of the file read]
  SUM --> T
```

Section bodies stay raw (comments and all). `RenderPRBody` already strips comments, so its output is unchanged.
`ReadRecord` is lenient: a missing section is an empty field, never an error. `PlanDone` keeps its own strict close-out
validation; `close-step` owns that.

### Callers

```mermaid
sequenceDiagram
  participant CLI as cli: pr-body / publish
  participant G as gitx: FilesAt
  participant C as change: ReadRecord
  participant L as cli: resolvePRBodyLinksAt
  participant R as change: RenderPRBody
  CLI->>G: FilesAt(rev) (publish) or DirSource(dir) (pr-body)
  CLI->>C: ReadRecord(src, layout from config, slug)
  C-->>CLI: Record
  CLI->>L: rec.Paths
  L-->>CLI: PRBodyLinks
  CLI->>R: RenderPRBody(rec, links)
  CLI->>C: PRTitle(rec, run.Title)
```

`loadPRBodySourceAt`, `readPRFileAt`, `readPRFile`, `prBodyLinkPaths`, `PRBodyInput`, and `parsePRBodySource` are
deleted. `resolvePRBodyLinksAt` takes `change.RecordPaths`; its body is untouched for `github-host-port`. A small cli
helper builds `Layout` from config so pr-body and publish share it. Every `slug + ".md"` site calls `ADRPath`, or
`path.Join(rel, ADRFile(slug))` for the slash-path one in `orchestrate/run.go`.

**Rejected:** moving `loadPRBodySourceAt` into `change` unchanged keeps the renderer choosing among four strings.
Passing a `*gitx.Repo` into `change` breaks the layering. A `Record` that also carries the extra lens sections and
close-out follow-ups would widen the interface for no current reader; `close-step` can add fields when it needs them.

## Verification

- Unit tests for `ReadRecord` over `MemSource`: closed, active with close-out and summary, active with only a proposal,
  no decisions folder, ADR wins over a stale active folder, `Goals` alias, neither file (error text unchanged), invalid
  slug, and a read error from the source.
- Round-trip test: render an ADR with `renderADR` from a fixture change, read both through `ReadRecord`, compare.
- `gitx` test: `FilesAt` returns a committed file, reports a missing one as `ok == false`, and handles a project in a
  subfolder of the repo.
- Golden check: before Phase 2, capture `pr-body` output for the existing `internal/cli/prbody_test.go` and
  `publish_test.go` fixtures; the same tests pass unchanged after (only setup that built `PRBodyInput` changes).
- `internal/change/prbody_test.go` cases convert from `PRBodyInput` to `MemSource` fixtures with the same expected
  bodies.
- The configured `implement.verify` checks (tests, lint, docs lint) pass.

## Risks

- **Silent output drift.** A changed field order or comment stripping changes PR text. The existing renderer tests
  compare full bodies, so drift fails loudly.
- **Git-revision paths.** `ShowAt` prefixes the project's subfolder; `FilesAt` must keep passing project-relative paths,
  or publish from a nested project finds no ADR. The `gitx` subfolder test catches it.
- **A read error masked as missing.** `DirSource` must turn only `fs.ErrNotExist` into `ok == false`, as `readPRFile`
  does today.
- **Collision with dependents.** `github-host-port` and `close-step` edit the same files next; keeping link resolution
  and close checks out of scope leaves them clean seams to build on.

## TODO

### Phase 1: One ADR path and one section table

Complexity: low (mechanical rename across known call sites; no new behavior or state) Risk: low (compiler and existing
done, depends, auto-close, and pr-body tests catch any slip)

- [x] Add `ADRFile` and `ADRPath` to `change` and replace every hand-joined `slug + ".md"` ADR path in `cli/prbody.go`,
      `cli/done.go`, `change/depends.go`, `orchestrate/autoclose.go`, and `orchestrate/run.go`, with a unit test for
      both functions
- [x] Add the section heading constants, build `ProposalSections`, `CloseoutSections`, `renderADR`,
      `isStandardProposalSection`, and `parsePRBodySource` from them, with the existing ADR and PR-body tests passing
      unchanged

### Phase 2: Read a change's record through one interface

Complexity: medium (spans change, gitx, and cli; the closed, active, and git-revision paths must stay exactly
equivalent) Risk: low (full-body renderer tests, cli pr-body and publish tests, and a new round-trip test catch any
drift)

- [x] Add `FileSource`, `DirSource`, `MemSource`, `Layout`, `Record`, `RecordPaths`, and `ReadRecord` with the shared
      field table, plus `gitx.Repo.FilesAt`; cover them with `MemSource` unit tests, the `renderADR` round-trip test,
      and the `gitx` subfolder test
- [x] Change `RenderPRBody` and `PRTitle` to take a `Record`; delete `PRBodyInput` and `parsePRBodySource`; switch
      `pr-body` and `publish` to `ReadRecord` and pass `rec.Paths` to the link resolver; delete `loadPRBodySourceAt`,
      `readPRFileAt`, and `readPRFile`; convert the renderer tests to `MemSource` fixtures with the same expected bodies
- [x] Docs: update `docs/concepts/change-lifecycle.md` "Drafting a PR body" to say pr-body and publish read one change
      record (closed from the ADR, active from proposal, close-out, and summary), and check `docs/reference/commands.md`
      still holds

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
