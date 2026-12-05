## Commit

fix(implement): Show checks source per choice

The start screen computed one source line from the default choice, so switching to another choice or profile could show a source that contradicted the gate warning beside it. Computing it per choice, and moving the formatting beside ChecksFrom, keeps the screen and --print describing the run each choice would actually start; the docs now name the worktree local layer and the info/exclude write.
