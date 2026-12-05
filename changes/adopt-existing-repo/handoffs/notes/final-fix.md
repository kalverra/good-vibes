## Commit

fix(adopt): Split the adopt flow's commit nodes

The flowchart gave both commit steps the id `COMMIT`, so Mermaid merged them into one box and drew a loop that contradicted the numbered steps. Distinct ids keep the diagram in order, and the living-docs page now names the starter-doc exemption and `docs adopt`.
