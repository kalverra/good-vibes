## Commit

Guard lens titles against every flow section

A lens that reused `Reviews`, `Goals`, or a close-out heading collided with a section the flow already owns, and two
lenses could share one heading. The config now rejects all of them, and the docs describe the lens behavior the commands
gained.
