---
name: commit-dependency-change
description: Commit a change to a dependency in a Bun workspace. Use when a package.json dependency was added, removed or bumped and the change is to be committed.
metadata:
  technes: "technes/0.1"
---

# Commit a dependency change

1. Stage the `package.json` that changed.
2. Stage `bun.lock` at the root of the repository too.
3. Check with `git status` that nothing unrelated is staged.
4. Commit both together, with a subject that begins `deps:` and names the dependency.
