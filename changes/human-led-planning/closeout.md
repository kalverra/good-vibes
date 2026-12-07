# Close-out

## Overview

A person now writes the proposal and the design's Key decisions at the terminal. `propose` and `design` ask plain questions, save each answer into the file before the next question shows, and resume at whatever is still open; `--no-prompt` keeps the old path for agents and scripts. `consult` builds a stable-first brief for one bounded question, runs it in any harness, and stores the answer under the change's `consults/` folder. A git-status guard warns when the session edits anything else.

```mermaid
flowchart LR
  subgraph Before
    bp[person] -->|describes an idea| ba[agent explores and writes]
    ba --> bpr[(proposal.md)]
    bp -->|corrects the draft| bpr
    bpr -->|accept| bd[agent explores again, chooses, writes]
    bd --> bds[(design.md)]
  end
  subgraph After
    ap[person] -->|"answers five plain questions"| ag["propose guided form"]
    ag -->|"interview.Fill, one answer at a time"| apr[(proposal.md)]
    ap -.->|"--no-prompt"| agt["agent drafts proposal as before"]
    agt --> apr
    ag -.->|"ctrl+o on one question"| ac["consult: brief + one harness session"]
    ac --> an[("consults/NN-topic.md")]
    an -.->|"person decides and writes"| ap
    ac -.-> agd["git-status guard: warns on stray edits"]
    apr -->|accept| ad["design guided form"]
    ad -->|"Approach, Touches, Done when"| ak[Key decisions]
    ak --> ads[(design.md)]
    ads -->|settled input| aa["gv-design: mechanics and TODO"]
    aa --> ads
    apr -.->|"--critique"| ac
  end
  classDef new stroke-width:3px
  class ag,ac,an,agd,ad,ak new
```

## Consequences

- **Easier:** A person can write a proposal without opening an agent session, and finish it in several short sittings. Answers are on disk as they are given, and a rerun asks only what is open.
- **Easier:** A strong model is one question away. The brief carries only the question, the draft, and the docs the change names, so each session starts small, works in any harness, and costs less than one long session that re-reads its context every turn.
- **Easier:** The ADR gets its alternatives from the notes. The options and trade-offs the person turned down are already written, and `gv-close` distills them.
- **Easier:** The design starts from settled decisions. `gv-design` treats Key decisions as fixed input and limits exploration to the docs and paths they name.
- **Easier:** The scaffold and the form share one question table, so a person who opens the file in an editor sees the same plain questions as the guided flow.
- **Harder:** Key decisions is a required design section, so every design in any repo fails `check` until it holds prose. This repo backfilled five active designs; other repos get one missing-section finding per open design.
- **Harder:** The guided flow runs only when both stdin and stdout are terminals. A misdetected terminal blocks on input, and agents and scripts must pass `--no-prompt`.
- **Harder:** Consult sessions run with edit permission so they can write their notes, and the guard warns without blocking or reverting an edit. A person has to read the warning and the diff.
- **Harder:** The form has no back step. Changing a saved answer means editing the file, because a rerun skips answered questions.
- **Revisit:** Whether the guard should block or revert a stray edit, and whether a failed consult should return to the open question instead of ending the flow.
- **Revisit:** Whether the guided proposal should offer the tickets picker. It was left out because the task named only area, amends, and depends-on.

## Alternatives considered

- **Keeping the template-and-skill flow.** Rejected: a person would still write inside an agent session, the agent would still rebuild their intent, and control would not return cleanly to the terminal.
- **Cheaper planning models alone.** Rejected: it cuts the price per token but not the exploration, and a weaker model gives the worst advice on exactly the trade-offs a person wants help with.
- **Long open-ended sessions with a strong model.** Rejected: it keeps the best advice but also the cost, since one session that explores, drafts, and redrafts re-reads its whole context on every turn.
- **A person writing free-form notes for an agent to convert.** Rejected: it keeps both the read and write costs, and the person's reasoning still reaches the file second-hand.
- **A person writing the whole design.** Rejected: it spends the person's time on file paths and task lists, work agents do well once the decisions are fixed.
- **A web or herdr-app form.** Rejected: it breaks the plain-terminal rule. It can be built later on the same questions.
- **Questions in a config file.** Rejected: that adds a schema and a doc to keep in step for copy that rarely changes. Lens guidance already covers repo-specific questions.
- **A read-only consult that prints its answer for the binary to capture.** Rejected: hosted and interactive sessions give the binary no reliable way to capture the answer. A notes file works in every harness and in `--print` mode.
- **Making Key decisions optional.** Rejected: an optional section gets skipped, and the design would keep making the person's choices. A required section with an agent fallback keeps both paths working.

## Implementation notes

- **The terminal did not need suspending.** The design expected the CLI to restore the terminal around a consult. Each question is a fresh Bubble Tea program, so exiting it restores the terminal; the consult starts cleanly and the form reopens as another program.
- **Model-level tests hid a form that never closed.** `Update` set the result but returned no `tea.Quit`, and the text area was copied before it was focused, so typed answers never landed. Both showed up only when the form ran through a real `tea.Program`. That program test now guards the path.
- **The guard's first version watched only new files.** It could not see an advisor edit a `proposal.md` that was already dirty, which is the normal case while planning. It now hashes already-dirty files and takes allowed paths, so a critique's diagram edit does not warn.
- **A picker cannot consult.** A picker has no prose and its cursor is not a confirmed answer, so `ctrl+o` is not offered there. A consult launched from a picker reopens it with the notes path but saves no draft.
- **Key decisions labels are a convention, not a rule.** Any prose in the section counts as an answer, labeled or not. The form writes `Approach`, `Touches`, and `Done when`, but `check` accepts a section a person wrote in their own shape.
- **Skill paths are prose.** Nothing beyond template lint and guide rendering asserts which of `gv-propose`'s three paths an agent takes; a wrong choice shows up in the next planning session.
- **The 15-minute check was not made.** No one recorded a real proposal written end to end with a consult and a critique, or its harness cost against the proposal's baseline. Unit and CLI tests cover the parts; the end-to-end claim rests on the next real use.

## Follow-ups

- Run the manual check the design asked for: one real proposal in a plain terminal with one consult and one critique, timed against the 15-minute goal, with the harness cost recorded against the proposal's baseline.
- List `changes/<slug>/consults/` in `docs/reference/change-files.md` beside `handoffs/` and `summary.md`; the reference still names only those two.
- Decide whether the stray-edit guard should block, revert, or print the offending diff. Today it warns, and a person has to notice.
- Return to the open question after a consult failure instead of ending the guided flow. A missing harness or an empty `plan.advisor` currently aborts it.
- Offer the tickets picker in the guided proposal, or state in the guide why tickets stay a flag and a hand edit.
- Give the form a way to revisit an answered question, or document that changing an answer means editing the file.
- Measure planning cost per harness against the old flow. The proposal made that a non-goal here, so it needs its own proposal.
