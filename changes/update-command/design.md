# Design: Add a safe repository update command

## Context

The CLI builds one Cobra root in `internal/cli/cli.go`; setup commands also appear in the generated command reference.
`runInit` in `internal/cli/init.go` loads the merged project config and drives an `initWriter`. That writer handles two
kinds of ownership:

- Agent instructions have an owned block, so `ensureAgents` can refresh it without touching the rest of the file.
- Skills, config, lint config, high-level docs, and site files share create-or-skip writers. The writer's `force` flag
  turns skipping into replacement.

Legacy migration runs before skill writing. It preserves hand-edited content while moving an old bare skill to its
prefixed name. Harness linking is separate and runs only for an explicitly selected harness. Calling `runInit` with
`force=true` therefore cannot express the update contract: it would also replace project-owned files.

## Approach

Add `updateCmd` beside `initCmd`, register it in the setup group, and give it the same repeatable `--harness` flag and
validation. Do not add `--force`: `update` itself is the deliberate choice to replace repo skills.

```mermaid
sequenceDiagram
  participant C as update command
  participant W as initWriter
  participant T as embedded templates
  C->>W: refresh managed AGENTS.md block
  C->>W: migrate legacy skill names
  loop each embedded skill
    C->>T: render latest skill
    C->>W: refresh repo skill only
  end
  opt harness selected
    C->>W: relink selected harness skills
  end
  Note over C,W: Never write config, rumdl, high-level docs, sites, or folders
```

`runUpdate` loads config the same way as `init`, but invokes only `ensureAgents`, `migrateSkills`, skill writing, and an
optional `linkSkills`. Its writer uses forced replacement for migration's harness-link handling and for selected links.
It does not call the config, lint-config, high-level-doc, site, ignore-file, or directory writers.

Generalize `writeSkills` with a refresh choice rather than duplicating template enumeration. Init keeps its current
`writeFileBytes` behavior. Update uses a focused `refreshFileBytes` method that:

- writes `created` when the skill file is absent;
- reads and compares an existing file, writes nothing and reports `unchanged` on equal bytes;
- replaces different bytes with the rendered template and reports `updated`;
- propagates read and write errors with the skill path.

Migration still preserves an old folder while renaming it. The immediately following update refresh intentionally
replaces that preserved prose with the latest embedded skill. This reconciles the two contracts without changing the
migration or ordinary init behavior. Repeated updates make no content changes, and existing same-directory symlink
protection continues to prevent harness-link loops.

## Verification

Test through the CLI harness:

- After init, customize the project config, lint config, high-level docs, an unrelated project file, and text outside
  the managed agent block. Make the managed block and several skills stale. `update` must replace only the managed block
  and skills, report their new state, and preserve every other byte.
- Include an edited repo skill and prove update replaces it; include a legacy bare skill and prove migration produces
  the latest prefixed version.
- Run with `--harness claude` and check new links target the refreshed repo skills. Run without the flag on an ordinary
  repo and check no harness folder is created.
- Run update twice and assert the second output reports unchanged instructions and skills rather than rewrites.
- Check missing skills are created, invalid harnesses fail before any write, and skill read failures are returned.
- Keep the existing init test suites unchanged to prove ordinary init and `--force` behavior did not move.

Run `go test ./...`, `golangci-lint run ./...`, `good-vibes docs generate`, `good-vibes docs lint`, and
`good-vibes check update-command`.

## Risks

The main risk is accidentally reusing the full init path and overwriting project config. The CLI preservation fixture
covers that boundary byte for byte. A second risk is reporting replacement as creation; the refresh writer has distinct
created, updated, and unchanged cases. Legacy migration followed by refresh is intentionally destructive to old skill
edits only under the explicit update command; tests and command help must both state that behavior.

## TODO

Effort: easy (one CLI composition and a focused writer seam, with existing migration and linking behavior reused)

### Phase 1: Add the repository update path

- [x] Add and register `good-vibes update [--harness claude]`, refresh only managed agent instructions and repo skills,
      preserve project-owned files, and cover replacement, legacy migration, linking, no-harness, idempotence, and
      errors through the CLI harness.
- [x] Docs: document the update path and its overwrite/preservation contract in `docs/reference/commands.md` and
  `docs/guides/getting-started.md`, refresh generated command tables and indexes, and run the full checks.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
