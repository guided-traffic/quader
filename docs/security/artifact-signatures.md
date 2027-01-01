# Signatures on artifacts

Status: all three stages built. Stage 1: the detectors, the store and the hooks that record candidates and origins, the read and the
integrity check of every scheme, the trust step, the anchors with the switch and the blocks, the jobs and the API are built, and so is the formats' wire
behaviour (an OCI attachment follows its image, the background fetch of a remote's signatures, npm's keys and attestations endpoints,
the signatures a client posts for a local Ansible Galaxy version), and so are the screens ([developer/signatures.md](../developer/signatures.md)); stage 1 of [signatures.md](../spec/signatures.md) (R-SIG-001 to R-SIG-043,
[ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact) to
[ADR-228](../decisions.md#adr-228--the-format-contract-declares-every-formats-signatures-and-a-signature-is-never-a-version)) and stage 2,
Quader signs (R-SIG-044 to R-SIG-060,
[ADR-230](../decisions.md#adr-230--quader-signs-with-one-identity-per-installation-npms-registry-signatures-and-a-receipt-attestation-of-every-artifact-signed-in-the-worker)),
and stage 3, the gate per repository (R-SIG-061 to R-SIG-078,
[ADR-231](../decisions.md#adr-231--a-repository-can-serve-only-artifacts-with-a-verified-signature-a-gate-at-download-for-every-format-judged-from-stored-verdicts-and-failing-closed)).
Of stage 2 the identity (package 1), npm's registry signatures (package 2), the receipt attestations (package 3) and the screens
(package 4: the identity's section of the admin area and Quader's own signatures at a version, a file and an image) are built; of stage 3
the gate itself (package 1), releases, the preview and the impact count (package 2) and the screens (package 3) are built.
The perspective of this page is what a verdict about a signature can be made to say, by whom, and what reading a hostile signature container
can do to the process that reads it; for stage 2, what Quader's own signature makes others believe, who holds the key that makes it, and
what a holder of that key can do; and for stage 3, what a repository's gate keeps out, who can open it, and what it does when it cannot
decide. Stages 1 and 2 refuse no download; stage 3 refuses downloads from the repositories whose gate is on.

## The boundary

A signature object is input of whoever may push to a repository, of whoever runs an upstream a remote fronts, and of whoever can change a
document a remote stores. Quader reads it in the worker, which holds the installation's database, object-store and Valkey credentials and
the key ring (the owner's decision, [Q-SIG-5](../spec/signatures.md#q-sig-5--where-and-when-verification-runs)), unlike the scanners, which
open whole artifacts with third-party tools in pods without secrets ([image-scanning.md](image-scanning.md),
[malware-scanning.md](malware-scanning.md)).

```
 client push, remote fill, mirror pass, background fetch
        │ commit: the format names what it carries (no crypto, no SQL)          screens, API, security dashboard
        ▼                                                                               ▲
 item store ──commit hook──▶ signature rows (pending) ──job, worker──▶ read · integrity check · trust step
                                                                   bounded parsers;      stored chain, key IDs,
                                                                   content read once     committed digest
                                                                                ▲
                                     anchors (shipped · Helm · administrator · project) and blocks ──▶ trust job (no artifact read)
```

What runs before the worker, in the process that commits (the `packages` or `api` role, or the worker for a mirror pass): the format's
detector, which reads only what it needs of the committed bytes, bounded (a manifest or a document up to the format's document limit, a
NuGet package's central directory and its signature entry of at most 256 KiB, an RPM package's lead and signature header of at most
64 KiB, an apk package's signature members of at most 64 KiB each or a v3 package's ADB and signature blocks, an OpenPGP signature's
packet headers), parses JSON
through `internal/formats/untrusted` and ASN.1 with the standard library's memory-safe decoder, checks nothing cryptographic, and never
fails a commit: a detector's error is logged and the content is stored without candidates (Q-SIG-47). The paths a candidate names are
resolved in the event's repository only, so a signature in one repository can never name content of another.

The worker's exposure is kept small by three things the specification fixes: the bounds of R-SIG-013 sit outside the libraries (an object
of at most 256 KiB, chains of eight certificates, JSON scanned for depth and count before any decoder, ASN.1 and CBOR nesting of at most 32
levels, a check's answer bounded to 5 s, a panic recovered per check, [all.go](../../internal/signatures/scheme/all/all.go)); the libraries are
memory-safe Go (R-SIG-014), reached only from `internal/signatures` (`TestR_SIG_014_OnlyTheSignaturesTreeImportsTheVerificationLibraries` in
[internal/archtest](../../internal/archtest/signatures_test.go)); and the content a keyless scheme or NuGet reads is streamed from the blob
store and hashed, never written to disk or parsed beyond what the scheme needs (of an RPM package its header, of an apk package its
control member, each with the format's bounded reader,
[Q-SIG-510](../spec/signatures.md#q-sig-510--an-rpm-packages-header-signature-is-checked-over-its-header-with-the-payload-held-to-the-headers-digests),
[Q-SIG-512](../spec/signatures.md#q-sig-512--an-apk-packages-signature-is-checked-over-its-control-member-with-the-data-held-to-its-datahash)).

**One hostile signature reaches its own row and no other.** Its text is read before anything is verified, so the check refuses what the row
or a later read of it cannot hold, U+0000 or an overlong name, as `malformed`
([held.go](../../internal/signatures/scheme/all/held.go),
[Q-SIG-540](../spec/signatures.md#q-sig-540--a-signature-whose-text-the-row-cannot-hold-is-malformed)). A write the database refuses all the
same costs an attempt of that row, and discovery passes such a file; the run every project shares goes on
([Q-SIG-541](../spec/signatures.md#q-sig-541--a-verdict-the-database-refuses-is-a-check-that-could-not-run)).

The trust step reads no content at all: it judges the evidence the check stored in `signatures.evidence` (the chain as carried, the
timestamps that matched, a Sigstore bundle with the digest it was checked against, a keyless scheme's signature; [Q-SIG-109](../spec/signatures.md#q-sig-109--the-trust-step-judges-the-evidence-the-check-stored)),
so an anchor change, a block or a restore never reads an artifact. That evidence is as trustworthy as the worker that wrote it and the row
that holds it, exactly as the committed digest of a keyless scheme is.

**One check outside the worker** (built, called by PyPI's upload: [R-SIG-081](../spec/signatures.md#r-sig-081--a-publishers-attestation-is-checked-while-its-upload-waits-offline),
[ADR-435](../decisions.md#adr-435--a-publishers-attestation-is-checked-where-its-upload-waits-with-the-workers-verifier)): a PyPI upload's
PEP 740 attestations are checked in the `packages` replica that takes the upload, because PEP 740 asks the index to refuse the upload when
one fails. The code is the worker's, under the same bounds, with at most 8 objects of together 256 KiB, and it makes no request. An
upload whose credential is not a GitHub or GitLab CI job's token has no publisher, and its attestations are refused unread
([internal/signatures/upload](../../internal/signatures/upload/upload.go), [H-3311](#h-3311--a-pypi-uploads-attestations-are-parsed-in-the-replica-that-takes-the-upload)).

## Who decides what reads as trusted

| Party | What it can make Quader show | What stops it |
|---|---|---|
| A holder of `deploy` on a repository | an attachment of any signature to content of that repository: a valid one by any signer (shown as its trust allows), an invalid one, an unreadable one; for a local Ansible Galaxy version through the management API, a signature whose hash prefix matches `MANIFEST.json` (one of other content is refused at once) | an invalid one never lowers a better badge ([Q-SIG-25](../spec/signatures.md#q-sig-25--an-artifacts-state-is-the-best-of-its-signatures-and-an-invalid-one-alone-shows-invalid)); at most 32 read per subject; it alarms ([H-1172](#h-1172--a-writer-can-attach-signatures-that-raise-alarms-and-fill-the-dashboard)) |
| An upstream of a remote | the signatures its documents and referrers carry, for the remote's readers | the integrity check against the content Quader stored; trust only through anchors the installation chose; an npm provenance held to the repository the version's entry in the stored package document names (R-SIG-084), which an upstream that writes both can make agree, and none for an entry without one |
| A project's Owner, while the administrator's switch is on | **Verified · internal** for signatures its anchors know, for every reader of the project's repositories and of what its virtual repositories serve | anchors only add: a project's roots and keys never reach the integrity check, whose verdict every project shares, and a project's key that refutes a signature leaves only that project's row untrusted (R-SIG-016); an own root whose log IDs its keys do not make is refused at save, so no root can claim the public log; the administrator lists and removes them; off again, they stop applying ([H-1167](#h-1167--a-project-owners-anchor-is-shown-to-every-reader-of-the-projects-repositories)) |
| An administrator (`security-settings:write`) | trust for the whole installation: anchors, switching shipped ones off, blocks, the switch | a session needs a recent sign-in to add or change an anchor and to lift a block, as an Owner does for a project's anchors ([Q-API-1400](../spec/api-and-ui.md#q-api-1400--a-write-that-adds-trust-a-route-or-a-key-asks-for-a-recent-sign-in-a-write-that-takes-one-away-does-not)); audit events; a removal, a block and every change of an anchor that does more than add carry the journal flag, so a restore does not bring back withdrawn trust |
| The release | the shipped anchors: the public Sigstore root, npm's keys, Debian's and Ubuntu's keyrings, nuget.org's certificates and timestamping roots ([shipped/data](../../internal/signatures/shipped/data)), Alpine's keys and the release keys of Rocky Linux, AlmaLinux, CentOS Stream, openSUSE and SUSE (the formats' key leaves, [Q-SIG-516](../spec/signatures.md#q-sig-516--the-rpm-presets-release-keys-are-shipped-as-anchors), [Q-SIG-517](../spec/signatures.md#q-sig-517--opensuses-key-is-shipped-as-an-anchor), [Q-SIG-519](../spec/signatures.md#q-sig-519--suses-package-keys-are-shipped-as-their-own-anchor)). A shipped anchor other than the public root and npm's keys is what the installed release ships: run with an older release, after a restore or an upgrade to it, an installation trusts again what a later release took from one ([Q-SIG-109500](../spec/signatures.md#q-sig-109500--an-upgrades-change-of-the-shipped-trust-is-recorded-and-journaled-only-for-the-public-root-and-npms-keys)) | each can be switched off; the public root and npm's keys are refreshed through TUF from the newest root Quader ever verified; a target the chain does not sign is refused, and so is metadata older than Quader verified before or than the release ships ([Q-SIG-2200](../spec/signatures.md#q-sig-2200--a-refresh-of-the-public-root-never-goes-back-behind-what-quader-verified)), so a mirror that lags fails until it catches up; each change is in the audit log; a version signed with a key the project has replaced holds nothing back, and the audit event names it ([Q-SIG-4040](../spec/signatures.md#q-sig-4040--a-kept-version-counts-while-its-document-verifies)) ([H-1170](#h-1170--without-internet-the-public-sigstore-root-is-the-releases-snapshot)) |
| The operator of the Helm values | anchors of the scope `configuration`, applied by `quader migrate` | read-only in the API (`409 anchor_managed`); the material is public, mounted from ConfigMaps into the migrate Job only, never from a Secret (R-SIG-018); the values win after a restore: an anchor the replay removed, cut or suspended is stored again as declared, and on, by the next migration, so a declared anchor is withdrawn in the values (Q-AUTHZ-235) |
| A writer of `deb.upstreamKeys`, `rpm.upstreamKeys` or `apk.upstreamKeys` | which releases, `repomd.xml` or indexes the remote stores, and with which keys the integrity check matches the signatures that remote attaches: a match makes them `valid`, and a change of the keys has those without a match checked again ([Q-SIG-80720](../spec/signatures.md#q-sig-80720--a-change-of-a-remotes-upstream-keys-has-its-signatures-checked-again)) | not what reads as trusted: those keys are no anchors, so a signature they match reads **Signed · signer not trusted** and passes no gate; they reach only the signatures their own remote attaches ([Q-SIG-31](../spec/signatures.md#q-sig-31--debians-upstream-keys-stay-the-remotes-condition-and-are-no-anchor), [Q-SIG-515](../spec/signatures.md#q-sig-515--an-rpm-or-apk-remotes-upstream-keys-check-its-packages-signatures-and-are-no-anchor)) |

**After a restore** the replay of the revocation journal cuts an anchor, on or off, to what it and the journaled state both hold
([R-SIG-041](../spec/signatures.md#r-sig-041--backups-restores-and-replicas),
[journal_anchor.go](../../internal/signatures/store/journal_anchor.go)): a certificate or key removed since stays removed, and a restriction
or an earlier expiry set since stays set. It writes no certificate, no key and no looser restriction from an entry. Where the two states
cannot be compared the anchor is switched off, marked on its page and listed as `suspended` with the journaled switch, fingerprints and restrictions
([H-5214](#h-5214--a-trust-anchor-the-replay-suspended-still-stores-what-it-held-at-the-restore-point)). What the replay writes counts at a
gate at once, also after a platform restore that kept older trust rows (R-SIG-066). A shipped anchor stays switched off, whether the replay or
`quader migrate` runs first ([Q-SIG-80750](../spec/signatures.md#q-sig-80750--the-replay-keeps-the-switch-of-a-shipped-anchor-found-by-its-key)). An anchor of the Helm values stays cut or suspended only
until the next `quader migrate`, which writes the declared material over it and switches it on
([declared.go](../../internal/signatures/store/declared.go), `applyDeclaration`): a restore runs with the values in force.

The public Sigstore root and npm's keys come back as the backup held them. Where a refresh or an upgrade since took something from one of them, the replay
puts that document out of use ([Q-SIG-8430](../spec/signatures.md#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds),
[roots_hold.go](../../internal/signatures/store/roots_hold.go)): `TrustMaterial` gives none to the trust step and the check of an
upload's attestations, with no fallback to the release's snapshot, and npm's attestations endpoint answers nothing that rests on the root
(`SignaturePublicProvenance` of [signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql)). The hold ends when a refresh
reaches the held version, which the replay queues and Quader asks for again every hour while the refresh is on
([Q-SIG-109510](../spec/signatures.md#q-sig-109510--a-held-roots-refresh-is-asked-for-every-hour), [Q-SIG-45710](../spec/signatures.md#q-sig-45710--a-refresh-ends-a-restores-hold-only-where-it-reaches-the-held-version),
[H-5219](#h-5219--after-two-changes-of-the-snapshots-keys-a-refreshs-number-does-not-say-that-it-reached-a-restores-hold)), or with a release
that ships that state, or one whose snapshot was read after the refresh they are held for
([H-5275](#h-5275--a-release-counts-as-later-than-a-refresh-by-the-time-its-snapshot-was-read)); no switch ends it. The admin page's section **Public Sigstore root** shows it.

## What a verdict rests on

- **The integrity check is a fact of bytes**, made once per signature object and subject and shown in every repository that carries an
  attachment (R-SIG-003, R-SIG-004). A signature attached in one repository is never shown at the same bytes in another repository, whose
  readers may not read the first.
- **Time.** A certificate is judged at the time a verified log entry or a timestamp of a trusted authority proves, else at Quader's receipt
  (R-SIG-007, [Q-SIG-41](../spec/signatures.md#q-sig-41--a-time-proof-counts-only-from-a-log-or-an-authority-the-scope-trusts)): a
  timestamp of an authority the scope does not trust moves no expiry.
- **A keyless Sigstore signature proves what its trust root asks for**, never what the signer chose to show: a root that lists a log wants
  an entry of it, a root that lists a certificate transparency log wants the certificate's proof of publication, as the public root does
  both. A timestamp alone counts only under a root without a log
  ([Q-SIG-620](../spec/signatures.md#q-sig-620--the-trust-root-says-what-a-sigstore-bundle-must-prove)).
- **A name proves nothing.** A Sigstore signature may name the key that made it; the name is not signed. It orders the keys Quader asks.
  `valid` needs a key that verifies the signature, and trust needs that key in an anchor of the scope. A block matches the key that
  verified, whatever the signature names, and the named key too
  ([Q-SIG-95520](../spec/signatures.md#q-sig-95520--a-hint-orders-the-keys-and-never-decides-alone)).
- **A keyless scheme** (OpenPGP, npm's registry signature, a raw key) keeps the digest its signature commits to, computed by Quader over the
  content it stored (R-SIG-006, [Q-SIG-23](../spec/signatures.md#q-sig-23--a-keyless-scheme-keeps-the-digest-its-signature-commits-to)); a key
  added later checks against it. The digest is as trustworthy as the worker that computed it and the database row that holds it. An Ed25519
  key signs bytes, not a digest: for a Sigstore signature the evidence holds them, the bundle's envelope or the payload of cosign's older
  layout, and the trust step reads nothing else ([Q-SIG-14380](../spec/signatures.md#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known)).
- **The original is kept** in `signature_objects` (bounded) or as the item that carries it, so a re-judgement needs no upstream.
- **A signature of a part covers the whole only through a digest the check compares.** An Ansible collection's `MANIFEST.json`, a chart's
  provenance, an RPM package's header and an apk package's control member each name the rest by its digest; the check compares it before
  any key, so a signed part in front of other content is `invalid`, `digest_mismatch`, and never passes a gate (Q-SIG-473, Q-SIG-510,
  Q-SIG-512).
- **`valid` means the signature was read whole.** An OpenPGP signature with a condition its signer marked critical is `unsupported`, since
  Quader knows no such notation ([Q-SIG-1250](../spec/signatures.md#q-sig-1250--an-openpgp-signature-with-a-critical-notation-is-not-read));
  text no signature covers beside an inline signed message is `malformed`
  ([Q-SIG-1251](../spec/signatures.md#q-sig-1251--the-signed-text-of-an-inline-signature-is-the-message-the-object-itself-is)); a NuGet
  signature whose signed attribute names another content type than its content is `invalid`
  ([Q-SIG-1252](../spec/signatures.md#q-sig-1252--a-nuget-signatures-content-type-is-id-data-and-its-attribute-says-so)); an R package
  with hidden files, which R's signed list leaves out, is `unsupported` and the files are named
  ([Q-CRAN-5270](../spec/formats/cran.md#q-cran-5270--a-signature-that-leaves-files-of-the-package-out-is-not-verified-and-says-which)).
- **A Sigstore signature is verified with the hash its signer used**, SHA-256, SHA-384 or SHA-512: the one a message signature names, else
  the hash of the key's curve or SHA-256, an Ed25519 key's the bytes. It verifies with ECDSA keys on P-256, P-384 and P-521, RSA keys of any
  size within the bounds of R-SIG-013 and Ed25519 keys, whether the check knew the key or it was added later (Q-SIG-14380). `invalid` means
  that a key Quader reads does not verify it; a key of another curve or kind, or an RSA key too small, is `unsupported` and named where no
  key the check holds verifies the signature, and called weak only where it is
  ([Q-SIG-8750](../spec/signatures.md#q-sig-8750--a-sigstore-signature-is-verified-with-the-hash-its-signer-used),
  [Q-SIG-8751](../spec/signatures.md#q-sig-8751--a-key-quader-does-not-read-is-named-not-called-weak)).
- **SHA-1 is not accepted, but for an apk package** ([H-4025](../spec/formats/alpine.md#h-4025--a-v2-package-is-held-to-a-sha-1-identity)). An OpenPGP or a CMS signature names its hash and is refused before it is
  verified; a gem's names none, so the check verifies it over SHA-256, then over SHA-1, and answers `unsupported`, `weak_algorithm` only
  where the signer's key made every signature. A changed gem stays `invalid`, whatever hash it was signed over
  ([Q-GEMS-68](../spec/formats/rubygems.md#q-gems-68--a-genuine-signature-over-sha-1-is-a-weak-algorithm-not-an-invalid-signature)). A
  gate refuses such a gem, and some have no newer release
  ([H-5041](../spec/formats/rubygems.md#h-5041--a-repositorys-gate-refuses-every-gem-signed-over-sha-1-and-some-have-no-newer-release)).
- **A read that breaks off is retried, not judged.** A failure of the object store inside a NuGet package or an Ansible collection, or a
  stream that ends before the blob's recorded size, is a check that could not run (R-SIG-006, its attempts); only a damaged archive is
  `malformed`. So is an object a format names before it stores it, a signature manifest a referrers tag lists: the object's commit makes
  it due at once, and a signature file Quader holds whose content is gone is `malformed`
  ([Q-SIG-496](../spec/signatures.md#q-sig-496--an-object-recorded-before-it-is-stored-is-a-check-that-could-not-run)).
- **A verdict belongs to the scheme it was checked under.** A referrers tag names a listed referrer by its descriptor, which names no
  layer: a DSSE attestation is recorded as an attachment without a signature. The manifest's own commit names it by its layer and renames
  the object (a known scheme over `unknown`, `notation-cose` over `notation-jws`, never back), and the attestation is checked anew, its old
  verdict and trust rows gone; a check that read the old scheme writes nothing over the rename. No later record can lower a scheme, so no
  writer of a referrers tag turns a checked signature into one nobody verifies
  ([Q-SIG-497](../spec/signatures.md#q-sig-497--a-record-that-names-an-objects-scheme-more-exactly-renames-it-and-checks-it-anew)). A descriptor that names another known scheme than the layer holds keeps it, and that scheme's check fails closed.

## Quader's own signature (stage 2)

Quader signs with one identity per installation: a key and a code-signing certificate of your CA (R-SIG-045). The key is ECDSA
P-256 or P-384; any other is refused with these two named. The CA's own key may be RSA. An identity whose stored key is of another type
signs nothing; what it signed stays served until it is replaced or retired
([Q-SIG-53](../spec/signatures.md#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)). With a P-256 key it
makes npm's registry signature of every version of a local npm repository (R-SIG-050; with another type none,
[H-2886](#h-2886--with-a-key-other-than-p-256-local-npm-packages-carry-no-registry-signature)) and a receipt attestation of every artifact a user's
repository receives (R-SIG-051 to R-SIG-054). Debian's index signatures keep their own per-repository keys
([repository-signing-keys.md](repository-signing-keys.md)).

**What is built** (all four packages, [developer/signatures.md](../developer/signatures.md#stage-2-quader-signs)): the identity with
its states, its two ways in, its checks, the announce and the switch under the lock, removal and retirement, the trusted root and the chain,
the events, metrics and alerts, the frame of the job `signing`, npm's registry signature of every version of a local repository with the
local keys endpoint, the receipt attestations, and the screens (the section Signing identity, Quader's own signatures at an artifact).
The job signs in the worker with the session's key inside a transaction that holds the current identity's row; the signing code
(`internal/signing/npmsign`, `internal/signing/attest`) receives the key as a `crypto.Signer` from the job and imports neither the key
package nor the job (`CheckSigningKey`). What an npm signature says is that this installation served
this name, version and integrity from a local repository: the message is `<name>@<version>:<integrity>`, the integrity the one the publish
computed of the stored tarball. A receipt attestation is a statement of every artifact a user's repository receives, signed as a Sigstore
bundle with the identity's leaf (R-SIG-051, R-SIG-052); both are kept in stage 1's store with `identity_id` set and the attachment source
`issued` (one mechanism, `RecordIssued`), which the gate never counts (R-SIG-062) and the trust job never judges. An attestation is served
through the API to whoever may read the item, and an image's is written as a referrer by the system (`system:signing`) where it hides no
older signature (R-SIG-054); a virtual repository leaves it out of its referrers where any member holds an older `.sig` or `.att` tag of
the digest. The signatures answers decode its statement for their readers of R-SIG-034 (R-SIG-055, Q-SIG-234), which
include a holder of `content:metadata-read` without `read`: what it adds is the receipt's own snapshot of facts those answers already show
(that it was an upload, and by which kind of account, the integrity states) and of the malware and vulnerability states, within the
statement's bounds and without an account's name or a pipeline's claims; the bundle itself stays with the item's readers. Retiring an uploaded identity drops its sealed key from the database
([Q-SIG-149](../spec/signatures.md#q-sig-149--retiring-an-uploaded-identity-drops-its-sealed-key)), and a worker drops an opened key once its
identity neither signs nor waits to.

```
 Helm values: Secret (cert-manager may issue it)        admin area: key request, certificate upload, import
        │ mounted into worker pods only                        │ api seals the key under the key ring
        ▼                                                      ▼
 worker: reloads the files ──────────▶ signing_identities ◀── sealed_key (PostgreSQL, travels with backups)
        │ holds the key in memory        public key, chain, state
        ▼                                      │
 job `signing` ── npm signature, attestation ──▶ store (role registry / attestation, source issued)
                                               │
 api, packages: keys endpoint, documents, referrers, trusted root, chain ── public parts only, never the key
```

**What a signature of Quader proves, and what it does not.** npm's signature proves that this installation's local repository serves the
version with that integrity. The receipt attestation proves that this installation received the bytes of that digest, when, from which
kind of account or that it was fetched, and what its checks said then, with the dates of those checks. The upstream's address stands in it only
where the remote's upstream was a preset of its format when the file was fetched and the remote asked without a credential of its own,
because every reader of the file reads the same signed document
([Q-CUR-344](../spec/remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view)); a receipt
issued before that rule keeps what it says ([H-5042](remote-curation.md#h-5042--a-receipt-issued-before-the-rule-keeps-the-address-it-names)).
Neither proves who made the content, that the uploader's
account was not taken over, or that the content is safe today. The receipt names no account and no pipeline, because every reader of the
file reads it and only internal callers are shown who uploaded ([Q-SIG-2240](../spec/signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file));
a receipt issued before that rule keeps what it says until it is made again. The malware and vulnerability states are snapshots (R-SIG-051).
A receipt is of the repository that received the bytes. A copy takes none along; the target's verifier finds Quader's receipt once the
target's own is made.

**Who holds the key, and what that holder can do.**

| Holder | How | What it can make clients believe |
|---|---|---|
| A worker process | it loads the key from the files or opens the sealed key (R-SIG-049) | everything below, and it also writes the facts an attestation states ([H-1187](#h-1187--a-holder-of-the-signing-key-can-make-clients-believe-anything-was-received-here)) |
| A reader of the Secret of the Helm values | the Kubernetes API or the node | as a worker, outside Quader, without an audit event of Quader's |
| A role that holds the key ring and the database (`api`, `packages`, `worker`, the restore Job) | it opens an uploaded key ([H-1188](#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database)) | as a worker; the Secret way keeps the key out of `api` and `packages` |
| An administrator (`security-settings:write`) | makes, uploads, imports, removes and retires the identity (R-SIG-055) | that a key your CA certified is Quader's; never reads the private key back |
| Your CA | issues the certificate | that any key it certifies with that name is Quader's: the CA is the root of every attestation's trust |
| Whoever restores a backup with the key ring | the sealed key travels with the database | that its copy is the installation ([H-1191](#h-1191--a-restore-carries-the-uploaded-identity-into-whichever-installation-restores-it)) |

**What a taken-over worker can make clients believe:** that any npm package of any name and integrity was served by a local repository of the
installation (a valid registry signature under the listed key, which `npm audit signatures` accepts for any registry that lists that key),
and that any digest was received from any kind of account and found clean (an attestation that `cosign
verify-attestation` with Quader's identity accepts). It can do so while it runs and, with a copy of the key, after it is gone, until an
administrator retires the identity and, for attestations, until the certificate expires, because no verifier of Quader's attestations
asks for revocation ([H-1190](#h-1190--a-copied-attestation-outlives-what-it-says)).

**What the design keeps small.** Only the worker loads the key (`api` and `packages`, which face clients and parse their uploads, read
public parts only, held by the archtest of R-SIG-049, `CheckSigningKey`, which allows `internal/signing/key` to the signing store, the signing
job and the composition root only, and by the composition root, which builds the key holder on the roles `worker` and `all` alone); the Helm way keeps the key out of the database and the backups; the plain upload is a
certificate request, so the key never passes a browser (R-SIG-047); a new key is announced before it signs and a signature after its key's
switch is refused by a lock (R-SIG-048), so no client run aborts on Quader's keys; Quader's referrer never stands where it would hide a
publisher's older cosign signature (R-SIG-054); every change of the identity is an audit event, and a removal and a retirement carry the
journal flag (R-SIG-057).

## The gate per repository (stage 3)

A repository whose gate is on (`signatures.onlyVerified`, R-SIG-061) serves an artifact only when a signature of the roles `publisher` or
`provenance` is attached where the repository sees it, matches the content and is known to an anchor the repository accepts (R-SIG-062). It
acts at every download of every format but Debian, at the two serve points the malware gate uses and at OCI's manifest handlers (R-SIG-064).

```
 client GET/HEAD ─▶ authorization ─▶ format's serve check ─▶ malware · vulnerability · signature: all three decide (R-SIG-069)
                                                                     │ the item's signatures, attachments, trust rows: read only where a gate applies
                                                                     │ anchors and blocks: the replica's snapshot, narrowings subtracted
                      403, no-store ◀── one refuses ─────────────────┤
                      served ◀───────── every gate passes ───────────┤
                      503, Retry-After ◀── still pending after the wait (25 s from arrival) ◀── priority check, asked fetch
```

**What it keeps out:** an artifact no accepted signer signed: an upload of an account that was taken over but holds no signing key, content
an upstream changed after it was signed (the integrity check fails) or never signed, a name in a public registry that a remote would fetch
in place of a private one; unless the attacker also holds a key an accepted anchor knows.

**What it does not keep out:** what a trusted signer signed ([H-1171](#h-1171--a-verified-signature-says-who-signed-not-that-the-content-is-safe));
a signature of a stolen key until an administrator blocks the signer, after which the gate refuses at once
([H-1168](#h-1168--a-revoked-certificate-stays-verified-until-an-administrator-blocks-its-signer), R-SIG-066); under "any anchor", a
signature of any identity of the public Sigstore
([H-1194](#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed)) and of a project Owner's own anchor
([H-1195](#h-1195--under-any-anchor-a-project-owners-own-anchor-passes-the-gate-of-its-projects-repositories)); an image's blob fetched by
its digest ([H-1196](#h-1196--an-images-gate-guards-its-manifests-a-blob-fetched-by-its-digest-passes)); a file that reads as a signature
([H-1197](#h-1197--a-file-read-as-a-signature-passes-the-gate-as-an-attachment)); a pull of an image by a holder of the repository's write
right, which reads unsigned images so that it can sign them, audited and counted for each read but not stopped
([H-1229](#h-1229--a-holder-of-the-write-right-pulls-unverified-images-of-a-gated-oci-repository)).

**Who can open or close it:**

| Party | What it can do to a gate | What stops it |
|---|---|---|
| A writer of the repository's settings, an Owner of the project included | switch it on, accept fewer anchors | a weakening (off, any anchor, an anchor added) needs `repositories:write-config` or `vulnerabilities:triage`; an Owner gets 403 (R-SIG-061) |
| A holder of `repositories:write-config` or `vulnerabilities:triage` | switch it off, accept more anchors | `repository.updated` with `block: lifted`; a narrowing is journaled, so a restore keeps the gate closed |
| A holder of `vulnerabilities:triage` with `read` on the repository or `content:metadata-read` | release one artifact in one repository, also before the gate is switched on and while it is pending (R-SIG-070, Q-SIG-196, Q-SIG-197); the release passes it in that repository's gate alone, whatever its signatures say later, until it is withdrawn; a block of its signer lists it for withdrawal ([H-1223](#h-1223--a-release-keeps-passing-an-artifact-after-its-signer-is-blocked)) | `signature.release.granted` with the reason and the gate's reason at the grant; an Owner gets 403; without `read` the repository answers 404, and so does an artifact stored only on paths the caller cannot read ([Q-SIG-503](../spec/signatures.md#q-sig-503--a-release-judges-the-stored-files-of-the-artifact-that-the-caller-reads)); the withdrawal is journaled, so a restore keeps it withdrawn, and reaches the Bastions as `content` of the repository |
| A project's Owner, while project anchors are allowed | add an anchor that passes the project's gates that accept any anchor | a gate with chosen anchors does not take it, and adding it to the list is a weakening; a project's timestamping authority counts there for the project's chosen anchors only (H-1195) |
| An administrator (`security-settings:write`) | remove or switch off an anchor, block a signer: the gate refuses at once; change an anchor's material, or end a timestamping authority: what only it passed, or passed by its time, waits for the recomputation (503); add an anchor: it passes after the recomputation | `POST /api/v1/signatures/impact` counts before the change what it makes the gates refuse, by the gate's own decision under the change (R-SIG-071); bounded, so a count beyond `preview_limit` says it is a lower bound ([H-1225](#h-1225--the-impact-of-a-block-of-an-identity-is-a-lower-bound-beyond-the-preview-limit)); the narrowing reaches the Bastions as `content` of every gated repository |
| The operator | `signatures.enabled: false` switches every gate off ([H-1198](#h-1198--switching-the-signature-checks-off-lifts-every-repositorys-gate)) | the repository's section says so |

**What a caller learns of a repository's gate is what its pull shows.** At an artifact every reader sees that the gate is on, the decision
and its reason; which anchors it accepts, only who manages the repository or reads its configuration, so no Bastion shows them
([Q-SIG-2080](../spec/signatures.md#q-sig-2080--the-accepted-anchors-are-told-to-who-reads-the-repositorys-configuration-and-an-anchors-count-to-who-reads-the-installations-settings)). The preview and a release judge only the stored files whose path
the caller may read in the repository, and through a virtual repository a member's signatures for a path only where the caller may read
that path through it (R-SIG-065, [Q-SIG-502](../spec/signatures.md#q-sig-502--the-preview-of-a-virtual-repository-reads-a-member-where-the-caller-pulls-through-it),
Q-SIG-503, [Q-SIG-504](../spec/signatures.md#q-sig-504--every-repositorys-preview-counts-only-what-the-caller-may-read)). A holder of
`repositories:read-config` without a read of the content gets a preview with nothing examined, and of a virtual repository whose gate
refuses it whatever it reads of the members; a path grant on the virtual repository opens the gate and narrows nothing, as for the pull
([Q-SIG-509](../spec/signatures.md#q-sig-509--a-virtual-repositorys-preview-reads-no-member-for-a-caller-its-gate-refuses)). The screen
says under its count that it counts only what the reader may read. The lists of releases (the repository's, the installation's and the impact's) ask the same read:
a release is named by a stored file the caller reads and left out where it reads none
([Q-SIG-505](../spec/signatures.md#q-sig-505--a-list-of-releases-names-a-release-by-a-file-the-caller-reads-and-leaves-out-the-others)).
Who released an artifact and the written reason, why a signer is blocked, an installation anchor's note, and who keeps the anchors, the
switch and the signing identity are null for a caller who is not internal or asks through a Bastion
([visibility.md](visibility.md#who-reads-what), Q-MAL-179, Q-SIG-138360, Q-SIG-139600).
The lists of findings, refused downloads and releases answer an unknown repository in their filter as an unreadable one, with an empty page
([permissions.md](permissions.md#what-a-refusal-reveals)). They, the preview and a signature's original leave out what an open request's
examination stored, for a caller who does not decide the request ([remote-curation.md](remote-curation.md), Q-MAL-178), and what a remote
stored of a globally claimed name, for a caller who does not manage the remote (Q-MAL-26850).
Before 2026-12-15 a holder of `repositories:read-config` saw the names, counts and verdicts of files outside its read in the preview of
every class, and of a virtual repository saw a pass the pull refused and could release such a file; a triager with a path grant saw in the
lists the path, package, version, digest and reason of a release outside its read. Until 2026-12-16 a reader of a virtual repository's
members without a read of the virtual repository got its preview counted over them. Nothing of that was live (pre-alpha, no installation
in use).

**Where it classifies.** What an item is, an artifact, a signature file or an attachment, the item's format says through the format host of
the process, on every role that holds the gate
([Q-SIG-20770](../spec/signatures.md#q-sig-20770--every-role-that-holds-the-gate-binds-the-classification-to-the-format-host-it-builds)).
Without a classification the gate judges every file as an artifact: it refuses more, never less. In a `worker`, whose copy jobs ask the gate
about their source, the host is the worker's own; while it cannot be built the gate refuses
([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)).

**What it does when it cannot decide: it refuses.** A signature not checked yet, a trust row not written yet, a remote whose signatures were
not fetched yet make the request wait up to 25 s from its arrival while that work goes first, then answer `503` with `Retry-After`; nothing is
served without a decision (R-SIG-067). A trust row older than a narrowing is narrowed at the gate by subtraction from the replica's snapshot,
so the minutes of the recomputation never serve what a removed anchor or a block refuses (R-SIG-066,
[H-1175](#h-1175--the-shown-trust-lags-a-change-of-anchors-by-the-recomputation)); an anchor whose material changed, also by a refresh of the
public root or by an upgrade whose snapshot of it took a log, an authority or a key away (Q-SIG-431,
Q-SIG-433), makes what only it passed wait for the recomputation (Q-SIG-432). So does a timestamping authority that is switched off, removed
or changed: what passed by a time it proved waits, unless another authority proved the same time (Q-SIG-139340). A
widening waits for the recomputation and refuses until then. A remote's fill is held until its stored item is judged, and a body the remote engine would pass on unstored during an outage of the
object store is answered pending (Q-SIG-140). PostgreSQL down fails the download; the object store takes no part.

## What this does not cover

- [H-1215](#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api): a remote's and a virtual's images carry
  Quader's attestation only through the API.
- [H-1216](#h-1216--a-retired-identitys-referrer-stays-among-an-images-referrers-until-the-job-made-it-again): a retired identity's
  referrer stays among an image's referrers until the job made it again.
- [H-4025](../spec/formats/alpine.md#h-4025--a-v2-package-is-held-to-a-sha-1-identity): a v2 apk package's signature over SHA-1 reads
  verified, as in apk itself.
- [H-1199](../spec/signatures.md#h-1199--a-client-that-resolves-a-range-picks-a-version-the-gate-refuses): a client that resolves a range
  picks a version the gate refuses.
- [H-1200](../spec/signatures.md#h-1200--docker-and-ansible-galaxy-fail-a-first-pull-through-a-gated-remote-when-the-checks-outlast-the-wait):
  Docker and `ansible-galaxy` fail a first pull through a gated remote when the checks outlast the wait.

### H-1166 · The worker reads hostile signature containers in a process that holds secrets

Component: the read and the integrity check of the job `signature-verify` (R-SIG-005, R-SIG-006, R-SIG-013). Subject: the installation's
credentials the worker holds. Live from stage 1. A signature object is parsed by sigstore-go, notation-core-go with go-cose, tspclient-go,
digitorus/pkcs7 and digitorus/timestamp (a Sigstore bundle's timestamps), go-crypto and code of this repository (ASN.1 of NuGet's CMS and
its timestamps since [Q-SIG-216](../spec/signatures.md#q-sig-216--quader-reads-nugets-cms-itself-and-a-signer-named-by-its-key), CBOR,
protobuf JSON, OpenPGP packets, zip offsets for NuGet). A flaw that
turns a crafted object into more than a refusal (a memory blow-up past the bounds, a hang the deadline does not reach, a logic flaw in a
verifier) runs in the worker. The deadline of 5 s bounds the answer, not the work: `all.Check` returns at it while the verifier's goroutine
runs on, once per attempt (five by default), as long as the library does not watch the context; nothing short of a process of its own
would stop it. What bounds it: the refusals of R-SIG-013, tested with crafted objects at the unit tier; the heap bound
of 64 MiB that R-SIG-013's criterion names is not asserted by a test. What makes it real: a library flaw of that kind and a push or an
upstream that delivers the object; the owner chose the worker over a unit without secrets (Q-SIG-5).

### H-1167 · A project Owner's anchor is shown to every reader of the project's repositories

Component: project anchors (R-SIG-019) and the scope rule
([Q-SIG-26](../spec/signatures.md#q-sig-26--the-scope-is-the-project-of-the-addressed-repository)). Subject: the readers of a project's
repositories, also of content of `upstream` read through its virtual repositories. Dormant until the administrator switches project anchors
on. An Owner, or whoever takes over an Owner's account, adds a CA, a key or a Sigstore identity of its choice, and every signature that anchor
knows reads **Verified · internal** in that project, public images through its virtual repository included. The details name the anchor, its
scope "project" and who added it; no other project and no direct read of `upstream` is affected. What makes it real: a compromised Owner
account or a careless Owner, and readers who take the badge for the installation's statement.

### H-1168 · A revoked certificate stays verified until an administrator blocks its signer

Component: the trust step (R-SIG-007, R-SIG-008, the owner's decision Q-SIG-7). Subject: every reader of signatures of a certificate a CA
revoked. Live from stage 1. Quader asks no revocation list and no OCSP responder, so a signature of a revoked certificate stays **Verified**
until an administrator blocks the certificate's fingerprint, serial or identity (R-SIG-020). What makes it real: a stolen signing key that a
CA revoked, while nobody blocks it in Quader.

### H-1169 · A signature first received long after it was made is judged at its receipt

Component: time (R-SIG-007). Subject: a remote's or an uploaded signature without a time proof (OpenPGP, npm's registry signature, a raw key,
a timestamp of an untrusted authority). Live from stage 1. Without a proof the time is Quader's receipt: a valid old signature whose key
expired before Quader saw it reads as not valid at its time, and a signature made with a key after its expiry but before Quader's receipt of
the key's anchor is judged by the key's validity at the receipt. Quader errs to the strict side here; what it does not do is prove a time it
did not witness. What makes it real: a remote created long after the upstream signed its content.

### H-5175 · A Bastion serves a gated artifact for up to ten minutes after its signature's end date

Component: the Bastion's artifact cache ([bastion.md](../spec/bastion.md) R-BAS-022) and the end date a Notation signature carries
([Q-SIG-28240](../spec/signatures.md#q-sig-28240--a-signature-past-the-end-date-its-signer-set-is-judged-when-it-is-read)). Subject: callers of a
Bastion who read an artifact of a repository with **Only artifacts with a verified signature** on. Live for an artifact whose only passing
signature carries an end date. The main installation refuses it from that second on. A date that passes is no event, so the feed says nothing,
and a Bastion that holds the artifact serves it until its next revalidation: `bastion.cache.artifact_revalidate_after`, 10 minutes by default,
longer while the main installation cannot be reached ([H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)).
What makes it real: a signer that limits its signatures' life and readers behind a Bastion.

### H-1170 · Without internet the public Sigstore root is the release's snapshot

Component: the shipped anchor `sigstore-public` and npm's keys (R-SIG-017). Subject: installations with `signatures.trust_root.refresh:
false` or whose refresh fails. Live there. The release's snapshot ages: a key the Sigstore project rotated in or out after the build is not
known or still trusted until the next release, and a compromised key the project withdrew stays trusted in the installation. What shows it:
`quader_signatures_trust_root_age_seconds` and `QuaderSignatureTrustRootStale` (14 days: without refresh the snapshot's age, with it the
time since the last refresh that succeeded, [Q-SIG-536](../spec/signatures.md#q-sig-536--the-roots-age-counts-from-the-last-refresh-that-confirmed-it)), the admin page's section **Public Sigstore root** with its
**Checked** and **Last failure**.
What makes it real: a withdrawal by the Sigstore project in an installation that follows no release for weeks.

The same holds after a restore whose replay could not run (`--skip-revocation-journal`, a journal that cannot be read): it brings back the
backup's root and npm's keys without a hold (R-SIG-041). Subject: that installation. Dormant until such a restore. What makes it real: a
withdrawal between the backup and the restore. What shows it: the restore's warning; **Version** and **Checked** on the admin page. What
ends it: the next refresh that brings the state of after the withdrawal, or the upgrade to a release that ships it.

### H-5089 · After a partial change of a role's keys, its version is held by the snapshot's signature alone until the next refresh

Component: the versions a refresh of the public root may not go back behind (R-SIG-017,
[Q-SIG-4040](../spec/signatures.md#q-sig-4040--a-kept-version-counts-while-its-document-verifies)). Subject: installations with
`signatures.trust_root.refresh: true`. Dormant. When the Sigstore project replaces some of a role's keys, the version of that role Quader
kept can stop verifying and then no longer counts, while an older one may still verify. Until the next refresh stores the role's new
version, only the snapshot's signature says which version is the current one. What makes it real: the update repository's current online key
in other hands at that time. What ends it: the first refresh after the change, whose version counts again.

### H-5219 · After two changes of the snapshot's keys a refresh's number does not say that it reached a restore's hold

Component: the hold of the public Sigstore root and npm's keys after a restore (R-SIG-041,
[Q-SIG-45710](../spec/signatures.md#q-sig-45710--a-refresh-ends-a-restores-hold-only-where-it-reaches-the-held-version),
[roots.go](../../internal/signatures/store/roots.go), `StoreTrustRoot`). Subject: an installation restored from a backup made before two
changes of the keys of the update repository's snapshot, whose refresh source serves, or whose release ships, metadata of between the two.
Dormant until such a restore. The refresh lets the restored version go and its number can lie above the held one, although it is the
earlier state: the hold ends with a document that still holds what the later refresh had taken away. A release of between the two that is
installed after the replay takes the place of that refresh: it lets the restored version go, and from its next migration its own number
counts. What bounds it: the metadata must be signed and not expired. What makes it real: a mirror last synchronised between the two
changes, or a release built between them that is installed after the restore. What shows it: **Fetched** is new and **Version** is not the
update repository's. What ends it: the first refresh from a current source, or a release that ships that state.

### H-5275 · A release counts as later than a refresh by the time its snapshot was read

Component: the hold of the public Sigstore root and npm's keys after a restore (R-SIG-041,
[Q-SIG-55600](../spec/signatures.md#q-sig-55600--a-release-built-after-the-refresh-a-restore-holds-for-ends-the-hold-whatever-its-number),
[roots_hold.go](../../internal/signatures/store/roots_hold.go), `decideRoots`, `after`). Subject: an installation restored from a backup that
runs, or is upgraded to, a release whose snapshot was read after the refresh a document is held for, from a source that still served the
state of before it, or by a clock ahead of the installation's. Dormant until such a release meets such a restore. No hold is set, or the
hold ends, and the release's documents are in use with what that refresh had taken away. What bounds it: they are the release's own,
verified metadata of the update repository that had not expired when it was read, the same a new installation of that release uses, never
the backup's. What ends it: the next refresh from a current source, which replaces them.

### H-1171 · A verified signature says who signed, not that the content is safe

Component: the badge (R-SIG-009, R-SIG-035). Subject: every reader. Live from stage 1. A trusted signer can sign malicious or vulnerable
content; the badge says nothing about the content. The screens say it in one sentence and name the malware scan and the vulnerability
scanning as the checks of the content. What makes it real: a compromised build that signs what it builds.

### H-1172 · A writer can attach signatures that raise alarms and fill the dashboard

Component: detection and the security dashboard (R-SIG-011, R-SIG-038). Subject: the auditors who read the dashboard, the worker's checks.
Live from stage 1. A holder of `deploy` attaches invalid or unreadable signatures to any content of its repository (OCI referrers and tags,
generic siblings); each records `signature.invalid` and an entry, and each costs a bounded check. The badge of content with a valid signature
does not change. What bounds it: 32 signatures read per subject and repository, the object bound, the check's deadline; what makes it real: a
writer who wants to bury a real finding among false ones.

### H-1173 · The background fetch asks an upstream for what no client asked

Component: the remote's fetch (R-SIG-026, built: the job `signature-fetch` and the mirror's plan). Subject: the installation's standing with
an upstream's rate limits, and the upstream that learns which images the installation stores. Live for every remote whose member
`signatures.fetch` (R-SIG-040, the closed section **Signatures** of its settings; an administrator's on a well-known registry, Q-SIG-128)
is on, the default. The requests
are system work, charged to no caller and no ceiling
([usage-and-limits.md](../spec/usage-and-limits.md) R-LIM-015), bounded by four signature manifests per image and eight layers per manifest,
and the job's by `signatures.remote.requests_per_hour` per remote on the worker that runs it (600 by default); a mirror's pass asks for the
signatures of every kept tag in every pass, bounded by the pass's window and slots and not by that hourly budget (Q-SIG-99). What a fetch stores is not asked for its own signatures
until a client asks for it by its digest, so an upstream does not lengthen a chain of fetches. An image whose
tags carry no signature costs one referrers request and two `HEAD`s, a Helm chart one more `GET`, of its provenance layer
([formats/oci.md](../spec/formats/oci.md) R-OCI-060); against Docker Hub a `GET` of a signature manifest counts as a pull, a
`HEAD` does not, and whether the referrers request counts is not stated. A generic remote asks only for a file a signature gate would refuse:
five requests, once they were answered at most once a day (`signatures.remote.refresh_after`). What makes it real: a Docker Hub remote without an account on an
address shared with other clients, and a mirror of many tags of Docker Hub.

### H-1174 · "Signed · signer not trusted" can stand for a signature whose match was not checked

Component: the state `no_key` ([Q-SIG-24](../spec/signatures.md#q-sig-24--a-signature-without-a-key-or-with-a-blocked-signer-reads-signed--signer-not-trusted)).
Subject: readers of publishers' OpenPGP and raw-key signatures, and of Sigstore bundles and older cosign signatures made with a key and no
certificate, whose key neither an anchor nor the upstream announces; a registry's signature says **Registry signature, key unavailable**
([Q-UI-2590](../spec/api-and-ui.md#q-ui-2590--a-registrys-signature-says-at-its-own-entry-what-its-check-found)). Live from stage 1. The
badge reads like that of a matching signature by an unknown signer, although the bytes were not matched; anyone can write a well-formed
OpenPGP packet. The details say "could not be matched with the content: no key of this signer is known". What makes it real: a reader who
takes "Signed" for "signed by someone, unchanged since".

### H-1175 · The shown trust lags a change of anchors by the recomputation

Component: the trust job (R-SIG-012). Subject: readers after an anchor was removed, switched off or a signer blocked. Live from stage 1. Until
the job reaches a row, the screens show the trust computed under the previous anchors, marked `stale` in the API; with a million signatures
that can be minutes. The job takes the oldest judgement first, so a further change while it runs does not lengthen the wait of a row that
waits already (R-SIG-012). The badge's reason comes from the same rows. Stage 1 refuses nothing, so the lag misleads a reader and lets nothing through; a gate of stage 3 has to decide on stale
rows itself (R-SIG-043). What makes it real: a block of a stolen key, read by someone in the minutes after.

### H-5290 · A timestamping authority that comes into force ends a trust row only with the recomputation

Component: the gate's subtraction (R-SIG-066) and the trust job (R-SIG-012). Subject: a gated repository after a timestamping anchor was added
or switched on, or got a further certificate. Live from stage 3. Such an authority can prove a time of a signature at which its signer's
certificate was not valid; the signature then reads as not trusted. The row of before names no such authority, so the gate subtracts nothing
for it: that row passes until the trust job, which the change queues, wrote it again. That is seconds on an idle queue, minutes with a
million signatures or behind a run of `signature-verify`. A Bastion that asks in that time keeps the answer for
`bastion.cache.artifact_revalidate_after` ([H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)).
A change of an authority that proved a row's time holds that row (R-SIG-066); this is about rows that rest on none of its proofs. What bounds
it: it concerns a signature whose timestamp under the new authority lies outside its certificate's validity, and that signature
passed before the authority came. What makes it real: a gate expected to refuse such a signature from the moment the authority is trusted. What
ends it: the recomputation; a block of the signer refuses at once (R-SIG-020).

### H-5299 · A project Owner's trust anchors and their changes lengthen the recomputation for every project

Component: the trust job (R-SIG-012) and project anchors (R-SIG-019). Subject: in every project, a download that waits for a trust row
(R-SIG-067) and a reader of a stale one. Dormant until the administrator allows project anchors. The installation has one anchor epoch and
one recomputation. A project's anchors, at most 32, are asked for every signature the project reaches, in that one pass. Each write that
changes the switch or the material of a project's anchor rolls back the batch in flight, at most a second of work, and a check of a new
signature that is about to write its verdict; both are judged again with the anchors read anew. What bounds it: the batch after one that was
rolled back holds the anchors, so it commits and the next write waits for it; a row judged once stands behind every older one, so no write
sends a waiting signature back; the API's limit on writes, which counts for each token and each signed-in user
([R-API-016](../spec/api-and-ui.md#r-api-016--rate-limits)); `signature.anchor.*` names the writer. A check holds the anchors last each time,
so each write within its own time has it judged once more.
What makes it real: an Owner who writes anchors in a loop while a large installation recomputes after a narrowing. What ends it: the switch
for project anchors.

### H-5214 · A trust anchor the replay suspended still stores what it held at the restore point

Component: the replay of an anchor's change ([R-SIG-041](../spec/signatures.md#r-sig-041--backups-restores-and-replicas),
[journal_anchor.go](../../internal/signatures/store/journal_anchor.go)). Subject: an installation after a restore whose journal holds a
change of an anchor that cannot be compared with the restored one: another subject value, other name patterns, another use, another Sigstore
identity or root, no certificate or key in common, material that does not read. Live with the replay. The anchor is switched off and listed
`suspended` with the journaled state, by a later run `already in effect` with a note; its material is the restored one, which can hold a certificate or key that was removed later. What
makes it real: the anchor is switched on again without comparing the two. The page marks the anchor until it is decided about. An anchor of the Helm values waits for nobody: the next
`quader migrate` stores it as declared and switches it on, so there an older values file makes it real.

### H-1187 · A holder of the signing key can make clients believe anything was received here

Component: the signing identity and the job `signing` (R-SIG-045, R-SIG-049). Subject: every consumer that trusts Quader's npm keys or its
attestations: pipelines that run `npm audit signatures`, clusters and pipelines that run `cosign verify-attestation` with Quader's identity.
Live from stage 2 in an installation with an identity. Whoever holds the private key (a worker process, a reader of the Secret of the Helm
values, a role that holds the key ring and the database for an uploaded key) signs any package name and integrity as served by a local
repository and any digest as received, from any kind of account, with a clean verdict. A taken-over worker also writes the
facts an honest attestation states, so even a correct key states false facts. What bounds it: the key is loaded by the worker alone; the
Helm way keeps it out of the database; an administrator retires a key believed taken, which takes it out of npm's keys at once. What makes it
real: a flaw that runs code in the worker (H-1166 is one way in) or read access to the Secret.

### H-1188 · An uploaded identity can be opened by every role that holds the key ring and the database

Component: the sealed key of an upload (R-SIG-047, Q-SIG-54). Subject: installations whose identity was uploaded in the admin area. Live from
stage 2 there; dormant with the Helm way. The key ring is mounted into every replica (`api`, `packages`, `worker`) and the restore Job
([ha-and-helm.md](../spec/ha-and-helm.md) R-HA-030), so a taken-over `api` or `packages` process can read `signing_identities.sealed_key`
and open it, although only the worker ever does in normal operation: the archtest of R-SIG-049 holds which packages import the code that
opens it, not what a taken-over process does with the key ring. A retired identity's sealed key is gone (Q-SIG-149), so the exposure covers
the pending, announced, current and previous uploads. What makes it real: code execution in a role that faces clients; the Helm way, whose
Secret only the worker pods mount, avoids it.

### H-1189 · The time and the facts of an attestation are Quader's own claim

Component: every attestation, without a log entry and without a timestamp (R-SIG-051, R-SIG-052, Q-SIG-63). Subject: auditors and consumers
who read `receivedAt` and `issuedAt`, and clusters whose verifier insists on a log or a timestamp. Live from stage 2. Nothing outside Quader
witnesses when an attestation was made: a holder of the key can make one today that claims a receipt of last year, and no log shows which
attestations exist. For the same reason a verifier that insists on such a witness refuses every attestation of Quader's: Sigstore's
policy-controller in its bundle mode turns the log off only with a timestamp authority (its validator's source, read 2026-11-21). cosign
with `--insecure-ignore-tlog` and `--insecure-ignore-sct`, and Kyverno's documented options, are the ways that work. What makes it real: an
audit that relies on the attestation's dates alone, or a cluster that runs such an engine; a private timestamp authority or a log of a
private Sigstore would give the time a witness.

### H-1190 · A copied attestation outlives what it says

Component: the receipt attestation's snapshots and its lifetime (R-SIG-051, R-SIG-053). Subject: consumers who keep or cache an attestation.
Live from stage 2. Quader replaces an attestation when the malware state changes and when the identity changes, and removes it with the item,
but a copy that someone saved keeps verifying until its certificate expires: "clean" for a blob found infected since, a vulnerability grade
from before new advisories, a receipt of an item deleted since. No verifier of Quader's attestations asks for revocation, and Quader publishes
none. What makes it real: a policy that verifies a stored attestation instead of fetching the current one from Quader.

### H-1191 · A restore carries the uploaded identity into whichever installation restores it

Component: backups of `signing_identities` (R-SIG-059, Q-SIG-74). Subject: installations with an uploaded identity whose backups are restored
elsewhere with the same key ring. Live from stage 2 there. The restored copy keeps the installation's ID and opens the sealed key, so a copy
restored for a test signs npm packages and attestations as production until an administrator removes the identity. What makes it real: a
restore into a test cluster that reuses production's key ring.

### H-1192 · The signing key is in memory and in a Secret or the database, not in hardware

Component: the signing identity (R-SIG-045, Q-SIG-73). Subject: the key. Live from stage 2. The key lives in the worker's memory and either in
a Kubernetes Secret or sealed in PostgreSQL; a copy can be taken by whoever reads one of them, and nothing shows that it was. No PKCS#11 device
and no cloud key store is supported. What makes it real: an operator's policy that requires signing keys in hardware, as the CA/Browser Forum does
for publicly trusted code-signing certificates.

### H-1193 · `cosign verify` with Quader's identity accepts Quader's receipt as a signature of the image

Component: the OCI attestation referrer (R-SIG-054). Subject: whoever runs `cosign verify` (signatures, not attestations) with
`--certificate-identity` set to Quader's. Live from stage 2. cosign 3.1.4 takes every bundle among the referrers as a candidate and accepts a
DSSE bundle whose statement names the image (read in its source on 2026-11-21), so Quader's receipt passes as "signed by Quader". It says
received, not made; a policy that reads it as the publisher's signature trusts the wrong fact. What makes it real: a policy written with
Quader's identity in `cosign verify` instead of `cosign verify-attestation` with the receipt's type.

### H-1194 · A gate that accepts any anchor passes what any identity of the public Sigstore signed

Component: the gate with `anchors: []` (R-SIG-061, R-SIG-062, Q-SIG-76) and the shipped anchor `sigstore-public`, whose identity pattern
takes every issuer and identity (R-SIG-017). Subject: repositories whose gate accepts any anchor. Live where a gate is on; dormant where the
administrator switched `sigstore-public` off or the repository chose anchors. Anyone can sign keyless with the public Sigstore with an
e-mail account or a CI job of a public forge, and an npm package published from such a job carries a provenance that verifies against it, so
a writer of a gated local repository, or an upstream of a gated remote, passes the gate with a signature of an identity of its own. The
setting says so beside the choice, and the details name the identity. What makes it real: a gate switched on with the default choice in the
belief that it accepts only the installation's own signers. npm and PyPI narrow it: npm holds a provenance to the repository its version
names, PyPI an attestation to the publisher its index names, and a signature of another identity is `invalid` (R-SIG-080, R-SIG-084); a
remote's npm version that names no repository is held to nothing. Every other format's gate passes any public identity. Accepted: the
setting says so (Q-SIG-76).

### H-1195 · Under any anchor, a project Owner's own anchor passes the gate of its project's repositories

Component: project anchors in the gate's scope (R-SIG-019, R-SIG-061, Q-SIG-93). Subject: gated repositories of a project whose gate accepts
any anchor. Dormant until the administrator allows project anchors. An Owner, or whoever takes over an Owner's account, adds a key of its
choice as a project anchor and signs what it publishes, and the project's gates that accept any anchor pass it: the Owner cannot switch a gate
off, but this has the same effect for the Owner's own uploads. A gate whose anchors were chosen takes neither a new signer's anchor of the
project nor, for an anchor of the installation, the time a project's timestamping authority proves: there the installation's own judgement
of the signature decides (R-SIG-062). Adding an anchor to the list is a weakening the Owner may not make. What makes it real: an administrator's gate on a project's repository with the default
choice while project anchors are allowed.

### H-1196 · An image's gate guards its manifests: a blob fetched by its digest passes

Component: OCI's classification (R-SIG-063, Q-SIG-82). Subject: gated OCI repositories. Live where a gate is on. The gate judges
manifests by tag and by digest; layers, configs and the content of an attachment are blobs and pass, as at the vulnerability block
([image-scanning.md](image-scanning.md#where-the-block-of-an-image-holds)). A client that knows the digest of a layer
of an unsigned image, or pulls the layer of an SBOM or signature artifact with a tool such as `oras`, gets the bytes; no image runtime runs an
image without its manifest. What makes it real: a consumer that fetches blobs by digest from a list it got elsewhere.

The manifest itself passes unsigned only as an attachment, recognised by what it holds: every layer of a type of R-SIG-023 and, under an
image's config, no layer that begins as an archive. Quader reads those layers before the manifest passes; until it has, the gate judges the
manifest ([Q-SIG-96210](../spec/signatures.md#q-sig-96210--under-an-images-config-the-bytes-of-the-layers-tell-an-attachment)).

### H-1197 · A file read as a signature passes the gate as an attachment

Component: `GateSignatureFile` (R-SIG-063), set by the `Gate` of generic, npm, PyPI, Maven, Helm, Terraform and RubyGems. Subject:
gated repositories of those formats. Live where a gate is on. A file named like a signature of the file beside it (generic's `.asc`,
`.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig`; Maven's `.asc`; Helm's `.prov`; a Terraform provider's `_SHA256SUMS.sig`), npm's
provenance bundle, a PyPI file's `.provenance` and a gem's `.attestations.json` (one attestation of it read is enough) pass once the verifier read them as a signature of a file the repository holds: `valid`, or `no_key` (read whole, its key not known here), so that a client
verifies with a key Quader does not hold. Neither the name nor the first bytes decide; until 2026-11-30 the detector's guess did, and any file
of up to 256 KiB named `.cose.sig` passed (the security read before the beta). What remains is what a well-formed signature carries that its
writer chooses without a key: an OpenPGP packet's notations, a bundle's fields, the 64 to 1,024 bytes of a raw `.sig` no known key verifies.
What makes it real: a writer who hides a payload in a signature file and a consumer that fetches and runs it.

### H-1198 · Switching the signature checks off lifts every repository's gate

Component: `signatures.enabled` (R-SIG-040, R-SIG-064). Subject: every gated repository. Live. The operator's
configuration switches detection and checks off, and with them every gate, as `malware.enabled: false` lifts the malware gate; the
repositories' settings stay stored and apply again when the checks are switched on. No repository writer is asked; the repository's section
says that the setting does not apply. What makes it real: an operator who switches the checks off to spare the worker while teams rely on
their gates.

### H-1223 · A release keeps passing an artifact after its signer is blocked

Component: `signature_releases` (R-SIG-070, Q-SIG-88). Subject: gated repositories with releases. A release passes its artifact in its
repository whatever the signatures say, and a block withdraws none by itself: a release by hand holds until it is withdrawn. Closed by
[Q-SIG-424](../spec/signatures.md#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself): the block's impact lists every artifact of the signer a release keeps serving, also one released while the signer was
unknown, with the release's reason, who and when; its dialog offers **Withdraw these releases**, not chosen, which withdraws exactly those
in the block's transaction, each journaled with the block as its cause; the security dashboard lists every release with a filter by signer
for the review afterwards. What remains is the choice: left unchosen, the releases keep serving the blocked signer's artifacts until someone
withdraws them.

### H-1225 · The impact of a block of an identity is a lower bound beyond the preview limit

Component: the impact count (R-SIG-071, Q-SIG-202). Subject: an administrator who blocks a Sigstore identity pattern in an installation with
many keyless signatures. Live since package 2 of stage 3. A block of a key reads its candidates through the index of key IDs; a block of an
identity has no index to read through and reads at most `signatures.gate.preview_limit` signatures that carry an identity, in no order, and
matches the pattern itself. Beyond the bound the answer says `complete: false` and its counts are lower bounds; the block itself refuses
every match at once. What makes it real: more than 100,000 keyless signatures of publishers and builds attached in gated repositories.

### H-1229 · A holder of the write right pulls unverified images of a gated OCI repository

Component: the writer's read of R-SIG-064 ([Q-SIG-211](../spec/signatures.md#q-sig-211--a-writer-of-the-repository-reads-through-the-gate-where-the-formats-signing-tools-read-the-artifact)).
Subject: gated OCI repositories and every credential with `deploy` on them, a CI token included. Live since the repair of 2026-11-21. So
that `cosign sign` and `notation sign` can read an image pushed while the gate is on, a principal that may write to the repository reads its
manifests through the signature gate, by tag and by digest; the same credential therefore pulls and runs an unsigned image, where a
consumer with the read right alone is refused. The malware gate and the vulnerability block still decide; other formats are not affected,
because their signatures are made before the upload. The owner kept the read on 2026-11-22 with a trace: each such read is audited as
`signature.download_by_writer` (outcome `warning`, the caller, the repository, the artifact in its client's words and the reason a reader is
refused for, once a minute per repository, path, caller and client address on each replica,
[Q-SIG-240](../spec/signatures.md#q-sig-240--a-writers-head-and-get-of-one-manifest-within-a-minute-are-one-event)) and counted in
`quader_signatures_downloads_by_writer_total`. A writer's `HEAD` passes the same way and is neither audited nor counted
([Q-SIG-422](../spec/signatures.md#q-sig-422--a-writers-head-through-the-gate-is-not-a-read-it-is-served-and-neither-counted-nor-written)):
it answers the manifest's digest, size and media type, none of its content, and a push asks it for every manifest it puts. What remains open is the read itself: the trace tells who pulled an unverified image, it does
not stop the pull, and an event the full buffer drops is in the log stream only (R-OPS-015). What makes it real: a deploy token used also to
pull into a cluster, or a CI job that pushes and runs images with one credential.

### H-1210 · An imported signing key passes through the administrator's browser

Component: **Import key and certificate** of the section **Signing identity** (R-SIG-047, R-SIG-056, Q-SIG-174). Subject: installations
whose identity is imported in the admin area instead of made by Quader's key request. Live from the section's landing whenever the import is
used; dormant with the key request and with the Helm values, where the key never reaches a browser. The dialog sends the PEM key and its
passphrase once and clears both fields after any answer, and no draft keeps them, but the pasted key lives in the page's memory until it is
collected, in the clipboard until it is replaced, and in reach of every browser extension that may read the page; a password manager may
offer the passphrase to be saved (the field is `autocomplete="off"`, which not every manager honours). The Debian import has the same
([H-765](repository-signing-keys.md#h-765--an-imported-secret-key-passes-through-the-operators-browser)). What makes it real: an administrator's browser
or machine that is not trusted with the installation's signing key; `POST /api/v1/signing/identity/import` from `curl` with the key read
from a file keeps it out of a browser.

### H-1215 · A remote's and a virtual's images carry Quader's attestation only through the API

Component: the placement of an image's attestation (R-SIG-054, Q-SIG-183). Subject: clusters and pipelines that look for Quader's receipt
among the referrers of an image pulled through a remote repository, or addressed through a virtual repository whose member that holds it is
a remote. Live since package 3 of stage 2. Quader writes its referrer only into a local repository; an image a remote cached gets its
attestation through `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/attestation` alone, so `cosign verify-attestation` against the
remote's address and an admission controller that reads the referrers find none and refuse the image if their policy demands Quader's
receipt. Nothing is hidden by it: no publisher's signature is shadowed, and the attestation exists. What makes it real: a policy that demands
Quader's receipt for every image, and images pulled through remotes. On an endpoint with exposure rules an image
read through a virtual repository carries it only where a rule of the endpoint is on the local member that holds it (R-SIG-054); without
one, a policy that demands the receipt refuses the image there.

### H-1216 · A retired identity's referrer stays among an image's referrers until the job made it again

Component: the retirement of an identity (R-SIG-048, Q-SIG-191). Subject: verifiers of a local image's attestation after an administrator
retired the identity that made it, for a key believed taken. Live since package 3 of stage 2. The route stops serving the retired identity's
attestations at once and the retirement writes each of them as work at priority 2 (an image in the trash gets it at its restore, at
priority 1, [Q-SIG-507](../spec/signatures.md#q-sig-507--a-restore-and-a-copy-write-their-signing-work-at-once)), but the referrer of an
image stays in the registry until the job replaces it, minutes for a backlog of thousands; a verifier that still trusts the retired
identity's chain (an old trusted root, a CA anchor of your own) verifies it meanwhile. The certificate's chain is the trust a verifier holds, not Quader's list. What makes it real: a
retirement of a key that was taken, a large backlog, and verifiers that do not refresh the trusted root.

*Kept on 2026-12-02 by the development agent (decision #46):* the referrer stays until the job replaces it. Whoever holds the retired key
can sign anything elsewhere, so removing Quader's referrer first buys nothing against them, while it would leave images without a receipt
and break admission policies meanwhile (the owner's rule D11: internal processes must not fail). The remedy for a taken key is the
verifier's trusted root.

### H-1233 · A timestamp of a Sigstore bundle or a Notation signature whose authority names its signer by its key is not read

Component: the RFC 3161 timestamps of the schemes `sigstore-bundle` and `cosign-legacy` (sigstore-go with digitorus/timestamp, and
Quader's reading of a bundle's timestamp in [proofs.go](../../internal/signatures/scheme/sigstore/proofs.go) on digitorus/pkcs7) and of
`notation-jws` and `notation-cose` (tspclient-go). Subject: a signature whose timestamp authority writes its `SignerInfo` as version 3, the
signer named by `subjectKeyIdentifier` (RFC 5652, section 5.3). Dormant: all three libraries read a signer named by issuer and serial
number only, the form of NuGet's own blind spot until
[Q-SIG-216](../spec/signatures.md#q-sig-216--quader-reads-nugets-cms-itself-and-a-signer-named-by-its-key) repaired it for NuGet. Such a
bundle reads `malformed` ("an RFC 3161 timestamp of the bundle does not parse") and such a Notation signature does not verify. It stays
dormant as long as the writing tools share the readers: cosign parses an authority's answer with digitorus/timestamp and Notation with
tspclient-go before either writes the signature (read from what each tool depends on, not run here); the authorities seen on 2026-11-21
(DigiCert's tokens in nuget.org's packages) name their signer by issuer and serial number. What makes it real: a timestamp
authority that answers in the other form and a signing tool that does not check the answer with one of these libraries. Repairing only
Quader's own reading in `proofs.go` would turn such a signature from unreadable into `timestamp_invalid` wherever a root knows the authority,
because sigstore-go's verification still refuses it.

### H-2886 · With a key other than P-256, local npm packages carry no registry signature

Component: npm's registry signatures (R-SIG-050) under an identity whose key is ECDSA P-384 ([Q-SIG-53](../spec/signatures.md#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)).
Subject: the packages of local npm repositories, and the pipelines that run `npm audit signatures` against them. Live in an installation
whose current identity's key is not P-256: a key request that chose another type, an import, or the Helm values with such a key. npm's
client takes `ecdsa-sha2-nistp256` registry keys alone, so Quader lists no key and serves no npm signature while such an identity is current,
also none of a previous P-256 identity; its attestations are made as with P-256. A local repository then reads as a registry without keys,
and `npm audit signatures` does not count its packages: nothing tells a client that a package went through Quader unchanged. Through a
virtual repository with a remote of a registry with keys, those keys make npm report the local packages as missing, exit 1
([R-SIG-050](../spec/signatures.md#r-sig-050--npm-registry-signatures-of-local-packages-and-the-keys-endpoint)).
The identity page and the key request say that npm packages are not signed with such a key. What makes it real: a CA whose code-signing
profile issues P-384 only, and a consumer that relies on npm's registry signatures; a P-256 certificate of that CA, or the
receipt attestation checked with cosign, is what remains.

### H-3311 · A PyPI upload's attestations are parsed in the replica that takes the upload

Component: the upload's check (R-SIG-081, [Q-SIG-452](../spec/signatures.md#q-sig-452--an-uploads-attestations-are-checked-in-the-replica-that-serves-the-upload-while-it-waits)).
Subject: the `packages` replicas, which hold the installation's database and object-store credentials, and whoever may upload to a PyPI
repository with a CI job's token. Live since PY-10: PyPI's upload calls the check ([formats/pypi.md](../spec/formats/pypi.md) R-PYPI-026). An attestation object (JSON, a DER certificate, a DSSE envelope and a
transparency entry) is parsed by sigstore-go and the standard library in that replica, as the worker parses every signature container
([H-1166](#h-1166--the-worker-reads-hostile-signature-containers-in-a-process-that-holds-secrets)): the bounds of R-SIG-013, 8 objects of
together 256 KiB, a deadline of 5 s and a recovered panic hold the input, and the libraries are memory-safe Go. Only the upload of an authenticated
GitHub or GitLab CI job reaches the parser; every other upload's attestations are refused unread (R-SIG-082). What makes it real: a defect in a verifier library that a crafted object of a few kilobytes
triggers, sent by a CI job that may upload to a repository.

### H-3313 · A local npm version whose provenance names another repository is still offered to npm

Component: npm's attestations endpoint of a local repository (R-SIG-028, R-SIG-084,
[Q-SIG-455](../spec/signatures.md#q-sig-455--npms-provenance-is-held-to-the-packages-repository-and-what-npms-clients-get-does-not-change)).
Subject: consumers of a local npm repository that run `npm audit signatures`. Live: such a version reads **Invalid signature** in Quader,
alarms and is refused by a gate, but the endpoint keeps offering the bundle, and the document names it (since PY-20), while the public root
verifies it (the job's `publicRoot` record), because npm's client checks the bundle and its subject and not the repository [I], and so counts it as a verified attestation.
A block of its signer ends both: the endpoint at its next answer, the document with the revision the trust step the block wakes raises
(Q-SIG-103, revised on 2026-12-13).
registry.npmjs.org refuses such a publish [V-doc]. What makes it real: a CI job that publishes a package of another repository's
name with a provenance of its own workflow, to a repository without a gate, consumed by a pipeline that trusts `npm audit signatures` alone.

### H-4114 · An RPM package of rpm before 4.14 has no signature Quader verifies

Component: the OpenPGP check of an RPM package's header ([formats/rpm.md](../spec/formats/rpm.md) R-RPM-030,
[Q-RPM-52](../spec/formats/rpm.md#q-rpm-52--the-header-and-payload-signatures-of-rpm-before-414-are-not-read)). Subject: packages built
by rpm before 4.14, Enterprise Linux 7 and older, in a repository with a signature gate. Live: their header names no payload digest, so
their header signature is `unsupported`, `version_unsupported`, and their signature of the header and the payload (`PGP`, `GPG`) is not
read; the gate refuses them although rpm verifies them. What makes it real: a repository that keeps packages of Enterprise Linux 7 or a
vendor's old build behind a gate.

### H-4115 · rpm.signatureKey names the key a package claims, not the key that verified it

Component: the property `rpm.signatureKey` (R-RPM-030,
[Q-RPM-53](../spec/formats/rpm.md#q-rpm-53--rpmsignaturekey-names-the-fingerprints-the-signatures-claim)). Subject: a search, a
cleanup rule or a script that selects packages by the property. Live: the fingerprint, or the key ID of a packet that names none
([Q-RPM-90](../spec/formats/rpm.md#q-rpm-90--a-signature-that-names-no-fingerprint-is-named-by-its-key-id)), is read from the signature packets at the
upload without a key, so a package whose signature names a vendor's key and does not verify carries the vendor's fingerprint as well. The
signature's verdict and the gate are the check of who signed. What makes it real: a selection by `rpm.signatureKey` that is taken as proof
of the signer.

### H-4173 · AlmaLinux 8's packages built before 2024 carry a signature no shipped key verifies

Component: the OpenPGP check of an RPM package (R-SIG-006, Q-SIG-510) and the shipped anchor `almalinux-keys`
([Q-SIG-516](../spec/signatures.md#q-sig-516--the-rpm-presets-release-keys-are-shipped-as-anchors)). Subject: packages of the preset
`almalinux` behind a signature gate. Live: AlmaLinux 8 still serves packages signed before 2024 with the subkey of its earlier key, which
expired on 2024-01-12 and which neither the anchor nor `rpm.upstreamKeys` holds (`no_key`). The gate refuses them although dnf installs
them. Every package built before 2024-01-12 carries it, builds that release 8 still serves among them. **Accept signatures
of expired keys** does not change this: it is about the upstream's index, not a package's signature. What makes it real: a gate on a
remote of the preset, or on a virtual over one. CentOS Stream 9's packages, which sign in version 3 packets, verify by
[formats/rpm.md](../spec/formats/rpm.md#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key) Q-RPM-89.

### H-5121 · A Sigstore identity anchor knows an RSA certificate of the three usual sizes only

Component: the judgement of a Sigstore identity ([judge.go](../../internal/signatures/scheme/sigstore/judge.go) `Judge`, [Q-SIG-14380](../spec/signatures.md#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known)).
Subject: a keyless signature whose certificate holds an RSA key of another size than 2048, 3072 or 4096 bits. Dormant: no signer or
authority that makes such a certificate is known. The signature reads `valid` and stays **Signed · signer not trusted** under a Sigstore
identity, because the library that judges the identity takes these three sizes alone; a gate refuses it. A CA certificate as the anchor
knows it. What makes it real: a private Sigstore whose authority certifies such keys.
