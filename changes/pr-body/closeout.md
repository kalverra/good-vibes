# Close-out

## Consequences

- **What got easier:** Authors can pipe `good-vibes pr-body <slug>` straight into `gh pr create --body-file -` instead of trimming an ADR by hand, and future `publish-prs` automation can call `change.RenderPRBody` directly.
- **What got harder:** Output richness depends on standard ADR and proposal headings (`Context`, `Decision`, `Consequences`, and `touched:` front matter); older or free-form ADRs produce sparser PR bodies.
- **What we would revisit:** Supporting non-GitHub remote URL formats if teams host repositories on GitLab or Bitbucket.

## Alternatives considered

- **Pasting the raw ADR or calling an LLM on the git diff:** Rejected because raw ADRs bury reviewers under goals, non-goals, and doc checklists, while an LLM turn adds cost, latency, and non-determinism for intent the ADR already records.
- **Adding a PR-body flag to `good-vibes done`:** Rejected so `done` stays focused on closing changes and authors can draft PR bodies at any time for already-closed ADRs or active changes.
- **Multi-forge permalink builders upfront:** Rejected guessing GitLab or Bitbucket blob URL formats before they are needed; GitHub SSH/HTTPS remotes cover the primary workflow and other remotes fall back to relative paths.

## Implementation notes

- Implementation matched the design with no deviations.
- In shallow git clones where pre-deletion history is missing, `LastCommitWithPath` cannot resolve deleted `proposal.md` or `design.md` commits and omits those footer links while keeping the ADR link.
- Offline or non-GitHub repositories fall back to repo-relative links for files on disk and omit links to deleted change files.
- GitHub does not render Markdown backticks inside `<summary>`, so `RenderPRBody` converts inline code spans in `<summary>` to `<code>` tags and pads `<details>` blocks with blank lines.

## Follow-ups

- Wire `change.RenderPRBody` into `publish-prs` when implementing automated PR creation and updates.
- Add non-GitHub forge URL formatting in `internal/gitx` if GitLab or Bitbucket remotes are added to the workflow.
