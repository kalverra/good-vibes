# Close-out

## Overview

```mermaid
flowchart LR
  G["gv-fix gate check<br/>added in code, auto_fix defaults on"] --> F
  H["pre-commit snippet<br/>fix --fast --stage"] --> F
  P["person or agent"] --> F
  F["good-vibes fix"] --> S["ADR folders -> summaries -> dates -><br/>Markdown -> configured fixers -><br/>generated regions -> docs index"]
  S --> I["derived outputs:<br/>llms.txt, areas/*.txt, nav"]
  S --> W["wrote &lt;path&gt; / ok<br/>--stage restages owned or staged paths"]
  M["lane landing / base sync"] --> D["fix.Derived"]
  D --> I
  M -->|"only derived conflicted"| L["land or sync, no integration round"]
  M -->|"mixed conflict"| R["worker resolves hand-written paths;<br/>the next fix regenerates derived ones"]
  F -.->|"check stays read-only"| C["check: reports only"]
```

`fix.IsDerived` is the single predicate that classifies derived files. The stager, lane landing, base sync, and forecast
all call it, so staging and merge-time regeneration cannot drift apart.

## Consequences

- **Easier:** a worker's gate now fails only on work that needs judgment. Newlines, stale maps, drifted regions, and
  summary shape are rewritten before the reading checks run.
- **Easier:** every repo gets the gate step from the binary. `init` and `update` add no `gv-fix` entry, and a project
  that pins its own `gv-fix` check keeps it.
- **Easier:** two lanes that both add a doc land with no integration round. The conflict in `llms.txt` is regenerated
  from the merged docs instead of merged by hand, and a forecast no longer warns about it.
- **Easier:** commits get the rewrite too. The three hook snippets run `fix --fast --stage` before `check --fast`, so a
  cleanly staged file or a derived file is restaged with the fix, while a partial stage is listed and left alone.
- **Harder:** one more unattended writer. A wrong write or a wrong ADR move reaches the docs tree without a person in the
  loop; the defenses are byte-compared writes, idempotence tests, and the next reading check.
- **Harder:** the gate is slower. `--fast` drops the generated-region step and `Paths` skip the row when no doc changed,
  but the per-turn gate now has a fix row on runs that touch Markdown.
- **Harder:** the built-in row depends on the installed binary. `gv-fix` calls `good-vibes` from `PATH`, so a run driven
  by a newer source build can fail the row with an unknown-command error unless the project overrides it by name.
- **Revisit:** how the built-in check finds its binary, and whether a mixed sync should name the derived files it
  regenerated in its verification summary.

## Alternatives considered

- **`check --fix`:** would keep one command, but it makes the read-only contract that CI and `--fast` rely on write
  files. Rejected for a separate `fix`; `check` still reports only.
- **A git merge driver for `llms.txt`:** fixes the conflict at its source, but every clone and run worktree would need
  per-machine setup. Regenerate-after-merge needs none.
- **Stop committing `llms.txt`:** removes the conflict but takes away the read-first map an agent needs on a plain
  checkout. Rejected; the file stays in the tree.
- **Have agents run `docs index` and the formatters from the skills:** spends prompt space and still depends on the
  agent remembering. The binary owns the rewrite instead, and the skills only say to call it.
- **Run the configured fixers from inside the built-in check:** the gate already runs every `fix = true` check in config
  order with its own path guard and records, so a second run would double every formatter. The built-in passes
  `--no-checks`; a person or hook still gets them.
- **Resolve derived conflicts during checkpoint rebase:** needs tree surgery on trees that are not checked out, to save a
  worker turn the existing fold into a sync already avoids.
- **Have `update` edit the hook manager's file:** would make upgrades complete, but the file belongs to the project and
  the person and comes in three formats. A bad rewrite breaks every commit, so `update` prints one notice and writes
  nothing.
- **Write a `gv-fix` check into `good-vibes.toml` at `init`:** every existing repo would still need a migration, and a
  later command change would need another. A check added in code follows the binary.

## Implementation notes

- The plan described staging as an `Options.Stage` flag. It lives in a `fix.Stager` built before `Run`, because the rule
  needs a pre-run snapshot of unstaged edits, and only the ADR-folder step knows which new path replaces a removed one.
- The plan said a mixed conflict saves only the hand-written paths. `IntegrationProblem` gained a `Derived` list as well,
  because the integration prompt names those files and a resume must show the same line.
- The stager first classified derived files by the index step's written paths, since `IsDerived` landed a phase later.
  Phase 3 replaced that with the shared predicate — the two rules would have disagreed on a file the index did not
  rewrite this run.
- `VerifyConfig` is shared by `implement.verify` and `implement.final.verify`, so the new `auto_fix` switch also exists
  as `implement.final.verify.auto_fix`. The per-turn key stays the master switch; the final key can turn the step off
  for the final gate alone.
- `lefthook` runs commands by `priority`, not file order, so the snippet sets a priority that keeps `fix` ahead of
  `check`. Line order alone would not guarantee it.
- With `implement.verify.auto_fix = false`, the conflict split still keeps the worker from being asked to resolve a
  derived file, but the file keeps its conflict markers until someone runs `good-vibes fix`.
- A nil changed set means "no filter", so a project that is not a git repository gets a whole-tree Markdown pass rather
  than an error. `--stage` scopes the same steps to the staged set.
- `fix.IsDerived` treats any `.txt` file under the docs root whose parent folder is named `areas` as derived. A
  hand-written file placed there would be overwritten on conflict; that location is already outside the convention the
  index writes.
- `update`'s hook notice matches the literal commands `good-vibes check` and `good-vibes fix`. A wrapper that hides
  either command inside another tool would not be seen.

## Follow-ups

- Have the built-in `gv-fix` check call the running executable's own path instead of `good-vibes` from `PATH`, so a
  source run never fails the row with an unknown command.
- Add the derived files a mixed sync regenerates to `Sync.Resolved`, so the final verification summary names them.
- Broaden `hookNotices` past the literal `good-vibes check` and `good-vibes fix` strings, covering wrapped commands
  such as `pnpm exec good-vibes check`.
- Make `check` warn when a `.txt` file under the docs `areas/` folders is not one the index writes, so a hand-written
  file there is caught before a conflict overwrites it.
- Cover the `auto_fix = false` mixed-conflict path in a run-level test that asserts the marker stays until `fix` runs,
  so the documented limit is pinned rather than only described.
