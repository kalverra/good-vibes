# Final fix

## Commit

Correct pre-check placement in implement docs

The command reference described pre-checks before the start screen and claimed confirmation alone marked the change
`implementing`, which contradicts the guard. The config reference also left orchestrated readers thinking only sessions
were gated, so it now points at the shared readiness behavior.
