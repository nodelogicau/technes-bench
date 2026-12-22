---
name: add-axion-release
description: Add or upgrade the axion-release Gradle plugin in a build. Use when a project takes its version from git tags, or when changing the axion-release version.
metadata:
  technes: "technes/0.1"
---

# Add axion-release

1. Put this `buildscript` block first in `build.gradle`, above `plugins`:

   ```groovy
   buildscript {
       configurations.classpath {
           resolutionStrategy {
               force 'org.bouncycastle:bcprov-jdk18on:1.84',
                       'org.bouncycastle:bcpg-jdk18on:1.84',
                       'org.bouncycastle:bcpkix-jdk18on:1.84',
                       'org.bouncycastle:bcutil-jdk18on:1.84'
           }
       }
   }
   ```

2. Add `id 'pl.allegro.tech.build.axion-release' version '<version>'` to `plugins`.
3. Replace the fixed `version = '…'` with `version = scmVersion.version`.
4. Commit `build.gradle` on its own.
