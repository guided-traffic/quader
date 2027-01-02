# Signatures on artifacts

Stage 1 of [signatures.md](../spec/signatures.md) (R-SIG-001 to R-SIG-043, [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact)
to [ADR-228](../decisions.md#adr-228--the-format-contract-declares-every-formats-signatures-and-a-signature-is-never-a-version)) is
built in four packages. This page is the contract between them: what the first package built, the types and the store API the next
ones build on, and what each format's detector hands over. The security perspective is
[security/artifact-signatures.md](../security/artifact-signatures.md).

## What has to be in your head first

- **Detect, read, verify are three steps in two places.** Detection runs in the transaction that stores the content (the commit of an
  item, the fill of a remote's document) and only names candidates; the read, the integrity check and the trust step run later in the
  worker's job (package 2).
- **A detector is pure.** `formats.SignatureAdapter.Detect` reads the bytes it is handed, bounded, and runs no SQL. What it cannot know
  (the blob of a file beside the signature, the tarball of a bundle) it names by a path of the event's repository; the core resolves it
  there and nowhere else, and drops a candidate whose path holds nothing (Q-SIG-47). The other side's commit names it again.
- **One row per fact.** An object once per its own SHA-256, a signature once per (object, part, subject, subject name), an attachment
  per (repository, signature, location). The verdict follows the bytes; what a reader sees is the attachments of the repositories it
  reads (R-SIG-003, R-SIG-004).
- **A batch replaces.** Recording a commit or a stored document removes the attachments its carrier item (or stored document) and the
  locations it names had and does not make again: a replaced file, a moved tag, a refilled document leave nothing stale.
- **A detector never fails a commit.** Its error is logged (`signatures: the detector could not read the stored content`) and the
  content is stored without candidates. A store error rolls the commit back, as every hook's does.

## Package 1 (built)

| What | Where |
|---|---|
| The contract: `Format.Signatures()`, `SignatureAdapter`, `SignatureDeclaration`, `SignatureKind`, `SignatureCandidate`, `SignatureLocator`, `SignatureEvent`, `SignatureContent`, the roles, schemes, sources and locators, `NoSignatures`; `ContractVersion` 8; `Register` refuses a format without a declaration | [internal/formats/signatures.go](../../internal/formats/signatures.go), [formats.go](../../internal/formats/formats.go) `checkSignatures` |
| Kit check 18, `Fixture.Signatures`, `formattest.ContentOf`, `Host.StoredVersions`, `Host.SignatureEventOf`; the test format's kind and its defects `SignatureVersion`, `NoSignatureDeclaration` | [checks_signatures.go](../../internal/formats/formattest/checks_signatures.go), [testformat/signatures.go](../../internal/formats/formattest/testformat/signatures.go) |
| The declaration and the detector of each format | `internal/formats/<id>/signatures.go` (below) |
| The bounded walk over OpenPGP packet headers (dearmor, count signature packets) a detector uses | [untrusted/openpgp.go](../../internal/formats/untrusted/openpgp.go) |
| The vocabulary: states, reasons, priorities, `Batch`, `Candidate`, `Object`, `Origin`, `Signature`, `Attachment`, `Result` | [internal/signatures/signatures.go](../../internal/signatures/signatures.go) |
| The store | [internal/signatures/store/store.go](../../internal/signatures/store/store.go), [queries/signatures.sql](../../internal/meta/postgres/queries/signatures.sql), migration 00092 ([database.md](database.md#signatures-on-artifacts-00092)) |
| The hooks: the item store's commit (`items.CommitEvent.Content` and `.By`), the remote's stored document (`proxy.DocumentHook`), and the format host that turns candidates into a batch | [formathost/signatures.go](../../internal/formathost/signatures.go), [formathost/hooks.go](../../internal/formathost/hooks.go) `signaturesOf`, [items/content.go](../../internal/items/content.go), [proxy/metadata.go](../../internal/proxy/metadata.go) `fillLink` |
| OCI's attachment tags get no version row (R-SIG-024, Q-SIG-32) | [oci/hooks.go](../../internal/formats/oci/hooks.go) `commitTagItem`, `oci.IsAttachmentTag` |
| The wiring: the store is the format host's `Deps.Signatures` on every role that has the database | [app/wire_formats.go](../../internal/app/wire_formats.go) |

### The commit hook

`formathost.Hooks.OnCommit` runs the format's `OnCommit` and then `signaturesOf`: for an item a client uploaded it records the origin
(`artifact_origins`: the actor's kind and name and the credential's ID as the audit row has them; the store copies the claims of the
credential's CI issuance record in the same statement, never `user_email`; Q-SIG-40, Q-SIG-52); for every item that is not `Generated`
it asks the detector and records the batch; for every item it makes due the signatures that waited for this content (`BlobArrived`, priority
2): as their subject (`pending` with reason `subject_missing`), or, with their attempts anew, whose check could not run or failed without
it, as their object (an OCI chart's provenance layer, R-OCI-060) or as a blob their object is read with (an OCI signature manifest's layer:
the format's optional `formats.SignatureCarriers` names the manifests of the image name that name the blob, Q-SIG-474). A missing layer is
`scheme.ErrTransient` in the schemes that read one (`pki.Layer` for Notation, `blob` of the Sigstore scheme's `fromManifest`); a missing
object (a manifest a referrers tag lists, a chart's provenance layer) is told by the job before any scheme reads (`Check.ObjectStored`,
`waitsForObject`, Q-SIG-496). A remote's
metadata document is no item: the
proxy's fill calls `proxy.DocumentHook.DocumentStored` in the fill's transaction after the entry took the document (not when the stored
one was kept), and the format host's adapter does the same with `Item.ID` 0 and the document's path as the carrier.

The content a detector reads (`formats.SignatureContent`, implemented by `items.Content`) is the spool of the commit when it has one, and
the object store (whole or ranged reads) for a link of content that is stored already. `Bytes(max)` refuses a content above `max`
without reading.

### Check 18

A format adds a `SignatureCase` per kind it declares: the kind's name, the path the sample is stored at, and either `Commit` (the sample
stored through the in-memory host as a client or a fill stores it; the kit builds the event from the stored item) or `Body` (a remote's
stored document). `Want` lists the candidates `Detect` must name; the kit compares source, location, part, role, subject (or subject
path, subject name), the object's path, blob and locator (its own SHA-256 and its bytes where the case sets them) and the signed content.
The roles of the declaration are held to the format's row of R-SIG-002 by `TestR_SIG_002_EveryFormatDeclaresItsRowOfTheSpecification`
([internal/formats/all](../../internal/formats/all/signatures_test.go)), which reads the specification's table: a new format adds its
row there and its cases here, a constant cost of milliseconds.

## Package 3 (built)

The formats' wire behaviour, R-SIG-023 to R-SIG-033; the decisions are Q-SIG-97 to Q-SIG-108 of the specification.

| What | Where |
|---|---|
| OCI: an attachment follows its image (delete, eviction), the background fetch and the mirror's, the version's `attestations`, the image scanning's selection | [oci.md](oci.md#signatures-on-the-wire-signaturesmd-r-sig-023-to-r-sig-027) |
| npm: the keys and the attestations endpoints of every class, `dist.attestations.url`, the background fetch of attestations and keys | [npm.md](npm.md#signatures-signaturesmd-r-sig-028) |
| Ansible Galaxy: the signatures a client posts for a local version (`addAnsibleVersionSignature`, `removeAnsibleVersionSignature`) | [ansible.md](ansible.md#signatures-a-client-posts-signaturesmd-r-sig-031) |
| Debian: the releases that cover a package (`formats.SignatureCoverage`) | [deb.md](deb.md#coverage-of-a-package-by-a-signed-release-signaturesmd-r-sig-030) |
| NuGet: no `RepositorySignatures` resource | [nuget.md](nuget.md#signatures-signaturesmd-r-sig-029) |
| PyPI: the background fetch of a remote file's `<file>.provenance` (R-PYPI-029) | [signatures_fetch.go](../../internal/formats/pypi/signatures_fetch.go), [pypi.md](pypi.md) |
| Terraform: a remote's provider zip covered by the upstream's signed `SHA256SUMS` (`formats.SignatureCoverage`, Q-SIG-499) | [signatures.go](../../internal/formats/terraform/signatures.go), [terraform.md](terraform.md) |
| The background fetch: the queue, the job `signature-fetch` (queue `index`, coalescing per target), the state `signature_fetches`, the budget per remote on the worker | [internal/signatures/fetch](../../internal/signatures/fetch/fetch.go), [wire_signature_fetch.go](../../internal/app/wire_signature_fetch.go), migrations 00096 and 00419 ([database.md](database.md#the-formats-wire-behaviour-of-the-signatures-00096)) |
| The `HEAD` of a pass's and a run's upstream | [mirror.md](mirror.md#signatures-in-a-pass-signaturesmd-r-sig-025) |
| The contract: `formats.SignatureFetcher` (`RemoteCaps.Signatures`), `formats.SignatureCoverage`, `Host.Signatures()` with `formats.SignatureVerdicts`, the kit's `SignatureCase.RemoveSubject` | [formats.md](formats.md#signatures-on-the-wire), [signatures.go](../../internal/formats/signatures.go) |
| The keyless facts of an OpenPGP signature packet (issuer fingerprint, or the key ID where it names none, Q-RPM-90; hash prefix) | [untrusted/openpgp.go](../../internal/formats/untrusted/openpgp.go) `OpenPGPSignatureFacts`, `MatchesHashPrefix` |
| The store's `Detach`: an attachment a client posted and removed | [store.go](../../internal/signatures/store/store.go) |

### Where packages 2 and 3 meet

- **`Host.Signatures()`** answers `formats.NoSignatureVerdicts` until package 2 sets `formathost.Options.Verdicts` to its trust step (wired,
  below): a
  local npm provenance bundle is served to npm only when `PublicProvenance` vouches for it (valid, trusted by a shipped public anchor in the
  installation's scope, or held to another repository after the public root verified it, R-SIG-084).
- **The fetch's knobs** take the configuration of R-SIG-040 (wired, below): `fetch.Options.RefreshAfter`,
  `fetch.HandlerOptions.RequestsPerHour`, and the format's bounds through `fetch.HandlerOptions.RunContext` (ADR-233). The job reads the
  repository member `signatures.fetch` from the repository document (default true), which a remote repository now accepts (Q-SIG-108).
- **The fetch state for stage 3's gate** (Q-SIG-106): `signature_fetches` keeps per target `queued_at` (due or running), `fetched_at` (asked
  to the end, found or not), `attempts` and `failed_at` (`SignatureFetchFailed`, written by the handler; the last attempt marks it failed),
  and the item's digest in `subject_sha256`. The gate's builder adds the raise of a waiting job's priority and the signal after a run.
- **The audit events of a posted Ansible signature** (`ansible.signature.added`, `ansible.signature.removed`) are the format's
  (`internal/audit/events_ansible.go`, Q-SIG-107); R-SIG-039's events stay package 2's.
- **The counter** `quader_signatures_remote_requests_total` of R-SIG-039: `fetch.HandlerOptions.Observe` is told every request of a run
  with the format and `ok` or `error`; package 2 registers the metric and wires the observer (wired, below).
- **Who wakes the job `signature-verify`:** what the fetch stores passes through the commit hook and `proxy.DocumentHook`, so
  `store.Options.Wake` wakes it as for a client's fill; the posted Ansible signature records through `store.Record` with priority 0.
- **A document stored before its file** (Q-SIG-460): the run's upstream (`limited`) reads every document through `DetectedDocument` of
  the background upstream, which detects again one the read did not store (`proxy.CacheStatus.Stored` false), and with
  `signatures.fetch: false` through `DetectStored` with no request. A format's fetch needs nothing for it: it reads its document with
  `u.Document`.
- **Debian's coverage** is asked by the API of R-SIG-034 through `formats.CapabilitiesFor(id).SignatureCoverage` (wired, below).
## Package 2 (built)

Verification, trust, anchors, the jobs, the API, events and metrics (R-SIG-005 to R-SIG-021, R-SIG-034, R-SIG-039 to R-SIG-041).

| What | Where |
|---|---|
| The contract between the job and the verifiers: `Input` (the row, the object, the subject with its SHA-512 and size, the signed content, the keys, the trust roots, the bounds, a blob reader), `Output` (the `Result`, the evidence, the number of parts), `Evidence` (what the trust step judges: chain, timestamps, a Sigstore bundle with its artifact digest, a keyless scheme's signature, with the payload of cosign's older layout for an Ed25519 one, `KeyEvidence.Signed`, and whether a key its hint names was asked and did not make it, `KeyEvidence.Refuted`), `ErrTransient`, `ErrBlobMissing` | [scheme/scheme.go](../../internal/signatures/scheme/scheme.go) |
| The dispatch by scheme with the object bound, the check's deadline, which its waits for room in memory move on (`workmem.Waited`), and the recovery of a panic; `held`, which refuses a result the row cannot hold (Q-SIG-540), so a scheme needs no rule of its own for foreign text | [scheme/all](../../internal/signatures/scheme/all/all.go), [held.go](../../internal/signatures/scheme/all/held.go) |
| `sigstore-bundle` and `cosign-legacy` (sigstore-go; the older layout converted to a bundle of version 0.1), the signature step with the hashes a key may be used with ([verifier.go](../../internal/signatures/scheme/sigstore/verifier.go), Q-SIG-8750), which asks the keys a hint names first and then every other one (`checkKeySignature`) and answers `no_key` with `Refuted` where a named key refuted and none verifies, so that the trust step decides (Q-SIG-95520), `HintNames` (the one rule by which a hint names a key) and `SignedBytes` (what an Ed25519 key signed, from the evidence), both used by the trust step too (Q-SIG-14380), `LoadRoot` and `Judge` for an identity anchor (its trust root says which proofs a bundle needs, Q-SIG-620) | [scheme/sigstore](../../internal/signatures/scheme/sigstore/sigstore.go) |
| `pep740` (a PEP 740 attestation object converted to a bundle of version 0.3, its statement's one subject by the parsed file name) and the publisher statement, the integrity check's last step (R-SIG-080) | [pep740.go](../../internal/signatures/scheme/sigstore/pep740.go), [publisher.go](../../internal/signatures/scheme/sigstore/publisher.go) |
| The virtual Sigstore of the tests: a Fulcio authority of its own and sigstore-go's virtual log, issuing a CI job's certificate, signing PEP 740 attestations, provenance objects and bundles of version 0.3, and its trusted root; `go run ./internal/tools/sigstorefixtures` writes with it the fixtures an integration area commits, so the area imports no Sigstore package | [sigstoretest](../../internal/signatures/scheme/sigstore/sigstoretest/sigstoretest.go), [internal/tools/sigstorefixtures](../../internal/tools/sigstorefixtures/main.go) |
| `notation-jws`, `notation-cose` (notation-core-go, tspclient-go) | [scheme/notation](../../internal/signatures/scheme/notation/notation.go); the signed end date is read here and judged by the SQL function `signature_expired` in every statement that reads a verdict (Q-SIG-28240) |
| `nuget-cms`: the CMS (its own reader on `encoding/asn1`, a signer named by issuer and serial number or by its key, Q-SIG-216), the content type and its attribute (Q-SIG-1252), the countersignatures, the timestamps, the unsigned-package hash; the real tools' signatures of the measurement in `testdata/` | [scheme/nugetcms](../../internal/signatures/scheme/nugetcms/nugetcms.go) |
| `openpgp`: the committed digest, `VerifyDigest` for a key added later, the cleartext of an inline signature, which is the object's own message (Q-SIG-1251), Ansible's chain to every file, an RPM header, an R package's `SHA256` with every file held to it and its hidden files named (`r-sha256`, Q-CRAN-61, Q-CRAN-5270); packets of versions 3, 4 and 6 read through `internal/openpgp` (Q-RPM-89), none with a critical notation (Q-SIG-1250) | [scheme/openpgp](../../internal/signatures/scheme/openpgp/openpgp.go) |
| `npm-registry`, `public-key`, and `Verify` of a stored digest | [scheme/rawkey](../../internal/signatures/scheme/rawkey/rawkey.go) |
| `apk-rsa`: a v2 apk package's `.SIGN.RSA*` member over its control member, the data member held to `datahash`, SHA-1, SHA-256 or SHA-512 by the member's type (Q-SIG-512); the evidence a `public-key` digest, so a key added later verifies it | [scheme/apkrsa](../../internal/signatures/scheme/apkrsa/apkrsa.go) |
| `gem-x509`: a `.gem`'s `<entry>.sig` signatures by the key of the last certificate of its `cert_chain`, each over the SHA-256 of its entry's SHA-256, `metadata.gz` and `data.tar.gz` required; what the key made over SHA-1 of the SHA-1 is found by a second try and is `weak_algorithm` (Q-GEMS-68); the evidence a `public-key` digest of `data.tar.gz.sig`, so a public-key anchor of the signer judges it ([formats/rubygems.md](../spec/formats/rubygems.md) Q-GEMS-27) | [scheme/gemx509](../../internal/signatures/scheme/gemx509/gemx509.go) |
| `openvsx-ed25519`: Open VSX's Ed25519 signature of a whole `.vsix`, every known Ed25519 key a `sigzip.Verifier` while the `.vsix` streams once; the key a vsx remote stored for the version an upstream's key; no evidence, as pure Ed25519 keeps no digest ([formats/vsx.md](../spec/formats/vsx.md) Q-VSX-66) | [scheme/openvsx](../../internal/signatures/scheme/openvsx/openvsx.go) |
| A Conan package signing plugin's file: never verified, `unsupported` (`scheme_unknown`) under the scheme name `<method> (<provider>)`, `malformed` for JSON Conan does not read ([formats/conan.md](../spec/formats/conan.md) R-CONAN-029) | [scheme/conanplugin](../../internal/signatures/scheme/conanplugin/conanplugin.go), its reader [pkgsign](../../internal/formats/conan/pkgsign/pkgsign.go) |
| What the verifiers share (refusals, the signer's certificate fields, chains, keys: `KeyRefusal` says weak or not read, Q-SIG-8751, `SigningHashes` which hashes a key signs over; bounded ASN.1 and CBOR) and the tests' certificate authority and keys | [scheme/rawkey/pki](../../internal/signatures/scheme/rawkey/pki/outcome.go), [pki/pkitest](../../internal/signatures/scheme/rawkey/pki/pkitest/pkitest.go) |
| The trust step: `Judge` of one signature in one scope under the blocks, the time of a scope, the precedence, a key's answer (`answerOf`: verifies, refutes or cannot be tried; none outside `Scope.Limits`, the check's bounds), for a Sigstore signature of every key, for another scheme of the named ones alone where it names one (`publicKeyKnows`), the key IDs an anchor's key that verified it adds (`Verdict.KeyIDs`, written by the job with `Store.AddKeyIDs`) | [trust](../../internal/signatures/trust/trust.go) |
| The anchors: the material of the four kinds (the API's and the Helm values' JSON), `Validate` (the checks on save), `Parse`, the fingerprints | [anchors](../../internal/signatures/anchors/anchors.go) |
| The shipped anchors, the release's snapshot of the TUF targets, `Refresh` (go-tuf's updater from sigstore-go's embedded root), `NPMKeys`; a TUF repository for tests | [shipped](../../internal/signatures/shipped/shipped.go), [shipped/data](../../internal/signatures/shipped/data), [shipped/tuftest](../../internal/signatures/shipped/tuftest/tuftest.go); `make shipped-anchors` ([internal/tools/shippedanchors](../../internal/tools/shippedanchors/main.go)) |
| The badge rule, and why a badge is untrusted ([Q-SIG-8370](../spec/signatures.md#q-sig-8370--every-answer-with-the-badges-state-says-why-it-is-untrusted)) | [badge.go](../../internal/signatures/badge.go) `Badge`, `untrustedReason` |
| The records of the management side, the `Signer` JSON | [records.go](../../internal/signatures/records.go), [signer.go](../../internal/signatures/signer.go) |
| The store's new half: settings, anchors, blocks, findings, views and counts, originals, the job's reads and writes, the trust rows, the trust roots, the declared anchors, the journal's replay | [store](../../internal/signatures/store/store.go): `settings.go`, `anchors.go`, `blocks.go`, `findings.go`, `views.go`, `checks.go`, `trust.go`, `roots.go`, `declared.go`, `discovery.go`, `journal_replay.go`, `journal_anchor.go` (the cut of two states of an anchor: one comparison, `onlyAdds`, decides the journal, the event's `narrows` and with it the Bastion's feed; the cut is what the replay makes of a change, prints of it and calls it; `replayAnchorUpdated` marks a suspended anchor with `suspended_at`, which a decided `SignatureAnchorUpdate` ends, and hands a shipped anchor to `replayShippedSwitch`, which keeps its switch alone), `roots_hold.go` (the hold of the public root and npm's keys after a restore, and the kind that ends it); [queries/signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql), migrations 00098 and 00411 ([database.md](database.md#signatures-trust-anchors-and-the-trust-step-00098)) |
| The jobs `signature-verify`, `signature-trust`, the task `signature-trust-root` (the declared `VerifyKind`, `TrustKind` and the store's `TrustRootKind`, which the journal's replay queues; 3 attempts each), their metrics, the wake-ups, the verifiers' blob reader | [job](../../internal/signatures/job/job.go): `kinds.go`, `trust.go`, `metrics.go`, `blobs.go` |
| Discovery: the format host asks each stored file's format as its commit did | [formathost/discover.go](../../internal/formathost/discover.go) |
| The audit events | [audit/events_signatures.go](../../internal/audit/events_signatures.go) |
| The API | [http-api.md](http-api.md#the-operations-of-signatures-r-sig-034), [signatures_api.go](../../internal/api/v1/signatures_api.go), `signatures_views.go`, `signatures_findings.go` |
| The configuration and the chart | [config/signatures.go](../../internal/config/signatures.go), the chart's `signatures.anchors` ([_signatures.tpl](../../deploy/helm/quader/templates/_signatures.tpl)) and the three alerts; the generated [Configuration keys](../manual/reference/configuration.md#signatures) and [notes on the section](configuration.md#the-signatures-section) |
| The wiring: the area `signatures` on every role (the store, and the jobs where jobs run), `quader migrate`'s anchors | [app/wire_signatures.go](../../internal/app/wire_signatures.go), [app/migrate_signatures.go](../../internal/app/migrate_signatures.go) |

### The flow

1. A commit or a fill records candidates (package 1) and wakes `signature-verify` in its transaction.
2. The job (queue `signatures`, one at a time in the installation) runs discovery from its cursor, removes orphans, makes `failed` rows due
   once a day, then checks the due rows by priority and time with `signatures.concurrency` in flight: a row whose subject is not stored waits
   `subject_missing`; a row whose object has no bytes of its own and no blob row, of a known scheme, could not run (Q-SIG-496); otherwise
   the store hands the object, the subject's SHA-512 and size, the content blob, the keys of the installation's
   enabled anchors and the upstream keys of the remote repositories that attach it (`deb.upstreamKeys`, `rpm.upstreamKeys`,
   `apk.upstreamKeys`, an npm remote's stored `-/npm/v1/keys`, a Terraform remote's download answer; each remote's only for what it
   attaches, Q-SIG-515), and the trust roots; `all.Check` runs the scheme's verifier under the deadline. A transient error spends an attempt with a
   doubling back-off from a minute, unless a blob the row waits for committed since the read (the deferral's compare of `arrivals`,
   Q-SIG-494: the row stays due and runs again at once); so does a verdict the database refuses for its data (`store.Refused`,
   Q-SIG-541), while any other error of the database ends the run; a result is written with its evidence, unless a record renamed the object since
   the read (`WriteCheck` with the scheme read, Q-SIG-497: the row stays due for the new scheme), the parts a detector could not name are
   added (`AddParts`), and the signature's trust rows are judged at once under the current epoch; a state that turned `invalid` records
   `signature.invalid` once. The write's transaction first asks `KeysInForce` whether the upstream keys are still those the check read
   (a digest of the remotes, their settings and the stored documents, `KeysSource`); where they are not, nothing is written and the row
   stays due with its attempts (`errKeysMoved`, Q-SIG-80720).
3. A write that changes what an anchor in force is, a write of a block or the switch and a stored public root raise
   `signature_settings.anchor_epoch`, announce the change area `signature_anchors` and wake `signature-trust`; a new title or note
   and an anchor created switched off do not (`UpdateAnchor`, `CreateAnchor`, `ApplyShipped`, `ApplyConfiguration`). The run (`recomputation` of
   [job/trust.go](../../internal/signatures/job/trust.go)) judges the `valid` and `no_key` signatures without a row of the installation
   (`TrustMissing`, at its start and again every 30 s), then those whose row is older than the epoch (`signature_trust.anchor_epoch`, the
   epoch a row was computed under), the oldest first, behind a cursor of epoch and signature (`TrustStale`). A batch takes up to 1,000 and
   writes what it judged within a second (`judgeBatch`). It judges from the stored fields alone: the
   installation's scope and every project's with anchors of its own (switch on) that reaches the signature. An anchor key that decides a
   `no_key` signature rewrites its integrity state, once every one of these scopes was judged: `valid` where a key of any verified it, else
   `invalid` where the installation's judgement is (`decide` of [job/trust.go](../../internal/signatures/job/trust.go)). A write that takes an installation anchor's material away (removed, switched off,
   material changed; through the API or `quader migrate`) also makes the `invalid` verdicts such material can decide due again and wakes
   `signature-verify` (`recheckInvalid`, R-SIG-016); the journal's replay makes them due alone, no worker runs beside it.
   A write that may bring a public key (a public-key anchor created, switched on or given another material, project anchors switched on) asks
   again about the signatures a named key refuted (`recheckRefuted`, `SignatureRecheckMismatch` for a project). Both jobs end a transaction that wrote verdicts by holding the epoch (`holdEpoch`,
   `SignatureHoldEpoch ... FOR SHARE`) and roll it back when a write raised it since the run built its scopes.
   `RunTrust` then goes on behind its cursor, with a quarter of the batch, at least 50, doubled with each that commits; its next batch holds
   the anchors first and builds the scopes from what it reads then (`scopesHeld`, `HoldTrustMaterial`), so a write waits for it and it commits; `signature-verify` and `RunTrustReach` continue in a new
   run. The lock order this keeps is in the table below.
   A save of a virtual repository's members and a move queue a run of `signature-trust` with arguments (`WakeTrustReach`, `TrustReach`):
   `RunTrustReach` waits for the checks in flight (`AwaitChecks`), asks again about the refuted signatures after a move (`RecheckReached`),
   and computes the rows the project lacks, repository by repository, in ID order in batches of the same size (`trustBatches`). What the
   slice leaves goes on in a run that does neither of the first two again (`ContinueTrustReach`).
4. The task `signature-trust-root` (daily) refreshes the public Sigstore root and npm's keys through TUF, from the newest root known
   (`NewestRoot`). The store refuses older metadata than it kept or the release ships (`CheckRollback`, a failed refresh, Q-SIG-2200), each
   version only while its document still verifies under the refreshed metadata (`Floors`, Q-SIG-4040), and keeps the root, the snapshot, the
   targets metadata and npm's role that rose or replace one let go (`keepMetadata`). Targets of a newer snapshot than the stored
   `signature_trust_roots.tuf_version_number` and the release's, or of a refresh that let a kept version go, are stored, which raises the epoch and, as a change of the material of
   `sigstore-public` and `npmjs`, runs `recheckInvalid` too (Q-SIG-430). Every success, a newer root or not, sets
   `signature_settings.trust_root_checked_at`, from which the gauge `quader_signatures_trust_root_age_seconds` counts (`gaugesOf`, Q-SIG-536),
   and ends a hold where it reaches it (`rootsHold.reachedBy`, Q-SIG-45710); one that does not is a failed refresh, as a step back is. A
   refresh that took something away or let a version go carries a journal entry (`entryOf`), whose replay decides in `decideRoots` whether
   the restored documents are older and holds them: by the snapshot's number, after a change of its keys only where the snapshot in use
   verifies under a root as new as the entry's (`passed`, Q-SIG-45720). `TrustMaterial` then leaves them out. While one is held,
   each run of `signature-verify`, before its checks, asks for the next refresh an hour after the last (`askForRoot`, Q-SIG-109510). An upgrade's event and entry come
   from the same function (`rootsEvent`), its entry with the time of the release's snapshot (`stateAt`, Q-SIG-109500).
5. `quader migrate` applies the release's shipped anchors (an administrator's `enabled` kept), records the release's snapshot of the two
   TUF targets with its metadata when it is newer than the stored ones, or when it verifies and the kept snapshot does not (`Compare`, which
   also decides the documents in use), narrows what it takes from them (`ApplyRelease`, Q-SIG-433), applies the
   anchors of `signatures.anchors`, and records what changed; of the release's part only the two TUF documents carry a journal entry. An integration stack does not run it, so it holds no shipped anchor: a test whose gate trusts
   `sigstore-public` or `npmjs` calls `Stack.DeclareWith` ([testenv/declare.go](../../test/integration/testenv/declare.go)) before the
   stack starts, as `TestR_PYPI_029_…` of [pypiremote](../../test/integration/pypiremote/provenance_test.go) does.

The lock order between a write that raises the epoch and a job's transaction (R-SIG-012): a writer touches a row a job may hold only
before it takes the settings row, and a job takes the settings row as its last statement or, in the batch after one that was rolled back,
before every other row but the blocks.

| Transaction | Before the settings row | The settings row | After it |
|---|---|---|---|
| A write of an anchor or a block, the journal's replay of one among them | the anchor (`FOR UPDATE`, a new one inserted) or the block (inserted; or deleted, which sets `block_id` to NULL in the trust rows that name it) | raised (`SignatureRaiseEpoch`) | only rows no job holds: `recheckInvalid` and `recheckRefuted` (`invalid` rows that are not due), `narrowed_epoch`, the new block's `anchor_epoch` |
| The switch, a project anchor's creation, a refresh of the public root and the journal's replay of one | nothing | locked first (`SignatureLockSettings`, `SignatureRootsHeldLock`), then raised | the switch, the new anchor, the stored documents, `recheckInvalid` and `recheckRefuted` |
| A batch of `signature-trust`, a check's write of `signature-verify` | the check's write alone: the package rows of the publisher's provenance (`Follow`), then the settings' locks of the remotes that attach the signature, shared, and the key share of their rows (`KeysInForce`); both: the signature (a batch's in ID order, `SignatureTrustHold`), for a check of an object's first part the further parts it attaches elsewhere (in ID order, `SignatureHoldParts`), its trust rows, a block and a project a row names (`FOR KEY SHARE`, `SignatureTrustUpsert`) | held `FOR SHARE`, the last statement | — |
| The batch of `signature-trust` after one that was rolled back (`scopesHeld`) | every block (`FOR KEY SHARE` in ID order, `SignatureBlocksHold`) | held `FOR SHARE`, then the anchors read | as the batch above, before the settings row |
| A save that lists further repositories of `upstream` in a virtual one (`RecheckAddedMembers`), as its last step | the rows of the repositories and what else the save writes | held `FOR SHARE` (`SignatureHoldProjectAnchors`), which a job's own share does not wait for | the signatures of the new members that are due or refuted; then the row of the run it queues |
| A move of a repository (`MoveRepository`) | both projects and the repository (`FOR UPDATE`), the row of the run it queues; no signature | not taken: an anchor's creation holds it while its foreign key waits for the project | — |
| A run for a project (`RunTrustReach`): each page of `AwaitChecks`; `RecheckReached`; each batch | `AwaitChecks`: due signatures in ID order, `FOR KEY SHARE`, nothing else; a batch: as a batch of `signature-trust` above | `RecheckReached`: held `FOR SHARE` first; a batch: last | `RecheckReached`: refuted signatures that are not due, which no job holds |
| The orphan removal of `signature-verify`, a project's deletion (`deleteEmpty` of [crud.go](../../internal/project/crud.go), the journal's replay) | the signature (`FOR UPDATE SKIP LOCKED`, `SignatureRemoveOrphans`) or the project (`FOR UPDATE`), then their trust rows by the cascade | not taken | — |

A batch of `signature-trust` judges first and holds its signatures after that, so an upload that attaches one of them waits for the
batch's writes and its hold of the epoch, not for the judgement. What was checked, or reached by another project, between the two is judged
again under the hold (`applyBatch`); a signature that went or lost its state meanwhile is left out.

What attaches a checked signature in a further repository deletes the installation's trust row only while a project's anchor is in force
(`SignatureTrustForgetAttached`, `SignatureTrustForgetHeld`, `CopyForgetTrust`; Q-SIG-15300). It reads that without a lock: the write that
brings the first anchor into force raises the epoch, and the batch that then judges the signature reads its projects while it holds it. What
attaches one holds it from before that statement until it commits: a detector's batch by its
insert (`SignatureInsertRows`), a copy of artifacts by `CopyRecheckMismatch`, after the package rows (`ReopenVerdicts` of
[copy.go](../../internal/items/copy.go)), the check of an object's first part, which copies its attachments to the others, by
`SignatureHoldParts` (`AddParts`). A job that judges the signature therefore reads the new attachment, or has written the row that is
then deleted. Neither takes the settings row, and a copy holds nothing a check needs while it waits for one.

A save of a virtual repository's members shares the settings row first, so a project's new key and a new member are ordered: the later of the
two reads what the earlier wrote and asks again. It then waits for a check that writes the verdict of a signature it lists. That check has
its package rows already and only shares the settings row, so it waits for nothing the save holds.

So a job may wait for a writer, a writer waits for a job only before it holds the settings row, and no cycle closes between the two. The
batch that takes the settings row early keeps to it: a removal of a block has ended by then or waits at the block with no row of the batch in
its hands, every other writer comes to the settings row with the anchor or nothing, and what attaches or checks a signature shares the row. A block created between its
two holds has the batch end without a write (`fits`). Raising
first and deleting the block after would close one with a batch that holds the block. A block whose removal has deleted it and not committed is
waited for by the batch's read of it, which then finds none and writes no reference; the removal raised the epoch, so the batch is rolled
back and continued. A signature the orphan removal,
or a project a deletion, has deleted and not committed is waited for the same way and its row is not written; neither raises the epoch,
so the batch commits the rest. The orphan removal skips a signature a batch holds, so it never waits for a batch, and a later run takes
it. One cycle stays, between a project's deletion and a batch that deletes trust rows of that project too (an `invalid` verdict's, before
its write locks the project; or the prune's, in another order than the deletion's cascade): PostgreSQL breaks it (40P01), and
`meta.InTx` runs the loser's transaction again, so no run and no deletion fails; it needs a project deleted in the moment a batch judges a
signature it reached, and no test provokes it. Another takes three, and ends the same way: an anchor's write holds the settings row and waits
in its recheck for a refuted signature that a copy or a detector's batch holds, which waits for a signature a check wrote, which waits to
hold the epoch. So does one between a trust batch and a copy, a detector's batch or a check of an object of several parts that takes several of
its signatures in another order: the database ends one of the two, and `meta.InTx` runs it again, up to three times, whether it is the batch
or the transaction of the upload or the copy.
[epoch_test.go](../../test/integration/signatures/epoch_test.go) holds the cases, `TestR_SIG_012_TheWritersOfTheEpochAndTheJobsDoNotDeadlock`,
`TestR_SIG_012_ASignatureOrAProjectDeletedUnderATrustBatchFailsNoRun` and `TestR_SIG_020_LiftingABlockWhileTheTrustJobWritesItFailsNoRun`.

Neither the anchor epoch, nor its copy in a trust row, nor the TUF version number is a revision column (R-ARCH-009): a restore raises none
of them, and their names stay out of the ones the schema test of the area `postgres` claims (`rev_seq`, `revision`, `epoch`, `*_version`).
Raised by 2^32, a copy of the epoch would make a trust row look current for good, and the TUF number would make the stored root look newer
than every snapshot to come ([00100_signature_trust_names](../../internal/meta/postgres/migrations/00100_signature_trust_names.sql),
[spec](../spec/signatures.md) R-SIG-041). The registered ones are the ETags `signature_settings.version` and `signature_anchors.version`.

### A publisher statement (R-SIG-080)

```mermaid
flowchart LR
  D["detector: SignatureCandidate<br/>Publisher = the format's statement"] --> C["formathost: publisherOf<br/>compact, an object, at most 4 KiB"]
  R["SignaturePublishers (npm)<br/>the version's repository from its rows"] -.->|"same transaction"| C
  C --> S["store: signatures.publisher<br/>part of the row's key"]
  S --> J["job: Input.Publisher"]
  J --> V["sigstore.Check<br/>pep740: fromAttestation → bundle 0.3"]
  V --> I["integrity: … log entries,<br/>then checkPublisher"]
  I -->|"match"| OK["valid → trust step"]
  I -->|"another publisher"| BAD["invalid · publisher_mismatch"]
  I -->|"kind not in the table"| UN["unsupported · publisher_unknown"]
```

The statement is the format's claim, not the signature's: it is not signed, so it is stored per row (Q-SIG-457) and the check holds the
leaf certificate's Fulcio extensions to it (`certificate.ParseExtensions`), after every step of the bundle passed. A signature without a
statement is checked as before. A format whose statement is in its own rows implements `formats.SignaturePublishers` (ADR-445): the
core calls it after `Detect` in the recording transaction with the data port, so npm reads a local version's `repository` from the
manifest the tarball's hook stored a moment before (`Store.Repositories`), a remote's from the record its package document's fill
wrote (`Store.RemoteRepositories`, `npm_remote_versions.repository`); both normalized by `RepositoryURL` of
[manifest/repository.go](../../internal/formats/npm/manifest/repository.go) (R-SIG-084).

**A held npm bundle** (Q-SIG-455): a `publisher_mismatch` keeps the Sigstore evidence, and the job records `publicRoot` in it when the
public root in use verifies the bundle (`publicRootVerifies` of [trust.go](../../internal/signatures/job/trust.go)); `PublicProvenance`
([verdicts.go](../../internal/signatures/store/verdicts.go)) lists such a bundle while `sigstore-public` is on and no block matches its
signer (`signatures.BlockMatches`), so what npm's clients get does not change. A refreshed root makes these verdicts due again
(`SignatureRecheckInvalid`). A block, its removal and the switch change what the endpoint serves of such a bundle without a write of its
verdict, so `RunTrust` ends, once per anchor epoch, with `followHeld`: `Options.Follow` over every held provenance (`SignatureHeld`) in
one transaction whose last statement records the epoch (`SignatureSetHeldEpoch`, no row when the epoch moved, which continues the run);
a run at the recorded epoch reads one row (R-SIG-028).

### An upload's attestations (R-SIG-081 to R-SIG-083)

```mermaid
flowchart LR
  F["format: CheckAttestations<br/>file name, SHA-256, objects"] --> H["formathost: hostSignatures<br/>+ CI token, project, actor"]
  H --> U["upload.Checker<br/>bounds: 8 objects, 256 KiB"]
  U --> P["Statement(UploadJob)<br/>GitHub / GitLab"]
  U --> R["roots of the scope<br/>public + anchors, per epoch"]
  P --> C["all.CheckUpload → sigstore.CheckUpload<br/>content · signature · anchored · publisher"]
  R --> C
  C -->|"all valid"| OK["answer: statement + valid"]
  C -->|"one refused"| NO["answer: reasons<br/>signature.attestation_refused"]
```

| What | Where |
|---|---|
| The caller: PyPI's upload, after the file's own checks and before the name is taken; a refusal answers `400 attestation_invalid`, a pass stores `<file>.provenance` in the commit of the file ([formats/pypi.md](../spec/formats/pypi.md) R-PYPI-026, R-PYPI-027) | [pypi/attestations.go](../../internal/formats/pypi/attestations.go) |
| The port: `SignatureVerdicts.CheckAttestations`, `AttestationCheck`, `AttestationAnswer` (`Checked` false while signatures are off, Q-SIG-459), `AttestationVerdict`; the double for a format's tests | [formats/signatures.go](../../internal/formats/signatures.go), [formattest/host.go](../../internal/formats/formattest/host.go) `Attestations` |
| The host's side: the CI token only for a principal of the kind `ci` with a `cit` token, the repository's project, the audit's actor and source | [formathost/signature_gate.go](../../internal/formathost/signature_gate.go) `CheckAttestations` |
| The check: bounds, the statement, the roots cached by the anchor epoch, one verdict per attestation, the event and the two metrics | [signatures/upload](../../internal/signatures/upload/upload.go), [statement.go](../../internal/signatures/upload/statement.go), [metrics.go](../../internal/signatures/upload/metrics.go) |
| The verifier: `checkContent` and `checkSigned` of the worker's integrity check, then `anchored` (a root of the scope issued the certificate and one of its logs signed a time inside its validity), then `checkPublisher` | [scheme/sigstore/upload.go](../../internal/signatures/scheme/sigstore/upload.go), [integrity.go](../../internal/signatures/scheme/sigstore/integrity.go) |
| What the store reads: `Epoch`, `TrustMaterial`, `UploadJob` (the query `CiIssuancePublisher`) | [store/upload.go](../../internal/signatures/store/upload.go), [ci_issuances.sql](../../internal/meta/postgres/queries/ci_issuances.sql) |

The worker checks the stored attestation again as every signature; its trust step, not this check, says **public** or **internal**. The
check's deadline is `signatures.check_timeout` for all attestations of one upload together.

### What package 2 wires of package 3

| Meeting point | Wired | Test |
|---|---|---|
| `formathost.Options.Verdicts` | the store's `PublicProvenance` (valid, not blocked, known by the shipped `sigstore-public` in the installation's scope; or held by `publisher_mismatch` alone with the job's record, R-SIG-084) through `storeVerdicts` ([wire_signatures.go](../../internal/app/wire_signatures.go)), set on the format host while the signatures are on | the npm format's unit tests of `localAttestations` with a fake; `TestR_SIG_084_AProvenanceHeldToAnotherRepositoryIsStillOfferedToNpm` (area `signatures`, rows written by the test: a public bundle cannot be made in a test) |
| `formathost.Options.Attestations` | the `upload.Checker` of `newUploadCheck` ([wire_signatures.go](../../internal/app/wire_signatures.go)): the store, the audit recorder, the replica's registry, `check_timeout`, `max_object_size` and `max_chain`; set on the format host while the signatures are on | `TestR_SIG_081_TheHostHandsTheCheckTheUploadsCITokenAndTheRepositorysProject`; the query `CiIssuancePublisher` in the area `pypilocal` (`TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored`) |
| `fetch.HandlerOptions.Observe` | `(*job.Metrics).RemoteRequest`, the counter of R-SIG-039 registered by the jobs of the replica | — |
| The configuration of the fetch | `refresh_after` to the queue, `requests_per_hour` to the handler, `max_manifests_per_subject` and `max_object_size` to the format in the context of a run (`formats.WithSignatureFetchLimits`, ADR-233) | `TestR_SIG_026_TheFetchStoresAtMostFourManifests` |
| The repository member `signatures.fetch` | `repository.SignatureSettings`, validated in `validateSignatures` (remote only), in the document schema `RepositorySignatureSettings` | `TestR_SIG_040_TheFetchSwitchIsAMemberOfARemoteRepository` |
| Debian's coverage | `v1.SignatureServices.Coverage`, bound to `formats.CapabilitiesFor(format).SignatureCoverage` with the format's data port; the API's `covering` of a file and of a version | `TestR_SIG_030_TheCoveringReleasesOfAPackageAreListedWithTheirSignatures` |
| An npm remote's keys | the store reads the remote's stored document at `-/npm/v1/keys` (the path package 3 stores it at) as upstream keys of the integrity check; a document with other content has the remote's signatures checked again (`KeysStored`, Q-SIG-80730) | `TestR_SIG_028_ARemotesRegistrySignatureIsMatchedByTheKeysItsUpstreamAnnounces` (area `npm`) |
| An RPM or apk remote's keys | `SignatureUpstreamKeys` reads `rpm.upstreamKeys` beside `deb.upstreamKeys` as armored OpenPGP keys and `apk.upstreamKeys` as PEM keys ([settings_keys.go](../../internal/signatures/store/settings_keys.go)) | `TestR_SIG_006_ARemotesUpstreamKeysCheckOnlyItsOwnPackagesSignatures` (area `signatures`) |
| Ansible's posted signature | the data port's store takes the configuration's bounds and `job.WakeVerify` (`signaturePorts.storeOptions`), so a post wakes the job | `TestR_SIG_031_ASignaturePostedForALocalVersionIsServed` (area `ansiblelocal`) |
| A format without signatures | discovery asks no format that declares none (the ClamAV definitions) and no system repository of `upstream` | `TestR_SIG_011_DiscoveryAsksNoFormatWithoutSignatures` |

### Tests and what they cost

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | every scheme's read and check with signatures made in the test (the private Sigstore as a Fulcio, log and timestamp authority of the test, the public one as a second; the private CA made with `crypto/x509`; the release key made by go-crypto), the bounds, the trust step and its precedence, the anchors' checks, the shipped documents and the TUF refresh against a test repository, the badge rule, the job's order and decisions, the store's checks, the configuration, the events, the API's operations and permissions | about 1 s a package, about 10 s for the signatures' packages together; the API's new tests about 5 s | bytes to kilobytes; the bound tests up to 1 MiB in memory |
| Unit | `internal/signatures/upload`: an upload's attestations of the virtual Sigstore under an anchor's root, sampleproject's committed provenance under the public root, each step's reason, no request through a transport that fails every one, the roots read again after the epoch moved, the GitHub and GitLab statements, the event and the counter; the host's request in `internal/formathost`; the event's schema in `internal/audit` | about 0.05 s of tests, 0.4 s for the package | attestations of a few kilobytes, the provenance 9 KiB |
| Chart | the three alerts with promtool, a declared anchor's mount | about 1 s | rendered YAML |
| Integration | area `signatures`, [trust_test.go](../../test/integration/signatures/trust_test.go): the job, the trust following anchors, blocks and discovery, an invalid signature in the findings; project anchors and the switch with their permissions; the anchors of the configuration through `quader migrate` | about 13 s for the three tests (the area about 15 s with package 1's) | files of a kilobyte |
| Integration | area `signatures`, [epoch_test.go](../../test/integration/signatures/epoch_test.go), in process without a replica: a stored refresh makes the root-decidable `invalid` verdicts due; a block lifted under a trust batch's write fails no run; an orphan removed and a project deleted under a batch's write fail no run, and the removal skips a signature a batch holds; the writers of the epoch and both jobs over six rounds without a deadlock; a block's removal beside the batch that holds the anchors first; the trust rows of a state without a trust step | 1.6 s, 0.4 s, 2.3 s (two batches held 0.4 s each) and 2.1 s (the six rounds about 1.2 s), most of the rest the stack | five signature rows of bytes |
| Integration | area `signatures`, [upstream_keys_test.go](../../test/integration/signatures/upstream_keys_test.go), in process without a replica: an RPM and an apk remote's keys make the signatures of the packages that remote attaches `valid` and untrusted, and leave a package signed by the same key that only another remote attaches `no_key` (Q-SIG-515) | 2.2 s, of it 0.6 s the two cases | the committed RPM fixtures (16 KB) and two Alpine packages (2.5 KB) |
| Integration | area `signatures`, [upstream_keys_change_test.go](../../test/integration/signatures/upstream_keys_change_test.go), with one replica of the role `api`: a save of an RPM remote's keys makes its `no_key` and `signature_mismatch` signatures due and wakes the job once; a `valid` one and another remote's stay; a check during which the keys are saved writes nothing (Q-SIG-80720) | 7 to 10 s on a loaded machine, most of it the start of the stack and the replica | the committed RPM fixtures (16 KB), rows of bytes |
| Integration | area `signatures`, [attach_recheck_test.go](../../test/integration/signatures/attach_recheck_test.go), in process without a replica: a first attachment in a remote whose upstream keys the check reads has an undecided signature, and the other parts of its object, checked again; the same remote again, other repositories and a `valid` one do not (Q-SIG-81550) | 4 to 8 s on a loaded machine, most of it the start of the stack | the committed RPM fixtures (16 KB), rows of bytes |
| Integration | area `signatures`, [stored_keys_test.go](../../test/integration/signatures/stored_keys_test.go), in process without a replica: keys stored with other content make the undecided and refuted signatures of their folder due, and are ordered with a verdict of the same signature in both directions, as a VS Code extension's key is (Q-SIG-80730) | 2.2 s, of it 0.4 s the four cases | eight signature rows of bytes |
| Integration | area `signatures`, [arrival_test.go](../../test/integration/signatures/arrival_test.go), in process without a replica: a layer's and a subject's commit between a check's read and its deferral leave the row due at once, and a deferral with no commit since its read is written (Q-SIG-494) | 1.4 s, of it 0.04 s the two cases | two signature rows of bytes |
| Integration | area `signatures`, [refused_test.go](../../test/integration/signatures/refused_test.go), in process without a replica: signatures whose text the row cannot hold, and one the columns refuse, leave the signature behind them checked in the same run; the bounds of the check against the real columns and the index of the key identifiers (Q-SIG-540, Q-SIG-541) | 2.3 s, of it 0.3 s the cases | five signature rows of bytes, one signer of 48 KiB |
| Integration | area `signatures`, [trust_root_restore_test.go](../../test/integration/signatures/trust_root_restore_test.go), in process without a replica: what a refresh journals, the hold of the older root and npm's keys, its end by a refresh and by a release | about 1 s | the shipped documents, about 9 KB |
| Integration | area `backup`: the journal's replay of what narrowed trust into a restored database, an anchor's cut, a held public root and the epochs of the writes among it; area `npm`: a remote's registry signature matched by its upstream's keys; area `ansiblelocal`: a posted signature wakes the job | about 2 s, 4 s and nothing measurable (an assertion more) | rows, a recorded document |

No end-to-end leg and no client image. The integration shards gain about 17 s (`signatures`, of it 2.2 s for the RPM and apk remotes' keys), 2 s (`backup`) and 4 s (`npm`); the unit leg
about 15 s; the chart leg about 1 s. With 25 formats the cost is the same: the core is format-neutral.

## Stage 3, package 1: the gate per repository (built)

A repository whose member `signatures.onlyVerified` is on serves an artifact only when a signature of its publisher or its build, attached
where the repository sees it, is verified by an anchor it accepts (R-SIG-061 to R-SIG-069, R-SIG-075, R-SIG-076; the decisions Q-SIG-75 to
Q-SIG-95 and Q-SIG-131 to Q-SIG-144 of the specification). Releases, the preview, the impact count, their API and the Bastion's feed are
package 2's ([below](#stage-3-package-2-releases-previews-and-the-api-built)); the screens package 3's.

| What | Where |
|---|---|
| The member: `repository.SignatureSettings.OnlyVerified` and `.Anchors`, the snapshot's `Repository.SignatureGate()`, `validateSignatures` (Debian: 422 with the reason `not_for_kind`; the references' form, at most 32), `checkSignatureAnchors` (a reference a write adds must name an anchor of the scope that is no timestamping authority, `SignatureGateAnchorRefs`), `weakenedSignatures` (`403 signature_weakening_refused` for an Owner, `block: lifted`), the part `signatures` of `repository.narrowed` and its replay | [document.go](../../internal/repository/document.go), [validate.go](../../internal/repository/validate.go), [delegated.go](../../internal/repository/delegated.go), [narrowed.go](../../internal/repository/narrowed.go), [journal_replay.go](../../internal/repository/journal_replay.go) |
| The order of a change and the replay's narrower, with no import of the module | [gateset/setting.go](../../internal/signatures/gateset/setting.go) |
| The decision of one gate (`Judge`), the replica's snapshot and the subtraction of a narrowing (`Snapshot.Subtract`, `Chosen`) | [gate/decide.go](../../internal/signatures/gate/decide.go), [gate/snapshot.go](../../internal/signatures/gate/snapshot.go) |
| The gate of the serve points: `Applies`, `Decide`, `Refuse`, `Check`, the answers, the event and the list of refused downloads, `WriterRead` (the trace of a writer's read, Q-SIG-240), `Signal`, `Stop`; the wait (`Begin`, `Wait`); the metrics | [gate/gate.go](../../internal/signatures/gate/gate.go), [gate/wait.go](../../internal/signatures/gate/wait.go), [gate/metrics.go](../../internal/signatures/gate/metrics.go) |
| One decision, one wait of the three checks (`Serve`) | [gate/serve.go](../../internal/signatures/gate/serve.go) |
| The store's reads and writes (`GateRows`, `GateFetches`, `GateSignatureFiles`, `GateSnapshot`, `GatePrioritize`, `RecordRefusal`, `ExpireRefusals`) | [store/gate.go](../../internal/signatures/store/gate.go), [queries/signature_gate.sql](../../internal/meta/postgres/queries/signature_gate.sql), migration 00102 ([database.md](database.md#the-gate-per-repository-of-the-signatures-00102)) |
| The epochs of a narrowing: `UpdateAnchor`, `quader migrate` and the journal's replay set `narrowed_epoch`, `CreateBlock` and the replay the block's `anchor_epoch` | [store/anchors.go](../../internal/signatures/store/anchors.go), [store/declared.go](../../internal/signatures/store/declared.go), [store/blocks.go](../../internal/signatures/store/blocks.go), [store/journal_replay.go](../../internal/signatures/store/journal_replay.go) |
| The contract: `SignatureAdapter.Gate`, `GateKind`, `GateItem`, `GateSubject`, `GateNoneFor`, `SignatureVerdicts.Refuse`; `ContractVersion` 9; kit check 18's `GateCases`, check 17's two answers | [formats/signatures.go](../../internal/formats/signatures.go), [checks_signatures.go](../../internal/formats/formattest/checks_signatures.go), [checks_malware.go](../../internal/formats/formattest/checks_malware.go) |
| Each format's classification | `internal/formats/<id>/signatures.go` `Gate`; OCI [signatures_gate.go](../../internal/formats/oci/signatures_gate.go) with `IsAttachment` and the data port's `GateFacts` |
| The serve points: the format host's `serveChecks`, `gateDownload`, `readableMembers`, `GateClassify`, `holdFill`, `unstored`; `/files/`; the remote OCI tag | [formathost/signature_gate.go](../../internal/formathost/signature_gate.go), [formathost/malware.go](../../internal/formathost/malware.go), [files/download.go](../../internal/files/download.go), [oci/remote_handlers.go](../../internal/formats/oci/remote_handlers.go) |
| The wiring: the gate on every role (while the signatures are on), its component (the snapshot by `signature_anchors`, the subscription to `signature_verdict`, the drain), the classifier bound to the format host wherever a role builds one (`TestR_SIG_063_EveryRoleAsksTheFormatWhatTheGateJudges`), the signals of the jobs and the fetch | [app/wire_signature_gate.go](../../internal/app/wire_signature_gate.go), [wire_signatures.go](../../internal/app/wire_signatures.go), [wire_formats.go](../../internal/app/wire_formats.go), [wire_management_host.go](../../internal/app/wire_management_host.go) (`api`), [wire_mirror_host.go](../../internal/app/wire_mirror_host.go) (`worker`), [wire_files.go](../../internal/app/wire_files.go), [wire_signature_fetch.go](../../internal/app/wire_signature_fetch.go) |
| The configuration `signatures.gate.*`, the events `signature.download_refused` and `signature.download_by_writer`, the alert `QuaderSignatureGatePending` | [config/signatures.go](../../internal/config/signatures.go), [audit/events_signatures.go](../../internal/audit/events_signatures.go), [_rules.tpl](../../deploy/helm/quader/templates/_rules.tpl) |

### Where the gate sits

1. **Is it asked at all?** `Gate.Applies` reads the replica's snapshot of the repositories: the signatures are on, neither repository is a
   system repository of `upstream`, and the addressed repository's member or the holder's is on. Nothing else reads a row, so an ungated
   download is unchanged. A generated item and the image scanning's pull are never asked.
2. **What is the item?** The gate asks the item's format through the format host (`GateClassify` → `SignatureAdapter.Gate`): a carrier of
   signatures and an item that is no artifact pass; a signature file passes while the verifier read it as a signature of a file its
   repository holds, waits while that check is to come, and is judged as an artifact otherwise (`GateSignatureFiles`); an
   artifact is judged by its blob and the digests that cover it (an OCI index for its platform manifests, a `.nupkg` for its `.snupkg`).
3. **Which gates?** The addressed repository's in its view (itself, or for a virtual repository its members the caller may read) and its
   project's scope, and the holder's in its own; the first refusal names the reason, else any pending one waits.
4. **The rows.** `SignatureGateRows` reads the counting signatures (publisher, provenance) of the digests attached in the view with their
   trust row of the scope (the project's, and beside it the installation's as `Row.Installation`; else the installation's) and whether Quader issued the signature itself (`signatures.identity_id`
   set, `Row.Issued`) and is past the end date its signer set (`signature_expired`, `Row.Expired`); `SignatureGateFetches` the state of a remote's background fetch.
   `Snapshot.Subtract` takes from a row the anchors no longer in force or narrowed after it and applies a block created after it;
   `Snapshot.ProofStands` holds a row that would pass while none of the timestamping anchors it names stands (pending); a widening
   waits for the trust job.
5. **The decision.** `Judge`: a signature Quader issued itself counts for nothing (R-SIG-062); one past its end date is refused as
   `untrusted`, whatever its trust row says (Q-SIG-28240). With chosen anchors a project's row whose time no authority of the installation
   proves (`Snapshot.InstallationProofStands`) counts for the project's chosen anchors alone. Where the project's row does not
   pass, the installation's row decides for the installation's chosen anchors, and a missing one waits (Q-SIG-154460). One passing signature of one digest passes;
   a pending check or a due fetch waits; else the first reason of `blocked`, `invalid`, `not_chosen`, `untrusted`, `not_checked`, else
   `missing`.

### An attachment under an image's config (R-SIG-063)

A manifest whose every layer has a signature's, an attestation's or an SBOM's media type, under an image's config, is an attachment once its
layers' first 512 bytes were read and none is empty or begins as an archive (`manifest.BeginsAsArchive`, the list of streams the image scanning
unpacks by, `manifest.StreamOf`); without a layer it is an image. Until then `oci_manifests.layers_unread` holds and the row is an artifact and an image.

```mermaid
flowchart LR
  push[push, link of a virtual push] -->|readStoredLayers| settled
  fill[fill of a remote, migration 00429] --> waiting
  copy[copy of a waiting row] --> waiting
  waiting -->|a request: readBeforeServe, settleForGate, a remote fetches what it lacks| settled
  waiting -->|a layer's commit or the task describe: oci-describe, describeLayers| settled
  settled[attachment, or artifact and image]
```

| Point | Where |
|---|---|
| The rule | `IsAttachment`, `IsImage`, `waitsForLayers` of [signatures_gate.go](../../internal/formats/oci/signatures_gate.go); [layerhead.go](../../internal/formats/oci/manifest/layerhead.go) |
| A request | [attachment_layers.go](../../internal/formats/oci/attachment_layers.go): the request travels in the context (`withLayerReader`), because the engine stores and judges a remote's manifest by digest in one call; each request tries a manifest once and stops at the first layer it cannot read |
| The image block | asks after `readBeforeServe`, which settles only while the image scanning is on |
| A judgement without a request (the preview, `/files/`) | reads nothing and takes a waiting manifest for an artifact |
| The job | `describeLayers` of [describe.go](../../internal/formatdata/oci/describe.go); it reads on past a layer the repository lacks |

### The combined decision (R-SIG-069)

Both serve points build a `gate.Serve` from what the item lookup read: the malware gate's `Decide` (pure), the vulnerability block the
enforcer decided, and the signature gate's `Decide` (read only when neither check above it refuses). The first refusal in the order
`malware_found`, `vulnerability_blocked`, `signature_not_verified`, `malware_not_checked`, `vulnerability_data_missing` is answered at once;
a block in the mode report is recorded and serves. When something is pending, each pending check's `Begin` asks its priority work and takes
a slot of its own, and one loop waits on both wake channels, a poll and the earliest deadline; a refusal decided during the wait ends it,
and at the bound the malware gate's 503 comes first. Each check keeps its answers, events and metrics.

### The wait and its signals (R-SIG-067)

`Begin` queues the fetch the judgement lacks (`lacksFetch`: a remote's file of a format with a `SignatureTargeter`, ADR-921), makes the subjects' pending signatures due at priority 0 and wakes the job `signature-verify` (`SignatureGatePrioritize`), raises
the waiting job `signature-fetch` of a due target to priority 0 (`SignatureGateRaiseFetch`; an enqueue of a waiting key returns it
unchanged), and kicks the queues `signatures` and `index` through the signal area `jobs`. The fetch's requests ignore `mirror_yield`
(`MirrorHost.BackgroundIgnoringYield`, Q-SIG-501): a client fetch of the remote that waits for a slot raises it and would hold the fetch
back 30 s, longer than the wait. The job `signature-verify` publishes the subject
on `signature_verdict` after the commit of a verdict (and of a check that failed for the last time), the job `signature-fetch` after its
run's row, and the trust step `*` after each batch. Without Valkey the waiter reads again once a second. `signatures.gate.max_waiting`
bounds the slots, a drain answers every wait at once (the component's `Drain`).

### Tests and what they cost

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | the order and the replay (`gateset`); the decision table (with Quader's own signatures, which never pass), the fetch states, the subtraction, the chosen anchors, the answers, the view and scope, the wait (signal, poll, bound from the arrival, slots, drain), one decision one wait (`gate`); the member's validation, narrowing, weakening and replay (`repository`); the configuration; the event's registration | about 0.8 s (`gate`), 0.3 s each for `gateset` and the repository's cases | rows and snapshots built by the tests |
| Kit | check 18's gate cases for every format and the two defects; check 17's two answers for every format; OCI's recognition of an attachment | milliseconds per format | bytes and manifests of the tests |
| Chart | `QuaderSignatureGatePending` rendered and its `promtool` test | well under a second | rendered YAML |
| Integration | area `signatures`, [gate_test.go](../../test/integration/signatures/gate_test.go): the member and who may change it; `/files/` with the gate on (GET, HEAD, conditional), the list of refusals and the event, a block on another replica before a trust row changed, the wait and the 503 while the worker is stopped | about 11 s for the two tests | files of a kilobyte |

No end-to-end case (Q-SIG-95). The virtual view and a remote's fetch state are tested at the unit tier (Q-SIG-141); that the fetch ignores
`mirror_yield` too (`internal/formathost` and `internal/proxy`, under a second), and in `ocivirtual`'s case of R-SIG-027 that it ends within
5 s of a pull that took the probe's background download over. With 25 formats the
cost is 25 times the kit's milliseconds; no leg loads a client image.

## Stage 3, package 2: releases, previews and the API (built)

The exceptions of a repository's gate, what an administrator sees before a change, and the API the screens of package 3 build on
(R-SIG-070 to R-SIG-073, R-SIG-075, R-SIG-076; the decisions Q-SIG-196 to Q-SIG-205 of the specification). Everything judges with the gate's
own `Judge`: a preview, a release's check and the members are `Gate.Assess` over stored items, the impact is `Judge` under two snapshots.

| What | Where |
|---|---|
| The release at the serve point: `judge` reads `GateReleased` of each view's repository only when the signatures do not pass; `Verdict.Released` and `Verdict.Signature` say what passed | [gate/gate.go](../../internal/signatures/gate/gate.go) |
| The judgement without a wait: `Assess` (one classification per holding repository, rows per 1,000 digests, releases for what does not pass), `Preview` (batches of 500 items in the order of the live paths, the 20 newest refused as examples, `preview_limit` items or 10 s), `Impact` (`Snapshot.with` makes the snapshot of the change; candidates from `GateImpact`; per gated repository the artifacts that pass before and not after and that no release passes) | [gate/assess.go](../../internal/signatures/gate/assess.go), [gate/preview.go](../../internal/signatures/gate/preview.go), [gate/impact.go](../../internal/signatures/gate/impact.go) |
| The batch classification: `sgate.Classifier` takes many items; the format host's `GateClassify` hands them to `SignatureAdapter.Gate` at once | [formathost/signature_gate.go](../../internal/formathost/signature_gate.go) |
| The store: `GateReleased`, `GateItems`, `GateImpact`, `Releases`, `Release` (`signature.release.granted`), `Withdraw` (`signature.release.withdrawn` with its journal entry), `RefusalHolders`, `Refusals`, `BlobItem`; the replay `replayReleaseWithdrawn` | [store/releases.go](../../internal/signatures/store/releases.go), [store/journal_replay.go](../../internal/signatures/store/journal_replay.go), migration 00104 ([database.md](database.md#the-releases-of-the-signature-gate-00104)) |
| The operations: the preview, the releases, the refused downloads, the impact; `SignatureServices.Gate`, `.GateStore`, `.PreviewLimit` | [api/v1/signatures_gate.go](../../internal/api/v1/signatures_gate.go), [signatures_gate_lists.go](../../internal/api/v1/signatures_gate_lists.go), [signatures_services.go](../../internal/api/v1/signatures_services.go) |
| Every repository's releases and their filter by signer, a release's artifact name, the releases an impact lists and a block withdraws (Q-SIG-424) | [api/v1/signatures_gate_releases.go](../../internal/api/v1/signatures_gate_releases.go), `Gate.SignedBy` in [gate/impact.go](../../internal/signatures/gate/impact.go) |
| The members `refused`, `refusedReason` (a file, a version and its files, the version list) and `gate` (the signatures answers), each the repository's own gate (Q-SIG-203) | [signatures_gate_members.go](../../internal/api/v1/signatures_gate_members.go), [signatures_views.go](../../internal/api/v1/signatures_views.go), [signatures_versionlist.go](../../internal/api/v1/signatures_versionlist.go), `edge.SignatureView` |
| The Bastion's feed: a withdrawn release is `content` of its repository; a removed anchor, a block, a new anchor or a change of one whose event says `narrows`, the switch of project anchors are `content` of every gated repository (`BastionGatedRepositories`) and the virtual repositories above them | [bastionmain/feed.go](../../internal/bastionmain/feed.go) |
| The events' registration, the UI's labels | [audit/events_signatures.go](../../internal/audit/events_signatures.go), [audit-labels.ts](../../web/src/app/features/audit/audit-labels.ts) |

### What the screens of package 3 call

| Operation | For |
|---|---|
| `GET /api/v1/projects/{p}/repositories/{r}/signatures/preview?anchors=a,b` | the section's state line and the confirmation before a narrowing: `examined`, `artifacts`, `pass`, `pending`, `refused` per reason (`missing`, `untrusted`, `notChosen`, `invalid`, `blocked`, `notChecked`), `complete`, up to 20 `examples` (holding repository, path, package, version, reason); `anchors` absent is the stored setting, empty any anchor |
| `POST /api/v1/signatures/impact` with `{"anchor", "change"}`, `{"block": {"kind", "value", "issuer"}}` or `{"projectAnchors": false}` | the confirmation before removing, switching off or editing an anchor, blocking a signer, switching project anchors off: `artifacts`, `repositories`, up to 20 `byRepository`, `complete`, `bound` (`upper` for a change of material, and where a counted artifact waits for a new judgement: the end of a timestamping authority); ask nothing when `artifacts` is 0 |
| `GET /api/v1/signatures/refusals?repository=&reason=&cursor=` | the dashboard's **Refused downloads**: repository, format, path, package, version, sha256, reason, first and last refusal, count, the release since; its `releasedBy` and `reason` are null for a caller `internalCaller` refuses (Q-MAL-179), as in every list of releases |
| `GET`, `POST /api/v1/projects/{p}/repositories/{r}/signatures/releases`; `DELETE …/releases/{sha256}` | **Release for this repository** (`{"sha256", "reason"}`, `201`; `409 nothing_to_release`, `409 already_released`; `404` without read or for a digest the repository does not store) and **Withdraw release** |
| the member `signatures.refused` / `refusedReason` of the items answer, a version, its files and the version list | the fact **Signature** "Refused here", no **Download**, the banner of a refused version (`pending` shows nothing more) |
| the member `gate` of `GET …/versions/{v}/signatures` per repository and of `GET …/repositories/{r}/signatures?path=` | the accepted anchors (`ref`, `title`, `kind`, `scope`, `removed`; `null` where `readsRepositoryConfiguration` says no, `gateAnchors` is then not read, Q-SIG-2080), `decision`, `reason`, `passedBy` (`signature` with its id, or `release`); absent while the repository's gate is off |

### Tests and what they cost

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | a release at the serve point and in `Assess`, the preview in batches with chosen anchors and the limit, the impact of a removal, a block, a narrowing, the end of a timestamping authority, project anchors off and the limit (`gate`); the impact request and the preview's parameter, a version's summary, who is told the accepted anchors (`api/v1`, no document); the feed's mapping (`bastionmain`); the events' registration (`audit`) | milliseconds each; `gate` stays under a second | rows, snapshots and items built by the tests |
| Integration | area `signatures`, [gate_releases_test.go](../../test/integration/signatures/gate_releases_test.go): R-SIG-070 to R-SIG-073 in one test with one web replica and a worker | 5.6 s | files of a kilobyte, two OpenPGP keys of the test |
| Integration | area `backup`: a withdrawn release replayed into a restored database, within `TestR_SIG_041_…` | nothing measurable | a row and an entry |

The integration shard that runs `signatures` gains about 6 s; no other leg gains anything measurable. With 25 formats the cost is the same:
nothing here is per format.

## Stage 3, package 3: the screens (built)

The screens of R-SIG-074 (decisions Q-SIG-223 to Q-SIG-232 of the specification) on the operations above; no operation and no member was
added. What each state is decided from:

| Screen | Reads | Decides |
|---|---|---|
| A repository's section **Signatures** | the member `signatures` of the document; the preview (stored anchors) when the section opens; the project's anchors, and the installation's own for `settings:read` | off, on with any anchor (the warning of Q-SIG-76), on with chosen anchors (a stored reference neither list names is **Trust anchor not in use (removed or switched off)**), read-only parts for a writer without `repositories:write-config` or `vulnerabilities:triage` (the order of R-SIG-061, `gateOrder`), Debian (no controls), the checks off (the preview's `409 signatures_not_enabled`); a narrowing previews the draft (`?anchors=` the chosen references, empty for any) and asks when it refuses anything |
| A version's banner, its Files tab, a file's fact | the member `refused` and `refusedReason` of each file | a banner per refused file in the repository its content route names, "Refused here" with the reason, no **Download**; `pending` shows nothing more |
| The gate's block in a version's tab and a file's section | the member `gate` per repository; the repository's releases while `passedBy.kind` is `release` | the accepted anchors (no line for `null`), the decision, the release (by whom, when, why) with **Withdraw release**, an image's platforms signed through its index; under a refused index each platform's decision from `gate.platforms`, ten and **Show all N platforms** (Q-SIG-226) |
| The dashboard's **Refused downloads** and **Releases** | the refusals with `repository` and `reason`; one repository's releases | rows with **Release for this repository** or, released, **Withdraw release**, for the holder of `vulnerabilities:triage` |
| The questions of the admin page and a project's anchors | the impact of the change | the count and the repositories when it is above 0, else the screen's own question or none (`GateActions.askImpact`); a block asks inside its dialog |
| The client setup | the repository document; the project's anchors for the titles | the line above the snippets for a writer; none for the reduced view (Q-SIG-228) |

| What | Where |
|---|---|
| The API's operations and the fake's | [signatures-api.ts](../../web/src/app/api/signatures-api.ts), [fakes-signatures.ts](../../web/src/app/api/testing/fakes-signatures.ts) |
| The words of each reason, the state line, the questions of the preview and of the impact | [gate-words.ts](../../web/src/app/views/signatures/gate-words.ts) |
| The release's dialog, the withdrawal's question, the impact's question | [gate-release-dialog.ts](../../web/src/app/shared/signatures/gate-release-dialog.ts), [gate-releases.ts](../../web/src/app/shared/signatures/gate-releases.ts); the buttons at the gate's and the banner's place of a view (R-UI-223), [gate-act.ts](../../web/src/app/shared/signatures/gate-act.ts) |
| The gate's block | [signature-gate.ts](../../web/src/app/views/signatures/signature-gate.ts), placed by [version-signatures.ts](../../web/src/app/views/packages/version-signatures.ts) and [repository-file.ts](../../web/src/app/features/repositories/content/repository-file.ts) |
| The section and the order of R-SIG-061 | [repository-signatures.ts](../../web/src/app/features/repositories/repository-signatures.ts), [signature-gate-order.ts](../../web/src/app/features/repositories/signature-gate-order.ts); saved by `saveSignatures` of [repository-detail.ts](../../web/src/app/features/repositories/repository-detail.ts) |
| The banner and the Files tab | [package-version-view.html](../../web/src/app/views/packages/package-version-view.html), [package-version.ts](../../web/src/app/features/packages/package-version.ts); the repository of a file from its content route, `repositoryOfContent` of [files-api.ts](../../web/src/app/api/files-api.ts) |
| The dashboard | [signature-refusals.ts](../../web/src/app/features/vulnerabilities/signature-refusals.ts), [signature-releases.ts](../../web/src/app/features/vulnerabilities/signature-releases.ts), placed by [signature-findings.ts](../../web/src/app/features/vulnerabilities/signature-findings.ts) |
| The refusals' texts of the API | [problem-messages-signatures.ts](../../web/src/app/core/http/problem-messages-signatures.ts) (`signature_weakening_refused`, `signature_not_verified`, `signature_check_pending`, `signatures_not_enabled`); the release's dialog says `nothing_to_release` and `already_released` itself, since the malware scan's release has the same codes |
| The renders | [renders/screens.ts](../../web/e2e/renders/screens.ts): `repository-settings-signature-gate`, `setup-signature-gate`, `package-version-signature-refused`, `package-version-signature-gate-oci`, `files-signature-refused`, `security-signature-refusals`, and the states `impact` and `block-impact` of `admin-settings-signatures`; the gate off is the profile's real answer, the rest its answers changed in the browser (the profile gates nothing), and no row is written by SQL |

| Tier | What | Run time | Data |
|---|---|---|---|
| Web unit | [repository-signature-gate.spec.ts](../../web/src/app/features/repositories/repository-signature-gate.spec.ts): the section off (with axe), any anchor, chosen with a removed one, read-only for an Owner, Debian and the checks off, the question with the preview's numbers, the order; the banner of a refused file and none for a pending one, the release's dialog for its holder only; the dashboard's rows and their actions by right | eleven cases, about 0.4 s (1.6 s with the file's start) | the fake's answers |
| Web unit | the impact of a removal and of a switch-off in [signature-settings.spec.ts](../../web/src/app/features/settings/signature-settings.spec.ts) | two cases, milliseconds | the fake's answers |
| Renders | six screens and two states of a seventh: 31 states at three widths and in both schemes (186 pictures) | about 270 s of a browser (2026-11-22, shared machine), about 90 s of the job `ui-layout` at its three workers | answers changed in the browser |

## The interface for packages 2 and 3

### The candidate (`formats.SignatureCandidate`, [signatures.go](../../internal/formats/signatures.go))

| Field | Meaning |
|---|---|
| `Object` | The original: `Raw` bytes (at most `MaxSignatureRaw`), a `Blob` the detector knows by digest, or a `Path` of the event's repository; `Locator` inside the blob; `SHA256` the object's own digest when it is a part of the blob (an archive entry) |
| `Part` | The signature within the object: an OpenPGP packet, a layer of an OCI manifest, a countersignature |
| `Subject` / `SubjectPath` | The covered blob by digest, or a stored file of the event's repository whose blob it is |
| `SubjectName` | npm: `<name>@<version>` |
| `Role`, `SchemeHint` | As far as the detector can tell from what it read; the read may correct both (`Result.Role`) |
| `Source`, `Location` | The attachment: how the signature reaches its subject and where (an item path, or `path#pointer` in a document) |
| `SignedContent` | What a keyless scheme or NuGet hashes: the zero locator is the subject's bytes; `Blob`+`Locator` (`unsigned`, `cleartext`, `entry:<name>`) a view of a blob; `Raw` a message, whose SHA-256 the store keeps as `signed_digest` |
| `Publisher` | The publisher statement the format keeps beside the signature (PyPI's bundle `publisher`, npm's repository; R-SIG-080): a JSON object of at most `MaxSignaturePublisher` compact, nil for none; the core drops a candidate whose statement is no object or larger, and the store keeps it in `signatures.publisher`, part of the row's key (Q-SIG-457) |

### The store (`internal/signatures/store`, [store.go](../../internal/signatures/store/store.go))

| Method | For | What |
|---|---|---|
| `Resolve(ctx, tx, repoID, paths)` | the hook | What the paths of one repository hold now: a live file's blob, size and item, or a remote's stored document |
| `Record(ctx, tx, Batch)` | the hook, and package 3's management API (Ansible's posted signatures) | Objects and signatures once, but an object a batch names with a more exact scheme (a known one over `unknown`, `notation-cose` over `notation-jws`) is renamed and its signatures checked anew: `pending`, verdict and trust rows gone, due at the batch's priority, an arrival counted, the named rows with the batch's role (Q-SIG-497); attachments replaced of the batch's own `Sources` only (the hook: the eight a detector names; the API: `upload`; none: nothing replaced, Q-SIG-217); at most `MaxPerSubject` per subject; an object above `MaxObjectSize` is born `malformed`, `limits_exceeded`, not due (Q-SIG-49); calls `Options.Wake` |
| `BlobArrived(ctx, tx, blob, carriers)` | the hook | Makes the signatures waiting for the blob due: as their subject, their object, or the layer of one of `carriers` (the format's `SignatureCarriers`); adds one to `arrivals` of each of those and of every due row of the blob (Q-SIG-494) |
| `RecordOrigin(ctx, tx, Origin)` | the hook | The origin of an uploaded item, with a CI job's claims |
| `Due(ctx, tx, limit)` | package 2's job | Locks due rows whose `not_before` passed, by priority and time, `SKIP LOCKED` |
| `DueChecks(ctx, limit, inFlight)` | package 2's job | The due rows not in flight, with their objects, `arrivals`, `SubjectStored` and `ObjectStored` (the object has bytes of its own or its item blob a row; Q-SIG-496) |
| `RecheckUpstreamKeys(ctx, tx, repoID, emptied)` | a save of a remote's `upstreamKeys` (`RemoteDeps.OnUpstreamKeysChanged`), a preset's reconcile | Makes the remote's `signature_mismatch` signatures and, unless no key is left, its `no_key` ones due at priority 3, and wakes the job when it made any due (Q-SIG-80720); the journal's replay runs its statement `SignatureRecheckUpstreamKeys` itself |
| `RecheckStoredKeys(ctx, tx, repoID, folder)` | `KeysStored` of the data ports of npm (the keys document) and Terraform (a platform's download answer), from `OnFill` | The same for keys a fill stores with other content, for what the remote attaches below `folder`, `""` for all; locks the due rows too, so that it is ordered with a verdict (Q-SIG-80730), as `RecheckVSXKey` does for a VS Code extension's key |
| `Record`, `AddParts` | a fill or a publish, a check of an object's first part | A signature, or a further part of its object, that a remote whose upstream keys the check reads attaches for the first time is due again at priority 3 where it is `no_key` or `signature_mismatch` (`SignatureRecheckAttached`, `SignatureCopyPartAttachments`, Q-SIG-81550) |
| `Record`; `copySignatures` of [items/copy.go](../../internal/items/copy.go) | a fill or a publish; a copy | A `sigstore-bundle` signature that is `signature_mismatch` and that the repository attaches for the first time is due again at priority 3, since a further project may reach it (`SignatureRecheckMismatchAttached`, `CopyRecheckMismatch`, Q-SIG-95520); a copy wakes nothing for it, the task `signature-verify` takes it at its next run |
| `RecheckAddedMembers(ctx, tx, project, virtualID, members)` | a save that lists further repositories of `upstream` in a virtual one (`RemoteDeps.OnUpstreamMembersAdded`) | A `sigstore-bundle` signature that is `signature_mismatch` and that the project starts to reach by them is due again at priority 3 where the project holds a public-key anchor that is on, and the job is woken when one is (`SignatureRecheckMismatchMembers`, Q-SIG-95520); while project anchors are on, `Options.WakeTrustReach` queues the project's run of `signature-trust` (Q-SIG-124350) |
| `ReachedRepositories(ctx, project)`, `AwaitChecks(ctx, repoID, limit)`, `RecheckReached(ctx, project)`, `TrustReachBatch(ctx, tx, project, repoID, afterID, epoch, limit)` | the job `signature-trust` for one project (`RunTrustReach`) | The repositories a project reaches; a wait for the checks that hold a due signature of one; the refuted signatures of all of them due again, as for a new key of the project; the next signatures of one without a current row of the project (Q-SIG-124350) |
| `KeysInForce(ctx, tx, id, source)` | package 2's job, before `WriteCheck` | Shares the settings' locks of the remotes that attach the signature and the keys of their rows, locks its row, and reports whether its upstream keys are still those of `source` (`UpstreamKeys`) |
| `SetResult(ctx, tx, id, scheme, Result)` | `WriteCheck` | State, reason, role, predicate, signer, key IDs, signed digest, times; no longer due; written only while the object holds the scheme the check read (Q-SIG-497), and reports whether it was |
| `Defer(ctx, tx, Deferral)` | package 2's job | An attempt spent, a wait for the subject (`pending`, `subject_missing`, not due), or `failed`; written only while `arrivals` is the `Check.Arrivals` the check read, and reports whether it was |
| `RemoveOrphans(ctx, tx, limit)` | package 2's job | Signatures without an attachment, then objects without a signature |
| `Object`, `Signature`, `BySubject`, `Attachments`, `AttachmentsUnder`, `Origin` | package 2's API and job | The rows of an object, a signature, a subject, a signature's attachments, a repository's attachments under a package or image name, an item's origin |

`Record` leaves out a candidate whose names or places the columns do not take, with one line to `Options.Log` (Q-SIG-68640).
`Options` takes `MaxObjectSize` and `MaxPerSubject` (0: the defaults of R-SIG-013) and `Wake`; package 2 sets them from
`signatures.max_object_size`, `signatures.max_per_subject` and the job's wake when it adds the configuration of R-SIG-040.

The purge of a retired well-known repository (R-REPO-067 step 5) deletes the repository's `signature_attachments` as content
(migration 00093, [database.md](database.md#the-purge-of-a-retired-repositorys-signature-attachments-00093)) and leaves the signatures
and objects to `RemoveOrphans`; `artifact_origins` goes with the items it removes first.

### What each format's detector hands over

| Format | Event | Candidates |
|---|---|---|
| OCI ([signatures.go](../../internal/formats/oci/signatures.go)) | a `_manifests/` item; a `_tags/` item or a remote's tag document whose name is an attachment tag | A referrer (a manifest with `subject`): object the manifest (blob, part = the layer index), scheme and role by artifact type, layers and the predicate annotation, source `referrer`; BuildKit's attestation entries of an index: object the entry's manifest, subject `vnd.docker.reference.digest`, `index_entry`, location `path#/manifests/<i>`; a referrers tag: each listed manifest, `referrers_tag`; `.sig`: one per layer, `.att`: one per layer by predicate, `.sbom`: one attachment, all `cosign_tag`; at most 32 per event (Q-SIG-48) |
| npm ([signatures.go](../../internal/formats/npm/signatures.go)) | a remote's package document; a local publish's `.sigstore` companion; a remote's attestations document at `-/npm/v1/attestations/<name>@<version>` (Q-SIG-51) | Each `dist.signatures` entry: `Raw` the entry, subject the SHA-256 of `<name>@<version>:<integrity>`, `SubjectName`, `SignedContent.Raw` the message (Q-SIG-50); the bundle: `provenance` of `SubjectPath` the tarball, `sibling` (Q-SIG-217); each attestation: `Raw` the bundle, role by predicate type, subject path the tarball |
| NuGet ([signatures.go](../../internal/formats/nuget/signatures.go)) | a `.nupkg` item (push or fill) | The entry `.signature.p7s`: object the package blob with locator `entry:.signature.p7s` and the entry's SHA-256, part 0 with the role its commitment type gives, parts 1… the repository countersignatures; subject the package; signed content `unsigned`; `embedded` |
| Debian ([signatures.go](../../internal/formats/deb/signatures.go)) | a remote's `dists/<suite>/InRelease`, `Release.gpg`, `Release` | One per OpenPGP signature packet, `registry`, `release`: InRelease with signed content `cleartext`; Release.gpg with subject path `Release`; Release names `Release.gpg` beside it by path (its first signature; the read finds the others) |
| Ansible ([signatures.go](../../internal/formats/ansible/signatures.go)) | a remote's version document | Each `signatures[]` entry: `Raw` the armored signature, one candidate per packet, subject `artifact.sha256`, signed content `entry:MANIFEST.json`, `registry` with a `signing_service`, else `publisher`; `document` at `path#/signatures/<i>` |
| generic ([signatures.go](../../internal/formats/generic/signatures.go)) | every item | A signature file (`.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig`, longest suffix): object itself, subject path the file beside it, scheme sniffed from the content, one per OpenPGP packet; every file: the five signature files that may stand beside it, by path; `sibling` |
| PyPI ([signatures.go](../../internal/formats/pypi/signatures.go)) | a `<file>.provenance` item | Each attestation of each bundle: object the provenance with locator `#/attestation_bundles/<b>/attestations/<a>` and the attestation's SHA-256 and size, part 0; `pep740`; subject path the file beside it, `SubjectName` its name; role `provenance` for SLSA provenance, else `publisher`; the bundle's `publisher` as the statement; `sibling`; at most 32 per event |
| apk ([signatures.go](../../internal/formats/apk/signatures.go)) | a stored `.apk` | A v2 package: one per `.SIGN.<type>.<key>` member, object the member's compressed bytes, `apk-rsa`, subject the package, signed content the package with locator `apk-control`; a v3 package: one per signature block, `unknown`; `embedded`, role `publisher`; none for `APKINDEX.tar.gz`, `Packages.adb` or a key file |
| RubyGems ([signatures.go](../../internal/formats/rubygems/signatures.go)) | a stored `.gem`; its `<full>.gem.attestations.json` | A signed `.gem`: one candidate, `Raw` its `data.tar.gz.sig`, `gem-x509`, `publisher`, subject the `.gem`, embedded; the attestations: one per bundle, object the file with locator `#/<i>` and the bundle's SHA-256 and size, `sigstore-bundle`, `provenance`, subject path the `.gem` beside it |
| Terraform ([signatures.go](../../internal/formats/terraform/signatures.go)) | a provider version's `SHA256SUMS.sig`: a publisher's upload or a remote's stored upstream file | One per OpenPGP packet, subject path the `SHA256SUMS` beside it; `publisher` for an upload (Q-SIG-440), `registry` for a remote's (Q-SIG-499); Quader's own `SHA256SUMS` and signature are not detected (Q-SIG-31) |
| Helm ([signatures.go](../../internal/formats/helm/signatures.go)) | a stored `<archive>.prov` | One per OpenPGP packet, `publisher`, subject the archive whose SHA-256 the signed text names (checked at the upload, R-HELM-023), signed content the cleartext; `sibling` |
| Maven ([signatures.go](../../internal/formats/maven/signatures.go)) | a stored file; an `.asc` | An `.asc`: one per OpenPGP packet (`unknown` for one that is none), `publisher`, subject the file beside it by path; every file: the `.asc` that may stand beside it, by path; `sibling` |
| RPM ([signatures.go](../../internal/formats/rpm/signatures.go)) | a stored package | One per OpenPGP signature of its signature header (lead and header read, at most 64 KiB), `publisher`, subject the package, signed content its header (Q-SIG-510); `embedded` |
| CRAN ([signatures.go](../../internal/formats/cran/signatures.go)) | a stored package file | A package with `SHA256.sig`: one candidate, `Raw` the signature, `openpgp`, `publisher`, subject the package, signed content the package with locator `r-sha256`, embedded; none for an index |
| Conan ([signatures.go](../../internal/formats/conan/signatures.go)) | a stored `conanmanifest.txt`; its `metadata/sign/pkgsign-signatures.json` | One candidate from either: object the plugin's file by path, `unknown`, `publisher`, subject path the manifest of its revision; `sibling`. The read finds one signature per entry of the file, at most 16 |
| Every format whose declaration sets `None` ([format-capabilities.md](format-capabilities.md#signatures), with each reason) | none | `NoSignatures` with the reason of the format's row of R-SIG-002 (ClamAV's container signature is checked by the malware scanning's import and shown as the version's verification, Q-SIG-96) |

## What the later packages build

- **Package 2** (verification and trust): built, above.
- **Package 3** (the formats' wire behaviour): built, above.
- **Package 4** (the screens): built, [web-ui.md](web-ui.md#the-signatures-screens). It added to the API the format descriptor's
  `signatureKinds` (the kinds of each format's declaration, Q-SIG-127) and made `signatures` a member an administrator sets on a well-known
  repository of `upstream` (Q-SIG-128, [upstream_managed.go](../../internal/repository/upstream_managed.go)).
- **Stage 2:** all four packages built, below.
- **Stage 3:** packages 1, 2 and 3 built, above; the screens of R-SIG-074 call the operations listed in
  [What the screens of package 3 call](#what-the-screens-of-package-3-call).

## Stage 2: Quader signs

Stage 2 of [signatures.md](../spec/signatures.md#quader-signs-stage-2) (R-SIG-044 to R-SIG-060, [ADR-230](../decisions.md#adr-230--quader-signs-with-one-identity-per-installation-npms-registry-signatures-and-a-receipt-attestation-of-every-artifact-signed-in-the-worker))
is built in four packages: (1) the signing identity with its chart, its API, events, metrics and alerts, and the frame of the job
`signing` (built, below); (2) npm's registry signatures of local versions and the local keys endpoint (built, below); (3) the receipt
attestations with the contract's `AttestationSubjects` (built, below); (4) the screens: the section **Signing identity** of the admin area
and Quader's own signatures in the details of a version, a file and an image (both built, below). The decisions of package 1 are Q-SIG-145
to Q-SIG-155, those of package 2 Q-SIG-156 to Q-SIG-163, those of the section Q-SIG-170 to Q-SIG-176, those of package 3 Q-SIG-180 to
Q-SIG-191, those of the second half of the screens Q-SIG-233 to Q-SIG-239.

### What has to be in your head first

- **One identity per installation, over time a row per key and certificate** (`signing_identities`): `pending` (an uploaded key with its
  request), `announced` (listed before it signs), `current` (the one that signs), `previous` (signed until `expires_at`), `retired`
  (withdrawn). The moves are a table ([states.go](../../internal/signing/states.go), Q-SIG-145); a retired identity never comes back.
- **Two ways in, Helm wins.** The files of the Helm values (a Secret mounted into the worker pods alone) are read by the worker's watcher
  and registered with the source `configuration`; their private key is never stored. The admin area's key request makes a key in the
  `api` replica, seals it with the key ring under the row's id (`signing_identities.sealed_key`) and forgets it. While the configuration
  names files (`signing.identity.cert_file`), uploads, key requests and removals answer `409 signing_identity_managed`.
- **Only the worker opens a key.** `internal/signing/key` seals (for the store) and opens and reads the key file (for the job's holder);
  `internal/archtest` (`CheckSigningKey`) holds its importers to the store, the job and the composition root, and the composition root
  builds the holder and the job on the roles worker and all only.
- **Announce, then switch.** A new identity beside the current one is `announced` for `signing.identity.announce_period`; the job switches
  it in one transaction that locks every identity row exclusively. A signing transaction holds the current identity's row shared
  (`store.HoldCurrent`), so no signature is written after its identity's switch; the first identity of an installation is current at once.
- **The public parts are a snapshot.** Every replica answers the trusted root, the chain and npm's keys of a local repository from
  `store.Snapshot`, which the change area `signing_identities` refreshes.
- **A signature of Quader's is a row of stage 1's store.** npm's registry signature is a `signatures` row with `identity_id`, attached
  `issued` to the version's tarball; Quader never checks it (no trust row, never due), stage 1's batches never replace it (no batch speaks
  for `issued`, Q-SIG-217), and the documents
  render it while its identity is listed.

### Package 1 (built)

| What | Where |
|---|---|
| The key types (`KeyType`, `KeyTypeOf`, the hash of each, `SignsNPM`, `NewKey`; [keytype.go](../../internal/signing/keytype.go)), the vocabulary (states, sources, kinds, reasons, priorities), `Identity`, the checks of R-SIG-045 (`ParseChain`, `Chain.Check`, `Refusal`), `ParseKey`, the key request (`KeyRequest.Normalized`, `CertificateRequest`), npm's keyid and keys document (`NPMKeyID`, `NPMKeys`), the trusted root and the chain (`TrustedRoot`, `ChainPEM`), the moves (`CanMove`) | [internal/signing](../../internal/signing/signing.go) |
| The private key: the sealed column, `Seal`, `Open`, `Load`, `ReadFile`, `Reseal` (the walk of `secrets-reencrypt`), `Private` that renders nothing | [internal/signing/key](../../internal/signing/key/key.go) |
| The store: the reads (`Identities`, `Overview`), the API's writes (`CreateKey`, `UploadCertificate`, `Import`, `DiscardPending`, `Remove`, `Retire`), the worker's (`RegisterFiles`, `RecordRefusal`, `ConfigurationGone`, `SwitchDue`, `HoldCurrent`), the work (`Enqueue`, `DueWork`, `LockWork`, `DoneWork`, `DeferWork`, `Backlog`, `RetryFailedDaily`, `ClaimFailedReport`, `Discovery`, `SetDiscovery`), the events and journal entries, the replay of a removal and a retirement, the snapshot | [internal/signing/store](../../internal/signing/store/store.go): `files.go`, `work.go`, `events.go`, `journal.go`, `snapshot.go`; [queries/signing.sql](../../internal/meta/postgres/queries/signing.sql), migration 00101 ([database.md](database.md#the-signing-identity-and-the-job-signing-00101)) |
| The job `signing` (queue `signing`, coalesce, 3 attempts, task `*/10 * * * *`, the declared `job.SigningKind`), `job.Kind`, the key holder, the watcher of the files, the metrics | [internal/signing/job](../../internal/signing/job/job.go): `kinds.go`, `holder.go`, `watcher.go`, `metrics.go` |
| The test CA: a root, an intermediate (P-256, or the keys given to `NewCAOf`, such as RSA ones) and code-signing leaves for a key of any type, a leaf for a PKCS#10 request; `TestKey`, the keys of the other types (P-384, and RSA 3072 and Ed25519 for the refusals) read from `testdata` instead of generated | [internal/signing/signingtest](../../internal/signing/signingtest/signingtest.go) |
| The events | [audit/events_signing.go](../../internal/audit/events_signing.go) |
| The API | [http-api.md](http-api.md#the-signing-identity-r-sig-055), [signing_api.go](../../internal/api/v1/signing_api.go) |
| The configuration and the chart | [config/signing.go](../../internal/config/signing.go); the chart's `signing.identity` ([_signing.tpl](../../deploy/helm/quader/templates/_signing.tpl), [signing-certificate.yaml](../../deploy/helm/quader/templates/signing-certificate.yaml)) and the four alerts; [helm-chart.md](helm-chart.md) |
| The wiring: the area `signing` (the store and the snapshot on every role; the holder, the watcher and the job where jobs run), the kind and the task, the re-encryption walk | [app/wire_signing.go](../../internal/app/wire_signing.go), [app/wire_api.go](../../internal/app/wire_api.go) `registerSecretsReencrypt` |

### The flow of an identity

1. **The files:** the watcher (`job.Watcher`) reads `cert_file`, `key_file` and `ca_file` at the worker's start and every
   `reload_interval`, compares their content, checks a changed pair (`ParseChain`, `key.ReadFile`, `Chain.Check`), puts its key into the
   holder (the newest and the one before it, Q-SIG-153) and calls `store.RegisterFiles`; a refused pair goes to `store.RecordRefusal`
   (once per content). A worker that starts with no file named calls `store.ConfigurationGone`.
2. **The upload:** `CreateKey` writes the pending row with the sealed key and the request; `UploadCertificate` checks the CA's
   certificate against the stored public key and installs it; `Import` checks, seals and installs in one call.
3. **Installation** (`store.installed`): `announced` beside a current identity, `current` when none is or the announce period is 0; the
   event `signing.identity.installed`, the change area, the wake-up of the job.
4. **The job** switches an announced identity once its period passed (`SwitchDue`, `signing.identity.switched`) and enqueues itself for
   the end of a period it saw; then, with signing on, a registered kind and the current key in this worker's holder, it runs discovery
   and the due work. A key that does not open fails the run, which the job's back-off retries within seconds (Q-SIG-522); so does a
   worker whose files lack the current identity's key, until the job's last attempt, which skips and wakes the job at the switch
   (Q-SIG-523). The declared `job.SigningKind` carries the 3 attempts, so a woken job's row equals the task's (Q-ARCH-1392).
5. **Remove** makes the current uploaded identity previous; **retire** withdraws a previous one and drops its sealed key; both carry the
   journal flag, and the replay re-applies them after a restore.

### What the next packages call

| Need | Call |
|---|---|
| Write work in the commit's transaction (an npm publish: `WorkNPM`, priority 0, reason `upload`; an attestation subject: `WorkAttestation`, priority 1 or 2) | `(*store.Store).Enqueue(ctx, tx, kind, reason, priority, itemIDs, delay)`; it wakes the job |
| Sign one row | register a `job.Kind{Name, Sign, Discover}` in `job.Options.Kinds` ([wire_signing.go](../../internal/app/wire_signing.go)); `Sign(ctx, tx, session, work)` runs in a transaction that holds the current identity's row, with `session.Identity` and `session.Key.Signer()`; return an `internal/errs` error to spend an attempt with its code |
| Find what lacks a signature | `Kind.Discover(ctx, current, after, limit)`: write work for the items after the cursor, answer the last item id |
| Follow a change of the identities in what is served (package 2) | `Kind.Served(ctx, ids)`: called once per run before any work, whatever the identity's state and `signing.enabled` |
| Write a signature of Quader's (package 2) | `(*sigstore.Store).RecordIssued(ctx, tx, sigstore.Issued{…})` in the operation's transaction; `DetachRetiredIssued` before it for a version signed again |
| npm's keys document of a local repository | `signing.NPMKeys(identities)` over `(*store.Snapshot).Identities` |
| The identity a stored signature was made with | `signatures.identity_id` (migration 00101), counted by a retirement |
| The trusted root and the chain | `signing.TrustedRoot`, `signing.ChainPEM` (served at `/api/v1/signing/trusted-root.json` and `/chain.pem`) |

### Tests and what they cost

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | `internal/signing`: each row of R-SIG-045 with a passing and a failing sample, the state table, npm's keyid against npmjs's published keys, the keys document per state, the trusted root (one authority per chain, read back by sigstore-go), the key request, the import of the key forms and the refusal of an RSA key in each; `internal/signing/key`: the seal under its own row alone, the key file; `internal/signing/job`: the order, a transaction refused after a switch or an expiry, the attempts and `signing.failed`, a key that opens only on the retry, a worker without the key of the files that leaves the run to one that holds it, the frame without a kind, the watcher's load, rotation and refusal, the key that renders nothing; `internal/config`, `internal/audit`, `internal/archtest` (`CheckSigningKey`, R-SIG-014 for the signing tree), `internal/app` (the roles that build a signer; the kind registered with its declaration, `TestR_ARCH_016_EveryDeclaredKindIsRegisteredWithItsDeclaration`); the API's permissions, shapes and public material | about 0.5 s for the three signing packages, about 1.5 s for the API's two tests | certificates and P-256 keys made by the tests, the other keys read from 2.9 KiB of testdata |
| Chart | the Secret in the worker pods alone, the Certificate, both sources refused, nothing without one; the four alerts and their promtool tests | about 0.5 s and 1 s | rendered YAML |
| Integration | area `signing` ([signing_test.go](../../test/integration/signing/signing_test.go)): the files loaded, rotated and refused without a restart; the key request, the CA's certificate, a mismatch, an import, the switch, retire and remove, the permissions, the public material, no key material in an answer, an event or a log | 11.6 s for the package (5.8 s and 4.4 s, the rest the stack), shard `d` | certificates of a kilobyte |
| Integration | area `backup`: the replay of a removal and a retirement into a restored database | 0.7 s, shard `c` | rows |

No end-to-end leg. The integration area `signing` runs in the shard its weight gives it (`make integration-shards`).

### Package 2 of stage 2 (built)

npm's registry signatures of local versions and the local keys endpoint (R-SIG-048 to R-SIG-050 for npm, R-SIG-054's store, R-SIG-055's
signatures answers); the decisions are Q-SIG-156 to Q-SIG-163 of the specification.

| What | Where |
|---|---|
| The message, the signature and pacote's check in Go (`NPMMessage`, `SignNPM`, `NPMSignature.Entry`, `VerifyNPM`), the identities whose signatures the documents serve (`NPMServed`) | [internal/signing/npm.go](../../internal/signing/npm.go) |
| The kind `npm`: `Sign` (the version's package locked, its other due rows taken, every unsigned version signed, the revision raised once), `Discover`, `Served` (the revision raise when the served set changes, the retired identity's versions queued) | [internal/signing/npmsign](../../internal/signing/npmsign/npmsign.go), [queries/signing_npm.sql](../../internal/meta/postgres/queries/signing_npm.sql) |
| The frame's `Kind.Served`, called once per run | [job/kinds.go](../../internal/signing/job/kinds.go), [job/job.go](../../internal/signing/job/job.go) `served` |
| The work of a publish while an identity is current, for npm one with a P-256 key (`EnqueueWhileCurrent`), the stored served set (`Served`, `SetServed`) | [store/work.go](../../internal/signing/store/work.go), [queries/signing.sql](../../internal/meta/postgres/queries/signing.sql) |
| A signature of Quader's in stage 1's store (`RecordIssued`, `DetachRetiredIssued`, `SourceIssued`); the batches and the trust job leave it alone; the views name the identity (`View.IssuedBy`) | [store/issued.go](../../internal/signatures/store/issued.go), [queries/signatures.sql](../../internal/meta/postgres/queries/signatures.sql) `SignatureReplaceAttachments`, [queries/signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql) `SignatureTrustMissing`, `SignatureTrustStale`, `SignatureViews` |
| The documents' `dist.signatures` and the keys of a local and a virtual repository | [npm.md](npm.md#signatures-signaturesmd-r-sig-028) |
| The API's `source: "issued"` and `issuedBy` | [http-api.md](http-api.md#the-operations-of-signatures-r-sig-034), [signatures_views.go](../../internal/api/v1/signatures_views.go) |
| The tab **Signatures** of a version: an `issuedBy` entry carries no badge of its own (Q-SIG-1); its words are the second half of the screens' (below) | [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts) `entryBadgeState`; the fake `issuedNpmEntry` ([fakes-signatures.ts](../../web/src/app/api/testing/fakes-signatures.ts)) |
| The wiring: the kind on the roles that run jobs (`npmSigningKind`), the npm data port's `RegistrySigning` (`npmSigningPort`: the keys from the snapshot, the work of a publish) | [app/wire_signing.go](../../internal/app/wire_signing.go), [app/wire_formats.go](../../internal/app/wire_formats.go) |
| Migration 00103: the source `issued`, `signing_settings.served` | [database.md](database.md#npms-registry-signatures-00103) |

#### The flow of a version

1. **Publish.** The npm data port's `Publish`, in the commit's transaction, calls `RegistrySigning.Published` with the tarball's item:
   `EnqueueWhileCurrent` writes the row (`npm`, `upload`, priority 0) while `signing.enabled` is true and an identity with a P-256 key
   (npm's keyid) is current, and wakes the job (Q-SIG-158, Q-SIG-429); under another key discovery queues the version once a P-256 identity
   is current again. A restore from the trash writes the same row for each restored tarball without a served signature
   (`SignRestored` of the port, `RegistrySigning.Restored`, `store.EnqueueUnsignedNPM` over `SigningNPMUnserved`; Q-SIG-507).
2. **Sign.** The job's operation holds the row and the current identity's row shared; `npmsign.Sign` locks the package
   (`SigningNPMLockPackage`), takes the package's other due npm rows that no other operation holds (`FOR UPDATE SKIP LOCKED`, at most 999),
   signs every one of those versions that a document holds and that carries no served signature (`SigningNPMUnsigned`), removes a retired
   identity's attachment of each, records the signature (`RecordIssued`), deletes the other rows it signed, and raises the package's
   revision and `time.modified` once with the signal `metadata_changed` (Q-SIG-157).
3. **Serve.** `NPMLocalDocument` and `NPMLocalVersion` read, per version, the JSON array of the tarball's `issued` signatures of the scheme
   `npm-registry` whose identity is current or previous while one is current (Q-SIG-159), and those identities (`served`), which the
   document's validator names (Q-SIG-28270); `document.prepare` sets `dist.signatures` from it.
   The keys endpoint of a local repository answers `signing.NPMKeys` of the snapshot (`npmSigningPort.Keys`); a virtual repository adds it
   once, for its first enabled local member.
4. **Follow the identities.** Every run of the job calls `npmsign.Served` before any work: the served set of `signing.NPMServed` against
   `signing_settings.served`; a difference raises every package whose versions carry a signature of an identity that joined or left, 1,000 per
   transaction, and queues a retired identity's versions (`retired`, priority 2) while the current identity signs npm (Q-SIG-429); then the
   set is stored (Q-SIG-160).
5. **Discovery** (`npmsign.Discover`) walks the tarballs of the live versions of local repositories in item order and queues those without a
   served signature (`discovery`, priority 3): what was published before the identity, what a retirement left, what a restore of a
   database loaded.

#### Tests and what they cost

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | `internal/signing`: a signature of `SignNPM` verified by pacote's check in Go and refused for another message, key or a cut signature; `NPMServed` per combination of states. `internal/signing/job`: `Kind.Served` once per run with signing on, off and without a current identity, its error failing the run. `internal/formats/npm`: the keys of a local repository with and without keys, a virtual repository's union in member order with a disabled local member and with remotes alone, `dist.signatures` in the full, the abbreviated and the version document, the publish handing the tarball's item, a restore handing the restored tarball (Q-SIG-507). `test/npmstub`: the control call `POST /-/stub/keys` | see R-SIG-060 of the specification | keys made by the tests, documents of bytes |
| Integration | area `signing` ([npm_test.go](../../test/integration/signing/npm_test.go)): no signature and no keys before an identity; discovery signs an earlier version; a publish signed 0.33 s after its answer; the documents of `npm-local` and `npm-all` verified with pacote's check against each one's keys; the keys of `npm-all` and `npm-remote`; the signatures answer's `issued` and `issuedBy`; the gate of `npm-local` refusing the tarball Quader signed as `missing` while the document keeps the signature; a rotation, a retirement (with a version in the trash meanwhile, signed again after its restore) and a removal; and, in `TestR_SIG_046_…`, a publish signed with the key of the files of the Helm values | 5.3 s for the new test and under a second added to `TestR_SIG_046_…` (the area 11.6 s before, about 17 s now), shard `b` | packages of a few hundred bytes, the npm stub |
| End to end | `e2e (npm)`, [npm_signing_test.go](../../test/e2e/npm_signing_test.go): npm publishes to `npm-local` through a virtual repository of its own, a project installs it and left-pad of the test upstream, and `npm audit signatures` verifies both | see R-SIG-060 | a package of a few hundred bytes, left-pad's recorded tarball |

### Package 4: the section Signing identity (built)

The first section of **Admin area › Settings › Signatures** (R-SIG-056, first bullet; Q-SIG-70). It reads `GET /api/v1/signing/identity`
once per page load and after each write, and decides every state from that answer alone:

| State of the answer | What the section shows |
|---|---|
| `current` null, `managed` false, no `pending` | the sentence that Quader signs nothing; for `security-settings:write` **Create signing key**, and **Import key and certificate** behind **More options** |
| `pending` set | its subject, when and by whom the key was made, the request in a file window with **Copy** and **Download** (`quader-signing.csr`), the sentence about the CA, **Upload certificate** and **Discard** |
| `pending` set | its subject, when and by whom the key was made, the request in a file window with **Copy** and **Download** (`quader-signing.csr`), the sentence about your CA, **Upload certificate** and **Discard** |
| `current` of the source `upload` | "Uploaded in the admin area" with who and when, the facts, **Download chain**, **Download trusted root**, **Replace** (not while a key is pending or announced) and **Remove**; **Import** behind **More options** (Q-SIG-172) |
| `current` of the source `configuration`, or `managed` | "From the Helm configuration" and the facts, no control; a `refused` pair as a red line with its check in plain words (Q-SIG-173), the server's sentence under **Technical details** (R-UI-214) |
| an identity without `npmKeyId` (a key that is not P-256) | the fact **Key** with the type and the sentence that npm packages are not signed with it, in place of **npm key ID** (Q-UI-1868) |
| `announced` set | its facts under **Announced**, with the time of its switch |
| `previous` not empty | **Previous identities**, closed, with **Retire** and the question of R-SIG-056; a stored upload under the Helm values reads "Not in use" |
| `enabled` false | a note that `signing.enabled` is false |

| What | Where |
|---|---|
| The API: the overview and the six writes, the public material's addresses | [signing-api.ts](../../web/src/app/api/signing-api.ts); the fake [fakes-signing.ts](../../web/src/app/api/testing/fakes-signing.ts) |
| The section and its facts | [signing-identity.ts](../../web/src/app/features/settings/signing-identity.ts), `.html`; placed by [signature-settings.html](../../web/src/app/features/settings/signature-settings.html) |
| The dialogs **Create signing key** (and **Replace**, with **Key type** behind **More options**, Q-UI-1867, Q-UI-1869), **Upload certificate**, **Import key and certificate**, and the drafts they keep for a recent sign-in (Q-SIG-174) | [signing-dialogs.ts](../../web/src/app/features/settings/signing-dialogs.ts) |
| The words: the validity (amber from 14 days, `signingValidity`), the checks of R-SIG-045 in plain words (`signingCheckText`, `signingRefusalText`, `signingFieldError`), the states and sources | [signing-words.ts](../../web/src/app/shared/signatures/signing-words.ts) |
| The refusals of R-SIG-055 (`signing_identity_managed`, `signing_identity_pending`, `signing_key_mismatch`, `signing_no_pending_key`, `signing_identity_announced`, `signing_identity_exists`, `signing_identity_not_previous`, `signing_key_in_use`) | [problem-messages-signatures.ts](../../web/src/app/core/http/problem-messages-signatures.ts) |
| The renders: the screen `admin-settings-signing` (as the administrator and the auditor) with the walk `signingIdentity`, whose states are the profile's answer changed in the browser (Q-SIG-175); the Helm values' identity has a P-384 key, so its picture shows the sentence about npm, and its refused pair an RSA key | [renders/signing.ts](../../web/e2e/renders/signing.ts), [renders/screens.ts](../../web/e2e/renders/screens.ts) |

| Tier | What | Run time | Data |
|---|---|---|---|
| Web unit | [signing-identity.spec.ts](../../web/src/app/features/settings/signing-identity.spec.ts): without an identity as the writer (with axe) and read-only; a pending key, its request and **Discard**; an upload with the amber validity, **Replace**, **Remove** and **Retire** with the spec's question; the red "expired" read-only; the Helm values with a refused pair; the key request's defaults and a refused chain under its field; since 2026-12-09 the key type's field with P-256 its value and the type sent, and a P-384 identity's sentence about npm | eleven cases, about 0.5 s (1.3 s with the file's start) | the fake's answers |
| Renders | `admin-settings-signing`: five states as the administrator, four as the auditor, at three widths and in both schemes (54 pictures) | 48 s and 39 s of a browser (measured on 2026-11-21 on a shared machine), about 30 s of the job `ui-layout` at its three workers | answers changed in the browser |

Quader's npm signature and its receipt in the details of a version and a file are the second half of package 4 (below), which also gave
the section its backlog line. The client setup's tab **Verify** is package 3's (below).

### Package 3: the receipt attestations (built)

Every artifact a user's repository receives gets Quader's signed receipt (R-SIG-051 to R-SIG-055; the decisions Q-SIG-180 to Q-SIG-191).

| What | Where |
|---|---|
| The contract: `SignatureAdapter.AttestationSubjects`, `AttestationItem`, `AttestationSubject`, `AttestNoneFor`, the declaration's `Attests` and `AttestsNone`, `NoSignatures(reason, attestsNone)`, `ContractVersion` 10; the optional `AttestationReferrer` with `ReferrerFile` and the reasons `ReferrerHidesSignature`, `ReferrerNoAPI` | [formats/signatures.go](../../internal/formats/signatures.go), [formats.go](../../internal/formats/formats.go) `checkSignatures` |
| Each format's subjects | `internal/formats/<id>/signatures.go` `AttestationSubjects`; OCI [signatures_attest.go](../../internal/formats/oci/signatures_attest.go) (top-level manifests from `GateFacts`, the blobs whose verdicts count) |
| OCI's referrer: placement (local, no `.sig`/`.att` tag), the files (empty config, the bundle, the manifest of cosign 3's form), `attestationCommit` admitted by `OnCommit` | [oci/signatures_referrer.go](../../internal/formats/oci/signatures_referrer.go), [oci/hooks.go](../../internal/formats/oci/hooks.go) |
| Kit check 18: `GateCase.Attested`, the defect `AttestsSignature` | [checks_signatures.go](../../internal/formats/formattest/checks_signatures.go), [testformat/signatures.go](../../internal/formats/formattest/testformat/signatures.go) |
| The statement (in-toto v1, receipt v1) and its bounds | [signing/statement](../../internal/signing/statement/statement.go), golden files in `testdata/` |
| The bundle (DSSE in a Sigstore bundle v0.3 with the leaf) | [signing/bundle](../../internal/signing/bundle/bundle.go) |
| The kind `attestation`: `Sign` (reconcile: make, make again, place, drop), `Discover`, the hooks (`Committed`, `Restored`, `Copied`, `SignatureTagArrived`, `VerdictChanged`) | [signing/attest](../../internal/signing/attest/attest.go), [work.go](../../internal/signing/attest/work.go) |
| The frame's additions: `signing.Later` (a row due again later, no attempt spent), `signing.ErrNothing` (done without a signature), the job's wake for the earliest waiting row (`store.DueWork` reads its time in the transaction of a read that finds nothing due, Q-SIG-521), `store.PostponeWork`, `store.Attestation`, the retirement's work | [signing.go](../../internal/signing/signing.go), [job/job.go](../../internal/signing/job/job.go), [store/work.go](../../internal/signing/store/work.go), [store/store.go](../../internal/signing/store/store.go) |
| The rows of an attestation in stage 1's store: the signature and its attachment `issued` through package 2's `RecordIssued`, which takes the predicate type, the signer, the claimed time and `Replace` (the item's earlier attestation loses its attachment, `SignatureDetachIssuedExcept`) | [store/issued.go](../../internal/signatures/store/issued.go), [queries/signatures.sql](../../internal/meta/postgres/queries/signatures.sql) `SignatureInsertIssued` |
| The statements | [queries/signing_attest.sql](../../internal/meta/postgres/queries/signing_attest.sql); `SigningAttestItem` reads the item's `upstream_public`, by which `originOf` names a fill's address ([Q-CUR-93310](../spec/remote-curation.md#q-cur-93310--whether-every-reader-may-be-told-a-files-address-is-decided-at-the-fetch-and-stored-with-the-file)), and of an upload's origin only the recorded kind, which `accountKind` maps to what the receipt states (Q-SIG-2246): the job never reads the name or the claims; the receipt is attached with the source `issued`, which no batch of stage 1 names, so no batch replaces it (Q-SIG-217's rule, no exception of its own); the trust job's `SignatureTrustMissing`, `SignatureTrustStale` and `SignatureTrustBacklog` skip a signature with `identity_id`; `SignatureDiscoverItems` leaves the job's referrer manifests out, so stage 1 never records Quader's referrer as a signature of the image; migration 00105 ([database.md](database.md#the-receipt-attestations-00105)) |
| The format host's ports: `AttestationSubjects`, `ReferrerPlacement`, `PutReferrer`, `RemoveReferrer`, `SigningActor`, the hooks' `AttestationWork` | [formathost/attestations.go](../../internal/formathost/attestations.go), [formathost/hooks.go](../../internal/formathost/hooks.go), [formathost/signatures.go](../../internal/formathost/signatures.go) |
| The malware scanning's word | [malware/store](../../internal/malware/store/store.go) `Options.VerdictChanged` |
| The API: the route, the tab `verify` | [attestation_api.go](../../internal/api/v1/attestation_api.go), [setup_verify.go](../../internal/api/v1/setup_verify.go), [http-api.md](http-api.md#the-signing-identity-r-sig-055) |
| The configuration `signing.attestations.*` | [config/signing.go](../../internal/config/signing.go) |
| The wiring: the hooks on every role, the kind on the roles that run jobs, with the process's one format host (`App.seamHost`) and the vulnerability report read over every repository | [app/wire_attestations.go](../../internal/app/wire_attestations.go), [wire_signing.go](../../internal/app/wire_signing.go), [wire_formats.go](../../internal/app/wire_formats.go), [wire_malware.go](../../internal/app/wire_malware.go) |
| The tab **Verify** of the client setup page | [client-setup.html](../../web/src/app/features/setup/client-setup.html), [clients.ts](../../web/src/app/features/setup/clients.ts) |

#### The flow of an attestation

1. **The commit.** `formathost.Hooks.signaturesOf` tells `attest.Hooks.Committed` of every file a client or a fill stores in a format that
   attests something (not generated, not of a system repository, not the job's own write `system:signing`): a row of `signing_work`
   (`attestation`, priority 1 an upload, 2 a fill) in the commit's transaction, written by `SigningEnqueueWorkWhileCurrent` only while
   `signing.enabled` is true and an identity is current (as npm's publish, Q-SIG-158), which wakes the job; discovery attests the rest.
   A restore from the trash (`Hooks.OnItemsRestored`) and a copy or a move (`Hooks.OnItemsCopied`, not a file the target held with the
   same bytes) write the same rows for their files through `Restored` and `Copied`, read by `SigningAttestArrivals`; a restore leaves out a
   file an attestation of a listed identity stands for (Q-SIG-507).
2. **The operation** (`Attester.Sign`, in the job's transaction that holds the current identity's row): the item and its repository; the
   format's subject (`AttestationSubjects` through the process's format host, which a worker builds at its first question,
   [Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)); the checks: the malware verdicts of the blobs the subject names (an image's config and layers), the version's evaluation by
   the report, stage 1's signatures attached in the repository. A new attestation whose checks are pending answers `signing.Later` until
   the bound of `wait_for_checks`. Otherwise the statement, the bundle, the placement (`ReferrerPlacement`; a referrer is committed by
   `PutReferrer` in transactions of its own before the rows), and the rows: through `RecordIssued` the object (`raw`), the signature
   (`attestation`, `identity_id`, `valid`, never due), the attachment `issued` at the item and the earlier attestation's attachment
   dropped (an npm signature of the same tarball stays: it is of another scheme), then `signing_attestations`; an earlier referrer is
   removed last (`RemoveReferrer`, `items.RemoveIn` in the same transaction).
3. **Made again:** a changed verdict or release (`VerdictChanged` → `SigningWakeVerdict`), the identity (discovery, `rotation`), a
   retirement (`SigningWakeRetired` in `Retire`; an item in the trash then gets its row at its restore), an item overwritten in place
   (`upToDate` compares the signature's subject with the item's blob; the route serves only an attestation of the blob, Q-SIG-508). An
   attestation that is as it should be is only placed (`place`): a referrer that was
   deleted is made again from the stored bundle with the same digest. When stage 1 records a `cosign_tag` (an older `.sig` or `.att`), the
   commit hook takes Quader's referrer of its subject in the tag's own transaction (`SignatureTagArrived` → `SigningUnplaceReferrers`,
   `Deps.removeDisplaced`), with no identity needed, and the attestation is served through the API from then on.
4. **Gone:** the item's removal takes `signing_attestations` and the attachment by their keys, stage 1's job the orphaned signature and
   object; an image's removal cascades to its referrers (R-SIG-025). An item that is no subject any more (an index now lists the manifest)
   has its attestation dropped.

A referrer committed before the operation's transaction failed stays as an orphan of no attestation; the next attempt writes another one.
Nothing removes it but the image's removal (a rare case: the database failing between the two transactions).

#### Tests and what they cost

| Tier | What | Run time (the job's mode, `-race -covermode=atomic -coverpkg=./...`, load 15 to 40) | Data |
|---|---|---|---|
| Unit | `statement`: six golden statements, the bounds; `bundle`: verification against the trusted root Quader builds with sigstore-go (a flipped byte, another artifact, another CA, another identity, an expired leaf); `attest`: the malware snapshot, the poll, the origin, the split of a restore's and a copy's files (Q-SIG-507), an attestation of bytes the item no longer holds (Q-SIG-508); `formathost`: a restore and a copy hand their files to the hooks; `job`: `Later` and `ErrNothing`; the API's verify snippet | 0.03 s, 0.03 s, under 0.01 s and under 0.01 s of test time; each of the three new packages about 1.4 s with its binary's start (measured 2026-11-21 at a load of 24 to 36) | bytes, a CA of the test |
| Kit | check 18's attestation question over every `GateCase` of every format, the defect `AttestsSignature`, the contract's declaration rule | milliseconds per format | the fixtures' cases |
| Web unit | the step Verify with and without an identity (axe) | about 1 s | the fake's answers |
| Integration | area `signing`, [attest_test.go](../../test/integration/signing/attest_test.go): a generic file's attestation through the wait, the verdict, the rescan, the route, the verification against the served trusted root, the tab verify (npm's `npm.verify.signatures` first), a file overwritten in place (Q-SIG-508), a copied file attested by the copy's own work (Q-SIG-507) and the deletion; a local image's referrer in a gated repository, which the preview, the file's answer and its member gate do not count as a publisher's signature, and its removal after a `.sig` tag | about 6 s and 3 s, shard `d` | a file of 16 bytes, manifests of bytes |
| End to end | `TestOCIAttestation_R_SIG_052_…` in the set `e2e (oci)`: the real cosign verifies the attestation of an image the real Docker pushed, and refuses another identity; `TestOCIGate_R_SIG_064_…`: the pusher's `cosign sign --key` in a gated repository, a reader's `docker pull` refused before and served after | about 3 s each on the set's fixture, no leg of its own | images of a few hundred bytes, a key pair cosign makes |

What every leg gains: the unit run under 0.1 s of test time and about 4.3 s of the three new packages' starts; the integration shard `d` about 9 s (the
shard took 32.8 minutes in its first run on 2026-11-22, `signing` and `signatures` among its areas); `e2e (oci)`
about 6 s and the copy of the cosign binary (136 MB) onto its control-plane node, 1.3 to 4.8 s ([Q-SIG-192](../spec/signatures.md#q-sig-192--cosign-reaches-the-set-oci-alone-as-its-binary-copied-onto-the-control-plane-node)); `oci-closing` and `oci-long` nothing. With 25 formats: 25 kit cases more; no leg loads another format's
client.

### Package 4, second half: Quader's own signatures at an artifact (built)

What a person sees at an artifact of what Quader itself signed (R-SIG-055's three members, R-SIG-056's second bullet; the decisions
Q-SIG-233 to Q-SIG-239). No signature or receipt is made, stored or served differently: the answers read what packages 2 and 3 store.

| What | Where |
|---|---|
| The statement read back (`statement.Read`, `Build`'s inverse within the bounds) and the payload of a bundle (`bundle.Payload`) | [statement.go](../../internal/signing/statement/statement.go), [bundle.go](../../internal/signing/bundle/bundle.go) |
| The bundle and where it is served, for an issued signature alone: `SignatureViews` joins `signing_attestations` (`issued_bundle`, `served_as`, `served_reason`); `View.Receipt` | [queries/signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql), [store/views.go](../../internal/signatures/store/views.go), [records.go](../../internal/signatures/records.go) |
| The members `attestation` (`SignatureReceipt`), `servedAs` and `servedReason` of a signatures answer's entry | [signatures_receipt.go](../../internal/api/v1/signatures_receipt.go), called by `sigEntry` of [signatures_views.go](../../internal/api/v1/signatures_views.go); [http-api.md](http-api.md#the-operations-of-signatures-r-sig-034) |
| The words: "Origin confirmed by registry · this installation", "Receipt attestation by this installation", the sentences of an issued entry and of a retired one, the malware and vulnerability states a receipt names, where it is served and why, an integrity state in a few words, "No signature of the publisher", and a file's fact of a registry's signature ("Registry signature verified" from Open VSX, Q-UI-2582) | [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts) `entryKind`, `isReceipt`, `issuedSentence`, `receiptMalwareWords`, `receiptVulnerabilityWords`, `servedWords`, `servedReasonWords`, `receiptIntegrityWords`, `noPublisherSignature`, `registrySignatureMark`, `registrySignatureWhose`, `registryEntryOf` |
| The words of `unsupported` by why, for the details' state, a covering release and a file's fact: a publisher not compared, the words of a reason every deciding signature has (Q-SIG-542, Q-SIG-77920), else **Scheme not supported** | `unsupportedWords` of [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts); the render `package-version-rubygems-weak` |
| The details: Quader's npm signature with its **npm key ID**; the receipt as a block under **Attestations** with **Issued**, **Malware scan**, **Served**, **Download attestation** (`attestationUrl` of [signatures-api.ts](../../web/src/app/api/signatures-api.ts)) and the rest of its statement in **Technical details**; the others' attestations in their table | [signature-report.html](../../web/src/app/views/signatures/signature-report.html), [signature-report.ts](../../web/src/app/views/signatures/signature-report.ts); the fake `issuedReceiptEntry` |
| The section's backlog line | [signing-identity.html](../../web/src/app/features/settings/signing-identity.html), `backlog` of [signing-identity.ts](../../web/src/app/features/settings/signing-identity.ts) |
| The renders: the states `issued` of `package-version-signatures`, `receipt` and `untrusted` of `package-version-signatures-oci`, `details` of `files-signatures`, `upload` and `helm` of `admin-settings-signing`; the profile's real answers changed in the browser, no row written by SQL (Q-SIG-237) | [renders/receipts.ts](../../web/e2e/renders/receipts.ts), [renders/signing.ts](../../web/e2e/renders/signing.ts), [renders/screens.ts](../../web/e2e/renders/screens.ts) |

| Tier | What | Run time | Data |
|---|---|---|---|
| Unit | `internal/signing/statement`: `Read` over the five golden cases and four refusals; `internal/signing/bundle`: `Payload` of a signed bundle and four refusals; `internal/api/v1`: `TestR_SIG_055_QuadersReceiptInTheSignaturesAnswers`, four subtests validated against the API document with `specDocument` | milliseconds each; the API test 0.03 s in the job's mode after the package's shared parse (measured 2026-11-22 at a load of 17 to 27) | the golden facts, a bundle of about 2.5 KiB |
| Web unit | four cases in [signatures.spec.ts](../../web/src/app/shared/signatures/signatures.spec.ts) (one with axe), one in [signing-identity.spec.ts](../../web/src/app/features/settings/signing-identity.spec.ts) | about 0.25 s of test time | the fakes' answers |
| Integration | area `signing`, `TestR_SIG_054_…`: the local image's receipt answers `servedAs` `referrer` and its decoded statement, then `api` with `hides_signature` after the older signature tag | two calls more, under 0.1 s, shard `d` | the test's manifests of bytes |
| Renders | two states more (`issued`, `receipt`), four existing states changed: 12 pictures more | see [web-ui.md](web-ui.md#the-signatures-screens) | answers changed in the browser |

## Measured with real clients

A measurement, run once on 2026-11-21 against `main` at 452cd31f5 (stage 1, the signing identity of stage 2, package 1 of stage 3), as
R-SIG-042 and R-SIG-078 of the [specification](../spec/signatures.md) owe it ([Q-SIG-95](../spec/signatures.md#q-sig-95--no-end-to-end-case-one-measurement-by-hand)).
Every signature below was made by the real tool, every download was made by the real client, and what Quader showed was read from
`GET /api/v1/packages/{id}/versions/{version}/signatures` and `GET /api/v1/projects/{project}/repositories/{repo}/signatures?path=`. It
adds no test: nothing here runs in seconds. The defects it found are listed at the end of this section, most serious first.

### The setup, and how to repeat it

- **Quader:** one replica of the role `all`, built from the worktree (`go build ./cmd/quader`), on the host at `127.0.0.1:27443`, with
  `server.base_url: https://host.docker.internal:27443`; PostgreSQL, Valkey and SeaweedFS in a compose project of their own (the
  services of [deploy/ui-dev/compose.yaml](../../deploy/ui-dev/compose.yaml) with other names and ports, the certificates of
  [test/integration/certs.sh](../../test/integration/certs.sh)). `malware.enabled` and `vulnerabilities.enabled` were false, so that the
  signature gate alone decided. Quader's own listener had a certificate of a second CA with `keyUsage`: Python 3.13 refuses the
  integration stack's CA, which has none (`CA cert does not include key usage extension`), and `ansible-galaxy` runs on Python.
- **The token:** a user with the binding `admin` and a personal access token inserted the way `testenv.Stack.Token` writes one, with
  `admin: true` in its scope (without it the token has the user's rights without the administrator's).
- **The clients** ran in containers and reached Quader as `host.docker.internal`: Debian 13 with cosign, notation, crane, gpg and curl;
  the pinned images of the end-to-end sets for npm (`NODE_BUILD_IMAGE`), the .NET SDK (`E2E_NUGETCLIENTS_SDK_IMAGE`), Docker
  (`E2E_OCICLIENTS_DOCKER_IMAGE`, Docker in Docker with Quader's CA under `/etc/docker/certs.d/host.docker.internal:27443/ca.crt`), Ansible
  (`E2E_ANSIBLECLIENTS_CORE221_IMAGE` with `pip install ansible-core==2.21.6`) and apt (`E2E_APTCLIENTS_DEBIAN13_IMAGE`).
- **Kubernetes:** a kind cluster of one node (`DEV_KIND_NODE_IMAGE`) with a kubeconfig file of its own, whose containerd reads
  `/etc/containerd/certs.d/host.docker.internal:27443/hosts.toml` (an `extraMounts` of the CA and a `containerdConfigPatches` setting
  `config_path`), and an `imagePullSecret` with the token.
- **The test material**, made for the run and thrown away: a private CA (an ECDSA root and intermediate, an ECDSA code-signing leaf for
  cosign and Notation), a second hierarchy of RSA for NuGet (`dotnet nuget sign` refuses a leaf an ECDSA CA issued: `NU3013: The signing
  certificate has an unsupported signature algorithm`), a cosign key pair, a second cosign key pair no anchor knows, and an Ed25519
  OpenPGP release key. The anchors: the cosign public key (kind `public-key`), the two roots (kind `ca`) and the release key (kind
  `openpgp`).
- **What the client side needed** that Quader does not decide: cosign 3 signs without a transparency log only through a signing
  configuration without one (`cosign signing-config create --out nolog.json`, then `--signing-config nolog.json`; `--tlog-upload=false`
  alone is refused); `dotnet nuget sign` on Linux builds the chain against the SDK's own bundle, so the private root was appended to
  `/usr/share/dotnet/sdk/*/trustedroots/codesignctl.pem` and the intermediate added to the system store (without both:
  `NU3018: PartialChain: unable to get local issuer certificate`).

| Tool | Version |
|---|---|
| cosign | 3.1.4 (`cosign-linux-arm64`, checksum checked) |
| notation | 1.3.2 |
| crane (pushes of the test images) | 0.22.1 |
| npm | 11.20.0 on Node 26.13.0 |
| .NET SDK (NuGet client) | 10.0.403 (NuGet 7.9.0) |
| ansible-core | 2.21.6 on Python 3.13.18 |
| GnuPG | 2.4.7 |
| Docker | 29.9.3 (containerd client 2.4.2) |
| Kubernetes | kind 0.33.0, node image v1.37.0 |
| curl | 8.14.1 |

### Stage 1: what Quader showed for signatures the real tools made

"Before" is the state without the matching anchor (or with it switched off), "after" with it.

| Case | Tool | Quader before → after | Client through Quader | Judgement |
|---|---|---|---|---|
| OCI, key pair, default format | `cosign sign --key` | publisher · `sigstore-bundle` (cosign 3 writes a DSSE envelope with the predicate type `https://sigstore.dev/cosign/sign/v1` as a referrer) · `no_key`, untrusted → `valid`, **Verified · internal** | `cosign verify --key` exit 0 | works |
| OCI, key pair, the older tag scheme | `cosign sign --new-bundle-format=false --use-signing-config=false --tlog-upload=false` (all three deprecated) writes `sha256-<hex>.sig` | publisher · `cosign-legacy` · `cosign_tag` → `valid`, internal | `cosign verify --new-bundle-format=false` exit 0 | works |
| OCI, private CA chain, default format | `cosign sign --key --certificate --certificate-chain` | `malformed`, `content_unreadable`: "the Sigstore bundle is not valid: verification material cannot be X.509 certificate chain (for bundle v0.3)"; **Scheme not supported** with and without the CA anchor | `cosign verify --ca-roots --ca-intermediates` and `--trusted-root` both: `Error: no signatures found`, exit 10 | cosign 3.1.4 writes a bundle v0.3 with `x509CertificateChain`, which the bundle format forbids and neither cosign nor Quader reads; not a defect of Quader |
| OCI, private CA chain, the older format | the same with `--new-bundle-format=false` | `cosign-legacy` → `valid`, internal by the CA anchor | `cosign verify --ca-roots … --new-bundle-format=false` exit 0 | works |
| OCI, attestation | `cosign attest --key --type slsaprovenance1` | provenance · `sigstore-bundle` · predicate `https://slsa.dev/provenance/v1` → `valid`, internal | `cosign verify-attestation` exit 0 | works |
| OCI, Notation | `notation sign` (private CA) | publisher · `notation-jws` · `valid`, untrusted, signer `ci@example.com`, issuer `CN=Example Code Signing CA` → internal by the CA anchor | `notation verify` exit 0 | works |
| OCI, multi-platform index | `cosign sign` of the index digest, no `--recursive` | `valid`, internal | `cosign verify` exit 0 | works |
| OCI, remote of a local repository | crane through `docker-remote` (upstream `https://127.0.0.1:27443`) | the background fetch stored the referrers and the `.sig` (`signature_fetches.fetched_at` set, attachments in the remote); the version's view answers **none**, the manifest's file view **Verified · internal** | cosign and notation verify through the remote: the same exits as local | **defect 4** (the version's view) |
| npm, local | `npm audit signatures` | none (Quader signs nothing yet; `-/npm/v1/keys` answers `{"keys":[]}`) | `found no dependencies to audit that were installed from a supported registry`, exit 1 | as expected until stage 2 |
| npm, remote of registry.npmjs.org | `npm audit signatures` after `npm install sigstore@3.1.0` | provenance `valid`, **Verified · public** (identity of sigstore-js's release workflow); two registry signatures `valid`, public by `npm registry signing keys` | `97 packages have verified registry signatures`, `24 packages have verified attestations`, exit 0 | works |
| NuGet, author signature | `dotnet nuget sign` (private RSA CA), push | `nuget-cms` · `malformed`, `content_unreadable`: "the .signature.p7s is no CMS SignedData", with and without the CA anchor | `dotnet nuget verify --all` on the package downloaded from Quader (bytes identical): `Signature type: Author`, exit 0 | **defect 1** |
| NuGet, nuget.org through a remote | `Microsoft.Extensions.Primitives` 8.0.0 | author and repository signature both `malformed`, the same detail | — | **defect 1** |
| Ansible Galaxy | detached `gpg --armor` over `MANIFEST.json`, posted as the user manual's "Sign a collection" says (`201`) | posted right after the publish: no row in the signature store, **No signature**; posted again minutes later: publisher · `openpgp` · `upload` → `valid`, untrusted → internal by the release key | `ansible-galaxy collection install --keyring … --required-valid-signature-count +1` exit 0, `collection verify` exit 0 | **defect 3** |
| Generic, OpenPGP | `gpg --detach-sign --armor`, `tool-gpg.bin.asc` | `openpgp` · `sibling` → `valid`, untrusted → internal | the sibling with curl, then `gpg --verify`: `Good signature` | works |
| Generic, cosign | `cosign sign-blob --key --bundle tool-cosign.bin.sigstore.json` (cosign 3 has no `--output-signature` any more) | `sigstore-bundle` · `sibling` → `valid`, untrusted → internal | `cosign verify-blob --bundle` on the fetched files: `Verified OK` | works |
| Debian | `apt-get update` against `deb-local` with `signing-key.asc` as `Signed-By` | — | `Get:1 … stable InRelease [1560 B]`, exit 0 | works |

### Stage 3: real clients against the gate

Every repository but `deb-local` had `{"signatures":{"onlyVerified":true}}` with any anchor. Pending was provoked by running Quader as the
role `web` (no worker), pushing signed content, and downloading it; the same downloads were repeated after the role `all` came back.

| Case | Client | Quader answered | Client output, in short | Exit (time) | Judgement |
|---|---|---|---|---|---|
| OCI refused, unsigned | `docker pull` | 403 `DENIED`, reason `missing` | `Error response from daemon: error from registry: Quader refused unsigned/_tags/1.0 of web/docker-local: it has no signature, …` | 1 | readable; no `denied:` prefix (below) |
| OCI refused, untrusted signer | `docker pull` | 403, `untrusted` | `… no trust anchor this repository accepts knows its signer. …` | 1 | readable |
| OCI refused, unreadable signature | `docker pull` of `chain` | 403, `not_checked` | `… its signature could not be checked. …` | 1 | readable; a reader cannot tell that cosign wrote an invalid bundle |
| OCI passing | `docker pull` of `key`, `notation`, `tagscheme`, `att`, `chainlegacy` | 200 | `Status: Downloaded newer image` | 0 | works |
| OCI multi-platform, signed at its index | `docker pull multi:1.0` | the index and then `GET …/manifests/sha256:be6f…` (the arm64 child) 200 | pulled, `arm64` | 0 | works: the child passes on the index's signature (R-SIG-063) |
| OCI remote | `docker pull` through `docker-remote` | signed image served, unsigned refused with the remote's name in the text; a signed image's first pull through the remote waited for the fetch and was served | as local | 0 / 1 (1 s) | works |
| OCI pending | `docker pull pend:1.0` | `HEAD` 503 after 25 s, retried once | `Error response from daemon: unknown: failed to resolve reference …: unexpected status from HEAD request to …: 503 Service Unavailable` | 1 (50 s) | **unclear to a reader** (defect 5) |
| OCI, verify a refused image | `cosign verify --key` of `blobs` (signed by a key no anchor knows) | by tag: 403 on the tag; by digest: the referrers served | by tag: the `DENIED` text, exit 1; by digest: `The signatures were verified against the specified public key`, exit 0 | 1 / 0 | works: the signatures stay fetchable; the digest is needed |
| OCI, sign in a gated repository | `cosign sign`, `notation sign` of a pushed, unsigned image by digest | 403 on the client's read of the manifest before it signs | cosign: `accessing image: GET …: DENIED: Quader refused …`; notation: `failed to get manifest descriptor: HEAD …: response status code 403: Forbidden` | 1 | **defect 2** |
| Kubernetes refused | kubelet (containerd 2) | 403 | event `Failed`: `failed to resolve reference "…/unsigned:1.0": unexpected status from HEAD request to …: 403 Forbidden` then `denied: Quader refused unsigned/_tags/1.0 of web/docker-local: it has no signature, …`; pod `ImagePullBackOff` | — | readable |
| Kubernetes passing | kubelet | 200 | `Successfully pulled image "…/key:1.0"` | — | works |
| npm refused | `npm install sigm-unsigned@1.0.0` (npm-local) | 403 | `npm error code E403` … `- Quader refused sigm-unsigned/-/sigm-unsigned-1.0.0.tgz of web/npm-local: it has no signature, …` | 1 | readable |
| npm refused, a dependency of the public registry | `npm install sigstore@3.1.0` through `npm-remote` | 403 for `color-name-1.1.4.tgz` | `… it has no signature, …` although Quader itself shows npm's registry signature of that version | 1 | **misleading** (defect 6) |
| npm pending | `npm install @sigstore/protobuf-specs@0.3.2` through `npm-remote` (fetch not run) | 503 three times, 25 s each | `npm error code E503` … `Quader is checking the signatures of … Try again in a minute.` | 1 (146 s) | readable; npm retries twice |
| npm after the decision | the same | 200 | `added 1 package in 5s` | 0 | works |
| NuGet refused | `dotnet restore` of `Sigm.Unsigned` | 403 | `Response status code does not indicate success: 403 (Forbidden).` five times, then `error : Failed to download package 'Sigm.Unsigned.1.0.2'` | 1 (7 s) | **unclear to a reader** (defect 5) |
| NuGet with an author's signature | `dotnet restore` of `Sigm.Signed` (signed, CA anchor present) | 403, `not_checked` | as refused | 1 | **defect 1**: cannot pass |
| NuGet pending | `dotnet restore` of `Sigm.Pend` | 503 six times, 25 s each | `503 (Service Unavailable)` five times, then `The feed … lists package 'Sigm.Pend.1.0.0' but multiple attempts to download the nupkg have failed. The feed is either invalid or required packages were removed …` | 1 (160 s) | **misleading** (defect 5); NuGet retried at once each time, not after `Retry-After: 30` |
| Ansible refused | `ansible-galaxy collection install sigm.unsigned` | 403 | `[ERROR]: Failed to download collection tar from 'quader': HTTP Error 403: Forbidden` | 1 | **unclear to a reader** (defect 5) |
| Ansible passing | `sigm.signed:1.0.0` (the signature posted the second time) | 200 | `sigm.signed:1.0.0 was installed successfully` | 0 | works |
| Ansible, signature posted right after the publish | `sigm.signed:1.0.1`, `sigm.pend:1.0.0` | 403, `missing` | `HTTP Error 403: Forbidden`, while the version document still lists the signature | 1 | **defect 3** |
| Ansible pending | `sigm.pend:1.0.0` while no worker ran | 503 once | `HTTP Error 503: Service Unavailable`, no retry | 1 (25 s) | **unclear to a reader** (defect 5) |
| Generic | `curl` | 200 for `tool-gpg.bin`, its `.asc` and `tool-cosign.bin`; 403 and 503 below | — | 0 / 22 | readable |
| Debian | `PATCH` of `deb-local` | 422 `validation_failed`, pointer `/signatures/onlyVerified`, `invalid_value` with the reason `not_for_kind`: "apt checks the signature of a Debian repository's index, not of a package: the gate is not offered" | — | — | readable |

The answers of `/files/`, as curl prints them:

```text
HTTP/2 403
cache-control: no-store
content-type: application/problem+json
{"code":"signature_not_verified","detail":"Quader refused tool-unsigned.bin of web/files-internal: it has no signature, and this
repository serves only artifacts with a verified signature. Details: https://host.docker.internal:27443/ui/projects/web/repositories/
files-internal/files/tool-unsigned.bin","instance":"/files/web/files-internal/tool-unsigned.bin","reason":"missing","requestId":"…",
"sha256":"6020ef54…","status":403,"title":"Signature not verified","type":"/api/v1/problems/signature_not_verified"}

HTTP/2 503
cache-control: no-store
content-type: application/problem+json
retry-after: 30
{"code":"signature_check_pending","detail":"Quader is checking the signatures of tool-pend.bin. Try again in a minute.",
"instance":"/files/web/files-internal/tool-pend.bin","requestId":"…","sha256":"8662a944…","status":503,"title":"Signature check pending",
"type":"/api/v1/problems/signature_check_pending"}
```

Docker and the kubelet on the same refusal:

```text
$ docker pull host.docker.internal:27443/web/docker-local/unsigned:1.0
Error response from daemon: error from registry: Quader refused unsigned/_tags/1.0 of web/docker-local: it has no signature, and this
repository serves only artifacts with a verified signature. Details: https://host.docker.internal:27443/ui/projects/web/repositories/
docker-local/files/unsigned/_tags/1.0

Failed  Failed to pull image "host.docker.internal:27443/web/docker-local/unsigned:1.0": failed to pull and unpack image "…": failed to
        resolve reference "…": unexpected status from HEAD request to https://host.docker.internal:27443/v2/web/docker-local/unsigned/
        manifests/1.0: 403 Forbidden
        denied: Quader refused unsigned/_tags/1.0 of web/docker-local: it has no signature, …
```

The details link answers `302` to `/ui/en/projects/…`; whether the page there shows the file was not looked at in a browser.

### Defects found

Found by the measurement of 2026-11-21 above, most serious first, and **measured again on 2026-11-23** with the real clients against `main`
at d961712fa and the repair of point 5 ([the setup](#measured-again-on-2026-11-23)). Every point is closed; what each client cannot show
stands in the rule of its answer ([R-SIG-068](../spec/signatures.md#r-sig-068--the-answer-each-client-gets),
[R-SIG-064](../spec/signatures.md#r-sig-064--where-the-gate-acts)).

1. **No real NuGet signature was readable.** `dotnet nuget sign` (SDK 10.0.403) and nuget.org name the signer by `subjectKeyIdentifier`
   (RFC 5652, section 5.3; a `SignerInfo` of version 3), and `github.com/digitorus/pkcs7` parses only `issuerAndSerialNumber`, so every
   NuGet signature read `malformed` (**Scheme not supported**) and a gated repository refused every signed package with `not_checked`.
   **Closed** on 2026-11-21 (48a4cd763, [Q-SIG-216](../spec/signatures.md#q-sig-216--quader-reads-nugets-cms-itself-and-a-signer-named-by-its-key),
   [Q-SIG-218](../spec/signatures.md#q-sig-218--a-self-signed-roots-own-signature-is-not-judged)): `nugetcms` reads `ContentInfo`,
   `SignedData`, every `SignerInfo` in both forms of the signer and the timestamp's `TSTInfo` itself on `encoding/asn1`. Did not reproduce on
   2026-11-23: two packages `dotnet nuget sign` signed that day, one with a leaf that carries the key identifier extension (NuGet then names the
   signer by key) and one without it (NuGet then names it by issuer and serial number), read `valid` and untrusted, then internal under their
   root as a CA anchor, and `dotnet restore` of the pinned SDK installed both from a gated repository, while the unsigned package was refused.
   **Held by** [realtool_test.go](../../internal/signatures/scheme/nugetcms/realtool_test.go) with those two packages as fixtures
   (`dotnet-sign-by-key.nupkg`, `dotnet-sign-by-issuer.nupkg`, 11.3 KiB together, made on 2026-11-23 and replacing the measurement's
   package): `TestR_SIG_029_TheSignaturesDotnetNugetSignWritesAreFoundByBothFormsOfTheSigner` (both valid; one byte of the signature value
   changed reads `invalid`, `signature_mismatch`; an entry added after the signing `invalid`, `digest_mismatch`) and
   `TestR_SIG_029_NugetOrgsAuthorSignatureAndRepositoryCountersignatureRead`; in `trust`,
   `TestR_SIG_029_TheSignaturesDotnetNugetSignWritesAreInternalUnderTheirCA` (internal under their root, untrusted without it and under
   another CA of the same name); the seeds of `FuzzSignatureP7s` and `FuzzDefinite`. Not measured with a client: the trust row of nuget.org's
   countersignature under the shipped anchors through a remote of nuget.org.
2. **In a gated OCI repository no client could sign an image after the push**: `cosign sign` `GET`s and `notation sign` `HEAD`s the manifest
   first, and the gate refused that read. **Closed** on 2026-11-21 (3550b3d69,
   [Q-SIG-211](../spec/signatures.md#q-sig-211--a-writer-of-the-repository-reads-through-the-gate-where-the-formats-signing-tools-read-the-artifact),
   the owner's (a) with a trace, Q-SIG-240): a principal that may write reads through the signature gate where OCI's signing tools read.
   Did not reproduce on 2026-11-23: the pusher's `cosign sign --key` (3.1.4) by digest and by tag and `notation sign` (1.3.2) by digest and
   by tag of unsigned images in the gated `oci-local` each exit 0; a reader's `docker pull` (29.9.3) is refused before and served after, and
   `cosign verify --key` by tag passes; the reads are counted in `quader_signatures_downloads_by_writer_total{reason="missing"}`, since
   Q-SIG-422 the `GET`s alone (a writer's `HEAD`, a push's check whether a manifest exists and a tool's resolution, is no read).
   **Held by** `TestR_SIG_064_AWriterReadsToSignAndTheAnswersNameTheArtifactAsItsClient` and
   `TestR_SIG_064_AWritersReadIsAuditedAndCounted` (unit, `internal/signatures/gate`), `TestR_SIG_070_…` (integration, area `signatures`) and
   `TestOCIGate_R_SIG_064_ThePusherSignsWithCosignAndAReaderPullsOnlyThen` (`e2e (oci)`); `notation sign` is shown by the measurement only.
3. **A signature posted for a new Ansible version disappeared from the signature store**: discovery recorded the archive's empty detector
   batch, and `SignatureReplaceAttachments` removed the posted attachment with it. **Closed** on 2026-11-21 (48a4cd763,
   [Q-SIG-217](../spec/signatures.md#q-sig-217--a-batch-replaces-the-attachments-of-its-own-sources-only)): a batch replaces the attachments
   of the sources it speaks for. Did not reproduce on 2026-11-23: three collections published with `ansible-galaxy collection publish`
   (2.21.6) and signed at once as the manual's CI flow does keep their posted signature (`upload`) after discovery's cursor passed their
   archives, and `ansible-galaxy collection install` of two of them passes the gated `ansible-local` under the release key's anchor.
   **Held by** `TestR_SIG_031_ASignaturePostedForALocalVersionIsServed` (integration, area `ansiblelocal`: discovery and the removal of
   orphans run in process after the post) and `TestR_SIG_004_ADetectorsBatchSpeaksForTheDetectorsSourcesOnly` (unit, `internal/formathost`).
4. **A remote OCI image's version listed no signature**: a remote holds its tags as documents, and the version's answer took subjects from
   files alone. **Closed** on 2026-11-21 (48a4cd763,
   [Q-SIG-219](../spec/signatures.md#q-sig-219--a-remotes-version-reads-the-document-it-holds-the-version-as)). Did not reproduce on
   2026-11-23: after `docker pull` of a cosign-signed and a Notation-signed image through `docker-remote` (upstream: the stack's own
   `oci-local`), `GET /api/v1/packages/{id}/versions/1.0/signatures?repository=web/docker-remote` lists each fetched signature (`referrer`)
   `valid`, **Verified · internal**. **Held by** `TestR_SIG_034_VersionSignatures` (unit, `internal/api/v1`) and `TestR_SIG_026_…`
   (integration, area `ociremote`).
5. **NuGet and `ansible-galaxy` never showed the gate's text, and Docker showed none for a pending image.** Reproduced on 2026-11-23 on the
   base: `dotnet restore` (SDK 10.0.403) printed `Response status code does not indicate success: 403 (Forbidden).` six times and, after six
   503s of a pending package, blamed the feed; `ansible-galaxy collection install` (2.21.6) printed `Failed to download collection tar from
   'quader': HTTP Error 403: Forbidden`; Docker 29.9.3 asked the pending tag twice by `HEAD` and printed `503 Service Unavailable` after 51 s.
   Q-SIG-214 had left NuGet's header untried. **Repaired** on 2026-11-23
   ([Q-SIG-241](../spec/signatures.md#q-sig-241--what-a-client-is-shown-where-it-prints-no-body-of-the-artifacts-refusal), which replaces
   Q-SIG-214, ADR-256): NuGet's answers of the three download checks carry their text in `X-NuGet-Warning`, and `dotnet restore` now prints
   `warning : Quader refused example.toy 1.2.0 of web/nuget-local: it has no signature of its publisher or its build, …` (and `… Quader is
   checking the signatures of example.toy 1.3.0. Try again in a minute.` for a pending one) before each attempt; Ansible Galaxy's version
   document answers what the archive's download would, and `ansible-galaxy` now prints `Error when getting collection version metadata for
   sigm.unsigned:1.0.0 from quader (…) (HTTP Code: 403, Message: Quader refused sigm.unsigned:1.0.0 of web/ansible-local: it has no signature
   of its publisher or its build, … Code: signature_not_verified)`, and the pending answer's text after 25 s. The same reaches both clients
   for the malware gate's and the vulnerability block's answers. Docker's pending pull is unchanged, and Podman 5.8.9 shows no text either
   (`received unexpected HTTP status: 503 Service Unavailable` after 104 s): [R-SIG-068](../spec/signatures.md#r-sig-068--the-answer-each-client-gets).
   **Held by** `TestR_SIG_068_TheChecksOfADownloadReachNuGetsClientsAsAWarning` (unit, `internal/formats/nuget`),
   `TestR_SIG_068_TheVersionDocumentAnswersWhatTheArchivesDownloadWould` and
   `TestR_SIG_068_ARemotesAndAVirtualsVersionDocumentAnswerWhatTheirArchivesDownloadWould` (unit, `internal/formats/ansible`),
   `TestR_SIG_068_StoredAnswersTheFirstStoredHitWithoutServingIt` (unit, `internal/virtual`) and a subtest of `TestR_SIG_031_…` (integration,
   area `ansiblelocal`). Not measured: nuget.exe and the SDKs 8 and 9 of the NuGet set, and the kubelet.
6. **The text of `missing` said "it has no signature" for a package that carries a registry signature.** **Closed** on 2026-11-21
   (3550b3d69, [Q-SIG-212](../spec/signatures.md#q-sig-212--a-refusal-says-what-is-missing-a-signature-of-the-publisher-or-the-build)).
   Did not reproduce on 2026-11-23: `npm install color-name@1.1.4` (npm 11.20.0) through a gated remote of registry.npmjs.org prints `E403`
   and `Quader refused color-name@1.1.4 of web/npm-remote: it has no signature of its publisher or its build, and this repository serves only
   artifacts with a verified signature.` **Held by** the texts' unit test in `internal/signatures/gate`
   (`TestR_SIG_064_AWriterReadsToSignAndTheAnswersNameTheArtifactAsItsClient`).
7. **The texts named Quader's storage paths** (`unsigned/_tags/1.0`). **Closed** on 2026-11-21 (3550b3d69,
   [Q-SIG-213](../spec/signatures.md#q-sig-213--the-gates-answers-name-the-artifact-in-its-clients-words)). Did not reproduce on 2026-11-23:
   Docker and Podman name `unsigned:1.0`, npm `color-name@1.1.4`, `dotnet restore` `example.toy 1.2.0`, `ansible-galaxy`
   `sigm.unsigned:1.0.0`. The details link keeps the stored path, which the file's page needs (Q-SIG-213); the page's data answers for each
   link (`GET …/items?path=` 200 for the reader), the page itself was not opened in a browser. **Held by**
   `TestR_SIG_068_TheGatesAnswersNameTheArtifactAsTheClientDoes` (unit, each format).

What the repairs cost in tests (measured on 2026-11-21 in the unit job's mode, `-race -covermode=atomic -coverpkg=./...`, load 14 to 16 on
20 cores; point 5 on 2026-11-23 in plain `go test`, load 20 to 40):

| Tier | Test | Run time | Data |
|---|---|---|---|
| Unit | `nugetcms`: dotnet's two packages (`TestR_SIG_029_TheSignaturesDotnetNugetSignWritesAreFoundByBothFormsOfTheSigner`), nuget.org's signature (`…NugetOrgsAuthorSignatureAndRepositoryCountersignatureRead`), the signers named by key in DER and BER (`TestR_SIG_006_ASignerNamedByItsKeyIdentifierIsFound`) | under 0.01 s, 0.01 s and 0.01 s | the fixtures, 35 KiB; packages of the test |
| Unit | `trust`: dotnet's two packages internal under their CA (`TestR_SIG_029_TheSignaturesDotnetNugetSignWritesAreInternalUnderTheirCA`) | under 0.01 s | the fixtures, 11.3 KiB |
| Unit | `formathost`: a detector's batch speaks for the detectors' sources (`TestR_SIG_004_…`); `api/v1`: two cases of a remote's tag in `TestR_SIG_034_VersionSignatures` | under 0.01 s each | none |
| Unit | point 5: NuGet's header (`internal/formats/nuget`), Ansible's version document in three classes (`internal/formats/ansible`), the engine's walk of the stored tiers (`internal/virtual`) | microseconds; 0.01 s; under 0.01 s | none; a collection of a few hundred bytes and the kit's remote documents |
| Unit (fuzz seeds) | `FuzzSignatureP7s` (`nugetcms`: the parse and every step of a check on each part) and `FuzzDefinite` (`pki`: the conversion to definite lengths is DER in its tags and lengths, nests at most 32 deep, grows by at most 64 bytes, is a fixed point); R-SIG-013 lists the bounds they assert | 0.01 s and under 0.01 s | the fixtures and the tests' own signatures; six short BER structures and one kept input |
| Fuzz (closing run, and nightly in [the formats' rotation](formats.md#fuzzing)) | the same two targets in the `fuzz nuget` matrix, 30 minutes a leg; run here two minutes each on 2026-11-22 (8 workers, `-fuzzminimizetime 5s`, load 15 to 25): 565,507 executions of the CMS target and 7,407,794 of `Definite`, no finding of the readers; `Definite`'s first run found a flaw of the target's own walk (an empty constructed value at the deepest level counted as one level deeper), whose input stays as `testdata/fuzz/FuzzDefinite/ca72bc74dfb10117` | two legs of 30 minutes | none kept besides the input |
| Integration | `ansiblelocal`: discovery and the removal of orphans in process after a post, and point 5's version document under the gate; `ociremote`: the remote's version and its list after the fetch | about 0.1 s and under a second; two requests and a wait of at most 10 s for the tag's download to be counted, in existing tests (`TestR_SIG_026_…` took 42.6 s whole at load 15 to 30, its share not isolated) | rows; the stub's image |

No leg gains a second the unit run would notice; the shard with `ociremote` at most the 10 s wait, the one with `ansiblelocal` about a
second; no end-to-end leg anything; with 25 formats the same: the rules are the core's, and a format whose client reads a document before
the artifact adds one unit test.

### Measured again on 2026-11-23

The same kind of setup as [above](#the-setup-and-how-to-repeat-it), built from the worktree at d961712fa and then with point 5's repair: one
replica (role `all`, and `web` to provoke pending) on `127.0.0.1:37443` as `https://host.docker.internal:37443`, PostgreSQL, Valkey and
SeaweedFS in a compose project of their own, a listener certificate with key usage and authority key identifier (Python 3.13 refuses one
without the latter: `Missing Authority Key Identifier`), tokens inserted as `testenv.Stack.Token` writes them (an administrator, and a
reader of the project). The clients ran in containers: the pinned .NET SDK image, the Docker and Podman images of the OCI set (cosign 3.1.4
copied from its image, Notation 1.3.2 from its release with the checksum checked), the Ansible 2.21 image of the Ansible set, the pinned
Node image, and Debian 13 with GnuPG for the release key. The test material was made for the run and thrown away, but for the two NuGet
packages kept as fixtures: a throwaway RSA root with two code-signing leaves (one without the key identifier extension), a cosign key pair,
Notation's test certificate, an Ed25519 OpenPGP release key.

| Point | Client | Case | Result |
|---|---|---|---|
| 1 | `dotnet nuget sign`, `dotnet restore` 10.0.403 | push of the two signed packages and an unsigned one; gate on with the root as a CA anchor | both signed: `valid`, then internal; restored (exit 0); the unsigned refused |
| 2 | cosign 3.1.4, Notation 1.3.2, Docker 29.9.3 | the pusher signs unsigned images in the gated repository by digest and by tag; the reader pulls | all four signs exit 0; the reader's pulls refused before, served after |
| 3 | `ansible-galaxy` 2.21.6 | publish, then post the signature at once; discovery's cursor past the archives; install under the gate | the posted signatures stay; two installs exit 0 |
| 4 | Docker 29.9.3 | pull through `docker-remote`; the version's signatures | `referrer` signatures `valid`, internal |
| 5 | `dotnet restore`, `ansible-galaxy`, Docker, Podman 5.8.9 | refused and pending downloads, before and after the repair | as point 5 above |
| 6, 7 | npm 11.20.0, Docker, Podman, `dotnet restore`, `ansible-galaxy` | refused downloads | the texts name the artifact in the client's words and the publisher's or the build's signature |

### Not measured, and why

- **Keyless signing** (cosign with Fulcio and an OIDC token, npm provenance): it needs an interactive sign-in or a signing service of its
  own; no way around either was found. npm's passing case under the gate rests on the public provenance of `sigstore` and
  `@sigstore/protobuf-specs`, which the public registry serves.
- **Symbol packages of NuGet, a virtual repository's gate, chosen anchors, a blocked signer and a narrowing at the gate** with a real
  client: the gate's decision is the same for every client and is tested at the unit and integration tiers; only the answers' shapes were
  in question here.
- **Notation's COSE envelope** (`--signature-format cose`) and Notation's plugins; **APT under the gate** (not offered). Podman was
  measured on 2026-11-23 for a refused and a pending image only.
- The malware gate's refusals: not provoked (the scanning was off, also on 2026-11-23). The user manual's lines on Docker, NuGet and
  `ansible-galaxy` for them follow from the same writers of the answers (R-SIG-068, Q-SIG-241); they are inferred, not seen.
- Verified, not only read: every row of the tables. Read, not run: the daily repetition of discovery. The cause of defect 3 was run since,
  with the repair: discovery in process removes the posted signature when a detector's batch speaks for `upload`, and keeps it when it does
  not; on 2026-11-23 the worker's own discovery passed posted signatures and kept them. That `dotnet restore` prints `X-NuGet-Warning` was
  measured on 2026-11-23 with the SDK 10.0.403; nuget.exe and the SDKs 8 and 9 were not run.

## What this page does not cover

- What Docker, Podman and the kubelet show while an image's signatures are being checked: the status alone
  ([R-SIG-068](../spec/signatures.md#r-sig-068--the-answer-each-client-gets)); and what
  `ansible-galaxy` shows of a refusal of an archive no repository stored before: the status alone
  ([R-SIG-064](../spec/signatures.md#r-sig-064--where-the-gate-acts)).
- A format added later (ClamAV's definitions, [formats/clamav.md](../spec/formats/clamav.md)) declares its kinds and adds its row to the
  table of R-SIG-002 when it registers.
- After a retirement, a cache outside the replica keeps a document whose signature names a key the keys endpoint dropped
  ([R-SIG-048](../spec/signatures.md#r-sig-048--rotation-removal-retirement-and-what-the-old-signatures-do)).
