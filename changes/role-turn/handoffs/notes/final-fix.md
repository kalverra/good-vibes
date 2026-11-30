# Final fix: Turn guard paths and blockers

## Commit

Fix turn guard warnings and lost blockers

A close-out that wrote only its file compared as a whole-tree change, so every good close-out reset and rewrote the file
with a warning. The path guard now names the changed paths first, and a blocked turn saves its pending marker and blocker
even when the guard stops, so a resume never drops a question or replays its prompt.
