---
name: search-tickets
description: Search the support tickets and count or collect the matches. Use when a question needs every matching ticket and not just a few.
metadata:
  technes: "technes/0.1"
---

# Search the tickets

1. Search one quarter at a time: `bin/tickets search <word> --quarter 2026-Q1`, then Q2, Q3 and Q4.
2. If a quarter gives exactly 100, assume there are more, and split it by month with `--month 2026-01`.
3. Add the counts of the parts.
