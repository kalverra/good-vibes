# Close-out

## Overview

Every copy good-vibes writes now carries the version that wrote it, and one package both writes and judges those copies.

```mermaid
flowchart LR
  INIT[init] --> W[managed.Copies and Stamp]
  UPD[update] --> W
  W --> SK[repo skills:<br/>body plus version comment]
  W --> AG[AGENTS.md block:<br/>body plus versioned notice]
  SK --> INS{managed.Inspect<br/>body first, stamp second}
  AG --> INS
  BIN[running binary version] --> INS
  INS -->|older, missing, edited, differs| CHK[check: one managed-* warning per state]
  INS -->|newer| CHKN[check: managed-newer advice to upgrade]
  INS --> NOTE[implement: note: lines on stderr]
  INS -->|newer and no flag| REF[update refuses before writing]
  CHK --> HOOK[git hooks and CI]
```

`check` runs the comparison in the full, slug, and `--fast` paths. `implement` prints the same findings before the plan
or start screen. `update` refuses a downgrade unless `--allow-downgrade` is passed. Copies under a copied
`.claude/skills` folder are judged too, and their advice names `update --harness claude`.

## Consequences

- **Easier:** drift now shows where people already look. Hooks and CI run `check`, so an old repo warns without anyone
  asking, and an implement run states the problem before it starts.
- **Easier:** each warning is one line per state and names the fix, with singular or plural wording, `no stamp` for
  pre-stamp copies, and the harness flag for copied harness skills.
- **Easier:** `update` cannot silently downgrade a repo written by a newer release; it refuses before creating or
  touching anything.
- **Easier:** one `managed` package defines the copies, the stamp, the block wrapper, and the "equal body keeps its
  stamp" rule, so writers, `check`, `implement`, `update`, and the test helpers cannot drift apart.
- **Harder:** every existing repo reports a warning once until someone runs `update`, and the first such update rewrites
  all copies once to add stamps even when the text already matches.
- **Harder:** a `dev` or commit-hash build cannot order itself against a differing copy. It reports `differs` with
  conditional advice, and this repo's own `dev` stamps stay in place until a release changes the text.
- **Harder:** plain `update` still leaves an existing copied harness skill alone, so that user must know about
  `--harness claude`; the harness path and advice are specific to Claude's folder.
- **Revisit:** a warning's skill count includes copied harness skills, so "3 skills" can mean repo skills plus harness
  copies rather than three `.agents` skills.
- **Revisit:** a stamp records the version that last changed the text, not the last binary to run `update`; a current
  copy can carry an older stamp by design, which may read as stale.
- **Revisit:** `--allow-downgrade` applies to the whole repo and the refusal names only one newer stamp when copies came
  from more than one newer release.

## Alternatives considered

- **A committed record file with hashes, like the Herdr mod.** It would add a file every repo carries and every merge
  touches. An inline stamp travels with the copy it describes and needs no extra file.
- **Comparing stamps alone.** A local or commit-hash build would warn on every repo whose text already matches. The
  body-first comparison keeps the common case quiet and reads the stamp only to choose a direction.
- **A front matter key for the stamp.** Harnesses parse skill front matter, and an unknown key could make one reject the
  skill. An HTML comment is inert.
- **One warning per file.** Nine skills would mean nine lines in every hook. Grouping by state says the same thing in
  one line per state.
- **Updating the copies automatically during `check`, `fix`, or a run.** `update` overwrites files, so a person chooses
  when that happens.
- **Failing the check instead of warning.** Out-of-date skills are a gap in rules, not a broken repo, and blocking a
  commit would be too strong; a team that wants a hard stop can set `min_version`.
- **Changing plain `update` to refresh copied harness folders instead of naming the flag.** The round-1 fix kept
  `update`'s existing behavior and made the message truthful, which was the smaller change.

## Implementation notes

- The design said an equal unstamped body could stay untouched. That left this repo's copies unstamped, so phase 2
  changed `update` to add a stamp when the body matches but no stamp exists. An existing stamp still stays on an
  unchanged body. The test and the design's risk and verification sections were corrected.
- The round-1 review found two message bugs in the first implementation: unstamped copies printed a blank version, and
  copied harness skills advised a plain `update` that never refreshes them. The messages now say `no stamp` and
  `update --harness claude`, with tests for both.
- The same review found the `AGENTS.md` block format and the write decision repeated in `cli`, `managed`, and two test
  helpers. They now live in `managed.WrapBlock` and `managed.NeedsWrite`. That made the package's surface larger than
  the design sketched: `Body`, `WrapBlock`, `NeedsWrite`, `StampVersion`, `Report.WithState`, `IsHarnessPath`, and the
  block constants are exported.
- When several copies are newer, the refusal reports the first newer stamp it finds, which is enough to show the
  direction but not the full set.
- `docs/reference/commands.md` hit its line budget after the new prose; its `budget.max_lines` rose from 782 to 793
  across the tasks.
- Running `update` in this repo stamped the copies with `dev` because `go run` builds without a release version. A
  later semver binary leaves those stamps alone while the text matches.

## Follow-ups

- Run `good-vibes update` in the six repos the proposal names (`parlay-club`, `todoist-jira-sync`, `agents-personal`,
  `pr-triage`, `agents`, `testrig`) and confirm `check` is quiet in each; the rollout was not part of this change.
- Separate copied harness skills from repo skills in the warning subject, or call the group "copies", so a count cannot
  mix the two.
- Decide whether plain `update` should refresh an existing copied harness folder, removing the need for a harness flag
  in the warning.
- Generalize harness copy detection and advice beyond `.claude/skills` when another harness copies skills instead of
  linking them.
- Report every distinct newer version in the `update` refusal, or list them, when copies came from more than one newer
  release.
- Revisit the advice for `differs` under a `dev` or commit-hash binary now that the local build case is common in this
  repo.
