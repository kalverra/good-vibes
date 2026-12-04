# Final fix

## Commit

fix: close docs verdict gaps at the final gate

A session change's close-out verdicts now reach the ADR's related list through
the same helper `PlanDone` uses, so the two sources no longer disagree. The docs
pass names itself in missing-verdict issues instead of reading as code reviewer
1, and its unused verify fields are gone.
