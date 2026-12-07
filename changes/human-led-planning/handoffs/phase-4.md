# Phase 4: Phase 4: Skills and the person-or-agent split

## Done

### Task 7: Rewrite `gv-propose` with the critique, draft (`--no-prompt`), and consult-brief paths.…

- `gv-propose` now names its three paths: critique a proposal that already holds a person's prose without rewriting it,
  draft one on request with `--no-prompt`, or answer a consult brief's role rules. The drafting steps and agent guidance
  (Mermaid Before/After pair, ratings rubric, front matter rules) stay in the skill.
- `gv-design` treats prose in Key decisions as settled, fills the section itself only when it is empty and says so in its
  reply, reads `changes/<slug>/consults/` before exploring, and limits exploration to `good-vibes docs for` on the parts
  Key decisions names.
- Refreshed `.agents/skills/gv-propose/SKILL.md` and `.agents/skills/gv-design/SKILL.md` from the embedded templates.

### Task 8: Amend `ARCHITECTURE.md`: the Invariants paragraph and ownership diagram say people…

- `ARCHITECTURE.md` now says people write the proposal and the design's Key decisions, and agents write the design's
  mechanics, handoffs, close-outs, and living docs. The Invariants paragraph names the split, and the ownership diagram
  gives people the proposal, Key decisions, and acceptance fields.
- `GLOSSARY.md` redefines **Planner** as the person or agent that writes a proposal or design.
- `README.md` shows the split in the flow diagram (a person answers the proposal's questions and sets Key decisions, an
  agent fills in the design), in the Propose and Design sections, and in the quickstart's `propose` line.

## Deviations

### Task 7

- The task names `good-vibes fix` to refresh managed copies, but `fix` does not touch skills in this tree; `good-vibes
  update` is the command that refreshes them. Used `good-vibes update`.

### Task 8

- Went past the named spots where the surrounding text would otherwise contradict the new split: the `ARCHITECTURE.md`
  Overview sentence and its `AGENT -->|design mechanics|` edge, the README intro sentence, the Core Philosophy bullets,
  and the flow diagram's `D3 --> I1` wiring after the Design step gained a node. Docs lint still passes.

## Open issues

### Task 7

- Skill behavior is prose, so nothing beyond template lint and guide rendering asserts the branch each skill takes. The
  three paths are guidance, not code.
- The consult command does not load the skill itself; its brief already carries the role rules, so the third path matters
  only when a harness loads `gv-propose` beside a brief.

### Task 8

- None from this task.

## Next-phase notes

### Task 7

- Task 8's `README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md` edits should describe the same split these skills now follow:
  people write the proposal and Key decisions, agents write the design's mechanics and later prose.
- A repo with older `.agents/skills` copies needs `good-vibes update` before its agents see these paths.

### Task 8

- The repo's high-level docs now agree with the skills and the change-lifecycle concept. Any later wording change to the
  split should move through a proposal that amends `architecture`, `glossary`, and `readme` together.
- `README.md`'s quickstart still reads `design rate-limit-api # scaffold, then run again to validate design.md`. It stays
  accurate, but a later docs pass could mention the Key decisions questions there too.

## Files touched

- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `README.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-7, task-8
- Verify: verify passed: gv-fix 300ms, markdown 0s; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 3; verify failures: 0
