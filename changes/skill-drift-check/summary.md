---
slug: skill-drift-check
run: 20261204-175851-skill-drift-check
outcome: done
generated: 2026-12-04T18:32:24Z
---

# Run summary: skill-drift-check

## Outcome

- Status: done
- Branch: skill-drift-check
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 30m19s
- Cost: $1.01
- Fresh input tokens: 619109
- Cache read tokens: 25845803
- Cache write tokens: 109359
- Output tokens: 162743

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 25249419 | $0.52 |
| claude-sonnet-5-5 | 1487595 | $0.50 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 14m39s | 48% |
| Worker commands | 6m5s | 20% |
| Worker other | 1m22s | 5% |
| Gate checks | 6m41s | 22% |
| Review | 1m32s | 5% |
| Other | 1s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `git status --short && go test ./...` | other | 1 | 1m0s |
| `go test ./internal/orchestrate/ ./internal/cli/ && GOOD_VIBES_HERDR_CHECK=1 go test -count=1 -run '^TestCheckEmbeddedMod$' ./internal/herdr/ && go mod tidy -diff` | test | 1 | 56s |
| `go test -short ./...` | test | 3 | 47s |
| `go run ./cmd/good-vibes docs lint && rumdl check docs/guides/agent-access.md GLOSSARY.md && go test -short ./...` | other | 1 | 18s |
| `go test ./internal/managed/ ./internal/cli/ ./internal/templates/` | test | 2 | 17s |

Duplicate work:

- `go test -short ./...`: 3 runs, 47s; the gate ran `test` 4 times, 4m2s.
- `go run ./cmd/good-vibes docs lint`: 10 runs, 3s; the gate ran `docs` 4 times, 1s.
- `go run ./cmd/good-vibes fix --fast --no-checks`: 2 runs, 2s; the gate ran `gv-fix` 6 times, 7s.
## Phases

### Phase 1: Stamp the copies good-vibes writes

Tasks:

- [x] Add `internal/managed` with `Copies`, `Stamp`, and `Inspect`. Have `init` and `update` write stamped skills and a stamped `AGENTS.md` notice, restamping only when the body changes. Docs: add the **Managed copy** term to `GLOSSARY.md`, and describe the stamp in `docs/guides/agent-access.md`.
- [x] Make `update` refuse when any copy is newer than the binary, with `--allow-downgrade` to override. Docs: update the `update` entry in `docs/reference/commands.md` and the "Update an existing repo" section of `docs/guides/getting-started.md`.

Phase totals: 2 checkpoints, 14m0s, $0.23, 11420116 input / 70296 output / 11167984 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/managed` with `Copies`, `Stamp`, and `Inspect`. Have `init` and `update` write stamped skills and a stamped `AGENTS.md` notice, restamping only when the body changes. Docs: add the **Managed copy** term to `GLOSSARY.md`, and describe the stamp in `docs/guides/agent-access.md`.

- Added `internal/managed` with `Copies`, `Stamp`, `Body`, and `Inspect`, plus `Copy`, `Kind`, `State`, `Result`, and
  `Report`. Inspect compares the body first and reads the stamp only for a differing body.
- `init` and `update` now render through `managed.Copies` and `managed.Stamp`, writing a stamped comment after each
  skill's front matter and a versioned managed notice in the `AGENTS.md` block.
- `update` leaves a copy alone when its unstamped body already matches, so a release whose text did not change does not
  rewrite a stamp.
- Tests cover current, missing, older, newer, edited, differs, pseudo-version, symlinked and copied harness folders, the
  init/Inspect round trip, and the unstamped-but-equal update case.
- Documented the **Managed copy** term in `GLOSSARY.md` and the stamp behavior in `docs/guides/agent-access.md`.

### Task 2: Make `update` refuse when any copy is newer than the binary, with `--allow-downgrade` to override. Docs: update the `update` entry in `docs/reference/commands.md` and the "Update an existing repo" section of `docs/guides/getting-started.md`.

- `update` now inspects the repo's managed copies before writing and refuses when any copy is `newer` than the running
  binary, naming the newer and binary versions and pointing at `--allow-downgrade`.
- Added the `--allow-downgrade` flag and an example to `update --help`; the refusal runs before any file or folder is
  created.
- `edited` and `differs` copies still refresh, because the newer side is unknown or the edit is local.
- Tests cover a `v9.0.0` copy refusing an `v0.1.0` binary, `--allow-downgrade` replacing it, and an edited or non-semver
  stamp not blocking.
- Updated the `update` entry in `docs/reference/commands.md` (including the generated command table) and the "Update an
  existing repo" section of `docs/guides/getting-started.md`.

### Phase 2: Report drift in check and implement

Tasks:

- [x] Add `check.Options.Version` and `check.Managed`, run it in both `check` paths including `--fast`, and print one `managed-*` warning per state. Docs: update the `check` entry in `docs/reference/commands.md` and the hooks section of `docs/guides/git-hooks.md`.
- [x] Print the same lines as `note:` from `implement` before the plan or start screen. Run `update` in this repo so its copies are stamped. Docs: update `docs/concepts/implement-sessions.md`.

Phase totals: 3 checkpoints, 15m22s, $0.76, 14688902 input / 85547 output / 14256819 cache read / 109359 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `check.Options.Version` and `check.Managed`, run it in both `check` paths including `--fast`, and print one `managed-*` warning per state. Docs: update the `check` entry in `docs/reference/commands.md` and the hooks section of `docs/guides/git-hooks.md`.

- Added `check.Options.Version` and `check.Managed`, which runs `managed.Inspect` and returns one warning per non-current
  state: `managed-missing`, `managed-older`, `managed-newer`, `managed-differs`, and `managed-edited`.
- The `check` command calls it after either path, so the slug check, the full check, and `--fast` all report drift. An
  absent or current repo stays quiet.
- Each warning names the first file as its path, uses a singular or plural subject and verb, and lists up to five other
  files followed by a count. A test covers a full stale repo printing one line for nine skills and the `AGENTS.md` block.
- Tests cover every state from `check.Managed`, a quiet current and empty repo, the full command and `--fast`, and the
  single-change path.
- Updated the `check` short and long help, the `check` entry and prose in `docs/reference/commands.md`, the generated
  command table, and the "What runs when" section of `docs/guides/git-hooks.md`.

### Task 4: Print the same lines as `note:` from `implement` before the plan or start screen. Run `update` in this repo so its copies are stamped. Docs: update `docs/concepts/implement-sessions.md`.

- `implement` calls `check.Managed` before it prints the plan or opens the start screen, and prints each finding to
  stderr as `note: managed-<state>: <message>`.
- A test covers `implement --print` on a stale repo: it prints the note and still writes the plan.
- `update` now stamps a matching copy that has no stamp, so this repo's skills and `AGENTS.md` block are stamped.
  Running `update` here wrote `<!-- good-vibes dev -->` to every skill and `dev` in the `AGENTS.md` notice.
- `docs/concepts/implement-sessions.md` describes the note. The update docs and the design risk now say that an
  unstamped matching copy gains a stamp once.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/change-lifecycle.md — still true: it describes change structure checks and the proposal-to-ADR flow; the managed-copy warning is documented in `docs/reference/commands.md` and `docs/guides/git-hooks.md`, and nothing here says `check` reads only change files. (claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the `init.go` edits touch the skill and `AGENTS.md` writers, not the Hugo or MkDocs starters or `--site`, so the publishing steps hold. (claude@claude-sonnet-5-5)
