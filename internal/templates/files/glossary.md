---
id: {{yaml .ID}}
title: {{yaml .Title}}
type: {{.Type}}
summary: The words this project uses, and the words to avoid.
tags: [glossary]
---

# {{.Title}}

<!--
  One ## heading per term. The body is the definition, then an optional _Avoid:_ line. Add a glossary term only when a
  reader will meet the word in docs, command output, or config; a name that lives only in code belongs in a code
  comment. Keep a definition within the default 60-word cap, not counting its _Avoid:_ line. Never reword or remove an
  existing term without a change that amends this doc. Terms must be unique ignoring case, and every term needs a
  definition.
-->

```markdown
## Run

One orchestrated execution of a change's TODO in its own worktree, from start to the final gate.

_Avoid:_ job, session
```
