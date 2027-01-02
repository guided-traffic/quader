# Debian (APT) repositories

The Debian format (`internal/formats/deb`) serves APT repositories for Debian, Ubuntu and every archive in the Debian repository format. All
three classes are built: the local class (upload, coordinates, deletion, the index builder and the signing keys), the remote class (pull-through
of an archive with the verification of its releases, and the mirror) and the virtual class (a merged, re-signed index over local and remote
members); what stays is in [What is built and what is not](#what-is-built-and-what-is-not). This page follows a request: the address and the
routes, the files, the schema, an upload into a local repository, the build that signs its indexes, the keys it signs with, the reads of a
client, the remote class, the mirror, the virtual class, a restore, the screens, the tests and the counting stub archive. The specification is [formats/debian.md](../spec/formats/debian.md); the decisions for the contract are
[ADR-170](../decisions.md#adr-170--apt-indexes-are-built-by-a-job-and-published-through-the-item-stores-publication-port-as-generated-items-also-in-virtual-repositories),
[ADR-171](../decisions.md#adr-171--every-debian-local-and-virtual-repository-has-its-own-eddsalegacy-signing-key-generated-by-quader-and-sealed-with-the-stored-secret-key-ring-rotation-by-a-co-signing-next-key-the-journal-withholds-keys-and-never-erases-them)
and [ADR-172](../decisions.md#adr-172--the-format-contract-gains-the-remote-name-index-and-the-serve-facts-kinds-deb_local-and-deb_remote).
The security views are [repository-signing-keys.md](../security/repository-signing-keys.md), [deb-index.md](../security/deb-index.md),
[deb-remote.md](../security/deb-remote.md), [deb-mirror.md](../security/deb-mirror.md) and [deb-contents.md](../security/deb-contents.md); the manual page is
[apt-packages.md](../manual/formats/apt-packages.md).

## What has to be in your head first

- **One format, `deb`, for Debian and Ubuntu** (Q-DEB-1), at `/api/deb/<projectKey>/<repoKey>/`. An APT source names that URL and a suite; APT
  appends `dists/<suite>/…` for indexes and the `Filename` of an index entry for package files.
- **The indexes of a local and of a virtual repository are generated items, built by a job.** `deb-index` renders, compresses and signs the
  indexes of a suite from one snapshot of the rows (a virtual repository: of its members' stored documents) and publishes them through `items.Publisher` as package-less generated items, so every replica serves the same
  signed bytes (ADR-170). A build never reads a package file, and only the build writes or removes an index item.
- **A key belongs to one repository** (ADR-171). The private key is the sealed column `repo_signing_keys.private_key` of the platform's
  custody ([repokeys.md](repokeys.md)), opened only by the build for one signing call; `secrets-reencrypt` walks it ([reseal.go](../../internal/repokeys/reseal.go)).
- **A virtual repository merges at build time, never at request time.** Its index is one stored generation for every caller, signed with its own
  key; reading it needs `read` on every member, and each paragraph's `Filename` says which member it came from (`members/<member tag>/…`, `formats.MemberTag`). The index of an architecture merges each member's index of that architecture and then its `binary-all`, so an upstream that keeps its `all` packages in `binary-all` only is carried whole ([Q-DEB-110](../spec/formats/debian.md#q-deb-110--the-merged-index-of-an-architecture-lists-the-architecture-all-packages-of-the-members)).
- **A remote signs nothing.** It passes its archive's release files through byte for byte (the adapter's `Rewrite` is the identity) and, with
  `deb.upstreamKeys`, verifies them before it stores them; the client verifies the archive's signature with the archive's key.
- **The format has no package document.** `PackageDocumentPath` reports `ok` false; a remote answers the shadowing check from its parsed index
  rows through the optional `NameServer` (ADR-172, Q-REPO-270). The format says so in `Facts.NoPackageDocument`, which kit check 10 holds it to and
  which makes the writers of grants refuse a path pattern that restricts (Q-AUTHZ-343).
- **One route per path shape, not per class** (Q-DEB-45): `Match` does not know the class of the repository, so `deb.dists.get`,
  `deb.dists.by_hash` and `deb.pool.get` serve every class and the handler decides what a class serves.
- **Keys cross the port as plain data** (armored bytes, fingerprints, times); the contracts import no OpenPGP library. The only importer of
  the OpenPGP module in the product is [internal/openpgp](../../internal/openpgp).
- **Times trail the database clock** (Q-DEB-30, Q-DEB-40): a `Release` `Date` and its signatures lie a minute behind PostgreSQL's time, a
  generated key's creation time an hour behind, and a key signs only after its earliest binding self-signature.

## The routes

[routes.go](../../internal/formats/deb/routes.go) is the whole table of R-DEB-003, written once; a class registers the handler of a route by its
name ([handlers.go](../../internal/formats/deb/handlers.go), `registerHandler` in an `init`; the remote class's handlers with
`registerRemoteHandler`, ADR-186), and a route without a handler answers `501 deb_not_implemented`.

| Route | Method | Classes | Kind | Path |
|---|---|---|---|---|
| `deb.dists.get` | GET | all | Metadata | `dists/<suite>/…`: release documents, indexes, and for a remote any other file of any suite name |
| `deb.dists.by_hash` | GET | all | Download | `dists/<suite>/<dir>/by-hash/SHA256/<hex>` (a remote also `SHA512`) |
| `deb.dists.file` | GET | remote | Download | `dists/<suite>/…/<file>.deb` (`.udeb`, `.ddeb`): a package file the archive keeps there (Q-DEB-17220) |
| `deb.pool.get` | GET | all | Download | `pool/…` |
| `deb.pool.delete` | DELETE | local | Delete | `pool/…` |
| `deb.members.get` | GET | virtual, remote | Download | `members/<member tag>/…`; on a remote whose upstream is another Quader's virtual repository (`handleRemoteMember`) |
| `deb.flat.release`, `deb.flat.index`, `deb.flat.file` | GET | remote | Metadata, Metadata, Download | a flat repository outside `dists/`, `pool/`, `members/` and `upload/`, `deb.flat.file` its package files and `<dir>/by-hash/…`; a leading `./` is the root |
| `deb.signing_key.get` | GET | all | Computed | `signing-key.asc` |
| `deb.upload.put` | PUT | local | Upload | `upload/<file>` |

A class registers in a `class_*.go` file (`registerClass` in an `init`, [format.go](../../internal/formats/deb/format.go)):
[class_local.go](../../internal/formats/deb/class_local.go), [class_remote.go](../../internal/formats/deb/class_remote.go) and
[class_virtual.go](../../internal/formats/deb/class_virtual.go), so the catalog lists `local`, `remote` and `virtual`. A route of a class the format
has not registered would be left out of `Format.Routes()`. A write to a virtual repository (`deb.upload.put`, `deb.pool.delete`) is sent to its
deployment target by the dispatcher before the format sees it (Q-DEB-67).

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/deb/format.go) | `Format`, `Descriptor` (the catalog entry of R-DEB-001: default upstream `https://deb.debian.org/debian/`, cache periods 600 s and 300 s, ownership `enforce`, the archive limits), `New`, the registry of classes |
| [class_local.go](../../internal/formats/deb/class_local.go), [class_remote.go](../../internal/formats/deb/class_remote.go), [class_virtual.go](../../internal/formats/deb/class_virtual.go) | Register the local, the remote and the virtual class |
| [names.go](../../internal/formats/deb/names.go) | The grammars of R-DEB-002 (`ValidPackage`, `ValidVersion`, `ValidArchitecture`, `ValidSuite`) and the package-name rule |
| [paths.go](../../internal/formats/deb/paths.go) | The pool layout (`PoolPath`, `PoolPrefix`, `PackagesPath`, `ByHashPath`), `Classify`, `IsIndexName`; `PackageDocumentPath` reports no document |
| [routes.go](../../internal/formats/deb/routes.go) | The route table and its matchers; `Match` reads a leading `./` as the flat root (Q-DEB-39) |
| [handlers.go](../../internal/formats/deb/handlers.go) | The registry of handlers by route name, the remote dispatch and the 501 default |
| [handlers_upload.go](../../internal/formats/deb/handlers_upload.go), [hooks.go](../../internal/formats/deb/hooks.go), [coordinates.go](../../internal/formats/deb/coordinates.go), [inspect.go](../../internal/formats/deb/inspect.go), [copy.go](../../internal/formats/deb/copy.go) | The upload, the storage hooks (commit, removal, trash restore), the coordinates and the properties, `Inspect`, the copier ([below](#copy-and-move)) |
| [handlers_local.go](../../internal/formats/deb/handlers_local.go), [handlers_dists.go](../../internal/formats/deb/handlers_dists.go), [handlers_keys.go](../../internal/formats/deb/handlers_keys.go) | `GET` and `DELETE` of `pool/…`; `dists/…` and by-hash of a local repository; `signing-key.asc` of every class |
| [remote.go](../../internal/formats/deb/remote.go), [remote_gate.go](../../internal/formats/deb/remote_gate.go), [remote_fill.go](../../internal/formats/deb/remote_fill.go), [remote_names.go](../../internal/formats/deb/remote_names.go), [handlers_remote.go](../../internal/formats/deb/handlers_remote.go), [answer.go](../../internal/formats/deb/answer.go), [bind.go](../../internal/formats/deb/bind.go) | The remote adapter, its digest gate, its fill hook (a fetched package file's own package and version, R-DEB-036), its `NameServer`, its answers, and the replica value with the three metrics of the remote class |
| [remote_probe.go](../../internal/formats/deb/remote_probe.go) | The connection test's stage Signature: `deb.upstreamKeys` judged, the asked `Release` verified with `Release.gpg` or, where one of them is missing, the `InRelease` (`verifyProbed`), and held to its suite; skipped where the test asked the archive's address (Q-DEB-1321); `SettingsProbePath`, the first mirror suite's release (Q-DEB-76160) |
| [remote_shipped.go](../../internal/formats/deb/remote_shipped.go) | The archive keyrings Quader ships, offered by that stage to a remote without keys or with expired ones where they verify the release (Q-DEB-76170) |
| [mirror.go](../../internal/formats/deb/mirror.go) | The mirror lister |
| [errors.go](../../internal/formats/deb/errors.go) | `WriteError`: the problem details of R-ARCH-023 with the codes of R-DEB-005 |
| [settings.go](../../internal/formats/deb/settings.go), [settings.schema.json](../../internal/formats/deb/settings.schema.json) | The `deb` member of a repository document (R-DEB-008, R-DEB-024), its schema and `SettingsOf` with the defaults |
| [servecheck.go](../../internal/formats/deb/servecheck.go) | `ServeCheck` (503 for the index files of a suite that waits for its build after a restore, by `indexhold.Check`, Q-ARCH-1534) and `ServeFactsKey`: `index_unit` for a path below `dists/<suite>/` of a local or virtual repository, `deb_remote` for a file of a remote |
| [view.go](../../internal/formats/deb/view.go), [setup_local.go](../../internal/formats/deb/setup_local.go), [setup_remote.go](../../internal/formats/deb/setup_remote.go), [guide_local.go](../../internal/formats/deb/guide_local.go), [guide_remote.go](../../internal/formats/deb/guide_remote.go), [guide/](../../internal/formats/deb/guide) | The view adapter, the setup snippets of the client `apt`, the guide sections |
| [store.go](../../internal/formats/deb/store.go), `store_*.go` | The data port: `Store` embeds one group per package (`LocalStore`, `KeyStore`, `BuildStore`, `RemoteStore`, `MirrorStore`, `VirtualStore`, `ViewStore`, `EventStore`) |
| [rows](../../internal/formats/deb/rows/rows.go) | The values that cross the port (a leaf) |
| [version](../../internal/formats/deb/version/version.go), [control](../../internal/formats/deb/control/control.go), [debfile](../../internal/formats/deb/debfile/debfile.go), [index](../../internal/formats/deb/index), [release](../../internal/formats/deb/release/release.go) | The leaf libraries: dpkg order, deb822, the package archive, the renderers of a local repository's indexes, the reader of an upstream's Release |
| [../formatdata/deb](../../internal/formatdata/deb/port.go) | The implementation of the port: `port.go` composes one group per file (`local_store.go`, `keys_store.go`, `build_store.go`, `remote_store.go`, `mirror_store.go`, `virtual_store.go`, `view_store.go`, `events_store.go`), all built. `tables_deb.go` registers the tables and the revision columns, `jobs.go` the kinds and the task, `build.go`, `build_index.go`, `virtual_build.go`, `remote_parse.go`, `housekeeping.go`, `refresh.go`, `refresh_remote.go`, `refresh_virtual.go` the handlers, `describe.go` the job `deb-remote-describe` (R-DEB-037), `reseal.go` the key-ring walk |
| [untrusted/{ar,xz,zstd}.go](../../internal/formats/untrusted/ar.go) | `NewAr` (the bounded `ar` reader: at most the member count of the limits, a member is opened by a section reader, never extracted), `NewXZReader`/`NewXZReaderMax` and `NewZstdReader`/`NewZstdReaderMax` (the decompressed bytes and a dictionary or window of `MaxWindow` bounded, failing instead of cutting; Q-ARCH-382, Q-ARCH-1560) |
| [servefacts](../../internal/servefacts/servefacts.go), `files.sql` | The kinds `index_unit` (every format's withheld index, Q-ARCH-1534) and `deb_remote` and the columns the item lookup returns for them (Q-ARCH-381) |
| [items/publish.go](../../internal/items/publish.go) | `Publisher`, `GeneratedFile`, `ErrSuperseded`, `Store.Publish` ([the publication port](items.md#the-publication-port)) |
| [formathost/background_upstream.go](../../internal/formathost/background_upstream.go), [name_servers.go](../../internal/formathost/name_servers.go) | `Host.BackgroundUpstream` (a job run of one remote repository fetches under the pass's egress, credential, share and throttling rules, without a pass; Q-REPO-272, [mirror.md](mirror.md#background-fetches-outside-a-pass)) and the virtual engine's `NameServers` bridge to the format's `NameServer`, which waits up to 10 s for an unread scope's fill (Q-REPO-270) |
| [repository/create_hooks.go](../../internal/repository/create_hooks.go) | `RegisterCreateHook`: rows of a format's port in the transaction that creates its repository (Q-REPO-273); the custody's hook makes the first key of every format that declares keys ([repokeys.md](repokeys.md)), for a costly key in the place [create_places.go](../../internal/repository/create_places.go) waited for ([Q-REPO-234540](../spec/repositories-and-proxy.md#q-repo-234540--a-creation-has-the-place-of-its-first-key-before-its-transaction-opens)), as the Terraform hook does for a local repository ([terraform.md](terraform.md#the-signing-key), Q-REPO-520) |
| [repository/validate_deb.go](../../internal/repository/validate_deb.go), [validate_deb_mirror.go](../../internal/repository/validate_deb_mirror.go), [keys_hooks.go](../../internal/repository/keys_hooks.go) | The rules of the `deb` member of a remote: upstream keys, the mirror, the members, the removal of keys |
| [reindex.go](../../internal/api/v1/reindex.go), [deb_coordinates.go](../../internal/api/v1/deb_coordinates.go) | The management operations: reindex, coordinates; the signing keys are the shared `…/signing-keys` ([signing_keys.go](../../internal/api/v1/signing_keys.go)), the index state the shared `…/index` ([index_state.go](../../internal/api/v1/index_state.go), [index-builds.md](index-builds.md)) |
| [app/wire_formats.go](../../internal/app/wire_formats.go), [wire_deb_api.go](../../internal/app/wire_deb_api.go), [wire_deb_index.go](../../internal/app/wire_deb_index.go), [wire_deb_remote.go](../../internal/app/wire_deb_remote.go) | The composition root: the port's hooks, the coordinates service (Q-DEB-48), Debian's index state service (`debIndex`), the index builder on the shared metrics of [wire_index.go](../../internal/app/wire_index.go), the remote jobs' runtime (ADR-187) |
| [audit/events_deb.go](../../internal/audit/events_deb.go) | The audit events; the key events are the custody's `repository.signing_key.*` |

## Tables and migrations

Migrations [00060_deb](../../internal/meta/postgres/migrations/00060_deb.sql), [00061_deb_signing_keys](../../internal/meta/postgres/migrations/00061_deb_signing_keys.sql),
[00062_deb_remote](../../internal/meta/postgres/migrations/00062_deb_remote.sql), [00063_deb_binaries_detached](../../internal/meta/postgres/migrations/00063_deb_binaries_detached.sql),
[00064_deb_remote_files](../../internal/meta/postgres/migrations/00064_deb_remote_files.sql) and [00065_deb_suites_dirty_since](../../internal/meta/postgres/migrations/00065_deb_suites_dirty_since.sql)
are expand steps; every table is export class `data` ([tables_deb.go](../../internal/formatdata/deb/tables_deb.go)) except `deb_contents`
([00132_deb_contents](../../internal/meta/postgres/migrations/00132_deb_contents.sql)), which is derived from the stored files and `transient`.

| Table | Rows |
|---|---|
| `deb_suites` | a suite of a local or virtual repository (a virtual one also `inputs` and `checked_at`, the record of its last build): `change_seq` and `built_seq` (revision columns), the published generation, its date and state, `dirty_since` (the first change no build published, Q-DEB-58). Without `published_at` and with nothing due it is a suite a recalculation took away while its files lie in the trash can (Q-DEB-76740) |
| `deb_binaries`, `deb_coordinates` | a stored package file with its normalized control paragraph (detached from `items` by 00063, Q-DEB-50) and `index_bytes`, its length in an index, and `cached_item`, the item of a remote's file (00444), and the suites and components it is listed in |
| `deb_index_sums` | the number and the bytes of the paragraphs the files of an architecture add to a suite's component, the trash included ([00362](../../internal/meta/postgres/migrations/00362_deb_index_sums.sql), Q-DEB-2720) |
| `deb_generations` | the published and the retained generations of a suite, with the SHA-256 of every index file and the fingerprints that signed it |
| `deb_contents` | what the reader of a package file's data archive kept (R-DEB-039): the changelog's newest 64 KiB, the copyright and its licences, the target of a linked documentation directory, the file list as a JSON array, or the reason of a refusal; `reader` is the reader's version (`deb.ContentsReader`); the row goes with the file's row of `deb_binaries` by its foreign key |
| `deb_remote_releases`, `deb_remote_files`, `deb_remote_indexes`, `deb_remote_entries` | a remote's cache rows: the stored release of a directory with `verified_by`, the files it lists, the parsed indexes with their live `generation` and their entries |
| `deb_remote_floors` | the rollback floor of a remote's release directory ([00386](../../internal/meta/postgres/migrations/00386_deb_remote_floors.sql), R-DEB-019, Q-DEB-37510) and the address it belongs to ([00392](../../internal/meta/postgres/migrations/00392_deb_remote_floor_upstream.sql), Q-DEB-45090): no cache row, so the purge below leaves it |
| `deb_remote_index_generations` | the generations of a parsed index that are not live: the one a parse writes, with its cursor and its `writer`, and those whose rows are still to be deleted (Q-DEB-175 to Q-DEB-180) |
| `deb_remote_coordinates` | the suites and components a parsed index listed a cached package file in, with the digest it was stored with (R-DEB-025, Q-DEB-13); goes with the file's item by its foreign key, so it references no repository |
| `deb_remote_signature_events` | when `deb.upstream_signature_invalid` was last written for a remote's directory: the cluster's claim of the hour (Q-DEB-146); transient |

The purge that a restore without remote caches needs is `PurgeRemoteCaches` ([restore_purge.go](../../internal/formatdata/deb/restore_purge.go), R-BAK-008).
`test/integration/postgres/deb_test.go` pins the constraints, the registrations and the item lookup's facts. The keys' table is the
custody's `repo_signing_keys` ([repokeys.md](repokeys.md)); `00061_deb_signing_keys` made the table it replaced.

## Configuration

`deb.index_delay` (2s, 1s to 60s), `deb.virtual_index_interval` (60s, 10s to 1h; the least time between two builds of a virtual repository that a member's publication triggers), `deb.by_hash_keep` (1h, 10m to 168h) and
`deb.index_wait_max` (30s, 1s to 120s); [internal/config/deb.go](../../internal/config/deb.go) and [configuration.md](configuration.md). The task
`deb-index-refresh` runs every minute (`maintenance.tasks.deb-index-refresh`). The per-repository settings are the `deb` member of the repository
document.

## The local class

### Upload

`PUT upload/<file>?distribution=&component=` ([handlers_upload.go](../../internal/formats/deb/handlers_upload.go)). The body is spooled once; the
package is read outside any transaction; the permission, the ownership, the withheld check, the immutability check (`deb_version_exists`), the
file-name check (`deb_filename_conflict`), the bounds of the suites and their indexes (`IndexTakes`) and the shadowing check run before the commit. The item is committed at
`pool/<prefix>/<source>/<package>_<version without epoch>_<arch>.deb` with the payload `uploadCommit`; `OnCommit`
([hooks.go](../../internal/formats/deb/hooks.go)) writes the package and version rows, the file's row and its coordinates and the properties in the
commit's transaction, and raises the suites (below). The same bytes uploaded again answer 200 and add the coordinates of the request.

**Upload package on the screen** (R-DEB-006, [Q-DEB-152](../spec/formats/debian.md#q-deb-152--upload-package-on-the-screen-offers-the-repositorys-own-suites-and-components))
is `Format.ScreenPublish` (`upload/`, no symbols route), which the management API's `createUploadToken`
([upload_tokens_api.go](../../internal/api/v1/upload_tokens_api.go)) answers with the session's token. The browser puts the `.deb` to
`upload/<file>?distribution=&component=` with it, so the upload runs every check above. The dialog offers the suites and the components of
the index state (`components` below); several names in a field go as the route's comma-separated values (`namesOf`, Q-DEB-153).

**Reading a package** ([inspect.go](../../internal/formats/deb/inspect.go), `readPackage`) goes through three leaves. A violation of the control file's
grammar is 422 `deb_invalid_control` naming the field; `properties` are the read-only properties of R-DEB-007.

| Package | Responsibility |
|---|---|
| [formats/deb/version](../../internal/formats/deb/version/version.go) | `Parse`, `Compare`, `Less`, `Equal`: dpkg's order (epoch, then upstream and revision by alternating runs; `~` sorts before everything). A leaf; `FuzzCompare` holds that the order is total |
| [formats/deb/control](../../internal/formats/deb/control/control.go), [parse.go](../../internal/formats/deb/control/parse.go) | Strict deb822: `Reader` reads paragraphs of a stream (one comment style for indexes), `Parse` reads exactly one paragraph. A field name outside the grammar, a continuation line without a field, a CR, a duplicate field, more than 512 fields or a field of more than 1 MiB is an `*Error`; `Refusal(err)` maps it to 422 `deb_invalid_control` naming the field. `Paragraph.Without/With/Bytes` produce the normalized paragraph the index entry is built from; `Listed` adds the fields of an index (`ListedFields`), for which a stored paragraph leaves room (`MaxStoredFields`) |
| [formats/deb/debfile](../../internal/formats/deb/debfile/debfile.go) | `Read(ra, size, limits)`: the `ar` container (`debian-binary` first, then `control.tar.*` in no, gzip, xz or zstd compression, then `data.tar.*`; at most 8 members), the control archive decompressed with the bounds of R-DEB-034 (16 MiB compressed, 64 MiB decompressed, 1,000 entries, ratio 100:1), read through `untrusted.NewGuardedTar` (Q-ARCH-1600), and its `control` file. The data archive is never decompressed. `Package` holds the identity and the paragraph |
| [formats/untrusted](../../internal/formats/untrusted/ar.go) | `NewAr` and the member readers the two above sit on |

Each has a fuzz target (`FuzzCompare`, `FuzzParse`, `FuzzAr`, `FuzzRead`). The crafted inputs of R-DEB-034 (a control archive that expands past its
bound, one that declares 10 GiB, 1,001 entries, a ninth member, 600 fields, 100,000 fields, a field of 2 MiB, a duplicate `control.tar.gz`, a body that is no `ar` archive) are in
[crafted_test.go](../../internal/formats/deb/crafted_test.go) and the kit's inspect check holds the format to a 413 or 422 for each.

### Coordinates

`deb_suites.change_seq` is the revision of a suite: it rises with every upload, deletion, restore and change of coordinates that affects the suite, and
a new suite starts at 1 (the schema default), so it is not raised again by the upload that creates it.

**Bounds** (R-DEB-009, [Q-DEB-2720](../spec/formats/debian.md#q-deb-2720--a-local-debian-repository-stores-what-its-index-build-writes-and-its-virtual-repositories-read)). A crossing rolls the write back.

| Bound | Where | Answer |
|---|---|---|
| 32 coordinates per file | after the rows are written: `checkBounds` of [local_store.go](../../internal/formatdata/deb/local_store.go) | 422 `out_of_range` |
| 64 suites per repository | after the rows are written, and again in the commit step of a write that created a suite, under the lock `(6, id)`: `holdSuiteCount` | 422 `out_of_range` |
| 32 components and 32 architectures per suite | the pre-commit step: `applySums` and `suitesFit` of [bounds.go](../../internal/formatdata/deb/bounds.go); a change of the settings in `IndexSettingsChanged` | 422 `out_of_range` |
| 500,000 paragraphs and 1 GiB per index, an architecture's with `all`'s | the same step: `indexesFit`; a restore's replay skips it | 409 `deb_index_full` |

Every writer of `deb_coordinates` hands its change to `count`: `RecordUpload` (an upload, a copy), `changeCoordinates` (the API, the
replay) and `leaveRow` with a purge. The changes wait in the transaction (they rewind with a savepoint, so a copy's refused file counts
nothing) and are written once, when the step holds the suites' rows; a writer that skips `count` leaves the sums wrong. `IndexTakes` gives
the same refusals before anything is stored, without a lock: the upload asks it before its commit, the copy per file.

A change of a local repository's `architectures`, `compression`, `origin` or `label` raises its suites (`IndexSettingsChanged`,
called by `debRepositoryHook`). The save of the repository does not wait for an open upload. An upload that reaches its commit after
a save is held to the saved architectures: `count` names the repository to `Raiser.GoesBy` when coordinates join, so the step shares
the settings' lock before it raises a suite, and `applySums` reads the architectures after that
([Q-ARCH-180850](../spec/architecture.md#q-arch-180850--a-write-that-goes-by-a-setting-shares-the-settings-lock-in-its-commit-step)).
What the request read of the repository before its transaction (the disabled mark, the patterns, the quota) stays the request's, as
in every format. `PUT …/deb/coordinates` ([deb_coordinates.go](../../internal/api/v1/deb_coordinates.go)) resolves the repository
and the caller; `debCoordinates` in the composition root ([wire_deb_api.go](../../internal/app/wire_deb_api.go)) decides deploy and
delete per side, enforces ownership and writes in one transaction, because the API layer imports no format (Q-DEB-48). A change of a
file's coordinates takes the repository's row `FOR KEY SHARE` before the ownership check (`repository.HoldForWrite`), then the
package's row, as an upload and a delete do
([Q-ARCH-207040](../spec/architecture.md#q-arch-207040--a-removal-for-good-holds-the-files-then-their-packages-and-then-deletes)):
the removal of the repository waits for it, and the change answers 404 `repository_not_found` when the row has gone. Every change
(this one, a second upload's, a copy's onto the stored bytes) writes `deb.coordinates.changed` with the coordinates the file has
after it as the journal entry (Q-DEB-302).

An upload that stores a new package file writes `package.published` in its commit (`commitFile` in [hooks.go](../../internal/formats/deb/hooks.go),
`RecordPublished` in [published.go](../../internal/formatdata/deb/published.go)); the name's first version carries the auto claim's outcome and an
undetermined shadowing check (`audit.PublishGuards`), and writes `repository.remote_package_shadowed` when it shadows a remote member's name
(R-REPO-048, Q-REPO-431).

### Deletion

`DELETE pool/<file>` and every other removal (items API, `/files/`, trash) end in `OnItemsRemoved`. In a local repository each, and a
restore, takes the package's row first (`LockRemoval`), as an upload, a copy and a change of coordinates do, then the item, then the row of
`deb_binaries`; only then it reads the suites (Q-DEB-76730). The item store has deleted a permanently removed
item before the hook runs, so `deb_binaries` no longer references `items` (migration
[00063](../../internal/meta/postgres/migrations/00063_deb_binaries_detached.sql)): the hook reads the row, raises the suites, deletes the row with a
purge and writes `deb.package.deleted`, for a move (reason `move`) too (Q-DEB-159); the journal entry is the item store's ([items.md](items.md)). A file in the trash can keeps its rows, and a version its row while a file of it lies there (`ItemsEvent.ForGood`); `OnItemsRestored` raises the suites again.

### Copy and move

A copy or a move of a version (`POST …/packages/<name>/versions/<v>/copy`, `/api/v1/content/copy|move`) runs the platform's engine
([storage.md](../spec/storage.md) R-STOR-119) with two hooks of [copy.go](../../internal/formats/deb/copy.go):

| Hook | Reads | Does |
|---|---|---|
| `VersionClosure` | `CopyFiles`: the version's live files with their `deb_binaries` row | one closure item per file; a remote's file goes to `PoolPath(source, package, version, arch)`, a second file with that target left out for the same bytes and refused with `deb_version_exists` for others; an undescribed file is refused, a local one's with `conflict`, a remote's with `not_described_yet` after it queued `deb-remote-describe` again in a transaction of its own (`undescribed`, `RemoteStore.QueueDescribeAgain`, npm.md Q-NPM-132, Q-NPM-133) |
| `OnItemsCopied` | `CopySource`: the source's binary row and coordinates (`deb_coordinates`, or `deb_remote_coordinates` for a cache) | per file the upload's checks (`refuseCopied`; a file without its row as `VersionClosure`'s), `LinkItem` or `InsertVersion`, `RecordUpload` with the source's coordinates (suites and components created, bounds of R-DEB-009, raise, build and contents job queued), `RecordPublished` with `copiedFrom`, the properties |

The target's `dists/` are generated items and never travel: the target's build lists the copy and signs with the target's key (ADR-496).

## The index builder

**Enqueueing.** Every writer of a change calls `group.raise` ([changes.go](../../internal/formatdata/deb/changes.go)): upload, change of coordinates,
deletion, restore from the trash, withholding and reinstating a file. It adds the suites to the shared frame's `indexjob.Raiser` ([index-builds.md](index-builds.md)), whose one pre-commit step
(stage `meta.StageRepositoryRows`, after the work of every step and after the settings' lock of `meta.StageRepositorySettings`) raises them, per repository in id order, and enqueues `deb-index` under the key `index:<repository id>` after
`deb.index_delay` (a waiting job is moved to the earlier time, Q-ARCH-384; an enqueue that moves nothing shares the waiting job's row,
Q-ARCH-1310); the suite rows and the waiting job are so held for the commit only, and
the numbers of an upload's answer are read in the same step
([Q-DEB-157](../spec/formats/debian.md#q-deb-157--a-change-of-a-suite-raises-its-change_seq-and-enqueues-the-index-build-in-the-transactions-pre-commit-step)); a key change (`Options.KeysChanged`) and a virtual repository's
settings change enqueue at once. The task `deb-index-refresh` ([refresh.go](../../internal/formatdata/deb/refresh.go)) enqueues for a local repository whose
retention is due or that has changes no build published, for a virtual repository whose check is due, and runs the remote part that `Handlers.Refresh` carries, so a registry holds its own part (Q-DEB-120). The local and virtual parts and the job `deb-index`
run on `Handlers.Indexer`, the builder of the replica the registry belongs to; a process that starts two replicas has two (Q-DEB-121).

**The job.** `deb-index` ([build.go](../../internal/formatdata/deb/build.go), `Indexer.Build`; [jobs.go](../../internal/formatdata/deb/jobs.go) dispatches a
remote repository to the remote's handler, [below](#the-remote-class), and `Indexer.Build` a virtual one to `buildVirtual`, [below](#the-virtual-class)) reads the repository and the `indexjob.Args` from the job (`indexjob.Target`). One build takes the suites whose `change_seq` exceeds `built_seq` (every suite for a full build) one after another
([Q-DEB-53720](../spec/formats/debian.md#q-deb-53720--a-build-holds-the-keys-of-one-suite-and-one-batch-of-paragraphs-and-its-index-files-go-to-the-spool)):

```mermaid
flowchart LR
  S["SuiteInputs: row, generations,<br/>keys (one snapshot)"] --> K["settings,<br/>checkKey"]
  K --> W["writeIndexes: per component<br/>and architecture"]
  R["IndexEntries: a batch,<br/>4 MiB or 2,000 files"] --> W
  W -->|"index.PackagesWriter"| F["indexjob.SpoolFile<br/>.gz, .xz"]
  F --> O["signing keys,<br/>Date"]
  O --> P["Release, signatures,<br/>publishBuilt"]
  P --> C["Spools.Close"]
```

No transaction is open after the snapshot. The settings are read after it and the keys ([SigningKeys](#signing-keys), their secrets cleared at
once) once the index files are written, so a key withdrawn meanwhile signs nothing; `checkKey` ends a repository without a key before the first
file. Keys and `Date` go by the database's time read then (`databaseNow`), not the snapshot's. A change of the
settings or the keys raises `change_seq` in its own transaction. The `Date` is chosen with `index.PickDate` (the database time minus 60 s, one second
after the previous `Date`, not before a key may sign, never later than the time minus 59 s: when the rules ask for more, the build waits on the
database clock and reads it again); the suite is signed (`ClearSign`, `DetachSign`) and handed to the publication port
([items.Publisher](../../internal/items/publish.go)) through `indexjob.Publish`, whose commit writes the generation (`RecordGeneration`); a newer
build that published first is the outcome `unchanged`. A build without a primary key marks the suite `failed` with `no_signing_key` and is not retried (`endSuite`); the other
reasons are `key_too_young`, `interrupted`, `store_full`, `store_unavailable`, `spool_busy`, `spool_too_small` and `build_error` (`reasonOf`, all but the first the frame's
`indexjob.Reason`). A suite that finds no temporary room waits in the job's `indexjob.Room` and is read and written again.

**Renderers.** [formats/deb/index](../../internal/formats/deb/index) is pure and a leaf: `Paragraph` (the computed fields appended), `Sort` (by name, dpkg version,
architecture and path) and `Listed` (the files of an architecture and those of `all`), `Lists` (the architectures and components of a suite, with
the empty indexes of a component whose last file left), `PackagesWriter` (one `Packages` as a stream into the writers of its gzip and its xz; equal
content, equal bytes), `Assemble` (the `Release` with the checksums of each uncompressed `Packages`, Q-DEB-56), `Retain`, `GivenUp` and `PickDate`.

**What is stored.** Per generation, as generated items at `dists/<suite>/…`: `Release`, `InRelease`, `Release.gpg`, every `Packages.gz` (and `.xz` with
`deb.compression: ["xz"]`) and the by-hash copy of each index file. Each suite is published in its own transaction (Q-DEB-53). `deb_generations.files`
maps the index files to their SHA-256; retention (`Retain` of the shared leaf [indexbuild](../../internal/formats/indexbuild/retention.go), the by-hash paths of [index/retention.go](../../internal/formats/deb/index/retention.go)) decides from it which by-hash
paths the commit removes: the current generation, the superseded ones younger than `deb.by_hash_keep` and the three newest superseded ones stay
(Q-DEB-51), and only a build removes (Q-DEB-33). `modified_at` of every item is the `Date`.

**Metrics and the delay.** `Indexer.Observe` records the shared `quader_index_builds_total{format,class,outcome}`, `quader_index_build_seconds` and
`quader_index_delay_seconds` with `format="deb"` ([wire_index.go](../../internal/app/wire_index.go), [index-builds.md](index-builds.md)). The delay runs from `deb_suites.dirty_since` to the
commit. The composition root builds the indexer on a replica that claims jobs (`startDebIndexer`) and keeps it in the App; the integration tests reach the one of their replica through `App.DebIndexer()`.

### Publication, builds and the reindex

What the index builder stands on (T-17 WP4a):

| What | Where |
|---|---|
| the publication port `items.Publisher` for both classes, and the 409 `generated_item` for a client | [items/publish.go](../../internal/items/publish.go), [items.md](items.md#the-publication-port), Q-STOR-182, Q-STOR-210 |
| the coalesce enqueue that moves the waiting job earlier and merges arguments | [jobs/queue.go](../../internal/jobs/queue.go), [coordination.md](coordination.md#job-framework), Q-ARCH-384 |
| `Store.EnqueueBuild(ctx, tx, repoID, delay)`: an automatic `deb-index` job under the key `index:<repository id>`; the writers of rows that need a build call it with `deb.index_delay`; a key change calls it with no delay | [formatdata/deb/enqueue.go](../../internal/formatdata/deb/enqueue.go) on [indexjob/frame.go](../../internal/formatdata/indexjob/frame.go) |
| `Store.Reindex`: the full build of the reindex endpoint; `indexjob.Args{Full, Reindex}` are the arguments the builder reads (`Reindex` implies `Full`) | the same files |
| `POST …/reindex`: 202 with the job, 409 `reindex_running`, 422 `not_applicable` for a remote and for another format; `v1.Reindexer` is implemented by a format's data port and offered by `App.reindexers`; `Store.KeepsIndex` (`v1.OwnIndexer`) lets a local and a virtual Debian repository be reindexed (Q-REPO-681) | [api/v1/reindex.go](../../internal/api/v1/reindex.go), [app/wire_formats.go](../../internal/app/wire_formats.go) |

A reindex of unchanged rows publishes a new generation too (Q-DEB-61). The fix-up of both restore commands ([backup/fixup/deb.go](../../internal/backup/fixup/deb.go))
enqueues a full build of every local and virtual repository with `indexjob.EnqueueFull`, which needs no queue and upgrades a build that
waited in the restored database (R-DEB-032).

## Coverage of a package by a signed release (signatures.md R-SIG-030)

apt checks the signature of the index, not of a package. The format implements the optional `formats.SignatureCoverage`
([covering.go](../../internal/formats/deb/covering.go)): for a remote, the stored releases whose parsed index lists the file at its path
with its SHA-256 (`RemoteStore.Covering`, [covering.go](../../internal/formatdata/deb/covering.go), the statement `DebRemoteCovering` over
`deb_remote_entries` by `(repo_id, path)`), each with its document's path and digest (the subject of its signatures), its suite, its `Date`
and the fingerprint that verified it. A local or virtual repository covers nothing here. The API of R-SIG-034 asks it.

## Signing keys

Every local and virtual Debian repository has a primary signing key from the transaction that creates it, can add a co-signing next key, promote it, and has its
keys withheld (not erased) by the replay of a restore. The keys are the platform's custody, described in [repokeys.md](repokeys.md); Debian declares
`{kind: openpgp, rotation: co-sign}` in its `Descriptor`. The requirements are R-REPO-080, R-API-089 and, for what APT needs, R-DEB-015 to R-DEB-018 and R-DEB-032.

| File | Responsibility |
|---|---|
| [formats/deb/store_keys.go](../../internal/formats/deb/store_keys.go) | the key group of the data port (`debformat.KeyStore`): `PublicCertificates` for `signing-key.asc`; nothing that opens a key (Q-ARCH-1503) |
| [formatdata/deb/keys_store.go](../../internal/formatdata/deb/keys_store.go) | that group over the custody (`Options.Keys`), `signingKeys` for the port's own build, and the port's `KeysChanged` (raise `change_seq` of every suite, build at once) and `RepositoryCreated` (a virtual repository's first build) that `bindRepoKeys` binds |
| [formats/deb/handlers_keys.go](../../internal/formats/deb/handlers_keys.go) | `signing-key.asc`: the primary and next certificate of a local or virtual repository, the certificates of `deb.upstreamKeys` of a remote |

**Flows.** *Sign a build:* the port's `signingKeys` returns the custody's `Signers`, the primary first and the next key after it, with the
secret opened, to the port's index build alone; none when there is no primary. A promotion without a primary (after a replay) retires nobody and its event names no old fingerprint (Q-DEB-74).
*Replay:* see [security/repository-signing-keys.md](../security/repository-signing-keys.md#the-withheld-state-and-the-replay-of-a-restore).

### internal/openpgp

The signer and the verifier (R-DEB-015, R-DEB-016, R-DEB-020, R-DEB-034, Q-DEB-10, Q-DEB-24, Q-DEB-35, Q-DEB-40). The only importer of
`github.com/ProtonMail/go-crypto` (pinned once in [go.mod](../../go.mod), with `github.com/cloudflare/circl` that it requires) in the product; the
counting stub also imports it, on purpose ([below](#testdebstub-the-counting-stub-archive)). The package is a leaf in the
[layer table](../../internal/archtest/layers.go): standard library and the module only, no clock (every function takes the time it decides against),
no log line, no state.

| File | Responsibility |
|---|---|
| [openpgp.go](../../internal/openpgp/openpgp.go) | `Limits` and `DefaultLimits`, the error classes, `Key` and `Certificate` (with `BoundSince`, and the primary identity's `UserID` and the key's `Expires` that the well-known repositories list and the archive keys' test reads) |
| [secret.go](../../internal/openpgp/secret.go) | `Generate`, `GenerateECDSA` (P-256, a Terraform repository's key, Q-TF-9), `ParseSecret` and the import rules of R-DEB-015 for the kinds of key `Limits.Keys` names (`PackageKeys` by default, `ProviderKeys` for Terraform), `Key.SecretArmored` |
| [certs.go](../../internal/openpgp/certs.go) | `ParseCertificates` (every certificate valid: trust anchors, a repository's own keys), `ParseStoredCertificates`, `ArmorCertificates`, `Certificate.KeyID` (the `key_id` of R-TF-007) |
| [sign.go](../../internal/openpgp/sign.go) | `ClearSign`, `DetachSign`, `DetachSignBinary` (the unarmored `SHA256SUMS.sig` of R-TF-007), `Key.EarliestSignature` (Q-DEB-40) |
| [verify.go](../../internal/openpgp/verify.go) | `VerifyClear`, `VerifyDetached`, `ClearText`, the failure reasons |
| [packets.go](../../internal/openpgp/packets.go) | `ReadSignature` (one signature packet: versions 4 and 6 by the module, version 3 here), `Issued` (the packet names this key), `VerifyDigest` (the hash tag, then the signature, over a digest computed before), which the OpenPGP check of artifacts reads too ([formats/rpm.md](../spec/formats/rpm.md#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key) Q-RPM-89) |
| [armor.go](../../internal/openpgp/armor.go) | armor blocks: split, decode (one block type each: `PGP PUBLIC KEY BLOCK` for certificates), encode |
| [testdata](../../internal/openpgp/testdata/README.md) | the archive keyring of `debian:13` |
| [openpgptest](../../internal/openpgp/openpgptest/openpgptest.go) | the RSA 3072 key of the tests, made once by `GenerateRSA`, so that only the generator's own test makes one; `SignV3` and `SignV3With` ([v3.go](../../internal/openpgp/openpgptest/v3.go)), version 3 packets made with it, since Quader makes none |

**Keys.** `Generate(uid, created)` makes a version 4 key with public-key algorithm 22 (EdDSALegacy) over Ed25519, no expiry, no subkeys, and a binding
self-signature made at `created` (the module's `Config.Time`), so `BoundSince` equals `Created`. The module's default, algorithm 27, is never made or
accepted: GnuPG 2.2 and 2.4 cannot read it. `Key` and `Certificate` carry `Fingerprint` (40 upper-case hex digits), `Algorithm`, `Bits`, `Created`
and `BoundSince`; a `Key` prints, formats and logs as its fingerprint and never shows the private part.

**Import** (`ParseSecret`, R-DEB-015) refuses, as `ErrUnsupportedKey` with the reason in the text: a version other than 4, algorithm 27 or any
algorithm but 22 and RSA, an EdDSA curve other than Ed25519, RSA below 3072 bits, a key whose secret part is held elsewhere, a revoked key, one that
cannot sign, a key with an expiry (the current self-signature of any identity or the newest direct-key signature sets a lifetime), a creation or
earliest binding self-signature later than `now`, and a signing subkey. An unparseable or oversized block, two keys in one import, a missing or wrong
passphrase answer `ErrInvalid`. A signed test message proves the key before it is accepted. The returned `Key` keeps the primary key alone.

**Signing** (`ClearSign`, `DetachSign`) uses SHA-512, signature version 4, and refuses with `ErrTooEarly` a time before `Key.EarliestSignature()`, one
second after the later of `Created` and `BoundSince` (Q-DEB-40); the build waits for that time. `ClearSign` signs the text byte for byte, so a `Release`
that ends in a newline is signed with it. `DetachSign` writes all signatures into one armored block. The signatures carry the module's random salt
notation and are not deterministic.

**Verification** (`VerifyClear`, `VerifyDetached`, R-DEB-020, Q-DEB-35) succeeds when one signature of a configured certificate is acceptable, and
ignores signatures by other keys: the hash is SHA-256 or stronger; the signature time is at most `openpgp.ClockSkew` (10 minutes) after `now`; the
signing key (primary key or a signing subkey) is valid now and at the signature's time, was created before the signature and is not revoked; and the
signature is correct. A certificate parsed with `KeyPolicy{AcceptExpired: true}` (`deb.acceptExpiredKeys`, Q-RPM-14500) is judged for its expiry at the
signature's time alone; the policy travels with the certificate, so the calls are the same. A `Hash` armor header is checked only when present (a signature whose hash it does not name is ignored). The message is one
cleartext message with nothing before or after it. A failure is a `*VerifyError`, which `errors.Is(err, ErrVerify)` matches and whose `Reason`
(`openpgp.Reason(err)`) is the metric label of `quader_deb_upstream_signature_failures_total`: `bad_signature`, `key_invalid`, `weak_key`, `large_key`, `signature_expired`,
`future`, `weak_hash`, `hash_header`, `unknown_key`, `malformed`, `no_signature` or `too_many`. The text `VerifyClear` returns is the dash-unescaped
lines joined by newlines as the signature covers them: for an `InRelease` written by `gpg` that is the `Release` without its last line ending, for one
written by `ClearSign` the `Release` itself.

**Signature packets** are read by `ReadSignature`, which refuses one with a critical notation (Q-SIG-1250): versions 4 and 6 by the module, version 3 by [packets.go](../../internal/openpgp/packets.go)
into the module's `Signature`, so that the module's code verifies every version. A version 3 packet is read only as RSA over a binary or text
document, of a hash version 4 accepts, and is issued only by a version 4 key whose key ID it names (`Issued`); a version 3 key is never read
(openSUSE's and CentOS Stream 9's signatures, Q-RPM-89). A packet the reader does not read (another version, algorithm or type) is passed over as the
module's own reader did; a document with none left is `no_signature`, which names the last reason. The digest's first two octets are compared with
the packet's hash tag before the signature is (`bad_signature`).

**Certificates** (`ParseCertificates`) reads one or more armor blocks (anything between them but white space is refused), 1 to 32 certificates in at
most 256 KiB. It refuses a block that does not parse (the module's own reader would skip it), secret key material, and a certificate that is revoked,
expired or not yet valid at `now`, cannot sign, has an RSA key above `MaxUpstreamRSABits` (8192, Q-SIG-68460), or has a signing key of RSA or DSA below 2048 bits (`tooWeak`, Q-DEB-380), as `ErrInvalid`, the last also as `ErrWeakKey`; `signingKeys` leaves a key below the floor or above
the bound out of every verification, and `refusedSigner` names it when it made the signature (`weak_key`, Q-DEB-1320; `large_key`).
`ParseStoredCertificates` reads a stored set without the checks of its validity and size, so a key that expired after it was saved does not break
the verification by the others (Q-DEB-89). `ParseOwnCertificates` reads a repository's own keys (the public block, the reindex of a Terraform
repository): the bounds of their import hold for them, not the upper bound. Debian 13's archive
keyring (9 certificates, 55,918 bytes binary, 75,803 armored) is a test fixture. `deb.upstreamKeys` and `rpm.upstreamKeys` are read by
`ParseArchiveKeys` on save and `ParseStoredArchiveKeys` afterwards ([archive.go](../../internal/openpgp/archive.go), Q-RPM-1870): the same
rules, but text around the blocks is passed over, and one certificate that can verify a signature now (`signersNow`) is enough beside expired, revoked and not yet valid ones; a
file whose keys have expired is an `ExpiredKeysError` with their names, unless the policy accepts them. `Ends` gives the end of a certificate's last signing key, `LastEnd` of a set's (Q-DEB-76180). `rows.UpstreamKeys` carries the keys and the policy
through the fill, the parse, the re-verification and the virtual build; switching the setting off clears `verified_by` of the releases an expired key
verified ([Q-DEB-7390](../spec/formats/debian.md#q-deb-7390--switching-acceptexpiredkeys-off-verifies-the-releases-of-expired-keys-again)).

**Verified with the real clients** (2026-11-08, `apt-get update --error-on=any` against `file:` repositories on `debian:13`, `debian:12`, `ubuntu:24.04`,
`ubuntu:22.04`): `InRelease` and `Release.gpg` alone by one key; co-signed by two keys with a keyring of either; an imported key whose only
self-signature is 30 s old, signing 29 s after it; a keyring with another key fails and APT names the missing key. The rotation table through Quader's
HTTP path is the e2e row `TestDebRotation` ([e2e.md](e2e.md#the-debian-tests)).

## Reads of a client

**`dists/…` and by-hash** of a local or virtual repository ([handlers_dists.go](../../internal/formats/deb/handlers_dists.go); a virtual one passes
`virtualGate` first, [below](#the-virtual-class)) authorize a read on a path that belongs
to no package, stat the generated item and serve it with the core's streaming and conditional rules; the `Cache-Control` is the format's (R-DEB-005). A
path that is not a file of the published generation (`Packages.bz2`, an unknown suite) answers 404.

**`pool/…`** serves the file through the core (range and conditional requests), after the read permission on the package and version is decided; the
serve check ([servecheck.go](../../internal/formats/deb/servecheck.go)) concerns the index files only ([below](#restore-and-the-journal-replay)). A package and its versions have no
path of their own, so the writers of grants refuse a path pattern that restricts on a Debian repository ([Q-AUTHZ-343](../spec/authorization.md#q-authz-343--a-path-pattern-that-restricts-is-refused-on-a-repository-whose-packages-have-no-path)).

**`signing-key.asc`** ([handlers_keys.go](../../internal/formats/deb/handlers_keys.go)) is one armored block of the certificates of the repository's
primary and next key, or of a remote's `deb.upstreamKeys` (404 `deb_no_upstream_keys` without them), with its SHA-256 as the `ETag`.

**The index state.** The shared `GET …/index` ([api/v1/index_state.go](../../internal/api/v1/index_state.go), [index-builds.md](index-builds.md)) reads it through
`debIndex` of [wire_deb_api.go](../../internal/app/wire_deb_api.go), each suite a unit with its Debian facts in `deb`, with `waitFor` through
`buildStore.WaitPublished` (a poll every 250 ms, no transaction, at most `deb.index_wait_max` and at most nine tenths of the time left to the
handler's bound, which `indexWaitEnd` reads with `httpserver.BoundDeadline`, Q-DEB-167). For a virtual suite `buildStore.Suites` also
reads the member `Date`s out of `inputs` (`mergedDates`), which the build records by the name the member list writes, and the handler lists
them in member order (`deb.memberReleases`) for a configuration reader only (H-727). `components` of a suite are the first path segments of its
published generation's `files` (`DebSuiteStates` in [deb_build.sql](../../internal/meta/postgres/queries/deb_build.sql)); the pattern leaves out
`_cached/`, the directory of a virtual suite's cached-only index.

A remote has no such units: `debIndex.Upstream` lists the suites it stores a release document of (`StoredReleases` of
[remote_store.go](../../internal/formatdata/deb/remote_store.go), `DebRemoteStoredReleases` in
[deb_remote.sql](../../internal/meta/postgres/queries/deb_remote.sql); at most 1,000) in the member `upstream`
([Q-DEB-30090](../spec/formats/debian.md#q-deb-30090--a-debian-remote-names-the-suites-it-holds-with-the-end-of-life-of-their-releases)).
`debIndex.releases` judges the suites of all three readers against the end-of-life lines, read once per answer: the units, `upstream`, and a
version's `distributionReleases` (`SuiteReleases`,
[Q-VULN-16610](../spec/vulnerability-scanning.md#q-vuln-16610--a-debian-version-names-the-releases-of-its-suites-in-its-package-details)).

## The remote class

A remote repository is a pull-through cache of an APT archive (R-DEB-019 to R-DEB-023). The routes are the shared ones plus the three of a flat
directory; a request addressed to a remote repository goes to `handleRemote` ([handlers_remote.go](../../internal/formats/deb/handlers_remote.go)) through
`registerRemoteHandler` ([handlers.go](../../internal/formats/deb/handlers.go), ADR-186), so the local class's handlers are not edited.

**What a path is** (`analyzeRemote`, [remote.go](../../internal/formats/deb/remote.go)): a release document (`InRelease`, `Release`, `Release.gpg`), a
file a release names (any file below `dists/` that is no by-hash file and no pdiff patch, and an index name outside it), a by-hash file below
`dists/` or in a flat directory (SHA256, SHA512; MD5Sum and SHA1 answer 404; `byHashOf`, Q-DEB-162), a patch below a `*.diff` directory, or content. The first two are metadata documents of the engine, the rest artifacts.

| Step | Where |
|---|---|
| The upstream URL is `remote.url` + the canonical path | `UpstreamRequest` |
| A release is read, bounded to 16 MiB, parsed ([release](../../internal/formats/deb/release/release.go)) and, with keys, verified (`openpgp.VerifyClear`); a failure is 502 `deb_release_invalid` or `deb_upstream_signature_invalid` and stores nothing. A passed `Valid-Until` is a `*release.ExpiredError`, which `release.Expired(err)` finds in the refusal: the mirror and the virtual build decide by it, never by the words | `PrepareFill`, `releaseChecks`, `CheckValidUntil` |
| The `Date` bound, the anti-rollback decision, the rows of the release and its listed files, and the enqueue of the parse of the indexes the release changes | `OnFill` → `RecordRelease` |
| An index must be the file the stored release lists, or the fill stores nothing (`deb_index_mismatch`); a `Packages` index enqueues its parse | `OnFill` → `indexFilled` |
| A by-hash file below `binary-<arch>` (APT's fetch when the release says `Acquire-By-Hash`), or of a flat directory, enqueues the parse of that directory's `Packages` in its commit (Q-CUR-162, Q-DEB-162) | `OnCommit` → `byHashFilled` ([hooks.go](../../internal/formats/deb/hooks.go)) |
| The digest of a by-hash file (its path) and of a package file (the newest parsed index) | `BeforeArtifactWith` ([remote_gate.go](../../internal/formats/deb/remote_gate.go)) with the serve facts `deb_remote` |
| A package file to be filled that no row lists, for a request that may make the remote ask its upstream (`RemoteFetcher.MayAsk`) while neither the remote nor the installation is offline (`mayAsk`, Q-DEB-76760): the parse of its component's and architecture's indexes without rows, waited for up to 10 s, one wait per replica and scope (Q-DEB-160), for a file whose name does not say its package the indexes of every component; only an index with no parse queued or running is queued, so a retry keeps its backoff; a scope whose parse ran to its end is not parsed again within the not-found period (Q-DEB-163); the waits and that memory are the `replica`'s of [bind.go](../../internal/formats/deb/bind.go), not the process's | `parseIndexesOf` ([remote_reparse.go](../../internal/formats/deb/remote_reparse.go)) → `RemoteStore.FileParses`, `QueueParses` ([remote_file_parse.go](../../internal/formatdata/deb/remote_file_parse.go)) |
| What the delivery rules decide a package file by, whatever its name: the package and version of the facts `deb_remote`, its version row's or, for a stored file only by its digest, the index row's; one nothing names is refused in `onlyAllowed`, else held until its control data was read (Q-DEB-17210) | `servefacts.FileSubject`, `UndeliveredFile`, `holdUndecided` ([delivery_file.go](../../internal/formathost/delivery_file.go)) |
| The package and version a fetched package file declares name its version row, read while it streams; one its index row of the same digest lists otherwise answers 502 `upstream_package_mismatch` (R-DEB-036) | `InspectFill` ([remote_fill.go](../../internal/formats/deb/remote_fill.go)) → `commitFill` (`fillIdentity`) |
| A fetched package file the upload's reader refuses is stored, served and marked `deb.unread` with the refusal's code, listed or not; the platform refuses its copy (Q-DEB-1170, Q-STOR-2210) | `InspectFill` (`unreadPackage`) → `commitFill` (`markUnread`) |
| A marked file the reader takes by now is read again from the store and described ([the second read](formats.md#the-second-read-of-an-unread-file), Q-STOR-8750) | the job `remote-reread` → the same two hooks, then `deb-remote-describe` |
| The shadowing check in the scope of a virtual repository | `ServesName` ([remote_names.go](../../internal/formats/deb/remote_names.go)) → `RemoteStore.ServesName`, `HoldsName`, `EnsureParsed`; `RenewNames` queues the parse with `ParseArgs.Renew`, which fetches a stored release again; for an offline remote `ServesStoredName` ([remote_names.go](../../internal/formatdata/deb/remote_names.go), Q-DEB-300, Q-DEB-301); the bridge is [formathost/name_servers.go](../../internal/formathost/name_servers.go) |
| A release no key verifies is revalidated with a HEAD that says "moved", so the GET carries no validators | `RevalidationRequest` |
| The metrics `quader_deb_release_rollbacks_total`, `quader_deb_upstream_signature_failures_total`, `quader_deb_unverified_fills_total` and the event `deb.upstream_signature_invalid` | [bind.go](../../internal/formats/deb/bind.go) (hands the port its counter), [remote_audit.go](../../internal/formatdata/deb/remote_audit.go) (`SignatureFailed`, which the handler and the jobs call) |

**Rows** ([remote_store.go](../../internal/formatdata/deb/remote_store.go), [deb_remote.sql](../../internal/meta/postgres/queries/deb_remote.sql)):
`deb_remote_releases` (the stored documents, `verified_by`, the `absent` record), `deb_remote_floors` (the newest `Date` verified for a
directory), `deb_remote_files` (the files the current release lists and, for `deb.by_hash_keep`, the replaced one's), `deb_remote_indexes` and `deb_remote_entries` (the parse), and `deb_remote_descriptions` (the long
descriptions of an index's `Translation-en` and of the records' own `Description`, keyed by `Description-md5`, which the upstream search matches;
[remote_descriptions.go](../../internal/formatdata/deb/remote_descriptions.go), Q-CUR-269). Writers of one directory take the lock of
the directory (`lockDir`, category 7 `cluster.LockDebRemoteDirectory`, keyed by the directory's row of `lock_names`). `record`, which `RecordRelease` and `RecordVerified` share, is the single place that decides the floor;
a fill below it keeps the stored document, and is refused with `release.ErrRolledBack` as its cause where none is stored (`OnFill`).
A release carries the address it came from (Q-DEB-45090): `OnFill` compares `FillEvent.Upstream` with the repository's and refuses a release
of an address it has left (`upstreamMoved`); `RecordVerified` takes the address of the stored row and moves no floor for another one.
An `absent` record carries the address that was asked and the time, the earlier of its two documents' (`RecordAbsent`,
[Q-REPO-206350](../spec/repositories-and-proxy.md#q-repo-206350--a-suite-or-a-root-recorded-as-missing-carries-the-time-its-404-was-asked)). `record` deletes the directory's records of other addresses when it
stores one of the address in force, and `unsettled` counts a record only at the address of `NameScope.Upstream`, for the not-found period and
`absentFloor` at least; `Releases` leaves out one older than an invalidation of the remote's missing files
([Q-REPO-85600](../spec/repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now)).

**Jobs** ([remote_parse.go](../../internal/formatdata/deb/remote_parse.go), [housekeeping.go](../../internal/formatdata/deb/housekeeping.go),
[remote_judge.go](../../internal/formatdata/deb/remote_judge.go),
[refresh_remote.go](../../internal/formatdata/deb/refresh_remote.go), [jobs.go](../../internal/formatdata/deb/jobs.go)): `deb-remote-parse` (queue
`index`, coalesced per repository, directory and index path) reads the hash the stored release names, fetches the index through
`Host.BackgroundUpstream` (by hash when the release has `Acquire-By-Hash`, below `dists/` and in a flat directory, without a `.` segment:
`byHashPath`, Q-DEB-162), and writes its rows as a new generation (below; bounds 1 GiB and 1,000,000
paragraphs, `too_many_entries`; a paragraph `rows.ValidEntry` refuses is skipped and counted, in the parse as in a virtual merge); an empty path fetches the release of a directory (recording an absent suite) and enqueues the parses of its scope.
Each run is counted in `quader_deb_remote_parse_total{outcome}` through `RemoteJobs.CountParse`, which `startDebRemote`
([wire_deb_remote.go](../../internal/app/wire_deb_remote.go)) registers; each index a parse takes on, also in a pass and in a person's
read, in `quader_deb_remote_index_parses_total{result}` through `Store.CountIndexes`, bound in `wireFormatPorts`. The rows keep each paragraph's `Source:` field
(`deb_remote_entries.source`), and a parse that recorded coordinates of cached files queues `vuln-rescan` of the repository
(`enqueueVulnRescan`, coalesced): the vulnerability matching reads a file's source package and suites from them
([vulnerabilities.md](vulnerabilities.md#debian-keys-instead-of-names-q-deb-149)).
`deb-index` of a remote (`RunIndex`) first judges the stored releases' dates where `debRepositoryHook` asked for it with
`Store.EnqueueReleaseDates`, after `deb.acceptExpiredReleases` was switched off (`withdrawExpired`, Q-DEB-91000): one that has passed or cannot be read loses its mark, and
only an outage fails the run. A run that ended failed or cancelled is asked for again by `RemoteJobs.Refresh` (`DebRemoteDatesUnjudged`, Q-DEB-105950). The hook enqueues the job without that request when a remote with keys is enabled. It re-verifies the unverified releases from the cache (`judgeInRelease`, `judgePair`: the signature, the suite and
the `Valid-Until`, as a fetch does; a refusal that is no signature's is a warning in the log with its reason), forgets the rows `deb.by_hash_keep` has passed and removes
the by-hash copies, `SHA256` and `SHA512`, whose blob's SHA-256 no remaining row of `deb_remote_files` lists (`DebRemoteOrphanByHash`, Q-DEB-164); the remote part
of `deb-index-refresh` enqueues it. The runtime is `RemoteJobs`; the composition root wires it as a late value on a replica that claims jobs
([wire_deb_remote.go](../../internal/app/wire_deb_remote.go), ADR-187) and implements `Background` over the mirror host.

**The generations of a parse** ([remote_parse_generation.go](../../internal/formatdata/deb/remote_parse_generation.go), Q-DEB-175 to Q-DEB-181).
`parseIndex` runs rounds (`parseRound`) until the release it read is still the stored one; `writeGeneration` is one generation, each step a
short transaction:

| Step | What it does |
|---|---|
| `claim` | takes over the pending generation of the same file (`pendingFor` decides: let go, stalled, or left by an earlier run of a kind that runs alone) with its cursor, or numbers a new one and retires a pending one of another file; answers that the file is parsed, that another parse writes it (`claimBusy`) or that the release lists another file (`claimOutdated`) |
| `batch` | per 5,000 rows, at a paragraph's end: the cursor first, for this writer (no row: superseded or taken over), then the rows |
| `release` | a parse that is cut (a drain, a lost connection) has committed what it read within `cutGrace` (4 s) and empties `writer`; one whose file breaks a bound retires the generation instead (`stopGeneration`) |
| `swap` | under `lockDir`: the generation becomes the live one, the coordinates of cached files are recorded, `vuln-rescan` is queued |
| `drop` | deletes the rows of the retired generations, 5,000 per transaction (`dropRetired`; also from `housekeep`, with what nobody continues: Q-DEB-180) |

**A statement that reads `deb_remote_entries` or `deb_remote_descriptions` joins `deb_remote_indexes` on the path and on
`x.generation = e.generation`**: without it, it reads the rows a parse is still writing. A test that waits for rows counts the live ones
(`liveRows` of [env_test.go](../../test/integration/debremote/env_test.go)). `fetchIndex` gives the parse the stored file as a stream
(`discover.OpenArtifact`) and checks its digest in a pass of its own before the first row; the merge of a virtual repository
reads its members' indexes the same way (`openMemberIndex`), and only an index at its plain path is held in memory. `Store.TuneParses` lowers the batch and calls a hook after each batch, for the
tests that cut a parse.

**A package file's contents** (R-DEB-039, Q-DEB-140 to Q-DEB-145): the reader is `debfile.ReadContents`
([debfile/contents.go](../../internal/formats/deb/debfile/contents.go)): the ar headers, then the data member as a stream through `bufio` reads of 4 MiB
(one ranged request of the blob each), inflated by gzip, `untrusted.NewXZBlocksReader` (Quader's own xz container parse, which bounds the dictionary
before the module allocates it) or `untrusted.NewZstdReaderWindow`, and a walk of `archive/tar` that reads only the changelog and the copyright and keeps
the file list; the bounds are the constants of that file (a test lowers them through `bounds`). A `*debfile.Refusal` is a row with its reason; an error of
the blob store is returned and the job tries again, but "no such object" is the refusal `no_content` (Q-DEB-73930). The job is `deb-contents` (`ContentsHandler` and `ReadContents` in
[contents.go](../../internal/formatdata/deb/contents.go), queue `contents`): `RecordUpload` queues it for a new local file and `DescribeCached` after it
wrote a cached file's rows. The task `describe` has a third entry, `ContentsPort`, that queues it for every package with a live file whose row an
older reader wrote or that has none (`DebUnreadPackages`). The scripts of the control archive
(R-DEB-3980, [scripts.go](../../internal/formats/deb/debfile/scripts.go)) are read in the same pass and stand in the result beside a refusal of
the data archive; `putContents` writes the row and, through [packages/scripts](../../internal/packages/scripts/scripts.go), the scripts in one
transaction ([formats.md](formats.md#the-scripts-of-a-package-file)); `ScriptFiles` of the format names each file by its architecture. Raise `ContentsReader` when the reader keeps something new: every file is
read again. The
operation is `GetPackageVersionContents` ([deb_contents.go](../../internal/api/v1/deb_contents.go)) over `VersionContents`, `ContentsTexts` (the changelog and the copyright of the one file shown, not with
`texts=false`) and `ContentsFiles` of the view group; the changelog and the copyright go through
`scripttext.Shown` and each path, link target, licence, documentation's package and refusal's detail through `scripttext.Label`; the version's
`licenses` are read through the same rule (`licensesShown`), so the Bastion's catalogue holds them so too (Q-DEB-73940). It chooses the repository as the documentation operations do (`docsCandidates`). The relations and the long description are parsed by
[control/relations.go](../../internal/formats/deb/control/relations.go) in `metadataOf`; Debian's keyword search is the source package
(`FindSource`, Q-DEB-142). The fixtures of the reader are package files built by `dpkg-deb` itself:
[testdata/make-fixtures.sh](../../internal/formats/deb/debfile/testdata/make-fixtures.sh) runs the pinned Debian 13 image and writes them again.

**A cached file's control paragraph** (R-DEB-037, Q-DEB-135): `commitFill` ([hooks.go](../../internal/formats/deb/hooks.go)) queues `deb-remote-describe`
for the package (`RemoteStore.QueueDescribe`, coalesced per repository and package); its handler (`DescribeCached` in
[describe.go](../../internal/formatdata/deb/describe.go)) reads every live file of the package without a row of `deb_binaries` with `debfile.Read` under an upload's bounds, over ranged
reads of the stored blob (`Options.Blobs`, the composition root's `blobRanges`), and writes the row (`DebForgetCachedRow`, `DebPutCachedRow`). No
`deb_coordinates` row is written: `Describe` in [view_store.go](../../internal/formatdata/deb/view_store.go) reads a cached file's coordinates from the parsed
entries that list its path (`DebViewRemoteCoordinates`). `removeCached` deletes the rows of the removed files (`RemoteStore.ForgetCached`) and
the versions without a file left (`PackageWriter.KeepVersion`, [Q-RPM-70720](../spec/formats/rpm.md#q-rpm-70720--a-cached-version-stays-while-one-of-its-files-is-stored)), and writes the relations of the others again; their packages it reads from the versions, not from the file names (`RemoteStore.PackagesOfVersions`, Q-DEB-17230). The handler is
built by `startRemoteDescribe` ([wire_remote_describe.go](../../internal/app/wire_remote_describe.go)) on a replica that claims jobs. A file
the reader refuses, one whose control data names another package or version than the file is stored as, or a package, a version, an
architecture or a source package no entry of an index has (`rows.ValidEntry`), or one whose stored object is lost, gets the paragraph of its
parsed index row (`cachedParagraph`, Q-DEB-73930). `cached_item` of the row is the file's item, so two cached files of one version and
architecture each keep theirs; `DebForgetCachedRow` drops the rows of files the remote holds no more. The task `describe`
([internal/packages/remotedescribe](../../internal/packages/remotedescribe/remotedescribe.go)) queues the job for the packages with a file
without its row (`QueueUndescribed`, `DebUndescribedPackages`), as for npm ([npm.md](npm.md)).

**Repository rules** ([validate_deb.go](../../internal/repository/validate_deb.go), [members.go](../../internal/repository/members.go),
[journal_replay.go](../../internal/repository/journal_replay.go), [keys_hooks.go](../../internal/repository/keys_hooks.go), [narrowed.go](../../internal/repository/narrowed.go)):
keys are checked on save and their fingerprints derived; `acceptExpiredKeys` and `acceptExpiredReleases` need keys; a mirror needs keys; a remote without keys cannot be a member and a member keeps its keys;
an update that removes fingerprints runs the keys-removed hook (the data port clears `verified_by` and enqueues the re-verification); a fill
and a re-verification record a release under the keys and the address their transaction reads with `UpstreamNow` (a share lock of the repository's row), so
one that spans the change is checked again (`checkRelease` in `OnFill`, Q-DEB-133); the update journals
`upstreamKeysRemoved` in `repository.narrowed`; the replay is step 8 and disables a remote left without keys.

**Dispatcher.** `deb <URL> ./` requests `<URL>/./InRelease`, also through a Bastion; the router has no redirect for it (`HandleUncleaned`), the dispatcher cleans the path after
dropping the first `.` segment and hands the format the path as received, and `Format.Match` reads the leading `./` (Q-ARCH-385, Q-DEB-39).

### The archive keys of the presets

The seven presets carry `deb.upstreamKeys` (`UpstreamPreset.Settings`, [format.go](../../internal/formats/deb/format.go), Q-REPO-379, which supersedes
Q-REPO-326): the well-known repositories of the project `upstream` are the product's ([wellknown.md](wellknown.md)), and a remote of a project created
from a preset's URL takes them as it takes the preset's hosts (`applyPresetSettings`,
[upstream_managed.go](../../internal/repository/upstream_managed.go)). The keys are embedded by the leaf package [archivekeys](../../internal/formats/deb/archivekeys/archivekeys.go)
(`Debian()`, `Ubuntu()`, `DebianRemoved()`); the shipped trust anchors `debian-archive` and `ubuntu-archive` of the signatures
([signatures.md](../spec/signatures.md) R-SIG-017) are the first two:

| File | Source | Keys | Signs |
|---|---|---|---|
| `debian-archive-keyring.asc` | `/usr/share/keyrings/debian-archive-keyring.gpg` of `debian-archive-keyring` 2025.1 (Debian 13) | the archive, security and stable release keys of Debian 11, 12 and 13 (nine) | `deb.debian.org/debian`, `deb.debian.org/debian-security` |
| `ubuntu-archive-keyring.asc` | `/usr/share/keyrings/ubuntu-archive-keyring.gpg` of `ubuntu-keyring` 2023.11.28.1 (Ubuntu 24.04) | the archive keys of 2012 and 2018 and the CD image key of 2012 | `archive.ubuntu.com`, `security.ubuntu.com`, `ports.ubuntu.com` (the 2018 key today), `old-releases.ubuntu.com` |
| `debian-archive-removed-keyring.asc` | the 4,096-bit keys of 6.0/squeeze to 10/buster of `/usr/share/keyrings/debian-archive-removed-keys.pgp` of `debian-archive-keyring` 2025.1 | the archive, security and stable release keys of Debian 6 to 10 (thirteen), for the preset `debian-archive` alone ([Q-DEB-105280](../spec/formats/debian.md#q-deb-105280--the-archives-of-old-debian-and-ubuntu-releases-are-presets)) | `archive.debian.org/debian` |

How the first two were obtained and checked, on 2026-11-20 (the procedure for the next key change):

1. The packages were downloaded from the archives' pools (`deb.debian.org/debian/pool/main/d/debian-archive-keyring/`,
   `archive.ubuntu.com/ubuntu/pool/main/u/ubuntu-keyring/`); their SHA-256 equals the one the signed `Packages` index of `trixie` (main, `binary-all`)
   and of `noble` (main, `binary-amd64`) lists, and the hash of each index equals the one its `InRelease` lists.
2. The keyring file extracted from each package is byte for byte the file of the official container image `debian:13` and `ubuntu:24.04`, which
   also report the package versions above.
3. `gpgv` with the image's keyring verifies the `InRelease` of `trixie`, `bookworm`, `trixie-security`, `noble`, `noble-security`, `noble-updates` and
   of the ports' `noble`; so do the armored files of this directory, converted back to binary keyrings.
4. Every Debian fingerprint is listed on `ftp-master.debian.org/keys.html`; every Ubuntu fingerprint is published by `keyserver.ubuntu.com`, and the
   2018 key's on `wiki.ubuntu.com/SecurityTeam/FAQ`.

The armored files are `gpg --armor --export` of the keyring imported into an empty home: the keys and their signatures, unchanged.
`TestR_REPO_062_TheArchiveKeys` ([archivekeys_test.go](../../internal/formats/deb/archivekeys_test.go)) parses each file as `deb.upstreamKeys` parses a
remote's keys (strictly: no expired, revoked or weak key), pins the fingerprints, and fails 90 days before a key expires (the first, the Debian 11 keys,
expire on 2029-01-15). The third was taken on 2026-12-31 from the package whose SHA-256 the package index of Debian's stable release lists;
`gpgv` verifies the release of each suite from squeeze to buster with it, and the package comment holds both digests.
`TestR_REPO_062_TheKeysOfDebiansOldReleases` pins its fingerprints and does not ask for their expiry: they are not renewed. A key change of either keyring is a release of Quader; an administrator who cannot wait sets the keys with the address of the
well-known repository (`setUpstreamRepositoryAddress`, `upstreamKeys`).

## The mirror

A remote in mode `mirror` keeps what the operator names (R-DEB-024, Mirror discovery). The remote adapter is a `discover.Lister`
([mirror.go](../../internal/formats/deb/mirror.go)), so the catalog fact `Mirror` is true and the repository service accepts `remote.mode: mirror`; the
engine, the pass, the bounds and the throttling are the core's ([mirror.md](mirror.md)). What the format adds:

| Step | Where |
|---|---|
| Methods: `listing` and `names`; no feed, so every pass is full | `MirrorMethods` |
| The **index step** before the first page of names, part 1: the release of each suite through the pass's upstream, judged (signature, suite, `Valid-Until`), and the list of the scope's indexes: `Packages` and `Sources`, then the translations, then the `dep11` and `cnf` files the release lists ([Q-DEB-12660](../spec/formats/debian.md#q-deb-12660--a-mirror-keeps-the-dep11-and-cnf-files-its-releases-list-without-a-setting)) | `MirrorIndexes` ([mirror_sync.go](../../internal/formatdata/deb/mirror_sync.go)) |
| Part 2, one call per index: the file kept in every listed variant (by `SHA256` and, when listed, `SHA512` hash with `Acquire-By-Hash`, at the plain path without), and its parse in the pass, continued where an earlier one was cut | `MirrorReadIndex` over `RemoteJobs.parseIndex` |
| The names and the plan of one index that is read, which the engine stores while it reads the next one ([mirror.md](mirror.md#the-index-step)) | `MirrorIndexNames`, `MirrorIndexPlan` ([mirror.go](../../internal/formats/deb/mirror.go)), the scope narrowed by `MirrorScope.Index` |
| The names: the distinct package names of the rows of the suites whose stored release a key verifies, in the indexes of the components and architectures (and `all`), in pages with the cursor `{"last": name}` | `MirrorNames`, [mirror_store.go](../../internal/formatdata/deb/mirror_store.go), [deb_mirror.sql](../../internal/meta/postgres/queries/deb_mirror.sql) |
| The plan of a name: its files, one item per file, newest version first by dpkg order; the engine counts versions, so the files of one version are kept or dropped together | `MirrorPlan` |
| The digests every stored file is verified against | the gate of R-DEB-022, from the same rows |
| `deb.mirror.suites` required in mode mirror (422 `required`); keys required (`deb_upstream_keys_required`) | [validate_deb_mirror.go](../../internal/repository/validate_deb_mirror.go), [validate_deb.go](../../internal/repository/validate_deb.go) |
| An Owner keeps `deb.mirror` as stored | the generic rule of the format's mirror member (`checkDelegatedFormatMirror`) |

The lister is stateless: the rows are the state, and a pass that moves to another worker finds them. The lister learns its repository from the optional
`RepositoryID()` of the pass's upstream (Q-ARCH-428). `MirrorHost.Admits` skips the test of a package document for a format that has none (Q-REPO-304);
before that every name was refused. The first proof by hand failed with 503 on the `by-hash/SHA512` paths, which is why the pass keeps the SHA512
variants (Q-DEB-92).

## The virtual class

A virtual repository merges the package indexes of its local and remote members into one index per suite, signs it with its own key and serves it
as generated items (R-DEB-025 to R-DEB-028, Q-STOR-180, Q-REPO-271). Nothing is merged at request time. Security view:
[deb-virtual.md](../security/deb-virtual.md).

**Request path.** The generated files (`dists/…`, `signing-key.asc`) are served by the local class's handlers ([handlers_dists.go](../../internal/formats/deb/handlers_dists.go),
[handlers_keys.go](../../internal/formats/deb/handlers_keys.go)) after `virtualGate` ([virtual_gate.go](../../internal/formats/deb/virtual_gate.go)): `read` without package
restriction on every active member, else 403 `deb_members_unreadable`. `members/<member tag>/<path>` is `handleMember`
([handlers_virtual.go](../../internal/formats/deb/handlers_virtual.go)): the tag must be an active member's (`formats.MemberByTag`), `Resolver().Plan` applies the patterns, pin rules, claims and the
caller's rights, and the file is served from the local member's items or the remote member's cache or fill (`Quader-Resolved-From`). A caller for
whom the plan holds a remote member it may not fill reads the cached-only index instead of the suite's own files, once the build wrote it
(`cachedOnly` in handlers_dists.go, Q-DEB-148). `pool/<path>` is `handleVirtualPool`, the artifact
tiers of R-REPO-019. A write is redirected by the dispatcher to the deploy target and needs no code of the format (Q-DEB-67).

**The build** ([virtual_build.go](../../internal/formatdata/deb/virtual_build.go)). The job is `deb-index` under the key `index:<repository id>`, the same as for a local repository;
`Indexer.Build` dispatches on the class (`buildVirtual`). For each wanted suite (`servedSuites`: `deb.suites` and the suites of the local members) `virtualSuite`; a remote member takes part in
those of `deb.suites` alone (`memberInput`, Q-DEB-76400):

| Step | Where |
|---|---|
| Read the repository and the claims' digest as they are stored now, between two catch-ups of the replica (Q-DEB-90140) | `readVirtual`, `indexbuild.ReadCurrent` |
| Read the inputs in one transaction: the suites, the local members' published generations and their files | `VirtualStore.VirtualInputs` ([virtual_store.go](../../internal/formatdata/deb/virtual_store.go)) |
| For each member in the order of the routing: a local member's generation, or a remote member's verified release (`fetchRelease` through the background upstream, then the rules of R-DEB-025) | `memberInput`, `remoteMember`, `admitRelease` |
| Fingerprint of the repositories' serving versions and the remote members' delivery rules (`virtualState` of [virtual_state.go](../../internal/app/virtual_state.go), shared with RPM), the claim revisions, the keys and the members' records, with the held files the member still holds and each remote member's cache state; equal to the last one, with no failed build and no change of the row since: commit the check time and stop | `checkKey`, `stillHeld`, `CacheState`, `fingerprintOf`, `suiteUnchanged`, `RecordCheck` |
| For each component and architecture (and `all`): stream the members' indexes through `index.MergeMember` into `index.PackagesWriter` (gzip, xz when set), whose files go to the spool as in the local build (`packagesFile`); with a remote member in the suite the same pass writes the cached-only index (`index.Variant`: a remote member's paragraph only where `HeldLive` finds its file, asked per 500) | `openMemberIndex`, `variantOf`, [index/merge.go](../../internal/formats/deb/index/merge.go) |
| Then stream the previous generation's index: a remote member's paragraph no member lists now, whose file the member holds, goes in unchanged, into both indexes; the record names the held files (Q-REPO-494), and the member records the suite and component for them (Q-DEB-105270) | `mergeHeld` ([virtual_held.go](../../internal/formatdata/deb/virtual_held.go)), `index.MergeHeld`, `HeldLive`, `RecordHeld` |
| Last, page through the files each remote member recorded for the suite and component (`deb_remote_coordinates`, of the architecture and `all`): one listed by nobody so far gets its control paragraph with the stored file's `Size` and digests; it joins the held files and, being cached, the cached-only index (Q-DEB-13: a virtual repository created after the drop) | `mergeRecorded`, `index.MergeRecorded`, `RecordedCandidates`, `RecordedFiles` |
| Open the keys, choose the `Date`, put the keys that sign into the record, assemble the `Release` with the earliest `Valid-Until`, sign, publish through the port with the generation record (`inputs` included); the cached-only index is signed alike and published below `dists/<suite>/_cached/` with the generation's files | `signersAndDate`, `index.Assemble`, `publishBuilt` and `signedSuite` (shared with the local build) |
| Enqueue the parse of every merged remote index whose rows are missing, so the shadowing check has rows in this scope | `enqueueParses` |

The record (`virtualInputs`), which no client reads, and the merge's held files key a member by `VirtualMember.Name`, the name the member list writes (`debian`, `upstream/debian`), through `record` and `put`; the client path carries the member's tag. A change of what a merge writes raises `mergeForm`, a part of the fingerprint, so that every suite is built once in the new form, within the merged-metadata period (`virtual.mergedMetadataTtlSeconds`, five minutes by default). Until then, and for a client until its next `apt update`, a `Filename` of the old form answers `404`. Such a build recognises no held paragraph of the generation before; a held file comes back from its recorded coordinates (`mergeRecorded`).
A member that may not be merged is a `memberError` with its reason; the suite is recorded failed with it (`endSuite`, as in the local build) and keeps its last generation. Other failures are retried by the job.

**Triggers** (Q-DEB-68): the commit of a local member's build, in its transaction (`EnqueueMemberVirtuals` from `publishBuilt`, Q-DEB-174, with the delay that keeps `deb.virtual_index_interval` since the last build); an update of a
repository (`debRepositoryHook` in [wire_deb_virtual.go](../../internal/app/wire_deb_virtual.go), registered in `wire_repository.go`, ADR-185); the creation of the virtual repository
(the format's creation hook); the refresh task (`EnqueueVirtualsDue`, [refresh_virtual.go](../../internal/formatdata/deb/refresh_virtual.go)) for a last check older than
`virtual.mergedMetadataTtlSeconds`; a write of manual claims (the claims-changed hook in `wire_formats.go`, `EnqueueVirtualBuilds` of
[enqueue.go](../../internal/formatdata/deb/enqueue.go): the virtual repositories that list the repository, every one for a global claim).

**Rows and queries** ([deb_virtual.sql](../../internal/meta/postgres/queries/deb_virtual.sql)): `deb_suites.inputs` and `checked_at` (the record of the last build, in `DebApplyGeneration` and
`DebRecordCheck`), `DebVirtualSuiteRows`, `DebVirtualsOfMember`, `DebVirtualLastBuild`, `DebVirtualsDue`, `DebRepositoryMeta`, `DebClaimsFingerprint`, `DebVirtualHeldLive`,
`DebVirtualRecordedCandidates`, `DebVirtualRecordedFiles`, `DebVirtualCacheState`. The remote writes `deb_remote_coordinates` (migration 00192): the fill's `commitFill` through `RecordCoordinates`
(`DebRecordCachedCoordinates`) when the file's index is parsed, the parse's `swap` (`DebRecordParsedCoordinates`) for files cached before it; the lock of category 6
(`cluster.LockDebCoordinates`, the fill's shared, the parse's exclusive) orders the two, so a fill beside a parse is recorded by
whichever commits second. A virtual build that keeps listing files the upstream dropped adds its suite and component to them (`RecordHeld`,
`DebRecordHeldCoordinates`, the lock shared).

**Who gets the cached-only index** (Q-DEB-148). The build writes it for every suite a remote member takes part in (`suiteMerge.cachedOnly`) and removes what a previous
build published when none does; `cachedOnly` of handlers_dists.go serves it to a caller for whom the plan holds a remote member it may not fill.

**Where it hooks in.** `class_virtual.go` registers the class and its `VirtualAdapter` (`Strategy` is `FirstMatch`; `Merge` applies the job's rule to documents, which the conformance kit
checks); `internal/items/publish_virtual.go` lets a virtual repository hold generated items and nothing else write them; `internal/api/v1/index_state.go` answers the index state of a
virtual repository (no `waitFor`, Q-DEB-66). There is no `setup_virtual.go`: the setup templates of `setup_local.go` do not depend on the class, and the publish snippet works through the
deploy target. The guide is [guide_virtual.go](../../internal/formats/deb/guide_virtual.go) with `what-virtual.md` and `maintain-virtual.md`.

**Tests.** Unit: [index/merge_test.go](../../internal/formats/deb/index/merge_test.go) (member order, the first member keeps a version, `Filename`, the grammar, the bound, determinism, a fuzz target),
[index/held_test.go](../../internal/formats/deb/index/held_test.go) (a held paragraph stays, one whose file is gone leaves; a recorded file is listed with the stored file's digests), [index/cached_only_test.go](../../internal/formats/deb/index/cached_only_test.go) (the cached-only index in the same pass),
[virtual_build_test.go](../../internal/formatdata/deb/virtual_build_test.go) (`admitRelease`, the held files in the fingerprint), [virtual_keys_test.go](../../internal/formatdata/deb/virtual_keys_test.go) (a key withdrawn or replaced during the merge), the conformance kit's merge fixture. Integration, the area
[test/integration/debvirtual](../../test/integration/debvirtual) (production composition root in the role `all`, a local member, a remote member that reads the counting stub, repositories
seeded by SQL so that each gets its key by the API): the merge and its signature, the claim, the gate and the member paths (the read rows of the action map), the cache-fill check with the cached-only index a reader who may not fill reads,
the shadowing check through the virtual repository, a key change, a rollback, the carried-over `Valid-Until`, unchanged inputs, a package the upstream dropped that the remote member holds (`DropPackage` of the stub), also through a virtual repository created after the drop.
`ready()` moves the build that a member's publication holds back by `deb.virtual_index_interval` to now with a reindex; only the merge test waits out the interval.
The delay bound with a 70,000-paragraph member index and `compression: ["xz"]` runs in `make test-performance` only (the nightly). The writes through the deploy target are the
dispatcher's and the decision point's unit tests; APT reads a virtual repository in the e2e set `deb` (`TestDebVirtual`). Run it through the slot wrapper (`test/integration/run.sh ./test/integration/debvirtual/`).

## Restore and the journal replay

- **Package files** ([journal_replay.go](../../internal/formatdata/deb/journal_replay.go)): the platform's journal moves the files
  into and out of the trash can ([items.md](items.md)) and calls Debian's hooks; Debian sets `StoredJournal`, so a file stored again comes
  back too (Q-DEB-303). `replayCoordinatesChanged` sets the coordinates an entry of `deb.coordinates.changed` names.
- **The indexes** ([changes.go](../../internal/formatdata/deb/changes.go)): the replay's port is built with `Options.Replay`. A suite a file
  leaves is withheld, and so is the same suite of every virtual repository above, whose sequence `DebRaiseVirtualSuites` raises
  ([index-builds.md](index-builds.md#after-a-restore-the-withheld-index)). The raise queues `deb-index` in the entry's transaction. A virtual
  build refuses a member that waits (`member_withheld`), and the member's build queues it again without the interval (Q-ARCH-1526).
  A suite whose build was outstanding in the backup is withheld by `HoldPendingIndexes` (Q-ARCH-1535): `DebPendingSuites` finds a virtual's
  by the member generations in `inputs`.
- **Signing keys** ([repokeys/journal.go](../../internal/repokeys/journal.go)): `repository.signing_key.promoted` and `.retired` withhold
  keys and never erase them; the table of cases is in [security/repository-signing-keys.md](../security/repository-signing-keys.md#the-withheld-state-and-the-replay-of-a-restore).
- **Upstream keys**: the `upstreamKeysRemoved` part of `repository.narrowed` is step 8, in [journal_replay_settings.go](../../internal/repository/journal_replay_settings.go).
- **The fix-up** ([backup/fixup/deb.go](../../internal/backup/fixup/deb.go)) enqueues a full build of every local and virtual repository and, for a restore
  without remote caches, purges the remote rows but the floors (`PurgeRemoteCaches`).

## The screens, the setup and the guide

[view.go](../../internal/formats/deb/view.go) is the view adapter (dpkg order, the first line of the description, the architectures and coordinates, the
control fields, the relations parsed and the long description of R-DEB-038, the licences of R-DEB-039; `metadataOf`). [setup_local.go](../../internal/formats/deb/setup_local.go) is the client `apt` (a key file, a source file and an
`auth.conf.d` file named by `SetupData.Project` and `Key`, Q-ARCH-420; snippets `apt.shell.configure`, `apt.list.configure`, `apt.install`,
`apt.curl.publish`), [setup_remote.go](../../internal/formats/deb/setup_remote.go) adds `apt.shell.configure.upstream-keyring` for a remote without keys;
[guide_local.go](../../internal/formats/deb/guide_local.go), [guide_remote.go](../../internal/formats/deb/guide_remote.go) and
[guide/](../../internal/formats/deb/guide) are the guide sections. The client list names the APT series 2.4, 2.6, 2.7 and 3.0; Ubuntu 24.04 ships 2.8
([e2e.md](e2e.md#the-apt-clients)).

The Angular side (T-17 WP11) is described in [web-ui.md](web-ui.md#the-debian-screens): the sections **Signing keys** and **Indexes** of a local or virtual repository, the
read-only fingerprints of a remote's upstream keys, the list controls of the settings, the client `apt`, the icon and the "Package details" block. It
talks to the five key operations of the shared panel ([repokeys.md](repokeys.md)), the shared `GET …/index` and `POST …/reindex` (`index-state-api.ts`, [index-builds.md](index-builds.md)) and the upload route (`publish`, Upload package) through the generated types
(`web/src/app/api/deb-api.ts`); the decisions are Q-DEB-100 to Q-DEB-104, Q-UI-200 to Q-UI-202 and Q-DEB-152. When you add a field to `DebIndexUnit` or the `metadata` of the view, change the panel
and its fake in the same step; the ids of the setup snippets (`apt.*`) are checked against the UI by `TestR_API_030_RenderedSnippetIdsMatchTheUIFixture`.

## Tests

**Unit.** The leaves ([version](../../internal/formats/deb/version/version_test.go), [control](../../internal/formats/deb/control/control_test.go),
[debfile](../../internal/formats/deb/debfile/debfile_test.go) with the data archive's reader ([contents_test.go](../../internal/formats/deb/debfile/contents_test.go): the
fixtures of dpkg-deb, the bounds with bombs of kilobytes, what is kept), [index](../../internal/formats/deb/index/index_test.go) with `FuzzPackages`,
[release](../../internal/formats/deb/release/release_test.go)), the OpenPGP library ([key_test.go](../../internal/openpgp/key_test.go),
[verify_test.go](../../internal/openpgp/verify_test.go), and `FuzzParseCertificates`, `FuzzParseSecret`, `FuzzVerifyClear` in
[fuzz_test.go](../../internal/openpgp/fuzz_test.go): `go test ./internal/openpgp -run xxx -fuzz FuzzVerifyClear`), the format with the twin of the
local part of the port ([twin_test.go](../../internal/formats/deb/twin_test.go)) behind the conformance kit
([conformance_test.go](../../internal/formats/deb/conformance_test.go)) and the handler tests
([handlers_local_test.go](../../internal/formats/deb/handlers_local_test.go), [copy_test.go](../../internal/formats/deb/copy_test.go), [handlers_dists_test.go](../../internal/formats/deb/handlers_dists_test.go),
[handlers_keys_test.go](../../internal/formats/deb/handlers_keys_test.go), [remote_test.go](../../internal/formats/deb/remote_test.go),
[mirror_test.go](../../internal/formats/deb/mirror_test.go)), the data port ([remote_parse_test.go](../../internal/formatdata/deb/remote_parse_test.go), [bounds_test.go](../../internal/formatdata/deb/bounds_test.go)), the API ([index_state_test.go](../../internal/api/v1/index_state_test.go), [index_state_deb_test.go](../../internal/api/v1/index_state_deb_test.go)) and the repository rules
([validate_deb_test.go](../../internal/repository/validate_deb_test.go)).

**Integration** (run each area through the slot wrapper, `go test -tags integration ./test/integration/<area>/`,
[build-and-test.md](build-and-test.md#the-in-process-harness)):

| Area | What it proves |
|---|---|
| [deblocal](../../test/integration/deblocal) | `local_test.go` (upload, coordinates, deletion), `replay_test.go` (`quader admin post-restore` on a copy of the database: APT's view of ten packages, here and through a virtual repository, and the 503 before the builds), `index_test.go` (a published generation, retention, reindex, `waitFor`, fault injection, co-signing), `replicas_test.go` (three replicas: fifty parallel uploads, by-hash on every replica, a deleted by-hash item written again, identical full builds), `times_test.go` (twenty key changes in five seconds, a freshly bound imported key), `delay_test.go` (`TestR_DEB_010_DelayBound` with Valkey; without Valkey and the p99 only under `QUADER_PERF_GATE=1` in `make test-performance`), `actionmap_test.go` (`TestR_AUTHZ_007_DebActionMap`), `contents_test.go` (R-DEB-038 and R-DEB-039: the relations, the contents read after the upload, the wiki rule, a refused archive, the task for files stored before), `copy_test.go` (a copied version listed and signed in the target with the target's key, a move journaled), `full_test.go` (R-DEB-009: a full index refuses an upload, a change of coordinates and a copy; `sumsHold` compares the sums with a recount, after the restore too). The crafted packages of R-DEB-034 are cases of the kit's check 6 ([crafted_test.go](../../internal/formats/deb/crafted_test.go)); APT runs in the e2e set `deb` only. The replicas run with the role `all`, because the builder is a job and the role `web` claims none; the stack seeds repositories by SQL, so a test creates and promotes a key where the creation hook would have. The stack runs without Valkey unless a test asks (`envOpts.valkey`) |
| [repokeys](../../test/integration/repokeys) | production composition root, repositories created through the API: the first key and its sealing, which repositories have keys, the import rules, the rotation with the signing path of the build, the permissions, concurrent changes, the sealed column's row binding, `signing-key.asc`, the replay in every case of the security page's table, and the reindex (`reindex_test.go`) |
| [debremote](../../test/integration/debremote) | production composition root in the role `all` against [test/debstub](../../test/debstub) on loopback: the release and its verification cases, the pair, the absent suite, `signing-key.asc`, indexes as one snapshot, by-hash, the flat directory and the flat root, pool digests and the `require` policy, the parse rows and their follow-up by pdiff, the paragraph bound, the shadowing check, also of an offline remote, the key removal with its journal entry, the replay and the purge; the cases that wait for a period take a minute or two |
| [debvirtual](../../test/integration/debvirtual) | the virtual class: the merge and its signature, the claim, the gate and the member paths, the shadowing check through a real virtual repository, the member rules; the bound of R-DEB-026 in the nightly only ([above](#the-virtual-class)) |
| [mirror](../../test/integration/mirror/deb_test.go) | a pass cut in its second index and continued on another worker, then the stub stopped, the version bound over two suites with their translations, `dep11` and `cnf` files, a quiet second pass and a new generation, the byte bound with a pull-through install, an unknown key, sources; the pass runs on one of two worker processes with a third serving the clients |
| [itempublish](../../test/integration/itempublish/publish_test.go), [coordination](../../test/integration/coordination/coalesce_test.go), [querybudget](../../test/integration/querybudget/deb_test.go), [postgres](../../test/integration/postgres/deb_test.go) | the publication port, the coalesce enqueue, the read budget of a download (one statement each), the schema and the sealed column |

**Proven by hand.** `TestProofServer` and `TestProofMirrorServer` ([proof_test.go](../../test/integration/debremote/proof_test.go); set
`QUADER_DEB_PROOF_DIR` to a directory) start the installation, a replica in the role `all` and the stub, and write the port, a token and the stub's key `a`
into the directory; the mirror proof runs a pass and stops the stub. The clients are containers with the directory mounted and `quader.test` added to
`/etc/hosts`: the container removes the image's sources, installs `key.asc` as `Signed-By`, writes `auth.conf` with the token and runs
`apt-get update --error-on=any` and `apt-get install`. Run on 2026-11-09 against `debian:13` (APT 3.0.4, `sqv`) and `ubuntu:22.04` (APT 2.4.14,
`gpgv`): the suite `stable main` of the keyed remote, the flat directory `binary/` and the flat root `./`, and the mirror with the stub stopped. The
remote hands out the upstream's `InRelease` unchanged; the keyring on the client is the upstream's, never Quader's.

**End to end.** The set `deb` with the real APT of Debian 13 and 12 and Ubuntu 24.04 and 22.04 on kind ([e2e.md](e2e.md#the-debian-tests)).

## test/debstub: the counting stub archive

A deterministic APT archive that is not Quader (R-DEB-035): it serves generated content over TLS only, counts every request, and fails on command.
Everything is generated in code (no recorded third-party data); two starts produce the same package, `Packages` and `Sources` bytes (only the `Release`
`Date` and the signatures differ). The stub signs with the OpenPGP module directly and does not import `internal/openpgp` outside its tests, so Quader's
verifier is tested against an independent signer; its tests verify every document it serves with Quader's verifier.

| File | Responsibility |
|---|---|
| [stub.go](../../test/debstub/stub.go) | `Config`, `Server`, `New`, the archives, `NewGeneration`, `Generation`, `Reset`, `ResetAll`, `SetMode`, `Archives`, `Release`, `Files` |
| [corpus.go](../../test/debstub/corpus.go) | the package set (`defs`), the source packages, the layout constants |
| [archive.go](../../test/debstub/archive.go) | an archive: its indexes, generations, by-hash tree, pdiffs and `Release` rendering |
| [keys.go](../../test/debstub/keys.go) | the test keys from fixed seeds, `Keys`, `Key`, `Keyring`, the signing of `InRelease` and `Release.gpg` |
| [serve.go](../../test/debstub/serve.go) | the request path: count, gate, resolve, sign (cached per generation and mode), answer with validators |
| [mode.go](../../test/debstub/mode.go) | the switches (`Mode`) and the classes of request |
| [throttle.go](../../test/debstub/throttle.go) | the rate-limit answers of R-REPO-059 |
| [counts.go](../../test/debstub/counts.go), [inflight.go](../../test/debstub/inflight.go) | the counters and the requests open at once (R-REPO-055) |
| [control.go](../../test/debstub/control.go) | the control API below `/-/stub/` |
| [tls.go](../../test/debstub/tls.go) | `Start` (TLS or nothing), a throwaway CA, a certificate reloaded when its files change |
| [debgen](../../test/debstub/debgen) | `Build(Spec)`: an installable `.deb` (`ar` of `debian-binary`, `control.tar.gz`, `data.tar.gz` holding one script that prints a fixed line); `Hello(name, version, arch)` for the tests that upload |
| [cmd/debstub](../../test/debstub/cmd/debstub), [Containerfile](../../test/debstub/Containerfile) | the binary and the image (`make deb-stub-image`, tag `DEB_STUB_IMAGE`, default `quader-e2e-debstub:dev`) |
| [deploy/dev/debstub.yaml](../../deploy/dev/debstub.yaml) | the manifest for kind: Service `debstub`, a certificate of the dev CA, the control token in Secret `quader-debstub`; the e2e harness applies it for the set `deb` ([e2e.md](e2e.md#the-counting-debian-test-upstream-in-the-cluster)) |

<details>
<summary>What it serves, the packages, the test keys, the switches and the control API</summary>

All below one host.

| Path | Content |
|---|---|
| `/debian/dists/stable/`, `/debian/dists/ratel/` | the suite `stable` (codename `ratel`, both names serve the same release): components `main` and `contrib`, `binary-amd64`, `binary-arm64`, `binary-all`, `main/source/` (`Sources`, one source package); `InRelease`, `Release`, `Release.gpg`; each index plain and `.gz`; `by-hash/{MD5Sum,SHA1,SHA256,SHA512}/` next to each |
| `/debian/dists/testing/`, `/debian/dists/badger/` | the suite `testing` (codename `badger`) with newer versions, the package `quader-newpkg`, and `main/i18n/Translation-en` (plain and `.gz`): the long description of `quader-tools`, whose `Packages` paragraphs name it by `Description-md5` only, as Debian's archive does; `stable`, which the e2e set's apt clients use, has none |
| `/debian/dists/bulk/` | one component, `binary-amd64`: `Config.BulkParagraphs` (70,000) synthetic paragraphs, about 24 MB plain, built on the first request; the files they name are not served |
| `/debian/pool/<component>/<prefix>/<source>/` | the `.deb` files and the source files |
| `/flat/binary/` | a flat repository with a directory: `deb <host>/flat binary/`; `Filename` is `binary/<file>`; `Suite` and `Codename` are `binary` |
| `/flatroot/` | a flat repository with the root as directory: `deb <host>/flatroot ./`; APT asks for `/flatroot/./InRelease`, which the stub serves and counts as written; `Filename` is `<file>` |

The packages (all `quader-hello` style: the installed script `/usr/bin/<name>` prints `hello from <name> <version> (<arch>)`): `quader-hello` (amd64,
arm64; depends on `libquader1 (>= 1.2)`), `quader-hello-doc` (all, source `quader-hello`), `quader-tools` (amd64, arm64; an alternative dependency),
`quader-config` (all; provides `quader-config-default`), `libquader1` (amd64, arm64; source `libquader`), and in `contrib` `quader-extra` (amd64) and
`quader-extra-data` (all). A generation adds `quader-zz-g<NNN>`. The flat repositories hold `quader-flat`. `Packages` paragraphs are the control file plus
`Filename`, `Size`, `MD5sum`, `SHA1`, `SHA256` and `SHA512`. Every file validates: `dpkg` installs a generated package (checked on `debian:13`), and
the four client images read the stub's tree, install from it and run the script (Client and library behaviour in the spec).

**Release.** `Origin`, `Label`, `Suite`, `Codename`, `Date`, `Acquire-By-Hash: yes`, `Architectures` (`all amd64 arm64`), `Components`, `Description`,
and `MD5Sum`, `SHA1`, `SHA256`, `SHA512` lists of every index file, the pdiff `Index` included. `Date` is the stub's clock minus a minute, and at least
a second after the previous generation's. `InRelease` is framed as `gpg` writes it. The three signed documents are made once per generation and signing
configuration, so repeated requests see equal bytes and conditional requests are answered 304 (`ETag` and `Last-Modified`, `Range` is honored;
`Mode.NoValidators` withholds them).

**Generations** (`NewGeneration`, `POST /-/stub/generation`): a package is added to `main/binary-amd64/Packages` (to the one `Packages` of a flat
repository), the `Release` gets a later `Date`, the previous generation's files stay reachable by hash, and the changed `Packages` gets a pdiff:
`Packages.diff/Index` (`SHA256-Current`, `-History`, `-Patches`, `-Download`) and one patch per generation, an `ed` script that appends the new
paragraph (`Packages.diff/<date>.gz`, also by hash). `ResetAll` returns every archive to its first generation.

**The test keys.** Fixed seeds, algorithm 22, version 4; the certificate is reproducible (a test pins the fingerprints). Created on fixed dates and not
"an hour back" (Q-DEB-70).

| Key | Fingerprint | Created | Use |
|---|---|---|---|
| `a` | `92AC69F760CADB5275DE210678E6472D94F2F76D` | 2026-01-01 | the archive's key; default signer |
| `b` | `E4AA038747A4192E6471205752EC00DCFEEB4CE1` | 2026-01-01 | a second key, for co-signing |
| `c` | `02DDA0FC75F660D56563276AE130C8988DCC65DF` | 2026-01-01 | a key nobody configured |
| `d` | `197086A595BB8316BB4BD87F2783E31DCA018F44` | 2024-01-01, one year | an expired key; its signatures are dated 2024-06-01 |

`Server.Keyring("a", "b")`, `GET /-/stub/keyring?names=a,b` and `debstub keyring a` give the armored certificates for `deb.upstreamKeys`. Quader refuses
`d` as a configured key (it is expired); a verifier test hands its certificate over directly.

**The switches** (`Mode`, `POST /-/stub/mode`, R-DEB-035):

| Field | Effect |
|---|---|
| `down` | `503`, `reset` (connection cut) or `hang` (held until the client leaves or two minutes) |
| `delay_ms`, `fail_status` | per class (`release`, `index`, `diff`, `by-hash`, `pool`, `other`, `all`): hold the answer; answer a 5xx |
| `no_by_hash` | by-hash paths answer 404 and `Acquire-By-Hash` is left out |
| `no_inrelease` | `InRelease` answers 404; `Release` and `Release.gpg` stay |
| `no_hash_header` | `InRelease` without the `Hash` armor header |
| `sign_with` | the signing keys, `["a"]` by default; `["a","b"]` co-sign; `["c"]` an unknown key; `["a","c"]` a known and an unknown; `["d"]` an expired key with a backdated signature |
| `sign_hash` | `sha512` (default), `sha256`, `sha1` |
| `signature_skew_seconds` | added to the time of every signature (not of `d`): a signature from the future |
| `broken_signature` | `InRelease`'s text is changed after signing, `Release.gpg` signs other bytes |
| `date` | `older` (an hour before the generation's) or `ahead` (20 minutes after the clock) |
| `valid_until` | `passed` (ten minutes ago) or `6d` (six days after the `Date`) |
| `not_found` | archives (suite ids and codenames, `flat`, `flatroot`) whose every path answers 404 |
| `wrong_package` | package file names (or `all`) whose bytes differ from their index entry |
| `index_mismatch` | the plain `Packages` and `Sources` paths (and `.gz`) differ from what the `Release` lists; by-hash stays right |
| `wrong_by_hash` | every by-hash path serves its file with a byte appended, so it is not the file its digest names |
| `no_validators` | no `ETag` or `Last-Modified`, conditional headers ignored |

`Throttle` (`POST /-/stub/throttle`) answers the n-th request, a run of them or all requests for a period with `429`, `429-date`, `503`, `503-slowdown`,
`403-quota` or `429-quota` (the answers the mirror recognizes, R-REPO-054, R-REPO-059), per class.

**Counters and the control API.** `Counts()` keeps one entry per method, host, path as written, query and conditionality, with the kind (class) and the
statuses; a cut answer counts under `0`. Helpers: `Requests`, `OfKind`, `Prefixed`, `Conditional`, `Delivered`, `NotModified`. `Inflight()` is the number
of requests open now and the most at once since the last reset. Below `/-/stub/` with `Authorization: Bearer <token>` (`Config.ControlToken`,
`-control-token-file`; without a token the API does not exist; control requests are not counted): `GET counts`, `GET inflight`, `POST reset[?all=true]`,
`GET|POST mode`, `GET|POST throttle`, `GET archives`, `POST generation {"archive"}`, `GET release?archive=`, `GET keys`, `GET keyring?names=`, `GET files`.

</details>

```sh
go run ./test/debstub/cmd/debstub serve -self-signed localhost,127.0.0.1 -ca-out /tmp/ca.crt -listen 127.0.0.1:8443
make deb-stub-image            # the container image, tag $(DEB_STUB_IMAGE)
```

In a Go test, `debstub.New(cfg)`, `stub.Start("127.0.0.1:0", ss.ServerConfig())` with `ss, _ := debstub.NewSelfSigned(debstub.LoopbackHosts...)`;
`Running.URL` is `https://deb.localhost:<port>` and the name resolves through `Running.DialContext` or `Running.DialOverride()` (Quader's
`outbound.WithDialOverride`), as with the other stubs. What it does not do: bzip2, LZMA, xz and zstd indexes, `Contents`, a translation other than `testing`'s
`main/i18n/Translation-en`, real icons (`testing`'s `main` lists small `dep11` and `cnf` files) and uploads; the xz handling of Quader is tested with its own unit tests.

## What is built and what is not

Built, by work package of the plan of T-17: the contracts and the schema (WP0), the libraries (WP1), the signing
keys and the OpenPGP library (WP2), the local class (WP3), the publication port and the index builder with its metrics (WP4), the counting stub archive
(WP5), the remote class (WP6), the mirror (WP7), the virtual class (WP8), the integration rows of the local and the virtual class (WP9), the e2e set `deb`
and its CI job `e2e-deb` (WP10), the UI (WP11), the documentation (WP12) and the background upstream (WP13).

Not built, or not proven:

- `member_expired` and the dropping of a member's recorded
  `Date` are integration cases of `debvirtual` besides their unit rules: a member whose stored copy was evicted and whose upstream serves a
  release past its `Valid-Until` fails the build until the member accepts it (`TestR_DEB_025_TheEarliestValidUntilIsCarriedOver`; while a verified copy is stored, a
  refused refresh leaves that copy the member's release, Q-DEB-64), and a member taken out and put back has its older release merged after the rollback
  was refused (`TestR_DEB_025_AReleaseOlderThanTheRecordedDateIsNotMerged`).
- No real apt client is run without a credential against a private repository, and none is to be: the set `deb` runs `apt-get` with an
  `auth.conf.d` file against private repositories, so apt's credentials are accepted, and the answer a client without one gets, 401 with
  `WWW-Authenticate: Basic realm="quader"`, is asserted for a Debian repository at the integration tier
  (`TestR_DEB_027_TheGateAndTheMemberPaths`). Whether apt sends the credential of `auth.conf` before the challenge or after it is apt's
  behaviour and was not checked; what apt prints for a 401 is the client's.
- No Debian rows in the e2e sets `mirror` and `mirror-long`, and none is to be built: no sets of those names exist any more
  ([e2e.sh](../../deploy/dev/e2e.sh) and the workflows name none); the set `deb` runs a mirror repository with `apt-get update` and `apt-get install`
  (`TestDebMirror`), and a drain under a client's load is behaviour of the drain, the same for every format, held once by the legs of npm and NuGet
  (`npm-ha`: drain variant A under the npm load; `drain-load-b`, `-c`, `-e`: variants B, C and E under the npm and NuGet load). A Debian pass under a
  drain would add a kind leg for what those show ([CLAUDE.md](../../CLAUDE.md), a format adds a constant).
- No nightly set `deb-long`, by the development agent's decision of 2026-11-23: what it was to run is held at cheaper tiers. The delay
  bound of R-DEB-010 under load runs in `make test-performance` (Q-DEB-59, `TestR_DEB_010_DelayBound`), and so does the bound of R-DEB-026 with
  `compression: ["xz"]` (`TestR_DEB_026_TheDelayOfAVirtualBuildOverALargeIndexStaysWithinItsBound` of `debvirtual`, skipped without `QUADER_PERF_GATE=1`),
  and what the drain of the worker that runs a build would show is a build stopped before its commit, which leaves the previous
  generation served and is published by the next build (`TestR_DEB_010_AStoppedBuildLeavesThePreviousGeneration` in `deblocal`), with
  the release of a running job at a drain, which is the job worker's for every kind and runs in the drain legs of the nightly. A leg of
  its own would add a kind cluster per format for that, which the rule that a format adds a constant leaves out
  ([CLAUDE.md](../../CLAUDE.md)).
- What the spec defers ([Deferred](../spec/formats/debian.md#deferred)): source package uploads, snapshots, `.udeb`, `dput`, debug symbols, `Valid-Until`
  on Quader's own releases, an external key service, vulnerability matching, copy and move, endpoints with exposure rules and nested
  virtual repositories.
