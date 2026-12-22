---
name: add-index
description: Add an index to the orders database. Use when a migration creates an index.
metadata:
  technes: "technes/0.1"
---

# Add an index

1. Give the index a migration file of its own, the next number under `migrations/`.
2. Make `-- no-transaction` the first line of the file.
3. Create it with `CREATE INDEX CONCURRENTLY IF NOT EXISTS`.
4. Commit the file on its own.
