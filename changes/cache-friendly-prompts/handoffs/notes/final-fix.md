## Commit

fix(orchestrate): cache final reviewer prompts

The final reviewer and docs-pass system templates still rendered the reviewer number and name, so their shared prefix differed per reviewer slot and asked for a redundant verdict echo. The docs now describe the stable-first order, the optional `reviewer:` key, the runner's tag-free sends, and that only the verdict path is last while the prompt copy stays beside the verdict for debugging.
