A remote repository is a cache in front of a pub repository such as pub.dev. The first request for a package's listing or an archive goes to the upstream; later requests are answered from Quader.

- A listing is fresh for two minutes; then Quader asks the upstream again. An archive never changes once stored.
- Quader checks every archive against the SHA-256 of its listing and refuses one that does not match, whatever the remote's other settings.
- A version the remote stored stays in the listing when the upstream drops it.
- A retraction and a discontinuation are the upstream's. A remote takes no publish; it answers one with `405`.
