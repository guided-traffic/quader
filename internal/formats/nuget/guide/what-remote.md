A remote repository is a pull-through cache of an upstream NuGet feed, for example `https://api.nuget.org/v3/index.json`. Quader fetches a document or a `.nupkg` from the upstream the first time a client asks for it, stores it, and serves it from then on. The service index, the registration documents and the version lists it serves point back at {{if .Repository}}`{{.Repository}}`{{else}}the repository{{end}}, so your client fetches every package through Quader, with its credential.

The repository is read-only: `dotnet nuget push`, `nuget push`, delete and relist answer `405`. Push to a local repository, or through a virtual repository to its deployment target.

### What is cached, and for how long

- The upstream's service index, the version lists and the registration documents are kept for the repository's metadata period (five minutes unless the repository sets another) and then checked with the upstream again. A version published upstream shows up within that period.
- An ID the upstream does not have is remembered for the negative period (30 minutes unless the repository sets another).
- A `.nupkg` is cached for good, because its bytes never change. Quader checks that the package inside is the ID and version the client asked for; a package that is not, or whose ID and version Quader cannot read, answers `502` `upstream_package_mismatch` and nothing is stored.
- Search is forwarded to the upstream while the repository's `forwardSearch` setting is on, and the answer is kept for a short time. A search term that an administrator protects, a claimed internal name for instance, is never forwarded.
- A symbol file a debugger asks for at the repository's symbol location (`v3/symbols/`) comes from the symbol server the repository's `symbolServerUrl` names, nuget.org's for a repository of nuget.org, and is cached for good. nuget.org serves a file only to a debugger that sends its checksum; without one the answer is `404`.

### While the upstream is down

Quader serves what it has: documents past their period and cached packages. What was never cached cannot be served: the request answers `502` (`upstream_unreachable`, `upstream_error`) or `504` (`upstream_timeout`), and after repeated failures `503` `upstream_assumed_offline` until Quader has reached the upstream again. While the upstream asked Quader to wait, it answers `503` `upstream_pause`. A remote repository an administrator switched offline serves its cache only and answers `404` `not_cached_offline` for the rest.

### When the upstream removes an ID or a version

What the cache holds stays served, so a build that restored once keeps restoring. When the upstream answers `404` for an ID, its cached documents and packages are served on every address, a restore from a lock file included; what was never cached answers `404`. A version the upstream withdrew stays in the version list and restores from the cache. A malicious package is stopped by the malware check, the vulnerability block and the delivery rules, not by the upstream's removal.

### Names the upstream never sees

An ID that a local repository claims for the whole installation is refused by every remote repository, also when the remote repository is addressed directly: the answer is `404`, and no request reaches the upstream. That keeps an internal name from being fetched from a public feed.
