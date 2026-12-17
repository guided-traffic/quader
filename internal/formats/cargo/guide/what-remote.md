A remote repository is a cache in front of a sparse index such as crates.io's, `https://index.crates.io/`. The first request for a crate's index file or a `.crate` goes to the upstream; later requests are answered from Quader.

- Cargo reads it at `sparse+{{.RegistryURL}}`, with Quader's addresses for the `.crate` files.
- An index file is fresh for ten minutes by default; then Quader asks the upstream again, so a new release or a yank upstream reaches Cargo up to ten minutes late. A `.crate` never changes once stored.
- Quader checks every `.crate` against the SHA-256 of its line in the index file and refuses one that does not match, whatever the remote's other settings.
- crates.io keeps its `.crate` files on `static.crates.io`. Quader fetches them there and never sends that host the remote's account.
- A version the remote stored stays in its index file when the upstream drops it.
- A remote takes no publish and no yank; it answers both with `405`. Its crates show their dependencies and features, but no description, licence or README, which an index line does not carry.
