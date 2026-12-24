A remote repository is a cache in front of a gem source such as rubygems.org. The first request for an index file, a gem's specification or a `.gem` goes to the upstream; later requests are answered from Quader.

- For rubygems.org Quader reads the compact index from `index.rubygems.org` and the files from `rubygems.org`, as gem and Bundler do.
- `versions` and the index files are fresh for a minute; then Quader asks the upstream again, for the appended tail of `versions` alone. A `.gem` never changes once stored.
- Quader checks every `.gem` against the SHA-256 of its line in the gem's index file and refuses one that does not match, whatever the remote's other settings.
- A file has the name the upstream lists: its platform, the platform as an old gem wrote it (`hpricot-0.6-mswin32.gem`), or the beginning of its SHA-256 for a file built for one Ruby, which RubyGems and Bundler 4.1 or later choose by themselves. The `.gem` must be the gem, version and platform its name says.
- A version the remote stored stays in the gem's index file when the upstream drops it, a yank upstream included.
- A remote takes no push and no yank; it answers both with `405`.
