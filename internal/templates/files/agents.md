# Agent instructions

This repo uses **good-vibes** for change planning. Every change moves through
three steps: Propose, Design, Implement + Document.

## The flow

1. **Propose.** A change starts in `changes/<slug>/proposal.md`. It says *why*
   the change is worth making and *what* problem it solves. No implementation
   detail.
2. **Accept.** A person accepts the proposal with
   `good-vibes accept <slug> --by <names> --in <review-url>`. Agents do not
   accept their own proposals.
3. **Design.** `changes/<slug>/design.md` says *how* the change works, and its
   `## TODO` section lists the phases and tasks in order.
4. **Implement.** Work through the TODO phases. Update `docs/` in the same
   change, then write the phase handoff in `changes/<slug>/handoffs/`.
5. **Done.** The change closes with an ADR in `docs/decisions/` and moves to
   `changes/archive/`.

## Skills

- `.agents/skills/propose` — write a proposal
- `.agents/skills/design` — write a design and its TODO phases
- `.agents/skills/implement` — implement a phase
- `.agents/skills/docs` — update living docs

## Rules

- Read the change folder before writing code. The design is the contract.
- Never tick checkboxes in `design.md` unless you are implementing that change.
  The implement flow and the binary own the checkboxes.
- `docs/` describes the system as it is now. A change updates the docs it
  invalidates; it does not append history.
- Do not edit `design.md` while a `good-vibes implement` run is active. The
  worktree's copy is the truth.
- Keep commands thin: prefer `good-vibes` commands over hand-editing status,
  archive, or ADR files.

## Commands

```sh
good-vibes status                 # list active changes
good-vibes check                  # validate proposals, designs, and docs
good-vibes propose <slug>         # scaffold a proposal
good-vibes accept <slug> --by a,b --in <url>
good-vibes design <slug>          # scaffold or confirm a design
good-vibes config show --origin   # where each setting came from
```
