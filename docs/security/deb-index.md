# Debian index builds

Perspective: what turns the rows of a local Debian repository into the signed indexes its clients trust, and what that path lets in. The
mechanisms are the renderers ([internal/formats/deb/index](../../internal/formats/deb/index)), the build job
([build.go](../../internal/formatdata/deb/build.go), [build_index.go](../../internal/formatdata/deb/build_index.go)), the store behind it ([build_store.go](../../internal/formatdata/deb/build_store.go),
[deb_build.sql](../../internal/meta/postgres/queries/deb_build.sql)), the publication port ([items/publish.go](../../internal/items/publish.go)),
the read routes ([handlers_dists.go](../../internal/formats/deb/handlers_dists.go)) and the index state read, the shared `GET …/index` of
every format that builds its index ([index_state.go](../../internal/api/v1/index_state.go)), whose time and retention rules are the leaf
[indexbuild](../../internal/formats/indexbuild). The requirements are
[R-DEB-010 to R-DEB-012, R-DEB-014 and R-DEB-016](../spec/formats/debian.md#r-deb-010--index-builds-a-job-a-consistent-snapshot-a-delay-bound); the key
itself is [repository-signing-keys.md](repository-signing-keys.md), the developer view [deb.md](../developer/deb.md).

An APT client trusts the signature, so whatever the build signs is trusted. The build signs what the rows say; this page is about what gets into
the rows, who can change them, and what a reader can fetch.

## The path from an upload to a signed index

| Step | Who or what | What it trusts |
|---|---|---|
| Upload | a principal with `deploy` on the package name and its ownership ([R-DEB-004](../spec/formats/debian.md)) | the package's own control file, read under the bounds of R-DEB-034 |
| The row | the upload's transaction | the normalized paragraph, written once from parsed fields |
| The build | the job `deb-index`, on a replica that claims jobs | the rows of one snapshot per suite, and the paragraphs of the files that are live when they are read; no package file is read |
| The signature | the repository's keys, opened for the build | the clock of the database for the `Date` and the signature time |
| The commit | the publication port | the condition that the suite's `built_seq` is still below the number the build read |

**No injection.** The `Packages` paragraph is built from the parsed fields of the stored paragraph, then `Filename`, `Size`, `MD5sum` and `SHA256`
from the item and its blob; whatever the upload held of these four fields is dropped. The writer of `control` validates what it writes (a value
cannot start a paragraph or add a field), and `FuzzPackages` holds that two entries always read back as two paragraphs. The `Release` is built from
the settings and the digests of the files this build made, never from the upload.

**What a manager can steer.** A principal with `deploy` decides the text of the fields of its own package (its description, dependencies, maintainer)
and which suites and components list it. Another package's paragraph is not reachable by it (ownership, R-AUTHZ-018). A principal with `delete` can take
a file out of an index. What a holder of `deploy` stores, the build can write and a virtual repository can read: a paragraph, a suite's
architectures and an index past their bounds are refused at the write
([Q-DEB-2720](../spec/formats/debian.md#q-deb-2720--a-local-debian-repository-stores-what-its-index-build-writes-and-its-virtual-repositories-read)).

**Keys.** The build of a local or virtual repository asks the key store for the opened secrets once per suite, when the suite's index files
are written, so a key withdrawn before that signs nothing ([Q-DEB-63060](../spec/formats/debian.md#q-deb-63060--a-merge-opens-its-signing-keys-after-the-last-member)); a
build that waits for the clock asks again after the wait. A check before the first file, whose secrets are cleared unread, ends the build of a suite without a key and gives a merge the fingerprints it
compares. A build parses the secrets, clears the byte slices at once, and holds the parsed keys until the suite is published. They are not logged (a `Key` prints as its fingerprint) and are not passed to the publication port. A build with no usable
primary key marks the suites `failed` with `no_signing_key` and publishes nothing, so clients keep the last generation ([R-DEB-010](../spec/formats/debian.md#r-deb-010--index-builds-a-job-a-consistent-snapshot-a-delay-bound)).

## Times

The `Date` of a `Release` and the creation time of its signatures trail the database clock by a minute, never run ahead of it by more than the rule
allows, and follow the previous `Date` by at least a second ([Q-DEB-30](../spec/formats/debian.md)); a key signs no earlier than one second after its
creation and its earliest binding self-signature (`Key.EarliestSignature`, Q-DEB-40). Both are what the clients' verifiers need: a signature from a
clock that runs ahead is refused, and a `Date` that goes backwards would let an old index replace a newer one on a client that compares dates. The wait
the build makes for the clock holds no transaction and reads the database time again after it.

## Who may read what

The index files are generated items with no package name. A read is decided on a path of the repository with no package, so a grant that narrows to
package names does not cover the index (R-DEB-004, and the guide says so): such a principal can download the package files it may read and cannot use
the repository as an APT source. The by-hash routes are decided the same way. A file in the trash can is left out of every build, and
its pool path answers 404.

The index state read is open to every reader, and so is its wait (`waitFor`), here and for RPM and Alpine. A number the suite has not been
given is answered at once ([Q-API-628](../spec/api-and-ui.md#q-api-628--a-wait-for-a-number-the-unit-has-not-been-given-ends-at-once)), and
so is a suite whose build has failed while no build of the repository runs or is due
([Q-API-28600](../spec/api-and-ui.md#q-api-28600--a-wait-for-an-index-ends-when-its-build-failed-and-none-is-due)). A wait for a build that
is outstanding is what the read is for (R-API-090): it holds no transaction, ends at `deb.index_wait_max` and at nine tenths of the time
`api.handler_timeout` leaves, and counts against the caller's rate limit and the in-flight limit.

## Who may write

Nobody writes an index item but the publication port: a client upload over a generated item and a delete of a subtree that holds one answer 409
`generated_item`. A virtual repository accepts generated items from the port and from nothing else. The port runs no quota admission and no hook.

## Retention and the keep time

By-hash files stay for the current generation, the superseded ones younger than `deb.by_hash_keep` and the three newest superseded ones (Q-DEB-51), and
are removed only in the commit of a build (Q-DEB-33), serialized with every publication of the repository under the key `index:<repository id>`. Nothing
else deletes an index item; the periodic task only enqueues.

## After a restore

`quader backup restore` and `quader admin post-restore` enqueue a full build of every local and virtual repository (the fix-up of R-BAK-022,
R-DEB-032, [Q-ARCH-1543](../spec/architecture.md#q-arch-1543--post-restore-runs-every-fix-up-that-does-not-repair-the-export-the-full-index-builds-included)), and the journal's replay
queues one for each repository whose files, suites or keys it changed. Until that build published, no index that names a file the replay took out
is served: the index files of the suites the file left answer 503, by-hash included, here and in every virtual repository above. The same
holds for a suite whose build was outstanding in the backup ([Q-ARCH-1535](../spec/architecture.md#q-arch-1535--a-restore-also-withholds-every-index-whose-build-was-outstanding-in-the-backup),
[Q-ARCH-1526](../spec/architecture.md#q-arch-1526--an-index-a-replay-left-behind-answers-503-until-its-build),
[Q-ARCH-1534](../spec/architecture.md#q-arch-1534--one-table-of-withheld-indexes-serves-every-format-that-builds-an-index)).
A suite whose build fails, for want of a
usable key for example, stays at 503 rather than show the backup's list. The replay lists a stored file in the suites a signed entry names
([H-4751](backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)).

## What this does not cover

- [H-624](../spec/formats/debian.md#h-624--quaders-own-release-files-carry-no-valid-until): Quader's own Release files carry no Valid-Until.
- [H-721](../spec/formats/debian.md#h-721--the-index-of-a-deleted-package-stays-fetchable-by-hash-for-the-keep-time): the index of a deleted package stays fetchable by hash for the keep time.
- [H-4751](backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies): whoever holds the key ring can sign a journal entry that lists a stored package file in another suite at the next restore.
- [H-5231](../spec/formats/debian.md#h-5231--a-build-holds-the-keys-of-its-suite): a build holds the keys of its suite, and its index files take spool room on no caller's share; one that finds none waits in a slot of the replica's queue `index`, at most 7 min 45 s in each of its job's five attempts, one build of a replica at a time.

The gaps of the signing keys and of their restore (H-620, H-621, H-622, H-627, H-735) are on [repository-signing-keys.md](repository-signing-keys.md#what-this-does-not-cover).
