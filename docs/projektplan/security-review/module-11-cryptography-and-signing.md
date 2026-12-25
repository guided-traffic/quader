# Security review · module 11: Cryptography, repo-wide, and the signing packages

Part of the [security review report](../SECURITY_REPORT.md): what 2 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope: `internal/{signatures,signing,openpgp,repokeys,secrets,tlsfiles}`, `internal/auth/jws`, `internal/blob/{keys,blobcrypt}`
(the primitives), the TLS and key settings of `internal/config` and `internal/httpserver`, and the three `InsecureSkipVerify`
with `VerifyConnection` sites: `internal/cluster/kv/valkey_tls.go`, `internal/meta/postgres/connect.go`,
`internal/observability/otlp.go`;
`docs/security/{artifact-signatures,repository-signing-keys,transport-encryption,tokens-and-credentials,stored-content-keys}.md`.
The owner's policy: no RSA, post-quantum schemes where possible (check what Go 1.27 offers before recommending). Deliver (A) an
inventory of every asymmetric use in non-test code with file, line, algorithm, purpose and class (1: Quader owns the key; 2:
third-party material whose ecosystem dictates the algorithm, with the minimum sizes and hashes enforced; 3: test code reachable
from production). First pointer: `crypto/rsa` is imported in `internal/auth/{jws,oidc}`,
`internal/{clientcerts,config,repokeys,repository,signing}`, `internal/proxy/upstream`, `internal/formats/apk/**`,
`internal/signatures/{anchors,scheme/apkrsa,scheme/rawkey,scheme/sigstore}`; no post-quantum package is imported anywhere. (B)
TLS: minimum version, suites, curve preferences (is the hybrid key exchange switched off by an explicit list), client
authentication, the internal CA's algorithm and validity. (C) Findings: keys Quader generates; signature verification flaws
(unsigned accepted, wrong bytes, OpenPGP expiry, revocation, usage flags and weak hashes, algorithm from an untrusted header,
CMS chain building and timestamps, Sigstore identity policy and TUF root); the signature gate failing open; who adds a trust
anchor; `math/rand` in `internal/authz/engine.go`, `internal/cluster/kv/valkey.go`, `internal/remotecuration/queue/service.go`,
`internal/mirror/policy.go`, `internal/bastion/cache/sweep.go`, `internal/backup/create/diff.go`,
`internal/meta/postgres/retry.go`; comparisons that are not constant-time; secret hashing; AES key sizes and nonces; one HMAC
key for several purposes; private keys at rest, exported or logged; hard-coded keys.

## Findings

5 Low · 5 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-144](#sr-144) | Low | Confirmed | A Sigstore bundle is known to a trust root without a log entry and without a certificate-transparency check |
| [SR-145](#sr-145) | Low | Confirmed | Quader makes and accepts RSA keys for its own signing identity |
| [SR-146](#sr-146) | Low | Confirmed | The chart offers RSA from 2048 bits for Quader's own TLS and signing certificates |
| [SR-147](#sr-147) | Low | Confirmed | A DSA key of any size passes as an upstream archive key |
| [SR-148](#sr-148) | Low | Confirmed | The refresh of the public trust root starts at the embedded TUF root each time and keeps no trusted metadata |
| [SR-282](#sr-282) | Info | Confirmed | No signature Quader makes or checks is post-quantum, though the toolchain ships ML-DSA |
| [SR-283](#sr-283) | Info | Confirmed | Critical notations of an OpenPGP signature are not judged |
| [SR-284](#sr-284) | Info | Confirmed | The CMS content-type attribute is required but its value is never compared |
| [SR-285](#sr-285) | Info | Suspicion | A cleartext message read from a content blob is not held to begin with its header |
| [SR-286](#sr-286) | Info | Confirmed | An RSA key of a JWK Set has no upper bound on its modulus |

<a id="sr-144"></a>

### SR-144: A Sigstore bundle is known to a trust root without a log entry and without a certificate-transparency check

- **Severity / CWE:** Low / CWE-295
- **Status:** Confirmed (read `Judge` and `knowsLog` whole; read sigstore-go v1.4.0 `pkg/verify/signed_entity.go`
  lines 702-718 and 850-925: SCTs are checked only with `requireSCTs`, log entries only with `requireTlogEntries`,
  and `requireObserverTimestamps` counts a verified RFC 3161 timestamp alone. Not run.)
- **Fixed:** 2026-12-24, by the change "a keyless signature counts as verified only with the public log entry and certificate
  proof its trust root asks for" (package SRL-SIGSTORE-1; R-SIG-007, R-SIG-008, Q-SIG-620). The trust root says what a bundle
  must prove, not the bundle: an entry of a listed log, and a certificate timestamp of a listed certificate transparency log. A
  root that lists no log is judged by the timestamp as before. Its builder checked five public bundles under the shipped root
  with both proofs required, those of PyPI's `sampleproject` 4.0.0 and npm's `abbrev` 3.0.1 among them, and all verify.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/signatures/scheme/sigstore/judge.go:129-137` (`Judge`), `judge.go:171-182` (`knowsLog`);
  the shipped root `internal/signatures/shipped/data/targets/trusted_root.json` lists two logs, a CT log and a
  timestamp authority
- **Description:** `Judge` builds the verifier with `WithObserverTimestamps(1)` and adds `WithTransparencyLog(1)`
  only when the bundle itself carries an entry of a log the root knows. The bundle is the signer's document: one
  without a log entry (or with an entry of a foreign log) drops the requirement, and one timestamp of an authority
  of the root is then enough. `WithSignedCertificateTimestamps` is never set, so the leaf's SCT is not checked
  against the root's CT logs either. The reference verifier (cosign, sigstore-go's own examples) requires both for
  the public Sigstore unless told otherwise. Neither `docs/security/artifact-signatures.md` nor R-SIG-007 or
  Q-SIG-41 says that Quader accepts an unlogged signature under a root that has a log.
- **Trigger condition:** a signer who holds a certificate of the root's CA for an anchored identity (a stolen OIDC
  token of a CI job, or a compromised CA key) uploads or serves a bundle with a timestamp of the root's public
  timestamp authority and no Rekor entry. The trust step answers `verified`; a gate with `onlyVerified` passes.
- **Impact:** the signing event is in no transparency log, so the identity's owner who monitors Rekor never sees the
  misuse; a certificate made with a stolen CA key and never submitted to CT passes as well. Authentication itself is
  not bypassed: the chain and the identity are still verified. Detection is what is lost.
- **Fix recommendation:** decide by the root, not by the bundle:
  `if len(r.tr.RekorLogs()) > 0 { opts = append(opts, verify.WithTransparencyLog(1)) }` and
  `if len(r.tr.CTLogs()) > 0 { opts = append(opts, verify.WithSignedCertificateTimestamps(1)) }`. A private root
  without a log keeps the timestamp-only path. If the weaker rule is wanted, write it down as a gap of
  `artifact-signatures.md`.
- **Regression test:** `internal/signatures/scheme/sigstore`, with `sigstoretest`: a root with a log, a CA and a
  TSA; a bundle with a valid chain and a TSA timestamp and no log entry; assert `Judgement.Known == false`. A second
  case with a leaf without SCT under a root with a CT log. Bytes, milliseconds.
- **Dependencies:** R-SIG-007, Q-SIG-41, Q-SIG-109; none of the documented gaps

<a id="sr-145"></a>

### SR-145: Quader makes and accepts RSA keys for its own signing identity

- **Severity / CWE:** Low / CWE-327
- **Status:** Confirmed (read `keytype.go`, `material.go`, `importkey.go`; policy deviation, not a break)
- **Fixed:** 2026-12-25, by the change "Quader's own signing identity takes an ECDSA P-256 or P-384 key only; an RSA key is
  refused with the accepted types named" (package SRL-SIGNKEY-1; R-SIG-045, R-SIG-046, R-SIG-047, Q-SIG-53, Q-SIG-425,
  Q-SIG-427), by the owner's answer of 2026-12-23, "Option A passt für mich". The key request, the import and the files of the
  Helm values take ECDSA P-256 and P-384 alone; a CA whose own key is RSA can still issue the certificate. An identity stored
  with an RSA key stays listed and signs nothing until an administrator replaces it (Q-SIG-2201). Unit tests and the integration
  area `signing` hold it.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/signing/keytype.go:21-36` (`KeyTypes`, `RequestKeyTypes`), `keytype.go:142-153` (`NewKey`,
  `rsa.GenerateKey(rand.Reader, 3072)`), `internal/signing/key/key.go:36`
- **Description:** the signing identity is a key Quader chooses. A key request can make RSA 3072, and an imported
  key or the key file of the Helm values may be RSA 2048, 3072 or 4096; RSA signs PKCS#1 v1.5 with SHA-256. The
  owner's policy is no RSA. The ecosystem does not force it: every Sigstore verifier reads ECDSA P-256 and P-384,
  and npm's registry signature takes P-256 alone (H-2886), so an RSA identity already leaves npm unsigned.
- **Trigger condition:** an administrator picks "RSA 3072" behind More options, or imports an RSA key or chain.
- **Impact:** policy only. A 2048-bit RSA key is the weakest signing key Quader's own attestations can carry.
- **Fix recommendation:** reduce `KeyTypes()` and `RequestKeyTypes()` to the ECDSA types and drop the RSA case of
  `NewKey`; refuse an RSA key at import and in the key file with the sentence of `acceptedText`.
- **Regression test:** `internal/signing`: `ParseKey` of a 2048-bit RSA PKCS#8 fixture and `NewKey("rsa-3072")`
  both answer the refusal. Bytes, milliseconds (the fixture is static; no key is generated in the test).
- **Dependencies:** [SR-146](#sr-146); H-2886,
  H-1192

<details>
<summary>The same flaw as module 5 (Management API handlers, files n to z) reported it: "The signing identity offers and accepts RSA keys the ecosystem does not force"</summary>

The duplicate check's note: Same RSA types of internal/signing/keytype.go, kept in the cryptography module where three other
findings refer to it; take over the API entry (internal/api/v1/signing_api.go:199-200), the accepted sizes (keytype.go:97-106),
the recorded decisions Q-SIG-53, Q-SIG-425, Q-SIG-426 and the earlier id SEC-026.

- **Severity / CWE:** Low (policy) / CWE-327
- **Status:** Confirmed (key types, generation and the API's request read). The choice is a recorded decision
  of the development agent (Q-SIG-53, Q-SIG-425, Q-SIG-426, "stands until the owner objects"), not an oversight.
  Round 1 wrote that no RSA use of Quader's own choice exists in the module; this one is.
- **Module:** Management API handlers, files n to z
- **Location:** `internal/signing/keytype.go:23-25` (types), `:29-36` (`KeyTypes`, `RequestKeyTypes`), `:97-106`
  (accepted sizes), `:153` (`rsa.GenerateKey(rand.Reader, 3072)`), `:58`, `:164` (PKCS#1 v1.5 with SHA-256);
  reached from `internal/api/v1/signing_api.go:199-200` (`keyType` of a key request) and the import
- **Description:** the installation's signing identity, whose key signs Quader's receipts and attestations, can
  be requested as RSA 3072 and imported as RSA 2048, 3072 or 4096, signing PKCS#1 v1.5. The verifiers of this
  identity (cosign and sigstore-go) take ECDSA P-256 and P-384, which are the default here, so no client forces
  RSA; the reason given is a certificate authority whose profile issues RSA only. Two further RSA uses are forced
  by a client and are no part of this finding: the Terraform repository key (RSA 3072, Q-TF-9: Terraform up to 1.5
  reads no EdDSA key, `internal/openpgp/secret.go:24-30`) and the apk repository key (RSA 4096, abuild's format).
  No post-quantum scheme is in use.
- **Trigger condition:** a holder of `security-settings:write` chooses RSA behind More options or imports an
  RSA identity.
- **Impact:** none today; a deviation from the owner's policy, with 2048-bit imports at the lower edge.
- **Fix recommendation:** drop `KeyRSA3072` from `RequestKeyTypes` and `KeyRSA2048` from `KeyTypes`, or record
  RSA for the identity as an exception the owner accepted, beside the two client-forced cases.
- **Regression test:** `internal/signing`, unit test: `RequestKeyTypes()` holds no RSA type and `KeyTypeOf` of a
  2048-bit RSA key is refused. Microseconds.
- **Dependencies:** the cryptography module's inventory. First reported as SEC-026.

</details>

<a id="sr-146"></a>

### SR-146: The chart offers RSA from 2048 bits for Quader's own TLS and signing certificates

- **Severity / CWE:** Low / CWE-326
- **Status:** Confirmed (read the values; the schema and the templates behind them were not read)
- **Fixed:** 2026-12-25, in two halves. The TLS certificates, on 2026-12-24, by the change "the certificates the Helm chart
  requests for Quader's own listeners and links are always ECDSA" (package SRL-CHARTKEYS-1; R-HA-063, Q-HA-347): the value
  `tls.certManager.privateKey.algorithm` is gone, and a pair of another key can only be brought, in `tls.existingSecrets`. The
  signing identity's certificate, by the same change as SR-145 (package SRL-SIGNKEY-1; R-HA-071, Q-SIG-2202):
  `signing.identity.certManager.privateKey` has the one member `size`, 256 or 384. Values that still set an algorithm fail at
  the render. Chart tests hold both.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `deploy/helm/quader/values.yaml:715-717` (`tls.certManager.privateKey`), `values.yaml:953-955`
  (the signing certificate's `privateKey`)
- **Description:** the default is ECDSA P-256, which is sound. The documented alternative is `RSA` with 2048, 3072
  or 4096 bits, for the listeners, the links between Quader's pods and the signing certificate. These are keys of
  Quader's own, made by cert-manager on the chart's word; no client of a listener needs RSA.
- **Trigger condition:** an operator sets `privateKey.algorithm: RSA`.
- **Impact:** policy only. Note also that the certificates Quader serves are classical in every case: a
  post-quantum certificate is not possible with cert-manager and Go's `crypto/tls` today.
- **Fix recommendation:** let the chart's schema accept `ECDSA` (256, 384) and `Ed25519` only; an operator who
  needs RSA brings a Secret of his own through `existingSecrets`.
- **Regression test:** the chart's render test: `privateKey.algorithm=RSA` fails the schema. Milliseconds.
- **Dependencies:** [SR-145](#sr-145)

<a id="sr-147"></a>

### SR-147: A DSA key of any size passes as an upstream archive key

- **Severity / CWE:** Low / CWE-326
- **Status:** Confirmed (read `checkCertificateAs`, `signingKeys`, `canSign`, `verifySignatures`, `VerifyDigest`;
  read ProtonMail go-crypto v1.5.2 `packet/public_key.go:1043-1051`: `VerifySignature` verifies DSA. Not run.)
- **Fixed:** 2026-12-24, by the change "an OpenPGP key too weak to trust, a DSA key below 2048 bits, no longer verifies a
  remote's metadata or a provider" (package SRL-PGP-1; R-DEB-020, R-RPM-017, R-TF-016, Q-DEB-380). A DSA key has the floor of an
  RSA key: one below 2048 bits is refused at the save of an APT or RPM remote with the reason, and verifies nothing, also where
  it was saved earlier or comes from a Terraform registry. Unit tests with two DSA keys of GnuPG hold both sides of the floor. A
  DSA key of 2048 bits and more stays accepted, because Terraform's registry takes DSA keys from publishers.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/openpgp/certs.go:96-105` (`checkCertificateAs`), `internal/openpgp/secret.go:201-205`
  (`canSign`), `internal/openpgp/verify.go:253-295` (`verifySignatures`)
- **Description:** the strict check of an upstream's certificates refuses an RSA key below 2048 bits and nothing
  else by algorithm. A DSA key (1024 bits in the old archive keys) passes `canSign`, and a signature by it with a
  SHA-256 tag verifies. The other OpenPGP path refuses DSA outright (`weak()` of
  `internal/signatures/scheme/openpgp/verify.go`); the two rules differ.
- **Trigger condition:** `deb.upstreamKeys`, an RPM remote's key file or a Terraform registry's `signing_keys`
  holds a DSA certificate; the metadata of that upstream is then accepted on a DSA-1024 signature.
- **Impact:** the integrity of a remote's index rests on an 80-bit key where the operator configured one; who can
  forge it serves packages of his own through the remote. The key is the operator's choice, hence Low.
- **Fix recommendation:** in the loop of `checkCertificateAs` refuse `packet.PubKeyAlgoDSA` (and ElGamal) the way
  the scheme's `weak()` does, and say so in the error.
- **Regression test:** `internal/openpgp`: `ParseCertificates` of a static DSA-1024 certificate fixture answers
  the refusal. Bytes, milliseconds.
- **Dependencies:** Q-DEB-35, R-DEB-020

<a id="sr-148"></a>

### SR-148: The refresh of the public trust root starts at the embedded TUF root each time and keeps no trusted metadata

- **Severity / CWE:** Low / CWE-345
- **Status:** Confirmed (read `refresh` whole, its one production caller, `StoreTrustRoot` whole and go-tuf v2.4.2
  `metadata/updater/updater.go:487-522` (`loadRoot`); the mechanism is traced, the attack needs signing keys that
  were not available to verify with. Not run.)
- **Fixed:** 2026-12-25, by the change "the public Sigstore root can no longer be turned back to an older root or key list by
  the update repository" (package SRL-TUF-1; R-SIG-017, R-SIG-041, Q-SIG-2200). Quader keeps the newest root, the targets
  metadata and npm's delegated role it verified, starts the next refresh from them and refuses an older version than those or
  than the release ships. Unit tests and a case of the integration area `signatures` hold it. The gap this left, a refresh that
  a stolen online key of the public repository could stop for good, closed with SRF-ROOTTUF-1 (Q-SIG-4040): a version Quader
  keeps holds a refresh back only while its document still verifies.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/signatures/shipped/refresh.go:35-45` (`refresh`: `tuf.DefaultRoot()`,
  `cfg.DisableLocalCache = true`); `internal/signatures/job/trust.go:350` (the task passes no `Root`);
  `internal/signatures/store/roots.go:34-78` (`StoreTrustRoot` compares the snapshot's version only)
- **Description:** every run of the task `signature-trust-root` builds a new go-tuf updater from the TUF root that
  sigstore-go embeds, with the local cache disabled. Nothing of the last verified run is handed to the next one:
  not the newest root, not the timestamp, not the versions of `targets.json` and of the delegated role
  `registry.npmjs.org`. `loadRoot` walks the root chain upwards and ends at the first HTTP 404, so the answer of
  the TUF server alone decides how far the chain goes. TUF's rule that a client never goes back to an older root
  and never accepts an older targets version rests on the client's persisted metadata; here the only memory is
  `signature_trust_roots.tuf_version_number`, the snapshot's version. A chain that ends at an older, not yet
  expired root, or a new snapshot that lists an older `targets.json`, passes every check of the updater, and
  `StoreTrustRoot` stores the result when its snapshot version is higher than the stored one. Neither
  `docs/security/artifact-signatures.md` (H-1170 is about no internet) nor R-SIG-017 names this.
- **Trigger condition:** someone who answers for the TUF repository (the operator's own mirror of
  `signatures.trust_root.url`, or a position between Quader and `tuf-repo-cdn.sigstore.dev` that breaks TLS) and
  who also holds signing keys that a newer root has rotated out: a threshold of an older unexpired root's keys, or
  the online snapshot and timestamp keys alone for a replay of an older, still unexpired `targets.json` under a
  new snapshot. No account of Quader is needed. Expiry is checked at the task's clock, so the window is the
  remaining validity of the older metadata (months for Sigstore's root and targets).
- **Impact:** the stored public Sigstore root or npm's key list is replaced by an older or attacker-chosen
  document that every later trust step judges with: a certificate authority, a log key or an npm key that was
  ended or removed after a compromise counts again, and a gate with `onlyVerified` passes artifacts signed with
  it. A defence in depth of TUF is missing, not a direct bypass: without the rotated-out keys nothing happens.
- **Fix recommendation:** persist what the refresh verified and start the next one from it. `RefreshOptions.Root`
  exists already: store the bytes of `up.GetTrustedMetadataSet().Root` and the versions of the root, of
  `targets.json` and of the delegated role beside the two documents, pass the stored root when its version is
  above the embedded one, and refuse a refresh whose root or targets version is below the stored one:
  `if got.RootVersion < have.RootVersion || got.TargetsVersion < have.TargetsVersion { return errRollback }`.
- **Regression test:** `internal/signatures/shipped` with `tuftest` (unit, milliseconds, a TUF repository of a few
  hundred bytes): refresh once against a repository at root version 2; then serve 404 for `2.root.json` and a
  snapshot of a higher version signed with the keys of root version 1; assert the second refresh is refused. A
  second case: a higher snapshot that lists an older targets version.
- **Dependencies:** R-SIG-017, R-SIG-040, H-1170;
  [SR-144](#sr-144)
  (both weaken what the public root proves)

<a id="sr-282"></a>

### SR-282: No signature Quader makes or checks is post-quantum, though the toolchain ships ML-DSA

- **Severity / CWE:** Info / CWE-327
- **Status:** Confirmed for the absence (grep of the non-test tree: no import of `crypto/mldsa`, `crypto/mlkem`,
  `circl` or the module's `mldsa_eddsa`; `go doc crypto/mldsa` answers in go1.27.5). Suspicion for where a client
  would read such a signature: not verified per ecosystem.
- **Fixed:** 2026-12-25, by the change "a Go remote stores a module only when the checksum database's answer carries both
  signatures of sum.golang.org" (package SRI-GOSUMDB-1; R-GO-012, Q-GO-860). A Go remote checks the ML-DSA-44 and the Ed25519
  signature before it records a module's hashes, and answers `502` and stores nothing when one is missing or wrong; the gap
  H-3387 has ended. A unit test holds it. Beside it, a backup's record is signed with Ed25519 and ML-DSA-65 since SR-002.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** repo-wide; the one place a post-quantum signature already arrives is the Go checksum database
  (`docs/spec/formats/go.md` H-3387)
- **Description:** the only post-quantum mechanism in use is the hybrid key exchange X25519MLKEM768 that Go's TLS
  offers by default (no `CurvePreferences` is set anywhere, so it is not switched off). Every signature is
  classical. Two places are open to the policy "post-quantum where possible" today: the notes of sum.golang.org
  carry an ML-DSA-44 signature Quader passes over (H-3387 waits for x/mod; `crypto/mldsa.Verify` is in the
  toolchain), and the tokens and seals Quader makes for itself are symmetric (HMAC-SHA-256, AES-256-GCM) and need
  nothing. Everything else is dictated by a client (OpenPGP for apt and rpm, ECDSA for Sigstore and npm, RSA for
  apk and Hex).
- **Trigger condition:** none; a statement of the state.
- **Impact:** none today. A forged Ed25519 note of the checksum database is the first place it would matter.
- **Fix recommendation:** verify the ML-DSA-44 line of a checksum database note with `crypto/mldsa` beside x/mod's
  Ed25519 check, and state in `docs/security/transport-encryption.md` that the hybrid key exchange is on and needs
  TLS 1.3.
- **Regression test:** `internal/formats/go` (the module of that format): a note with a valid Ed25519 line and a
  wrong ML-DSA-44 line is refused. Bytes, milliseconds.
- **Dependencies:** H-3387

<a id="sr-283"></a>

### SR-283: Critical notations of an OpenPGP signature are not judged

- **Severity / CWE:** Info / CWE-347
- **Status:** Confirmed (grep: no reader of `Notations` or `IsCritical` under `internal/openpgp`,
  `internal/signatures`, `internal/formats/untrusted`; the module judges them only in its own high-level path,
  go-crypto v1.5.2 `openpgp/read.go:600`, which Quader does not call. An unknown critical subpacket type is still
  refused by the module's parser, `packet/signature.go:730`.)
- **Fixed:** 2026-12-25, by the change "a signature reads as valid only when Quader read all of it" (package SRI-SIGREAD-1;
  R-SIG-003, R-DEB-020, Q-SIG-1250). A signature with a notation its signer marked critical is not read: an artifact reads "not
  supported", and a release document signed only that way is refused, by a remote without keys too. A notation on a key's own
  binding signatures is not judged. Unit tests hold it.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/openpgp/verify.go:326-340` (`verifyData`), `internal/openpgp/packets.go:164-172`
  (`VerifyDigest`), `internal/signatures/scheme/openpgp/openpgp.go:115` (`verifyKnown`)
- **Description:** Quader verifies the digest through `PublicKey.VerifySignature` and applies its own rules for
  hash, time and key. RFC 9580 section 5.2.3.24 asks a verifier to treat a signature with a critical notation it
  does not understand as invalid; Quader answers `valid`.
- **Trigger condition:** a signer marks a notation critical (a policy of his own, an expiry scheme of a tool).
- **Impact:** Quader may call a signature valid that GnuPG refuses. No forgery follows from it.
- **Fix recommendation:** in `verifySignatures` and `verifyKnown` skip (or mark invalid) a signature with a
  notation whose `IsCritical` is set.
- **Regression test:** `internal/openpgp`: a detached signature fixture with a critical notation does not verify.
  Bytes, milliseconds.
- **Dependencies:** none

<a id="sr-284"></a>

### SR-284: The CMS content-type attribute is required but its value is never compared

- **Severity / CWE:** Info / CWE-347
- **Status:** Confirmed (grep of the package: `oidContentType()` is used for presence only; `contentType` of the
  parsed SignedData is read only by `timestamp.go:95`. Not run.)
- **Fixed:** 2026-12-25, by the same change as SR-283 (package SRI-SIGREAD-1; R-SIG-006, Q-SIG-1252). The content of a NuGet
  signature is declared as id-data and the primary signer's attribute names it; a timestamp's attribute names a timestamp when
  it is there. A countersignature's attribute is not judged, and a timestamp without one stays accepted. A unit test holds it,
  and the committed real signatures keep their verdicts.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/signatures/scheme/nugetcms/nugetcms.go:192` (`readAttributes`),
  `internal/signatures/scheme/nugetcms/cms.go:243`
- **Description:** RFC 5652 section 11.1 requires the content-type signed attribute to equal the eContentType of
  the encapsulated content. The primary signature of a NuGet package is checked for the attribute's presence and
  for the message digest, not for the equality, and the eContentType of the primary SignedData is not held to
  `id-data`.
- **Trigger condition:** a signature whose attribute names another type than its content.
- **Impact:** none found: the content is parsed by Quader's strict reader of NuGet's signed text either way. A
  difference to NuGet's own verifier.
- **Fix recommendation:** compare the attribute's value with `out.contentType`, and require `id-data` there.
- **Regression test:** `internal/signatures/scheme/nugetcms`: a fixture with a content-type attribute of another
  OID is `invalid`. Bytes, milliseconds.
- **Dependencies:** none

<a id="sr-285"></a>

### SR-285: A cleartext message read from a content blob is not held to begin with its header

- **Severity / CWE:** Info / CWE-347
- **Status:** Suspicion (read `cleartext` and go-crypto v1.5.2 `clearsign.Decode`, which searches for the header
  after any leading text. Not verified: whether a row reaches the second branch with bytes other than the ones
  `split` already held to the prefix; Debian's and Helm's rows name the object's own blob as the content.)
- **Fixed:** 2026-12-25, by the same change as SR-283 (package SRI-SIGREAD-1; R-SIG-006, R-OCI-060, Q-SIG-1251). The signed text
  of an inline signature is the message the object itself is; with text before or after it the signature is malformed. The
  second, looser reading is gone. A unit test holds it.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/signatures/scheme/openpgp/content.go:91-99` (`cleartext`)
- **Description:** when the signed text is read from the content blob instead of the parsed object,
  `clearsign.Decode(bytes.TrimLeft(...))` accepts text before `-----BEGIN PGP SIGNED MESSAGE-----`. The object path
  (`split`, `packets.go:39`) and `internal/openpgp` (`VerifyClear`, `ClearText`) both require the prefix. Text after
  the signature is refused in all three.
- **Trigger condition:** a content blob with unsigned lines before the header, in a row whose object is not the
  blob itself.
- **Impact:** a verdict `valid` over a file whose first lines no signature covers; what a lenient reader of the
  file would take from those lines is the risk (the class of apt's old InRelease flaw).
- **Fix recommendation:** require `bytes.HasPrefix(trimmed, armorClear)` before `clearsign.Decode`, as `split` does.
- **Regression test:** `internal/signatures/scheme/openpgp`: a content blob with one line before the header is
  `malformed`. Bytes, milliseconds.
- **Dependencies:** none

<a id="sr-286"></a>

### SR-286: An RSA key of a JWK Set has no upper bound on its modulus

- **Severity / CWE:** Info / CWE-400
- **Status:** Confirmed for the missing bound (read `rsaKey`; grep of `crypto/rsa` and
  `crypto/internal/fips140/rsa` of Go 1.27.5 shows a minimum and no maximum modulus size). The cost per
  verification is reasoned, not measured.
- **Fixed:** 2026-12-25, by the change "an RSA key above 8192 bits of a login provider or a CI issuer is ignored and named in
  the key status" (package SRI-JWK-1; R-CI-003, Q-CI-770). Such a key is ignored as `rsa_key_too_large`, and one with an even
  modulus or an even exponent as invalid. Unit tests hold it.
- **Module:** Cryptography, repo-wide, and the signing packages
- **Location:** `internal/auth/jws/jwk.go:197-218` (`rsaKey`); the only bounds around it are
  `internal/auth/oidc/provider.go:36` (`maxDocument = 1 << 20` for a JWK Set and a token response) and
  `internal/ci/subject/subject.go:108` (a subject token of at most 16384 bytes)
- **Description:** `rsaKey` holds the modulus to `MinRSABits` and the exponent to 3 .. 2^31-1 and accepts any
  larger modulus the 1 MiB key document can carry. Every other RSA reader of the review's scope has a maximum
  (`scheme.Limits.MaxRSABits = 8192`, `repokeys.RSAMaxBits = 8192`); the standard library has none. A signature
  must be as long as the modulus, so a CI subject token reaches about 98,000 bits and an ID token inside a token
  response several million; a verification with such a key and a 31-bit exponent costs from tenths of a second to
  minutes of one core. r1 named the missing bound in its notes; the bound of the carrying document is added here.
- **Trigger condition:** only an issuer that an administrator configured (an identity provider or a CI issuer)
  and that serves a hostile key set, or whoever answers for its `jwks_uri`. Then each login callback or each
  token exchange that names the key costs the CPU; the token exchange needs no account of Quader.
- **Impact:** CPU of the serving replica burned by a party the installation already trusts for logins. No bypass.
- **Fix recommendation:** in `rsaKey`, beside the minimum:
  `if pub.N.BitLen() > MaxRSABits { return nil, IgnoredRSASize }` with `MaxRSABits = 8192`.
- **Regression test:** `internal/auth/jws` (unit, milliseconds): a JWK with a modulus of 8200 bits made from
  random bytes (no key generation) is ignored with `IgnoredRSASize`; one of 8192 bits is accepted.
- **Dependencies:** SEC-009 of the earlier report (the same place, filed under the authentication module);
  [SR-145](#sr-145) (the RSA decision)

<details>
<summary>The same flaw as module 2 (Authentication) reported it: "A JWK's RSA modulus has no upper bound"</summary>

The duplicate check's note: Same missing maximum in `rsaKey` (internal/auth/jws/jwk.go:197), the kept one confirmed against the
Go library and with the carrying documents' bounds; take over the verify call sites (jws/verify.go:129, :131), the refusal of an
even exponent and the dependency R-AUTH-006.

- **Severity / CWE:** Info / CWE-1284
- **Status:** Suspicion (read `rsaKey` and the 1 MiB bound of a JWK Set; the CPU cost of a verification with a very
  large modulus was not measured, and whether the Go release in use bounds the key size inside `crypto/rsa` was not
  checked)
- **Module:** Authentication
- **Location:** `internal/auth/jws/jwk.go:197` (`rsaKey`), `internal/auth/jws/verify.go:129` and `:131`
- **Description:** `rsaKey` requires at least 2048 bits and an exponent of 3 to 2^31-1 and accepts any larger modulus.
  The only bound is the document's size, so a modulus of several hundred kilobytes parses.
- **Trigger condition:** A configured login provider or CI issuer (or whoever controls its `jwks_uri`) publishes such
  a key and a token names it; for a CI issuer the token exchange is reachable without a credential.
- **Impact:** Each verification with that key costs CPU time far above a normal one. The key comes from an issuer the
  administrator configured, so this is a bound on a trusted party, not an open door.
- **Fix recommendation:** `if pub.N.BitLen() > 8192 { return nil, IgnoredRSASize }` and refuse an even exponent.
- **Regression test:** package `internal/auth/jws`, unit, milliseconds: a JWK with a 16384-bit `n` is ignored with
  `IgnoredRSASize`.
- **Dependencies:** R-AUTH-006

</details>

Reported here as well and kept with another module's finding of the same flaw: "A Terraform repository's signing key is made as
RSA 3072" in [SR-118](module-08-os-and-infrastructure-formats.md#sr-118); "An apk repository's v3 index is signed with RSA
although the v3 format and Quader's own reader take ECDSA" in [SR-121](module-08-os-and-infrastructure-formats.md#sr-121).

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-4164 | An apk package's `.SIGN.RSA.` signature is RSA PKCS#1 v1.5 over SHA-1, by the member's name | Medium | `internal/signatures/scheme/apkrsa/apkrsa.go` |
| H-1163 | ClamAV's legacy check (RSA without padding over the archive's MD5, a 1024-bit key) and not the detached signature | Medium | `internal/malware/database/verify.go:36-104` |
| H-1168 | A revoked certificate stays verified: no CRL, no OCSP in the trust step | Medium | `internal/signatures/trust/trust.go` (`caKnows`, `builds`) |
| H-67 | No revocation check for client certificates | Medium | `internal/httpserver/tls.go` |
| H-2478 | A Notation signature's expiry is not judged | Low | `internal/signatures/scheme/notation/notation.go:108` |
| H-1194 | The shipped Sigstore anchor knows any issuer and any identity | Medium | `internal/signatures/anchors/sigstore.go:47`, `internal/signatures/job/trust.go:101` |
| H-1195, H-1167 | A project owner adds anchors of the project while the switch is on | Low | `internal/api/v1/signatures_api.go:669` |
| H-1197 | A signature file itself is read without the gate | Low | `internal/signatures/gate/gate.go:393` |
| H-1198 | Signatures switched off: the gate passes | Low | `internal/signatures/gate/gate.go:202` |
| H-1229 (Q-SIG-211) | A writer of the repository reads past the gate | Low | `internal/signatures/gate/gate.go:323` |
| H-1223 (R-SIG-070) | A released artifact passes the gate | Low | `internal/signatures/gate/gate.go:466` |
| H-1192 | The signing key lives in memory, a Secret or the database, not in hardware | Medium | `internal/signing/key/key.go` |
| H-2886 | npm's registry signature takes ECDSA P-256 alone | Info | `internal/signing/keytype.go:75` |
| H-1233 | A timestamp whose authority names its signer by key is not read | Low | `internal/signatures/scheme/sigstore/proofs.go` |
| H-68 | The ops listener's temporary self-signed certificate | Low | `internal/httpserver/tls_temporary.go` |
| H-4233 | A gem's certificate chain is shown, not judged | Low | `internal/signatures/scheme/gemx509/gemx509.go:185` |
| H-3387 | The Go checksum database's Ed25519 signature alone is checked, not ML-DSA-44 | Low | `docs/spec/formats/go.md:1739` |
| H-1304 to H-1374 | The stored-content keys: export, backups, destruction (headings read, bodies not) | not rated | `internal/blob/keys` |
| H-3311 (`docs/security/artifact-signatures.md`) | a PyPI upload's attestations are parsed in the serving replica; an upload without a publisher has every attestation refused unread | Low | `internal/signatures/upload/upload.go`, `internal/signatures/scheme/sigstore/upload.go:61-101` |
| H-1170 (`docs/security/artifact-signatures.md`) | without internet the public Sigstore root is the release's snapshot | Low | `internal/signatures/shipped/release.go:52-61`, `internal/signatures/store/roots.go:82-95` |
| H-1166 (`docs/security/artifact-signatures.md`) | the signature worker reads hostile containers in process; a check that runs out of time leaves its goroutine running | Low | `internal/signatures/scheme/all/all.go` (`run`) |
| H-4233 (`docs/spec/formats/rubygems.md`) | a gem's certificate chain is shown, not judged; such a signature never becomes trusted | Info | `internal/signatures/scheme/gemx509/gemx509.go` |
| H-1187, H-1189, H-4680 (`docs/security/artifact-signatures.md`) | Quader's own attestations: the served trusted root holds no log and no timestamp authority; the statement says what Quader saw at signing time | Low | `internal/signing/root.go`, `internal/signing/attest/attest.go:344-412` |
| Q-VSX-66 (`docs/spec/formats/vsx.md`, a decision, not a gap) | an Open VSX signature keeps no evidence and stays untrusted by design | Info | `internal/signatures/scheme/openvsx/openvsx.go` |
| Q-CONAN-34 (`docs/spec/formats/conan.md`, a decision) | a Conan plugin's signature is named and never verified (`scheme_unknown`) | Info | `internal/signatures/scheme/conanplugin/conanplugin.go` |

## Checked and found sound

| Defence | Where |
|---|---|
| JWS: allow list RS/PS/ES256/384 and EdDSA; `none` and HMAC never; algorithm bound to key type and curve; RSA at least 2048; no key or URL from the token's header; `crit` refused; duplicate JSON members refused; strict base64url | `internal/auth/jws/verify.go`, `parse.go`, `jwk.go` |
| JWK RSA exponent bounded to 31 bits and at least 3 | `internal/auth/jws/jwk.go:202-212` |
| OpenPGP verification: SHA-256 or stronger only, one cleartext message with nothing before or after, at most 32 signatures, future skew 10 min, signature expiry, key created before the signature, revocation, key and subkey expiry at now and at signing time, signing flags | `internal/openpgp/verify.go:109-322`, `certs.go:116-129` |
| OpenPGP scheme: hash below SHA-256 and DSA refused, RSA minimum, validity judged at the proven or receipt time | `internal/signatures/scheme/openpgp/verify.go` (`weak`, `validAt`) |
| RPM header signature: the payload is held to the digests of the signed main header before the header is hashed | `internal/signatures/scheme/openpgp/rpm.go:26-90`, `internal/formats/rpm/rpmfile/rpmfile.go:519` |
| CMS (NuGet): message-digest attribute required and compared in constant time, signing-certificate-v2 checked, SHA-1 refused for digest, signature and imprint, one signer, bounds on countersignatures and timestamps, BER and zip pre-walk bounds | `internal/signatures/scheme/nugetcms/*.go`, `scheme/rawkey/pki/bounds.go` |
| Raw keys: RSA minimum and maximum bits, P-256/384/521, Ed25519; a chain signed with SHA-1, MD5 or DSA refused | `internal/signatures/scheme/rawkey/pki/certs.go` |
| Notation: the chain Quader reads and the chain the library verifies come from the same decoder (no parser differential) | `internal/signatures/scheme/notation/envelope.go`, notation-core-go v1.3.0 `signature/jws` |
| Trust step: code-signing EKU for a CA anchor, timestamp authority with EKU timeStamping judged at the token's time, a time proof only from a log or authority of the scope, project anchors only add | `internal/signatures/trust/trust.go`, `internal/signatures/job/trust.go:128-160` |
| Gate fails closed: pending waits, a missing trust row is pending, no snapshot is an error, a classifier answer of the wrong length is an artifact, a store error is returned, `Issued` never passes | `internal/signatures/gate/decide.go`, `assess.go`, `gate.go` |
| Who adds a trust anchor: `security-settings:write`, or the project's owner while the switch `ProjectAnchors` is on; a Sigstore issuer must be an HTTPS URL at save, patterns are anchored, CA anchors need RSA 2048+ or P-256/384/521 or Ed25519 and a fitting EKU | `api/openapi.yaml` (`createSignatureAnchor`, `createProjectSignatureAnchor`), `internal/signatures/anchors/ca.go`, `sigstore.go` |
| The public Sigstore root is refreshed through go-tuf's updater from the embedded TUF root: versions, expiry, lengths and hashes verified, nothing written to disk, bounded downloads, a signed target that does not parse is refused and the old one kept | `internal/signatures/shipped/refresh.go:27-124`, `internal/signatures/job/trust.go:342-371` |
| Stored secrets: AES-256-GCM, 32-byte keys, a random 96-bit nonce per seal, AAD binds table, column and row, HKDF-SHA-256 per purpose with distinct info strings (journal, cursors, challenge seal, flow seal, download grant, registry token and its seal per incarnation) | `internal/secrets/keyring.go`, `session_seal.go`; the callers of `Derive` listed in Notes |
| Blob encryption: per-object data key, 64 KiB AES-256-GCM segments, nonce from HMAC of a random per-write seed with mark and index, final segment binds length and digest, at most 2^31 segments per key, wrap key per wrap with a random salt, key commitment compared in constant time, keys redacted in logs | `internal/blob/blobcrypt/*.go` |
| Private keys at rest: the signing identity's key is PKCS#8 sealed by the key ring under its row, opened only by the worker's job, the DER cleared; the type renders the redaction marker in `String`, `GoString`, `LogValue`, `MarshalJSON`, `MarshalText` | `internal/signing/key/key.go:39-127` |
| Repository keys: generated from `crypto/rand`, sealed by the key ring, an opaque signer hides the private key; import bounds PBKDF2 at 1,000,000 iterations and RSA at 2048 to 8192 bits | `internal/repokeys/rsa.go`, `signer.go`, `custody.go:1-140` |
| OpenPGP secret import: Argon2 and iteration bounds, one derivation at a time, self-test after import | `internal/openpgp/secret.go` |
| Tokens: 32 bytes of `crypto/rand`; stored as SHA-256 of the whole token (256 bits of entropy, no slow hash needed) and looked up by the hash, so no comparison of secrets in Go; sessions and CSRF the same with `subtle.ConstantTimeCompare` | `internal/auth/token/format.go:61-104`, `internal/auth/session/cookie.go:47`, `csrf.go:70` |
| The local administrator's password: argon2id only, at least 64 MiB, 3 passes, 4 lanes, 16-byte salt, constant-time comparison of the key and of the user name | `internal/auth/oidc/argon.go:19-131`, `breakglass.go:515` |
| MACs compared with `hmac.Equal` | `internal/auth/registrytoken/token.go:384`, `internal/auth/downloadgrant/grant.go:150` |
| `math/rand`: only `math/rand/v2` for jitter and sampling, never for a secret | `internal/authz/engine.go:457`, `internal/cluster/kv/valkey.go:471`, `internal/mirror/policy.go:53`, `internal/bastion/cache/sweep.go:149`, `internal/backup/create/diff.go:80`, `internal/meta/postgres/retry.go:201`, `internal/remotecuration/queue/service.go:76` |
| `InsecureSkipVerify` with `VerifyConnection`, Valkey verify-ca: the chain is verified against the configured CA; verify-ca without a CA is refused | `internal/cluster/kv/valkey_tls.go:84` |
| The same for PostgreSQL verify-ca and `require` with a root file; weaker modes need `allow_insecure`; TLS 1.2 forced | `internal/meta/postgres/connect.go:195-207`, `internal/config/database.go:122-138` |
| The same for OTLP: chain and server name verified by hand, an empty server name refused, the CA reloads | `internal/observability/otlp.go:82-87` |
| Client certificates: a mode other than `none` without `client_ca_file` is refused, never the system roots; a CA that did not load is an empty pool | `internal/config/tls.go:117-122`, `internal/httpserver/tls.go` |
| Links between pods: mutual TLS against `internal_tls.ca_file`, the peer's DNS name matched exactly (no wildcard, no common name), an empty pool when the CA is not loaded | `internal/httpserver/link_tls.go:51-172` |
| No hard-coded private key in non-test code (grep for PEM private-key headers: one hit, the refusal of secret material in a certificate) | `internal/openpgp/certs.go` |
| No test helper with key material is linked into the server: the only non-test importer is a fixture tool | `internal/tools/sigstorefixtures/main.go:29` |
| Sigstore reads: JSON depth and value bounds before every decoder; chain count and certificate size before a parse; a blob read is compared with its SHA-256; JSON pointers bounded; layer media types from an allow list | `internal/signatures/scheme/sigstore/read.go`, `bundle.go`, `legacy.go`, `source.go` |
| Sigstore subject binding: message digest, statement subject by sha256 or sha512, the legacy layout's `docker-manifest-digest`; a certificate signed with SHA-1 or MD5 and an RSA key outside the bounds refused | `internal/signatures/scheme/sigstore/integrity.go`, `proofs.go`, `sigstore.go` |
| PEP 740: exactly one subject, the name compared as PyPI normalises it, SHA-256, the two predicate types only; the publisher table (GitHub, GitLab, Google, CircleCI, npm) compares issuer and claims exactly | `internal/signatures/scheme/sigstore/pep740.go`, `publisher.go` |
| Upload check of an attestation: the leaf must build to a root of the scope and a log entry of the same root must verify (sigstore-go v1.4.0 `VerifyTlogEntry` compares signature, certificate and payload hash; integrated time inside the leaf's validity) | `internal/signatures/scheme/sigstore/upload.go:61-101` |
| A key-signed bundle: a key named by hint that fails is `signature_mismatch`, no known key is `no_key`; a refusal drops key IDs unless the state is invalid | `internal/signatures/scheme/sigstore/sigstore.go`, `internal/signatures/scheme/rawkey/pki/outcome.go:153-170` |
| Upload of signatures: at most 8 attestations of 256 KiB; the publisher statement is written from the CI job of the token, never from the request; roots are the public root and the anchors of the scope at the epoch | `internal/signatures/upload/upload.go`, `statement.go` |
| The integrity check takes anchors' keys plus the keys an upstream announces; the trust step verifies again with the anchors' keys alone, key IDs serve blocks only | `internal/signatures/job/job.go` (`input`), `internal/signatures/trust/trust.go:60-458`, `internal/signatures/store/settings_keys.go` |
| Verdicts are rolled back when the anchor epoch moved during a check; evidence bounded to 512 KiB | `internal/signatures/job/job.go` (`holdEpoch`) |
| A refreshed root is stored only above the stored and the release's snapshot version; a refresh that removes or changes an entry narrows and fails closed; a document that does not read narrows | `internal/signatures/store/roots.go:34-78`, `internal/signatures/shipped/narrow.go` |
| TUF targets: length and hashes against the signed targets metadata, download bounded to the length the updater allows, signed targets that do not parse refused, npm's key document bounded to 256 KiB | `internal/signatures/shipped/refresh.go:72-124`, `npm.go` |
| Anchors: project anchors only while the switch is on (row lock), shipped anchors can only be switched, configuration anchors not at all; material of one kind only; a private key in any text of the material refused | `internal/signatures/store/anchors.go:100-400`, `internal/signatures/anchors/material.go`, `anchors.go` |
| Public-key anchors: one PEM `PUBLIC KEY` block and nothing around it; OpenPGP anchors refuse DSA and unknown algorithms; the packet framing reader is bounded | `internal/signatures/anchors/publickey.go`, `openpgp.go`, `packets.go` |
| A block's identity pattern is anchored as `^(?:...)$` (RE2); key IDs compared without case | `internal/signatures/blocks.go`, `internal/signatures/anchors/material.go:163-169` |
| Gate serving side: order of refusals, wait slots, `Subtract`, `Narrowed` and `Chosen` fail closed, an `Issued` row never passes, a classifier answer of the wrong length keeps every item an artifact; the impact count applies the gate's own decision under both snapshots | `internal/signatures/gate/serve.go`, `wait.go`, `snapshot.go`, `decide.go`, `assess.go`, `impact.go:270-329`, `internal/signatures/gateset/setting.go` |
| A release of the gate is one row per repository and artifact, audited on grant and on withdrawal | `internal/signatures/store/releases.go:140-200` |
| Ansible collection chain MANIFEST.json to FILES.json to every file; two archive entries of the same cleaned name, hard links, devices, sparse files and escaping symlinks refused before the chain is read | `internal/signatures/scheme/openpgp/ansible.go`, `internal/formats/untrusted/tar.go:14-313` (`TarReader.admit`) |
| CRAN and content schemes read bounded content and verify the digest the signature names | `internal/signatures/scheme/openpgp/cran.go`, `content.go` |
| npm registry signature by `keyid`, cosign sign-blob tries every key, an expired key does not count, sizes bounded | `internal/signatures/scheme/rawkey/rawkey.go`, `rawkey/pki/read.go` |
| Dispatch of a check: object size bound, timeout, panic recovery | `internal/signatures/scheme/all/all.go` |
| Signing identity: request bounds (subject, absolute URIs without user, e-mail); the chain is held to leaf not CA, digitalSignature, codeSigning, SAN, validity with 24 h left, a path to a self-signed root | `internal/signing/request.go`, `material.go`, `root.go` |
| Quader's own signatures: DSSE PAE with the hash of the key type, the bundle read back through sigstore-go before it is stored; npm's message `<name>@<version>:<integrity>` with ECDSA P-256 over SHA-256 | `internal/signing/bundle/bundle.go`, `npmsign/npmsign.go`, `npm.go`, `statement/statement.go:1-230` |
| An attestation's facts come from the item's rows and the checks' rows, never from a request; it is made again when the bytes, the identity or the malware state change | `internal/signing/attest/attest.go` |
| The worker's key holder: an uploaded key is opened with the ring, compared with the identity's key hash before use, and dropped when the identity is retired | `internal/signing/job/holder.go` |
| Repository keys: sealed under the row's id as additional data, import bounds per kind, a fingerprint known to another repository refused, promote, retire and reinstate audited and journaled | `internal/repokeys/custody.go:100-559` |
| Blob keys: export lists sealed rows as they lie, import opens every value before it writes and refuses another installation without the flag, constant-time key comparison, keys drawn only over an empty location | `internal/blob/keys/export.go`, `draw.go` |
| TLS material: immutable snapshots, an empty pool (not nil) when a CA did not load, a pair read again on a half-written rotation | `internal/tlsfiles/reloader.go:1-420`, `internal/httpserver/tls.go` |
| Outbound TLS: `RootCAs`, `MinVersion` and the named client certificate only; no `InsecureSkipVerify` for an upstream. Repo-wide grep: the three `InsecureSkipVerify` sites (Valkey, PostgreSQL, OTLP) each carry a `VerifyConnection` | `internal/outbound/factory.go:425-480` |
| Git over SSH: host keys pinned per host, no trust on first use, `HostKeyAlgorithms` from the pinned keys, the remote path quoted as Git quotes it, the advertisement bounded to 64 KiB | `internal/outbound/ssh.go` |
| WebAuthn assertion: declared credential, type `webauthn.get`, constant-time challenge comparison, origin, not cross-origin, rpIdHash, user-present flag, signature over authData and SHA-256 of clientDataJSON; the challenge is sealed with AES-GCM under an HKDF key for 2 minutes, bound to its purpose | `internal/auth/oidc/securitykey.go` |
| Ollama key authentication: ssh-ed25519 only, the signature covers method, URL with raw query and body hash, the time within 300 s, verified before any database read | `internal/auth/ollamakey/ollamakey.go`, `internal/auth/stage.go:755-850` |
| A client-certificate principal is the leaf of `r.TLS.VerifiedChains[0]` only; nothing is read from a header | `internal/auth/certificate.go` |
| OpenPGP armor: nothing but white space between blocks, the block type compared, the body bounded; generated keys Ed25519 v4 (EdDSALegacy), import held to v4, Ed25519 or RSA 3072+, not revoked, no expiry, no signing subkey, a self-test | `internal/openpgp/armor.go`, `openpgp.go`, `sign.go`, `secret.go:1-200` |
| Client certificate upload: 64 KiB, 10 certificates, one unencrypted key that must be the leaf's, PEM block types from a list, at least one host pattern | `internal/clientcerts/parse.go` |
| A flaw suspected and not found: an upstream-announced npm `keyid` equal to an anchor's cannot make a signature trusted (the trust step verifies with the anchor's key) | `internal/signatures/trust/trust.go` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/signatures/store/store.go`, `blocks.go`, `declared.go`, `findings.go`, `issued.go`, `journal_replay.go`, `views.go`, `verdicts.go`, `gate.go`, `upload.go`, `common.go`, `discovery.go`, `settings.go`; `releases.go` from line 200; `anchors.go` lines 1-100 and from 400; `trust.go` outside 76-140; `checks.go` lines 1-150 | time; database rows of the signature store, no parser of foreign data among them by their imports and names |
| `internal/signatures/gate/preview.go`, `impact.go` lines 60-270, `metrics.go` | time; an administrator's preview and count over stored rows |
| `internal/signatures/job/blobs.go`, `kinds.go`; `internal/signatures/signatures.go`, `signer.go`, `records.go`, `badge.go`; `internal/signatures/shipped/shipped.go` lines 1-67; `scheme/scheme.go` lines 110-220 | time; types and reads of the store |
| `internal/signing/job/job.go`, `watcher.go`, `kinds.go`; `internal/signing/store/*.go`; `internal/signing/attest/work.go`; `internal/signing/statement/statement.go` from line 230; `internal/signing/signing.go` | time; the signing job's queue and rows, fed by Quader's own tables |
| `internal/repokeys/keyset.go`, `store.go`, `reseal.go`, `journal.go`, `format.go`, `kind.go`; `custody.go` lines 1-100 | time |
| `internal/blob/keys/holder.go`, `destroy.go`, `rows.go`, `reseal.go`, `replay.go`, `backups.go`, `generation.go`, `columns.go`, `ids.go` | time; key destruction and reseal are acts of an instance administrator |
| `internal/secrets/report.go`; `internal/tlsfiles/reloader.go` from line 420; `internal/openpgp/secret.go` from line 200; `internal/outbound/factory.go` outside lines 425-480 | time |
| Whether `x-quader-permission` is enforced centrally for the anchor, block, release and signing-identity operations | the handlers are under `internal/api`, another module; taken from the specification |
| The chart's schema and templates behind `privateKey`; the bodies of the five security pages beyond the gap headings and the lines cited | time |
| `internal/formats/apk/adb` beyond `sign.go` and `write.go:32-82`, `internal/formats/hex/registry`, `internal/formats/vsx/sigzip`, `internal/malware/database/verify.go` beyond the lines r1 cites | format modules of other reviewers |
| That apk 3 clients read an ECDSA key file; the CPU cost of an oversized RSA verification; a refresh against a rolled-back TUF repository | not verifiable statically; nothing was run |

## Notes

**Round 1.**

TLS facts, as the code has them:

- Minimum version: `server.tls.min_version` default `1.2`, the other value `1.3` (`internal/config/tls.go:8,28`); the
  chart's `tls.minVersion` is `"1.2"`; outbound `min_version` default `1.2` (`internal/config/outbound.go:96`);
  Valkey, PostgreSQL and OTLP force 1.2 as the floor.
- Cipher suites: TLS 1.2 has an explicit list of six ECDHE AEAD suites (ECDHE-ECDSA and ECDHE-RSA with
  AES-128-GCM, AES-256-GCM, CHACHA20-POLY1305; `cipherSuites()` of `internal/httpserver/tls.go:156`); TLS 1.3 uses
  Go's.
- Curve preferences: no `CurvePreferences` in any non-test `tls.Config` (grep). Go 1.27's defaults apply, so the
  hybrid X25519MLKEM768 is offered and accepted and is not switched off by a list. It is negotiated only in
  TLS 1.3; with the default minimum of 1.2 a client that speaks 1.2 only gets a classical exchange.
- Client authentication: `none` (default), `verify_if_given`, `require`; any mode but `none` needs
  `client_ca_file`; the links between pods always require a certificate of `internal_tls.ca_file` with an exact
  DNS name.
- Internal CA: Quader's code generates none. The chart asks cert-manager for leaves from the operator's issuer:
  ECDSA P-256 by default, 2160h validity, renewal 720h before the end, `rotationPolicy: Always`. The development
  PKI (`deploy/dev/pki.yaml`) is a self-signed ECDSA P-256 root of 87600h. The ops listener's temporary
  certificate is ECDSA P-256 for one hour, renewed ten minutes before its end, with a 120-bit serial.

Other notes:

- The purposes of `KeyRing.Derive` (one HKDF info each): `journal.KeyPurpose`, `items.CursorKeyInfo`,
  `ChallengeSealInfo`, `FlowSealInfo` (OIDC), `FlowSealInfo` (CI account), the download grant's `info`,
  `registrytoken.KeyInfo` and `SealInfo` with the incarnation, the session seal's purpose. No HMAC key was found
  to serve two purposes. The two constants named `FlowSealInfo` have different values ("quader oidc flow v1",
  `internal/auth/oidc/flowcookie.go:25`; "quader ci-account flow v1", `internal/ci/account/flow.go:24`), and the
  download and upload grants have a key each (`internal/auth/downloadgrant/grant.go:28,43`).
- The ring's root key is used directly as an AES-256-GCM key and as the HKDF input of the derived keys
  (`internal/secrets/keyring.go:89-110,355-371`). Not a break with HKDF; a derived sealing key would separate them.
- Seals use a random 96-bit nonce under one long-lived ring key. The count of seals per key was not assessed
  against the 2^32 bound of random-nonce GCM; rotation by `secrets-reencrypt` exists.
- A JWK's RSA modulus has a lower bound and no upper one (`internal/auth/jws/jwk.go:213-216`); the size bound of the
  key document that carries it was not read.
- ProtonMail go-crypto v1.5.2 ships post-quantum OpenPGP packages (`mldsa_eddsa`, `mlkem_ecdh`); Quader uses none,
  and no client of the formats reads such keys.
- `publicRootVerifies` (`internal/signatures/job/trust.go:106`) judges with any identity on purpose (R-SIG-084,
  Q-SIG-455); it shares the missing log requirement of the first finding.
- The DSA finding reaches a Terraform remote through keys the upstream registry itself names
  (`internal/formats/terraform/mirror_verify.go:36`): that is Terraform's trust model and not a flaw of its own.
- Commands run: grep, ls, wc, `go doc crypto/mldsa`, `go doc crypto/mlkem`, `go env GOMODCACHE`, reads of the module
  cache. No build, no test, no change in the repository.

**Round 2.**

- TLS facts of round 1 hold and were confirmed in the code: `MinVersion` from the configuration (1.2 by default),
  six ECDHE AEAD suites for TLS 1.2 (`internal/httpserver/tls.go` `cipherSuites`), no `CurvePreferences` in any
  non-test `tls.Config` (so Go 1.27.5 keeps X25519MLKEM768), client authentication only with `client_ca_file`,
  an empty pool when the CA did not load, outbound `MinVersion` 1.2 or above everywhere (grep of `MinVersion`,
  `InsecureSkipVerify`, `CurvePreferences`, `HostKeyCallback`, `InsecureIgnoreHostKey` over non-test code).
- The upload check of a PyPI attestation (`internal/signatures/scheme/sigstore/upload.go:70-101`) requires a log
  entry, unlike `Judge`, and never checks the leaf's SCT. It is a second place of the certificate-transparency
  half of the finding of round 1 named below; the same option closes both:
  [SR-144](#sr-144)
  A Rekor v2 entry (a proof without a promise) is refused at upload, a functional limit, not a security one.
- An Ollama client's signed request can be replayed within its 300 seconds: the signature covers no nonce. That
  is the client's protocol; whether the answer it gets (a short-lived token) needs more belongs to the
  authentication module.
- The check for a fingerprint known to another repository (`internal/repokeys/custody.go`, 409
  `signing_key_known`) tells an importer that some repository holds the key. Whoever imports a key holds its
  private part, so nothing is learned about a key one does not own.
- Generated OpenPGP repository keys carry no expiry, by design (`internal/openpgp/secret.go:15`, and an import
  refuses a key with one, `secret.go:162`); rotation is the promote and retire flow.
- A client certificate an administrator uploads is held to no key size and no validity; an expired one is stored
  and shown by the expiry gauge.
- Leads of `docs/projektplan/SECURITY_REPORT.md` followed: SEC-009 (finding above); apk v3 with RSA (finding
  above); the default `allowed_signing_algs`, WebAuthn RS256, the service-account JWT and Debian's `MD5Sum`
  (inventory rows); certificate login and the TLS configuration (sound, above); the verification internals of
  `internal/openpgp` (round 1's findings stand, `armor.go` and `openpgp.go` read now and sound).
- No flaw was found in code that round 1 called sound.
- Commands run: grep, ls, wc, sed -n, `go version`, `go list -m -f` for the module cache path, reads of the module
  cache (sigstore-go v1.4.0, go-tuf v2.4.2) and of GOROOT. No build, no test, no change in the repository.
