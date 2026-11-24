## Done

- The classifier reader opens the file and reads at most `diffpacket.HeaderLimit` bytes, so a large binary or vendored
  blob no longer loads whole for a header check.
- `runFile` and `reviewerPromptPaths` replace the three copies of the prompt-name, remove, copy, and turn-field block
  and the repeated run-folder join.
- The diff packet is described once in "Reviewer prompts"; step 6, the final gate section, and the config final-review
  paragraph link to it. The budget reason names the packet prose, the re-ask paragraph is reflowed to 120 columns, and
  the glossary says one patch per source file and names `generated.diff`.

## Open issues

- None.

## Commit

Read diff headers lazily and share prompt paths

A header check only needs the first kilobyte, so loading whole binaries and vendored blobs wasted time and memory. The
saved-prompt block had three copies and the packet layout was told four times; one helper and one description keep each
in step.
