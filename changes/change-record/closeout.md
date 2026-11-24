# Close-out

## Overview

A change's record now has one owner. `change.ReadRecord` takes a `FileSource`, a `Layout`, and a slug, and returns a
`Record` whether the change is closed or active. The CLI no longer builds four raw bodies, and the PR renderer no longer
knows that ADRs exist.

```mermaid
flowchart LR
  subgraph before[Before]
    CLI1[cli: pr-body / publish] -->|builds four paths, reads disk or git| RAW[four raw bodies]
    RAW --> R1[PR renderer: picks ADR or active, maps sections]
    D1[ADR assembly] --> ADR1[ADR]
    P1[ADR path and headings spelled in several files]
  end
  subgraph after[After]
    SRC[FileSource: DirSource or gitx.FilesAt] --> REC[change.ReadRecord]
    MAP[sections.go: one heading table] --> REC
    MAP --> D2[ADR assembly and summary writer]
    LOC[change.ADRFile / ADRPath] --> REC
    LOC --> D2
    CLI2[cli: pr-body / publish] -->|slug + source| REC
    REC -->|Record| R2[PR renderer: formats only]
  end
```

## Consequences

- **Easier:** adding or renaming a close-out section is one edit in `sections.go`. The ADR assembly, record reader, and
  run-summary writer read the same constants, so they cannot drift.
- **Easier:** `pr-body` and `publish` share one reading path. Both call `ReadRecord`, one over `DirSource` and one over
  the pushed revision, so closed, active, and git-revision output stay equivalent.
- **Easier:** record reading is tested through its interface. `MemSource` fixtures cover every case without git or the
  CLI, and the `renderADR` round-trip test ties the ADR writer to the reader.
- **Easier:** the PR renderer is a pure formatter. `RenderPRBody` takes a `Record` and returns a string.
- **Easier:** the ADR location is one function. `ADRFile` is the only place that spells the `.md` suffix, and `ADRPath`
  is the only place that joins it to a decisions folder.
- **Harder:** the two `FileSource` adapters must stay equivalent. `DirSource` maps only `fs.ErrNotExist` to missing,
  while `gitx.RevFiles` inherits `ShowAt`'s empty-versus-missing behavior.
- **Harder:** `ReadRecord` is lenient by design. A malformed close-out or summary yields empty record fields rather than
  an error, so a broken PR body surfaces as missing text, not a failed command.
- **Revisit:** a present but empty ADR counts as closed. The old loader fell back to the proposal on empty ADR bytes;
  the record reader does not.
- **Revisit:** `config.builtinSectionTitles` still repeats the shared heading names by hand because `config` cannot
  import `change`.

## Alternatives considered

- **Move the CLI loader into `change` unchanged.** Rejected: the renderer would still choose among four raw bodies and
  re-derive the section mapping, so the lifecycle knowledge would stay split.
- **Pass a `*gitx.Repo` into `change`.** Rejected: `change` sits below `gitx`, and the import would invert the layering.
  A small `FileSource` port keeps `change` free of git and lets tests use a map.
- **Widen `Record` to carry lens sections and close-out follow-ups.** Rejected: no current reader needs them, and the
  wider interface would be a guess. `close-step` can add fields when it has a reader.
- **Keep `RenderPRBody`'s error return for signature stability.** Rejected at the final gate: it could never fail, so
  callers carried a dead branch. The function now returns only a string.

## Implementation notes

- The design gave `RenderPRBody` an error return. The final gate found it advertised a failure that could not happen,
  so it returns a string and both callers dropped the check.
- The run-summary writer outlived the first pass still writing `## Phases` and `## Docs checked` as literals. The final
  fix moved both onto the shared constants, so the reader, ADR renderer, and summary writer now agree.
- ADR paths built for Windows kept backslashes. `recordPaths` now normalizes the ADR path with `filepath.ToSlash`, and
  the slash join in the orchestrator uses `path.Join`.
- An empty ADR wins over a stale active folder, and an empty committed file is reported as missing because `ShowAt`
  returns nil for both. No valid record file is empty, but `close-step` should decide the status semantics before it
  relies on an empty ADR.
- `pr-body` no longer validates the slug itself; `ReadRecord` validates first, so the duplicate check is gone.
- Limit for maintainers: `Record` carries only Context, Decision, Overview, Consequences, and Phases. Extra proposal
  sections still reach the ADR, but nothing else reaches the PR path.

## Follow-ups

- The `github-host-port` change should put link resolution behind a port and reuse `recordLayout` in `internal/cli`,
  rather than rebuilding change paths in the link resolver.
- The `close-step` change should call `change.ADRPath` for every ADR location and decide whether an empty ADR counts as
  closed, then make `ReadRecord` and the close checks agree.
- Make `FileSource` distinguish a missing file from an empty one if a reader needs it, and bring `gitx.RevFiles` in
  line with `DirSource`.
- Remove the hand-kept duplicate of section titles in `config.builtinSectionTitles`, or generate it from `change` so a
  renamed heading cannot go stale.
- Extend `Record` with the close-out follow-ups and lens sections once a reader such as a richer PR body or the close
  flow needs them.
