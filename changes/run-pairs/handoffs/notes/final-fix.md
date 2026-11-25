## Commit

Fix profile pair choices and edited pair ratings

Picking a profile ran its plain roles while `--profile` applied the profile's pair, so the profile's own choice now
carries the pair and the duplicate choice is gone. A run-wide edit from a plain start also lost the pair rating, so
history could never offer the person's own lineup again. The rumdl exclude now names only the handoff notes, so a
scaffolded project inherits no good-vibes paths and `.markdownlintignore` stays the single owner of the rest.
