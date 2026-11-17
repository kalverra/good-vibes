## Done

- `landSession.printDone` now prints `closeHint(dir, slug)`, which reads `changes/<slug>/closeout.md` in the main tree
  after the landing.
- The three states print the design's exact lines: a draft says to read it and delete `draft: true`, a close-out with no
  marker says `good-vibes done <slug>`, and a missing one names the close skill before `done`.
- `TestCloseHintNamesTheNextStep` pins all three lines, and `TestCloseHintNamesThingsThatExist` resolves `done` through
  the command tree and checks `templates.SkillNames()` ships `close`.
- `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` describe the hint and its three cases instead of
  the old `good-vibes close <slug>` command.

## Deviations

- A read error other than a missing file is treated as the missing case. The design's table only covers exists, draft,
  and missing; the fallback is safe because writing the close-out is still the right step and `done` names the real
  error. The approach section records it.

## Open issues

- The non-interactive landing paths (`good-vibes commit --merge|--checkout`, and a configured `merge` or `checkout` that
  lands without the screen) still print no `next:` line. Only `landSession` printed the old hint, and this task changed
  only that path. A person landing from `commit` gets no hint.
- `land-batch` is a separate change with a proposal only, so nothing calls `closeHint` besides `printDone` today.

## Next-phase notes

- `closeHint(dir, slug)` needs no run and no config, so `land-batch` can call it once per slug after its landing.
- Its hint strings are what the docs quote verbatim; changing the wording means updating
  `docs/reference/commands.md` and the landing section of `docs/concepts/orchestrated-runs.md` too.
