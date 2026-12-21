A remote repository is a cache in front of another Conan remote such as ConanCenter. The first request for a recipe's revisions or a file goes to the upstream; later requests are answered from Quader.

- Which revision is the latest, and the lists of revisions and binaries, are asked again after five minutes, a search after one. A file never changes once stored.
- Every file is checked against its revision before it is kept: a recipe's files against its manifest, the manifest against the revision.
- A revision Quader holds stays listed when the upstream drops it, and it installs without the upstream.
- A remote takes no upload; it answers one with `405`.
