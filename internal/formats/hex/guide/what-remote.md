A remote repository is a cache in front of another Hex repository, usually hex.pm. The first request for a package goes to the upstream; later requests are answered from Quader.

- Quader checks each package list with the upstream's keys before it keeps it, then signs what it serves with this repository's own key. A tarball is kept only when its checksum is the one the verified list names.
- A package list is asked again after ten minutes. A tarball never changes once stored, unless hex.pm replaces the release; then Quader takes the new one.
- A release Quader holds stays installable when the upstream drops it.
- A remote takes no publish; it answers one with `405`.
