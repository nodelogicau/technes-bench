---
name: edit-doc-tables
description: Edit a Markdown table under docs/. Use when adding, changing or removing rows or columns of a table in the documentation.
metadata:
  technes: "technes/0.1"
---

# Edit a table in the docs

1. Make the edit.
2. Run `bunx oxfmt <file>` on each Markdown file you edited.
3. Look at the diff. Only the table should have changed.
4. Commit the file.
