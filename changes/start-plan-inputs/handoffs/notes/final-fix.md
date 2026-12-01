# Final fix

## Commit

Decide the start screen once

`prepareStart` and `chooseStart` each decided whether the start screen would
open. They disagreed on `--print`, which could open a screen with no profile
choices. The decision now lives on `startInputs`, so no caller can drift. The
print label also reads the saved round from the resume position instead of
`Run.Round`, leaving one source for the value.
