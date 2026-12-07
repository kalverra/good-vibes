# Task 7

## Done

- `gv-propose` now names its three paths: critique a proposal that already holds a person's prose without rewriting it,
  draft one on request with `--no-prompt`, or answer a consult brief's role rules. The drafting steps and agent guidance
  (Mermaid Before/After pair, ratings rubric, front matter rules) stay in the skill.
- `gv-design` treats prose in Key decisions as settled, fills the section itself only when it is empty and says so in its
  reply, reads `changes/<slug>/consults/` before exploring, and limits exploration to `good-vibes docs for` on the parts
  Key decisions names.
- Refreshed `.agents/skills/gv-propose/SKILL.md` and `.agents/skills/gv-design/SKILL.md` from the embedded templates.

## Deviations

- The task names `good-vibes fix` to refresh managed copies, but `fix` does not touch skills in this tree; `good-vibes
  update` is the command that refreshes them. Used `good-vibes update`.

## Open issues

- Skill behavior is prose, so nothing beyond template lint and guide rendering asserts the branch each skill takes. The
  three paths are guidance, not code.
- The consult command does not load the skill itself; its brief already carries the role rules, so the third path matters
  only when a harness loads `gv-propose` beside a brief.

## Next-phase notes

- Task 8's `README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md` edits should describe the same split these skills now follow:
  people write the proposal and Key decisions, agents write the design's mechanics and later prose.
- A repo with older `.agents/skills` copies needs `good-vibes update` before its agents see these paths.

## Commit

docs(skills): split propose and design by owner

People now write the proposal and the design's Key decisions, so the skills must stop assuming an agent writes
everything. Each skill names the path it is on, consults the notes a person's questions produced, and leaves a person's
choices alone.
