---
slug: {{.Slug}}
status: proposed
created: {{.Date}}
# summary: One sentence for the ADR. Leave it out to use the Decision section's
# first sentence.
# complexity: low | medium | high
# risk: low | medium | high
{{- if .DependsOn}}
depends_on: [{{join .DependsOn ", "}}]
{{- end}}
{{- if .Tickets}}
tickets: [{{join .Tickets ", "}}]
{{- end}}
{{- if .Amends}}
amends: [{{join .Amends ", "}}]
{{- end}}
{{- if .Area}}
area: {{.Area}}
{{- end}}
{{- if .Replaces}}
replaces: [{{join .Replaces ", "}}]
{{- end}}
{{- if .Breaking}}
breaking: {{yaml .Breaking}}
{{- end}}
---

# {{.Title}}

## Context

<!-- What happens today, and why does it hurt? Numbers and links help. A Mermaid diagram of today's shape helps too. -->

## Goals and non-goals

<!-- Why solve it now, what success looks like, and explicit non-goals to bound scope. -->

## Decision

<!-- Brief HOW + WHY this way. Minimal text; lead with Mermaid Before and After diagrams of what changes, then say why
it beats obvious alternatives. Say why the `complexity` and `risk` ratings fit: name the reasoning depth and context
breadth for `complexity`, and the failure blast radius and automated verification coverage for `risk`, not time or diff
size. Detailed file paths, schemas, and signatures belong in design.md. -->

{{- range .Lenses}}

## {{.Title}}

<!-- {{.Guidance}} -->{{end}}
