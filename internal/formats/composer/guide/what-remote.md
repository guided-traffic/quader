A remote repository is a cache in front of a Composer 2 repository such as Packagist's, `https://repo.packagist.org/`, or Drupal's, `https://packages.drupal.org/8/`. The first request for a package's metadata or an archive goes to the upstream; later requests are answered from Quader.

- A package's metadata is fresh for ten minutes by default; then Quader asks the upstream again, so a new release upstream reaches Composer up to ten minutes late. An archive never changes once stored.
- Every version's `dist` names Quader's address. Quader checks an archive against the `shasum` the upstream names, and names the SHA-1 of the archive it stored where the upstream names none, as Packagist does for GitHub's archives.
- A version the remote stored stays in the metadata when the upstream drops it.
- A remote takes no upload; it answers one with `405`.
