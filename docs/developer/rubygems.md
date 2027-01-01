# The RubyGems format

Status: the leaves (package GEMS-3 of [rubygems-plan.md](../projektplan/plans/rubygems-plan.md)), the bare token's method `bare_token`
(GEMS-1), the format with its class `local` (GEMS-4), the delete, the restore, the copy and the signatures (GEMS-5), the class `remote`
(GEMS-6) with its connection test, search and mirror (GEMS-7), the view data, the dependencies, the advisories, the runtime and the
exposure (GEMS-8), the class `virtual` with the built index (GEMS-9), the setup, the guide and the screens (GEMS-10) and the e2e set `rubygems`
(GEMS-11) are built. The requirements are in
[spec/formats/rubygems.md](../spec/formats/rubygems.md).

## The local class

```mermaid
flowchart LR
  push["POST api/v1/gems<br/>.gem or gem push --attestation's form"] --> p["push.go, pushed.go<br/>read, name, deploy, admissible, shadowing"]
  put["PUT /files/…/gems/&lt;full&gt;.gem<br/>the screen's upload"] --> d["deploy.go<br/>RawDeploy: the gem's own path"]
  d --> p
  p -- "spool, Commit<br/>attestations as a companion" --> hook["hooks.go OnCommit<br/>gem locked by its fold, admissible again"]
  hook --> rows[("rubygems_gems<br/>rubygems_files")]
  hook --> facts["formatdata facts.go<br/>PutVersionFacts"]
  dc --> facts
  facts --> pf[("package_dependencies<br/>package_runtimes")]
  yank["DELETE api/v1/gems/yank<br/>R-API-085's yank and unyank"] --> y["yank.go<br/>the Yanker"]
  y --> rows
  rows --> docs["versions.go, info.go<br/>versions, info/&lt;name&gt;, names"]
  rows --> specs["specs.go, spec.go<br/>the specs files, the .rz"]
  docs --> filter["filter.go<br/>readable"]
  specs --> filter
  gem["GET gems/&lt;full&gt;.gem"] --> items[("items")]
  signin["POST api/v1/api_key<br/>api/v1/gems/&lt;name&gt;/owners"] --> s["signin.go<br/>403 with the page to go to"]
  trash["delete, restore, purge<br/>copy, move"] --> dc["delete.go, copy.go<br/>the row's state, the attestations along"]
  dc --> rows
  items --> sig["signatures.go<br/>gem-x509, the bundles"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/rubygems/format.go) | The descriptor (R-GEMS-001), the remote's facts added by `remoteFacts` of [remote.go](../../internal/formats/rubygems/remote.go): `FetchAnyFile` (Q-GEMS-37), the name rule of patterns, the properties `gem.*`; `Inspect` of a `.gem` that reaches the repository by its path |
| [routes.go](../../internal/formats/rubygems/routes.go) | The twelve routes of R-GEMS-002, each with its own matcher, the scheme `AuthSchemeBare` on the push, the yank, the signin and the owners; `Classify`, a `.gem` and its attestations content, `info/<name>` the gem's document, `versions`, `names` and the specs files documents filtered by name, a `.rz` computed |
| [versions.go](../../internal/formats/rubygems/versions.go), [info.go](../../internal/formats/rubygems/info.go) | The compact index rendered from the rows at each request (R-GEMS-005): `versions` with the kept info MD5, or the MD5 of the info this caller is served when it reads fewer files; `info/<name>` from the kept lines in RubyGems' order; `names`; `writeDoc`, the `ETag`, `Repr-Digest`, `304` and `no-cache` of every document |
| [specs.go](../../internal/formats/rubygems/specs.go), [spec.go](../../internal/formats/rubygems/spec.go) | The three specs files and a version's `.rz` written by the leaf `marshal` from the rows and the kept specification (R-GEMS-006); a tuple names the platform a file is served at, the `.rz` the original one (Q-GEMS-61); a file at a content address is left out (Q-GEMS-63) |
| [handlers_local.go](../../internal/formats/rubygems/handlers_local.go) | A `.gem` as stored, immutable |
| [push.go](../../internal/formats/rubygems/push.go) | The push (R-GEMS-009): the raw `.gem` or the form with its `attestations`, the `.gem` read by `gemfile`, its file name read back (`names.ReadsBack`), `publish` for the push and the deploy alike: `deploy` on the path, `admissible`, the claims and the shadowing check of a first version, the commit with the attestations at `gems/<full>.gem.attestations.json` |
| [pushed.go](../../internal/formats/rubygems/pushed.go) | `pushedName`, the one place that names a pushed file: the content address of a build for one Ruby, else the platform as RubyGems writes it today, the only name Bundler asks for (R-GEMS-003, Q-GEMS-5800); `admissible`, whether it may be stored: the spelling, a file once by its name, a build once per platform and Ruby, for a push a platform once however it is spelled (Q-GEMS-38920), the tombstone, an equal version (R-GEMS-010) |
| [hooks.go](../../internal/formats/rubygems/hooks.go) | `OnCommit`: the package row, the gem locked by its folded name, `admissible` again, the version with each `.gem` linked to it, the file's row with its info line (`specLine`, which a remote's fill shares), a yanked version's yank inherited, the info MD5, `package.published` |
| [deploy.go](../../internal/formats/rubygems/deploy.go) | `RawDeployer`: a `PUT` through `/files/` runs the push's checks, at the path a push gives the gem alone (`422 rubygems_deploy_path` with `canonicalPath`), decided before the body where the path names a gem (Q-GEMS-100); `ScreenPublisher` sends the screen's upload there (R-GEMS-011) |
| [yank.go](../../internal/formats/rubygems/yank.go) | `gem yank`'s form and the platform's `Yanker` in one function (R-GEMS-012): a version with all its platforms, or the files built for the platform `--platform` names (Q-GEMS-12791), the info MD5, the revision; `versionYank`, a version's yank: every live file is yanked |
| [signin.go](../../internal/formats/rubygems/signin.go) | `gem signin` and `gem owner`: `403` with the token page or the members page (R-GEMS-014) |
| [filter.go](../../internal/formats/rubygems/filter.go) | `readAccess` by the host's read scope; `readable`, the one filter of every list by each file's read |
| [errors.go](../../internal/formats/rubygems/errors.go) | Every error as one line `<code>: <sentence>` of `text/plain`, the `401`'s `Basic` challenge and the token page (R-GEMS-007, Q-GEMS-38) |
| [store.go](../../internal/formats/rubygems/store.go) | The data port `Store`, implemented by [formatdata/rubygems](../../internal/formatdata/rubygems/store.go) over [rubygems.sql](../../internal/meta/postgres/queries/rubygems.sql) (`Listed` reads the rows as they arrive, `ListedSize` says beforehand what they weigh); its row types in [rows](../../internal/formats/rubygems/rows/rows.go); `keyOf`, the key of a gem's rows by the repository's class: ask it wherever the repository may be of either class (Q-GEMS-38910) |
| [view.go](../../internal/formats/rubygems/view.go) | The version screens' order by `gemver`; `Describe` from the kept specifications of a version's live files (the summary and the yank for a list; the facts, dependencies by type, links and platforms for its page, R-GEMS-024); `leadOf`, the file that speaks for the version, and `platformName`, which names a file at a content address by its real platform; `runsOf`, the extensions an installation builds (Q-GEMS-8430); `Find` by summary |
| [file_names.go](../../internal/formats/rubygems/file_names.go) | What names a file at a content address, "arm64-darwin, Ruby 4.0" (`formats.FileNamer`, Q-UI-2625): the paths say which files are asked for, one statement (`RubyGemsAddressFiles`) reads their versions, the member `label` of the API carries it |
| [dependencies.go](../../internal/formats/rubygems/dependencies.go), [cleanup.go](../../internal/formats/rubygems/cleanup.go) | `DependencyRanges` by `Gem::Requirement`, a pre-release only where the requirement names one; `VersionLiner`, the release's first three numbers (R-GEMS-025) |
| [vulnerability.go](../../internal/formats/rubygems/vulnerability.go), [exposure.go](../../internal/formats/rubygems/exposure.go) | OSV's `RubyGems` by the gem's name as written; the exposure adapter with a range in RubyGems' requirement grammar, every path without a gem a document `readable` cuts (R-GEMS-025, R-GEMS-026) |
| [facts.go](../../internal/formatdata/rubygems/facts.go) | The extractor: a version's runtime dependencies and the Ruby of its files' `required_ruby_version`, written by `PutVersionFacts` where a file is recorded (a push or a remote's fill), removed, restored or copied, and read by the task `describe` |
| [delete.go](../../internal/formats/rubygems/delete.go) | `RemovalLocker`, `OnItemsRemoved` and `OnItemsRestored` (R-GEMS-013), of a local and of a remote: the file's row `trashed`, `deleted` (the tombstone) or `live` again in the transaction that moves the item, the attestations along with their `.gem` and refused alone, a version without a live file trashed or deleted, the info MD5 and the revision |
| [copy.go](../../internal/formats/rubygems/copy.go) | `VersionCopier` and `ItemsCopier` (R-GEMS-013): a version's live `.gem`s and their attestations; in the target the name's claim and `admissible`, the source's rows; a file's yank is the target's version's where that is yanked, else the source file's (Q-GEMS-39); attestations brought to a held `.gem` are noted at its row (`noteAttestations`, Q-STOR-90200) |
| [signatures.go](../../internal/formats/rubygems/signatures.go) | The adapter (R-GEMS-027): a signed `.gem` as `gem-x509`, each bundle of its attestations as `provenance`; the gate's kinds; the receipt attestation of every `.gem` under its name and version |
| [bastion.go](../../internal/formats/rubygems/bastion.go) | The Bastion's facts, the error shape `text` |
| [gemtest](../../internal/formats/rubygems/gemtest/gemtest.go) | A deterministic `.gem` of 4 KB (the blocks of its tar) as `gem build` writes one, signed as `gem build` signs with a key and the `gem cert` certificates it makes, or over SHA-1 as RubyGems before 2.7 signed (`Signing.SHA1`), a Sigstore bundle's shape and `gem push --attestation`'s form, for the tests of the format, of `gemx509` and of the integration tier |

The migration [00313_rubygems.sql](../../internal/meta/postgres/migrations/00313_rubygems.sql) makes two tables;
[00353_rubygems_files_platform.sql](../../internal/meta/postgres/migrations/00353_rubygems_files_platform.sql) took the original platform
out of the second, which only the kept specification holds now (Q-GEMS-61), and
[00368_rubygems_files_unread.sql](../../internal/meta/postgres/migrations/00368_rubygems_files_unread.sql) added `unread` (Q-GEMS-2010):

| Table | Column | What it holds |
|---|---|---|
| `rubygems_gems` | `repo_id`, `name_fold` | the key: in a local the name's fold, one spelling per name (Q-GEMS-6), in a remote the name as written (Q-GEMS-38910); `keyOf` gives it by the class |
| | `name`, `info_md5` | the spelling held; the MD5 of the info a caller who reads every file is served, the last field of the gem's `versions` line |
| `rubygems_files` | `repo_id`, `name_fold`, `version`, `platform` | the key: one `.gem` per version and last part of the file name. `platform` is `ruby` for a pure gem, else the platform or the file's content address (Q-GEMS-5800); in a remote, and in what was copied from one, also the gem's own spelling of the platform (Q-GEMS-64), so read it with `names.Address` before you show it |
| | `sha256`, `size`, `info_line` | the `.gem`'s checksum and the file's line of `info` as served, `created_at` its publish time |
| | `spec`, `prerelease` | the kept specification (R-GEMS-004), from which the `.rz` is written |
| | `unread` | a remote's `.gem` Quader did not read: `spec` is `{}`, and every statement that renders an index or a version's facts leaves the row out (Q-GEMS-2010) |
| | `attestations` | whether the push kept Sigstore bundles beside the `.gem` |
| | `yanked`, `yank_reason` | the file's yank; a version is yanked when every live row of it is (Q-GEMS-12791) |
| | `state`, `removed_at` | `live`, `trashed` or `deleted`: a deleted file stays as a tombstone that keeps its `sha256` for 90 days (R-GEMS-010) |

`rubygems_files` cascades from `rubygems_gems`, which `upstream_repository_purge` names; the migration recreates the function.

A row moves between its states with the `.gem`:

| Event | Row | The documents |
|---|---|---|
| push, deploy, upload | `live`; a tombstone of the same `sha256` (or older than 90 days) is taken over | list the file |
| yank, unyank | `yanked` on every live row of the version; a yank with `--platform` on that platform's rows alone | drop and list those files again |
| delete into the trash, restore, delete for good or purge | `trashed`, `live`, `deleted`; the version is deleted once no file of it lies in the trash can (`settleVersions`) | drop the file, list it again, drop it |
| copy, move into another local | `live` in the target from the source's row; a move leaves `deleted` in the source | list it in the target |

## The remote class

A remote passes the upstream's documents through and keeps a row per `.gem` it filled, with the upstream's line, so that `info` holds the
versions the upstream dropped (R-GEMS-015 to R-GEMS-017).

```mermaid
flowchart LR
  c["versions, names<br/>info/&lt;name&gt;, specs files"] --> h["handlers_remote.go<br/>serveStored: ETag, Range by OpenRange<br/>kept.go: a caller who reads some names"]
  i["info/&lt;name&gt;"] --> held["held.go<br/>the upstream's bytes, or held lines appended"]
  h --> eng["remote engine<br/>Metadata: fill, period, tail of versions"]
  held --> eng
  g["gems/&lt;full&gt;.gem, .rz"] --> f["handlers_remote.go handleRemoteFile<br/>Artifact"]
  f --> ba["remote.go BeforeArtifact<br/>the line's checksum"]
  ba --> eng
  eng --> up[("index.rubygems.org<br/>rubygems.org")]
  eng -- "fill of a .gem" --> fi["hooks_remote.go<br/>InspectFill, commitFill: the row with the line,<br/>PutVersionFacts"]
  fi --> rows[("rubygems_gems<br/>rubygems_files")]
  rows --> held
```

| File | Responsibility |
|---|---|
| [remote.go](../../internal/formats/rubygems/remote.go) | The class's facts; the adapter: the index of `rubygems.org` read from `index.rubygems.org` (Q-GEMS-17), what each path expects and how a document is read before it is stored, `versions` append-only, `BeforeArtifact` with the line's checksum (Q-GEMS-20, Q-GEMS-42), `VersionLister`, the version canon, the probe's content |
| [refusal.go](../../internal/formats/rubygems/refusal.go) | The store's `403` with an XML body of a `.gem` or a `.rz` read as the file's absence (Q-GEMS-41) |
| [presets.go](../../internal/formats/rubygems/presets.go) | The preset `rubygems`: rubygems.org with `index.rubygems.org` as its further host (Q-GEMS-22) |
| [catalogue.go](../../internal/formats/rubygems/catalogue.go), [catalogue_read.go](../../internal/formats/rubygems/catalogue_read.go) | The search through the source's `api/v1/search.json`, its first page of 30, a gem's exact name first (Q-GEMS-50); the lookup and `VersionProbe` over `info/<name>`, each platform of a version once and no content address; a lookup's text read as the gem `gem install`, `gem fetch`, `bundle add` or a page of rubygems.org names; the guide of a gem's name |
| [probe_hint.go](../../internal/formats/rubygems/probe_hint.go) | The connection test's hint of a web page, a source without a compact index and a `versions` without `---`, and its fact `searchUrl` (Q-GEMS-49); the stage `index`, which asks `versions` on the index host where that is not the source's (Q-GEMS-12790) |
| [mirror.go](../../internal/formats/rubygems/mirror.go) | The mirror's `names`: the gem names the include patterns name literally; a gem's plan, each line's `.gem` of its `info`, newest first (Q-GEMS-50), but one whose file name does not read as that gem's (H-4974) |
| [handlers_remote.go](../../internal/formats/rubygems/handlers_remote.go) | The documents of many names served as stored, with `ETag`, `Repr-Digest`, `304` and one range read by `OpenRange` (Q-GEMS-44), or filtered by name for a caller who reads some names (`filteredDocument`, Q-GEMS-43); a `.gem` and a `.rz` through the engine's `Artifact` |
| [upstream_info.go](../../internal/formats/rubygems/upstream_info.go) | The one reader of an upstream's info file: `walkInfo` counts the lines (at most `maxInfoLines`, Q-ARCH-1588) and hands them out one at a time; `findLine` ends at a file's line, `findFile` says too whether a line names its version; `readMeter` charges what a caller keeps |
| [held.go](../../internal/formats/rubygems/held.go) | `info/<name>`: the upstream's bytes, or the lines the caller reads with a line appended for each held file the upstream no longer lists (Q-GEMS-21) |
| [hooks_remote.go](../../internal/formats/rubygems/hooks_remote.go) | A filled `.gem` read by `gemfile` and held to its path (`servedAs`, Q-GEMS-63, or `hyphenated`, a version the gem writes with a hyphen, Q-GEMS-52540; `502 upstream_package_mismatch` for another file); what is recorded names the path's version (`listedAs`), its version and row written with the stored info's line (read by the inspection, taken while the stored info has the same digest, [Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) where it names the stored SHA-256 (else its specification's under the path's last part, `ownLine`), `gem.unchecked` unless `CommitEvent.Verified` holds that SHA-256 (`heldToLine`, Q-GEMS-55); one `gemfile` refuses is the version its path names, with `gem.unread`, the reader's code, and a row that says `unread` (Q-GEMS-42, Q-GEMS-2010); a version the stored info names on no platform is stored `Unlisted` (Q-REPO-131280); and the version's facts by `PutVersionFacts`; the same over a stored file read again (Q-STOR-8750) |
| [formatdata/rubygems/remote.go](../../internal/formatdata/rubygems/remote.go) | The stored info file read for a fill's inspection (`StoredDocument`), its digest for the commit with its row held (`HoldDocumentDigest`), and the purge of a restore's remote rows, which [backup/fixup/rubygems.go](../../internal/backup/fixup/rubygems.go) runs |

A request for `versions` and for a `.gem`:

| Request | What the remote does |
|---|---|
| `GET versions`, fresh | the stored object's range or whole, `ETag` of its SHA-256, `Repr-Digest`; no upstream request |
| `GET versions`, stale | `Range: bytes=<size-1>-` to the upstream (ADR-741), the tail appended and held to `Repr-Digest`, else fetched whole |
| `GET gems/<full>.gem`, not stored | `info/<name>` read through the engine, the line's checksum announced, the `.gem` fetched, checked, read and recorded |
| `GET gems/<full>.gem`, absent upstream | `403 application/xml` read as `Missing`: `404`, remembered 600 s |

## The virtual class and the built index

A virtual repository and a remote with delivery rules serve `versions`, `names` and the three specs files from a build the job
`rubygems-index` stores; `info/<name>`, the `.rz` and the `.gem` come from the member the build took the name from (R-GEMS-019 to
R-GEMS-021). A change of a local member, a setting (not a description's, `repository.ServingChanged`), a rule or a claim and the creation
of the repository enqueue the build in their own transaction, without delay; a run that a changed gem asked for sooner after the last build
than that one took asks for a later one and ends (Q-GEMS-38890); a read enqueues it for what no write shows, after the interval (Q-GEMS-19940).

```mermaid
flowchart LR
  rq["GET versions, names<br/>specs files"] --> hb["handlers_built.go<br/>builtAccess, currentBuild"]
  hb -- "fingerprint differs" --> rb["RequestBuild<br/>the job on index:&lt;id&gt;"]
  rb -- "after the interval" --> job["build.go RunIndex<br/>members' states, cursors"]
  ch["SetInfoMD5: a local member's list<br/>the hooks: created, settings, rules, claims"] -- "enqueue.go: in the transaction, at once" --> job
  rx["POST …/reindex<br/>Reindex: whole"] --> job
  job --> ap["a line appended per changed name<br/>anew on the month's first run, a reindex<br/>or when a member left"]
  ap --> tb[("rubygems_builds, rubygems_build_files<br/>rubygems_build_names")]
  tb --> hb
  hb -- "a filtered caller<br/>or an exposure" --> fs["filteredBuild, kept.go<br/>from the state, piece by piece"]
  info["info/&lt;name&gt;, .rz, .gem"] --> own["virtual.go owner<br/>the build's member of the name"]
  own -- "nobody serves it,<br/>versions names it" --> em["info.go handleInfoRoute<br/>the empty info"]
  tb --> own
  own --> mem["the member's own handler"]
  push["push, yank"] --> wt["virtual.go writeTarget<br/>the deploy target"]
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/rubygems/virtual.go) | The class's facts and adapter (the core merges no path); `builtFrom` and `owner`, the member the build took the name from, which serves the info, the `.rz` and the `.gem` (Q-GEMS-19941), and for a name the build does not list the first member of the plan whose `info/<name>` answers the caller (Q-GEMS-54); `writeTarget`, the push's and the yank's deploy target |
| [info.go](../../internal/formats/rubygems/info.go) | `handleInfoRoute`, the route of `info/<name>`: the class's own answer, or the empty document for a gem the stored `versions` still names and nobody serves (`namedOnly`, Q-GEMS-66970) |
| [build.go](../../internal/formats/rubygems/build.go) | The job's run (R-GEMS-020): the repository and the configuration a build is named after, with the replica caught up (`readRepo`, Q-GEMS-38930), the fetch of the `versions` of a remote member that stored none, where the run has no build of the same configuration (`fetchMissing`, Q-GEMS-38870), the members a build reads, their states and the fingerprint, each changed name's member and served lines under its rules and claims, the remote members' tails from their cursors, the appended `versions` line, the month's rewrite, a reindex's (`whole`) and the one after a member left (`memberLeft`), `names` and the specs files, the member of each name it changed (`members`) |
| [build_files.go](../../internal/formats/rubygems/build_files.go) | The files of a run, written gem by gem as `PutBuild` reads them: `buildFile`, a reader whose next part is a gem's, `storedFile`, the stored `versions` a run appends to, opened by its first read; what the parts cost in the memory guard, and `close`, which gives it back (Q-GEMS-38490) |
| [build_state.go](../../internal/formats/rubygems/build_state.go) | The `state` file, JSON lines of one piece of a gem each: `pieces`, which cuts a gem's entries at 256 KiB for the state and for `versions`, a local's too (Q-GEMS-56); its writer `writeState`; `walkState`, the one reader, for the next run and for a filtered caller, which tells damaged content from a failing store (Q-GEMS-59) |
| [upstream_lines.go](../../internal/formats/rubygems/upstream_lines.go) | The one line reader of an upstream's `versions` and `names`, for the build and for a filtered caller of a remote: a line over 1 MiB is passed and the next one read (Q-GEMS-58) |
| [handlers_built.go](../../internal/formats/rubygems/handlers_built.go) | The stored build served with `ETag`, `Repr-Digest` and `Range` to who reads every member of it and of the repository whole (`readsWhole`); the build asked for where the members changed (Q-GEMS-53), and waited for where the stored one was made without a remote member's `versions` (`lacksMember`); the first request's wait of 8 s and its `503`, a failed build's `503`; a filtered caller's and an exposure's `versions` and `names` read from the `state` (`filteredBuild`, each line by the caller's read of its member), the specs files `404` (Q-GEMS-52) |
| [kept.go](../../internal/formats/rubygems/kept.go) | A filtered file of a remote or of a build (`filteredFile`): its key and `ETag`, kept for the callers of one read and sent with a length, `Repr-Digest` and, of a remote's, a range; streamed past what the rendition cache keeps of one document (`SetKeptIndex`), past 32 MiB, without room and without a read set (Q-GEMS-28260) |
| [formatdata/rubygems/build.go](../../internal/formatdata/rubygems/build.go) | The build's rows and blobs over [rubygems_build.sql](../../internal/meta/postgres/queries/rubygems_build.sql); the job kind on the shared frame of [indexjob](../../internal/formatdata/indexjob/frame.go); the reindex of R-REPO-016 (`Reindex`, `KeepsIndex`: a virtual repository and a remote with rules, Q-REPO-681); a blob read whole or by range |
| [formatdata/rubygems/enqueue.go](../../internal/formatdata/rubygems/enqueue.go) | Who asks for a build, and when it runs: `listChanged`, called by `SetInfoMD5`, for every change of a local repository's list; `EnqueueBuild`, `EnqueueAbove` and `EnqueueVirtuals` for the hooks; `RequestBuild` for a read, which keeps the interval |
| [wire_rubygems_index.go](../../internal/app/wire_rubygems_index.go) | The job's handler, the repository and its members from the routing with each member's claims, the background fetch of a remote member's `versions`, the interval `rubygems.virtual_index_interval`; the hooks of a created repository, of changed settings, delivery rules and claims |

The migrations [00317_rubygems_builds.sql](../../internal/meta/postgres/migrations/00317_rubygems_builds.sql),
[00379_rubygems_build_names.sql](../../internal/meta/postgres/migrations/00379_rubygems_build_names.sql) and
[00417_rubygems_build_took.sql](../../internal/meta/postgres/migrations/00417_rubygems_build_took.sql) hold three tables, all transient:

| Table | Column | What it holds |
|---|---|---|
| `rubygems_builds` | `repo_id` | the repository the build is for, one row each |
| | `fingerprint`, `config`, `members` | the state the build was made from; its repository's and members' `serving_version` and rules, their claims and the global ones (Q-GEMS-38880), whose change reads every member whole; the members' ids |
| | `created_at`, `cursors`, `built_at` | the `created_at` of `versions`' header, written anew on the month's first run; per remote member the header, the offset, the version entries counted up to it and the bytes before it; when it was stored |
| | `took_ms` | how long the run that stored the build took: the next one that a changed gem asks for comes at the earliest as long after it (`BuildPause`, Q-GEMS-38890) |
| | `failed_fingerprint`, `failure` | the state whose build failed and why, answered `503` at once for that state |
| `rubygems_build_files` | `repo_id`, `file` | `versions`, `names`, the three specs files and `state`, each a blob by `blob_sha256` and `size` |
| `rubygems_build_names` | `repo_id`, `name` | the member (`member_id`) the name's `versions` line was made from, 0 for a name that `versions` still names and nobody serves (Q-GEMS-66970); a run writes the names whose member changed, and one that writes `versions` anew removes those with 0 |

## The setup, the guide and the screens

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/rubygems/setup.go) | The clients `bundler` and `gem` and their snippets per class (R-GEMS-023): the `Gemfile`'s source (a local repository's as a block beside rubygems.org), Bundler's mirror of rubygems.org, the token by host in `bundle config` or `BUNDLE_<HOST>`, `gem sources`, the gemspec's `allowed_push_host`, the push with the key on a line of its own; `SetupFacts` marks a remote of another upstream, which offers no mirror |
| [formats/setup.go](../../internal/formats/setup.go) | The template functions every format may use, among them Bundler's host key `bundlehost`, its variable `bundlevar`, the URL with user information `userinfo` and the push host `gemhost` |
| [guide.go](../../internal/formats/rubygems/guide.go), [guide/](../../internal/formats/rubygems/guide/) | The guide's sections per class and client: the configuration, where each client keeps the token, CI's lines, install, push, yank and delete, `Gemfile.lock`'s `CHECKSUMS` and the answers Quader gives |
| [clients.ts](../../web/src/app/features/setup/clients.ts) | The clients' tabs and each snippet's caption and fold on **Set up client** |
| [rubygems-api.ts](../../web/src/app/api/rubygems-api.ts), [rubygems-upload-dialog.ts](../../web/src/app/features/repositories/content/rubygems-upload-dialog.ts) | **Upload gem** (R-GEMS-011): the name, the version and the platform read from the `.gem`'s `metadata.gz` in the browser, the deploy to `gems/<full>.gem` through `/files/` with an upload token, `rubygems_deploy_path` followed once, which leads a content-addressable build to its address |
| [repository-content.ts](../../web/src/app/features/repositories/content/repository-content.ts) | **Upload gem** and the `gem push` line, read without a credential, in the toolbar of a local and a virtual repository (R-GEMS-024) |
| [rubygems-facts.ts](../../web/src/app/views/packages/rubygems-facts.ts) | A version's dependencies, facts, links and description, and which of its files are yanked alone (the mark in **Files**); a gem's page reads each version's platforms by `include=platforms` of the version list ([service.go](../../internal/packages/view/service.go)) |

## The leaves

| Package | Responsibility |
|---|---|
| [names](../../internal/formats/rubygems/names) | RubyGems' names, the fold of a name, the paths of a `.gem`, an info file and a `.rz` (R-GEMS-003); `ParseFull`, the one reading of a full name and its last part (`Address`: is it a content address; Q-GEMS-63), and `ReadsBack`, the one check that a gem's file name reads as the gem (Q-GEMS-60). Read a path with these alone |
| [gemver](../../internal/formats/rubygems/gemver) | `Gem::Version`, `Gem::Requirement` and `Gem::Platform` with Quader's bounds (R-GEMS-003, Q-GEMS-35) |
| [gemfile](../../internal/formats/rubygems/gemfile) | The bounded `.gem` reader and its specification read as a YAML node tree (R-GEMS-004, Q-GEMS-5), the tree bounded first by the scan of [yamlscan](../../internal/formats/yamlscan), which pub shares (Q-GEMS-34). A key is compared by its text, `!binary` decoded (`keyText`, Q-GEMS-65); `Strings` holds a nil address at its place, `texts` leaves a nil out, `strs` refuses one (Q-GEMS-66); an empty platform is `ruby`; one CR LF may end the file (Q-GEMS-67) |
| [marshal](../../internal/formats/rubygems/marshal) | The Ruby Marshal 4.8 writer of the `.rz` and the specs files (R-GEMS-006, Q-GEMS-4) |
| [index](../../internal/formats/rubygems/index) | The lines of the compact index, written and read (R-GEMS-005); `InfoLine.BuiltFor` is the key `platform`, which stands on the line of a file at a content address alone |

## Tests

| Tier | Where | Seconds | Data |
|---|---|---|---|
| Unit, the leaves | `TestR_GEMS_003_*` to `TestR_GEMS_006_*` in the five leaves and in [yamlscan](../../internal/formats/yamlscan) | under 1 | gems of a few KB in `testdata` |
| Unit, forms of real gems | [real_forms_test.go](../../internal/formats/rubygems/gemfile/real_forms_test.go) of the reader (Q-GEMS-65 to Q-GEMS-67); [real_forms_test.go](../../internal/formats/rubygems/real_forms_test.go) of the format: such a gem's version in a remote, a nil address in the kept specification, the `.rz` and the page | under 0.1 | gems of at most 4 KB |
| Unit and kit, the format | [internal/formats/rubygems](../../internal/formats/rubygems): the kit (`TestR_GEMS_001_Conformance`, with the ranges, the lines and the exposure fixture) over an in-memory twin of the data port ([mem_test.go](../../internal/formats/rubygems/mem_test.go)); the extractor ([facts_test.go](../../internal/formatdata/rubygems/facts_test.go)); a file once, the tombstone, an equal version and another spelling, the attestations' frame and bounds, a yank of a version and of one platform ([push_test.go](../../internal/formats/rubygems/push_test.go)); the attestations along with their `.gem` ([delete_test.go](../../internal/formats/rubygems/delete_test.go)); a copy's attestations, yanks, spelling and builds ([copy_test.go](../../internal/formats/rubygems/copy_test.go)) | under 3, most of it the kit | `gemtest` gems of 4 KB |
| Unit, one reading | [reading_test.go](../../internal/formats/rubygems/reading_test.go): what the core reads of a path, a rule on the first fetch, a gem whose name reads otherwise on each way in, a renamed platform in the specs files; the table and the fuzz target in [names_test.go](../../internal/formats/rubygems/names/names_test.go) | under 1 | six gems of 4 KB |
| Unit, a file name's last part | [last_part_test.go](../../internal/formats/rubygems/last_part_test.go): what a remote's file is held to, a version written with a hyphen, the rows, lines, copy and yank of files at a content address and under an own spelling, the line Quader writes, a rule, the specs files, the lead file and the platforms of a version; the label of a file at an address in [file_names_test.go](../../internal/formats/rubygems/file_names_test.go); the plan and the catalogue in [catalogue_test.go](../../internal/formats/rubygems/catalogue_test.go) | under 0.1 | `gemtest` gems of 4 KB |
| Unit, the scheme | [scheme/gemx509](../../internal/signatures/scheme/gemx509/gemx509_test.go): a gem of `gem build` 4.0.20 in `gemfile/testdata`, one signed over SHA-1 by `make.rb`, gems signed by the test with RSA 3072 and P-384, over SHA-256 and SHA-1, each refusal, a chain cut | under 1, most of it the RSA key | gems of 4 KB |
| Unit, the remote | [remote_test.go](../../internal/formats/rubygems/remote_test.go): the host map, the store's refusal, a document read before it is stored, held lines, `versions` with ranges, a filled `.gem`'s row, a rule; [unread_test.go](../../internal/formats/rubygems/unread_test.go): a `.gem` that is not read, its version, row, line and page, another spelling of its name, and no document that lists it; [probe_test.go](../../internal/formats/rubygems/probe_test.go); the hint, the facts and the stage `index` ([probe_hint_test.go](../../internal/formats/rubygems/probe_hint_test.go), over the test's engine [probe_rubygems_test.go](../../internal/proxy/upstream/probe_rubygems_test.go)), the search and the mirror's names ([catalogue_test.go](../../internal/formats/rubygems/catalogue_test.go)); the kit's remote fixtures and catalogue cases ([remote_conformance_test.go](../../internal/formats/rubygems/remote_conformance_test.go)); a stored document's range ([proxy/range_test.go](../../internal/proxy/range_test.go)) | under 1 | `gemtest` gems of 4 KB, documents of a few hundred bytes |
| Integration | [test/integration/rubygemsremote](../../test/integration/rubygemsremote) against the counting stub [test/rubygemsstub](../../test/rubygemsstub/stub.go) on `rubygems.org` and `index.rubygems.org`: the index from its host and once per period, a `.gem` and a `.rz` once, a `.gem` that differs from its line, the store's `403`, an upstream's `500` and an unknown gem, a fill's dependency and Ruby, `versions` by its tail, by a client's `Range` and whole after a rewrite, a held line, a delivery rule; a `.gem` that is not read, blocked by its version ([unread_test.go](../../test/integration/rubygemsremote/unread_test.go)); the search over two pages, a mirror pass of `rails`, the shadowing check and the connection test's stages and hint ([catalogue_test.go](../../test/integration/rubygemsremote/catalogue_test.go)) | about 5 for the area | gems of 4 KB, a `versions` of a few hundred bytes |
| Integration | [test/integration/rubygemslocal](../../test/integration/rubygemslocal): the routes and the paths that are none, the three credentials and a revoked token, the push raw and as a form and each refusal, repeats, `versions`, `info` and `names` byte for byte with `304` and a `Range`, a caller who reads `acme-*` alone, the specs files and the `.rz`, the deploy through `/files/`, yank and unyank, of a version and of one platform, signin and owners, a version's facts, its page and the search by summary, an endpoint with a range ([facts_test.go](../../test/integration/rubygemslocal/facts_test.go)); delete, restore, the tombstone, copy and move ([delete_test.go](../../test/integration/rubygemslocal/delete_test.go)); a signed gem under a public-key anchor ([signatures_test.go](../../test/integration/rubygemslocal/signatures_test.go)) | about 9 for the area | gems of 4 KB |

| Unit, the build | [build_test.go](../../internal/formats/rubygems/build_test.go): the runs of the job over the twin, the appended lines, a remote's tail from its cursor, the month's rewrite, a name from its first member and a claim, the 32 zeros, the member kept per name, a remote member fetched by the first run; [virtual_owner_test.go](../../internal/formats/rubygems/virtual_owner_test.go): `info/<name>` from the member the build chose; [gone_test.go](../../internal/formats/rubygems/gone_test.go): the empty `info` of a gem `versions` still names, and who does not get it; [enqueue_test.go](../../internal/formatdata/rubygems/enqueue_test.go): the delay of a read's build; [virtual_test.go](../../internal/formats/rubygems/virtual_test.go): the build with its ranges, a filtered caller, the first request's `503` and a failed build's, a probe through the virtual told on its remote member; the kit's virtual exposure fixture | under 1 | documents of a few hundred bytes |
| Unit, the bounds of a build | [build_bounds_test.go](../../internal/formats/rubygems/build_bounds_test.go): a gem of several pieces over two runs and for a filtered caller, the MD5 of its last line, a damaged state and a failing store, a line too long to read, the most entries of a member, a cancelled run; [fold_test.go](../../internal/formats/rubygems/index/fold_test.go): what a gem's lines add up to; both hold the work to linear growth (`cputime.Linear`) | under 0.3 | up to 3 KB of text, 16,000 entries in memory for the growth |
| Unit, a build's files and memory | [build_files_test.go](../../internal/formats/rubygems/build_files_test.go): the files' bytes over two runs, a store that stops reading; `BenchmarkSpecsFile` for the allocations of one large gem. [build_memory_test.go](../../internal/formats/rubygems/build_memory_test.go): a run refused at each of its charges gives everything back and leaves the last build | 0.2 | up to 150 KB of text, generated |
| Integration | [test/integration/rubygemsvirtual](../../test/integration/rubygemsvirtual): a virtual over two locals and a remote of the stub, a new virtual built before any request, each name from its first member and a claim, a push through the virtual and its one appended line read by a Bundler-shaped `Range`, a yank through it, of a version and of one platform, a filtered caller, an endpoint exposing `rack ~> 3.0`, a push, a rule, a claim and a change of the members each built without a request, a read's build after the interval, the `405` without a deploy target | about 8 for the area | gems of 4 KB, a `versions` of a few hundred bytes |

| Unit, the setup | [setup_test.go](../../internal/formats/rubygems/setup_test.go): every snippet of the three classes, private and public, the mirror only for rubygems.org, the guide's host key and push host; the kit's setup check; the host key of a host with `-` and a port ([formats/setup_test.go](../../internal/formats/setup_test.go)) | under 1 | strings |
| Web unit | `rubygems-api.spec.ts` (a `.gem` of 3 KB built in the test), `rubygems-upload-dialog.spec.ts`, `rubygems-facts.spec.ts`, the RubyGems cases of `repository-content.spec.ts` and `package-detail.spec.ts` | under 1 each | bytes to 3 KB |
| Renders | `new-rubygems-*`, `setup-rubygems-*`, `guides-class-rubygems`, `repository-rubygems-*`, `package-rubygems-versions`, `package-version-rubygems*` over the seed of [rubygems.ts](../../web/e2e/renders/rubygems.ts) | the format's budget on a push, every screen at night | gems of a few KB |

| Unit, the test upstream | [stub_test.go](../../test/rubygemsstub/stub_test.go): the e2e stub's one gem on one host, its lines, checksum and `lib/` file | under 1 | one gem of 4 KB |
| e2e | [rubygems_test.go](../../test/e2e/rubygems_test.go), the set `rubygems` ([e2e.md](e2e.md#the-rubygems-tests)): gem 4.0.20 and Bundler 4.0.20 run the setup snippets as the setup API answers them against a local, a remote of the stub and a virtual | about 8 for the set, 49 for the step | gems of 4 KB |

Run the integration areas with
`make integration-run ARGS="./test/integration/rubygemslocal/ ./test/integration/rubygemsremote/ ./test/integration/rubygemsvirtual/"`. Run the e2e set with
`make image-e2e && make dev-up && make e2e SET=rubygems`.
