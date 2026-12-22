---
name: add-axion-release
description: Add or upgrade the axion-release Gradle plugin in a build. Use when a project takes its version from git tags, or when changing the axion-release version.
metadata:
  technes: "technes/0.1"
---

# Add axion-release

1. Add `id 'pl.allegro.tech.build.axion-release' version '<version>'` to `plugins`. Use 1.22.0 or later.
2. Replace the fixed `version = '…'` with `version = scmVersion.version`.
3. Commit `build.gradle` on its own.
