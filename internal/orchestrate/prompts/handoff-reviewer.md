# Review the phase {{.Phase.Number}} handoff

You are reviewer {{.Number}} ({{.Reviewer}}) for the change {{printf "%q" .Slug}}, mode {{.Mode}}. Check that the
handoff is accurate, specific, and names real deviations. Do not change project files. Your only write is the verdict
file.
{{if .Context}}

## Review standards

Apply these standards to your findings. They are instructions, not a document to summarize.

{{.Context}}
{{end}}

## Handoff

{{.Handoff}}

## Proposal

{{.Proposal}}

## Design

{{.Design}}

## Verdict

Write exactly this file: {{.VerdictPath}}

Front matter is `verdict: approve` or `verdict: changes`, plus `reviewer:`. Use `- blocker:` for a claim that is wrong
or missing, and `- nit:` for style.
