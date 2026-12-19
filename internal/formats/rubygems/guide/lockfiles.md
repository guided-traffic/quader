`Gemfile.lock` records each gem's source under `remote:`, and a lock Bundler 4 writes records each gem's SHA-256 under `CHECKSUMS`, taken from the gem's index line; a download whose SHA-256 differs fails. Quader serves the line's checksum of the file it stores, and a `.gem` never changes once published, so the checksums a lock holds stay true and `bundle install` installs the same gems again.

A lock names the source's address without its credential. A project resolved against this repository resolves through it on every machine; move a project to another source by changing the `Gemfile`'s source and running `bundle lock` again. Bundler's mirror of rubygems.org changes no lock: it keeps `remote: https://rubygems.org/`.{{if eq .Class "virtual"}} Through this virtual repository one address serves your gems and rubygems.org's.{{end}}

Quader ships no wrapper around Bundler or gem: build tools run them as they are.
