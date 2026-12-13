A remote repository is a cache in front of a Maven repository such as Maven Central. Maven and Gradle read it as they read the upstream.

- A file is fetched once and kept: releases and snapshot builds never change. Before it is stored, its SHA-1 is checked against the upstream's `.sha1`.
- A `maven-metadata.xml` is fresh for ten minutes by default; then Quader asks the upstream again. An upstream's `404` is remembered for five minutes.
- The settings' mirror sends every repository a build or a POM names through this repository, so nothing is fetched past Quader.
- A remote takes no deploys: it answers them with `405`.
