---
slug: review-and-security-docs
status: proposed
created: 2026-11-25
complexity: medium
risk: medium
amends: [architecture, readme]
area: docs
---

# Add REVIEW.md and SECURITY.md as high-level docs

## Context

Two kinds of repo knowledge have no home today.

**What a reviewer should look for.** good-vibes already hands reviewers guidance, but only through config: a list of
files named in `review_context`, plus lenses. The usual list is one person's general coding standards, kept in their
user config. That has two problems:

- **It is not the repo's.** The standards come from a person, not from the code. A repo cannot say "here, a missing
  tenant filter is a blocker" or "skip the generated clients" in a place a teammate, another tool, or a new agent will
  find.
- **A repo cannot add to it without replacing it.** A project's `review_context` replaces the user's list. A repo that
  wants its own rules must copy the user's file into the list, or drop it.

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
  PERSON[person's coding standards<br/>in user config] -->|review_context| REVIEWER[reviewer agent]
  PROJECT[project review_context] -.->|replaces, not adds| PERSON
  LENS[lens guidance] --> REVIEWER
  REVIEWER -.->|guesses| SEC[security: trust, guarantees, non-findings]
```

## Goals and non-goals

**Why now:** reviewers are the main quality gate for agent-written code, and the repo is where their guidance belongs.
The convention is spreading across tools, so a file written once serves good-vibes reviewers, outside review tools, and
people.

**Success looks like:**

- A repo can state what its reviewers should focus on in one root file. Every good-vibes reviewer reads it, on top of
  the user's own standards, not instead of them.
- A repo can state its security model in one root file: who it trusts, what it guarantees, what it does not, and which
  reports are not findings. It also keeps the file GitHub expects: how to report a vulnerability.
- Agents that write proposals and designs read the security model first, and a change that crosses a trust boundary has
  to say so.
- Both files are scaffolded by `init`, linted for shape, and short enough to read in one sitting.
- The security file is guarded like the architecture doc: its promises change only under an accepted proposal. The
  review file is cheap to tune.
- This repo gets both files, written for it.

**Non-goals:**

- Generating either file from code. Their value is judgment.
- Moving the user's general coding standards into the repo. They stay a user-level default; the repo file adds to them.
- Enforcing security in code. The file states the model; tests, scanners, and the final gate still do the checking.
- A full threat-modeling method (STRIDE, attack trees, per-feature models). A change that needs one can still use a
  lens.
- Per-directory copies of either file. One root file each, until a repo outgrows that.
- Tool-specific setup, such as turning on `REVIEW.md` in an outside review service.
- Suggesting `REVIEW.md` rules from review history. `review-doc-suggestions` does that, and waits on this change.

## Decision

Add two high-level docs beside `ARCHITECTURE.md` and `GLOSSARY.md`, using the mechanism that already exists for them.
`REVIEW.md` joins the reviewer's context automatically. `SECURITY.md` is read first by agents that propose and design,
and is guarded.

```mermaid
flowchart LR
  subgraph Before
    BU[user standards] -->|review_context| BR[reviewer]
    BP[project review_context] -.->|replaces| BU
    BA[proposal and design agents] --> BARCH[architecture, glossary]
  end
  subgraph After
    AU[user standards] -->|review_context| AR[reviewer]
    AREV[REVIEW.md]:::new -->|always added| AR
    AA[proposal and design agents] --> AARCH[architecture, glossary]
    AA --> ASEC[SECURITY.md]:::new
    AG{check and final gate} -->|edit needs accepted amends| ASEC
    AREV -.->|unguarded: tune freely| AG
  end
  classDef new stroke-width:3px
```

**`REVIEW.md`: the name and the content.** Use `REVIEW.md`, not `CODING_STANDARDS.md`. Three tools already read the
first name, and none reads the second. It also says the right thing. The file holds what a reviewer should *do* here:
what to focus on, what counts as severe, what to skip, and what to always check. It is not a style guide, and general
coding principles stay in the user's standards. The starter keeps the rules short and few, as Codex and Copilot advise.
It is unguarded. Teams will trim noisy rules often, and a run reads it once at start, so a worker cannot weaken the
review it is under.

**`SECURITY.md`: one file, kept to GitHub's meaning.** The file opens with how to report a vulnerability, then states
the model: trust boundaries (a diagram), guarantees, explicit non-guarantees, and known non-findings. Struts splits this
across `SECURITY.md` and `THREAT_MODEL.md`. One file is simpler to guard, read, and keep true, and `SECURITY.md` is the
name scanners and GitHub already look for. It is guarded like the architecture doc, because a promise that an agent can
edit in passing is not a promise.

**Why this beats the alternatives.** Adding both as config entries in `review_context` would work for this repo but
leave every other repo with the same gap and no convention. A lens carries one change's concern, not a standing model.
Putting security rules in `REVIEW.md` would bury a promise inside a tuning file that is meant to churn. Doing nothing
leaves reviewers guessing and scanners crying wolf.

**Why `medium` complexity.** The work spans config, `init` templates, doc lint, the edit guard, the reviewer's prompt
context, and the skills. The reasoning is mostly about contracts across those seams, not subtle state. One real
trade-off: how a repo file combines with the user's standards without the replace-not-add trap.

**Why `medium` risk.** A bug in reviewer context reaches every run, and mocks check prompt contents more than real
review quality. The guard reuses a mechanism with good test coverage. The files themselves change no behavior.

**Why amend `architecture` and `readme`.** The architecture's review-input diagram and doc map gain two sources, so that
edit needs the guard lifted. The README's list of high-level maps and `init` output names the docs the flow ships, and
now lists two more.
