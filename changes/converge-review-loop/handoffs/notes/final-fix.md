## Commit

fix(orchestrate): close final gate review gaps

Accepting findings now requires a saved spent-budget stop, so a verify failure or an interrupted fix cannot approve unverified code. Follow-up rounds keep the docs pass's previous verdict when they skip it, and the hosted runner passes the final effort through Start, warm spares, and restarts.
