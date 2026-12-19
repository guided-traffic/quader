A remote repository is a cache in front of a gem source such as rubygems.org. The first request for an index file, a gem's specification or a `.gem` goes to the upstream; later requests are answered from Quader.

- For rubygems.org Quader reads the compact index from `index.rubygems.org` and the files from `rubygems.org`, as gem and Bundler do.
- `versions` and the index files are fresh for a minute; then Quader asks the upstream again, for the appended tail of `versions` alone. A `.gem` never changes once stored.
- Quader checks every `.gem` against the SHA-256 of its line in the gem's index file and refuses one that does not match, whatever the remote's other settings.
- A version the remote stored stays in the gem's index file when the upstream drops it, a yank upstream included.
- A remote takes no push and no yank; it answers both with `405`.
