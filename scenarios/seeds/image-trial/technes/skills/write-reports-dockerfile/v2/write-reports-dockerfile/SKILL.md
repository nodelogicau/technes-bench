---
name: write-reports-dockerfile
description: Write or change the Dockerfile of the reports service. Use when its image is built from a new base or gets a new step.
metadata:
  technes: "technes/0.1"
---

# The reports image

1. Start from a Debian slim image, such as `node:24-bookworm-slim`, and never from Alpine.
2. Copy `package.json` and `package-lock.json` and run `npm ci --omit=dev` before copying the source.
3. Add `LABEL org.opencontainers.image.source="https://example.com/reports"`.
4. Run as the `node` user.
5. Commit the `Dockerfile`.
