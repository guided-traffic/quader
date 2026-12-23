# Security review · cryptography inventory

Part of the [security review report](../SECURITY_REPORT.md): every use of asymmetric cryptography, of MD5 and of SHA-1 the
reviewers met at the code of commit `4cbed434e1`, by module and sweep. The owner's policy is no RSA and post-quantum schemes
where possible; the class says whose choice a use is (Quader's own, forced by a format or a third party). A use that breaks the
policy without need is a finding in its module's file; this page is the list, not the judgement. Rows are as the reviewers wrote
them; a place two reviewers read stands once per reviewer.

## Module 1: HTTP edge

Findings and context: [module-01-http-edge.md](module-01-http-edge.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/httpserver/tls.go:142`, `:156` | TLS 1.2 minimum by default, 1.3 optional; TLS 1.2 suites ECDHE-ECDSA and ECDHE-RSA with AES-128-GCM, AES-256-GCM, ChaCha20-Poly1305; TLS 1.3 groups are Go's defaults (hybrid X25519MLKEM768 included) | Client listeners | own (the suite list and the minimum are Quader's choice; no key size or key type enforced on the loaded pair) |
| `internal/httpserver/tls_temporary.go:92` | ECDSA P-256 key, self-signed X.509, 120-bit random serial, 1 h | Temporary certificate of the operations listener (H-68) | own |
| `internal/httpserver/link_tls.go` | X.509 chain verification against the internal CA, exact DNS name | Mutual TLS between roles | third-party material (Go `crypto/x509`; no minimum key size or hash enforced beyond Go's defaults) |
| `internal/httpserver/chain.go:273` | `crypto/rand` | Trace and request IDs | own |
| `internal/webui/webui.go:393`, `internal/docserver/docserver.go:204`, `internal/docsite/handler.go:86` | `crypto/rand.Text` (at least 128 bits) | CSP nonce per response | own |
| `internal/auth/session/csrf.go:70` | SHA-256, constant-time compare | CSRF token check | own |
| `internal/api/v1/idempotency.go:130` | SHA-256 | Hash of the canonical request body | own |
| `internal/api/edge/list.go:210` | SHA-256 cut to 128 bits | Fingerprint of a list query inside the cursor (integrity of use, not a secret) | own |
| `internal/statusbadge/render.go` (`tagOf`), `internal/legaltext/legaltext.go:70`, `internal/docsite/docsite.go:274`, `internal/webui/build.go:28` | SHA-256 (the badge's cut to 128 bits) | ETags and the build identifier | own |
| `internal/hopmark/hopmark.go:44` | SHA-256 | Pseudonym of a hop in the loop mark | own |
| `internal/avatar/store.go:181`, `internal/webui/shared/shared.go:131` | SHA-256 | Verification of a blob against its row before serving | own |
| `internal/api/edge/digest.go:63` | SHA-256, SHA-512 | `Repr-Digest` of a served file | own |
| `internal/api/rawfiles/handler.go:551`, `internal/api/edge/links.go:66` | SHA-1, MD5 beside SHA-256 and SHA-512 | Checksums a deploy declares and an item view shows, as the ecosystems' clients send them; SHA-256 is the identity | third-party (formats; SHA-1 and MD5 are compared, never trusted as identity) |
| `internal/ci/account/flow.go:82`, `:129` | AES-256-GCM, key derived with HKDF from the key ring (`Derive`), AAD the SHA-256 of the state | Sealing the connect flow into its cookie | own |
| `internal/ci/account/flow.go:56`, `:138` | SHA-256 | Flow cookie name from the state; PKCE challenge S256 | own |
| `internal/auth/session/cookie.go:28`, `:47` | `crypto/rand` 32 bytes; SHA-256 | Session and CSRF secrets; the stored hash of a secret | own |
| `internal/auth/session/csrf.go:66` | SHA-256, `subtle.ConstantTimeCompare` | CSRF token check | own |
| `internal/httpserver/link_tls.go:151` | TLS client configuration, Go's default suites and curves, minimum version from the configuration | Links between replicas (mTLS) | own |
| `internal/webui/build.go:28` | SHA-256 | Build ID of the embedded UI | own |
| `internal/docsite/docsite.go` (`etagOf`) | SHA-256 cut to 96 bits | ETag of a documentation page, no security purpose | own |
| `internal/api/v1/idempotency.go:130` | SHA-256 | Hash of the request body of an idempotent request | own |
| `golang.org/x/image v0.49.0` | none (decoder) | WebP decoding of avatars; its size check carries the pixel bound | third-party |

Round 2: No use of MD5, SHA-1, RSA or another asymmetric algorithm was met in the files of this round. The earlier round's
finding about RSA certificates and TLS 1.2 on the listeners stands; the link client of `link_tls.go:151` names no
cipher list of its own and inherits the same defaults.

## Module 2: Authentication

Findings and context: [module-02-authentication.md](module-02-authentication.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/auth/jws/verify.go:129` | RSASSA-PSS, SHA-256/384/512 (PS256/384/512), at least 2048 bits | verify ID tokens of login providers and CI issuers | third-party |
| `internal/auth/jws/verify.go:131` | RSASSA-PKCS1-v1_5, SHA-256/384/512 (RS256/384/512), at least 2048 bits | verify ID tokens of login providers and CI issuers | third-party |
| `internal/auth/jws/jwk.go:213` | RSA public key from a JWK (no upper bound) | key material of a provider's JWK Set | third-party |
| `internal/auth/jws/verify.go:143` | ECDSA P-256, P-384 (ES256, ES384) | verify ID tokens | third-party |
| `internal/auth/jws/verify.go:117` | Ed25519 (EdDSA) | verify ID tokens | third-party |
| `internal/auth/oidc/securitykey.go:209`, `internal/config/login.go:482` | RSASSA-PKCS1-v1_5, SHA-256 (RS256), at least 2048 bits | verify the local administrator's security key assertion | own |
| `internal/auth/oidc/securitykey.go:204` | ECDSA P-256, SHA-256 (ES256, ASN.1) | verify the local administrator's security key assertion | own |
| `internal/auth/oidc/securitykey.go:206` | Ed25519 | verify the local administrator's security key assertion | own |
| `internal/auth/ollamakey/ollamakey.go:168` | Ed25519 (ssh-ed25519 only) | verify Ollama's signed token request | third-party |
| `internal/clientcerts/parse.go:146`, `:166` | RSA, ECDSA or Ed25519 private key with its X.509 chain (no size rule) | the operator's client certificate for an upstream's mutual TLS | third-party |
| `internal/auth/certificate.go` | X.509 chain as verified by `crypto/tls` (any key type the listener's trust admits) | subject of a request's client certificate | third-party |
| `internal/auth/oidc/securitykeytest/authenticator.go:39` | ECDSA P-256, Ed25519, RSA-2048 key generation | a software authenticator for the security-key tests | test (imported only by `internal/auth/oidc/securitykey_test.go` and `test/integration/login/securitykey_test.go`; production code does not import it) |
| `internal/clientcerts/snapshot.go:200` | `tls.X509KeyPair` of the operator's chain and key (RSA, ECDSA or Ed25519, no size rule) | the client certificate presented to an upstream | third-party |
| `internal/auth/certificate.go:23` | X.509 chain as verified by `crypto/tls` | subject of a request's client certificate | third-party |

Round 1: No MD5 and no SHA-1 was met in the non-test code read. Symmetric and hash uses met, for context: AES-256-GCM (flow
cookie,
security-key challenge cookie, sealed registry-token claims), HMAC-SHA-256 (registry token, download and upload grant,
break-glass ledger), SHA-256 (stored secrets, PKCE, fingerprints), Argon2id (local administrator), CRC-32 (token checksum,
not a security hash). No post-quantum algorithm is in use in this module; the asymmetric uses are all classical.

Round 2: Rows of round 1 stand (JWS verification, the security key, the Ollama key, `internal/clientcerts/parse.go`). No MD5 and
no
SHA-1 was met in the non-test code read this round. Symmetric, for context: HMAC-SHA-256 as the keyed fingerprint of the
break-glass ledger (`internal/auth/oidc/breakglass_ledger.go:164`, own). No post-quantum algorithm in this module.

## Module 3: Authorization core

Findings and context: [module-03-authorization-core.md](module-03-authorization-core.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/repository/remote_sources.go:170-205` | RSA private key in PKCS #8 (`crypto/rsa`, `crypto/x509`) | Parses a Google service-account key for a remote's GCS sources; the upstream's token endpoint dictates RSA | third-party |
| `internal/repository/remote_sources.go` (`golang.org/x/crypto/ssh`) | SSH private key and known-hosts parsing | Access to module sources over SSH | third-party |
| `internal/repository/upstream_credentials.go:98,145,203` | SHA-256, HMAC-SHA-256 with a 32-byte key from `crypto/rand` | Fingerprint of an upstream credential in the credential ledger | own |
| `internal/repository/secrets_store.go:29-50` | Sealing through `secrets.KeyRing` (algorithm not read here) | Upstream secrets at rest in `repository_secrets` | own |
| `internal/repository/shadowing.go:272,557` | SHA-256, `subtle.ConstantTimeCompare` | Confirmation token of a shadowing write (not a secret) | own |
| `internal/repository/terms.go:124` | `subtle.ConstantTimeCompare` | Accepted terms version | own |
| `internal/authz/exposure.go:410-418` | SHA-256 | Identity hash of the exposure rules | own |
| `internal/authz/uuid7.go:14`, `internal/project/store.go:135`, `internal/repository/upstream_ops.go:1086` | `crypto/rand` | Identifiers | own |
| `internal/authz/engine.go:457,473` | `math/rand` | Jitter of a poll interval (not a secret) | own |
| `internal/repository/upstream_ops.go:434` | OpenPGP certificates parsed (`openpgp.ParseStoredCertificates`, no limits passed) | Lists fingerprint, user ID and creation time of `deb.upstreamKeys`; the algorithms are the archive's | third-party |
| `internal/api/v1/repositories_api.go:427` | FNV-1a 32 bit | Part of an ETag for the bound host (no security purpose) | own |
| `internal/repository/shadowing.go:556-565` | SHA-256 | Confirmation token of a shadowing change (listed by round 1; read in full now) | own |
| `internal/repository/validate_hex.go:57-62` | RSA public key, at least 2048 bits enforced, at most 16 keys | Root keys of a Hex upstream's signed registry (the ecosystem's format) | third-party |
| `internal/repository/validate_deb.go:61` | OpenPGP certificates (`openpgp.ParseCertificates`, default limits) | Archive keys of an APT upstream | third-party |
| `internal/repository/validate_apk.go:60` | Public keys of an apk upstream (`adb.ParsePublicKeys`, algorithm and size listed) | Verification of an Alpine index | third-party |
| `internal/repository/remote_sources.go:151` | SSH private key of any type (`ssh.ParsePrivateKey`) | Account of a Git upstream | third-party |
| `internal/repository/remote_sources.go:197-205` | PKCS#8 RSA private key, no minimum size checked by Quader | Google service account key (the provider issues RSA 2048) | third-party |
| `internal/repository/upstream_credentials.go:98` | SHA-256 of the last value, in memory only | Change detection of a credential file | own |
| `internal/repository/upstream_credentials.go:145, 203-204` | HMAC-SHA-256, 32-byte key from `crypto/rand`, sealed by the key ring | Fingerprint of a stored credential | own |
| `internal/repository/terms.go:124` | `subtle.ConstantTimeCompare` | Comparison of the accepted terms version | own |

## Module 4: Management API handlers, files a to m

Findings and context: [module-04-management-api-a-to-m.md](module-04-management-api-a-to-m.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/api/v1/ansible_docs.go:1037` | SHA-256, truncated to 16 bytes | ETag of a rendered documentation file, no security purpose | own |
| `internal/formatdata/ansible/signatures_store.go:195` | SHA-256 | Identity of a posted signature object | own |
| `internal/formatdata/ansible/signatures_store.go:76` (`AddSignature`) | OpenPGP detached signature (key algorithm of the signer, not restricted in the code read) | Signature of a collection's MANIFEST.json, checked without a key at posting (one signature packet, issuer fingerprint); the ecosystem (Ansible Galaxy, GnuPG) dictates the format | third-party |
| `internal/api/v1/malware_api.go` | SHA-256 | Blob digests as identifiers of finds | own |
| `internal/api/v1/encryption_api.go` | none in the handler (key IDs and counts only) | Status of the encryption at rest | own |
| `internal/api/v1/attestation_api.go:59` | Sigstore bundle (`internal/signing/bundle`); the signing algorithm is chosen in `internal/signing`, not read here | Download of Quader's receipt attestation of a stored file | own |
| `internal/formatdata/ansible/signatures_store.go:76`, `:93` | OpenPGP detached signature, any key algorithm of the signer; only the hash prefix against `MANIFEST.json` and the issuer fingerprint are checked at posting, no key | Signature a client posts for a collection version | third-party (Ansible Galaxy, GnuPG; no minimum key size or hash enforced in the code read) |
| `internal/formatdata/ansible/signatures_store.go:195` | SHA-256 | Identity of the stored signature object | own |
| `internal/downloadlinks/testlink.go:86` | Presigned URL of the object store (the store's request signing, AWS Signature V4 with HMAC-SHA-256 for S3; the signer is in `internal/blob`, not read here) | Test link of the delivery by signed links | third-party (the object store's protocol) |
| `internal/api/v1/ansible_tombstones.go:47` | SHA-256 (hex of a stored digest) | Digest of a deleted version shown with its tombstone | own |

## Module 5: Management API handlers, files n to z

Findings and context: [module-05-management-api-n-to-z.md](module-05-management-api-n-to-z.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/repokeys/rsa.go:65` | RSA 4096 generated (`RSAGenerateBits`), import 2048 to 8192 bits | Repository signing key of kind `rsa` (apk index and packages) | third-party (the apk ecosystem signs with RSA) |
| `internal/repokeys/rsa.go:185` | PBKDF2 with HMAC-SHA1, HMAC-SHA256 or HMAC-SHA512, at most 1,000,000 iterations | Opening an imported encrypted PKCS#8 key | third-party (the imported file names the function) |
| `internal/repokeys/openpgp.go:18-28` | OpenPGP EdDSA (legacy) over Ed25519 generated; import also RSA from 3072 bits | Repository signing key of kind `openpgp` (deb, rpm metadata) | own for the generated key, third-party for an imported RSA key; no post-quantum scheme exists in the clients |
| `internal/api/v1/terraform_keys.go` (`terraformKeyRep`, algorithm `rsa`) | RSA OpenPGP key, key id from the v4 fingerprint (SHA-1) | Signing a provider's `SHA256SUMS` | third-party (the Terraform clients accept RSA and DSA keys only); generation code not read |
| `internal/api/v1/ollama_keys_api.go` | `ssh-ed25519` public keys only | A user's Ollama client key | third-party (Ollama's key type) |
| `internal/api/v1/search_items_api.go:181` (`parseChecksum`) | MD5 and SHA-1 hexadecimal values as lookup keys, SHA-256 | Finding a file by a checksum a client knows | third-party (ecosystem checksums; not a security decision) |
| `internal/api/v1/packages_api.go:866` | SHA-1 member of a package file beside SHA-256 | Showing the checksums clients ask for | third-party |
| `internal/api/v1/packages_api.go:153`, `terraform_docs.go:192-202`, `:258-265` | SHA-256 cut to 16 bytes | ETags of answers | own (no security decision) |
| `internal/api/v1/setup_verify.go:100-119` | `cosign verify-attestation` with Quader's trusted root, any issuer, no transparency log and no SCT | The verify snippet of a receipt | own, documented design (private CA, H-1193) |
| `internal/signing/keytype.go:21-22`, `:148-151` | ECDSA P-256 (default) and P-384, generated; SHA-256, SHA-384 for P-384 | The installation's signing identity | own |
| `internal/signing/keytype.go:23-25`, `:97-106`, `:153`; `internal/api/v1/signing_api.go:199-200` | RSA 3072 generated on request; RSA 2048, 3072, 4096 accepted on import; PKCS#1 v1.5 with SHA-256 | The installation's signing identity | own (see the finding; no client forces it) |
| `internal/openpgp/secret.go:24-30`; `internal/formatdata/terraform/keys.go:71` | OpenPGP RSA 3072, version 4 | Terraform repository signing key (corrects round 1's row "generation code not read") | third-party (Terraform up to 1.5 reads no EdDSA key, Q-TF-9); import from 3072 bits |
| `internal/openpgp/secret.go:15-20` | OpenPGP EdDSA (legacy, algorithm 22) over Ed25519 | Generated repository key of kind `openpgp` (deb, rpm) | own; RSA from 3072 bits on import |
| `internal/api/v1/signatures_views.go:93-95`, `signatures_gate.go:428-434` | SHA-256 as the name of an artifact and of a signature object | Addressing, no secret | own |
| `internal/api/edge/list.go:209-210` | SHA-256 cut to 16 bytes | Fingerprint of a list's filters inside a cursor; no integrity protection of the cursor is meant or given | own |
| `internal/openpgp/secret.go:224-285` | Argon2 (S2K of RFC 9580) on import of a passphrase-protected OpenPGP secret key; bounds 256 MiB, 8 passes, 16 lanes | unlock an imported repository signing key | third-party (the key's own S2K), bounds own |
| `internal/repokeys/rsa.go:39-43` | PBKDF2 of an imported RSA key in PKCS#8, at most 1,000,000 iterations (already in round 1's inventory) | unlock an imported key | third-party |

Round 1: No RSA use of Quader's own choice was found in the module's files: the two RSA uses are what apk and Terraform
accept. No post-quantum scheme is in use here, and none of the clients served offers one.

Round 2: No MD5 or SHA-1 use was met in the files read in this round.

Round 3: No further MD5, SHA-1 or asymmetric use was met in the files read in this round.

## Module 6: Registry formats and uploads

Findings and context: [module-06-registry-formats-and-uploads.md](module-06-registry-formats-and-uploads.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/uploads/sealed.go:6`, `internal/uploads/service.go:151` (`pin.checksumOf`) | MD5 (or SHA-256 by the connection's setting) | Content-MD5 payload checksum of a part for an object store without additional checksums | third-party |
| `internal/uploads/hashstate.go:4` | MD5, SHA-1 (beside SHA-256, SHA-512) | digest set of a stored blob that clients of some ecosystems ask for (R-STOR-002); no decision rests on them | third-party |
| `internal/formathost/ingest.go:102` | SHA-1, MD5 as announced digests (`items.Expected`) | a client's announced checksum compared with the body | third-party |
| `internal/formats/huggingface/local.go:5`, `inspect.go:5` | SHA-1 | git blob id of a file, the Hub's `oid` of a listing; identity, not integrity (SHA-256 holds that) | third-party |
| `internal/formats/huggingface/xet_token.go:83` | SHA-256, cut to 128 bits | tag that binds a Xet session id to caller and model | own |
| `internal/formats/ollama/remotekey.go`, `internal/formats/ollama/rows/remote.go:4`, `internal/formatdata/ollama/remote.go:5` | Ed25519 | the remote's own key that signs Ollama's token request; the ecosystem fixes the algorithm (not post-quantum, no choice) | third-party |
| `internal/formats/chartarchive/provenance.go:30` | OpenPGP clear-signed text (the signer's key decides: RSA or Ed25519) | a chart's `.prov`, parsed and stored; verification is `internal/openpgp`'s and the client's | third-party |
| `internal/formats/oci/signatures*.go` | Sigstore bundles, cosign and Notation signatures (ECDSA, Ed25519 or RSA as the signer chose) | detected and stored as publisher signatures; not read in this round | third-party |
| `internal/formats/oci`, `ollama`, `huggingface`, `helm` (digests) | SHA-256 | content addresses and the comparison of bytes with a named digest | own |
| `internal/formathost/grants.go` (upload and download grant URLs) | HMAC (algorithm not read) | signed URLs of parts and downloads | own |
| `internal/formats/huggingface/inspect.go:80` (`gitBlobSHA1`) | SHA-1 (git blob id) | the integrity check of a remote's non-LFS file against the upstream's listing; the Hub offers no stronger hash for such a file. Round 1 listed it as identity only | third-party |
| `internal/formats/ollama/remotekey.go:170` (`TokenRequest`) | Ed25519 | signs the token request of an Ollama remote; the ecosystem fixes the algorithm (not post-quantum, no choice) | third-party |
| `internal/formats/chartarchive/provenance.go` | OpenPGP clear-signed text (the signer's key decides: RSA, ECDSA or Ed25519) | a chart's `.prov` is parsed for its text and stored; nothing is verified here | third-party |
| `internal/formats/oci/signatures_fetch.go`, `signatures_gate.go` | cosign, Notation and Sigstore attachments (ECDSA, Ed25519 or RSA as the signer chose) | fetched and recognised by content; verification lives in the signature module | third-party |
| `internal/formats/huggingface/xet_read.go:347` (`xorbHash`) | SHA-256 | the name of a synthesized xorb; identity, no secret | own |
| `internal/formats/oci/handlers_tags.go:42` | SHA-256, cut to 128 bits | the ETag of a page of tags | own |
| `internal/formathost/grants.go` | HMAC through the grant minter (the algorithm sits in the grant package, not read) | signed download and upload URLs | own |
| `internal/formatdata/ollama/remote.go:59` | Ed25519 key generation (`crypto/rand`), the seed sealed by the stored-secret key ring | the key an Ollama remote signs its token requests with; the registry's protocol fixes Ed25519 (no post-quantum choice) | third-party |
| `internal/formats/huggingface/local.go:486` | SHA-1 (git blob id) | the `oid` the Hub's protocol states for a non-LFS file of a local model; identity, not a security check | third-party |
| `internal/uploads/sealed.go:6` | MD5 (`Content-MD5` of a part) and the session keys of `blobcrypt` (algorithm in `internal/blob/blobcrypt`, not read) | the part checksum the blob store's API asks for; the encryption of a sealed upload session | third-party (MD5), own (keys) |
| `internal/formats/oci/manifest/manifest.go:412` | SHA-256 | the digest of a manifest | third-party (the OCI spec) |
| `internal/formats/oci/signatures_referrer.go` | SHA-256 | the digest of an attestation's referrer and subject | third-party |
| `internal/formats/helm/handlers_local.go:290` | SHA-256, cut to 128 bits | the ETag of a rendered index | own |
| `internal/uploads/hashstate.go:4` | MD5, SHA-1 (beside SHA-256, SHA-512) | the digest set of a stored blob (R-STOR-002), kept as a resumable hash state of a session; identity and checksums of ecosystems, no security decision rests on MD5 or SHA-1 | third-party |
| `internal/uploads/sealed.go:169` | MD5 | `Content-MD5` of a sealed part for the object store | third-party |
| `internal/formats/huggingface/local.go:486` (`gitOIDOf`, used by `commit.go:412`) | SHA-1 | the git blob id of a committed regular file, which the Hub's clients compare; identity only, the stored file is held by SHA-256 | third-party |
| `internal/formats/huggingface/xet_read.go:348` | SHA-256 | the name of a synthesized xorb | own |
| `internal/formats/ollama/cloud.go:65` | SHA-256 | a cloud model's config compared with its digest | third-party |
| `internal/formats/oci/version_probe.go:27` | SHA-256 | the digest of a probed tag document | third-party |
| `internal/formats/helm/signatures.go` | OpenPGP (the key's own algorithm; verification in `internal/openpgp`) | finding a chart's provenance signatures; minimum sizes are that package's | third-party |

Round 1: No RSA use of Quader's own was met in the files read.

Round 2: No MD5 beyond round 1's rows and no RSA use of Quader's own was met in the files read.

Round 3: No RSA use of Quader's own and no MD5 or SHA-1 beyond these rows and the rows of rounds 1 and 2 was met.

Round 4: No RSA and no other asymmetric use of Quader's own was met in the files of this round.

## Module 7: Language formats

Findings and context: [module-07-language-formats.md](module-07-language-formats.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/pypi/upload.go` (`checkDigests`, form field `md5_digest`) | MD5 | The legacy upload form's digest, compared with the spooled bytes; SHA-256 is accepted beside it and one of the two is required | third-party (PyPI upload protocol) |
| `internal/formats/npm/tarball/tarball.go:18`, `internal/formats/npm/publish/request.go`, `internal/formats/npm/publish.go` | SHA-1 | npm's `dist.shasum`, computed and compared; SHA-512 `dist.integrity` beside it | third-party (npm registry protocol) |
| `internal/formats/maven/documents.go:5-6` (`digestsOf`), `internal/formats/maven/handlers_local.go` (`writeDigest`) | MD5, SHA-1 | Maven's `.md5` and `.sha1` checksum files of files and documents, served to clients; SHA-256 and SHA-512 files beside them | third-party (Maven 2 layout) |
| `internal/formats/maven/remote.go` (`BeforeArtifact`, `upstreamSum`) | SHA-1 | The only digest a Maven upstream announces; a fetched file is checked against it (H-3418, Q-MVN-32) | third-party (Maven 2 layout) |
| `internal/formats/go/sumdb.go` | Ed25519 (through `golang.org/x/mod/sumdb`) | Verifying the checksum database's signed tree head (H-3387); not post-quantum, forced by the ecosystem | third-party (Go checksum database) |
| `internal/formats/npm/handlers_signatures.go`, `signatures.go`, `trusted_publishing.go`; `internal/formats/pypi/attestations.go`, `signatures*.go`; `internal/formats/maven/signatures.go` | not determined | Registry signatures, Sigstore bundles, attestations and `.asc` files: no asymmetric package is imported in the scope (grep), so these files store or relay and do not verify here; not read | third-party |
| `internal/formats/npm/remote.go:337` (`announcedDigests`), `internal/formats/npm/remote/check.go:303-387` | SHA-1 (`dist.shasum`, `sha1-` integrity), beside SHA-256 and SHA-512; SHA-384 named but not computed | The digest a remote's tarball is checked against; SHA-1 only where the document announces nothing stronger, an integrity of sha384 alone is refused, a version with no digest at all is stored unchecked | third-party (npm registry protocol; no minimum enforced beyond "the strongest announced") |
| `internal/formats/npm/handlers_signatures.go:101-141`, `:205-238` | Not determined here: the keys document carries `keytype` and `scheme` as the upstream or Quader's signing identity gives them | Relaying a remote's registry keys and publishing Quader's own (R-SIG-050); no verification in this file | third-party for an upstream's keys; own for Quader's keys (the algorithm is chosen in the signatures module, not read) |
| `internal/formats/maven/signatures.go:53-80` | OpenPGP (packet count only, through `untrusted.OpenPGPSignatures`) | Naming the signatures of an `.asc` for the verifier; nothing is verified in this package | third-party (Maven's `.asc`; key type and hash are the publisher's, no minimum enforced here) |
| `internal/formats/go/verify.go`, `internal/formats/go/remote_fill.go:85,123` | SHA-256 (Go's `h1:` dirhash) | Comparing a fetched zip or `.mod` with the checksum database's record | third-party (Go checksum database) |
| `internal/formats/nuget/symbols/pdb.go` (`zeroedSHA256`) | SHA-256 | The checksum of a Portable PDB with its ID zeroed, the key of the symbol cache | third-party (SSQP symbol keys) |
| `internal/formats/nuget/odata/write.go:69-74` | SHA-512 (named `SHA512` in the v2 entry) | `PackageHash` of a v2 feed entry | third-party (NuGet v2 protocol) |
| `internal/formats/nuget/remote/v2feed.go:79-82`, `:129-132`, `internal/formats/nuget/remote_v2.go:362` | SHA-512 | the `PackageHash` of a v2 entry binds a v2 remote's package fill | third-party |
| `internal/formats/nuget/remote_v2.go:191`, `internal/formats/nuget/vuln_documents.go:153`, `internal/formats/nuget/vuln_upstream.go:127`, `internal/formats/nuget/virtual_remote.go:46` | SHA-256 | validators, listing keys and member names; no security decision | own |
| `internal/formats/nuget/signatures.go:91`, `:149` | CMS SignedData (PKCS#7), SHA-256 of the entry | a package's `.signature.p7s` is located and its role guessed; verified in the signatures module; the algorithms are NuGet's (RSA is the ecosystem's) | third-party |
| `internal/formats/npm/signatures.go:130` | SHA-256 over `name@version:integrity` | subject of an upstream registry signature (ECDSA P-256 keys of the registry, verified in the signatures module) | third-party |
| `internal/formats/npm/signatures.go` (`detectBundle`, `detectAttestations`) | Sigstore bundles | located and handed to the signatures module, not verified here | third-party |
| `internal/formats/go/gomodfile/gomodfile.go` (`Hash`), `internal/formats/go/modzip/modzip.go` (`hash`) | SHA-256 (`h1:` dirhash) | Go's module hashes, compared at publish and copy | third-party |
| `internal/formats/pypi/hooks.go:89`, `:93`, `internal/formats/pypi/hooks_remote.go`, `internal/formats/pypi/signatures.go` | SHA-256 | core metadata, provenance and attestation objects (PEP 658, PEP 740) | third-party |
| `internal/formats/maven/documents.go:315-319` | MD5, SHA-1, SHA-256, SHA-512 | Maven checksum files (in round 1's inventory) | third-party |
| `internal/formats/nuget/index.go:113-131` | SHA-256 | ETag of the service index, no security decision | own |
| `internal/formats/nuget/vuln_upstream.go:44-47,127` | SHA-256 | Cache path of an upstream page and member name | own |
| `internal/formats/npm/handlers_remote.go:283-292` | SHA-256 | Fingerprint of the held versions in a validator | own |
| `internal/formats/npm/lookup.go:157-168` | SHA-512, SHA-1, SHA-256 | Digests of a stored tarball as the npm protocol names them | third-party |
| `internal/meta/postgres/queries/npm_remote.sql:227-228` | SHA-512, SHA-1 | `integrity` and `shasum` of a cached tarball | third-party |
| `internal/formatdata/npm/reindex.go:384-410` | SHA-512 | A stored tarball is compared with its row's integrity before the reindex trusts it | own |
| `internal/formats/cargo/index.go:86-87` | SHA-256 | Strong ETag of an index file | own |
| `internal/formats/cargo/copy.go:48` | SHA-256 | `cksum` of the index line compared with the copied crate | third-party |
| `internal/formatdata/nuget/journal_replay.go:56-67` | SHA-512 (hex, compared) | Digest of a journaled package that reserves a version number | own |

Round 3: No asymmetric primitive is imported by a file read in this round; no key, token or other secret value was met.

Round 4: No asymmetric primitive and no secret value was met in the code of this round. SHA-1 appears only where the npm
protocol requires `shasum`, beside SHA-512.

## Module 8: OS and infrastructure formats

Findings and context: [module-08-os-and-infrastructure-formats.md](module-08-os-and-infrastructure-formats.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/deb/index/release.go:119` | MD5 beside SHA-256 | the `MD5Sum` section of a generated Release | third-party (APT's compatibility field; SHA256 is always written) |
| `internal/formats/deb/index/merge.go:45` | MD5 beside SHA-256 | the same section for a merged index | third-party |
| `internal/formatdata/deb/remote_descriptions.go:37` | MD5 | `Description-md5`, the key APT names a long description by | third-party (no security use) |
| `internal/formatdata/deb/build.go:215` | OpenPGP, Ed25519 (algorithm 22) generated, RSA of 3072 bits or more on import | signs InRelease and Release.gpg | own (per `docs/security/repository-signing-keys.md`; generator in `internal/openpgp`, not read) |
| `internal/formats/deb/release/release.go:206`, `internal/formats/deb/handlers_remote.go:230` | OpenPGP verification | an upstream's InRelease or Release.gpg with `deb.upstreamKeys` | third-party (algorithms admitted by `internal/openpgp`, not read) |
| `internal/formatdata/rpm/build.go:278` | OpenPGP, the repository key as for Debian | signs repomd.xml | own |
| `internal/formats/rpm/remote_snapshot.go:247`, `remote_probe.go:199`, `remote_shipped.go:51` | OpenPGP verification | an upstream's repomd.xml.asc | third-party |
| `internal/formats/rpm/remote.go:237`, `internal/formatdata/rpm/remote_parse.go:383` | SHA-1 (`sha`, `sha1`), SHA-224/256/384/512 | the checksum an upstream's repomd.xml or primary names for a file | third-party (the upstream picks the type; SHA-1 is accepted as the only binding of a package when primary names no other) |
| `internal/formats/rpm/rpmfile/rpmfile.go:96` | RSA and DSA header signatures, SHA-1 header digest | read from the signature header and handed on, not verified here | third-party (verification in `internal/signatures`) |
| `internal/formats/apk/apkfile/members.go:84` | SHA-1, SHA-256, SHA-512 | digests of a gzip member; SHA-1 is a v2 package's identity | third-party (H-4025) |
| `internal/formats/apk/apkfile/signature.go:75` | RSA PKCS#1 v1.5 over SHA-1, SHA-256 or SHA-512 | verifies a v2 index or package signature | third-party (keys of 2048 bits or more by `adb/keys.go`; SHA-1 by the type `RSA`, H-4164) |
| `internal/formats/apk/apkfile/signature.go:101` | RSA PKCS#1 v1.5 over SHA-256 | signs a v2 APKINDEX with the repository's key | own (the v2 format takes RSA only; key generation in `internal/repokeys`, RSA 4096 by Q-APK-4, not read) |
| `internal/formats/apk/adb/sign.go:62`, `sign.go:99` | RSA PKCS#1 v1.5 or ECDSA P-256 over SHA-512 | verifies and signs a v3 index | third-party for verification; own for signing (the repository's RSA key signs both generations) |
| `internal/formats/apk/adb/keys.go:23` | RSA 2048 to 16384 bits, ECDSA P-256 | the admitted upstream keys of a remote | third-party |
| `internal/formats/terraform/git_pack.go:109`, `git_pack.go:283` | SHA-1 | a Git pack's trailer and object ids | third-party (H-3734) |
| `internal/formatdata/terraform/keys.go:71`, `rotation.go:122` | OpenPGP RSA 3072 generated, RSA only on import | signs a provider version's SHA256SUMS | own (see the finding on the RSA key) |
| `internal/formats/terraform/mirror_verify.go:36` | OpenPGP verification | an upstream's SHA256SUMS with the keys of its download answer | third-party (H-3042, H-3043) |
| `internal/formats/terraform/module_transcode.go:78` | SHA-256 | holds a fetched archive to its location's checksum | own |
| `internal/formats/clamav/cvd/header.go:43` | MD5 and a legacy RSA signature over it | fields of a container's header; verified in `internal/malware/database` | third-party (H-1163) |
| `internal/formats/clamav/cvd/cvdtest/keys.go:16` | RSA 1024 and 2048 bits, private primes in the source | signs the tests' definition containers | test (kind of secret: private RSA key of the tests; production code holds its moduli only under the build tag `e2etestkeys`, `internal/malware/database/keys_e2etestkeys.go`; `internal/malware/database/dbtest` imports the package) |
| `internal/formats/apk/adb/sign.go:101` | RSA PKCS#1 v1.5 over SHA-512 with the repository's key | signs a v3 index | own (ECDSA P-256 is read by the clients and by line 91; see the finding) |
| `internal/repokeys/rsa.go:34`, `rsa.go:65` | RSA 4096 generated, 2048 to 8192 imported | the apk repository key of both index generations | own for v3, third-party for v2 (the v2 format takes RSA only) |
| `internal/formats/rpm/repodata/upstream.go:45` | SHA-1 (`sha`, `sha1`) beside SHA-224, 256, 384, 512; MD5 refused | the checksum types an upstream's `repomd.xml` and primary may name | third-party (the upstream picks; no setting refuses SHA-1) |
| `internal/formats/rpm/remote.go:237`, `internal/formatdata/rpm/remote_parse.go:383` | SHA-1 | holds a metadata file or a package to the checksum its upstream names | third-party |
| `internal/formatdata/rpm/remote_parse.go:275` | SHA-1, SHA-256, SHA-512 | the checksum a remote's row keeps of a package | third-party (H-4120) |
| `internal/formats/conda/condapkg/record.go:19`, `record.go:217`, `internal/formats/conda/upload.go:146` | MD5 beside SHA-256 | the `md5` member of a record, computed from the stored bytes | third-party (CEP-36 lists it; no trust decision; the fill is held to sha256) |
| `internal/formats/conda/repodata/shards.go:449` | MD5, SHA-256 read from a shard's record | what a remote's fill is held to (sha256 only, `remote.go:669`) | third-party |
| `internal/formats/terraform/module_sources.go:300` | an SSH private key in the location's `sshkey`, any type, at most 16 KiB | signs in to a Git host over SSH for one fetch | third-party (the upstream supplies it; parsed in `internal/proxy`, not read) |
| `internal/formats/terraform/remote_modules.go:481` | AWS SigV4 (HMAC-SHA-256) and a Google service-account token (RS256 by Google's key format) | signs the fetch of a bucket's object | third-party (the signing code is `internal/proxy`'s, not read) |
| `internal/formats/terraform/module_sources.go:344` | SHA-256 | the `checksum=sha256:` of a location binds the fetched archive; no other type is taken | own |
| `internal/formatdata/deb/remote_descriptions.go:37` | MD5 | `Description-md5`, apt's key of a long description | third-party (no security use) |
| `internal/formats/terraform/git_pack.go:109`, `git_pack.go:283` | SHA-1 | Git pack trailer and object ids | third-party (H-3734) |
| `internal/formats/apk/alpinekeys/keys/*.rsa.pub` (read by `alpinekeys.go:27`) | RSA public keys (18 files) | Alpine's published signing keys, offered as the upstream keys of an apk remote | third-party (public keys only; admitted from 2048 bits by `internal/formats/apk/adb/keys.go`) |
| `internal/formats/apk/openwrtkeys/keys/*.pem` | ECDSA P-256 public keys by their size (2 files; type not parsed in this review) | OpenWrt's published keys of its apk feeds | third-party (public keys only) |
| `internal/formats/rpm/keys/*.asc` (`keys.go`) | OpenPGP public keys of Rocky, AlmaLinux, CentOS, openSUSE and SUSE (algorithms not parsed in this review; RSA in practice) | shipped with the presets to verify an upstream's `repomd.xml` | third-party (public keys only; what is admitted is `internal/openpgp`'s rule) |
| `internal/formats/deb/archivekeys/*.asc` | OpenPGP public keyrings of Debian and Ubuntu (algorithms not parsed in this review) | shipped with the presets to verify an upstream's release | third-party (public keys only) |
| `internal/formats/rpm/remote_probe.go:199`, `remote_shipped.go:51` | OpenPGP detached verification | the connection test finds the key that verifies `repomd.xml.asc`, among a `.key` file of the upstream or the shipped keys | third-party |
| `internal/formats/apk/apktest/package.go:83` | SHA-1 | apk's per-file checksum in a test package | test (imported by `test/apkstub` only) |
| `internal/formats/conda/condatest/channel.go:134` | MD5 beside SHA-256 | the `md5` member of a test channel's record | test (imported by `test/condastub` only) |

Round 3: none

(No MD5, SHA-1 or asymmetric use was met this round that rounds 1 and 2 do not list. Met again and already listed:
`internal/formatdata/deb/remote_descriptions.go:37`, MD5 as the key of `Description-md5`, third-party.)

## Module 9: Outbound requests, proxy, mirror, virtual

Findings and context: [module-09-outbound-proxy-mirror-virtual.md](module-09-outbound-proxy-mirror-virtual.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/outbound/factory.go:457-461` | TLS 1.2 minimum (1.3 by `proxy.outbound.tls.min_version`), Go's default suites and key exchange (hybrid ML-KEM where the toolchain offers it; nothing pinned here) | every outbound HTTPS connection | third-party (the server picks within Go's defaults; certificates of any type the roots sign, no minimum key size of Quader's own) |
| `internal/outbound/ssh.go:233-254` | SSH host keys of the pinned type; for RSA `rsa-sha2-512`, `rsa-sha2-256` and `ssh-rsa` (SHA-1) | host authentication of `ssh://` module sources | third-party (the host's key; the SHA-1 form is not forced, see finding) |
| `internal/outbound/ssh.go:80`, `internal/repository/remote_sources.go:147-160` | SSH public-key sign-in with whatever key `ssh.ParsePrivateKey` reads (RSA any size, ECDSA, Ed25519) | sign-in at a Git host | third-party (no minimum size enforced, see finding) |
| `internal/proxy/upstream/source.go:309-333`, `internal/repository/remote_sources.go:169-205` | RSA PKCS#1 v1.5 with SHA-256 (RS256 JWT) | token request of a Google service account for `gcs::` sources | third-party (Google issues RSA keys; minimum size not checked in the lines read) |
| `internal/proxy/upstream/sigv4.go` (not read), `internal/proxy/upstream/source.go` | HMAC-SHA256 (AWS SigV4) | signing of S3 source requests | third-party (symmetric) |
| `internal/proxy/integrity.go:60-105`, `internal/proxy/types.go:92-95`, `internal/proxy/artifact.go:364-371`, `internal/proxy/shared.go:42-43` | MD5, SHA-1 beside SHA-256, SHA-512 | comparison with the digests an upstream announces; MD5 "finds a damaged transfer, never satisfies" a required digest (comment, not traced) | third-party (the ecosystems' checksums: CRAN MD5sum, Maven/npm SHA-1) |
| `internal/proxy/authenticator.go:311-335`, `internal/proxy/upstream/secret.go:259-265` | SHA-256 | key of the token cache, fingerprint of the credential in effect (in memory only) | own |
| `internal/virtual/engine.go:218` | SHA-256 | plan fingerprint in the merged-document cache key | own |
| `internal/outbound/link.go:45-60` | mutual TLS against the installation's internal CA | links to the scanner pods | own (CA and key types are another module's) |
| `internal/proxy/upstream/sigv4.go:20-64` | HMAC-SHA256 key derivation and signature, SHA-256 of the canonical request (AWS SigV4) | signing the GET of an S3 source with the remote's or the location's key | third-party (AWS dictates it; symmetric) |
| `internal/proxy/upstream/source.go:309-333`, `internal/repository/remote_sources.go:181-205` | RSA PKCS#1 v1.5 with SHA-256 (RS256 JWT, RFC 7523) | token request of a Google service account for `gcs::` sources | third-party (Google issues RSA keys; the key must be RSA in PKCS #8; no minimum modulus size is enforced) |
| `internal/proxy/upstream/source.go:100`, `:194` | SSH private key of any type `ssh.ParsePrivateKey` reads | sign-in at a Git host with the remote's key or the location's `sshkey` | third-party (no type or size rule; see round 1's SSH finding) |
| `internal/outbound/factory.go:457-484`, `internal/outbound/certificates.go:57-70` | TLS client authentication with the stored certificate's key, of whatever type the administrator stored | mutual TLS to an upstream | third-party (the upstream's CA decides; the key rules are `internal/clientcerts`', not read) |
| `internal/proxy/integrity.go:54-72`, `internal/proxy/types.go:104` | MD5, SHA-1, SHA-256, SHA-512 comparison of announced digests | integrity of a fetched artifact; `require` needs SHA-256 or SHA-512 (`Strong`), MD5 and SHA-1 only compare where announced | third-party (the ecosystems' checksums) |
| `internal/proxy/resume.go:338-347` | SHA-256 | key of a staged fill's source (address and account, no secret value) | own |
| `internal/virtual/metadata.go:309-333` | SHA-256 | fingerprint of a merged document (ETag input) | own |
| `internal/proxy/artifact.go:709-714` | SHA-256 | strong ETag of a streamed answer, from the announced digest | own |
| `internal/proxy/append.go:246-289` | SHA-256 | the digest of the whole document an upstream names in `Repr-Digest` or `Digest`, checked after a tail refresh | third-party (the index's protocol; only SHA-256 is accepted) |
| `internal/proxy/shared.go` | MD5, SHA-1, SHA-512 beside SHA-256 | comparing an upstream's announced digests with the stored ones before a blob is linked; a link needs a strong digest, MD5 and SHA-1 alone do not suffice | third-party |
| `internal/mirror/policy.go:136-149` | SHA-256 | fingerprint of a mirror's scope and rules (change detection, no secret) | own |
| `internal/outboundproxies/store.go:22-24` | the key ring's sealing (algorithm in another module) | an outbound proxy's password at rest, bound to the row's name | own |
| `internal/formats/ollama/remotekey.go:188-200` | the registry's signed token request (Ed25519 by the ecosystem; the key code itself was not read) | signing a token request with the remote's key | third-party |
| `internal/proxy/state.go:289-294` | SHA-256, first 8 bytes | key of a failed path in the circuit's set (no secret; a collision only delays an opening) | own |
| `internal/virtual/engine.go:218-235` | SHA-256 | plan fingerprint (endpoint, members, fill right, delivery fingerprint) in the merged cache's key | own |
| `internal/outboundproxies/reseal.go:38` | the key ring's sealing (algorithm in another module) | re-seal of an outbound proxy's password under the active key | own |
| `internal/outbound/conntest.go:430-452`, `:731-751` | X.509 as `crypto/tls` verified it (no algorithm chosen or restricted here) | the certificate facts and the failure reason a connection test shows | third-party (the upstream's certificate; no minimum key size of Quader's own) |

Round 3: No RSA use and no asymmetric key generation was met in what this round read.

Round 4: No MD5, SHA-1 or asymmetric key use was met in what this round read beyond the rows of rounds 1 to 3.

## Module 10: Stored content and file serving

Findings and context: [module-10-stored-content-and-file-serving.md](module-10-stored-content-and-file-serving.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/blob/spool.go:6,8,463-478` (`newHashers`) | MD5, SHA-1 (beside SHA-256, SHA-512) | Digest set of an upload for clients that ask for them (R-STOR-002); the declared `sha1` and `md5` of a deploy are compared; SHA-256 is the identity | third-party |
| `internal/blob/key.go:69-70`, `internal/items/item.go:35-39,76,105`, `internal/blob/staged.go:124` | MD5, SHA-1 values | Stored and re-checked digests of a blob, served to clients as checksums | third-party |
| `internal/items/search.go:62` | MD5, SHA-1 values | A search by checksum finds files; visibility is decided per row | third-party |
| `internal/blob/spool_segment.go:6,30,60,107` | MD5 | `Content-MD5` of a segment for a store without additional checksums (R-STOR-006) | third-party |
| `internal/blob/transfer.go:5,164-171,325` | MD5 | Payload checksum of a request to such a store | third-party |
| `internal/blob/s3/client.go:251-252,292-293` | MD5 | `ContentMD5` on PutObject and UploadPart when the connection's checksum is `md5` | third-party |
| `internal/blob/scrub/repair.go:6,282,294`, `internal/blob/reconcile/copy.go:6,344` | MD5 | Payload checksum of a repair or a copy between connections | third-party |
| `internal/blob/conformance.go:6,147` | MD5 | `Content-MD5` of the conformance probes | third-party |
| `internal/uploads/sealed.go` (`storedSums`, outside the module, met while tracing) | MD5 | Payload checksum of a sealed part | third-party |
| `internal/blob/blobtest/mem.go:12` | MD5 | ETags of the in-memory store; no production import | test |
| `internal/blob/failurecode.go:6,97-98` | X.509 error types | Classifies a TLS failure of a store (unknown authority, host name); no key use | third-party |
| `internal/blob/s3/client.go:482-530` (`Presign`) | HMAC-SHA-256 (SigV4, in the SDK) | Signature of a download link and of every request | third-party |
| `internal/blob/blobcrypt/format.go:61-76,117`, `keys.go:86`, `record.go`, `name.go:17` | AES-256-GCM, HKDF-SHA-256, HMAC-SHA-256 | Segments, key derivation, the wrap, the commitment, keyed names, nonces | own |
| `internal/filelinks/filelinks.go` | SHA-256 | Lookup hash of a file link's token (256 random bits) | own |
| `internal/blob/keys/destroy.go:30-34` (`Confirmation`) | SHA-256, first 4 bytes | The value an operator must repeat to destroy a connection's keys; binds the installation and the key ids; a guard against a wrong call, not a secret | own |
| `internal/blob/keys/destroy.go:213` | constant-time compare | Compare of the confirmation | own |
| `internal/blob/s3/credentials.go:71-87` | STS web identity and assumed role (SigV4 HMAC-SHA-256 in the SDK; the token is the platform's JWT, not verified here) | Temporary credentials of a storage connection | third-party |
| `internal/files/sidecars.go:71-74` | SHA-1, MD5 values (beside SHA-256, SHA-512) | Checksum files served to and accepted from clients | third-party |
| `internal/blob/s3/copy.go:79-83,106-109` | SSE settings (SSE-S3 or SSE-KMS, the provider's) | Server-side encryption of a copied object | third-party |
| `internal/items/cursor.go:44-52` (`positionMAC`) | HMAC-SHA-256 cut to 16 bytes, key of 32 bytes derived by the key ring under `quader listing cursor v1`; `hmac.Equal` | Seal of a listing's and a search's hidden position | own |
| `internal/items/cursor.go:28-33` (`newProcessKeys`) | 32 random bytes of `crypto/rand` | The seal's key in a store built without the ring (restore, unit tests) | own |
| `internal/packages/readme/work.go:68-71` (`key`) | SHA-256 | Cache key of a rendering by its input | own |
| `internal/blob/offline/read.go:184-195` (`readBody`) | SHA-256, constant-time compare | Check of a plain object against the digest its name carries | own |
| `internal/blob/s3/journalstore.go:47,169` | SHA-256 | Payload checksum of a journal object; equal versions read once | own |
| `internal/items/journal.go:232` (`filesSum`) | SHA-256 | Sum of a journal entry's part, which groups the parts of one version | own |
| `internal/api/edge/list.go:185-207` (`fingerprint`, outside the module) | SHA-256 cut to 16 bytes, no key | Binds a cursor to its filters and sort; not a secret, see the search finding | own |
| `internal/blob/scrub/repair.go:133,214,232` | SHA-256 | Check of a repair's source and of the repaired copy against the blob's digest | own |
| `internal/blob/reconcile/copy.go:240,272,290` | SHA-256 | Check of a streamed reconciliation copy against the blob's digest | own |
| `internal/blob/s3/plain.go:28-34` | SHA-256 | Payload checksum of the plain put of the Bastion cache, sent to the store | own |
| `internal/blob/scrub/repair.go:282,294`, `internal/blob/reconcile/copy.go:344` | MD5 | `Content-MD5` of a part where the store asks for it; in round 1's inventory already, repeated for the place only | own |

Round 1: No asymmetric algorithm (RSA, ECDSA, Ed25519, a key exchange) is used in the non-test files of the
module that were read; the grep for `crypto/rsa`, `crypto/ecdsa`, `crypto/ed25519`, `crypto/ecdh`,
`crypto/elliptic` and `crypto/dsa` over the whole scope found none. No post-quantum algorithm is used
either; the scheme is symmetric with 256-bit keys.

Round 2: Rows seen in round 2 that round 1 does not list.

No asymmetric algorithm was met in the files read in round 2.

Round 3: Rows seen in round 3 that rounds 1 and 2 do not list. The grep for `crypto/` imports over the whole
scope found no MD5 or SHA-1 use outside the files round 1 lists, and no asymmetric algorithm.

Round 4: No asymmetric algorithm and no further MD5 or SHA-1 use was met in the files of this round.

## Module 11: Cryptography, repo-wide, and the signing packages

Findings and context: [module-11-cryptography-and-signing.md](module-11-cryptography-and-signing.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/signing/keytype.go:149-153` | ECDSA P-256 (default), P-384, RSA 3072 generated; RSA 2048/3072/4096 imported; PKCS#1 v1.5 with SHA-256 | Quader's signing identity (attestations, npm signatures) | own |
| `internal/openpgp/secret.go:19-31` | Ed25519 (EdDSALegacy, v4) generated; RSA 3072 generated for Terraform; import Ed25519 or RSA 3072+; signs SHA-512 | repository signing keys (deb, rpm, Terraform, others) | own |
| `internal/repokeys/rsa.go:34-36,65` | RSA 4096 generated, 2048 to 8192 imported | apk and Hex repository keys | own; RSA dictated by apk and Hex clients |
| `internal/httpserver/tls_temporary.go:92` | ECDSA P-256, self-signed, 1 h | ops listener before its certificate loads | own |
| `deploy/helm/quader/values.yaml:713-717,951-955` | ECDSA P-256 default, 384 or RSA 2048/3072/4096 by option; 90 days | listener, link and signing certificates through cert-manager | own |
| `deploy/dev/pki.yaml` | ECDSA P-256 root, ten years | development CA | test (not in the release chart's defaults) |
| `internal/formatdata/ollama/remote.go:59`, `internal/formats/ollama/rows/remote.go` | Ed25519 generated | a remote's key towards an Ollama upstream | own; dictated by the registry's protocol |
| `internal/auth/jws/jwk.go`, `verify.go` | RSA 2048+ (PKCS#1 v1.5, PSS), ECDSA P-256/384, Ed25519 | ID tokens and CI tokens of configured issuers | third-party |
| `internal/auth/oidc/securitykey.go` | ECDSA, RSA, Ed25519 over SHA-256 | WebAuthn assertion of the local administrator | third-party (not read) |
| `internal/auth/ollamakey/ollamakey.go` | SSH public keys (x/crypto/ssh) | Ollama client authentication | third-party (not read) |
| `internal/clientcerts/parse.go`, `internal/httpserver/tls.go`, `link_tls.go` | X.509 as Go's `crypto/x509` verifies it | client certificates and links between pods | third-party; sizes not bounded by Quader |
| `internal/openpgp/verify.go`, `certs.go` | OpenPGP: RSA 2048+, DSA of any size, ECDSA, EdDSA; SHA-256/384/512, SHA3 | upstream archive metadata (deb, rpm, Terraform) | third-party |
| `internal/signatures/scheme/openpgp` | OpenPGP: RSA minimum, no DSA, SHA-256 or stronger; v3 signatures RSA only | artifact signatures | third-party |
| `internal/signatures/scheme/rawkey`, `rawkey/pki` | RSA min and max bits (PKCS#1 v1.5, PSS), P-256/384/521, Ed25519 | cosign key signatures, npm registry signatures | third-party |
| `internal/signatures/scheme/sigstore`, `anchors/sigstore.go` | ECDSA and Ed25519 as sigstore-go v1.4.0 verifies; RFC 3161; Rekor | Sigstore bundles | third-party |
| `internal/signatures/scheme/notation` | notation-core-go v1.3.0 (JWS, COSE), RFC 3161 | Notation signatures | third-party |
| `internal/signatures/scheme/nugetcms` | CMS: RSA PKCS#1 v1.5 and ECDSA with SHA-256/384/512; SHA-1 refused | NuGet package signatures | third-party |
| `internal/signatures/scheme/apkrsa`, `internal/formats/apk/apkfile/signature.go`, `adb`, `apkindex` | RSA PKCS#1 v1.5 over SHA-1 or SHA-256 by member name; ECDSA for apk v3 | apk packages and indexes | third-party (H-4164) |
| `internal/signatures/scheme/gemx509` | RSA and ECDSA X.509, SHA-256/512 | gem signatures | third-party (H-4233) |
| `internal/signatures/scheme/openvsx`, `internal/formats/vsx/sigzip` | Ed25519 | VS Code extension signatures | third-party |
| `internal/signatures/anchors/ca.go` | RSA 2048+, P-256/384/521, Ed25519 | CA anchors | third-party |
| `internal/signatures/shipped/refresh.go` | TUF as go-tuf v2.4.2 verifies (Ed25519, ECDSA) | the public Sigstore root and npm's keys | third-party |
| `internal/formats/hex/registry` | RSA (SHA-512) and ECDSA | Hex registry and key lists | third-party (not read) |
| `internal/malware/database/verify.go` | RSA 1024 without padding over MD5 (.cvd); RSA 2048 PSS SHA-256 (.cld index); public keys in code | ClamAV definitions | third-party (H-1163) |
| `internal/proxy/upstream/source.go`, `internal/repository/remote_sources.go`, `internal/outbound/ssh.go` | SSH keys (x/crypto/ssh), RSA | Git over SSH to an upstream | third-party (not read) |
| `internal/secrets/keyring.go` | AES-256-GCM, HKDF-SHA-256 | sealed columns and derived keys | own |
| `internal/blob/blobcrypt` | AES-256-GCM, HKDF-SHA-256, HMAC-SHA-256 | blob encryption | own |
| `internal/auth/registrytoken`, `downloadgrant`, `oidc/breakglass_ledger.go` | HMAC-SHA-256 | registry tokens, download grants, the break-glass ledger | own |
| `internal/auth/oidc/argon.go` | argon2id | the local administrator's password | own |
| `internal/repokeys/rsa.go:185` | SHA-1 as PBKDF2 PRF, read only | import of an older encrypted PKCS#8 key | third-party |
| `internal/signatures/anchors/packets.go:145` | SHA-1 | OpenPGP v4 fingerprint | third-party |
| `internal/signatures/scheme/nugetcms/cms.go:465` | SHA-1 | RFC 5280 key identifier | third-party |
| `internal/formats/untrusted/openpgp.go:372` | SHA-1 | hash prefix of a foreign signature, compared, not trusted | third-party |
| `internal/cluster/kv/valkey_take.go:92` | SHA-1 | Valkey's script cache name | third-party |
| `internal/formats/terraform/git_pack.go:109,283`, `huggingface/local.go:487`, `inspect.go:86` | SHA-1 | Git object and pack ids | third-party |
| `internal/formats/vsx/names/names.go:126` | SHA-1 | UUID version 5 | third-party |
| `internal/formats/conan/conaninfo/conaninfo.go:151` | SHA-1 | Conan's package id | third-party |
| `internal/formats/npm/tarball/tarball.go:286`, `rubygems/gemfile/gemfile.go:347`, `apk/apkfile/members.go:84`, `maven/documents.go:318` | SHA-1 beside SHA-256/512 | checksums the client protocols list | third-party |
| `internal/formats/rpm/remote.go:237`, `internal/formatdata/rpm/remote_parse.go:383`, `internal/importer/client.go:351` | SHA-1 | an older upstream's checksums, compared | third-party |
| `internal/blob/spool.go:463`, `internal/uploads/hashstate.go:26` | SHA-1 and MD5 beside SHA-256/512 | the digests kept of every stored blob for the formats that list them | third-party |
| `internal/blob/conformance.go:147`, `spool_segment.go:30`, `transfer.go:325`, `reconcile/copy.go:344`, `scrub/repair.go:282`, `internal/uploads/sealed.go:169`, `internal/journal/ship/store.go:43` | MD5 | S3 Content-MD5 payload checksum | third-party |
| `internal/formats/deb/index/merge.go:45`, `release.go:119`, `internal/formatdata/deb/remote_descriptions.go:37` | MD5 | Debian index fields | third-party |
| `internal/formats/cran/pkgfile/pkgfile.go:413`, `probe_hint.go:172` | MD5 | R's MD5 file and index field | third-party |
| `internal/formats/conan/manifest/manifest.go:136`, `archive/archive.go:191,427` | MD5 | Conan's manifest | third-party |
| `internal/formats/maven/documents.go:318`, `rubygems/index/index.go:34` | MD5 | Maven checksum files, the compact index's ETag | third-party |
| `internal/auth/oidc/securitykeytest`, `internal/openpgp/openpgptest`, `internal/signing/signingtest`, `internal/tlsfiles/tlstest`, `internal/signatures/shipped/tuftest`, `scheme/sigstore/sigstoretest`, `scheme/rawkey/pki/pkitest`, `internal/formats/hex/hextest`, `rubygems/gemtest`, `clamav/cvd/cvdtest`, `internal/malware/database/dbtest`, `internal/proxy/proxytest` | generated test keys and certificates | fixtures | test; no production package imports them (`internal/tools/sigstorefixtures` alone does) |
| `internal/auth/oidc/securitykey.go:200-212` | ES256 (ECDSA P-256), EdDSA (Ed25519), RS256 (RSA from 2048 bits, PKCS#1 v1.5), all over SHA-256 | WebAuthn assertion of the local administrator's security key | third-party; RS256 is what Windows Hello and TPM authenticators sign with, the admitted list is `internal/config/login.go:412-486` |
| `internal/config/login.go:112,174` | default `allowed_signing_algs` RS256, PS256, ES256 | which ID-token algorithms a provider may use | own default over a third-party choice: identity providers sign RS256 by default; an operator can narrow the list |
| `internal/auth/jws/jwk.go:197-218` | RSA from `MinRSABits`, no maximum | keys of configured issuers | third-party (finding above) |
| `internal/auth/ollamakey/ollamakey.go` | ssh-ed25519 only, signature over a SHA-256 of the empty body | Ollama client authentication | third-party (the client's protocol); Ed25519 enforced |
| `internal/auth/certificate.go`, `internal/httpserver/tls.go` | X.509 client certificates as `crypto/tls` verified them against `client_ca_file` | certificate login | third-party; key type and size are the operator's CA's |
| `internal/outbound/ssh.go` | SSH host keys pinned per host (any type x/crypto/ssh reads, RSA included, with rsa-sha2-256/512) | Git over SSH to an upstream | third-party; the operator pins what the host has |
| `internal/proxy/upstream/source.go:329` | RS256 (`rsa.SignPKCS1v15`, SHA-256) | the JWT of a Google service account towards its token endpoint | third-party; the key is the service account's |
| `internal/clientcerts/parse.go:141-172` | RSA, ECDSA, Ed25519 private keys of any size | client certificates an administrator uploads for a remote | third-party; no size enforced |
| `internal/formats/apk/adb/sign.go:62-112` | read: RSA PKCS#1 v1.5 or ECDSA P-256 over SHA-512; written: RSA 4096 over SHA-512 | apk v3 index | read third-party; written own (finding above) |
| `internal/formats/hex/registry/signed.go:129-131` | RSA PKCS#1 v1.5 over SHA-512 | Hex registry files | third-party; `hex_registry` verifies RSA only |
| `internal/signing/npm.go`, `internal/signing/npmsign/npmsign.go` | ECDSA P-256 over SHA-256 | Quader's npm registry signatures | third-party; npm reads ECDSA P-256 only |
| `internal/signing/bundle/bundle.go` | DSSE with ECDSA P-256 or P-384 (SHA-256, SHA-384) or RSA PKCS#1 v1.5 SHA-256, by the identity's key | Quader's attestations | own (the RSA finding of round 1) |
| `internal/signatures/shipped/refresh.go`, go-tuf v2.4.2 | TUF metadata signatures as go-tuf verifies them (ECDSA P-256, Ed25519), SHA-256 and SHA-512 target hashes | the public Sigstore root and npm's keys | third-party (finding above) |
| `internal/signatures/shipped/npm.go` | PKIX public keys of npm (ECDSA P-256) | the shipped anchor `npmjs` | third-party |
| `internal/signatures/anchors/packets.go:145` | SHA-1 | the fingerprint of an OpenPGP v4 key (RFC 9580), an identifier, no signature | third-party |
| `internal/formats/deb/index/release.go:118-119` | MD5 beside SHA-256 | `MD5Sum` of a `Release` | round 1 lists it as third-party; the field is Debian's, writing it is Quader's choice (APT reads SHA-256, `MD5Sum` serves other tools, `docs/spec/formats/debian.md:683`) |
| `internal/signing/job/holder.go` | no algorithm; holds the opened private keys of the signing identities | the one holder of a private key in the worker | own |

Round 2: Rows added to or corrected against the inventory of round 1; every other row of round 1 stands.

## Module 12: Bastion

Findings and context: [module-12-bastion.md](module-12-bastion.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/bastion/engine/credential.go:70` (`credentialKey`) | SHA-256 | Key of an answer in place of the token string | own |
| `internal/bastion/cache/sign.go:102` (`KeyHash`), `internal/bastion/engine/answerstore.go:82` (`hashKey`) | SHA-256 | Name of an entry and of a shared record | own |
| `internal/bastion/cache/sign.go:46` | HMAC-SHA-256 | Signature of a cache entry | own |
| `internal/bastion/cache/crypt.go` | HMAC (keyed names), the stored format's cipher (not read in detail) | Sealed cache layout | own |
| `internal/bastion/iface/downloadgrant.go:84` | HMAC-SHA-256 tag, form check only (32 bytes) | Download grant; verified at the main installation | own |
| `internal/bastion/engine/serve.go`, `internal/bastion/catalogue/reader.go` | SHA-256 | Verification of served bytes and of catalogue documents | own |
| `internal/bastion/gui/data.go` | SHA-256 | ETag of a page | own |
| `internal/bastion/mainclient/client.go:92`, `internal/bastion/handover/client.go:79` | TLS 1.2 minimum, certificate chains of the system roots and the CA file | Link to the main installation and to a handover link | own (the minimum), third-party (the chains) |
| `internal/bastion/maintest/maintest.go:19-20` | `crypto/tls`, `crypto/x509` | Test double of the main installation | test |
| none met | MD5, SHA-1, RSA | no use in the files read of this module | - |
| `internal/bastion/cache/crypt.go:131` | HKDF-SHA-256 | Derives the record, name and signing keys of the cache from one 32-byte key | own |
| `internal/bastion/cache/crypt.go:141` | HMAC-SHA-256 | Keyed object names of the cache | own |
| `internal/bastion/cache/sign.go:46` | HMAC-SHA-256, constant-time compare | Authenticates entries of the volume and the shared store | own |
| `internal/bastion/cache/sign.go:102` | SHA-256 | Hash of a cache key | own |
| `internal/bastion/gui/crawl.go`, `internal/bastion/gui/rebase.go` | SHA-256 | Validators and revisions of pages | own |
| `internal/bastion/catalogue/sync.go` | SHA-256 | Verifies a catalogue document against the change list | own |
| `internal/bastion/engine/handover.go` | SHA-256 | Verifies the bytes read from the object store against the content address | own |
| `internal/bastion/mainclient/token.go:50` | CRC-32 | Checksum of the token's text form, no security primitive | own |
| `internal/bastion/iface/signedrequest.go` | Ed25519 (form check only) | Wire form of an SSH signature, verified at the main installation | third-party |
| `internal/bastion/engine/registry.go:85`, `internal/bastion/gui/refusal.go` | `crypto/rand` | Filler of the anonymous registry token, nonces | own |
| `internal/bastion/engine/credential.go`, `answerstore.go` (`hashKey`) | SHA-256 | Credential key and store keys | own |
| `internal/bastion/cache/fill.go`, `verify.go` | SHA-256 | Integrity of a filled and of a served object | own |
| `internal/bastion/handover/read.go` | SHA-256 with `subtle.ConstantTimeCompare` | Integrity of a plain handover read | own |
| `internal/bastion/shared/valkey.go` | HMAC-SHA-256 (domain `answer`) | Signature of answers kept in Valkey | own |
| `internal/bastion/cache/sealed.go` | blobcrypt: per-object data key from `crypto/rand`, wrapped under the cache key | Sealed cache objects | own |
| `internal/bastion/gui/rebase.go` | SHA-256 | Hash of a rebased document | own |
| `internal/bastion/link/link.go`, `internal/bastion/engine/registry.go` | `crypto/rand` | Probe ID, filler of the anonymous registry token | own |
| `internal/bastion/cache/sweep.go` | `math/rand/v2` | Jitter of the sweep, no security use | own |
| `internal/hopmark/hopmark.go:43-46` | SHA-256, first 8 bytes | Pseudonym of the installation in the loop mark; no secret | own |
| `internal/meta/postgres/queries/bastion_catalogue.sql:115-175` | MD5 over `string_agg` | Change fingerprint of a catalogue unit; no security use, a collision keeps a document stale | own |
| `internal/bastionmain/catalogue/builder.go` (`digest`, `NewDoc`), `internal/bastion/catalogue/state.go` (`compress`, `openAny`) | SHA-256 | Content address and integrity of catalogue documents and shards | own |
| `internal/bastion/catalogue/state.go` (`shardOf`) | FNV-1a 32 | Shard choice, no security use | own |
| `internal/bastion/budget/budget.go` (`rateLimiter`, counter names) | SHA-256 | Names of counters and limiters | own |
| `internal/bastion/downloads/reporter.go` | SHA-256 | Claim key of a download event | own |
| `internal/webui/webui.go:393` | `crypto/rand` (`rand.Text`) | CSP nonce | own |

Round 2: No MD5, SHA-1 or RSA was met in the code read. Nothing here is post-quantum; the primitives are symmetric
(SHA-256, HMAC, HKDF), which the owner's policy does not touch.

Round 3: No MD5, SHA-1 or RSA was met in what this round read. TLS is as round 1 lists it.

Round 4: No SHA-1 and no RSA was met in what this round read. The MD5 above is the only weak hash; it protects nothing.
TLS is as round 1 lists it.

## Module 13: Backup, import, configuration, logging, CLI

Findings and context:
[module-13-backup-import-configuration-logging-cli.md](module-13-backup-import-configuration-logging-cli.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/backup/format/clientside.go:43,89` | age v1 with X25519 recipients, ChaCha20-Poly1305 payload | Client-side encryption of backup table files | own (classical only, see finding) |
| `internal/backup/restore/source.go`, `internal/backup/restore/blobs.go`, `internal/backup/format/bloblist.go` | SHA-256 | Integrity of table files, blob list and blobs against the manifest | own |
| `internal/journal/authenticator.go:121` | HMAC-SHA-256, key by HKDF-SHA-256 from each key-ring key | Authenticity of revocation journal objects | own |
| `internal/secrets/keyring.go:89-93` | AES-256-GCM, random 96-bit nonce, row-bound AAD | Sealing of stored secrets | own |
| `internal/secrets/keyring.go:104,364` | HKDF-SHA-256 | Purpose keys from a key-ring key | own |
| `internal/secrets/keyring.go:317` | HMAC-SHA-256 | Key fingerprint | own |
| `internal/secrets/session_seal.go:148-156` | HKDF-SHA-256, AES-256-GCM | Session-bound sealing | own |
| `internal/importer/client.go:5,351` | SHA-1, SHA-256, SHA-384, SHA-512 | Comparison with the source registry's digests (`shasum` of npm is SHA-1) | third-party |
| `internal/journal/ship/store.go:6` | MD5 | Payload checksum a store with `payload_checksum: md5` asks for | third-party |
| `internal/blob/s3/journalstore.go:47` | SHA-256 | Payload checksum of a journal object | own |
| `internal/backup/create/diff.go:80-87` | PCG seeded from `crypto/rand` | Sampling for a comparison, no secret | own |
| `internal/observability/otlp.go:86`, `internal/tfprovider/api.go:117`, `cmd/quader-docs/main.go:136` | TLS, minimum version 1.2, Go default groups | Collector, API client, documentation server | third-party |
| `internal/config/login.go:447,482` | ECDSA P-256, Ed25519, RSA of at least 2048 bits (public keys) | Security keys of the local administrator (WebAuthn) | third-party |
| `internal/audit/reads.go` | SHA-256 | Key of the read-window claim over non-secret fields | own |
| `internal/backup/listing/bloblist.go`, `internal/backup/verify/verify.go` | SHA-256 | Blob list and table files against the manifest | own |
| `internal/backup/restore/sealed.go` | AEAD of the blob encryption (`blobcrypt`), data key from `crypto/rand` | Sealed copy of a blob at restore | own |
| `internal/journal/ship/store.go` | MD5 or SHA-256 payload checksum | What the store's `payload_checksum` asks for (listed by round 1, confirmed) | third-party |
| `internal/importer/nuget.go:390-405`, `internal/importer/ansible.go:432-437` | `crypto/rand`, 12 bytes | Multipart boundary | own |
| `internal/importer/ansible.go:441` | SHA-256 | Digest field of the Galaxy publish | third-party |
| `internal/importer/nuget.go:312-316` | The hash the registration names in `packageHashAlgorithm` (SHA-512 in practice; accepted when the length fits a known algorithm) | Comparison with the source's digest | third-party |
| `internal/observability/metrics.go:260` | Constant-time comparison (`crypto/subtle`) | Bearer token of the metrics endpoint | own |
| `internal/tfprovider/api.go:117` | TLS, minimum 1.2, `ca_file` added to the system roots | API client of the provider (listed by round 1, confirmed) | third-party |
| `internal/backup/create/copy.go:587-611`, `internal/backup/create/diff.go:141,305` | SHA-256 | Digest of a streamed pool copy; the previous blob list against its manifest | own |
| `internal/backup/create/export.go:118-125` | SHA-256 of the stored bytes; age encryption to the recipients (X25519, listed by round 1) | Table files | own |
| `internal/backup/create/util.go` (`newRunID`), `internal/backup/restore/restore.go:482-488` | `crypto/rand` | Run ID (UUIDv7), incarnation and keyspace IDs | own |
| `internal/backup/create/diff.go:84-88` | PCG seeded from `crypto/rand` (listed by round 1) | Sample of the spot check, no secret | own |
| `internal/config/login.go:8,447-482` | Parsing of ECDSA P-256, Ed25519 and RSA public keys of at least 2048 bits (listed by round 1) | Security keys of the local administrator | third-party |
| `internal/backup/verify/verify.go:731-738` | AEAD of the stored-content encryption (`blobcrypt`) | Deep check of an encrypted pool object with the key ring | own |

Round 2: No RSA and no further MD5 or SHA-1 use was met in the files of this round.

Round 3: No MD5, SHA-1 or asymmetric use beyond the rows of rounds 1 and 2 was met (grep of the whole scope for
`crypto/md5`, `crypto/sha1`, `crypto/rsa`, `math/rand`, `InsecureSkipVerify`: the hits are theirs).

## Module 14: Scanners, external processes, the format host

Findings and context: [module-14-scanners-processes-format-host.md](module-14-scanners-processes-format-host.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/malware/database/verify.go:36-105` | RSA-1024 without padding over MD5 | The legacy signature of a ClamAV `.cvd` archive (H-1163) | third-party |
| `internal/malware/database/verify.go:5,218` | MD5 | The archive's digest that the legacy signature covers | third-party |
| `internal/malware/database/verify.go:115-172` | RSA-2048, EMSA-PSS, SHA-256, MGF1-SHA-256, salt 32 | The signature of the `.cld` definition index | third-party |
| `internal/malware/database/keys_release.go` | RSA public keys of ClamAV | Trust anchors of the two checks above | third-party |
| `internal/malware/database/keys_e2etestkeys.go` | RSA public keys of the tests | Trust anchors under the build tag `e2etestkeys` only | test |
| `internal/vuln/sync/fetch.go:184-189` | MD5 | Comparison with the `x-goog-hash` header of the advisory archive, integrity in transit only | third-party |
| `internal/vuln/imagescan/layout.go`, `database.go`, `internal/malware/scanner/service.go`, `internal/malware/database/set.go` | SHA-256 | Digests of manifests, layers, blobs, databases and definition files | own |
| `internal/auth/registrytoken/scan.go`, `blob.go` | The registry token's MAC (its file `token.go` was not read) | Scan tokens and blob tokens of the scanners | own |
| `internal/httpserver/link_tls.go` | TLS with client certificates of the internal CA, minimum version from `server.tls.min_version` | The links between worker, scanners, updater and the scan listener (key types not examined) | own |
| `internal/sidecar/sidecar.go:25-48` | MD5, SHA-1 (beside SHA-256, SHA-512) | The checksum files `<file>.md5` and `<file>.sha1` build tools fetch and upload; an integrity statement, no authentication | third-party |
| `internal/formathost/ingest.go:48-52`, `148-151`, `186-190` | MD5, SHA-1 (beside SHA-256, SHA-512) | The four digests every blob row carries, handed to the formats and to a linked commit | third-party |
| `internal/malware/database/task.go:528`, `576` | MD5, RSA (legacy `.cvd` signature) | The archive's MD5 the task computes while it spools a container, checked against ClamAV's key before the commit (H-1163) | third-party |
| `internal/vuln/sync/grypedb.go:193`, `226-234` | SHA-256, no signature | Grype's archive is held to the checksum of the listing fetched from the same origin; the publisher signs neither | third-party |
| `internal/auth/scan.go:89` | The registry token's MAC | Verification of a scan token and a blob token on the scan listener (the key ring's file was not read) | own |
| `internal/vuln/sync/mirror.go:135` | SHA-256 | compares the mirrored archive's item digest with the state of the last import | own |
| `internal/vuln/sync/eol.go:282` | SHA-256 | digest over the ended lines, change detection of the end-of-life import | own |
| `internal/malware/updater/service.go:353-365` | SHA-256 | a seeded definition file is compared with the listing's digest; no signature check at the seed, the worker's task and the scanner's loader verify the files | own |
| `internal/httpserver/link_tls.go` | TLS with mutual certificates of the internal CA, minimum version from `server.tls.min_version` | the scanner links; exact DNS names on both sides; the CA's key type was not examined here | own |
| `internal/formathost/signatures.go` | SHA-256 | Digest of a signature object's raw bytes and of a signed message | own |
| `internal/formathost/remote.go:711-716` | MD5, SHA-1, SHA-256, SHA-512 | Digests of a fill handed to the format for the checksums its protocol lists | third-party |
| `internal/malware/store/journal_replay.go` | SHA-256 | Blob digests as identifiers in replayed entries | own |
| `internal/formats/deb/remote.go:40-110` | SHA-256 | A served index is bound to the digest the stored release lists | third-party |

Round 3: No MD5, SHA-1 or RSA use was met this round beyond what rounds 1 and 2 list.

Round 4: No asymmetric algorithm, no RSA and no new use of MD5 or SHA-1 as a security decision was met in this round.

## Module 15: CI federation, the assistant, documentation search

Findings and context: [module-15-ci-federation-assistant-docs-search.md](module-15-ci-federation-assistant-docs-search.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/ci/issuers_validate.go:288` | RS256 as the default of `allowed_algorithms` (RSA, at least 2048 bits by `jws.ParseJWKS`) | signature of a CI system's ID token; GitLab and GitHub sign with RSA | third-party |
| `internal/ci/subject/subject.go` (`Verify`), `internal/ci/keys_jwks.go` | RSA, ECDSA P-256 and P-384, Ed25519 public keys of an issuer's JWKS, limited to `config.CIAlgorithms()` | verification of ID tokens | third-party |
| `cmd/quader-docs-search/serve.go:152`, `cmd/quader-docs/main.go:136` | TLS 1.2 and later with the operator's certificate (key type is the operator's) | the two listeners | third-party |
| `internal/ci/keys_fetch.go`, `internal/ci/account/kinds.go`, `internal/agent/model.go`, `internal/agent/docs.go` | TLS of the outbound factory (certificate verification, optional `ca_bundle_ref`) | discovery, JWKS, provider APIs, model endpoint, docs search | third-party |
| `cmd/quader-docs-search/serve.go:152`, `cmd/quader-docs/main.go:136` | TLS 1.2 and later, Go's default suites and key exchanges, the operator's certificate | the listeners of the docs search and the public docs site | third-party |
| `internal/ci/keys_fetch.go`, `internal/ci/account/clients.go` | TLS of the outbound factory with an optional CA bundle (`ca_bundle_ref`) | discovery, JWKS and provider APIs | third-party |
| `internal/ci/issuers_store.go:29-49` | `crypto/rand` for the random bits of a UUIDv7 | IDs of issuers, mappings and their principals (no secret) | own |
| `internal/docserver/docserver.go:334` | `crypto/rand` (`rand.Text`) | the nonce of a document's Content-Security-Policy | own |
| `internal/manual/site.go`, `internal/manual/search.go` | SHA-256 | the site's entity tag and the hashed name of the search index (no secret) | own |

Round 1: No MD5 and no SHA-1 was met in the non-test code read. Own symmetric uses met: AES-256-GCM for the connect flow
cookie (`internal/ci/account/flow.go`), SHA-256 for PKCE, the flow cookie's name, the site's entity tag and the
model files' pins.

Round 2: Nothing new against round 1's inventory for the ID tokens (RSA, ECDSA, Ed25519 of the issuers, third-party). No MD5
and no SHA-1 was met in the non-test code read in this round.

## Module 16: SQL and coordination, deployment artefacts, secrets in the repository

Findings and context: [module-16-sql-coordination-deployment-secrets.md](module-16-sql-coordination-deployment-secrets.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `deploy/compose/init.sh` | ECDSA P-256 keys, SHA-256 signatures, X.509 | the compose stack's own CA and leaf certificates | own |
| `deploy/compose/init.sh` | bytes of `/dev/urandom` | generated passwords and keys of the stack | own |
| `internal/cluster/kv/valkey_flight.go:40` | SHA-256 | names a fetch lock without leaking the path | own |
| `internal/cluster/kv/limiter.go:319` | SHA-256 | names a rate-limit bucket without leaking the client | own |
| `internal/cluster/kv/valkey_tokseen.go:41` | SHA-256 over a secret's hash | key of the token-seen marker | own |
| `internal/cluster/kv/valkey_take.go:5` | SHA-1 | names the script for EVALSHA; Valkey dictates it, protects nothing | third-party |
| `internal/cluster/kv/valkey_tls.go`, `internal/meta/postgres/connect.go` | TLS 1.2 minimum, chain checked against the configured roots | links to Valkey and PostgreSQL | third-party, floor TLS 1.2, key sizes not enforced here |
| `internal/meta/postgres/migrations` and `queries` (for example `00217_checksum_sidecars.sql`) | MD5, SHA-1 beside SHA-256 and SHA-512 | checksums that package clients ask for; stored and served, not trusted | third-party, the formats dictate them |
| `internal/malware/database/keys_release.go` | RSA public moduli | ClamAV's signatures on its databases | third-party, ClamAV dictates RSA |
| `internal/malware/database/keys_e2etestkeys.go` | RSA public moduli of test keys | e2e image only, behind the build tag `e2etestkeys` | test, not in a release build |
| `deploy/helm/quader/values.yaml:942` | ECDSA 256 by default; RSA 2048, 3072, 4096 allowed | the signing identity's key issued by cert-manager | third-party, RSA is offered though the default is ECDSA |
| `deploy/helm/quader/values.yaml` (`tls.minVersion`) | TLS 1.2 minimum by default | the listeners | third-party |
| `Makefile`, `tools/versions.env`, `deploy/dev/lib.sh` | SHA-256 | digests of downloaded tools, charts and images | own check, third-party artefacts |
| `Containerfile:171` with `internal/docssearch/granite/model.sums` | SHA-256 | digests of the downloaded model files | own check |
| `internal/signing/signingtest/testdata`, `internal/openpgp/openpgptest/testdata`, `test/terraformstub/testdata` | RSA 1024 and 3072, ECDSA P-384, Ed25519 private keys | fixtures | test, no production binary imports these packages |
| `internal/meta/postgres/migrations/00002_storage_core.sql:112` | MD5 | uniqueness of a property value per item and key | own; see the finding |
| `internal/meta/postgres/migrations/00196_audit_reads_and_runs_rows.sql:19`, `00144_audit_change_rows.sql:27`, `00142_audit_download_rows.sql:13` | MD5 cast to uuid | key that joins audit events into a row of the screen | own; see the finding |
| `internal/meta/postgres/migrations/00243_ollama_tombstones.sql:30` | MD5 | a key of the same kind (not read beyond the call) | own |
| `internal/meta/postgres/queries/bastion_catalogue.sql:130`, `:180`, `:204`, `:226`, `:233` | MD5 over aggregated rows | change marks of the Bastion catalogue's parts, compared with the last sync | own; a mark, not a proof |
| `internal/meta/postgres/queries/conda.sql:172`, `deb_virtual.sql:70`, `rpm_virtual.sql:63` | MD5 over ids and integer revisions | a mark of a virtual repository's member state | own; integers only |
| `internal/meta/postgres/queries/file_search.sql:31` | MD5, SHA-1, SHA-512 columns of `blobs` | a search by a checksum the caller gives | third-party, the clients' checksum kinds |
| `internal/meta/postgres/queries/npm_reindex.sql:40` | SHA-256 | digest of a readme | own |
| `internal/meta/postgres/steps.go:4` | SHA-256 | digest of a migration step's text in the ledger | own |
| `internal/meta/postgres/migrations/00001_foundation.sql:47`, `00343_index_holds.sql:13` | `gen_random_uuid()` | installation, keyspace and incarnation ids, a hold's token | own; random ids, the hold's token was not traced to its use |
| `internal/jobs/uuid7.go:14`, `internal/cluster/kv/valkey_flight.go:5` | `crypto/rand` | job ids, lock holder tokens | own |
| `internal/cluster/kv/valkey_limits.go:5` | SHA-256 | names a counter without the subject's text | own |
| `deploy/helm/quader/values.yaml:716` with `values.schema.json:4410` | ECDSA 256 by default, 384; RSA 2048, 3072, 4096 allowed | the TLS pairs of the listeners and links issued by cert-manager | own choice; RSA is offered though nothing forces it, the default is ECDSA |
| `deploy/helm/quader-bastion/templates/certificate.yaml:26`, `deploy/helm/quader-docs/templates/certificate.yaml:25`, `deploy/helm/quader/charts/quader-docs-search/templates/certificate.yaml` | ECDSA P-256, fixed | the TLS pairs of the Bastion, the docs and the docs search | own |
| `deploy/dev/keys/cloudnative-pg-charts.asc` | OpenPGP public key (RSA by its packet header) | `helm verify` of the CloudNativePG chart in the dev profile | third-party, the publisher's key; dev and CI only |
| `internal/formats/apk/openwrtkeys/keys/*.pem` | ECDSA P-256 public keys | OpenWrt's signing keys shipped as trust anchors | third-party (another module's code, met in the secrets scan) |
| `internal/signatures/shipped/data/nuget-org.pem`, `nuget-org-timestamping.pem` | X.509 certificates | shipped trust anchors of nuget.org | third-party (another module's code) |
| `hack/pins/fill-checksums.mjs:16`, `tools/versions.env` | SHA-512 (Maven), SHA-256 (Gradle, sbt) | digests of client archives of the e2e images, read from the publisher at a bump | own check, third-party digests |
| `.github/workflows/release.yml:3771`, `Makefile:611` | npm registry signatures (ECDSA P-256) | `npm audit signatures` over the release tooling | third-party |
| `internal/meta/postgres/queries/file_links.sql` (`secret_sha256`) | SHA-256 | Lookup key of a file link's secret; the secret itself is stored sealed | Own, hash of a high-entropy secret, sound |
| `internal/cluster/kv/valkey_limits.go:128` | SHA-256 | Fixed-size Valkey key of a limit subject (already in round 2's inventory) | Own, not a security decision |
| `.github/scripts/fetch.sh` | SHA-256 | Integrity of downloaded CI tools against a value held in the repository | Own script, sound |
| `hack/release/terraform-provider.sh` (`SHA256SUMS`) | SHA-256, no signature | Checksums of the provider's release files; unsigned by decision Q-TFP-35 | Own script; integrity only as far as the release itself is trusted |
| `internal/meta/postgres/queries/login.sql` | SHA-256 | Lookup keys of the session secret, the CSRF secret, the CLI poll secret, the authorization code and the break-glass challenge | Own, hash of a high-entropy secret, sound |
| `internal/cluster/kv/valkey_tls.go:49`, `:93` | TLS 1.2 floor; X.509 chain verification by hand in `verify-ca` | Connection to Valkey and Sentinel | Third-party (Go standard library); the certificate's algorithm is the operator's |
| `.github/actions/install-buildx/action.yml` | SHA-256 | Integrity of the buildx archive, also of a cached copy, against the pin | Own check, sound |
| `tools/publish-coverage-record.sh` | none | The artifact is trusted by its run id alone; no integrity check of its content | Own, see the third finding |

Round 4: No new use of MD5, SHA-1 or an asymmetric algorithm was met in this round.

## Module 17: Web UI and untrusted markup

Findings and context: [module-17-web-ui-and-untrusted-markup.md](module-17-web-ui-and-untrusted-markup.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/untrusted/openpgp.go:5`, `:372` | SHA-1 (also SHA-224, 256, 384, 512) | compares the left 16 bits of the hash an OpenPGP v4 signature names with the content's; tells a signature of other content apart, trusts nothing on it | third-party (OpenPGP hash IDs of RFC 9580; no minimum enforced here, no key is read) |
| `web/src/app/shared/ui/hash-details.ts:116`, `views/packages/conda-facts.ts:154`, `cran-facts.ts:30` | SHA-1, MD5 | display of checksums the server stores for Maven, conda and CRAN clients; nothing is computed or verified in the browser | third-party |
| `internal/webui/shared/shared.go:155`, `:253` | SHA-256 | Verifies a shared UI file against its row before it is served as code of the origin | own |
| `internal/avatar/store.go` | SHA-256 | Names and verifies an avatar's bytes | own |
| `internal/formats/untrusted/xzblocks.go:93-101` | CRC32, CRC64, SHA-256 | Block checks of an xz stream, as the stream declares | third-party |
| `internal/bastion/gui/refusal.go` | `crypto/rand` text | Nonce of the refusal page's style | own |

Round 1: No asymmetric cryptography in the module's scope. The nonce of a document is `crypto/rand.Text()`
(`internal/webui/webui.go:393`); the renderer and the build name use SHA-256.

Round 2: No MD5, no SHA-1 beyond the row round 1 holds (`internal/formats/untrusted/openpgp.go`, a hash-prefix
comparison of a third party's format), no asymmetric key in what this round read.

## Module 18: Formats added after the first commit

Findings and context: [module-18-formats-added-later.md](module-18-formats-added-later.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/conan/manifest/manifest.go:15` | MD5 | a recipe or package revision is the MD5 of its manifest | third-party (Conan 2 protocol; an identifier, compared, no minimum to enforce) |
| `internal/formats/conan/archive/archive.go:18` | MD5 | the manifest's per-file MD5s compared with the files | third-party (Conan) |
| `internal/formats/conan/conaninfo/conaninfo.go:19` | SHA-1 | the package ID is the SHA-1 of `conaninfo.txt` | third-party (Conan) |
| `internal/formats/conan/upload.go:16` | SHA-1 | the client's `X-Checksum-Sha1` compared with the upload | third-party (Conan client) |
| `internal/formats/conan/conantest/conantest.go:10` | MD5, SHA-1 | test fixtures | test (production import not verified) |
| `internal/formats/cran/pkgfile/pkgfile.go:22` | MD5 | a package's `MD5` file compared with its members | third-party (R) |
| `internal/formats/cran/probe_hint.go:6` | MD5 | the index's `MD5sum` in the connection test | third-party (R) |
| `internal/formats/cran/upstream.go` (`fieldMD5`) | MD5 | `MD5sum` of an upstream index as the download check where it names no SHA-256 | third-party (R; SHA-256 preferred where the index has it) |
| `internal/formats/cran/crantest/crantest.go:11` | MD5 | test fixtures | test (production import not verified) |
| `internal/formats/rubygems/index/index.go:14` | MD5 | the compact index's info checksum and ETag | third-party (compact index protocol) |
| `internal/formats/rubygems/gemfile/gemfile.go:19` | SHA-1 (beside SHA-256 and SHA-512) | `checksums.yaml.gz` of a gem verified | third-party (RubyGems 2 gems name SHA-1; SHA-256 or SHA-512 checked where present) |
| `internal/formats/rubygems/gemtest/gemtest.go:16` | X.509, RSA | test fixtures of signed gems | test (production import not verified) |
| `internal/formats/composer/dist.go`, `internal/formats/composer/upload.go` | SHA-1 | a dist's `shasum` and `reference` of a local archive | third-party (Composer reads only SHA-1) |
| `internal/formats/composer/remote.go` (`BeforeArtifact`), `internal/formats/composer/hooks_remote.go` | SHA-1 | an upstream's `shasum` compared with the fetched archive | third-party (Composer) |
| `internal/formats/hex/registry/signed.go:132` | RSA PKCS#1 v1.5 with SHA-512 | signing Quader's own registry files (`SignRSA`) and verifying a one-key upstream (`VerifyRSA`) | third-party (Hex registry v2; an upstream key under 2048 bits is refused in `internal/repository/validate_hex.go:22`; own key size not read) |
| `internal/formats/hex/settings.go:4` | RSA public key | an upstream's verification key in the remote's settings | third-party (Hex; minimum 2048 bits) |
| `internal/formats/hex/registry/keys.go:5`, `internal/formats/hex/registry/build.go:5` | ECDSA P-256 with SHA-256, P-384 with SHA-384 | hex.pm's key lists, registry signatures and freshness proofs verified | third-party (hex.pm's key scheme; other curves refused) |
| `internal/formats/hex/hextest/upstream.go:7` | ECDSA, RSA 2048 | the upstream stub of the tests | test (production import not verified) |
| `internal/formats/vsx/sigzip/sigzip.go:16` | Ed25519 (RFC 8032), X.509 SPKI parse | Open VSX's registry signature of a `.vsix` verified | third-party (Open VSX; 64-byte signature and canonical S enforced) |
| `internal/formats/vsx/vsxtest/vsxtest.go:11` | Ed25519 | test fixtures | test (production import not verified) |
| `internal/formats/vsx/names/names.go:14` | SHA-1 | a version 5 UUID as an extension's identifier | third-party (RFC 9562; identifier only) |
| `internal/formats/conan/archive/archive.go:191`, `:427` | MD5 | each archive member's (and a link target's) MD5 compared with the manifest's line | third-party (Conan 2; compared only, nothing is trusted to it) |
| `internal/formats/conan/manifest/manifest.go:136` | MD5 | a revision is the MD5 of the manifest's summary | third-party (Conan 2; an identifier) |
| `internal/formats/conan/conaninfo/conaninfo.go:151` | SHA-1 | the package ID is the SHA-1 of `conaninfo.txt` | third-party (Conan 2; an identifier) |
| `internal/formats/cran/pkgfile/pkgfile.go:413` | MD5 (beside SHA-256) | the members' sums held to the package's `MD5` file | third-party (R; `SHA256` is checked where the package has it) |
| `internal/formats/rubygems/index/index.go:34` | MD5 | the info file's checksum in `versions` and its ETag | third-party (compact index protocol; an identifier) |
| `internal/formats/composer/upload.go:185`, `internal/formats/composer/dist.go` (`localDist`), `internal/formats/composer/hooks_remote.go:101`, `:112` | SHA-1 | a dist's `shasum` and `reference`; the upstream's shasum compared with the fetched archive | third-party (Composer reads only SHA-1; Quader keeps the SHA-256 beside it) |
| `internal/formats/hex/registry/signed.go:132`, `:151` | RSA PKCS#1 v1.5 with SHA-512 | signing Quader's own registry files and verifying a one-key upstream | third-party (Hex registry v2; upstream keys under 2048 bits refused in `internal/repository/validate_hex.go`; own key size not read) |
| `internal/formats/hex/registry/signed.go:176` | RSA public key, PKIX or PKCS#1 PEM | parsing a repository's verification key | third-party (Hex) |
| `internal/formats/hex/registry/keylists.go:426` | ECDSA P-256 or P-384 over the payload (through the key lists) | verifying a root-key upstream's files and freshness | third-party (hex.pm's scheme; curves fixed in `keys.go`, read by round 1) |
| `internal/formats/hex/registry/keylists.go:102`, `:106`, `:418` | ECDSA P-256 with SHA-256 or P-384 with SHA-384, through `signers` and `signedBy` | a key list held to the threshold of root keys, a signing key list to the intermediate keys, a registry file to the signing keys | third-party (hex.pm's key scheme; an ECDSA root key in another encoding is refused at `:93`) |
| `internal/formats/hex/registry/freshness.go:23`, `:92` | SHA-256 of the payload inside an ECDSA-signed message | a response's freshness entry verified, at most 60 days ahead | third-party (hex.pm) |
| `internal/formats/hex/registry/keylists.go:443` | SHA-256 | the payload hash a freshness entry signs and a cached file is kept by | third-party (hex.pm) |
| `internal/formats/composer/rewrite.go:126`, `internal/formats/composer/remote.go:347` | SHA-1 | an upstream entry's `shasum` announced to the engine as the fetched archive's check | third-party (Composer reads only SHA-1; an empty or malformed one announces nothing, Q-COMPOSER-21) |
| `internal/formats/rubygems/build.go:47`, `:425`, `internal/formats/rubygems/handlers_built.go:295` | MD5 (as an identifier; `zeroMD5` where the served info differs) | the info file's MD5 in a `versions` line of a built index | third-party (compact index protocol; nothing is trusted to it) |
| `internal/formats/rubygems/handlers_remote.go:94`, `internal/formats/rubygems/build.go:158` | SHA-256 | a stored document's ETag and `Repr-Digest`; a build's fingerprint | own (not MD5, not SHA-1) |
| `internal/formats/rubygems/signatures.go:44` | X.509 certificates of a gem's `cert_chain` (RSA in practice), detected and handed on, not judged here | a gem's publisher signature as a candidate for the signature subsystem | third-party (RubyGems; H-4233: shown, not judged) |
| `internal/formats/cran/remote.go:263`, `:265` | SHA-256, else MD5 | an upstream index entry's `SHA256` or `MD5sum` announced as the fetched file's check | third-party (R; SHA-256 preferred where the index has it) |
| `internal/formats/conan/remote.go:128` | SHA-256 | Holds a fetched file to the upstream's checksum header | third-party (Conan server protocol) |
| `internal/formats/conan/fill.go:213` | MD5 | Compares a fetched file with its line of conanmanifest.txt | third-party (Conan manifest) |
| `internal/formats/conan/upload.go:64` | SHA-1 | Compares an upload with the client's checksum header | third-party (Conan client) |
| `internal/formats/rubygems/info.go`, `versions.go` | MD5 | Info checksum of the compact index and ETag | third-party (compact index) |
| `internal/formats/rubygems/gemfile/gemfile.go:347` | SHA-1 beside SHA-256 and SHA-512 | Inner checksums of checksums.yaml.gz | third-party (gem format) |
| `internal/formats/cran/hooks.go`, `fill.go` | MD5 | `MD5sum` field of PACKAGES | third-party (R) |
| `internal/formats/vsx/fill.go:244` | Ed25519 (verify) | Signature archive of a filled .vsix | third-party (Open VSX) |
| `internal/formats/composer/virtual.go:288` | SHA-1 | `dist.shasum` of a stored archive | third-party (Composer) |
| `internal/formats/hex/fill.go:55` | SHA-256 (inner checksum) | Holds a filled tarball to the upstream's signed registry | third-party (Hex) |
| `internal/formats/pub/fill.go:201` | SHA-256 | Says whether a fill was held to the listing's archive_sha256 | third-party (pub) |

Round 4: No new asymmetric use beyond what rounds 1 to 3 list; none of the rows above is Quader's own choice, and no RSA
was met in the code read this round.

## Module 19: Shared format machinery and packages no module names

Findings and context: [module-19-shared-format-machinery.md](module-19-shared-format-machinery.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formatdata/apk/index.go:181` | RSA (`repokeys.OpenRSASigner`) | signs the two indexes of an apk directory with the repository's keys | third-party (apk-tools verifies RSA only; `docs/security/repository-signing-keys.md` names 4,096 bits generated and 2,048 to 8,192 imported; the hash is chosen in `internal/formats/apk/dirindex`, module 8) |
| `internal/formats/go/sumdb.go:121` | Ed25519 note signatures of a Go checksum database (the verifier key as `golang.org/x/mod/sumdb` reads it) | verifies tree heads and records of a remote's modules; the head is kept per verifier key | third-party |
| `internal/formatdata/huggingface/local.go:44`, `:121` | SHA-1 (git blob id of a file) | the `oid` the Hub protocol lists for a regular file; content integrity is the SHA-256 beside it | third-party |
| `tools/bastionmeasure/seed.go:243` | SHA-1 | npm's `dist.shasum` of a seeded tarball | test (a measurement tool; no production code imports it) |
| `tools/bastionmeasure/flood.go:45` | TLS with `InsecureSkipVerify` | a measurement client against the Bastion's ops listener | test (a measurement tool; no production code imports it) |
| `internal/tools/sigstorefixtures/main.go:71` | keys of a virtual Sigstore (through `sigstoretest`) | writes committed test fixtures | test (the tool is not imported by production code; whether `sigstoretest` is, module 11 answers) |
| `internal/tools/bsttoken/main.go:16` | `token.Generate(token.TypeBST)` (random token, no asymmetric key) | prints a Bastion token no installation knows, for a local run | test (developer tool) |
| `internal/meta/postgres/queries/conda.sql` (`CondaClaimsFingerprint`) | MD5 (`md5(string_agg(...))` in SQL) | change fingerprint of the claim revisions a virtual index was built from; no security use, no outside party supplies the input | own |
| `internal/formats/serve.go` (`writeConstant`) | SHA-256 | ETag of a constant answer (listed for completeness, neither MD5 nor SHA-1) | own |

## Sweep 1: A read or serve gate is applied on the main route and missing on a sibling path to the same bytes or names

Findings and context: [sweep-01-gate-skipped-on-sibling-path.md](sweep-01-gate-skipped-on-sibling-path.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/files/sidecars.go:73` | MD5, SHA-1 (beside SHA-256) | checksum sidecar files of a stored item, as clients of the ecosystems ask them | own (ecosystem format) |
| `internal/formats/generic/virtual.go:196` | MD5, SHA-1 (beside SHA-256) | the `.md5` / `.sha1` read of a file through a generic virtual | own (ecosystem format) |

## Sweep 4: What a foreign document decodes to is not bounded by, or charged for, more than its byte size

Findings and context: [sweep-04-decoded-size-not-bounded-by-input.md](sweep-04-decoded-size-not-bounded-by-input.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/conan/manifest/manifest.go:15` | MD5 | the sums of a Conan manifest's lines, 32 hexadecimal digits each | third-party (Conan 2 protocol) |
| `internal/formats/cran/pkgfile/sha256.go:66` | MD5 | the `MD5` member of a CRAN package, held to the members beside `SHA256` | third-party (R's package format) |
| `internal/formats/rubygems/held.go:92` | MD5 | the validator of a served info file (`index.MD5`), as the compact index defines it | third-party (compact index) |
| `internal/formats/apk/remote.go:202` | RSA signature verification | a v2 upstream index against `apk.upstreamKeys`; the parse runs first (see the finding) | third-party (apk v2) |
| `internal/formats/terraform/mirror_verify.go:36` | OpenPGP verification | an upstream's `SHA256SUMS` with the keys of its download answer | third-party (H-3042, H-3043) |
| `internal/formats/deb/remote.go:280` | OpenPGP verification | an upstream's InRelease with `deb.upstreamKeys` | third-party (apt) |
| `internal/bastion/catalogue/state.go:266` | SHA-256 | integrity of a catalogue document against its frame | own |

## Sweep 5: Work that grows faster than the input (or runs per request over stored data) in a loop that never looks at the context

Findings and context: [sweep-05-superlinear-work-no-context.md](sweep-05-superlinear-work-no-context.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/deb/index/release.go:119` | MD5 (beside SHA-256) | `MD5Sum` field of a generated `Release` | third-party (APT's Release format; SHA-256 is written beside it) |

## Sweep 6: An answer, error or cursor carries fields that reach beyond what the operation's permission covers

Findings and context: [sweep-06-answer-wider-than-callers-scope.md](sweep-06-answer-wider-than-callers-scope.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/api/edge/links.go:66-71`, `:152` | SHA-1 and MD5 beside SHA-256 and SHA-512 | checksums an item description shows (already in module 1's inventory) | third-party |
| `internal/api/v1/signing_keys.go:59-72` | RSA key id and SSH fingerprint of a repository key of kind `rsa` | shown in the key list; the key itself is `internal/repokeys` | third-party |
| `internal/api/v1/terraform_keys.go:158-166` | RSA OpenPGP key, key id from the v4 fingerprint (SHA-1) | shown in the Terraform key list (already in module 5's inventory) | third-party |

## Sweep 7: Each item is bounded but their number or sum is not: multipart parts, batch members, rows per scope, cache entries counted not weighed

Findings and context: [sweep-07-per-item-bound-without-sum-bound.md](sweep-07-per-item-bound-without-sum-bound.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formathost/ingest.go:48-52` | SHA-1, MD5 (beside SHA-256, SHA-512) | digests of a spooled upload, compared with what a protocol announced | third-party (the formats' checksum files; SHA-256 names the blob) |

## Sweep 8: A second write path (copy, move, promote, import, remote fill) does not apply the rules the format's publish applies

Findings and context: [sweep-08-copy-hook-not-like-publish.md](sweep-08-copy-hook-not-like-publish.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/terraform/copy.go` (`provenSums`) | SHA-256 | Digest of the rendered SHA256SUMS a copied provider version is held to | Integrity, sound |
| `internal/formats/composer/copy.go` (row's dist shasum) | SHA-1 | The `shasum` Composer's protocol names; identity inside Quader stays SHA-256 | Protocol-dictated, weak hash, not a trust anchor |
| `internal/importer/npm.go:342-360` | SHA-512, SHA-1 | `dist.integrity` and `dist.shasum` of the publish request the importer sends | Protocol-dictated; SHA-512 carries the check |

## Sweep 9: Quader decides on one reading of a document and a client (or a second parser in Quader) takes another

Findings and context: [sweep-09-two-readers-disagree.md](sweep-09-two-readers-disagree.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/npm/remote/check.go:303-387` | SHA-1 (`dist.shasum`, `sha1-` integrity) beside SHA-256 and SHA-512 | the digest a remote's tarball is checked against | third-party (npm; SHA-1 only where the document names nothing stronger) |
| `internal/formats/composer/rewrite.go:126` | SHA-1 | an upstream entry's `shasum` | third-party (Composer reads only SHA-1) |
| `internal/formats/apk/remote.go:225-238` | RSA (v2 index signature) | verifying an upstream's `APKINDEX.tar.gz` with `apk.upstreamKeys` | third-party (apk v2) |
| `internal/formatdata/rpm/remote_parse.go:265-280` | SHA-1, SHA-256, SHA-512 | the checksum of a package an upstream's primary names | third-party (the repository metadata's `checksum type`) |

## Sweep 10: A caller's, a publisher's or an upstream's value is written into a served URL, document, command or report without the escaping of that output's language

Findings and context: [sweep-10-unescaped-value-in-generated-output.md](sweep-10-unescaped-value-in-generated-output.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formats/rubygems/info.go:79` (`index.MD5`) | MD5 | ETag of an info file and the last field of a gem's versions line | third-party (the compact index's protocol names MD5; no security decision rests on it) |
| `internal/formats/deb/index/packages.go:50` | MD5 (`MD5sum`) beside SHA-256 | Field of a Packages paragraph | third-party (APT reads the strongest hash, SHA-256 is written in the same paragraph) |
| `internal/formats/composer/rewrite.go:124-134`, `:250` | SHA-1 (`shasum`) | The dist checksum Composer compares | third-party (Composer's only dist checksum) |
| `internal/api/v1/setup_verify.go:102-108` | Sigstore certificate identity (the algorithm is not named in the snippet) | The cosign command that verifies Quader's receipt attestation | own (the identity is Quader's; this file chooses no algorithm) |
| `internal/formats/apk/apkindex/apkindex.go:297` | RSA signature member (`RSA256`) | Signature of a v2 APKINDEX | third-party (apk v2; reported by modules 8 and 11 for the v3 index) |

## Sweep 13: A write that mints a credential, changes what is trusted or redirects where secrets go carries no recent-authentication mark although its siblings do

Findings and context: [sweep-13-missing-recent-auth-on-sensitive-write.md](sweep-13-missing-recent-auth-on-sensitive-write.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| none | none | no MD5, SHA-1 or asymmetric use was met in the places this sweep read | none |

## Sweep 14: A stored secret is kept when a write changes who receives it or who directs its use

Findings and context: [sweep-14-kept-credential-survives-target-change.md](sweep-14-kept-credential-survives-target-change.md).

| Where | Algorithm | Purpose | Class |
|---|---|---|---|
| `internal/formatdata/ollama/remote.go:59`, `:151` | Ed25519 (`crypto/ed25519`) | The Ollama remote's own key; signs token requests | third-party (the ecosystem's protocol) |
| `internal/repository/remote_sources.go:197-205`, `internal/proxy/upstream/source.go:309-316` | RSA PKCS #8 key, RS256 JWT | Google service-account sign-in of a remote's source | third-party (Google dictates RSA and SHA-256; no minimum key size is enforced in this file) |
| `internal/proxy/upstream/sigv4.go:57` | HMAC-SHA-256 (AWS SigV4) | Signing S3 source requests | third-party |
| `internal/repository/upstream_credentials.go:145` | HMAC-SHA-256 | Fingerprint of a stored credential in events | own |
| `internal/repository/remote_sources.go:147-160` | `golang.org/x/crypto/ssh`, private key of any type | SSH key of a Git source | third-party (no type or size enforced; reported by module 9) |
