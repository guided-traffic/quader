# The Go format

The format `go` ([formats/go.md](../spec/formats/go.md)) serves Go modules through the module proxy protocol. Built so far are the class
local (GO-2, [below](#the-local-class)) with its delete and receipt attestation (GO-3), what the package API, the dependencies, the
advisories and an endpoint read of a stored version (GO-7, [below](#view-dependencies-advisories-and-exposure)), the class remote (GO-4,
[below](#the-remote-class)) with its checksum database (GO-5, [below](#the-checksum-database)) and its preset, hint and mirror (GO-6),
the class virtual (GO-8, [below](#the-virtual-class)), and the rule libraries (GO-1): four leaves under `internal/formats/go/` that read a module path, a version, a `go.mod` and a module zip the way
the go command does, so that the format, its data port and its jobs read a module one way. They import golang.org/x/mod, never its `zip`
(which imports `os/exec`, refused by `CheckProcesses`, R-VULN-036), and declare themselves leaves in
[layers.go](../../internal/archtest/layers.go). The directory is `go`, a keyword: each leaf's package clause is its directory's name, and
the format's own package and its data port have the clause `gomod` (Q-GO-1).

```mermaid
flowchart LR
  Z["zip of a publish (git archive)<br/>or of a fill (a module proxy)"] --> R["modzip.Read: modpath.Check, version.Check,<br/>untrusted.NewZipDeclared within modzip.Limits"]
  R --> K["the rules of x/mod/zip per file:<br/>prefix, clean, CheckFilePath, case folding, sizes;<br/>another module and vendor/ left out by the go line"]
  K --> M["gomodfile.Parse of the root go.mod:<br/>module line = the path; +incompatible only without"]
  M --> H["one pass over the kept files:<br/>h1: (dirhash.Hash1's lines), the README"]
  H --> W["WriteZip when Rewritten:<br/>files only, as zip.Create"]
```

| File | Responsibility |
|---|---|
| [modpath/modpath.go](../../internal/formats/go/modpath/modpath.go) | `Check` (`module.CheckPath`, at most 512 bytes); `Escape` and `Unescape` (`!` and the lower-case letter, one path one form), `EscapeVersion`, `UnescapeVersion`; `SplitMajor`; `Fold` and `Confused`, the case confusion a local repository refuses (Q-GO-2); `MatchPrefix`, the match of `GONOSUMDB` and `GOPRIVATE`; `Toolchain`, the path of the Go toolchains (R-GO-003) |
| [version/version.go](../../internal/formats/go/version/version.go) | `Canonical` and `Check` (canonical, at most 128 bytes, `module.Check`'s agreement with the path, `+incompatible` only on v2 and up without a suffix); `CheckIncompatible` (Q-GO-7); `IsPseudo`, `IsPrerelease`; `Compare` and `Sort` (semver's precedence, the go command's sort); `SortKey`, the stored key of R-API-029 (R-GO-004) |
| [gomodfile/gomodfile.go](../../internal/formats/go/gomodfile/gomodfile.go) | `Parse` by `modfile.ParseLax`, as the go command reads a dependency's go.mod: the module line, `go`, `toolchain` (read from the syntax tree, which the lax parse passes over), requirements, retractions with their rationale, the `Deprecated:` paragraph; `Synthesize`, the go.mod of a module without one; `Hash`, `dirhash.Hash1` over the one file `go.mod` (R-GO-005) |
| [modzip/modzip.go](../../internal/formats/go/modzip/modzip.go) | `Read`, a publish's: the rules of a module zip over `untrusted`'s reader, the go command's omissions, the root go.mod's checks, the `h1:` of the kept files and the README cut at 64 KiB; `Rewritten`, `LeftOut` and `WriteZip`, the zip of the kept files without folder entries; `ReadServed`, a fill's: x/mod's `CheckZip` and the `h1:` of every entry, nothing left out (R-GO-005, Q-GO-23, Q-GO-24, Q-GO-350, Q-GO-780) |

**What is x/mod's and what is Quader's.** Paths, versions, their order, the go.mod parse, the file-name rule (`module.CheckFilePath`) and
a go.mod's hash are x/mod's functions called as they are. The zip rules are x/mod's `zip.checkFiles` and `checkZip` written again over
the bounded reader, because `zip` cannot be imported and reads files by name: the prefix, the clean and relative path, the case-folding
check (a sort and a comparison of neighbours, which keeps nothing per folder), go.mod at the root, the bounds of 500 MiB and 16 MiB, the
vendored-package rule of each Go version and the nested modules. The zip's
`h1:` is `dirhash.Hash1`'s algorithm over the SHA-256 of each file as the reader streams it, since `dirhash.HashZip` also opens a file by
name. Quader's own: a link is refused, not left out; the hash pass's declared bounds, 200,000 entries (Q-GO-350), 32 MiB
of names (Q-GO-781) and a ratio of 1,032:1 (Q-GO-24, Q-GO-780); in a publish a go.mod that does not name the module, or does not parse, refused, and folder entries
dropped (Q-GO-23).

**Errors.** `modzip.Read` returns an `*Error` (`errors.Is(err, ErrInvalid)`) that names the file below the module's root and the rule; a
bound of the reader is one too, with the reader's error under it (`untrusted.IsTooLarge`). A cancelled context and a failure of the
source pass through. The other leaves return errors under their own `ErrInvalid`. The format maps them to one line of `text/plain`
(Q-GO-8, [errors.go](../../internal/formats/go/errors.go)).

## The local class

A local repository takes a module zip by `PUT <repo>/<emodule>/@v/<version>.zip` or through `/files/` at the same path, keeps the zip
and its `go.mod` as two items, and serves the list, `@latest` and `.info` rendered from the version rows at each request.

```mermaid
flowchart LR
  P["PUT …/@v/&lt;v&gt;.zip<br/>PUT /files/… (RawDeploy)"] --> U["upload.go publish: deploy on .zip and .mod,<br/>ownership, Spool, modzip.Read,<br/>admissible, shadowCheck"]
  U --> C["Commit: the zip (rewritten when the<br/>go command leaves files out),<br/>the .mod its companion, an ordinary item"]
  C --> H["hooks.go OnCommit: package lock,<br/>LockFolded, admissible again, claim,<br/>version, properties, gomod_versions, event"]
  G["GET list, @latest, .info"] --> V["handlers_local.go: Versions,<br/>filter.go readable, render, ETag → 304"]
  F["GET .mod, .zip"] --> S["Stat, Serve, immutable"]
  D["DELETE .zip or the module's folder<br/>(items API, /files/)"] --> L["delete.go LockRemoval: package rows<br/>before the item rows"]
  L --> R["OnItemsRemoved: row → tombstone,<br/>version gone, .mod by Cascade"]
  CP["copy or move of a version<br/>(the .zip and the .mod linked)"] --> CO["copy.go OnItemsCopied: package lock,<br/>LockFolded, admissible with the source's<br/>hashes, claim, version, row copied, event"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/go/format.go) | The descriptor (class local, `FetchLeadFile`, the data port, `go.` properties; the remote's rows from `remoteFacts`), `Inspect`, the name rule |
| [routes.go](../../internal/formats/go/routes.go) | The route table and `Match`: `<emodule>/@v/list`, `@latest`, `.info`, `.mod`, `.zip`, the `PUT` |
| [upload.go](../../internal/formats/go/upload.go) | The publish: the checks, the rewrite of the zip, the facts, `admissible` (a version once by its two `h1:` hashes, the trash, the tombstone, the case confusion), the refusal of `golang.org/toolchain` before the body (Q-GO-3600), `RawDeploy` and the answer of a zip at the wrong path |
| [hooks.go](../../internal/formats/go/hooks.go) | `OnCommit`: the checks again under the module's advisory lock, the claim, the version and its attributes, the row of `gomod_versions`, the event |
| [delete.go](../../internal/formats/go/delete.go) | `LockRemoval` (of a local; a remote's package rows are the item store's, Q-ARCH-207040), `OnItemsRemoved` (the row to the trash or its tombstone, the version, the `.mod` by `Cascade` on every reason, a `.mod` alone refused; of a remote, the version with its last cached file, `cachedversions.Settle`) and `OnItemsRestored` (R-GO-009) |
| [copy.go](../../internal/formats/go/copy.go) | `OnItemsCopied` (R-GO-009, Q-GO-40, Q-GO-41, Q-GO-42): a copied version decided as a publish of the source row's two `h1:` hashes under the module's lock and its fold's, both files required (`go_not_cached`), a toolchain only with the source's `verified` record (`toolchainProven`, Q-GO-3600), the row copied by `GomodCopyVersion` and a `verified` record of the version's own hashes by `GomodCopySumRecord` (Q-GO-23371), which the same copy again brings too for who may change the module (`bringRecord`, Q-GO-23372), the note `go_copied_unverified` on an upstream's version left without one, `go_copied_unverified_not_owner` where the caller may not bring the source's (`noteUnverified`, Q-GO-16940, Q-GO-23372), the `.mod` linked |
| [signatures.go](../../internal/formats/go/signatures.go) | No signature kind, `GateNone` for every item, the receipt attestation of every zip and never of a `.mod` (R-GO-022) |
| [handlers_local.go](../../internal/formats/go/handlers_local.go), [filter.go](../../internal/formats/go/filter.go) | The documents and the files; every list goes through `readable`: the request's document view (an endpoint's exposure rules, a remote's delivery rules), then the caller's read of each version's zip |
| [errors.go](../../internal/formats/go/errors.go) | Every error as one line of `text/plain` |
| [bastion.go](../../internal/formats/go/bastion.go) | The Bastion's facts |
| [formatdata/go/store.go](../../internal/formatdata/go/store.go) | The data port over [00255_gomod.sql](../../internal/meta/postgres/migrations/00255_gomod.sql): the row per version, its move to the trash, its tombstone and back, the lock per folded path (`cluster.LockRepositoryName`, category 8, keyed by the fold's row of `lock_names`), the event `package.published` |

The documents keep no rendition: the list is one statement over the module's live versions, and its ETag is the body's hash, so it moves
with what the caller may read and drops a deleted version at the next request.

## View, dependencies, advisories and exposure

A publish keeps the facts of the version's `go.mod` as its attributes (`rows.Facts`: module, `go`, `toolchain`, `Deprecated:`, the
requirements, the retractions, the two `h1:` hashes) and, in the same transaction, the rows of who depends on what. Everything GO-7 reads
of a version starts from those attributes; nothing opens the zip again.

```mermaid
flowchart LR
  P["hooks.go OnCommit"] --> A["package_versions.attributes<br/>(rows.Facts)"]
  P --> D["PutVersionFacts:<br/>package_dependencies"]
  A --> V["view.go Describe:<br/>marks of the newest readable version,<br/>module, requires, hashes, README"]
  A --> F["DeprecatedVersions:<br/>the filter deprecated"]
  A --> T["DependencySource:<br/>the task describe's backfill"]
  O["OSV Go records"] --> M["vulnerability.go:<br/>path as written, v added"]
  E["endpoint rule"] --> X["exposure.go: packages, versions,<br/>range of comparisons"] --> R["filter.go readable"]
```

| File | Responsibility |
|---|---|
| [view.go](../../internal/formats/go/view.go) | The package view: order, pre-releases, the marks (the newest version the caller may read, chosen as `@latest` is, deprecates the module and yanks the versions it retracts, Q-GO-29), the details and the README; `DeprecatedVersions` (R-GO-009, R-API-085) |
| [dependencies.go](../../internal/formats/go/dependencies.go) | `RangeHolds`: a requirement is a minimum, as minimal version selection reads it (R-GO-020) |
| [cleanup.go](../../internal/formats/go/cleanup.go) | `VersionLine`: the three numbers of a canonical version, one line (R-GO-020) |
| [vulnerability.go](../../internal/formats/go/vulnerability.go) | The adapter of OSV's ecosystem `Go`: a module path as written, a version with its `v` added (R-GO-020) |
| [exposure.go](../../internal/formats/go/exposure.go) | `Exposure()`: module paths, versions and a range of `>`, `>=`, `<`, `<=`, `=` joined by single spaces, at most 256 bytes (R-GO-021); `RepositoryPaths` is relay.go's `ofRepository`, so an endpoint's rules and the grants decide `supported`, `latest` and the tiles on the repository (Q-EP-118, Q-AUTHZ-460) |
| [formatdata/go/facts.go](../../internal/formatdata/go/facts.go), [queries/gomod_view.sql](../../internal/meta/postgres/queries/gomod_view.sql) | The port's reads and writes of the above: the dependency rows (`// indirect` is the kind `indirect`), the view's statements, the deprecated versions, `DependencySource` for the task describe |

The state against the checksum database (`checksumDatabase` of a version's details: `state`, and the database's `name` where one was
asked) is the remote's record of the version (`GomodViewVersions` joins `gomod_sumdb_records`); a local version has one only where a copy
brought it. A database named by its key is shown by the name in it (`databaseName`, Q-GO-36620).

## The remote class

A remote repository speaks the module proxy protocol to its upstream (Q-GO-9): the upstream path is the request's own path, so the URL map
holds no row. The engine owns freshness, collapsing, the negative cache and the circuit; the format adds the answers and the fill's check.
The shadowing check of a local's first publish (R-REPO-048) needs nothing of the format beyond `PackageDocumentPath`, the module's
`@v/list`; a mirror pass reads the same list through `u.Document` and fills each release's `.mod` and zip as a client's fetch does.

```mermaid
flowchart LR
  L["GET list, @latest,<br/>canonical .info"] --> M["RemoteFetcher.Metadata:<br/>documents of 600 s (Q-GO-10, Q-GO-27)"]
  M --> A["handlers_remote.go: list ∪ held versions,<br/>delivery rules, readable; @latest's fallback"]
  Q["GET master.info"] --> V["RemoteFetcher.Query (Volatile, 600 s per replica)"]
  F["GET .mod, .zip"] --> S["RemoteFetcher.Artifact: spooled; a zip streams<br/>to its client but the last 64 KiB (StreamsFill)"]
  S --> I["remote_fill.go InspectFill on the spooled whole:<br/>modzip.ReadServed, refused → 502, a streamed answer cut"]
  I --> C["hooks.go OnCommit → commitFill: version row,<br/>zip leads, gomod_versions with both h1:"]
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/go/remote.go) | The descriptor rows of the class remote (`probePath`, the TTLs, `MaxDocumentBytes`, the probe, `VersionCanon`, `DownloadUnitVersion`); `UpstreamRequest`, `UpstreamQuery` (a non-canonical `.info`), `PrepareFill` (an `@latest` or `.info` that names another module or version is `502`), `ProbeContent` |
| [handlers_remote.go](../../internal/formats/go/handlers_remote.go) | The answers of a remote: the list, `@latest`, `.info`, the files and a `HEAD` of a zip as a probe |
| [remote_fill.go](../../internal/formats/go/remote_fill.go) | `InspectFill`: a zip by `modzip.ReadServed`, a `.mod` by its parse (Q-GO-780). `StreamsFill`: a zip streams, a `.mod` is held (Q-GO-46). `commitFill`: the version, its lead file, its attributes and its `gomod_versions` row |
| [catalogue.go](../../internal/formats/go/catalogue.go) | The catalogue's `Lookup` by module path over `@v/list` and `VersionProbe`; no search, no levels (R-GO-013) |
| [presets.go](../../internal/formats/go/presets.go) | The preset `golang`, proxy.golang.org with sum.golang.org as its extra host, and so the repository `upstream/golang` (R-GO-013) |
| [probe_hint.go](../../internal/formats/go/probe_hint.go) | `ProbeHint`: `go_proxy_expected` for a web page, `go_proxy_private` for a plain-text `404` of the probe's `golang.org/x/mod/@v/list` |
| [mirror.go](../../internal/formats/go/mirror.go) | `MirrorLister`: the method `names` alone (the include's literal module paths); a module's plan is each listed release's `.mod` and zip |
| [formatdata/go/remote_purge.go](../../internal/formatdata/go/remote_purge.go), [backup/fixup/gomod.go](../../internal/backup/fixup/gomod.go) | A restore's purge of every remote's cache and its `gomod_versions` rows |
| [test/gostub](../../test/gostub/stub.go) | The counting upstream: a proxy host and a storage host its zips redirect to, a corpus of one-file modules, a `410`, a `500`, a query; `NewWith` names the hosts of the e2e set's Services |
| [test/gostub/control.go](../../test/gostub/control.go), [cmd/gostub](../../test/gostub/cmd/gostub/main.go) | The stub as a process of its own in the kind cluster ([deploy/dev/gostub.yaml](../../deploy/dev/gostub.yaml)): the control API (counters, the database key's verifier) behind a token, the key made at its start |

## The checksum database

A remote whose member `go.checksumDatabase` names a database (the form of `GOSUMDB`) looks every new version up before it fetches the
version's `.zip` or `.mod`, and compares the fetched bytes' `h1:` with the record (R-GO-012). The same remote relays the database below
`sumdb/<name>/` to clients (R-GO-014). The format runs x/mod's `sumdb.Client`; every read of the database is a `RemoteFetcher.Query`, so
the remote's egress rules, circuit and per-replica query cache apply, and the database's host must be the upstream's or in `extraHosts`.

```mermaid
flowchart LR
  F["fetch of .zip or .mod"] --> B["verify.go BeforeArtifact:<br/>planOf (policy, database, private paths, negative period)"]
  B -- "a record that stands (sumPlan.stands)" --> I
  B -- "none, or one that does not stand" --> L["sumdb.go lookup: sumdb.Client<br/>ReadRemote = Query sumdb/&lt;name&gt;/…"]
  L --> H["SumHead / SwapSumHead<br/>(gomod_sumdb_heads, compare and swap)"]
  L --> T["SumTiles (gomod_sumdb_tiles, 16 MiB)"]
  L --> P["storedHash compared, then PutSumRecord<br/>(replaces): verified | notInDatabase"]
  L --> M["a stored file contradicted: 502 and<br/>RemoteFetcher.IntegrityMismatch (security event)"]
  L --> U["require, a stored file: a failed lookup is its 502,<br/>one the request may not make 403 (unverified)"]
  P --> I["remote_fill.go InspectFill → checkRecorded:<br/>h1: = record's and = gomod_versions row's"]
  I --> C["commitFill: recordUnchecked, AddSumRecord<br/>(a version without a record)"]
  E["a stored .zip or .mod, every route"] --> SC["servecheck.go ServeCheck: require without<br/>a verified record 403 go_not_verified"]
  R["GET sumdb/&lt;name&gt;/…"] --> X["relay.go handleSumDB: supported = a Query of latest without cache, else 403;<br/>latest 60 s, lookup and tiles 1 h; a private lookup 404"]
```

| File | Responsibility |
|---|---|
| [settings.go](../../internal/formats/go/settings.go), [settings.schema.json](../../internal/formats/go/settings.schema.json) | The member `go`: `checksumDatabase` read as `GOSUMDB` (a known name with every key the go command carries for it, `knownKeys`; a key with a URL), and its identity, which its records carry (`database.ID`, Q-GO-23370; at most 2,600 bytes, Q-GO-36600); `privatePaths` as `GONOSUMDB` |
| [sumdb.go](../../internal/formats/go/sumdb.go) | `lookup`: one `sumdb.Client` per lookup over `sumOps` (the remote's queries, the store's tree head and tiles); `checkFurther`, the note of a lookup's answer against a known name's further keys before the client reads it (Q-GO-860); the failures mapped to `502` |
| [verify.go](../../internal/formats/go/verify.go) | `sumGate`, the decision per policy and record (`require` without a database refuses, Q-GO-32); a record stands for the plan it was taken under (`sumPlan.holds`, `stands`) and any other is looked up again, every stored file of the version compared by `storedHash` before the record is written (`compare`, Q-GO-45, Q-GO-10792), and a contradicted one reported to `RemoteFetcher.IntegrityMismatch` with its item's SHA-256; `unverified`, `require`'s refusal of a stored file whose lookup the request may not make (Q-GO-5321); `BeforeArtifact`; `checkRecorded`, the comparison `InspectFill` runs; `recordUnchecked` |
| [servecheck.go](../../internal/formats/go/servecheck.go) | `ServeCheck`, which the core asks on every route: under `require` a stored `.zip` or `.mod` of a remote without the version's `verified` record is `403 go_not_verified` (Q-GO-10790, Q-GO-10791), marked `errs.WithHeldBack` (Q-GO-17100); its settings and rows are one statement (`SumServed`), shared with the gate |
| [relay.go](../../internal/formats/go/relay.go) | The route `go.sumdb.get`: `supported` (Q-GO-31), the pass-through of `latest`, `lookup` and `tile`, the refusal of a private module's lookup and the delivery rules' `403` before a lookup is sent (Q-GO-1770); `ofRepository`, the paths that name no module (Q-EP-118, Q-AUTHZ-460); `notRelayed`, `403 go_sumdb_not_relayed` for `supported` and `404` for every other path of a database not relayed, since a `404` to `supported` sends the go command to the database itself (Q-GO-44); `sumdbRequest`, the upstream request of a database path |
| [formatdata/go/sumdb.go](../../internal/formatdata/go/sumdb.go), [queries/gomod_sumdb.sql](../../internal/meta/postgres/queries/gomod_sumdb.sql) | The records (a lookup's replaces the version's, a fill's `notChecked` only where none is), the tree heads (compare and swap) and the registered cache of tiles, over [00258_gomod_sumdb.sql](../../internal/meta/postgres/migrations/00258_gomod_sumdb.sql) and the bounds of [00424_sumdb_key_bound.sql](../../internal/meta/postgres/migrations/00424_sumdb_key_bound.sql); a restore's purge drops a remote's records |
| [test/gostub/sumdb.go](../../test/gostub/sumdb.go) | The stub's checksum database at `sum.go.localhost`: x/mod's `sumdb.TestServer` with a key the test makes, a copy whose notes do not verify (`/tampered/`), one that is down (`/down/`), versions it lacks or records with other hashes |

The platform gives the format two things for it: `ChecksumFormatChecked` (a catalog fact) makes the engine leave `require` to the
format's check, and a query a background download's work makes runs with the download's populate check (`formathost/query.go`), so a
probe's download looks its version up as the system. A fill the format refuses as `upstream_integrity_mismatch` gets the engine's security
event `proxy.integrity_mismatch` (`proxy/artifact.go fillRefused`); a stored file the database contradicts gets the same event through
`RemoteFetcher.IntegrityMismatch`, which `formathost/remote.go` hands to `proxy.Engine.IntegrityMismatch` with the caller's request (Q-GO-45,
ADR-636).

## The virtual class

A virtual repository's list is the core's merged-metadata cache over `Virtual().Merge`: the plan applies claims and the caller's read of
each member first, a local member's part is its version rows (`LocalDocument`), a remote member's its stored `@v/list`. Every other
answer walks the members in the resolution order (tier, then position) and takes the first that has the version. A `PUT` is the
dispatcher's: the local route goes to the deploy target, or `405` without one.

```mermaid
flowchart LR
  L["GET list"] --> M["Resolver().Metadata → virtual.go Merge:<br/>first member wins; held versions; Known"]
  M --> F["handlers_virtual.go: readable per member,<br/>200 empty if a remote knows the module (Q-GO-36)"]
  A["GET @latest, .info"] --> W["walkMembers over the plan:<br/>local rows, or the remote's own answer"]
  Z["GET .mod, .zip"] --> R["Resolver().Artifact: local, cached,<br/>fill through the remote (BeforeArtifact)"]
  S["GET sumdb/&lt;name&gt;/…"] --> P["relay.go virtualSumDB: private over every member<br/>(Q-GO-35; a copied verified version is public, Q-GO-42), its hint only to a reader (Q-GO-39),<br/>else the first relaying remote's handleSumDB"]
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/go/virtual.go) | `Virtual()`: `Merge` for the list and `FirstMatch` for the rest, `LocalDocument` (a local member's versions as the merge reads them), `Merge` (each part read, a remote's restricted to what it stored for a caller who may not fill, the first member's version kept, `Known` where a remote member answered) |
| [handlers_virtual.go](../../internal/formats/go/handlers_virtual.go) | The answers of a virtual: the list through `readable` per member, `@latest` from the list (`offered`: less the pseudo-versions only a copy offers) or the first remote's, `.info` from the first member that has it, the files through `Resolver().Artifact`, a `HEAD` of a zip as a probe |
| [handlers_remote.go](../../internal/formats/go/handlers_remote.go) | `remoteLatest`, `remoteInfoDoc`, `remoteQueryInfo` and `remoteListed`: a remote's answers without the authorization, which a virtual's member request reuses |
| [relay.go](../../internal/formats/go/relay.go) | `virtualSumDB`, `virtualPrivate`, `relayedBy` (the identities of the databases the remote members relay under a name, Q-GO-23370), `privateLookup` (the hint to `GONOSUMDB` or the one `404` of a missing module); the route serves every class, and a local answers as a repository that relays nothing (`notRelayed`) |

## Setup, guide and screens

The client `go` (GO-9, R-GO-018, R-GO-019) carries the whole path in one tab: the token in `~/.netrc`, `GOPROXY`, `GOSUMDB` at the
repository's relay (Q-GO-43), `GONOSUMDB`, the get, and the publish by `git archive` and `curl` (Q-GO-37). `GONOSUMDB` names the prefixes of the modules the repository's local members hold:
the API reads them for any format whose template names `.LocalPrefixes` and that cuts names by `PackagePrefixer`.

```mermaid
flowchart LR
  T["setup.go: go.nosumdb.configure<br/>names .LocalPrefixes"] --> A["api/v1 setup_prefixes.go:<br/>local members, package view<br/>with the caller's scope, 200 by name"]
  A --> C["Format.PackagePrefix:<br/>the first two path elements, at most 5"]
  C --> S["GONOSUMDB=git.corp.example/payments,…<br/>none read: the marked example"]
```

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/go/setup.go) | The client and its six templates; `PackagePrefix` and `MaxPackagePrefixes`; the `.netrc` line keyed by `hostport`, as the go command looks it up |
| [guide.go](../../internal/formats/go/guide.go), [guide/](../../internal/formats/go/guide/) | The guide's sections, each filtered to the classes the descriptor serves (the virtual's join with GO-8) |
| [setup_prefixes.go](../../internal/api/v1/setup_prefixes.go) | `LocalPrefixes`: the local members, the read through the view, the prefixes once each |
| [go-facts.ts](../../web/src/app/views/packages/go-facts.ts) | The version page's block **Module**, the requirements as the block of dependencies, the state against the checksum database, a module's other major versions |
| [go-api.ts](../../web/src/app/api/go-api.ts), [go-upload-dialog.ts](../../web/src/app/features/repositories/content/go-upload-dialog.ts) | **Upload module**: the module and the version read from the zip's first local header, case-encoded into the `/files/` path; a zip it cannot read goes to `module.zip` and once more to the path the `400` names (Q-GO-38) |

The remote's creation form shows the preset's `checksumDatabase` in its field: the format list serves a preset's `settings`, and
`withPresetDefaults` makes them the schema's defaults while the preset's URL stands, so the field holds the value and the create omits
it for the server to store (R-REPO-062). The renders' modules are [go.ts](../../web/e2e/renders/go.ts).

## Tests

| Tier | Package: what | Data | Package seconds (measured 2026-12-13; with `-race` as `make test` about 1.2 each) |
|---|---|---|---|
| Unit | `go/modpath`, `go/version`, `go/gomodfile`: tables of strings; the order against `semver.Sort` and the sort key's bytes for every pair (`TestR_GO_003_*`, `TestR_GO_004_*`, `TestR_GO_005_*`) | strings, two go.mod files inline | 0.3 for the three |
| Unit | `go/modzip`: zips built in the test, each also given to x/mod's `zip.CheckZip`, `zip.CreateFromDir`, `zip.Unzip` and `dirhash.HashZip`; the hostile cases (a path outside the prefix, case collisions, a file past its bound, more entries than the bound, a link, a file that inflates past its declared size, a ratio declared past 1,000:1), a file of about 120:1 taken, a zip of 10,002 files read, the case collisions of 20,000 trees of names against `zip.CheckFiles` (`TestR_GO_005_*`) | zips of a few hundred bytes, one of 1.4 MB of empty files; 1.4 MiB deflated to about 12 KiB for the ratio, 64 KiB for the README's cut | 0.5 |
| Kit | `go`: `TestR_GO_001_R_GO_022_Conformance` over the kit's in-memory host, with the delete, the trash and the restore (check 9) and a zip attested, a `.mod` not (check 18) | zips of a few hundred bytes | 0.1 |
| Unit | `go`: what the go command leaves out, a version taken by its hashes in every state, `@latest`'s choice (`TestR_GO_006_*`, `TestR_GO_007_*`, `TestR_GO_008_*`); the recipe of a module in a folder against x/mod's `zip.CreateFromVCS` in a temporary git repository, no network; the trash and its restore over the in-memory host (`TestR_GO_009_*`) | zips of a few hundred bytes; one commit | 0.3 |
| Unit | `go`: the marks of the newest version (`TestR_GO_009_TheNewestVersionMarks…`), the advisory names and versions (`TestR_GO_020_…`), the range grammar and its 256-byte bound (`TestR_GO_021_…`); the kit's lines and ranges (check 11) and exposure (checks 29 and 35). `formatdata/go`: the extractor over a `go.mod`'s facts with an `// indirect` line (`TestR_GO_020_…`) | strings, the in-memory host's zips of a few hundred bytes | under 0.1 |
| Unit | `go`: a fill stored as the upstream sent it or refused (`TestR_GO_010_*`), the probe's route (`TestR_REPO_065_*`), the hint and the mirror's names (`TestR_GO_013_*`); the kit's remote, delivery, catalogue and plan checks (a mirror pass's plan against the probe's, check 28) in `TestR_GO_001_R_GO_022_Conformance` | zips of one `go.mod`, answers of a few dozen bytes | 0.1 |
| Unit | [test/gostub](../../test/gostub/): the stub's protocol, hosts and counts; as the e2e set runs it (`TestStubOfTheE2ESet`: the Services' hosts, a redirect without the port 443, the key it makes, the control API) | the corpus | 0.25 |
| Unit | `go`: the gate's decision over every policy, record and answer, records that no longer stand and stored files among them (`TestR_GO_012_TheChecksumDatabasesPolicies`), a lookup over a fake log of x/mod's `sumdb.TestServer` behind the in-memory remote (`TestR_GO_012_ALookupProvesTheRecordAgainstTheLog`), one in a database of two keys (`TestR_GO_012_ALookupNeedsTheSignatureOfEveryKeyOfAKnownName`), the records of the remote's own settings that stand or not (`TestR_GO_012_ARecordStandsOnlyForThePlanItWasTakenUnder`), a stored zip the log contradicts reported for its security event (`TestR_GO_012_AStoredFileTheDatabaseContradictsWritesTheSecurityEvent`), a version verified as a whole (`TestR_GO_012_ALookupVerifiesTheVersionAsAWhole`), the serve check (`TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord`), `require`'s reasons for a stored file it does not serve (`TestR_GO_012_RequireSaysWhyAStoredVersionIsNotServed`), the refetch of an evicted zip, the setting read as `GOSUMDB`, the relay's answers (`TestR_GO_014_*`); the kit's content cases of `go.sumdb.get`. `formathost`: a query of a background download takes the download's populate check (`TestR_GO_012_AQueryOfABackgroundDownloadTakesTheDownloadsPopulateCheck`). `proxy`: a streamed fill keeps its last 64 KiB until the hook accepted it (`TestR_REPO_041_AFillTheFormatInspectsWhileItStreamsKeepsItsTailUntilTheHookAccepts`, bodies of 80 KiB), the event of a stored artifact a format found contradicted (`TestR_REPO_041_AStoredArtifactTheFormatFindsContradictedWritesTheSecurityEvent`) | a key made in the test, records of two `h1:` lines | under 0.01 each |
| Integration | [goremote](../../test/integration/goremote/): two lists one request, a zip once across the redirect, a `.mod` alone, an absence remembered, `410`, `500`, a query, a rule, a zip of 10,001 files, a restore's purge (`TestR_GO_010_*`, one installation); in the same installation a mirror pass of one module ([catalogue_test.go](../../test/integration/goremote/catalogue_test.go)) | zips of one `go.mod`, about 200 bytes, and one of 1.5 MB of empty files | 3.8 to 6.4, 2.7 of it requests |
| Integration | [goremote](../../test/integration/goremote/sumdb_test.go): the stub's checksum database with an ML-DSA-44 key made in the test, seven remotes (verified after one lookup, a zip with a vendored package stored as it came, a second version and no tile twice, a mismatch with its security events, a zip of 96 KiB the database contradicts cut before its last 64 KiB, a database and `require` set on a remote that stored three versions with the security event of the contradicted one, a stored version refused while the database is down and to a caller who may not fill, directly and through a virtual, on `/files/` and to a copy, an absence, `require`, a database that is down, a private module, a note that does not verify; `supported`, the relay's cache, a private lookup refused) (`TestR_GO_012_R_GO_014_*`, one installation) | modules of one `go.mod`, one with a pad file of 96 KiB; notes and tiles of a few hundred bytes | 1.9 with the installation's setup (2026-12-15: the two LO-89 steps 0.04 and 1.0, most of it the wait for the audit event written after the answer) |
| Unit | `go`: the merge over fakes, a version from the first member (`TestR_GO_015_AVersionComesFromTheFirstMemberThatHasIt`), a probe through a virtual (`TestR_REPO_065_WhatAProbeOfGoIsThroughAVirtualRepository`); the kit's merge (check 5) | lists of a few lines | under 0.01 each |
| Integration | [govirtual](../../test/integration/govirtual/): a local and a remote of the stub with its checksum database in two virtuals (one with a deploy target): the publish through the virtual and `405` without a target, the shadowing check of a first publish to the local, the merged list after a claim, an untagged module, `@latest`, `.info` and files from the first member, a caller who may not fill, the relay and a private lookup refused, a copy of a verified version at the default that leaves the module's other versions and lookups to the remote, a copy no database verified with its note, the same copy again with the record for an owner alone, and a record of a second stub's database of the same name that moves no lookup (`TestR_GO_015_R_GO_016_R_GO_014_*`, one installation) | modules of one `go.mod`, about 200 bytes | 7.1 with the installation's setup |
| Integration | [golocal](../../test/integration/golocal/): the `PUT` and `/files/`, the refusals, a version once, the case confusion, the documents, `304`, the read filter (`TestR_GO_006_*`, `TestR_GO_007_*`, `TestR_GO_008_*`); the delete through the items API and `/files/`, the tombstone, a `.mod` alone refused (`TestR_GO_009_*`, one installation for its five cases); an endpoint with a rule `>=v1.1.0`, the marks and the dependents through the package API (`TestR_GO_021_*`, one installation) | zips of 200 to 700 bytes | about 13, each test's installation 1.3 to 3.9 of it |
| Unit | `go`: a copy decided as a publish, the same copy again, a target's other files, a zip alone refused, the move's tombstone (`TestR_GO_009_ACopyIsDecidedAsAPublishOfTheSameFiles`); a toolchain copied only with its verified record (`TestR_GO_009_AToolchainIsCopiedOnlyWithItsVerifiedRecord`); the note and the record a second copy brings (`TestR_GO_009_ACopySaysWhatNoDatabaseVerifiedAndASecondOneBringsTheRecord`; [copy_test.go](../../internal/formats/go/copy_test.go)); the kit's check 31, two repositories on one in-memory port keyed by repository | zips of a few hundred bytes | under 0.01 |
| Integration | [golocal](../../test/integration/golocal/copy_test.go): the copy by the version route into a second local repository, its files and row against the source's, `copiedFrom`, the target's `sumdb/…/supported` `403 go_sumdb_not_relayed`, a move with its tombstone (`TestR_GO_009_ACopiedVersionKeepsItsHashesAndTheTargetRelaysNoChecksumDatabase`, one installation) | two zips below 600 bytes | 6.1 with the installation's setup |
| e2e | set `go` ([go_test.go](../../test/e2e/go_test.go), [e2e.md](e2e.md#the-go-tests)): the runner's go command through a virtual over a local and a remote of the stub in the kind cluster, verified through the virtual's relay, and its `401` without a `.netrc` (`TestR_GO_017_R_GO_023_TheGoCommand`) | two modules of one `go.mod`, zips of about 200 bytes | 2.6 to 2.9; the step 26 to 46 s |
| Unit | `go`: every snippet of the three classes, no token in a URL or an argument, the `.netrc` host as the URL writes it, the prefix, the guide for every class, its codes (`TestR_GO_018_*`); `api/v1`: the setup with the prefixes of the local members through the view (`TestR_GO_018_*`) | strings | under 0.01 each |
| Web unit | `clients.spec.ts`, `go-facts.spec.ts`, `go-api.spec.ts`, `go-upload-dialog.spec.ts`, the Go cases of `repository-create.spec.ts`, `repository-content.spec.ts`, `package-detail.spec.ts` and `package-version.spec.ts` (R-GO-006, R-GO-018, R-GO-019) | the fakes' modules, a zip of a few hundred bytes | 1.8 for the 14 cases, 0.44 the slowest; the virtual's creation 0.07 |
| Renders | `new-go-*`, `setup-go-*`, `repository-go-upload`, `repository-settings-go-remote`, `package-go-versions`, `package-version-go*` over [go.ts](../../web/e2e/renders/go.ts)'s five modules, the virtual `go` over `go-modules` and a remote of the module mirror that fetches nothing; the selection keeps ten pairs on a push | zips of a few hundred bytes | 197 of worker time for the 17 pairs of screen and kind; the push's 10 pairs 99 (`new-go-virtual` 9.8, `setup-go-virtual` 5.6) |
