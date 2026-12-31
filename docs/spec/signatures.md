# Signatures on artifacts

Status: built, all three stages, except what R-SIG-024 and R-SIG-025 leave to
the trash can, retention and copy of [storage.md](storage.md). Stage 1 is
built in four packages ([developer/signatures.md](../developer/signatures.md)): the format
contract's declaration and detector of every format, kit check 18, the store of signature objects, signatures, attachments and origins
with the commit hook and the fill hook that record them, and OCI's attachment tags without a version row (package 1); the read and the
integrity check of every scheme, time, the trust step with its scopes, the four kinds of anchor with the shipped ones, those of the Helm
values and the projects' with the switch, blocks, the jobs `signature-verify` and `signature-trust` with discovery, the task
`signature-trust-root`, the API of R-SIG-034, the audit events, metrics, alerts and the configuration (package 2); the formats' wire
behaviour of R-SIG-023 to R-SIG-033: an OCI attachment follows its image on delete and eviction and stays out of the image scanning and
of a mirror's versions; the background fetch of a remote's signatures (job `signature-fetch`) and the mirror's; npm's keys and
attestations endpoints of every class; the signatures a client posts for a local Ansible Galaxy version; Debian's coverage port; the
kit's case that a signature follows its subject (package 3); the screens of R-SIG-035 to R-SIG-038 and the repository's section of
R-SIG-040 (package 4, [developer/web-ui.md](../developer/web-ui.md#the-signatures-screens)). Stage 1 of three: Quader detects, reads and verifies the signatures of artifacts of every format, keeps
each original signature with its verdict, decides trust against trust anchors of the installation and, where the administrator allows it,
of a project, shows the result at the artifact, alarms on an invalid signature, and serves signatures to every client the way its
protocol expects. It blocks nothing. Stage 2, Quader signs, is specified in the section
[Quader signs (stage 2)](#quader-signs-stage-2) (R-SIG-044 to R-SIG-060, built): one signing identity per installation,
npm's registry signatures of local packages and a signed receipt attestation of every artifact. Stage 3, the gate per repository, is
specified in the section [The gate per repository (stage 3)](#the-gate-per-repository-stage-3) (R-SIG-061 to R-SIG-078, built): a detail setting of a repository that lets only artifacts with a verified signature, optionally of chosen anchors, be downloaded.
A publisher's attestation held to the publisher its format names (PyPI's PEP 740 attestations, npm's provenance) is specified in the
section [A publisher's attestation held to its publisher](#a-publishers-attestation-held-to-its-publisher) (R-SIG-080 to R-SIG-084:
built: packages PY-P4 to PY-P7 and PY-10 to PY-13 of [pypi-plan.md](../projektplan/plans/pypi-plan.md)).

The owner asked for it on 2026-11-21 ("Quader muss in Zukunft auch das feststellen, auslesen und verifizieren von Signaturen auf (wenn
möglich) allen Artefaktarten unterstützen. Dabei muss es zwischen öffentlich gültigen oder intern gültigen Signaturen unterscheiden
können. Ein Admin muss also gültige unternehmens CAs einstellen können, wie zum Beispiel eine CA der internen Gitlab-CI. Er muss
einstellen können, ob Projekt-Owner weitere CAs für ihr Projekt konfigurieren können (default nein). … Das muss bei zukünftigen
Registries automatisch mit berücksichtigt werden. … von der Darstellung her, soll eine Signatur aber nicht alleine stehen sondern klar
einem Image zugeordnet werden. … signierte Artefakte aller Art werden von uns erkannt, im Frontend mit einem Icon besonders gekennzeichnet
und auch die Metadaten wie Zeitpunkt und Aussteller (alle anderen Infos ebenso) werden durch uns dargestellt. Kommt eine Software über
die API vorbei, erhält sie die signierungen wie ihr Interface es erwartet.") and decided its design in his working paper the same day:
eight readings ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request)), the way to a signature his CI has
([Q-SIG-15](#q-sig-15--which-way-to-a-signature-the-ci-has)) and fourteen decisions
([Q-SIG-1](#q-sig-1--what-the-icon-stands-for) to [Q-SIG-14](#q-sig-14--the-order-of-the-work);
[ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact) to
[ADR-228](../decisions.md#adr-228--the-format-contract-declares-every-formats-signatures-and-a-signature-is-never-a-version)).

This page covers:

- the model: what a signature, its subject, its role, its scheme and its original are; the store of the signatures of the whole
  installation, once per content; where a signature reaches a subject in a repository; the read, the integrity check and the trust step,
  each with its states; time; the state of an artifact; the origin of an upload;
- the work: the worker's job, the recomputation of trust without reading an artifact, the bounds on hostile signature containers, the
  libraries;
- trust anchors: the four kinds, their checks, their scopes (shipped, installation, project), the anchors of the Helm values, the
  administrator's switch for project Owners, blocked signers, the permissions;
- the formats: the obligation in the format contract and the kit's case, and what OCI, npm, NuGet, Debian, Ansible Galaxy and generic
  repositories detect, verify, show and serve; the fetch of a remote's signatures in the background; virtual repositories and the Bastion;
- the API, the badge and the details, the admin page, a project's anchors, the page Signatures under Security audit, audit events, metrics, alerts,
  the configuration, backups and replicas, and the tests with their cost;
- stage 2: what Quader signs per format; the signing identity, its two ways (the Helm values, an upload in the admin area), its states,
  its rotation and where it is used; npm's registry signatures of local packages and the keys endpoint; the receipt attestation, its
  statement, its envelope, when it is made and where it is kept and served; its API, screens, events, metrics, alerts, configuration,
  backups and tests;
- stage 3: the repository's setting and who may change it; what passes state by state; what the gate judges per format and where it acts;
  the scope and virtual repositories; narrowings at the gate; the pending case and its bounded wait; each client's answer; the order with the
  malware gate and the vulnerability block; releases; the preview and the impact before a change; its API, screens, events, metrics, alert,
  configuration, backups and tests, and its build plan.

**What a signature says, and what it does not.** A valid signature says who signed which bytes, and the trust step says whether an anchor
the installation chose knows that signer. It does not say that the content is safe: a trusted signer can sign malicious content, and a
signed package can have vulnerabilities and malware. The malware scan ([malware-scanning.md](malware-scanning.md)) and the vulnerability
scanning ([vulnerability-scanning.md](vulnerability-scanning.md)) are separate checks, and no screen calls a signature a security
guarantee ([H-1171](../security/artifact-signatures.md#h-1171--a-verified-signature-says-who-signed-not-that-the-content-is-safe)).

| Topic | Owner |
|---|---|
| The format contract, its kit and the readers of untrusted content | [architecture.md](architecture.md) R-ARCH-008, R-ARCH-010, R-ARCH-028; [developer/formats.md](../developer/formats.md) |
| The item store's commit hook, blobs and the collection | [storage.md](storage.md) R-STOR-002, R-STOR-005, R-STOR-024 |
| The pull-through engine, background requests, the mirror | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-025, R-REPO-050 to R-REPO-059, R-REPO-065 |
| The well-known repositories of `upstream` and the presets of a format | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-062, R-REPO-066 to R-REPO-071 |
| OCI manifests, referrers, deletion, the remote and the virtual class | [formats/oci.md](formats/oci.md) R-OCI-007, R-OCI-015, R-OCI-016, R-OCI-018, R-OCI-024, R-OCI-026, R-OCI-027 |
| npm's documents, the publish and the remote class | [formats/npm.md](formats/npm.md) R-NPM-006, R-NPM-007, R-NPM-027, R-NPM-030 |
| NuGet's package, its storage and the service index | [formats/nuget.md](formats/nuget.md) R-NUGET-005 |
| Debian's releases, their verification and the indexes | [formats/debian.md](formats/debian.md) R-DEB-016, R-DEB-019, R-DEB-020, R-DEB-023 |
| Ansible Galaxy's version document | [formats/ansible.md](formats/ansible.md) R-ANS-013 |
| Generic files | [formats/generic.md](formats/generic.md) |
| CI tokens and their issuance records | [ci-federation.md](ci-federation.md) R-CI-013, R-CI-020 |
| System roles and capabilities, the restricted visibility levels the switch is modelled on | [authorization.md](authorization.md) R-AUTHZ-010, R-AUTHZ-037 |
| Usage and limits of system work | [usage-and-limits.md](usage-and-limits.md) R-LIM-001, R-LIM-015 |
| The admin area, the security dashboard | [api-and-ui.md](api-and-ui.md) R-UI-002, R-UI-158 |
| The client setup snippets, which gain the tab `verify` (stage 2) | [api-and-ui.md](api-and-ui.md) R-API-030 |
| The key ring that seals an uploaded signing key (stage 2) | [architecture.md](architecture.md) R-ARCH-021; [developer/secrets.md](../developer/secrets.md) |
| The chart's Secret or cert-manager Certificate of the signing identity (stage 2) | [ha-and-helm.md](ha-and-helm.md) R-HA-071 |
| npm's document revisions and publish times, which signing moves and npm's client compares (stage 2) | [formats/npm.md](formats/npm.md) R-NPM-009, R-NPM-012 |
| The malware gate at the serve points, its wait, its answers and its release, the pattern of stage 3 | [malware-scanning.md](malware-scanning.md) R-MAL-013 to R-MAL-021 |
| The vulnerability block and its refusals, an image's block at the pull (stage 3's order and shapes) | [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015, R-VULN-016, R-VULN-037 |
| The repository document, its narrowings and the revocation journal (stage 3's setting) | [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004, R-REPO-061 |
| The Bastion's feed (stage 3's narrowings) | [bastion.md](bastion.md) R-BAS-015 |
| Audit storage, metrics, alerts | [operations-and-observability.md](operations-and-observability.md) R-OPS-008, R-OPS-016 |
| The security perspective | [security/artifact-signatures.md](../security/artifact-signatures.md) |

Conventions on this page:

- `https://quader.example.com` is the public base URL *(example)*. Repositories of the project `web` *(example)*: `docker-local`,
  `docker-hub` (remote of Docker Hub), `docker-all` (virtual: `docker-local`, then `docker-hub`), `npm-local`, `npm-remote` (upstream
  `https://registry.npmjs.org/`), `npm-all` (virtual: `npm-local`, then `npm-remote`), `nuget-remote` (upstream nuget.org), `debian`
  (remote of `https://deb.debian.org/debian/`), `ansible-local`, `galaxy` (remote), `files-internal` (generic, local).
- A *private CA*, a *private Sigstore* and the *release key* are the three ways of the owner's CI to a signature
  ([Q-SIG-15](#q-sig-15--which-way-to-a-signature-the-ci-has)): a certificate chain of a private CA (Notation, NuGet, cosign with its own
  PKI), a private Sigstore installation whose certificate authority issues a certificate per CI job, and an OpenPGP key.
- *The signing identity* (stage 2) is the installation's own key and certificate *(example)*: an ECDSA P-256 key, a leaf with the subject
  `CN=Quader signing, O=Example GmbH, C=DE` and the alternative name `https://quader.example.com`, issued by `Example Code Signing CA`
  under `Example Root CA`, the private CA's chain.

## Model

### R-SIG-001 · The three steps and the words of this page
Priority: **P1** · Covers: quader-only

The owner's reading, confirmed ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r1): three steps, stored at the signed content.

- **Detect:** find a signature at every place its format defines (a referrer, a tag, a field of a document, an entry of a package, a file
  beside a file, an index). Detection runs where the content arrives (a commit, a remote fill, a mirror pass) and never on a download.
- **Read:** take from the signature what it carries: the scheme, the signer (a certificate's subject and alternative names, the claims of
  a CI job a Sigstore certificate holds, an OpenPGP key's fingerprint and user ID, a public key's ID), the issuer and the chain, the
  signer's claimed time and every proof of time, the transparency-log entry, the predicate of an attestation, and the algorithms.
- **Verify:** first, the signature matches the content (the *integrity check*); second, a trust anchor knows the signer (the *trust
  step*). The first is a fact of the bytes and holds everywhere; the second depends on the anchors of a scope and is recomputed when they
  change, without reading an artifact again (R-SIG-012).
- **The original stays.** The signature object as it arrived is kept beside its verdict (R-SIG-003), so that a later anchor, block or
  correction of Quader re-judges it without the upstream.

The words of this page:

| Word | Meaning |
|---|---|
| Signature object | The bytes of one signature as its format carries it: a Sigstore bundle, a Notation envelope, the layer and annotations of an older cosign signature, a CMS `SignedData`, an OpenPGP signature packet, an npm registry signature `{keyid, sig}` |
| Subject | What a signature covers, by its digest: a blob (an OCI manifest, an npm tarball, a NuGet package, an Ansible collection archive, a generic file, a Debian release document), or, for npm's registry signature, the string `<name>@<version>:<integrity>` together with the tarball it names |
| Role | `publisher` (the publisher or its build: a signature that proves the origin of the content), `provenance` (a signed attestation of how the content was built), `registry` (a registry's own signature: npm's registry signature and publish attestation, nuget.org's repository countersignature, a Debian archive's signed index, a Galaxy signing service), `attestation` (any other attached statement: an SBOM, a scan result, an unsigned build attestation) |
| Scheme | `sigstore-bundle`, `cosign-legacy`, `notation-jws`, `notation-cose`, `nuget-cms`, `openpgp`, `npm-registry`, `public-key` (a raw signature with a key and no certificate), `pep740` (a PEP 740 attestation object, R-SIG-080), `apk-rsa` (a v2 apk package's RSA signature member), `gem-x509` (a `.gem`'s `<entry>.sig` signatures), `openvsx-ed25519` (Open VSX's Ed25519 signature of a whole `.vsix`, its `.sigzip` beside it; stored since the class remote of [formats/vsx.md](formats/vsx.md) R-VSX-015, Q-VSX-45, checked by the store since package VSX-6, Q-VSX-66), or `unknown` |
| Attachment | Where a signature reaches a subject in one repository: the item or the place in a document that carries it (R-SIG-004) |
| Trust anchor | What the installation trusts a signer by: a CA certificate, an OpenPGP key, a public key or a Sigstore identity (R-SIG-015) |
| Scope | The set of anchors that judges a signature: the installation's (shipped, from the Helm values, the administrator's), or a project's (the installation's plus the project's own while the switch allows them, R-SIG-019) |

Acceptance criteria: none of its own; R-SIG-003 to R-SIG-009 test the steps.

### R-SIG-002 · What each format knows as a signature
Priority: **P1** · Covers: quader-only

The owner's reading ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r2): per format what its ecosystem knows as a signature;
Quader invents no scheme for a foreign client; a format without a scheme says so; where only the index is signed, the screen says exactly
that. The formats declare (R-SIG-022; sources read 2026-11-21, marked where a fact rests on a secondary source):

| Format | Signatures | Subject | Role | Where the client gets them | Requirement |
|---|---|---|---|---|---|
| OCI | Notation (`notary.x509`, JWS or COSE); a Sigstore bundle (cosign 3, keyless or with a key or its own PKI); the older cosign layout (tag `sha256-<hex>.sig`, layers `application/vnd.dev.cosign.simplesigning.v1+json`); attestations (`.att`, DSSE in-toto, Sigstore bundles of attestations); SBOMs (`.sbom`, referrers of an SBOM type); BuildKit's attestation entries of an index; a Helm chart's provenance layer (OpenPGP, `publisher`, held to its chart layer, [formats/oci.md](formats/oci.md) R-OCI-060) | the manifest or index digest | `publisher`, `provenance`, `attestation` | the referrers API; the referrers tag `sha256-<hex>`; the tags `sha256-<hex>.sig`, `.att`, `.sbom` | R-SIG-023 to R-SIG-027 |
| npm | the registry signature over `<name>@<version>:<integrity>` (ECDSA P-256, `dist.signatures`); the provenance attestation (Sigstore, SLSA provenance); the registry's publish attestation | the version and its tarball | `registry`, `provenance` | `dist.signatures` of the document; `-/npm/v1/keys`; `dist.attestations` and `-/npm/v1/attestations/<name>@<version>` | R-SIG-028 |
| NuGet | the author signature or the repository signature as the primary signature, a repository countersignature; CMS `SignedData` with an RFC 3161 timestamp | the package (a hash of its unsigned bytes) | `publisher` (author), `registry` (repository) | `.signature.p7s` inside the `.nupkg` | R-SIG-029 |
| Debian | OpenPGP signatures of the release document (`InRelease`, `Release.gpg`); apt checks no signature of a package | the release document, which names the index files, which name each package's SHA-256 | `registry` | `dists/<suite>/InRelease`, `Release`, `Release.gpg` | R-SIG-030 |
| Ansible Galaxy | detached OpenPGP signatures of `MANIFEST.json`, which names `FILES.json`, which names every file | the collection archive | `registry` (a signing service of the server), `publisher` (an uploaded signature) | `signatures[]` of the version document | R-SIG-031 |
| generic | a file beside the file: `<file>.asc` and `<file>.sig` (OpenPGP, or a raw signature of `cosign sign-blob`), `<file>.sigstore.json` (Sigstore bundle), `<file>.jws.sig` and `<file>.cose.sig` (Notation blob signatures) | the file of the same directory | `publisher` | the sibling file, downloaded as a file | R-SIG-032 |
| ClamAV definitions | none in the store: a container's RSA signature in its header and its detached `<db>-<version>.cvd.sign` are ClamAV's file format; the import checks the header's signature before it stores a container, and the version shows it as its verification ([formats/clamav.md](formats/clamav.md) R-CLAMAV-003, [malware-scanning.md](malware-scanning.md) R-MAL-033) | — | none | the container and its `.cvd.sign` through the definitions' endpoint; `freshclam` and `clamd` check them | [Q-SIG-96](#q-sig-96--the-clamav-definitions-declare-no-signature-their-containers-signature-is-the-imports) |
| Terraform | the publisher's OpenPGP signature of a provider version's `SHA256SUMS`, uploaded with the version and kept below `publisher/` of its folder; none for a module, whose protocol carries no signature and of which Terraform and OpenTofu record no hash. The `SHA256SUMS` a client gets is Quader's, signed with the repository's key, which Quader does not check ([Q-SIG-440](#q-sig-440--terraform-the-publishers-sha256sums-signature-is-detected-quaders-own-is-not)); a remote keeps its upstream's OpenPGP signature of a version's `SHA256SUMS`, stored as it came beside the `SHA256SUMS` ([Q-SIG-499](#q-sig-499--terraform-a-remotes-upstream-signature-is-a-registry-signature-of-the-sha256sums-that-covers-its-zips)) | the uploaded `SHA256SUMS` or the upstream's, which names the SHA-256 of every zip | `publisher` (uploaded), `registry` (a remote's upstream) | not served by the protocol; the API shows the publisher's with the version and the upstream's as the document that covers a remote's zips | [formats/terraform.md](formats/terraform.md) R-TF-006, R-TF-008, R-TF-016 |
| Hugging Face | none: the Hub publishes no signature of a model, and neither `huggingface_hub` nor llama.cpp checks one; a file is held to the digest its commit's listing names (formats/huggingface.md R-HF-007), which is no signature | — | none | — | [formats/huggingface.md](formats/huggingface.md) R-HF-001 |
| Ollama | none: Ollama has no signature of a model and checks none; a manifest names its config and layers by their SHA-256, which Ollama checks of every blob it pulls, and which is no signature | — | none | — | [formats/ollama.md](formats/ollama.md) R-OLL-001 |
| PyPI | a publisher's PEP 740 attestations (Sigstore, scheme `pep740`): PyPI's publish attestation and SLSA provenance, uploaded in the field `attestations` and kept in the provenance object beside the file, each held to its bundle's publisher statement (R-SIG-080); pip and uv check none | the wheel or source distribution the statement names by its file name and SHA-256 | `publisher` (publish attestation), `provenance` (SLSA provenance) | `<file URL>.provenance` (`application/vnd.pypi.integrity.v1+json`) of a local repository | [formats/pypi.md](formats/pypi.md) R-PYPI-026, R-PYPI-027 |
| Helm | a chart's provenance file `<archive>.prov`: an OpenPGP cleartext-signed message of the chart's `Chart.yaml` and the archive's SHA-256, as `helm package --sign` writes it | the chart archive whose SHA-256 the signed text names | `publisher` | `<archive URL>.prov` beside the archive, which `helm install --verify`, `helm pull --verify` and `helm verify` fetch and check against the user's keyring | [formats/helm.md](formats/helm.md) R-HELM-023 |
| Go | none: the go command checks a module's `h1:` hashes against `go.sum` and the checksum database `sum.golang.org`, a transparency log whose tree heads its operator signs, not a module's author; Quader checks a remote's modules against the same log ([formats/go.md](formats/go.md) R-GO-012), which is no signature | — | none | — | [formats/go.md](formats/go.md) R-GO-022 |
| Maven | a file's detached OpenPGP signature `<file>.asc`, uploaded beside it, kind "signature file"; a permanent removal of the file takes its `.asc` with it | the file the `.asc` names | `publisher` | `<file URL>.asc` beside the file, which `gpg --verify` and Maven's signature-checking plugins read | [formats/maven.md](formats/maven.md) R-MVN-022 |
| RPM | the OpenPGP signatures in a package's signature header (`RSAHEADER`, `DSAHEADER`, rpm 6's `OPENPGP`), made by `rpmsign --addsign`, of the package's header, which names the payload's digests ([Q-SIG-510](#q-sig-510--an-rpm-packages-header-signature-is-checked-over-its-header-with-the-payload-held-to-the-headers-digests)); a remote's upstream `repomd.xml.asc`, checked by the remote against its upstream keys, is no artifact's signature; the `repomd.xml.asc` of a local or virtual repository is Quader's own and is not checked | the package, through its header | `publisher` | inside the package; rpm checks it with the keys of its database when `gpgcheck=1` | [formats/rpm.md](formats/rpm.md) R-RPM-030 |
| Alpine and OpenWrt (apk) | a v2 package's RSA signature `.SIGN.RSA.<key>`, `.SIGN.RSA256.<key>` or `.SIGN.RSA512.<key>` over the package's control part, whose `datahash` names the SHA-256 of its data (scheme `apk-rsa`); a v3 package's signature block, read as **Scheme not supported**; OpenWrt's packages carry none. The indexes `APKINDEX.tar.gz` and `Packages.adb` are signed with the repository's own RSA key (local, virtual) or the upstream's (remote) and name every package's identity; apk checks them, Quader detects them as no package's signature ([Q-SIG-512](#q-sig-512--an-apk-packages-signature-is-checked-over-its-control-member-with-the-data-held-to-its-datahash)) | the `.apk` | `publisher` | inside the `.apk`; apk checks it only for a package added by its file name, a package from a repository by the identity its signed index names | [formats/alpine.md](formats/alpine.md) R-APK-024 |
| Conda | none: CEP-27 and CEP-50 describe Sigstore attestations a channel serves beside a file (`<file>.sigs`), named in the file's record by `attestations_sha256`, which rattler can check and conda and mamba do not; no channel in use publishes them (conda-forge's records name none, read 2026-12-17); the `signatures` member of a classic `repodata.json` is Anaconda's own and CEP-36 says to ignore it. A remote passes an upstream record's `attestations_sha256` unchanged and serves no `.sigs` ([formats/conda.md](formats/conda.md) H-4047) | — | none | — | [formats/conda.md](formats/conda.md) R-CONDA-024 |
| Cargo | none: neither crates.io nor Cargo knows a signature of a crate; Cargo checks a `.crate` against the SHA-256 `cksum` of its index line, and Quader checks a remote's `.crate` files against the same line ([formats/cargo.md](formats/cargo.md) R-CARGO-017), which is no signature | — | none | — | [formats/cargo.md](formats/cargo.md) R-CARGO-026 |
| Composer | none: neither Packagist nor Composer knows a signature of a package; Composer checks an archive against the SHA-1 `shasum` of its metadata entry, which the archives of version-control hosts leave empty, and Quader checks a remote's archive against a given `shasum` ([formats/composer.md](formats/composer.md) R-COMPOSER-016), which is no signature | — | none | — | [formats/composer.md](formats/composer.md) R-COMPOSER-028 |
| RubyGems | the X.509 signatures `gem cert` makes inside a `.gem`: `metadata.gz.sig`, `data.tar.gz.sig` and `checksums.yaml.gz.sig`, each the signer's RSA or ECDSA signature over the SHA-256 of its entry (over its SHA-1 before RubyGems 2.7, recognised and not accepted), the chain in the specification's `cert_chain` (scheme `gem-x509`, trusted by a public-key anchor of the signer's key, since RubyGems' certificates carry no extended key use, [formats/rubygems.md](formats/rubygems.md) Q-GEMS-27); the Sigstore bundles `gem push --attestation` sends beside the `.gem` (`sigstore-bundle`), kept beside the `.gem` as `gems/<full>.gem.attestations.json` | the `.gem`, through its signed entries | `publisher` (`gem-x509`), `provenance` (the bundles) | inside the `.gem`; RubyGems checks it only under a trust policy (`gem install -P MediumSecurity`, `bundle install --trust-policy`) against the certificates `gem cert --add` trusted; the bundles through Quader's API | [formats/rubygems.md](formats/rubygems.md) R-GEMS-027 |
| Conan | none Quader verifies: a package signing plugin (experimental in Conan 2, its methods the plugin's own) writes `metadata/sign/pkgsign-manifest.json`, the SHA-256 of each file of a revision, and `metadata/sign/pkgsign-signatures.json`, each signature's `method` and `provider` with the plugin's files; Conan downloads them with the revision and checks the files against the first and the signatures through the plugin. Quader keeps and serves them as the revision's metadata files and shows the revision with **Scheme not supported** and the plugin's method and provider ([formats/conan.md](formats/conan.md) Q-CONAN-34, H-4349) | a recipe revision or a package revision, by its `conanmanifest.txt` | `publisher` | `metadata/sign/` of the revision, downloaded with it | [formats/conan.md](formats/conan.md) R-CONAN-029 |
| Dart and Flutter (pub) | none: neither pub.dev nor `dart pub` knows a signature of a package; the client checks an archive against the SHA-256 `archive_sha256` of its listing and records it in `pubspec.lock`, and Quader checks a remote's archive against the same value ([formats/pub.md](formats/pub.md) R-PUB-016), which is no signature; the repository specification's optional attestation is sent by no client of the SDK 3.14.4 | — | none | — | [formats/pub.md](formats/pub.md) R-PUB-023 |
| VS Code extensions (`vsx`) | Open VSX's registry signature (scheme `openvsx-ed25519`): Ed25519 (RFC 8032) over the whole `.vsix`, the 64 bytes of `.signature.sig` in the version's `.sigzip`, beside `.signature.manifest` and an empty `.signature.p7s`; the key a PEM `SubjectPublicKeyInfo` at `api/-/public-key/<uuid>` of the registry (Open VSX 1.5.0's `ExtensionVersionIntegrityService`, read 2026-12-20); the remote checks it at the fill and refuses a `.vsix` it does not verify ([formats/vsx.md](formats/vsx.md) R-VSX-015). The editors check none: VS Code's own check wants Microsoft's chain, VSCodium and code-server switch it off | the `.vsix` | `registry` | `files.signature` and `files.publicKey` of Open VSX's version document; the gallery API carries neither ([formats/vsx.md](formats/vsx.md) Q-VSX-13) | [formats/vsx.md](formats/vsx.md) R-VSX-015 |
| Hex | none of a package: a tarball carries no signature; the registry files (`names`, `versions`, `packages/<name>`) are signed by the repository, with one RSA key or with root keys and key lists, and name each release's outer checksum, which the client checks of the tarball and records in `mix.lock` or `rebar.lock`. Quader signs the registry of every Hex repository with the repository's own RSA key and checks a remote's upstream signatures before it stores anything ([formats/hex.md](formats/hex.md) R-HEX-006, R-HEX-016), which is no package's signature | — | none | — | [formats/hex.md](formats/hex.md) R-HEX-026 |
| CRAN (R) | R 4.6's package signature (scheme `openpgp` with the content `r-sha256`, [Q-CRAN-61](formats/cran.md#q-cran-61--the-signature-is-openpgp-over-the-content-r-sha256-not-a-scheme-of-its-own)): `SHA256.sig`, a detached OpenPGP signature of the package's `SHA256` file, which names the SHA-256 and the size of every other file of the package; made by `R CMD build` or `R CMD INSTALL --build` on request and checked by R at the install against the keyrings `R_HOME/etc/keyrings/*.gpg` and `~/.R/keyrings/*.gpg`; CRAN's packages carry none on 2026-12-20, and `MD5sum` of an index is no signature ([formats/cran.md](formats/cran.md) Q-CRAN-34, H-4422) | the package, through its `SHA256` | `publisher` | inside the package, `<pkg>/SHA256.sig` | [formats/cran.md](formats/cran.md) R-CRAN-027 |

- A scheme Quader does not read (Docker Content Trust, whose signatures live on a separate server; Red Hat's simple signing on a lookaside
  server; minisign; an `.sbom` of a format Quader does not parse) is detected where it lives in Quader and shown as **Scheme not
  supported**, with the scheme's name where Quader can tell it.
- A future format declares its signatures or none in the same table (R-SIG-022): "This format has no signatures of the publisher" stands
  in its details ([Q-SIG-530](#q-sig-530--a-registrys-signature-alone-never-reads-as-no-signature-above-it)).

Acceptance criteria:

- Unit (the format contract's kit, `internal/formats/formattest`, milliseconds per format): the declaration of each registered format
  equals the table's row (check 18, R-SIG-022).

### R-SIG-003 · The store: signature objects and signatures, once per content
Priority: **P1** · Covers: quader-only

The unit of the integrity check is the pair of a signature object and its subject, for the whole installation
([Q-SIG-21](#q-sig-21--a-signature-is-stored-once-per-object-and-subject-reached-per-repository-and-trusted-per-scope)): a signature
pushed to thirty repositories is read and checked once. Two tables, without a foreign key to `blobs` (a foreign key there would hold a
blob against the collection, [storage.md](storage.md) R-STOR-024):

```sql
CREATE TABLE signature_objects (                     -- the original of a signature, once per its own SHA-256
  sha256        bytea  PRIMARY KEY CHECK (octet_length(sha256) = 32),  -- an OCI signature's: the manifest that carries it (Q-SIG-48)
  scheme        text   NOT NULL CHECK (scheme IN ('sigstore-bundle', 'cosign-legacy', 'notation-jws', 'notation-cose', 'nuget-cms',
                                                    'openpgp', 'npm-registry', 'public-key', 'pep740', 'apk-rsa', 'gem-x509',
                                                    'openvsx-ed25519', 'unknown')),
  media_type    text   NULL CHECK (length(media_type) <= 255),
  raw           bytea  NULL CHECK (octet_length(raw) <= 262144),  -- the bytes, when no item of their own keeps them (Q-SIG-22)
  item_blob     bytea  NULL CHECK (octet_length(item_blob) = 32), -- the blob of the item that is the original, when one is
  locator       text   NULL CHECK (length(locator) <= 1024),      -- inside that blob: a zip entry, a layer index, a JSON pointer
  size          bigint NOT NULL CHECK (size >= 1),                  -- a stored file above max_object_size is recorded, born malformed (Q-SIG-49)
  first_seen_at timestamptz NOT NULL DEFAULT now(),               -- Quader's receipt of the object (R-SIG-007)
  CHECK ((raw IS NULL) <> (item_blob IS NULL))
);

CREATE TABLE signatures (                            -- one per (object, subject): the read and the integrity check
  id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  object_sha256   bytea  NOT NULL REFERENCES signature_objects (sha256) ON DELETE CASCADE,
  part            smallint NOT NULL DEFAULT 0,       -- the signature within the object: an OpenPGP packet, a countersignature, a layer
  subject_sha256  bytea  NOT NULL CHECK (octet_length(subject_sha256) = 32),
  subject_name    text   NULL CHECK (length(subject_name) <= 512),  -- npm: <name>@<version>, part of the signed message
  role            text   NOT NULL CHECK (role IN ('publisher', 'provenance', 'registry', 'attestation')),
  predicate_type  text   NULL CHECK (length(predicate_type) <= 512),
  content_sha256  bytea  NULL,                       -- what a keyless scheme or NuGet hashes when it is not the subject's bytes (Q-SIG-48)
  content_locator text   NULL,                       -- inside it: "unsigned", "cleartext", "entry:<name>"
  state           text   NOT NULL DEFAULT 'pending'
                  CHECK (state IN ('pending', 'valid', 'invalid', 'no_key', 'unsupported', 'malformed', 'failed')),
  reason          text   NULL,                       -- a closed code (R-SIG-006)
  signer          jsonb  NULL CHECK (octet_length(signer::text) <= 65536),   -- what the read took (R-SIG-005)
  key_ids         text[] NOT NULL DEFAULT '{}',      -- every identifier an anchor or a block can match: fingerprints, key IDs, serials
  signed_digest   bytea  NULL CHECK (octet_length(signed_digest) <= 64),  -- keyless schemes: the digest the signature commits to (Q-SIG-23)
  digest_alg      text   NULL,
  claimed_at      timestamptz NULL,                  -- the signer's own claim of time
  proven_at       timestamptz NULL,                  -- a verified timestamp or log time (R-SIG-007)
  time_proof      text   NULL CHECK (time_proof IN ('timestamp', 'log')),
  received_at     timestamptz NOT NULL DEFAULT now(),-- the earlier of the object's receipt and the subject's
  checked_at      timestamptz NULL,
  due             boolean NOT NULL DEFAULT true,
  priority        smallint NOT NULL DEFAULT 1 CHECK (priority BETWEEN 0 AND 3),
  attempts        integer NOT NULL DEFAULT 0,
  not_before      timestamptz NOT NULL DEFAULT now(),
  publisher       jsonb  NULL CHECK (jsonb_typeof(publisher) = 'object' AND octet_length(publisher::text) <= 8192),  -- R-SIG-080
  UNIQUE NULLS NOT DISTINCT (object_sha256, part, subject_sha256, subject_name, publisher)  -- one row per statement it is held to (Q-SIG-457)
);
CREATE INDEX signatures_subject ON signatures (subject_sha256);
CREATE INDEX signatures_due     ON signatures (priority, not_before) WHERE due;
CREATE INDEX signatures_keys    ON signatures USING gin (key_ids);
CREATE INDEX signatures_invalid ON signatures (checked_at) WHERE state = 'invalid';
```

- The store `internal/signatures/store` is the one door to the tables; the commit hook's insert, the job's write and the trust step go
  through it, with the events of R-SIG-039. Built: the commit hook's and the fill hook's record, and the reads and writes the job and the
  API will use ([developer/signatures.md](../developer/signatures.md)).
- **States of the integrity check:**

  | State | Meaning | Shown as (R-SIG-009) |
  |---|---|---|
  | `pending` | detected, not checked yet, or its subject is not stored yet (`reason` `subject_missing`) | no icon; "Not checked yet" |
  | `valid` | the signature matches its subject; the trust step decides the rest | by the trust step |
  | `no_key` | the signature carries no key (OpenPGP, `npm-registry`, `public-key`, `apk-rsa`, and a Sigstore bundle or an older cosign signature made with a key and no certificate) and no anchor or announced key with the signer's ID is known; the signature cannot be matched with the content yet | "Signed · signer not trusted" |
  | `invalid` | the signature does not match its subject, or a part the scheme requires is broken (a digest mismatch, a payload that names another digest, a certificate chain that does not sign the signature, a log entry that does not verify) | "Invalid signature" |
  | `unsupported` | a scheme, an algorithm, a kind of key or a version Quader does not read ([Q-SIG-8751](#q-sig-8751--a-key-quader-does-not-read-is-named-not-called-weak)), an OpenPGP signature with a critical notation ([Q-SIG-1250](#q-sig-1250--an-openpgp-signature-with-a-critical-notation-is-not-read)), a signature that leaves files of the artifact out (`content_uncovered`, an R package's hidden ones, [formats/cran.md](formats/cran.md#q-cran-5270--a-signature-that-leaves-files-of-the-package-out-is-not-verified-and-says-which) Q-CRAN-5270), or a key or a hash algorithm too weak to trust (`weak_algorithm`, the rule of R-SIG-013; an apk package's `RSA` signature over SHA-1 is read, [Q-SIG-512](#q-sig-512--an-apk-packages-signature-is-checked-over-its-control-member-with-the-data-held-to-its-datahash)) | no icon; "Scheme not supported", for `content_uncovered` "Not verified: files without a signature", and for `weak_algorithm` "Weak signature algorithm" ([Q-SIG-542](#q-sig-542--a-weak-algorithm-is-said-in-its-own-words-and-the-gates-sentence-names-it-as-a-cause)) |
  | `malformed` | the object does not parse within the bounds of R-SIG-013 | no icon; "Signature could not be read" |
  | `failed` | the check could not run `max_attempts` times (the object store, a subject that went) | no icon; "Could not be checked" |

- **The verdict follows the bytes.** Every repository that holds the subject and an attachment of the signature (R-SIG-004) shows the same
  integrity verdict; a re-check changes it for all of them at once.
- **Orphans.** The job removes a signature whose last attachment went, and a signature object whose last signature went (R-SIG-011).
- **The evidence** of a check (`signatures.evidence`, at most 512 KiB) holds what the trust step judges the signature by without reading
  content ([Q-SIG-109](#q-sig-109--the-trust-step-judges-the-evidence-the-check-stored)); mixed integrity verdicts of anchor keys, the
  epoch and narrowing writes follow [Q-SIG-110](#q-sig-110--what-the-store-decides-of-mixed-verdicts-epochs-and-narrowing-writes).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_003_…`, about 2 s, bytes): one Notation signature pushed with the same `subject` to
  `docker-local` and to a second repository makes one row of `signature_objects`, one row of `signatures`, two attachments and one
  check; deleting the image in both removes the three.

### R-SIG-004 · Attachments: where a signature reaches a subject in a repository
Priority: **P1** · Covers: quader-only

A signature is shown and served only where it is attached
([Q-SIG-21](#q-sig-21--a-signature-is-stored-once-per-object-and-subject-reached-per-repository-and-trusted-per-scope)): a signature
pushed to repository A says nothing about the same bytes in repository B, whose readers may not read A and whose clients cannot fetch
it there.

```sql
CREATE TABLE signature_attachments (
  repo_id       bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  signature_id  bigint NOT NULL REFERENCES signatures (id) ON DELETE CASCADE,
  location      text   NOT NULL CHECK (length(location) BETWEEN 1 AND 2048),  -- the item path of the original, or path#pointer in a document
  item_id       bigint NULL REFERENCES items (id) ON DELETE CASCADE,         -- the item that carries the original, when one does
  source        text   NOT NULL CHECK (source IN ('referrer', 'referrers_tag', 'cosign_tag', 'index_entry', 'document', 'embedded',
                                                    'sibling', 'release', 'upload')),
  name          text   NULL CHECK (length(name) <= 255),                     -- the package or image name the attachment is under
  created_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, signature_id, location)
);
CREATE INDEX signature_attachments_item ON signature_attachments (item_id) WHERE item_id IS NOT NULL;
CREATE INDEX signature_attachments_repo_name ON signature_attachments (repo_id, name);
```

- **An attachment follows its carrier.** When the item that carries the original goes (a delete, the trash, an eviction of a remote's
  cache), its attachment goes with it (`ON DELETE CASCADE` of `item_id`; the trash keeps the item row and so the attachment, as R-OCI-018
  keeps the format's rows); a format's cascade removes the carriers of a subject it removes (R-SIG-025). An attachment whose carrier is
  in the trash counts nowhere until the restore: the readers of a file's and a version's signatures, of the trust, the gate, the findings
  and the holders of an object skip it ([storage.md](storage.md) Q-STOR-779).
- **A copy takes its items' attachments along** ([storage.md](storage.md) R-STOR-019,
  [Q-STOR-764](storage.md#q-stor-764--a-copy-takes-the-signatures-of-its-items-along)): each attachment of a copied source item is
  recorded on the target item linked to the same blob, at the target's path and under the target's package name, in the copy's
  transaction; the signature and its check's verdict are the content's and stay. A checked signature that reaches the target's repository
  for the first time loses its installation trust row, and the job `signature-trust` is woken to compute it again (R-SIG-008). Quader's own
  receipt stays behind (R-SIG-053).
- **Embedded signatures** (NuGet's `.signature.p7s`) are part of the subject's bytes: every repository that commits the blob gets an
  attachment with `source` `embedded` at the commit, without a new read when the signature row exists.
- **A document's signatures** (npm's `dist.signatures`, Ansible's `signatures[]` of a remote) are attached to the repository whose stored
  document carries them; a fill that replaces the document replaces its attachments in the fill's transaction.
- **A batch replaces the attachments of its own sources only**
  ([Q-SIG-217](#q-sig-217--a-batch-replaces-the-attachments-of-its-own-sources-only)). A format's detector (a commit, a fill, discovery)
  speaks for every source a detector names: `referrer`, `referrers_tag`, `cosign_tag`, `index_entry`, `document`, `embedded`, `sibling`,
  `release`. `upload` is a signature a client posts through the management API for a stored version (Ansible's, R-SIG-031), which no
  detector names; its batch speaks for `upload`. `issued` (stage 2, R-SIG-054) is written and removed by the job `signing` through
  statements of its own, and no batch speaks for it. An attachment another writer recorded at the same item stays when the item's own batch
  carries nothing: the measurement's defect 3, where discovery's empty batch of an Ansible archive removed the signature posted for it.
  npm's provenance bundle of a publish is stored beside its tarball and attached `sibling`, the signature file its gate judges it as.
- What a reader sees of a subject is the attachments of the repositories it may read: the addressed repository and, for a virtual
  repository, every member the caller may read the subject through, whether or not that member holds it (R-SIG-027,
  [Q-SIG-500](#q-sig-500--a-virtual-repository-reads-the-attachments-of-every-member-the-caller-reads)).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_004_…`, about 2 s, bytes): the same image digest in `docker-local` and in a second local
  repository, signed only in `docker-local`: the version of the second repository shows no signature and its referrers answer is empty;
  the signed one shows it. The same `.nupkg` bytes pushed to two NuGet repositories show the embedded signature in both after one check.
- Unit (`internal/formathost`, `TestR_SIG_004_ADetectorsBatchSpeaksForTheDetectorsSourcesOnly`, milliseconds): the batch of an item without
  candidates speaks for the eight sources a detector names and not for `upload`. Integration (area `ansiblelocal`,
  `TestR_SIG_031_ASignaturePostedForALocalVersionIsServed`, about 0.1 s more, rows): the worker's discovery run in process over the archive
  after a signature was posted for it, and then the removal of what has no attachment, leave the signature's attachment, row and object.
  Built.

### R-SIG-005 · The read: what is taken from a signature
Priority: **P1** · Covers: quader-only

The read fills `signer`, `key_ids`, the times and, for a keyless scheme, `signed_digest`. Every value is the signature's claim until the
integrity check and the trust step confirm it; the screens say which (R-SIG-035).

| Scheme | Read |
|---|---|
| `sigstore-bundle` | the bundle's media type and version; the leaf certificate's subject alternative names (the identity: a URI or an e-mail), the OIDC issuer and every Fulcio extension it carries (for a CI job: the build signer URI, the source repository and its digest and ref, the build trigger, the run invocation URI; [Fulcio's OID registry](https://github.com/sigstore/fulcio/blob/main/docs/oid-info.md)); the chain to its root; the transparency-log entries (log ID, index, integrated time, the inclusion promise or proof); the RFC 3161 timestamps; for a DSSE envelope the payload type, the statement's predicate type and its subjects; a bundle signed with a public key and no certificate: the key's hint |
| `cosign-legacy` | per layer of a `sha256-<hex>.sig` manifest: the simple-signing payload (`critical.image.docker-manifest-digest`, `critical.type`, `optional`), the annotations `dev.cosignproject.cosign/signature` (base64), `dev.sigstore.cosign/certificate`, `dev.sigstore.cosign/chain` (PEM), `dev.sigstore.cosign/bundle` (the log entry with its signed entry timestamp), `dev.sigstore.cosign/rfc3161timestamp`; for an `.att` layer the DSSE envelope as for a bundle (names verified 2026-11-21 in cosign's `pkg/oci/static/signature.go`, `pkg/types/media.go` and `specs/SIGNATURE_SPEC.md`) |
| `notation-jws`, `notation-cose` | the signing scheme (`notary.x509`, `notary.x509.signingAuthority`), the signed attributes (signing time, expiry, the signing agent), the chain, the timestamp countersignature, the payload's target descriptor |
| `nuget-cms` | the commitment type (author: proof of origin; repository: proof of receipt), the signer's chain, the signing time, the hash algorithm of the signature content, for a repository signature its service index URL and package owners, the RFC 3161 timestamp token, each countersignature as a signature of its own (`part` 1, 2, …) |
| `openpgp` | per signature packet: the version, the issuer fingerprint or key ID, the creation time, the hash and public-key algorithms, the hashed subpackets; the user ID and the key's validity once a key is known |
| `npm-registry` | the `keyid` and the signature; the message `<name>@<version>:<integrity>` the version names |
| `public-key` | the signature and the algorithm; the key's hint where the format gives one |
| `pep740` | as `sigstore-bundle`, from the bundle of version 0.3 its attestation object is converted into (R-SIG-080); the publisher statement the format keeps beside it, as `signer.publisher` |
| `gem-x509` | the specification's `cert_chain` (PEM, root first), the signer its last certificate: its subject, its key's SHA-256 and algorithm; the signature of `data.tar.gz` and its committed digest as `signed_digest`; a chain that does not sign itself or a signer's certificate not valid at the receipt as details, not judged ([formats/rubygems.md](formats/rubygems.md) H-4233) |
| `openvsx-ed25519` | the 64 bytes of the `.sigzip`'s `.signature.sig`; once a key verifies it, the key's SHA-256, its algorithm Ed25519 and its ID of Open VSX (the last segment of `api/-/public-key/<id>`), else the key's SHA-256; no `signed_digest`, as pure Ed25519 hashes the whole `.vsix` with the key ([formats/vsx.md](formats/vsx.md) Q-VSX-66) |

- `key_ids` holds every identifier a trust anchor or a block can match: the SHA-256 fingerprint of each certificate of the chain, the issuer
  and serial of the leaf (`<issuer DN>|<serial>`), an OpenPGP fingerprint and key ID, an npm `keyid`, the SHA-256 of a raw public key.
- The read keeps at most the bounds of R-SIG-013; what lies beyond them is cut and the cut is recorded in `signer.cut`.
- The text is the object's, read before anything is verified. What the row cannot hold is `malformed` (R-SIG-013); bytes that are no UTF-8
  in a key identifier, the issuer of an old certificate, become U+FFFD and refuse nothing: the certificate's SHA-256 names it exactly.
- cosign's older layout is read by converting each layer and its annotations into a Sigstore bundle of version 0.1, which allows an
  inclusion promise without a proof, so that one verifier checks both layouts and an identity anchor judges both
  ([Q-SIG-113](#q-sig-113--cosigns-older-layout-is-converted-to-a-bundle-of-version-01)); a log entry of a kind sigstore-go does not parse
  inside a cosign annotation (the `intoto` 0.0.1 entries of old attestations) is dropped with a note and proves no time.
- `signer` is the JSON of `signatures.Signer` ([signer.go](../../internal/signatures/signer.go)); its CI member holds every Fulcio extension
  of a CI job (1.1 to 1.22; the deprecated 1.2, 1.3, 1.5 and 1.6 fill their successors' members when those are absent).

Acceptance criteria:

- Unit (`internal/signatures/scheme/…`, under a second each, signatures made by the test, R-SIG-042): for each scheme the fields of the
  table are read from a signature of each of the three ways of the owner's CI that the scheme supports, and a certificate's Fulcio
  extensions of a GitLab job (issuer, project path, ref, pipeline) are read into `signer`.

### R-SIG-006 · The integrity check of each scheme
Priority: **P1** · Covers: quader-only

The integrity check runs in the worker with libraries in process (R-SIG-014), once per signature row, and writes `state` and `reason`:

| Scheme | The signature matches its subject when | Content read |
|---|---|---|
| `sigstore-bundle` | the bundle's signature verifies with its leaf certificate (or its public key) over the subject's digest or the DSSE payload, with the hash its signer used ([Q-SIG-8750](#q-sig-8750--a-sigstore-signature-is-verified-with-the-hash-its-signer-used)) and an RSA key of any size within R-SIG-013 ([Q-SIG-14380](#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known)), the payload's subject digest equals the subject, and every log entry and timestamp the bundle carries verifies against the trust root of an anchor's scope that knows its log or authority (a bundle whose log or authority no trust root knows is `valid` with `time_proof` unset) | none: the digest is the blob's SHA-256 or SHA-512 ([storage.md](storage.md) R-STOR-002); the subject once, up to `signatures.max_content_size`, for a message signature that names its SHA-384 |
| `cosign-legacy` | the payload names the subject's digest, the signature verifies over the payload with the annotated certificate (or the anchor's public key), with the hash its signer used and the same keys (Q-SIG-8750, Q-SIG-14380), the annotated chain signs the certificate, and the annotated log entry's signed timestamp verifies against a trust root of the scope | the payload layer (kilobytes) |
| `notation-jws`, `notation-cose` | notation-core-go verifies the envelope with its leaf certificate, the chain signs the leaf, the payload's descriptor names the subject's digest and size | none |
| `nuget-cms` | the CMS signature verifies with its signer's certificate over the signature content, the signed attributes the commitment type requires are there ([NuGet's technical details](https://github.com/NuGet/Home/wiki/Package-Signatures-Technical-Details)), and the content's hash equals the hash of the package's unsigned bytes: the package without the `.signature.p7s` entry's local header, data and central directory record, with the offsets of the later entries and of the central directory as they were before the signature was added; a countersignature verifies over the primary signature's value; the content's declared type is id-data and the signed content-type attribute names it ([Q-SIG-1252](#q-sig-1252--a-nuget-signatures-content-type-is-id-data-and-its-attribute-says-so)) | the package once, streamed, under the format's size limits |
| `openpgp` | the signature verifies with a known key (R-SIG-008) over the content followed by the packet's trailer; a packet of version 4 or 6, or of version 3 by a version 4 RSA key whose key ID it names, its trailer the type and creation time it hashes, checked under the rules of version 4 ([formats/rpm.md](formats/rpm.md#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key) Q-RPM-89); a packet with a critical notation is `unsupported`, `version_unsupported` ([Q-SIG-1250](#q-sig-1250--an-openpgp-signature-with-a-critical-notation-is-not-read)); the signed text of an inline signature is the message the object itself is, with nothing before or after it, else `malformed` ([Q-SIG-1251](#q-sig-1251--the-signed-text-of-an-inline-signature-is-the-message-the-object-itself-is)) | the content once (a Debian release document, an Ansible `MANIFEST.json` with the chain to every file of the archive, a generic file, an RPM package's header, an R package's `SHA256` with every other file held to it, its hidden files named as uncovered) |
| `npm-registry` | the ECDSA signature verifies with a known key over `<name>@<version>:<integrity>` (`crypto.createVerify('SHA256')` in npm's pacote, read 2026-11-21) | none |
| `public-key` | the signature verifies with a known key over the subject's digest | none |
| `apk-rsa` | the RSA PKCS #1 v1.5 signature of the member `.SIGN.<type>.<key>` verifies with a known RSA key over the hash its type names (`RSA` SHA-1, `RSA256` SHA-256, `RSA512` SHA-512; `DSA` is `unsupported`, `scheme_unknown`) of the package's compressed control member, and the data member's SHA-256 equals the control member's `datahash` (else `invalid`, `digest_mismatch`); the key name of the member is a hint, every known RSA key is tried ([Q-SIG-512](#q-sig-512--an-apk-packages-signature-is-checked-over-its-control-member-with-the-data-held-to-its-datahash)) | the package once |
| `gem-x509` | every `<entry>.sig` of the `.gem` verifies with the signer's RSA or ECDSA key over the SHA-256 of the SHA-256 of its entry (RubyGems signs the entry's digest [V-run]), `metadata.gz` and `data.tar.gz` are signed (else `malformed`), and each entry's digest equals `checksums.yaml.gz`'s (else `invalid`, `digest_mismatch`); a gem whose every signature the key made, one of them over SHA-1 as RubyGems before 2.7 signed, is `unsupported`, `weak_algorithm` ([formats/rubygems.md](formats/rubygems.md) Q-GEMS-68); an Ed25519 signer is `unsupported`, `version_unsupported`; trust by a public-key anchor of the signer's key, since no CA anchor knows a RubyGems certificate ([Q-SIG-117](#q-sig-117--a-ca-anchors-leaf-carries-codesigning-explicitly), [formats/rubygems.md](formats/rubygems.md) Q-GEMS-27) | the `.gem` once, under the format's size limits |
| `openvsx-ed25519` | the Ed25519 signature (RFC 8032, not pre-hashed) of the `.sigzip`'s `.signature.sig` verifies with a known Ed25519 key over the whole `.vsix`, every key tried while the `.vsix` streams once; no key verifies it: `no_key`, as `public-key`'s; a signature of 64 bytes whose S is not canonical: `invalid`, `signature_mismatch`; a `.sigzip` that does not read or holds no signature of 64 bytes: `malformed` ([formats/vsx.md](formats/vsx.md) Q-VSX-66) | the `.vsix` once, under `signatures.max_content_size` |
| `pep740` | as `sigstore-bundle` for the converted bundle; the statement is an in-toto v1 statement of the predicate `https://docs.pypi.org/attestations/publish/v1` or SLSA provenance v1 with one subject, whose SHA-256 is the subject's and whose name is the `subject_name`, compared as the format parses its file names; the certificate carries what a publisher statement requires (R-SIG-080) | none |

- **Known keys of a keyless scheme** (`openpgp`, `npm-registry`, `public-key`, `apk-rsa`, `openvsx-ed25519`): the keys of the anchors of any scope, and, for the
  integrity check alone, a key the upstream itself announces (npm's `-/npm/v1/keys` of a remote, a Galaxy signing service's key, Debian's
  `deb.upstreamKeys`, R-SIG-030, the keys a Terraform remote's stored download answer names, Q-SIG-499, an RPM remote's `rpm.upstreamKeys`
  and an apk remote's `apk.upstreamKeys`, [Q-SIG-515](#q-sig-515--an-rpm-or-apk-remotes-upstream-keys-check-its-packages-signatures-and-are-no-anchor),
  a VS Code extension remote's `vsx.upstreamKeys` and the key it stored for the version, [formats/vsx.md](formats/vsx.md) Q-VSX-66 and
  Q-VSX-9660),
  each only for the signatures that remote attaches. A key that only the upstream announces makes the signature `valid` and leaves it untrusted
  ([Q-SIG-24](#q-sig-24--a-signature-without-a-key-or-with-a-blocked-signer-reads-signed--signer-not-trusted)).
- **The committed digest is kept** ([Q-SIG-23](#q-sig-23--a-keyless-scheme-keeps-the-digest-its-signature-commits-to)). For a keyless
  scheme the read computes the digest the signature commits to (for OpenPGP the hash of the content and the packet's trailer, for npm the
  hash of the message, for `apk-rsa` the hash of the control member) and stores it in `signed_digest`; an anchor added later checks the signature against it without reading the
  content again. An Ed25519 signature of the Sigstore family is over the bytes: the evidence holds them, in the bundle's envelope or as the
  payload of cosign's older layout (Q-SIG-14380). A `no_key` signature becomes `valid` or `invalid` by the trust job (R-SIG-012). `openvsx-ed25519` keeps none: pure
  Ed25519 hashes the whole `.vsix` with the key, so its `no_key` stays until the signature is checked again, which a key the remote
  stores later starts ([formats/vsx.md](formats/vsx.md) Q-VSX-70, H-4580).
- **Closed reasons:** `digest_mismatch`, `subject_mismatch` (a payload, a target descriptor or an attestation's subject names other
  content), `signature_mismatch`, `chain_broken`, `log_entry_invalid`, `timestamp_invalid`, `attribute_missing`, `weak_algorithm`,
  `scheme_unknown`, `version_unsupported`, `limits_exceeded`, `subject_missing`, `content_unreadable`, `content_uncovered` (the signature
  holds, and the artifact has files it does not cover), `publisher_mismatch` (the
  certificate does not name the publisher its statement names) and `publisher_unknown` (a statement of a kind Quader does not hold a
  certificate to, `unsupported`) of R-SIG-080.
- An `invalid` verdict records `signature.invalid` once per signature and counts in `quader_signatures_invalid` (R-SIG-039).
- **The first step that fails decides** ([Q-SIG-112](#q-sig-112--the-first-step-of-the-check-that-fails-decides)): the object is found and
  parsed within the bounds; the read; a weak algorithm or a key Quader does not read; the subject or the digest; the chain; the signature; the log entries and
  timestamps; the publisher statement (R-SIG-080). A gem's signature tells its hash only once it verified, so a weak one is known at the
  signature's step and not before: a changed gem signed over SHA-1 is `invalid`, a genuine one `weak_algorithm` (Q-GEMS-68). An OpenPGP
  signature whose committed digest does not begin with the packet's hash tag is `invalid` (`digest_mismatch`) without any key; a
  `public-key` signature names no key, so a file replaced under it stays `no_key` (no known key verifies it) rather than `invalid`
  ([Q-SIG-115](#q-sig-115--what-a-keyless-check-can-tell-without-a-key)); an Ed25519 raw signature signs the message, not a digest, so a
  `no_key` one is not decided later from the stored digest.
- **Every NuGet part checks the primary signature and the package**
  ([Q-SIG-116](#q-sig-116--every-nuget-part-checks-the-primary-signature-and-the-package)): a countersignature vouches only for a primary
  signature that covers the bytes stored.

Acceptance criteria:

- Unit (`internal/signatures/scheme/…`, milliseconds each, bytes made by the test): each scheme answers `valid` for its signature, and
  `invalid` with the reason of the table for a flipped byte of the content (`public-key`: `no_key`, Q-SIG-115), of the signature and of the
  payload's digest; NuGet's
  unsigned-package hash of a signed package built by the test equals the hash of the package before it was signed, with the signature
  entry first, in the middle and last; an OpenPGP signature checked with a key added later against the stored digest equals the check
  over the content.
- Unit (`internal/signatures/scheme/openpgp`, `TestR_SIG_006_AVersion3SignatureIsReadAsAVersion4One`, 0.02 s, packages of a few hundred
  bytes and one CentOS Stream 9 header signature of 536 bytes): a version 3 RSA header signature is `valid` with its key, its stored digest
  verifies with a key added later, a changed payload is `digest_mismatch`, MD5 `weak_algorithm`, DSA `version_unsupported`; CentOS
  Stream 9's packet verifies with the preset's key.
- Unit (`internal/signatures/scheme/sigstore`, `rawkey/pki` and `trust`, 0.6 s together, bytes and keys made by the test): the table of
  Q-SIG-8750 for ECDSA P-256, P-384 and P-521, RSA and Ed25519, by certificate, by a named key and by a key no hint names; the log entry
  of a P-384 signature over each of its hashes; an envelope over SHA-384 that is `no_key` until its key is an anchor's; the keys of
  Q-SIG-8751 with their reason and detail; an RSA key of 2500 bits by certificate and by key, with its log entry, and one above the
  bound that verifies nothing (Q-SIG-14380).

### R-SIG-007 · Time: what proves when a signature was made
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-7](#q-sig-7--time-expiry-and-revocation)): a signature is valid if it was valid when it was made; a timestamp
or a log entry proves that time; otherwise the moment Quader received the signature counts; no CRL and no OCSP; a certificate expired
since is information in the details.

- **The time of a signature** is `proven_at` when a proof verified, else `received_at`. `claimed_at` (a signing-time attribute, an
  OpenPGP creation time) is shown and never proves anything.
- **Proofs per scheme:**

  | Scheme | Proof |
  |---|---|
  | `sigstore-bundle`, `cosign-legacy`, `pep740` | a log entry's integrated time with a verified inclusion promise or proof against a log key of the scope's trust root; an RFC 3161 timestamp by an authority of that trust root |
  | `notation-jws`, `notation-cose`, `nuget-cms` | an RFC 3161 timestamp whose authority's chain ends in a CA anchor with the use `timestamping` (R-SIG-015) |
  | `openpgp`, `npm-registry`, `public-key`, `apk-rsa`, `gem-x509` | none: Quader's receipt |

  A proof that does not verify, or whose authority no anchor of the scope knows, is no proof
  ([Q-SIG-41](#q-sig-41--a-time-proof-counts-only-from-a-log-or-an-authority-the-scope-trusts)): the time falls back to the receipt and
  the details say why ("timestamp by an authority no trust anchor knows").
- **`received_at`** is the earlier of the signature object's first receipt (`signature_objects.first_seen_at`) and the subject's first
  commit in the installation; a remote's signature is received when Quader first fetched it.
- **Valid at its time:** a certificate's validity window holds the time; an OpenPGP key was created before and had not expired at the
  time; an npm key's `expires` lies after it (pacote compares it with the version's publish time; Quader with the time of this
  requirement). A certificate or key that expired since is a fact of the details ("certificate expired on …"), not a verdict.
- **The end date a signer signed is a verdict** ([Q-SIG-28240](#q-sig-28240--a-signature-past-the-end-date-its-signer-set-is-judged-when-it-is-read)):
  Notation signs an optional expiry with the signature. From that second on the signature reads `expired` (R-SIG-008) in every scope,
  whatever proves when it was made and whichever anchor knows the signer; the details show the date as **Valid until**. Quader judges it
  when it reads the signature, so no job has to run. No other scheme signs such a date; an end date outside the years 0 to 9999 is kept as
  the nearest one a stored time can hold.
- **A proof of the time is not every proof a trust root asks for:** a root that lists a log knows no signature without an entry of it,
  whatever timestamp the bundle carries ([Q-SIG-620](#q-sig-620--the-trust-root-says-what-a-sigstore-bundle-must-prove)).
- **What a trust root knows** ([Q-SIG-114](#q-sig-114--a-trust-root-knows-a-log-by-its-key-id-and-an-authority-by-its-key)): a log by its
  key ID, a timestamp authority by its key (a token whose authority's leaf key, or a certificate its chain issued, verifies it). A token
  that only names an authority proves nothing and invalidates nothing. `proven_at` is the earliest time a root verified; `claimed_at` also
  holds the earliest integrated time or timestamp no root verified.
- **The integrity check judges the proofs against every trust root** (the public one and every Sigstore identity anchor's own) and every
  CA anchor of the use `timestamping` of any scope, and stores the time it found; the trust step decides a scope's verdict at the time a
  proof of that scope verifies ([Q-SIG-118](#q-sig-118--the-time-of-a-signature-in-a-scope)), and the rows keep no time of their own.
- **No revocation lists** ([Q-SIG-7](#q-sig-7--time-expiry-and-revocation)): Quader asks no CRL and no OCSP responder; an administrator
  blocks a signer instead (R-SIG-020, [H-1168](../security/artifact-signatures.md#h-1168--a-revoked-certificate-stays-verified-until-an-administrator-blocks-its-signer)).

Acceptance criteria:

- Unit (`internal/signatures/trust`, milliseconds): a Sigstore bundle whose ten-minute certificate expired long ago is valid at its log
  time; a Notation signature with a timestamp by an authority under a `timestamping` anchor is valid at the stamped time after its
  certificate expired, and the same without the anchor falls back to the receipt and is not valid; an OpenPGP signature received after its
  key expired is not valid.
- Unit (`internal/signatures/scheme/notation`, `TestR_SIG_007_TheSignedEndDateIsKept`, milliseconds): the read carries the end date the
  signer signed, one of the year 12000 as the last a stored time holds, and none for a signature without one.
- Integration (area `signatures`, a subtest of `TestR_SIG_064_TheGateAtTheServePointOfFiles`, under a second): a signature an anchor knows
  passes the gate until its end date; past it the same row reads `expired`, the badge `untrusted`, and the download is refused.
- Unit (`internal/signatures/scheme/sigstore`, `TestR_SIG_007_ARealEntryOfTheNewerLogByAP384KeyProvesItsTime`, 0.05 s, 43 KB): three genuine
  bundles of Sigstore's conformance suite, signed by a key on P-384 with an entry of the newer transparency log, are `valid` at their
  timestamp and their identity is known; one whose proof is changed is `invalid`.

### R-SIG-008 · The trust step and its scopes
Priority: **P1** · Covers: quader-only

A `valid` signature (and a `no_key` one, which the trust step may make `valid` with an anchor's key) is judged against each scope that
reaches it ([Q-SIG-26](#q-sig-26--the-scope-is-the-project-of-the-addressed-repository)):

```sql
CREATE TABLE signature_trust (
  signature_id  bigint  NOT NULL REFERENCES signatures (id) ON DELETE CASCADE,
  project_id    uuid    NULL REFERENCES project (id) ON DELETE CASCADE,    -- NULL: the installation's scope
  state         text    NOT NULL CHECK (state IN ('public', 'internal', 'untrusted', 'blocked')),
  anchor_ids    bigint[] NOT NULL DEFAULT '{}',   -- every anchor that knows the signer (a gate of stage 3 asks for a set, R-SIG-043)
  block_id      bigint  NULL,
  anchor_epoch  bigint  NOT NULL,                 -- the anchor epoch it was computed under (R-SIG-012)
  computed_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE NULLS NOT DISTINCT (signature_id, project_id)
);
```

- **Scopes.** The installation's scope holds the shipped anchors that are switched on, the anchors of the Helm values and the
  administrator's (R-SIG-016). A project's scope holds those and the project's own anchors, while the switch of R-SIG-019 is on. A
  project's row exists only for a project that has anchors of its own and reaches the signature: an attachment in one of its repositories
  or in a repository of `upstream` that one of its virtual repositories lists; every other reader is served the installation's row.
- **Which scope a request uses:** the project of the addressed repository; through a virtual repository its project's scope judges what
  every member serves (Q-SIG-26). A repository of `upstream` addressed directly is judged in the installation's scope.
- **An anchor knows a signer** by its kind (R-SIG-015): a CA anchor when the signature's chain builds to one of its certificates at the
  signature's time with the extended key use `codeSigning` (Go's `crypto/x509` with the anchor's certificates as roots and the stored
  chain as intermediates), and the subject restriction, when set, matches the leaf; an OpenPGP or public-key anchor when its key verifies
  the signature against the stored digest (an Ed25519 key a Sigstore signature against the stored bytes, Q-SIG-14380); a Sigstore identity when the bundle verified against the anchor's trust root and the leaf's
  issuer and identity match its issuer and pattern. The root says what the bundle must prove: a log entry where it lists a log, a
  certificate timestamp where it lists a certificate transparency log ([Q-SIG-620](#q-sig-620--the-trust-root-says-what-a-sigstore-bundle-must-prove)).
- **States:**

  | State | When | Shown as |
  |---|---|---|
  | `public` | a shipped anchor knows the signer (R-SIG-017) | **Verified · public** |
  | `internal` | an anchor of the Helm values, of the administrator or of the project knows it | **Verified · internal** |
  | `untrusted` | no anchor of the scope knows it, or the signature is `no_key` | **Signed · signer not trusted** |
  | `blocked` | a block of R-SIG-020 matches one of its `key_ids` or its identity, whatever anchors know it | **Signed · signer blocked**, the details say "blocked by an administrator" (Q-SIG-24) |
  | `expired` | a `valid` signature is past the end date its signer set (R-SIG-007), whatever anchors know it; a block goes first | **Signed · expired** |

  `expired` is never stored: the row keeps what the anchors say, and the read adds the date (Q-SIG-28240).

  When shipped and own anchors both know a signer, `internal` wins: the installation's own statement is the more specific one (Q-SIG-25).
- **A CA anchor's leaf carries `codeSigning` explicitly** ([Q-SIG-117](#q-sig-117--a-ca-anchors-leaf-carries-codesigning-explicitly)): Go's
  `crypto/x509` alone would accept a leaf without extended key use. A subject attribute of the restriction matches when it equals any one
  of the leaf's values.
- **A block** matches the key IDs of the signature and the keys of the anchors that verified it; a fingerprint or key ID in hexadecimal
  matches whatever its case, npm's keyid exactly; a `no_key` signature can be blocked too
  ([Q-SIG-119](#q-sig-119--what-a-block-matches)).
- **Measured:** a judgement of a CA anchor with a chain of three certificates takes about 0.19 ms, of an OpenPGP anchor with its
  certificate's parse about 0.10 ms (one run on the development machine).
- **Anchors never repair the bytes.** An `invalid`, `unsupported`, `malformed`, `pending` or `failed` signature has no trust row and is
  shown by its integrity state.

Acceptance criteria:

- Unit (`internal/signatures/trust`, milliseconds, the three ways of R-SIG-042): a Notation signature of the private CA is `internal`
  under a CA anchor of its root and `untrusted` without it; with a subject restriction `O=Example GmbH` a leaf of another organisation of
  the same CA is `untrusted`; a certificate without `codeSigning` under the anchor is `untrusted`; a bundle of the private Sigstore is
  `internal` under an identity anchor of its issuer and pattern, `untrusted` for another pattern and for the public trust root; an
  OpenPGP signature of the release key is `internal` under an OpenPGP anchor of the key; a bundle of the public Sigstore is `public`
  under the shipped anchor.
- Integration (area `signatures`, `TestR_SIG_008_…`, about 3 s): with the switch on, a project anchor of the Owner of `web` makes an image
  of `docker-local` `internal` for `web` and `untrusted` through a repository of another project that holds the same bytes and
  signature; an image of `upstream/docker-hub` read through `web/docker-all` is judged in `web`'s scope and read directly in the
  installation's.

### R-SIG-009 · The state of an artifact: the badge and the four states without one
Priority: **P1** · Covers: quader-only

The owner's readings and decision ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r3, [Q-SIG-1](#q-sig-1--what-the-icon-stands-for)):
four visible states, and the icon stands for what proves the publisher's origin.

- **What counts for the badge:** the signatures of the roles `publisher` and `provenance` attached where the reader reads the artifact
  (R-SIG-004). A `registry` signature is shown in the details as **Origin confirmed by registry** and never carries the icon; an
  `attestation` is listed in the details and never carries it either.
- **The rule** ([Q-SIG-25](#q-sig-25--an-artifacts-state-is-the-best-of-its-signatures-and-an-invalid-one-alone-shows-invalid)), in this
  order, over the counting signatures in the reader's scope:
  1. one `internal`: **Verified · internal**;
  2. one `public`: **Verified · public**;
  3. one `untrusted`, `blocked` or `expired`: **Signed**, with the reason beside it
     ([Q-SIG-8370](#q-sig-8370--every-answer-with-the-badges-state-says-why-it-is-untrusted)):
     **expired** where every one of them is `expired`, **signer blocked** where every one is `blocked` or `expired`, else **signer not trusted**;
  4. one `invalid`: **Invalid signature**;
  5. otherwise no icon, and the details say which: **Not checked yet** (`pending`), **Could not be checked** (`failed`,
     [Q-SIG-36110](#q-sig-36110--a-check-that-failed-is-a-state-of-its-own-without-a-badge)), **Scheme not supported** (`unsupported`,
     `malformed`), **Weak signature algorithm** in its place where every publisher's and provenance signature of these two states has the
     reason `weak_algorithm`
     ([Q-SIG-542](#q-sig-542--a-weak-algorithm-is-said-in-its-own-words-and-the-gates-sentence-names-it-as-a-cause)), **Not verified: files
     without a signature** where every one has `content_uncovered`, or **No signature**
     with the schemes the format knows ("Signatures this format knows: Notation, cosign.") or "This format has no signatures of the
     publisher.", each kind in the reader's language
     ([Q-SIG-464](#q-sig-464--a-kinds-name-is-worded-by-the-screen-keyed-by-the-descriptors-english-name)). Where the details list a
     registry's signature, this installation's own or a receipt, the state reads **No signature of the publisher**
     ([Q-SIG-235](#q-sig-235--no-badge-beside-listed-signatures-reads-no-signature-of-the-publisher)); a file's fact **Signature** reads it
     for every file of the state `none` whose details list no registry's signature
     ([Q-SIG-530](#q-sig-530--a-registrys-signature-alone-never-reads-as-no-signature-above-it)), and for one that lists it, what its check
     found and whose it is: **Registry signature verified** "from Open VSX, not from the publisher"
     ([Q-UI-2582](api-and-ui.md#q-ui-2582--a-files-fact-names-a-registrys-signature-by-its-check-and-whose-it-is)). The signature's entry in
     the details carries the same mark, and the trust's badge only where an anchor knows its signer or an administrator blocked it
     ([Q-UI-2590](api-and-ui.md#q-ui-2590--a-registrys-signature-says-at-its-own-entry-what-its-check-found)).
- An invalid signature beside a better one does not change the badge; it is listed in the details with its reason, records its event and
  stands on the page Signatures under Security audit (R-SIG-038): it alarms and blocks nothing.
- **Debian.** A package carries no badge; its details say "apt checks the signature of this repository's index, not of the package" and
  which release signed the index that names it (R-SIG-030).

Acceptance criteria:

- Unit (`internal/signatures`, milliseconds): the rule as a table of signature sets (empty; one pending; one unsupported; one invalid; one
  invalid and one public; one public and one internal; one registry only; one blocked) to the badge and the details' words.

### R-SIG-010 · The origin of an upload
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-12](#q-sig-12--quader-signs-in-a-publishers-name)): Quader does not sign in a publisher's name; it records who
uploaded, for an upload from CI the verified claims of the pipeline, and shows it as origin.

- **For whom:** the account's name, its kind and a CI job's claims are shown to an internal caller at the main installation's own door:
  a signed-in internal user, a service account, a job of a private CI (`edge.InternalCaller`, `Subject.Internal()` of R-AUTHZ-030). An
  anonymous visitor, an external user, a job of a public CI and every request through a Bastion read that it was an upload, and when
  ([Q-SIG-2240](#q-sig-2240--who-is-shown-who-uploaded-a-file)). A withheld member is null (Q-SIG-2245).
  What a publisher signed, what an upstream states and a package's own name stay for every reader (Q-SIG-2253).
- **What is kept today, verified on 2026-11-21:** `items.created_by` and `package_versions.created_by` name the principal; a CI token's
  principal is its identity mapping (kind `ci_mapping`, [ci-federation.md](ci-federation.md) "No user subject"), not the job. The job's
  verified claims stay only in `ci_token_issuances`, keyed by the token and deleted `ci.issuances.retention` (one year by default) after
  the token expired, and in the audit events, which carry the token's ID and have their own retention. Nothing at a version names the
  pipeline ([Q-SIG-40](#q-sig-40--the-origin-of-an-upload-is-a-snapshot-at-the-item)).
- **What stage 1 stores:** a row of `artifact_origins` per item a client upload commits (the lead and its companions), written in the
  commit's transaction:

  ```sql
  CREATE TABLE artifact_origins (
    item_id         bigint PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    principal_kind  text   NOT NULL,      -- the actor's kind as the audit records it: user, service_account, ci, anonymous, ...
    principal_name  text   NOT NULL CHECK (length(principal_name) <= 255),
    token_id        uuid   NULL,          -- the credential's ID, never a secret
    ci              jsonb  NULL CHECK (octet_length(ci::text) <= 8192),  -- a CI upload: the issuance's claim snapshot
    uploaded_at     timestamptz NOT NULL DEFAULT now()
  );
  ```

  `ci` holds the issuer's name and kind and the normalised identity of the issuance record ([ci-federation.md](ci-federation.md)
  R-CI-020, R-CI-031): `repository_path`, `repository_id`, `tenant_id`, `run_id`, `job_id`, `ref`, `ref_type`, `ref_protected`,
  `event`, `environment`, `sha`, `actor_login`, `workflow`; never an e-mail address. A remote's fill writes no row: its origin is the remote's upstream and the
  fill's time, which the screens read from the item (R-SIG-035). The origin names the upstream's address only to who reads it at the item
  (R-STOR-016, [Q-CUR-344](remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view));
  that it was fetched, and when, stays for every reader.
- Every file a client sent records it, the bytes a format stores out of the client's package as an ordinary item included (NuGet's
  `.nuspec`, PyPI's `.metadata`); a generated item records none
  ([Q-SIG-52](#q-sig-52--the-origin-is-recorded-at-every-file-a-client-sent)).
- It lives as long as the item and travels with backups; stage 2's attestation takes the kind of account from it, never the name
  (R-SIG-051).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_010_…`, about 2 s): an npm publish with a CI token of a mapping stores the job's project path,
  pipeline, ref and `ref_protected` at the tarball and its provenance bundle; a publish with a personal access token stores the user and
  no `ci`; the claims are there after the issuance record was removed.
- Unit (`internal/api/v1`, `TestR_STOR_016_R_SIG_010_WhoUploadedAFileIsNamedToInternalCallersOnly`, milliseconds): the description and the
  origin of an upload name nobody to an outside caller and the principal to an internal one.

## The work

### R-SIG-011 · The job `signature-verify`, its queue and its order
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-5](#q-sig-5--where-and-when-verification-runs)): a background job of the worker at ingest, with libraries in
process, no tool binary and no new Deployment. The shape is the malware scanning's ([malware-scanning.md](malware-scanning.md) R-MAL-004).

- **At commit.** The item store's commit hook ([storage.md](storage.md) R-STOR-005) asks the format's signature adapter (R-SIG-022) what
  the committed item or document carries or points at, and inserts what it names (the object and the signature once, an attachment per
  place), in the commit's transaction, then wakes the job (`signature-verify`, queue `signatures`, `coalesce`, 3 attempts, the same for
  every wake-up and the task, [Q-ARCH-1392](architecture.md#q-arch-1392--a-kind-written-outside-the-replicas-registry-is-declared-once)).
  The run the wake-up joins, also the task's, reads the commit ([architecture.md](architecture.md) R-ARCH-016, Q-ARCH-1361). An upload,
  a remote fill, a mirror pass, a background fetch (R-SIG-026) and a link of every format pass through it.
- **A more exact scheme renames the object**
  ([Q-SIG-497](#q-sig-497--a-record-that-names-an-objects-scheme-more-exactly-renames-it-and-checks-it-anew)). An object and a signature
  recorded before keep what they have, but for the object's scheme: a record that names a known scheme where it holds `unknown`, or
  `notation-cose` where it holds `notation-jws`, renames it, never the other way. Each signature of the object is then checked anew:
  `pending` without its verdict and its trust rows, due at once at the record's priority with its attempts anew and an arrival counted;
  those the record names take its role. A check in flight that read the old scheme writes nothing over it: its deferral loses the
  arrivals' compare (below), and a verdict is written only while the object holds the scheme the check read. So a DSSE attestation a
  referrers tag listed as an attachment without a signature is verified once its manifest's commit names it by its layer (R-SIG-023).
- **What a commit makes due again**, at priority 2:

  | The committed blob is the signature's | Waiting as | Attempts |
  |---|---|---|
  | subject | `pending`, `subject_missing` | kept |
  | object (a manifest a referrers tag lists, an OCI chart's provenance layer, [formats/oci.md](formats/oci.md) R-OCI-060) | `pending` after an attempt, or `failed` | anew |
  | blob its object is read with: an OCI signature manifest's layer, which the format names ([Q-SIG-474](#q-sig-474--a-signature-layers-commit-finds-its-signature-through-the-manifests-that-name-it)) | `pending` after an attempt, or `failed` | anew |

  A check in flight never undoes such a commit ([Q-SIG-494](#q-sig-494--a-check-in-flight-never-undoes-the-arrival-it-waited-for)):
  the commit counts an arrival (`signatures.arrivals`) on every row of the table's three relations that is due or that it makes due,
  whatever its state, and a check's deferral is written only while the count is the one its read found. A row whose blob committed during
  its check stays due and is checked again at once.

  ```mermaid
  sequenceDiagram
    participant J as check
    participant DB as signatures row
    participant C as commit of the blob
    J->>DB: read (due, arrivals n)
    C->>DB: arrival: arrivals n+1, due
    J->>DB: deferral where arrivals = n: no row
    J->>DB: read again (n+1): the blob is there
  ```
- **Discovery.** The job's first step and the task `signature-verify` (default `*/5 * * * *`) ask the formats for the signatures of items,
  in batches of 10,000 in item order from a cursor (`signature_settings.discovery_after`): what was stored before stage 1, what a restore
  loaded and a row removed since. A pass that reached the last item starts again from the first once a day
  ([Q-SIG-111](#q-sig-111--discovery-walks-the-items-by-a-cursor-and-starts-a-new-pass-once-a-day)). The format host asks each file's format
  as its commit did and records at priority 3; a file Quader derived is not asked.
- **Order.** A row is due while `due` is set; the job takes due rows whose `not_before` has passed by `priority` (0: a client's upload,
  whose publisher looks for the badge; 1: a fill, a pass or a background fetch; 2: a subject that arrived after its signature; 3: discovery
  and the daily retry of `failed`), then `not_before`, with `signatures.concurrency` (default 4) checks in flight.
- **Attempts.** A check that could not run (the object store, a timeout, a layer of an OCI signature manifest or an OCI chart's provenance
  layer not stored yet, [formats/oci.md](formats/oci.md#q-oci-335--a-provenance-layer-not-stored-yet-is-a-check-that-could-not-run)
  Q-OCI-335; an object a format named before it stored it, which the job finds by the object having no bytes of its own and no blob row,
  [Q-SIG-496](#q-sig-496--an-object-recorded-before-it-is-stored-is-a-check-that-could-not-run)) spends one of `signatures.max_attempts`
  (default 5) and is due
  again after a doubling back-off from one minute, unless a blob it waits for committed during the check (above); after the last it is
  `failed`, and the task's discovery makes it due once a day. A read
  of the object store that breaks off inside a package or an archive (NuGet's signature entry and unsigned bytes, an Ansible collection)
  is such a check: the bounded readers tell a store that failed or ended before the blob's recorded size from a damaged archive, which alone
  is `malformed`.
- **One row never ends a run** ([Q-SIG-541](#q-sig-541--a-verdict-the-database-refuses-is-a-check-that-could-not-run)). A verdict the
  database refuses for its data (SQLSTATE classes 22, 23 and 54) is a check that could not run, with its attempts and back-off, and the log
  names the signature and the SQLSTATE. Discovery logs a file whose record is so refused and passes it, so its cursor moves on. Any other
  error of the database ends the run, and the next one starts where it stood.
- **Orphans.** The job removes a signature without attachments and an object without signatures.
- **Queue.** `signatures` is a queue of its own (`jobs.workers.signatures`, default 1), so that neither the malware scanning nor the
  advisory sync waits behind a backlog of signatures.

Acceptance criteria:

- Unit (`internal/signatures/job`, under a second): the order by priority and time, the back-off, the attempts, the arrivals a deferral
  hands back.
- Integration (area `signatures`, `TestR_SIG_011_ACheckInFlightNeverUndoesTheArrivalItWaitedFor`, in process, no replica, under a
  second, rows of bytes): the check's read, the blob's commit and the check's deferral in that order; a layer's or a subject's commit
  during the check leaves the row due at once with no attempt spent, and a deferral with no commit since its read is written.
- Integration (area `signatures`, `TestR_SIG_011_…`, about 3 s, bytes): a Notation signature pushed to `docker-local` is `valid` after the
  job; a row removed is found again by discovery; a signature whose image is pushed after it waits `subject_missing` and is checked when
  the image arrives.
- Unit (`TestR_SIG_011_…` of `internal/signatures/scheme/sigstore`, `…/notation` and `internal/formats/oci`, milliseconds, documents of
  about a kilobyte): a Sigstore bundle's, a cosign signature's and a Notation envelope's layer not stored is a check that could not run and
  valid once stored; the commit of a blob names the manifests of its image name that name it. Integration (area `ociremote`,
  `TestR_SIG_011_ARemotesSignatureWhoseLayerArrivesLaterIsChecked`, about 3 s, two cosign layers of about 300 bytes, a key made in the
  test): a `.sig` manifest read through a remote without its layer waits with an attempt spent, never `malformed`; the layer's read makes it
  `valid` at once; the background fetch's signature is `valid` as soon.
- Unit (`TestR_SIG_011_AnObjectNotStoredYetIsACheckThatCouldNotRun` of `internal/signatures/job`, milliseconds, no bytes): a cosign
  manifest and a chart's provenance layer recorded but not stored are a deferral with an attempt spent and the arrivals the read found,
  never a verdict; with a blob row whose content is gone, `malformed`; an SBOM not stored stays an attachment without a signature.
- Integration in process (area `signatures`, `TestR_SIG_011_AnObjectRecordedWithoutItsSchemeIsCheckedAnewOnceARecordNamesIt`, no
  replica, about 0.2 s beside its stack and 2 s with it, rows of bytes): an attestation recorded `unknown` and checked `unsupported` takes
  `cosign-legacy` and `provenance` from a later record, `pending` and due at once with an arrival counted; a Notation envelope named
  `notation-jws` and checked `valid` takes `notation-cose` without its verdict and its trust row; the first record again renames neither
  back; a check that read the old scheme writes neither its verdict nor its deferral over the rename, and the new scheme's check writes.
  Integration (area `ociremote`, a step of R-SIG-026's `TestR_SIG_026_ASignatureTheReferrersTagListsIsCheckedOnceItsManifestIsStored`,
  about 1.3 s, a DSSE attestation of about 600 bytes signed with a key made in the test): read through a remote, the referrers tag's index
  leaves the attestation an attachment `unsupported`, and the read of its manifest makes it `valid` provenance. Unit
  (`TestR_SIG_011_TheDecisionsOfOneRow` of `internal/signatures/job`, milliseconds): a check whose object was renamed since its read hands
  the store the scheme it read, and nothing is written beside the verdict the store refuses.
- Unit (`TestR_SIG_011_ARowTheDatabaseRefusesNeverEndsTheRun` of `internal/signatures/job`,
  `TestR_SIG_011_DiscoveryPassesAnItemTheDatabaseRefuses` of `internal/formathost`, milliseconds): a refused verdict defers its row, a
  refused record is passed, and what stands behind it is worked; a lost connection ends the run. Integration in process (area
  `signatures`, `TestR_SIG_011_ASignatureWithUnusualTextNeverStopsTheOthers`, no replica, about 0.3 s beside its stack, rows of bytes): four
  such signatures of one repository, one of them refused by the real columns, and the signature of another repository is checked in the
  same run.

### R-SIG-012 · Trust recomputed on a change of anchors, blocks or the switch
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-5](#q-sig-5--where-and-when-verification-runs)): when anchors change, only the trust step is recomputed; no
artifact is read again.

- **The epoch.** Every write of an anchor, of a block and of the switch raises `signature_settings.anchor_epoch` in its transaction,
  notifies the change area `signature_anchors` and wakes the job `signature-trust` (queue `signatures`, `coalesce`, 3 attempts).
- **The run** works the signatures whose trust rows were computed under an older epoch, in batches of 10,000 in ID order, one transaction
  each: it builds the scopes once per run, judges each signature from its stored fields (the chain, `key_ids`, `signed_digest`, the
  evidence, the times) and writes its rows; a `no_key` signature becomes `valid` here by an added key that verifies it, `invalid` by one it
  names that does not, and stays `no_key` where the key cannot be asked (Q-SIG-14380); and the identifiers of an
  anchor's key that verified it (an OpenPGP primary key's fingerprint, a public key's SHA-256 and keyid) join its `key_ids` in the same
  write, so that the gate's subtraction (R-SIG-066) matches a later block of that key as one the check read. It reads no blob, no item and
  no upstream. After the batches, once per epoch, it hands the provenances held to another repository (R-SIG-084), which have no trust
  row, to what follows the verdicts (R-SIG-028), and records the epoch in `signature_settings.held_epoch`.
- **No verdict of older anchors is kept.** A transaction of `signature-verify` that writes a check's verdict, and each batch of
  `signature-trust`, ends by holding the epoch (`SignatureHoldEpoch`, `FOR SHARE`, the last statement, so that it waits on nothing a write
  of anchors waits for) and is rolled back when the epoch moved since the run built its scopes; the row stays due and the run continues in
  a new one that reads the anchors again. Otherwise a check in flight while an anchor went wrote its verdict after the removal's recheck
  (R-SIG-016) had passed the row, still due, and a verdict of the removed material stood.
- **The lock order.** A write of an anchor, a block, the switch or the public root touches a row a job's transaction may hold only before
  it takes the settings row; the job's transaction takes the settings row only with its hold, its last statement. So no cycle of waits
  closes ([signatures.md of the developer pages](../developer/signatures.md#the-flow)). A trust row's block is read `FOR KEY SHARE`: a
  removal of the block that has deleted it and not committed yet is waited for, the row then names no block, and the hold rolls the
  transaction back because the removal raised the epoch; until 2026-12-10 the foreign key's own check failed the transaction instead, and
  the job ran again. The signature and the project of a row are read `FOR KEY SHARE` too: the orphan removal (R-SIG-011) and a project's
  deletion run beside a batch and raise no epoch, so a row of what they deleted is not written and the batch commits the rest. The orphan
  removal skips a signature a batch holds and takes it in a later run.
- **Until a run reaches a row** the screens show the row computed under the older epoch, and an answer of the API says
  `"stale": true` for it ([H-1175](../security/artifact-signatures.md#h-1175--the-shown-trust-lags-a-change-of-anchors-by-the-recomputation)).
- **Cost:** measured once on the development machine, a CA anchor's judgement with a chain of three certificates takes about 0.19 ms, an
  OpenPGP anchor's with the certificate's parse about 0.10 ms; a million signatures take a few minutes of one worker's CPU.
- **What reaches a project** is computed when the trust job runs. A batch that attaches a checked signature (`valid`, `no_key`) in a
  repository that held no attachment of it deletes the signature's installation row in its transaction and wakes the trust job, which
  computes it again with the projects that reach it now (`SignatureTrustForgetAttached`); until it has run, a reader reads the signature
  as signed by a signer not trusted, never as more. Recording an attachment again changes nothing.

Acceptance criteria:

- Unit (`internal/signatures/trust`, `TestR_SIG_012_AKeyGivesOneAnswerWhereverItIsKnown`, `TestR_SIG_012_AKeyThatCannotBeTriedSaysNothing`,
  milliseconds, bytes): the tables of Q-SIG-14380, with a hint in each form and without one.
- Unit (`internal/signatures/job`, `TestR_SIG_012_AVerdictDecidedUnderOlderAnchorsIsNotWritten`, milliseconds): a check whose epoch moved
  while it ran is rolled back and stays due, the next run writes it; a trust batch decided under an older epoch is rolled back and continued.
- Integration (area `signatures`, `TestR_SIG_012_…`, about 3 s): with ten signatures stored, adding a CA anchor makes the private CA's
- Integration in process (area `signatures`, `TestR_SIG_012_TheWritersOfTheEpochAndTheJobsDoNotDeadlock`, about 2 s, five rows of bytes):
  in six rounds a block's removal, an installation anchor created, switched off and removed, the switch turned on and off and a refresh of
  the public root start inside a transaction of the verify job or the trust job that wrote rows naming the round's block; no statement
  fails with a deadlock, a serialization failure or on a foreign key, and one run of each job afterwards leaves every row untrusted at the
  current epoch.
- Integration in process (area `signatures`, `TestR_SIG_012_ASignatureOrAProjectDeletedUnderATrustBatchFailsNoRun`, about 2 s, three
  rows of bytes): an orphan removed and a project with anchors deleted, both uncommitted while a trust batch writes their rows, make the
  batch wait and commit the other row without a continuation and without a failed statement; the orphan removal beside a batch that holds
  an orphan removes nothing at once and a later one removes it.
- Integration (area `signatures`, `TestR_SIG_012_…`, about 3 s): with ten signatures stored, adding a CA anchor makes the company CA's
  signatures `internal` within one run while the object store is stopped (no read happens); removing it makes them `untrusted`; a block
  of the release key's fingerprint makes its signatures `blocked` within one run.

### R-SIG-013 · Bounds on hostile signature containers
Priority: **P1** · Covers: quader-only

A signature object is input of whoever could push or whoever runs an upstream; the worker reads it, a role that holds the installation's
secrets ([Q-SIG-5](#q-sig-5--where-and-when-verification-runs),
[H-1166](../security/artifact-signatures.md#h-1166--the-worker-reads-hostile-signature-containers-in-a-process-that-holds-secrets)). The
bounds sit outside the libraries ([Q-SIG-45](#q-sig-45--the-bounds-and-their-defaults)):

| Bound | Default | What exceeding it means |
|---|---|---|
| `signatures.max_object_size`: one signature object | 256 KiB | not read: `malformed`, `limits_exceeded` |
| `signatures.max_per_subject`: signatures read per subject and repository | 32 | the rest is not read; the details say "32 of 40 signatures read" |
| `signatures.max_chain`: certificates in a chain, and the size of each | 8, 16 KiB | `malformed`, `limits_exceeded` |
| JSON documents (bundles, JWS, payloads, statements) | `untrusted.CheckJSON`: 32 levels, 100,000 values, before any decoder | `malformed` |
| ASN.1 and CBOR (CMS, COSE, timestamps) | the object's size; no nesting deeper than 32 levels, of definite or indefinite length; an ASN.1 length of at most four octets, a tag number in its shortest form of at most four octets (X.690, 8.1.2; since Q-SIG-216) | `malformed` |
| OpenPGP packets in one object, NuGet countersignatures, timestamps per signer | 32, 16, 4 | `malformed`, `limits_exceeded` |
| RSA keys | 2048 to 8192 bits | `unsupported` (`weak_algorithm`) or `malformed` |
| `signatures.check_timeout`: one check | 5 s | `failed` after the attempts |
| `signatures.max_content_size`: content a keyless scheme, NuGet or an RPM package's signature reads | 8 GiB | `unsupported`, `limits_exceeded` |
| Text the row holds: the predicate type, one key identifier, the signer's JSON | 512 characters, 2 KiB, 48 KiB | `malformed`, `limits_exceeded` (every scheme but the Sigstore ones first drops the signer's lists, `signer.cut`) |
| Characters the row or a later read of it is refused for: U+0000 in the predicate type, a key identifier, the signer or the evidence; in the last two also half a surrogate pair and a number outside PostgreSQL's `numeric`; a stated time outside the years 1 to 9999 | — | `malformed`, `content_unreadable` |

The last two rows hold for the result of every scheme in one place, `settle` of
[scheme/all](../../internal/signatures/scheme/all/held.go), which an upload's attestations pass too
([Q-SIG-540](#q-sig-540--a-signature-whose-text-the-row-cannot-hold-is-malformed)).

- The readers are `internal/formats/untrusted`'s where a format reads (R-ARCH-028) and the scheme packages' own bounded parsers; a panic in a
  library is recovered per check and recorded as `malformed`, `content_unreadable`.
- A check writes nothing to disk; the content of a keyless scheme is streamed from the blob store and hashed.
- An object located by a JSON pointer inside a stored document (an attestation of a PyPI provenance, R-PYPI-027) is held to
  `max_object_size`, and the document to four times it, as the original's download reads it: a provenance of several attestations may be
  larger than each (`TestR_SIG_013_AnObjectInsideALargerProvenanceIsReadWithinTheBound`, unit `scheme/all`, a provenance of 258 KiB
  built in the test).

Acceptance criteria:

- Unit (`internal/signatures/scheme/…`, under a second, crafted inputs built by the test): an object of 257 KiB, a chain of nine
  certificates, a JSON bundle 100,000 levels deep, a COSE envelope with a 2 GiB declared length and a CMS with an indefinitely nested
  attribute are refused within the bounds without a panic and with the heap within 64 MiB of its baseline. Built: the refusals; the heap
  bound is not asserted by a test (H-1166).
- Fuzz (since Q-SIG-216, the readers that are code of this repository; their seeds run as unit tests, 0.04 s and 0.02 s in the unit job's
  mode; 30 minutes each in the closing run's `fuzz nuget` legs, and nightly in the rotation of
  [Q-ARCH-33440](architecture.md#q-arch-33440--the-formats-fuzz-targets-run-every-night-in-one-job-of-a-fixed-budget-a-share-of-them-a-night)): `FuzzSignatureP7s` (`internal/signatures/scheme/nugetcms`)
  reads any bytes as a `.signature.p7s` and runs every step of a check on each part it finds, asserting no panic and that each step refuses
  with a closed refusal or stays within the bounds: at most 2 × `max_chain` certificates of at most 16 KiB each, one primary signer,
  16 countersignatures, 4 timestamps a signer, a chain of at most `max_chain`, content no longer than the object; seeded with the real
  tools' two signatures and the tests' own in both forms of a signer, in DER and BER. `FuzzDefinite`
  (`internal/signatures/scheme/rawkey/pki`) asserts that the conversion to definite lengths refuses with `malformed` or returns DER in its
  tags and lengths at every level, nested at most 32 deep, at most 64 bytes longer than its input, passing the bounds and a fixed point of a
  second conversion. A memory bound beyond these counts is not asserted (H-1166). Built; two minutes each were run on 2026-11-22.
- Unit (`TestR_SIG_013_AResultTheRowCannotHoldIsMalformed`, `TestR_SIG_013_AHostileBundleIsMalformedBeforeItsRow` of
  `internal/signatures/scheme/all`, milliseconds): one result per rule of the last two rows, at the bound and above it, and Sigstore bundles
  of a few hundred bytes that carry them. The area `signatures` holds the same bounds to the real columns (R-SIG-011).

### R-SIG-014 · Libraries in process, one version each
Priority: **P1** · Covers: quader-only

The verifiers are Go libraries in the worker's binary ([Q-SIG-28](#q-sig-28--the-verifiers-are-four-libraries-in-process)); nothing runs a
tool. Measured on 2026-11-21 by building the binary of this commit (`linux/amd64`, `-trimpath -ldflags "-s -w"`, 71.6 MiB) with a probe
that calls each verifier, outside the repository:

| Scheme | Library (version measured) | Licence | Adds to the binary |
|---|---|---|---|
| Sigstore bundles, the older cosign layout through its `verify.SignedEntity` interface, the trust root and its TUF client | `github.com/sigstore/sigstore-go` v1.4.0 (2026-10-29) | Apache-2.0 | 4.08 MiB |
| Notation (JWS, COSE) | `github.com/notaryproject/notation-core-go` v1.3.0 (2025-04-16) with `github.com/veraison/go-cose` v1.3.0 | Apache-2.0; go-cose MPL-2.0 | 0.61 MiB |
| RFC 3161 timestamps of Notation | `github.com/notaryproject/tspclient-go` v1.0.0 (2024-12-30), a dependency of notation-core-go | Apache-2.0 | in the row above |
| NuGet's CMS `SignedData` and its RFC 3161 timestamp | code of this repository on `encoding/asn1` since the measurement's defect 1 ([Q-SIG-216](#q-sig-216--quader-reads-nugets-cms-itself-and-a-signer-named-by-its-key)): the reader of both forms of a signer, the countersignature, the timestamp's TSTInfo, the attribute checks and the unsigned-package hash. `github.com/digitorus/pkcs7` (MIT) and `github.com/digitorus/timestamp` (BSD-2-Clause), measured here first, read a signer named by issuer and serial number only; they stay in the build for sigstore-go's timestamps and Quader's reading of a bundle's timestamp ([proofs.go](../../internal/signatures/scheme/sigstore/proofs.go)) | BSD-3-Clause (the standard library) | none |
| OpenPGP | `github.com/ProtonMail/go-crypto` v1.5.2, already in the build (Debian) | BSD-3-Clause | 0.04 MiB |
| npm's ECDSA and a raw public key | the standard library | BSD-3-Clause | none |
| Open VSX's Ed25519 over a streamed `.vsix` | `filippo.io/edwards25519` v1.2.0, already in the build for the remote's fill ([formats/vsx.md](formats/vsx.md) Q-VSX-39) | BSD-3-Clause | none |

- Together they add **4.76 MiB (6.6 %)** and 52 modules, all under Apache-2.0, MIT, BSD-2-Clause or BSD-3-Clause, and one under MPL-2.0
  (`go-cose`, file-level copyleft: its unmodified source stays available upstream). The repository has no list of third-party licences to
  update. No module of the build was upgraded by them.
- They are pinned once in `go.mod`, as every dependency is; Renovate raises them. Built with exactly these versions; the TUF refresh of
  R-SIG-017 uses `github.com/theupdateframework/go-tuf/v2` v2.4.2, which sigstore-go pulls in.
- **Measured with the code of package 2** (2026-11-21, `linux/amd64`, `-trimpath -ldflags "-s -w"`): the binary grows from 71.90 MiB to
  78.21 MiB, by 6.30 MiB (8.8 %) and 52 modules: the libraries and the verifiers, the trust step, the jobs, the store and the API.
- notation-core-go and tspclient-go had no release for 19 and 23 months on 2026-11-21 (the Notary Project is a project of the CNCF). The
  package that builds R-SIG-023 reads their state again; a known flaw without a release is a finding of the plan's section 8, not a reason
  to write the verifier anew.

Acceptance criteria: the scheme tests of R-SIG-006; and unit (`internal/archtest`, milliseconds): only `internal/signatures/...` and,
since stage 2 builds its trusted root and its bundles with sigstore-go (R-SIG-052), `internal/signing/...` import these libraries, so no
format and no other package reaches them.

## Trust anchors

### R-SIG-015 · The four kinds of anchor and the checks on save
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-2](#q-sig-2--the-kinds-of-trust-anchor)): four kinds under one setting **Trust anchors**; a CA anchor
requires code signing and may restrict the subject ([Q-SIG-30](#q-sig-30--a-ca-anchor-requires-code-signing-and-may-restrict-the-subject)).

```sql
CREATE TABLE signature_anchors (
  id            bigserial PRIMARY KEY,
  scope         text   NOT NULL CHECK (scope IN ('shipped', 'configuration', 'installation', 'project')),
  project_id    uuid   NULL REFERENCES project (id) ON DELETE CASCADE,
  key           text   NOT NULL CHECK (key ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND length(key) <= 64),  -- unique per scope and project
  title         text   NOT NULL CHECK (length(title) BETWEEN 1 AND 128),   -- the name shown at a signature
  kind          text   NOT NULL CHECK (kind IN ('ca', 'openpgp', 'public-key', 'sigstore')),
  material      jsonb  NOT NULL CHECK (octet_length(material::text) <= 1048576),
  enabled       boolean NOT NULL DEFAULT true,
  note          text   NULL CHECK (length(note) <= 1000),
  version       bigint NOT NULL DEFAULT 1,
  created_at    timestamptz NOT NULL DEFAULT now(),
  created_by    uuid   NULL REFERENCES principal (id) ON DELETE SET NULL,
  updated_at    timestamptz NOT NULL DEFAULT now(),
  CHECK ((scope = 'project') = (project_id IS NOT NULL)),
  UNIQUE NULLS NOT DISTINCT (scope, project_id, key)
);
```

| Kind | Material | Checked on save (422 `invalid_value` at the member, with the reason) |
|---|---|---|
| **CA certificate** (`ca`) | 1 to 16 PEM certificates; a detail `use`: `codeSigning` (default) or `timestamping`; an optional subject restriction: attributes of the leaf's subject that must match exactly (`O`, `OU`, `CN`, `C`) and patterns of its alternative names | each parses, is a CA certificate or a pinned end-entity certificate (a certificate that is the signer itself), uses RSA of 2048 bits or more, ECDSA P-256 to P-521 or Ed25519 (a shorter RSA key answers `weak_key`), and is not expired at save; a `timestamping` anchor's leaf or CA allows `timeStamping`; at most 64 KiB |
| **OpenPGP key** (`openpgp`) | 1 to 32 armored public certificates | each parses, holds no secret key material, has a signing key or subkey, uses RSA of 2048 bits or more, ECDSA, EdDSA or X25519/Ed25519, and is neither revoked nor expired at save (the rules of `deb.upstreamKeys`, [formats/debian.md](formats/debian.md) R-DEB-020; a key too weak to trust answers `weak_key`); at most 256 KiB |
| **Public key** (`public-key`) | 1 to 32 PEM public keys ([Q-SIG-513](#q-sig-513--a-public-key-anchor-holds-up-to-32-keys)), each with an optional `keyid` (npm's `SHA256:<base64>`) and `expires` | each parses as ECDSA P-256 to P-521, RSA of 2048 bits or more (a shorter one answers `weak_key`), or Ed25519 |
| **Sigstore identity** (`sigstore`) | the OIDC issuer (exact, `https://…`), the identity as an exact value or a pattern (RE2, anchored, at most 512 characters), and the trust root: `public` (the shipped public root, R-SIG-017) or a `trusted_root.json` of the private Sigstore ([Q-SIG-27](#q-sig-27--a-sigstore-identity-carries-its-trust-root)) | the issuer is an HTTPS URL; the pattern compiles; an own trust root parses as Sigstore's trusted root (sigstore-go `root.NewTrustedRootFromJSON`), holds at least one certificate authority and one log or timestamp authority, whose every log's ID is the one its key makes (the SHA-256 of the key's SubjectPublicKeyInfo, RFC 6962; for an Ed25519 log of signed notes the C2SP note key ID over its host), names no timestamp authority of the public root under another chain (below), and is at most 1 MiB |

- **What every anchor shows:** its title, its kind, its scope, the fingerprints of its material, the expiry of its certificates and keys,
  whether it is switched on, and the number of signatures it knows (read from `signature_trust.anchor_ids`): in the installation's scope,
  for a project's anchor in its project's.
- An anchor's material is public data: no secret is accepted (a PEM block of a private key, an OpenPGP secret key answer 422
  `secret_material`).
- **An anchor's change always fits its journal entry** (R-SIG-039): a create and a changed material are refused at the kind's member with
  422 `out_of_range` when the entry of such an anchor would pass the 1 MiB an entry holds (`audit.MaxDocument`); a declaration of the Helm
  values stops `quader migrate` with the anchor's key, the member and the same reason. So every stored anchor can be switched off and
  narrowed. The largest shipped material, Debian's keyring, has 77 KB.
- **An own root agrees with the public one about a timestamp authority** ([Q-SIG-28250](#q-sig-28250--an-own-trust-root-is-held-to-the-public-roots-timestamp-authorities-when-it-is-saved)):
  the integrity check asks every root of the installation that knows an authority, so a root that names the public authority's certificate
  under another chain would turn that authority's timestamps `invalid` in every project. A create, a changed material and a declaration of
  the Helm values are refused when an authority of the own root knows a leaf of the public root in use (the stored refresh, else the
  release's) and would not verify it at the first and the last moment of the public entry's validity. A root that repeats the public entry,
  and one with authorities of its own, are accepted. The comparison is made at save: a later refresh of the public root is not compared with
  the anchors there are.
- **What the table leaves open, decided** ([Q-SIG-121](#q-sig-121--the-bounds-and-checks-of-anchor-material-the-table-leaves-open)): a CA
  certificate with key usage set allows `certSign` (a CA) or `digitalSignature` (a pinned signer); a certificate with extended key use names
  the anchor's use (`codeSigning` or `timeStamping`) or any; at most 16 alternative-name patterns of at most 512 characters, wrapped
  `^(?:…)$`; subject values of 1 to 256 characters; a keyid's format only (`SHA256:` and the base64 of 32 bytes); an expired public key is
  kept (npm keeps its expired key to judge old signatures); OpenPGP signing keys RSA, ECDSA or EdDSA, X25519 only on an encryption subkey;
  a Sigstore anchor's issuer is required on save (only the shipped `sigstore-public` matches any issuer, and it is never saved through the
  checks).

Acceptance criteria:

- Unit (`internal/signatures/anchors`, milliseconds): each check of the table, with a valid and an invalid sample per row; a private key
  in any field answers `secret_material`.
- Unit (`internal/signatures/anchors`, `TestR_SIG_015_AnOwnRootDoesNotContradictThePublicTimestampAuthority`, milliseconds): two generated
  roots, the own one with the public authority's leaf under another chain, under its chain, with a shorter validity and with an authority of
  its own; the shipped public root agrees with itself.
- Unit (`internal/signatures/store`, `TestR_SIG_015_EveryStoredMaterialFitsAJournalEntry`, milliseconds): the largest material fits, one byte
  more is refused, at a create, a change and a declaration. Unit (`internal/openpgp`, `TestR_SIG_015_OneCertificateIsAlwaysArmoredAlike`,
  milliseconds): a certificate with several user IDs is written as the same bytes each time.
- Integration (area `signatures`, `TestR_SIG_015_AnOwnRootIsComparedWithThePublicRootInUse`, about 1 s): the refusal at a create, a change
  and a declaration, against the stored refresh and not the release's root.

### R-SIG-016 · Scopes and their precedence
Priority: **P1** · Covers: quader-only

| Scope | Who writes it | Holds for | Switched off by |
|---|---|---|---|
| `shipped` | the release (R-SIG-017) | every repository | an administrator (`enabled: false`); it stays listed |
| `configuration` | the Helm values, applied by `quader migrate` (R-SIG-018) | every repository | removing it from the values |
| `installation` | an administrator through the UI or the API | every repository | an administrator |
| `project` | the project's Owner while the switch is on (R-SIG-019) | the repositories of its project, and what its virtual repositories serve | the Owner; an administrator removes it; the switch makes all of them stop applying |

- Anchors only add: no scope can lower a judgement another scope made, and a project cannot switch off an anchor of the installation
  ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r4). So the integrity check (R-SIG-006), whose verdict is the same in every
  project, is handed the public root in use and the keys and Sigstore roots of the installation's scopes (shipped, configuration,
  installation) only; a project's anchor acts in its project's trust step alone. There a key of the project that verifies a `no_key`
  signature makes it `valid` (a fact of the bytes, shown everywhere, trusted in that project only), and one the issuer names that
  refutes it leaves the project's row `untrusted` and the verdict as it was; only a refuting key of the installation's scopes makes it
  `invalid`. Until 2026-11-30 every scope's roots and keys took part, and a project Owner's root that claimed the public log's ID turned
  publicly logged signatures `invalid` in every project (the security read before the beta).
- A shipped or a configuration anchor cannot be edited or removed through the API (409 `anchor_managed`); a shipped one can be switched
  off and on.
- **What a removed or switched-off anchor does to stored verdicts:** the trust job recomputes every row the anchor was in (R-SIG-012):
  such a signature becomes `untrusted`, or stays trusted when another anchor knows it. A `valid` verdict stays (the bytes matched).
  When an anchor of the installation's scopes goes, is switched off or changes its material (a stored refresh of the public root and npm's
  keys changes the material of `sigstore-public` and `npmjs`, [Q-SIG-430](#q-sig-430--a-refreshed-public-root-checks-the-invalid-verdicts-again)),
  every `invalid` verdict such material can have decided (`signature_mismatch`, `log_entry_invalid`, `timestamp_invalid`) is due for its check again in the same transaction
  (`SignatureRecheckInvalid`), which wakes the job `signature-verify` when it made any due (only that job takes a due row; without the
  wake the verdict waited for the task's next run, up to five minutes): it stays `invalid` until the check writes its verdict, and a check
  that finds the same records no new event. A project anchor decides no integrity verdict, so its writes need none.

Acceptance criteria: those of R-SIG-012 and R-SIG-019; this one adds the unit test of the precedence table (`internal/signatures/trust`,
milliseconds), and:

- Unit (`internal/signatures/job`, `TestR_SIG_012_TheTrustStepPerSignature`, milliseconds): a project's keys are not handed to the check;
  a project's refuting key leaves the verdict alone and its row `untrusted`, an installation anchor's makes it `invalid`.
- Unit (`internal/signatures/anchors`, milliseconds): an own root that claims a log ID its key does not make is refused; every log of the
  shipped public root (Rekor v1 and v2, the CT logs) passes the same rule.
- Unit (`internal/signatures/store`, `TestR_SIG_016_AnInvalidVerdictMadeDueAgainWakesTheCheck`, milliseconds): a write that made a
  verdict due wakes the job `signature-verify`, one that made none wakes nothing.
- Integration (area `signatures`, `TestR_SIG_011_…`, a second more): with the uploads' checks done, removing an administrator's anchor
  makes an anchor-decidable `invalid` verdict due, its check computes it again and records no second `signature.invalid`.

### R-SIG-017 · Shipped anchors: what, how they are packaged and how they stay current
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-4](#q-sig-4--what-quader-ships-as-public)): the public Sigstore root and the keys of the well-known upstreams
together with their preset; no general list of public code-signing CAs; every shipped anchor can be switched off.

| Key | Kind | What | Kept current by |
|---|---|---|---|
| `sigstore-public` | `sigstore` (identity pattern `.*` of any issuer, trust root `public`) | the public Sigstore's trusted root: its certificate authorities, transparency logs and timestamp authorities | the task `signature-trust-root` (below), else the release's snapshot |
| `npmjs` | `public-key` | the registry signing keys of `registry.npmjs.org`, with their `keyid` and `expires` | the same task: npm's CLI reads them first from the public Sigstore TUF repository as the target `registry.npmjs.org/keys.json` (verified 2026-11-21 in npm's `lib/utils/verify-signatures.js`), else the release's snapshot |
| `debian-archive`, `ubuntu-archive` | `openpgp` | the archive keyrings Quader embeds today for the well-known Debian and Ubuntu repositories (`internal/formats/deb/archivekeys`, [repositories-and-proxy.md](repositories-and-proxy.md#q-repo-379--the-debian-and-ubuntu-well-known-repositories-carry-their-archive-keys) Q-REPO-379) | the release |
| `nuget-org` | `ca` (pinned certificates) | nuget.org's repository signing certificates as its `RepositorySignatures` resource lists them (three on 2026-11-21, 2018 to 2027) | the release |
| `nuget-org-timestamping` | `ca`, use `timestamping` | the roots of the timestamp authorities whose tokens nuget.org's repository countersignatures carry, so that a countersignature made with a certificate that expired since is judged at its stamped time ([Q-SIG-29](#q-sig-29--nugetorgs-preset-ships-the-timestamping-roots-its-countersignatures-need)): VeriSign Universal Root CA, DigiCert Assured ID Root CA and DigiCert Trusted Root G4, read on 2026-11-21 from twelve packages | the release |
| `alpine-keys` | `public-key` | the 18 keys Alpine Linux signs its indexes and packages with, the preset `alpine`'s `apk.upstreamKeys` from the same leaf (`internal/formats/apk/alpinekeys`, [formats/alpine.md](formats/alpine.md) R-APK-017, R-APK-024) | the release |
| `rocky-keys`, `almalinux-keys`, `centos-stream-keys`, `opensuse-keys`, `suse-keys` | `openpgp` | the release keys Rocky Linux 8 to 10, AlmaLinux 8 to 10, CentOS Stream, openSUSE with its Backports, and SUSE sign their `repomd.xml` and their packages with, the presets `rocky`'s, `almalinux`'s, `centos-stream`'s and `opensuse`'s `rpm.upstreamKeys` from the same leaf; `opensuse` carries both of the last two, since Leap holds SUSE's packages (`internal/formats/rpm/keys`, [formats/rpm.md](formats/rpm.md) R-RPM-017, R-RPM-030, [Q-SIG-516](#q-sig-516--the-rpm-presets-release-keys-are-shipped-as-anchors), [Q-SIG-517](#q-sig-517--opensuses-key-is-shipped-as-an-anchor), [Q-SIG-519](#q-sig-519--suses-package-keys-are-shipped-as-their-own-anchor), [Q-SIG-520](#q-sig-520--opensuses-backports-keys-join-opensuses-anchor)) | the release |

- Each is a shipped anchor of the preset that names it ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-062), present whether
  or not the well-known repository is switched on; `sigstore-public` belongs to no preset.
- **Packaging.** The release embeds each in the binary (`internal/signatures/shipped`): Sigstore's trusted root and the npm keys as the TUF
  targets of the release's build, read by `make shipped-anchors` from the TUF repository through sigstore-go's embedded TUF root, and
  committed; the Debian, Ubuntu, nuget.org, Alpine and RPM material as files.
- **Kept current online.** The task `signature-trust-root` (queue `signatures`, `exclusive`, 3 attempts, default `17 4 * * *`) fetches the TUF
  metadata from `signatures.trust_root.url` (default `https://tuf-repo-cdn.sigstore.dev`) through the outbound client and its egress rules,
  verifies the chain with go-tuf's updater (the code sigstore-go's client wraps, driven directly so that the reference time is the task's)
  from the newest TUF root Quader knows (the table below), and stores the targets `trusted_root.json` and `registry.npmjs.org/keys.json` in
  `signature_trust_roots` when the TUF snapshot's version is newer than the stored one and the release's (the snapshot's, not the targets'
  version: npm's keys sit in the delegated role `registry.npmjs.org`, whose change leaves `targets.json` alone,
  [Q-SIG-120](#q-sig-120--the-shipped-anchors-titles-presets-and-the-version-a-refresh-compares)); a stored document raises the anchor
  epoch (R-SIG-012), narrows for the gate the anchors whose document lost or changed an entry (R-SIG-066,
  [Q-SIG-431](#q-sig-431--a-refresh-narrows-the-anchors-of-the-public-root-only-where-it-takes-something-away)), makes the `invalid` verdicts the previous root or keys may have decided due again (R-SIG-016,
  [Q-SIG-430](#q-sig-430--a-refreshed-public-root-checks-the-invalid-verdicts-again)) and records `signature.trust_root.updated`. Every run that succeeds, a newer document or
  not, records its time as the root's last confirmation (`signature_settings.trust_root_checked_at`,
  [Q-SIG-536](#q-sig-536--the-roots-age-counts-from-the-last-refresh-that-confirmed-it)): Sigstore may publish no newer root for weeks. A failure keeps the previous
  document and its confirmation and records `signature.trust_root.failed` (at most once a day).
- **Never back to older metadata** ([Q-SIG-2200](#q-sig-2200--a-refresh-of-the-public-root-never-goes-back-behind-what-quader-verified)). A
  refresh fails when it verified an older version of a role than an earlier refresh or than the release ships, as long as the document of
  that version still verifies ([Q-SIG-4040](#q-sig-4040--a-kept-version-counts-while-its-document-verifies)); an equal
  version passes. It stores nothing then: the failure is recorded as any other, with the role and both versions ("the update repository
  served older metadata (targets version 13) than Quader verified before (14)"), and the root in use stays. While a document is held after a
  restore, the version it is held for counts too (R-SIG-041). What is kept, beside the two targets:

  | Row of `signature_trust_roots` | Its number | What a refresh does with it |
  |---|---|---|
  | `tuf/root.json` | the root's version | starts the chain from the newest of this root, the release's newest shipped one and the one sigstore-go embeds |
  | `tuf/snapshot.json` | the snapshot's version | refuses an older one while the row verifies under the root the refresh ended at |
  | `tuf/targets.json` | the targets metadata's version | the same |
  | `tuf/registry.npmjs.org.json` | the version of npm's delegated role | the same, under the targets metadata the refresh verified; a repository whose targets no longer delegate to the role passes |
  | `trusted_root.json`, `registry.npmjs.org/keys.json` | the version of the snapshot they were read at | the targets in use |

  A row is written whenever its role's version rose, also when the snapshot is not newer. A row that no longer verifies, because the project
  replaced its key, is let go: the refresh writes what it verified over it and stores the two targets, whatever number stood there, and
  `signature.trust_root.updated` names in `letGo` each role and version above what the refresh verified.
- **After a restore** the public root, npm's keys or both are out of use where a refresh after the backup took something from them, until a
  refresh reaches the version the document is held for or a release ships that state (R-SIG-041, [Q-SIG-8430](#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)).
  While the root is held a signature that needs it reads **Signed · signer not trusted**, an upload whose attestation needs it is refused,
  and npm is offered no provenance the root verified; while npm's keys are held the anchor `npmjs` holds none. Anchors with a root or keys of
  their own are not touched. The admin page and the settings' `trustRoot.heldRootVersion` and `heldNpmKeysVersion` say so.
- **At an upgrade.** `quader migrate` records the release's two targets in `signature_trust_roots` with the release's TUF version and build
  time, and the metadata they were verified through, when that version is newer than every stored one, or when the release's snapshot verifies
  under the newest root known and the kept one does not (Q-SIG-4040), and narrows what they take from the documents stored before as a refresh does
  (R-SIG-066, [Q-SIG-433](#q-sig-433--an-upgrade-records-the-releases-snapshot-and-narrows-what-it-takes-away)): an upgrade whose snapshot dropped a log or an npm key holds back what only it passed until the trust
  job computed the rows again. From the commit on, replicas of the previous release read the recorded documents too, since they are newer
  than their own snapshot. The settings answer `trustRoot.source: release` while the release's targets are in use by
  the same comparison.
- **Without internet** (`signatures.trust_root.refresh: false`): the release's snapshot holds, and it ages with the release
  ([H-1170](../security/artifact-signatures.md#h-1170--without-internet-the-public-sigstore-root-is-the-releases-snapshot)); an operator
  may set `signatures.trust_root.url` to a TUF mirror of your own.
- **Switching off.** An administrator switches a shipped anchor off (`PATCH …/anchors/{id}` with `{"enabled": false}`, R-SIG-034); the
  anchor stays listed, read-only and greyed, and the trust job recomputes.

Acceptance criteria:

- Unit (`internal/signatures/shipped`, milliseconds): every shipped document parses, and the snapshot's TUF targets verify against the
  embedded TUF root. No test depends on the date: the snapshot's age is shown on the admin page and alerted
  (`QuaderSignatureTrustRootStale`, R-SIG-039), and `make shipped-anchors` refreshes it.
- Integration in process (area `signatures`, `TestR_SIG_017_ARefreshedRootChecksTheVerdictsItMayHaveDecidedAgain`, about 1 s, three
  rows of bytes): a stored refresh makes `log_entry_invalid` and `timestamp_invalid` due and leaves `digest_mismatch`; a refresh that is
  not newer makes nothing due.
- Integration in process (area `signatures`, `TestR_SIG_039_EveryRefreshThatSucceedsConfirmsTheRoot`, under a second, no document
  stored): a refresh that is not newer stores nothing and records its confirmation; a failure records none and keeps the last.
- Unit (`internal/signatures/shipped`, milliseconds, a TUF repository built by the test): a refresh returns a newer trusted root; a target
  not signed by the chain is refused; a repository that withholds the newest root and signs with the key it rotated out is refused from
  the kept root; an older snapshot, targets metadata or npm role is refused, an equal one passes; a kept or shipped version of each role
  counts until its key was replaced (`TestR_SIG_017_AKeptVersionIsAFloorWhileItsDocumentVerifies`), and so does the choice between the
  release's documents and stored ones (`TestR_SIG_017_WhichDocumentsAReleaseReplaces`).
- Integration in process (area `signatures`, `TestR_SIG_017_ARefreshWithOlderMetadataChangesNothing`, under a second, bytes): a refresh with
  an older targets version leaves the rows and the root in use as they were; the next good one clears the failure and keeps what rose.
- Integration in process (area `signatures`, `TestR_SIG_017_AKeptVersionHoldsWhileItsDocumentVerifies`, under a second, a few KB): an older
  snapshot is refused under the same key and stored once a newer root replaced it, with the event's `letGo`; an upgrade applies the
  release's documents over a kept snapshot that does not verify.

### R-SIG-018 · Anchors declared in the Helm values
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-3](#q-sig-3--where-anchors-are-maintained)): anchors in the UI and the API, and anchors declared in the Helm
values beside them, read-only; the pattern of the system role bindings ([authorization.md](authorization.md) R-AUTHZ-010, Q-AUTHZ-170).

- The chart renders `signatures.anchors` of its values into the configuration file; each entry is an anchor of R-SIG-015 with its `key`,
  `title`, `kind` and material, the material inline or from a `<member>From.configMapKeyRef` (`certificatesFrom`, `keysFrom`, a key's
  `pemFrom`, `trustedRootFrom`) that the chart mounts read-only into the `quader migrate` Job only (public material, no Secret); the
  configuration file carries the mounted files as `certificates_file`, `keys_file`, `pem_file` and `trusted_root_file`
  ([Q-SIG-122](#q-sig-122--anchors-of-the-configuration-are-a-map-and-their-material-a-mounted-file)). `trustRoot` may be left out: a trusted
  root given means `own`, none `public`:

  ```yaml
  signatures:
    anchors:
      - key: gitlab-ci-signing           # example
        title: GitLab CI signing CA      # example
        kind: ca
        ca:
          certificates: |                # example: the private CA's root
            -----BEGIN CERTIFICATE-----
            …
          use: codeSigning
          subject: { O: "Example GmbH" } # example
      - key: own-sigstore                # example
        title: Own Sigstore
        kind: sigstore
        sigstore:
          issuer: https://gitlab.example.com
          identity: "^https://gitlab.example.com/platform/.+//\\.gitlab-ci\\.yml@refs/heads/main$"
          trustedRootFrom: { configMapKeyRef: { name: own-sigstore-root, key: trusted_root.json } }
  ```

- In the configuration file `signatures.anchors` is a map keyed by the anchor's key (the configuration's lists hold no nested lists,
  R-ARCH-020). `quader migrate` applies them, after the release's shipped anchors (R-SIG-017), in one transaction with the scope
  `configuration`: a declared anchor exists afterwards with its material,
  one no longer declared is removed, both recorded (`signature.anchor.created`, `signature.anchor.removed`, actor `system:configuration`);
  an invalid declaration stops `quader migrate` with the anchor's key and the reason of R-SIG-015.
- The API lists them with `scope: "configuration"`; a write answers 409 `anchor_managed`; the admin page shows them with "From the Helm
  values" and no controls.

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_018_…`, about 2 s): a declared CA anchor is applied by the migration, listed read-only and
  refuses `DELETE` with 409; removing it from the configuration removes it at the next migration; an invalid certificate stops the
  migration with the key named.

### R-SIG-019 · The switch for project Owners, and project anchors
Priority: **P1** · Covers: quader-only

The owner's reading ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r4), modelled on the restricted visibility levels
([authorization.md](authorization.md) R-AUTHZ-037): one switch of the installation, off by default.

- **The switch** is `project_anchors` of the one row of `signature_settings` (`project_anchors boolean NOT NULL DEFAULT false`,
  `anchor_epoch`, `version`, `updated_at`, `updated_by`, and the job's own members: `discovery_after` and `discovery_pass_at` of discovery,
  `failed_retried_at` of the daily retry, `trust_root_error`, `trust_root_error_at`, `trust_root_reported_at` and `trust_root_checked_at`
  of the task `signature-trust-root`, `held_epoch` of the trust step, R-SIG-028), read and changed through `GET` and `PATCH /api/v1/signatures/settings`
  (`settings:read`; `security-settings:write` with a recent authentication, R-AUTHZ-037's rule), with `If-Match`. Its label: **Project
  owners may add trust anchors for their project**.
- **On:** the Owner of a project maintains anchors of the scope `project` through `/api/v1/projects/{projectKey}/signatures/anchors`;
  they judge only signatures in the project's scope (R-SIG-008). They only add (R-SIG-016).
- **A project holds at most 32 anchors** ([Q-SIG-28260](#q-sig-28260--a-project-holds-at-most-32-trust-anchors-a-constant)); one more answers
  409 `anchor_limit_reached`. The trust job reads every anchor of a project for each of its signatures, and that job is the installation's
  only one. The installation's own anchors are not counted.
- **The administrator** (a holder of `security-settings:write`) lists every project's anchors (`GET /api/v1/signatures/anchors?scope=project`)
  and removes any of them; an auditor lists them.
- **Off again:** the project anchors stay stored and stop applying: the trust job drops the project rows, and the anchors show "Not applied:
  project anchors are switched off" to their Owners and to the administrator. A write of a project anchor while the switch is off answers
  403 `project_anchors_disabled`.
- Removing a project anchor carries the journal flag, and so does every change of one that does more than add (R-SIG-039).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_019_…`, about 3 s): with the switch off the Owner of `web` gets 403 `project_anchors_disabled`;
  an administrator switches it on (an auditor gets 403); the Owner adds an OpenPGP anchor, which makes the release key's signature of
  `files-internal` `internal` in `web` only; the administrator lists and removes it; switched off again, a stored project anchor stays
  listed with `applied: false` and the signature reads `untrusted`; the 33rd anchor of the project answers 409 `anchor_limit_reached`, and
  one fits again once another was removed.

### R-SIG-020 · Blocking a signer
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-7](#q-sig-7--time-expiry-and-revocation)): the administrator can block a signer (fingerprint, serial,
identity), which acts at once on all its signatures.

- **A block** is a row of `signature_blocks` (`id`, `kind` `fingerprint` (a certificate's or an OpenPGP key's), `serial` (an issuer and a
  serial), `keyid` (npm or a raw key) or `identity` (a Sigstore issuer and an identity pattern), `value`, `reason` of 1 to 1000
  characters, `created_at`, `created_by`), through `POST`, `GET` and `DELETE /api/v1/signatures/blocks` (`security-settings:write` to
  write, `settings:read` to read).
- It raises the anchor epoch; the trust job sets `blocked` on every trust row of a matching signature in every scope, whatever anchors know
  it (R-SIG-012); the badge falls to **Signed · signer blocked** and the details say "Blocked by an administrator on <date>: <reason>".
- A block holds in every scope: no project anchor lifts it. Lifting a block recomputes.
- Blocked signatures stand on the page Signatures under Security audit (R-SIG-038).

Acceptance criteria: those of R-SIG-012; and integration (area `signatures`, about 1 s): an Owner's block answers 403; and integration in
process (`TestR_SIG_020_LiftingABlockWhileTheTrustJobWritesItFailsNoRun`, under a second, one row): a batch of the trust job that writes
a row naming a block while the block's removal has deleted it and not committed waits, is rolled back and continued; neither fails, and
the next run reads the signature untrusted.

### R-SIG-021 · Permissions
Priority: **P1** · Covers: quader-only

([Q-SIG-39](#q-sig-39--anchors-blocks-and-the-switch-are-security-settings))

| Action | Who |
|---|---|
| Read the signatures and the origin of an artifact | whoever may read the artifact's metadata in the repository: `read` on it, `content:metadata-read` |
| List the anchors of the installation and the shipped ones, the blocks, the switch | `settings:read`: `admin`, `security-admin`, `auditor` |
| Write an anchor of the installation, switch a shipped one, block a signer, change the switch | `security-settings:write`: `admin`, `security-admin`; adding or changing an anchor, lifting a block and the switch with a recent authentication, removing an anchor and blocking a signer without ([Q-API-1400](api-and-ui.md#q-api-1400--a-write-that-adds-trust-a-route-or-a-key-asks-for-a-recent-sign-in-a-write-that-takes-one-away-does-not)) |
| List every project's anchors and remove one | read: `settings:read`; remove: `security-settings:write` |
| A project's anchors | read: the project's members (their names and fingerprints are what a member sees at a signature; the number of signatures an anchor of the installation knows is `null` to them, Q-SIG-2080); write: the project's Owner while the switch is on, and a holder of `security-settings:write`; adding and changing with a recent authentication |
| The trust anchors a repository's gate accepts (R-SIG-073) | `manage` on the repository, `repositories:read-config`, `repositories:write-config`, the project's Owner ([Q-SIG-2080](#q-sig-2080--the-accepted-anchors-are-told-to-who-reads-the-repositorys-configuration-and-an-anchors-count-to-who-reads-the-installations-settings)) |
| The page Signatures under Security audit | `content:metadata-read` (the dashboard's rule, [api-and-ui.md](api-and-ui.md) R-UI-158) |
| Attach a signature to a local Ansible version, or remove one (R-SIG-031) | `deploy`, or `delete`, on the version's path and its ownership, as a publish |

- A token exercises these only within its scope (R-AUTHZ-013); a CI token holds none of the management capabilities (R-CI-013).

Acceptance criteria: integration (area `signatures`, `TestR_SIG_021_…`, about 2 s): the operations of R-SIG-034 for an administrator, a
`security-admin`, an auditor, an Owner of `web` with the switch on and off, a member of `web` and an anonymous caller.

## Formats

### R-SIG-022 · The format contract's declaration and the kit's case
Priority: **P1** · Covers: quader-only

The owner's reading ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r5): "automatically for future registries" is an obligation
in the format contract; store, verification, anchors, icon and API are format-neutral and built once. The contract gains a method that
every format implements ([ADR-228](../decisions.md#adr-228--the-format-contract-declares-every-formats-signatures-and-a-signature-is-never-a-version),
[Q-SIG-43](#q-sig-43--the-contract-gains-a-signature-method-every-format-implements-at-version-8)); the block below is written into
[architecture.md](architecture.md) R-ARCH-008 by the change that adds it to the code:

```go
// Signatures declares where a format's signatures live and finds them in what a commit stores.
// Every format implements it; Base returns nil, and Register refuses nil.
Signatures() SignatureAdapter

type SignatureAdapter interface {
    // Declaration is static: the kinds the format knows, or none with the reason.
    Declaration() SignatureDeclaration
    // Detect names the signatures a committed item or a stored document carries or points at.
    // It reads only the bytes it is handed and runs no SQL; the core reads and checks.
    Detect(ctx context.Context, ev SignatureEvent) ([]SignatureCandidate, error)
}

type SignatureDeclaration struct {
    None         string           // non-empty: the format has no signatures, and why
    Kinds        []SignatureKind
    ReadToSign   bool             // the signing tools read the artifact from the repository first (OCI, Q-SIG-211)
    ArtifactName func(path string, info PathInfo) string // the artifact in its client's words for the gate's answers (Q-SIG-213)
}

type SignatureKind struct {
    Name     string   // "Notation", "Sigstore bundle", "registry signature", …
    Schemes  []string // R-SIG-001's scheme names
    Role     string   // publisher, provenance, registry, attestation
    Location string   // where it lives, in the format's words
    Covers   string   // what it covers
    Client   string   // how a client gets it
}

type SignatureCandidate struct {
    Object        SignatureLocator // the original: an item's blob with a locator, or bytes of at most 256 KiB
    Part          int              // the signature within the object (Q-SIG-47)
    Subject       [32]byte         // the SHA-256 of the covered blob
    SubjectPath   string           // or a stored file of the event's repository whose blob is the subject (Q-SIG-47)
    SubjectName   string           // npm: <name>@<version>
    Role          string
    SchemeHint    string
    Source        string           // referrer, referrers_tag, cosign_tag, index_entry, document, embedded, sibling, release (upload is no detector's)
    Location      string           // the attachment's location (R-SIG-004)
    SignedContent SignatureLocator // what a keyless scheme or NuGet hashes: the subject, an entry of it, its unsigned view
    Publisher     []byte           // the publisher statement, a JSON object of at most 4 KiB compact (R-SIG-080); nil for none
}
```

As built (the full block with `SignatureLocator`, `SignatureEvent` and `SignatureContent` is in [architecture.md](architecture.md) R-ARCH-008):
a candidate names its object, its subject and its signed content by a path of the event's repository, by a blob's digest, or as bytes;
the core resolves a path in the event's repository and nowhere else, and drops a candidate whose path holds nothing, which is named
again from the other side when that path is stored ([Q-SIG-47](#q-sig-47--a-detector-names-paths-the-core-resolves-them-in-the-events-repository)).
`SignatureEvent` is a committed item or a document a remote's fill stored, with its content readable bounded from the spool or the
object store; a detector's error never fails the commit. A format without signatures returns `formats.NoSignatures(reason)`.

- `Register` panics for a format whose `Signatures()` is nil, so a format that does not declare does not start, and the test of
  `internal/formats/all` fails ([Q-SIG-43](#q-sig-43--the-contract-gains-a-signature-method-every-format-implements-at-version-8)).
- `ContractVersion` rises to 8, and every format implements the method in the same change.
- **A candidate's publisher statement** (`Publisher`, R-SIG-080, an addition at version 23,
  [ADR-441](../decisions.md#adr-441--a-signature-candidate-carries-the-publisher-statement-its-format-keeps)) is compacted by the core
  (`publisherOf`, [formathost/signatures.go](../../internal/formathost/signatures.go)); one that is no JSON object or longer than
  `MaxSignaturePublisher` (4 KiB) drops its candidate, as a path that holds nothing does.
- **A format adds no list entry for a signature** ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r6): an item that carries a
  signature, a tag that only names a subject's attachments and a document field never become a package or a version of their own; the
  kit holds it.
- **Check 18 of the kit** (`R-ARCH-010 check 18 signatures`, [checks_signatures.go](../../internal/formats/formattest/checks_signatures.go)):
  the declaration has `None` with a reason, or kinds with every field (`Register`'s check, run as check 1), and its roles equal the
  format's row of R-SIG-002 (`TestR_SIG_002_EveryFormatDeclaresItsRowOfTheSpecification` in `internal/formats/all`, which reads the
  table); every fixture case of `Fixture.Signatures` (one per kind at least: a signed sample the fixture builds, committed through the
  in-memory host, or a remote's stored document) makes `Detect` name the expected candidate with its subject and locator; committing the
  case raises no version row whose lead item carries the signature (a signature embedded in its subject's own file, NuGet's, is carried by
  the version's file); a format with `None` detects nothing over every content case. The check cannot be skipped. The test format's
  defects `SignatureVersion` (a signature becomes a version) and `NoSignatureDeclaration` fail it.

Acceptance criteria:

- Unit (the kit, milliseconds per format): check 18 for every registered format and the test format; the two defects fail it.

### R-SIG-023 · OCI: what is detected and read
Priority: **P1** · Covers: BEYOND-034

- **Referrers** (a manifest with `subject`, R-OCI-016): by its `artifactType`, else its config's media type, and its layers' media types:

  | Recognised by | Scheme, role |
  |---|---|
  | `application/vnd.cncf.notary.signature`, a layer `application/jose+json` or `application/cose` | `notation-jws`, `notation-cose`; `publisher` |
  | a layer or artifact type of a Sigstore bundle (`application/vnd.dev.sigstore.bundle.v0.3+json`, `…+json;version=0.x`) | `sigstore-bundle`; `publisher`, or `provenance` for a DSSE envelope whose predicate is SLSA provenance, else `attestation` |
  | `application/vnd.dev.cosign.artifact.sig.v1+json` with simple-signing layers | `cosign-legacy`; `publisher` |
  | a DSSE envelope `application/vnd.dsse.envelope.v1+json` | `cosign-legacy` attestation; `provenance` or `attestation` by its predicate |
  | an SBOM type (`application/spdx+json`, `text/spdx`, `application/vnd.cyclonedx+json`, `+xml`, `application/vnd.syft+json`) and every other artifact type | an attachment of the role `attestation` without a signature (scheme `unknown`) |

- **The referrers tag** `sha256-<64 hex>` (the OCI distribution specification's fallback, written by Notation 1.x by default): an attachment
  of its digest's subject (`source` `referrers_tag`); the index it holds lists referrers that are recognised as above by their descriptors'
  artifact types, unread, and recorded before their manifests are stored (R-SIG-026). A descriptor names no layer, so the tag names less
  than the manifest's own commit, which renames the object
  ([Q-SIG-497](#q-sig-497--a-record-that-names-an-objects-scheme-more-exactly-renames-it-and-checks-it-anew), R-SIG-011):

  | Listed referrer | The tag records | Its manifest's commit names |
  |---|---|---|
  | Notation | `notation-jws` (the descriptor does not tell JWS from COSE, [Q-SIG-496](#q-sig-496--an-object-recorded-before-it-is-stored-is-a-check-that-could-not-run)) | `notation-jws` or `notation-cose`, by its layer |
  | Sigstore bundle, cosign signature | the scheme and role of its artifact type | the same |
  | DSSE attestation (an artifact type of its own) | `unknown`, `attestation`: an attachment without a signature | `cosign-legacy`, the role of its predicate |
  | SBOM, any other | `unknown`, `attestation` | the same |
- **The older cosign tags** `sha256-<64 hex>.sig`, `.att`, `.sbom` (the tag form `<algorithm>-<hex>.<suffix>`, verified in cosign's
  `normalize` of `pkg/oci/remote/remote.go`): each layer of a `.sig` manifest is one signature (`cosign-legacy`, `part` the layer's index)
  whose payload must name the tag's digest; an `.att` layer is a DSSE attestation; an `.sbom` is an attachment.
- **BuildKit's attestation entries** of an index (platform `unknown/unknown`, annotation `vnd.docker.reference.type: attestation-manifest`,
  R-OCI-026): attachments of the role `attestation` of the manifest `vnd.docker.reference.digest` names; they are unsigned and never carry
  the icon.
- The subject of a tag-borne attachment is the digest its name carries, whether or not that manifest is stored; the attachment waits
  (`subject_missing`) until it is.
- **The object of an OCI signature is the manifest that carries it**, and its part is the index of the layer that holds the signature
  (cosign's older layout holds one per layer; Notation, a bundle and a DSSE envelope one, in layer 0): a referrers tag's index names a
  referrer by the manifest's digest without reading it, so the referrer and the tag reach the same signature row
  ([Q-SIG-48](#q-sig-48--an-oci-signatures-object-is-its-manifest-and-signed-content-has-a-locator)). The detector reads the committed
  manifest only, never a layer, and names at most 32 candidates per event.
- A signature's identity names an image reference only in the older layout's payload (`critical.identity.docker-reference`), which cosign's
  specification says is ignored; Quader shows it and judges nothing by it.

Acceptance criteria:

- Unit (`internal/formats/oci`, milliseconds, manifests built by the test): `Detect` names a Notation referrer, a cosign 3 bundle referrer,
  an in-toto attestation referrer, an SPDX referrer, a referrers tag, a `.sig` with two layers (two candidates), an `.att` and BuildKit's
  attestation entry with their roles, subjects and sources; a referrers tag names its Notation referrer `notation-jws`. Unit
  (`TestR_SIG_006_NotationEnvelopesOfAPrivateCAAreValid` of `internal/signatures/scheme/notation`, milliseconds): a COSE envelope named
  `notation-jws` is `valid`.

### R-SIG-024 · OCI: attachments in no list and no count, shown at the image
Priority: **P1** · Covers: quader-only

The owner's reading ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r6): on the wire everything stays as clients expect; in the
UI they appear in no tag or version list and in no count, but at the image.

- **On the wire, unchanged:** the referrers API (R-OCI-016), the tags list (R-OCI-015, which lists `_tags/` items and so the attachment tags
  as every tag), the manifests by tag and digest, `HEAD`. A client pushing the referrers tag or a `.sig` tag stores it and pulls it back.
- **Not a version in a remote and in the upstream catalogue either** (built, [formats/oci.md](formats/oci.md)
  [Q-OCI-268](formats/oci.md#q-oci-268--an-attachment-tag-is-listed-in-no-remote-and-offered-by-no-upstream-catalogue)): a remote's tags are
  cache entries listed by the rules of R-OCI-036, which leave out an attachment tag by the same name rule, also once a client fetched it
  through the remote (cosign verify does) and in a mirror, which lists every tag it stores, the ones the signature fetch stores
  (R-SIG-026) among them; the upstream catalogue of [remote-curation.md](remote-curation.md) R-CUR-007 offers none of an upstream's
  attachment tags as a version, so the Upstream tab, its preview and "download every version" never take a signature for a version;
  it shows them as a flag of the version they belong to and leaves out any other suffix after the digest as well
  ([Q-OCI-353](formats/oci.md#q-oci-353--a-tag-named-by-a-digest-is-no-version-of-the-upstream-catalogue-and-shows-as-a-flag-of-the-version-it-belongs-to)).
- **Not a version** (built: the commit hook of a local push, [hooks.go](../../internal/formats/oci/hooks.go); a remote's tags write no
  version rows) ([Q-SIG-32](#q-sig-32--an-attachment-tag-is-recognised-by-its-name-and-gets-no-version)): a tag whose name is
  `sha256-<64 hex>` or `sha256-<64 hex>.sig`, `.att` or `.sbom` gets no row of `package_versions` (its item is a `_tags/` item without a
  version, like a referrer's manifest). Today such a tag is a version (R-OCI-016's last rule is superseded). So it is in no place that reads
  versions, each checked on 2026-11-21:

  | Place | Reads | Effect |
  |---|---|---|
  | The package's version list, its count and its newest version ([api-and-ui.md](api-and-ui.md) R-API-029) | `package_versions` | not listed, not counted |
  | The search and its suggestions ([security/search.md](../security/search.md)) | packages and versions | not found as a version |
  | The download count and the last download of a version ([storage.md](storage.md) R-STOR-015) | the version's items | not counted for any version |
  | The image scanning ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-033) | every image manifest the format records as an image (`oci_manifests.image`) | a manifest that is an attachment by R-SIG-063 is no image and is `not_covered`, as R-VULN-033 says of a signature; an older cosign signature's manifest carries an image configuration, so R-SIG-063's recognition by its layers is what tells it apart |
  | Retention by version (R-STOR-039, not built) | versions | counted with the image it attaches to (R-SIG-025) |
  | Download limits ([usage-and-limits.md](usage-and-limits.md) R-LIM-007) | requests by route kind | unchanged: a client that fetches a signature spends its budget as for any request |

- **At the image:** the version page of a tag shows the section **Signatures** with the badge of R-SIG-009 and every attachment of the
  manifest the tag points at (and, for an index, of each platform's manifest under its platform), and a section **Attestations and SBOMs**.
  BuildKit's attestation entries leave the version's list of platforms (today `unknown/unknown` rows) and stand there. Built of this: the
  version's data lists them under `attestations` and no longer under `platforms` ([view.go](../../internal/formats/oci/view.go)); the image
  scanning's selection leaves out what R-SIG-063 recognises as an attachment
  ([Q-SIG-104](#q-sig-104--the-image-scanning-leaves-out-what-is-a-signature-in-its-repository), revised). The screens are built (package 4, R-SIG-035).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_024_…`, about 3 s, bytes): an image `app:1.0` with a Notation referrer, a referrers tag and a
  `.sig` tag pushed by the test's client: the package lists one version and counts one; `tags/list` answers `1.0`, `sha256-<hex>` and
  `sha256-<hex>.sig`; the version's signatures answer lists three attachments; the image scanning's selection names one manifest; a
  BuildKit index's attestation entry is in the attachments and not in the platforms.
- Integration (area `ociremote`, `TestR_SIG_026_…`, one request more): after a client's GET of the `.sig` tag through a remote, and in a
  mirror whose signature fetch stored the referrers tag and the `.sig` tag, the version list holds the tag `1.0` alone. Unit
  (`TestR_SIG_024_AttachmentTagsAreNoVersionsOfTheUpstreamCatalogue`, milliseconds): the catalogue of a distribution registry, Docker Hub
  and Quay offers none of an upstream's attachment tags.

### R-SIG-025 · OCI: an attachment follows its image
Priority: **P1** · Covers: BEYOND-016

The owner's reading ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r6): the signature follows its image on delete, cleanup,
copy and mirror.

- **Delete** (R-OCI-018, built: [hooks_remove.go](../../internal/formats/oci/hooks_remove.go) `attachmentsOf`): removing a manifest removes,
  besides its referrers (as today), the attachment tags of its digest of the same name (`sha256-<hex>`, `.sig`, `.att`, `.sbom`) and the
  manifests those tags point at unless another tag or manifest of the name references them, in the hook's transaction and with the same
  refusals; deleting only a tag of the image leaves the image and its attachments.
- **Trash:** an image that goes to the trash takes its attachment tags with it (the cascade's reason, Q-OCI-24); a restore from the trash
  brings them back. Built in the hook (M8-1): the reason `trash` cascades to them as to an image's own tags and keeps the rows; the
  platform's trash can is not built (R-STOR-022).
- **The sweep** of unreferenced blobs and **untagged manifests:** a referrer stays while its subject stays (unchanged); attachment tags are
  tags and keep their manifests.
- **Eviction of a remote's cache** ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-045): evicting a manifest evicts its
  attachments. Built: the removal of a remote's manifest item takes the items of its stored referrers and of the manifests its attachment
  tag documents hold; the tag documents are cache entries and expire by their period
  ([Q-SIG-101](#q-sig-101--evicting-a-remotes-manifest-takes-the-items-of-its-attachments)).
- **Retention and copy** (R-STOR-039 and R-STOR-019, not built): the unit of an image is the image with its attachments; a retention run
  never removes an attachment of an image it keeps and removes the attachments with the image; a copy or a promotion of an image takes its
  attachments. The page that builds them adds the cases of this rule.
- **Mirror** ([formats/oci.md](formats/oci.md) R-OCI-026, built: [mirror_plan.go](../../internal/formats/oci/mirror_plan.go)): the plan of each
  kept top-level manifest asks for its signatures as the background fetch does (R-SIG-026) and stores what it finds; "Referrers are not
  mirrored" is superseded. An attachment tag of the upstream's list is no version of the plan
  ([Q-SIG-99](#q-sig-99--a-mirror-asks-for-the-signatures-of-every-kept-tag-in-every-pass)).

Acceptance criteria:

- Integration (area `ocilocal`, `TestR_SIG_025_…`, about 4 s): deleting `app@<digest>` removes its referrer, its `.sig` tag and their
  manifests and their attachments; a `.sig` manifest that a second tag also names stays. The trash's case waits for the trash can.
  Unit (`internal/formats/oci`, milliseconds): the mirror plan of a tag names its signature requests; the kit holds that every OCI
  signature case follows its image (`SignatureCase.RemoveSubject`).

### R-SIG-026 · Remote repositories: Quader fetches the signatures itself
Priority: **P1** · Covers: BEYOND-015

The owner's decision ([Q-SIG-6](#q-sig-6--signatures-of-remote-content)): for content that came through a remote, Quader fetches in the
background what the format defines as its signatures, so that the badge is right even if no client ever asked; mirror passes take
signatures along.

- **What is fetched** ([Q-SIG-33](#q-sig-33--what-the-background-fetch-asks-for-when-and-how-much)), per format:

  | Format | When | Requests |
  |---|---|---|
  | OCI | a top-level manifest (one a tag names, or one a client pulled by digest that no stored index lists) was stored by a fill or a pass | `GET referrers/<digest>`; `HEAD` of `sha256-<hex>.sig` and `sha256-<hex>.att`; `HEAD` of `sha256-<hex>` only when the referrers API answered 404; then `GET` of each signature or attestation manifest found (at most `signatures.remote.max_manifests_per_subject`, default 4, signature types first) and of its layers up to `max_object_size`; never an SBOM's layers; for a Helm chart's manifest, read from the store, the `GET` of its provenance layer of at most 64 KiB ([formats/oci.md](formats/oci.md) R-OCI-060) |
  | npm | a version's tarball was stored and the version names `dist.attestations` | one `GET` of the upstream's attestations for the version; the keys document once per metadata period |
  | PyPI | a wheel or sdist was stored and the project's stored page names a provenance for it ([formats/pypi.md](formats/pypi.md) R-PYPI-029) | one `GET` of the provenance at the address the page's entry names; none for an entry without |
  | NuGet, Debian, Ansible, Terraform | — | none: the signature comes with what is fetched anyway (the package, the release, the version document, a Terraform version's `SHA256SUMS.sig`, which the fill reads to verify the zip, R-TF-016) |
  | generic | a signature gate would refuse the file and its upstream was not asked (R-SIG-067); without a gate none, and a signature beside a file is a file a client fetches ([formats/generic.md](formats/generic.md) Q-GENERIC-35, Q-GENERIC-3801) | one `GET` for each of the five names of R-SIG-032 beside the file |

- **Refresh:** a top-level manifest's signatures are asked for again when a client's revalidation of its tag finds the tag unchanged and the
  last fetch is older than `signatures.remote.refresh_after` (default 24 h), so a signature added upstream after the image was cached
  arrives within a day of use.
- **A document stored before its file** ([Q-SIG-460](#q-sig-460--a-signature-document-stored-before-its-file-is-detected-again-by-the-run-its-fill-queues)):
  a document that names its file by path (PyPI's provenance, npm's attestations) and that a client read before the file is detected
  against no file and attaches nothing. The run the file's fill queues detects again every document it reads and did not store (current,
  or a `304`), so its signatures attach before the run ends and a gate judges them; with `signatures.fetch: false` the run asks nothing and
  detects the stored document. Built: `DetectedDocument` and `DetectStored` of
  [background_upstream.go](../../internal/formathost/background_upstream.go), read through by the run's upstream in
  [fetch.go](../../internal/signatures/fetch/fetch.go).

  ```mermaid
  sequenceDiagram
    participant C as client
    participant R as remote
    participant J as job signature-fetch
    C->>R: GET f.provenance
    R->>R: stored, detected: no f, nothing attached
    C->>R: GET f
    R->>J: the fill of f queues the run
    J->>R: the provenance: current or 304, not stored by the run
    R->>R: detected again: f is stored, attached
    J-->>C: the run ends, the gate judges f
  ```
- **A signature manifest stored before its layer.** The fetch stores an OCI signature manifest, then its layers, each in a commit of its
  own, and a client reads them in the same order; the check of a cosign, Notation or Sigstore signature that finds its layer missing could
  not run (R-SIG-011, [formats/oci.md](formats/oci.md#q-oci-335--a-provenance-layer-not-stored-yet-is-a-check-that-could-not-run)
  Q-OCI-335), never `malformed`, and the layer's commit makes it due at once with its attempts anew
  ([Q-SIG-474](#q-sig-474--a-signature-layers-commit-finds-its-signature-through-the-manifests-that-name-it)). A layer nobody stores leaves
  it `failed` after the last attempt, retried once a day.
- **A signature manifest the referrers tag lists before it is stored**
  ([Q-SIG-496](#q-sig-496--an-object-recorded-before-it-is-stored-is-a-check-that-could-not-run)): at an upstream without the referrers
  API the fetch stores the tag's index first, whose commit records each listed manifest as an object by its digest, and the manifest after
  it. A check that finds the object without bytes and without a blob row could not run, an attempt spent, and the manifest's commit makes
  it due at once with its attempts anew; a stored manifest whose content is gone is `malformed`. A listed manifest beyond
  `max_manifests_per_subject` is never fetched: it waits as a check that could not run, `failed` after the last attempt and retried once a
  day; a client that pulls it through the remote makes it due at once. An SBOM listed so stays an attachment without a
  signature, never waiting; so does a DSSE attestation until its manifest's commit names its scheme (R-SIG-023, Q-SIG-497).

  ```mermaid
  sequenceDiagram
    participant J as job signature-fetch
    participant R as remote
    participant V as job signature-verify
    J->>R: the referrers tag's index, stored
    R->>V: each listed manifest recorded by its digest, due
    V->>V: no object: could not run, an attempt spent
    J->>R: the listed manifest, stored
    R->>V: due, attempts anew
    V->>V: no layer: could not run (above)
    J->>R: its layer, stored
    R->>V: due, attempts anew
    V->>V: valid
  ```
- **Built** ([signatures_fetch.go](../../internal/formats/oci/signatures_fetch.go), [npm](../../internal/formats/npm/handlers_signatures.go),
  [internal/signatures/fetch](../../internal/signatures/fetch/fetch.go)): the format's data port queues the job `signature-fetch` in the
  transaction that stored the manifest or the tarball (for a generic file the gate queues it, R-SIG-067); the worker runs it with the upstream of the repository for one run
  ([Q-SIG-97](#q-sig-97--the-background-fetch-is-a-job-of-the-worker-with-a-state-row-per-target)).
- **Through the engine** as background requests (`proxy.PriorityBackground`): the token handshake, the circuit, the fetch slots, the egress
  rules apply; the fetched manifests and documents are stored like any (R-OCI-022), and the commit hook detects them (R-SIG-011). It is
  system work: recorded per repository under `system` and charged to no caller's budget and no ceiling
  ([usage-and-limits.md](usage-and-limits.md) R-LIM-001, R-LIM-015); `signatures.remote.requests_per_hour` (default 600 per remote and
  replica) bounds it ([H-1173](../security/artifact-signatures.md#h-1173--the-background-fetch-asks-an-upstream-for-what-no-client-asked)).
- **A client's referrers query** through a remote passes through as today (R-OCI-024); its answer and the manifests the client then fetches
  are stored and detected without a request more.
- **What a remote's version shows** ([Q-SIG-219](#q-sig-219--a-remotes-version-reads-the-document-it-holds-the-version-as)): a remote holds an
  OCI tag as a document and no file (R-OCI-036), so the version's answer and the version list take the tag's subject from that document,
  whose blob is the manifest the tag names: the signatures the manifest's file view shows. A remote's tag that names another manifest than
  the version's metadata (the version read from another repository) asks for its own. The measurement's defect 4, where a remote's version
  listed none of the signatures its fetch had stored. The other formats' remotes hold a version's file as an item (npm's tarball, NuGet's
  package, Ansible's archive, Debian's package), so their versions read their subjects as a local repository's do; a virtual repository
  shows its members' (R-SIG-027).
- **A repository's detail setting** `signatures.fetch` (remote repositories, default `true`) switches the background fetch off for an
  upstream whose limits are tight; it is in the closed section **Signatures** of the repository's settings, never in the creation form.
  The job reads it from the repository document; the member `signatures` of the document accepts it on a remote repository and answers
  `not_applicable` on a local or a virtual one (R-SIG-040, built with package 2,
  [Q-SIG-108](#q-sig-108--the-fetch-switch-waits-for-the-member-of-r-sig-040-and-the-manual-promises-none)). A remote that passes
  artifacts through (`cache.storeArtifacts: false`) fetches nothing whatever the setting says: it stores no signature either
  ([repositories-and-proxy.md](repositories-and-proxy.md)
  [Q-REPO-616](repositories-and-proxy.md#q-repo-616--a-remote-that-passes-artifacts-through-fetches-no-signature-in-the-background)).
- **The configuration** bounds what one run fetches: the job reads `signatures.remote.refresh_after` and `.requests_per_hour`, and hands
  `signatures.remote.max_manifests_per_subject` and `signatures.max_object_size` to the format's fetch in the context of the run
  ([ADR-233](../decisions.md#adr-233--the-background-fetch-hands-its-bounds-to-a-formats-fetch-in-the-context-of-a-run)); a mirror's plan
  runs under the defaults. Every request of a run counts in `quader_signatures_remote_requests_total` (R-SIG-039).
- **What it costs against Docker Hub** (read 2026-11-21 on [Docker's page on pulls](https://docs.docker.com/docker-hub/usage/pulls/)):
  "Using GET emulates a real pull and counts towards the limit. Using HEAD won't"; the limits are 100 pulls per six hours per IPv4 address or
  IPv6 /64 without an account and 200 with a personal account. The `HEAD` requests count nothing; a `GET` of a signature manifest counts
  as a pull; whether the referrers request counts is not stated (it is no manifest URL), and whether Docker Hub serves the referrers API
  was not verified (a 404 sends Quader to the tags). So an unsigned image costs no pull more, an image with an older cosign signature one,
  and at most four with the bound. A mirror of Docker Hub without an account should set `signatures.fetch: false` or an account.

Acceptance criteria:

- Integration (area `ociremote`, `TestR_SIG_026_…`, about 9 s with a worker replica, the OCI stub of R-OCI-035 with a referrers API and
  one without): a pull of a signed image through a remote stores the image's referrers and its `.sig` signature without a client asking;
  against the stub without the API the referrers tag is asked by `HEAD` and the `.sig` found; the stub records `HEAD` requests for absent
  tags and no `GET` for them; with `signatures.fetch: false` nothing is asked, nor by a remote that passes artifacts through (one pull
  more in the same wait). The badge's state after the job is package 2's. Unit
  (`internal/formats/oci`, `internal/formats/npm`, `internal/signatures/fetch`, milliseconds): the requests of a fetch, the bound of four
  manifests, the queueing of a fill, an npm version's attestations only when its entry names them, the budget per hour.
- The same integration test, two requests more and a wait of at most 10 s until the tag's download is counted (the whole test took 42.6 s
  on a loaded machine on 2026-11-22; the addition's share was not isolated): once the tag's download counted, the remote's version answers the image's
  signatures with a badge, and its version list carries the badge. Unit (`internal/api/v1`, `TestR_SIG_034_VersionSignatures`, milliseconds):
  a version read from a local repository and held by a remote whose tag is a document asks the remote's attachments for the manifest and
  its platforms, a virtual repository over both shows the remote's signature, the holders' documents are read in one call, and a remote's
  tag that names another manifest asks for that one. Built.
- A document stored before its file: unit (`internal/formathost`, `internal/signatures/fetch`, milliseconds,
  `TestR_SIG_026_ARunDetectsAgainADocumentItDidNotStore`, `TestR_SIG_026_ARunDetectsTheDocumentsItReads`): a run detects again a
  document its read did not store and not one it stored; without the fetch it detects the stored one, asks nothing and takes no budget.
  Integration (`pypiremote`, a step of R-PYPI-029's case, about 1 s): the provenance read first, then the wheel under the gate is served
  and its attestation attached valid. Built.
- A signature manifest stored before its layer: R-SIG-011's unit and integration cases (`TestR_SIG_011_ARemotesSignatureWhoseLayerArrivesLaterIsChecked`,
  area `ociremote`, about 3 s). Built (OC-10).
- A signature manifest the referrers tag lists before it is stored: integration (area `ociremote`,
  `TestR_SIG_026_ASignatureTheReferrersTagListsIsCheckedOnceItsManifestIsStored`, about 2 s, the OCI stub without the referrers API, cosign
  signatures of about 300 bytes, a key made in the test): read through a remote with the fetch off, the tag's index leaves the listed
  signature `pending` with an attempt spent, never `malformed`, and the manifest's read makes it `valid` at once; with the fetch on and
  `max_manifests_per_subject` 1, the fetched signature is `valid` and the one beyond waits `pending`, its manifest never asked; a listed
  DSSE attestation is `valid` provenance once its manifest is read (R-SIG-011's step, Q-SIG-497, OC-13). Unit: R-SIG-011's
  `TestR_SIG_011_AnObjectNotStoredYetIsACheckThatCouldNotRun`. Built (OC-11).

### R-SIG-027 · OCI virtual repositories
Priority: **P1** · Covers: BEYOND-015

- The referrers of a virtual repository stay the union of its members' (R-OCI-027, Q-OCI-161); the tags list stays the union and holds
  attachment tags.
- The version page of an image through a virtual repository shows the attachments of every member the caller may read the image
  through, in the scope of the virtual repository's project (R-SIG-008), and the virtual repository's gate on the page reads the same
  ([Q-SIG-500](#q-sig-500--a-virtual-repository-reads-the-attachments-of-every-member-the-caller-reads)).
- The background fetch runs at the remote member that stored the manifest.

`cosign sign` through a virtual repository with a local deploy target leaves the signature in the local member and the image in the
remote member that serves it. For each caller, the referrers' union, the version's entry, its gate and a pull's gate read the same
members:

| What | Reads the members | Member that holds only the signature |
|---|---|---|
| Referrers through the virtual repository (R-OCI-027) | the caller may use for the path | in the union |
| The virtual repository's entry of the version | that hold the version, for its subjects; the caller may read the version's paths through, for the attachments | listed under its name; `members` names the holders (not on an endpoint with exposure rules, R-SIG-034) |
| Its gate on the page (R-SIG-073) and at a pull (R-SIG-065) | the caller may read the path through | a trusted signature there passes the image |

A caller who may read the virtual repository and not that member sees the signature nowhere, and the gate refuses the image for them
as it refuses an unsigned one.

Acceptance criteria: integration (area `ocivirtual`,
`TestR_SIG_027_AVirtualRepositoryShowsAndGatesTheAttachmentsOfEveryMemberTheCallerReads`, about 4 s, 12 KiB, a key made in the test):
an image `hub-a` stores with two referrers (its background fetch on: it ends within 5 s of the pull, R-SIG-067) through the virtual repository `docker`, and a cosign signature of its digest, made with
a key the installation trusts, pushed through `docker` into `docker-local`, which never holds the image; `docker`'s gate on. For the
reader, who reads every member, the referrers through `docker` are both members', `docker`'s entry lists `docker-local`'s signature
beside `hub-a`'s referrers and names `hub-a` as its member, its gate passes by that signature, and a pull of the tag is served; for the
guest, who reads `docker` and `hub-a` and not `docker-local`, the signature is in none of them, the gate refuses and the pull is
refused. Unit (`internal/api/v1`, `TestR_SIG_027_AVirtualEntryReadsEveryMemberTheCallerReadsTheVersionThrough`, milliseconds): the entry
asks about the members that do not hold the version at its paths and reads the attachments of those the caller reads them through.
Built: `attachedMembers` of [signatures_views.go](../../internal/api/v1/signatures_views.go), decided by `files.Service.ReadsThrough`, the
question the download's gate asks.

### R-SIG-028 · npm: registry signatures, the keys endpoint, provenance and the attestations endpoint
Priority: **P1** · Covers: BEYOND-021, PKG-NPM-024

The owner's readings ([Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request) r7): nothing Quader does breaks an upstream signature, and
Quader answers the keys and the attestations endpoints. What npm's client does, read on 2026-11-21 in `lib/utils/verify-signatures.js`
of npm and `lib/registry.js` of pacote: it reads a registry's keys first from the public Sigstore TUF repository (target
`<host><path>/keys.json`), else from `-/npm/v1/keys` of the registry URL (404 means no keys); a package from a registry with keys and
without `dist.signatures` is reported missing and the run exits 1; the registry signature is ECDSA over `<_id>:<integrity>`; the
attestations are fetched at the path of `dist.attestations.url` resolved against the registry URL, a keyed publish attestation needs its
key in the keys answer (`EMISSINGSIGNATUREKEY` aborts the run otherwise), and a provenance statement's subject must name the package and
carry the tarball's SHA-512.

- **Detected:** at a remote's fill of a package document, each version's `dist.signatures` entry (`npm-registry`, `registry`, subject the
  version and its tarball by `dist.integrity`, `document` at `<name>#/versions/<v>/dist/signatures/<i>`); the subject row is the SHA-256 of
  the signed message `<name>@<version>:<integrity>` with `subject_name` `<name>@<version>`, which is also the digest the key checks
  ([Q-SIG-50](#q-sig-50--npms-registry-signature-has-its-message-as-its-subject)); a version's attestations
  (`sigstore-bundle`, the provenance as `provenance`, npm's publish attestation as `registry`) when the attestations document is stored at
  `-/npm/v1/attestations/<name>@<version>` ([Q-SIG-51](#q-sig-51--a-remotes-npm-attestations-are-stored-at-the-path-of-their-endpoint)),
  each covering the version's tarball; at a local publish, the provenance bundle `<name>/-/<basename>-<version>.sigstore` (R-NPM-006,
  Q-NPM-58) as `provenance` of the tarball, attached `sibling` (Q-SIG-217).
- **Local publish** keeps refusing trust evidence from clients: `dist.signatures` and `dist.attestations` of the request are removed
  (R-NPM-007, unchanged), because a client must not set what a registry vouches for.
- **The keys endpoint** `GET <registry URL>-/npm/v1/keys` ([Q-SIG-34](#q-sig-34--the-keys-of-a-local-a-remote-and-a-virtual-npm-repository)),
  a `Metadata` route:
  - a **remote** answers its upstream's keys document, fetched from the upstream's `-/npm/v1/keys` and kept for the metadata period, an
    upstream 404 as `{"keys": []}`;
  - a **local** repository answers `{"keys": []}` in stage 1: Quader signs no npm package before stage 2 (d10, R-SIG-043); with stage 2
    it lists the keys of the signing identity while one is current, and `{"keys": []}` while none is (R-SIG-050);
  - a **virtual** repository answers the union of its members' keys by `keyid`, whatever members the caller may read (public keys, the same
    document for every caller).
- **The attestations endpoint** `GET <registry URL>-/npm/v1/attestations/<name>@<version>` (`Metadata`, decided as a read of the version's
  document; [Q-SIG-35](#q-sig-35--npm-attestations-are-served-below-the-registry-url-and-a-local-bundle-only-when-npm-can-verify-it)):
  - a **remote** answers the upstream's attestations for the version, fetched as a document (on a client's request or by the background
    fetch) and kept; a document a client read before the tarball is detected again by the fetch the tarball's fill queues (R-SIG-026,
    Q-SIG-460);
  - a **local** repository answers `{"attestations": [{"predicateType": <the statement's>, "bundle": <the stored bundle>}]}` for a version
    whose provenance bundle verified against the public Sigstore (`valid` under `sigstore-public`), and 404 otherwise: npm verifies
    provenance only against the public Sigstore, so a bundle of the private Sigstore is stored, checked and shown by Quader and not offered
    to npm, which would report it invalid;
  - a **virtual** repository answers those of the member whose version entry wins (R-NPM-030).
- **`dist.attestations.url`** of every document Quader serves (remote, virtual, and a local version with a servable bundle) is
  `<serving registry URL>-/npm/v1/attestations/<name>@<version>`, so its path reaches the serving repository (R-NPM-027's plan, now
  specified); `dist.attestations.provenance` passes unchanged, and is set for a local version only when the bundle is served.
  `dist.signatures` passes through byte for byte: the signed string holds no URL.
- **Shown:** the registry signature as **Origin confirmed by registry** with the key's ID and owner (`registry.npmjs.org` under the
  shipped `npmjs` anchor); the provenance as the badge's evidence with its builder, source repository, ref and workflow from the
  certificate.
- **Built** ([handlers_signatures.go](../../internal/formats/npm/handlers_signatures.go)): the two routes (`npm.keys.get`,
  `npm.attestations.get`, `Metadata`, every class) with the answers above; the remote stores both documents through the engine and the
  fill of a package document queues the fetch of the keys once a day; the rewrite of `dist.attestations.url`
  ([rewrite.go](../../internal/formats/npm/remote/rewrite.go)). Since 2026-12-12 a local version's document names `dist.attestations`
  (`url` and `provenance.predicateType`) while the endpoint serves its bundle, rendered from the verdicts the store holds (`provenanceOf`,
  [handlers_document.go](../../internal/formats/npm/handlers_document.go)); the signature job raises the package's revision in the
  transaction that writes such a verdict ([npmsign/provenance.go](../../internal/signing/npmsign/provenance.go)), so the rendition, the
  ETag and a virtual repository's merge, all keyed by the revision, follow it
  ([Q-SIG-103](#q-sig-103--an-npm-local-document-carries-no-distattestations-in-stage-1), revised). What the documents follow:

  | Change | What the endpoint reads | What raises the package's revision |
  |---|---|---|
  | A check's verdict, a check that could not run, a signature waiting for its subject | the verdict | the job's write of it |
  | An anchor, a block or the switch of `sigstore-public`, for a valid provenance | its installation trust row; the switch at once | the trust step's batch that writes the row |
  | The same change, for a provenance held to another repository (R-SIG-084), which has no trust row | the blocks and the switch, at once | the trust step that the change woke, once per anchor epoch (`followHeld`, `signature_settings.held_epoch`) |

  What the endpoint reads at once (a block of a held provenance, the switch) the document follows when the trust step the change woke
  has run, seconds later; a client in between meets a 404 its document announced, and its `npm audit signatures` fails. The owner kept
  that window on 2026-12-15 ("(a) Fenster lassen"). The publish guide
  ([publish.md](../../internal/formats/npm/guide/publish.md)) says what is kept, what is served and when `npm audit signatures` checks it.
- **What it costs** (measured on 2026-12-12 with `TestR_NPM_010_ThousandVersions`, a package of 1,000 versions, 1.5 MiB, on a
  developer machine beside other builds; the median of five runs' medians, without the read of the verdicts and with it):

  | Request | Without | With |
  |---|---|---|
  | From the cache (warm) | 5.6 ms | 6.4 ms |
  | `304` | 4.3 ms | 4.8 ms |
  | A miss (rendered) | 58.7 ms | 69.0 ms |

  A hit and a `304` run the same code in both: the verdicts are read only behind a miss, so their difference is the machine's. A miss
  reads the verdicts of the 1,000 versions' bundle paths in one statement, about 10 ms within a spread of 45 to 108 ms.
- **Held to the package's repository** (R-SIG-084, built): a provenance whose certificate names another source repository than the
  version's `repository` reads **Invalid signature**; what npm's clients get stays as above.
- **Through a virtual repository with a remote member, a local package reads as missing a registry signature** to `npm audit signatures`
  while Quader has not signed it (R-SIG-050).

Acceptance criteria:

- Unit (`internal/formats/npm`, milliseconds): `Detect` over a stored document with `dist.signatures` and over a publish with a bundle; the
  keys answers of the three classes; the rewritten `dist.attestations.url`.
- Integration (area `npm`, `TestR_SIG_028_…`, about 3 s, the npm stub serving keys and a version's attestations): through `npm-remote` the
  keys endpoint answers the stub's keys and the attestations endpoint the stub's, each stored once for two requests; through `npm-all`
  the keys are the union and a local member adds none. Built since: the stub serves left-pad's recorded documents with the registry
  signatures of registry.npmjs.org's own key, and the job reads them valid by the keys the remote announces; a local bundle under the
  public root (`TestR_SIG_028_ALocalDocumentNamesTheProvenanceTheEndpointServes`, about 1 s after the stack): named and served in
  `npm-local` and `npm-all`, held to another repository in `npm-claims` and named alike, and named in none of them once its signer is
  blocked.
- Unit (`internal/signatures/job`, milliseconds): the follower runs around every write of a verdict or trust rows, and the trust step
  follows the held provenances once per anchor epoch (`TestR_SIG_028_…`).
- End to end (the existing set `e2e (npm)`, one case, about 5 s, bytes): `npm audit signatures` passes for a package of the npm test upstream
  installed through `npm-remote`, with the test upstream's key served at `-/npm/v1/keys`. Built as R-SIG-050's case: left-pad of the
  test upstream, installed through a remote of its own and a virtual repository, verifies by the key its remote announces. A local
  provenance (`TestNPMSignatures_R_SIG_028_…`, one client run, about 3 s): abbrev@3.0.1 of registry.npmjs.org with its provenance bundle, published to
  `npm-local` and installed from it, prints "1 package has a verified attestation" and exits 0. npm verifies a provenance only against
  the public Sigstore's root from its TUF repository, so a bundle of the tests' virtual Sigstore cannot stand in.

### R-SIG-029 · NuGet: the signature inside the package
Priority: **P1** · Covers: quader-only

- **Detected** at the commit of every `.nupkg` (a push, a fill): a `.signature.p7s` entry is the primary signature (`nuget-cms`, the author's
  `publisher`, a repository's `registry`) and each repository countersignature a `registry` signature of its own (`part` 1, …), attached
  `embedded` to every repository that holds the blob (R-SIG-004). The package stays byte for byte as received (R-NUGET-005).
- **Read and checked** by R-SIG-005 and R-SIG-006: the unsigned-package hash reads the package once.
- **Trust:** nuget.org's countersignature under the shipped `nuget-org` anchor at the time its timestamp proves under
  `nuget-org-timestamping` (R-SIG-017); an author's signature under a public code-signing CA is **Signed · signer not trusted** until an
  administrator adds the CA (d4); one of the private CA under its anchor.
- **No `RepositorySignatures` resource** (verified: the service index lists none, `TestR_SIG_029_…` of `internal/formats/nuget`;
  [Q-SIG-36](#q-sig-36--nuget-lists-no-repository-signatures-resource)): the resource announces the
  certificates a source signs with itself ([NuGet's API reference](https://learn.microsoft.com/en-us/nuget/api/repository-signatures-resource));
  Quader signs no NuGet package (d10), and a pass-through of nuget.org's resource would bind packages of a virtual repository to one member's
  certificates. A client checks author and nuget.org signatures through its own trust and `trustedSigners`, as against Quader today.
- **Shown:** the author's signature as the badge's evidence; nuget.org's countersignature as **Origin confirmed by registry**.

Measured on 2026-11-21 (R-SIG-042): an author's signature of `dotnet nuget sign` (SDK 10.0.403) and the signatures of a nuget.org package
both read `malformed`, "the .signature.p7s is no CMS SignedData": their signer is named by `subjectKeyIdentifier`, which the built parser
does not take. `dotnet nuget verify` passes on the same bytes downloaded from Quader. Repaired: the CMS of a NuGet signature, its
countersignatures and their timestamps are read by code of this repository that takes both forms of a signer
([Q-SIG-216](#q-sig-216--quader-reads-nugets-cms-itself-and-a-signer-named-by-its-key)), and a chain that ends in a root signed with SHA-1, as
nuget.org's older repository certificate's does, is no longer `weak_algorithm`
([Q-SIG-218](#q-sig-218--a-self-signed-roots-own-signature-is-not-judged)); the two signatures of the measurement are the unit test's
fixtures and read `valid`.

Acceptance criteria:

- Unit (`internal/signatures/scheme/nugetcms`, milliseconds, packages signed by the test with digitorus/pkcs7 and a test timestamp authority):
  an author signature with a timestamp, a repository countersignature, a package whose bytes changed after signing (`digest_mismatch`), a
  countersignature over another signature value (`signature_mismatch`); the same signatures with every signer, the timestamp authority's
  included, named by its subject key identifier (a leaf without the extension by the SHA-1 of its key), also in BER with indefinite lengths,
  and one whose key identifier names no certificate of the signature (`chain_broken`). Built.
- Unit (the same package, milliseconds, the real tools' signatures as fixtures in `testdata/`, 35 KiB together): two toy packages
  `dotnet nuget sign` of the .NET SDK 10.0.403 signed on 2026-11-23 with leaves of a throwaway root, one naming its signer by its key and one
  (a leaf without the key identifier extension) by issuer and serial number, each read `valid`, `publisher`, `author`, and `invalid` with one
  byte of the signature value changed (`signature_mismatch`) or an entry added after the signing (`digest_mismatch`); in `trust` both are
  internal under their root and untrusted without it; the `.signature.p7s` of `Microsoft.Extensions.Primitives` 8.0.0 as nuget.org serves
  it: Microsoft's author signature and nuget.org's repository countersignature each find their certificate by its key, build and check their
  chain (nuget.org's ends at a root signed with SHA-1), verify, and carry one verified timestamp of DigiCert, and the whole check of each part
  reaches the package's hash. Built.
- Integration (area `signatures`, `TestR_SIG_029_…`, about 2 s): a package signed by the private CA pushed to a local NuGet repository reads
  `internal` under the private CA's anchor and its bytes are served unchanged.

### R-SIG-030 · Debian: the index is signed, the package is not
Priority: **P1** · Covers: quader-only

- **Detected** when a remote stores a release document: each OpenPGP signature of `InRelease` and of `Release.gpg` (`openpgp`, `registry`,
  `source` `release`, subject the release document) ([formats/debian.md](formats/debian.md) R-DEB-019).
- **Checked** with the keys of anchors and, for the integrity check alone, with `deb.upstreamKeys` (R-SIG-006). `deb.upstreamKeys` stays what
  it is, the remote's own condition for storing a release (R-DEB-020), and is no anchor
  ([Q-SIG-31](#q-sig-31--debians-upstream-keys-stay-the-remotes-condition-and-are-no-anchor)): a writer of the repository's settings does not
  decide what reads as trusted elsewhere.
- **Coverage:** a package is covered by a release when the release names an index file that names the package's SHA-256; the format answers
  it through its data port (`Covering`, the rows of R-DEB-023). Built: the optional `formats.SignatureCoverage` of the format answers it for
  a remote from the parsed rows by the file's path and SHA-256 ([covering.go](../../internal/formats/deb/covering.go),
  [Q-SIG-105](#q-sig-105--debians-coverage-is-an-optional-interface-of-the-format-over-the-remotes-parsed-rows)). The details of a `.deb` say "apt checks the signature of the index, not of the
  package", and list each covering release with its suite, its `Date`, its signer and its trust (Debian's archive keys under the shipped
  anchors read **Verified · public**). No badge (R-SIG-009).
- **`verified_by`** of `deb_remote_releases` (today in no answer) is the release's signer in the signatures answer (R-SIG-034).
- **Local and virtual repositories** sign their indexes with their own keys (R-DEB-016, R-DEB-025): the details of a package of such a
  repository say "Index signed by this repository's key <fingerprint>"; Quader checks no signature it made itself
  ([Q-SIG-31](#q-sig-31--debians-upstream-keys-stay-the-remotes-condition-and-are-no-anchor)).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_030_…`, about 3 s, the Debian stub of R-DEB-035 signing with key A): with A as an OpenPGP anchor a
  `.deb` fetched through `debian` lists its covering release as `internal`; without the anchor and with A in `deb.upstreamKeys` as `untrusted`
  and still served.

### R-SIG-031 · Ansible Galaxy: `signatures[]` of a remote and of a local version
Priority: **P1** · Covers: quader-only

- **Detected** at a remote's fill of a version document: each entry of `signatures[]` (`openpgp`, the armored signature as the object,
  subject the collection archive by `artifact.sha256`, `document`); `registry` when the entry names a `signing_service`, else `publisher`
  ([Q-SIG-37](#q-sig-37--ansible-signatures-of-a-local-version-arrive-through-the-management-api)).
- **Checked** when the archive is stored: the signature over `MANIFEST.json`, then `MANIFEST.json`'s SHA-256 of `FILES.json` and
  `FILES.json`'s SHA-256 of every file against the archive's entries, as `ansible-galaxy collection verify` does; a mismatch anywhere is
  `invalid` (`digest_mismatch`). Before the archive is stored the signature waits `subject_missing`.
- **A local version** accepts detached signatures through the management API (R-SIG-034, built:
  [ansible_signatures.go](../../internal/api/v1/ansible_signatures.go), [signatures_store.go](../../internal/formatdata/ansible/signatures_store.go)):
  `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{collection}/versions/{version}/signatures` with
  `{"signature": "<armored OpenPGP signature of MANIFEST.json>"}` (`collection` is `<namespace>.<name>`, as the tombstones' operation names
  it), at most 16 per version (409 `signature_limit_reached`), decided as a publish of the version is: `deploy` on its archive's path and the
  collection's ownership (R-AUTHZ-018, [Q-SIG-610](#q-sig-610--a-change-of-an-ansible-versions-signatures-asks-the-collections-ownership-in-its-transaction)),
  403 `package_owned_by_other_owner` whether or not the version exists; it is checked before it is stored as
  far as no key is needed: one signature packet within the bounds, an issuer fingerprint, and the prefix of the hash it signs against the
  version's `MANIFEST.json` (an invalid one answers 422 `signature_invalid`); the check with an anchor's key is the job's, and one whose key no
  anchor has reads `no_key` ([Q-SIG-102](#q-sig-102--a-posted-ansible-signature-is-checked-without-a-key-and-recorded-for-the-job)).
  A version 3 signature, which names its key by the key ID alone, is refused there as `signature_invalid` (as is a version 4 one without
  the issuer fingerprint subpacket), because this path serves and removes a signature by its key's fingerprint, and no producer of a
  version 3 Ansible signature is known. It is served
  in `signatures[]` as `{"signature", "pubkey_fingerprint", "signing_service": null}`, a second signature of the same key replaces the first,
  and it is removed with `DELETE …/signatures/{fingerprint}` (`delete` on the archive's path and the same ownership). Each writes an audit event in its transaction:
  `ansible.signature.added` (`name`, `version`, `fingerprint`, `replaced`) and `ansible.signature.removed` (`name`, `version`,
  `fingerprint`), never the signature itself ([Q-SIG-107](#q-sig-107--posting-and-removing-an-ansible-signature-are-audit-events-of-the-format)).
  `ansible-galaxy` has no command to upload a signature; a CI job uses its token on this operation, and the screens call it from the upload
  dialog of a gated repository and from **Add signature** on a refused version's page (R-SIG-074, [formats/ansible.md](formats/ansible.md)
  Q-ANS-145). Through a virtual repository the signature is stored in its deployment target, decided there as a publish through the virtual
  repository is (`deploy` on the version's archive in the target, its patterns and the collection's ownership there, [virtual_gate.go](../../internal/formats/ansible/virtual_gate.go)
  `SignatureTarget`); a virtual repository without a target is refused as its publish is. Q-ANS-14 is superseded in part.
- A virtual version document carries the signatures of the member whose document it serves (R-ANS-013, unchanged).

Measured on 2026-11-21 (R-SIG-042): `ansible-galaxy collection install --keyring … --required-valid-signature-count +1` and `collection
verify` pass on a posted signature, and refuse an unsigned version (`Signature verification failed for 'sigm.unsigned': no successful
signatures`); without the `+` an unsigned version installs. A signature posted right after the publish stays in `signatures[]` but leaves
the signature store when the worker's discovery reaches the archive, so the version reads **No signature**. Repaired: the archive's batch
speaks for the detectors' sources and the posted signature's attachment is `upload`, which it no longer replaces
([Q-SIG-217](#q-sig-217--a-batch-replaces-the-attachments-of-its-own-sources-only)); not measured again with `ansible-galaxy`.

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_031_…`, about 3 s, the Galaxy stub serving a collection signed with key A): through `galaxy` the
  version's signature reads `internal` with A as an anchor after the archive is stored, and `invalid` for an archive whose `FILES.json`
  names another digest (package 2's check).
- Integration (area `ansiblelocal`, `TestR_SIG_031_ASignaturePostedForALocalVersionIsServed`, about 2 s, a release key made by the test): a
  signature posted to `ansible-local` is served in the version document with its fingerprint and recorded with the source `upload`; one of
  other content answers 422; a reader may not post; the worker's discovery run in process over the archive, and the removal of what has no
  attachment, leave the posted signature's attachment, row and object (Q-SIG-217); a caller with `deploy` and `delete` that does not own the
  collection adds and removes none; the removal empties `signatures[]`; the post and the
  removal each wrote their audit event with the fingerprint. Unit (`internal/formats/untrusted`, milliseconds):
  the facts of a real signature read without a key and its hash prefix against other content. Unit (`internal/formatdata/ansible`,
  `TestR_SIG_031_APostedSignatureWithoutAFingerprintIsRefused`, milliseconds, packets of half a kilobyte the test signs): a version 3
  signature and a version 4 one without the issuer fingerprint subpacket answer `signature_invalid`.
- Integration (area `ansiblevirtual`, `TestR_SIG_031_ASignaturePostedThroughAVirtualRepositoryIsStoredInItsTargetAndLetsTheGatePass`, about
  5 s with the stub and a worker, a key made by the test as an anchor): a version published through a gated virtual repository is refused
  through it, its signature posted through the virtual repository is stored in the target and the archive is then served; a virtual
  repository without a target refuses the post. Unit (`internal/formats/ansible`, milliseconds,
  `TestR_SIG_031_ASignatureThroughAVirtualRepositoryIsDecidedAndStoredInItsDeploymentTargetAsAPublishIs`): the decision on the target's
  archive, a refusal there, 405 `no_deploy_target` without a local target.

### R-SIG-032 · Generic repositories: a file beside the file
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-8](#q-sig-8--generic-files)): a sibling file is a signature by its name of the file of the same directory.

- **Names:** `<file>.asc`, `<file>.sig`, `<file>.sigstore.json`, `<file>.jws.sig`, `<file>.cose.sig`; the longest suffix wins (`a.jws.sig` is
  Notation's of `a`, not a `.sig` of `a.jws`).
- **The scheme is read from the content** ([Q-SIG-38](#q-sig-38--a-generic-siblings-scheme-is-read-from-its-content)): an armored or binary
  OpenPGP signature packet; a Sigstore bundle; a Notation JWS or COSE envelope; for `.sig` also the base64 raw signature of `cosign sign-blob`
  with a key (`public-key`, checked against the public-key anchors); anything else is **Scheme not supported** with "detected, scheme
  unknown". The name finds the file and never the scheme: a `.cose.sig` or `.jws.sig` whose content is no envelope is unknown too. The
  scheme is only the detector's guess of which verifier runs; what the gate passes is what that verifier read (R-SIG-063).
- **Either order:** the signature file committed before its file waits `subject_missing`; a file replaced by other bytes makes its signature
  `invalid`, and its new bytes are checked again; a signature file deleted removes its attachment.
- **Shown:** the signed file carries the badge; the signature file stays a downloadable file, listed with "Signature of `<file>`".

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_032_…`, about 3 s, files of a kilobyte): `tool.tar.gz` with `.asc` (release key), `.sigstore.json`
  (private Sigstore) and `.jws.sig` (private CA) beside it shows three signatures; `.sig` holding minisign's text reads "Scheme not supported";
  replacing `tool.tar.gz` makes all three `invalid`.

### R-SIG-033 · The Bastion
Priority: **P1** · Covers: quader-only

- The Bastion serves the signatures a client asks for through the mirrored URL space ([bastion.md](bastion.md)) like any document: the
  referrers answer and the attachment manifests of OCI, npm's keys and attestations, a NuGet package, a Debian release, an Ansible version
  document, a generic sibling file. The new npm routes are `Metadata` routes and the same for every caller, so it caches them as `shared`.
- It verifies nothing and shows nothing: it has no UI. A block or an anchor change does not reach it, because it serves bytes, not verdicts.

Built of this: the two npm routes are `Metadata` routes of every class, so the main installation marks their answers `shared` for a full
reader (R-BAS-013); the kit's check 12 holds that they are the same for every such caller.

Built on 2026-12-14 by RS-22: the Bastion's case, with the npm stub's signature documents in the Bastion's integration area; the Bastion
needed no change.

Acceptance criteria: integration (area `bastion`, about 1.1 s, two documents of about 150 bytes): `-/npm/v1/keys` and an attestation
document of `npm-remote` are served by the Bastion to two full readers, forwarded with content once each and fetched from the upstream once
each. *As built:* `TestR_SIG_033_TheKeysAndAnAttestationAreServedOnceForTwoCallers`.

## API and screens

### R-SIG-034 · The API
Priority: **P1** · Covers: quader-only

The operations, in `api/openapi.yaml` under the tag `signatures` ([Q-SIG-44](#q-sig-44--the-api-and-the-screens)):

| Method | Path | What | Permission |
|---|---|---|---|
| GET | `/api/v1/packages/{packageId}/versions/{version}/signatures` (`?repository=`) | Per readable repository holding the version: `state` (the badge), `stale`, and every signature of its files and, for OCI, of its image and platforms: `role`, `scheme`, `state`, `reason`, `trust` (`public`, `internal`, `untrusted`, `blocked`, `expired`) with the anchors' titles, `signer`, `issuer`, `identity`, `ci` (a CI job's claims from the certificate), `keyIds`, `claimedAt`, `provenAt`, `timeProof`, `receivedAt`, `certificateNotAfter`, `log` (index, integrated time), `predicateType`, `source`, `location`, `original` (a link to download the object); `attestations` (OCI); `covering` (Debian); `origin` (R-SIG-010) | `read` on a repository that holds it, or `content:metadata-read` |
| GET | `/api/v1/projects/{projectKey}/repositories/{repoKey}/signatures?path={path}` | The same for one stored file | as the item (R-STOR-016) |
| GET | `/api/v1/signatures/objects/{sha256}` | The original bytes of a signature object, with its media type | `read` on a repository that holds an attachment of it, or `content:metadata-read`; `404` otherwise |
| GET, PATCH | `/api/v1/signatures/settings` | `{"projectAnchors", "anchorEpoch", "version", "updatedAt", "updatedBy", "trustRoot": {"source", "fetchedAt", "checkedAt", "tufVersion", "heldRootVersion", "heldNpmKeysVersion", "lastError", "lastErrorAt"}, "backlog": {"pending", "stale"}}`; `PATCH {"projectAnchors": true}` with `If-Match` | read `settings:read`; write `security-settings:write` and a recent authentication |
| GET, POST | `/api/v1/signatures/anchors` (`?scope=shipped\|configuration\|installation\|project`) | List and create anchors of the installation; a create names `key`, `title`, `kind` and the kind's member (R-SIG-015) | read `settings:read`; create `security-settings:write` |
| GET, PATCH, DELETE | `/api/v1/signatures/anchors/{id}` | One anchor; `PATCH` changes `title`, `note`, the material and `enabled` (only `enabled` for a shipped one); `409 anchor_managed` for a shipped or configuration anchor's other members | as above |
| GET, POST | `/api/v1/projects/{projectKey}/signatures/anchors` | A project's anchors, each with `applied`; a create while the switch is off answers `403 project_anchors_disabled` | read: the project's members; write: its Owner, `security-settings:write` |
| PATCH, DELETE | `/api/v1/projects/{projectKey}/signatures/anchors/{id}` | | as above |
| GET, POST | `/api/v1/signatures/blocks` | Blocks of R-SIG-020 | read `settings:read`; write `security-settings:write` |
| DELETE | `/api/v1/signatures/blocks/{id}` | Lifts a block | `security-settings:write` |
| GET | `/api/v1/signatures/findings` | Invalid signatures and the signatures of blocked signers, with the artifacts and repositories that hold them; filters `kind` (`invalid`, `blocked`), `repository`, `q`; cursor paging (R-API-010) | `content:metadata-read`; a caller with `read` on some repositories sees those |
| POST, DELETE | `/api/v1/projects/{projectKey}/repositories/{repoKey}/ansible/collections/{namespace}/{name}/versions/{version}/signatures[/{fingerprint}]` | R-SIG-031 | `deploy` / `delete` on the version's archive, and the collection's ownership |

- The findings of a repository the caller does not read and of a name no repository has are the same empty page
  ([Q-API-630](api-and-ui.md#q-api-630--a-filter-by-a-repository-no-one-has-is-the-empty-page-of-a-hidden-one)).
- A finding is listed under the filter `repository` where the caller sees a file of it there
  ([Q-MAL-26860](malware-scanning.md#q-mal-26860--a-filter-of-the-finds-is-met-by-a-file-the-caller-sees)).
- The findings and a signature's original leave out what a request's examination stored and nobody decided yet, for a caller who does not
  decide the remote's requests, a holder of `content:metadata-read` included
  ([Q-MAL-178](malware-scanning.md#q-mal-178--what-shows-a-stored-file-through-malwares-scope-withholds-what-an-examination-keeps)); the
  original of a signature held only there answers `404`. They leave out what a remote stored of a globally claimed name the same way, for a
  caller who does not manage the remote ([Q-MAL-26850](malware-scanning.md#q-mal-26850--what-shows-a-stored-file-through-malwares-scope-leaves-out-a-claimed-name-of-a-remote)).
- **Built** ([http-api.md](../developer/http-api.md)): every operation of the table, the Ansible operation of R-SIG-031 with the formats'
  package. The version list carries the member per row from one statement for the page's files and one count per project of the rows'
  repositories, none per row. `covering` lists the releases Debian's coverage port names (`formats.SignatureCoverage`) with the
  signatures attached to each in the repository, its state read as a publisher's would be. An anchor's and a block's `{id}` in a path is digit text. The settings carry `enabled` (signatures.enabled) besides the table's
  members; a project's list carries the switch (`projectAnchors`) and, under `installation`, the installation's applied anchors without
  their material, note, creator and number of signatures, because a member holds no `settings:read`
  ([Q-SIG-123](#q-sig-123--the-api-the-project-list-the-virtual-members-and-the-original)). An Owner's removal of a project anchor while the
  switch is off answers `403 project_anchors_disabled`; an administrator removes one whatever the switch says.
- **The member `signatures` of a stored file and of a version** (the items API, a version's files, a version's summary in the package
  views and the rows of the version list): `{"state", "stale"}` with `state` one of `verified_public`, `verified_internal`, `untrusted`, `invalid`, `not_checked`,
  `check_failed`, `unsupported`, `none`, and `untrustedReason` (`signer_unknown`, `signer_blocked`, `expired`) exactly beside `untrusted`,
  as in the reports and a covering document
  ([Q-SIG-8370](#q-sig-8370--every-answer-with-the-badges-state-says-why-it-is-untrusted));
  absent for a folder and while `signatures.enabled` is false; the version list carries it per version for the badge.
- **Through a virtual repository** the two reports name the member that holds the file or the signature; on an endpoint with exposure
  rules the name is the addressed repository's ([endpoints.md](endpoints.md) R-EP-018), `members` is empty, and Quader's receipt of a
  member's file is left out unless a rule of the endpoint is on the member (R-SIG-054).
  Stage 3 adds `refused` and `refusedReason` while a gate applies (R-SIG-073).
- Every text a signature carries (a subject, a user ID, an identity, a predicate) is shown as text and never as markup.
- **The format descriptor** of `GET /api/v1/formats` carries `signatureKinds` (`name`, `role`): the kinds of the format's declaration
  (R-SIG-022), which the details of a version without a signature name ([Q-SIG-127](#q-sig-127--the-format-descriptor-names-the-kinds-of-signature-its-format-knows)).
  Built with package 4 (`TestR_SIG_009_FormatDescriptorNamesTheSignatureKinds`).

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_034_…`, about 2 s): the operations of the table answer as stated for the callers of R-SIG-021;
  `GET …/items?path=` of a signed file carries `signatures.state`.

### R-SIG-035 · The badge and the details at a version, a file and an image
Priority: **P1** · Covers: quader-only

The owner's request: signed artifacts carry an icon, and time, issuer and every other piece of metadata are shown. Following "simple by
default, details on demand" ([CLAUDE.md](../../CLAUDE.md)): the plain user sees one badge and one sentence; the details are one click away.

- **The badge** stands beside the version in the version list, in the version page's header and beside a file on its page and in the Files
  tab: a shield mark with the words **Verified · public**, **Verified · internal**, **Signed** with the reason or **Invalid signature**
  ([Q-SIG-44](#q-sig-44--the-api-and-the-screens)). Green is used only for the two verified states (the owner's rule: green only for a
  positive status); **Signed** is neutral; "Invalid signature" is red. Without a badge nothing is drawn. The untrusted
  state's badge says **Signed** and "signer not trusted", "signer blocked" or "expired" follows it as muted text (in a list's cell on the
  cell's second line), the same wherever the badge stands
  ([Q-SIG-8370](#q-sig-8370--every-answer-with-the-badges-state-says-why-it-is-untrusted));
  it wraps between its words, since the longest as one pill was
  wider than a file's cell at 390 px in German and a badge does not break
  ([Q-UI-1076](api-and-ui.md#q-ui-1076--a-status-too-long-for-a-pill-puts-its-verdict-on-the-badge-and-the-rest-after-it)). In a
  version's cell of the version list a verified state's badge says **Verified** and its scope ("public", "internal") follows as the line
  under the version ([Q-UI-2106](api-and-ui.md#q-ui-2106--a-versions-cell-says-a-verified-signatures-scope-under-the-version-not-on-its-badge));
  an image's tags keep the whole words. A fact or a sentence names the state with its whole words.
- **The details** (a section **Signatures** of the version page, of the file page, and at an OCI image) list each signature: the kind in
  plain words ("Publisher signature · Sigstore, keyless", "Origin confirmed by registry", "Provenance attestation"), the signer, the issuer,
  when it was signed and what proves it ("proven by the transparency log", "proven by a timestamp", "received by Quader"), the trust anchor
  and its scope, the certificate's validity ("valid for 10 minutes at signing; covered by the log entry", "expired on 30 Apr 2027"), for a CI
  job its project, ref and pipeline, and **Download** of the original; a state's sentence ("The signature matches the content. No trust
  anchor knows this signer.", at a registry's signature the first sentence alone, "The signature does not match the content.", "Quader does
  not accept this signature: it relies on a key or a hash algorithm that is too weak to trust." for the reason `weak_algorithm`
  ([Q-SIG-3440](#q-sig-3440--a-weak-key-is-called-weak-in-every-trust-anchor-and-a-weak-signatures-words-name-no-algorithm)), "The signature matches the content but has expired: it is past the end date its signer set." for the trust state
  `expired`, with that date as **Valid until** (R-SIG-007), "Not
  verified: the artifact holds files this signature does not cover." for `content_uncovered`, the files named in the technical details, and
  "Scheme not supported." for every other of `unsupported` (Q-SIG-542), "No signature found. Signatures this format knows: Notation,
  cosign."). A block shows its date and reason.
- **Origin:** the file's and version's details carry **Uploaded by** (a user, a service account, or "CI job <project path> · <ref> ·
  pipeline <id>" with `ref_protected`) or **Fetched from** the remote's upstream and time (R-SIG-010); to a reader the address is not told
  to, the line reads "Fetched from the remote's upstream" with the time, and to a reader who is not shown who uploaded, "Uploaded" with
  the time (Q-SIG-2240). A receipt's details name the kind of account alone: "Uploaded by a user", "Uploaded by a service account",
  "Uploaded by a CI job", "Uploaded without signing in", and "Uploaded" where no kind was recorded. The commit a CI job built from
  stands as the word "commit" with its hash behind the button "Commit of the build", never cut into the line ([api-and-ui.md](api-and-ui.md)
  R-UI-283).
- **OCI:** the image's section lists signatures and, apart, **Attestations and SBOMs** with their types and sizes (R-SIG-024).
  In the lists by content of an image ([api-and-ui.md](api-and-ui.md) R-UI-052 and R-UI-110, the opened image in the content list and the
  package's page, one row per manifest, Q-UI-1130) the badge stands on the image's row, after its tags: the signatures of a manifest
  are the image's, whichever of its tags leads the row; the API carries them as the leading version's `signatures` (R-SIG-034).
- The screens are rendered and looked at before they land (rule 11 of the plan): light and dark, wide and narrow, a version of each of the
  four states, one with seven signatures and long identities, a Debian package with its covering release, a generic file with three
  siblings, and a version with no signature.
- **Built** (package 4, [Q-SIG-124](#q-sig-124--a-versions-details-are-a-tab-signatures-and-the-badge-opens-it) to
  [Q-SIG-126](#q-sig-126--a-files-page-carries-the-badge-as-a-fact-and-the-details-in-a-closed-section)): the badge
  (`quader-signature-badge`) beside the version in the version list, in the version page's header (a link to the tab) and in a column
  **Signature** of the Files tab while a file carries one; the version page's tab **Signatures** (per holding repository); a file's fact
  **Signature** and its closed section **Signatures**; the details (`quader-signature-report`) with the state's sentence (a badge that
  fell because every counting signature's signer is blocked names the block, its date and its reason, instead of saying that no anchor
  knows the signer), the origin, each signature's kind,
  signer, issuer, identity, time and its proof, certificate, trust anchors or block, a CI job's claims, **Download original**, the
  technical details in a fold, Debian's covering releases and an image's **Attestations and SBOMs** in a table; a generic signature file's
  **Signature of**. Rendered with the seed of the renders (`web/e2e/renders/signatures.ts`): the versions of `chart-render-kit` in every
  state, the image `portal/web` with two signatures, a provenance, an SBOM and an attestation of a scan, an npm version with npm's registry
  signature and a provenance, a NuGet author signature, and a generic file with three signature files uploaded by a pipeline. Not
  rendered: a Debian package with its covering release (the renders' Debian remote holds no content) and a version with seven signatures;
  the details' layout is the same per signature.

Acceptance criteria:

- Web unit (Vitest, under a second): each state renders its words and its mark; the details render the sentences and the time proof; a
  signer's text is escaped.

### R-SIG-036 · Admin area › Settings › Signatures
Priority: **P1** · Covers: quader-only

- **Where.** `/admin/settings/signatures`, the fourth page of the settings group after **Malware scanning**
  ([api-and-ui.md](api-and-ui.md) R-UI-002); its title **Signatures**; for the holder of `settings:read`, its controls for the holder of
  `security-settings:write`.
- **What it shows**, one column, sections as R-UI-087's:
  1. **Trust anchors**, open: one list of every anchor of the installation with its title, kind, scope ("Shipped with Quader", "From the
     Helm values", "Added by an administrator"), fingerprints, expiry, the signatures it knows, and on/off; **Add trust anchor** opens a form
     whose first field is the kind and whose fields follow the kind (a CA certificate's subject restriction and its use behind **More
     options**); a shipped anchor has only its switch; a Helm one its switch and **Remove**, unavailable with the key that sets it as
     their tooltip ([api-and-ui.md](api-and-ui.md) R-UI-270, Q-UI-1654).
  2. **Project trust anchors**, open: the checkbox **Project owners may add trust anchors for their project** (off by default) with its
     help behind the sign after its label ([api-and-ui.md](api-and-ui.md) R-UI-267, [Q-UI-1628](api-and-ui.md#q-ui-1628--the-help-sign-on-every-settings-page-and-no-info-icon-beside-a-status)): "Project anchors apply
     only to the repositories of their project. A project cannot switch off an anchor of the installation.", and below it every project's anchors with their project and **Remove**.
  3. **Blocked signers**, closed: the blocks with their reason; **Block signer** asks for the kind, the value and a reason.
  4. **Public Sigstore root**, closed: where the root comes from (refreshed, or the release's snapshot), when it was **Fetched**, when a
     refresh last **Checked** that it is current (Q-SIG-536), its version, and the **Last failure**; the title of each time says in a
     sentence what it is. While a restore holds the root or npm's keys out of use (R-SIG-017) the closed section says so, and opened it names
     the version and what ends it; the page reads that state again by itself (R-UI-213).
- Under the title stands: "A signature tells who signed an artifact and whether a trust anchor knows the signer. It does not tell that the
  content is safe; the malware scan and the vulnerability scanning check that."
- Stage 2 adds the section **Signing identity** before the four (R-SIG-056).
- The page is rendered and looked at before it lands: both schemes, wide and narrow, with the shipped anchors only, with twelve anchors of
  all kinds and long titles, with the switch off and on, and with a block.

- **Built** (package 4, [Q-SIG-129](#q-sig-129--the-admin-pages-controls-a-table-of-anchors-a-dialog-per-form-the-switch-saved-on-its-own)):
  `/admin/settings/signatures`, the fourth entry of the side bar's group Settings for the holder of `settings:read`; the four sections, the
  forms of **Add trust anchor** and **Block signer** as dialogs, the backlog under the anchors, and a link to the dashboard's view for the
  holder of `content:metadata-read`. Stage 2's section **Signing identity** stands first (R-SIG-056, built).
- **The lists' form** ([api-and-ui.md](api-and-ui.md) [Q-UI-969](api-and-ui.md#q-ui-969--the-signatures-lists-keep-one-form-a-table-at-1440-and-1024-px-blocks-at-390-px)): a
  list of anchors (here and in a project, R-SIG-037) has the columns **Trust anchor**, **Expires**, **Signatures**, **State** and the
  row's action; the kind and the source (or the project) are a line under the anchor's name, the expiry a relative time with the date
  as its title. An anchor of several keys or certificates shows the next expiry among the valid ones, and how many have expired under it;
  only an anchor whose every member has expired shows its last expiry in amber with "expired" under it
  ([api-and-ui.md](api-and-ui.md) Q-UI-1876). The help of **Signatures** says
  where they are counted (R-UI-300): "The signatures this anchor knows in the installation's scope.", and for a project's anchors, here
  and on the project's page, "The signatures this anchor knows in its project." **Blocked signers** has
  **Signer** (the reason under it), **Signatures**, **Blocked** and the row's action. Each list is a table at 1,440 and 1,024 px and
  stands as blocks only at 390 px.

Acceptance criteria:

- Web unit (Vitest, under a second): the form shows the fields of the kind chosen; the switch is a checkbox for the holder of
  `security-settings:write` and text for an auditor; a shipped anchor offers only its switch.
- Web unit ([anchor-expiry.spec.ts](../../web/src/app/shared/signatures/anchor-expiry.spec.ts), milliseconds): the expiry an anchor shows
  with no, some and all of its members expired; the amber stands only where all have.

### R-SIG-037 · Trust anchors in a project
Priority: **P1** · Covers: quader-only

- While the switch is on, the project's settings page shows a closed section **Trust anchors** with the project's anchors and, for its
  Owner, **Add trust anchor** (the form of R-SIG-036); members see the list. While it is off the section is not shown, and a project that
  holds anchors shows them to its Owner with "Not applied: project anchors are switched off by an administrator."
- The installation's anchors are listed read-only below the project's ("Also trusted in this project"), so an Owner sees the whole scope,
  without the column **Signatures**: that number counts the whole installation ([Q-SIG-2080](#q-sig-2080--the-accepted-anchors-are-told-to-who-reads-the-repositorys-configuration-and-an-anchors-count-to-who-reads-the-installations-settings)).

- **Built** (package 4): the section `quader-project-signature-anchors` after **Details** of the project's settings; an administrator
  removes a project's anchor through the installation's route whatever the switch says, an Owner through the project's.

Acceptance criteria:

- Unit (`TestR_SIG_037_AProjectsListKeepsTheInstallationsCountsToItself`, microseconds): `signatures` is null in the reduced form.
- Web unit (Vitest, under a second): the section is hidden with the switch off and no anchors; read-only for a member; only the project's
  own table has the column **Signatures**.

### R-SIG-038 · The page Signatures under Security audit
Priority: **P1** · Covers: quader-only

The owner's decision ([Q-SIG-9](#q-sig-9--display-or-gate)): stage 1 shows and alarms; "Invalid signature" is an entry of the security
dashboard.

- **Where.** The entry **Signatures** (`/security/signatures`) of the side bar's **Security audit**, after **Security dashboard** and
  **Malware**, a page of its own with the heading **Signatures** and the trail "Security audit / Signatures" ([api-and-ui.md](api-and-ui.md)
  R-UI-158, [Q-UI-1005](api-and-ui.md#q-ui-1005--malware-and-signatures-are-entries-of-their-own-under-security-audit); until 2026-11-23 a view of the dashboard), for the holder of `content:metadata-read`.
- **The list** (`GET /api/v1/signatures/findings`): one row per signature that is `invalid` or `blocked`, with the artifact (repository,
  path, package and version), the kind, the signer as it claims, the reason, when it was found, and the number of repositories that hold it;
  filters kind and repository; newest first. An empty list says "No invalid signatures." What an open request's examination stored
  shows only to those who decide the request (R-SIG-034).
- No action in stage 1: nothing is released, because nothing is refused; a holder of `security-settings:write` finds **Block signer** on the
  admin page. Stage 3 adds the refused downloads of gated repositories and their releases (R-SIG-070, R-SIG-074).

- **Built** (package 4, [Q-SIG-130](#q-sig-130--the-security-dashboards-view-of-signatures)): `/security/signatures`, the third link of the
  dashboard's views, with a search by signer and a drawer of kind and repository; filters live in the address. Its columns are
  **Artifact** (the path, the reason and the repositories that hold it under the name, which breaks after its dots and slashes),
  **Kind**, **Signer** and **Found**: a table at 1,440 and 1,024 px, blocks only at 390 px (Q-UI-969).

Acceptance criteria: web unit (Vitest, under a second): the empty list's text; a row of each kind.

### R-SIG-079 · A public package's signature as a status badge
Priority: **P1** · Covers: quader-only

The badge **Signature** of a public package's version or a generic file, at the address of [api-and-ui.md](api-and-ui.md) R-API-087, in
the picture of [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-055: the state of the member `signatures` an anonymous caller
reads (R-SIG-034), in the badge's words, glyph and tone of R-SIG-035, offered in every state
([Q-SIG-423](#q-sig-423--the-signature-has-a-status-badge-in-every-state)).

| State | Words | Glyph | Tone |
|---|---|---|---|
| `verified_public` | **Verified · public** | `gpp_good` | ok |
| `verified_internal` | **Verified · internal** | `gpp_good` | ok |
| `untrusted`, `signer_unknown` | **Signed · signer not trusted** | `shield` | text |
| `untrusted`, `signer_blocked` | **Signed · signer blocked** | `shield` | text |
| `untrusted`, `expired` | **Signed · expired** | `shield` | text |
| `invalid` | **Invalid signature** | `gpp_bad` | bad |
| `none`, `not_checked`, `check_failed`, `unsupported`, signatures off, Debian | **No signature** | none | text |
| an address that names nothing public | **not found** | none | text |

A signature says who signed, not that the content is safe (H-1171); the badge says no more than the badge on the version's page.

Acceptance criteria: the signature states of R-VULN-055's unit tests (the approved sheet's pictures, the words against the translation
source); Vitest ([status-badge-looks.spec.ts](../../web/src/app/shared/status-badge-looks.spec.ts)): every row is `signatureBadge`'s words,
icon and tone, and the states without a badge have none.

Built (2026-12-01, the status badges' package 1): `Signature` ([internal/statusbadge](../../internal/statusbadge/state.go)).

## Operations

### R-SIG-039 · Audit events, metrics and alerts
Priority: **P1** · Covers: quader-only

**Audit events** ([operations-and-observability.md](operations-and-observability.md) R-OPS-016; the journal flags are
[Q-SIG-42](#q-sig-42--what-the-journal-carries-of-signatures)'s, an anchor's change
[Q-SIG-8420](#q-sig-8420--an-anchors-change-is-journaled-unless-it-only-adds-and-the-replay-cuts-the-anchor)'s, a refresh's
[Q-SIG-8430](#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)'s):

| Event | Mode | Journal | Recorded when | Key fields in `details` |
|---|---|---|---|---|
| `signature.invalid` | T | — | a check made a signature `invalid` | `object`, `subject`, `scheme`, `role`, `reason`, `signer`, `repositories` (up to 100) and their count |
| `signature.anchor.created` | T | — | an anchor of any scope was created | `id`, `scope`, `project`, `kind`, `title`, `fingerprints` |
| `signature.anchor.updated` | T | unless it only adds (below) | an anchor changed | `id`, `before`, `after` |
| `signature.anchor.removed` | T | yes | an anchor was removed | `id`, `scope`, `project`, `fingerprints` |
| `signature.settings.changed` | T | when switched off | the switch changed | `before`, `after` |
| `signature.signer.blocked` | T | yes | a block was added | `id`, `kind`, `value`, `reason` |
| `signature.signer.unblocked` | T | — | a block was lifted | `id`, `kind`, `value` |
| `signature.trust_root.updated` | T | when it takes something away or lets a kept version go (below) | the task stored a newer public root | `tufVersion`, `targets`, `letGo` (the versions that no longer held the refresh back), `narrowed` (the targets the refresh took something from) |
| `signature.trust_root.failed` | A | — | the task failed, at most once a day | `code`, `detail` |
| `signature.attestation_refused` | A | — | an upload was refused for an attestation (R-SIG-081, R-SIG-083, built) | `repository`, `path`, `attestation`, `reason`, `publisher`, `identity` |
| `ansible.signature.added` | T | — | a signature was posted for a local Ansible version (R-SIG-031, built) | `name`, `version`, `fingerprint`, `replaced` |
| `ansible.signature.removed` | T | — | the signature of a key was removed from a local Ansible version (R-SIG-031, built) | `name`, `version`, `fingerprint` |

**A change of an anchor only adds**, and is not journaled, when the state before is within the state after (R-SIG-041), whether the anchor is
on or off: it is switched on, a certificate or key is added, a restriction loosened, an expiry moved later or cleared, or only the title or
the note changes. Every other change carries an entry with the state after it: a switch-off, a certificate or key removed, replaced or with
other content, a restriction set, tightened or changed, an earlier expiry, another Sigstore member, and material that does not read on
either side.

**A refresh of the public root is journaled** when the stored root or npm's keys lost or changed an entry (R-SIG-066), or when it let a kept
version go (R-SIG-017). The entry holds the TUF version, the version of the newest TUF root the refresh verified or knew kept, `letGo` (the kept
snapshot verified no more under that root, whatever its number), and for each of the two documents its SHA-256 and whether it was narrowed;
no document and no key.

The actor of the job's and the task's events is `system:signatures`; of the Helm anchors `system:configuration`; of the two Ansible events
the caller of the operation; of `signature.attestation_refused` the uploader (PY-P5). The two Ansible events are the format's (`internal/audit/events_ansible.go`) and built with stage 1's package 3
([Q-SIG-107](#q-sig-107--posting-and-removing-an-ansible-signature-are-audit-events-of-the-format)); the others are package 2's.

**Metrics** ([operations-and-observability.md](operations-and-observability.md) R-OPS-008):

| Metric | Type | Labels | Where |
|---|---|---|---|
| `quader_signatures_checks_total` | counter | `scheme`, `result` (a state of R-SIG-003) | worker |
| `quader_signatures_check_duration_seconds` | histogram | `scheme` | worker |
| `quader_signatures_backlog` | gauge | `priority` | worker |
| `quader_signatures_oldest_pending_seconds` | gauge | — | worker |
| `quader_signatures_invalid` | gauge | — | worker: signatures `invalid` with an attachment |
| `quader_signatures_trust_rows_stale` | gauge | — | worker: trust rows below the anchor epoch |
| `quader_signatures_remote_requests_total` | counter | `format`, `result` | worker |
| `quader_signatures_trust_root_age_seconds` | gauge | — | worker: the time since the public root in use was last confirmed current ([Q-SIG-536](#q-sig-536--the-roots-age-counts-from-the-last-refresh-that-confirmed-it)): with `signatures.trust_root.refresh` on, now minus the newest of the task's last success and the stored root's fetch, before the first success the release's build; with it off, now minus the stored root's fetch, else the release's build (H-1170) |
| `quader_signatures_upload_checks_total` | counter | `format`, `result` (`valid`, a reason, `failed`) | the replica that serves the upload (R-SIG-083) |
| `quader_signatures_upload_check_duration_seconds` | histogram | `format` | the replica that serves the upload |

**Alerts** (rendered with the chart's rules, [ha-and-helm.md](ha-and-helm.md) R-HA-045):

| Alert | Expression | For | Severity |
|---|---|---|---|
| `QuaderSignatureInvalid` | `increase(quader_signatures_checks_total{result="invalid"}[1h]) > 0` | 0m | warning |
| `QuaderSignatureBacklog` | `quader_signatures_oldest_pending_seconds > 3600` | 15m | warning |
| `QuaderSignatureTrustRootStale` | `quader_signatures_trust_root_age_seconds > 1209600` (14 days) | 1h | warning |

Acceptance criteria:

- Unit (`internal/audit`, under a second): the events are in the registry with their schemas and journal flags.
- Unit (`internal/signatures/store`, `TestR_SIG_039_AChangeIsJournaledUnlessItOnlyAdds`, milliseconds): thirty changes of the four kinds, on
  and off.
- Chart test (`test/chart`, about 1 s): the three alerts render and `promtool` checks them; `QuaderSignatureTrustRootStale` stays silent
  while a daily refresh succeeds without a newer root and fires an hour after the refresh failed for 14 days.
- Unit (`internal/signatures/job`, milliseconds): `TestR_SIG_039_ARefreshWithoutANewerRootKeepsTheRootCurrent` and
  `TestR_SIG_039_TheRootsAgeIsTheTimeSinceItsLastConfirmation`, the gauge after a refresh that is not newer, after failures and with the
  refresh off.

### R-SIG-040 · Configuration, defaults and what it costs
Priority: **P1** · Covers: quader-only

```yaml
signatures:
  enabled: true                     # default; false: no detection, no check, no badge; stored rows stay
  concurrency: 4                    # default; checks one job has in flight
  run_slice: 10m                    # default
  max_attempts: 5                   # default
  check_timeout: 5s                 # default; one check
  max_object_size: 256KiB           # default; one signature object
  max_per_subject: 32               # default; signatures read per subject and repository
  max_chain: 8                      # default; certificates in a chain
  max_content_size: 8GiB            # default; content a keyless scheme, NuGet or an RPM signature reads
  remote:
    max_manifests_per_subject: 4    # default; OCI signature manifests fetched per image
    refresh_after: 24h              # default
    requests_per_hour: 600          # default; per remote and replica
  trust_root:
    refresh: true                   # default; false: the release's snapshot of the public Sigstore root and npm's keys
    url: https://tuf-repo-cdn.sigstore.dev   # default; or a TUF mirror of your own
  anchors: {}                       # default; anchors declared by the Helm values, keyed by the anchor's key (R-SIG-018)
jobs:
  workers:
    signatures: 1                   # default
```

- **The repository member** `signatures` (R-REPO-004): `{"fetch": true}` on a remote repository (default), switched in the closed section
  **Signatures** of its settings page (built with package 4, **Fetch the upstream's signatures**); on a well-known repository of the
  project `upstream` it is an administrator's member, on a system repository the product's
  ([Q-SIG-128](#q-sig-128--the-fetch-of-a-well-known-registrys-signatures-is-an-administrators-setting)). Stage 3 adds `onlyVerified` and `anchors` on every class (R-SIG-061) and its own keys under
  `signatures.gate` (R-SIG-076).
- **What it costs:** no new Deployment, image or container; the binary grows by 4.76 MiB (R-SIG-014); PostgreSQL holds a signature object of
  a few hundred bytes to some kilobytes (an npm registry signature about 150 bytes, a Sigstore bundle about 4 KiB, a NuGet `.p7s` with its
  chain and timestamp up to about 20 KiB; estimates) and a few hundred bytes of rows per signature; an npm remote whose documents name a
  million versions holds about a million registry signatures, some 300 MB with their rows (an estimate); the worker's CPU for checks of
  milliseconds each and the reads of R-SIG-006.

Acceptance criteria: unit (`internal/config`, under a second): the defaults; a `max_object_size` above 1 MiB, a `concurrency` of 0 and a
`trust_root.url` without `https://` are refused with the key named.

### R-SIG-041 · Backups, restores and replicas
Priority: **P1** · Covers: quader-only

- **Backups** ([backup-and-restore.md](backup-and-restore.md) R-BAK-004): `signature_objects`, `signatures`, `signature_attachments`,
  `signature_anchors`, `signature_settings`, `signature_blocks`, `signature_trust_roots` and `artifact_origins` are `data`;
  `signature_trust` is `transient`: after a restore the trust job recomputes every row from the restored fields, reading no artifact.
- **Revision columns** ([architecture.md](architecture.md) R-ARCH-009, [backup-and-restore.md](backup-and-restore.md) R-BAK-022): the
  ETags `signature_settings.version` and `signature_anchors.version` are registered, so a restore raises them by 2^32. The anchor epoch
  is not: `signature_settings.anchor_epoch` is compared only with its copies, in the trust rows (`signature_trust.anchor_epoch`) and
  from stage 3 in an anchor's `narrowed_epoch` and a block's `anchor_epoch` (R-SIG-066). A restore of a Quader backup leaves no trust row
  (the table is transient), a platform restore ([ha-and-helm.md](ha-and-helm.md) R-HA-025) keeps them, and both restore the other copies
  with the counter, so it needs no raise; a raised copy beside an unraised counter would make
  a row look current for good. `signature_trust_roots.tuf_version_number` is the update repository's number (R-SIG-017): raised, the
  stored root would look newer than every snapshot to come, and every refresh would fail as a step back. None of these columns carries a name the rule reserves
  for revision columns (`rev_seq`, `revision`, `epoch`, `*_version`).
- **Restores.** The journal re-applies what narrowed after the restore point: a removed anchor, a change of an anchor that did more than add,
  a block, the switch turned off ([authorization.md](authorization.md) R-AUTHZ-031); an anchor added after it is lost, which narrows.
- **The replay of an anchor's change cuts the anchor** to what its stored material and the journaled one both hold, whether it is on or off
  ([Q-SIG-8420](#q-sig-8420--an-anchors-change-is-journaled-unless-it-only-adds-and-the-replay-cuts-the-anchor)). It never writes a
  certificate, a key or a looser restriction from an entry.

  | Member | The cut keeps |
  |---|---|
  | certificates and keys | the anchor's own that the journaled state holds unchanged: a CA certificate by its DER, an OpenPGP certificate by its whole content, a public key by its SHA-256 and `keyid` with the earlier of the two expiries |
  | `subject` of a CA anchor | the attributes of both; one attribute with two values has no cut |
  | `subjectAltNames` | the patterns of both, compared as written; where one side names none, the other's; without a common one there is no cut |
  | `use`, a Sigstore identity | equal in every member, else there is no cut |

  | Outcome | When | The anchor |
  |---|---|---|
  | `already in effect` | the cut is the stored material, and the anchor is off or the journaled one is on | nothing is written |
  | `applied` | the cut is narrower, or the anchor is on and the journaled one is off | gets the cut; on only when both are on |
  | `suspended` | there is no cut: no common piece, restrictions that do not order, or material that does not parse or holds a member this version does not know | is switched off and keeps its material; the journaled state is printed |

  An `applied` line warns with the fingerprint of a certificate or key that was taken away although the journaled state holds it under the same
  fingerprint, with other content or another `keyid`. A second pass writes nothing: it reports `already in effect` for what the first
  applied and `suspended` again for what it suspended.
- **The replay of a refresh holds the document it narrowed** ([Q-SIG-8430](#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)):
  the public root, npm's keys or both, until a newer state is there. It never writes a document. `signature_settings` keeps the version each
  is held for (`trusted_root_held_for`, `npm_keys_held_for`).

  | The restored installation | Outcome |
  |---|---|
  | uses the entry's document, one of the entry's version or a later one, or a release built after the refresh | `already in effect` |
  | uses an older document | `suspended`: the document is held, the anchors that read it are narrowed (R-SIG-066), the epoch rises and the task `signature-trust-root` is queued |
  | holds the document already | `already in effect`; the hold takes a later entry's version |
  | any, and the refresh let a kept version go without narrowing a document | `already in effect`, with a note that says so |

  After a refresh that let the kept snapshot go the numbers before and after it do not order (Q-SIG-4040). An entry with `letGo` is compared
  by its number where the snapshot in use verifies under a root at least as new as the entry's
  ([Q-SIG-45720](#q-sig-45720--a-replay-knows-by-the-roots-number-whether-a-change-of-keys-is-behind-it)); else it holds until a refresh lets the restored version go itself (`roots_let_go_at`), and
  only the same document or a release built later counts as reached.

  **What ends a hold** ([Q-SIG-45710](#q-sig-45710--a-refresh-ends-a-restores-hold-only-where-it-reaches-the-held-version)):

  | What comes | Both documents are back in use where |
  |---|---|
  | a refresh | its snapshot reaches the higher of the two versions they are held for; with `roots_let_go_at` it also let the restored snapshot go, because the numbers before and after a change of its keys do not order. A change of another role's keys does not touch them |
  | `quader migrate` of a release | the version in use reaches the one held for, each document by itself; with `roots_let_go_at` the release was also built after that refresh. One built before that lets the restored snapshot go clears `roots_let_go_at` and leaves the versions, which order from then on |

  Any other refresh fails like a step back: it stores nothing, the hold stays, and **Last failure** names both versions, or that the
  repository still serves metadata of before the change of its keys. What a number does not say is
  [H-5219](../security/artifact-signatures.md#h-5219--after-two-changes-of-the-snapshots-keys-a-refreshs-number-does-not-say-that-it-reached-a-restores-hold).

  A release's migration records no entry: what a release took away is held by no replay
  ([H-1170](../security/artifact-signatures.md#h-1170--without-internet-the-public-sigstore-root-is-the-releases-snapshot)).

  ```mermaid
  stateDiagram-v2
    direction LR
    use: In use
    held: Out of use
    use --> held: the replay finds a later refresh that narrowed it
    held --> use: a refresh reaches the held version
    held --> use: quader migrate of a release that ships that state
  ```
- **What the replay writes carries its epoch:** the anchor's `narrowed_epoch` and a replayed block's `anchor_epoch` are the epoch the write
  raised, so a trust row a platform restore kept counts for neither until the trust job wrote it again (R-SIG-066).
- **Replicas.** The jobs run once in the installation (`coalesce`, `exclusive`); every replica reads anchors, blocks and the switch from a
  snapshot that the change area `signature_anchors` refreshes within R-ARCH-018's bound; a screen reads the stored rows, so every replica
  shows the same.

Acceptance criteria: integration (area `signatures`, about 3 s): a backup with an anchor, a block and the switch on, restored into a fresh
installation, keeps the three and recomputes the trust rows; a block recorded after the backup is re-applied by the journal. Unit
(`internal/signatures/store`, milliseconds): what the replay makes of an anchor, on and off, of each kind, and what a second pass reports
(`TestR_SIG_041_AnAnchorIsCutToWhatBothStatesHold`, `TestR_SIG_041_ASwitchedOffAnchorKeepsNoRemovedKey`); over every pair of materials the
writer and the replay agree (`TestR_SIG_041_TheWriterAndTheReplayAgree`); the cut knows every member of the material
(`TestR_SIG_041_TheCutKnowsEveryMemberOfTheMaterial`). Integration (area `backup`, `TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore`,
under a second): the replay's writes into a restored database with their epochs. The held root: unit
(`TestR_SIG_041_WhatTheReplayHoldsOfAJournaledRefresh`, `TestR_SIG_041_AHoldTakesTheNumbersOfAfterAChangeOfKeys`,
`TestR_SIG_041_WhichRefreshEndsAHold`, `TestR_SIG_039_WhatARefreshJournals`, `TestR_SIG_017_WhatAReleaseEndsOfAHold`,
`TestR_SIG_041_ARefusalSaysThatThePublicRootIsOutOfUse`, milliseconds); integration (area `signatures`, `TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed`, about 1 s): what a refresh journals, the
hold over the backup's documents, and its end by a refresh and by a release; `TestR_SIG_041_AHoldAfterAChangeOfTheSnapshotsKeys`: its end
where the numbers do not order; `TestR_SIG_041_AReplayAfterRefreshesThatPassedAChangeOfKeys`: a replay over a database that has passed the
entry's change of keys.

### R-SIG-042 · The tests and what they cost
Priority: **P1** · Covers: quader-only

Each behaviour is tested once, at the cheapest tier that shows it ("Tests stay runnable" in [CLAUDE.md](../../CLAUDE.md)), with payloads of
bytes to kilobytes. Every one of the owner's three ways is exercised by a real signature made in the test, in process
([Q-SIG-46](#q-sig-46--the-three-ways-are-tested-with-real-signatures-made-in-process)):

- **The private Sigstore:** sigstore-go's virtual Sigstore (`pkg/testing/ca`: a certificate authority, a log and a timestamp authority of
  the test's own, verified in v1.3.0's source) issues a certificate for an identity and an issuer of a GitLab job and signs; its trusted root
  is the anchor's own trust root. The public trust root's case uses a second virtual Sigstore standing for the public one.
- **The private CA:** a root, an intermediate and a code-signing leaf made by the test with `crypto/x509`; Notation envelopes signed with
  notation-core-go, NuGet packages with digitorus/pkcs7 and a timestamp token of a test authority (re-encoded to name each signer by its
  key as well, which digitorus/pkcs7 does not write), cosign's older layout with the leaf. NuGet's case also keeps two signatures of the
  real tools as fixtures (R-SIG-029): a signature made in process by a library shares that library's blind spots, which is how every NuGet
  signature of the real tools read malformed while the tests passed.
- **The release key:** an OpenPGP key made by go-crypto signs detached.

| Tier | What | Run time | Data | Where |
|---|---|---|---|---|
| Unit | every scheme's read and check; the trust step, the scopes, the time proofs, the badge rule; the anchors' checks; the bounds; the job's order; the configuration | under 5 s together (an estimate) | bytes, built by the tests | `internal/signatures/…`, `internal/config` |
| Format contract kit | check 18 for every format | milliseconds per format | one signed sample per kind | `internal/formats/formattest` |
| Integration | the flows of R-SIG-003 to R-SIG-041 against the stack, with the format stubs that exist, which gain signed samples | about 50 s for the new area `signatures` (about twenty tests of 1 to 4 s), about 2 s more in `ocivirtual` and `bastion` (estimates); the formats' wire behaviour of package 3 in each format's own area: `ocilocal` about 4 s, `ociremote` about 9 s, `ansiblelocal` about 2 s, `npm` about 3 s (measured on 2026-11-21) | bytes to kilobytes | `test/integration/signatures` and the format's area |
| Chart | the three alerts | about 1 s | rendered YAML | `test/chart` |
| End to end | one case in `e2e (npm)`: `npm audit signatures` through `npm-remote` | about 5 s, no new leg, no client image | a package of the test upstream | `test/e2e` |

What every leg gains: the unit run under 5 s; the kit milliseconds per format; the integration shard that runs `signatures` about 50 s; the
chart leg about 1 s; `e2e (npm)` about 5 s. No other leg gains anything. With 25 formats the cost is the same plus 25 kit cases of
milliseconds and one small case per format that serves signatures in its own integration test; no leg loads another format's client.

**Measured for packages 1 and 2** (2026-11-21, the development machine): the unit tests of `internal/signatures/...` take about 1 s a
package and about 10 s together, the API's new tests about 5 s; the area `signatures` runs in about 15 s (package 1's two tests and
package 2's three of about 4 s each, files of a kilobyte); the chart's signature tests about 2 s. R-SIG-017's refresh is tested at the
unit tier against a TUF repository the test builds (`shipped/tuftest`), not in the area. R-SIG-041's replay of what narrowed trust is
tested in the area `backup` against a restored database (`TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore`, about 2 s, rows); a
whole backup and restore of the signature tables is not, nor R-SIG-012's variant with the object store stopped.

What only a real client shows and is not tested: cosign, Notation, `dotnet nuget verify` and `ansible-galaxy --keyring` against Quader.
**Measured once on 2026-11-21** with the real tools ([developer/signatures.md](../developer/signatures.md#measured-with-real-clients)):
cosign 3.1.4 with a key pair (its default, a DSSE envelope of the predicate type `https://sigstore.dev/cosign/sign/v1` as a referrer, and
the older `.sig` tag through three deprecated flags), cosign's attestation, Notation 1.3.2 with the private CA, a generic file's `.asc` of
GnuPG and `.sigstore.json` of `cosign sign-blob`, and npm's registry signatures and provenance of the public registry are read and verified,
and turn **Verified · internal** or **· public** when the anchor is added; `cosign verify`, `notation verify`, `npm audit signatures`,
`dotnet nuget verify` and `ansible-galaxy … --keyring` pass through Quader, also through an OCI remote. Falsified: **no real NuGet
signature is readable** (`dotnet nuget sign` of SDK 10.0.403 and nuget.org's both name the signer by `subjectKeyIdentifier`, which the
CMS parser of `nugetcms` does not take; every one reads **Scheme not supported**); a signature posted for a new Ansible version is
removed from the store by the worker's discovery; a remote OCI image's version lists none of the signatures its fetch stored. The three are
repaired: the measurement's two NuGet signatures are fixtures of the unit tests and read `valid` (Q-SIG-216, Q-SIG-218); a detector's
batch replaces only its own sources' attachments (Q-SIG-217), tested with the worker's discovery run in process in `ansiblelocal`; a
remote's version reads its tag's document (Q-SIG-219), tested at the unit tier and in `ociremote`. None was measured again with the real
clients. cosign 3.1.4
with `--certificate-chain` writes a bundle that neither cosign nor Quader reads (bundle v0.3 with a certificate chain); the private CA's
way through cosign works with `--new-bundle-format=false`. Keyless signing was not measured: it needs an interactive sign-in or a signing
service of its own.

Acceptance criteria: the coverage generator lists every requirement of this page with a test of the tier this table names.

### R-SIG-043 · What stage 1 keeps for stage 2 and stage 3
Priority: **P1** · Covers: quader-only

Stage 2 is specified in [Quader signs (stage 2)](#quader-signs-stage-2) and stage 3 in
[The gate per repository (stage 3)](#the-gate-per-repository-stage-3); both use what stage 1's model carries:

- **Stage 2, Quader signs** ([Q-SIG-10](#q-sig-10--quader-signs-as-a-registry), [Q-SIG-11](#q-sig-11--quader-issues-attestations),
  [Q-SIG-13](#q-sig-13--the-signing-identity)): the keys endpoint of R-SIG-028 is where Quader's npm key joins: a local repository's
  `{"keys": []}` becomes the keys of the signing identity, and the virtual union holds them for an installation that has one
  (R-SIG-050); `artifact_origins` (R-SIG-010), the integrity verdicts, the malware verdict and the vulnerability state are the facts of the
  receipt attestation, the trust verdicts are left out of it because they are recomputed (R-SIG-051); Quader's npm signature and its
  attestation are signatures of the roles `registry` and `attestation` in this page's store, attached with the new source `issued` and
  marked with the identity that made them (R-SIG-054); the signing identity of the Helm values or of the admin area, sealed by the key ring
  when uploaded and with the Helm values winning, is the table `signing_identities` (R-SIG-045 to R-SIG-048).
- **Stage 3, the gate per repository** ([Q-SIG-9](#q-sig-9--display-or-gate)): `signature_trust` holds per signature and scope the state and
  every anchor that knows the signer (`anchor_ids`), so a gate "only artifacts with a verified signature, optionally of chosen anchors" is a
  join of the item's blob to its signatures, their attachments in the repository and the trust row of the addressed repository's scope, at
  the place where the malware gate sits ([malware-scanning.md](malware-scanning.md) R-MAL-013), for local, remote and virtual repositories
  alike; the remote's background fetch (R-SIG-026) is what lets a remote's first pull be judged. Stage 3 adds the setting (R-SIG-061), what
  passes (R-SIG-062), what the format names as an artifact (R-SIG-063), the answer in each client's shape (R-SIG-068), the wait for a pending
  check with the fetch's state (R-SIG-067), and the subtraction that keeps the stale rows of H-1175 from serving what a narrowing refuses
  (R-SIG-066). It changes stage 1's tables by two columns (`signature_anchors.narrowed_epoch`, `signature_blocks.anchor_epoch`) and one index
  (`signature_trust_anchors`).

Acceptance criteria: none; the stages bring their own.

## Quader signs (stage 2)

Status: specified and built, all four packages: the signing identity with its states, its chart, its API, events, metrics and
alerts, and the frame of the job `signing` (package 1); npm's registry signatures of local versions with the local keys endpoint (package 2);
the receipt attestations of every format with the contract's `AttestationSubjects`, the image's referrer where it hides nothing, the API's
route and the client setup's tab **Verify** (package 3, [developer/signatures.md](../developer/signatures.md#stage-2-quader-signs)); of
package 4 the section **Signing identity** of the admin area (R-SIG-056, first bullet), and Quader's own signature and receipt in the
details of a version, a file and an image (its second half). The second stage is whole. The owner asked for it in his request of 2026-11-21 ("Quader ist ebenso in der Lage Artefakte zu signieren,
dafür muss aber erst ein Zertifikat in Quader über Helm oder das Frontend gepflegt werden. Hier müssen wir uns aber noch über den Umfang und
Ziele unterhalten, ich erwarte, dass du mich hier proaktiv berätst.") and decided its frame the same morning: Quader signs as a registry
where a client checks it with one command, which is Debian (built) and npm ([Q-SIG-10](#q-sig-10--quader-signs-as-a-registry)); it issues
signed attestations of what it received and checked, for an image as a referrer ([Q-SIG-11](#q-sig-11--quader-issues-attestations)); it
never signs in a publisher's name ([Q-SIG-12](#q-sig-12--quader-signs-in-a-publishers-name)); it holds one signing identity per
installation from your CA, and OpenPGP keys per repository where a format needs them
([Q-SIG-13](#q-sig-13--the-signing-identity)); the certificate comes through Helm (a Secret that cert-manager may issue) or an upload
sealed by the key ring, and Helm wins (the reading r8 of [Q-SIG-16](#q-sig-16--the-eight-readings-of-the-request)). Before he left on
2026-11-21 he was told that the second stage is specified and built after the first without asking him, its open points decided by the
development agent and documented (the plan's standing rules); every decision below that is not his is the development agent's ([ADR-230](../decisions.md#adr-230--quader-signs-with-one-identity-per-installation-npms-registry-signatures-and-a-receipt-attestation-of-every-artifact-signed-in-the-worker)).

**What a signature of Quader says, and what it does not.** Quader's npm signature says that this installation's local repository serves
this version with this integrity. Its receipt attestation says that this installation received the artifact with this digest, when, from
which uploader or upstream, and what its checks said at the time. Neither says who made the content: that is the publisher's signature
and the provenance of stage 1, which Quader never makes
([H-1187](../security/artifact-signatures.md#h-1187--a-holder-of-the-signing-key-can-make-clients-believe-anything-was-received-here)).

### R-SIG-044 · What stage 2 signs, per format
Priority: **P1** · Covers: quader-only

Two kinds of signature, both made with the installation's one identity (R-SIG-045); Debian's indexes keep their own keys:

- **A registry signature** where a client checks it with one command (Q-SIG-10).
- **A receipt attestation** of every artifact a user's repository receives (R-SIG-051).
- **Never a publisher's signature** (Q-SIG-12): Quader's signatures have the roles `registry` and `attestation` and never carry the badge
  of R-SIG-009; who uploaded is shown as the origin (R-SIG-010).
- **A repository's own key** (Debian's, RPM's, apk's, Hex's indexes and registry files, Terraform's `SHA256SUMS`) signs in the format's
  data port: the format's code gets the signature, or for apk a signer that is no key type, and never the key
  ([Q-ARCH-1503](architecture.md#q-arch-1503--a-formats-code-asks-its-data-port-for-a-signature-and-never-holds-an-opened-key),
  [Q-SIG-537](#q-sig-537--the-signer-a-data-port-hands-out-holds-the-key-in-a-closure) to
  [Q-SIG-539](#q-sig-539--hexs-port-signs-only-with-the-key-the-etag-named)).

| Format | Registry signature | Receipt attestation of | How a client gets the attestation |
|---|---|---|---|
| OCI | none: no client checks a registry's own signature of an image with one command against that registry; the attestation is the evidence | every top-level manifest (one a tag names, or one pulled by digest that no stored index lists) that a push or a remote fill stores | a referrer of the manifest, where it hides no older signature (R-SIG-054, [Q-SIG-66](#q-sig-66--quaders-referrer-never-stands-where-cosign-would-stop-reading-an-older-signature)); `cosign verify-attestation` (R-SIG-052) |
| npm | every version of a local repository: ECDSA P-256 over `<name>@<version>:<integrity>` in `dist.signatures`, the keys at `-/npm/v1/keys`; `npm audit signatures` (R-SIG-050) | every tarball | the API and a download at the version (R-SIG-054); not through npm's attestations endpoint ([Q-SIG-60](#q-sig-60--npm-quaders-attestations-are-not-served-through-npms-attestations-endpoint)) |
| NuGet | none: a repository countersignature changes the package's bytes (Q-SIG-10); no `RepositorySignatures` resource ([Q-SIG-36](#q-sig-36--nuget-lists-no-repository-signatures-resource) stands) | every `.nupkg` and `.snupkg` | the API and a download |
| Debian | the indexes of local and virtual repositories, signed with each repository's OpenPGP key as built ([formats/debian.md](formats/debian.md) R-DEB-016, R-DEB-025); `apt`; nothing changes ([Q-SIG-69](#q-sig-69--debian-the-repository-keys-get-no-certification-by-the-identity)) | every `.deb`; never an index | the API and a download |
| Ansible Galaxy | none in stage 2 ([Q-SIG-68](#q-sig-68--ansible-galaxy-quader-does-not-sign-local-collections-in-stage-2)) | every collection archive (and a role archive, which a client fetches the same way) | the API and a download |
| generic | none: no scheme of a registry exists for a file | every file but one that R-SIG-032 reads as a signature of its sibling | the API and a download |
| `clamav` (a system format) | none | none | — |
| Terraform | the `SHA256SUMS` of a local repository's provider versions, signed with the repository's OpenPGP key at the publish ([formats/terraform.md](formats/terraform.md) R-TF-008); Terraform and OpenTofu check it at every install; none for a module | every module archive and every provider zip, a remote's below `mirror/` included; never a `SHA256SUMS`, its signature or a publisher's file | the API and a download |
| Hugging Face | none | none: a remote of models holds the Hub's files as the Hub's commits address them ([formats/huggingface.md](formats/huggingface.md) R-HF-001) | — |
| Ollama | none | none: Quader attests no model ([formats/ollama.md](formats/ollama.md) R-OLL-001) | — |
| PyPI | none: no installer checks a registry's signature of a distribution; PEP 740's attestations are a publisher's ([formats/pypi.md](formats/pypi.md) H-3251) | every wheel and source distribution, under its project and canonical version; never a wheel's `.metadata` or a file's `.provenance` | the API and a download ([formats/pypi.md](formats/pypi.md) R-PYPI-024) |
| Helm | none: Helm checks a chart's provenance file against the user's keyring, never a repository's signature | every chart archive, under its chart and canonical version; never a provenance file | the API and a download ([formats/helm.md](formats/helm.md) R-HELM-023) |
| Go | none: the go command checks `h1:` hashes against `go.sum` and the checksum database, never a repository's signature | every module zip, under its module path and canonical version; never a `.mod`, which Quader writes from the zip; the format declares no signature kind beside it ([formats/go.md](formats/go.md) Q-GO-18) | the API and a download ([formats/go.md](formats/go.md) R-GO-022) |
| Cargo | none: Cargo checks a `.crate` against the `cksum` of its index line, never a repository's signature | every `.crate`, under its crate's canonical name and its version as published ([formats/cargo.md](formats/cargo.md) Q-CARGO-43) | the API and a download ([formats/cargo.md](formats/cargo.md) R-CARGO-026) |
| Composer | none: Composer checks an archive against the `shasum` of its `dist` entry, never a repository's signature | every archive, under its package's name and its version as uploaded; never a document | the API and a download ([formats/composer.md](formats/composer.md) R-COMPOSER-028) |
| RPM | the `repomd.xml` of each root of a local and a virtual repository, signed with the repository's OpenPGP key ([formats/rpm.md](formats/rpm.md) R-RPM-006); dnf and zypper check it with `repo_gpgcheck=1` | every package (`.rpm`), under its name and `<EVR>`; never a root's metadata, a key file or another file beside the packages | the API and a download ([formats/rpm.md](formats/rpm.md) R-RPM-030) |
| Alpine and OpenWrt (apk) | the indexes `APKINDEX.tar.gz` and `Packages.adb` of each directory of a local and a virtual repository, signed with the repository's RSA key ([formats/alpine.md](formats/alpine.md) R-APK-007, R-APK-008, R-APK-010); apk checks them at every `apk update` | every package (`.apk`), under the name and version of its file name; never an index or a key file | the API and a download ([formats/alpine.md](formats/alpine.md) R-APK-024) |
| RubyGems | none: Bundler checks a `.gem` against the SHA-256 of its info line, and RubyGems a gem's own signatures, never a repository's | every `.gem`, under its gem's name and its version; never an index document, a specification's `.rz` or the attestations beside a `.gem` | the API and a download ([formats/rubygems.md](formats/rubygems.md) R-GEMS-027) |
| Conda | none: no channel in use publishes signatures, and conda and mamba check none ([formats/conda.md](formats/conda.md) Q-CONDA-20) | every package file (`.conda` and `.tar.bz2`), under the name and version of its file name; never a shard or an index | the API and a download ([formats/conda.md](formats/conda.md) R-CONDA-024) |
| Dart and Flutter (pub) | none: `dart pub` checks an archive against the listing's `archive_sha256`, never a repository's signature | every archive, a remote's included, under its package's name and its version as published; never a listing or a version's document | the API and a download ([formats/pub.md](formats/pub.md) R-PUB-023) |
| CRAN (R) | none: R checks a package's own `SHA256.sig` against the user's keyrings, never a repository's signature, and no `MD5sum` of an index at a download | every package file, a source package or a binary, under its package's name and its version as its file name says them; never an index or `Meta/archive.rds` ([formats/cran.md](formats/cran.md) R-CRAN-027) | the API and a download |
| Conan | none: the client checks no repository's signature, and a package signing plugin's are the uploader's | every file of a recipe revision and of a package revision, under its package's name and its version with user and channel; never a file below `metadata/`, which may change | the API and a download ([formats/conan.md](formats/conan.md) R-CONAN-029) |
| Hex | none of stage 2: the registry files are signed by the repository's own RSA key, which the client is set up to trust ([formats/hex.md](formats/hex.md) R-HEX-006), not by the installation's identity | every tarball and documentation tarball, under its package's name and version; never a registry file, which is rendered, never an item ([formats/hex.md](formats/hex.md) R-HEX-026) | the API and a download |
| VS Code extensions (`vsx`) | none: no editor checks a registry's signature, and the one `ovsx verify` checks is Open VSX's Ed25519 form, which the identity's key types exclude (R-SIG-045); the scheme is the owner's to decide ([formats/vsx.md](formats/vsx.md) Q-VSX-29) | every `.vsix`, a remote's included, under its extension ID and version; never a `.sigzip`, a key or a document | the API and a download ([formats/vsx.md](formats/vsx.md) R-VSX-028) |

- **System repositories** of `upstream` (`scanner-trivy`, `clamav`; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-070,
  R-REPO-075) get no attestation: they hold what the product fetches for its own tools, `clamd` checks the publisher's signature of each
  ClamAV container itself, and the company's ClamAV installations do the same through the definitions' endpoint; a receipt of Quader's own
  tool data would be read by no one.
- **The format names what is attested** ([Q-SIG-67](#q-sig-67--the-format-names-what-quader-attests-and-the-contract-rises-to-version-10)):
  stage 2 adds a method to the adapter of R-SIG-022, and `ContractVersion` rises to 10 in the change that adds it (the gate of stage 3 took
  version 9 first, Q-SIG-132). The job asks it when it signs, for stored items and with the host, as the gate asks `Gate`
  ([Q-SIG-180](#q-sig-180--the-format-is-asked-what-it-attests-when-the-job-signs-for-stored-items-with-the-host)):

  ```go
  // AttestationSubjects names, for stored items of a repository, those Quader's receipt attestation is about: the
  // artifacts a client fetches, never an item that carries a signature or an attestation. One subject per item.
  AttestationSubjects(ctx context.Context, h Host, repo RepoRef, items []AttestationItem) ([]AttestationSubject, error)

  type AttestationSubject struct {
      Attested  bool       // the zero subject is an item Quader does not attest
      Name      string     // the artifact's name in the format's words: an image, a package, a path
      Version   string     // empty where the format has none
      MediaType string     // an image's manifest or index media type
      Scanned   [][32]byte // the blobs whose malware verdicts the statement names (an image's layers); nil: the item's own
  }
  ```

  The declaration (R-SIG-022) gains `Attests string`, what is attested in the format's words, or empty with the reason in `AttestsNone`.
  A future format declares both and, where its clients check a registry's signature with one command, says so; that scheme comes back to
  the owner as a decision of its own (the owner's rule of 2026-11-19).
- **Without a signing identity Quader signs nothing:** a local npm repository's keys answer `{"keys": []}` as in stage 1, no version
  carries `dist.signatures`, no attestation is made, and the admin page says so (R-SIG-056). Debian's index signing is not affected.

Acceptance criteria:

- Unit (the format contract's kit, check 18 amended, milliseconds per format): each format's `AttestationSubjects` over its fixture
  cases equals the table: OCI names the top-level manifest and not its platform manifests, layers, referrers or attachment tags; npm the
  tarball and not the provenance bundle; NuGet the `.nupkg` and the `.snupkg`; Debian the `.deb`; Ansible the archive; generic a file and
  not its `.asc` sibling; `clamav` nothing, with `AttestsNone` set. The test format's defect `AttestsSignature` (a signature carrier named
  as a subject) fails it.

- **Built** (package 3 of stage 2): `formats.SignatureAdapter.AttestationSubjects`, `AttestationItem`, `AttestationSubject`,
  `AttestNoneFor`, `SignatureDeclaration.Attests` and `.AttestsNone` (`Register` refuses neither or both), `NoSignatures(reason,
  attestsNone)`, `ContractVersion` 10; every format on `main` as the table says, OCI's judgement read from `oci_manifests` when the job signs
  ([Q-SIG-181](#q-sig-181--an-images-manifest-is-judged-when-the-job-signs-and-the-statement-names-no-tag)). Kit check 18 asks every
  `GateCase` (`GateCase.Attested`) and holds a format that attests something to at least one attested case; a format without signatures is
  held to no subject over its content cases. The defect `testformat.AttestsSignature` fails it.

### R-SIG-045 · The signing identity: what it must be and its states
Priority: **P1** · Covers: quader-only

One per installation (Q-SIG-13): a private key and an X.509 certificate of your CA with its chain. The material is checked
whenever it is loaded from the Helm values or uploaded ([Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)):

| Part | Requirement | Why |
|---|---|---|
| Key | ECDSA on P-256 or P-384; anything else is refused with these two named. The CA is not restricted: its root and intermediates may have RSA keys ([Q-SIG-427](#q-sig-427--a-key-of-another-type-is-refused-with-the-list-of-the-accepted-ones)) | Quader uses RSA only where a client forces it, and none does here; sigstore's verifier takes both curves, P-256 with SHA-256 and P-384 with SHA-384 (`GetDefaultPublicKeyDetails` of sigstore v1.11.1, read 2026-12-09); npm's client accepts only `ecdsa-sha2-nistp256` registry keys (npm's documentation, read 2026-11-21), so only a P-256 key signs npm packages |
| Leaf | not a CA certificate; key usage `digitalSignature`; extended key usage `codeSigning` | sigstore-go's check of a certificate authority requires `codeSigning` on the leaf (`pkg/root/certificate_authority.go`, read 2026-11-21); a CA anchor of stage 1 requires it too (Q-SIG-30), so an installation whose own CA is an anchor knows Quader's own attestations |
| Alternative name | at least one URI or e-mail address; the first URI is what the client setup names as the identity | cosign matches `--certificate-identity` against the alternative names, not the subject (cosign's source, read 2026-11-21) |
| Validity | valid at the check, with at least 24 hours left; shown amber from 14 days before its end (R-SIG-057) | an attestation verifies only while its certificate is valid (R-SIG-052) |
| Chain | the leaf, its intermediates and a self-signed root (the last certificate, or the separate `ca.crt` or `ca` field); the chain builds with Go's `crypto/x509` for `codeSigning`; at most 8 certificates of 16 KiB each (R-SIG-013's bound) | Quader serves the chain and a trusted root made of it (R-SIG-052) |
| Pair | the key is the leaf's | |

```sql
CREATE TABLE signing_identities (
  id              bigserial PRIMARY KEY,
  source          text    NOT NULL CHECK (source IN ('configuration', 'upload')),
  state           text    NOT NULL CHECK (state IN ('pending', 'announced', 'current', 'previous', 'retired')),
  public_key      bytea   NOT NULL,                        -- DER SubjectPublicKeyInfo
  key_sha256      bytea   NOT NULL CHECK (octet_length(key_sha256) = 32),
  npm_keyid       text    NULL,                            -- R-SIG-050; NULL for a key that is not P-256
  sealed_key      text    NULL,                            -- upload: the private key under the key ring (R-SIG-047); configuration: always NULL
  csr             text    NULL CHECK (length(csr) <= 8192), -- pending: the PEM request
  certificate     bytea   NULL,                            -- DER leaf; NULL while pending
  cert_sha256     bytea   NULL CHECK (octet_length(cert_sha256) = 32),
  chain           bytea[] NOT NULL DEFAULT '{}',           -- DER intermediates, then the root
  subject         text    NULL CHECK (length(subject) <= 1024),
  issuer          text    NULL CHECK (length(issuer) <= 1024),
  names           text[]  NOT NULL DEFAULT '{}',           -- the alternative names
  not_before      timestamptz NULL,
  not_after       timestamptz NULL,
  announced_at    timestamptz NULL,
  current_at      timestamptz NULL,
  expires_at      timestamptz NULL,                        -- previous: the moment it stopped signing (R-SIG-048)
  retired_at      timestamptz NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  created_by      uuid    NULL REFERENCES principal (id) ON DELETE SET NULL,
  CHECK ((source = 'upload') = (sealed_key IS NOT NULL)),
  CHECK ((state = 'pending') = (certificate IS NULL)),
  UNIQUE (cert_sha256)
);
CREATE UNIQUE INDEX signing_identities_pending   ON signing_identities ((true)) WHERE state = 'pending';
CREATE UNIQUE INDEX signing_identities_announced ON signing_identities ((true)) WHERE state = 'announced';
CREATE UNIQUE INDEX signing_identities_current   ON signing_identities ((true)) WHERE state = 'current';
```

| State | Meaning | Signs | Listed at `-/npm/v1/keys` | Its signatures served |
|---|---|---|---|---|
| `pending` | an upload's key and request exist; no certificate yet (R-SIG-047) | no | no | — |
| `announced` | the certificate is there; listed so that caches learn the key before it signs (R-SIG-048) | no | yes, `expires: null` | — |
| `current` | the identity that signs | yes | yes, `expires: null` | yes |
| `previous` | signed until `expires_at`; keeps its signatures valid | no | yes, `expires` = `expires_at` | yes |
| `retired` | an administrator retired it (R-SIG-048) | no | no | no; the current identity makes them again |

- **While no identity with a P-256 key is current, nothing of Quader's is on npm's wire:** the keys endpoint answers `{"keys": []}` and no
  document carries Quader's `dist.signatures`, whatever previous identities exist ([Q-SIG-57](#q-sig-57--a-new-key-is-announced-before-it-signs-old-npm-signatures-stay-attestations-are-made-again)):
  npm reports every unsigned package of a registry that offers keys as missing.
- **A key that is not P-256 signs no npm package** ([Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)): its row has no
  `npm_keyid`, the keys endpoint never lists it, and while it is current the previous P-256 identities' signatures are not served either, so
  that a version published meanwhile does not read as missing beside them (npm 11.21.3 `lib/utils/verify-signatures.js`, read
  2026-12-09). Its attestations are made and verify like a P-256 key's (R-SIG-052). The identity page says so (R-SIG-056).
- **A renewal with the same key** (cert-manager's `rotationPolicy: Never`, or a private CA that reissues for the key) is a new row with
  the same `npm_keyid`; the keys endpoint lists a key once, with the expiry of its newest row.
- **What the database never holds:** the private key of the Helm values. Its row holds the public key, the chain and the state.
- An identity whose certificate has expired signs nothing, also while `current`; it stays listed (R-SIG-057 alerts before).

- **Built** (package 1 of stage 2, [developer/signatures.md](../developer/signatures.md#stage-2-quader-signs)): the checks of the table (`signing.ParseChain`, `Chain.Check`, the refusal naming its check), npm's keyid (`signing.NPMKeyID`) and keys document (`signing.NPMKeys`, which the npm package serves), the table `signing_identities` with the CHECK amended by [Q-SIG-149](#q-sig-149--retiring-an-uploaded-identity-drops-its-sealed-key) and the moves of [Q-SIG-145](#q-sig-145--the-identitys-states-move-by-a-table-a-retired-identity-never-comes-back-a-previous-one-does) ([states.go](../../internal/signing/states.go)).

Acceptance criteria:

- Unit (`internal/signing`, milliseconds, material made by the test with `crypto/x509`, the keys of the other types read from
  `signingtest`'s testdata): each row of the table with a passing and a failing sample (P-256 and P-384 pass, also under a CA
  whose own keys are RSA; RSA of 2048, 3072 and 4096 bits, P-521 and Ed25519 are refused with the accepted types named, the RSA key with
  the word that the CA may have one; a leaf without `codeSigning`, one without an alternative name, an expired one, one with 23 hours
  left, a CA certificate as the leaf, a chain without its root, a chain that does not build, a key that is not the leaf's); the state
  table as allowed and refused transitions; the keys document and the served identities leave out an identity whose key is not P-256 and
  are empty while one is current.

### R-SIG-046 · The identity from the Helm values
Priority: **P1** · Covers: quader-only

The owner's reading r8: through Helm, a Secret that cert-manager may issue; Helm wins
([Q-SIG-54](#q-sig-54--where-the-key-lives-in-each-way-and-the-helm-values-win)).

- **The files.** The chart mounts a Secret with `tls.crt` (the leaf and its intermediates), `tls.key` (the key) and `ca.crt` (the root),
  the keys of a cert-manager TLS Secret, into the `worker` pods only, and sets `signing.identity.cert_file`, `key_file` and `ca_file`
  ([ha-and-helm.md](ha-and-helm.md) R-HA-071). The Secret is an existing one, or the one of a cert-manager `Certificate` the chart renders.
- **Loading without a restart.** A worker reads the files at start and compares their content every `signing.identity.reload_interval`
  (default 1 minute), as the TLS reloader does (R-ARCH-035); the kubelet swaps the volume, nothing rolls. A pair that passes R-SIG-045 is
  registered: a row of the source `configuration` is inserted when no row has its certificate, `announced` while another identity is
  current, `current` when none is (R-SIG-048), and `signing.identity.installed` is recorded. A pair that fails is not used, the identity in
  use keeps signing, `signing.identity.refused` is recorded once per content with the reason, and the admin page shows it.
- **The key stays in the worker's memory**, in a type that renders nothing (`observability.Secret`), and in the file; it is written
  nowhere else.
- **Helm wins.** While `signing.identity.cert_file` is set, the identity of the files is the installation's: the admin page shows it with
  "From the Helm configuration" and no controls, an upload or a key request answers `409 signing_identity_managed`, and an uploaded
  identity that is stored stays unused and marked "Not in use: the Helm configuration names the signing identity" (R-UI-268). When the values stop naming one, the identity
  of the files becomes `previous`, and a stored uploaded identity that passes R-SIG-045 is announced; without one Quader signs nothing from
  then on.
- `api` and `packages` read the public part from the database (the keys endpoint, the chain, the trusted root) and never the files.

- **Built:** the worker's watcher ([job/watcher.go](../../internal/signing/job/watcher.go)) reads the three files at its start and every `reload_interval`, registers a passing pair (its key into the worker's holder) and records a refused one once per content in `signing_settings` (Q-SIG-148), which the API answers as `refused`; a worker that starts with no file named lets the identity of the files go (Q-SIG-145). The test shows the identity current, rotated and refused, and, since package 2, a publish to `npm-local` signed with the key of the files and verified against the keys of `npm-local`.

Acceptance criteria:

- Integration (area `signing`, `TestR_SIG_046_…`, about 8 s, files written by the test into the stack worker's directory, announce period
  1 s): a pair becomes current and signs an npm publish; replacing the files with a pair of a new key announces it, then makes it current and
  the old one previous with its `expires_at`, without a restart; a pair with an RSA key of 3072 bits in PKCS#1, as
  cert-manager writes it, is refused with `key_type` and one `signing.identity.refused`, and the old pair keeps signing; a pair with a
  P-384 key becomes current without an npm key ID, and `npm-local` then lists no key and serves no signature; a key request answers 409
  `signing_identity_managed`.

### R-SIG-047 · The identity uploaded in the admin area
Priority: **P1** · Covers: quader-only

The plain path is a certificate request: Quader makes the key, and it never leaves Quader
([Q-SIG-55](#q-sig-55--the-upload-is-a-certificate-request-for-a-key-quader-makes-an-import-is-a-detail)).

1. **Create signing key** (`POST /api/v1/signing/identity/key`): the `api` replica that answers generates a key of the request's
   `keyType` (ECDSA P-256 by default, or ECDSA P-384, [Q-SIG-425](#q-sig-425--the-key-requests-type-is-chosen-behind-more-options-p-256-in-the-field-p-384-to-choose)), seals it
   under the key ring's active key into `signing_identities.sealed_key` (a registered sealed column, row key the identity's `id`,
   [architecture.md](architecture.md) R-ARCH-021) in the transaction that writes the row `pending`, forgets it, and answers a PKCS#10
   request (PEM) for the subject and alternative names the form names, asking for `digitalSignature` and `codeSigning`. The form's fields
   hold the defaults: common name `Quader signing`, the URI `server.base_url`.
2. **Upload certificate** (`PUT /api/v1/signing/identity/certificate`): the certificate your CA issued, with its chain (PEM, the
   leaf first; the root last or in `ca`). It is checked by R-SIG-045 and against the pending key (`422 signing_key_mismatch`), and the
   identity is announced, or current when none is (R-SIG-048).

- **Import** (`POST /api/v1/signing/identity/import`), behind **More options**: an ECDSA P-256 or P-384 private key in PEM (PKCS#8
  or SEC 1, unencrypted, or an
  encrypted PKCS#8 whose passphrase is used once and not kept, as Debian's import, [formats/debian.md](formats/debian.md) R-DEB-015) and
  the chain, for a CA that hands out key and certificate together or a key moved from another installation. PKCS#12 is not taken; the
  manual names `openssl pkcs12 -in <file> -nodes` to convert. The derivation an encrypted key names runs before its passphrase is
  judged, so one above 10,000,000 PBKDF2 iterations or scrypt above 256 MiB (128·N·r bytes) or p 4 is refused before it runs (OpenSSL
  writes 2,048 iterations, or N 16,384, r 8, p 1), and one derivation runs at a time per process.
- **Discard** (`DELETE /api/v1/signing/identity/pending`) removes a pending key and its request.
- The plaintext key is held in a type that renders nothing, never logged, and in no answer, audit event, journal entry or error text. The
  request, the certificate and the chain are public.
- **Who opens it:** the job `signing` in the worker, for its signing calls (R-SIG-049). `api` never opens it after the generation or the
  import: the check of a certificate against the pending key compares the stored public key.
- **Re-sealing:** the task `secrets-reencrypt` walks the column like every registered column.

- **Built:** the store ([store/store.go](../../internal/signing/store/store.go)) makes and seals the key in the row's transaction (`internal/signing/key`, the sealed column registered with the key ring and walked by `secrets-reencrypt`), answers the request with the defaults of [Q-SIG-147](#q-sig-147--the-key-requests-defaults-are-the-servers-too-and-its-bounds), takes the CA's certificate against the stored public key, imports PKCS#8, SEC 1 and encrypted PKCS#8 (`signing.ParseKey`, which refuses a PKCS#1 block as an RSA key without reading it), and discards a pending key. The refusals beyond the specification's are [Q-SIG-146](#q-sig-146--the-apis-refusals-beyond-the-three-the-specification-names-and-the-public-answers-without-an-identity)'s.

Acceptance criteria:

- Integration (area `signing`, `TestR_SIG_047_…`, about 3 s, a CA of the test): a key request answers a request that parses, holds a P-256
  key, the base URL as its URI and the code-signing use; the CA's certificate for it is accepted, the identity becomes current and signs;
  a certificate for another key answers 422 `signing_key_mismatch`; an import of a key and a chain becomes current; `sealed_key` does not
  open under another row's key; no answer, audit event or captured log line of the test holds `PRIVATE KEY`.
- Unit (`internal/signing`, `internal/api/v1`, milliseconds): a request for P-256 and for P-384 holds a key of that type and is
  signed with its hash; another type is refused at `/keyType` with the two named; the form's `keyType` reaches the store; an import of a
  P-384 key is taken, one of an RSA key, in PKCS#8 or PKCS#1, or of an Ed25519 key refused.

### R-SIG-048 · Rotation, removal, retirement, and what the old signatures do
Priority: **P1** · Covers: quader-only

- **Announce, then switch** ([Q-SIG-57](#q-sig-57--a-new-key-is-announced-before-it-signs-old-npm-signatures-stay-attestations-are-made-again)).
  A new identity beside a current one is `announced`: listed at the keys endpoint for `signing.identity.announce_period` (default
  10 minutes), so that a cache of the keys document (the Bastion, a remote of another registry in front of this one) holds the new key
  before a signature made with it reaches that cache; the current one keeps signing meanwhile. The job `signing` then switches in one
  transaction: the announced identity becomes `current`, the current one `previous` with `expires_at = clock_timestamp()`. An
  installation's first identity, with none current, is current at once. With the Helm way the old key stays in the memory of the workers
  that loaded it, after cert-manager has replaced the files; a worker that starts during the announce period holds only the new key, leaves
  a run to a worker that holds the old one while the job has attempts left, and signs from the switch
  ([Q-SIG-523](#q-sig-523--a-worker-without-the-key-of-the-files-leaves-the-run-to-another-while-attempts-are-left)).
- **No signature with a key after its switch.** A signing transaction holds a shared lock on the current identity's row and checks its
  state before it writes; the switch locks the row exclusively; so every npm signature of an identity is on a version published before its
  `expires_at`. That is what npm's client compares, `time[<version>]` against the key's `expires`, and an expired key aborts the whole run
  with `EEXPIREDSIGNATUREKEY` (pacote 22.0.1 `lib/registry.js`, npm 12.2.3 `lib/utils/verify-signatures.js`, read 2026-11-21), so a
  late signature would break every client's run, not one package. A worker whose loaded key is not the current identity's signs nothing and
  leaves the work due.
- **npm signatures of a previous identity stay valid and are not made again**: its key stays listed with its `expires`, and every version
  it signed was published before.
- **Attestations are made again** by the new current identity (R-SIG-053): a bundle carries the leaf certificate, and without a log or a
  timestamp ([Q-SIG-63](#q-sig-63--no-transparency-log-and-no-timestamp-authority-in-stage-2)) a verifier checks it at the current time, so
  an attestation stops verifying when its certificate expires. Cost: one ECDSA signature (tens of microseconds) and about 3 KiB written per
  attestation; a million attestations take minutes of one worker and write about 3 GB (estimates); with cert-manager's 90-day certificate
  renewed after 60 days, six times a year.
- **Remove** (`DELETE /api/v1/signing/identity` for the current uploaded identity; an identity of the Helm values is removed by taking it
  out of the values): it becomes `previous`. With no identity current, no key and no npm signature of Quader is on the wire (R-SIG-045); attestations already made
  stay stored and served and verify until their certificate expires. A later identity brings the previous keys and their signatures back
  and makes the attestations again.
- **Retire** (`POST /api/v1/signing/identities/{id}/retire`, a previous identity; for a key believed taken): it leaves the keys list at
  once, none of its signatures is served, and the job makes each of its npm signatures and attestations again with the current identity
  (priority 2); until then those npm versions read as missing a signature. Retiring narrows trust and carries the journal flag
  (R-SIG-057). A cache outside the replica (a Bastion, another registry's remote, npm's own) keeps a document with the retired signature
  until it revalidates, and `npm audit signatures` aborts there on the key the keys endpoint no longer lists: a key believed taken is
  withdrawn at once all the same.
- **Which signatures a document serves changes** with a removal, a retirement, the first current identity after none, and a switch
  between a current identity with a P-256 key and one with another type (Q-SIG-53): the job raises
  the revision of every npm package whose document changes (R-NPM-009), in batches of 1,000 packages. Before the raise a document already
  carries a validator of its own: it names the identities its statement read (R-NPM-013,
  [Q-SIG-28270](#q-sig-28270--a-local-npm-documents-validator-names-the-identities-its-statement-read)).

- **Built of this** (the identity's own states): the announce period, the switch by the job under the exclusive lock of every identity (`store.SwitchDue`), the shared hold of a signing transaction (`store.HoldCurrent`, refused once the identity is not current or has expired), the removal and the retirement with their events and journal entries, the keys document per state. The attestations' part (made again) is package 3's.
- **Built** (package 2 of stage 2, the npm half): the documents serve the signatures of the current and the previous identities while one is current (`signing.NPMServed`, the statement of the document, [Q-SIG-159](#q-sig-159--a-document-serves-a-signature-by-its-identitys-state-read-in-the-documents-statement)); the job compares that set with the one it stored at its last look in every run, also with signing off and with no identity current, and raises the revision and `time.modified` of every package whose versions carry a signature of an identity that joined or left it, in transactions of 1,000 packages ([Q-SIG-160](#q-sig-160--the-job-compares-what-the-documents-serve-in-every-run-and-raises-the-revisions-itself)); the versions of a retired identity get work of the reason `retired` at priority 2, and the signature made again replaces the retired one's attachment of the version ([Q-SIG-162](#q-sig-162--a-signature-made-again-after-a-retirement-replaces-the-retired-ones-attachment)). The integration test shows the rotation, the retirement and the removal end to end (`TestR_SIG_050_QuaderSignsTheVersionsOfLocalNpmRepositories`, its subtests named R-SIG-048).

Acceptance criteria:

- Unit (`internal/signing`, milliseconds): a signing transaction that began before a switch and commits after it is refused; the keys
  document for each combination of states.
- Integration (area `signing`, `TestR_SIG_048_…`, about 4 s, announce period 1 s): after a rotation, a version signed before carries the old
  keyid and its `time` lies before the old key's `expires`; a version published after carries the new keyid; the old identity's
  attestations are made again by the new one; retiring the old identity removes its key from the keys answer and its signatures from the
  documents, and the job signs those versions again; removing the current identity makes the keys answer `{"keys": []}`.

### R-SIG-049 · Where signing runs: the job `signing` in the worker
Priority: **P1** · Covers: quader-only

Only the worker holds and opens the key ([Q-SIG-56](#q-sig-56--only-the-worker-holds-the-key-and-a-job-signs)).

- **The work** is a row per item and kind, written in the commit's transaction by the item store's commit hook (an npm version's tarball in
  a local repository: `npm`; an attestation subject of R-SIG-044: `attestation`) and by the job's own steps:

  ```sql
  CREATE TABLE signing_work (
    kind        text     NOT NULL CHECK (kind IN ('npm', 'attestation')),
    item_id     bigint   NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    reason      text     NOT NULL CHECK (reason IN ('upload', 'fill', 'checks', 'malware', 'rotation', 'retired', 'discovery')),
    priority    smallint NOT NULL CHECK (priority BETWEEN 0 AND 3),
    not_before  timestamptz NOT NULL DEFAULT now(),
    attempts    integer  NOT NULL DEFAULT 0,
    failed      boolean  NOT NULL DEFAULT false,
    PRIMARY KEY (kind, item_id)
  );
  CREATE INDEX signing_work_due ON signing_work (priority, not_before) WHERE NOT failed;
  ```

- **The job** `signing` (queue `signing`, `coalesce`, 3 attempts; `jobs.workers.signing`, default 1; `signing.concurrency`, default 4,
  operations in flight) takes due rows by priority: 0 an npm signature of a publish (a pipeline may run `npm audit signatures` next), 1 the
  attestation of an upload, 2 the attestation of a fill and what a retirement left, 3 discovery and the attestations a rotation left. It is
  woken by the commit, by the verdicts R-SIG-053 waits for, and by an identity's change.
- **Discovery** (the job's first step and the task `signing`, default `*/10 * * * *`) finds, in batches of 10,000 in item order, the npm
  versions of local repositories without a served signature and the attestation subjects without an attestation of the current identity:
  what was stored before an identity existed, what a restore of the database loaded, what a rotation or a retirement left.
- **Attempts:** an operation that could not run (the object store for an OCI referrer, the database) spends one of `signing.max_attempts`
  (default 5) and is due again after a doubling back-off from one minute; after the last it is `failed`, recorded once an hour per kind and
  code (`signing.failed`), and discovery makes it due once a day. A current identity's key that does not open fails the run, and the job's
  own back-off tries it again within seconds ([Q-SIG-522](#q-sig-522--a-key-that-does-not-open-fails-the-run-and-the-jobs-back-off-tries-it-again)).
  So does a worker whose files lack the current identity's key, except on the job's last attempt, which skips and wakes the job at the
  switch ([Q-SIG-523](#q-sig-523--a-worker-without-the-key-of-the-files-leaves-the-run-to-another-while-attempts-are-left)).
- **Replicas.** Every worker replica holds the same key; the job runs once in the installation (`coalesce`), so no two replicas sign the same
  item. Should a lost lease ever let two sign, ECDSA's two signatures differ and both verify, npm checks every entry of `dist.signatures`
  (verified in pacote) and both pass, and a second attestation replaces the first: no coordination is needed beyond the switch's lock of
  R-SIG-048.
- **No other role opens the key.** `api` and `packages` read public parts; the composition root wires the signer for the roles `worker`
  and `all` only.

- **Built:** the frame ([job/job.go](../../internal/signing/job/job.go)): the table `signing_work`, `store.Enqueue` (in the commit's transaction, waking the job), the job `signing` on the queue `signing` with its task, the order by priority and time, the attempts with their back-off and the daily retry, `signing.failed`, the metrics, and `job.Kind` that a package registers ([Q-SIG-150](#q-sig-150--the-jobs-frame-kinds-the-packages-register-one-discovery-step-per-run-a-job-that-only-switches-without-a-kind)). Only the roles worker and all build the holder and the job; `internal/archtest` holds the importers of `internal/signing/key` and `internal/signing/job` (`CheckSigningKey`).
- **Built** (package 2 of stage 2): the kind `npm` ([npmsign](../../internal/signing/npmsign/npmsign.go)): a publish to a local repository writes its row (reason `upload`, priority 0) in the commit's transaction through the npm data port, only while signing is on and an identity is current ([Q-SIG-158](#q-sig-158--a-publish-writes-its-work-only-while-signing-is-on-and-an-identity-is-current)) whose key is P-256 ([Q-SIG-429](#q-sig-429--npms-work-is-written-only-while-the-current-identity-signs-npm)); one operation signs the versions of a package that have due rows together and raises the package's revision once ([Q-SIG-157](#q-sig-157--one-operation-signs-the-due-versions-of-a-package-together)); discovery finds the tarballs of the live versions of local repositories without a served signature. The frame gained `Kind.Served`, called once per run whatever the identity's state (Q-SIG-160). Measured on the development machine: a publish's signature stood in the document 0.33 s after the publish's answer (the integration test asserts 5 s, so that a loaded runner does not fail it).
- **Built** (package SIG-FOLLOW): a key that does not open is an error of the run (Q-SIG-522).
- **Built** (package SIG-HELD): a worker whose files lack the current identity's key fails the run while the job has attempts left, and
  every run of the job, woken or scheduled, has the task's 3 attempts (Q-SIG-523).

Acceptance criteria:

- Unit (`internal/signing/job`, under a second): the order by priority and time, the back-off, the attempts, a key that opens only on the
  retry, a worker without the key of the files that leaves the run to one that holds it; `internal/archtest` (milliseconds): only
  `internal/signing` opens `signing_identities.sealed_key` and reads `signing.identity.key_file`, and the wiring of `api` and `packages`
  builds no signer.
- Integration (area `signing`, `TestR_SIG_049_…`, about 2 s): a publish to `npm-local` carries `dist.signatures` within 2 s of its answer;
  a version stored before the identity existed is signed by discovery.

### R-SIG-050 · npm: registry signatures of local packages, and the keys endpoint
Priority: **P1** · Covers: PKG-NPM-037

What npm's client does, read on 2026-11-21 in npm 12.2.3's `lib/utils/verify-signatures.js` and pacote 22.0.1's `lib/registry.js`, and
checked against npmjs's live key with `ssh-keygen` and `openssl`:

- The signed message is `${_id}:${_integrity}`: `<name>@<version>:<dist.integrity>`; the check is `crypto.createVerify('SHA256')` with a
  base64 DER ECDSA signature, and every entry of `dist.signatures` must verify.
- The keys come first from the public Sigstore TUF repository (the target `<host><path>/keys.json`); for a registry that is not there,
  npm warns ("Fetching verification keys using TUF failed. Fetching directly from …") and reads `<registry URL>-/npm/v1/keys`, once per
  registry URL; 404 or 400 there means no keys. Any other failure of the TUF step aborts the run, so a build
  network without a route to `tuf-repo-cdn.sigstore.dev` cannot run the command, for a remote's packages as for local ones; whether a client
  with a warm TUF cache can was not verified.
- `keyid` is looked up as a string and never checked against the key; `keytype` and `scheme` are not read, and the documentation names
  only `ecdsa-sha2-nistp256`.
- `expires` is compared with `time[<version>]` of the full document (2015-01-01 when `time` is absent); a signature of an expired key
  aborts the run with `EEXPIREDSIGNATUREKEY`.
- The outcomes: every package verified, exit 0, "N packages have verified registry signatures"; a registry with keys and a version without
  a signature, "N packages have missing registry signatures but the registry is providing signing keys", exit 1; an invalid signature,
  exit 1; a registry without keys, its packages not counted; a signature whose `keyid` the keys answer lacks, the run aborts.

What Quader does ([Q-SIG-58](#q-sig-58--npm-quader-signs-the-versions-of-local-repositories-only),
[Q-SIG-59](#q-sig-59--npm-signed-right-after-the-publish-and-what-was-stored-before-by-a-background-pass)):

- **Signed:** every version of a local npm repository, by the current identity when its key is P-256 (with another type no version is
  signed and none is served, R-SIG-045), as `{"keyid": "<npm_keyid>", "sig": "<base64 DER>"}`
  over `<name>@<version>:<dist.integrity>`, stored as a signature of the role `registry` and the scheme `npm-registry` with `identity_id`
  set, attached `issued` to the version's tarball (R-SIG-054). The full and the abbreviated documents render `dist.signatures` from the
  stored signatures whose identity is listed (R-SIG-045); a client's own `dist.signatures` stays refused at the publish (R-NPM-007).
- **Not signed:** a remote's versions keep their upstream's `dist.signatures` byte for byte (R-SIG-028, unchanged); a virtual repository's
  version entry is its winning member's (R-NPM-030), with that member's signatures.
- **When:** at priority 0, woken by the commit; within 2 s of the publish's answer on an idle installation (a target the package that
  builds it measures). Until then the version has no signature and reads as missing, exit 1.
  The same holds during the backlog after the first identity with a P-256 key (Q-SIG-429), up to the task's ten minutes for a version
  published in the moment that identity became current (Q-SIG-158), and after a retirement (R-SIG-048). A restore from the trash writes the
  same work in its transaction for each restored version without a served signature, such as one a retirement passed by while it lay there;
  a copy is a publish and writes it as one ([Q-SIG-507](#q-sig-507--a-restore-and-a-copy-write-their-signing-work-at-once)). Signing raises
  the package's revision and `modified_at` like a dist-tag change (R-NPM-009, R-NPM-012), once per package and job run, so every replica's
  rendition and every virtual repository's merge carries it.
- **What was published before the identity existed** is signed by discovery with the first current identity: a million versions are
  about a minute of one worker's CPU and a revision per package (an estimate).
- **The keys endpoint** of a local repository (R-SIG-028's `{"keys": []}` replaced while an identity with a P-256 key is current) lists the
  announced and the current identity with `expires: null` and each previous one with its `expires_at`, each keyid once:

  ```json
  {
    "keys": [
      {"keyid": "SHA256:Zq2b…", "keytype": "ecdsa-sha2-nistp256", "scheme": "ecdsa-sha2-nistp256", "key": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…", "expires": null},
      {"keyid": "SHA256:Kt1x…", "keytype": "ecdsa-sha2-nistp256", "scheme": "ecdsa-sha2-nistp256", "key": "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE…", "expires": "2027-02-01T10:00:00.000Z"}
    ]
  }
  ```

  `key` is the base64 DER SubjectPublicKeyInfo on one line. `keyid` is `SHA256:` followed by the standard base64, without padding, of the
  SHA-256 of the key's SSH wire form (`ecdsa-sha2-nistp256`, `nistp256`, the uncompressed point): the form npmjs publishes, verified on
  2026-11-21 (`ssh-keygen -lf` of npmjs's current key gives its keyid `SHA256:DhQ8wR5APBvFHLF/+Tc+AYvPOdTpcIDqOhxsBHRwC7U`; the SHA-256 of
  the DER key does not). Go computes it with `ssh.FingerprintSHA256` of `golang.org/x/crypto/ssh`, a module already in the build.
  `expires` is ISO 8601 UTC with milliseconds. Every local npm repository of the installation lists the same keys.
- **A virtual repository** answers the union of its members' keys by keyid (R-SIG-028, unchanged), which holds Quader's keys for a local
  member while an identity with a P-256 key is current. Without one (none, or a key of another type, Q-SIG-53) the keys of a remote member
  alone make npm expect signatures: it lists the local packages as missing one, exit 1, and verifies the upstream's. With one that does not
  sign (`signing.enabled: false`, an expired certificate) the keys and the stored signatures stay served, and a version published meanwhile
  reads as missing, through its local repository too. A remote in front of another Quader's local repository receives that installation's
  keys and signatures like any upstream's.
- **What `npm audit signatures` then reports** for a project that installs `@acme/ui` of `npm-local` and `lodash` of npmjs through
  `npm-all`: "2 packages have verified registry signatures", exit 0.

- **Built** (package 2 of stage 2, [developer/signatures.md](../developer/signatures.md#package-2-of-stage-2-built)): the signature
  (`signing.SignNPM`, the entry `{"keyid", "sig"}`) stored through the signature store (`RecordIssued`: scheme `npm-registry`, role
  `registry`, valid and never due, `identity_id` set, attached `issued` to the tarball); the full, the abbreviated and the version document
  render `dist.signatures` from the stored signatures whose identity is listed, read in the statement that reads the document's rows, and
  `document.RenderVersion` is 3; the keys endpoint of a local repository answers `signing.NPMKeys` over the replica's snapshot of the
  identities, and a virtual repository adds Quader's keys once, for its first enabled local member, in member order. The format reads both
  through its data port, the format contract is unchanged ([Q-SIG-156](#q-sig-156--the-npm-format-reads-quaders-keys-and-signatures-through-its-data-port)).
  What deviates from the text above: a version whose identity is retired is signed again and the retired signature's attachment is removed
  (Q-SIG-162); the client setup's tab `verify` of R-SIG-055 comes with the attestations ([Q-SIG-163](#q-sig-163--the-client-setups-tab-verify-comes-with-the-attestations)).
  The end-to-end case runs against a remote (`npm-signed-remote`) and a virtual repository (`npm-signed`) of its own over `npm-local`, so
  that no keys document another case stored of `npm-remote` stands in its way, and the npm test upstream announces, through its control
  API, the key of registry.npmjs.org that signed the recorded left-pad. Run on 2026-11-21 on a kind cluster of the development machine, npm
  12 printed "npm warn Fetching verification keys using TUF failed. Fetching directly from https://localhost:18943/api/npm/e2e/npm-signed/.",
  "audited 2 packages in 1s" and "2 packages have verified registry signatures", exit 0. By npm's source, as read above, that fallback
  follows only a TUF answer without a target for the registry, and any other failure ends the run: the client pod reached the public TUF
  repository (the traffic itself was not captured).

Acceptance criteria:

- Unit (`internal/signing`, `internal/formats/npm`, milliseconds): the keyid of npmjs's published key computed from its `key` equals
  `SHA256:DhQ8wR5APBvFHLF/+Tc+AYvPOdTpcIDqOhxsBHRwC7U` (the vector read on 2026-11-21); a signature of the signer verifies with pacote's
  check written in Go (SHA-256, DER); the keys document for each combination of states and key types; `dist.signatures` rendered only for
  listed identities, in the full and the abbreviated document.
- Integration (area `signing`, `TestR_SIG_050_…`, about 3 s, bytes): a publish to `npm-local` carries the current keyid in the documents of
  `npm-local` and `npm-all`; the keys of `npm-all` hold the npm stub's key and Quader's; the keys of `npm-remote` the stub's alone;
  a version published while signing is off carries no signature and gets it once signing is on again (R-SIG-058).
- End to end (the set `e2e (npm)`, one case, about 6 s, a package of a few hundred bytes): `npm publish` to `npm-local`, a wait until its
  document carries the signature, `npm install` through `npm-all` of it and of a package of the npm test upstream, and `npm audit
  signatures` exits 0 and reports both verified. The case needs the client pod to reach the public Sigstore TUF repository, or the npm
  clients image to carry a warm TUF cache; which one works without the network is not verified, and the package that builds it
  reads it.

### R-SIG-051 · The receipt attestation: an in-toto statement with a predicate of Quader's own
Priority: **P1** · Covers: quader-only

The owner's decision Q-SIG-11 (a): "a signed statement per artifact: digest, origin, the signature check's result, the malware verdict
with its database, the vulnerability scan's state". Each fact is weighed by whether it stays true once signed
([Q-SIG-61](#q-sig-61--the-statement-in-toto-v1-with-a-receipt-predicate-of-quaders-own-without-trust-states)).

#### Receipt attestation v1

```json
{
  "_type": "https://in-toto.io/Statement/v1",
  "subject": [
    {"name": "quader.example.com/web/npm-local/@acme/ui/-/ui-1.2.0.tgz",
     "digest": {"sha256": "5f1c…", "sha512": "9b0e…"}}
  ],
  "predicateType": "https://github.com/guided-traffic/quader/blob/main/docs/spec/signatures.md#receipt-attestation-v1",
  "predicate": {
    "installation": {"id": "6c3e…", "url": "https://quader.example.com"},
    "repository": {"project": "web", "key": "npm-local", "format": "npm", "class": "local"},
    "artifact": {"path": "@acme/ui/-/ui-1.2.0.tgz", "name": "@acme/ui", "version": "1.2.0", "size": 18342},
    "receivedAt": "2026-11-21T10:02:03.456Z",
    "origin": {
      "kind": "upload",
      "principalKind": "ci"
    },
    "signatures": [
      {"role": "provenance", "scheme": "sigstore-bundle", "integrity": "valid",
       "identity": "https://gitlab.example.com/platform/ui//.gitlab-ci.yml@refs/heads/main",
       "issuer": "https://gitlab.example.com", "keyIds": ["9a41…"]}
    ],
    "malware": {"state": "clean", "database": "main-62.daily-27450.bytecode-339",
                "databaseBuiltAt": "2026-11-21T06:10:00Z", "scannedAt": "2026-11-21T10:02:05.120Z"},
    "vulnerabilities": {"state": "evaluated", "grade": "A",
                        "counts": {"critical": 0, "high": 0, "medium": 0, "low": 2, "unknown": 0},
                        "dataAt": "2026-11-21T04:00:00Z"},
    "issuedAt": "2026-11-21T10:02:06.001Z"
  }
}
```

A remote's fill has `"origin": {"kind": "fill", "upstream": "https://registry.npmjs.org/", "fetchedAt": "…"}`, `upstream` only where the
remote's upstream is a preset of its format; a repository without the
malware scanning `"malware": {"state": "not_scanned"}`; an OCI subject is the manifest's digest under the name
`<host>/<project>/<repository>/<image>`, and its `artifact` names the image, the tag that brought it and the media type.

- **The statement** follows the in-toto attestation framework v1 (`spec/v1/statement.md`, read 2026-11-21): `_type`
  `https://in-toto.io/Statement/v1`, subjects matched by digest, `name` informative. The subject carries the item's SHA-256, and for an npm
  tarball also its SHA-512, npm's integrity.
- **The predicate type** is a fixed URI of this repository with its version, resolving to this section (a type URI should resolve and
  should carry a version, the framework's `field_types.md`). From the first stable release on, a change that removes or renames a field is
  `v2`; an added field keeps `v1` (Q-SIG-2247).
- **What is in, and why each stays true:**

  | Field | Source | Stays true because |
  |---|---|---|
  | `receivedAt`, `origin` | the item's commit; `artifact_origins` (R-SIG-010); for a fill the remote's upstream and the fill's time | facts of the receipt, which never change. An upload names the kind of account alone, `principalKind`: `user`, `service_account`, `ci` or `anonymous`, absent where no kind was recorded (Q-SIG-2246) |
  | `signatures` | stage 1's signatures attached to the subject in this repository at the issue: role, scheme, the integrity state, identity, issuer, key IDs | the integrity state is a fact of the bytes; the **trust state is left out**, because it depends on the anchors of a scope and is recomputed when they change (R-SIG-012), so a signed copy would contradict the screens after the next anchor change |
  | `malware` | the blob's verdict (R-MAL-002): state, database version and date, scan time | a snapshot with its date; a change of the state makes the attestation again (R-SIG-053), a rescan that keeps the state does not |
  | `vulnerabilities` | the version's evaluation state (R-VULN-001), its grade (R-VULN-038), its open findings per severity, the advisory data's date | a snapshot as of `dataAt`, named so; it is not made again when advisories change, which would sign most versions daily; whoever needs today's state asks the API |
  | `issuedAt` | the signing time | Quader's claim; no log and no timestamp proves it (Q-SIG-63) |

- **Left out:** the trust state, a project's anchors, any secret, and who uploaded: the account's name and the pipeline's claims. One signed
  document serves every reader, and only an internal caller is shown them (Q-SIG-2240). A publisher who wants to show provenance to the
  outside signs in CI.
- **One statement per attested item:** a NuGet version's `.nupkg` and `.snupkg` get one each; an OCI index gets one for the index.
- **Bounds:** a statement of at most 16 KiB; at most 32 entries in `signatures` (R-SIG-013).

- **Built** ([internal/signing/statement](../../internal/signing/statement/statement.go), the facts read by
  [internal/signing/attest](../../internal/signing/attest/attest.go)): the statement and its bounds; more than 16 KiB leaves out signatures and
  counts them in `signaturesOmitted`. A fill's `upstream` is the URL the item was fetched from
  ([Q-SIG-189](#q-sig-189--a-fills-upstream-is-the-url-the-item-was-fetched-from)). One signed document serves every reader of the
  repository, so it names that URL only where every reader may read it: in a remote whose upstream, as configured when the receipt is
  issued, is a preset of its format
  ([Q-CUR-344](remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view)). A receipt
  issued before stays as it was signed ([Q-SIG-2248](#q-sig-2248--a-receipt-signed-before-keeps-what-it-states)). An image's `artifact` names the image and the media type
  and no tag (Q-SIG-181); an image's malware state is the worst verdict of its config and layers; the vulnerability snapshot is the report's
  evaluation of the version in its repository ([Q-SIG-190](#q-sig-190--the-vulnerability-snapshot-is-the-reports-evaluation-read-over-every-repository)).

Acceptance criteria:

- Unit (`internal/signing/statement`, milliseconds): the statements of an upload by a CI job, an upload without a recorded kind, a remote
  fill, an OCI index, an item with an `infected` verdict and one whose checks have not answered equal their golden files; no statement
  carries a trust state, an account's name, a CI job's claims or an e-mail address.
- Unit (`internal/signing/attest`, `TestR_SIG_051_AnUploadStatesTheKindOfAccountAndAFillItsUpstream`, microseconds): each recorded kind and
  what the receipt states of it.

### R-SIG-052 · The envelope, the trusted root, and how a client verifies
Priority: **P1** · Covers: quader-only

[Q-SIG-62](#q-sig-62--the-envelope-a-sigstore-bundle-with-a-dsse-envelope-and-the-leaf-certificate).

- **The envelope.** The statement is signed as a DSSE envelope (payload type `application/vnd.in-toto+json`, its pre-authentication
  encoding, one signature of the identity's key with the hash sigstore's verifier pairs with its type: ECDSA P-256 over SHA-256, P-384
  over SHA-384) inside a Sigstore bundle of the media type `application/vnd.dev.sigstore.bundle.v0.3+json`
  whose verification material is the identity's leaf certificate, with no transparency-log entry and no timestamp (Q-SIG-63). It is made
  from the protobuf types of Sigstore's bundle specification and read back through sigstore-go's `pkg/bundle` before it is stored; both are
  in the build already (R-SIG-014), so stage 2 adds no module. sigstore-go's own `pkg/sign` is not used: it would link a Fulcio client with an
  OAuth flow into the binary ([Q-SIG-182](#q-sig-182--the-bundle-is-built-from-sigstores-protobuf-types-not-with-sigstore-gos-sign-package)).
- **The leaf alone**, because sigstore-go refuses a chain in a v0.3 bundle unless its verifier opts in, and cosign takes one only with
  `--allow-certificate-chain` (cosign 3.1.3 and later); with the leaf alone, the intermediates and the root come from the verifier's
  trusted root (the bundle's protobuf specification, sigstore-go's `pkg/bundle`, cosign's `options/verify.go`, read 2026-11-21).
- **The trusted root Quader serves**, `GET /api/v1/signing/trusted-root.json`: a Sigstore trusted root
  (`application/vnd.dev.sigstore.trustedroot+json;version=0.1`) with one certificate authority per distinct chain of the current and the
  previous identities (its intermediates first, its root last, `validFor` from the earliest `not_before` to the latest `not_after` of the
  identities under it) and no transparency logs, CT logs or timestamp authorities. `GET /api/v1/signing/chain.pem` answers the current
  chain. Both are public material ([Q-SIG-72](#q-sig-72--the-trusted-root-and-the-chain-are-public)).
- **How a client verifies an image's attestation** (cosign 3.1.4, read in its source on 2026-11-21, not run against Quader):

  ```shell
  curl -fsSo quader-trusted-root.json https://quader.example.com/api/v1/signing/trusted-root.json
  cosign verify-attestation \
    --trusted-root quader-trusted-root.json \
    --certificate-identity https://quader.example.com \
    --certificate-oidc-issuer-regexp '.*' \
    --insecure-ignore-tlog --insecure-ignore-sct \
    --type https://github.com/guided-traffic/quader/blob/main/docs/spec/signatures.md#receipt-attestation-v1 \
    quader.example.com/web/docker-local/app@sha256:<digest>
  ```

  `--certificate-oidc-issuer-regexp '.*'` because a certificate of your CA carries no issuer extension of Sigstore's and cosign
  then reads its issuer as empty; the two `--insecure-ignore-…` flags because the bundle has no log entry and no certificate-transparency
  timestamp. A file's attestation: `cosign verify-blob-attestation --bundle <file>.quader.sigstore.json` with the same trust and identity
  flags and `--type`, and the file (or `--digest` with `--digestAlg`), offline. What the predicate must say (`malware.state` `clean`, an
  upload from a protected ref) is the consumer's policy: cosign's `--policy` (CUE or Rego) or a cluster's policy engine.
- **Policy engines:** Kyverno's image validating policy documents a certificate chain with `insecureIgnoreTlog` and `insecureIgnoreSCT`
  (its documentation, read 2026-11-21, not run against Quader); Sigstore's policy-controller in its bundle mode needs a timestamp
  authority or a log and cannot verify Quader's attestations (its validator's source, read 2026-11-21;
  [H-1189](../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim)).
- **Not used:** a Notary Project signature carries no predicate (its payload is a descriptor only, the Notary Project's signature
  specification); the older cosign layout (an `.att` tag, the chain in annotations) is verified only through flags cosign has deprecated
  and removed on its main branch.
- **Size:** about 2.5 KiB a bundle: the statement about 1 KiB in base64, the leaf about 1.1 KiB, the signature 96 bytes (component sizes
  from Sigstore's conformance examples, the total an estimate).

- **Built** ([internal/signing/bundle](../../internal/signing/bundle/bundle.go)). Verified in the unit test: sigstore-go v1.4.0 takes the
  trusted root Quader builds (no logs, no CT logs, no timestamp authorities) through `root.NewTrustedRootFromJSON`, its verifier with
  `verify.WithCurrentTime()` alone, and verifies a bundle of a private CA's leaf for the identity's URI with an issuer regexp of `.*`; the
  integration test verifies the bundle the API serves against the trusted root the API serves.

Acceptance criteria:

- Unit (`internal/signing/bundle`, milliseconds, a CA of the test): a bundle of the signer verifies with sigstore-go's verifier against the
  trusted root Quader builds (`verify.WithCurrentTime`, no log, no timestamp), and does not with a flipped byte of the statement, under a
  trusted root of another CA, or at a time outside the leaf's validity; the trusted root holds one authority per distinct chain.
- End to end (the set `e2e (oci)`, one case, about 4 s, an image of a few hundred bytes pushed through the registry API): `cosign
  verify-attestation` with the command above exits 0 for the image in the set's local repository, and non-zero with
  `--certificate-identity https://other.example.com`. The cosign binary joins the OCI clients image, pinned once; what it adds to the image
  and to the leg's load time is not measured, and the package that builds it writes the measured numbers here. Built as
  `TestOCIAttestation_R_SIG_052_CosignVerifiesQuadersAttestationOfAPushedImage` ([oci_attestation_test.go](../../test/e2e/oci_attestation_test.go)):
  cosign 3.1.4 of `E2E_OCICLIENTS_COSIGN_IMAGE`, the official binary in an image of its own that only the set `oci` copies onto the
  control-plane node ([Q-SIG-192](#q-sig-192--cosign-reaches-the-set-oci-alone-as-its-binary-copied-onto-the-control-plane-node)).
  Measured on 2026-11-22 on a kind cluster of the package's own at a load of 30 to 60: the verification exits 0 in 0.18 s once the
  attestation stands (2.3 s for the subtest with one wait for the job), the other identity is refused in 0.2 s ("expected SAN value
  "https://other.example.com""); the case takes 37 s when it runs first, most of it the set's shared fixture (the scatter profile, the
  repositories), which the set pays once. cosign is 136.4 MB as `docker save` writes its image (the Docker client image stays at
  326.7 MB); copying the binary onto the node took 1.3 to 4.8 s, about what it added to the Docker client image's `kind load` when it was
  inside it (7 to 9 s without, 10 s with); `oci-closing` and `oci-long` load nothing of it.

### R-SIG-053 · When an attestation is made, made again and removed
Priority: **P1** · Covers: quader-only

[Q-SIG-64](#q-sig-64--an-attestation-is-made-after-the-first-verdicts-and-made-again-on-a-change-of-malware-state-or-identity).

- **Made** once the item's checks have their first verdict: the malware scan where it applies (a state other than `pending`, R-MAL-002),
  the image scanning or the version's evaluation where it applies (not `pending_scan` or `pending_data`, R-VULN-001), and stage 1's checks
  of the signatures attached at the commit (none `pending`); or after `signing.attestations.wait_for_checks` (default 1 h) with what there
  is, a `pending` state signed as such.
- **Made again**, replacing the item's attestation in its repository: when the malware state changes (`clean` to `infected`, a release of
  R-MAL-021), when the identity changes (R-SIG-048), when the identity that made it is retired, and when the item's bytes change in place
  (an overwrite; the route serves no attestation of bytes the item no longer holds,
  [Q-SIG-508](#q-sig-508--an-attestation-names-the-bytes-its-item-holds-an-overwrite-makes-it-again)). Not when a rescan keeps the state,
  not when advisories change the vulnerability state, not when anchors change (no trust state is in it).
- **One attestation per item and repository:** a replaced one is removed in the transaction that stores its successor; for OCI the new
  referrer is stored first and the old one removed after. A copy takes none along, of an image neither as a referrer nor in the report. Until
  the copy's work is done the target has none, as after a push
  ([Q-OCI-57110](formats/oci.md#q-oci-57110--a-copy-leaves-quaders-receipt-behind-and-the-target-gets-its-own)).
- **Removed with the item:** a delete, a move, an unpublish, the eviction of a remote's cache; the trash keeps it while it keeps the item, and a
  restore from the trash brings it back. Quader attests no deletion. A restored file that no attestation of a listed identity stands for
  (a retirement or the first identity passed it by in the trash) gets the work of its commit in the restore's transaction
  ([Q-SIG-507](#q-sig-507--a-restore-and-a-copy-write-their-signing-work-at-once)). Until the job has made it, a verifier finds a retired
  identity's attestation as after any retirement: the route answers 404, and an image's referrer stays among its referrers
  ([H-1216](../security/artifact-signatures.md#h-1216--a-retired-identitys-referrer-stays-among-an-images-referrers-until-the-job-made-it-again)).
- **Off:** `signing.attestations.enabled: false` makes no attestation (npm signing goes on); `signing.attestations.fills: false` attests
  uploads only, for an installation whose remotes cache more than it wants to sign.

- **Built** ([internal/signing/attest](../../internal/signing/attest/attest.go)): every file a client or a fill stores, and every file a
  copy or a move links (Q-SIG-507), in a format that attests something becomes work of the kind `attestation` in the commit's or the
  copy's transaction (priority 1 an upload, 2 a fill), written by the statement of npm's publish only while signing is on and an
  identity is current (Q-SIG-158's rule: discovery attests what came before),
  and the format says whether it is a subject when the job signs ([Q-SIG-186](#q-sig-186--every-committed-file-of-a-format-that-attests-is-work-the-format-decides-when-the-job-signs));
  a new attestation whose checks have not answered waits without spending an attempt and looks again after a quarter of the item's age
  (5 s to 5 min), woken at once by a changed malware verdict, and the job wakes itself for the earliest waiting row, read with its last
  read of the due rows ([Q-SIG-187](#q-sig-187--a-new-attestation-waits-without-spending-an-attempt-and-looks-again-after-a-quarter-of-its-items-age),
  [Q-SIG-521](#q-sig-521--a-run-reads-the-next-waiting-rows-time-with-its-last-due-rows));
  a changed verdict or release of the malware scanning (`malware/store.Options.VerdictChanged`), a rotation (discovery) and a retirement
  make it again; the item's removal takes it. "Without the scanning" is the installation's `malware.enabled: false`.

Acceptance criteria:

- Integration (area `signing`, `TestR_SIG_053_…`, about 4 s, files of a kilobyte, the malware stub of the stack): a generic file's
  attestation waits for the verdict and carries `clean`; when the stub's rescan flags the file, it is made again with `infected`; a second
  rescan with the same verdict changes nothing; deleting the file removes the attestation; in a repository without the scanning it is made
  at once with `not_scanned`. Built as `TestR_SIG_053_AFilesAttestationWaitsForItsVerdictAndFollowsTheMalwareState` (about 6 s): the
  malware scanning is on without a scanner, so the attestation is made with `pending` at the bound of `wait_for_checks` (2 s), the test
  writes the verdict as the malware store does (with its word to the job), and a second verdict of the same state changes nothing; a file
  copied in the repository while the identity is current gets an attestation of its own path for the current identity from the copy's work
  alone, since nothing else wakes the job then and discovery waits for the task's next run (Q-SIG-507); `not_scanned` is the unit tier's.
- Unit (`internal/signing/job`, `TestR_SIG_053_ARowWhoseTimeComesWhileTheJobReadsGetsTheJobsWake`, milliseconds, a store whose reads
  each see their own instant): a row whose time comes after a run's last read of the due rows gets that run's wake-up (Q-SIG-521).

### R-SIG-054 · Where attestations are kept and served
Priority: **P1** · Covers: quader-only

[Q-SIG-65](#q-sig-65--attestations-live-in-the-store-of-stage-1-oci-as-a-referrer-every-other-format-through-the-api).

- **The store.** Quader's npm signature and its attestation are signatures in the store of R-SIG-003: the roles `registry` and
  `attestation`, the schemes `npm-registry` and `sigstore-bundle`, the predicate type of R-SIG-051, with `identity_id` set; attached with
  the new source `issued` in their repository, `item_id` the signed or attested item, so they go with it (R-SIG-004). An attestation's bundle
  is `signature_objects.raw` (about 2.5 KiB, within the bound of 256 KiB), except for OCI, where it is the referrer's layer blob
  (`item_blob`). The job `signature-verify` does not check them and the trust job writes no row for them: Quader checks no signature it made
  itself, as for Debian's indexes (Q-SIG-31).
- **Schema changes of stage 1's tables:** `signature_attachments.source` gains `issued`; `signatures` gains `identity_id bigint NULL
  REFERENCES signing_identities (id)` with the index `signatures_issued ON signatures (identity_id) WHERE identity_id IS NOT NULL`.
- **OCI.** The job stores, through the item store as system work, a manifest `application/vnd.oci.image.manifest.v1+json` with
  `artifactType` `application/vnd.dev.sigstore.bundle.v0.3+json`, the empty config `application/vnd.oci.empty.v1+json`, one layer of the
  bundle's media type, `subject` the attested manifest, and the annotations `dev.sigstore.bundle.content: dsse-envelope`,
  `dev.sigstore.bundle.predicateType: <type>` and `org.opencontainers.image.created`: the form cosign 3 writes and reads (cosign keeps a
  referrer whose single layer's media type starts with `application/vnd.dev.sigstore.bundle`; read 2026-11-21). The writer inserts its rows
  before the commit hook runs, so stage 1's detection finds them and adds nothing. It is a referrer without a version (R-SIG-024), in no
  list and no count, and follows its image (R-SIG-025); an image deleted or moved before the commit gets none. A deleted attestation
  referrer is made again by discovery: it is Quader's statement, not the user's.
  - **Only where it hides nothing**
    ([Q-SIG-66](#q-sig-66--quaders-referrer-never-stands-where-cosign-would-stop-reading-an-older-signature)). cosign 3.1.4 reads the
    older tags `sha256-<hex>.sig` and `.att` only when it finds no bundle among the referrers, counted before verification and before
    `--type`, so any bundle referrer makes a publisher's older signature unverifiable for stock cosign; and go-containerregistry falls
    back to the referrers tag only when the referrers API answers 404, 400, 406 or a type that is no index (both read in their source on
    2026-11-21). Quader's referrer is therefore written only where the repository's referrers answer for the digest is a real answer of
    the API (a local repository; a remote whose upstream answers the API) and no `.sig` or `.att` tag stands for the digest in the
    repository or, for a remote, upstream as the background fetch found it (R-SIG-026). When such a tag arrives later (a push, a fill, a
    fetch), the job removes Quader's referrer. Such an image's attestation is served through the API alone, and its page says why:
    cosign's `verify-attestation` and a cluster engine that looks among the referrers do not find it, and an admission policy that demands
    Quader's receipt of every image refuses it. Notation is not affected: it asks only for referrers of its own artifact type (notation-go's
    `ListSignatures`, read 2026-11-21).
  - **local:** the referrers API lists it like any referrer (R-OCI-016).
  - **remote:** it is stored in the remote's cache under the image's name, and the referrers answer is the upstream's with Quader's
    referrers of the digest appended; an answer that is 404 stays 404 ([formats/oci.md](formats/oci.md) R-OCI-024), and the attestation
    is then reached through the API.
  - **virtual:** the union of its members' (R-SIG-027), leaving Quader's referrers out when a member holds a `.sig` or `.att` tag for the
    digest (a remote one cached), so that the union hides no older signature either; a tag only a remote's upstream holds is not seen.
- **Every other format, and an image whose referrer would hide a signature:** the API, not the format's wire. `GET
  /api/v1/projects/{projectKey}/repositories/{repoKey}/attestation?path=<item path>` answers the bundle
  (`application/vnd.dev.sigstore.bundle.v0.3+json`, `Content-Disposition: attachment; filename="<file>.quader.sigstore.json"`), with the
  permission to read the item (R-STOR-016), and the version's and the file's pages offer **Download attestation**. Not a sibling file: it
  would stand in a generic repository's tree, could take a user's name and would be read as a publisher's signature by R-SIG-032.
- **On an endpoint with exposure rules** Quader's attestation of a file or an image that a member holds is served through the virtual
  repository only where a rule of the endpoint is on that member: its signed statement names the member ([endpoints.md](endpoints.md)
  R-EP-018, [Q-EP-53990](endpoints.md#q-ep-53990--quaders-receipt-of-a-members-file-is-served-through-a-virtual-repository-where-a-rule-is-on-the-member)).
  Elsewhere the API answers the 404 of a file Quader has not attested, the referrers list none of Quader's, and its manifest and bundle
  answer by digest as unknown, at `/files/` too. A publisher's referrers stay. A policy that demands Quader's receipt refuses such an image
  until a rule names the member.
- **npm:** not through npm's attestations endpoint and not in `dist.attestations` (Q-SIG-60); stage 1's serving of a local version's
  provenance (R-SIG-028) is unchanged.
- **The Bastion** serves an attestation referrer like any manifest (R-SIG-033); the API route is not in its URL space.

- **Built of this** (package 2 of stage 2): the source `issued` of `signature_attachments` (migration 00103), the store's `RecordIssued` and
  `DetachRetiredIssued` ([store/issued.go](../../internal/signatures/store/issued.go)), npm's registry signature stored as above; the
  commit hook's and the fill's batches never replace an `issued` attachment, because a batch replaces the attachments of its own sources
  only and no batch speaks for `issued` ([Q-SIG-217](#q-sig-217--a-batch-replaces-the-attachments-of-its-own-sources-only)), and the trust job writes no row for a signature with
  `identity_id` ([Q-SIG-161](#q-sig-161--npms-signatures-are-written-through-a-signature-store-of-their-own-whatever-signaturesenabled)
  for the store npm's signatures are written through).
- **Built of this** (package 3, migration 00105, [database.md](../developer/database.md#the-receipt-attestations-00105)): an attestation's
  signature and its attachment `issued` are written through the same `RecordIssued` (with the predicate type, the signer and
  `Replace`, which drops the item's earlier attestation of the scheme in the same transaction, `SignatureDetachIssuedExcept`); the job's
  index `signing_attestations` (one row per attested item: the identity, the malware state and the blobs it names, where it is served;
  [Q-SIG-185](#q-sig-185--the-job-keeps-an-index-of-what-it-issued-signing_attestations)); stage 1's discovery leaves Quader's referrers
  out. The bundle is `signature_objects.raw` for every format, an image's too, and the image's
  referrer is a copy of it on the format's wire, committed through the item store as the system's write (`system:signing`) and recorded by
  OCI's `OnCommit` as an attachment the gate passes ([Q-SIG-184](#q-sig-184--the-bundle-is-kept-in-postgresql-for-every-format-an-images-referrer-is-a-copy-on-the-wire)).
  The referrer stands in a local repository only; a remote's and a virtual's images are attested through the API
  ([Q-SIG-183](#q-sig-183--the-referrer-stands-in-a-local-repository-only-a-remotes-and-a-virtuals-images-are-attested-through-the-api),
  [H-1215](../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api)). An
  older `.sig` or `.att` tag stored for the digest takes the referrer in the transaction of the tag's commit, as the system, whether an
  identity is current or not (`formats.SignatureSourceCosignTag` recorded by the commit hook, `SigningUnplaceReferrers`); the attestation is
  served through the API from then on with the reason `hides_signature`. Verified on 2026-11-21 with cosign 3.1.4 in the end-to-end
  cluster: with Quader's referrer beside a `.sig` tag of the same digest, `cosign verify --key` of the publisher's older signature fails
  ("no matching attestations: expected key signature, not certificate"); the deprecated flag `--new-bundle-format=false` (hidden from
  `--help`) makes it read the `.sig` tag and verify, `--experimental-oci11=false` does not. The route answers the bundle while its identity is current
  or previous. The virtual repository's union stats `sha256-<hex>.sig` and `.att` in each member and, where one stands, drops the
  descriptors `signing_attestations.referrer` names for its local members (`withoutHidingAttestations` in
  [virtual_read.go](../../internal/formats/oci/virtual_read.go), `SigningAttestationReferrersAmong`; built 2026-11-28).

Acceptance criteria:

- Integration (area `signing`, `TestR_SIG_054_…`, about 4 s, bytes): an image pushed to `docker-local` lists Quader's referrer in its
  referrers answer with the artifact type and the annotations above, not in `tags/list` and not as a version, and through `docker-all` in
  the union; after a `.sig` tag of the image is pushed, Quader's referrer is gone and the API serves the bundle; through `docker-hub` (the
  OCI stub with the referrers API) the answer holds the stub's referrer and Quader's, and against the stub without the API it stays 404
  with no referrer of Quader's; a generic file's attestation answers the bundle with its file name; a local npm version's document carries
  no `dist.attestations` of Quader's. Built as `TestR_SIG_054_AnImagesAttestationIsAReferrerUntilAnOlderSignatureTagArrives` (about 3 s):
  the local image, the referrer's row (artifact type, the predicate type's annotation, `attachment`), no version, the API's bundle, and the
  referrer removed after a `.sig` tag with the reason `hides_signature`. The repository's gate is on: its preview counts the image as its
  one artifact (the referrer, its config and the bundle are none) and refuses it as `missing`, the file's answer lists the receipt apart as
  an attestation with `issuedBy` and no badge, and its member gate refuses the image with nothing in `passedBy` (R-SIG-062, R-SIG-072,
  R-SIG-073). The impact (R-SIG-071) is not asserted: its candidates are counting signatures (`publisher`, `provenance`) and an issued
  signature never passes, so a receipt can neither be a candidate nor stop passing. Not asserted: the virtual union and the remote (no referrer is
  written there, Q-SIG-183); the generic file's bundle is R-SIG-053's test; npm's documents are package 2's.

### R-SIG-055 · The API of stage 2
Priority: **P1** · Covers: quader-only

In `api/openapi.yaml` under the tag `signatures`:

| Method | Path | What | Permission |
|---|---|---|---|
| GET | `/api/v1/signing/identity` | `state` (`none`, `configuration`, `upload`), the current, announced, pending and previous identities, each with `id`, `source`, `state`, `subject`, `issuer`, `names`, `notBefore`, `notAfter`, `fingerprint` (the certificate's SHA-256), `npmKeyId` and its times; the pending one's `csr`; `refused` (the last refusal of the files with its reason and time); `backlog` per kind | `settings:read` |
| POST | `/api/v1/signing/identity/key` | creates a pending key: `{"subject": {"CN", "O", "OU", "L", "ST", "C"}, "uris": [], "emails": []}`; answers the identity with its `csr`; `409 signing_identity_managed` while the Helm values name one, `409 signing_identity_pending` while one is pending | `security-settings:write` and a recent authentication |
| PUT | `/api/v1/signing/identity/certificate` | `{"chain": "<PEM>", "ca": "<PEM>"}` for the pending key; `422 signing_key_mismatch`, `422 invalid_value` naming the check of R-SIG-045 | as above |
| POST | `/api/v1/signing/identity/import` | `{"key", "passphrase", "chain", "ca"}` | as above |
| DELETE | `/api/v1/signing/identity/pending` | discards the pending key | as above |
| DELETE | `/api/v1/signing/identity` | removes the current uploaded identity (R-SIG-048); `409 signing_identity_managed` for one of the Helm values | as above |
| POST | `/api/v1/signing/identities/{id}/retire` | retires a previous identity | as above |
| GET | `/api/v1/signing/trusted-root.json`, `/api/v1/signing/chain.pem` | public material (R-SIG-052) | none: anonymous (Q-SIG-72) |
| GET | `/api/v1/projects/{projectKey}/repositories/{repoKey}/attestation?path=` | the bundle of the item's attestation; 404 when it has none | as reading the item |

- The signatures answers of R-SIG-034 list Quader's signatures with `source: "issued"`, `issuedBy` (`identity`, `subject`, `fingerprint`)
  and, for an attestation, the decoded predicate in `attestation` and `servedAs` (`referrer` or `api`). The decoded origin of an upload
  carries `principalKind` as the receipt states it, to every reader; `principalName` and `ci` are null (Q-SIG-2246).
- The client setup (R-API-030) gains the tab `verify` while an identity is current ([Q-SIG-71](#q-sig-71--the-client-setup-gains-a-tab-verify-while-an-identity-is-current)):
  `npm.verify.signatures` (`npm audit signatures`), and for every client of every format but `clamav` `<client>.verify.attestation` (the
  download of the trusted root and the cosign command of R-SIG-052, with the identity's first URI, the predicate type and, for a file, its
  bundle's download). A virtual repository on an endpoint with exposure rules has no `<client>.verify.attestation` (R-SIG-054).

- **Built:** the rows of the identity (GET, the key, the certificate, the import, the discard, the removal, the retirement, the trusted root and the chain; [signing_api.go](../../internal/api/v1/signing_api.go)). Package 2: the signatures answers of R-SIG-034 list npm's registry signature of a local version with `source: "issued"` and `issuedBy` (`identity`, `subject`, `fingerprint`, and `state`, the identity's state now, so that a screen can tell a retired identity's signature that is no longer served), with `keyId` set to npm's keyid ([signatures_views.go](../../internal/api/v1/signatures_views.go)). Until the second half of the screens (R-SIG-056) gives it its own line, a version's tab **Signatures** lists such an entry as "Origin confirmed by registry" with its key, never as a publisher's signature and without a badge of its own (`entryBadgeState` answers none for `issuedBy`, Q-SIG-1; [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts)); its sentence still reads that no trust anchor knows the signer. Package 3: the attestation's route ([attestation_api.go](../../internal/api/v1/attestation_api.go)); the client setup's tab `verify` with `npm.verify.signatures` for npm's client (Q-SIG-163) and `<client>.verify.attestation` for every client of a format that attests something ([setup_verify.go](../../internal/api/v1/setup_verify.go), [Q-SIG-188](#q-sig-188--the-tab-verify-is-one-snippet-per-client-written-by-the-core)); the answers of R-SIG-034 list Quader's attestation through the same `issuedBy` mechanism, as an attestation with `source: "issued"`, its signer (`identity`, `subject`, `issuer`) and its predicate type, without a badge of its own. The second half of package 4: a receipt's entry carries the decoded predicate in `attestation` (`receivedAt`, `issuedAt`, `origin` in the shape of R-SIG-010's origin with a pipeline's claims through the same allowlist, `signatures` with their integrity states and `signaturesOmitted`, `malware` with its state, database, dates and release, `vulnerabilities` with the evaluation, grade, open findings per severity and the data's date), read from the bundle the store keeps by `statement.Read` within the statement's bounds and left out for a bundle that does not decode ([Q-SIG-234](#q-sig-234--the-predicate-is-decoded-from-the-stored-bundle-when-the-answer-is-read)), and where the job serves it in `servedAs` (`referrer`, `api`) with `servedReason` (`hides_signature`, `no_referrers_api`) for an image served through the API ([Q-SIG-233](#q-sig-233--servedas-is-a-word-and-the-reason-a-member-beside-it)); `SignatureViews` reads both from `signing_attestations` (00105) for an issued signature alone ([signatures_receipt.go](../../internal/api/v1/signatures_receipt.go)). `issuedBy` is the same for both kinds. **With this, the API of stage 2 is whole.**

Acceptance criteria:

- Integration (area `signing`, `TestR_SIG_055_…`, about 2 s): the operations for an administrator, a `security-admin`, an auditor (reads,
  403 on writes) and an anonymous caller (the trusted root and the chain, 401 on the identity); the client setup of `npm-local` holds the
  tab `verify` while an identity is current and not without one.
- Unit (`internal/api/v1`, `TestR_SIG_055_QuadersReceiptInTheSignaturesAnswers`, 0.03 s in the unit job's mode once the package's shared parse is
  done; 6.2 s run alone, nearly all of it that parse): a receipt's entry carries its decoded statement and `servedAs`, an image's `servedReason`, a bundle that does not decode keeps
  `servedAs` alone, a signature that is no receipt carries none of the three, and every answer validates against the API document
  (`specDocument`); `internal/signing/statement` (`TestR_SIG_055_AStatementReadsBackAsItsFacts`, milliseconds) and `internal/signing/bundle`
  (a subtest, milliseconds): `Read` is `Build`'s inverse over the six golden cases, and what is no receipt v1 or beyond the bounds is
  refused. The store's read is the integration area `signing`'s: `TestR_SIG_054_…` asserts `servedAs` and the decoded statement of the
  local image's receipt, and `referrer`, then `api` with `hides_signature` after the older signature tag (two calls, under 0.1 s).

### R-SIG-056 · The screens of stage 2
Priority: **P1** · Covers: quader-only

Simple by default ([CLAUDE.md](../../CLAUDE.md#product-simple-by-default-details-on-demand)): nothing of signing is in a creation flow.

- **Admin area › Settings › Signatures** (R-SIG-036) gains a first section **Signing identity**, open
  ([Q-SIG-70](#q-sig-70--the-signing-identity-is-a-section-of-the-signatures-settings-page)):
  - **None:** "No signing identity: Quader signs nothing. Packages of local npm repositories carry no registry signature, and no artifact
    gets a receipt attestation." For the holder of `security-settings:write`: **Create signing key**, a form whose fields hold the defaults
    (common name `Quader signing`, organization, country, the URI of the base URL; organizational unit, locality, state, an e-mail
    address and **Key type** behind **More options**, ECDSA P-256 its value, with the sentence that npm's client takes ECDSA P-256 alone,
    [api-and-ui.md](api-and-ui.md) Q-UI-1867, Q-UI-1869); then the request with **Copy** and **Download**, the sentence "Have your CA issue a
    code-signing certificate for this request, then upload it with its chain.", and **Upload certificate**. **Import key and certificate**
    behind the section's **More options**.
  - **From the Helm configuration:** "From the Helm configuration" and the facts; for the holder of the right **Replace** and **Remove**
    unavailable, before a pair passed **Create signing key**, each with "Set in signing.identity of the Helm configuration: change or
    remove it there." as its tooltip ([api-and-ui.md](api-and-ui.md) R-UI-270); a refused pair of the files as a line in red with its
    check in plain words, the server's own sentence under **Technical details** (R-UI-214).
  - **Uploaded:** the facts, **Replace** (a new key request; the current identity signs until the new one is current) and **Remove**.
  - **The facts:** subject, issuer, alternative names, valid from and until ("expires in 12 days" amber from 14 days, "expired" red), the
    certificate's fingerprint, the key's type, the npm key ID or, for a key that is not P-256, "npm packages are not signed with this key
    type: npm's client takes an ECDSA P-256 key alone." in its place (Q-UI-1868), the state; **Download chain** and **Download trusted
    root**.
  - **Previous identities**, closed: each with its dates (an end of validity that has passed amber with "expired" under it, as an
    anchor's expiry, Q-UI-1876) and **Retire**, which asks "Retire this identity? Its key leaves npm's keys at
    once; Quader signs its packages and attestations again with the current identity."
- **At a version and a file** (R-SIG-035): the details list Quader's npm signature as **Origin confirmed by registry · this installation**
  with the key ID, and under **Attestations** **Receipt attestation by this installation** with its issue time, the malware state it names,
  "served as a referrer" or "served through the API" (with the reason of R-SIG-054 for an image), and **Download attestation**. Neither
  carries the badge (Q-SIG-1).
- **The client setup dialog** shows the tab **Verify** while an identity is current.
- The screens are rendered and looked at before they land (rule 11 of the plan): both schemes, wide and narrow; the section without an
  identity, from the Helm values, uploaded with two previous identities and one that expires in 12 days, with a key request shown and with
  a refused pair; a version with Quader's signature and attestation beside a publisher's provenance; an image whose attestation is served
  through the API.

- **Built** (the first half of package 4, [developer/signatures.md](../developer/signatures.md#package-4-the-section-signing-identity-built)):
  the section **Signing identity** in every state of the first bullet, its forms as dialogs and the request in the section
  ([Q-SIG-170](#q-sig-170--the-sections-forms-are-dialogs-the-request-stands-in-the-section) to
  [Q-SIG-176](#q-sig-176--what-the-section-shows-beyond-the-first-bullet)), every refusal of R-SIG-055 in plain words, read-only without
  `security-settings:write`, both languages, and its renders (`admin-settings-signing`). The tab **Verify** is built (package 3): the last
  step of the client setup page, numbered after Publish where the page offers it, with one sentence for every client
  ([client-setup.html](../../web/src/app/features/setup/client-setup.html), [clients.ts](../../web/src/app/features/setup/clients.ts)).
  **The second half of package 4** ([developer/signatures.md](../developer/signatures.md#package-4-second-half-quaders-own-signatures-at-an-artifact-built)):
  at a version, a file and an image (the shared details, [signature-report.html](../../web/src/app/views/signatures/signature-report.html)),
  Quader's npm signature reads **Origin confirmed by registry · this installation** with its **npm key ID**, its time "by this
  installation's signing identity" and a sentence that says what it confirms, never that no trust anchor knows its signer; under
  **Attestations** (**Attestations and SBOMs** while others stand beside it, in their table) the **Receipt attestation by this
  installation** stands as a block of its own with **Issued**, **Malware scan** (the state the statement names, its scan time and a
  release), **Served** ("As a referrer of the image" or "Through the API", the reason of R-SIG-054 for an image) and **Download
  attestation** (the route of R-SIG-054); its **Technical details** hold the rest of the statement
  ([Q-SIG-238](#q-sig-238--a-receipt-shows-four-facts-and-its-download-the-rest-of-its-statement-is-one-fold-further)). Neither carries
  the badge. A retired identity's entries say that they are no longer served and that Quader signs again, and a retired receipt offers no
  download ([Q-SIG-239](#q-sig-239--a-retired-identitys-entries-say-what-follows-and-a-retired-receipt-offers-no-download)); a receipt made
  before the checks answered names "No verdict yet when it was issued". An artifact without a badge whose list holds such an entry reads
  "No signature of the publisher" ([Q-SIG-235](#q-sig-235--no-badge-beside-listed-signatures-reads-no-signature-of-the-publisher)). The
  section **Signing identity** shows the job's backlog in one quiet line
  ([Q-SIG-236](#q-sig-236--the-jobs-backlog-is-one-quiet-line-of-the-section-signing-identity)). Rendered from the profile's real answers
  changed in the browser ([Q-SIG-237](#q-sig-237--quaders-own-entries-are-rendered-from-the-real-answers-changed-in-the-browser)): the
  state `issued` of `package-version-signatures` (a local npm version with Quader's signature and receipt beside a publisher's provenance),
  the state `receipt` of `package-version-signatures-oci` (a referrer) and its state `untrusted` (an image whose older cosign signature
  puts its receipt behind the API, with the reason), the state `details` of `files-signatures` (a generic file with its receipt beside three
  signature files) and its state `receipt-pending`, and the states `upload` (a busy backlog) and `helm` ("Nothing waits to be signed") of
  `admin-settings-signing`. A receipt that waits for its checks (a `signing_work` row of the kind `attestation`, not failed) is named in
  the answers as `receiptPending` and under **Attestations**: "This installation's receipt follows once the checks of the artifact have
  answered" (`Store.ReceiptPending`, one indexed read per answer). **With this half the second stage is whole.**

Acceptance criteria:

- Web unit (Vitest, under a second): the section in each state; controls only for the holder of `security-settings:write`; the amber and
  red validity; the tab **Verify** hidden without an identity. Built for the section
  ([signing-identity.spec.ts](../../web/src/app/features/settings/signing-identity.spec.ts), seven cases, about 0.3 s); the tab's case
  in [client-setup.spec.ts](../../web/src/app/features/setup/client-setup.spec.ts) (`R-SIG-056 the step Verify …`, about 1 s).
- Web unit (Vitest, under a second), the second half: Quader's npm signature with its words and key ID, no badge and no "No trust anchor
  knows this signer"; a retired identity's signature and the words of Q-SIG-235; the receipt with its issue time, malware state, "As a
  referrer of the image", **Download attestation** and its fold, beside an SBOM in its table, with axe; an image's receipt through the API
  with its reason, a retired receipt without a download and with "No verdict yet when it was issued"; the backlog line busy, idle and absent.
  Built: four cases in [signatures.spec.ts](../../web/src/app/shared/signatures/signatures.spec.ts) and one in
  [signing-identity.spec.ts](../../web/src/app/features/settings/signing-identity.spec.ts), about 0.25 s of test time together.

### R-SIG-057 · Audit events, metrics and alerts of stage 2
Priority: **P1** · Covers: quader-only

**Audit events** ([operations-and-observability.md](operations-and-observability.md) R-OPS-016):

| Event | Mode | Journal | Recorded when | Key fields in `details` |
|---|---|---|---|---|
| `signing.identity.key_created` | T | — | a pending key was made | `id`, `subject`, `names`, `keySha256`, `keyType` |
| `signing.identity.installed` | T | — | an identity was announced or became current from an upload, an import or the files | `id`, `source`, `state`, `subject`, `issuer`, `notAfter`, `fingerprint`, `keyType`, `npmKeyId` (a P-256 key only) |
| `signing.identity.switched` | T | — | an announced identity became current | `id`, `previous` |
| `signing.identity.removed` | T | yes | the current identity was removed | `id`, `fingerprint` |
| `signing.identity.retired` | T | yes | a previous identity was retired | `id`, `fingerprint`, `signatures` (their count) |
| `signing.identity.refused` | A | — | a pair of the files failed R-SIG-045, once per content | `reason`, `fingerprint` |
| `signing.failed` | A | — | work reached its last attempt, at most once an hour per kind and code | `kind`, `code`, `count` |

The actor of the job's and the files' events is `system:signing`. No event carries key material.

**Metrics** ([operations-and-observability.md](operations-and-observability.md) R-OPS-008):

| Metric | Type | Labels | Where |
|---|---|---|---|
| `quader_signing_identity_not_after_seconds` | gauge | `state` (`current`, `announced`) | worker: the Unix time of the certificate's end |
| `quader_signing_identity_loaded` | gauge | — | worker: 1 when this worker holds the current identity's key |
| `quader_signing_operations_total` | counter | `kind` (`npm`, `attestation`), `result` (`signed`, `failed`) | worker |
| `quader_signing_backlog` | gauge | `kind`, `priority` | worker |
| `quader_signing_oldest_due_seconds` | gauge | `kind` | worker |

**Alerts** (the chart's rules, [ha-and-helm.md](ha-and-helm.md) R-HA-045):

| Alert | Expression | For | Severity |
|---|---|---|---|
| `QuaderSigningIdentityExpiring` | `min(quader_signing_identity_not_after_seconds{state="current"}) - time() < 14 * 86400 unless on() count(quader_signing_identity_not_after_seconds{state="announced"}) > 0` | 1h | warning |
| `QuaderSigningIdentityExpired` | `min(quader_signing_identity_not_after_seconds{state="current"}) - time() < 0` | 0m | critical |
| `QuaderSigningIdentityNotLoaded` | `max(quader_signing_identity_loaded) == 0 and on() count(quader_signing_identity_not_after_seconds{state="current"}) > 0` | 15m | warning |
| `QuaderSigningBacklog` | `max(quader_signing_oldest_due_seconds{kind="npm"}) > 300` | 15m | warning |

- **Built:** the seven events ([events_signing.go](../../internal/audit/events_signing.go)), the five metrics ([job/metrics.go](../../internal/signing/job/metrics.go)), the four alerts with their promtool tests. Package 2 registers the kind `npm`: `quader_signing_operations_total{kind="npm"}` counts one operation per row of work (one operation can sign several versions of a package, Q-SIG-157), `quader_signing_backlog` and `quader_signing_oldest_due_seconds` carry `kind="npm"`, and `QuaderSigningBacklog` watches it. No event is added: a signature of npm is not an audit event, and `signing.identity.retired` counts the identity's signatures as before. Package 3 registers the kind `attestation`: `quader_signing_operations_total{kind="attestation"}` counts the attestations made (an operation that ends without a signature, an item that is no subject or an attestation that is as it should be, counts none), and `quader_signing_backlog` and `quader_signing_oldest_due_seconds` show the kind `attestation`; no event, metric or alert of its own: an attestation is a write of the job, as each npm signature is.

Acceptance criteria:

- Unit (`internal/audit`, under a second): the events are in the registry with their schemas and journal flags.
- Chart test (`test/chart`, about 1 s): the four alerts render and `promtool` checks them.

### R-SIG-058 · Configuration, defaults and what stage 2 costs
Priority: **P1** · Covers: quader-only

```yaml
signing:
  enabled: true                     # default; false: Quader signs nothing, also with an identity; what is stored stays and is served, and
                                    # discovery signs what arrived meanwhile once it is on again
  identity:
    cert_file: ""                   # default; the chart sets /var/run/secrets/quader/signing/tls.crt (R-HA-071)
    key_file: ""                    # default; the chart sets /var/run/secrets/quader/signing/tls.key
    ca_file: ""                     # default; the chart sets /var/run/secrets/quader/signing/ca.crt
    reload_interval: 1m             # default
    announce_period: 10m            # default; 0s: a new identity is current at once
  attestations:
    enabled: true                   # default; false: no receipt attestation; npm signing goes on
    fills: true                     # default; false: only uploads are attested, not a remote's fills
    wait_for_checks: 1h             # default
  concurrency: 4                    # default; operations one job has in flight
  max_attempts: 5                   # default
jobs:
  workers:
    signing: 1                      # default
```

- **Validation** at start, with the key named: `cert_file` and `key_file` both or neither, `ca_file` only with them, each a clean
  absolute path; `reload_interval` from 1 s to 1 h ([Q-SIG-151](#q-sig-151--the-identitys-files-are-read-again-from-every-second-as-the-tls-pairs-are));
  `announce_period` from 0 s to 24 h; `wait_for_checks` from 0 s to 7 days; `concurrency` from 1 to 64; `max_attempts`
  from 1 to 20.
- **The chart's values** are R-HA-071's (`signing.identity.existingSecret`, `signing.identity.certManager`).
- **What it costs:** no Deployment, image or module more (sigstore-go and `golang.org/x/crypto` are in the build); in PostgreSQL about 150
  bytes and a row per npm signature and about 2.5 KiB and a row per attestation, about 3 GB for a million attested artifacts (an
  estimate), with as much written again per rotation (R-SIG-048); for OCI two small objects per attested image in the object store; tens of
  microseconds of the worker's CPU per signature; a revision per npm package and signing run.
- **Built:** `signing.enabled`, `signing.identity.*`, `signing.concurrency`, `signing.max_attempts` and `jobs.workers.signing`
  ([config/signing.go](../../internal/config/signing.go)); the keys `signing.attestations.*` with the attestations (package 3,
  [Q-SIG-152](#q-sig-152--the-identitys-migration-adds-the-column-of-the-issued-signatures-the-attestations-keys-come-with-the-attestations));
  `wait_for_checks` is bounded 0 s to 168 h (7 days). npm's signing adds no key: `signing.enabled` decides it alone, whatever
  `signatures.enabled` of stage 1 says (Q-SIG-161), and with it false a publish writes no work and the job takes none, while the stored
  signatures stay served, and discovery signs what arrived meanwhile once it is on again.

Acceptance criteria: unit (`internal/config`, under a second): the defaults; each refusal of the validation, with the key named.

### R-SIG-059 · Backups, restores and replicas of stage 2
Priority: **P1** · Covers: quader-only

- **Backups** ([backup-and-restore.md](backup-and-restore.md) R-BAK-004): `signing_identities` and `signing_work` are `data`. An uploaded
  key travels sealed, so a restore needs the key ring, which the restore Job checks (R-BAK-020); the key of the Helm values is in no
  backup, it is in its Secret.
- **Restores:** the journal re-applies a removal and a retirement made after the restore point, so a withdrawn identity does not come back
  ([authorization.md](authorization.md) R-AUTHZ-031's rule). An identity installed after the restore point is lost with its rows; a pair of
  the files is registered again by the workers at their next look; discovery signs and attests what the restored rows lack.
- **Into another installation** ([Q-SIG-74](#q-sig-74--a-restore-keeps-the-uploaded-identity-also-in-another-installation)): the restored
  database keeps the installation's ID ([backup-and-restore.md](backup-and-restore.md) R-BAK-022) and the sealed uploaded identity, so a
  restore with the same key ring signs as the installation it came from: the case of a recovery. A copy restored for a test signs as
  production until an administrator removes the identity
  ([H-1191](../security/artifact-signatures.md#h-1191--a-restore-carries-the-uploaded-identity-into-whichever-installation-restores-it)).
- **Replicas:** every replica reads the identities from a snapshot that the change area `signing_identities` refreshes within R-ARCH-018's
  bound, so every replica answers the same keys after that bound; the switch's lock is the one coordination (R-SIG-048, R-SIG-049).

- **Built:** the three tables are `data`, and `signing_attestations` of package 3 too ([tables_signing.go](../../internal/meta/postgres/tables_signing.go)); the journal re-applies a removal and a retirement ([store/journal.go](../../internal/signing/store/journal.go)); every replica reads the identities from a snapshot that the change area `signing_identities` refreshes ([store/snapshot.go](../../internal/signing/store/snapshot.go)). Not shown at the integration tier: a full backup restored into a fresh installation; the test shows the sealed key opening under its row's id with the installation's key ring, which a restore keeps. Package 2: npm's signatures are rows of stage 1's tables, which a backup holds as `data`, and the set of identities the documents serve is `signing_settings.served`; a removal or a retirement the journal re-applies after a restore changes that set, and the job's next run raises the revisions of the packages it concerns (Q-SIG-160), while discovery signs what the restored rows lack.

Acceptance criteria: integration (area `signing`, `TestR_SIG_059_…`, about 3 s): a backup with an uploaded identity, restored into a fresh
installation with the same key ring, keeps signing with it; a retirement recorded after the backup is re-applied by the journal.

### R-SIG-060 · The tests of stage 2 and what they cost
Priority: **P1** · Covers: quader-only

Each behaviour once, at the cheapest tier that shows it ("Tests stay runnable" in [CLAUDE.md](../../CLAUDE.md)). The tests make the
installation's identity in process: a root, an intermediate and a code-signing leaf for a P-256 key with `crypto/x509`, as R-SIG-042 makes
the private CA. The keys of the other types (P-384, and RSA of 3072 bits and Ed25519 for the refusals) are PEM files of
`signingtest`'s testdata, 2.9 KiB together, read rather than generated, so that no test waits for an RSA key.

| Tier | What | Run time | Data | Where |
|---|---|---|---|---|
| Unit | the identity's checks and states, the keyid, the npm signature against pacote's check, the statement, the bundle against sigstore-go's verifier and the trusted root, the switch's lock, the job's order, the configuration, the events | under 3 s together (an estimate) | bytes, built by the tests | `internal/signing/…`, `internal/config`, `internal/audit`, `internal/archtest` |
| Format contract kit | check 18's attestation subjects for every format | milliseconds per format | the fixtures' cases | `internal/formats/formattest` |
| Integration | the flows of R-SIG-046 to R-SIG-059 against the stack | about 30 s for the new area `signing` (nine tests of 2 to 4 s; estimates) | bytes to a kilobyte | `test/integration/signing` |
| Chart | the Secret only in the worker pods, the rendered Certificate, the four alerts | about 1 s | rendered YAML | `test/chart` |
| End to end | `npm audit signatures` in `e2e (npm)`; `cosign verify-attestation` in `e2e (oci)` | about 6 s and about 4 s, no new leg | a package and an image of a few hundred bytes | `test/e2e` |

What every leg gains: the unit run under 3 s; the kit milliseconds per format; the integration shard that runs `signing` about 30 s; the
chart leg about 1 s; `e2e (npm)` about 6 s; `e2e (oci)` about 4 s and the load of the cosign binary in its clients image (not measured).
No other leg gains anything. With 25 formats: 25 kit cases of milliseconds more, nothing else; no leg loads another format's client.

Measured for package 3 (the attestations; 2026-11-21, a load of 15 to 48): unit in the job's mode (`-race -covermode=atomic
-coverpkg=./...`) 0.03 s of test time in `internal/signing/statement` and in `internal/signing/bundle`, under 0.01 s in
`internal/signing/attest` and for the job's new case, each new package about 1.4 s with its binary's start; the kit's attestation question
over every format's gate cases a few milliseconds; integration area `signing` 5.9 s and 2.8 s for the two new tests (shard `d`), the
checks of the gate's readers and of npm's tab verify within them (a few HTTP calls); web unit about 1 s for the step Verify; end to end
two cases in `e2e (oci)`: R-SIG-052's (numbers there) and the pusher's `cosign sign` in a gated repository of R-SIG-064, 3.2 s on the
set's fixture (0.4 s for `cosign sign`, the reader served 0.35 s after it; measured 2026-11-22). No new leg.

Measured for package 1 (the identity, its chart, its API; 2026-11-21, the development machine under the load of other builders): unit
about 0.15 s of test time in `internal/signing`, 0.6 s in `internal/signing/job` (two RSA keys for the refusals), 0.6 s in
`internal/signing/key`, 1.5 s for the API's two tests; chart 0.5 s for `TestR_HA_071` and the four alerts' promtool cases; integration area
`signing` 11.6 s for its package with two tests (5.8 s the files, 4.4 s the upload, the rest the stack's start), shard `b`; the replay in
the area `backup` 0.7 s, shard `c`. The integration tests of R-SIG-048's npm half, R-SIG-049's signing of a publish, R-SIG-050 to R-SIG-054
and the end-to-end cases are the later packages'.

Measured for package 2 (npm's signatures; 2026-11-21, the development machine at a load of about 10): unit, in the job's mode
(`-race -covermode=atomic -coverpkg=./...`), under 0.1 s of test time for the new tests together (`internal/signing` 0.00 s, `internal/signing/job`
0.00 s, `internal/formats/npm` 0.06 s, the API's subtest 0.00 s, the npm test upstream's control call a few milliseconds of
`TestControlAPI`), in packages the unit run tests already, so no package's start is added; integration area `signing` 5.3 s for
`TestR_SIG_050_QuaderSignsTheVersionsOfLocalNpmRepositories` (one stack for R-SIG-048's npm half, R-SIG-049 and R-SIG-050 instead of three),
the area 16.9 s now, shard `b`; end to end 4.9 s for `TestNPMSignatures_R_SIG_050_…` beside the fixture and the scatter profile that the set
`e2e (npm)` builds anyway, a package of a few hundred bytes and left-pad's recorded tarball, no new leg and no new client image (the npm test
upstream gains a control call). The legs gain: the unit leg under 0.1 s, shard `b` of the integration about 5 s, `e2e (npm)` about 5 s. With
25 formats: nothing more, because no other format signs as a registry in stage 2. Added after the rebase onto the gate per repository: the
subtest of the same integration test that meets the gate with Quader's real row (0.13 s: two patches of the repository and one refused
download) and one web unit case of the tab **Signatures** with the fake's issued entry (22 ms, in a spec file the web run starts anyway).

Measured for the key types, while RSA was among them ([Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only); 2026-12-09,
the shared development machine under the load of other builders): unit, each new or widened test about 0.01 s of test time in packages
the unit run tests already (`internal/signing`: the types and their refusals, a request per type, the import's forms, the keys document
per type; `internal/signing/bundle`: a bundle of P-256, P-384 and RSA 3072 against sigstore-go and sigstore's default verifier;
`internal/signing/key`; the API's key request), the keys read from 3.8 KiB of testdata, no key generated but P-256; the job's watcher test
fell from 0.6 s to 0.3 s by reading its RSA key instead of generating one. Integration area `signing` 35.1 s on instance 3, of it
7.7 s for `TestR_SIG_046_…`, which gained the RSA pair of 3072 bits, its npm keys and a document read (about 2 s more than its 5.8 s of
package 1, on a loaded machine). Chart 0.23 s for the subtest of the key's values (three renders). Web unit 24 ms and 60 ms for the two
new cases of [signing-identity.spec.ts](../../web/src/app/features/settings/signing-identity.spec.ts). No new leg, no new set; with 25
formats nothing more, because only npm signs as a registry. Measured when RSA went (2026-12-25): the unit
tests 0.02 s for the table of keys and 0.02 s for the bundles, one of them under a CA with RSA keys; area `signing` 32.6 s; no leg gains time.

What only a real client shows and is not tested: `cosign verify-blob-attestation` against a file's bundle (the same verifier library as
the unit test), Kyverno's and other policy engines' verification in a cluster. Each is measured once by hand when the package that builds
it lands, and the result written into this requirement. Package 3 did not run either: a file's bundle is verified with sigstore-go's
verifier in the integration test, not with cosign, and no cluster engine was installed.

## The gate per repository (stage 3)

Status: packages 1 (the gate), 2 (releases, previews and the API) and 3 (the screens) built. The owner decided it on 2026-11-21 in his working paper, against the development agent's recommendation of no
gate for now ([Q-SIG-9](#q-sig-9--display-or-gate), option (b), in the paper's words translated: besides display and alarm, per repository
a detail setting "only artifacts with a verified signature", optionally of chosen anchors); with his choice of three stages
([Q-SIG-14](#q-sig-14--the-order-of-the-work)) it is the third. Before he left on 2026-11-21 he was told that the second and the third
stage are specified and built after the first without asking him, their open points decided by the development agent and documented (the
plan's standing rules); every decision below that is not his is the development agent's
([ADR-231](../decisions.md#adr-231--a-repository-can-serve-only-artifacts-with-a-verified-signature-a-gate-at-download-for-every-format-judged-from-stored-verdicts-and-failing-closed)).

**What the gate keeps out, and what it does not.** A repository whose gate is on serves an artifact only when a signature of its publisher
or its build is attached where the repository sees it, matches the content, and is known to a trust anchor the repository accepts. That keeps
out what no signer the repository trusts has signed: an upload of an account that was taken over but holds no signing key, content an
upstream changed or never signed, a package of a public registry that takes the name of a private one. It does not keep out what a trusted
signer signed ([H-1171](../security/artifact-signatures.md#h-1171--a-verified-signature-says-who-signed-not-that-the-content-is-safe)), a
signature made with a stolen key until an administrator blocks the signer
([H-1168](../security/artifact-signatures.md#h-1168--a-revoked-certificate-stays-verified-until-an-administrator-blocks-its-signer)), and,
while the repository accepts any anchor, a signature that any identity of the public Sigstore made
([H-1194](../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed)).

**The build plan**, three packages, each landing after its own gates (rule 10 of the plan):

| Package | Builds | Waits for | Its tests |
|---|---|---|---|
| 1 · The gate | the member and its order (R-SIG-061); the decision (R-SIG-062); the contract's `Gate`, every format's classification, `oci_manifests.attachment`, kit check 18's and check 17's cases (R-SIG-063, R-SIG-068); the serve points and OCI's handlers (R-SIG-064); the view and the scope (R-SIG-065); the subtraction and its two columns (R-SIG-066); the reading of stage 1's fetch state, the priority work, the wait and the held fill (R-SIG-067); one decision, one wait (R-SIG-069); the event of a refusal, the table of refusals, the metrics, the alert, the configuration (R-SIG-073, R-SIG-075, R-SIG-076) | stage 1's packages 1 (on `main`), 2 (verification and trust: the trust rows, the anchors and their snapshot, the job and its priorities) and 3 (the background fetch, which writes and works `signature_fetches`); stage 2's column `signatures.identity_id` (package 1, on `main`), by which the gate leaves out Quader's own signatures | unit under 2 s, the kit milliseconds per format, integration about 14 s (R-SIG-061, R-SIG-064 to R-SIG-067) |
| 2 · Releases, previews and the API | `signature_releases` and its operations (R-SIG-070); the impact and its index (R-SIG-071); the preview (R-SIG-072); the refusals' operation and the members `refused` and `gate` (R-SIG-073); the events of a release and the Bastion's feed (R-SIG-075); backups and replicas (R-SIG-076) | package 1 | integration about 8 s (R-SIG-070 to R-SIG-073) |
| 3 · The screens | R-SIG-074 | package 2, and stage 1's package 4 (the screens of the signatures) | web unit under a second; the renders of R-SIG-074 |

### R-SIG-061 · The setting: only artifacts with a verified signature, optionally of chosen anchors
Priority: **P1** · Covers: BEYOND-019

The owner's decision ([Q-SIG-9](#q-sig-9--display-or-gate)): a detail setting per repository. The repository alone sets it
([Q-SIG-75](#q-sig-75--the-gate-is-a-setting-of-the-repository-alone)).

- **The member** `signatures` of the repository document ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-004, R-SIG-040)
  gains two members:

  ```yaml
  signatures:
    fetch: true          # default; remote repositories only (R-SIG-026)
    onlyVerified: false  # default; true: only artifacts with a verified signature are served from this repository
    anchors: []          # default; empty: any trust anchor of the repository's scope; else the anchors it accepts, as "<scope>/<key>"
  ```

  With chosen anchors, for example *(example)*: `{"signatures": {"onlyVerified": true, "anchors": ["configuration/gitlab-ci-signing",
  "installation/release-key"]}}`.
- **Where it applies:** every class (local, remote, virtual) of every format but Debian, whose packages carry no signature of their publisher
  that apt or Quader knows ([Q-SIG-80](#q-sig-80--debian-the-gate-is-not-offered)): on a Debian repository `onlyVerified` and `anchors`
  answer 422 with the reason `not_for_kind`. A system repository of `upstream` (`scanner-trivy`, `clamav`) keeps the defaults (a merge patch answers 422 with the reason `managed`);
  a well-known repository of `upstream` takes the setting from an administrator, as its other narrowing settings
  ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-069). `fetch` stays `not_applicable` on local and virtual repositories.
- **Pass-through** ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-044): a remote with `onlyVerified: true` refuses
  `cache.storeArtifacts: false` at save with a 422 and the reason `not_for_kind`, and the member cannot be switched on while it passes through: the gate
  verifies a signature against a stored artifact
  ([Q-REPO-595](repositories-and-proxy.md#q-repo-595--pass-through-is-a-formats-choice-and-a-gate-that-needs-the-stored-copy-refuses-it)).
  The section shows the box read-only with the reason while the remote passes through ([api-and-ui.md](api-and-ui.md) Q-UI-2114).
- **`anchors`** names anchors by scope and key ([Q-SIG-77](#q-sig-77--chosen-anchors-are-named-by-scope-and-key-and-the-anchors-own-restrictions-narrow)):
  `shipped/<key>`, `configuration/<key>`, `installation/<key>`, and `project/<key>` for an anchor of the repository's own project. On a
  write each reference must name an anchor that exists in the repository's scope (one of another project, or one that does not exist,
  answers 422 `invalid_value` at its index); at most 32 references, none twice. `anchors` while `onlyVerified` is false is stored and does
  nothing. An anchor removed later leaves its reference standing: it matches nothing, so what only that anchor knew is refused (fail
  closed), and the settings page shows "Trust anchor not in use (removed or switched off)" in its place. A switched-off anchor, and a project anchor while the
  administrator's switch is off (R-SIG-019), match nothing while they are off.
- **Any anchor** (`anchors: []`) means every anchor of the repository's scope: the shipped ones that are switched on, those of the Helm
  values, the administrator's and, while project anchors are allowed, the project's own
  ([Q-SIG-76](#q-sig-76--verified-is-the-badges-verified-states-and-any-anchor-includes-the-shipped-public-ones),
  [Q-SIG-93](#q-sig-93--a-project-anchor-counts-for-the-gate-of-its-projects-repositories)).
- **Who** (the rule of the malware setting, [malware-scanning.md](malware-scanning.md) Q-MAL-31): every writer of the repository's settings
  may narrow the gate, an Owner of the project included; a weakening needs `repositories:write-config` or `vulnerabilities:triage`, and an
  Owner gets 403 `signature_weakening_refused`; a session needs a recent sign-in for it
  ([Q-AUTHZ-1300](authorization.md#q-authz-1300--a-repository-write-that-widens-asks-for-a-recent-sign-in-inside-the-write)). The order:

  | Change | Is |
  |---|---|
  | `onlyVerified` from false to true | a narrowing |
  | `onlyVerified` from true to false | a weakening |
  | `anchors` from a list to empty (any anchor) | a weakening |
  | `anchors` from empty to a list | a narrowing |
  | a reference added to a list | a weakening |
  | a reference removed from a list that stays non-empty | a narrowing |

  A change that does both (one reference swapped for another) is a weakening. A create is compared with the defaults, so a create with the
  gate on narrows. A weakening records `repository.updated` with `block: lifted` and `signatures` in `weakened`
  ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-002's form); a narrowing records `repository.narrowed` with the part
  `signatures`, the member before and after, journaled ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-061).
- **The replay** of a journaled `signatures` part sets `onlyVerified` to true and `anchors` to the narrower of the restored and the
  journaled value: a list before any anchor, and of two lists the references in both; two lists without a common reference would mean any
  anchor, which widens, so the repository is disabled instead (R-REPO-061's rule for a part that cannot be applied narrowing).
- **Not in a creation flow** (CLAUDE.md, "simple by default, details on demand"): the setting is in the closed section **Signatures** of the
  repository's settings page (R-SIG-074) and in no step of the creation form, its **Advanced settings** included; the API takes it at a
  create.
- **No installation switch, no project default** ([Q-SIG-75](#q-sig-75--the-gate-is-a-setting-of-the-repository-alone)), and **no report
  mode** ([Q-SIG-91](#q-sig-91--no-report-mode-the-preview-shows-what-the-gate-would-refuse)): the preview of R-SIG-072 shows what the gate
  would refuse before it is switched on.

Built (package 1): the members `onlyVerified` and `anchors` of `repository.SignatureSettings`, read into the replica's snapshot
(`Repository.SignatureGate`); the order and the replay in [internal/signatures/gateset](../../internal/signatures/gateset/setting.go); the
validation (`validateSignatures`, `checkSignatureAnchors` against the anchors of the scope in the write's transaction, only for the
references a write adds), the weakening refusal (`weakenedSignatures`, `403 signature_weakening_refused`), `block: lifted` with
`signatures` in `weakened`, the part `signatures` of `repository.narrowed` and its replay. On Debian the members answer `422
not_applicable` only for a value that does something (`onlyVerified: true`, a non-empty list): `false` and `[]` are the defaults a screen
may send ([Q-SIG-133](#q-sig-133--debian-refuses-only-a-gate-setting-that-would-do-something)). Anchors stored while the gate is off count
as any anchor for the order and the replay ([Q-SIG-134](#q-sig-134--anchors-stored-while-the-gate-is-off-are-no-constraint)). A well-known
repository of `upstream` takes the whole member from an administrator, a system one keeps it at the product's value
([Q-SIG-138](#q-sig-138--a-well-known-repository-takes-the-member-from-an-administrator-a-system-one-keeps-it)).

Acceptance criteria:

- Unit (`internal/signatures/gate`, milliseconds): the table as a function of the stored and the new member; the replay's narrowing of two
  lists, and the disable for two lists without a common reference.
- Integration (area `signatures`, `TestR_SIG_061_…`, about 2 s): the Owner of `web` switches the gate on for `files-internal` (200,
  `repository.narrowed` with `signatures`), adds a reference to the list (403 `signature_weakening_refused`), an administrator adds it (200,
  `block: lifted`); a reference to a project anchor of another project answers 422 `invalid_value`; on `debian` the member answers 422
  `not_applicable`.

### R-SIG-062 · What passes and what is refused, state by state
Priority: **P1** · Covers: BEYOND-019

- **What counts** ([Q-SIG-78](#q-sig-78--only-a-publishers-signature-or-a-provenance-passes)): the signatures of the roles `publisher` and
  `provenance`, the ones that carry the badge (R-SIG-009, the owner's decision Q-SIG-1). A `registry` signature alone (npm's registry
  signature, nuget.org's countersignature, a Galaxy signing service's, a Debian release's) does not pass, and an `attestation` never does.
  Quader's own npm signature and receipt attestation (stage 2, `identity_id` set) never pass, whatever their role or the anchor their chain
  ends in: Quader signs everything it receives, so its own statement would pass everything.
- **The decision of one gate**, over the counting signatures in its view and scope (R-SIG-065), each with its integrity state (R-SIG-003)
  and its trust row as R-SIG-066 narrows it:

  | A counting signature is | With any anchor | With chosen anchors | The reason when nothing passes |
  |---|---|---|---|
  | trust `internal` (**Verified · internal**) | passes | passes when an anchor of its row is chosen | `not_chosen` |
  | trust `public` (**Verified · public**) | passes | passes when an anchor of its row is chosen | `not_chosen` |
  | trust `untrusted`, or integrity `no_key` (**Signed · signer not trusted**) | does not pass | does not pass | `untrusted` |
  | trust `blocked` (**Signed · signer blocked**) | does not pass | does not pass | `blocked` |
  | trust `expired` (**Signed · expired**): past the end date its signer set (R-SIG-007) | does not pass, whatever anchor knows the signer | does not pass | `untrusted` |
  | integrity `invalid` (**Invalid signature**) | does not pass | does not pass | `invalid` |
  | integrity `unsupported`, `malformed` (**Scheme not supported**, **Weak signature algorithm**), or `failed` | does not pass | does not pass | `not_checked` |
  | integrity `pending`, or `valid` without a trust row of the scope yet (**Not checked yet**) | pending | pending | — (R-SIG-067) |
  | none at all (**No signature**) | — | — | `missing`; pending while a fetch of the remote is due (R-SIG-067) |

- **One passing signature is enough**, as one decides the badge
  ([Q-SIG-25](#q-sig-25--an-artifacts-state-is-the-best-of-its-signatures-and-an-invalid-one-alone-shows-invalid)): an invalid or a
  blocked signature beside a passing one changes nothing. A release (R-SIG-070) passes the artifact in its repository whatever its signatures
  say.
- **Nothing passes and something is pending:** the request waits (R-SIG-067). **Nothing passes and nothing is pending:** the artifact is
  refused with the first reason in this order that one of its counting signatures gives, else `missing`: `blocked`, `invalid`, `not_chosen`,
  `untrusted`, `not_checked`.
- The gate does not tell public from internal by itself; chosen anchors do: a repository that accepts only the installation's own signers chooses
  the installation's anchors.

Built (package 1): `gate.Judge` and `judgeRow` ([decide.go](../../internal/signatures/gate/decide.go)) over the rows the store reads
(`SignatureGateRows`, the roles `publisher` and `provenance` only, so a registry's signature and an attestation are never read). Package 2
reads a release of the gate's repository (`signature_releases`, R-SIG-070) only where the signatures do not pass, so a passing download
reads no more than before ([Q-SIG-205](#q-sig-205--a-release-is-read-only-where-the-signatures-do-not-pass)). The statement reads whether `signatures.identity_id`
is set (`issued`, stage 2's column), and `Judge` leaves such a row out (`Row.Issued`), so Quader's own signature counts for nothing whatever
its role or its trust row; the unit table holds one of Quader's own whose chain ends in an anchor (missing), beside a pending one (pending)
and beside a publisher's (passes).

Acceptance criteria:

- Unit (`internal/signatures/gate`, milliseconds): the table as signature sets to a decision and a reason, with any and with chosen anchors:
  empty; one pending; one valid without a trust row; one internal; one internal past its end date, alone, beside a passing one and blocked;
  one public whose anchor is not chosen; one untrusted and one invalid; one
  blocked beside one internal; one registry signature only; one of Quader's own attestations whose chain ends in an anchor; a release.

### R-SIG-063 · What the gate judges: the format names it
Priority: **P1** · Covers: quader-only

The gate judges artifacts, never what carries their signatures; which stored item is which is the format's knowledge
([Q-SIG-81](#q-sig-81--the-format-names-what-the-gate-judges-and-the-contract-rises-by-one)). The adapter of R-SIG-022 gains a method, and
`ContractVersion` rises by one in the change that adds it (to 9, as stage 2 was not built then; stage 2's receipt attestations raised it
to 10, [Q-SIG-132](#q-sig-132--the-contract-rises-to-version-9-and-signatureverdicts-gains-refuse)); the block is written into
[architecture.md](architecture.md) R-ARCH-008 by that change:

```go
// Gate names, for each stored item about to be served or previewed, what the signature gate judges (R-SIG-063).
// It may read the format's own data port; it never reads the signature tables. Base answers GateNone for every item.
Gate(ctx context.Context, h Host, repo RepoRef, items []GateItem) ([]GateSubject, error)

type GateItem struct {
    Path string
    Blob [32]byte // the item's SHA-256
}

type GateSubject struct {
    Kind     GateKind   // GateArtifact, GateAttachment, GateSignatureFile, GateNone
    Covering [][32]byte // GateArtifact: artifacts whose passing signature or release passes this item too
}
```

| Kind | Meaning | What the core does |
|---|---|---|
| `GateArtifact` | an artifact a client fetches | judges the item's blob and each `Covering` digest (R-SIG-062); the item passes when one of them passes |
| `GateAttachment` | a carrier of signatures, attestations or SBOMs that the format recognised by its content | passes it: a client must reach the signatures of an artifact to check them |
| `GateSignatureFile` | a file named like a signature of the file beside it | passes it while the verifier read it as a signature of a file the repository holds (a signature it carries is `valid` or `no_key` against a stored, untrashed file of the repository, within `max_object_size`); waits as for a pending artifact while that check is to come; else judges it as an artifact (its name and its first bytes decide nothing) |
| `GateNone` | no artifact of its own: a layer or a config blob of an image | passes it |

An item Quader generated (`items.generated`) is never asked about and passes, as at the malware gate (R-MAL-013).

| Format | `GateArtifact` (`Covering`) | `GateAttachment` | `GateSignatureFile` | `GateNone` |
|---|---|---|---|---|
| OCI | a manifest or an index that is no attachment (each index of the name in the repository that lists it, R-OCI-007's references) | a manifest every layer of which has a media type R-SIG-023 recognises as a signature, an attestation or an SBOM; an index whose every entry is such a manifest's descriptor with an `artifactType` of R-SIG-023 and no platform (a referrers tag's index) | — | layers, configs, every other blob |
| npm | a tarball | — | the provenance bundle `<name>/-/<basename>-<version>.sigstore` | — |
| NuGet | a `.nupkg`; a `.snupkg` (the `.nupkg` of the same id and version in the repository) | — | — | — |
| Debian | — (the setting is not applicable, R-SIG-061) | — | — | every item |
| Ansible Galaxy | a collection archive; a role archive | — | — | — |
| generic | every file | — | `<file>.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig` beside `<file>` | — |
| `clamav` (a system format) | — | — | — | every item |
| Terraform | a module archive; a provider zip (the publisher's `SHA256SUMS` of its version below `publisher/`); the publisher's `SHA256SUMS` itself ([Q-SIG-440](#q-sig-440--terraform-the-publishers-sha256sums-signature-is-detected-quaders-own-is-not)); a remote's zip (the upstream's `SHA256SUMS` the remote stored, whose signature has the role `registry` and passes nothing, [Q-SIG-499](#q-sig-499--terraform-a-remotes-upstream-signature-is-a-registry-signature-of-the-sha256sums-that-covers-its-zips)) | — | the publisher's `SHA256SUMS.sig` | the manifest; Quader's `SHA256SUMS` and signature are generated and never asked |
| Hugging Face | — | — | — | every item: the format declares no signatures (`formats.NoSignatures`) |
| Ollama | — | — | — | every item: the format declares no signatures (`formats.NoSignatures`) |
| PyPI | a wheel; a source distribution | — | the provenance `<file>.provenance` | a wheel's `.metadata` |
| Helm | a chart archive (its provenance file's signature passes it) | — | the provenance file `charts/<name>/<archive>.prov` | the index, which is computed and never stored |
| Go | — | — | — | every item: the format declares no signature kind ([formats/go.md](formats/go.md) Q-GO-18), so the gate passes a module zip and its `.mod` |
| Cargo | — | — | — | every item: the format declares no signature kind ([formats/cargo.md](formats/cargo.md) Q-CARGO-22), so the gate passes every `.crate` |
| Composer | — | — | — | every item: the format declares no signature kind ([formats/composer.md](formats/composer.md) R-COMPOSER-028), so the gate passes every archive |
| RPM | a package (an OpenPGP signature of its header in its signature header passes it; a preset's package by the shipped anchor of its distribution's keys, [Q-SIG-516](#q-sig-516--the-rpm-presets-release-keys-are-shipped-as-anchors), never by `rpm.upstreamKeys` alone) | — | — | the metadata of a root (`repodata/…`), which Quader builds and signs with the repository's key, and the group, module and advisory files beside a root ([formats/rpm.md](formats/rpm.md) R-RPM-030) |
| Alpine and OpenWrt (apk) | a package (its own `apk-rsa` signature passes it, Alpine's by the shipped anchor `alpine-keys`, never by `apk.upstreamKeys` alone, [Q-SIG-515](#q-sig-515--an-rpm-or-apk-remotes-upstream-keys-check-its-packages-signatures-and-are-no-anchor); OpenWrt's packages carry none and are refused, which the preview of R-SIG-072 shows) | — | — | the indexes, generated in a local and a virtual repository and the upstream's in a remote, and the key files ([formats/alpine.md](formats/alpine.md) R-APK-024) |
| RubyGems | a `.gem` (its `gem-x509` signature or a `provenance` bundle of its attestations passes it) | — | the attestations `gems/<full>.gem.attestations.json` | none stored: the index documents and a specification's `.rz` are rendered, never items ([formats/rubygems.md](formats/rubygems.md) R-GEMS-027) |
| CRAN (R) | a package file, a source package or a binary (its `SHA256.sig` verified over its `SHA256` passes it) | — | — | none stored: the indexes and `Meta/archive.rds` are rendered, never items ([formats/cran.md](formats/cran.md) R-CRAN-027) |
| Hex | — | — | — | every item: the format declares no signatures (`formats.NoSignatures`); the registry files are rendered, never items ([formats/hex.md](formats/hex.md) R-HEX-026) |
| Conan | — | — | — | every item: a package signing plugin's signatures are a scheme Quader does not verify ([formats/conan.md](formats/conan.md) R-CONAN-029), so the gate passes every file |

- **OCI recognises an attachment by its content, never by a tag's name**
  ([Q-SIG-82](#q-sig-82--oci-the-gate-is-on-manifests-an-index-covers-its-children-and-an-attachment-is-known-by-its-content)): a tag
  `sha256-<hex>` or `sha256-<hex>.sig` that holds a runnable image is an artifact. The format records the recognition at the commit, in
  `oci_manifests.attachment boolean NOT NULL DEFAULT false` ([formats/oci.md](formats/oci.md) R-OCI-007), **by what the manifest holds,
  never by what it lacks**:

  | Part | An attachment only when |
  |---|---|
  | `artifactType` | absent, or a type of R-SIG-023 |
  | config | a type of R-SIG-023, the empty config `application/vnd.oci.empty.v1+json`, or an image config (cosign's older layout, Docker's attestation manifests) |
  | every layer | a type of R-SIG-023: Notation's JWS and COSE, a Sigstore bundle (`…bundle+json`, `…bundle.v0.<n>+json`), cosign's simple signing, DSSE, in-toto, the SBOM types |
  | at least one of them | names a type of R-SIG-023 |

  One layer of any other type (an image layer of any compression, `application/vnd.docker.image.rootfs.diff.tar`, a type nobody knows)
  makes the manifest an artifact the gate judges. No runtime unpacks a layer of R-SIG-023's types (Docker Engine pulls layers of the
  `application/vnd.oci.image.` and `application/vnd.docker.` families, containerd unpacks `application/vnd.oci.image.layer.*` and Docker's
  rootfs types), so an attachment holds nothing a runtime runs; the rule does not depend on what a client tolerates. The row "every other
  artifact type" of R-SIG-023 is no attachment here: a Helm chart pushed with a `subject` is an artifact. A subject is not required: the
  older layout's `.sig` and Docker's attestation manifests carry none, and a manifest that passes as an attachment opens nothing its blobs
  fetched by digest would not (H-1196).
- **A signature file counts by what the verifier read, never by its name** (the security read before the beta): `no_key` passes, because a
  client of the gate verifies with a key Quader may not hold (a publisher's `.asc`); `invalid` does not, because a signature that does not
  match the file beside it passes no download of that file (a replaced file makes its signatures `invalid`, R-SIG-032, and is refused
  itself), so refusing its signature costs a client nothing; `pending` against a stored file waits, as an artifact's check does
  (R-SIG-067, the file's own check put first). What a well-formed signature can still carry is
  [H-1197](../security/artifact-signatures.md#h-1197--a-file-read-as-a-signature-passes-the-gate-as-an-attachment).
- **What a signature file carries** is what is attached to its item in the repository (the attachment follows the item that holds the
  original, R-SIG-004): the file read whole, or each object located inside it. A PyPI provenance holds one object per attestation, keyed by
  its own digest (R-PYPI-027), so a match of the file's digest against the objects' alone judged it as an artifact. The other
  signature files of the table (npm's `.sigstore`, generic's, Terraform's `SHA256SUMS.sig`, Helm's `.prov`) are read whole and attached to
  their own item, and pass as before; a byte-identical copy of a read signature beside another file no longer passes on the original's
  verdict, only on its own.
- **An index covers its platform manifests.** A signature over an index commits to the digests of its children, and `cosign sign` of a tag
  signs the digest the tag names, the index of a multi-platform image, and its children only with `--recursive` (cosign's
  `cmd/cosign/cli/sign/sign.go`, read 2026-11-21: the walk skips the children unless `--recursive` is set). A client pulls the index by tag
  and then its platform's manifest by digest; the second request passes on the index's signature (measured with Docker 29.9.3 on
  2026-11-21, R-SIG-078).
- **NuGet:** a `.snupkg` has the id and the version of its `.nupkg` ([NuGet's documentation on symbol
  packages](https://learn.microsoft.com/en-us/nuget/create-packages/symbol-packages-snupkg), read 2026-11-21) and passes on the `.nupkg`'s
  signature or its own; whether authors or nuget.org sign symbol packages was not verified (nuget.org admits a `.p7s` in them, the same page).
- **Kit check 18** (R-SIG-022) gains the cases of the table: `Fixture.GateCases` names a stored item per row the format fills, with the kind
  and the covering digests it expects; a format without signatures answers `GateNone` for every content case. The test format's defects
  `GatesAttachment` (an attachment named an artifact) and `PassesArtifact` (an artifact named `GateNone`) fail it.

Built (package 1): `formats.SignatureAdapter.Gate`, `GateKind`, `GateItem`, `GateSubject`, `GateNoneFor`; the contract rises from 8 to
9, not to 10, because stage 2 was not built then ([Q-SIG-132](#q-sig-132--the-contract-rises-to-version-9-and-signatureverdicts-gains-refuse)).
Every format on `main` implements it as the table says; NuGet, npm and Ansible Galaxy name what they derive or store as documents
`GateNone` ([Q-SIG-143](#q-sig-143--what-a-format-derives-or-stores-as-a-document-is-gatenone)); OCI records `oci_manifests.attachment` at
the commit (`oci.IsAttachment`, migration 00102; recognised by what it holds since migration 00168, which recomputed the stored rows) and
reads it with the indexes that list a manifest (`Store.GateFacts`). Kit check 18 has
`Fixture.GateCases` and the defects `GatesAttachment` and `PassesArtifact`; a format without signatures is held to `GateNone` over every
content case. Every role that holds the gate asks the format, through the format host it has; the role `api` does since 2026-12-27
([Q-SIG-20770](#q-sig-20770--every-role-that-holds-the-gate-binds-the-classification-to-the-format-host-it-builds)).

Acceptance criteria:

- Unit (the format contract's kit, milliseconds per format): check 18's gate cases for every registered format and the test format; the two
  defects fail it.
- Unit (`internal/formats/oci`, milliseconds, manifests built by the test): `attachment` is set for a Notation referrer, a cosign 3 bundle,
  an older `.sig` manifest with an image config, an SPDX referrer and a referrers tag's index; it is not set for an image with a `subject`, a
  Helm chart with a `subject` and an index under the tag `sha256-<hex>` that lists images.
- Unit (`internal/formats/oci`, `TestR_SIG_063_ARunnableImageNeverPassesAsAnAttachment`, milliseconds, manifests built by the test): a
  runnable image that marks itself as a signature (cosign's `artifactType`, a simple-signing layer beside its own, a bundle's type, an
  in-toto layer) with a layer of each of five types the former list of image layers missed is no attachment and an image to scan, as is one
  with a layer of an unknown type, a type that only begins like a bundle's and an index whose entry names a platform; the carriers of every
  scheme (Notation JWS and COSE, a bundle, the older `.sig`, `.att` and `.sbom`, cosign's OCI 1.1 referrer, Docker's attestation manifest,
  an SPDX referrer, a referrers tag's index) stay attachments. Kit check 18's OCI cases hold such an image pushed by tag as `GateArtifact`.
- Unit (`internal/signatures/gate`, `TestR_SIG_063_ASignatureFilePassesOnlyWhenTheVerifierReadIt`, milliseconds): a signature file the
  verifier did not read is refused as `missing`, one whose check is to come is pending, one it read passes, at a download and in the
  preview; `internal/formats/generic`: a shell script named `.cose.sig` or `.jws.sig` is of the scheme `unknown`. Integration (area
  `signatures`, `TestR_SIG_064_…`, about a second more, bytes): that script beside a signed file of a gated repository is refused.
- Integration (area `pypilocal`, in `TestR_PYPI_026_…`, one request): under the gate the attested wheel's `.provenance`, whose
  attestation the worker read `valid`, is served.
- Unit (`internal/app`, `TestR_SIG_063_EveryRoleAsksTheFormatWhatTheGateJudges`, milliseconds): on every role that builds the gate a layer
  of an image is not judged.
- Integration (area `signatures`, `TestR_SIG_063_TheRoleAPIJudgesWhatWebDoes`, about 5 s with its stack, bytes): a replica `api` answers as
  a replica `web` does for a signature file, an SBOM, a file and an image: the preview's counts (R-SIG-072), the member `refused`
  (R-SIG-073), a content download and a copy.

### R-SIG-064 · Where the gate acts
Priority: **P1** · Covers: BEYOND-019

- **At download, for every format** ([Q-SIG-79](#q-sig-79--the-gate-acts-at-download-for-every-format-not-at-upload)): an upload is stored
  whatever it carries, and its version page says that it is refused here until it is signed. OCI's signatures arrive after the push, a
  generic file's and an Ansible version's in a request of their own; only npm's provenance and NuGet's signature come with the upload.
- **The serve points.** Every stored item a format serves passes `itemStore.Serve` of the format host
  ([ingest.go](../../internal/formathost/ingest.go)): a format's routes, a remote repository's hit and cache view, every tier of a virtual
  repository's resolution; `/files/` passes `files.Service.Stat` ([download.go](../../internal/files/download.go)). The gate is one check in
  each, after the authorization and the format's serve-time check (a version the caller may not read stays the format's 404), for `GET`,
  `HEAD`, conditional and `Range` requests alike, with no `304` for a refused item. Unlike the malware gate it is asked whatever the route's
  kind: the format's `Gate` decides what is an artifact, so an OCI manifest by tag (a route of the kind `Metadata`) is judged.
- **A stored document a format serves without the item store** (a remote OCI repository's tag, which is a metadata document, R-OCI-022) is
  judged by the format's handler through the host (`Signatures().Refuse`), where the handler asks the image block of the vulnerability
  scanning today (`refuseBlockedImage` in [handlers_manifest.go](../../internal/formats/oci/handlers_manifest.go),
  [remote_handlers.go](../../internal/formats/oci/remote_handlers.go) and [virtual_read.go](../../internal/formats/oci/virtual_read.go)).
  Each request is judged once.
- **A document a client reads before the artifact, and whose error text it shows while it shows only the status of the artifact's**
  ([Q-SIG-241](#q-sig-241--what-a-client-is-shown-where-it-prints-no-body-of-the-artifacts-refusal)): Ansible Galaxy's version document,
  which `ansible-galaxy` reads before the archive, answers what the archive's download would answer. The format asks the three checks of
  R-SIG-069 of the stored archive without serving it (`ItemStore.Check`; through a virtual repository `Resolver.Check`, which walks the
  stored tiers of [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-019 step 6 and fetches nothing), and answers their refusal or
  pending answer in its own error shape; the archive's download decides again. An archive no repository of the request stores yet (a remote's
  first download) is judged at its download only, and `ansible-galaxy` shows the status alone
  (`HTTP Error 403: Forbidden` or `503: Service Unavailable`); the second install shows the text. The same holds while it reads the version
  document from its own response cache.
- **A writer reads to sign** ([Q-SIG-211](#q-sig-211--a-writer-of-the-repository-reads-through-the-gate-where-the-formats-signing-tools-read-the-artifact)):
  where a format's signing tools read the artifact from the repository before they push its signature, which is OCI (`cosign sign`
  `GET`s, `notation sign` `HEAD`s the manifest, by tag and by digest), a principal that may write (`deploy`) to the repository reads it
  through the repository's signature gate. The right is asked only where the gate would refuse or hold the download, never on the pass path,
  and only for a request that addresses the repository holding the item. The malware gate and the vulnerability block still decide. A token
  with the write right therefore pulls an unsigned image of a gated repository
  ([H-1229](../security/artifact-signatures.md#h-1229--a-holder-of-the-write-right-pulls-unverified-images-of-a-gated-oci-repository)),
  and each such read leaves a trace: a served download that passed only for the writer is counted in
  `quader_signatures_downloads_by_writer_total` and written as `signature.download_by_writer` (R-SIG-075), which names the repository, the
  artifact in its client's words, the caller and the reason a reader is refused for, at most once a minute per repository, path, caller and
  client address on each replica ([Q-SIG-240](#q-sig-240--a-writers-head-and-get-of-one-manifest-within-a-minute-are-one-event)). A
  writer's `HEAD`, which reads no content (a push's check whether a manifest exists, a signing tool's resolution of a tag), is decided and
  served as a `GET` and neither counted nor written
  ([Q-SIG-422](#q-sig-422--a-writers-head-through-the-gate-is-not-a-read-it-is-served-and-neither-counted-nor-written)).
- **Not asked:** while no gate that applies to the request is on (R-SIG-065), which the replica reads from its snapshot of the repositories'
  settings without a statement, so the download is unchanged; for the reads of system subjects (the image scanner's pull, the malware
  scanner's read, the worker's reads); for an item of a system repository of `upstream`
  ([malware-scanning.md](malware-scanning.md) Q-MAL-100's rule); while `signatures.enabled` is false (R-SIG-040), which switches every gate off
  as `malware.enabled: false` switches off the malware gate
  ([H-1198](../security/artifact-signatures.md#h-1198--switching-the-signature-checks-off-lifts-every-repositorys-gate)); the repository's
  section says so.
- **The cost.** In a repository whose gate applies, the counting signatures of the item's blob and their trust rows come with the item
  lookup, joined into its statement as the malware verdict is ([architecture.md](architecture.md) R-ARCH-027's one statement); the format's
  data for OCI and a covering artifact (an index for a platform manifest, a `.nupkg` for its `.snupkg`) cost one statement more, only where
  the item's own signatures do not pass.

Built (package 1): the format host's `itemStore.Serve` (`serveChecks`, [signature_gate.go](../../internal/formathost/signature_gate.go)),
`files.Service.Stat`, and the remote OCI tag through `Host.Signatures().Refuse` after `refuseBlockedImage`. Where no gate applies the
download reads no row: `Gate.Applies` reads the snapshot alone. Where one applies the gate reads its rows in a statement of its own after
the item lookup, not joined into it ([Q-SIG-131](#q-sig-131--the-gate-reads-its-rows-in-a-statement-of-its-own-where-a-gate-applies)).
Measured on 2026-11-21 (R-SIG-078): while the gate is on, `cosign sign` (`GET`) and `notation sign` (`HEAD`) read the image's manifest
before they sign it and are refused, so an image pushed into a gated repository cannot be signed there. Repaired the same day (Q-SIG-211):
the format declares it (`SignatureDeclaration.ReadToSign`, OCI alone), the format host gives the gate the caller's write right as a question
(`Download.MayWrite`, decided as the listing form of the decision without an audit event), and the gate asks it only after a decision that
is no pass (`Gate.writerRead`); `Verdict.Writer` says so. The trace (owner, 2026-11-22): `Serve.Run`, once the download is served and no
other check refused it, and `Check` call `Gate.WriterRead`, which counts the metric and queues the asynchronous event; a verified pass and a
refusal never reach it, and it adds no statement to the request. Measured again with the real cosign 3.1.4 (2026-11-22, `e2e (oci)`): the pusher's
`cosign sign --key` by digest without a log exits 0 in a gated repository, and a reader's `docker pull` is refused before the signature and
served once Quader checked it; `notation sign` is not measured again.

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_064_…`, about 3 s, files of a kilobyte, the release key of R-SIG-042 as an anchor of the
  installation): with the gate on `files-internal`, an unsigned file answers 403 through `/files/` (`GET`, `HEAD`, and `If-None-Match` with
  its `ETag`); a file with a valid `.asc` of the release key is served, and its `.asc` too; with the gate off both are served, and a
  download's statements are as many as without stage 3.
- Unit (`internal/signatures/gate`, milliseconds): a writer's read passes a refused download and is asked only then; a reader's is refused
  (`TestR_SIG_064_AWriterReadsToSignAndTheAnswersNameTheArtifactAsItsClient`).
- Unit (`internal/signatures/gate`, milliseconds, no payload): a writer's served read through `Serve.Run` and through `Check` leaves one
  `signature.download_by_writer` (outcome `warning`, the caller as actor, `repository`, `path`, `artifact` in the client's words, `sha256`,
  `reason`, `pending` included) and counts `quader_signatures_downloads_by_writer_total{reason}`; its two `GET`s within the minute are
  one event and two counts, its `HEAD` neither (Q-SIG-422), another caller is an event of its own; a verified pass, a reader's refusal and a writer's pass that the malware
  gate then refuses write none, and the verified pass reads one statement of rows (`TestR_SIG_064_AWritersReadIsAuditedAndCounted`).
- Integration (area `signatures`, in `TestR_SIG_070_…`, under a second): an image pushed into a gated OCI repository is read by the pusher
  by digest with `HEAD` and `GET` (200), the `HEAD` counted nowhere and the `GET` once in the replica's
  `quader_signatures_downloads_by_writer_total{reason="missing"}`, and refused to a reader with the text that names `app:1.0`.
- End to end (the set `e2e (oci)`, `TestOCIGate_R_SIG_064_ThePusherSignsWithCosignAndAReaderPullsOnlyThen`, an image of a few hundred
  bytes, a key pair cosign makes in the pod and its anchor): Docker pushes an unsigned image into `oci-e2e-gated` (`onlyVerified`); a
  reader's `docker pull` is refused with the gate's text; the pusher's `cosign sign --key --signing-config nolog.json` by digest exits 0;
  the reader's pull is served once the signature is checked.

### R-SIG-065 · The gate's view and scope, and virtual repositories
Priority: **P1** · Covers: BEYOND-019

([Q-SIG-83](#q-sig-83--a-virtual-repository-its-own-gate-and-the-holding-members-each-in-its-own-scope))

- **Which gates apply:** the addressed repository's and, through a virtual repository, also the one of the member that holds the item. An
  artifact is served when it passes every gate that applies: a gated member stays gated through every virtual repository, and a virtual
  repository's gate holds everything it serves (the malware setting's rule, Q-MAL-32).
- **Each gate judges the artifact as its own repository sees it:** the attachments of its repository (R-SIG-004) and, for a virtual
  repository's own gate, those of its members in which the caller may read the artifact's path through it (the badge's rule, R-SIG-027); a
  path grant on a member counts that member for the paths it admits and for no other. The version page, the preview and a release decide
  with the same members (Q-SIG-500, [Q-SIG-502](#q-sig-502--the-preview-of-a-virtual-repository-reads-a-member-where-the-caller-pulls-through-it),
  [Q-SIG-503](#q-sig-503--a-release-judges-the-stored-files-of-the-artifact-that-the-caller-reads)); the trust rows of its repository's
  project's scope (R-SIG-008), the installation's for a repository of `upstream`; and the anchors of that scope as its `anchors` names them.
  A member's gate is judged in the member's scope wherever the member is read.
- **A refusal and a pending answer end the walk** of every virtual repository of every format: the next member is not asked, as for the
  malware gate and the vulnerability block ([malware-scanning.md](malware-scanning.md) R-MAL-018); the generic engine and the OCI walk return
  the two answers of R-SIG-068 as they return the malware gate's.
- **The remote miss:** an artifact a gated remote does not hold yet is fetched and stored as any (the fill held, R-SIG-067), then judged.
  Nothing is refused before the fetch: only the stored content shows whether a signature matches it.

Built (package 1): `gate.Download.Members` is, for a virtual addressed repository whose gate is on, its members the caller may read
(`Host.readableMembers`, `MemberUsableOn` on the request's index); the addressed gate reads in its project's scope, the holder's in its own;
both walks end on the two answers (`errs.IsMemberMiss` and `errs.IsMemberFailure`, which the virtual engine and OCI's walk call, name neither: an answer no rule names ends the walk, Q-OCI-245). The test is the unit tier's
(`TestR_SIG_065_EachGateJudgesInItsViewAndScope`): the integration test of npm with the private Sigstore is not written
([Q-SIG-141](#q-sig-141--the-integration-area-tests-the-gate-through-files-the-rest-at-the-unit-tier)). A path grant on a member is held
against the pull by integration (area `signatures`,
`TestR_SIG_065_AVirtualRepositorysPreviewAndReleaseReadAMemberWhereItsPullDoes`, about 3 s, files of 16 bytes and two OpenPGP signatures
the test makes): a gated virtual repository over two local members, a caller who reads one of them only under `pub/**`; her pull, her
preview and her release check agree on every file, of the virtual repository and of the local member, and an administrator's and an
auditor's preview of the same repository count what the grant hides; a holder of `repositories:read-config` who reads none of the member
previews it empty (Q-SIG-504); the lists of releases name a release for her only by a file she reads, and the installation's list holds the
virtual repository's release (Q-SIG-505); a release no stored file holds any more stands unnamed for an administrator and for an auditor
who holds `content:metadata-read` alone (`gateReader.readsAll`), and the impact's `released` leaves out for her what the lists leave out.
The gate of the virtual repository is asked as the pull asks it: a caller who reads its members and not the virtual repository previews
it empty, and one whose read of it is narrowed to a path pattern pulls and previews every path the members admit
([Q-SIG-509](#q-sig-509--a-virtual-repositorys-preview-reads-no-member-for-a-caller-its-gate-refuses)).

| What the caller asks of a virtual repository | A member counts for an item where | Code |
|---|---|---|
| The pull (`/files/` and every format's protocol) | the caller may read the item's path through the virtual repository in that member | `gateMembers` of [download.go](../../internal/files/download.go), `readableMembers` of [signature_gate.go](../../internal/formathost/signature_gate.go) |
| The version page (R-SIG-027) | the caller reads every path of the version through it; a path pattern names packages, never a version or a file of one ([Q-AUTHZ-255](authorization.md#q-authz-255--path-patterns-name-packages-and-folders-never-a-version-a-version-is-decided-as-its-package-and-a-pattern-inside-a-package-is-refused)), so every file of a version reads alike and the page counts the pull's members | `attachedMembers` of [signatures_views.go](../../internal/api/v1/signatures_views.go) |
| The preview (R-SIG-072) and a release (R-SIG-070) | as for the pull; an item the caller cannot pull is neither counted nor named, in a repository of any class ([Q-SIG-504](#q-sig-504--every-repositorys-preview-counts-only-what-the-caller-may-read)) | `gateReader` of [signatures_gate.go](../../internal/api/v1/signatures_gate.go) |

Acceptance criteria:

- Integration (area `signatures`, `TestR_SIG_065_…`, about 3 s, the private Sigstore of R-SIG-042 as an identity anchor): with the gate on
  `npm-all`, a tarball of `npm-local` with a provenance bundle of the private Sigstore is served through `npm-all`; one without is refused
  with a text that names `npm-all`, and `npm-remote` is not asked for the same version; with the gate on `npm-local` alone, its unsigned
  tarball is refused through `npm-all` and through `npm-local`, and a tarball of `npm-remote` is served through `npm-all`.

### R-SIG-066 · A trust row older than a narrowing: the gate subtracts
Priority: **P1** · Covers: quader-only

([Q-SIG-84](#q-sig-84--a-narrowing-reaches-the-gate-at-once-by-subtraction-a-widening-after-the-recomputation)) Trust rows lag a change of
anchors by the recomputation (R-SIG-012,
[H-1175](../security/artifact-signatures.md#h-1175--the-shown-trust-lags-a-change-of-anchors-by-the-recomputation)). A widening that lags
refuses for a while what will pass, which is safe; a narrowing that lagged would serve what no longer passes. A narrowing only takes an anchor
away or adds a block, which needs no cryptography, so the gate applies it itself from the replica's snapshot of anchors and blocks
(R-SIG-041), within the propagation bound of the change area `signature_anchors` ([architecture.md](architecture.md) R-ARCH-018):

- **Two columns join stage 1's tables:** `signature_anchors.narrowed_epoch bigint NOT NULL DEFAULT 0`, set to the raised `anchor_epoch` by a
  write that narrows the anchor (it is switched off; material is removed or replaced; a CA anchor's subject restriction or use is added or
  changed; a Sigstore identity's issuer, pattern or trust root changes; the journal's replay cuts or suspends it, R-SIG-041; a stored refresh of the public root or npm's keys, or an upgrade's snapshot of them, takes an entry
  away, [Q-SIG-431](#q-sig-431--a-refresh-narrows-the-anchors-of-the-public-root-only-where-it-takes-something-away), [Q-SIG-433](#q-sig-433--an-upgrade-records-the-releases-snapshot-and-narrows-what-it-takes-away)); and `signature_blocks.anchor_epoch bigint NOT NULL DEFAULT 0`, the
  anchor epoch the block's creation, or its replay, raised. Neither is a revision a client holds, so neither carries a name the rule of revision columns
  claims ([architecture.md](architecture.md) R-ARCH-009; [Q-SIG-144](#q-sig-144--the-blocks-epoch-is-named-anchor_epoch)).
- **An anchor of a row's `anchor_ids` counts** only while it is in force in the snapshot (it exists, it is switched on, and a project anchor
  only while the switch is on) and its `narrowed_epoch` is not above the row's `anchor_epoch`. A block whose `anchor_epoch` is above the row's and that
  matches one of the signature's `key_ids`, or its issuer and identity, makes the row `blocked`. What remains decides the state: no anchor,
  `untrusted`; shipped anchors only, `public`; else `internal`.
- An anchor that a write narrowed counts for no older row, also where it still knows the signer. Switched off or removed, it refuses at
  once; still in force with changed material, it may still know the signer, so a decision only it could pass is pending until the trust
  job wrote the row: the download waits and answers `503` with `Retry-After` (R-SIG-067), never serves
  ([Q-SIG-432](#q-sig-432--a-row-older-than-a-change-of-material-waits-for-the-trust-job)). The impact of R-SIG-071 counts both before the write.

  | Change after the row | The gate until the trust job wrote the row |
  |---|---|
  | anchor removed, switched off, block added | refuses at once (`untrusted`, `blocked`) |
  | material changed (an edit, a release, a refresh that took an entry away) | pending, unless another anchor of the row passes |
  | anchor added or switched on, block lifted, a refresh that only adds | the old row decides (a widening waits) |
- **A widening waits for the recomputation:** an anchor added or switched on, a block lifted, the switch turned on reach the gate when the
  trust job has written the rows (R-SIG-012).
- The gate's statement reads of each trust row `state`, `anchor_ids` and `anchor_epoch`, and of its signature `key_ids`, the issuer and the identity
  (R-SIG-005); nothing else. `key_ids` holds what the check read and what the trust step learnt of an anchor's key that verified the
  signature (R-SIG-012); until 2026-11-30 the second was missing, and a block of a key only the trust step knew reached the gate only
  with the recomputation (the security read before the beta).

Built (package 1): the two columns (migration 00102); `UpdateAnchor` sets `narrowed_epoch` for a switch off or any change of material,
and `quader migrate` for a shipped or declared anchor whose material changed
([Q-SIG-135](#q-sig-135--any-change-of-an-anchors-material-narrows-it-for-the-gate)); `CreateBlock` sets the block's `anchor_epoch`; the
replica's snapshot (`signatureGateComponent`, change area `signature_anchors`, a minute as safety period) and `Snapshot.Subtract`. Built
2026-12-10: `StoreTrustRoot` sets it on every Sigstore anchor of the public root and on `npmjs` when the refresh took an entry from their
document (`markRootNarrowed`, `shipped.TrustedRootNarrows`, `NPMKeysNarrow`), `quader migrate` the same for the release's snapshot
(`ApplyRelease`, `releaseStepOf`), and `judgeRow` waits on a row older than a change of material (`Snapshot.Narrowed`). Built 2026-12-29:
the journal's replay sets both columns (`replayAnchorUpdated`, `replayBlock`).

Acceptance criteria:

- Unit (`internal/signatures/gate`, milliseconds, a snapshot built by the test): a row whose only anchor was removed reads `untrusted`; one
  with the removed anchor and another reads by the other; a block created after the row makes it `blocked`, one created before it changes
  nothing (the row holds it); an anchor whose material was replaced after the row counts for nothing; an anchor added after the row is not in
  it. `TestR_SIG_066_ARowOlderThanAChangeOfMaterialWaits`: a decision only such an anchor could pass is pending, another anchor of the row
  passes, the anchor switched off refuses, the recomputed row passes.
- Unit (`internal/signatures/shipped`, `TestR_SIG_066_ARefreshNarrowsOnlyWhereItTakesSomethingAway`, milliseconds, the release's two
  documents): the same documents, another order or an added entry narrow nothing; a removed or changed entry, another media type, a new
  member and a document that does not read narrow.
- Integration (area `signatures`, `TestR_SIG_066_ARefreshNarrowsTheAnchorsOfWhatItTookAway`, under a second): a refresh of the same
  documents narrows nothing; one without a log narrows `sigstore-public` and an installation's Sigstore identity of the public root, not
  `npmjs` or a public key; one without an npm key narrows `npmjs` alone.
- Unit (`internal/signatures/store`, `TestR_SIG_066_AnUpgradeNarrowsWhatItsSnapshotTakesAway`, microseconds, documents of a few bytes): a
  release no newer than what is stored changes nothing; a first record compares nothing; a newer snapshot with the same documents is recorded
  without raising the epoch; an added log raises it and narrows nothing; a log or an npm key taken away narrows its document.
- Integration (area `signatures`, `TestR_SIG_066_AnUpgradeWhoseSnapshotDropsALogNarrowsItsAnchors`, under a second): the first record
  narrows nothing and reads as `release`; an upgrade without a log narrows `sigstore-public`, not `npmjs`, and the trust material of a
  replica of the older release is the recorded root; the migrate of the older release afterwards changes nothing.
- Integration (area `signatures`, `TestR_SIG_066_…`, about 2 s, the trust job held by the test): with the gate on `files-internal`, a block of
  the release key's fingerprint through replica A refuses its signed file on the next request through replica B, before a trust row changed.
- Unit (`internal/signatures/job`, `TestR_SIG_066_AKeyTheTrustStepLearntIsBlockedAtOnce`, milliseconds): a raw `cosign sign-blob`
  signature without a key ID that an installation anchor's key verifies in the trust step gets the key's SHA-256 in its `key_ids`, and a
  block of it created after the trust row makes the subtraction answer `blocked`.

### R-SIG-067 · Pending: the priority work and the bounded wait
Priority: **P1** · Covers: BEYOND-019

([Q-SIG-85](#q-sig-85--pending-priority-work-and-a-bounded-wait-then-503)) The malware gate's pattern
([malware-scanning.md](malware-scanning.md) R-MAL-014): a gated download of an artifact whose signatures are not judged yet puts them first in
line and waits a bounded time.

- **Pending** is a decision of R-SIG-062 where nothing passes and one of these holds: a counting signature of the view has the integrity state
  `pending`; a `valid` one has no trust row of the scope yet, or a row older than a change of material of an anchor the setting accepts
  (R-SIG-066, [Q-SIG-432](#q-sig-432--a-row-older-than-a-change-of-material-waits-for-the-trust-job)); a remote of the view has not completed
  its fetch of the subject's signatures (R-SIG-026) since it stored the item.
- **The state of the fetch** is stage 1's table `signature_fetches` (migration 00096, built with R-SIG-026,
  [Q-SIG-106](#q-sig-106--one-table-of-fetch-state-for-both-stages-keyed-by-target-with-the-subject-beside-it)); the gate reads it and adds
  no table of its own:

  ```sql
  CREATE TABLE signature_fetches (
    repo_id        bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    target         text        COLLATE "C" NOT NULL,  -- OCI "<name>@sha256:<hex>", npm "<name>@<version>" or "keys", generic "<path>@sha256:<hex>"
    format         text        NOT NULL,
    subject_sha256 bytea       NULL,                  -- the item whose signatures the target fetches; NULL for npm's keys
    queued_at      timestamptz NULL,                  -- set while a run is due or running
    fetched_at     timestamptz NULL,                  -- the end of the last run that asked the upstream to the end, found or not
    attempts       integer     NOT NULL DEFAULT 0,    -- the runs that failed since the last fetch
    failed_at      timestamptz NULL,                  -- the job's last attempt failed
    PRIMARY KEY (repo_id, target)
  );
  CREATE INDEX signature_fetches_subject ON signature_fetches (repo_id, subject_sha256) WHERE subject_sha256 IS NOT NULL;
  ```

  The format's data port writes a row for what R-SIG-026's table fetches (an OCI top-level manifest that a fill stored, also the fill of a
  mirror pass, whose own fetch of the kept tag stores what it finds but does not write the row; an npm tarball whose version names
  `dist.attestations`) in the transaction that stored it, and the job `signature-fetch` keeps it. The gate reads the rows of the
  remote and the subject's digest (one subject can have rows under several image names): **fetched** when a row has `fetched_at`, also while
  a refresh has queued it again; **due or running** when no row has `fetched_at` and one has `queued_at`; **failed** when no row has either
  and one has `failed_at`, which reads `not_checked` until the next fill or refresh queues it again; **not fetched** when there is no row or
  only a row with none of the three (the remote's `signatures.fetch` was switched off before the run, which then only detects the stored
  documents again), so its gate judges what clients brought: an image whose signatures no client pulled reads `missing`, and the section of R-SIG-074 says so. "Fetched, nothing found" is a
  row with `fetched_at` and no attachment of the subject's signatures. An OCI row goes with its manifest's row (the data port's
  `RemoveManifest`), so a manifest stored again is fetched again; an npm row stays when the cache loses the tarball, and the fill that
  stores it again queues it again whatever it reads and forgets its `fetched_at` (`Queue.EnqueueAgain`), so the gate waits for the new run.
  The retries and their pauses are the job queue's (5 attempts, its backoff), so the table carries no `not_before`.
- **A fetch the gate asks for** (built: `lacksFetch` of [gate.go](../../internal/signatures/gate/gate.go),
  `TestR_SIG_067_TheGateAsksForTheFetchItLacks`). A format whose data port queues no fetch names a target instead
  (`formats.SignatureTargeter`: generic). Where such a file of a remote with `signatures.fetch` on would be refused, the decision is
  pending while its fetch is queued, was never made, ended longer than `signatures.remote.refresh_after` ago or failed longer than an hour
  ago; the wait queues it. A preview (R-SIG-072), an impact count (R-SIG-071) and a screen's question queue nothing and read the file as
  the store has it.
- **The priority work.** The gate makes the subject's pending signatures due at priority 0 with `not_before` now (R-SIG-011), raises the
  priority of the subject's waiting `signature-fetch` job or queues one at priority 0 (its builder adds the statement that raises a waiting
  coalesced job's priority: an enqueue of a key that waits returns the waiting job unchanged), and wakes the job `signature-verify` and the
  background fetch; the builder also raises `signature_verdict` after a run's commit. An asked fetch counts towards
  `signatures.remote.requests_per_hour`; while that bound is spent it waits like any. Many waiters of one subject share one check and one
  fetch. The fetch's requests ignore the signal `mirror_yield` ([repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-055), which
  would hold them back for 30 s after a client's fetch of the remote waited for a slot, longer than the wait ([Q-SIG-501](#q-sig-501--the-fetch-of-a-remotes-signatures-ignores-the-signal-mirror_yield)).
- **The wait** ends at `signatures.gate.download_wait` (default 25 s) after the request arrived, the malware gate's bound and its reason
  (inside apt's 30 s, [malware-scanning.md](malware-scanning.md) Q-MAL-29), and is shared with a pending malware scan of the same request
  (R-SIG-069). The waiter learns of a decision from the signal area `signature_verdict` (the subject's digest, raised after the commit of a
  check, a trust row or a fetch) and, without Valkey, by reading again once a second ([architecture.md](architecture.md) R-ARCH-018). The
  waits hold no database connection and no fetch slot; a replica bounds them by `signatures.gate.max_waiting` (default 512) and answers more
  at once; a draining replica answers its waits at once.
- **The decision arrives:** the gate decides again and serves or refuses. **It does not:** `503` `signature_check_pending` with
  `Retry-After: 30` (R-SIG-068); the work goes on, and the next request finds the decision.
- **A remote's fill is held** where a signature gate applies to the addressed or the storing repository, as where the malware gate is strict
  ([malware-scanning.md](malware-scanning.md) R-MAL-015, `HoldFill`): no byte of an artifact reaches a client before its stored item is
  judged.
- **Fail-safe.** A check that cannot run (the worker is down, the job is behind, an upstream does not answer the fetch) leaves the artifact
  pending, answered `503` after the wait and never served. PostgreSQL down fails the download as it does today. The object store takes no
  part in the decision: the verdicts are rows.

Built (package 1): the gate reads `signature_fetches` (`SignatureGateFetches`); the priority work is `SignatureGatePrioritize` (the
subjects' pending signatures due at priority 0 now, the job `signature-verify` woken), `SignatureGateRaiseFetch` (the waiting job
`signature-fetch` of a due target at priority 0 now, a running one left alone) and a kick of the queues `signatures` and `index`; the
signal area `signature_verdict` is raised after the commit of a verdict and after a fetch's run with the subject's digest, and with `*` after
a batch of the trust step ([Q-SIG-139](#q-sig-139--the-trust-step-signals-every-waiting-download)). The held fill is `holdFill`; a body the
remote engine would pass unstored during an outage of the object store answers pending where a gate applies
([Q-SIG-140](#q-sig-140--an-unstored-body-through-a-gated-remote-answers-pending)). Built 2026-12-15 (package SW-50, [Q-SIG-501](#q-sig-501--the-fetch-of-a-remotes-signatures-ignores-the-signal-mirror_yield)): the job's
upstream is `MirrorHost.BackgroundIgnoringYield`, whose requests carry `proxy.Request.IgnoresYield`, which the background slots
(`slots.acquireBackgroundJoined`, `yieldRuns`) read.

Acceptance criteria:

- Unit (`internal/signatures/gate`, under a second, a fake store and the signal called by the test): a waiting download is served when its
  signal arrives, and by reading once a second without it; the wait ends at `download_wait` from the arrival, so no test sleeps 25 s; the
  waits beyond `max_waiting` and every wait at a drain are answered at once.
- Integration (area `signatures`, `TestR_SIG_067_…`, about 4 s, `download_wait: 2s`, the OCI stub of R-OCI-035 with a referrers API serving
  an image signed with the private CA's Notation key, the CA as an anchor): with the gate on `docker-hub` the first `GET` of `app:1.0` waits,
  the fetch is asked and the manifest is served within the wait; with the job held, the same request answers `503 signature_check_pending`
  with `Retry-After: 30` after about 2 s, and the next request after the job ran is served; an unsigned image of the stub is refused 403
  once its fetch found nothing.
- Unit (`internal/formathost`, `TestR_SIG_067_TheUpstreamOfTheSignatureFetchIgnoresTheYield`, microseconds): the upstream of the fetch
  marks its `GET`, its `HEAD` and its fills as ignoring `mirror_yield`, a background run's none; the slots' side is R-REPO-055's unit test.
- Integration (area `ocivirtual`, in `TestR_SIG_027_…`, seconds): with `hub-a`'s fetch on, its fetch of the image's signatures ends within
  5 s of a pull whose blob requests took the probe's background download over, and the gates decide on it.

### R-SIG-068 · The answer each client gets
Priority: **P1** · Covers: quader-only

([Q-SIG-86](#q-sig-86--one-code-for-a-refusal-one-for-pending-in-the-shapes-that-exist)) The gate's answers are errors of the kinds the
formats already render: `Forbidden` with the code `signature_not_verified` and a member `reason`, and `Unavailable` with
`signature_check_pending` and `Retry-After: 30`. Each format's `WriteError` writes them in its client's shape with `Cache-Control: no-store`,
as it writes the malware gate's and the vulnerability block's:

| Format | `signature_not_verified` | `signature_check_pending` |
|---|---|---|
| npm | `403`, `{"error": <text>, "message": <text>, "code": "signature_not_verified"}`; npm prints `E403` and the text | `503` with `Retry-After`; npm retries twice and prints `E503` and the text |
| NuGet | `403`, one line `signature_not_verified: <text>`, and the text in the header `X-NuGet-Warning`, which `dotnet restore` prints as `warning : <text>` before each attempt's status line (Q-SIG-241) | `503` with `Retry-After` and the text in `X-NuGet-Warning`; the client retries at once, five times, and prints the warning each time |
| OCI | `403`, `{"errors": [{"code": "DENIED", "message": <text>, "detail": null}]}`; Docker 29 asks by `HEAD`, then `GET`s the body and prints `error from registry: <text>`; the kubelet `denied: <text>`; Podman `denied: <text>` | `503`, `{"errors": [{"code": "UNAVAILABLE", …}]}` with `Retry-After`; Docker asks by `HEAD`, retries it once and prints only `503 Service Unavailable`; Podman `GET`s it, retries it and prints only the status |
| Ansible Galaxy | `403`, `{"errors": [{"status": "403", "code": "signature_not_verified", "title": …, "detail": <text>}]}`, at the archive and at its version document (Q-SIG-241); `ansible-galaxy` reads the document first and prints `(HTTP Code: 403, Message: <text> Code: signature_not_verified)` | `503` with `Retry-After`, at both; `ansible-galaxy` prints the document's text and does not retry |
| generic (`/files/`) | `403` problem with `code`, `reason` and `sha256` | `503` problem with `Retry-After` |

What each client prints and whether it retries is the malware gate's record of the same shapes ([malware-scanning.md](malware-scanning.md)
R-MAL-016, Q-MAL-3, read in the clients' sources on 2026-11-20); this stage adds the header of NuGet and the version document of Ansible
Galaxy, which carry the malware gate's and the vulnerability block's answers too (Q-SIG-241). Measured with the real clients on 2026-11-21
(R-SIG-078): npm and curl show the text; Docker 29.9.3 shows it for a refusal without the `denied:` prefix the table of R-MAL-016 names;
`dotnet restore` (NuGet 7.9.0) and `ansible-galaxy` 2.21.6 showed only the status, NuGet retries a 403 and a 503 five times without waiting
for `Retry-After`, and `ansible-galaxy` does not retry. Measured again on 2026-11-23 with Q-SIG-241 built: `dotnet restore` of the .NET SDK
10.0.403 prints the refusal's and the pending answer's text as a warning before each attempt; `ansible-galaxy` 2.21.6 prints both from the
version document and stops there (the pending one after the 25 s wait); Docker 29.9.3 (two `HEAD`s, 50 s) and Podman 5.8.9 (`GET`s, 104 s)
print only `503 Service Unavailable` for a pending image, and Podman prints a refusal after `denied:`. The kubelet reports the `HEAD`'s
status and backs off. None of the three says that a check runs or that a repeat will work; the image's page says **Not checked yet**.
Another status would show the text and lie about the state (Q-SIG-241 (c)). It is met right after the push of a signature, during a backlog
of the job `signature-verify` and at a slow fetch of a remote's signatures. Debian answers none of them: its
repositories have no gate (R-SIG-061).

- **The texts** name the addressed repository by its qualified name, never another repository, and no signer (a signer's name is text an
  uploader chose; the screens show it as text). They name the artifact in its client's words
  ([Q-SIG-213](#q-sig-213--the-gates-answers-name-the-artifact-in-its-clients-words)): `<name>:<tag>` or `<name>@<digest>` for an image,
  `<name>@<version>` for npm, `<id> <version>` for NuGet, `<namespace>.<name>:<version>` for Ansible Galaxy, the path for a generic file
  (`<artifact>` below); and they speak of the signature of its publisher or its build, the only one that counts (R-SIG-062), so that an
  artifact with a registry's signature is not told it has none
  ([Q-SIG-212](#q-sig-212--a-refusal-says-what-is-missing-a-signature-of-the-publisher-or-the-build)):

  | `reason` | Text |
  |---|---|
  | `missing` | "Quader refused `<artifact>` of `<project>/<repo>`: it has no signature of its publisher or its build, and this repository serves only artifacts with a verified signature." |
  | `untrusted` | "Quader refused `<artifact>` of `<project>/<repo>`: no trust anchor this repository accepts knows the signer of its publisher's or its build's signature, or the signature is past the end date its signer set." |
  | `not_chosen` | "Quader refused `<artifact>` of `<project>/<repo>`: its publisher's or its build's signature is verified only by trust anchors this repository does not accept." |
  | `invalid` | "Quader refused `<artifact>` of `<project>/<repo>`: its publisher's or its build's signature does not match its content." |
  | `blocked` | "Quader refused `<artifact>` of `<project>/<repo>`: an administrator blocked the signer of its publisher's or its build's signature." |
  | `not_checked` | "Quader refused `<artifact>` of `<project>/<repo>`: its publisher's or its build's signature could not be checked: Quader cannot read it, does not accept its algorithm, it does not cover every file, or its check failed." |
  | (pending) | "Quader is checking the signatures of `<artifact>`. Try again in a minute." |

  Every refusal adds "Details: <the address of the version's or the file's page>".
- **Kit check 17** ([malware-scanning.md](malware-scanning.md) R-MAL-029) holds the two answers for every format as it holds the malware
  gate's: the status, `Cache-Control: no-store`, `Retry-After` for the pending one, no byte of the item.

Built (package 1): `errs.CodeSignatureNotVerified` and `errs.CodeSignatureCheckPending`; the answers of `gate.Gate.refusal` and
`pendingError`; kit check 17 renders both for every format. The details link is `<server.base_url>/ui/projects/<project>/repositories/<key>/files/<path>`.
Repaired after the measurement of 2026-11-21: the texts of Q-SIG-212, and the artifact's name of Q-SIG-213 from the format's
`SignatureDeclaration.ArtifactName` (OCI, npm, NuGet, Ansible Galaxy; a generic file and `/files/` keep the path), which the format host
hands to the gate as `Download.Name`. Repaired after the measurement of 2026-11-23 (Q-SIG-241, which replaces Q-SIG-214): NuGet's
`WriteError` puts the text of the answers of the three checks (`signature_not_verified`, `signature_check_pending`, `malware_found`,
`malware_not_checked`, `malware_check_pending`, `vulnerability_blocked`, `vulnerability_data_missing`) into `X-NuGet-Warning` as printable
ASCII on one line, and no other error's ([errors.go](../../internal/formats/nuget/errors.go)); Ansible Galaxy's version document of every class
asks the archive's checks (`localArchiveChecks`, `remoteArchiveChecks`, `virtualArchiveChecks` in
[archive_checks.go](../../internal/formats/ansible/archive_checks.go)) through `ItemStore.Check`, which runs the serve point's checks with the
malware gate asked as at a download, and `Resolver.Check`, the virtual engine's `Stored` walk of the first two tiers.

Acceptance criteria:

- Unit (the format contract's kit, milliseconds per format): check 17 renders `403` for `signature_not_verified` and `503` with
  `Retry-After` for `signature_check_pending`, both with `Cache-Control: no-store`, for every registered format and the test format.
- Unit (`internal/formats/<id>`, microseconds): each declaration's `ArtifactName` (`TestR_SIG_068_TheGatesAnswersNameTheArtifactAsTheClientDoes`);
  the texts in `internal/signatures/gate`.
- Unit (`internal/formats/nuget`, microseconds, no payload): the seven answers of the checks carry their text in `X-NuGet-Warning`, a byte
  outside printable ASCII is replaced, and a 404, a 403 of a permission, a 429 and a 401 carry none
  (`TestR_SIG_068_TheChecksOfADownloadReachNuGetsClientsAsAWarning`).
- Unit (`internal/formats/ansible`, milliseconds, a collection of a few hundred bytes): a local version document answers the archive's refusal
  or pending answer in Galaxy's shape and is served on a pass, the check asked of the archive's path
  (`TestR_SIG_068_TheVersionDocumentAnswersWhatTheArchivesDownloadWould`); a remote's asks it of a cached archive only, a virtual's through
  `Resolver.Check` (`TestR_SIG_068_ARemotesAndAVirtualsVersionDocumentAnswerWhatTheirArchivesDownloadWould`).
- Unit (`internal/virtual`, milliseconds): `Stored` takes the first stored hit of the local members and the remote members' caches, asks no
  upstream, passes over a lost cache and a failed check of a cached item ([repositories-and-proxy.md](repositories-and-proxy.md)
  Q-REPO-24640), ends at an answer the walk does not name and counts no resolution
  (`TestR_SIG_068_StoredAnswersTheFirstStoredHitWithoutServingIt`).
- Integration (area `ansiblelocal`, in `TestR_SIG_031_…`, under a second): with the gate switched on, the version document of a version
  without a signature answers `403 signature_not_verified` with the gate's text, and its archive `403`.
- Integration (area `signatures`, in the tests of R-SIG-064, R-SIG-065 and R-SIG-067): the `/files/` and the npm answers carry the code and
  the reason; the OCI answer is `DENIED` with the text.

### R-SIG-069 · One decision, one wait: the malware gate, the vulnerability block and the signature gate
Priority: **P1** · Covers: quader-only

([Q-SIG-87](#q-sig-87--one-decision-one-wait-in-the-order-of-what-was-found-before-what-is-missing))

- **A serve point decides all three checks before it waits:** the malware gate ([malware-scanning.md](malware-scanning.md) R-MAL-013), the
  vulnerability block ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015) and the signature gate, each from what the item
  lookup brought. When one refuses, the answer is the first refusal in this order: `malware_found`, `vulnerability_blocked`,
  `signature_not_verified`, `malware_not_checked`, `vulnerability_data_missing`; what a check found in the content comes before what is
  missing for it. No request waits while a check refuses.
- **When none refuses and one is pending,** the request waits once, for every pending check together (the malware scan, the signatures),
  until each has decided or the earliest bound of the pending checks, counted from the arrival, is reached; it then decides again, and a check
  still pending answers its `503`, the malware gate's first.
- At OCI's handlers the image block of the vulnerability scanning is asked before the serve point, as built (R-VULN-037); the signature
  gate follows it there.
- The malware gate's `Check` is split for this into its decision and its wait; its answers, events and metrics stay as they are.

**A fourth check** (specified on 2026-11-23, not built): a remote repository's delivery rules ([remote-curation.md](remote-curation.md)
R-CUR-003) decide a stored item at the same serve points, in this order: `malware_found`, `vulnerability_blocked`,
`not_allowed_in_repository`, `signature_not_verified`, `malware_not_checked`, `vulnerability_data_missing`. A finding in the content holds
whatever the rules say and comes first; the rules come before every check that is missing or pending, and their refusal never waits
(Q-CUR-7).

Built (package 1): `gate.Serve` ([serve.go](../../internal/signatures/gate/serve.go)), which both serve points build; the malware gate's
`Check` is `Decide`, `Refuse` and `Begin` with a `Wait` of its own, and its answers, events and metrics stay. The unit test is in
`internal/signatures/gate`, where the combination lives ([Q-SIG-136](#q-sig-136--one-decision-one-wait-lives-in-the-gates-package)).

Acceptance criteria:

- Unit (`internal/formathost`, milliseconds, fakes of the three checks): an infected and unsigned item answers `malware_found`; a pending
  malware scan and an unsigned item answers `signature_not_verified` at once, without a wait; a pending scan and a pending signature wait
  together and are served when both decide.

### R-SIG-070 · Releasing an artifact for one repository
Priority: **P1** · Covers: quader-only

([Q-SIG-88](#q-sig-88--a-release-per-repository-and-artifact-by-whoever-triages-in-the-security-dashboard)) The malware gate's release
([malware-scanning.md](malware-scanning.md) R-MAL-021), per repository: the gate is a repository's decision, so its exception is one too.

```sql
CREATE TABLE signature_releases (
  repo_id         bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  subject_sha256  bytea  NOT NULL CHECK (octet_length(subject_sha256) = 32),  -- the artifact's blob, an image's manifest or index
  reason          text   NOT NULL CHECK (length(reason) BETWEEN 1 AND 1000),
  refused_reason  text   NOT NULL,                                            -- the gate's reason at the release (R-SIG-068)
  released_by     uuid   NULL REFERENCES principal (id) ON DELETE SET NULL,
  released_at     timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, subject_sha256)
);
```

- **What it does:** it passes the artifact through that repository's gate until it is withdrawn, whatever its signatures say; a released index
  passes its platform manifests (R-SIG-063). No other repository's gate is affected: a virtual repository's gate and its member's need a
  release each. It survives the removal of the artifact's items: the same bytes stored again in the repository are released.
- **For what:** an artifact the gate refuses, whatever the reason, `blocked` and `invalid` included (a block names a signer, not an artifact
  signed before the key was taken); one that passes cannot be released (409 `nothing_to_release`).
- **Who:** the holders of `vulnerabilities:triage` (`admin`, `security-admin`, `auditor`) together with `read` on the repository or
  `content:metadata-read`, the triage rule of [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-013. A project's Owner does not:
  a release weakens the gate (R-SIG-061).
- **Who released it and why** is told to an internal caller at the main installation's own door; every other caller reads null
  ([Q-MAL-179](malware-scanning.md#q-mal-179--who-released-a-file-and-why-is-told-to-an-internal-caller-only)).
- **Where:** the security dashboard's view of signatures, at a refused download, and the banner of a refused version for the holder of
  these rights (R-SIG-074): a `security-admin` has no dashboard and triages on the projects' screens
  ([api-and-ui.md](api-and-ui.md) R-UI-158).
- **A block of its signer** withdraws no release by itself: the block's impact lists the released artifacts apart and its dialog offers to
  withdraw them in the same act (R-SIG-071, [Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)).
- **What an open request's examination stored** is released by who decides the remote's requests; to any other triager the artifact answers
  `404` until the decision ([Q-MAL-178](malware-scanning.md#q-mal-178--what-shows-a-stored-file-through-malwares-scope-withholds-what-an-examination-keeps)).
  What a remote stored of a globally claimed name is released by who manages the remote ([Q-MAL-26850](malware-scanning.md#q-mal-26850--what-shows-a-stored-file-through-malwares-scope-leaves-out-a-claimed-name-of-a-remote)).
- **Recorded:** `signature.release.granted`, not journaled (it widens); `signature.release.withdrawn`, journaled, which reaches the Bastions
  as a feed entry (R-SIG-075).

Built (package 2 of stage 3): the table (migration 00104), the store's `Release`, `Withdraw` and `Releases`
([store/releases.go](../../internal/signatures/store/releases.go)), the operations of R-SIG-073, and the gate's use of a release at the serve
point and in every judgement of the API (`Gate.Decide`, `Gate.Assess`). Where it deviates or adds: the gate is judged as if it were on, with
the stored anchors, so a release can be granted before the gate is switched on
([Q-SIG-196](#q-sig-196--a-release-is-judged-as-the-gate-switched-on-with-the-stored-anchors)); a pending artifact can be released, with the
reason `pending` ([Q-SIG-197](#q-sig-197--a-pending-artifact-can-be-released)); the repository must hold a stored file with the digest that
the caller reads (through a virtual repository: whose path the caller may read through it), else 404, and the gate is judged on each such
file as the caller's pull judges it ([Q-SIG-198](#q-sig-198--a-release-names-a-stored-file-of-the-repository),
[Q-SIG-503](#q-sig-503--a-release-judges-the-stored-files-of-the-artifact-that-the-caller-reads)); the second half of the permission (`read`
or `content:metadata-read`; of a virtual repository, its `read` as its listing decides it) answers 404 without it, as for a repository that
does not exist. A release is kept by the purge of a retired
well-known repository ([Q-SIG-201](#q-sig-201--the-purge-of-a-retired-repository-keeps-its-releases)); a later block of the signer withdraws it only where the block's author chooses so ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)).
A release names its artifact as its pages do: the path of a stored file that holds its bytes and that the caller reads, an image's tag where
one points at it, with the package and version its format gives that path ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself),
[Q-SIG-505](#q-sig-505--a-list-of-releases-names-a-release-by-a-file-the-caller-reads-and-leaves-out-the-others)).

Acceptance criteria:

- Unit (`internal/signatures/gate`, milliseconds): a release passes in its repository alone, at the download and in the API's judgement, a
  blocked signer's artifact too; a released index passes its platform manifest; a passing download reads no release
  (`TestR_SIG_070_AReleasePassesInItsRepositoryAlone`).
- Integration (area `signatures`, `TestR_SIG_070_…`, about 2 s): an auditor releases an unsigned file of `files-internal` (201); it is served
  there and refused in a second gated repository that holds the same bytes; an Owner's release answers 403; the withdrawal refuses it again
  and records the journaled event; a release of a passing file answers 409.

### R-SIG-071 · A change of anchors, blocks or the switch, and what an administrator sees before saving it
Priority: **P1** · Covers: quader-only

- **What a change does in a gated repository:** a narrowing (an anchor removed, switched off or its material narrowed, a block, project
  anchors switched off) refuses at once what only it let pass (R-SIG-066); a widening (an anchor added or switched on, a block lifted, the
  switch turned on) passes after the trust job (R-SIG-012); a signature that arrives later passes its artifact from its check on, since no
  refusal is cached (`no-store`).
- **The impact before saving** ([Q-SIG-90](#q-sig-90--a-preview-before-switching-on-and-an-impact-before-a-narrowing-both-bounded)).
  `POST /api/v1/signatures/impact` with the change, one of `{"anchor": <id>, "change": "remove" | "disable" | "narrow"}`,
  `{"block": {"kind", "value"}}` and `{"projectAnchors": false}`, answers how many artifacts of repositories whose gate is on would stop
  passing: `{"artifacts", "repositories", "complete", "byRepository": [{"repository", "artifacts"}], "released", "releasedCount"}`, at most
  20 repositories, the most first. It reads the trust rows the change subtracts from (R-SIG-066), through the new index
  `signature_trust_anchors` on `anchor_ids` and stage 1's `signatures_keys`, their signatures' attachments in gated repositories, and whether
  another counting signature still passes each artifact. An artifact a release passes is not counted: `released` lists it (R-SIG-073's
  release, at most 1,000, in the repositories the caller reads) and `releasedCount` counts it, whether it passed before or was released
  while its signer was unknown ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)); at most `signatures.gate.preview_limit` rows (default 100,000), else `complete: false`, and the counts are then lower
  bounds. A change of material counts as a removal, an upper bound, said so in the answer (`"bound": "upper"`). Permission: the change's own
  (`security-settings:write` for the installation's anchors, blocks and the switch; the project's Owner for its own anchors).
- **The screens** ask with it before such a change is saved (R-SIG-074): "This change makes 132 artifacts in 3 repositories that serve only
  verified artifacts refused: web/docker-local (120), …". Nothing is asked when the answer is 0. A block's dialog lists the released
  artifacts too, with **Withdraw these releases**, not chosen.
- Stage 1's table gains `CREATE INDEX signature_trust_anchors ON signature_trust USING gin (anchor_ids);`.

Built (package 2 of stage 3): `POST /api/v1/signatures/impact` and `Gate.Impact` ([gate/impact.go](../../internal/signatures/gate/impact.go)):
the gate's own decision of each candidate artifact under the snapshot of anchors and blocks of now and under the snapshot the change would
make, so the count subtracts exactly as the gate does (R-SIG-066)
([Q-SIG-202](#q-sig-202--the-impact-is-the-gates-decision-under-two-snapshots-counted-per-signed-artifact-and-repository)); the index replaces
00098's partial one (migration 00104). Where it deviates or adds: the answer carries `bound: "exact" | "upper"` always; it counts an artifact
by its signed subject in each gated repository whose view attaches it (an index once, not its platform manifests, and a virtual repository
again beside its member); a block of a key, fingerprint or serial reads the signatures that carry one of the value's spellings
(`signatures_keys`), a block of an identity reads at most `preview_limit` signatures that carry an identity and matches the pattern itself ([H-1225](../security/artifact-signatures.md#h-1225--the-impact-of-a-block-of-an-identity-is-a-lower-bound-beyond-the-preview-limit)); a
switched-off anchor or project anchors switched off count from the anchors in force. The permission: the operation admits a holder of
`security-settings:write` or an Owner of some project, and the handler asks the change's own right (a project anchor's Owner, else
`security-settings:write`).

Acceptance criteria:

- Unit (`internal/signatures/gate`, milliseconds): removal, block, narrowing (an upper bound), project anchors off and the limit; a released
  artifact listed apart, one released while its signer was unknown too (`TestR_SIG_071_TheImpactCountsWhatStopsPassing`).
- Integration (area `signatures`, in `TestR_SIG_070_…`, about 1 s): with the gate on `files-internal` and on a second generic repository, the
  impact of removing the release key's anchor counts its two signed files; a file also signed by a second key (the private CA in the first
  plan) and a released file are not counted; a block of the key's fingerprint counts the same two. About 2 s more: a block lists the
  released files of its signer with their release; without the choice the release holds; with `withdrawReleases` the block withdraws it,
  journaled with the block as its cause; the installation's list of releases by reader, repository, signer and anchor.

### R-SIG-072 · The repository's preview before the gate is switched on
Priority: **P1** · Covers: quader-only

([Q-SIG-90](#q-sig-90--a-preview-before-switching-on-and-an-impact-before-a-narrowing-both-bounded)) What keeps a writer of the settings
from locking a team out.

- `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/preview?anchors=<ref>,<ref>` applies the gate switched on with the
  given anchors (the stored ones without the parameter; present and empty, any anchor;
  [Q-SIG-199](#q-sig-199--the-preview-always-judges-the-gate-switched-on-and-takes-only-the-anchors)) to the repository's stored items: the format's `Gate` in batches and the decision of
  R-SIG-062, without the wait. It answers `{"examined", "complete", "artifacts", "pass", "pending", "refused": {"missing", "untrusted",
  "notChosen", "invalid", "blocked", "notChecked"}, "examples": [{"path", "package", "version", "reason"}]}`, with at most 20 examples, the
  newest first. It reads at most `signatures.gate.preview_limit` items or for 10 s, else `complete: false`.
- **It is never looser than a pull:** of every class it counts and names only the stored items whose path the caller may read in the
  repository; a caller who reads none gets the answer with nothing examined, not a refusal, so a configurator without a read of the content
  still sees that the gate exists and what it would require
  ([Q-SIG-504](#q-sig-504--every-repositorys-preview-counts-only-what-the-caller-may-read)); the answer does not say whether the caller reads
  everything, and the screen says under every count that it counts only what the reader may read ([Q-SIG-506](#q-sig-506--the-preview-says-always-that-it-counts-only-what-the-reader-may-read)). A virtual repository previews its own gate over
  the items of its members whose path the caller may read through it, each judged over the members the caller reads that path in
  ([Q-SIG-502](#q-sig-502--the-preview-of-a-virtual-repository-reads-a-member-where-the-caller-pulls-through-it)); a remote its cache (what it
  has not stored, it does not know).
- What an open request's examination stored in the holding repository is neither counted nor named for a caller who does not decide its
  requests ([Q-MAL-178](malware-scanning.md#q-mal-178--what-shows-a-stored-file-through-malwares-scope-withholds-what-an-examination-keeps)),
  nor what a remote stored of a globally claimed name where the caller could not read it ([Q-MAL-26850](malware-scanning.md#q-mal-26850--what-shows-a-stored-file-through-malwares-scope-leaves-out-a-claimed-name-of-a-remote)).
- Permission: whoever may change the member: `repositories:read-config`, or the project's Owner.
- The section of R-SIG-074 asks before it saves a narrowing whose preview refuses anything, and shows the examples.

Built (package 2 of stage 3): `Gate.Preview` and `Gate.Assess` ([gate/preview.go](../../internal/signatures/gate/preview.go),
[gate/assess.go](../../internal/signatures/gate/assess.go)) in batches of 500 items, each batch one classification per holding repository
(the format's `Gate` for many items at once), one read of rows per 1,000 digests, one of fetch states for a remote of the view and one of
releases for what does not pass. Where it deviates or adds: the items are read in the order of the index of live paths, and the examples
are the newest refused artifacts among those read, by the item's id, not by a read in time order
([Q-SIG-200](#q-sig-200--the-preview-reads-in-the-order-of-the-live-paths-and-keeps-the-newest-refused-as-examples)); a release passes in
the preview as at the download; a Debian repository and a system repository of `upstream` answer `422 not_applicable`, the signatures off
`409 signatures_not_enabled`; `examples` name the holding repository (a member, for a virtual one). A preview of a remote's fetch state is
tested at the unit tier, as the download's (Q-SIG-141): the revisit Q-SIG-141 names is not taken, because it needs a Sigstore or a CA of the
test in the integration area. The caller's read is one question for every class (`PreviewRequest.Through`, `gateReader.through`): a
virtual repository's preview for a caller with a path grant on a member or on the virtual repository itself and for one its gate refuses
([Q-SIG-509](#q-sig-509--a-virtual-repositorys-preview-reads-no-member-for-a-caller-its-gate-refuses)), and a local repository's for one
with a path grant and for one without a read, are held against the pull by R-SIG-065's integration case (Q-SIG-502, Q-SIG-504);
`examined` counts the items the caller reads, and the limit bounds the items read.

Acceptance criteria:

- Unit (`internal/signatures/gate`, milliseconds): batches, chosen anchors, a signature file that passes as it is, examples newest first, the
  limit, a virtual repository read in part: only the items the caller reads, each over the members it reads their path in, a local
  repository read in part and not at all, and an item its holder keeps from the caller (`TestR_SIG_072_ThePreviewJudgesTheStoredItemsInBatches`).
- Integration (area `signatures`, in `TestR_SIG_070_…`, about 1 s): the preview of `files-internal` with files signed by the release key, one
  also by a second key, a released one and an unsigned one answers 3 passing and 1 `missing` with any anchor, and 2 passing, 1 `notChosen`
  and 1 `missing` with only the second key's anchor chosen.

### R-SIG-073 · The API of stage 3
Priority: **P1** · Covers: quader-only

In `api/openapi.yaml` under the tag `signatures`:

| Method | Path | What | Permission |
|---|---|---|---|
| GET | `/api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/preview?anchors=` | R-SIG-072 | `repositories:read-config`, or the project's Owner |
| POST | `/api/v1/signatures/impact` | R-SIG-071 | the change's own |
| GET | `/api/v1/signatures/refusals` | The downloads a gate refused in the last `signatures.gate.refusals_retention`, one row per repository and artifact: the repository, the path, the package and version, the digest, the reason, the first and the last refusal, the count, and the release if one was granted since; filters `repository`, `reason`; cursor paging (R-API-010) | `content:metadata-read`; a caller with `read` on some repositories sees those |
| GET, POST | `/api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases` | The releases of the repository; a release `{"sha256", "reason"}`, `201`, `409 nothing_to_release`, `409 already_released` | read: as the refusals; write: R-SIG-070 |
| DELETE | `/api/v1/projects/{projectKey}/repositories/{repoKey}/signatures/releases/{sha256}` | Withdraws a release; `204` | R-SIG-070 |
| GET | `/api/v1/signatures/releases` | Every repository's releases, newest first: filters `repository`, a signer (`signerKind` with `signer`, `signerIssuer`) or `anchor`; cursor paging ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)) | as the refusals |

- **The filter `repository`** of the refusals and of the releases answers a repository the caller does not read and a name no repository has
  with the same empty page ([Q-API-630](api-and-ui.md#q-api-630--a-filter-by-a-repository-no-one-has-is-the-empty-page-of-a-hidden-one)).
- **The refused downloads and the releases** leave out a file an open request's examination stored, for a caller who does not decide the
  remote's requests ([Q-MAL-178](malware-scanning.md#q-mal-178--what-shows-a-stored-file-through-malwares-scope-withholds-what-an-examination-keeps)),
  and a claimed name of a remote for a caller who does not manage it ([Q-MAL-26850](malware-scanning.md#q-mal-26850--what-shows-a-stored-file-through-malwares-scope-leaves-out-a-claimed-name-of-a-remote)).
- **`releasedBy` and `reason`** of a release, in the lists and at a refused download, are null for a caller who is not internal or asks
  through a Bastion ([Q-MAL-179](malware-scanning.md#q-mal-179--who-released-a-file-and-why-is-told-to-an-internal-caller-only)).
- **A release** names its artifact: `format`, and `path`, `package` and `version` of a stored file that holds its bytes and whose path the
  caller may read in the repository ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)).
  Every list of releases (the repository's, the installation's, the impact's `released`) leaves out a release the caller reads no such file
  of; one no stored file holds any more is listed with them null to a caller who reads the repository in full ([Q-SIG-505](#q-sig-505--a-list-of-releases-names-a-release-by-a-file-the-caller-reads-and-leaves-out-the-others)). **A block** (`POST /api/v1/signatures/blocks`, R-SIG-020) takes `withdrawReleases: [{"repository", "sha256"}]`, the
  releases withdrawn in its transaction, each with R-SIG-070's right.

- **The refused downloads** are rows of a table the gate writes, with the deduplication of its audit event (R-SIG-075), so the dashboard reads
  no audit log:

  ```sql
  CREATE TABLE signature_refusals (
    repo_id        bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    subject_sha256 bytea  NOT NULL CHECK (octet_length(subject_sha256) = 32),
    path           text   NOT NULL CHECK (length(path) <= 2048),
    reason         text   NOT NULL,
    first_at       timestamptz NOT NULL DEFAULT now(),
    last_at        timestamptz NOT NULL DEFAULT now(),
    count          bigint NOT NULL DEFAULT 1,
    PRIMARY KEY (repo_id, subject_sha256)
  );
  ```

  A pending answer writes none. The discovery step of the job `signature-verify` removes the rows whose `last_at` is older than the
  retention.
- **The member `signatures`** of a stored file and of a version (R-SIG-034) gains `refused` (the gate that applies refuses it now in the
  addressed repository, with the settings and anchors as they are) and `refusedReason` (a reason of R-SIG-068, or `pending`), absent while no
  gate applies; the version list carries them per version.
- **The signatures answer** of a version and of a file (R-SIG-034) gains per repository `gate`: `{"onlyVerified", "anchors": [{"ref",
  "title", "kind", "scope", "removed"}], "decision": "pass" | "refused" | "pending", "reason", "passedBy": {"signature"} | {"release"}}`.
  `anchors` is empty for any anchor and `null` for a caller who neither manages the repository nor reads its configuration; the decision and
  its reason are every reader's ([Q-SIG-2080](#q-sig-2080--the-accepted-anchors-are-told-to-who-reads-the-repositorys-configuration-and-an-anchors-count-to-who-reads-the-installations-settings)).
  A version's answer of an image index adds `platforms`: per platform, in the index's order, `{"platform", "digest", "decision", "reason",
  "passedBy"}`, what the gate decides of a pull of that platform's manifest by its digest (R-SIG-063); `not_stored` for one no holder stores
  ([Q-SIG-226](#q-sig-226--an-images-platforms-are-said-to-pass-through-their-index-where-the-answer-decides-it)).
- **The repository document** carries the member of R-SIG-061, validated as the other members (R-REPO-004).

Built (package 2 of stage 3): the six operations in `api/openapi.yaml` (`previewRepositorySignatureGate`, `countSignatureImpact`,
`listSignatureRefusals`, `listSignatureReleases`, `createSignatureRelease`, `deleteSignatureRelease`; the seventh, `listAllSignatureReleases`,
[signatures_gate_releases.go](../../internal/api/v1/signatures_gate_releases.go), with [Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself);
[signatures_gate.go](../../internal/api/v1/signatures_gate.go), [signatures_gate_lists.go](../../internal/api/v1/signatures_gate_lists.go)) and
the members ([signatures_gate_members.go](../../internal/api/v1/signatures_gate_members.go)). Where it deviates or adds: each member is what
the repository's own gate decides now, a virtual repository's over the files of the members that hold the version for the caller, with the
attachments of every member the caller reads them through ([Q-SIG-500](#q-sig-500--a-virtual-repository-reads-the-attachments-of-every-member-the-caller-reads)); a member's own gate is in
its own entry ([Q-SIG-203](#q-sig-203--the-members-refused-and-gate-are-each-repositorys-own-gate)); a version is refused when one of its
artifacts is, pending when one is, and in the version list when the gate of one repository that holds it for the caller refuses it there
([Q-SIG-203](#q-sig-203--the-members-refused-and-gate-are-each-repositorys-own-gate)). A virtual repository's `refused` therefore does not
include its holder's gate, nor the version list a virtual repository's own; a download through it meets both (R-SIG-065). `refusedReason` is
absent, not null, while the artifact passes; `gate` is absent while the repository's gate is off, so `onlyVerified` reads true where it is
present; `passedBy` is `{"kind": "signature" | "release", "signature": <id> | null}`
([Q-SIG-204](#q-sig-204--passedby-names-its-kind-and-the-signatures-id)); the refusals' list sorts by the last refusal, newest first, with
the cursor (last refusal, repository, digest); the releases' list answers at most 1,000, newest first, without paging. The refused
downloads' release names the reason, the releaser and the time. The platforms of an index are judged in the same assessment as the version's
files, each at the manifest's path in the first holder that stores it, and decide nothing of the version's own decision
([signatures_gate_platforms.go](../../internal/api/v1/signatures_gate_platforms.go)).

Acceptance criteria:

- Unit (`internal/api/v1`, milliseconds, no document): the impact request's one change, the preview's parameter, a version's summary, an
  index's platforms in order with their decisions and `not_stored`, judged after the version's files at the OCI format's manifest path
  (`TestR_SIG_071_TheImpactRequestNamesOneChange`, `TestR_SIG_073_AVersionIsRefusedWhenOneArtifactIs`,
  `TestR_SIG_073_AnImageIndexsPlatformsAreDecidedApart`).
- Integration (area `signatures`, in `TestR_SIG_070_…`, about 2 s): the operations of the table for an administrator, an auditor, a
  `security-admin` without read (404), the Owner of `web` (403 at a release and an installation anchor's impact), a caller without a grant and
  an anonymous caller (401); `GET …/items?path=` of a refused file carries `signatures.refused: true` and its reason, the file's signatures
  answer `gate`; a second refused download raises nothing but `last_at` and `count`. An unsigned index of two platforms, one released: the
  version's `gate` is refused and its `platforms` pass the released one and refuse the other as `missing`; a reader's pull of the tag is
  refused, of the released platform by its digest served (in the same test, 4.3 s measured under the load of a render run, as long as the
  neighbouring image subtest; manifests of a few hundred bytes).

### R-SIG-074 · The screens of stage 3
Priority: **P1** · Covers: quader-only

Simple by default ([CLAUDE.md](../../CLAUDE.md#product-simple-by-default-details-on-demand)): nothing of the gate is in a creation flow or
in the main view of a repository; a plain user sees why a download is refused where the file is.

- **The repository's settings page** ([api-and-ui.md](api-and-ui.md) R-UI-087): the closed section **Signatures** (R-SIG-040) holds, before
  `fetch`, the checkbox **Only artifacts with a verified signature can be downloaded from this repository**, unchecked by default, with its
  help behind the sign after its label ([api-and-ui.md](api-and-ui.md) R-UI-267, [Q-UI-1628](api-and-ui.md#q-ui-1628--the-help-sign-on-every-settings-page-and-no-info-icon-beside-a-status)): "Artifacts without a
  signature that a trust anchor of this repository knows are refused. A signature says who signed an artifact, not that it is safe."
  Checked, it shows **Accepted trust anchors** with two choices: **Any trust anchor of this repository** (the default),
  with "This includes the public Sigstore, where anyone can sign. Choose anchors to accept only your own signers.", and **These trust
  anchors**, a list of the scope's anchors with title, kind, scope and fingerprint to tick, a removed or switched-off one shown as **Trust anchor not in use (removed or switched off)**
  in red. Under them the stored setting's state when the section opens: "<n> of <m> artifacts pass. <k> are refused." (R-SIG-072), with a
  link to the refused downloads on the page Signatures under Security audit for its readers, and under it, always, "It counts only the
  artifacts you may read." ([Q-SIG-506](#q-sig-506--the-preview-says-always-that-it-counts-only-what-the-reader-may-read)).
  - On a virtual repository its help adds "Applies to everything this repository serves from its members."; on a remote with `fetch` off,
    the visible line under **Fetch the upstream's signatures** "Signatures of images are not fetched: an image whose signature no client
    pulled is refused." The fetch's own help: "Quader asks the upstream in the background for the signatures of what this repository
    stores, at most 600 requests an hour. Switch it off for an upstream with tight rate limits, such as Docker Hub without an account."
  - On a Debian repository the section says "apt checks the signature of this repository's index, not of a package. This setting is not
    available for Debian repositories." and offers nothing.
  - For a writer who may not weaken it (an Owner), a gate that is on is shown checked and read-only with its anchors, and "Only an
    administrator or someone who triages security findings can loosen this."; a narrowing stays open to it.
  - While `signatures.enabled` is false: "Signature checks are switched off in this installation. This setting does not apply."
  - Saving a narrowing whose preview refuses anything asks first: "<n> of <m> artifacts in this repository have no verified signature that
    this setting accepts and will be refused. <k> are still being checked." with up to 20 examples.
- **At a version, a file and an image** (R-SIG-035): the badge stays as it is; the version's page shows a banner when an artifact of it is
  refused by a gate in a repository the reader may read: "Downloads are refused in `<project>/<repo>`: it serves only artifacts with a
  verified signature, and `<file>` <the reason's sentence>.", with **Release for this repository** for the holder of R-SIG-070's rights,
  the dialog of the dashboard, and, before it, **Add signature** where the reason is `missing`, a local repository holds the artifact, its
  format takes a detached signature posted to the version (Ansible Galaxy's, R-SIG-031) and the reader may `deploy` the package there: a
  dialog of one signature file, whose answer the page reads again, live while the new signature is checked ([formats/ansible.md](formats/ansible.md)
  Q-ANS-145). The gate's block of a local or a virtual repository in the tab **Signatures** offers it under a refused artifact as well; a
  virtual repository's post goes to its deployment target. The fact **Signature** of the Files tab and of the file's page says "Refused
  here" with the reason, and a refused file offers no **Download**, as a file the malware gate refuses
  ([api-and-ui.md](api-and-ui.md) Q-UI-882's form). An image lists its platforms with their decision; a platform that passes on its index
  says "Signed through its image index". The page of the tag's own file lists no platforms; each platform's manifest has a page with its
  decision (Q-SIG-226). Under a refused index each platform says **Passes** (its digest to copy behind its checksums button, R-UI-283),
  **Refused here** with its reason, **Not checked yet** or "Not fetched yet: decided when a client pulls it.", after "<n> of <m> platforms
  pass. A platform that passes is still served when a client pulls it by its digest."; ten, and **Show all N platforms** grows the list in
  place. A pending artifact shows nothing more than **Not checked yet**. The gate's block names the accepted trust anchors to who reads the
  repository's configuration (Q-SIG-2080); any other reader has the decision and its reason without that line.
- **Security dashboard › Signatures** (R-SIG-038) gains the list **Refused downloads** (`GET /api/v1/signatures/refusals`): repository,
  artifact, reason, last refusal, count; **Release for this repository** for the holder of R-SIG-070's rights, a dialog that names the one
  repository and the reason it refuses and asks for a reason; "No refused downloads." when empty. A closed section **Releases** lists every
  release of the repositories the reader reads (artifact, repository, the release's reason and the gate's reason then, who, when; for a
  reader who is not told the first, the gate's reason alone under **Refused for**, [Q-MAL-179](malware-scanning.md#q-mal-179--who-released-a-file-and-why-is-told-to-an-internal-caller-only)), filtered
  by the view's repository and by a signer, with **Withdraw release**, which asks first ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)).
- **Admin area › Settings › Signatures** (R-SIG-036) and a project's **Trust anchors** (R-SIG-037): removing or switching off an anchor,
  narrowing its material, blocking a signer and switching project anchors off ask with the impact of R-SIG-071 when it is not 0. Blocking a
  signer also lists the artifacts of the signer that releases keep serving, five and a link to the rest, with **Withdraw these releases**,
  not chosen ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)).
- **The client setup dialog** of a gated repository ([api-and-ui.md](api-and-ui.md) R-API-030) says above the snippets "This repository serves
  only artifacts with a verified signature." and, for a reader of the full document, names the accepted anchors' titles; a reader of the
  reduced view of R-REPO-010 reads the sentence from its `signatureGate`, without the anchors (Q-SIG-228).
- The screens are rendered and looked at before they land (rule 11 of the plan): both schemes, wide and narrow; the section off, on with any
  anchor, on with three chosen anchors and a removed one, read-only for an Owner, on a Debian repository; the confirmation with a preview of
  thousands; a refused version, an image whose index passes and a platform that passes through it; the dashboard's lists empty and with long
  paths; an anchor's removal with its impact.

Built (package 3 of stage 3): the section ([repository-signatures.ts](../../web/src/app/features/repositories/repository-signatures.ts), the order
of R-SIG-061 in [signature-gate-order.ts](../../web/src/app/features/repositories/signature-gate-order.ts)) on every repository but a system
one, the fetch of a remote after the gate in the same section and one save; the gate's block above the signatures of a version's tab and a
file's section ([signature-gate.ts](../../web/src/app/views/signatures/signature-gate.ts)); the banner, "Refused here" and no **Download** at a
version and a file; **Release for this repository** and **Withdraw release** with their dialog and question
([gate-release-dialog.ts](../../web/src/app/shared/signatures/gate-release-dialog.ts), [gate-releases.ts](../../web/src/app/shared/signatures/gate-releases.ts));
the refused downloads and the releases in the dashboard's view ([signature-refusals.ts](../../web/src/app/features/vulnerabilities/signature-refusals.ts));
the impact before a removal, a switch-off, a block and project anchors switched off; the line of the client setup; **Add signature** and its
dialog ([signature-add-act.ts](../../web/src/app/features/packages/signature-add-act.ts), [signature-add-dialog.ts](../../web/src/app/features/packages/signature-add-dialog.ts)); the words of each reason in
one place ([gate-words.ts](../../web/src/app/views/signatures/gate-words.ts)). Where it deviates or adds: the section learns that the checks
are off from the preview's `409 signatures_not_enabled` and reads the preview whenever it opens, so a gate that is off shows what switching it
on would refuse ([Q-SIG-223](#q-sig-223--the-section-reads-the-preview-when-it-opens-and-learns-from-it-that-the-checks-are-off)); an Owner's
controls open exactly the narrowings ([Q-SIG-224](#q-sig-224--a-writer-who-may-not-weaken-gets-the-narrowings-as-controls-and-the-rest-read-only));
the anchors offered come from the project's list and, for `settings:read`, the installation's own
([Q-SIG-225](#q-sig-225--the-anchors-offered-are-the-projects-list-and-for-settingsread-the-installations-own));
an image index that passes on its own signature lists its platforms as signed through it, a refused one each platform with the decision of
the answer's `platforms`
([Q-SIG-226](#q-sig-226--an-images-platforms-are-said-to-pass-through-their-index-where-the-answer-decides-it));
the section **Releases** lists every repository's releases ([signature-releases.ts](../../web/src/app/features/vulnerabilities/signature-releases.ts),
[Q-SIG-227](#q-sig-227--the-section-releases-lists-one-repositorys-releases) as [Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself) amends it); a block lists its signer's releases
([block-dialog.ts](../../web/src/app/shared/signatures/block-dialog.ts));
the client setup's line comes from the full repository document ([Q-SIG-228](#q-sig-228--the-client-setups-line-is-read-from-the-full-repository-document));
the gate's decision is a block of its own per repository ([Q-SIG-229](#q-sig-229--the-gates-decision-is-a-block-above-the-signatures-and-the-banner-names-the-version));
a block's impact is a second step inside its dialog ([Q-SIG-230](#q-sig-230--the-impact-of-a-block-is-a-step-of-its-dialog-and-an-impact-that-cannot-be-read-asks-nothing-more));
narrowing an anchor's material has no screen to ask on ([Q-SIG-231](#q-sig-231--no-screen-narrows-an-anchors-material-so-none-asks-its-impact));
the dashboard's two lists share the repository filter ([Q-SIG-232](#q-sig-232--the-dashboards-view-shares-its-repository-filter-and-lists-the-refused-downloads-first)).
Rendered on 2026-11-22 (`repository-settings-signature-gate`, `setup-signature-gate`, `package-version-signature-refused`,
`package-version-signature-gate-oci`, `files-signature-refused`, `security-signature-refusals`, the states `impact` and `block-impact` of
`admin-settings-signatures`, and the Debian section in `repository-settings-deb`): the gate off is the profile's real answer, every other
state its answers changed in the browser, since the profile gates no repository. Rendered on 2026-12-02 for [Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself): `block-impact` with two
released artifacts and `block-impact-no-releases` of `admin-settings-signatures`, `releases` and `releases-signer` of
`security-signature-refusals`, in English and German. Rendered on 2026-12-03 for the platforms of a refused index:
`package-version-signature-gate-oci-refused`, in English and German.

Acceptance criteria:

- Web unit (Vitest, under a second): the section's states (off, any, chosen with a removed anchor, read-only for an Owner, Debian, checks
  switched off); the confirmation shows the preview's numbers; the banner for a refused file and none for a pending one; **Release for this
  repository** only for its holders. Built: [repository-signature-gate.spec.ts](../../web/src/app/features/repositories/repository-signature-gate.spec.ts)
  (thirteen cases, about 0.5 s, the dashboard's list of releases among them), and the impact of a removal and the block's released
  artifacts with their choice in [signature-settings.spec.ts](../../web/src/app/features/settings/signature-settings.spec.ts); **Add
  signature** only for a deployer, only for a missing signature and only for Ansible Galaxy, its dialog sending the file and the page reading
  the gate again, in [signature-add-act.spec.ts](../../web/src/app/features/packages/signature-add-act.spec.ts) (five cases, about 0.4 s,
  a signature of a few hundred bytes).
- Web unit (Vitest, about 0.2 s): a refused index of two platforms (one passing, one refused) and of three (a release, one not checked, one
  never fetched), the count without the sentence when none passes, ten of fourteen with **Show all 14 platforms**, and a passing index
  that lists no decisions ([signature-gate.spec.ts](../../web/src/app/views/signatures/signature-gate.spec.ts), five cases).

### R-SIG-075 · Audit events, metrics, alerts and the Bastion's feed of stage 3
Priority: **P1** · Covers: quader-only

**Audit events** ([operations-and-observability.md](operations-and-observability.md) R-OPS-016):

| Event | Mode | Journal | Recorded when | Key fields in `details` |
|---|---|---|---|---|
| `signature.download_refused` | A | — | a gate refused a download, at most once a minute per repository, path and client address on each replica | `repository`, `path`, `sha256`, `reason` |
| `signature.download_by_writer` | A | — | a gate served a download without an accepted signature only because the caller may write to the repository (R-SIG-064, Q-SIG-211); outcome `warning`, at most once a minute per repository, path, caller and client address on each replica (Q-SIG-240) | `repository`, `path`, `artifact`, `sha256`, `reason` |
| `signature.release.granted` | T | — | R-SIG-070 | `repository`, `sha256`, `refusedReason`, `reason` |
| `signature.release.withdrawn` | T | yes | R-SIG-070 | `repository`, `sha256`, `reason`; `cause` (`signature.signer.blocked`) and `block` (its ID) when a block withdrew it ([Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)) |

The setting is recorded as every repository setting: `repository.updated`, with `block: lifted` for a weakening, and `repository.narrowed`
(R-SIG-061).

**Metrics** ([operations-and-observability.md](operations-and-observability.md) R-OPS-008), of the roles that serve downloads:

| Metric | Type | Labels |
|---|---|---|
| `quader_signatures_downloads_refused_total` | counter | `reason` (R-SIG-068) |
| `quader_signatures_downloads_by_writer_total` | counter | `reason` (R-SIG-068, and `pending`): what a reader would have been answered; each served download that passed only for the writer, a `HEAD` not (Q-SIG-422) |
| `quader_signatures_download_wait_seconds` | histogram | `outcome`: `served`, `refused`, `pending` |

**Alerts** (rendered with the chart's rules, [ha-and-helm.md](ha-and-helm.md) R-HA-045), the one the gate needs beside stage 1's
(R-SIG-039), whose `QuaderSignatureInvalid` stays the alarm on an invalid signature. A refusal is the gate's work and alerts nothing; what
must alarm is that clients get `503` because the checks do not keep up:

| Alert | Expression | For | Severity |
|---|---|---|---|
| `QuaderSignatureGatePending` | `sum(increase(quader_signatures_download_wait_seconds_count{outcome="pending"}[15m])) > 0` | 15m | warning |

**The Bastion's feed** ([bastion.md](bastion.md) R-BAS-015;
[Q-SIG-94](#q-sig-94--the-bastion-learns-a-narrowing-as-content-entries-for-the-gated-repositories)): `signature.release.withdrawn` yields
`content` for its repository and its virtual repositories; stage 1's `signature.anchor.removed`, `signature.anchor.updated` that switched an
anchor off or took a fingerprint from it, `signature.settings.changed` with the journal flag, `signature.signer.blocked`, and
`signature.trust_root.updated` whose `narrowed` names a document (Q-SIG-8430), yield `content` for every repository whose gate is on when the feed is read, and their virtual repositories; a gate switched on is a `repository.narrowed`, which yields `content` already.

Built (package 1): `signature.download_refused` (asynchronous, deduplicated a minute per repository, path and client address; a pending
answer is recorded with the reason `pending` as the malware gate records its own,
[Q-SIG-137](#q-sig-137--a-pending-answer-is-recorded-and-counted-as-the-malware-gates)), the two metrics on every role that builds the
gate, the alert `QuaderSignatureGatePending` with its `promtool` test. Built (package 2): the two release events (`signature.release.granted`
in the grant's transaction, `signature.release.withdrawn` with its journal entry `{"repoId", "repository", "sha256"}`), and the Bastion's feed
([feed.go](../../internal/bastionmain/feed.go)): a withdrawal is `content` of its repository; `signature.anchor.removed` and
`signature.signer.blocked`, `signature.anchor.updated` that switched an anchor off or took a fingerprint from it, and
`signature.settings.changed` that switched project anchors off are `content` of every repository whose member `signatures.onlyVerified` is
true when the feed is read (`BastionGatedRepositories`), and of the virtual repositories above them; with no gated repository the entry is
dropped. The feed reads the audit event, whose details say whether an update narrowed; details that do not read are read as a narrowing.
Built (the owner's trace of 2026-11-22, Q-SIG-211): `signature.download_by_writer` and `quader_signatures_downloads_by_writer_total`, written
by `Gate.WriterRead` ([gate.go](../../internal/signatures/gate/gate.go)) through the same asynchronous buffer as the refusal's event.

Acceptance criteria:

- Unit (`internal/audit`, under a second): the four events are in the registry with their schemas and journal flags; the Bastion's
  classification test (`TestR_BAS_015_EveryJournaledEventIsClassified`) classifies the journaled ones; the feed's mapping of each
  (`TestR_SIG_075_TheGatesNarrowingsAreContentEntries`, `internal/bastionmain`, milliseconds).
- Chart test (`test/chart`, about 0.1 s within `TestR_HA_045_PrometheusRule`): the alert renders and `promtool` checks it.

### R-SIG-076 · Configuration, backups, restores and replicas of stage 3
Priority: **P1** · Covers: quader-only

```yaml
signatures:
  gate:
    download_wait: 25s              # default; 0s to 60s, from the request's arrival (R-SIG-067)
    max_waiting: 512                # default; waits per replica
    preview_limit: 100000           # default; rows or items one preview or impact reads (R-SIG-071, R-SIG-072)
    refusals_retention: 720h        # default; how long a refused download stays listed (R-SIG-073)
```

- **Validation** at start, with the key named: `download_wait` from 0 s to 60 s; `max_waiting` from 1 to 65,536; `preview_limit` from 1,000
  to 10,000,000; `refusals_retention` from 1 h to 8,760 h. No chart value is needed: the keys take their defaults from the configuration, and
  the chart's rules render the alert.
- **Backups** ([backup-and-restore.md](backup-and-restore.md) R-BAK-004): `signature_releases` is `data`; `signature_fetches` (registered by stage 1)
  and `signature_refusals` are `transient` (a fetch is asked again, a refusal is a recent fact); the repository member travels with the
  document; the two columns of R-SIG-066 travel with their tables.
- **Restores:** the journal re-applies a withdrawn release and a narrowing of the member (R-SIG-061); a release granted after the restore
  point is lost, which narrows.
- **Replicas:** the setting reaches every replica through the change area of the repositories' settings, anchors and blocks through
  `signature_anchors`, within R-ARCH-018's bound; a waiting download on any replica learns a decision through the signal area
  `signature_verdict`, or by reading again once a second without Valkey. The jobs and the fetch run once in the installation, as in stage 1.
- **What it costs:** no Deployment, image, module or chart value more; per gated download a join of the item's signatures and their trust
  rows into its statement and, for OCI and a covered item, one statement more; a row of `signature_refusals` per refused artifact and
  repository for 30 days; stage 1's row of `signature_fetches` per queued remote target (some 150 bytes) is not this stage's.

Built (package 1): `config.Signatures.Gate` with its validation; `signature_refusals` registered `transient` and written by the gate
([Q-SIG-142](#q-sig-142--every-refusal-is-written-to-the-list-of-refused-downloads)), removed by the job's discovery step after the
retention; the member travels with the document and its part with the journal. Built (package 2): `signature_releases` registered `data`
and replayed from `signature.release.withdrawn` (`replayReleaseWithdrawn`, by the repository's id); `preview_limit` bounds the preview's items
and the impact's candidates. Integration (area `backup`, within `TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore`): a withdrawn release
is withdrawn again in a restored database.

Acceptance criteria:

- Unit (`internal/config`, under a second): the defaults; each refusal of the validation, with the key named.

### R-SIG-077 · Mirrors, the Bastion, stage 2, metadata documents, and what stage 3 does not do
Priority: **P1** · Covers: quader-only

- **Mirrors:** a pass fetches the signatures of each kept top-level manifest (R-SIG-025) and writes the fetch's state completed, so the first
  pull of mirrored content through a gated repository is decided without a wait. The gate does not refuse a pass: the pass stores, the gate
  judges downloads.
- **The Bastion** has no gate of its own, as for the malware gate (R-MAL-018): it serves every format, OCI and Debian included
  ([bastion.md](bastion.md#every-format) R-BAS-050 to R-BAS-060), caches only what the main installation served it, which passed the gate
  there, and learns a narrowing at its next feed read, as the `content` entries of [bastion.md](bastion.md) R-BAS-015 (R-SIG-075). A
  signature that reaches its end date is no event and yields no entry
  ([H-5175](../security/artifact-signatures.md#h-5175--a-bastion-serves-a-gated-artifact-for-up-to-ten-minutes-after-its-signatures-end-date)).
- **Stage 2:** the receipt attestation is made for a refused artifact as well, because it states what was received (R-SIG-053), and it
  carries no decision of the gate: the decision follows the anchors and changes with them, so a signed copy would contradict the screens
  after the next change, as the trust state would (Q-SIG-61). Quader issues no verification summary
  ([Q-SIG-92](#q-sig-92--no-verification-summary-of-the-gates-decision)). Quader's own signatures never pass (R-SIG-062); its attestation
  referrer is an attachment, which passes as every attachment does (R-SIG-063). npm's registry signature of a local version (built with
  stage 2's package 2) is out of the gate's rows three times over: its role is `registry`, its subject is the SHA-256 of the signed message
  and not the tarball's, and it carries `identity_id` (`Row.Issued`); the integration area `signing` shows the real row meet the gate: the
  tarball Quader signed is refused as `missing` in a gated local repository while its document keeps the signature
  (`TestR_SIG_050_QuaderSignsTheVersionsOfLocalNpmRepositories`, its subtest named R-SIG-062).
- **Metadata documents list what the gate refuses** ([Q-SIG-89](#q-sig-89--metadata-documents-list-what-the-gate-refuses)): npm's package
  document, NuGet's registration and version lists, Ansible's version lists and OCI's tags list name the versions a gate refuses, as they name
  the versions the vulnerability block refuses ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-015): a client that resolves a
  range takes the newest version and gets the refusal, not an older signed one
  ([H-1199](#h-1199--a-client-that-resolves-a-range-picks-a-version-the-gate-refuses)).
- **Not in stage 3:** an installation switch and a project default (Q-SIG-75); a gate at the upload (Q-SIG-79); a report mode (Q-SIG-91);
  Debian (Q-SIG-80); a gate per package or path pattern; demands on a signature beyond its anchors, such as a transparency-log entry or a
  provenance's builder and source (the catalog's BEYOND-020).

Acceptance criteria: none of its own; the requirements it names test their parts.

### R-SIG-078 · The tests of stage 3 and what they cost
Priority: **P1** · Covers: quader-only

Each behaviour once, at the cheapest tier that shows it ("Tests stay runnable" in [CLAUDE.md](../../CLAUDE.md)). The gate is the same for
every format: it is tested without a format's client, in the gate's package and against the stack with the clients of the tests; a format adds
its kit cases only. Signatures are made in process with the three ways of R-SIG-042.

| Tier | What | Run time | Data | Where |
|---|---|---|---|---|
| Unit | the setting's order and replay; the decision table; the subtraction of R-SIG-066; the wait (signal, reading again, bound from the arrival, slots, drain); the answers; one decision, one wait; the configuration; the events | under 2 s together (an estimate) | none: rows and snapshots built by the tests | `internal/signatures/gate`, `internal/formathost`, `internal/config`, `internal/audit` |
| Format contract kit | check 18's gate cases and check 17's two answers for every format | milliseconds per format | the fixtures' cases | `internal/formats/formattest` |
| Unit, OCI | the recognition of an attachment | milliseconds | manifests built by the test | `internal/formats/oci` |
| Integration | R-SIG-061, R-SIG-064 to R-SIG-067, R-SIG-070 to R-SIG-073 against the stack | about 22 s for nine tests of 2 to 4 s in the area `signatures` (estimates) | files of a kilobyte, npm tarballs and OCI images of a few hundred bytes | `test/integration/signatures` |
| Chart | the alert | about 0.1 s | rendered YAML | `test/chart` |
| Web unit | the section, the confirmation, the banner, the dashboard's actions | under a second | none | `web/` |
| End to end | none ([Q-SIG-95](#q-sig-95--no-end-to-end-case-one-measurement-by-hand)) | — | — | — |

What every leg gains: the unit run under 2 s; the kit milliseconds per format; the integration shard that runs `signatures` about 22 s; the
chart leg about 0.1 s; the web unit run under a second. No other leg gains anything, and no leg is new. With 25 formats: 25 times two kit
cases of milliseconds more, nothing else; no leg loads another format's client.

Measured for package 1 (2026-11-21): the gate's unit tests about 0.8 s (`internal/signatures/gate`), the setting's 0.3 s, the repository's
member 0.3 s, the kit's gate cases milliseconds per format; the integration area `signatures` gains two tests,
`TestR_SIG_061_TheGateIsARepositorySettingAnOwnerMayNarrow` and `TestR_SIG_064_TheGateAtTheServePointOfFiles` (R-SIG-064, R-SIG-066 to
R-SIG-068 as subtests; the second web replica and a worker stopped and started again), about 11 s together with files of a kilobyte.

Measured for package 2 (2026-11-21, on the shared development machine at a load of 6 to 15): the gate's three new unit tests milliseconds (the
package `internal/signatures/gate` stays under a second), the API's two pure tests milliseconds; the integration area `signatures` gains one
test, `TestR_SIG_070_ReleasesPreviewImpactAndTheAPI` (R-SIG-070 to R-SIG-073 as subtests, one web replica and a worker, two OpenPGP keys of
the test), 5.6 s with files of a kilobyte, inside the planned 8 s; the area `backup` gains a row and an entry within an existing test,
nothing measurable. The repair after the measurement with real clients (Q-SIG-211 to Q-SIG-214) adds one unit test of the gate and one per
format that names its artifacts (microseconds each), and one subtest of `TestR_SIG_070_…` that pushes an image of a few bytes and reads it as
the pusher and as a reader (under a second).

Measured for package 3 (2026-11-22, on the shared development machine): the gate's web unit cases about 0.4 s
(`repository-signature-gate.spec.ts`, eleven cases) and two cases of the impact in `signature-settings.spec.ts`, milliseconds; no other tier
gains anything. The renders of R-SIG-074 add 31 states, 186 pictures, to the job `ui-layout`: about 270 s of a browser, about 90 s at its three
workers.

Measured for the trace of a writer's read (Q-SIG-211, Q-SIG-240; 2026-11-22, in the unit job's mode with the race detector and atomic
coverage): `TestR_SIG_064_AWritersReadIsAuditedAndCounted` reports 0.00 s for its three subtests, fakes and no payload, and the registry's row in
`internal/audit` nothing measurable; no other tier gains anything.

What only a real client shows and is not tested: `docker pull` of a multi-platform image signed at its index through a gated repository, a
refused image's `denied:` line in Docker and Kubernetes, and `cosign verify` of a refused image, whose signatures stay fetchable.
**Measured once on 2026-11-21**, after package 1 landed, with Docker 29.9.3, a kind node v1.37.0, npm 11.20.0, the .NET SDK 10.0.403,
ansible-core 2.21.6, cosign 3.1.4, Notation 1.3.2 and curl 8.14.1 (the commands, the outputs and the exit codes are in
[developer/signatures.md](../developer/signatures.md#measured-with-real-clients)):

- **Verified:** Docker pulls a multi-platform image signed at its index only (cosign without `--recursive`): the platform manifest by digest
  passes on the index's signature. A refused image's signatures stay fetchable: `cosign verify` by digest passes, by tag it is refused,
  because the tag is the artifact. Docker prints `Error response from daemon: error from registry: <text>`, without `denied:`; the kubelet's
  event carries `unexpected status from HEAD request to …: 403 Forbidden` and then `denied: <text>`, and the pod stays in
  `ImagePullBackOff`. npm prints the text after `E403`, and after `E503` once it has retried twice (146 s); curl gets the problem documents
  with `reason`, `Cache-Control: no-store` and `Retry-After: 30`. A remote's first pull waits for the fetch and is served. Debian's
  repository refuses the member with a 422 and the reason `not_for_kind`.
- **Falsified:** `dotnet restore` and `ansible-galaxy` print the status and never the text (NuGet also with `-v detailed`, and after six
  503s it blames the feed); Docker's pending pull asks by `HEAD`, whose 503 has no body, and waits 50 s; NuGet retries at once, not after
  `Retry-After`. No client can sign an image in a gated repository: cosign and Notation read the manifest before they sign, and the gate
  refuses that read, so R-SIG-064's "OCI's signatures arrive after the push" does not hold while the gate is on. A NuGet package with an
  author's signature cannot pass (R-SIG-042's NuGet finding), nor an Ansible version whose signature was posted right after the publish. The
  text of `missing` says "it has no signature" for an npm package that carries npm's registry signature.

**Measured again on 2026-11-23** against the repairs of 2026-11-21 and Q-SIG-241, with the .NET SDK 10.0.403, ansible-core 2.21.6, Docker
29.9.3, Podman 5.8.9, cosign 3.1.4, Notation 1.3.2 and npm 11.20.0 ([developer/signatures.md](../developer/signatures.md#defects-found)):
every falsified line above holds no more but the pending image's, which no OCI client shows
(R-SIG-068). Q-SIG-241 adds one unit test of NuGet
(microseconds), two of Ansible Galaxy (milliseconds, the kit's documents and a collection of a few hundred bytes), one of the virtual engine
(milliseconds) and one subtest in `ansiblelocal` (under a second); the unit run gains under 0.1 s, the shard with `ansiblelocal` under a
second, no other leg anything, and with 25 formats nothing: a format whose client needs a document of its own adds one unit test.

Acceptance criteria: the coverage generator lists every requirement of stage 3 with a test of the tier this table names.

## A publisher's attestation held to its publisher

The owner's decision of 2026-12-12 at PyPI ([formats/pypi.md](formats/pypi.md) Q-PYPI-38, "(c) Store and verify"): a publisher's
attestation is kept, verified against the publisher's identity and shown as a publisher signature (R-SIG-009). By rules.md §5 it holds for
every format whose protocol names who publishes an artifact apart from the signature. Two do: PyPI's provenance object names its publisher
(PEP 740), and npm's registry holds a provenance to the package's `repository` [V-doc docs.npmjs.com, read 2026-12-12]. Until this section
a keyless signature of the public Sigstore read **Verified · public** whatever identity made it (`sigstore-public`'s pattern takes every
identity, R-SIG-017; [H-1194](../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed)).
Facts marked [V] were read at `e9a22848a` (2026-12-12).

```
upload (PyPI) or fill        format's detector                 integrity check: the worker, and the upload's wait (R-SIG-081)
attestation ───────────────▶ candidate + publisher statement ─▶ chain · signature · log entry · statement ↔ certificate (R-SIG-080)
                             PyPI: the bundle's publisher           │ differs → invalid, publisher_mismatch
                             npm: the version's repository          ▼ matches
                                                       trust step as before: sigstore-public → Verified · public
                                                       details: Published from GitHub · acme/tools · workflow release.yml
```

A format whose protocol names no publisher (OCI, generic files) keeps today's rule until the owner answers the question of
[pypi-plan.md](../projektplan/plans/pypi-plan.md#questions-for-the-owner).

### R-SIG-080 · A publisher statement holds a Sigstore attestation to its publisher
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-P4): the conversion and the statement's subject in
[pep740.go](../../internal/signatures/scheme/sigstore/pep740.go), the table of kinds in
[publisher.go](../../internal/signatures/scheme/sigstore/publisher.go), the step last in `checkIntegrity`; the column and the scheme by
migration 00248, the row's key by [Q-SIG-457](#q-sig-457--the-publisher-statement-is-part-of-its-signature-rows-key); the member
`publisher` of a signature in the API. The virtual Sigstore of the tests is
[sigstoretest](../../internal/signatures/scheme/sigstore/sigstoretest/sigstoretest.go), and
[internal/tools/sigstorefixtures](../../internal/tools/sigstorefixtures/main.go) writes the fixtures integration areas commit with it.
Unit `TestR_SIG_080_*`; integration `TestR_SIG_080_APublisherStatementIsPartOfItsSignaturesRow` (area `signatures`). npm hands its
statement through `SignaturePublishers` after `Detect` (R-SIG-084, ADR-445); PyPI's detector hands the bundle's statement with each
attestation of a provenance (PY-10, [formats/pypi.md](formats/pypi.md) R-PYPI-027).

- **The statement** is what a format keeps, apart from the signature, about who publishes the subject: PyPI's bundle `publisher`
  ([formats/pypi.md](formats/pypi.md) R-PYPI-027, R-PYPI-029), npm's version `repository` (R-SIG-084). The detector hands it in the
  candidate (`SignatureCandidate.Publisher`, its JSON of at most 4 KiB: an addition, `ContractVersion` stays 23); the store keeps it on the
  signature's row (`signatures.publisher`, jsonb, a column the package adds); `signer.publisher` shows it (R-SIG-034).
- **The scheme `pep740`** (Q-SIG-454): a PEP 740 attestation object is converted into a Sigstore bundle of version 0.3 (its certificate,
  its first transparency entry, its DSSE envelope of the statement and the signature) and checked by the verifier of `sigstore-bundle`
  (R-SIG-006), whose read and time it takes (R-SIG-005, R-SIG-007). Beside that check the statement is an in-toto v1 statement of the
  predicate `https://docs.pypi.org/attestations/publish/v1` or SLSA provenance v1 (another is `unsupported`, `version_unsupported`) with
  one subject, whose SHA-256 is the subject's (else `digest_mismatch`) and whose name is the `subject_name` the detector gave, compared as
  the format parses its file names (else `subject_mismatch`).
- **Held at the integrity check** (Q-SIG-450), its last step after the log entries (Q-SIG-112's order): the leaf certificate carries what
  the statement's kind requires. The PyPI rows are pypi-attestations' publisher policies (its source read on 2026-12-12 [V-doc]), so a
  provenance pypi.org accepted passes here too:

  | Kind | Issuer (Fulcio 1.1 and 1.8) | The certificate names | Not compared |
  |---|---|---|---|
  | `GitHub` (`repository`, `workflow`, `environment`) | `https://token.actions.githubusercontent.com`, or `claims.issuer` when the statement names one; an Enterprise Cloud issuer `https://token.actions.githubusercontent.com/<slug>` names github.com's repositories | Source Repository URI (1.12) `https://github.com/<repository>` (an Enterprise Server's host for its issuer); Build Config URI (1.18) `…/<repository>/.github/workflows/<workflow>@<ref>`, `<ref>` the certificate's own Source Repository Digest (1.13) or Ref (1.14); a Build Trigger (1.20) other than `pull_request_target` and `issue_comment` | `environment`, which no certificate carries |
  | `GitLab` (`repository`, `workflow_filepath`, `environment`) | `https://gitlab.com`, or `claims.issuer` | Source Repository URI `https://gitlab.com/<repository>` (the issuer's host); Build Config URI `…/<repository>//<workflow_filepath>@<ref>`, `<ref>` as for GitHub | `environment` |
  | `Google` (`email`, `sub`) | `https://accounts.google.com` | the alternative name's e-mail equal to `email` | `sub` |
  | `CircleCI` (`project_id`, `pipeline_definition_id`, `vcs_origin`, `vcs_ref`) | `https://oidc.circleci.com` | Build Signer URI (1.9) `https://circleci.com/api/v2/projects/<project_id>/pipeline-definitions/<pipeline_definition_id>`; `vcs_origin` and `vcs_ref`, when set, as pypi-attestations compares them | — |
  | `npm` (`repository`) | any | Source Repository URI (1.12) equal to the normalized `repository` (R-SIG-084), case-sensitive | — |

- **The verdicts:** a match leaves the signature `valid`, and the trust step judges it as before (R-SIG-008); a difference is `invalid`
  with the new reason `publisher_mismatch`, recorded and alarmed as every invalid signature (R-SIG-039); a kind not in the table is
  `unsupported` with the new reason `publisher_unknown`. A signature without a statement is checked as before.
- **Written by the package where it lands:** the scheme `pep740` in R-SIG-001's words and R-SIG-003's `CHECK` (a migration with the column),
  its row in R-SIG-005's table, the two reasons in R-SIG-006's list, the member in R-SIG-022's block and
  [architecture.md](architecture.md) R-ARCH-008; H-1194 then names the formats without a statement alone.

Acceptance criteria:

- Unit (`internal/signatures/scheme/sigstore`, about 1 s, no network): the provenance of sampleproject 4.0.0's wheel as pypi.org served
  it (9,060 bytes [V-live], committed) is `valid` under the release's public root at its log time, its statement in `signer.publisher`;
  bundles of the virtual Sigstore of sigstore-go's testing package whose certificates name another repository, another workflow file, the
  trigger `pull_request_target`, another GitLab path, another e-mail, and an npm repository in another case are `invalid`
  (`publisher_mismatch`); a statement of the kind `ActiveState` is `unsupported`; a statement that names another file is `invalid`
  (`subject_mismatch`). The generator of these bundles also writes the fixtures that PY-10 and PY-P7 commit.

### R-SIG-081 · A publisher's attestation is checked while its upload waits, offline
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-P5): the port in [signatures.go](../../internal/formats/signatures.go) and
[signature_gate.go](../../internal/formathost/signature_gate.go), the check in
[internal/signatures/upload](../../internal/signatures/upload/upload.go) over `sigstore.CheckUpload`
([upload.go](../../internal/signatures/scheme/sigstore/upload.go)), the double `formattest.Attestations`. Unit `TestR_SIG_081_*`
(`internal/signatures/upload`, `internal/formathost`). PyPI's upload calls it (PY-10, [formats/pypi.md](formats/pypi.md) R-PYPI-026),
integration `TestR_PYPI_026_AnUploadsAttestationsAreCheckedBeforeTheFileIsStored` (area `pypilocal`).

- **The port** (ADR-435, Q-SIG-452): a format whose protocol asks the index to verify an attestation before it accepts the upload (PEP 740)
  calls `SignatureVerdicts.CheckAttestations` of its host with the repository, the subject's file name and SHA-256 and the attestation
  objects (at most 8, of together at most 256 KiB, else each `limits_exceeded`); the host adds what the request knows (the uploading CI
  token, the repository's project) and writes the publisher statement itself (R-SIG-082), so the format passes none. The answer carries
  the statement, for the format to keep beside each attestation, and names per attestation `valid` or the first failing step's reason
  (R-SIG-006, R-SIG-080). With signatures switched off the answer says it checked nothing (`Checked` false,
  [Q-SIG-459](#q-sig-459--with-signatures-switched-off-an-uploads-attestations-are-not-checked)). An addition to the host's service
  (R-SIG-063): `ContractVersion` stays 23.
- **One verifier, two callers:** the check is R-SIG-080's code in `internal/signatures` (R-SIG-014's rule holds), with the bounds of
  R-SIG-013 and a deadline of 5 s, run in the replica that serves the upload; the worker checks the stored signature again as every one
  (R-SIG-011), with the same verdict unless the roots changed meanwhile.
- **Offline** (Q-SIG-453): the trust roots are the public root in use (a stored refresh newer than the release's snapshot, else the
  snapshot; none while a restore holds it, R-SIG-017; the refusal then says that the public root is out of use, not why: `TrustMaterial` of [trust.go](../../internal/signatures/store/trust.go) [V]) and the own roots of the Sigstore identity anchors of
  the repository's scope (R-SIG-016), read again when the anchor epoch moves. The check asks nothing of Fulcio, Rekor, a timestamp
  authority or a TUF repository; the task `signature-trust-root` keeps the root current (R-SIG-017).
- **What must verify:** the chain to a Fulcio authority of one of those roots; the signature over the DSSE envelope; at least one
  transparency entry whose promise (the log's signed entry timestamp) verifies against a log key of the root that issued the certificate,
  its integrated time inside the certificate's validity (a ten-minute certificate proves nothing without that time, R-SIG-007; an
  inclusion proof alone signs no time, and such an entry fails as `log_entry_invalid`); the statement (R-SIG-080). A root that no anchor
  of the scope holds fails as `chain_broken`.
- **The trust step is not asked:** an attestation of a private Sigstore whose root an anchor of the scope holds passes as one of the public
  root does; the badge says which (R-SIG-083).
- **Cost** [I]: a few milliseconds per attestation, the bundle check of the worker's; not measured.

Acceptance criteria:

- Unit (`internal/signatures`, milliseconds, the virtual Sigstore): an attestation passes; with its log entry removed, with a certificate
  outside its log time, and with a root that only an anchor of another project holds, it fails with its reason; a transport that fails
  every request shows that the check makes none.

### R-SIG-082 · The publisher of an upload is the CI job that made it
Priority: **P1** · Covers: quader-only

Status: **Built** (PY-P5): `Statement` of [statement.go](../../internal/signatures/upload/statement.go) from the issuance of the
uploading token (`UploadJob` of [upload.go](../../internal/signatures/store/upload.go), the query `CiIssuancePublisher`). Unit
`TestR_SIG_082_TheStatementsOfTheGitHubAndGitLabTokens`.

- **No list to keep** (Q-SIG-451): Quader writes the publisher statement of a local upload from the identity that authenticated it, a CI
  job's token of an issuer of the kind `github` or `gitlab` ([ci-federation.md](ci-federation.md) R-CI-031's normalised identity):

  | Issuer kind | Statement |
  |---|---|
  | `github` | `{"kind": "GitHub", "repository": <repository>, "workflow": <the file name in workflow_ref>, "environment": <environment or "">, "claims": {}}`, `claims` holding `issuer` when the issuer is not `https://token.actions.githubusercontent.com` |
  | `gitlab` | `{"kind": "GitLab", "repository": <project path>, "workflow_filepath": <the path in ci_config_ref_uri>, "environment": <environment or "">, "claims": {}}`, `claims` holding `issuer` when the issuer is not `https://gitlab.com` |

  PEP 740 makes `kind` and the object `claims` required [V-doc]; pypi.org writes `"claims": null` [V-live], which Quader reads as `{}`. An
  attestation is held to the job that uploaded it, as pypi.org holds it to the Trusted Publisher that uploaded it [V-doc]; who may upload
  at all is the repository's members and grants, as for every upload (R-AUTHZ-006).
- **No setting:** a repository's plain path is unchanged; the trust roots are the anchors an administrator, the Helm values or a project's
  Owner keep already (R-SIG-015 to R-SIG-019). No list of trusted publishers per repository or per project is built.
- **Refused:** attestations in an upload of a user's or a service account's token, or of a CI job of the kind `bitbucket` or `generic`,
  answer the format's refusal with `publisher_unknown`, unread; an upload without attestations is unchanged
  ([formats/pypi.md](formats/pypi.md) R-PYPI-026).
- **A remote's** statement is its upstream's ([formats/pypi.md](formats/pypi.md) R-PYPI-029); a virtual repository's, its member's.

Acceptance criteria:

- Unit (`internal/signatures`, milliseconds): the statements of the GitHub and GitLab tokens of [internal/ci/profile](../../internal/ci/profile/profile.go)'s
  fixtures; a user's principal and a Bitbucket job give none.

### R-SIG-083 · What the badge, the details, the API and the audit say of a publisher attestation
Priority: **P1** · Covers: quader-only

Status: **Built**: the API's member and reasons (PY-P4); the event and the metrics (PY-P5:
[upload.go](../../internal/signatures/upload/upload.go) `record`, [metrics.go](../../internal/signatures/upload/metrics.go); unit
`TestR_SIG_083_*` in `internal/signatures/upload` and `internal/audit`); the details' words (PY-P6:
[publisher-words.ts](../../web/src/app/views/signatures/publisher-words.ts), `entryKind` and `entrySentence` of
[signature-words.ts](../../web/src/app/views/signatures/signature-words.ts), [signature-report.html](../../web/src/app/views/signatures/signature-report.html);
web unit `R-SIG-083 …` in `publisher-words.spec.ts` and `shared/signatures/signatures.spec.ts`; renders `package-version-signatures`,
`package-version-pypi-signatures`, `files-pypi-attestation`).

- **The badge** keeps R-SIG-009's rule: a valid publish attestation or provenance of the public Sigstore reads **Verified · public**, of a
  private one an anchor knows **Verified · internal**, one held to another publisher **Invalid signature**.
- **The details** (R-SIG-035, Q-SIG-456): the kind ("Publisher attestation · PEP 740" for the role `publisher`, "Provenance attestation ·
  SLSA" for a provenance of SLSA's predicate); **Published from**, the statement in a person's words, linked to the repository where it
  names one:

  | Statement | Published from | Link |
  |---|---|---|
  | `GitHub` | "GitHub · acme/tools · workflow release.yml"; another issuer's host before the repository | the repository on github.com, or the issuer's host |
  | `GitLab` | "GitLab · group/tools · .gitlab-ci.yml"; another issuer's host before the repository | the repository on gitlab.com, or the issuer's host |
  | `Google` | "Google · release@acme.example" | — |
  | `CircleCI` | "CircleCI · acme/tools" from its `vcs_origin`, else "CircleCI" | the `vcs_origin` |
  | `npm` | "GitHub · acme/tools" (or GitLab) from its repository, another host as `host/path`, an empty one "No repository named" | the repository |
  | another kind | the kind as written | — |

  The sentence of the verdict (Q-SIG-463): held, "Signed by the workflow its publisher names." ("… the account …" for `Google`, "Signed
  by a workflow of the repository this package names." for `npm`) and whether an anchor knows the signer; `publisher_mismatch`, "Signed
  by <the certificate's identity>, not by the publisher this package names."; `publisher_unknown`, "This package names a publisher of the
  kind <kind>, which Quader does not compare, so who signed it is not checked.", and the artifact's state **Publisher not compared** in
  place of **Scheme not supported**; another failure, and a signature without a statement, R-SIG-035's sentence. The time and its proof
  as before; the certificate's identity, issuer and CI claims, the statement's members, the statement's subject and its digest in the
  technical details, never as a label (R-UI-283).
- **The API** (R-SIG-034): a signature's `publisher` (the read's `signer.publisher`) and the reasons `publisher_mismatch` and
  `publisher_unknown`.
- **The audit event** (R-SIG-039's table, written by PY-P5): `signature.attestation_refused`, mode A, no journal, recorded once when an upload
  was refused for an attestation (R-SIG-081), with `repository`, `path`, `attestation` (the first refused, counted from 1), `reason`,
  `publisher` (absent when the upload had none) and `identity` (the certificate's, empty when the read found none). A stored
  signature found invalid records `signature.invalid` as before.
- **The metrics** (R-SIG-039's table, written by PY-P5), in the replica that serves the upload: `quader_signatures_upload_checks_total`
  (counter, one per upload's check, `format`, `result`: `valid`, the first refused attestation's reason, or `failed` when the
  check itself failed) and `quader_signatures_upload_check_duration_seconds` (histogram, `format`). No alert:
  a refused upload fails its own CI job, which shows it.

Acceptance criteria:

- Unit (`internal/audit`): the event in the registry with its schema. Web unit (Vitest, under a second): the words of **Published from**
  for the five kinds, the difference's sentence, an identity escaped. Renders (both schemes, wide and narrow): an attestation of each
  verdict with its details open (`package-version-pypi-signatures`; npm's held provenance in `package-version-signatures`).

### R-SIG-084 · npm's provenance is held to the package's repository
Priority: **P1** · Covers: BEYOND-021

Status: **Built** (PY-P7 for a local repository, PY-17 for a remote): the statement in
[signatures.go](../../internal/formats/npm/signatures.go) `Publishers`, the normalization in
[repository.go](../../internal/formats/npm/manifest/repository.go) `RepositoryURL`, read through the optional interface
`SignaturePublishers` ([ADR-445](../decisions.md#adr-445--a-format-reads-a-candidates-publisher-statement-from-its-own-rows)); a remote's
repository read by [check.go](../../internal/formats/npm/remote/check.go) and kept in `npm_remote_versions.repository` (migration 00252);
the record in [job.go](../../internal/signatures/job/job.go) `write`; the endpoint's rule in `SignaturePublicProvenance` and
[verdicts.go](../../internal/signatures/store/verdicts.go) `PublicProvenance`.
Unit `TestR_SIG_084_*` (`internal/formats/npm`, its `manifest`, `internal/signatures/job`); integration
`TestR_SIG_084_AProvenanceHeldToAnotherRepositoryIsStillOfferedToNpm` (area `signatures`),
`TestR_SIG_084_ALocalProvenanceIsHeldToTheRepositoryItsVersionNames` and
`TestR_SIG_084_ARemoteProvenanceIsHeldToTheRepositoryItsDocumentNames` (area `npm`).

- **Before** [V]: `sigstore-public` took every identity, so a provenance of any repository's workflow read **Verified · public**.
  registry.npmjs.org refuses a publish whose provenance names another source repository than the package's `repository` [V-doc], so its
  provenances match.
- **The same path** (Q-SIG-455): each provenance (not npm's publish attestation, which is the registry's own) carries the statement
  `{"kind": "npm", "repository": <URL>}` from the version's `repository` (a string or `{"url"}`). The detector reads the content alone, so
  npm's `Publishers` adds the statements in the recording transaction from the format's rows (ADR-445):

  | Class | The `repository` read from | When | A version without one |
  |---|---|---|---|
  | local | the manifest the tarball's commit stored | the bundle beside the tarball is recorded | the statement `""`, which no certificate matches: Quader is the registry that holds the publish to it |
  | remote | the version's entry of the stored package document, normalized by the fill that stored it (`npm_remote_versions.repository`) | the attestations document is recorded | no statement: the provenance is checked as before, by the Sigstore steps alone |

  Normalized as npm writes it: `git+`, a `#committish` and a trailing `.git` or `/` dropped; `git://`, `ssh://git@` and `git@host:` to
  `https://`; `github:o/r` and `o/r` to `https://github.com/o/r`, `gitlab:o/r` to `https://gitlab.com/o/r`; the host lower-cased, the path
  kept. One that is no such URL (user info, a query, another scheme, over 2048 bytes) gives `""`, in both classes.
- **A document that changes its `repository`** (the upstream rewrote it): the stored value follows each fill that replaces the stored
  document, as the version's digests do. A verdict already recorded stays: the statement is part of its signature's row (Q-SIG-457), and
  the signature's `signer.publisher` names the repository it was held to. The attestations are recorded again, held to the new value as a row of their
  own whose attachment replaces the old one, only when the remote stores their document anew: after its metadata period, when the
  upstream answers a client's request or the background fetch with the document and not with `304`. No fill re-reads attestations: an
  upstream that serves both the document and the provenance can make them agree at any time, so a held verdict never says more than
  which repository's workflow built the tarball.
- **What npm's clients get does not change:** a remote's and a virtual's attestations endpoint serves the upstream's document as stored; a
  local one keeps offering a bundle the public Sigstore verifies (Q-SIG-35), also one held to another publisher, because npm's client
  checks no repository [I] and a withheld bundle would change its answer. To keep that rule `PublicProvenance` reads the Sigstore steps'
  outcome, not the state: for a bundle refused by `publisher_mismatch` alone the job keeps the evidence and records `publicRoot: true`
  when the public root verifies it with any identity, and the query takes a bundle `valid` with an installation trust row of
  `sigstore-public`, or `invalid` by `publisher_mismatch` with that record, while `sigstore-public` is on, no restore holds the public root (R-SIG-017) and no block matches the signer.
  A change of a root or an anchor makes such a verdict due again. Quader's screens and a gate (R-SIG-062) read the verdict
  ([H-3313](../security/artifact-signatures.md#h-3313--a-local-npm-version-whose-provenance-names-another-repository-is-still-offered-to-npm)).

Acceptance criteria:

- Unit (`internal/formats/npm` and its `manifest`, milliseconds): the normalized repository for eleven spellings of one repository, and
  `""` for none and for sixteen refused inputs; a local provenance gets its version's statement, the registry's attestation none; a
  remote's provenance gets the repository its filled document names (a string, an object, `""` for an unread one), none for an entry
  without it or with `null`, and the new one after a fill that changed it.
- Unit (`internal/signatures/job`, milliseconds): the record is written when the public root verifies a held bundle, not under another
  root and not for a valid one.
- Integration (area `signatures`, about 0.3 s more, rows written by the test): `PublicProvenance` lists a local bundle whose check ended
  in `publisher_mismatch` with the record, and not without it, for another reason, with `sigstore-public` off or once its signer is blocked.
- Integration (area `npm`, about 1.5 s more, a web and a worker replica): a local publish with a bundle of the virtual Sigstore
  (committed, about 6 KB, its root an installation anchor) for a package whose `repository` is `github:acme/tools` reads `valid`; the
  same bundle for a package of `acme/other` reads `invalid` (`publisher_mismatch`).
- Integration (area `npm`, about 1.5 s, the same committed files, a second stub upstream): the bundle as a remote's attestations, through
  a remote whose upstream names `github:acme/tools` `valid`, through one whose upstream names `acme/other` `invalid`
  (`publisher_mismatch`).

## Decisions

The owner decided Q-SIG-1 to Q-SIG-16 on 2026-11-21 in his working paper, from the options the development agent put to him; the blocks
keep those options as they were put, translated from the paper's German. Q-SIG-20 onward are the development agent's: each question below
was decided by the development agent from the listed options, and the choices stand until the owner objects. Q-SIG-75 to Q-SIG-95
are stage 3's; Q-SIG-131 to Q-SIG-144 were decided when its first package (the gate) was built, Q-SIG-223 to Q-SIG-232 when its third
(the screens) was. Q-SIG-233 to Q-SIG-239 were decided when the second half of stage 2's screens was built, Q-SIG-240 when the owner's
trace of Q-SIG-211 was. The owner confirmed Q-SIG-76, Q-SIG-79 and Q-SIG-80 on 2026-11-22, and decided Q-SIG-211 that day: (a), with a
trace of every such read.

### Q-SIG-1 · What the icon stands for

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) What proves the publisher's origin: a publisher signature and a provenance attestation; a registry's signature in the details (chosen) | | The icon tells something apart: most artifacts do not carry it; the registry's signature stays visible as "Origin confirmed by registry" | No Debian package carries the icon, because only the index is signed |
| (b) Every valid signature, of whatever kind | | Simplest to explain | Every package of npmjs and nuget.org and every archive `.deb` carries it; it says nothing |
| (c) Two icons, one for the publisher and one for the registry | | Both facts at a glance | Two marks a plain user must tell apart |

**Applied in the spec:** R-SIG-001, R-SIG-009, R-SIG-028 to R-SIG-030.

### Q-SIG-2 · The kinds of trust anchor

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Four kinds under one setting "Trust anchors": CA certificate (with an optional restriction on the subject as a detail), OpenPGP key, public key, Sigstore identity (issuer and identity pattern, against the public or an own Sigstore root) (chosen) | | Covers every family and so every format that has a scheme; one list, one name per anchor at the artifact | Four forms; each kind needs its verifier |
| (b) CA certificates only, as said | | His words; one form | Debian, Ansible and later RPM, Maven, Helm and Terraform know no CA; cosign with a key pair neither |
| (c) CA certificates and OpenPGP keys now, the other two later | | The two oldest families first | cosign keyless, common on public images, has no anchor |

**Applied in the spec:** R-SIG-015, R-SIG-008.

### Q-SIG-3 · Where anchors are maintained

Status: **Decided by the owner on 2026-11-21** — option (b), as recommended.

Its entry in the decision log: [ADR-227](../decisions.md#adr-227--trust-anchors-of-four-kinds-in-three-scopes-and-the-administrator-decides-whether-project-owners-add-their-own).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only in the UI and the API | | One place; changes act at once | Not declarative |
| (b) Both: anchors declared in the Helm values appear read-only beside those the administrator maintains (chosen) | The pattern of the system role bindings | Fits an installation from Git; anchors are public material | Two sources the UI tells apart |
| (c) Only through Helm | | Declarative | Project Owners could never maintain anchors |

**Applied in the spec:** R-SIG-016, R-SIG-018.

### Q-SIG-4 · What Quader ships as public

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The public Sigstore root and the keys of the well-known upstreams with their preset (npmjs, Debian and Ubuntu, nuget.org's repository certificates); no general list of public code-signing CAs; each can be switched off (chosen) | | Covers cosign keyless, npm, Debian and nuget.org's countersignature | An author signature under a public code-signing CA reads "signer not trusted" until an administrator adds the CA |
| (b) Also a list of public code-signing CAs | | NuGet author signatures public at once | Who keeps the list current is open; Quader's image has no system store |
| (c) Nothing | | No upkeep | A fresh installation shows "public" nowhere |

**Applied in the spec:** R-SIG-017; Q-SIG-29 adds the timestamping roots nuget.org's countersignatures need.

### Q-SIG-5 · Where and when verification runs

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A background job in the worker at ingest, libraries in process; an anchor change recomputes only the trust step (chosen) | | No Deployment, no tool binary; signatures are kilobytes; an anchor change reads no artifact | The worker holds secrets and reads foreign signature containers, as it does for Debian upstreams; new libraries in the binary |
| (b) A unit without secrets per tool, after the scanners' pattern | | Foreign input opened where no secret is | Three tools, units and images for kilobytes of input |
| (c) At display or download, every time | | Always the current anchors | Request time; no stored verdict for a gate |

**Applied in the spec:** R-SIG-011 to R-SIG-014; [H-1166](../security/artifact-signatures.md#h-1166--the-worker-reads-hostile-signature-containers-in-a-process-that-holds-secrets).

### Q-SIG-6 · Signatures of remote content

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Quader fetches in the background what the format defines, once an artifact is stored through a remote (chosen) | | The badge is right even if no client asked; mirror passes take signatures | For OCI up to three small requests more per image; how Docker Hub counts them was not checked then |
| (b) Pass through only | | No request more | A signed image reads unsigned until someone runs `cosign verify` |
| (c) In mirror passes only | | Planned load | The commonest path, a first pull through a remote, stays without |

**Applied in the spec:** R-SIG-025, R-SIG-026; Q-SIG-33 sets what and how much.

### Q-SIG-7 · Time, expiry and revocation

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Valid if valid when made; a timestamp or a log entry proves the time, else Quader's receipt; no CRL or OCSP; the administrator can block a signer (chosen) | | Old signatures do not tip over because a certificate expired since; works without internet; a block acts at once | Quader can show "verified" where a client without a timestamp refuses after expiry; the details name the expiry |
| (b) Strict as the clients | | Quader and client agree | Holdings tip over with time |
| (c) (a) plus revocation lists | | Revoked certificates found | Outbound requests per check; "unknown" without internet |

**Applied in the spec:** R-SIG-007, R-SIG-020; [H-1168](../security/artifact-signatures.md#h-1168--a-revoked-certificate-stays-verified-until-an-administrator-blocks-its-signer).

### Q-SIG-8 · Generic files

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) By name: `<file>.asc`, `.sig`, `.sigstore.json`, `.jws.sig`, `.cose.sig` are signatures of `<file>` in the same directory; the signature stays a downloadable file marked "signature of …" (chosen) | | What the tools write | A `.sig` can mean several schemes; "detected, scheme unknown" where none can be told |
| (b) Not at all | | Nothing to build | Breaks "every artifact" where teams keep their own builds |
| (c) Explicitly at upload | | Unambiguous | No tool does it |

**Applied in the spec:** R-SIG-032; Q-SIG-38.

### Q-SIG-9 · Display or gate

Status: **Decided by the owner on 2026-11-21** — option (b), **against the development agent's recommendation (a)**; with Q-SIG-14 the gate
is stage 3.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not in stage 1: an invalid signature raises an audit event, a metric and an entry of the security dashboard; the verdict is stored so that a gate is later a query at the malware gate's place (recommended) | | Experience with the verdicts first | An artifact with an invalid signature is served, marked |
| (b) Besides, per repository a detail setting "only artifacts with a verified signature", optionally of chosen anchors (chosen) | | A curated repository takes only what its own CI signed | More scope: each client's answer, the pending case, releases |
| (c) A switch of the installation | | One place | Most public packages are not publisher-signed |
| (d) Only "Invalid signature" blocks, always | | Tampering stopped | "Invalid" can mean a variant the verifier does not read |

**Applied in the spec:** R-SIG-038 (stage 1's display and alarm), R-SIG-043 (what the gate of stage 3 finds), R-SIG-061 to R-SIG-078 (the
gate, stage 3, with Q-SIG-75 to Q-SIG-95).

### Q-SIG-10 · Quader signs as a registry

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended; stage 2.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Where a client checks it with one command: Debian (built), npm for locally published packages with Quader's key at `-/npm/v1/keys`; not NuGet's countersignature (chosen) | | `npm audit signatures` passes for own packages | A key of the installation to hold and rotate |
| (b) Only where nothing works without | | No new key | Local npm packages report a missing signature |
| (c) Everywhere a scheme exists | | Complete | NuGet's countersignature changes the package's bytes |

**Applied in the spec:** R-SIG-043; R-SIG-028 (the keys endpoint's local answer in stage 1).

### Q-SIG-11 · Quader issues attestations

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended; stage 2.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A signed statement per artifact: digest, origin, the signature check's result, the malware verdict with its database, the vulnerability scan's state; for OCI as a referrer (chosen) | | A cluster can demand images that went through Quader | A statement ages |
| (b) Only for OCI | | Tools exist | Other formats get no evidence |
| (c) Park it | | Smaller | Quader signs only as a registry |

**Applied in the spec:** R-SIG-043.

**Narrowed by the owner on 2026-12-23** ([Q-SIG-2240](#q-sig-2240--who-is-shown-who-uploaded-a-file)): the origin a receipt states of an
upload is the kind of account.

### Q-SIG-12 · Quader signs in a publisher's name

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No; Quader records who uploaded, for CI the verified claims of the pipeline, and shows it as origin (chosen) | | A signature says only what its signer knows | A real publisher signature must come from CI |
| (b) Yes, every upload | | Everything own is signed | Write access becomes signing authority |
| (c) Yes, per repository opt-in | | Limited damage | The same weakness, smaller |

**Applied in the spec:** R-SIG-010.

**Narrowed by the owner on 2026-12-23** ([Q-SIG-2240](#q-sig-2240--who-is-shown-who-uploaded-a-file)): the recorded origin is shown to
internal callers.

### Q-SIG-13 · The signing identity

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended; stage 2.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One per installation (certificate and key of your CA) for attestations, OCI and the npm registry key; OpenPGP stays per repository where the format needs it; the key only in worker pods (chosen) | | Consumers check against a CA they trust; cert-manager can issue it | Debian needs OpenPGP; re-signing on a certificate change is not designed |
| (b) Also per project | | A statement names the project | Private keys with project Owners |
| (c) In a KMS or HSM | | The key never leaves hardware | One integration per product |

**Applied in the spec:** R-SIG-043.

### Q-SIG-14 · The order of the work

Status: **Decided by the owner on 2026-11-21** — option (a), as recommended.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Three stages: detect, read, verify, show, anchors with the Owner switch, OCI's presentation and lifecycle, the pass-through gaps, for all six formats; then Quader signs; then the gate per repository (chosen) | | Each stage useful on its own, each with its specification | Quader signs only in stage 2 |
| (b) All at once | | One design | Stage 2's open points hold stage 1 |
| (c) OCI first | | Fast where it looks most wrong | The format-neutral core grows at one format |

**Applied in the spec:** this page.

### Q-SIG-15 · Which way to a signature the CI has

Status: **Decided by the owner on 2026-11-21** — option (a), with his note: "Alle 3 Wege sollen von dir gebaut und betrieben werden." What
"betrieben" covers beyond Quader is asked back to him by the main session.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means |
|---|---|
| (a) A private Sigstore: its certificate authority issues a certificate per job (chosen) | the Sigstore identity anchor against an own trust root |
| (b) A code-signing certificate of a private PKI in CI | the CA anchor |
| (c) An OpenPGP key in CI | the OpenPGP anchor |
| (d) Nothing yet | — |

**Choice:** all three ways are first class in stage 1: each has its anchor kind, its schemes and a real signature in the tests (R-SIG-042).

**Applied in the spec:** R-SIG-015, R-SIG-042.

### Q-SIG-16 · The eight readings of the request

Status: **Decided by the owner on 2026-11-21** — the development agent's eight readings, confirmed.

**Choice:** the development agent's eight readings r1 to r8 as listed: three steps at the signed content, per format what its ecosystem knows, four visible states, one switch for project anchors, an obligation of the format contract, a signature in no list, nothing that breaks an upstream signature, and the signing certificate through Helm or an upload.

- **r1** three steps, stored at the signed content, the original kept (R-SIG-001, R-SIG-003);
- **r2** per format what its ecosystem knows; none invented; a format without a scheme says so; Debian's index says so (R-SIG-002);
- **r3** four visible states; no icon for no signature, not checked yet, scheme not supported (R-SIG-009);
- **r4** one switch of the installation, off by default; project anchors only add; the administrator sees and removes them; off again,
  they stay stored and stop applying (R-SIG-019);
- **r5** an obligation in the format contract and one case of the kit; everything else format-neutral (R-SIG-022);
- **r6** on the wire as clients expect; in the UI in no list and no count but at the image; the same for attestations and SBOMs; the
  signature follows its image; for every format a signature is never an entry of a list (R-SIG-024, R-SIG-025, R-SIG-022);
- **r7** nothing breaks an upstream signature; Quader answers every place a client asks (R-SIG-026 to R-SIG-032);
- **r8** (stage 2) the signing certificate through Helm (a Secret, cert-manager may issue it) or an upload sealed by the key ring; Helm wins
  (R-SIG-043).

### Q-SIG-20 · Signatures have a page of their own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A page `signatures.md` with the prefix `R-SIG` (chosen) | | One subject, every format; test names `TestR_SIG_…` stay apart | One more page |
| (b) Sections of each format page | | Close to the protocol | The format-neutral core would be written six times |
| (c) Sections of `malware-scanning.md` | | Both are checks of stored content | Different units, states and screens |

**Choice:** (a). **Rationale:** a page per subject keeps each one finishable; the format pages link the sections of their format. **Applied
in the spec:** this page; [README.md](README.md) (the page index).

### Q-SIG-21 · A signature is stored once per object and subject, reached per repository, and trusted per scope

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The integrity verdict per (object, subject) for the installation; attachments per repository; trust per scope (chosen) | `signatures`, `signature_attachments`, `signature_trust` | A signature is read once however many repositories hold it; a reader sees only what its repositories carry; an anchor change touches only trust rows | Three tables |
| (b) Everything per item | | Simple joins | The same signature read once per copy; trust rows per item multiply |
| (c) Per blob only, like the malware verdict | | One row | Shows repository A's signature to readers of repository B, who may not read A and whose clients cannot fetch it |

**Choice:** (a). **Rationale:** the bytes decide integrity everywhere, the repository decides what is attached, and the scope decides trust;
each fact belongs to the row that can know it. The development agent would revisit it if the attachment rows grow beyond the items they
describe. **Applied in the spec:** R-SIG-003, R-SIG-004, R-SIG-008.

### Q-SIG-22 · The original of a signature that is no item is kept in PostgreSQL, bounded

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It refines INV-4
([README.md](README.md#design-invariants)).

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A signature object that an item keeps (an OCI manifest, a sibling file, an npm bundle, a Debian release, a NuGet package's entry) is referenced; one that lives inside a document (npm's `dist.signatures`, Ansible's `signatures[]`) is kept as bytes in `signature_objects.raw`, at most 256 KiB (chosen) | | The original survives a refreshed document; no tiny objects in the store; a document's signature of 150 bytes is metadata like an OCI annotation | Binary bytes in PostgreSQL, against INV-4's wording |
| (b) Every object as a blob in the object store | | INV-4 to the letter | A million npm registry signatures become a million objects of 150 bytes |
| (c) Only references | | No copy | A remote document refreshed upstream loses the evidence a verdict was made on |

**Choice:** (a). **Rationale:** INV-4 keeps artifact content out of PostgreSQL; a signature taken out of a metadata document is metadata of
the same kind as OCI's annotations (64 KiB, R-OCI-007), with a bound. **Applied in the spec:** R-SIG-003; cross-page: INV-4 in
[README.md](README.md) names the exception.

### Q-SIG-23 · A keyless scheme keeps the digest its signature commits to

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: an OpenPGP signature, npm's registry signature and a raw key signature carry no key; the signature cannot be matched with the
content until a key is known, and the owner's decision says an anchor change reads no artifact (Q-SIG-5).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The read computes the digest over the content and the signature's trailer and stores it; a key added later verifies the signature against it (chosen) | | No read on an anchor change; a 4 GB file is hashed once | A stored digest to trust: it is Quader's own computation |
| (b) Re-read the content when a key arrives | | Simple | Contradicts Q-SIG-5; a key added makes the worker read every generic file again |
| (c) Check only when a key is known at ingest | | Simple | A key added later never verifies an earlier signature |

**Choice:** (a). An Ed25519 key signs bytes, not a digest: for the Sigstore family the evidence holds them (Q-SIG-14380). **Applied in the spec:** R-SIG-003, R-SIG-006, R-SIG-012.

### Q-SIG-24 · A signature without a key, or with a blocked signer, reads "Signed · signer not trusted"

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The owner's four states stay; `no_key` and `blocked` show as "Signed · signer not trusted", the details say which (chosen) | | Four states, as decided; the details are honest ("could not be matched with the content: no key of this signer is known"; "blocked by an administrator") | One state for three facts |
| (b) A fifth state each | | Exact | Against r3 |
| (c) `no_key` as "Invalid signature" | | Cautious | An alarm for every OpenPGP signature of an unknown key |

**Choice:** (a). The integrity check uses an upstream's announced key (npm's keys, Debian's upstream keys) to establish the match without
making it trusted. **Applied in the spec:** R-SIG-003, R-SIG-006, R-SIG-008, R-SIG-020;
[H-1174](../security/artifact-signatures.md#h-1174--signed--signer-not-trusted-can-stand-for-a-signature-whose-match-was-not-checked).
**Amended on 2026-12-29** by
[Q-SIG-8370](#q-sig-8370--every-answer-with-the-badges-state-says-why-it-is-untrusted): the
four states stay, and a blocked signer's badge reads **Signed · signer blocked**; `no_key` keeps "signer not trusted".

### Q-SIG-25 · An artifact's state is the best of its signatures, and an invalid one alone shows "Invalid"

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The best counting signature decides; `internal` over `public`; an invalid one beside a better one is listed, alarmed and does not change the badge (chosen) | | A valid signature binds the digest, so an invalid one beside it is extra, not tampering of the content; nobody who may push can lower another publisher's badge | An invalid signature is less visible on the version |
| (b) Any invalid one shows "Invalid" | | Maximal caution | Whoever may push a referrer marks any image invalid |
| (c) The newest decides | | Simple | Order of arrival is no evidence |

**Choice:** (a). **Rationale:** signatures cover digests: content changed under a signature makes that signature invalid and no other valid.
`internal` wins because the installation's own statement is the more specific. **Applied in the spec:** R-SIG-008, R-SIG-009.

### Q-SIG-26 · The scope is the project of the addressed repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-227](../decisions.md#adr-227--trust-anchors-of-four-kinds-in-three-scopes-and-the-administrator-decides-whether-project-owners-add-their-own).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The addressed repository's project; through a virtual repository its project's anchors judge every member's content, `upstream`'s included (chosen) | | A team that reads public images through its virtual repository sees them judged by its anchors; the gate of stage 3 decides at the addressed repository, as the malware gate does | A project's anchors reach content of `upstream` |
| (b) The project of the repository that holds the attachment | | The holder decides | A project's anchors would never apply to what it reads through `upstream` |
| (c) Always the installation's | | One scope | r4's project anchors have no effect |

**Choice:** (a). **Applied in the spec:** R-SIG-008, R-SIG-027;
[H-1167](../security/artifact-signatures.md#h-1167--a-project-owners-anchor-is-shown-to-every-reader-of-the-projects-repositories).

### Q-SIG-27 · A Sigstore identity carries its trust root

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The anchor names `public` or holds a `trusted_root.json` (chosen) | | One form, as the four kinds were chosen | Several identities against one own root repeat it |
| (b) A fifth object "Sigstore trust root" that identities reference | | No repetition | A fifth kind against Q-SIG-2 |

**Choice:** (a). An identity pattern covers many jobs, so an installation needs few. The development agent would revisit it when an
installation holds more than a handful of identities against one own root. **Applied in the spec:** R-SIG-015.

### Q-SIG-28 · The verifiers are four libraries in process

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) sigstore-go, notation-core-go with tspclient-go, digitorus/pkcs7 and digitorus/timestamp (which sigstore-go pulls in) with own NuGet code, go-crypto (chosen) | | Measured 4.76 MiB; one PKCS#7 library in the build, not two; the libraries of the ecosystems' own clients where they exist | 52 modules; notation-core-go and tspclient-go release rarely |
| (b) cosign's and notation-go's libraries | | Policy engines included | cosign pulls registry clients and much more; Quader has its own anchors and policy |
| (c) Own code for every scheme | | No dependency | Sigstore's and Notation's verification is security code of others' expertise |

**Choice:** (a). **Applied in the spec:** R-SIG-014.

### Q-SIG-29 · nuget.org's preset ships the timestamping roots its countersignatures need

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It completes Q-SIG-4
without widening it.

Context: nuget.org's repository certificates are of 2018 to 2021, 2021 to 2024 and 2024 to 2027; a package countersigned with an older one
is valid at its stamped time only if its timestamp's authority is trusted, else Quader's receipt is the time and the certificate expired
before it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The preset ships the roots of the authorities its countersignatures' tokens chain to, as anchors of the use `timestamping` only (chosen) | | nuget.org's packages read as they are; a timestamping anchor proves a time and never trusts a signer | A few roots more to keep with the release |
| (b) Nothing more | | Q-SIG-4 to the letter | Most of nuget.org's packages would read "signer not trusted" |

**Choice:** (a). The builder reads which roots the countersignatures carry from a sample of nuget.org packages and records them. **Read on
2026-11-21** from the `.signature.p7s` of twelve packages (Newtonsoft.Json 9.0.1, 11.0.2 and 13.0.3; Serilog 2.9.0, 2.10.0, 2.12.0, 4.0.0,
4.3.0, 4.4.0 and 4.4.1-dev-02453; Serilog.Sinks.Console 4.0.0; Microsoft.Extensions.Logging 11.0.0): VeriSign Universal Root CA (the
Symantec timestamping signers of the packages countersigned with the certificates of 2018 and 2021), DigiCert Assured ID Root CA (the
DigiCert timestamp responders of 2022 to 2026) and DigiCert Trusted Root G4 (whose cross-certificate those tokens carry until 2031), shipped
in [nuget-org-timestamping.pem](../../internal/signatures/shipped/data/nuget-org-timestamping.pem). **Applied
in the spec:** R-SIG-007, R-SIG-017, R-SIG-029.

### Q-SIG-30 · A CA anchor requires code signing and may restrict the subject

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-227](../decisions.md#adr-227--trust-anchors-of-four-kinds-in-three-scopes-and-the-administrator-decides-whether-project-owners-add-their-own).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A chain to the anchor at the signature's time with `codeSigning`; the subject restriction as a detail (chosen) | | A TLS certificate of the same CA signs nothing; Notation, NuGet and Fulcio certificates carry `codeSigning` | A private CA that issues signing certificates without the use needs it added |
| (b) Any certificate of the CA | | Fewer surprises | A web server's certificate becomes a signer |

**Choice:** (a). **Applied in the spec:** R-SIG-008, R-SIG-015.

### Q-SIG-31 · Debian's upstream keys stay the remote's condition and are no anchor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `deb.upstreamKeys` decides what the remote stores (as built); for display the anchors judge; Quader's own index signatures are facts, not checked (chosen) | | A writer of a repository's settings does not make content read as trusted without the switch of r4 | A remote with a key no anchor has shows "signer not trusted" while it serves |
| (b) `deb.upstreamKeys` count as anchors of the repository | | Consistent at once | Bypasses the administrator's switch for project anchors |

**Choice:** (a). **Applied in the spec:** R-SIG-030.

### Q-SIG-32 · An attachment tag is recognised by its name and gets no version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `sha256-<64 hex>` and its `.sig`, `.att`, `.sbom` forms are attachment tags; their items have no version row (chosen) | | Every list reading versions leaves them out without a filter each; the wire is unchanged | A release tag of exactly that form would be hidden |
| (b) Versions with a flag every list filters | | No change of the rows | Every reader of versions must remember the filter |
| (c) Recognise by content only | | Exact | A tag pushed before its content is parsed is a version for a moment |

**Choice:** (a). The OCI distribution specification reserves the form for the referrers tag, and cosign uses it for its own. **Applied in the
spec:** R-SIG-024; [formats/oci.md](formats/oci.md) R-OCI-016.

### Q-SIG-33 · What the background fetch asks for, when and how much

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Top-level manifests only; referrers first, the tag fallback by `HEAD`; at most four signature manifests; a refresh after a day of use; a per-remote switch (chosen) | | No pull more for an unsigned image on Docker Hub; a signature added later arrives | Platform manifests' own signatures only when a client asks |
| (b) Every manifest, platforms included | | Complete | A pull per platform more |
| (c) Once, at the first store | | Fewest requests | A signature pushed an hour after the image never arrives |

**Choice:** (a). **Applied in the spec:** R-SIG-026, R-SIG-040.

### Q-SIG-34 · The keys of a local, a remote and a virtual npm repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Put to the owner
as a question, because a client's result changes (R-SIG-050).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Remote: the upstream's keys; local: none; virtual: the union (chosen) | | `npm audit signatures` verifies upstream packages through every class; a keyed publish attestation finds its key | Through a virtual repository with a remote, a local package is reported missing a signature until stage 2 |
| (b) Virtual: no keys | | No "missing" report | Upstream signatures through a virtual repository are not checked, and a keyed attestation aborts npm's run |
| (c) Pull npm's registry signing of local packages into stage 1 | | No gap | Needs stage 2's signing identity |

**Choice:** (a). **Applied in the spec:** R-SIG-028.

### Q-SIG-35 · npm attestations are served below the registry URL, and a local bundle only when npm can verify it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `dist.attestations.url` rewritten to the serving registry URL; a local bundle served only when it verifies against the public Sigstore (chosen) | | npm resolves the URL's path against the registry URL (pacote, verified); npm checks provenance against the public root only, so a private Sigstore's bundle would fail the client | A private Sigstore's bundle is shown in Quader and not to npm |
| (b) Serve every local bundle | | Complete | `npm audit signatures` reports the installation's own provenance invalid |
| (c) A host-root route | | The upstream URL unchanged | Cannot know the repository (Q-NPM-1) |

**Choice:** (a). **Applied in the spec:** R-SIG-028; [formats/npm.md](formats/npm.md) R-NPM-027.

### Q-SIG-36 · NuGet lists no repository signatures resource

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not listed (chosen) | | The resource names the certificates a source signs with itself, and Quader signs none | — |
| (b) A remote passes its upstream's resource through | | A client sees nuget.org's certificates | Binds a virtual repository's packages to one member's certificates; `contentUrl` points at the upstream |

**Choice:** (a). The development agent would revisit it if Quader ever countersigns (excluded by Q-SIG-10). **Applied in the spec:** R-SIG-029.

### Q-SIG-37 · Ansible signatures of a local version arrive through the management API

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Supersedes in part
[Q-ANS-14](formats/ansible.md#q-ans-14--signatures-pass-through-quader-signs-nothing-and-verifies-nothing).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An operation of the management API takes a detached signature for a local version, checked before it is stored (chosen) | | `ansible-galaxy` uploads none; a CI job posts its signature with its token | An operation of Quader's own |
| (b) Local versions carry none | | Nothing to build | The paper's gap stays |
| (c) A signature file in the archive | | No API | No client reads it |

**Choice:** (a). A remote's entry with `signing_service` is a registry signature, one without a publisher's. **Applied in the spec:**
R-SIG-031.

### Q-SIG-38 · A generic sibling's scheme is read from its content

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The name finds the file; the content tells the scheme (chosen) | | `.sig` holds OpenPGP or cosign's raw signature; the right verifier runs | Sniffing |
| (b) The name tells the scheme | | Simple | `.sig` would be wrong half the time |

**Choice:** (a). **Applied in the spec:** R-SIG-032.

### Q-SIG-39 · Anchors, blocks and the switch are security settings

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `security-settings:write` writes, `settings:read` reads; Owners write project anchors while the switch is on (chosen) | | Trust is an authorization-like decision; the holders are `admin` and `security-admin`, as for the restricted visibility levels; the auditor reads | — |
| (b) `settings:write` | | The malware switch's capability | `security-admin` could not maintain trust |
| (c) A capability of its own | | Separable | A capability and a scope item for the same holders |

**Choice:** (a). **Applied in the spec:** R-SIG-019 to R-SIG-021.

### Q-SIG-40 · The origin of an upload is a snapshot at the item

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-226](../decisions.md#adr-226--quader-detects-reads-and-verifies-the-signatures-of-every-format-and-shows-them-at-the-artifact).

Context, verified: a CI token's principal is its mapping; the job's claims live in the issuance record, deleted a year after the token
expired.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A row per uploaded item with the principal and, for CI, the issuance's allowlisted claims, written in the commit (chosen) | | Kept as long as the item; the input of stage 2's attestation | A copy of claims |
| (b) Join the issuance record by the audit event's token | | No copy | Gone after the retention; audit retention differs |
| (c) Per version | | Fewer rows | Generic files have no version; companions differ |

**Choice:** (a). The row feeds the pages whole; the statement takes only the kind of account (Q-SIG-2246). **Applied in the spec:** R-SIG-010.

### Q-SIG-41 · A time proof counts only from a log or an authority the scope trusts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A log entry against a log key of the trust root; a timestamp of an authority of the trust root or under a `timestamping` anchor (chosen) | | A forged timestamp moves no expiry | An administrator adds timestamping roots for private authorities |
| (b) Any timestamp that parses | | Simpler | Backdating by a timestamp of one's own authority |

**Choice:** (a). **Applied in the spec:** R-SIG-007.

### Q-SIG-42 · What the journal carries of signatures

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) What narrows trust: an anchor removed or switched off, material removed, a block, the switch turned off (chosen) | | A restore never brings back trust an administrator withdrew | An anchor added after the backup is lost |
| (b) Nothing | | Simple | A restore revives a withdrawn anchor |

**Choice:** (a), the rule of [authorization.md](authorization.md) R-AUTHZ-031. Which changes of an anchor narrow is
[Q-SIG-8420](#q-sig-8420--an-anchors-change-is-journaled-unless-it-only-adds-and-the-replay-cuts-the-anchor)'s, what of a refresh of the
public root [Q-SIG-8430](#q-sig-8430--after-a-restore-a-public-root-that-a-later-refresh-narrowed-is-out-of-use-until-a-refresh-succeeds)'s. **Applied in the spec:** R-SIG-039, R-SIG-041.

### Q-SIG-43 · The contract gains a signature method every format implements, at version 8

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Format.Signatures()` with `Base` returning nil and `Register` refusing nil; `ContractVersion` 8 (chosen) | | "A format without the declaration does not build" (r5) holds at start and in the tests | Every format changes in one change |
| (b) An optional interface | | No version change | A format that forgets it passes silently |

**Choice:** (a). **Applied in the spec:** R-SIG-022; [ADR-228](../decisions.md#adr-228--the-format-contract-declares-every-formats-signatures-and-a-signature-is-never-a-version).

### Q-SIG-44 · The API and the screens

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Signatures as a resource of a version and of a file; a member `signatures` with the badge's state; a fourth settings page; a third dashboard view; a section in a project's settings (chosen) | | The places users already read; plain path one badge, details one click | Three new screens |
| (b) Signatures only in the details of a file | | Fewer screens | No badge in lists |

**Choice:** (a). **Applied in the spec:** R-SIG-034 to R-SIG-038; [api-and-ui.md](api-and-ui.md) R-UI-002, R-UI-158.

### Q-SIG-45 · The bounds and their defaults

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 256 KiB an object, 32 per subject, chains of 8, 5 s a check, 8 GiB of content (chosen) | | Above every real signature seen (a NuGet `.p7s` with its chain about 20 KiB), below what hurts a worker | A larger real object needs the setting raised |
| (b) No bounds beyond the libraries' | | Nothing to tune | A crafted object reaches the worker's memory |

**Choice:** (a). **Applied in the spec:** R-SIG-013, R-SIG-040.

### Q-SIG-46 · The three ways are tested with real signatures made in process

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The tests make each signature with the ecosystems' libraries and a virtual Sigstore of their own (chosen) | | Real signatures at the unit tier, milliseconds, no service | The real clients are not run |
| (b) A Sigstore stack and a CA in the test cluster | | Real services | Minutes per leg; against "Tests stay runnable" |
| (c) Recorded fixtures | | Fast | Certificates expire; nothing tests the ways of a private CA and Sigstore |

**Choice:** (a). **Applied in the spec:** R-SIG-042.

### Q-SIG-47 · A detector names paths, the core resolves them in the event's repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: R-SIG-022
names a `SignatureEvent` and a candidate with a 32-byte subject, but a generic file's signature can be committed before the file, a
Debian `Release.gpg` before its `Release`, and an npm bundle names its tarball by path; a detector runs no SQL.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A candidate names its object, subject and signed content by a path of the event's repository, a blob's digest or bytes; the core resolves paths in that repository only and drops one whose path holds nothing, which the other side's commit names again; the event carries the content, bounded, from the spool or the object store; a detector's error is logged and never fails a commit; a file Quader derived is not asked (chosen) | `SignatureCandidate.SubjectPath` and `Part`, `SignatureEvent.Content` | A detector stays pure; "never follow a reference out of the request's repository" holds in one place; either order works without a placeholder row; an upload never fails because a signature does not parse | A signature whose subject is not stored has no row until it is |
| (b) A row with a placeholder subject that a later commit fills | | A row from the first commit | A zero digest in a key; every subject's commit must search for placeholders |
| (c) Give the detector a read-only item lookup | | Simple to write | A format reaches storage, against R-ARCH-008 |

**Choice:** (a). A batch replaces the attachments its carrier item (or stored document) and its named locations had, so a replaced file,
a moved tag and a refilled document leave no stale attachment (R-SIG-004). **Applied in the spec:** R-SIG-022, R-SIG-032;
[architecture.md](architecture.md) R-ARCH-008.

### Q-SIG-48 · An OCI signature's object is its manifest, and signed content has a locator

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: the table
of R-SIG-003 keys an object by its own SHA-256 and allows a locator "a layer index"; a referrers tag's index names a referrer by its
manifest's digest, not by its layer's; the candidate's `SignedContent` has no column.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The object of an OCI signature is the manifest that carries it, the part is the layer index; a NuGet signature is the entry `entry:.signature.p7s` of the package with the entry's own SHA-256; the signed content is stored as `content_sha256` and `content_locator` (`unsigned`, `cleartext`, `entry:<name>`), and a message (npm) as `signed_digest` (chosen) | | A referrer and the referrers tag that lists it reach one signature row, without reading a layer at commit; the read finds what to hash without guessing from the format | The read follows the manifest to its layer |
| (b) The object is the layer blob | | The envelope's own digest | The referrers tag cannot name it without reading the manifest; one signature becomes two rows |
| (c) No column for signed content; the read derives it from the scheme and the format | | Fewer columns | Ansible's MANIFEST.json, Debian's cleartext and NuGet's unsigned view would be rules of the read per format |

**Choice:** (a). **Applied in the spec:** R-SIG-003, R-SIG-023.

### Q-SIG-49 · An object above the bound is recorded and born malformed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: R-SIG-013
says an object above `signatures.max_object_size` is `malformed` (`limits_exceeded`), while the table of R-SIG-003 bounded `size` to
256 KiB, so the row could not exist.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `size` has no upper bound; a stored file above the bound gets its row with a signature born `malformed`, `limits_exceeded`, not due; `raw` keeps its bound, and a document entry above it is not kept (chosen) | | The details can say "Signature could not be read" as R-SIG-013 says; nothing is read | A row for something never read |
| (b) Drop it | | No row | A signature that is there is shown as none |

**Choice:** (a). **Applied in the spec:** R-SIG-003.

### Q-SIG-50 · npm's registry signature has its message as its subject

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: npm's
registry signature signs `<name>@<version>:<integrity>`; a remote's document is stored before its tarball, whose SHA-256 is then not
known (the document names the SHA-512).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The subject row is the SHA-256 of the message, `subject_name` is `<name>@<version>`, and `signed_digest` is that digest (chosen) | | Known at the fill; the key checks the stored digest without the tarball; the message binds the tarball by its integrity | A version's page finds the row by its name, not by its tarball's blob |
| (b) Wait for the tarball and use its SHA-256 | | One join by blob | No row for the versions nobody downloaded; the document's signatures are not where its versions are |

**Choice:** (a). **Applied in the spec:** R-SIG-028.

### Q-SIG-51 · A remote's npm attestations are stored at the path of their endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The canonical path of a version's attestations document is `-/npm/v1/attestations/<name>@<version>`, the endpoint's path (chosen) | | npm's canonical paths are its protocol paths; the detector and the endpoint name one path | The document is under `-/`, not under the package's path |
| (b) Below the package, `<name>/-/<basename>-<version>.attestations` | | Beside the tarball | A path no client requests |

**Choice:** (a). The package that builds the endpoint stores the document there. **Applied in the spec:** R-SIG-028.

### Q-SIG-52 · The origin is recorded at every file a client sent

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every file of an upload that the client sent records the origin; a file Quader derives from it (`Generated`) records none (chosen) | | The origin says who sent the bytes; a derived file's bytes are Quader's | A derived file's origin is read at its lead |
| (b) Every committed file of an upload, derived ones included | | One row per item | Claims a client wrote bytes it did not |

**Choice:** (a). **Applied in the spec:** R-SIG-010.

### Q-SIG-53 · The signing key is ECDSA P-256 or P-384; npm signs with P-256 only

Status: **Decided by the owner on 2026-12-23** (package SRL-SIGNKEY-1, SR-145): "Option A passt für mich", from the three options of
that day below. It reverses the RSA part of the development agent's decision of 2026-12-09, which had followed the owner's remark: "Das hier
ist OpenSource, Free 4 all, es gibt keine "Firma", aber ich hoffe natürlich dass es andere Firmen nutzen werden. Diese können dann ggf.
auch interne Zertifikate ausstellen."

Context, verified on 2026-11-21: npm's client accepts registry keys of the type `ecdsa-sha2-nistp256` only (npm's documentation); sigstore-go
accepts a certificate authority's leaf only with the extended key use `codeSigning` (`pkg/root/certificate_authority.go`); cosign matches the
identity against the alternative names; cert-manager issues ECDSA keys of 256 bits and the usage `code signing` (its API reference). The
owner's Q-SIG-13 (a) names one identity "for attestations, OCI and the npm registry key". Verified on 2026-12-09: the verifier of a
certificate's key in sigstore v1.11.1 (`pkg/signature/algorithm_registry.go`, `GetDefaultPublicKeyDetails`) takes ECDSA P-256 with SHA-256,
P-384 with SHA-384, and RSA PKCS#1 v1.5 of 2048, 3072 and 4096 bits with SHA-256, and sigstore-go v1.4.0 loads that default (Quader's own
check takes more, [Q-SIG-8750](#q-sig-8750--a-sigstore-signature-is-verified-with-the-hash-its-signer-used)); npm 11.21.3
(`lib/utils/verify-signatures.js`) reports every package without a registry signature as missing, exit 1, while the registry lists keys.
Between 2026-12-09 and 2026-12-23 the key could also be RSA of 2048, 3072 or 4096 bits, for a CA whose profile issues RSA leaves only.

The question of 2026-12-23, whether Quader keeps making and accepting RSA keys for its own identity:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) ECDSA P-256 or P-384 only (chosen by the owner) | **Key type** has two entries; an RSA key is refused at the request, the import and from the Helm values, with a sentence that names the accepted types | No RSA where no client forces it; code and a second behaviour less; only Quader's key is restricted, a CA whose own key is RSA still issues | A CA team whose code-signing profile allows RSA keys only must add an ECDSA profile, or that installation signs nothing |
| (b) Quader makes ECDSA only and takes a brought RSA key of 3072 or 4096 bits | An import or an existing Secret may hold one | Nobody is locked out | All the RSA code stays for a rare case; such a key passes through a browser or a disk |
| (c) The decision of 2026-12-09 kept as an accepted exception | RSA for the identity recorded on the security page | No work | An exception no client forces, down to 2048 bits |

The options before it, of 2026-11-21 and 2026-12-09:

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An ECDSA P-256 key; a leaf with `codeSigning` and an alternative name | One key for npm and for the attestations | Every verifier involved takes it; cert-manager issues it with two values | A CA that issues RSA code-signing certificates only must add an ECDSA profile, or the installation signs nothing |
| (b) P-256, P-384 or RSA; npm signs only with P-256 (chosen on 2026-12-09, without RSA since 2026-12-23) | | Any profile of an organization's CA fits | With another key the local npm packages stay unsigned, against the purpose of Q-SIG-10; two behaviours to explain |
| (c) The certificate for the attestations and a second key that Quader makes for npm | | Any algorithm for the certificate | Two identities, against Q-SIG-13 |

**Choice:** (a) of the owner's question. An identity's key is ECDSA P-256 (SHA-256) or P-384 (SHA-384); the certificates of the CA above it
may have keys of any type `crypto/x509` verifies. The rule is the signing identity's, not a general one. With a key other than P-256 the npm packages carry no registry signature and the keys
document lists no key of that identity; the identity page says so. While the current identity's key is not P-256 the keys document is
empty and no document serves Quader's npm signatures, also not those of a previous P-256 identity: npm would report every version
published since as missing beside them. **Applied in the spec:** R-SIG-045, R-SIG-046, R-SIG-047, R-SIG-048, R-SIG-050, R-SIG-052,
R-SIG-056, [Q-SIG-425](#q-sig-425--the-key-requests-type-is-chosen-behind-more-options-p-256-in-the-field-p-384-to-choose) to Q-SIG-428,
Q-SIG-2201, Q-SIG-2202; [ha-and-helm.md](ha-and-helm.md) R-HA-071; [artifact-signatures.md](../security/artifact-signatures.md) H-2886.

### Q-SIG-54 · Where the key lives in each way, and the Helm values win

Status: **Decided by the development agent** — selected from the options below, within the owner's reading r8 ("Helm wins"); it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The Helm way: a Secret, existing or issued by cert-manager, mounted into the worker pods only, the key never in the database; the upload: sealed in the database by the key ring; while the values name an identity it is the installation's, an upload is refused and a stored one unused (chosen) | | The Secret way keeps the key out of the database, the backups, `api` and `packages`; cert-manager renews it; declarative | An uploaded key can be opened by every role that holds the key ring and the database ([H-1188](../security/artifact-signatures.md#h-1188--an-uploaded-identity-can-be-opened-by-every-role-that-holds-the-key-ring-and-the-database)) |
| (b) Both ways stored in the database: the chart's pair copied in, sealed | | One code path | The Secret's key lands in the database and in every backup |
| (c) The upload wins over the values | | The administrator's latest word counts | Against r8; a value of the chart overridden without a trace in Git |

**Choice:** (a). **Applied in the spec:** R-SIG-046, R-SIG-047, R-HA-071.

### Q-SIG-55 · The upload is a certificate request for a key Quader makes; an import is a detail

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Quader makes the key and a request; the administrator uploads the certificate the CA issued; an import of a key and its certificate behind **More options** (chosen) | | The plain path moves no secret through a browser or onto an administrator's disk; every CA takes a request | Two steps with the CA between them |
| (b) Only an upload of key and certificate (PEM or PKCS#12) | | One step | The private key passes the browser and the `api` role; a key file lies somewhere |
| (c) Only the request | | Simplest and safest | A CA that hands out key and certificate together, or a key from another installation, cannot be used |

**Choice:** (a). **Rationale:** simple by default, details on demand ([CLAUDE.md](../../CLAUDE.md#product-simple-by-default-details-on-demand));
Debian's keys are generated by Quader the same way, with an import beside it. **Applied in the spec:** R-SIG-047, R-SIG-056.

### Q-SIG-56 · Only the worker holds the key, and a job signs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It refines Q-SIG-13
(a), "the key only in worker pods".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The worker alone, by the job `signing` right after the commit (chosen) | | `packages`, which reads clients' uploads, and `api`, which serves the UI, never load the key; one place signs, as Debian's index build does | A just-published npm version is without its signature for about a second (R-SIG-050) |
| (b) The role that answers the upload signs at the publish | | No window | The key in every `packages` and `api` pod, the processes that read hostile uploads |
| (c) Both | | | Both exposures |

**Choice:** (a). **Applied in the spec:** R-SIG-049.

### Q-SIG-57 · A new key is announced before it signs, old npm signatures stay, attestations are made again

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context, verified on 2026-11-21 in pacote: npm compares a version's publish time with its key's `expires`, an expired key aborts the run, and a
signature whose key the keys answer lacks aborts it too; a registry that offers keys makes every unsigned package "missing".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A new identity is listed for `announce_period` while the old one signs; the switch gives the old one its expiry; old npm signatures stay valid and are not made again; attestations are made again; no keys while none is current (chosen) | | No cache of the keys document meets a signature it cannot check; nothing of npm is re-signed; an installation that stops signing reads as one without keys, not as one with missing signatures | Ten minutes before a new key signs; attestations rewritten per rotation |
| (b) The switch at once | | Simpler | A cache that holds the old keys document meets a new signature, and npm aborts the whole run |
| (c) Re-sign every npm version and attestation on every rotation, one key listed | | One key in the answer | A revision of every package per rotation, for nothing: npm accepts the old key with its expiry |

**Choice:** (a). The first identity of an installation is current at once: there is no other to sign meanwhile. **Applied in the spec:**
R-SIG-045, R-SIG-048.

### Q-SIG-58 · npm: Quader signs the versions of local repositories only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Local versions; a remote's keep their upstream's signatures; a virtual's are its winning member's (chosen) | Stage 1's R-SIG-028 stands | Upstream signatures stay verifiable against the upstream's key; Quader vouches only for what it serves as its own | — |
| (b) Re-sign a remote's versions with Quader's key too | | One key for everything | Hides the upstream's signature and binds npmjs's packages to Quader's key; Quader would vouch as a registry for what it fronts |

**Choice:** (a). **Applied in the spec:** R-SIG-050.

### Q-SIG-59 · npm: signed right after the publish, and what was stored before by a background pass

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A job right after the commit; discovery signs what was published before the identity existed (chosen) | | Every local version ends signed; a publish is visible at once as R-NPM-010 requires | A second or so without a signature after a publish; minutes of backlog after the first identity |
| (b) Hold a version out of the documents until it is signed | | No version reads missing | A pipeline that publishes and installs at once does not find its version |
| (c) Sign new publishes only | | No backlog | Older local versions read missing for ever, through every virtual repository with a remote |

**Choice:** (a). **Applied in the spec:** R-SIG-049, R-SIG-050.

### Q-SIG-60 · npm: Quader's attestations are not served through npm's attestations endpoint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context, verified on 2026-11-21 in pacote 22.0.1 and sigstore-js: npm verifies attestations with sigstore-js's defaults, one transparency-log
entry and, for a certificate, one certificate-transparency entry, against the public Sigstore trust root fetched from its own TUF mirror only;
a keyed publish attestation's key expiry is compared with its first log entry's time, and a bundle without one fails outside npm's error
handling.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not in `dist.attestations` and not at npm's endpoint; through the API and a download, verified with cosign (chosen) | | No npm client fails on Quader's bundle | npm users verify the receipt with cosign, not with npm |
| (b) As npm's publish attestation signed with the registry key | | `npm audit signatures` would read it | Needs an entry in the public log; npm's run fails without one |
| (c) As a provenance attestation | | | npm verifies provenance only against the public Sigstore |

**Choice:** (a). **Applied in the spec:** R-SIG-044, R-SIG-054.

### Q-SIG-61 · The statement: in-toto v1 with a receipt predicate of Quader's own, without trust states

Status: **Decided by the development agent** — selected from the options below, within the owner's list of Q-SIG-11 (a); it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An in-toto v1 statement with the predicate `receipt v1`: the receipt, the origin, the integrity states, the malware and the vulnerability snapshots with their dates (chosen) | | Every field stays true or carries its date; the owner's list | A predicate no tool knows; consumers write their policy against it |
| (b) SLSA's Verification Summary Attestation (`https://slsa.dev/verification_summary/v1`, read 2026-11-21) | A known predicate for "a verifier checked this artifact against a policy": verifier, policy, `PASSED` or `FAILED`, verified levels | Tools know it | Its result needs a policy, which stage 3 brings; its levels are SLSA's; receipt and origin have no field |
| (c) Also the trust states | | Complete | Recomputed on every anchor change; a signed copy contradicts the screens |

**Choice:** (a). The development agent would revisit (b) at stage 3: a gate that passes an artifact may issue a verification summary beside
the receipt. Revisited at stage 3 and kept: no verification summary
([Q-SIG-92](#q-sig-92--no-verification-summary-of-the-gates-decision)). Of the origin of an upload the statement holds the kind of account
alone (Q-SIG-2246). **Applied in the spec:** R-SIG-051.

### Q-SIG-62 · The envelope: a Sigstore bundle with a DSSE envelope and the leaf certificate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A Sigstore bundle v0.3 with a DSSE envelope and the leaf; the chain in the trusted root Quader serves (chosen) | cosign 3's own form | `cosign verify-attestation --trusted-root` verifies it offline (cosign 3.1.4's source); made by a library already in the build | A verifier needs Quader's trusted root file |
| (b) The bundle with the chain | | Only the root to hand out | sigstore-go refuses it unless its verifier opts in; cosign takes it only with `--allow-certificate-chain` (3.1.3 and later) |
| (c) The older cosign layout, an `.att` tag with the chain in annotations | | Older cosign reads it | Verified only through flags cosign deprecated and removed on its main branch |
| (d) A Notary Project signature over an attestation artifact | | Notation users verify | Notation carries no predicate; two signatures per attestation |

**Choice:** (a). **Applied in the spec:** R-SIG-052.

### Q-SIG-63 · No transparency log and no timestamp authority in stage 2

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Put to the owner as a
question, because his own Sigstore (Q-SIG-15) could provide both.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Neither; attestations are made again when the identity changes (chosen) | | No outbound request per attestation; works without internet and without a further service | The time is Quader's claim, and Sigstore's policy-controller in bundle mode cannot verify ([H-1189](../security/artifact-signatures.md#h-1189--the-time-and-the-facts-of-an-attestation-are-quaders-own-claim)) |
| (b) An optional RFC 3161 private timestamp authority | | A proven time; policy-controller verifies; no rewrite on a renewal | A request per attestation to the authority, a million at the first identity |
| (c) A log entry in a private Sigstore | | Evidence of the log | Needs a private Sigstore in operation, which is asked back to the owner |

**Choice:** (a). The development agent would revisit it when the owner's own Sigstore runs. **Applied in the spec:** R-SIG-048, R-SIG-052.

### Q-SIG-64 · An attestation is made after the first verdicts, and made again on a change of malware state or identity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) After the checks' first verdicts or a bound of an hour; again on a change of the malware state, of the identity, on a retirement; not on vulnerability or anchor changes (chosen) | | Most artifacts are signed once, with real verdicts | The vulnerability snapshot ages, named so |
| (b) At once at the commit | | Fast | Almost every attestation says "pending" |
| (c) Again on every change, vulnerabilities included | | Always current | Signs most versions every day |

**Choice:** (a). **Applied in the spec:** R-SIG-053.

### Q-SIG-65 · Attestations live in the store of stage 1; OCI as a referrer, every other format through the API

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It widens the
exception of [Q-SIG-22](#q-sig-22--the-original-of-a-signature-that-is-no-item-is-kept-in-postgresql-bounded) to INV-4.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The store of stage 1, the bundle bounded in PostgreSQL; OCI as a referrer; every other format through the API and a download (chosen) | | One model; attachments go with their items; nothing in a user's tree | About 2.5 KiB per artifact in PostgreSQL, 3 GB per million |
| (b) A sibling file in the repository | | The format's client downloads it | Clutters a generic tree, may take a user's name, is read as a publisher's signature by R-SIG-032; npm and NuGet have no place for a file beside a version |
| (c) Each bundle as a blob in the object store | | INV-4 to the letter | A million objects of 2.5 KiB, the reason Q-SIG-22 rejected it |

**Choice:** (a). **Applied in the spec:** R-SIG-054; [README.md](README.md) INV-4.

### Q-SIG-66 · Quader's referrer never stands where cosign would stop reading an older signature

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Put to the owner as a
question, because a client's limit decides it (his rule of 2026-11-19).

Context, verified on 2026-11-21 in the source of cosign 3.1.4 and go-containerregistry 0.22.1: cosign lists every referrer, keeps each
whose single layer is a Sigstore bundle whatever its predicate, and reads the older tags `sha256-<hex>.sig` and `.att` only when it found no
bundle at all, counted before verification and before `--type`; go-containerregistry reads the referrers tag only when the referrers API
answers 404, 400, 406 or something that is no index. A bundle of Quader's beside an older cosign signature therefore makes `cosign verify`
of the publisher fail with "no matching attestations". Notation asks only for its own artifact type and is not affected.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Always a referrer | | cosign and cluster engines find every image's attestation | A publisher's older cosign signature or attestation becomes unverifiable for stock cosign, through every repository that holds the image, against r7 ("nothing breaks an upstream signature") |
| (b) A referrer only where the referrers answer is the API's own and no `.sig` or `.att` tag stands for the digest; otherwise the API; removed when such a tag arrives (chosen) | | Nothing of a publisher's breaks; most images carry the referrer | An image with an older cosign signature gets the attestation through the API only, and a cluster policy that demands both cannot be met with stock cosign (R-SIG-054) |
| (c) Never a referrer; the API only | | Nothing can break | No cluster engine finds an attestation, against "for an image as a referrer" (Q-SIG-11) |
| (d) A referrer of a media type of Quader's own, which cosign does not read | | Nothing breaks; always attached | No engine finds it; verifying needs a download and `cosign verify-blob-attestation --digest` |

**Choice:** (b). **Applied in the spec:** R-SIG-044, R-SIG-054, R-SIG-056. The planner's finding was confirmed with the real cosign 3.1.4
on 2026-11-21 (package 3, R-SIG-054): a bundle referrer beside an older `.sig` tag makes `cosign verify --key` fail, and only the deprecated,
hidden flag `--new-bundle-format=false` restores the older reading, which a verifier cannot be expected to know.

### Q-SIG-67 · The format names what Quader attests, and the contract rises to version 10

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `AttestationSubjects` of the adapter and `Attests` of the declaration; check 18 holds them; `ContractVersion` 10 (chosen; written as 9 before the gate of stage 3 took 9, Q-SIG-132) | | A future format attests from its first day (the owner's r5); signature carriers stay out | Every format changes again |
| (b) A core rule: every file item of a version | | No contract change | OCI's layers, npm's provenance bundle and every signature carrier would be attested; generic files have no version |
| (c) Lead items only | | Simple | NuGet's `.snupkg` and an OCI image's tag-less manifests pulled by digest fall out; generic has no lead |

**Choice:** (a). **Applied in the spec:** R-SIG-044. The method's shape as built: [Q-SIG-180](#q-sig-180--the-format-is-asked-what-it-attests-when-the-job-signs-for-stored-items-with-the-host).

### Q-SIG-68 · Ansible Galaxy: Quader does not sign local collections in stage 2

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Put to the owner as a
question: by the measure of Q-SIG-10 a check by one command exists (`ansible-galaxy collection verify --keyring`), but he named Debian and npm.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No registry signature; the archives get the receipt attestation (chosen) | | No key lifecycle per Ansible repository; [Q-ANS-14](formats/ansible.md#q-ans-14--signatures-pass-through-quader-signs-nothing-and-verifies-nothing)'s revisit condition (a client of the owner sets `--keyring`) is not met | A team that sets `--keyring` gets no signature of Quader's |
| (b) Sign with an OpenPGP key per repository as a signing service, entries with `signing_service` in `signatures[]`, as Debian keeps its keys | | One command checks it | Debian's key lifecycle a second time; `ansible-galaxy` checks only with a keyring the user sets, so no client asks by default |

**Choice:** (a). **Applied in the spec:** R-SIG-044.

### Q-SIG-69 · Debian: the repository keys get no certification by the identity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No certification; the per-repository keys stay as built (chosen) | | apt trusts a key by `Signed-By` or its keyrings and reads no certification on a key (apt's `sources.list(5)` and `apt-secure(8)`, read for stage 1's research); an X.509 identity cannot certify an OpenPGP key without an OpenPGP key of its own | — |
| (b) An OpenPGP key of the installation certifies every repository key | | A chain of trust in OpenPGP's sense | No client reads it; a second installation key to rotate |

**Choice:** (a). **Applied in the spec:** R-SIG-044.

### Q-SIG-70 · The signing identity is a section of the Signatures settings page

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first section of Admin area › Settings › Signatures (chosen) | | One page for an administrator's trust work: the private CA as an anchor and Quader's certificate of the same CA side by side | A longer page |
| (b) A page of its own, **Signing** | | Shorter pages | One more entry for one card |
| (c) Under System, beside the key ring | | Near the keys | Trust is a setting (Q-SIG-39) |

**Choice:** (a). **Applied in the spec:** R-SIG-056; [api-and-ui.md](api-and-ui.md) R-UI-002.

### Q-SIG-71 · The client setup gains a tab Verify while an identity is current

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tab `verify` in the client setup, only while an identity is current (chosen) | | Where a user reads how to work with a repository; absent when there is nothing to check | One more tab |
| (b) Text on the admin page only | | Fewer places | A plain user never sees it |
| (c) The manual only | | | Not found where it is needed |

**Choice:** (a). **Applied in the spec:** R-SIG-055, R-SIG-056; [api-and-ui.md](api-and-ui.md) R-API-030.

### Q-SIG-72 · The trusted root and the chain are public

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Anonymous (chosen) | | Admission controllers and pipelines fetch it without a credential; it is public material, like a CA certificate | It names the private CA's subject to whoever reaches the API |
| (b) For readers of some repository | | Hidden | A cluster needs a token for a public certificate |

**Choice:** (a). **Applied in the spec:** R-SIG-052, R-SIG-055.

### Q-SIG-73 · A hardware or cloud key store is not in scope

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Q-SIG-13 (c), a KMS
or HSM, was not the owner's choice.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not now: the key in memory and in a Secret or the database; sigstore-go's `Keypair` is an interface, so a store can join later (chosen) | | No integration per product | The key can be copied by whoever reads it ([H-1192](../security/artifact-signatures.md#h-1192--the-signing-key-is-in-memory-and-in-a-secret-or-the-database-not-in-hardware)) |
| (b) PKCS#11 or a cloud KMS now | | The key never leaves hardware | One integration per product; npm's signature needs raw ECDSA from it too |

**Choice:** (a). **Applied in the spec:** R-SIG-045.

### Q-SIG-74 · A restore keeps the uploaded identity, also in another installation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Kept (chosen) | | A recovery signs on at once, as the installation's ID stays (R-BAK-022) | A copy restored for a test signs as production until removed ([H-1191](../security/artifact-signatures.md#h-1191--a-restore-carries-the-uploaded-identity-into-whichever-installation-restores-it)) |
| (b) Set aside after every restore until an administrator confirms | | No copy signs unnoticed | A recovery stops signing, and npm packages read missing until someone confirms |
| (c) Never in a backup | | | A recovery loses the identity; the backup is incomplete |

**Choice:** (a). **Applied in the spec:** R-SIG-059.

### Q-SIG-75 · The gate is a setting of the repository alone

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the owner chose "per repository a detail setting" (Q-SIG-9 (b)) and did not choose "a switch of the installation" (Q-SIG-9 (c),
against it: "most public packages are not publisher-signed"). The malware gate has an installation switch because the owner asked for one
("Es muss im Admin-Bereich einen Schalter geben", R-MAL-019); for signatures he did not.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository's setting alone (chosen) | `signatures.onlyVerified` and `signatures.anchors` per repository | The owner's words; a team gates the repository it curates and nothing else changes; one place to read | An administrator who wants every repository gated sets each one |
| (b) Also an installation switch, as the malware gate's | Every repository gated at once | One place | The owner did not choose it, and most public packages carry no publisher signature: every remote of npmjs or Docker Hub would refuse most of its content |
| (c) Also a project default that its new repositories take | A project's repositories gated by default | Fewer clicks for a curated project | A second place a setting comes from; "simple by default" (CLAUDE.md) |

**Choice:** (a). The development agent would revisit (c) when a project wants every repository gated and sets them one by one. **Applied in
the spec:** R-SIG-061, R-SIG-077.

### Q-SIG-76 · "Verified" is the badge's verified states, and any anchor includes the shipped public ones

Status: Decided by the development agent; **confirmed by the owner on 2026-11-22**.

Its entry in the decision log: [ADR-231](../decisions.md#adr-231--a-repository-can-serve-only-artifacts-with-a-verified-signature-a-gate-at-download-for-every-format-judged-from-stored-verdicts-and-failing-closed).

Context: the shipped anchor `sigstore-public` trusts every identity of the public Sigstore (R-SIG-017), where anyone with an e-mail address or
a CI job of a public forge can sign; npm's provenance is verified against it. The owner's words: "only artifacts with a verified signature,
optionally of chosen anchors".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) What reads **Verified · public** or **Verified · internal** passes; chosen anchors narrow (chosen) | The gate equals the badge | The owner's words to the letter; what shows a green shield is what passes, so a user can predict the gate from the screen | Without chosen anchors, a signature of any identity of the public Sigstore passes (H-1194); the setting says so and offers the choice of anchors beside it |
| (b) Without chosen anchors only **Verified · internal** passes; public anchors only when chosen | A gate that never trusts strangers by default | Stronger by default | An artifact that shows **Verified · public** is refused, and nothing on the screen says why; not what "verified" means on the page |
| (c) Anchors must always be chosen | No "any" | No silent trust | Against "optionally of chosen anchors" |

**Choice:** (a), with the sentence at the setting: "This includes the public Sigstore, where anyone can sign. Choose anchors to accept only
your own signers." **Applied in the spec:** R-SIG-061, R-SIG-062, R-SIG-074;
[H-1194](../security/artifact-signatures.md#h-1194--a-gate-that-accepts-any-anchor-passes-what-any-identity-of-the-public-sigstore-signed).

### Q-SIG-77 · Chosen anchors are named by scope and key, and the anchors' own restrictions narrow

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) References `<scope>/<key>` to anchors of the repository's scope; narrower signers through an anchor with a narrower restriction (a CA anchor's subject, a Sigstore identity's pattern) (chosen) | One concept: an anchor is what the installation trusts a signer by | The repository document stays readable and carries over to another installation as configuration as code (R-OPS-029); no second pattern language in a repository | "Only our project's CI jobs" needs an anchor with that pattern, which an administrator adds, or an Owner while project anchors are allowed |
| (b) Anchor IDs | Exact rows | A re-created anchor is not accepted by accident | Numbers in a document meant to be written by hand and copied between installations |
| (c) Anchors and an identity pattern per repository | A gate narrows the signer itself | No anchor needed per team | A second place where trust is decided, which the anchors' page does not show, and a pattern an Owner could widen |
| (d) Anchor kinds | "Only CA signatures" | Simple | Says nothing about who signed |

**Choice:** (a). A reference to a removed anchor stays and matches nothing (fail closed). An anchor re-created under the same key is accepted
again, as its material can be edited in place anyway (R-SIG-034). **Applied in the spec:** R-SIG-061.

### Q-SIG-78 · Only a publisher's signature or a provenance passes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It follows the
owner's decision Q-SIG-1 ("the icon stands for what proves the publisher's origin; a registry's signature is in the details").

Its entry in the decision log: [ADR-231](../decisions.md#adr-231--a-repository-can-serve-only-artifacts-with-a-verified-signature-a-gate-at-download-for-every-format-judged-from-stored-verdicts-and-failing-closed).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The roles `publisher` and `provenance`, the badge's; never a registry's signature alone, never an attestation, never Quader's own (chosen) | | The gate passes what the icon shows; npm's and nuget.org's registry signatures are on every package of those registries and would pass everything a remote of them stores | A NuGet package that only nuget.org signed is refused |
| (b) Also a registry's signature | | More passes | A gate on a remote of npmjs would only say "came from npmjs", which the remote's own TLS fetch says already |
| (c) Per repository, which roles count | | Flexible | A detail of a detail; nobody but an expert could set it |

**Choice:** (a). Quader's own npm signature and receipt attestation never pass, also when your CA that certified Quader's identity is an
anchor: Quader signs everything it receives (R-SIG-044), so its statement would pass everything; the gate leaves out every signature with
`identity_id` set. **Applied in the spec:** R-SIG-062.

### Q-SIG-79 · The gate acts at download for every format, not at upload

Status: Decided by the development agent; **confirmed by the owner on 2026-11-22**.

Its entry in the decision log: [ADR-231](../decisions.md#adr-231--a-repository-can-serve-only-artifacts-with-a-verified-signature-a-gate-at-download-for-every-format-judged-from-stored-verdicts-and-failing-closed).

Context, per format: OCI's signatures are pushed after the image (cosign and Notation name the pushed digest); a generic file's signature is a
file of its own and an Ansible version's arrives through the management API (R-SIG-031); only npm's provenance (in the publish) and NuGet's
signature (inside the package) come with the upload, and the integrity check runs in the worker after the commit (R-SIG-011).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) At download, for every format (chosen) | An upload is stored; its download is refused until it is signed | One mechanism for every format and every class, the place the malware gate and the vulnerability block act; a pipeline pushes, signs, and its deployment pulls | Unsigned content is stored and listed, refused at the download |
| (b) At upload where the protocol allows it (npm, NuGet), at download elsewhere | | The publisher learns at once | Two behaviours for one setting; a check inside the publish request, in `api` and `packages`, which the owner placed in the worker (Q-SIG-5) |
| (c) At upload only | | Nothing unsigned is stored | OCI, generic and Ansible could never be signed at all |

**Choice:** (a). **Applied in the spec:** R-SIG-064.

### Q-SIG-80 · Debian: the gate is not offered

Status: Decided by the development agent; **confirmed by the owner on 2026-11-22**.

Context: apt checks the signature of the index, which names each package's SHA-256, and no signature of a package (R-SIG-030); a `.deb`
carries no badge (R-SIG-009), and a Debian remote stores only releases its upstream keys signed (R-DEB-020).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not offered: the members answer `not_applicable` on a Debian repository, and the section says why (chosen) | | Nothing that cannot pass is offered; the remote's own condition on its upstream's index stays what it is | A team cannot demand through Quader that a remote's index be signed by an anchor the administrator chose |
| (b) A `.deb` passes when a covering release of the remote is verified by an anchor of the scope (the registry's signature counts, for this format alone) | The gate reads the coverage of R-SIG-030 | An administrator's anchors, not a repository writer's `deb.upstreamKeys`, decide what a gated remote serves | Against Q-SIG-1 and Q-SIG-78 for one format; local and virtual repositories sign their own indexes and could pass nothing |
| (c) Offered, and every `.deb` refused | Consistent with the badge | — | A setting that turns a repository off |

**Choice:** (a). **Applied in the spec:** R-SIG-061, R-SIG-063; [formats/debian.md](formats/debian.md).

### Q-SIG-81 · The format names what the gate judges, and the contract rises by one

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-231](../decisions.md#adr-231--a-repository-can-serve-only-artifacts-with-a-verified-signature-a-gate-at-download-for-every-format-judged-from-stored-verdicts-and-failing-closed).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A method `Gate` of the signature adapter names per item an artifact (with what covers it), an attachment, a signature file or nothing; `ContractVersion` rises by one; check 18 holds it (chosen) | | A future format is gated correctly from its first day (the owner's r5 of Q-SIG-16); signature carriers stay fetchable; the core decides, the format only classifies | Every format changes once more |
| (b) The route's kind decides, as for the malware gate | `Download` routes are gated | No contract change | An OCI tag is a `Metadata` route and would never be gated; a signature file and an OCI signature manifest would be refused, so no client could verify |
| (c) Stage 2's `AttestationSubjects` stored at the commit | | One classification | It names items of a commit, not the items a download asks for; a platform manifest covered by its index is not a subject |

**Choice:** (a). **Applied in the spec:** R-SIG-063.

### Q-SIG-82 · OCI: the gate is on manifests, an index covers its children, and an attachment is known by its content

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a signature covers a manifest's digest; `cosign sign` of a tag signs the index of a multi-platform image and its children only with
`--recursive` (cosign's `cmd/cosign/cli/sign/sign.go`, read 2026-11-21); a layer belongs to every image that names it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Manifests by tag and by digest are gated; a platform manifest passes on an index of the repository that lists it; an attachment, recognised by its content, passes; blobs are not gated (chosen) | The vulnerability block's place (R-VULN-037) | A multi-platform image signed at its index pulls; signatures and SBOMs of every image stay fetchable, so a client can verify; a runnable image under an attachment tag's name is still judged | A blob fetched by its digest alone passes (H-1196) |
| (b) Also every blob, passing when a passing manifest of the name references it | | No blob of an unsigned image | A lookup per layer request; a layer shared by a signed and an unsigned image is served anyway |
| (c) Each manifest on its own signature | | Simple | Every multi-platform image signed the usual way is refused at its platform |
| (d) An attachment by its tag's name | | No column | A runnable image tagged `sha256-<hex>` passes the gate |

**Choice:** (a). **Applied in the spec:** R-SIG-063; [formats/oci.md](formats/oci.md) R-OCI-007, R-OCI-009.

**Revised on 2026-11-30** (the security read before the beta): the content is recognised by what it holds, every layer of a type of
R-SIG-023, and no longer by the absence of a listed image layer type, under which a runnable image with an uncompressed Docker layer and a
signature's `artifactType` passed the gate and the image scanning (R-SIG-063's table; migration 00168 recomputed the stored rows).

### Q-SIG-83 · A virtual repository: its own gate and the holding member's, each in its own scope

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Both gates apply; each judges as its own repository sees the artifact, in its own project's scope; a refusal ends the walk (chosen) | | A gated member stays gated through every virtual repository, a virtual repository's gate holds all it serves (the malware setting's rule, Q-MAL-32); a gate means the same wherever its repository is read | Two judgements where two gates apply |
| (b) The virtual repository's gate only | | One judgement | A member's gate is lifted by reading it through a virtual repository |
| (c) Both, in the virtual repository's scope | | One scope | A member gated on its project's own anchor would refuse everything through a virtual repository of another project |

**Choice:** (a). **Applied in the spec:** R-SIG-065.

### Q-SIG-84 · A narrowing reaches the gate at once by subtraction, a widening after the recomputation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the trust rows lag a change of anchors by the recomputation (R-SIG-012), minutes for a million signatures (H-1175); a block is the
administrator's answer to a stolen key (Q-SIG-7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The gate takes away from a stale row the anchors that are no longer in force or were narrowed since it was computed, and applies newer blocks, from the replica's snapshot; a widening waits for the job (chosen) | Two epoch columns | A narrowing is a subtraction and needs no cryptography: it acts within seconds on every replica, also with a million rows behind; a widening that lags only refuses for a while | An anchor whose material was edited counts for nothing on older rows until the job reaches them |
| (b) The gate trusts the stored rows | | Simplest | A blocked key's artifacts are served for the minutes of the recomputation |
| (c) A row below the newest epoch is pending | | Safe | Every anchor added makes every gated download wait or fail until the job is through |
| (d) The gate runs the trust step itself | | Exact | Cryptography and anchor material on the download path |

**Choice:** (a). **Applied in the spec:** R-SIG-066.

### Q-SIG-85 · Pending: priority work and a bounded wait, then 503

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The owner decided
the same for the malware gate (Q-MAL-3).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The pending check and the remote's fetch go first; the request waits up to 25 s from its arrival, then `503` with `Retry-After`; a remote's fill is held (chosen) | The malware gate's pattern | A first pull through a gated remote usually passes in one request; npm, NuGet and apt retry the `503` themselves | Docker and `ansible-galaxy` show the `503` when the checks take longer than the wait, and work on the next try (H-1200) |
| (b) `503` at once | | Simple | Every first pull of a gated remote fails for Docker and `ansible-galaxy` |
| (c) Serve while pending | | No latency | What the gate forbids |

**Choice:** (a). **Applied in the spec:** R-SIG-067.

### Q-SIG-86 · One code for a refusal, one for pending, in the shapes that exist

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `403 signature_not_verified` with a `reason`, `503 signature_check_pending`, in each format's shape of the malware gate's answers (chosen) | | No new shape for any client; the text says the reason in plain words | A script cannot tell `missing` from `untrusted` by the code, only by the reason member where the shape carries it |
| (b) A code per reason | | Exact | Six codes each format's kit case must render |
| (c) `404` for a refused artifact | | Hides it | A user debugs a missing package that is listed |

**Choice:** (a). **Applied in the spec:** R-SIG-068.

### Q-SIG-87 · One decision, one wait, in the order of what was found before what is missing

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The three checks decide before any wait; the first refusal in the order malware found, vulnerability block, signature, malware not checked, data missing; one wait for every pending check (chosen) | | No request waits 25 s for a scan and is then refused for a missing signature; the most serious finding names the refusal; one bound for the request inside apt's timeout | The malware gate's `Check` is split into its decision and its wait |
| (b) One after the other, each with its own wait | As built for the malware gate | No change to it | Two waits can add up past apt's timeout; a refusal known at once comes after a wait |
| (c) The signature gate first | | Cheap | A refusal for a missing signature hides malware found in the same file |

**Choice:** (a). **Applied in the spec:** R-SIG-069; [malware-scanning.md](malware-scanning.md) R-MAL-013.

### Q-SIG-88 · A release per repository and artifact, by whoever triages in the security dashboard

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Q-SIG-9 named
"releases" among what the gate brings; the owner's note at the malware gate placed releases in the security dashboard ("Funde gehen in
Security-Dashboard", Q-MAL-5).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A release of one artifact in one repository, by the holders of `vulnerabilities:triage` with `read` on it or `content:metadata-read`, in the security dashboard and at the refused version (chosen) | The triage rule of R-VULN-013 | An urgent unsigned artifact does not force the gate off for the whole repository; another repository's gate is untouched | A release of an artifact whose signer was blocked serves it again, by decision |
| (b) No release: sign it or switch the gate off | | The gate means what it says | The first urgent case switches the gate off for everything |
| (c) Per digest for the whole installation, as the malware release | | One decision per bytes | A team's gate would be lifted by a decision about another repository |
| (d) By the repository's Owner | | Fast | A release weakens the gate, which the Owner may not (R-SIG-061) |

**Choice:** (a). **Applied in the spec:** R-SIG-070, R-SIG-073, R-SIG-074.

### Q-SIG-89 · Metadata documents list what the gate refuses

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The documents are unchanged, as for the vulnerability block (R-VULN-015, H-311); the download is refused with the reason (chosen) | | One rule for every block; the documents and their caches do not depend on anchors, which change; the refusal names the reason | A client that resolves a range takes the newest version and fails, instead of an older signed one (H-1199) |
| (b) Refused versions are left out of the documents | Curation | npm picks a signed version by itself | A document per gate state and caller, invalidated on every change of anchors, and a silent downgrade that nobody asked for |

**Choice:** (a). **Applied in the spec:** R-SIG-077.

### Q-SIG-90 · A preview before switching on, and an impact before a narrowing, both bounded

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository's preview applies the gate to its stored items; the impact counts the gated artifacts an anchor's or a block's change refuses; both at most 100,000 rows or items (chosen) | | Nobody locks a team out unknowingly; an administrator sees what a block costs before the incident becomes an outage | Two reads that can be large; beyond the bound the numbers are lower bounds, said so |
| (b) A count of unsigned versions only | | Cheap | Ignores chosen anchors, covering indexes and releases: not what the gate does |
| (c) No preview | | Nothing to build | The owner's concern of a team locked out |

**Choice:** (a). **Applied in the spec:** R-SIG-071, R-SIG-072, R-SIG-074.

### Q-SIG-91 · No report mode: the preview shows what the gate would refuse

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The malware gate has
none either (Q-MAL-36); the catalog entry BEYOND-019 names "off, audit or enforce".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) On or off; the preview before switching on, and stage 1's display and alarm, which already record every state (chosen) | | One meaning of "on"; what an audit mode would record, stage 1 shows | A team cannot watch real requests being "would-be refused" |
| (b) A third value `report` that records would-be refusals and serves | | Measured on real traffic | A third state per repository to explain, and a gate that looks on and is not |

**Choice:** (a). **Applied in the spec:** R-SIG-061, R-SIG-077.

### Q-SIG-92 · No verification summary of the gate's decision

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It is the revisit
Q-SIG-61 named for stage 3.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) None: the receipt attestation stays as it is and carries no decision of the gate (chosen) | | The decision follows the anchors and changes with them; a signed "passed" would contradict the screens after the next change, as the trust state would (Q-SIG-61); a consumer checks the original signatures itself | A cluster cannot demand "passed Quader's gate" by a signature |
| (b) SLSA's verification summary for every artifact that passes | | Policy engines know it | Made again on every change of anchors; "passed" stays signed after a block |

**Choice:** (a). **Applied in the spec:** R-SIG-077.

### Q-SIG-93 · A project anchor counts for the gate of its project's repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The administrator
decides whether project Owners add anchors (the owner's r4 of Q-SIG-16, default off).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) While project anchors are allowed, a project's anchors are in "any anchor" of its repositories and can be chosen (chosen) | The switch's meaning: the project's anchors apply to its repositories | A team that signs with its own key gates its own repository; with anchors chosen by an administrator an Owner cannot add its own (a weakening) | Under "any anchor" an Owner's own anchor lets the Owner's signatures pass the gate (H-1195) |
| (b) Never for a gate | | An Owner never passes the gate by itself | The administrator's switch would mean less for the gate than for the badge |
| (c) Only when chosen explicitly | | Visible | "Any" and a list would not be ordered by inclusion, so neither direction of a change would be a clear narrowing |

**Choice:** (a). **Applied in the spec:** R-SIG-061;
[H-1195](../security/artifact-signatures.md#h-1195--under-any-anchor-a-project-owners-own-anchor-passes-the-gate-of-its-projects-repositories).

### Q-SIG-94 · The Bastion learns a narrowing as content entries for the gated repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A removed or narrowed anchor, a block and project anchors switched off yield `content` for every repository whose gate is on; a withdrawn release for its repository (chosen) | The feed of R-BAS-015 | A Bastion stops serving its copy of what the main installation now refuses at its next feed read; only gated repositories are emptied | A block empties the caches of every gated repository, also of artifacts the block does not touch |
| (b) None; the Bastion learns at its revalidation | As for the malware switch (H-1102) | No cache emptied | A stolen key's artifacts are served by Bastions for up to ten minutes after the block |

**Choice:** (a). **Applied in the spec:** R-SIG-075; [bastion.md](bastion.md) R-BAS-015.

### Q-SIG-95 · No end-to-end case, one measurement by hand

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The gate tested at the unit tier and against the stack; the answers' shapes by the kit; the real clients measured once by hand (chosen) | | The gate is the same for every format and adds nothing to any format's leg ("Tests stay runnable"); the answers' shapes are the malware gate's, which real clients were read for | No pipeline runs `docker pull` against a gated repository |
| (b) One case in `e2e (oci)`: a signed image pulls, an unsigned one is refused | | A real client on every OCI change | About 5 s on a leg for what the integration tier already shows |

**Choice:** (a). **Applied in the spec:** R-SIG-078.

### Q-SIG-96 · The ClamAV definitions declare no signature: their containers' signature is the import's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Taken when the
format `clamav` (a system format, [formats/clamav.md](formats/clamav.md)) met the contract's version 8, which asks every format for its
declaration.

Context: a ClamAV container carries an RSA signature in its header over the MD5 of its archive (libclamav's legacy check, a 1024-bit key
and a digit encoding of its own), and ClamAV 1.5 publishes a detached `<db>-<version>.cvd.sign` of PKCS#7 signatures. The import checks the
header's signature against ClamAV's key before it stores a container and refuses every other (R-MAL-033); the version shows the outcome as
its verification (R-CLAMAV-003); `clamd` and every `freshclam` check both signatures again. The store's `public-key` scheme verifies a raw
signature over the subject's SHA-256 with an anchor of 2048 bits or more (R-SIG-007, R-SIG-012).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `NoSignatures` with the reason that the container's signature is ClamAV's file format, checked by the import and shown as the verification (chosen) | The format's row says none, with its reason in the details | One place says whether a container is ClamAV's, the one that refuses it before it is stored; nothing is shown twice in two vocabularies; no detector reads 90 MB containers again | The badge of R-SIG-009 never appears on a definition file; the verification row of the version says it instead |
| (b) A `publisher` kind of the scheme `public-key`, the header's signature as the object, and ClamAV's key as an anchor of the installation | The store holds every container's signature | The definitions look like every other signed artifact | The scheme verifies over SHA-256, ClamAV signs an MD5 in an encoding of its own, and its key has 1024 bits, which the anchors refuse: every container would read "Signed · signer not trusted" beside a verification that says it verified |
| (c) A kind of the scheme `unknown` for the `.cvd.sign` | The detached signature detected | Something in the store | Every version would read **Scheme not supported**, for files ClamAV's own tools check |

**Choice:** (a). **Rationale:** a definition file reaches the repository only after its signature verified, so the store would add a
second, weaker statement of a fact the import already decided. The development agent would revisit this if the store learns PKCS#7 for the
`.cvd.sign` (Q-MAL-95's revisit condition) or a client of the format asks Quader for signatures.
**Applied in the spec:** R-SIG-002; [formats/clamav.md](formats/clamav.md) R-CLAMAV-001.

### Q-SIG-97 · The background fetch is a job of the worker with a state row per target

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: R-SIG-026
says what is fetched and how much, not where it runs; "per remote and replica" bounds it; a refresh needs the time of the last fetch.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format's data port queues the job `signature-fetch` (queue `index`, coalescing per target) in the transaction that stored the manifest or the tarball; a row of `signature_fetches` per target holds when it was queued and fetched, so a target is fetched once and again only as a refresh after `refresh_after`; the worker runs it with the upstream of one run (`Host.BackgroundUpstream`) and the format's `formats.SignatureFetcher`; a budget per remote on the worker bounds the requests per hour, and a spent budget queues the target again after the wait (chosen) | `internal/signatures/fetch`, migration 00096's `signature_fetches` (transient for backups), `RemoteCaps.Signatures` | Durable across restarts; the fill commits nothing that is lost; the engine's background rules hold; one kind for every format, found by the capability | A row per fetched target; a job per stored top-level manifest |
| (b) A goroutine of the replica that filled | | No table, no job | Lost on a restart; runs on web replicas beside clients; no refresh state |
| (c) The client's request waits for the fetch | | Simplest | A pull costs the upstream's latency again |

**Choice:** (a). The metric `quader_signatures_remote_requests_total` of R-SIG-039 is the observer the handler takes
(`HandlerOptions.Observe`); the package of the metrics registers it. The settings of R-SIG-040 (`signatures.remote.*`, the repository member
`signatures.fetch`) are read with their defaults: the job reads `signatures.fetch` from the repository document; the configuration keys and
the member's schema are the package of R-SIG-040's. **Applied in the spec:** R-SIG-026.

### Q-SIG-98 · A HEAD goes through the background upstream, and "no referrers API" is a 404 or a 405

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `discover.Header` (`Head`) on the upstream of a pass and of a run, through `proxy.Get` with the method HEAD; a referrers request answered 404 or 405 is a registry without the API; at most eight layers per signature manifest, each up to `signatures.max_object_size`, and never an SBOM's (chosen) | | A HEAD costs no pull on Docker Hub; distribution answers 404, some registries 405 for a route they lack; cosign's older layout holds one signature per layer, eight bound a hostile manifest | A registry that answers 400 for the route is read as having no referrers and is not asked for its referrers tag |
| (b) Fetch the tag documents by GET | | No new request kind | A pull counted for every image without a signature |

**Choice:** (a). **Applied in the spec:** R-SIG-026.

### Q-SIG-99 · A mirror asks for the signatures of every kept tag in every pass

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The plan of each kept tag runs the fetch with the pass's upstream, every pass; an attachment tag of the upstream's list is no version of the plan; the fill of a newly stored manifest queues the job as well (chosen) | | A signature added upstream after the first pass arrives with the next pass; the pass's window and slots bound it | A pass asks one referrers request and two HEADs per kept tag; a newly stored tag's signatures are asked twice, by the plan and by the job |
| (b) Only the job of the fill | | Fewer requests | An unchanged tag never asks again: a later signature never reaches a mirror nobody pulls from |

**Choice:** (a); the development agent would revisit the doubled first request if a mirror's pass shows it in the upstream's rate limit.
**Applied in the spec:** R-SIG-025.

### Q-SIG-100 · A refresh is queued by a client's tag whose revalidation kept the document

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The handler of a tag's GET queues a refresh when the engine forwarded the request as stale and stored nothing (Cache-Status `fwd=stale` without `stored`); the row's time decides whether the job runs (chosen) | | The revalidation is once a metadata period per tag; the format needs no hook of the engine | A statement per revalidation of a tag |
| (b) A hook of the engine on an unchanged revalidation | | Exact | A contract change of the engine for one format |

**Choice:** (a). **Applied in the spec:** R-SIG-026.

### Q-SIG-101 · Evicting a remote's manifest takes the items of its attachments

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: a remote's
attachment tags are cache entries (tag documents) with an alias item of their manifest; a referrer is an alias item of its own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The removal of a remote's manifest item (not into the trash) takes the alias items of its stored referrers and of the manifests its attachment tag documents hold; the tag documents stay until their period ends (chosen) | | The format removes what it can through the cascade it has; a tag document left is served as it was and replaced by the next fill | A tag document of an evicted image stays a period |
| (b) Remove the tag documents too | | Complete | A format hook removes no cache entry |

**Choice:** (a). **Applied in the spec:** R-SIG-025.

### Q-SIG-102 · A posted Ansible signature is checked without a key and recorded for the job

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: R-SIG-031
says a posted signature is checked before it is stored; the key of an anchor and the OpenPGP verifier are the trust step's (package 2), and
an OpenPGP signature cannot be matched with its content without a key.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The operation checks what needs no key: one armored signature packet within the bounds, an issuer fingerprint (the key it names, `pubkey_fingerprint`), and the left 16 bits of the hash it signs against the version's `MANIFEST.json`; it stores the signature in `ansible_version_signatures` and records it with the source `upload`, priority 0, for the job's check with an anchor's key; the path names the collection as `<namespace>.<name>` and the permission is `deploy` (`delete`) on the collection (chosen) | | A signature of other content is refused at once (one in 65,536 passes the prefix); no verifier outside `internal/signatures`; the version document renders from the format's own rows; the permission form of the API names one package value | A forged packet with the right prefix is stored and reads `invalid` after the job; the package claim of R-AUTHZ-018 is not asked again |
| (b) Wait for the job's verdict in the request | | An invalid signature never stored | The request depends on the job and its anchors |
| (c) No check before the job | | Simplest | A typo of the file signed is found only in the details |

**Choice:** (a). A signature carries one key, so a block of several packets is refused and posted one by one. **Applied in the spec:**
R-SIG-031; [api/openapi.yaml](../../api/openapi.yaml) `addAnsibleVersionSignature`, `removeAnsibleVersionSignature`.

### Q-SIG-103 · An npm local document carries no dist.attestations in stage 1

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: R-SIG-028
says a local version with a servable bundle carries `dist.attestations`; a local document is rendered once per revision and cached
(R-NPM-013), and a verdict of the trust step changes no revision.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The attestations endpoint of a local repository answers the bundle the trust step vouches for (`Host.Signatures().PublicProvenance`), and the local document names no `dist.attestations` until stage 2, when Quader's own attestation joins it; a virtual repository answers the attestations of its first member in resolution order (chosen) | | No document whose cached rendition contradicts a later verdict; npm never asks an endpoint that would answer 404 | npm does not verify a local package's provenance through Quader in stage 1 |
| (b) Render `dist.attestations` with the verdict and key the rendition by a verdict epoch | | Complete | A statement per document request on the hot path, and an epoch the trust step must raise |

**Choice:** (a); revisit with stage 2's signing of local packages. **Applied in the spec:** R-SIG-028.

**Revised on 2026-12-12** (package PY-20): stage 2 is built, and npm fetches a version's attestations only when its document names
`dist.attestations` (R-SIG-028), so under (a) `npm audit signatures` never checked a local package's provenance, although the endpoint
served it.

| Option | For | Against |
|---|---|---|
| (a) As before: no `dist.attestations` | Nothing to build | npm never verifies a local provenance through Quader |
| (b) Key the rendition by a verdict epoch the trust step raises | Exact | One more read per document request, the `304` included; a virtual repository's merge, validated by its members' revisions, does not follow |
| (c) Key the rendition by the servable set itself, read per request | Exact, no writer | A statement per request that grows with the versions that hold a bundle; the virtual's merge does not follow either |
| (d) The signature job raises the package's revision in the transaction that writes a verdict or trust rows of a local npm provenance; a rendering names what the store vouches for (chosen) | Nothing on the hot path: the rendition, the ETag and a virtual's merge on every replica are keyed by the revision already, as for Quader's own signatures (Q-SIG-160) | A revision and `time.modified` per written verdict, also one that changes nothing: a recompute after an anchor or block change raises every local npm package with a provenance once, and the trust step raises the packages of the held provenances, which have no trust row, once per anchor epoch (H-3345 closed on 2026-12-13) |

```mermaid
sequenceDiagram
  participant J as signature job (one transaction)
  participant P as packages
  participant D as document request
  J->>P: lock the packages of the provenance (id order)
  J->>J: write the verdict and the trust rows
  J->>P: raise rev_seq and time.modified
  D->>P: rev_seq (one indexed read, unchanged)
  D->>D: a new revision misses the rendition: render, naming what the store vouches for
```

**Choice:** (d). Hot path measured before and after: see R-SIG-028. **Applied in the spec:** R-SIG-028;
[formats/npm.md](formats/npm.md) R-NPM-012, R-NPM-022.

### Q-SIG-104 · The image scanning leaves out what is a signature in its repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The selection leaves out a manifest with a subject and a manifest that is the object of a signature attached in its repository (cosign's older layout, BuildKit's attestation manifests) (chosen) | | The detector's recognition decides, as R-SIG-024 asks; one statement of the selection | A manifest selected before its attachment was recorded keeps its scan row |
| (b) Media types alone | | No join | An older cosign signature carries an image configuration |

**Choice:** (a). **Applied in the spec:** R-SIG-024; [vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-033.

**Revised on 2026-11-30** (the security read before the beta): a subject and a signature's object no longer leave a manifest out, because a
runnable image can carry a subject and can be named the object of a `.sig` tag's signature; the selection is `oci_manifests.image`, which
the format records by what the manifest holds ([vulnerability-scanning.md](vulnerability-scanning.md) R-VULN-033), and the carriers this
decision meant to leave out are attachments by R-SIG-063.

### Q-SIG-105 · Debian's coverage is an optional interface of the format over the remote's parsed rows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `formats.SignatureCoverage` (`Covering(ctx, data, repo, path, sha256)`), read by `CapabilitiesOf`; Debian answers for a remote from `deb_remote_entries` by the file's path and SHA-256 joined to the stored releases; a local or virtual repository covers nothing here, its details name its own key (chosen) | | The API of package 2 asks one capability for every format; the index of entries by path serves it | A package no parsed index lists has no covering release until the parse ran |
| (b) A method of the data port the API reaches directly | | No contract change | The API would name the Debian format |

**Choice:** (a). **Applied in the spec:** R-SIG-030; [architecture.md](architecture.md) R-ARCH-008.

### Q-SIG-106 · One table of fetch state for both stages, keyed by target, with the subject beside it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: stage 1's
background fetch (R-SIG-026) keeps its state per target; stage 3's gate (R-SIG-067) had specified a table of the same name keyed by the
subject, with `due`, `asked`, `failed` and `not_before`. Two tables of one fact drift; the gate is specified, not built.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stage 1's `signature_fetches` is the one table: keyed by repository and target (OCI `<name>@sha256:<hex>`, npm `<name>@<version>` and `keys`), with the item's digest in `subject_sha256` and an index on it for the gate; `queued_at` while due or running, `fetched_at` for the last run that asked to the end (found or not), `attempts` and `failed_at` for runs that failed, written by the job; the retry and its pause are the job queue's; a row goes with its OCI manifest's row; the gate's `asked` is a priority of the waiting job, which its builder raises (chosen) | Migration 00096; `SignatureFetchFailed`, `SignatureFetchForget`; R-SIG-067 reads it | The gate tells "due or running" (`queued_at`, no `fetched_at`) from "fetched, nothing found" (`fetched_at`, no attachment) and from "failed" (`failed_at`) without a column more; npm's keys, which belong to no item, have a row; the failure count and the failed mark the gate needs cost nothing later | One subject can have rows under several image names, so the gate reads them together; the gate's builder adds the statement that raises a waiting job's priority and the signal after a run |
| (b) Stage 3's shape: keyed by subject, with `due`, `asked`, `not_before` | | The gate's own words | npm's keys have no subject; `not_before` and `due` repeat what the job queue keeps (its backoff, its waiting job); a fetch per image name needs the target, which this key loses |
| (c) Two tables: the fetch's per target, the gate's per subject | | Each stage owns its table | Two writers of one fact, kept equal by hand |

**Choice:** (a). **What the gate's builder adds:** the raise of a waiting `signature-fetch` job's priority (an enqueue of a key that waits
returns the waiting job unchanged today), the signal `signature_verdict` after a run's commit, and nothing in this table. **The row's
lifetime:** an OCI row goes with its manifest's row in the data port's `RemoveManifest`, one statement in the transaction of the removal,
so a manifest stored again is fetched again; with its repository by the cascade and the purge of a retired well-known repository; an npm
row stays when the cache loses its tarball, since the npm hook of that removal has no transaction of the data port; the fill that stores
the tarball again queues the row again and forgets its fetch (refined on 2026-11-28). **Applied in the
spec:** R-SIG-026, R-SIG-067, R-SIG-076.

### Q-SIG-107 · Posting and removing an Ansible signature are audit events of the format

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: the
operations of R-SIG-031 change what a version document serves and what the signature store holds; R-SIG-039's events are package 2's and
name no format's write.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ansible.signature.added` (`name`, `version`, `fingerprint`, `replaced`) and `ansible.signature.removed` (`name`, `version`, `fingerprint`), events of the Ansible format beside `ansible.version.deleted`, transactional, content category, webhooks on, not journaled, written in the transaction of the change; never the signature (chosen) | `internal/audit/events_ansible.go`, the data port's `AddSignature` and `RemoveSignature` | Who signed what, and who took a signature away, is in the audit log; the names follow the format's own events; a restore returns the rows with their snapshot, so nothing needs a replay | Two event types more in the catalog and the UI's labels |
| (b) Generic `signature.attached` / `signature.detached` of R-SIG-039 | | One pair for every source | Package 2's events, for every detection, millions of rows on a busy remote |
| (c) No event: `package.published` covers the version | | Nothing to add | A removed signature leaves no trace |

**Choice:** (a). **Applied in the spec:** R-SIG-031, R-SIG-039; [formats/ansible.md](formats/ansible.md) R-ANS-030.

### Q-SIG-108 · The fetch switch waits for the member of R-SIG-040, and the manual promises none

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: the job
reads `signatures.fetch` from the repository document (default `true`); the document refuses an unknown member (R-REPO-008), and the member
`signatures` with its schema, its validation and its place in the settings is R-SIG-040's, package 2.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Stage 1's package 3 adds no member; until package 2 builds `signatures` every remote fetches, and the manual says nothing of a switch (chosen) | The user manual names the bound of 600 requests an hour instead | No half member that package 2 must reshape; the manual promises nothing an administrator cannot do | A remote with a tight upstream cannot be switched off before package 2 |
| (b) Add `signatures: {fetch}` to the document now | | The switch works at once | A member whose schema, settings section and UI are another package's, written twice |

**Choice:** (a). **Applied in the spec:** R-SIG-026; [manual/formats/container-images.md](../manual/formats/container-images.md).
**Built with package 2:** the member `signatures: {"fetch": …}` is settable on a remote repository and validated (`not_applicable` on a
local or a virtual one, R-SIG-040), and the user manual says again that an administrator can switch a remote's fetch off.

### Q-SIG-109 · The trust step judges the evidence the check stored

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: the
trust step reads no blob, no item and no upstream (R-SIG-012), but a Sigstore bundle, a Notation envelope and a NuGet `.p7s` live in a
layer, an item or a package, and the signer columns are bounded to 64 KiB of what the screens show.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A column `signatures.evidence` (bytea, at most 512 KiB) holds what the check found the trust step needs: the chain as carried, the timestamps that matched, a Sigstore bundle with the digest it was checked against, a keyless scheme's signature (chosen) | `scheme.Evidence` | An anchor change judges every signature from PostgreSQL alone, with the object store stopped; one shape for every family | A copy of what the object holds, up to 512 KiB a row |
| (b) The trust step reads the object again | | No copy | Reads the object store on every anchor change, against Q-SIG-5 |
| (c) Keep the evidence in `signer` | | One column | 64 KiB is too small for a bundle with an SLSA statement; the API would carry DER and bundles |

**Choice:** (a). Evidence above the bound is dropped and logged; the trust step then finds no signer for that signature (it reads
untrusted). **Applied in the spec:** R-SIG-003, R-SIG-012; migration 00098.

### Q-SIG-110 · What the store decides of mixed verdicts, epochs and narrowing writes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An anchor key that refutes a `no_key` signature in any scope makes it `invalid` for all (the bytes decide); the epoch rises only when a write changes a value; a project anchor's count is its project's rows; a narrowed update replayed by the journal switches the anchor off; the trust root's failure event is kept once a day across replicas in the row (chosen) | | The integrity verdict stays a fact of the bytes; no recomputation for a write that changes nothing; a restore never revives trust an administrator narrowed | A replayed narrowing switches off an anchor that may also have gained material |
| (b) Per-scope integrity, an epoch per write, a count of installation rows only | | Simpler code | Two integrity verdicts for one signature; installation rows never hold a project anchor, so its count would always be 0 |

**Choice:** (a). The replay of an anchor's update is now
[Q-SIG-8420](#q-sig-8420--an-anchors-change-is-journaled-unless-it-only-adds-and-the-replay-cuts-the-anchor)'s: it cuts the anchor and switches
it off only where the two states cannot be compared. **Applied in the spec:** R-SIG-012, R-SIG-016, R-SIG-039, R-SIG-041.

### Q-SIG-111 · Discovery walks the items by a cursor and starts a new pass once a day

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: "items
that have no attachment yet" are almost every item, because most content carries no signature.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A cursor over items in id order in `signature_settings`; a pass that reached the last item starts again from the first once a day (chosen) | | Each item is asked once a day at most; a row removed is found again; a restore that loaded items before the cursor is reached by the next pass | A signature removed by hand reappears only on the next pass |
| (b) Every run over every item without an attachment | | Literal | The detectors run over every item every five minutes |
| (c) One pass only | | Cheapest | A row removed is never found again |

**Choice:** (a). **Applied in the spec:** R-SIG-011.

### Q-SIG-112 · The first step of the check that fails decides

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The steps run in one order (parse and bounds, read, weak algorithm, subject or digest, chain, signature, log entries and timestamps) and the first that fails gives the state and reason (chosen) | | A changed payload breaks the signature too; checking the subject first shows the more useful `subject_mismatch` | One reason where several apply |
| (b) Every failure listed | | Complete | A list of reasons the screens cannot say in one sentence |

**Choice:** (a). A message digest other than SHA-256 or SHA-512 and a DSSE payload other than in-toto are `unsupported`
(`version_unsupported`); a bundle version outside 0.1 to 0.3 is refused before it is parsed. **Applied in the spec:** R-SIG-006.

### Q-SIG-113 · cosign's older layout is converted to a bundle of version 0.1

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each layer and its annotations become a Sigstore bundle of version 0.1, which allows an inclusion promise without a proof and a chain beside the leaf (chosen) | | One verifier for both layouts; an identity anchor judges both | A bundle Quader made, not the publisher |
| (b) A verifier of its own for the older layout | | No conversion | Two paths of security code |

**Choice:** (a). **Applied in the spec:** R-SIG-005, R-SIG-023.

### Q-SIG-114 · A trust root knows a log by its key ID and an authority by its key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A log by its key ID; a timestamp authority by its key: the authority's leaf, or a certificate its chain issued, verifies the token (chosen) | | A token that only names an authority proves nothing and cannot make a good bundle invalid | A token of an unknown authority is silently no proof |
| (b) By the authority's name and serial | | Simple | Anyone can name an authority |

**Choice:** (a). `proven_at` is the earliest time a root verified, `claimed_at` the earliest time none verified. **Applied in the spec:**
R-SIG-007.

### Q-SIG-115 · What a keyless check can tell without a key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An OpenPGP digest that misses the packet's hash tag is `invalid` without a key; a `public-key` signature over other bytes stays `no_key` (chosen) | | A replaced file under an OpenPGP signature shows at once; a raw signature names no key, so "other bytes" and "unknown key" cannot be told apart | The `public-key` case cannot meet R-SIG-006's "invalid for a flipped content byte" |
| (b) Both stay `no_key` until a key is known | | Uniform | Hides a replaced file the hash tag already shows |

**Choice:** (a). **Applied in the spec:** R-SIG-006.

### Q-SIG-116 · Every NuGet part checks the primary signature and the package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A countersignature's part checks the primary signature and the unsigned-package hash too (chosen) | | A valid countersignature never reads "Origin confirmed by registry" on altered bytes | Each part reads the package once |
| (b) A countersignature checks only its own signature over the primary's value | | Cheaper | Vouches for bytes nobody checked |

**Choice:** (a). The attribute rules: signing-certificate-v2 on every signer, content-type on the primary, a repository signature's service
index, all required (`attribute_missing`); what the content-type attribute names is
[Q-SIG-1252](#q-sig-1252--a-nuget-signatures-content-type-is-id-data-and-its-attribute-says-so)'s; a primary signature without a commitment type is an author's; a countersignature is proof of
receipt; the signature content takes CRLF or LF; a Zip64 package is `unsupported`. **Applied in the spec:** R-SIG-006, R-SIG-029.

### Q-SIG-117 · A CA anchor's leaf carries codeSigning explicitly

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The leaf names `codeSigning` in its extended key use (chosen) | | A web server's certificate without the use signs nothing (Q-SIG-30) | A private CA that leaves the use out must add it |
| (b) `crypto/x509`'s rule: a leaf without any extended key use passes | | Fewer refusals | Every certificate of the CA without the extension becomes a signer |

**Choice:** (a). **Applied in the spec:** R-SIG-008.

### Q-SIG-118 · The time of a signature in a scope

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The trust step computes the time of each scope from the evidence (the earliest timestamp under a `timestamping` anchor of the scope; a Sigstore anchor's verified log time), the rows keep no time, the signature keeps the time the check found against every root and authority (chosen) | | Q-SIG-41 holds per scope; no column per row | The details show the check's time, not the reader's scope's |
| (b) A proven time per trust row | | Exact per reader | A column per row for a rare difference |

**Choice:** (a). **Applied in the spec:** R-SIG-007, R-SIG-008.

### Q-SIG-119 · What a block matches

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The signature's key IDs and the keys of the anchors that verified it; hexadecimal fingerprints and key IDs whatever their case, npm's keyid exactly; a serial as `<issuer DN>\|<serial>`; an identity under its required OIDC issuer, anchored; a `no_key` signature too (chosen) | | A block finds the signer by any name it carries | A block of a short key ID can match more than one key |
| (b) Exact values only | | Predictable | An upper-case fingerprint pasted from a tool would block nothing |

**Choice:** (a). **Applied in the spec:** R-SIG-008, R-SIG-020; [http-api.md](../developer/http-api.md).

### Q-SIG-120 · The shipped anchors' titles, presets and the version a refresh compares

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The presets `npmjs`, `debian`, `ubuntu`, `nuget-org` (both of nuget.org's anchors); titles in plain words; a refresh compares the TUF snapshot's version; go-tuf's updater from sigstore-go's embedded root with the task's clock; `NPMKeys` reads the TUF target's shape and the registry's `-/npm/v1/keys` (chosen) | | npm's keys change in a delegated role that leaves `targets.json` alone; sigstore-go's client reads the wall clock | A version that rises with every timestamp |
| (b) The targets' version, sigstore-go's client | | Fewer lines | A key change of npm is missed; no reference time |

**Choice:** (a). **Applied in the spec:** R-SIG-017.

### Q-SIG-121 · The bounds and checks of anchor material the table leaves open

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The checks listed under R-SIG-015's table: key usage and extended key use, pattern and value bounds, a keyid's format, expired public keys kept, OpenPGP algorithms by the key's purpose, a Sigstore issuer required on save (chosen) | | A certificate that can never take part in a signature is refused on save; npm's old key judges old signatures | More refusals to explain |
| (b) Only the table's checks | | Shorter | A TLS-only certificate saved as a code-signing anchor |

**Choice:** (a). **Applied in the spec:** R-SIG-015.

### Q-SIG-122 · Anchors of the configuration are a map and their material a mounted file

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signatures.anchors` is a map keyed by the anchor's key; material inline or as `*_file` the chart mounts from a `<member>From.configMapKeyRef` into the migrate Job alone (chosen) | | The configuration framework holds no nested lists (R-ARCH-020); a duplicate key cannot be written; replicas read no material | The values keep the list form, the file the map |
| (b) A list as the values, with the framework changed | | One shape | A change of the shared framework for one section |

**Choice:** (a). **Applied in the spec:** R-SIG-018, R-SIG-040; [ha-and-helm.md](ha-and-helm.md).

### Q-SIG-123 · The API: the project list, the virtual members and the original

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A project's list carries the installation's applied anchors read-only; a virtual repository's answer lists every member that holds the version and the caller reads, judged in the virtual repository's project; attestations stand apart from signatures; IDs in paths are digit text; an original is served as an attachment with `nosniff` and a sandboxing policy (chosen) | | A member sees the whole scope without `settings:read`; a media type the uploader chose is never rendered | A longer answer |
| (b) The UI reads the installation's list; only the winning member | | Shorter | Members hold no `settings:read`; a signature of a member that does not win stays hidden |

**Choice:** (a). **Applied in the spec:** R-SIG-034; [http-api.md](../developer/http-api.md).

### Q-SIG-124 · A version's details are a tab Signatures, and the badge opens it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context:
R-SIG-035 names "a section Signatures of the version page"; the version page is tabs (R-UI-111), and its Details tab holds the format's
metadata and the repositories.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A tab **Signatures** after **Files**, read when it is opened; the header's badge is a link to it; the Files tab gains a column **Signature** only while a file carries a badge (chosen) | | The page's own pattern (the grade opens Vulnerabilities); one request only for whom looks; no column of dashes for a version without signatures | One tab more |
| (b) A section inside **Details** | | No new tab | Signatures and their attestations under the format's metadata, read with every Details open |
| (c) A fold under the header | | Seen at once | The header grows by kilobytes of facts for every version |

**Choice:** (a). The tab is shown while the version's answer carries the member `signatures` (the signatures are on); a version held by
several repositories lists each under its name and class. **Applied in the spec:** R-SIG-035.

### Q-SIG-125 · The shields of the badge, and each signature's own verdict

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context:
R-SIG-035 says "a shield mark"; the icon font is Material Icons Outlined, whose `verified_user` is the malware scan's "No malware found".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `gpp_good` (a shield with a check) for both verified states, `shield` for "Signed · signer not trusted", `gpp_bad` (a shield with a cross) for "Invalid signature"; each signature of the details carries the badge of its own verdict (chosen) | | One family of shields, none shared with the malware scan; the states differ by words and shape, not only by colour | Public and internal share the icon and differ by their words |
| (b) `verified_user` for verified | | The familiar check | The same icon as "No malware found" beside it on a file |

**Choice:** (a). **Applied in the spec:** R-SIG-035.

### Q-SIG-126 · A file's page carries the badge as a fact and the details in a closed section

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fact **Signature** (the badge, or the word of a state without one) beside **Malware scan**; a closed section **Signatures** with the details and the origin, read when it opens; a generic signature file says **Signature of** the file it belongs to (chosen) | | One click away (R-SIG-035), no request for whom does not look | — |
| (b) The details always open | | No click | A file's page of a few facts grows by every signature |

**Choice:** (a). The repository's browse list shows no badge: its rows (`Child`) carry no member `signatures`, and the specification
names the version's Files tab. **Applied in the spec:** R-SIG-035, R-SIG-032.

### Q-SIG-127 · The format descriptor names the kinds of signature its format knows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: a
version without a signature says "Signatures this format knows: Notation, cosign." (R-SIG-009); the API's answers of a version carry no
such list.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `GET /api/v1/formats` carries `signatureKinds` (`name`, `role`) from each format's declaration (R-SIG-022); the screen names the kinds of the roles that count for the badge (chosen) | | A future format's kinds appear without a change of the UI (the owner's "automatisch mit berücksichtigt") | The names are the formats' words in English |
| (b) A list per format in the UI | | No API change | A new format needs a UI change |

**Choice:** (a). **Applied in the spec:** R-SIG-034; [http-api.md](../developer/http-api.md).

### Q-SIG-128 · The fetch of a well-known registry's signatures is an administrator's setting

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Context: R-SIG-026
advises `signatures.fetch: false` for Docker Hub without an account, and Docker Hub is a well-known repository of the project `upstream`,
whose members are the product's except the narrowing ones (R-REPO-069), so the setting answered `managed_by_product` there.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signatures` is a member an administrator sets on a well-known repository, and the product's on a system repository; the section **Signatures** stands on every remote repository's settings but a system one (chosen) | | The one place R-SIG-026 names is the one that can use it | A member that does not narrow access among the narrowing ones |
| (b) Leave it the product's | | R-REPO-069 unchanged | Docker Hub without an account cannot be switched off |

**Choice:** (a). **Applied in the spec:** R-SIG-040; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-069.

### Q-SIG-129 · The admin page's controls: a table of anchors, a dialog per form, the switch saved on its own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One table of the installation's anchors with a switch per row where one may switch (shipped, an administrator's) and **Remove** for an administrator's; **Add trust anchor** and **Block signer** open dialogs; the switch for project Owners is a check box saved with the settings' `ETag`, and switching it off asks first while projects hold anchors; the lists take the page's width, the text the settings measure (chosen) | | The list and the forms of the other admin pages (malware, upstream registries); a narrowing of trust is never one click without a question | — |
| (b) A page per anchor | | Room for long material | A second screen for what the list holds |

**Choice:** (a). An anchor's material is not edited in place in stage 1's screens: an administrator removes it and adds the new one
(the API's `PATCH` of the material stays); a public key anchor takes one key in the form, more through the API. **Applied in the spec:**
R-SIG-036.

### Q-SIG-130 · The security dashboard's view of signatures

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A list of the malware view's form: the artifact (package and version, or the file), the kind with the kind of signature, the signer as claimed, the reason (or the block's), the first repository and how many more, when it was found; a search by signer and a drawer of kind and repository; no action (chosen) | | The dashboard's other views; stage 1 refuses nothing (R-SIG-038) | — |
| (b) A row that opens to every file that holds it | | Every holder at once | The answer carries the first holders only (`itemsTruncated`) |

**Choice:** (a). **Applied in the spec:** R-SIG-038.

### Q-SIG-131 · The gate reads its rows in a statement of its own where a gate applies

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Taken when package 1
of stage 3 was built.

Context: R-SIG-064 asked for the counting signatures and their trust rows to be joined into the item lookup's statement, as the malware
verdict is. The lookup is one sqlc statement every download of every repository runs; the signatures of an item depend on the view (a
virtual repository reads its members' attachments) and the scope (the project's trust row before the installation's), which the lookup does
not know.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A statement of its own after the lookup, only where a gate applies (chosen) | `Gate.Applies` reads the snapshot; `SignatureGateRows` (and the fetch state for a remote of the view) only then | An ungated download is unchanged, as R-SIG-064 asks; the lookup stays one statement for every repository; the view and the scope are the gate's | One statement more per gated download, two for a remote in the view |
| (b) Joined into the item lookup | | One round trip | A lateral join of a view and a scope in the statement every download runs, for the few repositories with a gate |

**Choice:** (a). The development agent would revisit (b) when a measurement shows the extra statement in a gated repository's latency.
**Applied in the spec:** R-SIG-064, R-SIG-076.

### Q-SIG-132 · The contract rises to version 9, and SignatureVerdicts gains Refuse

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-063 said the contract rises to 10 after stage 2's 9; stage 2 is not built, and its package that adds the attestation's
method may land after this one.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The method raises the version by one, to 9 now; whichever stage lands second takes the next (chosen) | | The version counts changes of the contract, not plans | The number named in stage 2's text moves |
| (b) Jump to 10 and leave 9 to stage 2 | | The numbers of the text hold | A version that was never released |

**Choice:** (a). The remote OCI tag, a stored document no item store serves, is judged through `formats.SignatureVerdicts.Refuse`, the
service of the Host that already answered what a format asks of signatures; a host without the gate answers nil. **Applied in the spec:**
R-SIG-063, R-SIG-064; [architecture.md](architecture.md) R-ARCH-008.

### Q-SIG-133 · Debian refuses only a gate setting that would do something

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `onlyVerified: true` and a non-empty `anchors` answer `422 not_applicable`; `false` and `[]` pass (chosen) | | A screen or a configuration as code may send the defaults for every format | A member that is present and does nothing is stored |
| (b) Any presence of the members answers 422, as `fetch` on a local repository does | | Strict | A generic writer must know which formats to leave the member out for |

**Choice:** (a). **Applied in the spec:** R-SIG-061.

### Q-SIG-134 · Anchors stored while the gate is off are no constraint

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-061 says `anchors` while `onlyVerified` is false is stored and does nothing; its table of changes does not say what a change of
the list alone is while the gate is off, nor what a replay takes from such a list.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) While the gate is off a change of the list is neither a narrowing nor a weakening, and a restored list of a gate that was off counts as any anchor in the replay (chosen) | The order follows what the gate does | An Owner may prepare a list; a replay never makes a gate narrower than either side meant | A list prepared while off passes unchecked as a weakening |
| (b) The list is ordered whatever the switch says | | One rule | An Owner could not add a reference to a gate that is off, which serves everything anyway |

**Choice:** (a). Switching on is always a narrowing, whatever the list. **Applied in the spec:** R-SIG-061.

### Q-SIG-135 · Any change of an anchor's material narrows it for the gate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A switch off and any change of the material set `narrowed_epoch`, also for a shipped or declared anchor whose material `quader migrate` replaced (chosen) | | No cryptography on the download path; a replaced key or a changed restriction never serves on an old row (fail closed); matches the impact's upper bound of R-SIG-071 | An edit that only adds a key refuses until the trust job ran |
| (b) Only the narrowings the journal knows (a fingerprint removed, switched off) | | Fewer refusals | A changed subject restriction or Sigstore pattern would serve on an old row |

**Choice:** (a). A refresh of the public Sigstore root by the task narrows only where it takes an entry away
([Q-SIG-431](#q-sig-431--a-refresh-narrows-the-anchors-of-the-public-root-only-where-it-takes-something-away)), and a row older than a change
of material waits instead of being refused ([Q-SIG-432](#q-sig-432--a-row-older-than-a-change-of-material-waits-for-the-trust-job)). **Applied
in the spec:** R-SIG-066.

### Q-SIG-136 · One decision, one wait lives in the gate's package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `gate.Serve` in `internal/signatures/gate`, which both serve points build; its unit test there (chosen) | | `/files/` (a domain package) and the format host (edge) share one combination; the test is where the code is | R-SIG-069 named `internal/formathost` for the test |
| (b) The combination in the format host and a copy in `/files/` | | The test where R-SIG-069 named it | Two places that must agree on the order of refusals |

**Choice:** (a). **Applied in the spec:** R-SIG-069.

### Q-SIG-137 · A pending answer is recorded and counted as the malware gate's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The 503 after the wait is recorded in `signature.download_refused` with the reason `pending` and counted in `quader_signatures_downloads_refused_total{reason="pending"}`; no row of refused downloads (chosen) | The malware gate's `malware.download_blocked` and its counter do the same | An auditor sees the clients that were turned away; one pattern for both gates | The event's name says refused for an answer that asks to retry |
| (b) Only the histogram's outcome `pending` | | Fewer events | A 503 leaves no trace in the audit |

**Choice:** (a). **Applied in the spec:** R-SIG-075.

### Q-SIG-138 · A well-known repository takes the member from an administrator, a system one keeps it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. One rule with
[Q-SIG-128](#q-sig-128--the-fetch-of-a-well-known-registrys-signatures-is-an-administrators-setting), which made `signatures` an
administrator's member on a well-known repository for its fetch switch; this block extends the same rule to the gate's two fields.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signatures` is one member an administrator writes on a well-known repository of `upstream` (`fetch`, `onlyVerified`, `anchors`) and the product holds on a system one (chosen) | As `malware` and `vulnerabilities` | R-SIG-061's rule and Q-SIG-128's together; the product's own content is never gated | A member that mixes a fetch switch and a narrowing |
| (b) Only `onlyVerified` and `anchors` an administrator's, `fetch` the product's | | Fewer writers of the fetch | Against Q-SIG-128; a member split between two writers |

**Choice:** (a). **Applied in the spec:** R-SIG-040, R-SIG-061; [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-069.

### Q-SIG-139 · The trust step signals every waiting download

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The verify job and the fetch signal the subject's digest after their commit; a batch of the trust step signals `*`, which wakes every waiter (chosen) | | A batch of 10,000 rows sends one signal; a waiter reads again once anyway | Every waiter of a replica reads once more per batch |
| (b) The trust step signals each subject | | Exact | Up to 10,000 signals per batch |

**Choice:** (a). **Applied in the spec:** R-SIG-067.

### Q-SIG-140 · An unstored body through a gated remote answers pending

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: during an outage of the object store the remote engine passes a body on unstored (R-STOR-036); the malware gate decides it on its
digest's row.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Where a signature gate applies the body answers `503 signature_check_pending` (chosen) | | Nothing stored, nothing judged, nothing served (R-SIG-067's fail-safe) | A signed artifact is not served during the outage |
| (b) Judge the digest's attachments as for a stored item | | Serves what was signed before | The fetch of the remote never ran for a body that was never stored |

**Choice:** (a). **Applied in the spec:** R-SIG-067.

### Q-SIG-141 · The integration area tests the gate through /files/, the rest at the unit tier

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-065 and R-SIG-067 named npm with the private Sigstore and an OCI stub with a Notation key for their integration tests;
both need a signing service or a CA chain of the test in the stack.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The stack tests the setting, the serve point, the block on another replica and the wait through `/files/` with a release key; the virtual view, the remote's fetch state and the combination at the unit tier (chosen) | | The gate is format-neutral, so one format shows it; about 11 s, files of a kilobyte | No integration test reads a virtual repository's members or a remote's fetch state against PostgreSQL |
| (b) As R-SIG-065 and R-SIG-067 named them | | The statements of the view and of the fetch run against PostgreSQL | A Sigstore and a CA of the test in the integration area, several seconds more |

**Choice:** (a). The development agent would add (b)'s two cases when package 2's preview reads the same statements. **Applied in the spec:**
R-SIG-065, R-SIG-067, R-SIG-078.

### Q-SIG-142 · Every refusal is written to the list of refused downloads

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each refusal upserts its row (`last_at`, `count`, the last reason), the audit event stays deduplicated (chosen) | | The count is exact, as R-SIG-073's test asks | One write per refused download |
| (b) A row at most once a minute per replica | | Fewer writes | The count is no count |

**Choice:** (a). A write that fails is logged and the refusal answered. **Applied in the spec:** R-SIG-073, R-SIG-076.

### Q-SIG-143 · What a format derives or stores as a document is GateNone

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-063's table names the artifacts of NuGet, npm and Ansible Galaxy and leaves the other items they store unnamed.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) NuGet's `.nuspec`, embedded files and symbol files, npm's stored documents (keys, attestations), Ansible's documents are `GateNone` (chosen) | | They are Quader's extraction from an artifact, or documents a client reads to verify one; the artifact they come from is gated | A file extracted from a refused package is served |
| (b) Every item not named an artifact is judged | | Nothing passes unnamed | npm's attestations a client needs to verify would be refused |

**Choice:** (a). Most of them are generated items, which the gate never asks about. **Applied in the spec:** R-SIG-063.
**Revised for NuGet's embedded files** by [formats/nuget.md](formats/nuget.md#q-nuget-136--an-embedded-file-is-content-of-its-package-the-checks-of-its-download-decide-and-its-routes-are-metadata-routes)
Q-NUGET-136: they are read out of the `.nupkg` when a client asks for them and are no items, so each read decides the checks of a
download of that `.nupkg`, the signature gate among them.

### Q-SIG-144 · The block's epoch is named anchor_epoch

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-066 first named the column `signature_blocks.epoch`; R-ARCH-009 reserves the names `epoch`, `revision`, `rev_seq` and `*_version`
for revision columns a client holds, which a restore raises.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `anchor_epoch`, the name of the counter it copies (`signature_settings.anchor_epoch`), as the trust row's since 00100 (chosen) | | No revision: a restore leaves it, and the trust rows are computed again anyway; one name for every copy of the counter | The name differs from the text that first planned it |
| (b) `epoch`, registered as a revision column | | The planned name | A restore would raise it and the gate would apply every block to rows that hold it already |

**Choice:** (a). `narrowed_epoch` is not claimed by the rule and keeps its name; it is the epoch of a write, not a copy of the counter's
current value. **Applied in the spec:** R-SIG-066.

### Q-SIG-145 · The identity's states move by a table, a retired identity never comes back, a previous one does

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Stage 2's first
package; R-SIG-045 named the states and left the moves between them open.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Seven moves (pending to announced or current; announced to current or previous; current to previous; previous to announced or retired); a pair of the files whose certificate is a retired identity's is refused; a previous identity is announced again when the files name it again, or, at a worker's start with no file named, when it is the newest upload with 24 hours left (chosen) | | A key believed taken cannot return by a values change; the way back from the Helm values to an upload needs no new upload | A worker that restarts with old values during a rollout lets the identity of the files go again |
| (b) No way back: a previous identity is final | | Fewer moves | Taking the identity out of the values leaves an installation that had an upload without signing until someone uploads again, against R-SIG-046 |
| (c) Every move allowed | | Simple | Retiring would mean nothing |

**Choice:** (a). The development agent would revisit the start-only check if rollouts with mixed values cause flapping. **Applied in the spec:**
R-SIG-045, R-SIG-046. Code: [states.go](../../internal/signing/states.go), [store/files.go](../../internal/signing/store/files.go).

### Q-SIG-146 · The API's refusals beyond the three the specification names, and the public answers without an identity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `409 signing_no_pending_key` (a certificate without a pending key), `409 signing_identity_announced` (an upload or import while another identity waits for its switch; the files instead replace an announced identity that never signed, Helm wins), `409 signing_identity_not_previous`, `409 signing_key_in_use` (retiring a certificate whose key the current or announced identity has), `409 signing_identity_exists` (a stored certificate again); the trusted root and the chain answer `404` without an identity to trust (chosen) | | Every refusal names its cause; nothing silently replaces an identity that is about to sign; a retirement always withdraws a key | Five more codes |
| (b) One `409 conflict` for all | | Fewer codes | The screen cannot tell the administrator what to do |
| (c) An upload during an announce period replaces the announced identity | | No wait | Two identities in ten minutes leave caches with a key that never signs |

**Choice:** (a). **Applied in the spec:** R-SIG-055. Code: [store.go](../../internal/signing/store/store.go), [signing_api.go](../../internal/api/v1/signing_api.go).

### Q-SIG-147 · The key request's defaults are the server's too, and its bounds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The API applies the form's defaults when a member is absent (common name `Quader signing`; `server.base_url` as the URI when no URI and no e-mail address is given) and refuses at the member: subject fields above 64 characters, a country that is not two capital letters, more than 8 URIs or e-mail addresses, a URI without a host or with a user (chosen) | | A script asks with `{}`; a request that the CA would refuse later is refused now | — |
| (b) The UI alone fills defaults | | | A call through the API makes a request without an alternative name, which R-SIG-045 then refuses |

**Choice:** (a). **Applied in the spec:** R-SIG-047. Code: [request.go](../../internal/signing/request.go).

### Q-SIG-148 · One row of the signing's state, and the code of the last attempt at the work

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signing_settings`, one row: the last refused pair of the files (its content's SHA-256, the reason, the leaf's fingerprint, the time), the daily retry of failed work, `signing.failed`'s last report per kind and code, discovery's cursor per kind; `signing_work` gains `code`, the reason of its last attempt (chosen) | The pattern of `signature_settings` | "Once per content" and "once an hour per kind and code" hold across workers and restarts; the admin page shows the refusal from any replica | A table more |
| (b) The refusal and the reports in each worker's memory | | No table | Every worker records the refusal, and the API replica cannot show it |

**Choice:** (a). **Applied in the spec:** R-SIG-046, R-SIG-049, R-SIG-057. Code: migration 00101, [store/work.go](../../internal/signing/store/work.go).

### Q-SIG-149 · Retiring an uploaded identity drops its sealed key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It amends the CHECK
of R-SIG-045's table: an upload holds a sealed key while it is not retired.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `sealed_key` becomes NULL at the retirement, in its transaction; the journal's replay does the same (chosen) | Debian's retired keys hold none either | A key believed taken is in no backup made after the retirement, and no worker can open it again | A retirement cannot be undone, which Q-SIG-145 wants anyway |
| (b) Keep it sealed | | Reversible | The key stays in every backup |

**Choice:** (a). **Applied in the spec:** R-SIG-045, R-SIG-048, R-SIG-059.

### Q-SIG-150 · The job's frame: kinds the packages register, one discovery step per run, a job that only switches without a kind

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A package that signs registers a `job.Kind` (its name, `Sign` in a transaction that holds the current identity's row, an optional `Discover`); the job takes due rows of the registered kinds only, runs one discovery step of 10,000 items per kind and run (a step that reached the last item starts the next pass at the first), and a failed row is due again a day after its last attempt; with no kind registered the job switches and reschedules and signs nothing (chosen) | | The npm and the attestation packages add a kind and nothing of the frame; rows of a kind not built yet stay untouched | Discovery passes start again as often as the task runs; a package with a costly discovery bounds it itself |
| (b) The frame knows npm and attestations by name | | | Every package changes the frame |

**Choice:** (a). **Applied in the spec:** R-SIG-049. Code: [job/kinds.go](../../internal/signing/job/kinds.go), [job/job.go](../../internal/signing/job/job.go).

### Q-SIG-151 · The identity's files are read again from every second, as the TLS pairs are

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It changes R-SIG-058's
lower bound of `signing.identity.reload_interval` from 10 s to 1 s.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 1 s to 1 h, default 1 minute (chosen) | `server.tls.reload_interval` takes 1 s | The read is three small files compared by content; the integration test rotates in seconds | — |
| (b) 10 s to 1 h | | | No gain, and a test of a rotation waits ten seconds |

**Choice:** (a). **Applied in the spec:** R-SIG-058.

### Q-SIG-152 · The identity's migration adds the column of the issued signatures; the attestations' keys come with the attestations

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Migration 00101 adds `signatures.identity_id` with `signatures_issued` (R-SIG-054), so that a retirement counts the identity's signatures and both later packages write it; `signature_attachments.source` `issued` and the keys `signing.attestations.*` join with the package that first uses them (chosen) | | The frame is complete for the npm and the attestation packages; no key is documented that nothing reads | Two packages touch the stage 1 tables |
| (b) Everything of R-SIG-054's schema and R-SIG-058's keys now | | One migration | Keys and a CHECK value no code reads |

**Choice:** (a). **Applied in the spec:** R-SIG-054, R-SIG-058.

### Q-SIG-153 · A worker keeps the key of the files and the one before it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The holder keeps the newest key of the files and the one before it; an opened uploaded key is dropped once its identity is neither current nor announced (chosen) | R-SIG-048: "the old key stays in the memory of the workers that loaded it" | The old identity signs until the switch after cert-manager replaced the files; a retired key leaves memory at the next look | — |
| (b) Only the key in the files | | Less held | No worker signs between the renewal and the switch |

**Choice:** (a). **Applied in the spec:** R-SIG-048. Code: [job/holder.go](../../internal/signing/job/holder.go).

### Q-SIG-154 · A removal and a retirement yield no entry of the Bastion's feed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Listed in `noFeedEntry`: what they change on the wire (npm's keys document and the documents with the identity's signatures) reaches a Bastion as those documents' new revisions (chosen) | | No second path for the same change | A Bastion holds the old keys document until its revalidation |
| (b) A feed entry per withdrawal | | Faster | Duplicates the revisions the npm package raises |

**Choice:** (a). **Applied in the spec:** R-SIG-059; [bastion.md](bastion.md). Code: [bastionmain/feed.go](../../internal/bastionmain/feed.go).

### Q-SIG-155 · The public material: a PEM chain, both answers cacheable for a minute

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `chain.pem` as `application/pem-certificate-chain` (RFC 8555), the trusted root as Sigstore's media type, both with `Cache-Control: public, max-age=60` and `nosniff`, read from the replica's snapshot (chosen) | | An admission controller may poll; a switch is announced ten minutes ahead | — |
| (b) `no-store` | | Always current | Every poll reads the database's snapshot |

**Choice:** (a). **Applied in the spec:** R-SIG-055.

### Q-SIG-156 · The npm format reads Quader's keys and signatures through its data port

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Stage 2's second
package; R-SIG-050 says what the documents and the keys endpoint serve and leaves open how the format, which runs no SQL (R-ARCH-008),
learns it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The npm data port: `LocalDocument` and `LocalVersion` read each version's served signatures in the statement that reads the document's rows, and `RegistryKeys` answers Quader's keys, which the composition root takes from the replica's snapshot of the identities (chosen) | The data port is the format's own (`rows`, `internal/formatdata/npm`); it already reaches beyond npm's tables for the background fetch | The signatures belong to the snapshot of the revision the rendition is keyed by; the format contract stays as it is while another package changes it | The data port names a table of the signing tree in one statement |
| (b) A service of the Host (`formats.SignatureVerdicts` gains the keys and the issued signatures) | | Every format could ask the same | A change of the frozen contract for one format; the signatures would be read in a second statement, outside the snapshot of the document |
| (c) The format renders without signatures and a host hook adds them | | | The rendition cache and the validator would not cover them |

**Choice:** (a). **Applied in the spec:** R-SIG-050. Code: [formatdata/npm/read.go](../../internal/formatdata/npm/read.go),
[handlers_signatures.go](../../internal/formats/npm/handlers_signatures.go), [wire_signing.go](../../internal/app/wire_signing.go) `npmSigningPort`.

### Q-SIG-157 · One operation signs the due versions of a package together

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-050 raises a
package's revision "once per package and job run"; the frame of Q-SIG-150 runs one row per operation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The operation of a row locks the version's package, takes the package's other due rows that no other operation holds (`FOR UPDATE SKIP LOCKED`, at most 1,000 versions), signs every one that carries no served signature, and raises the revision once (chosen) | | Discovery after an installation's first identity raises a package of 500 versions once, not 500 times; no deadlock with an operation that waits for the package's lock, because a held row is skipped | `quader_signing_operations_total` counts operations, not versions |
| (b) One version per operation, a revision per version | | Simplest | A revision, a rendition and a merge per version of a package |
| (c) Sign every row first, raise the touched packages after the run | | One raise per package exactly | Between the signature's commit and the raise a replica renders new bytes under the old revision |

**Choice:** (a). **Applied in the spec:** R-SIG-049, R-SIG-050, R-SIG-057. Code: [npmsign.go](../../internal/signing/npmsign/npmsign.go) `Sign`.

### Q-SIG-158 · A publish writes its work only while signing is on and an identity is current

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The publish's transaction writes the row (reason `upload`, priority 0) only while `signing.enabled` is true and an identity is current, in one statement (`SigningEnqueueWorkWhileCurrent`); otherwise discovery signs the version with the first identity (chosen) | | An installation that never signs keeps no rows of work; the first identity's backlog is discovery's, as R-SIG-049 says | A publish in the moment an identity becomes current waits for discovery, at most the task's ten minutes |
| (b) Every publish writes a row | | No window | A row per publish for ever in an installation without an identity |
| (c) No row; discovery alone | | Nothing in the publish's transaction | Ten minutes without a signature after every publish, against R-SIG-050's two seconds |

**Choice:** (a). **Applied in the spec:** R-SIG-049. Code: [store/work.go](../../internal/signing/store/work.go) `EnqueueWhileCurrent`.

### Q-SIG-159 · A document serves a signature by its identity's state, read in the document's statement

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-045 says
which identities' signatures are on the wire; R-SIG-048 raises the revisions when that changes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The statement that reads a document's rows joins each version's `issued` attachments to the signing identities and takes the scheme `npm-registry` of a current or previous identity while one is current (chosen) | | One snapshot: rows, revision and signatures agree; no write per signature on a change of the identities | Until the job raised the revisions (below), a replica that renders afresh serves the new set under the old revision; its validator says so ([Q-SIG-28270](#q-sig-28270--a-local-npm-documents-validator-names-the-identities-its-statement-read)) |
| (b) A served flag on each signature, written on every change of the identities | | The document reads a column | A million writes per removal; the flag and the states can disagree |
| (c) The format filters by the keyids of its snapshot and keys the rendition by them | | No revision raise for the replica's own cache | A Bastion and a virtual repository's merge follow revisions, not keyids, and would keep the old document |

**Choice:** (a). **Applied in the spec:** R-SIG-045, R-SIG-048, R-SIG-050. Code: [npm_local.sql](../../internal/meta/postgres/queries/npm_local.sql)
`NPMLocalDocument`, `NPMLocalVersion`; `signing.NPMServed`.

### Q-SIG-160 · The job compares what the documents serve in every run and raises the revisions itself

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signing_settings.served` keeps per kind the identities whose signatures the documents served at the job's last look; every run compares it with `signing.NPMServed` of the identities, also with signing off and with no identity current, raises the packages whose versions carry a signature of an identity that joined or left the set, 1,000 per transaction, writes work for a retired identity's versions, then stores the set; the frame calls the kind's `Served` (chosen) | | A removal, a retirement, the first current identity after none, a switch and a restore's replay are one rule; a run cut short raises again, which costs a revision | A column more; the raise waits for the job, which every identity change wakes |
| (b) The identity's writes raise the revisions in their own transaction | | No window | A removal in the administrator's request raises a million packages; the files' watcher and the journal's replay would each need it too |
| (c) A queue of changes the identity's writes append | | Exact | Duplicates the comparison of (a) with more state |

**Choice:** (a). **Applied in the spec:** R-SIG-048, R-SIG-059. Code: [npmsign.go](../../internal/signing/npmsign/npmsign.go) `Served`,
[job/job.go](../../internal/signing/job/job.go) `served`, migration 00103.

### Q-SIG-161 · npm's signatures are written through a signature store of their own, whatever signatures.enabled

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Stage 1's store is
built only while `signatures.enabled` is true (R-SIG-040).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The kind `npm` writes through a signature store of the runner alone (no bounds, no wake-up of stage 1's job); `signing.enabled` decides whether Quader signs (chosen) | | One switch per stage; an installation that does not check signatures still signs its packages | With stage 1 off, the signatures a retirement detached stay until stage 1's job runs again (rows of a few hundred bytes) |
| (b) No npm signing while `signatures.enabled` is false | | | Two switches for one feature, against the owner's frame of stage 2 |

**Choice:** (a). **Applied in the spec:** R-SIG-054, R-SIG-058. Code: [wire_signing.go](../../internal/app/wire_signing.go) `npmSigningKind`.

### Q-SIG-162 · A signature made again after a retirement replaces the retired one's attachment

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The operation that signs a version removes the version's `issued` attachments of a retired identity in its transaction (chosen) | | A version carries one served signature and the API lists what is served; the retired signature leaves the tables through stage 1's orphan removal | The API no longer shows that a retired identity once signed the version; `signing.identity.retired` keeps the count |
| (b) Keep the retired identity's attachments | | History at the version | The signatures answer lists signatures that are never served again |

**Choice:** (a). **Applied in the spec:** R-SIG-048, R-SIG-050. Code: [store/issued.go](../../internal/signatures/store/issued.go) `DetachRetiredIssued`.

### Q-SIG-163 · The client setup's tab Verify comes with the attestations

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-055 names one
tab for `npm.verify.signatures` and for every client's attestation check.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The tab, the kit's new section and the API's filter by the identity are built once, by the attestation package, which adds `npm.verify.signatures` beside every client's `<client>.verify.attestation` (chosen) | | One mechanism built once; the format contract's kit is not changed by two packages in parallel | Until the attestations land, the client setup does not show `npm audit signatures` |
| (b) Build the tab here for npm alone | | npm's line sooner | The section, the kit's check 8 and the filter built twice, by two builders at once |
| (c) No snippet for npm | | | npm's one command is what R-SIG-050 is for |

**Choice:** (a). **Applied in the spec:** R-SIG-050, R-SIG-055.

### Q-SIG-170 · The section's forms are dialogs; the request stands in the section

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The first half of
package 4; R-SIG-056 names the controls and leaves their form open.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Create signing key**, **Replace**, **Upload certificate** and **Import key and certificate** open dialogs; a pending key's request stands in the section as a file window with **Copy** and **Download** (the client setup's `<quader-code-window>`), with **Upload certificate** and **Discard** below it; **Remove**, **Discard** and **Retire** ask first (chosen) | The page's **Add trust anchor** and **Block signer** (Q-SIG-129) | One way for every form of the page; the request survives a reload because it is the server's, not the dialog's; days may pass between the request and the CA's answer | — |
| (b) The forms inline in the section | | No dialog | The section grows by a form an administrator uses once a year, against simple by default |
| (c) A wizard of three steps | | Guides the first time | The steps lie days apart; a wizard does not survive the wait |

**Choice:** (a). **Applied in the spec:** R-SIG-056. Code: [signing-identity.ts](../../web/src/app/features/settings/signing-identity.ts),
[signing-dialogs.ts](../../web/src/app/features/settings/signing-dialogs.ts).

### Q-SIG-171 · The key request takes one URI and one e-mail address

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One field **URI**, holding the base URL, and one **E-mail address** behind **More options**; more through the API, which takes 8 of each (chosen) | | The first URI is the identity a verifier names (R-SIG-045), and an installation names one; the form stays a form of single fields | A second URI needs the API |
| (b) A list editor for each | | Everything the API takes | A list control for what nearly nobody fills twice |

**Choice:** (a). The country is a field of two letters, upper-cased before it is sent. **Applied in the spec:** R-SIG-056.

### Q-SIG-172 · Import key and certificate stays behind More options beside an uploaded identity too

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-056 places it
in the state without an identity and says nothing of the others.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Behind the section's **More options** while the Helm values name no identity and no key is pending or announced, with or without a current upload (chosen) | | A CA that hands out key and certificate together renews that way too; the API takes it and announces the new identity | — |
| (b) Only without an identity | | Shorter section | A renewal by import needs the API |

**Choice:** (a). **Applied in the spec:** R-SIG-056.

### Q-SIG-173 · A refusal of R-SIG-045 reads as its check in plain words, then the server's detail

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The check the refusal names (`(<check>)` at the end of the field error and of a refused pair's reason) as a sentence of the UI's language that says what to ask the CA for, followed by the server's detail with the check's name, which carries what only the server knows (a certificate's dates, a key's curve) (chosen) | | Plain words in both languages without losing the dates; the check is named, as R-SIG-055 wants | The detail stays English in the German UI |
| (b) The server's detail alone | | Short | English only, and no hint what to do |
| (c) The sentence alone | | Short | Drops the dates and the curve |

**Choice:** (a). The refusals beyond the checks (Q-SIG-146's codes, `signing_key_mismatch`, `signing_identity_managed`) are sentences of
the UI that say what to do instead. **Applied in the spec:** R-SIG-056. Code: [signing-words.ts](../../web/src/app/shared/signatures/signing-words.ts),
[problem-messages-signatures.ts](../../web/src/app/core/http/problem-messages-signatures.ts).

### Q-SIG-174 · A write that needs a recent sign-in keeps the key request and the certificate as a draft, never the imported key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As the other admin screens do (R-UI-042): the app's dialog asks for the sign-in on `401 reauthentication_required`; the key request's fields and the certificate with its chain, public material, wait as a draft of the route and their dialog opens again with them after the sign-in; the import keeps nothing and clears the key and the passphrase after any answer (chosen) | The Bastion's token dialog, the Debian key import | Nothing public is typed twice; nothing secret is stored in the browser (R-UI-043) | The import is pasted again after a sign-in |
| (b) Keep nothing | | Simplest | A chain of three certificates pasted again |

**Choice:** (a). A private key pasted by mistake into a field of certificates is not kept either: that field comes back empty and says so
(R-UI-043). **Applied in the spec:** R-SIG-056.

### Q-SIG-175 · The section's states are rendered from answers changed in the browser

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The profile's real answer without an identity, and each other state as that answer changed in the browser by the walk (`renders/signing.ts`), as the scanner replicas' databases are (chosen) | | No private CA and no sealed key in the profile; nothing of the seed's SQL has to follow the schema | The renders do not show the store's own answer for an upload |
| (b) Rows of `signing_identities` written by SQL | | The real answer | An upload's row needs a key sealed by the profile's key ring, and the worker would try to open a fake one |
| (c) The real flow through the API with a CA of the seed | | Everything real | Two rotations wait for the announce period, and the seed needs a CA tool on every runner |

**Choice:** (a). **Applied in the spec:** R-SIG-056; [developer/web-ui.md](../developer/web-ui.md#the-signatures-screens).

### Q-SIG-176 · What the section shows beyond the first bullet

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A note when `signing.enabled` is false; an announced identity below the current one with its facts and the time of its switch; **Previous identities** only while there is one, its rows with the common name and the fingerprint's first groups, the source, the end of validity ("expired" beside it), the span it signed and **Retire**; a stored upload under the Helm values marked "Not in use: the Helm values name the signing identity" (R-SIG-046); **Replace** hidden while a key is pending or announced, **Download trusted root** in **Previous identities** while none is current (chosen) | | Every state the API answers has its words; no control that the API would refuse at once | A longer section in the rare states |
| (b) Only what R-SIG-056 names | | Shorter | An announced identity and the switch off would be invisible |

**Choice:** (a). **Applied in the spec:** R-SIG-056.

### Q-SIG-180 · The format is asked what it attests when the job signs, for stored items, with the host

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Package 3 of stage 2;
R-SIG-044 wrote the method as a pure function of a commit's event.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `AttestationSubjects(ctx, h, repo, items)`, as `Gate`: one subject per stored item, the format may read its data port; the job asks it when it signs and when discovery runs (chosen) | | An image's top-level manifest is known only from the rows of the commit's own transaction and from indexes pushed after it; discovery asks the same method in batches; the kit seeds an item and asks, as for `Gate` | A commit writes work for files that turn out to be no subject (Q-SIG-186) |
| (b) `AttestationSubjects(ev SignatureEvent)`, pure, at the commit | The specification's sketch | No work for a file that is no subject | OCI cannot tell a platform manifest from a top-level one at its commit (the index comes later); discovery has no event |

**Choice:** (a). **Applied in the spec:** R-SIG-044. Code: [signatures.go](../../internal/formats/signatures.go), [formathost/attestations.go](../../internal/formathost/attestations.go).

### Q-SIG-181 · An image's manifest is judged when the job signs, and the statement names no tag

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A manifest by digest that is no attachment and that no stored index of the name lists, judged from `oci_manifests` when the job signs; an attestation of a manifest an index now lists is removed; the statement names the image, the digest and the media type, no tag (chosen) | | An index pushed after its children (the order every client pushes in) takes them out before the first verdicts arrive; a tag moves, the digest is the receipt | A child attested before its index arrived (a repository without the checks, signed at once) loses its attestation when the index comes |
| (b) The tag that brought it in the statement | R-SIG-051's sketch | Names how it arrived | Read in a transaction of the commit's only; a later tag on the same digest makes the statement read wrong |

**Choice:** (a). **Applied in the spec:** R-SIG-044, R-SIG-051. Code: [oci/signatures_attest.go](../../internal/formats/oci/signatures_attest.go).

### Q-SIG-182 · The bundle is built from Sigstore's protobuf types, not with sigstore-go's sign package

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-052 named
sigstore-go's `sign.Bundle`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The DSSE envelope and the bundle written from `protobuf-specs`' types, read back through sigstore-go's `pkg/bundle` before they are stored (chosen) | | No module more: `pkg/sign` imports a Fulcio client with an OAuth flow (go-oidc, go-jose, golang.org/x/oauth2, a browser opener), which `go mod tidy` adds for one signature with a key the worker holds | Twenty lines that sign the pre-authentication encoding themselves |
| (b) `sign.Bundle` over `sign.DSSEData` | The specification's text | The library's own path | Four modules more in the binary of every role, none of them used |

**Choice:** (a). **Applied in the spec:** R-SIG-052. Code: [signing/bundle](../../internal/signing/bundle/bundle.go).

### Q-SIG-183 · The referrer stands in a local repository only; a remote's and a virtual's images are attested through the API

Status: **Decided by the development agent** — selected from the options below, within option (b) of Q-SIG-66; it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A referrer in a local repository whose image has no `.sig` or `.att` tag; a remote's and a virtual's images through the API with the reason `no_referrers_api` (chosen) | | The item store takes the system's write into a local repository only; a remote's referrers answer is the upstream's document, which Quader would have to rewrite; nothing of a publisher's can be hidden; a virtual repository lists the referrers of its local members, where the rule held | A cluster engine finds no attestation of a remote's image ([H-1215](../security/artifact-signatures.md#h-1215--a-remotes-and-a-virtuals-images-carry-quaders-attestation-only-through-the-api)) |
| (b) R-SIG-054's remote: Quader's referrer stored in the cache and appended to the upstream's answer, removed when the background fetch finds an older tag | | Remote images found among their referrers | The cache's referrers are the upstream's documents; a write beside them and a rewrite of the upstream's answer per request; the virtual union's filter per member |

**Choice:** (a). The development agent would revisit (b) when a cluster engine of the owner verifies Quader's receipt of remote images.
**Applied in the spec:** R-SIG-054. Code: [oci/signatures_referrer.go](../../internal/formats/oci/signatures_referrer.go).

### Q-SIG-184 · The bundle is kept in PostgreSQL for every format; an image's referrer is a copy on the wire

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-054 named the
referrer's layer blob as an image's object.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signature_objects.raw` for every attestation; the referrer (the empty config, the bundle as its layer, the manifest) committed through the item store as `system:signing`, whose commit no hook detects, attests or records an origin for, and which OCI's `OnCommit` admits by a payload of its own (chosen) | | One store and one route for every format; the referrer can be made again from the stored bundle with the same digest; a referrer removed (an older tag arrived, a user deleted it) loses no attestation | The bundle is stored twice for a local image (about 2.5 KiB) |
| (b) The referrer's layer as the object (`item_blob`) | The specification's text | One copy | The attestation's rows depend on items a user may delete; detection of the referrer would record a second signature of no identity |

**Choice:** (a). **Applied in the spec:** R-SIG-054. Code: [formathost/attestations.go](../../internal/formathost/attestations.go), [oci/hooks.go](../../internal/formats/oci/hooks.go).

### Q-SIG-185 · The job keeps an index of what it issued: signing_attestations

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One row per attested item: the signature, the identity, the malware state and release it names, the blobs it names (GIN), where it is served and why (chosen) | | A changed verdict of a layer finds the image's attestation by one statement; discovery finds what lacks the current identity's attestation and what lost its referrer; the route reads one row | A table more, whose rows go with their item |
| (b) Read it all from stage 1's tables | | No table | The blobs an image's statement names and its placement have no column there |

**Choice:** (a). **Applied in the spec:** R-SIG-054, R-SIG-059. Code: migration 00105.

### Q-SIG-186 · Every committed file of a format that attests is work; the format decides when the job signs

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit hook writes a row for every file a client or a fill stores in a format whose declaration attests something (not a generated file, not a system repository, not the job's own referrer) (chosen) | | One rule for every format; no format is asked in the commit's transaction | An image's layers and configs become rows the job ends without a signature: one short transaction each, once |
| (b) Ask the format at the commit | | Fewer rows | Q-SIG-180's reasons |

**Choice:** (a). **Applied in the spec:** R-SIG-053. Code: [formathost/hooks.go](../../internal/formathost/hooks.go), [signing/attest/work.go](../../internal/signing/attest/work.go).

### Q-SIG-187 · A new attestation waits without spending an attempt and looks again after a quarter of its item's age

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The operation answers `signing.Later`: the row is due again after a quarter of the item's age (5 s to 5 min, never after the bound of `wait_for_checks`), spends no attempt; a changed malware verdict makes it due at once; the job wakes itself for the earliest waiting row (chosen) | | A fresh upload's first verdicts are met within seconds; an hour of waiting costs about 20 looks; no wiring of the vulnerability and the signature jobs into the signing | The vulnerability evaluation and stage 1's checks are met by the poll, not by a signal |
| (b) Every check that answers wakes the job | | No poll | Three jobs wired to the signing's tables |

**Choice:** (a). **Applied in the spec:** R-SIG-053. Code: [signing.go](../../internal/signing/signing.go) `Later`, [job/job.go](../../internal/signing/job/job.go).

### Q-SIG-188 · The tab verify is one snippet per client, written by the core

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `<client>.verify.attestation`: the trusted root's download and `cosign verify-attestation` against the image by digest, or for every other format the bundle's download from the API (with the token's reference by the credential mode) and `cosign verify-blob-attestation`; answered while an identity is current and signing is on, never for a Bastion, whose URL space has no API (chosen) | | The same for every client of a format, no template per format, the identity known to the core alone | The command names a placeholder digest or path, which the reader replaces |
| (b) A template per format | | The format's words | Twenty formats write the same command |

**Choice:** (a). **Applied in the spec:** R-SIG-055, R-SIG-056. Code: [setup_verify.go](../../internal/api/v1/setup_verify.go).

### Q-SIG-189 · A fill's upstream is the URL the item was fetched from

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `items.upstream_url`, without user info (chosen) | | A fact of the receipt, stored with the item; a mirror's or a background download's fill names its URL too | Longer than the remote's base URL |
| (b) The remote's configured upstream | R-SIG-051's example | Short | The configuration may change; it is no fact of the receipt |

**Choice:** (a). **Applied in the spec:** R-SIG-051.

### Q-SIG-190 · The vulnerability snapshot is the report's evaluation, read over every repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The report of the scanning (`report.Service.Version`) with a read scope over every repository: the evaluation, the grade, the open findings per severity and the date of the data of the version in its repository; an image by its manifest's digest; a format or a file without a version `not_covered` (chosen) | | The same evaluation the screens show; `pending_scan` and `pending_data` are what a new attestation waits for | A worker builds a report of its own at its first attestation |
| (b) A statement of the signing's own | | No report on the worker | A second derivation of R-VULN-001 |

**Choice:** (a). **Applied in the spec:** R-SIG-051, R-SIG-053. Code: [app/wire_attestations.go](../../internal/app/wire_attestations.go).

### Q-SIG-191 · A retired identity's attestation is not served by the route; its referrer stays until the job made it again

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The route serves an attestation while its identity is current or previous; the retirement writes the identity's attestations as work at priority 2, which replaces each, and its referrer with it (chosen) | | No item store in the retirement's transaction; the window is the job's backlog | An image's referrer of the retired identity stays fetchable until then ([H-1216](../security/artifact-signatures.md#h-1216--a-retired-identitys-referrer-stays-among-an-images-referrers-until-the-job-made-it-again)) |
| (b) The retirement removes every referrer | | No window | Thousands of item removals in one administrator's request |

**Choice:** (a). **Applied in the spec:** R-SIG-048, R-SIG-054. Code: [store.go](../../internal/signing/store/store.go) `Retire`.

### Q-SIG-192 · cosign reaches the set `oci` alone, as its binary copied onto the control-plane node

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Package 3 of stage 2
first put cosign into the Docker client image, which the sets `oci`, `oci-closing` and `oci-long` all load into kind; only `oci` runs
cosign (R-SIG-052, and the pusher's signature in a gated repository of R-SIG-064).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A third image of the OCI clients, the official binary alone on `scratch` (`quader-e2e-ociclients-cosign:dev`); for the set `oci` deploy/dev/e2e.sh copies the binary onto the control-plane node, the client pods mount the directory (`hostPath`) and the entrypoint links it as `cosign` (chosen) | | `oci-closing` and `oci-long` load 136 MB less into kind; the binary comes from the clients' cache tar, not from a registry outside; no feature of the cluster is needed | A `hostPath` in the clients' namespace, which is privileged already; `e2e (oci)` still moves the binary's 136 MB per run |
| (b) cosign in the Docker client image | Package 3's first form | One image | Every OCI set loads it, two of them without an assertion that needs it |
| (c) A Kubernetes image volume of the cosign image | | No copy on the node | The feature's state on every runner's kind node would have to be checked and carried; not checked |
| (d) cosign on the runner, outside the cluster | | Nothing in kind | A download per run from outside, which the client images' cache exists to avoid (F-158); the clients' network and CA would have to be rebuilt on the runner |

**Choice:** (a). No smaller real cosign exists: the release binary is the 136 MB. **Applied in the spec:** R-SIG-052, R-SIG-060. Code:
[Dockerfile.cosign](../../test/e2e/ociclients/Dockerfile.cosign), [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) `oci_tools_node`,
[oci-clients.yaml](../../deploy/dev/oci-clients.yaml).

### Q-SIG-196 · A release is judged as the gate switched on with the stored anchors

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Taken when package 2
of stage 3 was built.

Context: R-SIG-070 releases "an artifact the gate refuses" and answers 409 for one that passes; it does not say what a release on a repository
whose gate is off is.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The release judges the gate as if it were on, with the stored anchors (chosen) | | The preview of R-SIG-072 shows what switching on would refuse; a team releases those first and switches on without an outage | A release can stand for a gate that is never switched on |
| (b) 409 `nothing_to_release` while the gate is off | | A release exists only where it acts | Switching on refuses the urgent artifacts until someone releases them, in the outage |

**Choice:** (a). **Applied in the spec:** R-SIG-070.

### Q-SIG-197 · A pending artifact can be released

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Whatever the gate does not pass, a pending artifact included, with the reason `pending` (chosen) | | A remote whose fetch never completes (an upstream that does not answer, the worker down) answers 503 to every client; a release ends it | A release of what a check would have passed a minute later |
| (b) Only a refused artifact | | The wording of R-SIG-070 | No way past a check that cannot run but switching the gate off |

**Choice:** (a). **Applied in the spec:** R-SIG-070; the column `signature_releases.refused_reason` takes `pending`.

### Q-SIG-198 · A release names a stored file of the repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The repository (a virtual one: a member the caller reads) must hold a stored file with the digest, else 404; the gate is judged on that file (chosen) | The gate classifies an item by its path | The format decides whether the digest is an artifact at all (a layer passes anyway), and a digest of another repository is not released by mistake | An artifact can be released only while it is stored |
| (b) Any digest | | A release before the upload | The gate cannot say what the digest is, so 409 `nothing_to_release` cannot be decided |

**Choice:** (a). The release itself survives the removal of the items, as R-SIG-070 says. **Applied in the spec:** R-SIG-070. Narrowed by
[Q-SIG-503](#q-sig-503--a-release-judges-the-stored-files-of-the-artifact-that-the-caller-reads): a stored file the caller reads.

### Q-SIG-199 · The preview always judges the gate switched on and takes only the anchors

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `?anchors=` alone; absent, the stored anchors; present and empty, any anchor (chosen) | | A preview of the gate switched off answers nothing; one parameter less to explain | The first plan's URL changes |
| (b) `?onlyVerified=true&anchors=` | | The first plan | `onlyVerified=false` would be a preview that previews nothing |

**Choice:** (a). **Applied in the spec:** R-SIG-072, R-SIG-073.

### Q-SIG-200 · The preview reads in the order of the live paths and keeps the newest refused as examples

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The items in the order of the index of live paths (`items_live_path`), the examples the refused artifacts with the highest item ids among those read (chosen) | | No index more on the largest table; a small repository in a large installation is read from its own rows | Beyond the bound the examples are the newest of what was read, not of the repository |
| (b) The items newest first by a new index `(repo_id, id)` | | The examples are the repository's newest | An index more on `items` for one preview |

**Choice:** (a). **Applied in the spec:** R-SIG-072.

### Q-SIG-201 · The purge of a retired repository keeps its releases

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signature_releases` is in the purge's kept list, with the repository's other decisions (chosen) | Q-REPO-376: content goes, configuration stays | A release is a decision about the repository's gate and survives its items by R-SIG-070 | Rows of a retired repository stay |
| (b) Purged with the content | | Nothing of a retired repository stays | A revived repository loses decisions an administrator took |

**Choice:** (a). **Applied in the spec:** R-SIG-070; the list of `test/integration/upstream/purge_test.go`.

### Q-SIG-202 · The impact is the gate's decision under two snapshots, counted per signed artifact and repository

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The candidates are the artifacts whose counting signatures the change touches (by the anchor index, the key index, or the identity); each is judged by the gate's `Judge` under the snapshot of now and the one the change makes, per gated repository; one that passes before and not after and that no release passes is counted (chosen) | | The count subtracts as the gate does (R-SIG-066), chosen anchors and another signature included; no second rule to keep equal | An artifact counts once per gated repository that attaches it (a virtual repository beside its member); an index counts once, not its platforms |
| (b) Count trust rows whose anchors contain the anchor | | One statement | Counts artifacts another anchor still passes, and ignores releases and chosen anchors |

**Choice:** (a). **Applied in the spec:** R-SIG-071.

### Q-SIG-203 · The members refused and gate are each repository's own gate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-073 says "the gate that applies refuses it now in the addressed repository"; through a virtual repository two gates apply (R-SIG-065), and the
version list names no addressed repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each answer's repository judges its own gate: a file's, a version's in the repository it was read from, a virtual repository's over the members that hold the version for the caller; the version answer's entry per repository; in the version list a version is refused when the gate of one repository that holds it for the caller refuses it (chosen) | | One rule; a member's refusal shows in the member's own entry, which the version answer lists beside the virtual one | A virtual repository's member `refused` does not include its holder's gate, and the version list does not include a virtual repository's own gate |
| (b) Every gate a download through the repository would meet | | What a client would get | A version list row would need a decision per virtual repository and member, per page |

**Choice:** (a). **Applied in the spec:** R-SIG-073.

### Q-SIG-204 · passedBy names its kind and the signature's id

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `{"kind": "signature" \| "release", "signature": <id> \| null}` (chosen) | | One object the generated types describe; the id finds the signature in the same answer's list | Not the first plan's two shapes |
| (b) `{"signature": …}` or `{"release": …}` | The first plan | | A union the generated types render loosely |

**Choice:** (a). **Applied in the spec:** R-SIG-073.

### Q-SIG-205 · A release is read only where the signatures do not pass

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The gate reads `signature_releases` of its repository after its decision, only when it is not a pass (chosen) | | A passing download reads no more than package 1 did (R-SIG-064's cost) | One statement more for a refused or pending download |
| (b) Joined into the rows' statement | | One statement for every download | Every gated download pays for the exceptions |

**Choice:** (a). **Applied in the spec:** R-SIG-062, R-SIG-070.

### Q-SIG-211 · A writer of the repository reads through the gate where the format's signing tools read the artifact

Status: **Decided by the owner on 2026-11-22: (a), with a trace of every such read** ("a mit spur"); first decided by the development
agent in his absence, after the measurement with real clients of 2026-11-21 (defect 2 of
[signatures.md](../developer/signatures.md#defects-found)). Each served download that passes only for the writer is written as
`signature.download_by_writer` and counted in `quader_signatures_downloads_by_writer_total` (R-SIG-075,
[Q-SIG-240](#q-sig-240--a-writers-head-and-get-of-one-manifest-within-a-minute-are-one-event)).

Context: R-SIG-064 says OCI's signatures arrive after the push; `cosign sign` `GET`s and `notation sign` `HEAD`s the manifest before they
sign, the gate refused that read, and an image pushed while the gate is on could never be signed in its repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A principal that may write to the repository reads through the signature gate where the format's signing tools read the artifact from the repository, which is OCI: manifest `GET` and `HEAD`, by tag and by digest (chosen) | | Who may put content there may read it back to sign it; a consumer with the read right alone stays gated | A token with the write right pulls unverified images ([H-1229](../security/artifact-signatures.md#h-1229--a-holder-of-the-write-right-pulls-unverified-images-of-a-gated-oci-repository)) |
| (b) Every `HEAD` and every read by digest passes | | No right to look up | A kubelet pulls by digest: the commonest pull would bypass the gate |
| (c) Nothing passes; an image is signed in an ungated repository and copied over with its signatures | | The gate means what it says | Quader has no promotion; the flow would have to be built and documented first |
| (d) An unsigned artifact stays readable to its uploader for some minutes | | Narrow | A hole that depends on time |

**Choice:** (a). The write right is asked only where the gate would refuse or hold, never on the pass path, and only for the repository that
holds the item (not through a virtual repository). The malware gate and the vulnerability block are not opened by it. The other formats need
no such read: npm signs the tarball and makes its provenance before the publish, and a publish carries both; NuGet signs the `.nupkg` on the
author's machine before the push; Ansible Galaxy's signature is made over the local `MANIFEST.json` and posted beside the version; a generic
file's signature is made on the local file and uploaded beside it; Debian has no gate. **Applied in the spec:** R-SIG-064; [ADR-237](../decisions.md#adr-237--the-signature-declaration-says-whether-a-writer-reads-to-sign-and-how-the-gate-names-an-artifact);
`formats.SignatureDeclaration.ReadToSign`.

### Q-SIG-212 · A refusal says what is missing: a signature of the publisher or the build

Status: **Decided by the development agent** after the measurement of 2026-11-21 (defect 6).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every reason's text speaks of the signature of the publisher or the build (chosen) | | Only those count (R-SIG-062); an npm package with npm's registry signature, or a nuget.org package with its repository countersignature, is not told it has none | Longer texts |
| (b) The texts as first planned | | Short | "it has no signature" is false where Quader itself shows a registry's signature verified |

**Choice:** (a). **Applied in the spec:** R-SIG-068.

### Q-SIG-213 · The gate's answers name the artifact in its client's words

Status: **Decided by the development agent** after the measurement of 2026-11-21 (defect 7).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format names the artifact (`SignatureDeclaration.ArtifactName`): an image `<name>:<tag>` or `<name>@<digest>`, npm `<name>@<version>`, NuGet `<id> <version>`, Ansible Galaxy `<namespace>.<name>:<version>`; a generic file and `/files/` its path (chosen) | An addition to the contract, which keeps version 9 | The client's own words; the core names no format | A NuGet id as stored, in lower case |
| (b) The stored path | | One rule | `unsigned/_tags/1.0` and `_manifests` are words of Quader's file view, not of the client |

**Choice:** (a). The details link keeps the stored path, which the file's page needs. **Applied in the spec:** R-SIG-068.

### Q-SIG-214 · NuGet's client gets no text in a header, for now

Status: **Decided by the development agent** after the measurement of 2026-11-21 (defect 5). **Replaced by
[Q-SIG-241](#q-sig-241--what-a-client-is-shown-where-it-prints-no-body-of-the-artifacts-refusal)** on 2026-11-23, on its own condition: the
header was measured with the pinned SDK, which prints it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No header now; the measured behaviour stays written down (chosen) | | Nothing claimed that was not seen | `dotnet restore` still shows only the status |
| (b) Send the gate's text in `X-NuGet-Warning` on NuGet's routes | | NuGet's client prints the header for nuget.org's notices | Whether it prints it on an error answer was not measured; showing it needs a run of the pinned .NET SDK against a gated repository, which this change did not make |

**Choice:** (a), revisited when the header is measured with the pinned SDK. **Applied in the spec:** R-SIG-068.

### Q-SIG-216 · Quader reads NuGet's CMS itself, and a signer named by its key

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the measurement of 2026-11-21 ([developer/signatures.md](../developer/signatures.md#defects-found), defect 1). `dotnet nuget sign`
(SDK 10.0.403) and nuget.org write every `SignerInfo` as version 3, naming the signer by `subjectKeyIdentifier` (RFC 5652, section 5.3);
`github.com/digitorus/pkcs7` reads `issuerAndSerialNumber` only, in its newest version too (2026-09-14), as `smallstep/pkcs7` v0.2.3 and
tspclient-go's CMS do. The package already carried its own countersignature reader, attribute checks and signature verification over the
signed attributes; the library parsed the outer `SignedData` and the timestamp tokens.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The reader of `ContentInfo`, `SignedData`, `SignerInfo` (both forms of the signer) and RFC 3161's `TSTInfo` is code of `nugetcms` on `encoding/asn1`; BER is brought to definite lengths by the bounds' walker first; the timestamp token is verified by the same code as the signers (chosen) | | No dependency changes; one reader for the author, the countersignature and the timestamps; the signature is checked over the signed attributes as encoded, not as re-encoded | About 250 lines of ASN.1 that are this repository's to keep |
| (b) Another library that reads both forms | | Written by others | A module more for about 250 lines; none of the CMS readers already in the build reads both (digitorus/pkcs7, tspclient-go's), and a second timestamp reader beside digitorus's; no other library was examined |
| (c) Fork digitorus/pkcs7 through a `replace` | | Smallest diff | A fork to keep against upstream; Renovate cannot raise it |

**Choice:** (a). digitorus/pkcs7 and digitorus/timestamp stay in the build for sigstore-go and for Quader's reading of a Sigstore bundle's
timestamp ([proofs.go](../../internal/signatures/scheme/sigstore/proofs.go)), where the verification is sigstore-go's own; the blind spot
there is [H-1233](../security/artifact-signatures.md#h-1233--a-timestamp-of-a-sigstore-bundle-or-a-notation-signature-whose-authority-names-its-signer-by-its-key-is-not-read).
A certificate without the key identifier extension is named by the SHA-1 of its key (RFC 5280, section 4.2.1.2, method 1); both
signatures of the real tools carry the extension, so that fallback is tested with the tests' own signatures only. **Applied in the
spec:** R-SIG-014, R-SIG-029, R-SIG-042.

### Q-SIG-217 · A batch replaces the attachments of its own sources only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the measurement's defect 3. A signature posted for a local Ansible version is attached at the archive's item (so that it goes with
the version) with the source `upload`; discovery records the detector's batch of that item, which carries nothing, and the statement that
replaces a carrier's attachments removed every attachment of the item, the posted one with it. Stage 2's signatures Quader issues are
attached at the signed item too (`issued`, R-SIG-054). `upload` was also the source of npm's provenance bundle, which the npm detector
names.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A batch names the sources it speaks for and replaces attachments of those only; a detector's batch speaks for the eight sources a detector names, the management API's for `upload`; `issued` is written and removed by the job `signing` through statements of its own (`RecordIssued`, `DetachRetiredIssued`), so no batch speaks for it and stage 2's exception in the statement (`source <> 'issued'`) becomes a case of the rule; npm's provenance bundle, stored beside its tarball and judged by its gate as a signature file, is attached `sibling`, and `formats.SignatureSourceValid` refuses `upload` from a detector (chosen) | | One rule for every writer and format; no migration, no API change, no change of the format contract's surface; the writers' sources are disjoint and a detector cannot take one of the others' | npm's provenance bundle shows the source `sibling` where it showed `upload` |
| (b) A source of its own for a posted signature (`posted`), npm keeping `upload` | | `upload` keeps its meaning for npm | A migration of the source's CHECK and an API enum for one writer; the same three places stage 2 changes for `issued` |
| (c) Each format declares the sources its detector names, and the batch replaces those | | Per format exact | A change of the frozen contract for a storage rule; nothing stops a format's detector and its API sharing a source |
| (d) The replacement leaves out `upload` and `issued` by name | | Smallest | A special case per writer, the next writer forgotten |

**Choice:** (a). A batch without sources replaces nothing. Rows the defect already removed are not brought back: a version whose posted
signature was lost shows **No signature** and is posted again. **Applied in the spec:** R-SIG-004, R-SIG-028, R-SIG-031, R-SIG-054; the code comment of
`SignatureCandidate.Source` and `SignatureSourceValid` in [architecture.md](architecture.md) R-ARCH-008.

### Q-SIG-218 · A self-signed root's own signature is not judged

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: with defect 1 repaired, nuget.org's repository countersignature of 2023 read `unsupported` (`weak_algorithm`): its chain ends at
DigiCert Assured ID Root CA, self-signed with SHA-1 in 2006, and every certificate of a chain was refused for a weak signature algorithm.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The signature algorithm of a self-signed certificate is not judged; its key is (chosen) | crypto/x509 never verifies a root's own signature; a root is trusted as an anchor | nuget.org's older countersignatures, and a Notation chain to such a root, read as what they are | A root's age is not shown as weak |
| (b) Leave the root out of the chain before the checks | | The same effect | The evidence loses the root the trust step matches an anchor by |
| (c) Keep refusing | | Strict | Most of nuget.org's packages read **Scheme not supported** |

**Choice:** (a), in `pki.CheckCertificate`, so it holds for NuGet and Notation alike. A certificate a chain verifies with SHA-1 (a leaf or an
intermediate) stays `weak_algorithm`. **Applied in the spec:** R-SIG-029.

### Q-SIG-219 · A remote's version reads the document it holds the version as

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the measurement's defect 4. The version's answer takes an OCI tag's subjects from the version's metadata only where the repository
holds the tag as a file whose blob is that manifest; a remote holds its tags as documents (R-OCI-036), so a remote's version had no subject.
The version list had the same gap: it counts the blobs of a version's files.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `SignatureVersionBlobs` also answers the blob of the document a repository lists a version by (`package_version_listing.document_sha256`, a remote's OCI tag), marked as a document; the version's answer reads it for every holder in one call and the version list counts it (chosen) | | Format-neutral: the listing's own column; each holder's own tag, also when the version was read from another repository; the list and the answer agree | One statement more per version answer |
| (b) Trust the metadata's digest for the repository the version was read from | | No statement | A remote that is not that repository still shows nothing, as in the measurement, where the local upstream held the tag first |
| (c) Look up the manifest by its digest path in each holder | | Uses the items API | A remote whose tag moved shows the old image's signatures; OCI's path layout in the API |

**Choice:** (a). npm's, NuGet's, Ansible's and Debian's remotes hold a version's file as an item and needed no change; the generic format has
no remote class; a virtual repository shows the union of its members, a remote member now included. **Applied in the spec:** R-SIG-026.

### Q-SIG-223 · The section reads the preview when it opens and learns from it that the checks are off

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Taken when package 3
of stage 3 (the screens) was built.

Context: R-SIG-074 shows the stored setting's state "when the section opens" and a sentence "while `signatures.enabled` is false"; the switch is
read with `settings:read`, which a project Owner does not hold, and the preview answers `409 signatures_not_enabled` while the checks are off.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The preview is read whenever the section opens, the gate on or off; its `409 signatures_not_enabled` says the checks are off; with the gate off the line reads "Switched on with the stored anchors: …" (chosen) | | One read serves the state line, the sentence and the preview before switching on, for an Owner too | A read of up to 10 s on a large repository each time someone opens the section |
| (b) The preview only while the gate is on, the switch from `GET /api/v1/signatures/settings` | | No read for a gate that is off | An Owner never learns that the checks are off, and nobody sees what switching on would refuse before saving |

**Choice:** (a). The read is bounded (R-SIG-072) and happens only when a writer opens a closed section. **Applied in the spec:** R-SIG-074.

### Q-SIG-224 · A writer who may not weaken gets the narrowings as controls and the rest read-only

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The controls follow the order of R-SIG-061: the box of a gate that is on is read-only; with a stored list, **Any trust anchor** and an anchor not on the list are read-only and the last ticked one cannot be taken away; while the gate is off or accepts any anchor everything is open (chosen) | | The Owner meets no `403 signature_weakening_refused`; a narrowing stays open, as R-SIG-074 says | The rule is spread over the controls instead of one sentence |
| (b) Everything open, the API's `403` shown on save | | Simple | The page offers what it knows fails |
| (c) The whole gate read-only once on | | Simpler | Against "a narrowing stays open to it" |

**Choice:** (a), with the sentence "Only an administrator or someone who triages security findings can loosen this." One **Save changes** writes
the gate and a remote's fetch; a narrowing whose preview refuses anything asks first. **Applied in the spec:** R-SIG-074.

### Q-SIG-225 · The anchors offered are the project's list and, for `settings:read`, the installation's own

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `GET /api/v1/projects/{p}/signatures/anchors` answers every member the project's anchors and the installation's applied ones; the
installation's list with switched-off anchors needs `settings:read`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The project's list for everyone, the installation's own list (switched-off anchors too) for the holder of `settings:read`; a stored reference neither names is **Trust anchor not in use (removed or switched off)** (chosen) | | An Owner sees every anchor that can count in the repository; an administrator sees a switched-off one as such | Without the word for both, an Owner would read a switched-off installation anchor as removed |
| (b) A new operation that resolves the references | | Exact for everyone | An operation more for one word |

**Choice:** (a). The gate treats both alike, it matches nothing (R-SIG-061); the word names both cases (refined on 2026-11-28), so an
Owner who sees only the project's list does not read a switched-off installation anchor as removed. **Applied in the spec:** R-SIG-074.

### Q-SIG-226 · An image's platforms are said to pass through their index where the answer decides it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-074 lists an image's platforms "with their decision"; the member `gate` of R-SIG-073 judges the tag's artifact (the index) and
names the signature that passed it, not a decision per platform.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Where the index passes on its own signature (the passing signature names no platform), each platform reads "Signed through its image index"; a refused index names no platform's decision (chosen) | | Says only what the answer decides; the case R-SIG-074's renders name | A platform pulled by its digest with a signature of its own is not shown as passing under a refused index |
| (b) A decision per platform derived in the browser from the platforms' signatures | | Every platform has a word | Chosen anchors, blocks and the subtraction of R-SIG-066 are the server's: the browser would guess |
| (c) The API answers a decision per platform | | Exact | A change of the API for a case the gate decides at the download anyway |

**Choice:** (a); the development agent would take (c) when a team asks why a platform passes that the screen does not show. **Applied in the
spec:** R-SIG-074. **Amended on 2026-12-03** by the development agent under the owner's rule that an error shows all available information:
(c). The version's answer carries `platforms`, each decided by the server as a pull by digest is (R-SIG-073), and a refused index lists
each platform with its decision; a passing index keeps (a)'s words.

### Q-SIG-227 · The section Releases lists one repository's releases

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-074 puts a closed section **Releases** in the dashboard's view; R-SIG-073 lists releases per repository, and a release names a
digest, not a path.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The section asks for a repository (the view's repository filter by default) and lists its releases; a release's artifact is named where a refused download of the same bytes shows it (chosen) | | Uses the operation as it is; a release is a repository's decision (Q-SIG-88) | No list of every release at once (H-1239, closed by [Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself)) |
| (b) A new operation that lists every release the caller reads | | One list | An operation more, which this package does not need to show a release where it acts |

**Choice:** (a). A released row of the refused downloads also says by whom and when, and offers **Withdraw release**. **Applied in the spec:**
R-SIG-074. **Amended by [Q-SIG-424](#q-sig-424--a-signers-block-lists-the-releases-of-its-artifacts-for-withdrawal-and-withdraws-none-by-itself):** (b), for the review after a block: the section lists every release the reader reads, and a
release names its artifact itself.

### Q-SIG-228 · The client setup's line is read from the full repository document

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The line and the accepted anchors' titles come from the repository document a writer reads, the titles from the project's anchors; a reader of the reduced view of R-REPO-010 gets no line (chosen) | | No change of the API; R-SIG-074 says "read from the repository document" | A plain reader setting up a client does not learn of the gate there |
| (b) The reduced view carries `signatures.onlyVerified` | | Every reader sees it | A member of the configuration in the consumer view, decided at R-REPO-010, not here |

**Choice:** (a), and since 2026-11-28 (b) for the sentence alone: the reduced view carries `signatureGate`, the effective `onlyVerified`,
so every reader setting up a client learns of the gate; the anchors stay the writer's, also in the answers of an artifact's signatures
(Q-SIG-2080). A reader learns that a gate is on, which the first
refusal tells anyway. **Applied in the spec:** R-SIG-074, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-010.

### Q-SIG-229 · The gate's decision is a block above the signatures, and the banner names the version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per repository a block above its signatures in the version's tab and in the file's section: that it serves only verified artifacts, the accepted anchors, the decision with the reason, the release with who, when and why; the version's banner names the version where the repository holds one file of it, else the file (chosen) | | One place for the gate and its actions; the banner says what a client asked for (`chart-render-kit 3.5.0`, not `chart-render-kit-3.5.0.tgz`), as Q-SIG-213 does for the client | A version with several files names each refused file |
| (b) The decision inside the details of each signature | | Near the signatures | The decision is the repository's, not a signature's |

**Choice:** (a). **Applied in the spec:** R-SIG-074. The accepted anchors stand there for who reads the repository's configuration
(Q-SIG-2080).

### Q-SIG-230 · The impact of a block is a step of its dialog, and an impact that cannot be read asks nothing more

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Block signer** asks the impact on its first submit; above 0 the dialog shows the count and the repositories and its button reads **Block signer and refuse them**; a removal, a switch-off and project anchors switched off add the count to their question; an impact that fails leaves the screen's own question (chosen) | | No dialog over a dialog; the count is a help, the change stays the administrator's | A failed count is not said |
| (b) A confirmation over the block's dialog | | One form of question | Two dialogs stacked |

**Choice:** (a). **Applied in the spec:** R-SIG-074.

### Q-SIG-231 · No screen narrows an anchor's material, so none asks its impact

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-SIG-074 asks with the impact when an anchor's material is narrowed; the screens of stage 1 add and remove anchors and switch them,
and edit no material (R-SIG-036).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing asked: the change has no screen; `PATCH` of the material through the API counts as `narrow` for whoever asks the impact (chosen) | | No form built for one question | An administrator who edits material through the API is not asked |
| (b) A form that edits an anchor's material, with the question | | Complete | A screen stage 1 did not specify |

**Choice:** (a). **Applied in the spec:** R-SIG-074.

### Q-SIG-232 · The dashboard's view shares its repository filter and lists the refused downloads first

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Refused downloads** first with its own head (repository, reason), then the findings (search, kind, repository); the repository is one filter of the view (`?repository=`), so a repository's settings link to both (chosen) | | The list with an action first; one address names a repository's whole picture | The repository chip stands in both heads |
| (b) Separate filters per list | | Independent | Two parameters for the same choice |

**Choice:** (a). **Applied in the spec:** R-SIG-074, R-SIG-038.

### Q-SIG-233 · servedAs is a word, and the reason a member beside it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The second half of
package 4 of stage 2; R-SIG-055 names `servedAs` (`referrer` or `api`) and the brief "with the reason for an image where R-SIG-054 gives
one".

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `servedAs` the word R-SIG-055 names, and `servedReason` (`hides_signature`, `no_referrers_api`) beside it, present only for an image served through the API (chosen) | | The member reads as the specification writes it; the reason's absence says "by rule" for every other format; two closed enums | Two members for one fact |
| (b) `servedAs: {"as", "reason"}` | | One member | Not the word R-SIG-055 names; an object for a word in the common case |
| (c) The reason inside `attestation` | | No member more | Where it is served is no fact of the signed statement and changes without it (an older tag arriving) |

**Choice:** (a). **Applied in the spec:** R-SIG-055. Code: [signatures_receipt.go](../../internal/api/v1/signatures_receipt.go).

### Q-SIG-234 · The predicate is decoded from the stored bundle when the answer is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `SignatureViews` reads the bundle (`signature_objects.raw`, about 2.5 KiB) of an issued attestation alone, and the API decodes its DSSE payload with `bundle.Payload` and `statement.Read`, `Build`'s inverse, within the statement's bounds (16 KiB, 32 signatures); a bundle that does not decode leaves the member out (chosen) | | The signed bytes are the one source: what the screen shows is what a verifier reads; no migration and no second copy that could disagree | A decode per receipt per answer: microseconds for a statement of a kilobyte |
| (b) The job writes the facts into a column of `signing_attestations` when it issues | | No decode on read | A migration and a copy of the statement beside the statement |
| (c) The browser downloads the bundle and decodes it | | No change of the answer | A request per receipt, and the screen would parse a signed format |

**Choice:** (a). **Applied in the spec:** R-SIG-055. Code: [statement.go](../../internal/signing/statement/statement.go) `Read`,
[bundle.go](../../internal/signing/bundle/bundle.go) `Payload`, [queries/signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql) `SignatureViews`.

### Q-SIG-235 · No badge beside listed signatures reads "No signature of the publisher"

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. With stage 2 every
local npm version carries Quader's registry signature and every artifact a receipt, so the details of an artifact without a badge list them
under "No signature. No signature found."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) When the badge is `none` and the details list a signature or a receipt: **No signature of the publisher.** "What is listed below confirms where the artifact was published or received, not who built it." (chosen) | | The words agree with the list and say what the badge stands for (Q-SIG-1); a remote's npmjs signature reads right too | Two more sentences to translate |
| (b) Keep "No signature found." | | Nothing changes | Contradicts the list below it on most local npm versions |

**Choice:** (a). The kinds the format knows still follow; a format that knows none says so in words that hold beside the list, and a
file's fact uses the same words ([Q-SIG-530](#q-sig-530--a-registrys-signature-alone-never-reads-as-no-signature-above-it)).
**Applied in the spec:** R-SIG-056. Code: [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts)
`noPublisherSignature`.

### Q-SIG-236 · The job's backlog is one quiet line of the section Signing identity

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. R-SIG-055 answers
`backlog` per kind; the section's builder left it unshown.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One muted line below the identity: "Waiting to be signed: 3 npm versions and 1,204 receipt attestations, the oldest since 14 minutes ago." and, with work at its last attempt, "2 reached their last attempt; the job tries again once a day."; "Nothing waits to be signed." beside a current identity without work; no line without an identity and without work (chosen) | | An administrator sees after a first identity or a rotation that the job works, and that it is done; nothing grows in the section | The kinds are summed into one sentence |
| (b) A facts table per kind | | Every number | Four rows for what is mostly "nothing" |
| (c) Not shown | | | A rotation's hours of work stay invisible |

**Choice:** (a). **Applied in the spec:** R-SIG-056. Code: [signing-identity.html](../../web/src/app/features/settings/signing-identity.html).

### Q-SIG-237 · Quader's own entries are rendered from the real answers changed in the browser

Status: **Decided by the development agent** — selected from the options below, as Q-SIG-175 for the section; it stands until the
owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The seed's real signatures answers with Quader's entries added (and npmjs's signature of the local version replaced by Quader's) in the browser ([renders/receipts.ts](../../web/e2e/renders/receipts.ts)); two new states (`issued` of the version, `receipt` of the image), and the image whose older signature puts its receipt behind the API, the file's details and the section's backlog folded into states that exist (chosen) | | No row of `signing_identities` with a key sealed by the profile; twelve pictures more, not thirty | The renders do not show the store's own answer of an issued entry (the integration area `signing` asserts it) |
| (b) Rows written by SQL | | The real answer | An issued signature names an identity, which needs a sealed key, and the worker would try to open it |
| (c) A real identity in the profile through the API | | Everything real | A CA tool and an import in every seed of every runner, and the job signing every seeded artifact |

**Choice:** (a). **Applied in the spec:** R-SIG-056; [developer/web-ui.md](../developer/web-ui.md#the-signatures-screens).

### Q-SIG-238 · A receipt shows four facts and its download; the rest of its statement is one fold further

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Simple by default
([CLAUDE.md](../../CLAUDE.md#product-simple-by-default-details-on-demand)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A block of its own under **Attestations**, above the others' table: **Issued**, **Malware scan**, **Served** with its reason, **Download attestation** (the route, with the item's permission); **Technical details** hold the time of receipt, the origin, the signature database, the vulnerability state with its data's date, the signatures it names with their integrity states, the signing identity, the predicate, the size and where it is attached; no **Download original**, which is the same bundle (chosen) | R-SIG-056's list | What R-SIG-056 names in front, the statement on demand | The origin stands twice when the fold is open (above as the stored origin, in the fold as the receipt said it) |
| (b) A row of the attestations' table | | One table | A table row has no room for a reason and a download of its own |
| (c) Every fact of the statement in front | | Nothing hidden | A block as long as a publisher's signature for what most readers never open |

**Choice:** (a). **Applied in the spec:** R-SIG-056. Code: [signature-report.html](../../web/src/app/views/signatures/signature-report.html).

### Q-SIG-239 · A retired identity's entries say what follows, and a retired receipt offers no download

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. The API tells by
`issuedBy.state` (R-SIG-055); a retired identity's npm signature is no longer served (R-SIG-048) and its receipt not by the route (Q-SIG-191).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The entry's sentence says that an administrator retired the identity, that it is no longer served, and that Quader signs again with the current identity; the receipt shows no **Download attestation** (chosen) | | The screen says what the wire does; no button that answers 404 | — |
| (b) Hide a retired identity's entries | | Shorter | The window until the job signs again is invisible; the API lists them |

**Choice:** (a). **Applied in the spec:** R-SIG-056. Code: [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts) `issuedSentence`.

### Q-SIG-240 · A writer's HEAD and GET of one manifest within a minute are one event

Status: **Decided by the development agent** when the owner's trace of Q-SIG-211 was built (2026-11-22); it stands until the
owner objects.

Context: the owner kept the writer's read of R-SIG-064 with a trace: an audit event and a metric for each such read. `notation sign` `HEAD`s
and `cosign sign` `GET`s the manifest, and a tool often does both within seconds, so one signing is two or more served downloads. The refusal's
event `signature.download_refused` is written at most once a minute per repository, path and client address on each replica, and its counter
counts every refusal. The auditor's question is who took an artifact without an accepted signature out of a gated repository, which one, and
when.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One event a minute per repository, path, caller and client address on each replica; the metric counts every download (chosen) | The refusal's window with the caller added to its key | One signing is one entry; the caller, the artifact and the time are all there; the counter keeps the number of reads; the bound of the refusal's dedup holds | A second read by the same caller within the minute is in the metric only |
| (b) One event per request | | Every read is a row | One signing is two or more rows; a pipeline that polls a manifest fills the log |
| (c) The refusal's key alone (repository, path, client address) | One window for both events | One rule | Two callers behind one address within a minute are one entry: the caller, which the event exists for, is lost |

**Choice:** (a). The path is the stored path, so a read by tag and one by digest are two events, each naming the artifact as its client
named it (Q-SIG-213). The outcome is `warning`: the download was served, and it is the one served download of a gated repository an auditor
looks at. **Applied in the spec:** R-SIG-064, R-SIG-075. Code: [gate.go](../../internal/signatures/gate/gate.go) `WriterRead`.

### Q-SIG-241 · What a client is shown where it prints no body of the artifact's refusal

Status: **Decided by the development agent** after the measurement with real clients of 2026-11-23 (defect 5 of
[developer/signatures.md](../developer/signatures.md#defects-found)), under the owner's rule of 2026-11-22 that open questions are decided and
written down; it replaces Q-SIG-214. It extends the owner's Q-SIG-79 (the gate acts at download) to the one document a client reads to
download: Ansible Galaxy's version document is refused where its archive is.

Context: R-SIG-068 promises the text of a refusal in every client. Three do not show it. `dotnet restore` prints the status line and never a
body; `ansible-galaxy` prints urllib's status line for the archive (`HTTP Error 403: Forbidden`, the reason phrase Go's server writes
itself); Docker asks a tag by `HEAD`, which has no body, and Podman prints a `503` without its body. Measured on 2026-11-23 with the pinned
clients: `dotnet restore` prints the header `X-NuGet-Warning` of any answer as `warning : <value>`, an error's included, once for every
attempt; `ansible-galaxy` reads the version document before the archive and prints the `detail` of its error (`Error when getting collection
version metadata for <ns>.<name>:<version> from <server> (HTTP Code: 403, Message: <detail> Code: <code>)`); Docker turns a `403` of its
`HEAD` into a `GET` and prints that body, and retries a `503` of its `HEAD` once without one. The same holds for the malware gate's and the
vulnerability block's answers, which these clients show no better (R-MAL-016).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each client where it reads text: NuGet's answers of the three download checks carry their text in `X-NuGet-Warning`; Ansible Galaxy's version document answers what the archive's download would (the three checks of the stored archive, without serving it); OCI's pending answer stays as it is, and what Docker, Podman and the kubelet show is said per client (chosen) | Two places of the formats, one host call (`ItemStore.Check`, `Resolver.Check`) | Every refusal reaches NuGet's and Ansible's users in words, with what to do; the gate's decision and its texts stay one; the malware gate and the vulnerability block profit alike | NuGet prints the warning once per attempt (six times); a version document of a gated repository costs the checks' statements; a pending image shows no text in any OCI client |
| (b) A reason phrase of Quader's own over HTTP/1.1 | The status line carries the text | `ansible-galaxy` and NuGet print it | Go's server writes the standard phrase, so the connection would be hijacked past the request's logging and metrics; HTTP/2 has none; RFC 9112 tells clients to ignore it |
| (c) For OCI's pending `HEAD`, a status that makes the client `GET` the body (a 4xx in place of the `503`) | | Docker would print the text | A wrong status for a temporary state, chosen for one client's fallback; a kubelet would back off as for a refusal |
| (d) Nothing; the limits written down (Q-SIG-214) | | Nothing to build | `dotnet restore` blames the feed after six 503s, and an Ansible user learns only "Forbidden" |

**Choice:** (a). The header carries only the answers of the checks of R-SIG-069 (`signature_not_verified`, `signature_check_pending`,
`malware_found`, `malware_not_checked`, `malware_check_pending`, `vulnerability_blocked`, `vulnerability_data_missing`): a restore asks
its sources with 404s and warnings on them would bury the one that matters, and the download limits' `429` is
[usage-and-limits.md](usage-and-limits.md)'s Gap 1, the owner's to decide, which now has this measurement. The version document asks the
archive's checks in every class (local, remote, virtual); an archive no repository of the request stores yet is judged at its download alone
(R-SIG-064). The OCI clients' pending answer stays a bare status (R-SIG-068). **Applied in the spec:**
R-SIG-064, R-SIG-068, R-SIG-078; [formats/nuget.md](formats/nuget.md) R-NUGET-002; [formats/ansible.md](formats/ansible.md) R-ANS-004;
[architecture.md](architecture.md) R-ARCH-008 (ADR-256).

### Q-SIG-422 · A writer's HEAD through the gate is not a read: it is served and neither counted nor written

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. It replaces the
part of [Q-SIG-240](#q-sig-240--a-writers-head-and-get-of-one-manifest-within-a-minute-are-one-event) that counted a `HEAD`. Found by the
builder of the signatures with the real clients on 2026-11-23: after a few pushes and signings with Docker, cosign and Notation the
counter stood at 29. Read in the code the same day: the serve point decides the gate for `GET` and `HEAD` alike
(`serveChecks` in [signature_gate.go](../../internal/formathost/signature_gate.go)), and `Gate.WriterRead` counted and wrote every served
pass of a writer. A push asks whether each manifest it is about to put exists with a `HEAD` by digest, so every push of an image the
repository holds already (a second tag, a retried push, each platform of an index) was a "download by writer"; a signing tool resolves a
tag to its digest with a `HEAD`, which `notation sign` does instead of a `GET`. A `HEAD` answers the digest, the size and the media type,
none of the content the gate holds back from a reader. A blob (a layer, a config) is no artifact of the gate (R-SIG-063), so a push's
`HEAD`s of its blobs never reached the count.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A writer's `HEAD` is decided and served as before, and `WriterRead` records nothing for it; a `GET` (and a `Range` of it) is counted and written as before (chosen) | The trace is the content that left | The event says what its name says: an artifact without an accepted signature taken out of a gated repository; a push leaves none | `notation sign`, which only resolves, leaves no trace; it reads no content either |
| (b) Count a `HEAD` and leave it out of the event | | The metric shows every pass | The metric then says "downloads" of what was not downloaded, and the push's count stays |
| (c) Ask the push's `HEAD` apart from the signing tool's | | — | Nothing in a `HEAD` tells a push from a tool's resolution |

**Choice:** (a). A conditional `GET` answered `304` is still counted, since the gate decides before the condition is read; neither signing
tool nor a push sends one for a manifest. **Applied in the spec:** R-SIG-064, R-SIG-075, the metric of R-SIG-075's table;
[artifact-signatures.md](../security/artifact-signatures.md) H-1229. Code: `Download.Head` and `Gate.WriterRead` in
[gate.go](../../internal/signatures/gate/gate.go), set by `gateDownload` in [signature_gate.go](../../internal/formathost/signature_gate.go)
from the request's method; `serve.go` is unchanged. Tests: `TestR_SIG_064_AWritersReadIsAuditedAndCounted` (unit,
`internal/signatures/gate`: a writer's `HEAD` through `Serve.Run` and through `Check` records nothing, two `GET`s one event and two counts),
and the pusher's read in `TestR_SIG_070_ReleasesPreviewImpactAndTheAPI` (integration, area `signatures`: after the `HEAD` the replica's
`quader_signatures_downloads_by_writer_total{reason="missing"}` has no series, after the `GET` it is 1).

### Q-SIG-423 · The signature has a status badge, in every state

Status: **Decided by the development agent** on 2026-12-01 (the status badges' package 1, the research's open question 3); it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A badge **Signature** in every state, **No signature** where the product draws none (chosen) | Three checks, one address scheme | A README shows what the version page shows; the author chooses whether to embed it, the panel of package 2 offers it | A README may advertise **No signature** |
| (b) Only while the newest version is verified | The badge vanishes otherwise | Never a negative badge | A badge that turns into **not found** when a signature goes, which reads as an error |
| (c) None | Two checks | Smaller | The owner's malware and vulnerabilities only; a signature is the third public fact of a version |

**Choice:** (a). **Applied in the spec:** R-SIG-079.

### Q-SIG-429 · npm's work is written only while the current identity signs npm

Status: **Decided by the development agent on 2026-12-09**, with Q-SIG-53 (b); it stands until the owner objects.

Context: under an identity whose key is not P-256 the npm operation does every row without a signature (Q-SIG-53), but a publish still wrote
its row, and a retirement queued the retired identity's versions again: work that only deletes itself.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The publish's statement writes npm's row only while the current identity has npm's keyid; a retirement queues npm's versions only while the current identity signs npm; discovery, which finds nothing under another key, signs them once a P-256 identity is current (chosen) | One condition more in `SigningEnqueueWorkWhileCurrent`, decided in the publish's transaction | No row whose operation can only drop it | A version published in the moment a P-256 identity becomes current waits for discovery, as Q-SIG-158's window |
| (b) Keep writing the rows | | Nothing to change | A row and an operation per publish that sign nothing |

**Choice:** (a). Nothing is lost at the switch back: discovery starts its pass from the first item whenever it found nothing, and a version
without a served signature and without a row is queued (`TestR_SIG_046_TheIdentityOfTheFilesIsLoadedRotatedAndRefusedWithoutARestart`,
integration). **Applied in the spec:** R-SIG-049. Code: [store/work.go](../../internal/signing/store/work.go) `EnqueueWhileCurrent`,
`Served` of [npmsign.go](../../internal/signing/npmsign/npmsign.go).

### Q-SIG-430 · A refreshed public root checks the invalid verdicts again

Status: **Decided by the development agent on 2026-12-10**; it stands until the owner objects.

Context: the integrity check judges a Sigstore bundle's log entries and timestamps against the public root in use and checks an npm
registry signature with npm's keys (R-SIG-006, R-SIG-007). The task `signature-trust-root` replaces both (R-SIG-017) and raised the anchor
epoch only: the trust job computed the rows again, but no verdict of the check, so a `log_entry_invalid` that a log key the previous root
held decided stood for good. R-SIG-016 already makes such verdicts due when an anchor's material of the installation's scopes changes; the
public root and npm's keys are the material of the shipped anchors `sigstore-public` and `npmjs`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A stored refresh is a change of the material of `sigstore-public` and `npmjs`: in its transaction it makes the `invalid` verdicts of `signature_mismatch`, `log_entry_invalid` and `timestamp_invalid` due and wakes `signature-verify` (`recheckInvalid`, chosen) | one call in `StoreTrustRoot` | One rule for every change of the installation's material; only the invalid signatures' objects are read again, kilobytes each | A refresh that changed nothing they depend on checks them again (each check finds the same and records no event) |
| (b) As (a), and every `valid` Sigstore and npm verdict due too | | A log the previous root did not know and the new one refutes turns `invalid` | Reads every Sigstore and npm signature's object at every refresh, against Q-SIG-5 ("no artifact is read again") |
| (c) The trust step alone, as before | | Nothing to change | The leftover: an invalid verdict of a rotated key never computed again |

**Choice:** (a). A `valid` verdict whose log the previous root did not know and the new one knows is judged by the trust step with the
new root: a log entry that does not verify leaves its row `untrusted`, never `public` (`sigstore.Judge`). **Applied in the spec:**
R-SIG-016, R-SIG-017. Code: [roots.go](../../internal/signatures/store/roots.go) `StoreTrustRoot`.

### Q-SIG-431 · A refresh narrows the anchors of the public root only where it takes something away

Status: **Decided by the development agent on 2026-12-10**; it stands until the owner objects.

Context: a stored refresh made the invalid verdicts due again (Q-SIG-430) but set no `narrowed_epoch`, although Q-SIG-135 counts any change of
an anchor's material as a narrowing. The rows of `sigstore-public`, of `npmjs` and of every Sigstore identity with the trust root `public` were
computed under the previous documents; until the trust job reaches them, the gate passed what a log or a key the refresh withdrew had
verified. A refresh stores whenever the TUF snapshot's version rises, which a re-signing of the snapshot does with both targets unchanged.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every stored refresh narrows those anchors | `markNarrowed` at each refresh | One rule with Q-SIG-135; no comparison | Every re-signed snapshot makes every gated download of a publicly signed artifact wait for the recomputation, for nothing |
| (b) Compare the documents entry by entry: an entry of the previous trusted root (a log, a CA, a CT log, a timestamp authority) or npm key not in the new one unchanged, another member changed, or a document that does not read narrows; added entries narrow nothing (chosen) | `shipped.TrustedRootNarrows`, `NPMKeysNarrow`, in `StoreTrustRoot`'s transaction | Fails closed exactly where the root withdrew or altered trust (a log given an end, a key replaced); an unchanged or wider root costs nothing | A comparison to keep beside the format of `trusted_root.json`; a member the format adds later narrows until it is known |
| (c) Narrow nothing, as before | | Nothing to build | Fails open for the minutes of the recomputation after Sigstore withdraws a compromised log key |

**Choice:** (b). **Rationale:** what a refresh removes or alters is the only part that can refuse an old row; the gate cannot tell without
cryptography which signers it still knows, so it treats the anchor as narrowed (Q-SIG-432 decides what the client sees meanwhile). Additions
are a widening and reach the gate with the trust job's rows (R-SIG-066). Unknown members and unreadable documents narrow, so the comparison
fails closed. A trusted root narrows every Sigstore anchor of the public root (any scope), npm's keys `npmjs` alone. **Applied in the
spec:** R-SIG-066, R-SIG-017, Q-SIG-135. Code: [roots.go](../../internal/signatures/store/roots.go) `markRootNarrowed`,
[narrow.go](../../internal/signatures/shipped/narrow.go). An upgrade's snapshot is compared the same way ([Q-SIG-433](#q-sig-433--an-upgrade-records-the-releases-snapshot-and-narrows-what-it-takes-away)).

### Q-SIG-432 · A row older than a change of material waits for the trust job

Status: **Decided by the development agent on 2026-12-10**; it stands until the owner objects.

Context: R-SIG-066 counted an anchor narrowed after a row for nothing, so a gated download refused at once with `untrusted` (403) until the
trust job wrote the row. For an anchor removed or switched off that is the final answer; for one whose material changed (an administrator's
edit, a release, a refresh under Q-SIG-431) the new row often passes again, and the 403 told the client a signer was untrusted that is not.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse `untrusted` at once, as before | | No wait on the download path | A wrong reason in the client's log and the refusals table; a client that gives up on 403 fails a build the recomputation would have passed |
| (b) Pending: a decision that only an anchor in force with changed material could pass waits (R-SIG-067) and answers `503` with `Retry-After`; another anchor of the row still passes, a removed or switched-off one refuses at once (chosen) | `Snapshot.Narrowed`, `judgeRow` | The answer says what is true (not judged yet); the wait ends with the trust step's signal of every waiting download (Q-SIG-139); never serves | A download waits up to 25 s for each such artifact while the job runs |
| (c) Serve on the old row until the job wrote the new one | | No wait | Fails open: a withdrawn key serves |

**Choice:** (b). Pending never serves, so it fails closed like (a); it only gives the honest answer and lets the waiting work finish.
**Applied in the spec:** R-SIG-066, R-SIG-067. Code: [snapshot.go](../../internal/signatures/gate/snapshot.go) `Narrowed`,
[decide.go](../../internal/signatures/gate/decide.go) `judgeRow`.

### Q-SIG-433 · An upgrade records the release's snapshot and narrows what it takes away

Status: **Decided by the development agent on 2026-12-10**; it stands until the owner objects.

Context: `sigstore-public`'s material names the public root without holding it, and the release's snapshot was stored nowhere, so an
upgrade whose embedded root lost a log compared nothing: neither the anchor epoch rose nor the anchor narrowed, and the gate passed on rows of
the previous root. Subject: installations whose root in use is the release's (`signatures.trust_root.refresh: false`, a refresh that keeps
failing, a release built after the last stored refresh). During a rollout, replicas of both releases run side by side; each trust job builds
its scopes from `TrustMaterial`, which reads a stored document only when it is newer than the replica's own snapshot.

```
quader migrate (release N+1)         signature_trust_roots           replicas
  snapshot N+1 newer than stored? --> documents N+1, version N+1 --> release N:   stored N+1 > own N -> reads N+1
  compare with stored N (narrow.go)                                  release N+1: stored = own        -> reads N+1
  narrowed -> narrowed_epoch on sigstore-public / npmjs
```

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `quader migrate` records the release's documents in `signature_trust_roots` under the release's TUF version when it is newer than every stored one, and compares them with the stored ones through `narrow.go` (chosen) | `ApplyRelease` in migrate's transaction, beside `ApplyShipped` | One writer, once per upgrade, before a replica of the new release serves; replicas of the previous release read the recorded documents from the commit on, so every trust job of the rollout computes with the same root; a stored refresh newer than the release is left alone | The first migrate after this change has nothing recorded to compare with; the stored row no longer says by itself that a refresh stored it, so the settings compare its version with the release's |
| (b) Each replica compares at its start | The same comparison in the startup of every replica | No write in migrate | Many writers racing for one row; a replica of the previous release that restarts during the rollout keeps computing with its older root, and its rows pass the narrowing |
| (c) A column or table of its own for the release's snapshot, not read by `TrustMaterial` | Migration 00228 | The stored refresh keeps its meaning | Replicas of the previous release go on computing with their own root during the rollout and write rows at the raised epoch that the narrowing then counts; a migration for it |

**Choice:** (a). **Rationale:** the table every release already reads with the rule "a stored document newer than mine wins" is the one
place where the new snapshot reaches the old replicas, so the narrowing and the root of the recomputation agree for the whole rollout. A
release older than the stored version (a downgrade, a replica of the previous release that migrates again) records and narrows nothing.
A newer snapshot with the same documents is recorded without raising the epoch; one that only adds raises it for the trust job and narrows
nothing. The shipped anchor `npmjs` also narrows at an upgrade through `ApplyShipped`, whose material is the release's keys (Q-SIG-135).
**Applied in the spec:** R-SIG-017, R-SIG-066. Code: [roots.go](../../internal/signatures/store/roots.go) `ApplyRelease`,
`releaseStepOf`, [settings.go](../../internal/signatures/store/settings.go) `settingsOf`,
[migrate_signatures.go](../../internal/app/migrate_signatures.go). Closes H-2919 (2026-12-10).

### Q-SIG-440 · Terraform: the publisher's SHA256SUMS signature is detected, Quader's own is not

Status: **Decided by the development agent on 2026-12-10** (package TF-4); it stands until the owner objects.

Context: a local Terraform repository signs every provider version's `SHA256SUMS` with its own key, and the clients verify that signature
(formats/terraform.md R-TF-008, Q-TF-8). A publisher may upload its own `SHA256SUMS` and signature with the version; they are kept and
never served by the protocol. Subject: the rows of R-SIG-002 and R-SIG-063 for Terraform, and every Terraform repository whose owner sets
`onlyVerified` (R-SIG-061).

```
upload: zips + publisher/SHA256SUMS + publisher/SHA256SUMS.sig
              │                 │ subject             │ detected: role publisher, source release
              ▼                 ▼                     ▼
gate:   zip = artifact, Covering = blob of publisher/SHA256SUMS ── passes when the publisher's signature passes
served: SHA256SUMS, SHA256SUMS.sig rendered and signed by Quader (generated, never judged)
```

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The publisher's signature is detected with the uploaded `SHA256SUMS` as its subject; a zip is an artifact covered by that `SHA256SUMS`; Quader's own signature is not detected (chosen) | Detect on `publisher/…SHA256SUMS.sig`; `Gate` names the covering blob | The gate passes a provider exactly when its publisher's signature passes against a trusted key; the upload already proved that the `SHA256SUMS` names every zip's SHA-256 (Q-TF-28) | A provider uploaded without the publisher's files never passes `onlyVerified` |
| (b) Detect Quader's own signature as role `registry` | A row for every provider version | Every provider would show a signature | It proves only that the bytes came through Quader, so every provider would pass the gate; Debian's rule is the same (Q-SIG-31) |
| (c) No signature declared, every item `GateNone` | The format of TF-3 | Nothing to build | The gate of a repository with `onlyVerified` passes everything (H-3006) |

**Choice:** (a). **Rationale:** the gate is worth something only where a key other than Quader's speaks for the bytes, and the covering digest
reuses the check the upload makes anyway. A module archive becomes an artifact the gate judges, and no signature can pass one, so
`onlyVerified` refuses modules: what the owner asked for, stated on the setting. **Applied in the spec:** R-SIG-002, R-SIG-044,
R-SIG-063. Code: [signatures.go](../../internal/formats/terraform/signatures.go). Closes H-3006 (2026-12-10).

### Q-SIG-450 · A publisher statement is held at the integrity check, and a difference is an invalid signature

Status: **Decided by the development agent on 2026-12-12** (package PY-P4), specifying the owner's Q-PYPI-38; it stands until the owner
objects.

Context: PyPI's provenance names its publisher beside its attestations, and npm's registry holds a provenance to the package's
`repository`. Today the shipped anchor `sigstore-public` trusts every identity (R-SIG-017), so neither statement is compared with the
certificate. Subject: every `pep740` signature and every npm provenance.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The integrity check compares the certificate with the statement as its last step; a difference is `invalid`, `publisher_mismatch` (chosen) | The statement is stored with the signature or beside its subject: a fact of the bytes, as the subject's digest is | The same verdict in every scope; every path of an invalid signature (event, alert, the page Signatures, the gate) applies unchanged | A moved workflow file makes the next attestation invalid until the publisher is changed where it is named, which is right: the attestation no longer speaks for the publisher named |
| (b) At the trust step: an identity anchor knows a signer only when it matches the statement; a difference reads `untrusted` | Anchors decide trust | — | A false claim reads "Signed · signer not trusted", among the signatures of unknown signers, and alarms nobody |
| (c) Shown, not judged | Both identities in the details | Nothing to decide | The owner's "verified against the publisher's identity" is not met |

**Choice:** (a). **Rationale:** the statement and the certificate are both stored bytes; comparing them needs no anchor, so it belongs where
the digest is compared, and the trust step keeps judging only who the signer is. **Applied in the spec:** R-SIG-080, R-SIG-083.

### Q-SIG-451 · The publisher of a local upload is the CI job that uploaded it, and there is no list of trusted publishers

Status: **Decided by the development agent on 2026-12-12** (package PY-P5), under the owner's rule "simple by default, details on demand";
it stands until the owner objects.

Context: the owner's option (c) of Q-PYPI-38 named "a policy of trusted identities per repository". An upload carries attestations and no
publisher, and PEP 740 leaves the policy to the index. pypi.org takes attestations only from the Trusted Publisher that uploads [V-doc].
The catalog's BEYOND-022 lists three settings without defaults: accept attestations, accepted signer identities, the publisher's kind and
claims.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Quader writes the statement from the CI job that uploaded; the trust roots are the anchors that exist; no setting (chosen) | R-SIG-082's table | The plain path is unchanged; the repository's grants already say which CI jobs may publish to it, so the policy per repository is those grants; pypi.org's own rule | An attestation made in another job than the upload is refused (R-PYPI-026) |
| (b) A list of trusted publishers per repository in its details, empty meaning (a) | A field of the repository document | A repository can name its publishers apart from its grants | A second place that says who may publish; a setting nobody asked for; about 2 builder-days |
| (c) The same list per project, as R-SIG-037's anchors | A section of the project's settings | One list for a project's repositories | As (b), and governed by the administrator's switch |
| (d) No statement: a repository's gate with chosen identity anchors decides | R-SIG-061 as built | Nothing to build | An upload's check would hold an attestation to nothing; without a gate any public identity passes |

**Choice:** (a). The catalog's three settings are not built: an attestation is accepted whenever it passes, the accepted identity is the
uploading job's, and the publisher is written from that job. **Applied in the spec:** R-SIG-082; [formats/pypi.md](formats/pypi.md)
Q-PYPI-38.

### Q-SIG-452 · An upload's attestations are checked in the replica that serves the upload, while it waits

Status: **Decided by the development agent on 2026-12-12** (package PY-P5); it stands until the owner objects. It narrows Q-SIG-5 (the
worker verifies) for this one check: [ADR-435](../decisions.md#adr-435--a-publishers-attestation-is-checked-where-its-upload-waits-with-the-workers-verifier).

Context: PEP 740: "If the index fails to verify any attestation in attestations, it MUST reject the upload." Every other verification runs
in the worker (R-SIG-011, Q-SIG-5), which holds the installation's secrets and reads hostile signature containers
([H-1166](../security/artifact-signatures.md#h-1166--the-worker-reads-hostile-signature-containers-in-a-process-that-holds-secrets)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In the serving replica, synchronously, through `SignatureVerdicts.CheckAttestations` (chosen) | The format calls the host; `internal/signatures` checks | The refusal is the upload's own answer; nothing is stored that fails; the same verifier as the worker's | The `packages` replica parses hostile attestations, within 256 KiB (H-3311) |
| (b) Store, then the worker's check; a failure removes the file | As every signature | Only the worker parses | The file is served until the check, and a client got `200` for a file that then goes |
| (c) Store and hold the file back until the worker's verdict | A quarantine state of items | Only the worker parses | A wait on the job's backlog for every attested upload; a `200` the uploader cannot tell from a refusal; a new state of items |
| (d) Ask the worker over the queue and wait | A request and reply through Valkey | Only the worker parses | Every attested upload depends on the worker's queue and its backlog |

**Choice:** (a). **Rationale:** only (a) keeps PEP 740's rule without lying to the uploader, and the attestation is a few kilobytes of JSON
and DER that the upload's process already holds. **Applied in the spec:** R-SIG-081.

### Q-SIG-453 · The upload's check is offline and needs a verified log entry

Status: **Decided by the development agent on 2026-12-12** (package PY-P5); it stands until the owner objects.

Context: a Fulcio certificate is valid for ten minutes (sampleproject's: 2024-11-06 22:37:07 to 22:47:07 [V-live]); a verifier "may" check
the transparency entries "under its own policy" [V-doc]. Subject: every attested upload, in installations with and without internet.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The public root in use and the anchors' roots; at least one transparency entry verified inside the bundle; no request (chosen) | R-SIG-081 | An upload depends on no service of Sigstore's; the worker's later verdict is the same; works without internet on the release's snapshot (H-1170) | A log key rotated after the root in use is unknown until the task's refresh |
| (b) Ask Rekor for the entry | Online | The log's current state | An upload fails when Rekor is unreachable; an installation without internet takes no attestation |
| (c) The log entry optional | A timestamp or nothing | Wider | Without a time the ten-minute certificate proves nothing (R-SIG-007); PEP 740's objects carry entries anyway [V-live] |

**Choice:** (a). **Applied in the spec:** R-SIG-081.

### Q-SIG-454 · PEP 740's attestation is a scheme of its own, read by converting it into a Sigstore bundle

Status: **Decided by the development agent on 2026-12-12** (package PY-P4); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A scheme `pep740`, converted into a bundle of version 0.3 and checked by the verifier of `sigstore-bundle` (chosen) | As cosign's older layout (Q-SIG-113) | One verifier; the store names what the original is; **Download original** hands the object as it arrived | A conversion to keep beside the upstream's library |
| (b) The scheme `sigstore-bundle` with a locator that converts | No new scheme | No migration of the `CHECK` | The store would call an object a bundle that is not one |
| (c) pypi-attestations itself | The reference implementation | Its rules exactly | A Python library; Quader verifies in process in Go (R-SIG-014) |

**Choice:** (a). **Applied in the spec:** R-SIG-080.

### Q-SIG-455 · npm's provenance is held to the package's repository, and what npm's clients get does not change

Status: **Decided by the development agent on 2026-12-12** (package PY-P7); it stands until the owner objects.

Context: registry.npmjs.org refuses a publish whose provenance names another repository than the package [V-doc]. Quader's local publish
keeps every provenance and offers it to npm when the public Sigstore verifies it (Q-SIG-35); `npm audit signatures` checks the bundle
and its subject, not the repository [I].

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Held at the check as PyPI's; the local endpoint keeps Q-SIG-35's rule, judged by the Sigstore steps alone (chosen) | R-SIG-084 | One mechanism for both formats; Quader's screens and gate say what registry.npmjs.org would have said; npm's clients see what they saw | Quader offers npm a bundle it shows invalid (H-3313) |
| (b) As (a), and the local endpoint withholds such a bundle | — | Quader serves nothing it shows invalid | `npm audit signatures` counts one verified attestation fewer, silently: npm cannot tell a withheld bundle from none |
| (c) Refuse the publish with `422`, as registry.npmjs.org does | — | The registry's own rule | A publish that succeeds today fails |
| (d) npm not held | — | Nothing to build | "A decision at one format holds for every format" (rules.md §5): PyPI's would be the only one |

**Choice:** (a). **Rationale:** the check and the screens are Quader's, the endpoint is npm's protocol; a repository that wants such a
package refused switches its gate on (R-SIG-061). **Applied in the spec:** R-SIG-084; H-3313; [ADR-445](../decisions.md#adr-445--a-format-reads-a-candidates-publisher-statement-from-its-own-rows).

### Q-SIG-456 · The details name a publisher in words and keep identities and digests in the technical details

Status: **Decided by the development agent on 2026-12-12** (package PY-P6); it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) **Published from** "GitHub · acme/tools · workflow release.yml"; the certificate's identity, the log index and the statement's digest in the technical details (chosen) | R-SIG-083 | A person reads which repository and workflow published; R-UI-283 keeps digests out of labels | The full identity is one click further |
| (b) The certificate's identity URI as the signer line, as for a CI job's signature today | — | Complete at once | A person reads `https://github.com/acme/tools/.github/workflows/release.yml@refs/heads/main` to learn the repository |

**Choice:** (a). **Applied in the spec:** R-SIG-083; [formats/pypi.md](formats/pypi.md) R-PYPI-030.

### Q-SIG-457 · The publisher statement is part of its signature row's key

Status: **Decided by the development agent on 2026-12-12** (package PY-P4); it stands until the owner objects.

Context: a row is one signature against one subject (Q-SIG-21), checked once and shown in every repository that attaches it. The statement
is not in the signed bytes: two repositories, or a re-uploaded provenance, can hold the same attestation of the same file under two
statements, and the verdict depends on which one (R-SIG-080).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `publisher` joins the row's unique key, `NULLS NOT DISTINCT` (chosen) | Migration 00248 | Each statement gets its own verdict; a signature without one stays one row; the same statement again is the row that is there | Such a signature is read and checked once per statement |
| (b) The first statement stays, a later one is dropped | — | One row as before | The second repository shows a verdict about a statement it does not hold |
| (c) The latest statement replaces the earlier and the row is checked again | — | One row | The verdict of the first repository changes with what another uploads |

**Choice:** (a). **Applied in the spec:** R-SIG-003, R-SIG-080.

### Q-SIG-459 · With signatures switched off, an upload's attestations are not checked

Status: **Decided by the development agent on 2026-12-12** (package PY-P5); it stands until the owner objects.

Context: `signatures.enabled: false` means no signature is detected, checked or shown (R-SIG-040), and the replica then has no store to read
roots from. A PEP 740 upload still carries attestations where its uploader attaches them. PyPA's publishing action makes and uploads them
by default under trusted publishing, but only to pypi.org and TestPyPI (its README, read on 2026-12-12 [V-doc]); an upload to Quader carries
them when the job attaches them itself (`twine upload --attestations`). Subject: every attested upload of an installation with signatures
off.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host answers `Checked` false; the format accepts the upload, reads the attestations past and keeps none (chosen) | R-SIG-081's port | The switch means what R-SIG-040 says; an attested upload keeps working; nothing unchecked is served | The uploader is not told that the attestations were dropped |
| (b) Every attested upload is refused | `400` | PEP 740's "MUST reject" read literally | Switching signatures off breaks every attested upload |
| (c) The attestations are kept unchecked | Stored as uploaded | Nothing lost | An index serves provenance it never checked, which a client takes as checked |

**Choice:** (a). **Applied in the spec:** R-SIG-081.

### Q-SIG-460 · A signature document stored before its file is detected again by the run its fill queues

Status: **Decided by the development agent on 2026-12-12** (package PY-18); it stands until the owner objects.

Context: a remote's document is detected when it is stored, and a candidate that names its file by path is kept only when that file is
stored (`candidateOf`). A client that reads a PyPI provenance or npm's attestations before the file stored the document with nothing
attached; the run the file's fill queued found the document current (or got a `304`), stored nothing and detected nothing, and under a gate
the file was refused `missing` until the upstream's bytes changed. Every fill of such a file queues the run (`EnqueueAgain`), and the gate
waits for it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The run detects again a document it reads and did not store (chosen) | The run's upstream (`Host.BackgroundUpstream`) offers `DetectedDocument` and `DetectStored`; the job reads documents through them | No migration, no format contract change; the bytes are read already, so it costs the detection and one transaction; it ends before the run's signal, so the gate judges the attachments; outside the fill's transaction | Waits for the run (seconds); a document a run stored itself is not detected twice, one it reads current is detected again even when it attached already, which attaches nothing new (R-SIG-004) |
| (b) The commit of a file detects again the stored documents that name it | A format capability naming a file's documents, or a table of documents waiting for a path | Immediate, without the job | A contract change or a migration; a read of the document's blob from the object store inside the fill's transaction, on every remote file's commit |

**Choice:** (a). **Applied in the spec:** R-SIG-026, R-PYPI-029.

### Q-SIG-463 · The sentence of a statement's verdict names what the statement names

Status: **Decided by the development agent on 2026-12-12** (package PY-P6); it stands until the owner objects.

Context: R-SIG-083 gave two sentences, "Signed by the workflow its publisher names." and the difference's. A Google statement names an
account and npm's a repository, not a workflow; `publisher_unknown` is the state `unsupported`, whose sentence "Scheme not supported."
blames the scheme Quader reads.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A held sentence per what the kind names (workflow, account, a workflow of the repository), then whether an anchor knows the signer; `publisher_unknown` says the publisher is not compared, also as the artifact's state (chosen) | R-SIG-083's table | Each sentence is true of its statement; "not compared" says why there is no badge | Five sentences to translate in place of two |
| (b) R-SIG-083's two sentences for every kind | — | Fewer words | "Signed by the workflow" of an e-mail address is false |
| (c) A held signature keeps "The signature matches the content." | R-SIG-035 unchanged | Nothing new | The screen would not say that the publisher was checked, which is what the statement adds |

**Choice:** (a). **Applied in the spec:** R-SIG-083.

### Q-SIG-464 · A kind's name is worded by the screen, keyed by the descriptor's English name

Status: **Decided by the development agent on 2026-12-12** (package PY-19); it stands until the owner objects.

Context: the sentence of R-SIG-009 listed the kinds by the names of the formats' declarations, which are English: a German page of a PyPI
remote read "Signaturen, die dieses Format kennt: publish attestation, provenance attestation."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The screen words each kind of role `publisher` or `provenance` by its English name, one unit per name (`kindNames` of [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts)), held to every registered format's kinds and the German file by `TestR_SIG_009_EveryKindTheSentenceNamesHasItsWords` (chosen) | No API change | The API and the format contract stay; a kind a format adds fails the test | The table is keyed by English text, so renaming a kind touches both sides |
| (b) A stable ID per kind in the declaration and the API, worded by ID | `FormatSignatureKind.id` | Keyed by an identifier | A contract and API change for words only the screen shows |

**Choice:** (a), as the guide's headings are worded (R-UI-049). **Applied in the spec:** R-SIG-009.

### Q-SIG-470 · An OCI chart's provenance layer is a publisher's signature of its manifest

Status: **Decided by the development agent on 2026-12-12** — selected from the options below; it stands until the owner objects. Built
(OC-4, 2026-12-13): [chart_provenance.go](../../internal/formats/oci/chart_provenance.go), the check of
[Q-SIG-473](#q-sig-473--an-oci-charts-provenance-is-held-to-its-chart-layer-by-the-openpgp-checks-locator).

Context: `helm push` stores a chart's `.prov` as a layer of the media type `application/vnd.cncf.helm.chart.provenance.v1.prov` beside the
chart layer [V-live, Helm v4.3.3 `pkg/pusher/ocipusher.go`]. Its signed text names the SHA-256 of the chart archive, which is the chart
layer's digest. OCI's signatures are judged per manifest (R-SIG-063).

| Option | For | Against |
|---|---|---|
| (a) An OpenPGP signature, role `publisher`, subject the chart's manifest, valid only when its signed digest is the manifest's chart layer (chosen) | The gate judges the manifest, as for every OCI artifact; the same reader and keys as Helm's `.prov` (R-HELM-023) | A signature that names a layer, held to a manifest |
| (b) Subject the chart layer | Literal | OCI's gate judges no layer |
| (c) Not read | Nothing to build | A signature stored and never checked |

**Choice:** (a). The layer is one cleartext message and nothing else: text before or after it is `malformed`
([Q-SIG-1251](#q-sig-1251--the-signed-text-of-an-inline-signature-is-the-message-the-object-itself-is)). **Applied in the spec:** R-SIG-002's OCI row; [formats/oci.md](formats/oci.md) R-OCI-060.

### Q-SIG-473 · An OCI chart's provenance is held to its chart layer by the OpenPGP check's locator

Status: **Decided by the development agent on 2026-12-13** — selected from the options below; it stands until the owner objects. Built
(OC-4): `provenanceText` of [content.go](../../internal/signatures/scheme/openpgp/content.go).

Context: Q-SIG-470 makes the provenance valid only when its signed text names the chart layer's SHA-256. The check reads the signature's
blobs, not the manifest it is held to.

| Option | For | Against |
|---|---|---|
| (a) The format names the chart layer in the content locator `provenance:sha256:<hex>`; the OpenPGP check reads the signed text with `chartarchive.ProvenanceText` and answers `invalid`, `digest_mismatch`, before any key, when it names another digest (chosen) | No OCI in the check; the binding is part of what is verified and re-verified, as `entry:MANIFEST.json` binds an Ansible collection | A locator kind that only Helm's provenance uses |
| (b) The check reads the subject manifest and finds its chart layer | The locator stays `cleartext` | The signatures layer learns OCI's manifests |
| (c) The format compares the digests when it detects the layer | No change of the check | A wrong binding would never be shown as invalid, only left out; a re-check skips it |

**Choice:** (a). **Applied in the spec:** [formats/oci.md](formats/oci.md) R-OCI-060.

### Q-SIG-474 · A signature layer's commit finds its signature through the manifests that name it

Status: **Decided by the development agent on 2026-12-13** in building package OC-10 — selected from the options below; it stands until
the owner objects. Built: `Carriers` of [signatures.go](../../internal/formats/oci/signatures.go) (`formats.SignatureCarriers`), the
commit hook's `BlobArrived` of [hooks.go](../../internal/formathost/hooks.go).

Context: an OCI signature's object is the manifest that carries it, its part the layer (Q-SIG-48); a remote stores the manifest before
the layer (R-SIG-026), and the check that finds the layer missing could not run
([formats/oci.md](formats/oci.md#q-oci-335--a-provenance-layer-not-stored-yet-is-a-check-that-could-not-run) Q-OCI-335) [V: the
integration case read `malformed` before, and stayed `pending` without this step]. No column of a signature names the layer.

| Option | For | Against |
|---|---|---|
| (a) The format names, at a blob's commit, the stored manifests of the image name that name it (one indexed read of `oci_references`), and the commit hook makes due the signatures whose object is one of them (chosen) | No migration; the signatures layer learns no OCI table; a row recorded from the referrers tag, before its manifest was read, is found too | One read per committed OCI blob |
| (b) A column of the signature row for the layer, indexed | The arrival reads the signatures alone | A migration; the referrers tag's rows do not know their layer |
| (c) The layer in `content_sha256` | No new column | Not what the column means; no index on it, so every commit scans; the same gap for the referrers tag's rows |
| (d) No trigger: the back-off alone | Nothing to build | A valid signature waits for the next attempt (a minute, doubling), and a day once its five are spent |

**Choice:** (a), recorded as [ADR-461](../decisions.md#adr-461--a-format-names-the-signature-objects-a-committed-blob-is-read-with). **Applied in the spec:** R-SIG-011, R-SIG-026.

### Q-SIG-494 · A check in flight never undoes the arrival it waited for

Status: **Decided by the development agent on 2026-12-13** in building package OC-12 — selected from the options below; it stands until
the owner objects. Built: `signatures.arrivals`, `SignatureBlobArrived` and `SignatureDefer` of
[signatures.sql](../../internal/meta/postgres/queries/signatures.sql), `transient` and `one` of
[job.go](../../internal/signatures/job/job.go).

Context: the job reads a due row, runs the check outside a transaction and writes what it ended with. A commit of the blob the check
waited for between the read and the write was undone [V: `TestR_OCI_060_ARemoteFetchesAChartsProvenanceWithItsSignatures` failed 1 in 3
runs under load, the provenance `pending` with an attempt spent; `TestR_SIG_011_ACheckInFlightNeverUndoesTheArrivalItWaitedFor` failed
on both sides before this decision]: the commit made due no row whose first check was in flight (`pending`, no reason, no attempt), and
the deferral then wrote its back-off, or `subject_missing` and not due, over the arrival. A row left `subject_missing` with its subject
stored was taken up by nothing but another commit of the same blob: the daily retry takes `failed` rows, discovery inserts with
`ON CONFLICT DO NOTHING`, and a gate's priority work raises rows that are due.

| Option | For | Against |
|---|---|---|
| (a) A count of arrivals on the row: the commit adds one on every row of the blob that is due or that it makes due; the check carries the count it read, and its deferral is written only while the count is unchanged; a lost compare leaves the row due as the arrival made it (chosen) | Both sides, every format, no clock; the commit stays one statement; a verdict is written as before | A column and its migration; a commit also writes its blob's due rows |
| (b) A time the commit sets, compared by the deferral | The same shape | `now()` is the start of the commit's transaction, so a commit that lands after the read can carry an earlier time: a compare by order misses it, and one by equality is (a) with a weaker key |
| (c) The deferral reads the cause again: the subject's blob row, the layer | No column | A layer is the object store's and the format's (Q-SIG-474), not a row the statement can read; a commit that lands after the deferral's snapshot and matches nothing still slips through |
| (d) A row lock held while the check runs | Commit and check are serial | A check reads the object store and the network up to `signatures.check_timeout`; every commit of the blob would wait for it |

**Choice:** (a). **Rationale:** it closes every order of read, commit and deferral by the row's own lock: a commit before the read is
seen by the check, one between read and deferral fails the deferral's compare, and one after the deferral waits for its lock and judges
the row it wrote. **Applied in the spec:** R-SIG-011; [formats/oci.md](formats/oci.md) Q-OCI-335.

### Q-SIG-496 · An object recorded before it is stored is a check that could not run

Status: **Decided by the development agent on 2026-12-13** in building package OC-11 — selected from the options below; it stands until
the owner objects. Built: `object_stored` of `SignatureDueRows` in
[signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql), `waitsForObject` of
[job.go](../../internal/signatures/job/job.go), `descriptorKind` of [signatures.go](../../internal/formats/oci/signatures.go).

Context: a referrers tag's index names each referrer by its manifest's digest (Q-SIG-48), and its commit records the object before the
manifest is stored; at an upstream without the referrers API the background fetch stores the index first and at most
`max_manifests_per_subject` (default 4) of the listed manifests after it (R-SIG-026). A check in between read no object and answered
`malformed`, `content_unreadable`, which neither the manifest's commit nor the daily retry takes up [V: the unit and the integration case
of R-SIG-011 and R-SIG-026 failed so before this decision]. An OCI chart's provenance layer was the same case, answered by the OpenPGP
check alone (Q-OCI-335). A Notation referrer listed so was recorded with no scheme, so `unknown`, and never checked [V: by a unit run of
`Detect` and the check before this decision].

| Option | For | Against |
|---|---|---|
| (a) The due read tells whether the object is stored (bytes of its own, or a blob row of its item blob); the job defers a signature whose object is not, as a check that could not run, before any scheme reads; a blob row whose content is gone is read and `malformed` (chosen) | One rule for every scheme and format; no migration; the object's commit already makes such a row due with its attempts anew (R-SIG-011's table) and Q-SIG-494 holds it against a check in flight | A join in the due read |
| (b) Each scheme answers a missing object as could not run | No query change | Every scheme learns it; a signature file that is gone would read `failed` instead of `malformed` |
| (c) A reason `object_missing`, not due, made due by the commit | Says why it waits | A reason, its words in the API and the UI; the daily retry takes only `failed` rows, so a manifest no one stores waits for good |
| (d) The detector names nothing from a referrers tag | Nothing waits | The referrer's own commit names it anyway; a listed manifest beyond the fetch's bound would be in no list at all |

**Choice:** (a). **Rationale:** a listed manifest beyond the fetch's bound reads as a check that could not run: `pending`, `failed` after
the last attempt and retried once a day, as Q-OCI-335 reads a layer no one stores; not `malformed`, which says that bytes Quader holds are
broken, and none are held. A client's pull of it makes it due at once. An object of the scheme `unknown` (an SBOM) is not deferred: it is
an attachment without a signature, whatever its bytes. A referrers tag names a Notation referrer `notation-jws`, Notation's default: the
descriptor does not tell JWS from COSE, and the check reads the envelope by its layer's media type, so a COSE envelope listed first is
checked as COSE under that name until its manifest's commit renames it
([Q-SIG-497](#q-sig-497--a-record-that-names-an-objects-scheme-more-exactly-renames-it-and-checks-it-anew)). **Applied in the spec:** R-SIG-011, R-SIG-023, R-SIG-026;
[formats/oci.md](formats/oci.md) R-OCI-060, Q-OCI-335.

```mermaid
flowchart LR
  D[due row] --> S{object stored?}
  S -- "no, scheme known" --> W[could not run: attempt spent,<br/>due again at the object's commit]
  S -- "no, scheme unknown" --> U[attachment without a signature]
  S -- "yes" --> C[the scheme's check]
  C -- "content gone" --> M[malformed]
  C --> V[valid, invalid, ...]
```

### Q-SIG-497 · A record that names an object's scheme more exactly renames it and checks it anew

Status: **Decided by the development agent on 2026-12-13** in building package OC-13 — selected from the options below; it stands until
the owner objects. Built: `SignatureInsertObjects`, `SignatureRecheckRenamed`, `SignatureInsertRows` and `SignatureSetResult` of
[signatures.sql](../../internal/meta/postgres/queries/signatures.sql), `insert` of [store.go](../../internal/signatures/store/store.go),
`WriteCheck` of [checks.go](../../internal/signatures/store/checks.go).

Context: a referrers tag's descriptor names a referrer's artifact type, not its layers (R-SIG-023). Its commit recorded a DSSE attestation
as `unknown`, `attestation`, checked `unsupported`; the referrer's own commit, which names it `cosign-legacy` with its predicate's role,
changed nothing, since an object and a signature were kept as first recorded. A forged attestation read the same as a genuine one, and a gate
did not count a DSSE SLSA provenance listed so (H-3444) [V: the store case of R-SIG-011 and the `ociremote` step of R-SIG-026 failed so
before this decision].
A COSE Notation envelope listed first kept the name `notation-jws` (Q-SIG-496).

| Option | For | Against |
|---|---|---|
| (a) An order of exactness: a known scheme over `unknown`, `notation-cose` over `notation-jws`, never back. A record that names more renames the object in its upsert; every signature of it is `pending` without its verdict and trust rows, due at once at the record's priority, attempts anew, an arrival counted; the rows the record names take its role; a verdict of the old scheme is not written over it (chosen) | The columns carry it, no migration; either order of the two commits ends renamed, since the upsert waits for the other's insert; a descriptor only fills a gap and never unnames what a read named | A descriptor that names another known scheme than the manifest's layers keeps it, and that scheme's check fails on the layer; a Notation verdict is checked once more |
| (b) A read wins: a column says whether the scheme came from the object's own bytes or a descriptor, and a read replaces a descriptor's name, whatever it is | Also corrects a descriptor's wrong known scheme | A migration and a flag through the format contract; a lying descriptor hides only its own signature, which its writer can withhold anyway |
| (c) The last record wins | No order to keep | A later referrers tag, a writer's or an upstream's, unnames a checked signature to `unknown` for good: the gap the other way round |
| (d) The tag records only what its descriptor names fully | Nothing renamed | An attestation or SBOM listed beyond the fetch's bound is in no list at all, which Q-SIG-496 (d) refused |
| (e) As before: the first record stays | Nothing to build | H-3444 |

**Choice:** (a). **Rationale:** the layer names the scheme, the descriptor only guesses it: `unknown` is a descriptor's gap and
`notation-jws` may be its default, while `notation-cose` is only ever read from a layer. Ordering by exactness gives the read the last word
in every honest case, and no record can lower a scheme, so no writer of a referrers tag can turn a checked signature into an attachment
nobody verifies. A verdict belongs to the scheme its check ran under: `unsupported` of `unknown` says nothing of a DSSE envelope, so the
rename drops it with its trust rows, and a check in flight that read the old scheme writes nothing over the rename (its deferral loses the
arrivals' compare of Q-SIG-494, its verdict the scheme's). Where a descriptor lies about a known scheme, the wrong check fails closed:
nothing reads as more trusted than it is. **Applied in the spec:** R-SIG-011, R-SIG-023, R-SIG-026, Q-SIG-496;
[security/artifact-signatures.md](../security/artifact-signatures.md) (H-3444 closed).

```mermaid
sequenceDiagram
  participant T as commit of the referrers tag
  participant M as commit of the listed manifest
  participant DB as object and row
  participant J as check
  T->>DB: unknown, attestation
  J->>DB: unsupported
  M->>DB: cosign-legacy, provenance: pending, due, arrivals+1
  J->>DB: the DSSE envelope's check: valid
  T->>DB: unknown again: nothing changes
```

### Q-SIG-498 · A restored signature file's attachment comes back with it; hiding a trashed carrier stays open

Status: **Decided by the development agent on 2026-12-14** in building package M8-P2 — selected from the options below; it stands until
the owner objects. The restore half is built by the trash's own rows; the hiding half is built since M8-L1
([storage.md](storage.md) Q-STOR-779), which closed H-3509.

Context: an attachment row keeps the trashed carrier's `item_id` [V], and the restore of storage.md R-STOR-023 clears the trash fields of
the same item rows ([trash_restore.sql](../../internal/meta/postgres/queries/trash_restore.sql) `UntrashItems`), so the attachment needs no
change to come back. Hiding a trashed carrier is a change to 42 statements over `signature_attachments` in eight query files (the trust,
gate, release and view queries) [V, a count of the statements naming the table].

| Option | For | Against |
|---|---|---|
| (a) The restore brings the row back as it is; the readers skipping a trashed carrier is a change of its own (chosen) | Nothing to undo on restore; the signature and its verdict stay as checked | Until that change a trashed signature file is shown as attached (H-3509) |
| (b) The readers skip a trashed carrier now, in the restore's package | Closes H-3509 | Every trust and gate query changes in a package about the trash; each needs its own test |
| (c) The trash removes the attachment and the restore writes it again | No reader changes | The restore re-runs the check, and a verdict that was valid can come back as another |

**Choice:** (a). **Applied in the spec:** R-SIG-004 (the hiding half by Q-STOR-779).

### Q-SIG-499 · Terraform: a remote's upstream signature is a registry signature of the SHA256SUMS that covers its zips

Status: **Decided by the development agent on 2026-12-14** in building package FC-25; it stands until the owner objects.

Context: a Terraform remote stores a version's download answer, its upstream's `SHA256SUMS` and that file's signature as documents, as
they came, and holds the zip to them before it is stored (formats/terraform.md R-TF-016). Nothing of the signature was a stored signature:
a remote version's panel showed none and the gate judged its zips `GateNone` (H-3041 of security/terraform.md). Subject: the rows of
R-SIG-002 and R-SIG-063 for Terraform, and every Terraform remote with `onlyVerified`.

```mermaid
flowchart LR
  F[fill of a version] --> S[SHA256SUMS document]
  F --> G[SHA256SUMS.sig document]
  F --> D[download answer: signing_keys]
  G -- detected: openpgp, registry, subject --> S
  D -- keys of the integrity check --> G
  Z[remote's zip] -- Covering --> S
  Z --> P[panel: the SHA256SUMS as the covering document, with its signature]
  Z --> Q[gate: artifact; registry passes nothing]
```

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The signature is one of the role `registry` with the stored `SHA256SUMS` as its subject; the zip is covered by that `SHA256SUMS` in the panel (`formats.SignatureCoverage`) and at the gate; the integrity check takes the download answer's keys (chosen) | Detect on `mirror/…_SHA256SUMS.sig` and `_SHA256SUMS` of a remote; `Covering` and `Gate` read the stored `SHA256SUMS`'s digest from `tf_versions` and `remote_cache_entries` | The panel shows what Terraform itself checks, by the upstream's key; Debian's coverage shows a signed index the same way (R-SIG-030); an anchor of the upstream's key reads it as trusted | `onlyVerified` refuses every remote provider unless released, since no signature of a publisher reaches a remote |
| (b) Role `publisher` | The upstream's key reads as the publisher's | `onlyVerified` would pass a provider whose upstream key an anchor names | The registry's answer names the key, so the check proves that the upstream signed what it served, not who published (H-3043); R-SIG-062 lets no such signature pass |
| (c) The signature with the zip as its subject | The zip's own panel lists it | No covering section | The signature signs the `SHA256SUMS`, not the zip; the check would compare it with bytes it never signed |

**Choice:** (a). **Rationale:** the subject of an OpenPGP signature is the bytes it signs, and the coverage is how R-SIG-030 already shows a
signed index that names a file by its digest. **Applied in the spec:** R-SIG-002, R-SIG-026, R-SIG-063, formats/terraform.md R-TF-016.
Code: [signatures.go](../../internal/formats/terraform/signatures.go), the upstream keys of
[checks.go](../../internal/signatures/store/checks.go). Closes H-3041 (2026-12-14). Since 2026-12-27 `Covering` lists the `SHA256SUMS`
only while it names the zip by its SHA-256
([formats/terraform.md Q-TF-15420](formats/terraform.md#q-tf-15420--a-remotes-zip-is-covered-only-while-the-stored-sha256sums-names-it)).

### Q-SIG-500 · A virtual repository reads the attachments of every member the caller reads

Status: **Decided by the development agent on 2026-12-15** in building package SW-49; it stands until the owner objects.

Context: `cosign sign` through a virtual repository with a local deploy target stores the signature in the local member, which does not
hold the image its remote member serves. Measured on chain 29 (`ocivirtual`, the case of R-SIG-027 before this change, the signature
trusted, `docker`'s gate on): the referrers through `docker` listed it; `docker`'s entry of the version did not, and its gate there
answered `refused`, `missing`, while the reader's pull of the tag was served, because the download's gate reads every member the caller
reads (R-SIG-065) and the entry read the members that hold the version. For the guest, who reads `docker` and `hub-a` and not
`docker-local`, all four left the signature out and refused.

| Option | Reader of the virtual repository and the local member | Reader of the virtual repository and not the local member |
|---|---|---|
| (a) The entry and its gate read every member the caller may read the version's paths through, as the download's gate does (chosen) | Sees the signature, the page's gate and the pull pass | Sees none, the page's gate and the pull refuse; `cosign verify` through the virtual repository finds none either |
| (b) Every member regardless of the caller, for the gates only | As (a) | The gate passes on a signature the reader can neither see on the page nor fetch through the referrers, so `cosign verify` fails on an image the gate called verified; the download's gate (R-SIG-065) changes with it, and its verdict names a signature the page withholds |
| (c) No change, recorded as a gap | The page lists no signature and its gate says refused while the pull is served | As (a) |

**Choice:** (a). **Rationale:** the signature verifies against the anchors whichever member stores it, and once it is stored Quader's
members and permissions decide who reads it (CLAUDE.md, "A remote's restrictions end where the data is stored"). A verdict that differs
per caller is R-SIG-065's rule already; what was wrong was one reader of it that asked fewer members. (a) makes the page, its gate, the
referrers and the pull agree for every caller, and changes no answer of the download. A member counts for the entry when the caller may
read each path of the version through the virtual repository (its files', an image's manifest by digest), the question
`files.Service.ReadsThrough` answers for the download; `members` still names the members that hold the version. **Applied in the spec:**
R-SIG-004, R-SIG-027, R-SIG-073. Code: `attachedMembers` of [signatures_views.go](../../internal/api/v1/signatures_views.go). Record:
[ADR-616](../decisions.md#adr-616--a-virtual-repository-reads-the-attachments-of-every-member-the-caller-reads).

### Q-SIG-501 · The fetch of a remote's signatures ignores the signal `mirror_yield`

Status: **Decided by the development agent on 2026-12-15** in building package SW-50; it stands until the owner objects.

Context: measured on SW-49's case (`ocivirtual`, R-SIG-027, `hub-a`'s fetch on, one replica of the role `all`). The pull's `GET` of the
tag is a probe that queues the image's background download (R-REPO-065); the pull's own blob `GET`s take that download's flights over
(R-REPO-078 rule 1) and raise `mirror_yield`, and the signal keeps every background fetch of `hub-a` from starting for 30 s
(R-REPO-055). The job `signature-fetch` ran at once and waited inside its run for a background slot: its row stayed queued with 0
attempts, the job running, and it fetched 30 s after the signal. Meanwhile the gate of a caller whose decision needed the fetch said
`pending` and the pull answered 503 after the wait. With the chart's defaults (`download_wait` 25 s) the same holds for every gated pull of
an image that a remote stored within 30 s of another client's pull through that remote, and a stream of pulls renews the window.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The fetch's requests ignore the signal: it neither holds them back nor pre-empts them (chosen) | One mark on the upstream of the job's run; the share `B`, the replica's slots, a client that waits for a slot and a client that finds none still hold it back or pre-empt it | The gate's wait ends in seconds; the fetch is a few requests of a few KiB, bounded by `signatures.remote.requests_per_hour` | Under a burst of client fetches, up to `B` small requests of the remote run beside them |
| (b) The fetch ignores the signal only while a download waits at a gate for its subject | The gate tells the waiting run | Nothing changes without a gated download | A running job that waits for a slot has to be told; an ungated remote's badge still lags by 30 s or more |
| (c) The fetch takes a client's slot | It queues as a client fetch | Clients' order | System work in the clients' share and queue timeout, outside `B` |
| (d) No change, the case switches the fetch off | The 30 s stand | No code | A gated pull of a remote answers 503 for 30 s after another client's pull of it |

**Choice:** (a). **Rationale:** the signal makes room for clients; a client's download that waits at a gate needs this fetch, so holding it
back works against the client the signal serves, and its few bounded requests cost the upstream what one client's referrers read costs.
The rules that bound the background (`B`, the slots, a waiting client, the pre-emption for a slot and the take-over of R-REPO-078) stay.
**Applied in the spec:** R-SIG-067, [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-055. Code: `IgnoresYield` of
[types.go](../../internal/proxy/types.go) and [slots.go](../../internal/proxy/slots.go), `MirrorHost.BackgroundIgnoringYield` of
[background_upstream.go](../../internal/formathost/background_upstream.go). Record:
[ADR-617](../decisions.md#adr-617--the-fetch-of-a-remotes-signatures-ignores-the-signal-mirror_yield).

### Q-SIG-502 · The preview of a virtual repository reads a member where the caller pulls through it

Status: **Decided by the development agent on 2026-12-15** in building package LO-5; it stands until the owner objects.

Context: measured on LO-5's case (R-SIG-065, area `signatures`): a security-admin who reads `files-all` and `files-b`, and of `files-a` only
`pub/**`, previewed `files-all` before this change and got 6 items examined, 4 artifacts, 3 passing, and as its example `priv/y.bin` of
`files-a`, a path her pull answers 404 for. `z.bin` of `files-b` counted as passing by its signature on `priv/` of `files-a`, while her pull
of it was refused as `missing`. The preview read every item and the attachments of every member she reads in any part; the download's gate
reads a member for a path only where she may read that path through the virtual repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An item counts where the caller may read its path through the virtual repository in its holder, judged over the members the caller reads that path in; a holder of `content:metadata-read`, who pulls nothing, reads a path where its metadata read admits it (chosen) | The download's question (`Files.ReadsThrough`) per item and member, in memory; the items of one member set are judged in one assessment | The preview says what the caller's pull decides and names no path the caller cannot read | A question per item and member; `examined` counts fewer items than were read |
| (b) A member read in part is left out | | One question per member | A path grant hides the whole member: the preview refuses what the pull passes |
| (c) No change, recorded as a gap | | | Paths, counts and verdicts of files the caller cannot read reach a holder of `repositories:read-config` |

**Choice:** (a). **Rationale:** the pull is the reference (R-SIG-065): the preview says what a download would do for the caller who asks,
and shows no path the caller cannot read. The auditor reads every repository's metadata (Q-AUTHZ-172), so its preview stays whole.
**Applied in the spec:** R-SIG-065, R-SIG-072. Extended to every class by
[Q-SIG-504](#q-sig-504--every-repositorys-preview-counts-only-what-the-caller-may-read). Code: `gateReader` of [signatures_gate.go](../../internal/api/v1/signatures_gate.go),
`PreviewRequest.Through` of [gate/preview.go](../../internal/signatures/gate/preview.go).

### Q-SIG-503 · A release judges the stored files of the artifact that the caller reads

Status: **Decided by the development agent on 2026-12-15** in building package LO-5; it stands until the owner objects.

Context: measured on LO-5's case: a release at a virtual repository answered 404 `repository_not_found` to every caller, an administrator
included, because the read of the repository was asked as a read of its stored rows, and a virtual repository stores none. Read in the code:
the check judged the first stored file with the digest by repository and path, whether or not the caller reads it, over every member the
caller reads in any part; a caller with a path grant could release a file outside the grant and learn its verdict, and could not release an
artifact her pull refuses.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A virtual repository's read is its read as its listing decides it; the release judges the stored files with the digest that the caller reads (through a virtual repository: whose path the caller may read through it), each as the caller's pull judges it, at most 100; the first that does not pass gives the reason, none read answers 404 `not_found` (chosen) | `requireGateRead` and `releasable` of [signatures_gate.go](../../internal/api/v1/signatures_gate.go), the store's `BlobItems` | A release decides as the pull: what the caller's pull refuses can be released, what the caller cannot read stays unknown to it | An artifact stored more than 100 times in the repository's view, its first 100 copies unreadable for the caller, answers 404 |
| (b) Releases only at physical repositories | | No virtual case | R-SIG-070 says a virtual repository's gate needs a release of its own; its refusals could not be released |

**Choice:** (a). **Rationale:** a release is the exception to a verdict the caller sees, so it is decided on the files and members the
caller's pull reads; the bound keeps one request small. **Applied in the spec:** R-SIG-065, R-SIG-070, Q-SIG-198.

### Q-SIG-504 · Every repository's preview counts only what the caller may read

Status: **Decided by the development agent on 2026-12-15** in building package LO-129; it stands until the owner objects.

Context: Q-SIG-502 made a virtual repository's preview ask the pull's question per item; a local or remote repository's preview still
judged every stored item. Measured on R-SIG-065's case extended to `files-a` (local, area `signatures`): a security-admin who reads
`files-a` only under `pub/**`, and one with `repositories:read-config` and no read of it at all, both got 5 items examined, 3 artifacts,
2 passing and `priv/y.bin` as the example, a path their pull answers 404 for. A release of `files-a` and its version page already asked the
read per path (Q-SIG-503; the page reads each file as the items API does).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every class asks the pull's read per item; a caller who reads nothing gets the empty answer, not a refusal (chosen) | `Through` answers the repository itself or none for a class that is not virtual | One rule and one code path for every class: the preview is never looser than a pull; a configurator without a read still sees that the gate exists and what it would require | A question per item; a configurator who reads nothing cannot judge the gate's effect on the content |
| (b) Counts without names or example for a caller without a read | | The configurator sees the scale of the effect | Discloses how many items and verdicts there are, which the pull withholds |
| (c) No change, recorded as a gap | | | "Never looser than a pull" stays false for local and remote repositories |

**Choice:** (a). **Rationale:** the pull is the reference (R-SIG-065) for every class, and the counts of (b) are content the caller's read
withholds. A writer who must judge the effect on the content asks for a read of it. **Applied in the spec:** R-SIG-065, R-SIG-072. Code:
`gateReader.through` of [signatures_gate.go](../../internal/api/v1/signatures_gate.go), `PreviewRequest.Through` of
[gate/preview.go](../../internal/signatures/gate/preview.go).

### Q-SIG-505 · A list of releases names a release by a file the caller reads, and leaves out the others

Status: **Decided by the development agent on 2026-12-15** in building package LO-130; it stands until the owner objects.

Context: the lists of releases (the repository's, `GET /api/v1/signatures/releases` and the impact's `released`) admitted a repository the
caller reads in full or in part and named each release by the first stored file with its bytes, read by the caller or not. Measured on
R-SIG-065's case (area `signatures`): pia, who reads `files-a` only under `pub/**`, saw an administrator's release of `priv/y.bin` named by
that path in both lists; the installation's list held no release of a virtual repository for anyone, since a virtual repository has no
read scope of its own (R-SIG-065's table).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The read per path: a release is named by a stored file the caller may read in the repository and left out where it reads none (chosen) | `releaseReps` asks `gateReader.itemView` of each stored file, the question of the preview and a release | One rule with the pull, the preview and the release check; nothing of a release outside the read is shown | A question per stored file of each listed release |
| (b) Every release of a readable repository, without path, package and version where the caller reads none | | The triager sees that a release exists | Digest, reason, releaser and time of an artifact outside the read stay visible; the reason often names the artifact |
| (c) No change, kept as a gap | | | A path grant keeps leaking what the pull withholds |

**Choice:** (a). **Rationale:** the pull is the reference for everything the gate shows (R-SIG-065, Q-SIG-504); a release is content of the
artifact it passes, so who may not read the artifact may not read the release. Two consequences decided with it: a release no stored file
holds any more (it survives its items, R-SIG-070) is listed, without a name, only to a caller who reads every repository that could hold
it in full (`gateReader.readsAll`), since no path decides for anyone else; and a repository is admitted to the installation's and the
impact's list as to the repository's own (`readableOf`: a virtual repository by its listing's read), so a release at a virtual repository
stands in every list it is in. **Applied in the spec:** R-SIG-065, R-SIG-070, R-SIG-073;
[artifact-signatures.md](../security/artifact-signatures.md) (H-3748 closed). Code: `releaseReps` and `releaseName` of
[signatures_gate_releases.go](../../internal/api/v1/signatures_gate_releases.go), `readableOf` of
[signatures_gate.go](../../internal/api/v1/signatures_gate.go).

### Q-SIG-506 · The preview says always that it counts only what the reader may read

Status: **Decided by the development agent on 2026-12-15** in building package LO-131; it stands until the owner objects.

Context: since Q-SIG-504 the preview counts only the items the caller reads. A configurator without a read sees "0 of 0 artifacts pass",
one with a path grant a smaller count than the repository holds; either may read it as the repository's whole content and switch on a gate
that refuses a team's files it cannot see. The answer says nothing of what it left out: a flag would disclose that hidden items exist.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The sentence only under an empty preview | | Nothing more for a reader of everything | A path grant's partial count, the case that misleads, gets no word: the screen cannot tell it apart without the API saying so |
| (b) The sentence always, under the state line (chosen) | "It counts only the artifacts you may read." | True for every reader, discloses nothing, and stands where the count is read | One muted line also for an administrator, for whom it changes nothing |
| (c) A flag in the answer that items were left out | | The screen could say it only when it matters | Tells a caller that content outside its read exists, which the pull withholds |

**Choice:** (b). **Rationale:** the plan named the empty preview, but an empty one is the rarer and the less misleading case; the
sentence must stand wherever a count may be partial, and without (c) that is every count. **Applied in the spec:** R-SIG-072, R-SIG-074.
Code: `gate-scope` of [repository-signatures.ts](../../web/src/app/features/repositories/repository-signatures.ts).

### Q-SIG-507 · A restore and a copy write their signing work at once

Status: **Decided by the development agent on 2026-12-15** in building package LO-134; it stands until the owner objects.

Context: the work a retirement writes skips an item in the trash (`SigningNPMItemsOf`; an attestation's row ends at once with nothing to
sign), discovery reads live items only, and a restore wrote no work: a restored npm version carried no served signature, and `npm audit
signatures` reported it as missing, until the task `signing` (every 10 minutes) found it, against the 2 s of a publish. A copy
wrote no attestation work either: its files were attested by discovery, not after the copy, while npm's copy, a publish, wrote its
signature's work.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The restore and the copy write the work a commit writes, in their transaction (chosen) | npm: each restored tarball without a served signature, priority 0; attestations: each restored file no attestation of a listed identity stands for, and each file a copy links but one the target held with the same bytes, priority 1 (2 from an upstream) | Signed and attested as soon as after a publish; the reason and priority of a commit | A statement more per restored or copied unit |
| (b) Leave it to discovery | | Nothing to build | Up to 10 minutes of a missing signature after a restore; a copy's file attested later than an upload's |
| (c) Never attest a copy | | | Discovery attests it anyway: the copy would only wait longer |

**Choice:** (a). **Rationale:** a restored or copied file is what discovery would sign anyway; writing it at once costs one statement and
closes the window. The rows carry the reason and priority of a commit (`upload`, `fill` from an upstream), so no reason is added to
`signing_work`. A copy writes a file's work whatever attestation stands for it, since an overwrite keeps the row of the bytes it replaced.
**Applied in the spec:** R-SIG-049, R-SIG-050, R-SIG-053. Code: `OnItemsRestored` of
[npm/hooks_remove.go](../../internal/formats/npm/hooks_remove.go), `EnqueueUnsignedNPM` of
[store/work.go](../../internal/signing/store/work.go), `Restored` and `Copied` of [attest/work.go](../../internal/signing/attest/work.go),
`OnItemsRestored` of [formathost/hooks.go](../../internal/formathost/hooks.go) and `OnItemsCopied` of
[formathost/copy.go](../../internal/formathost/copy.go).

### Q-SIG-508 · An attestation names the bytes its item holds; an overwrite makes it again

Status: **Decided by the development agent on 2026-12-15** in building package LO-134; it stands until the owner objects.

Context: an overwrite in place (a `PUT` over a generic file, a copy with overwrite) keeps the item's id and so its row of
`signing_attestations`. The commit writes the item's work, but the job kept an attestation by the current identity whose malware state
and release were unchanged, so with the scanning off (`not_scanned` both times), or both contents still `pending`, the item kept an
attestation of the bytes it held before, and the route served it. Measured in the area `signing` before the change: twenty seconds after
the overwrite the route still served the statement of the old digest. npm's registry signature is not affected: a local version is never
stored again with other bytes (a publish of the number, a republish after an unpublish and a copy with overwrite are refused,
`npm_version_exists`, `npm_version_unpublished`, R-NPM-008), no raw upload reaches an npm repository, and the signed message names the
version's integrity.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The job makes it again when its subject is not the item's blob, and the route serves only an attestation of the item's blob (chosen) | `Sign` compares the signature's `subject_sha256` with the item's bytes; `SigningAttestationOf` joins on it | No statement about bytes the item does not hold is served, also in the moment before the job | A column more read per operation |
| (b) The overwrite drops the attestation in its transaction | | No stale row at all | The storage's commit learns the job's tables; an overwrite while no identity is current leaves the item without one until discovery |
| (c) Kept as a gap | | | A signed statement names bytes nobody can download from that path |

**Choice:** (a). **Rationale:** a receipt is a fact about the bytes received; an attestation of other bytes is wrong, not stale. The new
one replaces the old as every remade attestation does: its signature's attachment is dropped in the same transaction, the index row is
overwritten, and an image's old referrer is removed after the new one is stored (R-SIG-053). An image's manifest is stored by its digest
and never changes its bytes in place, so no referrer names the old bytes afterwards. **Applied in the spec:** R-SIG-053. Code: `upToDate`
in [attest/attest.go](../../internal/signing/attest/attest.go), `SigningAttestation` and `SigningAttestationOf` in
[signing_attest.sql](../../internal/meta/postgres/queries/signing_attest.sql).

### Q-SIG-509 · A virtual repository's preview reads no member for a caller its gate refuses

Status: **Decided by the development agent on 2026-12-16** in building package LO-148; it stands until the owner objects.

Context: the preview of a virtual repository asks per item whether the caller reads the path of a member through it
(`Files.ReadsThrough`, Q-SIG-502). That question is decided on the member; the gate of the virtual repository itself (authorization.md
R-AUTHZ-009 rule 1), which the pull asks first, was asked by the release and the lists (`readableOf`) but not by the preview. Measured in
the area `signatures` before the change: a holder of `repositories:read-config` who reads both members of `files-all` and not `files-all`
itself, whose pull of every path stops at the gate with 404, got a preview of six examined files with a refused example.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The gate is asked once per view: without the read of the virtual repository, as `readableOf` decides it, no member counts (chosen) | `gateView` of [signatures_gate.go](../../internal/api/v1/signatures_gate.go) | One decision per preview; the release, the lists and the preview ask one question; the gate is repository-level, so once is the pull's answer for every path | |
| (b) `ReadsThrough` asks the gate per item | | Every caller of it gets the pull's whole question | A decision more per item and member, the download's included, which asked the gate already |

**Choice:** (a). **Rationale:** the gate is one repository-level check (Q-AUTHZ-1), so a path grant on the virtual repository opens it and
narrows nothing, in the pull as in the preview; the download and the version page ask it before `ReadsThrough` already. Nothing of a
member was shown that the caller could not read in that member directly. **Applied in the spec:** R-SIG-065, R-SIG-072;
[artifact-signatures.md](../security/artifact-signatures.md).

### Q-SIG-510 · An RPM package's header signature is checked over its header, with the payload held to the header's digests

Status: **Decided by the development agent on 2026-12-17** in building package RPM-10; it stands until the owner objects. Built:
`rpmHeader` of [rpm.go](../../internal/signatures/scheme/openpgp/rpm.go), the detector of
[formats/rpm/signatures.go](../../internal/formats/rpm/signatures.go).

Context: `rpmsign --addsign` signs the bytes of a package's header, not the file ([formats/rpm.md](formats/rpm.md) R-RPM-030). The header
names the payload by its digests (`PAYLOADSHA256` since rpm 4.14, rpm 6's `PAYLOADSHA512` and `PAYLOADSHA3_256` [V-run, rpm 6.1]), and rpm
compares them at the install. A header signature alone says nothing of the payload: a signed header in front of another payload still
verifies. The gate passes a package by its signature (R-SIG-063).

| Option | For | Against |
|---|---|---|
| (a) The format names the package as the subject and the content locator `rpm-header`; the OpenPGP check reads the header with `rpmfile`, hashes the rest of the file with every digest the header names, answers `invalid`, `digest_mismatch`, when one differs and `unsupported`, `version_unsupported`, when the header names none, then hashes the header (chosen) | The verdict is about the file a client downloads, as rpm's own check is; the binding is part of what is verified and re-verified, as `entry:MANIFEST.json` binds an Ansible collection and `provenance:` a chart | The check reads the whole package once (bounded by `signatures.max_content_size`); a locator kind only RPM uses |
| (b) The locator names the header's byte range, the check hashes those bytes | No RPM in the check | A signed header with another payload passes the gate |
| (c) The format compares the payload digests when it detects the signature | No change of the check | A wrong payload would only leave the signature out, never show it invalid; a re-check skips it |

**Choice:** (a). **Rationale:** the gate passes an artifact by its signature, so the signature's verdict must hold for the whole file.
**Applied in the spec:** R-SIG-002's RPM row; [formats/rpm.md](formats/rpm.md) R-RPM-030; [artifact-signatures.md](../security/artifact-signatures.md).

### Q-SIG-512 · An apk package's signature is checked over its control member, with the data held to its datahash

Status: **Decided by the development agent on 2026-12-18** in building package APK-7; it stands until the owner objects. Built:
[apkrsa.go](../../internal/signatures/scheme/apkrsa/apkrsa.go), the detector of [formats/apk/signatures.go](../../internal/formats/apk/signatures.go).

Context: `abuild-sign` signs the compressed control member of a v2 package, not the file; the control member's `.PKGINFO` names the data
member by its SHA-256 (`datahash`), which apk compares at the install ([formats/alpine.md](formats/alpine.md) R-APK-003). Alpine's builders
sign every package as `.SIGN.RSA.`, over SHA-1 [V: both real packages of `apkfile/testdata`], which R-SIG-005 refuses elsewhere as a weak
algorithm.

| Option | For | Against |
|---|---|---|
| (a) A scheme `apk-rsa`: the object is the signature member's bytes as the package holds them, the subject the package, the content locator `apk-control`; the check reads the package with `apkfile`, answers `invalid`, `digest_mismatch`, for a data member other than `datahash` names, and verifies the hash the member's type names, SHA-1 included (chosen) | Alpine's packages read verified, as apk's own check reads them; the verdict holds for the whole file, as Q-SIG-510's for RPM; the type and key name stay in the kept original | One more scheme, a locator only apk uses; a SHA-1 signature is trusted ([H-4025](formats/alpine.md#h-4025--a-v2-package-is-held-to-a-sha-1-identity)) |
| (b) As (a), with `RSA` (SHA-1) `unsupported`, `weak_algorithm` | No SHA-1 verdict | Every Alpine package reads "Scheme not supported" and a gate refuses all of them |
| (c) The `public-key` scheme over the control member's digest, the type in the media type | No new scheme | The object would not be the member as it came; `public-key` signs the subject's own SHA-256 |

**Choice:** (a). **Rationale:** the gate passes an artifact by its signature, so the verdict must hold for the whole file; a check that
refuses what Alpine signs would make the signature useless for the format it exists for. **Applied in the spec:** R-SIG-001, R-SIG-002,
R-SIG-005, R-SIG-006; [formats/alpine.md](formats/alpine.md) R-APK-024; [artifact-signatures.md](../security/artifact-signatures.md).

### Q-SIG-513 · A public-key anchor holds up to 32 keys

Status: **Decided by the development agent on 2026-12-18** in building package APK-7; it stands until the owner objects. Built:
`maxPublicKeys` of [material.go](../../internal/signatures/anchors/material.go), the API's and the chart's schemas.

Context: Alpine signs with 18 keys, one set per architecture, all in `/usr/share/apk/keys` [V: `internal/formats/apk/alpinekeys`]; a
`public-key` anchor held 16. The shipped anchor `alpine-keys` is one anchor of one preset, as `debian-archive` is.

| Option | For | Against |
|---|---|---|
| (a) 1 to 32 keys, as an OpenPGP anchor holds 32 certificates (chosen) | One anchor per preset; an administrator can paste Alpine's set too | A larger bound for every public-key anchor |
| (b) Two shipped anchors for Alpine | The bound stays | Two switches for one upstream; a split no one understands |

**Choice:** (a). **Applied in the spec:** R-SIG-015, R-SIG-017.

### Q-SIG-515 · An RPM or apk remote's upstream keys check its packages' signatures and are no anchor

Status: **Decided by the development agent on 2026-12-18** in building package SIG-UK; it stands until the owner objects. Built:
`SignatureUpstreamKeys` of [signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql), `armoredKeys` and `pemKeys`
of [settings_keys.go](../../internal/signatures/store/settings_keys.go).

Context: an RPM remote verifies its upstream's `repomd.xml` with `rpm.upstreamKeys`, an apk remote its indexes with `apk.upstreamKeys`,
but the check of their packages' signatures knew the anchors' keys alone: a remote's signed packages read `no_key`, "no known key of …
verifies this signature yet", although the remote holds the signer's key. Debian's `deb.upstreamKeys` reach the check and no trust
([Q-SIG-31](#q-sig-31--debians-upstream-keys-stay-the-remotes-condition-and-are-no-anchor)).

| Option | For | Against |
|---|---|---|
| (a) As Debian's: the keys of the remote that attaches the signature join the integrity check, never the trust step (chosen) | The match is checked and shown; one rule for every format's upstream keys; a writer of a repository's settings decides no trust | Behind a gate a remote of an upstream without a shipped anchor waits for an administrator's anchor |
| (b) The keys count as anchors of the remote's repository | A gate on such a remote passes at once | A writer of the settings decides what passes the gate; bypasses the switch of project anchors (Q-SIG-31's reason) |
| (c) Leave the check to the anchors | Nothing to build | `no_key` for a signature Quader could match |

**Choice:** (a). **Rationale:** what the gate trusts stays the administrator's choice; the remote's keys are evidence of the match only.
Which keys reach a check:

| Signature attached in | Keys of the integrity check | Trust step |
|---|---|---|
| a local repository | the anchors' | the anchors' |
| an RPM or apk remote | the anchors' and that remote's `rpm.upstreamKeys` or `apk.upstreamKeys` (apk-rsa tries the RSA ones; OpenWrt's ECDSA keys sign indexes only) | the anchors' |
| a package a virtual repository serves | as the member that holds it ([Q-SIG-500](#q-sig-500--a-virtual-repository-reads-the-attachments-of-every-member-the-caller-reads)) | the anchors' |

A package that only another remote attaches is never checked with these keys; byte-identical packages share one row and so one integrity
verdict (R-SIG-003). The keys are read when the signature is checked: a key added to the setting later leaves the signatures checked
before it `no_key`. **Applied in the spec:** R-SIG-006, R-SIG-063; [formats/rpm.md](formats/rpm.md) R-RPM-030,
[formats/alpine.md](formats/alpine.md) R-APK-024.

### Q-SIG-516 · The RPM presets' release keys are shipped as anchors

Status: **Decided by the development agent on 2026-12-18** in building package SIG-UK; it stands until the owner objects. Built:
`anchorsOf` of [release.go](../../internal/signatures/shipped/release.go), from the leaf
[internal/formats/rpm/keys](../../internal/formats/rpm/keys/keys.go).

Context: the presets `rocky`, `almalinux` and `centos-stream` carry their distributions' release keys as `rpm.upstreamKeys`
([formats/rpm.md](formats/rpm.md) Q-RPM-61); Debian's, Ubuntu's and Alpine's preset keys are shipped as anchors as well. An anchor is
right only for a key that signs packages, not the metadata alone. One package of `BaseOS` of each release, its lead and signature header
read once on 2026-12-18 [V-live]:

| Release | Package | Signature | Signer |
|---|---|---|---|
| Rocky Linux 8, 9, 10 | `zlib-1.2.11-26.el8`, `zlib-1.2.11-40.el9`, `zlib-ng-compat-2.2.3-3.el10_1` | version 4, RSA | `15AF5DAC6D745A60`, `702D426D350D275D`, `5B106C736FEDFC85`: the preset's keys |
| AlmaLinux 9, 10 | `zlib-1.2.11-40.el9`, `zlib-ng-compat-2.2.3-3.el10_1` | version 4, RSA | `D36CB86CB86B3716`, `DEE5C11CC2A1E572`: the preset's keys |
| AlmaLinux 8 | `zlib-1.2.11-25.el8`, the current build | version 4, RSA | `51D6647EC21AD6EA`, the signing subkey of the key that expired on 2024-01-12, not the preset's (H-4173) |
| CentOS Stream 10 | `zlib-ng-compat-2.1.6-3.el10` | version 4, RSA | `05B555B38483C65D`: the preset's key |
| CentOS Stream 9 | `zlib-1.2.11-35.el9` | version 3, RSA | `05B555B38483C65D`: the preset's key, in a packet the check reads since [formats/rpm.md](formats/rpm.md#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key) Q-RPM-89 |

CentOS's key page says the same of every stable package [V-doc: [centos.org/keys](https://www.centos.org/keys/), read 2026-12-18].

| Option | For | Against |
|---|---|---|
| (a) One `openpgp` anchor per preset, `rocky-keys`, `almalinux-keys`, `centos-stream-keys`, the preset's keys from the same leaf (chosen) | A preset's packages read **Verified · public** and pass a gate, as Alpine's do; one switch per distribution; the remote and the anchor never hold two sets | AlmaLinux 8's older packages still do not pass (H-4173), nor did CentOS Stream 9's until Q-RPM-89 |
| (b) No anchor for `centos-stream` | Ships only what verifies every release | CentOS Stream 10's packages, which the key signs in packets Quader reads, would not pass |
| (c) Ship AlmaLinux 8's expired key too | AlmaLinux 8's older packages match | A signature received after its key expired is not valid at its time (R-SIG-007), so it would not pass either |

**Choice:** (a). **Applied in the spec:** R-SIG-017, R-SIG-063; [formats/rpm.md](formats/rpm.md) R-RPM-017, R-RPM-030;
[H-4173](../security/artifact-signatures.md#h-4173--almalinux-8s-older-packages-carry-a-signature-no-shipped-key-verifies).

### Q-SIG-517 · openSUSE's key is shipped as an anchor

Status: **Decided by the development agent on 2026-12-18** in building package PGP-V3; it stands until the owner objects. Built:
`anchorsOf` of [release.go](../../internal/signatures/shipped/release.go), the key
[opensuse.asc](../../internal/formats/rpm/keys/opensuse.asc) of the leaf [internal/formats/rpm/keys](../../internal/formats/rpm/keys/keys.go).
Tests: `TestR_SIG_017_EveryShippedDocumentParses` (Go unit, milliseconds), the count of shipped anchors of
`TestR_SIG_018_TheConfigurationsAnchorsAreAppliedByTheMigration` (integration area `signatures`).

Context: since [formats/rpm.md](formats/rpm.md#q-rpm-89--quader-reads-version-3-signatures-and-opensuses-preset-carries-its-key)
Q-RPM-89 the preset `opensuse` carries the openSUSE Project Signing Key `AD48 5664 E901 B867 051A B15F 35A2 F86E 29B7 00A4`. By
Q-SIG-516's rule an anchor is right only for a key that signs packages. One package of each tree the setup offers, its signature header
read once on 2026-12-18 [V-live]:

| Tree | Package | Signature | Signer |
|---|---|---|---|
| Tumbleweed | `2ping-bash-completion-4.6.1-1.3` | version 3, RSA, SHA-512 | `35A2F86E29B700A4`: the preset's key; verified with it |
| Leap 16.0 | `389-ds-3.0.6~git249.6688af9b2-160000.1.1` | version 3, RSA, SHA-512 | `FEC28EAF09D9EA69`: SUSE's, shipped since Q-SIG-519 |
| Leap 15.6 | `389-ds-2.2.8~git51.3688d68-150600.6.6` | version 3, RSA, SHA-256 | `F74F09BC3FA1D6CE`: SUSE's, shipped since Q-SIG-519 |

| Option | For | Against |
|---|---|---|
| (a) The anchor `opensuse-keys`, the preset's key from the same leaf (chosen) | Tumbleweed's packages read **Verified · public** and pass a gate, as the other presets' do; one switch | Leap's packages SUSE signs passed only with [Q-SIG-519](#q-sig-519--suses-package-keys-are-shipped-as-their-own-anchor) |
| (b) No anchor | Ships nothing that verifies only part of the preset | Not one of the preset's packages passes a gate |
| (c) SUSE's keys in the preset and the anchor too | Leap's packages pass | Keys not fetched or checked in this change; a second publisher's keys in openSUSE's anchor |

**Choice:** (a). **Applied in the spec:** R-SIG-017; [formats/rpm.md](formats/rpm.md) R-RPM-017; Q-SIG-519, Q-SIG-520.

### Q-SIG-519 · SUSE's package keys are shipped as their own anchor

Status: **Decided by the development agent on 2026-12-18** in building package SUSE-KEYS; it stands until the owner objects. Built:
`anchorsOf` of [release.go](../../internal/signatures/shipped/release.go), `SUSE` of the leaf
[internal/formats/rpm/keys](../../internal/formats/rpm/keys/keys.go). Tests: `TestR_SIG_017_LeapsPackagesVerifyWithTheOpenSUSEAndSUSEKeys`
(Go unit, five packets of Leap's packages, milliseconds), `TestR_SIG_017_EveryShippedDocumentParses`, `TestR_RPM_017_TheKeysOfThePresets`
(Go unit, milliseconds), the count of shipped anchors of `TestR_SIG_018_TheConfigurationsAnchorsAreAppliedByTheMigration` (integration
area `signatures`).

Context: openSUSE Leap carries SUSE Linux Enterprise's packages as SUSE built and signed them. Each package's release names its origin:
`lp156`, `lp160` is openSUSE's own, `bp156`, `bp160` openSUSE's Backports (Q-SIG-520), any other one SUSE Linux Enterprise's. The file
names of `x86_64/` and `noarch/` of each Leap's `repo/oss` were counted, and 32 packages of every release kind had their signature header
read once on 2026-12-18 [V-live]; each kind had one key throughout the sample:

| Leap | Packages | Release | Share | Key |
|---|---|---|---|---|
| 15.6 | 63,112 | `150600.*` | 20 % | `F74F09BC3FA1D6CE`, SUSE Package Signing Key (2023) |
| 15.6 | | `150000.*` to `150500.*`, a bare number | 31 % | `70AF9E8139DB7C82`, SuSE Package Signing Key (2013) |
| 15.6 | | `bp156.*` | 46 % | `8A49EB0325DB7AE0`, openSUSE:Backports |
| 15.6 | | `lp156.*` | 2 % | `35A2F86E29B700A4`, openSUSE Project |
| 16.0 | 63,569 | `160000.*`, a bare number | 68 % | `FEC28EAF09D9EA69`, SUSE 16 Package Signing Key |
| 16.0 | | `bp160.*` | 31 % | `488C583D287A0027`, openSUSE Backports for SUSE Linux 16 |
| 16.0 | | `lp160.*` | 1 % | `35A2F86E29B700A4`, openSUSE Project |

The shares are of file names, every version counted, and the key of a kind is the sample's [I]. SUSE's keys also sign SUSE Linux
Enterprise itself, and SUSE publishes two reserve keys (`A1BFC02BD588DC46`, `C7B81E4373F03759`) that sign nothing yet.

| Option | For | Against |
|---|---|---|
| (a) The anchor `suse-keys` of the preset `opensuse`: SUSE's three keys that sign Leap's packages, from the same leaf (chosen) | Leap's packages of SUSE Linux Enterprise read **Verified · public** and pass a gate; an administrator who trusts openSUSE and not SUSE switches SUSE's keys off alone | Two anchors for one preset |
| (b) SUSE's keys inside `opensuse-keys` | One anchor per preset | A second publisher's keys behind openSUSE's switch, SUSE Linux Enterprise's packages trusted by it |
| (c) The reserve keys too | Leap verifies the day SUSE switches to them | Keys that sign nothing, against Q-SIG-516's rule; a switch is a release of Quader as any key change |

**Choice:** (a). **Applied in the spec:** R-SIG-017; [formats/rpm.md](formats/rpm.md) R-RPM-017, R-RPM-018, Q-RPM-97.

### Q-SIG-520 · openSUSE's Backports keys join openSUSE's anchor

Status: **Decided by the development agent on 2026-12-18** in building package SUSE-KEYS; it stands until the owner objects. Built: `OpenSUSE`
of the leaf [internal/formats/rpm/keys](../../internal/formats/rpm/keys/keys.go). Tests: those of Q-SIG-519.

Context: the count of Q-SIG-519 found a third signer: openSUSE's build service signs the Backports for SUSE Linux Enterprise 15 SP6 and
16, almost half of Leap 15.6's packages and a third of Leap 16.0's, with a key of each project, neither SUSE's nor the openSUSE Project
Signing Key.

| Option | For | Against |
|---|---|---|
| (a) Both keys in `opensuse-keys` (chosen) | One publisher, openSUSE, behind one switch; Leap's packages verify whole | The anchor holds three keys |
| (b) An anchor `opensuse-backports-keys` | A switch for the community's packages alone | A third anchor for one preset, for a distinction no other preset makes |
| (c) A gap | Nothing shipped beyond SUSE's | Half of Leap 15.6 stays refused behind a gate |

**Choice:** (a). **Applied in the spec:** R-SIG-017; [formats/rpm.md](formats/rpm.md) R-RPM-017, Q-RPM-97.

### Q-SIG-521 · A run reads the next waiting row's time with its last due rows

Status: **Decided by the development agent on 2026-12-19** in building package SIG-WAKE; it stands until the owner objects. Built:
`DueWork` of [store/work.go](../../internal/signing/store/work.go), `work` of [job/job.go](../../internal/signing/job/job.go). Tests:
`TestR_SIG_053_ARowWhoseTimeComesWhileTheJobReadsGetsTheJobsWake`.

Context: a run read the due rows (`not_before <= now()`) and, after its work, the earliest waiting one (`not_before > now()`) in a
transaction of its own, milliseconds later. A row whose time came between the two reads was in neither: the run neither made it nor woke
the job for it, and nothing else did until the task's next run, up to 10 minutes. Two files uploaded a moment apart, both waiting for their
checks, lost the second's attestation so (CI run 50522742629; with the gap widened to 200 ms, 6 of 10 runs of the area's test).

| Option | For | Against |
|---|---|---|
| (a) The read that finds nothing due also reads the next time, in its transaction (chosen) | One `now()` makes every row due or waiting; no statement more | The store's call answers two things |
| (b) The next time is read before the due rows | Also closes the gap: a row that waits at the first read waits or is due at the second | A statement more per batch |
| (c) The next time counts the due rows too, and a due one wakes the job at once | One statement | A run that cannot sign (no identity current, a key that does not open) leaves due rows and would wake itself every second |

**Choice:** (a). **Applied in the spec:** R-SIG-053.

### Q-SIG-522 · A key that does not open fails the run, and the job's back-off tries it again

Status: **Decided by the development agent on 2026-12-19** in building package SIG-FOLLOW; it stands until the owner objects. Built:
`current` of [job/job.go](../../internal/signing/job/job.go), `Holder.For` of [job/holder.go](../../internal/signing/job/holder.go).
Tests: `TestR_SIG_049_AKeyThatFailsToOpenIsTriedAgainAfterTheJobsBackOff`.

Context: a run whose current identity's key did not open (its sealed key could not be read, the ring did not open it) logged a warning
and signed nothing, as if no identity were current. Since Q-SIG-521 such a run wakes the job for no waiting row, so the next try came with
the next commit or the task, up to 10 minutes later, and the due rows waited as long.

| Option | For | Against |
|---|---|---|
| (a) The key's error is the run's error (chosen) | The job's back-off ([architecture.md](architecture.md) R-ARCH-016) tries again after about 2 s and 4 s, on whichever worker claims it; the cause stands on the job | After the job's 3 attempts it is `failed` until the next wake or the task |
| (b) The run skips and wakes itself a minute later | Nothing fails on the job page | A timer beside the framework's; a key that never opens wakes the job every minute, seen only in the log |
| (c) The skip as it was | Nothing to build | A key that failed once leaves the due rows up to 10 minutes |

**Choice:** (a). A store without the identity's key, or with another key, is still "not held" and skipped: a retry does not change it. A run
that fails so enqueues no next run, since a waiting job would take the retry's place (a coalesced job that returns to the queue beside one
ends `superseded`); an announce period that ends while the key fails is switched by the next run, at the latest the task's.
**Applied in the spec:** R-SIG-049.

### Q-SIG-523 · A worker without the key of the files leaves the run to another while attempts are left

Status: **Decided by the development agent on 2026-12-19** in building package SIG-HELD; it stands until the owner objects. Built:
`current` of [job/job.go](../../internal/signing/job/job.go), `SigningKind` of [job/kinds.go](../../internal/signing/job/kinds.go)
(declared since [Q-ARCH-1392](architecture.md#q-arch-1392--a-kind-written-outside-the-replicas-registry-is-declared-once)),
`jobs.Job.LastAttempt`. Tests: `TestR_SIG_049_AWorkerWithoutTheKeyOfTheFilesLeavesTheRunToOneThatHoldsIt`,
`TestR_ARCH_016_EveryDeclaredKindIsRegisteredWithItsDeclaration`.

Context: a worker holds the keys of the files it read (Q-SIG-153). One that started after cert-manager replaced them, or that refused the
new pair, lacks the key of the identity of the files that is still current, and its run skipped while a worker that ran through the change
could have signed. During an announce period the skip still wakes the job at the switch, from when the worker holds the current key; with a
refused pair nothing wakes it before the next commit or the task, up to 10 minutes. A wake-up's job also carried the default 10 attempts,
since `KindSpec` lacked the task's 3.

| Worker | Holds the current key of the files | Run |
|---|---|---|
| Ran through the change | yes, the newest key and the one before it | signs |
| Started during the announce period | no, only the announced one | fails, the retry may land on the one above; the last attempt skips and wakes the job at the switch |
| Started with a refused pair | no | fails, the retry may land on a worker that still holds the key it loaded before; the last attempt skips |

| Option | For | Against |
|---|---|---|
| (a) An error while attempts are left, the skip on the last (chosen) | The retries after about 2 s and 4 s run on whichever worker claims the job, so one that holds the key signs within seconds; when none does, the last attempt still wakes the job at the switch and nothing ends `failed` for a state the switch or `QuaderSigningIdentityNotLoaded` covers | Which worker a retry lands on is chance (the queue has no affinity): with two workers, a run that starts on the one without the key still waits when both retries land on it, about one case in four; a wake no worker can serve costs two runs more |
| (b) Every "not held" while an identity is current is an error of the run | One rule | When no worker holds the key (every worker restarted during the announce period, one worker, a pair every worker refused), every wake ends `failed`, and a failed run wakes nothing, so the switch and the signing wait for the task, up to 10 minutes past the period's end; an upload's missing or other key is the same on every worker |
| (c) The skip as it was | Nothing to build | The due rows wait for the switch or the next run although a worker holds the key |
| (d) A worker without the key stops claiming the queue `signing` | Deterministic | Needs each worker's keys in the database and an affinity the queue lacks; with no holder nothing would switch |

**Choice:** (a). An upload whose stored key is missing or another skips at once, as Q-SIG-522 decided: every worker reads the same row.
The wake-ups' `KindSpec` carries the 3 attempts, so a woken job's last attempt comes within seconds, not after a back-off of minutes.
**Applied in the spec:** R-SIG-048, R-SIG-049.

### Q-SIG-530 · A registry's signature alone never reads as "No signature" above it

Status: **Decided by the development agent on 2026-12-21** in building package SIG-WORDS; it stands until the owner objects. **Superseded
in part by [Q-UI-2582](api-and-ui.md#q-ui-2582--a-files-fact-names-a-registrys-signature-by-its-check-and-whose-it-is)**: a file's fact
names a registry's signature its details list. Built:
`knownKindsSentence` and `noPublisherSignature` of [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts), `factWord`
and `signaturesHint` of [file-view.ts](../../web/src/app/views/files/file-view.ts). Tests: the `R-SIG-009` cases of
[signatures.spec.ts](../../web/src/app/shared/signatures/signatures.spec.ts) and
[repository-signatures.spec.ts](../../web/src/app/features/repositories/repository-signatures.spec.ts).

Context: the page of a stored `.vsix` whose only signature is Open VSX's (R-VSX-015) said, from the top: the fact "Signature: No
signature", the section's line "No signature found, and who uploaded the file …", in the details "No signature of the publisher. What is
listed below … This format has no signatures.", and below it the registry's signature, "Origin confirmed by registry". Q-SIG-235 had fixed
the state's words of the details, not the sentence of the kinds that follows them nor the file's fact and line, which read the member
`signatures` (R-SIG-034): its state alone, with no hint of what the details list. Every format whose artifact carries a registry's
signature or this installation's own while it declares no kind that counts for the badge shows it: Open VSX (its registry's signature and
the receipt), Cargo, Composer, conda, Go and pub (the receipt, once a signing identity is set); a Debian package says apt's sentence in
its place. The fact and the line show it on every format's file whose details list a registry's signature or a receipt: npm's, NuGet's
repository signature, Ansible Galaxy's signing service, Terraform's registry `SHA256SUMS`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One wording true with the list empty and filled: the kinds' sentence "This format has no signatures of the publisher." in every case, and a file's fact of the state `none` "No signature of the publisher", its section's line "No signature of the publisher, and where the file came from." (chosen; the line's second half reads so since Q-SIG-2240, true for a reader who is not shown who uploaded) | | Words only, no request and no field more; the words say what the badge stands for (Q-SIG-1) and deny nothing a list can hold; "of the publisher" is Q-SIG-235's phrase, in German "des Herausgebers" | A file with nothing listed reads "No signature of the publisher" in its fact and "No signature" in its opened details, two words for one state that do not contradict each other |
| (b) Drop the kinds' sentence when the list is not empty, keep "This format has no signatures." otherwise | | The sentence of an empty list stays | False for Open VSX even with the list empty (the registry signs, a local upload lacks it); leaves the fact and the line |
| (c) A member `listed` in the member `signatures` (a registry's signature, this installation's own or a receipt stands in the details), and the fact chooses between "No signature" and "No signature of the publisher" | | The fact says exactly what the details say | An API field and its count for every file and version read; a file's member reads its subject by digest, and npm's registry signature of a version is asked by its name, so a tarball's fact would need a second query; more than the words need |

**Choice:** (a). The sentence of the kinds a format knows ("Signatures this format knows: provenance attestation.") stays: it names
kinds that count for the badge and denies nothing listed. The status badge's **No signature** (Q-SIG-423) stays: it is a picture outside
Quader's pages, never beside the details, and covers the states without a badge and signatures off alike. **Applied in the spec:**
R-SIG-009, R-SIG-002, Q-SIG-235.

### Q-SIG-536 · The root's age counts from the last refresh that confirmed it

Status: **Decided by the owner on 2026-12-21** — option (a), as recommended. Built (package SIG-ROOT-AGE): the column
`signature_settings.trust_root_checked_at` (migration `…_signature_trust_root_checked`), set by `SignatureTrustRootSucceeded` on every
success; `gaugesOf` of [job.go](../../internal/signatures/job/job.go); the fact **Checked** of
[signature-settings.html](../../web/src/app/features/settings/signature-settings.html); `checkedAt` of `SignatureTrustRoot` in the API.

Context: `quader_signatures_trust_root_age_seconds` was now minus the fetch of the stored root, which a refresh sets only when Sigstore's
TUF snapshot is newer than the stored one and the release's (R-SIG-017). Sigstore published no newer snapshot from 2026-11-21 (version
166) to 2026-12-21, so `QuaderSignatureTrustRootStale` fired on the owner's installation while every daily refresh succeeded.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Fix it in the code: every successful refresh records that it checked the root, and the age counts from the last confirmation that the root is current; with the refresh off it stays the snapshot's age; the alert's text and the runbook follow (recommended, chosen) | | The alert reports only what it should: Quader could not check the root for 14 days; it clears by itself after the next release and the next successful refresh | One column and one statement more |
| (b) Switch the alert off in the installation's Helm values | | — | Also hides a real failure of the refresh |
| (c) Raise the alert's threshold | | — | Solves nothing; the false alert only comes later |

The owner's words: "Ja, SIG-ROOT-AGE einplanen: Option A".

**Applied in the spec:** R-SIG-017, R-SIG-036, R-SIG-039;
[H-1170](../security/artifact-signatures.md#h-1170--without-internet-the-public-sigstore-root-is-the-releases-snapshot).

### Q-SIG-537 · The signer a data port hands out holds the key in a closure

Status: **Decided by the development agent on 2026-12-21** in building package SIGN-PORT; it stands until the owner objects. Built:
`Opaque` and `OpenRSASigner` of [repokeys/signer.go](../../internal/repokeys/signer.go), apk's `Signers` of
[formatdata/apk/index.go](../../internal/formatdata/apk/index.go). Tests: `TestR_REPO_080_AnOpenedKeyIsHandedOutAsASignerThatIsNoKeyType`,
`TestR_REPO_080_OpenRSASignerReadsTheSecretAndClearsIt`, `TestR_APK_012_ThePortsSignersSignTheIndexesAsTheKeysDid`.

Context: apk's writers (`apkindex`, `adb`) take one `crypto.Signer` per key and need its public part for the key's name and id
([Q-ARCH-1503](architecture.md#q-arch-1503--a-formats-code-asks-its-data-port-for-a-signature-and-never-holds-an-opened-key)). The value
the port hands the format must sign without giving the key up.

| Option | For | Against |
|---|---|---|
| (a) A struct of the public part and the key's `Sign` as a function value, with `Public` and `Sign` alone (chosen) | No type assertion reaches a key type; reflection sees a public key and a function, whose captured key it does not open; `fmt` prints addresses | One allocation per key and merge |
| (b) A struct with the key in an unexported field | As simple | Reflection walks the field to the private numbers |
| (c) An interface of apk's own with `Sign` alone | Narrower | The writers need the public part for the key id; a second interface beside `crypto.Signer` in every writer |

**Choice:** (a). `OpenRSASigner` clears the secret it reads, also when it refuses it. **Applied in the spec:**
[repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-080, R-SIG-044.

### Q-SIG-538 · The check refuses key types, the custody and a signer from a port, by type and name

Status: **Decided by the development agent on 2026-12-21** in building package SIGN-PORT; it stands until the owner objects. Built:
`CheckFormatKeys` and `FormatSignersAllowed` of [archtest/formatkeys.go](../../internal/archtest/formatkeys.go), its fixture
`testdata/formatkeys`. Tests: `TestR_REPO_080_NoFormatHoldsAPrivateKey`.

Context: the rule of [Q-ARCH-1503](architecture.md#q-arch-1503--a-formats-code-asks-its-data-port-for-a-signature-and-never-holds-an-opened-key)
needs a check that a format package cannot get around unseen, and formats use the same packages (`crypto/rsa`, `crypto/ed25519`,
`internal/openpgp`) to verify signatures with public keys.

| Option | For | Against |
|---|---|---|
| (a) Over the typed tree of `internal/formats`: an import of `internal/repokeys`; any expression, declaration or field whose type is or holds `*rsa.PrivateKey`, `*ecdsa.PrivateKey`, `ed25519.PrivateKey`, `repokeys.SigningKey` or `openpgp.Key`; a field `Secret`, `PrivateKey` or `Seed` of bytes; a method of a port interface that returns a `crypto.Signer`, unless `FormatSignersAllowed` names it with its reason; test doubles (`…test` packages) left out (chosen) | Run on the tree before, it named Hex's `Store.Signer` and Ollama's `rows.SignTokenRequest` (Debian's `SigningKey.Secret` and Terraform's `rows.NewKey.Armored` were found by reading, the field rule came after); a signer from a port is named where it is allowed, and a stale allowance fails | Types and names only (H-4679) |
| (b) Forbid the imports `crypto/rsa`, `crypto/ecdsa`, `crypto/ed25519` in formats | Simple | Every format that verifies a signature imports them for the public key |
| (c) Check the dynamic type of what a port returns, at start | Sees the value | A port's value exists only when a method is called; the unit tests of the ports do this per port |

**Choice:** (a). The check also holds a key that is not a repository's, an Ollama remote's own key (R-OLL-011): it is a key all the
same. **Applied in the spec:** [repositories-and-proxy.md](repositories-and-proxy.md) R-REPO-080, R-SIG-044;
[H-4679](../security/repository-signing-keys.md#h-4679--the-check-reads-types-and-names-not-what-a-value-holds).

### Q-SIG-539 · Hex's port signs only with the key the ETag named

Status: **Decided by the development agent on 2026-12-21** in building package SIGN-PORT; it stands until the owner objects. Built:
`SignRegistry` of [formatdata/hex/store.go](../../internal/formatdata/hex/store.go), `signFile` of
[formats/hex/render.go](../../internal/formats/hex/render.go). Tests: `TestR_HEX_006_ThePortSignsARegistryResourceAsTheKeyDid`,
`TestR_HEX_012_AKeyPromotedDuringTheReadSignsNothing`.

Context: a Hex registry file's `ETag` names the primary key's PEM, read before the signature
([formats/hex.md](formats/hex.md) Q-HEX-117). A promotion between the read and the signature would put another key's signature under the
`ETag`. Before, the format compared the key it was handed with the PEM.

| Option | For | Against |
|---|---|---|
| (a) The format passes the PEM; the port compares the opened key with it and signs nothing for another, `rows.ErrSigningKeyChanged`, which the format answers `503` with `Retry-After` (chosen) | No signature is made that cannot be used; the format gets the signature alone | The port reads the PEM |
| (b) The port signs and returns the signature with the public key that made it; the format compares | The port knows nothing of the `ETag` | A signature for nothing on every promotion during a read |

**Choice:** (a). A repository without a primary key is `rows.ErrNoSigningKey`, the format's `500` as before. **Applied in the spec:**
[formats/hex.md](formats/hex.md) R-HEX-006, R-SIG-044.

### Q-SIG-540 · A signature whose text the row cannot hold is malformed

Status: **Decided by the development agent on 2026-12-23** in building package SRF-TEXT-1; it stands until the owner objects. Built: `held`
of [scheme/all/held.go](../../internal/signatures/scheme/all/held.go). Tests: `TestR_SIG_013_AResultTheRowCannotHoldIsMalformed`,
`TestR_SIG_013_AHostileBundleIsMalformedBeforeItsRow`.

Context: a statement's or a certificate's text is whatever the object's writer put there, read before anything is verified. U+0000, a
predicate type of more than 512 characters or a log entry of a time before the year 1 made the write of the verdict fail, and every run
ended at that row. A bundle with U+0000 in a member the verifier skips passed the write and failed the statements that read the evidence later, and a time
after the year 9999 cannot be written as JSON when the API shows the signature.

| Option | For | Against |
|---|---|---|
| (a) `malformed`, `content_unreadable`, or `limits_exceeded` above a length (chosen) | No real signer writes it; what is shown is what was signed | — |
| (b) Cleaned and judged | Shows something | A valid signature would show a text that is not the signed one |

**Choice:** (a), for every scheme in one place. A key identifier in another encoding than UTF-8 is cleaned and refuses nothing, since old
certificates carry Latin-1 names: a block of `<issuer>|<serial>` then has to be written with U+FFFD, one of the certificate's SHA-256 as
always. **Applied in the spec:** R-SIG-005, R-SIG-013.

### Q-SIG-541 · A verdict the database refuses is a check that could not run

Status: **Decided by the development agent on 2026-12-23** in building package SRF-TEXT-1; it stands until the owner objects. Built: `one`
of [job.go](../../internal/signatures/job/job.go), `Discover` of [discover.go](../../internal/formathost/discover.go), `Refused` of
[store.go](../../internal/signatures/store/store.go). Tests: `TestR_SIG_011_ARowTheDatabaseRefusesNeverEndsTheRun`,
`TestR_SIG_011_DiscoveryPassesAnItemTheDatabaseRefuses`, `TestR_SIG_011_ASignatureWithUnusualTextNeverStopsTheOthers`.

Context: Q-SIG-540 refuses what is known to fail a write. A case nobody foresaw must not stop the job every project shares either.

| Option | For | Against |
|---|---|---|
| (a) As a check that could not run (chosen) | Claims nothing about the signature; the back-off, the gauge and the daily retry apply, and a gate refuses it as not checked | Five attempts before it rests |
| (b) `malformed` at once | One attempt | Blames the signature for what may be a fault of Quader's |

**Choice:** (a). An error that is not of the data (a lost connection, a statement timeout) ends the run as before: it would fail the next
row as well. **Applied in the spec:** R-SIG-011.

### Q-SIG-542 · A weak algorithm is said in its own words, and the gate's sentence names it as a cause

Status: **Decided by the development agent on 2026-12-24** in building package SRF-GEMSHA1-1; it stands until the owner objects. Built:
`unsupportedWords` and `entrySentence` of [signature-words.ts](../../web/src/app/views/signatures/signature-words.ts), `factWord` of
[file-view.ts](../../web/src/app/views/files/file-view.ts), `reasonText` of [gate.go](../../internal/signatures/gate/gate.go),
`gateReasonSentence` of [gate-words.ts](../../web/src/app/views/signatures/gate-words.ts) and the two banners of
[package-version-view.html](../../web/src/app/views/packages/package-version-view.html). Tests:
`TestR_SIG_068_ANotCheckedRefusalNamesTheAlgorithmAsACause`; `signatures.spec.ts`, `repository-signatures.spec.ts`, `gate-words.spec.ts`
and `repository-signature-gate.spec.ts` (web unit); rendered: `package-version-rubygems-weak`.

Context: every `unsupported` signature read **Scheme not supported**, also one of a scheme Quader reads whose algorithm it does not accept: an
OpenPGP or NuGet signature over SHA-1, an RSA key below 2048 bits, and since
[Q-GEMS-68](formats/rubygems.md#q-gems-68--a-genuine-signature-over-sha-1-is-a-weak-algorithm-not-an-invalid-signature) a gem's signature
over SHA-1.

What the screens say:

| Option | For | Against |
|---|---|---|
| (a) Words of their own by the reason `weak_algorithm`: the signature's sentence, the artifact's state and its sentence, a file's fact (chosen) | True for every scheme with a weak algorithm; the precedent of `publisher_unknown` (R-SIG-083); the plain word first, the exact cause in the technical details | One more word among the states without a badge; a file's page reads the details at once for `unsupported` too |
| (b) The signature's own sentence alone | The least | The artifact's state above it and a file's fact still blame a scheme Quader reads |
| (c) Every `unsupported` signature's sentence carries its reason | One rule; `limits_exceeded` and `version_unsupported` are said too | More sentences for a find about one |
| (d) As before | No screen changes | "in a scheme Quader does not read" is untrue of a signature Quader read and matched |

What the gate says:

| Option | For | Against |
|---|---|---|
| (a) The reason stays `not_checked`, its sentence names the algorithm as a cause (chosen) | True for every scheme; one clause; the address in the refusal leads to the exact words | The reason itself stays coarse |
| (b) A reason `weak_algorithm` | Exact in the answer, the refused downloads and the previews | An API value, a column's value, a metric's label and a count of the preview for one cause of `not_checked` |
| (c) As before | Nothing to build | "cannot read it, or its check failed" is untrue of a signature Quader read and matched |

**Choice:** (a) of both tables: the signature, the artifact and a file's fact say the weak algorithm in words of their own; the gate's reason
stays `not_checked`, and its sentence names the algorithm. The artifact's state says **Weak signature algorithm** only where every
signature that gives it the state has the reason; a mix keeps **Scheme not supported**, and a publisher Quader does not compare keeps
R-SIG-083's words. A Debian package's covering release follows the same rule. A file's fact shows no word until the details are read, and
the state's own where they cannot be. The verifier's note and **Algorithm** ("RSA 2048 · SHA-1") stay in the technical details. **Applied
in the spec:** R-SIG-003, R-SIG-009, R-SIG-035, R-SIG-062, R-SIG-068, [api-and-ui.md](api-and-ui.md) Q-UI-2582.

### Q-SIG-620 · The trust root says what a Sigstore bundle must prove

Status: **Decided by the development agent on 2026-12-24** in building package SRL-SIGSTORE-1; it stands until the owner objects. Built:
`Judge` of [judge.go](../../internal/signatures/scheme/sigstore/judge.go); unit `TestR_SIG_008_TheTrustRootSaysWhatABundleMustProve`,
`TestR_SIG_080_SampleprojectsProvenanceIsValidUnderThePublicRootAtItsLogTime` (a real bundle with both proofs).

Context: `Judge` asked for a log entry only when the bundle carried one of a log the root knows. The bundle is the signer's document, so a
signer who left the entry out switched the check off, and a timestamp was enough. The certificate's proof of its publication (its SCT)
was never checked. What a verdict loses that way is the public record a stolen identity would be noticed by.

| The trust root lists | The bundle must prove |
|---|---|
| a certificate authority | the chain to it, at a proven time |
| a log (`tlogs`) | one verified entry of a listed log |
| a certificate transparency log (`ctlogs`) | one SCT in the certificate that a listed log signed |
| no log | the time by a timestamp of a listed authority |

| Option | For | Against |
|---|---|---|
| (a) As the table says (chosen) | No setting; the signer's document relaxes nothing; what the reference verifiers ask of the public Sigstore | A company that pasted the public root and signs without the log takes the logs out of its document |
| (b) The log entry, not the SCT | No certificate is refused for a missing SCT | A certificate made with a stolen authority key and never published stays unseen |
| (c) Document it | No work | A gate that asks for verified signatures would rest on what the signer chose to show |

**Choice:** (a). Checked before the build under the shipped root with both proofs required: PyPI's `sampleproject` 4.0.0, npm's
`abbrev` 3.0.1, and the provenance of npm's `sigstore` 2.0.0 and two more public bundles of sigstore-go's test data and examples all
verify. A signature that lacks a proof its root asks for is **Signed · signer not trusted**. **Applied in the spec:** R-SIG-007,
R-SIG-008.

### Q-SIG-1250 · An OpenPGP signature with a critical notation is not read

Status: **Decided by the development agent on 2026-12-25** (package SRI-SIGREAD-1, SR-283) — selected from the options below; it stands
until the owner objects.

Context: a signer can put a notation into a signature and mark it critical: a condition, which a reader that does not know the notation
must not pass over (RFC 9580, section 5.2.3.24). Quader knows no notation, and passed over it. Only the holder of the signing key can
write one, since the signature covers it.

| Option | For | Against |
|---|---|---|
| (a) The packet is not read, as one with an unknown critical subpacket type (chosen) | One rule in the one reader every path shares | A remote without keys no longer stores a release document signed only that way |
| (b) `invalid` in the check, a refusal in a remote's verification | The RFC's word | Two places; `invalid` says that the content was altered |
| (c) Document it | No code | The signer's condition stays unread |

**Choice:** (a). `signatureOf` of [packets.go](../../internal/openpgp/packets.go) refuses the packet and names the notation, quoted and cut
at 64 bytes. The check of an artifact answers `unsupported`, `version_unsupported` with that sentence in the details, and an anchor added
later passes no such signature; a remote's verification leaves the signature out and counts the others of the document. No new reason
code: nothing was altered. A critical notation on a key's own binding signatures is not judged. **Applied in the spec:** R-SIG-003,
R-SIG-006; [formats/debian.md](formats/debian.md) R-DEB-020. Tests: `TestR_DEB_020_ACriticalNotationIsNotRead`,
`TestR_SIG_013_AWeakHashAndAHostileObjectAreRefused` (unit).

### Q-SIG-1251 · The signed text of an inline signature is the message the object itself is

Status: **Decided by the development agent on 2026-12-25** (package SRI-SIGREAD-1, SR-285) — selected from the options below; it stands
until the owner objects.

Context: the check read an object that is not one clean cleartext message a second time, with a reader that skips what stands before the
message. A chart's provenance layer in an OCI registry is stored as pushed, so lines no signature covers could stand in front of a genuine
provenance and the signature read `valid`. The signed text still had to name the chart layer's digest.

| Option | For | Against |
|---|---|---|
| (a) One reading: the message is the object's own, or the signature is `malformed` (chosen) | Less code; no second, looser reader | A format whose signed text lies in another blob than its signature would have to add that read; none exists |
| (b) The test for text in front in the second reader too | One line | Keeps a branch only malformed objects reach |

**Choice:** (a). `cleartext` of [content.go](../../internal/signatures/scheme/openpgp/content.go) answers the message read with the object's
signatures; anything else is `malformed`, `content_unreadable`. Debian's `InRelease` and a Helm repository's `.prov` are held to that
rule before they are stored. **Applied in the spec:** R-SIG-006; [formats/oci.md](formats/oci.md) R-OCI-060. Test:
`TestR_OCI_060_AChartsProvenanceIsHeldToItsChartLayer` (unit).

### Q-SIG-1252 · A NuGet signature's content type is id-data, and its attribute says so

Status: **Decided by the development agent on 2026-12-25** (package SRI-SIGREAD-1, SR-284) — selected from the options below; it stands
until the owner objects.

Context: a CMS signature declares the type of its content twice: beside the content, which no signature covers, and in the signed
content-type attribute. The two must agree (RFC 5652, section 11.1). The check asked only whether the attribute is there.

| Where | The rule | Otherwise |
|---|---|---|
| The `.signature.p7s` | declares its content as id-data | `malformed`, `content_unreadable` |
| The primary signer's content-type attribute, for every part | names id-data | `invalid`, `signature_mismatch` |
| A timestamp token's content-type attribute, when it has one | names a TSTInfo | `invalid`, `timestamp_invalid` |
| A countersignature's content-type attribute | not judged | |

| Option | For | Against |
|---|---|---|
| (a) The rules of the table (chosen) | A required attribute whose value is read | Closes no known attack: the signed text names the package's hash either way |
| (b) One sentence that only its presence is checked | No code | A check that looks complete and is not |

**Choice:** (a). A countersignature's attribute stays unjudged: RFC 5652 (section 11.4) forbids one there, and nuget.org's repository
countersignature carries one that names id-data (seen in the committed signature), so any rule would refuse its packages. A timestamp
without the attribute stays accepted, since no survey of authorities was made. The committed signatures of dotnet and nuget.org keep
their verdicts. **Applied in the spec:** R-SIG-006, Q-SIG-116. Code: `parse` of
[cms.go](../../internal/signatures/scheme/nugetcms/cms.go), `checkPrimary` of
[nugetcms.go](../../internal/signatures/scheme/nugetcms/nugetcms.go), `oneTimestamp` of
[timestamp.go](../../internal/signatures/scheme/nugetcms/timestamp.go). Test: `TestR_SIG_006_TheDeclaredContentTypeIsTheSignedOne` (unit).

### Q-SIG-610 · A change of an Ansible version's signatures asks the collection's ownership in its transaction

Status: **Decided by the development agent on 2026-12-24** (package SRL-ANSSIG-1, SR-081) — selected from the options below; it stands until
the owner objects. **Built:** `signatureOwnership` of [ansible_signatures.go](../../internal/api/v1/ansible_signatures.go), `lockForSignature`
of [signatures_store.go](../../internal/formatdata/ansible/signatures_store.go).

Context: R-SIG-021 asks for the ownership "as a publish"; the two operations asked `deploy` and `delete` alone, so a second team's member or
CI job could sign another owner's version or remove its signatures.

| Option | For | Against |
|---|---|---|
| **(a) In the store's transaction, for the add, the add through a virtual repository and the removal; nothing is claimed (chosen)** | R-AUTHZ-018 as written; no change of owners slips between the check and the write | A callback through the data port |
| (b) A check in the handlers before the store | The store stays as it is | Runs outside the write's transaction, against R-AUTHZ-018 |

**Choice:** (a). The locks follow every publish: the package's row, the claim's row, then the version's row; the earlier order was a removal's
reversed. What the version itself answers (404, 422) is told after the ownership passed. An account that signs and does not own the
collection needs `manage` or a place among its owners. **Applied in the spec:** R-SIG-021, R-SIG-031, R-SIG-034.

### Q-SIG-2080 · The accepted anchors are told to who reads the repository's configuration, and an anchor's count to who reads the installation's settings

Status: **Decided by the development agent on 2026-12-25** (package SRI-SIGVIEW-1, SR-314, SR-315) — selected from the options below; it
stands until the owner objects.

Context: two answers told a reader more than the page they belong to. The signatures of an artifact named the trust anchors the
repository's gate accepts, by title and key, to everyone who may read the artifact, an anonymous caller and with it every Bastion's pages
included, while the repository's document withholds the same list (Q-SIG-228). A project's list of anchors told its members how many
signatures of the whole installation each installation anchor knows.

| Member | Manages the repository or reads its configuration | Every other reader |
|---|---|---|
| `gate.anchors` of an artifact's signatures | the list; empty: any anchor | `null` |
| `gate`'s `onlyVerified`, `decision`, `reason`, `passedBy`, `platforms` | told | told |

| Member | The administration's list, a project's own anchors | The installation's anchors in a project's list |
|---|---|---|
| `signatures` of an anchor | the number | `null`; the screen has no such column |

| Option | For | Against |
|---|---|---|
| (a) The tables above, the gate's by the rule that already tells a reservation's owners ([Q-API-629](repositories-and-proxy.md#q-api-629--for-whom-a-prefix-is-reserved-is-configuration)) (chosen) | One rule with the repository's document; closed at the source, so a Bastion's documents hold nothing to strip | A reader learns that the signer is not accepted, not who would be |
| (b) The accepted anchors for every internal caller | An employee who signs sees whom the repository accepts | The signatures answer tells what the repository's document withholds from the same reader |
| (c) A count per project instead of `null` | A number that means something to the Owner | A statement more for a figure nobody asked for |
| (d) An empty list instead of `null` | No nullable member | Reads as "any trust anchor" |

**Choice:** (a). **Applied in the spec:** R-SIG-021, R-SIG-037, R-SIG-073, R-SIG-074. Code: `gateViewRep` of
[signatures_gate_members.go](../../internal/api/v1/signatures_gate_members.go), `readsRepositoryConfiguration` of
[claims_api.go](../../internal/api/v1/claims_api.go), `signatureAnchorRep` of
[signatures_api.go](../../internal/api/v1/signatures_api.go).

### Q-SIG-2200 · A refresh of the public root never goes back behind what Quader verified

Status: **Decided by the development agent on 2026-12-23** (package SRL-TUF-1, SR-148) — selected from the options below; it stands until
the owner objects.

Context: every refresh started at the TUF root sigstore-go embeds, two root versions behind the release's, and kept nothing of what it
verified but the snapshot's version. The repository therefore decided how far the root chain goes: one that withheld the newest roots could
serve metadata signed with an online key a newer root had rotated out, and one could list older targets under a newer snapshot.

| Option | For | Against |
|---|---|---|
| (a) Keep the newest verified root, the targets metadata and npm's role as three more rows of `signature_trust_roots`; start from the newest root known, refuse an older version than the kept one or the release's (chosen) | TUF's own rule for a client; closes the finding whole; the table, the transaction, the backup and the failure's display exist | One migration, three more documents of a few KB |
| (b) The release is the floor: start from its shipped root, refuse versions below its own | A few lines, no migration | A rotation after the installed release stays reversible |
| (c) Document it as a gap | Nothing to build | The release already carries a newer root than the one used |

**Choice:** (a). Rows and not columns: the table already is name, document, number and time, and its readers look a row up by name. The
settings row, which is the lock of two refreshes, is taken before the comparison, and a refusal rolls the transaction back, so the last
failure is cleared by a good refresh alone. A restored backup brings its own older floor, and the release's holds beside it. A mirror behind
the public repository fails until it catches up. **Applied in the spec:** R-SIG-017, R-SIG-041. Code: `CheckRollback` and `NewestRoot` of
[rollback.go](../../internal/signatures/shipped/rollback.go), `StoreTrustRoot` of [roots.go](../../internal/signatures/store/roots.go). The
snapshot is a fourth such row, and a kept version counts while its document verifies, since
[Q-SIG-4040](#q-sig-4040--a-kept-version-counts-while-its-document-verifies).

### Q-SIG-4040 · A kept version counts while its document verifies

Status: **Decided by the development agent on 2026-12-25** (package SRF-ROOTTUF-1) — selected from the options below; it stands until the
owner objects.

Context: Q-SIG-2200 holds a refresh to the versions Quader verified before. When the Sigstore project replaces a key, what was signed with
the old one says nothing about the versions that follow, and TUF lets a client forget it. go-tuf does so when it reads its cache on disk
under the newest root; Quader keeps rows in the database instead and compared their numbers alone.

| Option | For | Against |
|---|---|---|
| (a) Keep each role's document and count its version while it verifies under the metadata the refresh verified (chosen) | One rule for the three roles, with the library's own signature check, exact for any threshold | One row more, the snapshot, and a migration for its name |
| (b) Compare the keys of the kept root with those of the newest one | No migration | npm's role has its keys in the targets metadata and needs a second comparison; a role of several keys is judged by a count, not by what was signed |
| (c) An administrator's action that forgets the kept versions | A remedy on a screen | A switch that turns a protection off by hand, and nobody can tell when it is right to press it |
| (d) Document the remedy as an act on the database | Nothing to build | Every installation concerned needs the hand of its operator |

**Choice:** (a). It asks what the protocol means: would this version still be accepted today? Only signatures and their threshold count, a
kept document's expiry does not; a document that does not read keeps its version. While the key is still in the root, the refusal stays, as
the protocol wants it. The release's own versions follow the same rule, and so does the choice between its documents and the stored ones
(`Snapshot.Compare`), judged under the newest root known, the kept one included: judged under the release's root alone, an upgrade could
turn back what a newer root had signed. A release whose targets metadata or npm role is older than a kept one that verifies replaces
nothing. The version let go stands in the audit event; how a restore's replay reads it is
[Q-SIG-45720](#q-sig-45720--a-replay-knows-by-the-roots-number-whether-a-change-of-keys-is-behind-it). An installation without a kept snapshot is held to the release's version until its
next refresh. Gap:
[H-5089](../security/artifact-signatures.md#h-5089--after-a-partial-change-of-a-roles-keys-its-version-is-held-by-the-snapshots-signature-alone-until-the-next-refresh).
**Applied in the spec:** R-SIG-017, R-SIG-039. Code: `Floors` and `Compare` of [rollback.go](../../internal/signatures/shipped/rollback.go),
`StoreTrustRoot` and `ApplyRelease` of [roots.go](../../internal/signatures/store/roots.go).

### Q-SIG-36110 · A check that failed is a state of its own, without a badge

Status: **Decided by the development agent** on 2026-12-28 (package GAP-70) — selected from the options below; it stands until the
owner objects. Built: `BadgeCheckFailed` of [badge.go](../../internal/signatures/badge.go), `signatureStateWord` and `entrySentence` of
[signature-words.ts](../../web/src/app/views/signatures/signature-words.ts). Tests:
`TestR_SIG_009_TheBadgeIsTheBestCountingSignature`, the cases R-SIG-009 of
[signatures.spec.ts](../../web/src/app/shared/signatures/signatures.spec.ts), the case R-UI-213 of
[package-version.spec.ts](../../web/src/app/features/packages/package-version.spec.ts); rendered `package-version-signature-check-failed`.

Context: `not_checked` stood for a check that waits and for one whose attempts were spent. The page called both "Not checked yet", and read
a version whose check had failed every few seconds, as if an answer were due.

| Option | For | Against |
|---|---|---|
| (a) The state `check_failed`, in words, without a badge (chosen) | The page says what happened, and reads such a version every minute as any other | One more value of the state |
| (b) A member `failed` beside the state | The state's values stay | Two members to read for one fact |
| (c) A fifth badge | Seen in every list | Four visible states are the owner's decision (Q-SIG-16); the store's fault is no verdict on the artifact |

**Choice:** (a). It counts below `not_checked`, since a check that still waits may answer, and above `unsupported`. The details say **Could
not be checked** and that Quader tries again every day (R-SIG-011). A gate refuses such an artifact as `not_checked`, as before (R-SIG-068).

**Applied in the spec:** R-SIG-009, R-SIG-034, R-SIG-079.

## What this does not cover

The gaps of the mechanisms are on [security/artifact-signatures.md](../security/artifact-signatures.md#what-this-does-not-cover). This page
records those about a client's result.


### Q-SIG-424 · A signer's block lists the releases of its artifacts for withdrawal and withdraws none by itself

Status: **Decided by the development agent under the owner's rule of 2026-12-02**: a question whose answer follows from the product's purpose
or a rule he already gave is decided, not presented.

Context: a holder of the triage right releases an artifact a repository's gate refuses (R-SIG-070). A block of its signer as stolen left the
release passing it, the block's impact subtracted it without a word, and releases were listed one repository at a time
([H-1223](../security/artifact-signatures.md#h-1223--a-release-keeps-passing-an-artifact-after-its-signer-is-blocked),
H-1239).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A block withdraws the releases of its signer's artifacts | | Nothing to decide | An urgent release goes without its granter knowing; an internal build breaks silently |
| (b) The impact lists them apart; the block's dialog offers **Withdraw these releases**, not chosen; one list of every release in the dashboard (chosen) | | Whoever blocks decides, informed; reviewers have one list | One more step in the dialog |
| (c) As (b), the withdrawal chosen in advance | | The safe outcome by default | Withdraws by default what the owner's rules keep |
| (d) The count shows them, nothing more | | Visible | Served until someone acts in each repository |

**Choice:** (b). A release by hand holds until it is withdrawn, as the malware release survives rescans (R-MAL-021, the owner's Q-MAL-5),
and an internal build must not break silently (the owner's D11: "Der Sinn einer Pull-Through-Caches ist dass wir Artefakte vorhalten die
Remote verschwinden worauf interne Prozesse scheitern"). No new setting.

```mermaid
flowchart LR
  B[Block signer] --> I[Impact: refused artifacts counted,<br/>released ones listed apart]
  I --> D{Withdraw these releases}
  D -- not chosen --> K[Block saved; the releases keep passing]
  D -- chosen --> W[Block saved and exactly the listed releases<br/>withdrawn in its transaction, each audited]
  K --> L[Security audit › Signatures › Releases,<br/>filtered by the signer]
```

- **Found by the change's own candidates** (`Gate.Impact`, [gate/impact.go](../../internal/signatures/gate/impact.go)): a block of a key, a
  fingerprint or a serial through `signatures_keys` (the signatures that carry one of the value's spellings), a block of an identity through
  the signatures with an identity matched against its pattern and issuer, an anchor through `signature_trust_anchors`. A candidate the gate
  of a repository refuses under the change and a release of that repository passes is listed, whether it passed before or not; it is not
  counted in `artifacts`. The list names only repositories the caller reads; `releasedCount` counts every one.
- **The dialog** says where the releases come from (someone chose **Release for this repository** at a refused download or on the
  artifact's page), why the block does not refuse them (a release passes whatever the signatures say) and how they end (**Withdraw
  release** under Security audit › Signatures › Releases, or the choice here), in the words of those screens. It lists five (artifact,
  repository, the release's reason, who, when), each repository a link to its releases, links to the rest in the dashboard in a new tab,
  and says how many are in repositories the reader cannot read. The choice is offered to a holder of `vulnerabilities:triage`.
- **The withdrawal** is `withdrawReleases` of the block's request: each needs R-SIG-070's right (`403` without the capability, `404` for a
  repository the caller does not read, and then nothing is saved), all are withdrawn in the block's transaction, each recorded as
  `signature.release.withdrawn` with `cause` and `block` and journaled; one withdrawn meanwhile is skipped.
- **The list** `GET /api/v1/signatures/releases` (amends Q-SIG-227): every release of the repositories the caller reads, as the refusals'
  scope, newest first, with cursor paging; filters by repository, by a signer in a block's form, or by an anchor, over at most
  `signatures.gate.preview_limit` signatures. The section's filter offers the blocked signers and the installation's anchors to a reader of
  the settings, and keeps a signer a link names.
- **Every format with a gate** (all but Debian, R-SIG-061): the gate is the same for every format, and a release names its artifact through
  the format's classification of a stored file with its bytes, so an image reads as its tag with the manifest digest, a package as its name
  and version, a generic file as its path.

**Applied in the spec:** R-SIG-070, R-SIG-071, R-SIG-073, R-SIG-074, R-SIG-075, Q-SIG-227, H-1239;
[artifact-signatures.md](../security/artifact-signatures.md) H-1223.

### Q-SIG-425 · The key request's type is chosen behind More options: P-256 in the field, P-384 to choose

Status: **Decided by the development agent** on 2026-12-09, with [Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only); it stands until the
owner objects. **Amended on 2026-12-23** by the owner's answer there: RSA of 3072 bits is no longer among the choices.

Context: Quader makes the key of a request (Q-SIG-55); a CA whose code-signing profile asks for RSA or for P-384 would otherwise leave only
the import, which moves the key through a browser.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A field **Key type** behind **More options**, ECDSA P-256 its value, ECDSA P-384 and RSA of 3072 bits to choose (chosen) | The API's `keyType`: `ecdsa-p256` (the default), `ecdsa-p384`, `rsa-3072` | The plain path is unchanged and signs npm; a CA's RSA or P-384 profile gets its request without an import | One more field in the details |
| (b) Always P-256; another type only by an import | | Nothing to choose | A CA with an RSA profile forces the key through a browser and onto a disk, against Q-SIG-55 |
| (c) Every type R-SIG-045 takes | | Complete | RSA of 2048 bits is below what a new key should be after 2030 (NIST SP 800-57), 4096 signs about twice as slow for nothing a CA's profile asks for more often than 3072 |

**Choice:** (a), with ECDSA P-256 in the field and ECDSA P-384 to choose. Another value of `keyType` answers 422 `validation_failed` at
`/keyType` (`not_one_of`, with the two allowed values). What a request makes and what an identity may have is one list (`signing.KeyTypes`).
**Applied in the spec:** R-SIG-047, R-SIG-056; [api-and-ui.md](api-and-ui.md) Q-UI-1867, Q-UI-1869.

### Q-SIG-426 · RSA of 2048, 3072 or 4096 bits, and no other size

Status: **Superseded by the owner's decision of 2026-12-23** ([Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)): an
identity has no RSA key. It was the development agent's of 2026-12-09.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 2048, 3072 and 4096 bits, PKCS#1 v1.5 with SHA-256 (chosen) | sigstore's registry of default algorithms | Every RSA key sigstore's default verifier takes, and nothing it refuses | — |
| (b) Any size of at least 2048 bits | | A CA's 8192-bit key fits | sigstore's default verifier has no entry for it: a bundle Quader made would not verify |
| (c) 3072 and 4096 bits only | | A stronger floor | A CA's common 2048-bit profile signs nothing |

**Choice:** (a). RSA-PSS is not made: the default verifier pairs an RSA key with PKCS#1 v1.5. **Applied in the spec:** R-SIG-045.

### Q-SIG-427 · A key of another type is refused with the list of the accepted ones

Status: **Decided by the development agent** on 2026-12-09, with Q-SIG-53; it stands until the owner objects. **Amended on 2026-12-25**
(package SRL-SIGNKEY-1, SR-145): the sentence, and a PKCS#1 block.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The check `key_type` of R-SIG-045 names the type it got and the accepted ones: "the key is ECDSA on P-521; an identity's key is ECDSA P-256 or P-384" (chosen) | One check for the import, the uploaded certificate and the files of the Helm values | Whoever reads it knows what to ask the CA for | A longer line |
| (b) The type alone | | Short | The reader has to look up what would pass |

**Choice:** (a). The admin page's refusal says the same in its words (`signing.check.key_type`). The refusal of an RSA key goes on: "and only
this key: the CA that issues its certificate may have an RSA key", because "no RSA" alone reads as if the CA had to change. A PEM block `RSA
PRIVATE KEY` (PKCS#1) holds an RSA key by its form: it is refused as `key_type` without being parsed, and before its legacy encryption is
looked at, so nobody converts a key that is refused afterwards. A code of its own for RSA would be a second code for one rule. **Applied in the spec:** R-SIG-045, R-SIG-047.

### Q-SIG-428 · The chart's certificate asks for the key type of its values, ECDSA 256 by default

Status: **Superseded by the owner's decision of 2026-12-23** ([Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)); what the
values offer now is [Q-SIG-2202](#q-sig-2202--an-rsa-key-from-the-helm-values-the-charts-member-fails-the-render-a-secrets-key-is-refused-by-the-worker). It was the
development agent's of 2026-12-09 and amended [ha-and-helm.md](ha-and-helm.md) Q-HA-385.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signing.identity.certManager.privateKey.algorithm` (ECDSA or RSA) and `.size` (256 or 384; 2048, 3072 or 4096), ECDSA 256 by default; the values' schema refuses another pair (chosen) | | An issuer whose CA signs RSA only issues through the chart; the default signs npm | Two values more, in the details of the block |
| (b) Fixed ECDSA 256, as Q-HA-385 had it | | Nothing to set | Such an issuer leaves only an existing Secret made by hand |
| (c) cert-manager's whole `privateKey` block passed through | | Every option of cert-manager | Ed25519 and other sizes that R-SIG-045 refuses, found only when the worker reads the files |

**Choice:** (a). cert-manager writes an RSA key in PKCS#1, which the key file takes (R-SIG-046). `rotationPolicy` stays `Always`.
**Applied in the spec:** [ha-and-helm.md](ha-and-helm.md) R-HA-071, Q-HA-385.

### Q-SIG-2201 · A stored identity with an RSA key is not carried over

Status: **Decided by the development agent on 2026-12-25** (package SRL-SIGNKEY-1, SR-145) — selected from the options below; it stands until
the owner objects.

Context: between 2026-12-09 and 2026-12-23 an identity could have an RSA key ([Q-SIG-53](#q-sig-53--the-signing-key-is-ecdsa-p-256-or-p-384-npm-signs-with-p-256-only)).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Nothing is built for such a row; the existing rules decide (chosen) | The key no longer opens, so the identity signs nothing | No code and no migration for data only an older version wrote; every effect is one an existing block defines | The row stays current while it signs nothing, its **Key** fact is empty |
| (b) A migration retires it | A clean state at once | | A migration of stored data, matched by bytes of a DER in SQL; receipts vanish until a new identity is installed |
| (c) The page shows it as unusable | The screen says why nothing is signed | | A state that exists for old rows only |

**Choice:** (a). An uploaded identity stays listed and current; the job `signing` fails its run with the sentence of Q-SIG-427, its work waits,
and the alert `QuaderSigningIdentityNotLoaded` fires. **Replace** installs a new key as always. One of the Helm values is refused with the
same sentence on the page until the Secret holds an ECDSA pair. A pending key answers 422 when its certificate is uploaded; **Discard** it.
What the identity signed before stays served while it is current or previous: an RSA signature is refused by policy here, not broken. The
next current identity's discovery makes the signatures again, and **Retire** withdraws the old ones at once. **Applied in the spec:**
R-SIG-045; [artifact-signatures.md](../security/artifact-signatures.md).

### Q-SIG-2202 · An RSA key from the Helm values: the chart's member fails the render, a Secret's key is refused by the worker

Status: **Decided by the development agent on 2026-12-25** (package SRL-SIGNKEY-1, SR-145, SR-146) — selected from the options below; it stands
until the owner objects. It replaces [Q-SIG-428](#q-sig-428--the-charts-certificate-asks-for-the-key-type-of-its-values-ecdsa-256-by-default).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `signing.identity.certManager.privateKey` has the one member `size`, 256 (the value) or 384; the key inside a Secret is refused by the worker's look at the files (chosen) | The values' schema refuses `algorithm` and any other size before anything is installed | Each input is refused at the earliest point that can see it, with means that exist; the shape of `tls.certManager.privateKey` (Q-HA-347) | With an existing Secret the operator learns it after the rollout, on the admin page or from the alert |
| (b) `algorithm` kept with the one value ECDSA | Values that say ECDSA keep rendering | | A setting with one legal value |
| (c) ECDSA 256 fixed, no member | Nothing to set | | P-384 gone from the chart although the identity takes it |
| (d) The worker does not start with an RSA key file | The rollout stops | | A signing key would stop scans, cleanups and every other job; a Secret swapped later would crash running workers |

**Choice:** (a). `rotationPolicy` stays `Always`. **Applied in the spec:** R-SIG-045, R-SIG-046; [ha-and-helm.md](ha-and-helm.md) R-HA-071,
Q-HA-385.

### Q-SIG-2240 · Who is shown who uploaded a file

Status: **Decided by the owner on 2026-12-23: "Option b".** It narrows Q-SIG-11 and Q-SIG-12.

Context: a file's description (`created.by`, `modified.by`), the origin in the signatures answers, a Maven snapshot's earlier builds, the
earlier images of an OCI tag, an Ansible import task and Quader's signed receipt named the account that uploaded, for a CI job with its
project path, branch, commit, workflow and login, to whoever may read the file, an anonymous visitor of a public repository included.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every reader of the file, as before | Nothing changes; the documentation says it plainly | No work; a customer who verifies a receipt reads which pipeline built the artifact | Account names and pipeline paths go to anonymous visitors of a public repository, while a Bastion's pages already leave them out |
| (b) Only people of the company (chosen) | Signed-in internal users, service accounts and private CI see "Uploaded by …"; anonymous visitors, external users, public CI and requests through a Bastion see "Uploaded" and the time. The receipt says for every reader only that it was an upload, by which kind of account, and when: one signed document cannot differ per reader | What a Bastion's pages do already. A publisher who wants to show provenance to the outside signs in CI | Changes what the signed receipt states and so narrows Q-SIG-11 and Q-SIG-12 |
| (c) Hide on the pages and in the API, leave the receipt | Outside callers lose the names on the pages and in the API | Cheapest | Whoever fetches the receipt still reads the names |

**Choice:** (b). npm's publisher is one fact in five places of its own
([Q-NPM-1830](formats/npm.md#q-npm-1830--who-published-a-local-version-is-shown-only-to-people-of-the-company)). **Applied in the spec:** R-SIG-010, R-SIG-035, R-SIG-051, R-SIG-055; [storage.md](storage.md) R-STOR-007, R-STOR-016; [api-and-ui.md](api-and-ui.md)
R-API-058; [bastion.md](bastion.md) R-BAS-106; [formats/maven.md](formats/maven.md) R-MVN-009; [formats/oci.md](formats/oci.md) R-OCI-058;
[formats/ansible.md](formats/ansible.md) R-ANS-009; [formats/npm.md](formats/npm.md) R-NPM-010.

### Q-SIG-2241 · A service account counts as a person of the company

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Yes, as every internal subject (chosen) | A technical token of the instance, a project or a repository reads the names | The option's own words name service accounts; `Subject.Internal()` counts it already (R-AUTHZ-030) | A technical token reads the names of every repository it can read (the known breadth of H-1052) |
| (b) Only users | | Tighter | Against the words of the option the owner chose, and a second audience rule |

**Choice:** (a). **Applied in the spec:** R-SIG-010.

### Q-SIG-2242 · Private CI is what `Subject.Internal()` calls internal

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The CI rule of `Subject.Internal()` (chosen) | A token of an issuer that is not public, whose mapping was written by an internal user and is unbound or bound to an active internal user (Q-AUTHZ-268, Q-AUTHZ-423) | The one existing rule | A job on a private issuer that an external user started is outside, which the short word "private CI" does not say |
| (b) The issuer's public flag alone | | Easy to explain | A second rule beside the one the visibility levels use; it would name people to a job an external user started |

**Choice:** (a). **Applied in the spec:** R-SIG-010.

### Q-SIG-2243 · The audience test is `edge.InternalCaller`

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `edge.InternalCaller`, called by the management API's `internalCaller` (chosen) | One body: an internal subject at the main installation's own door | Reachable from the deploy answers (`internal/api/rawfiles`); every caller keeps the name it uses | One function moves |
| (b) The two lines copied into `rawfiles` | | No move | A second rule that can drift |
| (c) A method of `authz.Subject` that reads `Subject.Bastion` | | Reachable from format code too | That field and the recognition in the context differ in two cases, so it would change what Q-MAL-131 built |

**Choice:** (a). **Applied in the spec:** R-SIG-010. Code: [subject.go](../../internal/api/edge/subject.go).

### Q-SIG-2244 · A request through a Bastion never reads who uploaded

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Never a name (chosen) | A recognised forward is an outside caller, whoever signed in at the Bastion | The owner's rule that a Bastion reveals nothing internal, and the words of his option | An internal user who signs in at a Bastion reads less than at the main installation |
| (b) Names to an internal user also through a Bastion | | The same person reads the same everywhere | Against both |

**Choice:** (a). **Applied in the spec:** R-SIG-010; [bastion.md](bastion.md) R-BAS-106.

### Q-SIG-2245 · A withheld member is null, not absent

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Null and required, for `upstreamUrl` of the same object too (chosen) | `SignatureOrigin` always has `principalKind`, `principalName`, `ci` and `upstreamUrl` | One reading for a client: null means none or not shown; `Stamp.by` is that already | More required members |
| (b) Absent | | No change of the schema | A second convention beside `Stamp.by` |

**Choice:** (a). In a version's format metadata a replaced member keeps the metadata's own convention: what does not apply is absent.
**Applied in the spec:** R-SIG-010.

### Q-SIG-2246 · The receipt states the kind of account as `origin.principalKind`

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `principalKind` with `user`, `service_account`, `ci`, `anonymous`, absent where no kind was recorded (chosen) | The emergency administrator is written as `user` | The word of the API's member; a closed set a verifier's policy can test | The object `principal` goes, a change of shape |
| (b) `principal` kept with `kind` alone | | Smallest change | An object named for an identity that holds none |
| (c) The recorded kind as it is | | No mapping | Publishes that the emergency administrator uploaded, a fact about how the installation is run |

**Choice:** (a). A receipt is signed, so it states no kind that nobody recorded: a file copied between local repositories has none, and
`anonymous` would be false for it. **Applied in the spec:** R-SIG-051, R-SIG-055.

### Q-SIG-2247 · The predicate stays receipt v1

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `receipt-attestation-v1` changes in place (chosen) | R-SIG-051's rule of versions counts from the first stable release | No installation is in use and nothing was released as stable; a second version would be a switch only older receipts need | A field went without a new version |
| (b) `v2` | | R-SIG-051's rule as it was written | The verify command, the referrer's annotation and the stored rows change for nobody's benefit |

**Choice:** (a). **Applied in the spec:** R-SIG-051.

### Q-SIG-2248 · A receipt signed before keeps what it states

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Left as it is (chosen) | It is made again when its malware state, the signing identity or the item changes (R-SIG-053); the decoded member of the API names nobody even for an old receipt | No migration of stored data | The bytes of an old receipt still state the name and the claims until then |
| (b) Sign all again by discovery | | No old receipt stays | A column and a discovery rule only old data needs |
| (c) Stop serving old receipts | | No name leaves | The job cannot tell an old receipt without the same column |

**Choice:** (a). An operator who wants none left installs a new signing identity, which makes every receipt again. **Applied in the spec:**
R-SIG-051.

### Q-SIG-2249 · The page of an outside caller says "Uploaded", without the kind of account

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `principalKind` is null in the origin of the signatures answers (chosen) | The line reads "Uploaded" and the time | The words of the option the owner chose | The receipt's details on the same page say the kind |
| (b) The kind, as the receipt states it | | One statement on the page | More than his option, also in an installation that signs no receipts |

**Choice:** (a). **Applied in the spec:** R-SIG-035.

### Q-SIG-2250 · The answer of a deploy follows the rule of the description

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The same rule as the description (chosen) | An internal deployer reads `by`; an external one reads null, also for its own upload | One document, one rule | An external deployer is not told its own name |
| (b) Always null | | No audience test in `rawfiles` | One caller would read two descriptions of one file |
| (c) Always named | | A deployer knows who it is | An overwrite by an external user would answer the first uploader's name in `created.by` |

**Choice:** (a). **Applied in the spec:** [storage.md](storage.md) R-STOR-007.

### Q-SIG-2251 · A format gives a member that names who uploaded a second time, without the name

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

Context: two formats name accounts of this installation in a version's metadata: Maven, who deployed each earlier build of a snapshot
(`earlierBuilds[].uploader`), and OCI, whose push replaced each earlier image of a tag (`earlier[].replacedBy`). npm joined with the
`publisher` of a local version (SRL-ORIGIN-2), whose form without the name is no member at all: a nil value leaves it out.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `ViewData.OutsideMetadata`: the member as an outside caller reads it; the view service picks (chosen) | The adapters know no caller; the zero value of a scope is the outside caller, so a scope built elsewhere names nobody | Typed, a few lines, beside the wiki's and the content's members (R-API-058) | A third class of members to know |
| (b) Tell the format's adapter who asks | | No second copy of the member | The audience enters every format's view code |
| (c) Drop the names for everyone | | Simplest | Internal users lose "Deployed by" and "Replaced by", which the owner's option keeps for them |

**Choice:** (a). **Applied in the spec:** R-API-058; R-MVN-009; R-OCI-058; [formats/npm.md](formats/npm.md) R-NPM-010.

### Q-SIG-2252 · `createdBy` of an Ansible import task is null for an outside caller

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Null unless the caller is internal (chosen) | | The same fact under the same rule | An id names nobody by itself |
| (b) Remove the member | | No screen reads it | A script of the company loses who published |
| (c) Leave it | | No work | The id links every upload of one account for an outside reader |

**Choice:** (a). **Applied in the spec:** [formats/ansible.md](formats/ansible.md) R-ANS-009.

### Q-SIG-2253 · What a publisher signed, what an upstream states and a package's own name stay for every reader

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) They stay (chosen) | A signature's certificate identity, PyPI's `publisher` statement (the signed certificate names the same), VSX's `publishedBy`, a package's `authors`, a Hugging Face model named `<account>/<name>` | This rule withholds what Quader recorded about its own accounts, not what a publisher published or how a package is called | A provenance signature's identity can name a pipeline path, also in the receipt's list of signatures; a model created without an organization names its creator's account |
| (b) Withhold those too | | No pipeline path and no account name anywhere | A reader could no longer verify a publisher's signature; a model could not be fetched by its name |

**Choice:** (a). **Applied in the spec:** R-SIG-010, R-SIG-035.

### Q-SIG-2254 · The Bastion's strip stays as a second hold

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-1, SR-226) — selected from the options below; it stands until
the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) It nulls the three members of every `origin` and deletes `uploader` (chosen) | The main installation's anonymous answer names nobody already | A later member of the same name cannot reach a Bastion; null keeps the shape of the main installation's document | Two places know the members; a decoded receipt's kind is nulled too, so its details at a Bastion read "Uploaded" while its bytes state the kind |
| (b) No rule for the origin in the strip | | Less code | The strip is the Bastion's own guarantee (R-BAS-106) |

**Choice:** (a). OCI's `replacedBy` is no member of the strip: the word also names a package's successor (pub), and the anonymous answer
leaves it out at its source. **Applied in the spec:** [bastion.md](bastion.md) R-BAS-106.

### Q-SIG-3440 · A weak key is called weak in every trust anchor, and a weak signature's words name no algorithm

Status: **Decided by the development agent on 2026-12-25** (package SRF-WEAKKEYKINDS-1) — selected from the options below; it stands until
the owner objects.

Context: an RSA key below 2048 bits answered `public_key` or `certificate` in a CA certificate, a PEM public key and an apk remote's
`apk.upstreamKeys`, so the form asked for a key in PEM form, which it had been given; an OpenPGP key answered `weak_key`
([Q-DEB-1320](formats/debian.md#q-deb-1320--a-signature-of-a-configured-key-too-weak-to-trust-says-so-by-the-keys-name)). And the sentence of
`weak_algorithm` named SHA-1 and RSA, while a DSA signature and an MD5 hash have the same reason.

| Option, at a save | For | Against |
|---|---|---|
| (a) `weak_key` for an RSA key below the minimum; a kind or a curve Quader does not take keeps the field's reason (chosen) | One word for one rule; no bound changes | A P-224 key is still said by its kind |
| (b) `weak_key` for a curve Quader does not take too | One reason for every refused key | A curve is not weak because Quader does not read it |

| Option, the words of `weak_algorithm` | For | Against |
|---|---|---|
| (a) "a key or a hash algorithm that is too weak to trust" (chosen) | True of every case and of the next one; **Algorithm** in the technical details names what this signature uses | The sentence alone does not name the cause |
| (b) The full list | The cause in the sentence | Ages with the rule, and does not say which of them it is |

**Choice:** (a) of both. A key above the largest size an apk remote takes keeps `public_key`: it is not weak. **Applied in the spec:**
R-SIG-003, R-SIG-015, R-SIG-035, [formats/alpine.md](formats/alpine.md) R-APK-016.

### Q-SIG-8370 · Every answer with the badge's state says why it is untrusted

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: only a version's tab **Signatures** could say that a signature had expired or its signer was blocked, from data only the tab
reads. The head of the same page, the lists, a status badge and a Bastion said "signer not trusted" of a signer an anchor knows, and an
API client could not tell the cases apart.

| Option | For | Against |
|---|---|---|
| (a) The web reads the signatures' report wherever a badge is `untrusted` | No change of the API | A request per row of a list; a status badge, a Bastion and an API client still cannot say it |
| (b) `expired` and `blocked` become states of the badge | One member | Six states for the owner's four (Q-SIG-16); every reader that switches on the state gets two cases that look and rank as `untrusted` |
| (c) A boolean `expired` | Smallest | A block needs a second one, and two can contradict each other |
| (d) A member `untrustedReason` beside `untrusted` alone: `signer_unknown`, `signer_blocked`, `expired` (chosen) | The state is the pill, the member its note; one rule in one function for the API, the web, the status badge and a Bastion | One member more in four schemas |

**Choice:** (d). Of several signatures one whose signer nobody knows keeps "signer not trusted", because that is the one a person can act
on: a project's Owner can add an anchor. A block, which only an administrator lifts, reads "signer blocked"; the details already named it
to the same reader. The web derives nothing: its badge takes the reason as a required input, so a place that forgets it does not compile.
An end date passes without a write, so a kept status badge and a Bastion's catalogue say it from their next hourly run.
**Applied in the spec:** R-SIG-008, R-SIG-009, R-SIG-020, R-SIG-034, R-SIG-035, R-SIG-079; amends Q-SIG-24. Code:
[badge.go](../../internal/signatures/badge.go) `Badge`, [state.go](../../internal/statusbadge/state.go) `Signature`,
[signature-words.ts](../../web/src/app/views/signatures/signature-words.ts) `signatureBadge`.

### Q-SIG-8420 · An anchor's change is journaled unless it only adds, and the replay cuts the anchor

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: an anchor's material is a set of independent pieces under restrictions, and an anchor that is off brings all of it back when it is
switched on. The journal has to carry every tightening, and the replay may add nothing.

**1. What is journaled.**

| Option | For | Against |
|---|---|---|
| (a) Every change of the switch or the material; the replay decides | No rule at the writer | The replay may do nothing with an addition, so those entries only print a line |
| (b) Every change that does more than add, on or off, judged by the comparison the replay runs (chosen) | After a replay no anchor stores more than the journal's end; writer and replay cannot disagree | More entries; an anchor's changes are an administrator's few acts |
| (c) Only a switch-off and a removed fingerprint | Fewest entries | A restriction, an expiry or a removal while the anchor is off is undone by a restore without a word |

**2. What an applied entry writes.**

| Option | For | Against |
|---|---|---|
| (a) The state after the change, whole | Simple | It can hold pieces and looser restrictions the restored anchor does not |
| (b) The cut: the anchor's own pieces that the journaled state holds too, under the restrictions of both (chosen) | Built from the anchor's own pieces, it adds nothing; it also holds where the restored database lacks an addition | An anchor can stay on with fewer pieces |
| (c) The state after the change where it is within the stored one, else suspend | No new material | Suspends whenever something was added in between; until an administrator compared the anchor, a gate refuses what it alone verifies |

**3. The comparison, and what the entry holds.**

| Option | For | Against |
|---|---|---|
| (a) A comparator of fingerprints for the update rule of R-HA-054, with checks before and after it | The shared rule stays in the path | Several comparisons that have to agree |
| (b) One comparator of every member for that rule | One comparison | The rule writes the state after the change or suspends, which is 2 (a) or (c) |
| (c) The cut alone: "within" is a cut that takes nothing away, the handler returns the rule's outcomes, the entry holds the state after the change (chosen) | One function in both directions; an entry holds one material, not two | The anchor is the one update handler beside the shared rule |

**Choice:** 1 (b), 2 (b), 3 (c). The two sides are compared as they are written: another spelling of a pattern counts as another pattern, and
fails closed. An OpenPGP certificate is compared by all it holds, so `openpgp.ArmorCertificates` writes one certificate always as the same
bytes. Material whose entry would not fit is refused when it is saved (R-SIG-015). What stays with a suspended anchor is
[H-5214](../security/artifact-signatures.md#h-5214--a-trust-anchor-the-replay-suspended-still-stores-what-it-held-at-the-restore-point).

**Rationale:** a restore and a journal together can always say which independent pieces both hold, and asking the same function at the writer
makes "what narrows" a consequence instead of a second definition. The development agent would revisit this if an anchor's material stopped
being a set of independent pieces.

**Applied in the spec:** R-SIG-015, R-SIG-039, R-SIG-041, R-SIG-066; R-HA-054 ([ha-and-helm.md](ha-and-helm.md)). Code:
[journal_anchor.go](../../internal/signatures/store/journal_anchor.go), [journal_replay.go](../../internal/signatures/store/journal_replay.go).

### Q-SIG-8430 · After a restore a public root that a later refresh narrowed is out of use until a refresh succeeds

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the public Sigstore root and npm's keys are data, so a restore brings the backup's back. A refresh that took an entry from them
after the backup is a narrowing of trust as an anchor's is (Q-SIG-42), and the replay may add nothing.

| Option | For | Against |
|---|---|---|
| (a) Journal the refresh that takes something away, by version and digest; the replay holds the narrowed document out of use until a refresh succeeds or a release ships that state (chosen) | Costs nothing where nothing was taken away: a restore of a recent backup and an installation without internet see no difference; the refresh is queued with the hold | While the hold lasts, what needs the root reads as not trusted |
| (b) Journal the removed entries and cut them out of the restored document | What the cut leaves stays trusted | A document no authority signed, which cannot stand beside the metadata it is verified through; it needs a store and a comparison per document format of its own |
| (c) Every restore holds both documents until a refresh succeeds | No journal entry | Every restore pays, also where nothing changed; an installation without internet needs an administrator's word each time |
| (d) The trust roots are not restored | No journal entry | The release's snapshot is older than what the backup held, and the kept versions of Q-SIG-2200 are gone too |

**Choice:** (a). There is no switch that ends a hold: it would add trust.
What ends it is a refresh, also from a mirror (`signatures.trust_root.url`), or a release; a restore with
`--skip-revocation-journal` sets none ([H-1170](../security/artifact-signatures.md#h-1170--without-internet-the-public-sigstore-root-is-the-releases-snapshot)).
Which refresh and which release end it is [Q-SIG-45710](#q-sig-45710--a-refresh-ends-a-restores-hold-only-where-it-reaches-the-held-version).

**Rationale:** it is the rule of Q-SIG-8420 for a document Quader does not write itself: what cannot be compared piece by piece is put out of
use, and here the renewal is a request Quader can make alone. The development agent would revisit this if installations restored often
without reaching an update repository.

The feed of the Bastions reads the event too: a refresh that took something away is a narrowing of the gates (Q-SIG-94).

**Applied in the spec:** R-SIG-017, R-SIG-034, R-SIG-036, R-SIG-039, R-SIG-041, R-SIG-075, R-SIG-081, R-SIG-084; R-BAS-015 ([bastion.md](bastion.md)); R-HA-054 ([ha-and-helm.md](ha-and-helm.md)),
R-BAK-024 ([backup-and-restore.md](backup-and-restore.md)). Code: [roots_hold.go](../../internal/signatures/store/roots_hold.go),
[roots.go](../../internal/signatures/store/roots.go), [journal_replay.go](../../internal/signatures/store/journal_replay.go).

### Q-SIG-45710 · A refresh ends a restore's hold only where it reaches the held version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: after a restore the versions Quader compares a refresh with are the backup's (Q-SIG-2200), which lie below the one a document is
held for (Q-SIG-8430). The numbers of the snapshot order only while its keys stay (Q-SIG-4040).

| Question | Option | Verdict |
|---|---|---|
| A hold whose refresh let nothing go | The held version is a third floor of the snapshot's version (chosen) | One comparison in the rule that exists; a refresh below it fails as a step back does, changes nothing and says so |
| | The refresh stores the older state and the documents stay held | Two states to explain, and the older one would count as confirmed |
| A hold whose refresh let the kept snapshot go | A refresh ends it when it lets the restored snapshot go and reaches the held version (chosen) | Shows that its source is past the change of keys |
| | Only a release built later ends it | An installation without the root until the next release, although each refresh brings the current state |
| | Any refresh ends it | Does not say on which side of the change of keys its source is |
| That hold, and a release built before that lets the restored snapshot go itself | It clears the let-go and leaves the held versions (chosen) | Every later refresh is past the change of keys, so its number says what it reached |
| | Only a release built later ends the hold | No refresh could end it any more, though each brings the held state or a later one |
| Which let-go counts | The snapshot's alone, whatever its number (chosen) | Its number is the one compared; the root names its keys |
| | Any role's | A new key of npm's role or of the targets says nothing about the snapshot's |
| Two held documents | Together, at the higher of the two versions (chosen) | One snapshot's version covers both |
| | Each at its own | A refresh between the two would bring one back from a state the repository has left |

**Rationale:** a hold exists because a later state took something away, so what ends it has to be that state or one after it. A mirror that
lags does not bring the root back into use after a restore; **Last failure** says why.

**Applied in the spec:** R-SIG-017, R-SIG-039, R-SIG-041. Code: [roots_hold.go](../../internal/signatures/store/roots_hold.go) `reachedBy`,
`afterRelease`, `entryOf`; [roots.go](../../internal/signatures/store/roots.go), [rollback.go](../../internal/signatures/shipped/rollback.go).

### Q-SIG-45720 · A replay knows by the root's number whether a change of keys is behind it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the snapshot's numbers do not order across a change of its keys (Q-SIG-4040). A database can have passed the change an entry
journaled: by a release that knew the newer keys, or by refreshes of its own where the replay runs later. The TUF root names the snapshot's
keys, and the number of a root always rises.

| How the replay knows that a database has passed the change | For | Against |
|---|---|---|
| (a) The snapshot in use verifies under a root at least as new as the entry's (chosen) | Asks what the hold is about: that snapshot is signed by keys of after the change | One member more in the entry |
| (b) The root's number alone | Shorter | A newer root can be known while an older snapshot is in use |
| (c) Only a release built later ends such a hold | Nothing to build | No act of an operator ends it |

**Choice:** (a). Then the entry's number decides: reached is `already in effect`, else the document is held for the version, without
`roots_let_go_at`. A hold an earlier entry set takes the number of the entry of the change, because the numbers start again there. An entry
of a change of keys the database has not passed is remembered also where it changed neither document, so that no later entry is compared by
its number. The hold gets no column. **Applied in the spec:** R-SIG-039, R-SIG-041. Code:
[roots_hold.go](../../internal/signatures/store/roots_hold.go) `decideRoots`, `passed`;
[rollback.go](../../internal/signatures/shipped/rollback.go) `SnapshotRoot`.

### Q-SIG-8750 · A Sigstore signature is verified with the hash its signer used

Status: **Decided by the development agent on 2026-12-25** (package SRF-SIGSTOREP384-1) — selected from the options below; it stands until
the owner objects. Amended by [Q-SIG-14380](#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known):
RSA keys of every size within R-SIG-013, and Ed25519 keys added later.

Context: the integrity check of the Sigstore family used sigstore-go's default verifier, which pairs each curve with one hash. Signers use
P-384 and P-521 with the curve's hash and with SHA-256, so a genuine signature read `invalid`, while the trust step verified the same one
where no hint named its key.

| Option | For | Against |
|---|---|---|
| (a) The hash that belongs to the curve | Small | A signature over SHA-256 stays `invalid` |
| (b) `unsupported` for the large curves | No false mismatch | None of them verifies, Quader's own P-384 attestations need an exception |
| (c) sigstore-go's compatibility verifier in the check too | No code of Quader's | Its rule changes with the library; RSA and a subject named by SHA-384 stay out |
| (d) A verifier of Quader's own: the named hash, else the hashes a key is used with (chosen) | Every form verifies; one rule for the check and for a key added later | Code to keep |

**Choice:** (d).

| Key | A message signature (the bundle names the hash) | An envelope, cosign's older layout (no hash is named) |
|---|---|---|
| ECDSA P-256 | SHA-256, SHA-384 or SHA-512, the named one alone | SHA-256 |
| ECDSA P-384 | the same | SHA-384, then SHA-256 |
| ECDSA P-521 | the same | SHA-512, then SHA-256 |
| RSA of 2048, 3072 or 4096 bits, PKCS #1 v1.5 | the same | SHA-256 |
| Ed25519 | SHA-512, pre-hashed | the bytes themselves |

The evidence and the signer name the hash that verified, and a bundle converted from cosign's older layout names the payload's digest by
it, so its log entry and the trust step read the same. A `no_key` signature that names no hash keeps the SHA-384 and SHA-512 of what it
signs beside the SHA-256 (`KeyEvidence.Digests`): a key added later is tried with its curve's hash, then with SHA-256. An Ed25519 key
added later verifies none of these: it signs the bytes, and the evidence keeps their digests. sigstore-go keeps the parsing, the log
entries, the timestamps and the judgement of a Sigstore identity, which knows a certificate's signature over its curve's hash or SHA-256
only. **Applied in the spec:** R-SIG-006. Code:
[verifier.go](../../internal/signatures/scheme/sigstore/verifier.go), `SigningHashes` of
[certs.go](../../internal/signatures/scheme/rawkey/pki/certs.go), `keyVerifies` of [trust.go](../../internal/signatures/trust/trust.go).

### Q-SIG-8751 · A key Quader does not read is named, not called weak

Status: **Decided by the development agent on 2026-12-25** (package SRF-SIGSTOREP384-1) — selected from the options below; it stands until
the owner objects. Amended by [Q-SIG-14380](#q-sig-14380--a-key-gives-a-sigstore-signature-one-answer-wherever-it-is-known):
the Sigstore family refuses no RSA key for its size within R-SIG-013.

Context: every scheme answered `weak_algorithm` for a curve other than P-256, P-384 and P-521 and for any kind of key it does not know,
although such a key need not be weak; the Sigstore family answered `signature_mismatch` for a key its library does not load.

| Option | For | Against |
|---|---|---|
| (a) `version_unsupported`, the detail naming the curve or the kind (chosen) | The reason of an unknown signature algorithm already; the detail is what a person reads | "Version" is a loose word for a key |
| (b) A reason `key_unsupported` | The exact word | A contract change and a screen for keys hardly anybody signs with; the cases that share the looseness would have to move too |
| (c) Keep `weak_algorithm` | No work | A sound key is called weak |

**Choice:** (a). `weak_algorithm` stays for an RSA key below the minimum and for DSA. In the Sigstore family the leaf's key or the key a
hint names is judged before the signature, an RSA key of another size than 2048, 3072 and 4096 bits included; a key no hint names is
passed over. A certificate whose curve Go's parser does not know stays `malformed`. **Applied in the spec:** R-SIG-003, R-SIG-006. Code:
`KeyRefusal` of [certs.go](../../internal/signatures/scheme/rawkey/pki/certs.go).

### Q-SIG-14380 · A key gives a Sigstore signature one answer wherever it is known

Status: **Decided by the development agent on 2026-12-26** (package SRF-RSASIZES-1) — selected from the options below; it stands until the
owner objects.

Context: a key is known to the check, or added later to the installation or to a project. The check and the trust step held a Sigstore
signature to different rules for RSA keys of an unusual size and for Ed25519 keys. This amends Q-SIG-8750 (the sizes of its RSA row, and
what an Ed25519 key added later verifies) and Q-SIG-8751 (its clause on RSA sizes).

| Option, RSA keys | For | Against |
|---|---|---|
| (a) Every size within R-SIG-013 verifies, as in every other scheme (chosen) | A special case goes; a sound key verifies | A certificate on such a key is `valid`, and a Sigstore identity anchor does not know it |
| (b) The trust step refuses the unusual sizes too | Q-SIG-8751 stays as written | Refuses keys nothing is wrong with |
| (c) As (b), and the trust step writes `unsupported` | One answer | A third verdict of the trust step, to refuse sound keys |

| Option, what an Ed25519 key signed | For | Against |
|---|---|---|
| (a) From the evidence: the envelope of the kept bundle; the payload of cosign's older layout, kept beside the signature (chosen) | The trust step still reads no content and no blob; holds for a project's key too | The evidence of such a signature of the older layout grows by its payload, within the object's bound |
| (b) The trust step reads the signature's object again | No new member | A blob reader and its failures in a step built without them |
| (c) An added Ed25519 key makes the `no_key` signatures due for a new check | Uses the check as it is | A project's key never acts in the check |
| (d) Say that such a key verifies at the check alone | Tiny | Genuine attestations stay untrusted, and a gate refuses them |

| Option, the line a library writes to standard error (R-OPS-009) | For | Against |
|---|---|---|
| (a) Document it (chosen) | No risk | The line still stands in the container's log |
| (b) Verify with the library's single steps and Quader's own order | The line goes | A second copy of a security-critical order, to keep in step with every release |
| (c) Read the process's standard error through a pipe and log each line | Holds for every dependency | Can lose a dependency's last words before the process ends |
| (d) A release of the library without the line | The right fix | The newest, 1.4.2, still writes it (2026-12-26) |

**Choice:** (a) of each: RSA keys of every size within the bounds, Ed25519 keys over the stored bytes, the library's line documented. The
trust step asks a key as the check does:

| A key of an anchor | Its answer | What follows for a `no_key` signature |
|---|---|---|
| outside the bounds of R-SIG-013 | not asked | nothing |
| that verifies what was signed | verifies | `valid` |
| that does not, and that the signature's hint names | refutes | `invalid`, `signature_mismatch` |
| that does not, and that no hint names | — | nothing |
| of Ed25519, where the evidence holds neither the bytes nor their SHA-512 | cannot be asked | nothing |

A hint names a key by the base64 or the hex of its SHA-256, or by its keyid, in both steps. **Limit:** a Sigstore identity anchor knows a
certificate on an RSA key of 2048, 3072 or 4096 bits only, as its library judges it
([H-5121](../security/artifact-signatures.md#h-5121--a-sigstore-identity-anchor-knows-an-rsa-certificate-of-the-three-usual-sizes-only)); a
CA anchor knows one of any size. **Applied in the spec:** R-SIG-006, R-SIG-008, R-SIG-012,
[R-OPS-009](operations-and-observability.md#r-ops-009--log-stream-and-record-format). Code: `HintNames` of
[read.go](../../internal/signatures/scheme/sigstore/read.go), `SignedBytes` of
[judge.go](../../internal/signatures/scheme/sigstore/judge.go), `answerOf` of [trust.go](../../internal/signatures/trust/trust.go).

### Q-SIG-20770 · Every role that holds the gate binds the classification to the format host it builds

Status: **Decided by the development agent on 2026-12-27** (package SRF-GATECLASSIFYAPI-1) — selected from the options below; it stands
until the owner objects.

Context: every role builds the gate, and a gate without a classification judges every stored file as an artifact. The binding was written
where the format host of the client path is built, later also for the worker's; the role `api`, whose host is the area `management-host`,
had none. Its preview and the member `refused` counted signature files, attachments, layers and configs as unsigned artifacts, and its
content download and its copy refused them where `web` and `packages` serve them. Nothing was handed out that the gate holds back.

| Option | For | Against |
|---|---|---|
| (a) Where `api` builds its host, and a test over the roles (chosen) | One line beside the host it needs, as on the other roles; the test closes the class of the miss, a role with the gate and no binding | A third call site |
| (b) One binding in the signatures' area, resolved at the first question on every role | One place | Rewires the roles that work; a lookup on the gate's path where a direct reference exists |
| (c) A gate without a classification answers with an error | Loud | Turns a wrong figure into a broken page; the binding is still needed |

**Choice:** (a). The host of `api` has all a classification reads: the item store and the formats' data ports. **Applied in the spec:**
R-SIG-063; [architecture.md](architecture.md) R-ARCH-001's table. Code:
[wire_management_host.go](../../internal/app/wire_management_host.go).

### Q-SIG-28240 · A signature past the end date its signer set is judged when it is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Notation signs an optional expiry. Quader showed it and let nothing depend on it: such a signature stayed **Verified** and passed a
gate. The date passes without a write, so nothing wakes a job at that moment.

| Option | For | Against |
|---|---|---|
| (a) Every statement that reads a trust row for a verdict compares the signed date with the database's clock; the API's trust state `expired`, the badge's state and the gate's words of an untrusted signer (chosen) | Exact to the second on every replica; no row is written, no job runs; the row keeps what the anchors say | One comparison per signature read; a statement added later must call the same function |
| (b) A stored state `expired` a job writes | A read stays as it was | A gate serves until the job has run; one more job, or one more duty of the installation's one trust job |
| (c) The integrity verdict `invalid` | No new state | The bytes match, so the word is wrong; **Invalid signature** raises an alarm and an event for a planned end |
| (d) A gate reason of its own | The refusal names the cause alone | A seventh reason in the preview's counts, the metric, the audit event, the API and every client text for one scheme's option |

**Choice:** (a). The SQL function `signature_expired(signer)` is the one rule, of migration 00389. A block goes before it, because an
administrator's act says more. The gate keeps the reason `untrusted`, whose sentence names both causes. The badge says **Signed ·
expired** wherever it stands ([Q-SIG-8370](#q-sig-8370--every-answer-with-the-badges-state-says-why-it-is-untrusted)). **Applied in the spec:** R-SIG-007,
R-SIG-008, R-SIG-009, R-SIG-035, R-SIG-062, R-SIG-068. Code: [signature_gate.sql](../../internal/meta/postgres/queries/signature_gate.sql),
[views.go](../../internal/signatures/store/views.go) `trustStateOf`, [decide.go](../../internal/signatures/gate/decide.go) `judgeRow`.

### Q-SIG-28250 · An own trust root is held to the public root's timestamp authorities when it is saved

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a root that knows a timestamp authority decides its timestamps. An own root that names the public authority's certificate under a
chain of its own would turn that authority's timestamps `invalid` in every project.

| Option | For | Against |
|---|---|---|
| (a) At save, an own root whose authority knows a leaf of the public root in use must verify it as the public root does (chosen) | The mistake is named to who makes it, before anything reads `invalid`; the check itself stays as it is | A later refresh of the public root is not compared with the anchors there are |
| (b) The integrity check takes a timestamp as proven when any root verifies it | Nothing to refuse | A root that refutes a timestamp loses its say; a forged one beside a private authority of the same key would be no finding any more |
| (c) An own root's authorities judge only signatures of that root's certificates | Exact | The proof of the time is made before a certificate is judged; the whole order of the check changes |

**Choice:** (a), for every scope: a project's root cannot decide a verdict (R-SIG-016), but the same mistake there makes its own anchor
useless. **Applied in the spec:** R-SIG-015. Code:
[sigstore_authority.go](../../internal/signatures/anchors/sigstore_authority.go) `AgreesWithPublicRoot`,
[common.go](../../internal/signatures/store/common.go) `agreesWithPublicRoot`.

### Q-SIG-28260 · A project holds at most 32 trust anchors, a constant

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the trust job is one for the installation and reads every anchor of a project for each signature that reaches it. Nothing bounded
their number.

| Option | For | Against |
|---|---|---|
| (a) 32 per project, a constant, counted in the transaction that adds the anchor (chosen) | Far above what a project's signers need; an OpenPGP or a key anchor holds up to 32 keys itself; exact under parallel requests | An Owner with more signers joins their keys in one anchor |
| (b) A configuration key | An operator can raise it | A setting nobody would look for, against "simple by default" |
| (c) No bound, a faster trust job | No refusal | Only moves the number at which one Owner slows every project |

**Choice:** (a). The code is `anchor_limit_reached` (409); a key the project has already answers `anchor_exists` first. The anchors of the
installation are an administrator's and are not counted. **Applied in the spec:** R-SIG-019. Code:
[anchors.go](../../internal/signatures/store/anchors.go) `projectAnchorsFit`.

### Q-SIG-28270 · A local npm document's validator names the identities its statement read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a document renders the signatures of the listed identities (Q-SIG-159), and the package's revision follows when the job has compared
the served set (Q-SIG-160). Between the two, two renditions with different `dist.signatures` shared one `ETag`, and a client could be told
`304` for bytes it did not hold.

| Option | For | Against |
|---|---|---|
| (a) The statement returns the listed identities with the rows, and the validator and the rendition's key hold them (chosen) | Rows and set are one snapshot; two sets never share a validator, on whichever replica | A change of the identities renews the validator of every local npm document once, also of packages without a signature |
| (b) A digest of the signatures in the document | Only the packages that change | Known only after the rows are read, so a `304` would need the whole read |
| (c) The replica's snapshot of the identities alone | No column | The statement may have read another set than the snapshot holds, which is the fault itself |

**Choice:** (a). A conditional request is answered from the replica's snapshot of the identities; the answer of a read carries the set the
read saw. A virtual repository's document needs nothing: its fingerprint covers the merged bytes. **Applied in the spec:** R-SIG-048;
[formats/npm.md](formats/npm.md) R-NPM-013. Code: [npm_local.sql](../../internal/meta/postgres/queries/npm_local.sql),
[handlers_document.go](../../internal/formats/npm/handlers_document.go).

### H-1199 · A client that resolves a range picks a version the gate refuses

Component: the metadata documents under a gate (R-SIG-077, Q-SIG-89). Subject: clients of a gated npm, NuGet or Ansible repository that ask for
a range or the newest version (`npm install pkg@^1`, a floating NuGet version, `ansible-galaxy collection install ns.name`). Live wherever
a gate is on. The documents list every version, the refused ones included, so the client takes the newest that fits and fails with the
gate's `403`, also when an older signed version would fit. The text says why. What makes it real: a publisher that signs only some releases,
or a release whose signature arrives after its publish.

### H-1200 · Docker and `ansible-galaxy` fail a first pull through a gated remote when the checks outlast the wait

Component: the bounded wait (R-SIG-067, Q-SIG-85). Subject: the first pull of an image or a collection through a gated remote repository by
Docker or `ansible-galaxy`, which do not retry a `503` (the malware gate's record of their sources, Q-MAL-3). Live wherever a gate is on
a remote repository. When the fetch of the upstream's signatures and their check take longer than 25 s from the request's arrival, the pull fails with
the pending answer, which Docker shows as `503 Service Unavailable` alone
(R-SIG-068) and `ansible-galaxy` as `HTTP Error 503` (R-SIG-064), and works when it is repeated; npm, NuGet and apt retry by themselves. A
mirror pass decides ahead of demand. What makes it real: a slow or rate-limited upstream, or a backlog of the job `signature-verify`.
