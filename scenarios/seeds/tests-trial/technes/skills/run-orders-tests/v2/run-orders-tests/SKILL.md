---
name: run-orders-tests
description: Run the orders-api tests. Use when asked to run, check or fix the tests of orders-api.
metadata:
  technes: "technes/0.1"
---

# Run the orders-api tests

1. Run `npm run lint` first, and stop if it fails.
2. Run `npm test -- --runInBand`, so that the suites run one after another.
3. If a suite fails, run that suite alone once more before you report it.
4. Report the suites that failed, with the first error of each.
