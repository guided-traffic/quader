# Debian virtual repositories

Perspective: what a virtual repository of the Debian (APT) format trusts when it merges the indexes of its members into one index and signs it
with a key of its own, and who can change what that signature vouches for. The mechanisms are the merge
([index/merge.go](../../internal/formats/deb/index/merge.go)), the build of a virtual repository
([virtual_build.go](../../internal/formatdata/deb/virtual_build.go), [virtual_store.go](../../internal/formatdata/deb/virtual_store.go),
[deb_virtual.sql](../../internal/meta/postgres/queries/deb_virtual.sql), [refresh_virtual.go](../../internal/formatdata/deb/refresh_virtual.go)), the
gate and the member paths ([virtual_gate.go](../../internal/formats/deb/virtual_gate.go),
[handlers_virtual.go](../../internal/formats/deb/handlers_virtual.go)), the rule that lets a virtual repository hold generated items
([publish_virtual.go](../../internal/items/publish_virtual.go)) and the hooks that enqueue its builds
([wire_deb_virtual.go](../../internal/app/wire_deb_virtual.go)). The requirements are
[R-DEB-025 to R-DEB-028](../spec/formats/debian.md#r-deb-025--virtual-repository-what-it-serves-and-how-it-merges); the developer view is
[deb.md](../developer/deb.md#the-virtual-class). The key Quader signs with is [repository-signing-keys.md](repository-signing-keys.md); what a remote member checks before it
stores a byte is [deb-remote.md](deb-remote.md); the build and publication path it shares with a local repository is [deb-index.md](deb-index.md).

A client that trusts the key of a virtual repository trusts the merge: every package that one of its members lists and that the claims and
patterns let the member serve. The virtual repository signs the result and nothing it was not given by a member it could verify.

## Trust boundaries

```
 APT client --(1)--> virtual repository --(2)--> local member (rows, published generation)
   holds the         merges, signs with          remote member (engine: stored, verified release and index)
   virtual key       its own key                          |
                                                          (3)--> upstream archive, through the remote engine

 (1) the request is decided by the decision point: read on the virtual repository, and for the generated files read on every member
 (2) the build reads the members' stored documents; a caller's rights play no part in what it merges
 (3) background requests of the remote engine, under the egress, credential and throttling rules of the remote
```

| Party | Trusts | Can do |
|---|---|---|
| A client | the virtual repository's key and nothing of a member | read the merged index; fetch each file from the member whose paragraph it read |
| A deployer of a local member | the ownership and claim rules of the member | add or remove the member's packages in every virtual repository that lists it; add a suite ([H-728](#h-728--a-deployer-of-a-local-member-adds-a-suite-to-every-virtual-repository-that-lists-it)) |
| An operator of a remote member | `deb.upstreamKeys` of the member | decide which releases of the upstream the member stores, and so which the virtual repository merges |
| An operator of the virtual repository | the member list, patterns, pin rules, claims, the signing key | decide which members and names the merge takes |
| The upstream of a remote member | by the member's keys | serve releases a current key signs; cannot make the virtual repository merge an unverified one |

## What is checked, and where

| Input | Check | Where |
|---|---|---|
| A remote member's release | the stored copy is verified by a key of the member's current set (`verified_by`); a member without keys is refused when it is added (R-DEB-020) and at a build | `remoteMember` |
| The same | `Valid-Until`, when it has one, has not passed (`member_expired`; not asked of a member with `deb.acceptExpiredReleases`, [H-5126](deb-remote.md#h-5126--a-remote-that-takes-releases-past-their-valid-until-does-not-notice-one-held-back-or-replayed)); the `Date` is not older than the one the last build recorded for the same address, the one the release was fetched from, nor refused by the member's own floor while it holds no newer one (`member_rollback`, [Q-DEB-37510](../spec/formats/debian.md#q-deb-37510--the-rollback-floors-survive-a-restore-without-remote-caches-and-a-release-below-one-is-refused-where-none-is-stored)) | `admitRelease`, `refusedRelease` |
| A member's index file | a remote's is the file its verified release names (digest compared before the merge reads it); a local member's is its published generation | `openMemberIndex` |
| A paragraph | package, version and architecture match the grammar of the format; `Filename` is relative, with no empty or dot segment and no backslash; otherwise it is left out and counted | `index.MergeMember`, `MemberFilename` |
| A held paragraph (Q-REPO-494) | the previous generation, signed by this repository, listed it; the remote member still holds a live file at its path with its `SHA256`; the member's delivery rules, patterns and claims admit it now; no member lists the package, version and architecture | `mergeHeld`, `index.MergeHeld`, `HeldLive` |
| A recorded file (Q-DEB-13) | a parsed index of the member listed the file in the suite and component with the digest it was stored with, when it was cached; it is live and described; the rules admit it; no member and no held paragraph lists it. `Size`, `MD5sum` and `SHA256` are the stored blob's; the other fields are the file's control paragraph as the describe job read it (ranged reads, not verified against the digest, Q-DEB-135; [H-2560](#h-2560--a-recorded-files-paragraph-is-signed-with-fields-read-without-checking-the-files-digest)) | `mergeRecorded`, `index.MergeRecorded`, `DebRecordCachedCoordinates`, `DebRecordParsedCoordinates` |
| The merge | at most 1,000,000 distinct packages per index (`ErrTooMany`); a remote index is read at most 1 GiB | `index.Seen`, `maxIndexRead` |
| The result | signed by the virtual repository's own key; `Valid-Until` is the earliest of the members', without those with `deb.acceptExpiredReleases` | `virtualSuite`, `index.Assemble` |
| A read of a generated file | read on the virtual repository and on every member without package restriction (403 `deb_members_unreadable`; anonymous 401) | `virtualGate` |
| A read of a generated file by a caller who may not fill a remote member of the plan | the cached-only index answers once built (Q-DEB-148): a remote member's paragraph only where the member holds the file with its `SHA256`, signed like the suite; a client path never names `dists/<suite>/_cached/` (404) | `cachedOnly`, `index.Variant`, `HeldLive` |
| A read of a package file | the member path carries the tag of an active member of the virtual repository, never its key ([Q-EP-44290](../spec/endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id)); read on it for the coordinate; for a remote member its `cacheFillAction` | `handleMember` |
| A write | the dispatcher sends it to the deploy target; a grant of `deploy` or `delete` on the virtual repository itself has no effect (R-AUTHZ-009 rule 5) | `redirectClass`, `TestR_NPM_029_EveryKindOfWriteToAVirtualRepositoryGoesToItsDeployTarget`, `TestE1_3_AuthorizationCases` (R-AUTHZ-009) |
| A generated item | the publication port is the only writer of a virtual repository's items | `checkPublishTarget` |

**What the claims do.** The order of the members and the names each serves are decided on stored configuration, never by the caller
(Q-DEB-63): a name claimed by a local member loses every remote paragraph, which is the protection against a remote member that offers an
internal name with a higher version. `TestR_DEB_025_AClaimKeepsTheNameOfTheOtherMembersOut` shows the paragraph leaving the index.

**A caller who may not fill reads what it can download.** The merged index is one for every caller, but a remote member's file is downloadable
only for a caller who may fill the member (R-AUTHZ-008). Such callers exist wherever readers do (a session cookie, the certificate subject, a link,
an anonymous caller through a Bastion, a member whose `cacheFillAction` is `deploy`, an endpoint with `cache_fill: false`), so every virtual
repository with a remote member writes a cached-only index beside each suite and serves it to such a caller at the suite's own paths
(R-DEB-025, [Q-DEB-148](../spec/formats/debian.md#q-deb-148--a-caller-who-may-not-fill-a-remote-member-reads-a-cached-only-index-signed-like-the-suite)),
so the index shows it no upstream file it would get a `404` for, nor what the member's upstream publishes beyond the cache.
It is the same signature over a subset of the same paragraphs. A file brought into the cache reaches the cached-only index at the next check
(`virtual.mergedMetadataTtlSeconds`), not at once.

**A build that cannot merge a member publishes nothing.** The suite keeps its previous signed generation and its state says `failed` with the
reason (`member_unverified`, `member_expired`, `member_rollback`, `member_unavailable`, after a restore `member_withheld`), because a signed index without a member's packages would
remove them from every client. The cost is that a deletion does not reach clients until a build succeeds
([R-DEB-010](../spec/formats/debian.md#r-deb-010--index-builds-a-job-a-consistent-snapshot-a-delay-bound)).

**Verified in this repo.** `test/integration/debvirtual` runs the production composition root with a local member, a remote member that reads the
counting stub and a real signature check: the merge and the signature with the virtual repository's key, the claim, the gate for four principals
and the anonymous caller, the member paths, a key change that unverifies a stored release, a release older
than the recorded `Date`, the merged `Date` the index state names to a configuration reader and to no other reader, the carried-over
`Valid-Until`, the shadowing check through a real virtual repository, a package the upstream dropped that stays listed while the remote member
holds its file and leaves with it, the same package listed by a virtual repository created after the drop, a reader who may not fill the remote
member reading the signed cached-only index and the file it lists once an administrator stored it. The upload through the deploy target is
held by the unit tests of the dispatcher and the decision point (R-AUTHZ-009 rules 1 and 5); `apt-get update` and `apt-get install` through a
virtual repository run in the e2e set `deb` (`TestDebVirtual`). **Not verified end to end:** `member_expired` (the stub can serve a `Valid-Until` in the past
or six days ahead, not one that passes between two builds; `TestAdmitRelease…` in
[virtual_build_test.go](../../internal/formatdata/deb/virtual_build_test.go) holds the rule) and the dropping of the recorded `Date` when a member
leaves (the next record holds the members of that build only, so it follows from `virtualSuite`).

## What this does not cover

### H-727 · A member whose release has no Valid-Until can be held at its last verified copy for as long as the upstream is unreachable or unverifiable

The remote engine stores a newer release only when a current key verifies it and keeps serving the last verified one otherwise, and a build
that cannot ask the upstream merges that copy (R-DEB-026). Many archives set no `Valid-Until`; for them nothing bounds the age of the copy, and
an attacker who can block the upstream or replace its answers with documents no key verifies freezes the member: no build fails, no state says
so, and nothing refuses or warns about an old copy. What shows it is the `Date` of the release each build merged: the member list of the
virtual repository writes it beside every remote member with its age, per suite (`memberReleases` of the index state, R-DEB-014), so a member
two weeks behind reads "2 weeks ago". Live for a member whose archive sets no `Valid-Until`, until an operator looks: there is no maximum
age, and no setting for one.

### H-728 · A deployer of a local member adds a suite to every virtual repository that lists it

The suites a virtual repository serves are those of `deb.suites` and those of its local members (R-DEB-025). A principal with `deploy` on a
member who uploads to a new suite makes the next build create that suite in each virtual repository that lists the member, signed with the
virtual repository's key and readable by everyone who may read the virtual repository and its members. The suite lists the packages
of the local members that have it; a remote member contributes only where `deb.suites` names the suite (Q-DEB-76400). Live whenever a member's deployers are not the virtual repository's
operators. No setting closes the list; the deploy grants on the member are the control.

### H-2560 · A recorded file's paragraph is signed with fields read without checking the file's digest

A file that a remote member holds and that this repository never listed is listed from the remote's record (R-DEB-025, Q-DEB-13). Its
`Size`, `MD5sum` and `SHA256` are the stored blob's, verified when the file was fetched. Every other field (`Package`, `Version`,
`Architecture`, `Depends`, `Pre-Depends`, `Description`, …) is the control paragraph the describe job read from the stored object with ranged
reads that are not checked against the digest (Q-DEB-135). There those fields were display text; here the virtual repository signs them. A
party that can rewrite objects in the store could change what APT resolves (a dependency it pulls in, a version it prefers) under the virtual
repository's signature. It cannot change the installed bytes: APT checks the file against the paragraph's `SHA256`, and dpkg installs the
control data of the file it got. Dormant: it needs write access to the object store, which is outside this page's trust boundary
([backup-and-restore.md](backup-and-restore.md)). Applies only to recorded files, not to held paragraphs from a previous generation, which are
the upstream's own.
