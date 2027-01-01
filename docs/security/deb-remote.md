# Debian remote repositories

Perspective: what a remote repository of the Debian (APT) format trusts, what it checks before it stores or serves a byte of its
upstream's archive, and what a client, an operator and the upstream can each do to what the repository serves. The mechanisms are the
remote adapter ([remote.go](../../internal/formats/deb/remote.go), [remote_gate.go](../../internal/formats/deb/remote_gate.go),
[remote_names.go](../../internal/formats/deb/remote_names.go)), the handlers that answer a client
([handlers_remote.go](../../internal/formats/deb/handlers_remote.go)), the reader of a Release
([release](../../internal/formats/deb/release/release.go)), the rows and the jobs behind them
([remote_store.go](../../internal/formatdata/deb/remote_store.go), [remote_parse.go](../../internal/formatdata/deb/remote_parse.go),
[housekeeping.go](../../internal/formatdata/deb/housekeeping.go)), the rules of the repository document
([validate_deb.go](../../internal/repository/validate_deb.go)) and the OpenPGP library under the verification
([internal/openpgp](../../internal/openpgp)). The requirements are
[R-DEB-018 to R-DEB-023](../spec/formats/debian.md#r-deb-019--remote-repository-upstream-and-release-documents); the developer view is
[deb.md](../developer/deb.md#the-remote-class). The keys Quader signs with are [repository-signing-keys.md](repository-signing-keys.md); the egress, credential and
redirect rules every remote repository follows are [remote-repositories.md](remote-repositories.md) and [egress.md](egress.md).

A remote repository passes its upstream's archive through. It signs nothing (Q-DEB-13): the release documents reach the client byte for
byte, so the client verifies the upstream's own signatures with a key it holds. What Quader adds is a second check in front of its cache,
when the operator gives it the upstream's keys.

**The trust model, the owner's decision of 2026-12-03** (Q-DEB-13). A client of a remote trusts the archive's keys and never Quader's:
Quader cannot change what such a client installs, only withhold bytes. The price is that the remote lists what the upstream lists, so a
version the upstream dropped stays downloadable by its pool path while cached but leaves the index. A client that wants it listed adds a
virtual repository's key and trusts Quader instead ([deb-virtual.md](deb-virtual.md)); there Quader signs the listing of what the remote
holds. Nothing re-signs a remote's index, so no remote needs a signing key.

## Trust boundaries

```
 APT client ---(1)--> Quader remote repository ---(2)--> upstream archive (deb.debian.org, archive.ubuntu.com, ...)
   holds the key         verifies, stores, serves           signs InRelease / Release.gpg with its archive key
   verifies InRelease    deb.upstreamKeys (optional)        serves indexes, by-hash files, pool files

 (1) the client's request is decided by the decision point (read; a package file on its name and version, everything else on its path)
 (2) Quader's request is built from remote.url and the path the client asked for; the egress, credential and redirect rules apply
```

| Party | Trusts | Can do |
|---|---|---|
| The upstream | by deb.upstreamKeys when set, otherwise for nothing but availability | serve any bytes; with keys, only releases a key of the set signed are stored |
| The operator (repositories:write-config, project Owner) | sets `remote.url` and `deb.upstreamKeys` | change what is trusted; a removal of keys unverifies the releases they verified |
| A reader | the repository and the key it fetched | read what is stored; cannot write (405) or fill beyond the engine's rules for the caller |
| A holder of the object store or database | nothing | not in scope here ([backup-and-restore.md](backup-and-restore.md)) |

## What is checked, and where

| Document | Checked before it is stored | Checked when it is served |
|---|---|---|
| `InRelease` | at most 16 MiB; one cleartext-signed message; `Hash` header (when present) names a signature's hash; one paragraph with a `Date` and a checksum section whose lines parse; `Date` not more than 10 minutes after the database's time. With keys also: a signature of a key of the set that is valid now (its expiry aside with `deb.acceptExpiredKeys`) and was at the signature's time, created before the signature, a hash of SHA-256 or stronger, a signature time not more than 10 minutes ahead; `Suite` or `Codename` is the requested suite; `Valid-Until` has not passed (not asked with `deb.acceptExpiredReleases`) | by the same bytes the client then verifies with its own key |
| `Release`, `Release.gpg` | the `Release` parses as above | the pair verifies with the keys of the remote ([H-736](#h-736--a-release-and-its-releasegpg-are-stored-before-they-are-verified-as-a-pair)) |
| An index file a release lists | its SHA-256 is the one the stored release lists for the path, or nothing is stored (`deb_index_mismatch`) | the stored document is the listed file, or the listed file is read outside the cache and verified ([H-740](#h-740--an-index-in-the-window-between-a-refreshed-release-and-its-stored-document-costs-an-upstream-request-per-client-request)) |
| A path below `dists/` the stored release does not list, no package file | not fetched | `404 deb_not_in_release`, no request to the upstream |
| An index path of a directory without a stored release | the releases of at most four directories the layout allows: below `dists/` a suite of up to four segments, in a flat repository the file's own directory; a miss is a negative entry | two release documents per directory (and the `Release.gpg` of a found `Release`), whatever the depth of the path; a release asked for deeper than a suite answers 404 without a request |
| A by-hash file, below `dists/` or in a flat directory (Q-DEB-162) | its SHA-256 or SHA-512 is the digest of its path, under every checksum policy (`DigestAddressed`, ADR-319) | the same |
| A package file, in the pool, below `dists/` or in a directory of its own | the digest and size the newest parsed index lists, when one does and the policy is `verify-if-available` or `require`; the package and version its control data declares (read with the bounds of R-DEB-034) are the ones that index row lists, or nothing is stored (`upstream_package_mismatch`, R-DEB-036) | the same; without a listed digest it is stored unverified ([H-625](../spec/formats/debian.md#h-625--pool-files-no-parsed-index-names-are-stored-unverified)) or refused with `require` |

**A failed verification** is counted in `quader_deb_upstream_signature_failures_total{repo, reason}` wherever it is met: by a
client's request and by a job (the parse, the re-verification after a key change, the shadowing check's fetch, a mirror pass, a virtual
repository's build). The security event `deb.upstream_signature_invalid` is written at most once an hour per repository and release
directory for the cluster: a row of `deb_remote_signature_events` is the claim, so n replicas write it once
([Q-DEB-146](../spec/formats/debian.md#q-deb-146--a-failed-verification-is-counted-wherever-it-is-met-and-its-event-is-claimed-once-an-hour-for-the-cluster)). Integration tests: `TestR_DEB_020_ARepositoryWithKeysStoresAReleaseOnlyWhenAKeyOfTheSetVerifiesIt`,
`TestR_DEB_020_TwoReplicasWriteTheEventOfAFailedVerificationOnce`.

**After a package file is stored**, the job `deb-remote-describe` reads its control archive for the package screens
([R-DEB-037](../spec/formats/debian.md#r-deb-037--a-package-file-a-remote-cached-is-described-by-its-control-paragraph)): the reader of an
upload, with the bounds of R-DEB-034, never the data archive. Its ranged reads of the stored blob are not verified against the digest: the
paragraph is display text, the file was verified against its index when it was stored, and a paragraph the reader refuses leaves the
version described only by its parsed index row. The fill, which ran the same reader first, marked such a file `deb.unread`; the remote
serves it, and a copy into a local repository, whose index Quader signs, is refused
([Q-DEB-1170](../spec/formats/debian.md#q-deb-1170--a-package-file-the-upload-refuses-is-marked-at-its-fill-and-stays-in-the-remote)). A later release reads the marked file again from the store and takes the mark
off when its reader takes the file (Q-STOR-8750). Nothing the job reads decides what is served. The task `describe` queues the job again for
a file whose job failed, with the bounds of [formats/npm.md](../spec/formats/npm.md) Q-NPM-92 and no request to an upstream, and so does a
copy refused for it, coalesced per package as the fill's (Q-NPM-132).

The order of the rules matters in one place: **the anti-rollback**. `deb_remote_floors` holds the newest `Date` of any release that was ever
verified for a directory, with the address it was fetched from. The floor only rises, and it survives the removal of the key that verified the release, the cache cleanup and a
restore without remote caches ([Q-DEB-37510](../spec/formats/debian.md#q-deb-37510--the-rollback-floors-survive-a-restore-without-remote-caches-and-a-release-below-one-is-refused-where-none-is-stored)). While keys are set a received release
older than the floor leaves the stored document where it is, is refused with 502 `deb_release_invalid` where none is stored, and counts in `quader_deb_release_rollbacks_total`, so a validly signed old
release replayed by a mirror or an attacker, also one signed by a key that stays in the set, never replaces a newer one. Between
unverified releases (no keys) the received copy replaces the stored one by fetch time, and the 10-minute bound on `Date` keeps a forged
far-future date from freezing the remote. A `Release` with its `Release.gpg` is served only under the decision of its record, also when the
engine could not store the document because the object store is unavailable: an older pair is refused with 502 `deb_release_invalid`
([Q-DEB-173](../spec/formats/debian.md#q-deb-173--a-release-pair-is-served-only-under-the-decision-its-record-returns)). Integration tests: `TestR_DEB_020_ARepositoryWithKeysStoresAReleaseOnlyWhenAKeyOfTheSetVerifiesIt`,
`TestR_DEB_019_AnOlderReleaseDoesNotReplaceAVerifiedOneButReplacesAnUnverifiedOne`.

**A new address starts the floor anew** ([Q-DEB-45090](../spec/formats/debian.md#q-deb-45090--a-rollback-floor-belongs-to-the-address-its-release-was-verified-from)).
The floor holds one upstream to its own past; it says nothing of another. Who may write the repository's settings may change the address;
`repository.updated` records who changed the member `remote` and when, not the addresses.

| After a change of `remote.url` | The floor |
|---|---|
| The first verified release of the new address | written anew: that address, that date |
| An older release of the new address after it | refused, as before |
| A release fetched from the old address that arrives after the change | not stored, not recorded; the client gets `503` |
| The recorded release of the old address, verified by a request that began before | does not move it |

The stored documents of the old address go with the change, and the shadowing check counts only the records of the new one
([Q-REPO-85600](../spec/repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now)).
Until that first release, an older signed release of the new address is taken, as in a new repository. Integration test:
`TestR_DEB_019_TheRollbackFloorBelongsToTheAddressItWasVerifiedFrom`.

## Keys: saving, rotating, removing

- **Saving.** A change of `deb.upstreamKeys` is checked: a file without a key that can verify a signature now, a block that does not parse, secret key material, a
  non-signing key, a signing key of RSA or DSA below 2048 bits or an RSA key above 8192 bits answers 422 `invalid_value` at `/deb/upstreamKeys` with the reason.
  Expired and revoked keys beside a valid one are taken and verify nothing
  ([Q-RPM-1870](../spec/formats/rpm.md#q-rpm-1870--a-remotes-upstream-keys-are-checked-on-save-as-debians-are)). A weak key
  or an RSA key above 8192 bits verifies nothing in a saved set either, and the refusal names it by its user ID and says what it is
  ([Q-DEB-380](../spec/formats/debian.md#q-deb-380--a-dsa-key-below-2048-bits-verifies-nothing-the-floor-of-rsa),
  [Q-DEB-1320](../spec/formats/debian.md#q-deb-1320--a-signature-of-a-configured-key-too-weak-to-trust-says-so-by-the-keys-name)). The
  fingerprints are derived and shown read-only in `deb.upstreamKeyList` with each key's user ID and creation time, so an operator can compare them through a second channel;
  `signing-key.asc` serves the same certificates.
- **Using.** The stored set is read without the validity check, so a key that expired after it was saved does not break the
  verification by the others; each signature is judged by the key's validity at its time and now (Q-DEB-89).
- **An archive that no longer changes** ([Q-RPM-14500](../spec/formats/rpm.md#q-rpm-14500--a-remote-of-an-archive-accepts-keys-that-have-expired-since-by-a-setting-of-its-own)).
  `deb.acceptExpiredKeys` and `rpm.acceptExpiredKeys`, off by default, let a key that has expired since verify what it signed while it was
  valid. Nothing else is relaxed: a signature dated after the expiry, a revoked or weak key, a weak hash and a signature dated ahead verify
  nothing ([Q-RPM-14502](../spec/formats/rpm.md#q-rpm-14502--only-the-expiry-of-today-is-waived)). The repository carries a warning while
  the setting is on. Switching it off verifies what an expired key verified again
  ([Q-DEB-7390](../spec/formats/debian.md#q-deb-7390--switching-acceptexpiredkeys-off-verifies-the-releases-of-expired-keys-again)).
  `deb.acceptExpiredReleases`, off by default and set by whoever may write the repository's settings, takes a release past its `Valid-Until`;
  its signature is still checked ([Q-DEB-23060](../spec/formats/debian.md#q-deb-23060--a-remote-of-an-archive-takes-releases-past-their-valid-until-by-a-setting-of-its-own),
  [H-5126](#h-5126--a-remote-that-takes-releases-past-their-valid-until-does-not-notice-one-held-back-or-replayed)).
  Switching it off queues the remote's job, which judges the dates of the stored releases and is queued again until it has.
  Until a run has ended well, the stored releases are served as before, one past its date included; once it has run, a directory whose
  release is past its date, or whose stored release cannot be read, answers `502` until a release verifies. A
  virtual repository that merged such a release keeps its last index and fails its builds until then, with `member_expired` where the date has passed ([Q-DEB-91000](../spec/formats/debian.md#q-deb-91000--switching-acceptexpiredreleases-off-leaves-the-mark-to-the-stored-releases-within-their-date)).
  The preset of Debian's archive has both on. A release held back or replayed on the way is not noticed there; the signature is still
  checked, by keys no other preset carries
  ([Q-DEB-105280](../spec/formats/debian.md#q-deb-105280--the-archives-of-old-debian-and-ubuntu-releases-are-presets)).
- **Adding a key** (the upstream rotates, [H-626](../spec/formats/debian.md#h-626--a-verified-remote-fails-closed-when-its-upstream-signs-with-a-new-key)):
  the operator adds the certificate; nothing else changes.
- **Removing a key.** The update clears `verified_by` of every release the removed key verified, in its own transaction, and enqueues
  the remote's `deb-index` job. The job verifies those releases again from the stored bytes (the cache view; no request to the upstream)
  against the new set. A release no key of the new set verifies stays unverified: the files of its directory, `InRelease`, `Release` and
  `Release.gpg` among them, answer 502 `deb_upstream_signature_invalid` until a release verifies, its next revalidation is sent without validators, and an upstream 304 can
  never mark it verified. A fetch that began before the removal and is stored after it is checked again against the set its
  transaction reads under a share lock of the repository's row, and the job records a re-verification only while its signer is in the
  set: a removed key never vouches for a release recorded after its removal
  ([Q-DEB-133](../spec/formats/debian.md#q-deb-133--a-release-is-recorded-under-the-keys-its-recording-transaction-reads)). The same
  holds when `quader migrate` brings a preset in step. Integration
  tests: `TestR_DEB_020_AReleaseAnotherKeyAlsoVerifiesIsVerifiedAgainByTheJobWithoutARequest`,
  `TestR_DEB_020_AReleaseNoKeyOfTheNewSetVerifiesIsFetchedAgainWithoutValidators` (with the step "a fetch that spans the change").
- **Without keys** the release documents are stored unverified and the client verifies them
  ([H-623](../spec/formats/debian.md#h-623--a-pull-through-remote-without-upstream-keys-stores-what-its-upstream-sends)). Such a repository
  cannot be a mirror (422 `deb_upstream_keys_required`) or a member of a virtual repository (422 `needs_other`, also when an
  update would take the last key from a member), because both would hand on content nobody checked; its document carries the warning
  `deb_upstream_unverified`.

## The journal and the restore

The removal of fingerprints is a part of `repository.narrowed` (`upstreamKeysRemoved`) and is journaled: a restore to a point before
the update brings the keys back, and the replay takes the named fingerprints out again, clears the `verified_by` they set and enqueues the
re-verification. A restored document that holds other keys keeps them. A remote that the removal would leave without
keys is **disabled** and reported suspended, never left serving unverified content
([Q-REPO-61180](../spec/repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)). An entry
with a name that is no key's, or with more than 32, is malformed and skipped. Integration test:
`TestR_DEB_032_TheReplayOfARemovalTakesTheFingerprintsOutOfTheRestoredDocument`.

The rows of a remote are cache rows. A restore with `backup.exclude.remote_caches` deletes the cache and four tables, with the unfinished generations of a parse,
(`deb_remote_releases`, `deb_remote_files`, `deb_remote_indexes`, `deb_remote_entries`) for every Debian remote through the storage
delete path (`PurgeRemoteCaches`). It keeps the floors of `deb_remote_floors`, so an upstream that went back is refused after the restore
as before it; the floors are those of the backup ([H-5170](../spec/formats/debian.md#h-5170--a-restore-takes-a-remotes-rollback-floor-back-to-the-backups)).
Integration test: `TestR_BAK_008_ARestoreWithoutRemoteCachesDeletesTheRowsOfADebianRemote`.

## The rows a parse is writing

The gate of a package file, the shadowing check, the mirror and the screens read the rows of an index's **live** generation only. A parse
writes a new generation in short transactions and one short transaction makes it the live one, so a reader compares against the digests of
one release, the earlier or the new, never a mixture; a parse that crosses a bound, fails or stops leaves the earlier generation, and its
own rows are deleted by it or by the remote's housekeeping
([Q-DEB-175](../spec/formats/debian.md#q-deb-175--a-parse-writes-a-new-generation-of-an-indexs-rows-in-short-batches-and-swaps-it-in-with-one-short-transaction),
[Q-DEB-176](../spec/formats/debian.md#q-deb-176--a-second-parse-of-an-index-yields-waits-for-the-swap-or-supersedes-and-the-housekeeping-removes-what-a-stopped-one-left)).
An upstream that serves a crafted index therefore holds neither a transaction nor a lock for the length of its parse. Integration test:
`TestR_DEB_023_AParseWritesItsGenerationInBatchesWhileReadersSeeTheEarlierOne`.

## The shadowing check

A first upload of a name to a local repository that is a member of a virtual repository with a remote member asks the remote whether it
serves the name in the scope of the virtual repository: the suites, components and architectures its settings name, which are those a build merges of the remote
([Q-DEB-76400](../spec/formats/debian.md#q-deb-76400--a-remote-member-is-merged-into-the-suites-of-the-settings-alone)). The answer is read from
the parsed rows and from the package files the remote holds, which a virtual repository lists after the upstream dropped the package
([Q-DEB-105270](../spec/formats/debian.md#q-deb-105270--a-remote-serves-the-names-of-the-package-files-it-holds-whatever-its-indexes-list)). A build that
keeps listing such a file records the suite and component for it, so the name counts there from that build on. A
suite with no stored usable release, or with an index of the scope that was never parsed, or not since the last invalidation, makes it
undetermined, and the caller without `manage` gets 503 `shadow_check_unavailable` while the remote's job fetches and parses what is missing
([H-743](#h-743--the-shadowing-check-answers-undetermined-until-a-worker-has-fetched-and-parsed)). A suite the upstream answers 404 or 410
for is recorded `absent` (for the remote's not-found period, a minute at least, and until its credential or headers change) and settles the check without a parse. While the lists of a renewed release are
not parsed yet, the names parsed before decide
([Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)). A change
that adds a suite, a component or an architecture to those settings asks for the names the local members hold in the new scope; one the
remote served in the scope before, by a parsed row of any age or by a file it holds with a suite recorded, is not listed again
([Q-REPO-205360](../spec/repositories-and-proxy.md#q-repo-205360--a-virtual-repository-that-serves-more-of-its-remote-members-asks-first)). Integration test:
`TestR_DEB_023_TheShadowingCheckAsksTheRowsOfTheScopeAndEnqueuesWhatSettlesIt`; the held files, in `debvirtual`:
`TestR_DEB_025_AVirtualRepositoryKeepsListingWhatItsRemoteMemberHoldsAfterTheUpstreamDroppedIt`.

## What this does not cover

- [H-623](../spec/formats/debian.md#h-623--a-pull-through-remote-without-upstream-keys-stores-what-its-upstream-sends): a pull-through remote without upstream keys stores what its upstream sends.
- [H-625](../spec/formats/debian.md#h-625--pool-files-no-parsed-index-names-are-stored-unverified): pool files no parsed index names are stored unverified.
- [H-626](../spec/formats/debian.md#h-626--a-verified-remote-fails-closed-when-its-upstream-signs-with-a-new-key): a verified remote fails closed when its upstream signs with a new key.
- [H-628](../spec/formats/debian.md#h-628--an-offline-mirror-fails-the-update-of-a-client-with-apt-file): an offline mirror fails the update of a client with `apt-file` (R-DEB-024).
- [H-5170](../spec/formats/debian.md#h-5170--a-restore-takes-a-remotes-rollback-floor-back-to-the-backups): a restore takes a remote's rollback floor back to the backup's.

### H-736 · A Release and its Release.gpg are stored before they are verified as a pair

`PrepareFill` sees the body of one document, so a `Release` is stored when it parses, and the pair verifies when a request for either is
served, or when the remote's job runs (Q-DEB-78). A pair that does not verify stays in the cache and is refused on every request until
the next revalidation replaces it. The unverified `Release` names no file of its directory (the files come from a verified document
only), so the damage is a refused `Release` and `Release.gpg`; `InRelease`, which every APT since 1.1 reads, is verified before it is
stored. Live for a remote with keys whose upstream serves a `Release.gpg` that does not belong to its `Release`; real for archives APT
reads through `Release` and `Release.gpg` only.

### H-739 · A pdiff patch is passed through unverified

Files below a `*.diff/` directory other than its `Index` are passed through as content (R-DEB-021): the release lists the patches only
through their `Index`, and Quader does not parse that file, so a patch is stored without a digest to compare. APT verifies a patch against
the hashes of the `Index` it read, which the release lists, and fails the update on a wrong one. Live for every remote whose upstream
serves pdiffs; real for upstreams that serve wrong patches.

### H-740 · An index in the window between a refreshed release and its stored document costs an upstream request per client request

When the stored index document is another file than the stored release lists (the release was refreshed and the document has not
expired yet, or the other way round), the listed file is read from the upstream outside the cache for every request until the document
is replaced (Q-DEB-80). The bytes are verified against the listed size and hash, so the answer is right, but each such request is a
request to the upstream that the cache does not absorb; concurrent requests for one path share one, and the read is the engine's
pass-through, so it takes a fetch slot, passes the circuit and the download limits, and is refused to the cache view, `only-if-cached`
and a caller who may not populate. Live for up to the remote's metadata period (600 s by default) after the upstream publishes, since an
index document fetched after its release expires after it, in an archive without by-hash; real for many clients updating in that
window against a rate-limiting upstream, at most two index bodies of up to 128 MiB held per replica meanwhile.

### H-741 · A plain index path no release lists any more stays in the cache until the unused-retention period

The housekeeping of a remote removes by-hash files and the rows of replaced releases (Q-DEB-84). A plain index path is one cache entry
that the next fill replaces in place; one that no release lists any more (a dropped component) is not fetched again, is not served
(`deb_not_in_release`) and leaves the cache with the engine's unused-retention rule, not with the job. Live for a remote whose upstream
drops indexes; real as disk use until the unused-retention period.

### H-743 · The shadowing check answers undetermined until a worker has fetched and parsed

A suite of the scope with no stored usable release, or with an index that was never parsed or not since the last invalidation, is
undetermined (Q-DEB-41). The remote's job
settles it, and runs only on a replica that claims jobs. In an installation without a worker the check stays undetermined and an upload
of a new name answers 503 `shadow_check_unavailable` for a caller without `manage`. Live for a virtual repository with a Debian remote
member; real for an installation that runs only the web role.

### H-5110 · A remote that accepts expired keys has no expiry to bound a lost key

A Debian or RPM remote with `deb.acceptExpiredKeys` or `rpm.acceptExpiredKeys`: whoever holds the private half of an expired key and can
answer for the upstream can date a signature back into the key's lifetime. Dormant until an administrator switches the setting on or a
remote of the preset of Debian's archive is in use. What bounds it: the setting is per remote, off by default outside that preset and shown
as a warning, and such a remote is still checked more strictly than one
without keys.

### H-5126 · A remote that takes releases past their Valid-Until does not notice one held back or replayed

A Debian remote with `deb.acceptExpiredReleases`: a release that something between the upstream and Quader holds back, or answers again, is
served, mirrored and merged past its date, and a virtual repository over the remote carries no date of it. Dormant until an administrator of
the repository switches the setting on or a remote of the preset of Debian's archive is in use. What bounds it: the setting is per remote,
off by default outside that preset and shown as a warning; the signature is
still checked, and a release older than the newest one verified is still refused (R-DEB-019).

### H-5283 · A cached package that nothing names has no version

A package file that Quader could not read and whose digest no index lists is stored with the mark `deb.unread` and without a version. No page
of a version shows it, the vulnerability check has no version to compare, and a cleanup rule, which selects versions, does not see it; it
leaves the cache with the unused-retention period, as every file that is no longer used, or when a person removes it. An index that lists its
digest gives it its version. The delivery rules refuse it where one names a version of its package
([R-DEB-036](../spec/formats/debian.md#r-deb-036--the-upstream-catalogue-and-the-delivery-rules-of-a-debian-remote)).
