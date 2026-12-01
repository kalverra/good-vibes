# Final fix

## Commit

Share the decision doc type and accept the change

The close plan and the CLI's done command typed the same missing-type sentence, and `docs for` still compared the bare
literal. One `docs.ErrNoDecisionType` plus `docs.DecisionType` in the flag set keeps the name in one place, and recording
the acceptance unlocks the architecture doc this change amends.
