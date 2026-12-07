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

<!-- {{.ProposalHint "Context"}} -->

## Goals and non-goals

<!-- {{.ProposalHint "Goals and non-goals"}} -->

## Decision

<!-- {{.ProposalHint "Decision"}} -->

{{- range .Lenses}}

## {{.Title}}

<!-- {{.Guidance}} -->{{end}}
