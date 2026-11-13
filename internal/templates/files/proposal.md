---
slug: {{.Slug}}
status: proposed
created: {{.Date}}
# effort: easy | medium | hard
{{- if .DependsOn}}
depends_on: [{{join .DependsOn ", "}}]
{{- end}}
{{- if .Tickets}}
tickets: [{{join .Tickets ", "}}]
{{- end}}
{{- if .Amends}}
amends: [{{join .Amends ", "}}]
{{- end}}
---

# {{.Title}}

## Context

<!-- What happens today, and why does it hurt? Numbers and links help. A Mermaid diagram of today's shape helps too. -->

## Goals and non-goals

<!-- Why solve it now, what success looks like, and explicit non-goals to bound scope. -->

## Decision

<!-- Brief HOW + WHY this way. Minimal text; lead with Mermaid Before and After diagrams of what changes, then say why
it beats obvious alternatives. Say why the `effort` rating fits: name the reasoning depth and context breadth the change
needs for model routing, not time or diff size. Detailed file paths, schemas, and signatures belong in design.md. -->
