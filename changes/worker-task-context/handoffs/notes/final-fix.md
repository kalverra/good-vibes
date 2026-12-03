# Final gate fix

## Commit

Limit re-run rule to failed checks

The feedback rule now appears only when the last gate failed, so review-only findings stop telling workers to re-run checks that passed. The working set reads `diff-tree -z` output so renamed and quoted paths keep their phase mark instead of printing as an arrow form, and the new fixture runs cover earlier-phase files, lane bases, and a failed git read.
