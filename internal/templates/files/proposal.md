---
slug: {{.Slug}}
status: proposed
created: {{.Date}}
# effort: easy | medium | hard
{{- if .DependsOn}}
depends_on: [{{join .DependsOn ", "}}]
{{- end}}
---

# {{.Title}}

## Context

<!-- What happens today, and why does it hurt? Numbers and links help. -->

## Goals and non-goals

<!-- Why solve it now, what success looks like, and explicit non-goals to bound scope. -->

## Decision

<!-- Brief HOW + WHY this way: 1–3 paragraphs on the chosen direction, high-level shape, and why it beats obvious
alternatives. Detailed file paths, schemas, and signatures belong in design.md. -->
