## Commit

Order hook fix before check and test mixed merges

Lefthook sorts commands by name, so the read-only check could run before fix rewrote the tree. The new tests use a project gv-fix check to prove the gate regenerates a derived file after a mixed conflict is resolved.
