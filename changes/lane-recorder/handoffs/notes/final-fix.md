## Commit

Narrow the lane recorder glossary claim to the run lock

The entry claimed that nothing outside the recorder writes a lane's cursor, but lanes still set their own cursor fields
directly. State the rule the change actually enforces, and leave the lock order to the code comment.
