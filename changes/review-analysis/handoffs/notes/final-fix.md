## Commit

Fix analyze review gate findings

Clusters now break ties on their first finding, so cluster ids and the digest stay byte-stable across runs. The inventory
reads lens guidance through one shared loader, the finding grammar test pins the reviewer prompt example, and the docs
stop duplicating field and rule lists that drift from the digest.
