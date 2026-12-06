---
slug: review-and-security-docs
status: proposed
created: 2026-11-25
complexity: medium
risk: medium
amends: [architecture, readme]
area: docs
---

# Add SECURITY.md as a high-level doc

## Context

Two kinds of repo knowledge have no home today. `default-review-standards` now covers the first, what a reviewer should
look for, with root and nested `REVIEW.md` files. This change keeps the second: the security model.

**What the system promises about security.** Nothing says who the system trusts, what it guarantees, and what it leaves
to the user. A reviewer or a scanner has to guess. It reports a "vulnerability" in something the design treats as
trusted, or it misses a promise the design makes. A lens named `threat-model` could carry this, but a lens is a section
in one change, not a standing model of the repo.

Both are common practice now. The research below shows it.

| Practice | Who does it | What it shows |
|---|---|---|
| A root `REVIEW.md` of review-only rules | [Claude Code Review](https://code.claude.com/docs/en/code-review-customize), [Qodo](https://docs.qodo.ai/governance/use-review-md), [Kilo](https://kilo.ai/docs/automate/code-reviews/overview) | A real convention, not a spec. Three tools read the same name. It holds what changes review behavior: what counts as severe, what to skip, what to always check. General project context stays in the main instruction file. |
| Review rules inside `AGENTS.md` | [OpenAI Codex](https://developers.openai.com/blog/custom-code-review-rules-for-codex) | The same idea under a different name. OpenAI's eval: rules recovered 98% of required findings, against 58% with none. Its advice: keep rules few, state the invariant, and leave mechanical checks to CI. |
| Repo-wide and per-path review instructions | [GitHub Copilot](https://docs.github.com/en/copilot/tutorials/customize-code-review) | Short, imperative bullets work. Files past about 1,000 lines degrade. Vague asks ("be more accurate") add noise. |
| `SECURITY.md` as a signpost to a threat model | [Apache Tomcat](https://apache.googlesource.com/tomcat/+/HEAD/AGENTS.md), Apache Struts ([VirtusLab write-up](https://virtuslab.com/blog/ai/hardening-the-loop-security-good-practises-for-agentic-development/)) | Agents are told to read the security model before they report. Files list trust boundaries, guarantees, and known non-findings. Struts tested its model against its last five bulletins; three would have been closed as non-findings. |
| Threat model as scan context | [OpenAI's security tooling](https://learn.chatgpt.com/docs/security/threat-model.md), [Anthropic's threat-model skill](https://www.skills.sh/anthropics/defending-code-reference-harness/threat-model/security/agent-trust-hub) | Entry points, trust boundaries, sensitive data, and areas needing care. Tools use it to rank findings. |
| Instruction files are an attack surface | [CSA research note](https://labs.cloudsecurityalliance.org/research/csa-research-note-agent-instruction-file-poisoning-20261027/), [OWASP](https://cheatsheetseries.owasp.org/cheatsheets/AI_Agent_Security_Cheat_Sheet.html) | Anyone who can write to the repo can rewrite what agents trust. Review rules and security claims should not change without a person looking. Claude Code Review reads `REVIEW.md` from the base branch for this reason. |

Two caveats. No spec governs either file; these are conventions that tools happen to share. And on GitHub, `SECURITY.md`
already means "how to report a vulnerability privately." Any use of the name has to keep that job.

```mermaid
flowchart LR
  LENS[lens guidance] --> REVIEWER
  REVIEWER -.->|guesses| SEC[security: trust, guarantees, non-findings]
```

## Goals and non-goals

**Why now:** reviewers are the main quality gate for agent-written code, and the repo is where their guidance belongs.
The convention is spreading across tools, so a file written once serves good-vibes reviewers, outside review tools, and
people.

**Success looks like:**

- A repo can state its security model in one root file: who it trusts, what it guarantees, what it does not, and which
  reports are not findings. It also keeps the file GitHub expects: how to report a vulnerability.
- Agents that write proposals and designs read the security model first, and a change that crosses a trust boundary has
  to say so.
- `SECURITY.md` is scaffolded by `init`, linted for shape, and short enough to read in one sitting.
- The security file is guarded like the architecture doc: its promises change only under an accepted proposal.
- This repo gets its `SECURITY.md`, written for it.

**Non-goals:**

- Generating the file from code. Its value is judgment.
- `REVIEW.md`, root or nested. `default-review-standards` owns it.
- Moving the user's general coding standards into the repo. They stay a user-level default; the repo file adds to them.
- Enforcing security in code. The file states the model; tests, scanners, and the final gate still do the checking.
- A full threat-modeling method (STRIDE, attack trees, per-feature models). A change that needs one can still use a
  lens.
- Per-directory copies of `SECURITY.md`. One root file, until a repo outgrows that.

## Decision

Add `SECURITY.md` as a high-level doc beside `ARCHITECTURE.md` and `GLOSSARY.md`, using the mechanism that already
exists for them. Agents that propose and design read it first, and it is guarded.

```mermaid
flowchart LR
  subgraph Before
    BA[proposal and design agents] --> BARCH[architecture, glossary]
  end
  subgraph After
    AA[proposal and design agents] --> AARCH[architecture, glossary]
    AA --> ASEC[SECURITY.md]:::new
    AG{check and final gate} -->|edit needs accepted amends| ASEC
  end
  classDef new stroke-width:3px
```

**`SECURITY.md`: one file, kept to GitHub's meaning.** The file opens with how to report a vulnerability, then states
the model: trust boundaries (a diagram), guarantees, explicit non-guarantees, and known non-findings. Struts splits this
across `SECURITY.md` and `THREAT_MODEL.md`. One file is simpler to guard, read, and keep true, and `SECURITY.md` is the
name scanners and GitHub already look for. It is guarded like the architecture doc, because a promise that an agent can
edit in passing is not a promise.

**Why this beats the alternatives.** Adding it as a config entry in `review_context` would work for this repo but leave
every other repo with the same gap and no convention. A lens carries one change's concern, not a standing model. Putting
security rules in `REVIEW.md` would bury a promise inside a tuning file that is meant to churn. Doing nothing leaves
reviewers guessing and scanners crying wolf.

**Why `medium` complexity.** The work spans config, `init` templates, doc lint, the edit guard, the reviewer's prompt
context, and the skills. The reasoning is mostly about contracts across those seams, not subtle state.

**Why `medium` risk.** A bug in reviewer context reaches every run, and mocks check prompt contents more than real
review quality. The guard reuses a mechanism with good test coverage. The files themselves change no behavior.

**Why amend `architecture` and `readme`.** The architecture's doc map gains a guarded doc, so that edit needs the guard
lifted. The README's list of high-level maps and `init` output names the docs the flow ships, and now lists one more.
