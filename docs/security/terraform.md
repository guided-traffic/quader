# Terraform: modules, providers, the signing key, discovery and the download grant

Status: built for the local class's modules and providers ([R-TF-002 to R-TF-008, R-TF-010 and
R-TF-011](../spec/formats/terraform.md)), the key rotation (R-TF-021), the remote class: its providers through the network mirror
(R-TF-015, R-TF-016, R-TF-018, R-TF-019) and its modules (R-TF-017), virtual repositories (R-TF-020) and a provider's documentation
published with it (R-TF-023) or fetched by a remote (R-TF-024) and what a module documents, its README, views, inputs and outputs
(R-TF-022); the developer view is [terraform.md](../developer/terraform.md).

Perspective: what a caller can put into a local Terraform repository through the two upload routes, what stands between an uploaded
archive or provider release and the stored rows, what Quader signs and with which key, where that key lives, what a reader gets back on a
bound host and by path, what the URLs a download answer hands out give whoever holds them, and what keeps a deleted version number from
coming back. The mechanisms are the uploads ([upload.go](../../internal/formats/terraform/upload.go),
[provider_upload.go](../../internal/formats/terraform/provider_upload.go)), the archive and zip readers
([archive.go](../../internal/formats/terraform/archive.go), [provider_zip.go](../../internal/formats/terraform/provider_zip.go),
[providerdocs](../../internal/formats/terraform/providerdocs/read.go) over
[internal/formats/untrusted](../../internal/formats/untrusted)), the commit and removal hooks
([hooks.go](../../internal/formats/terraform/hooks.go)), the signature declaration
([signatures.go](../../internal/formats/terraform/signatures.go)), the data port
([internal/formatdata/terraform](../../internal/formatdata/terraform/store.go)) with its keys
([keys.go](../../internal/formatdata/terraform/keys.go)) and its reindex ([reindex.go](../../internal/formatdata/terraform/reindex.go)),
the reader of a module's `.tf` files ([hclread](../../internal/formats/terraform/hclread/hclread.go)) and the management API's read of
the keys ([terraform_keys.go](../../internal/api/v1/terraform_keys.go)).

## The boundary

```
 publisher (person, CI job): a token of the repository's endpoint
      │ PUT upload/modules/<ns>/<name>/<system>/<version>, the archive as the body
      │ PUT upload/providers/<ns>/<type>/<version>, multipart: zips, manifest, publisher's SHA256SUMS and .sig, docs.tar.gz
      ▼
 upload: name and version grammar ──▶ deploy on the stored path ──▶ spool ──▶ archive or zip reader (names only, bounded, nothing extracted)
      │   ──▶ publisher's SHA256SUMS against the uploaded files ──▶ ownership ──▶ tombstone ──▶ stored number
      │   ──▶ (provider) SHA256SUMS rendered from Quader's digests, signed with the repository's primary key (opened from the key ring)
      ▼
 commit transaction: package row lock, tombstone and number again, claim, generic version, tf_versions and tf_files, the files
      │
      ▼
 reader (Terraform, OpenTofu, curl) with a token, on a host bound to the repository or by path
      │ GET /.well-known/terraform.json, versions, download: read on the package's path
      ▼
 module: 204, X-Terraform-Get        provider: 200, download_url, shasums_url, shasums_signature_url, the signing key
      │ each URL absolute + qdr_exp, qdr_tid, qdr_sig (the token's grant; none for anonymous)
      │ GET without a credential; the grant is checked, then decided as the token's own read
      ▼
 the archive, the zip, SHA256SUMS, its signature byte for byte
      │
      ▼
 the client checks the zip against SHA256SUMS and the signature against the key of the answer, then runs the code with the
 pipeline's credentials (outside Quader)
```

## The archive

An uploaded archive is untrusted until the reader has accepted it (R-TF-004). The type comes from the first bytes, a zip archive or a
gzip-compressed tar archive; `Content-Type` is not read. The archive is read once and never extracted: the shared readers refuse symbolic
and hard links, devices, sparse files, a tar entry with two extension headers of a kind (Q-ARCH-1600) or a PAX record that readers do not read alike (Q-ARCH-48930), encrypted zip entries, compression methods other than store and deflate, a central directory two
readers read differently and a name used twice; the format refuses absolute names, `..` segments, drive letters, backslashes, NUL and
control characters, and empty or `.` segments, as go-getter would unpack the names. The bounds are the format's `untrusted.Limits`:
10,000 entries, a compression ratio of 100 (for each file of a zip, for a tar.gz as a whole), 1 GiB expanded for the whole archive, and
the read ends after 30 seconds (R-ARCH-028). A link is refused because the clients create none when they unpack an archive: the file would arrive empty, in a version
that cannot be replaced. The answer says how to pack the module instead
([Q-TF-122](../spec/formats/terraform.md#q-tf-122--an-archive-stored-as-served-may-hold-contained-links-an-upload-holds-none)).
At least one `*.tf`, `*.tf.json`, `*.tofu` or `*.tofu.json` lies at the root. A refusal is `422` `terraform_invalid_archive`
naming the rule, a bound crossed is `413`; nothing is stored. Only the bounded reader of the next section parses HCL.

**The identity is the path's.** Namespace, name, target system and version come from the upload's path and are checked against the
grammar of R-TF-003 before the body is read; the archive's content names nothing Quader reads. The `deploy` permission is
decided on the stored path before the archive or a provider's part is kept, so a caller who may not publish there costs Quader no upload
([Q-TF-160](../spec/formats/terraform.md#q-tf-160--a-publish-is-decided-before-its-body-is-kept)). The ownership of
the name and the shadowing check of a first publish are decided before the commit and again in the commit transaction
under the package row's lock. Nothing but the upload routes writes a module or a provider: a copy, a move or a raw write through
`/files/` is refused in `OnCommit`, so no stored file lacks the row that names it.

**What a reader gets.** The archive is served byte for byte with the digest stored at the commit; a read needs `read` on the module's
path, as every format's read does.

## A module's .tf files

The `.tf` files directly in a module's root and in each `modules/<name>` and `examples/<name>` are read once more, in the same pass, for
the inputs, outputs and `required_version` the version page shows and R-VULN-038 grades by (R-TF-022, Q-TF-90). The reader
([hclread](../../internal/formats/terraform/hclread/hclread.go)) is the third-party parser `github.com/hashicorp/hcl/v2` behind guards
of its own, and it evaluates nothing: no function runs, no variable is resolved, no module source is followed, a type or a default is
kept as the text the author wrote.

```mermaid
flowchart LR
  F[".tf file of a root or a view"] --> B{"64 files, 256 KiB, 4 MiB a version"}
  B -->|crossed| S["skipped with its reason"]
  B --> L{"lexed: nesting 64, unary run 64, 256 conditionals and directives"}
  L -->|crossed| S
  L --> P["hclsyntax.ParseConfig, a panic recovered"]
  P -->|error, panic| S
  P --> K["names and literal texts, each cut at its bound"]
```

A file that fails a check is skipped and named with the reason; the version is stored all the same, so the reader can never refuse a
publish or a fill. The recursive-descent parser recurses on nesting and on runs of unary operators, which the guards bound on the lexed
tokens before it runs; the fuzz target `FuzzReadHCL` holds the bounds on arbitrary bytes. The 2-second deadline of a version's read is
checked between files: a file in progress finishes, and the slowest crafted 256 KiB file measured took 0.3 s (2026-12-14, one run on an
Apple M1 Ultra), so a read ends within about 2.3 s. What is stored is text: the page shows it escaped in a table, never as HTML,
and it is wiki content (R-AUTHZ-034) like the README.

## The provider release

A provider version is published in one multipart request (R-TF-006) and is sealed by it: no later request adds a platform. The parts are
named by their file names, each checked against the release's names before its body is read; at most 64 zips, the manifest, the
publisher's `SHA256SUMS` and its signature at most 64 KiB each, and the preamble before the first part at most 64 KiB. Each zip is read
by the shared zip reader as it is spooled, within 10,000 entries, 2 GiB unpacked, a ratio of 100 per entry and 30 seconds
([Q-TF-2420](../spec/formats/terraform.md#q-tf-2420--a-providers-zip-may-hold-10000-entries)); a regular file at the root named `terraform-provider-<type>…` is required, links and nested names are
refused, and every entry is streamed through SHA-256 for the `h1:` hash and never held in memory. A publisher's `SHA256SUMS` must name
every uploaded zip with its digest and nothing else (Q-TF-28), or the request is `422` `terraform_checksums_mismatch`.

**What Quader signs.** Quader renders `SHA256SUMS` from the digests it computed itself, never from the publisher's file, and signs it with
the repository's primary key (Q-TF-8). What the client's check proves is therefore that the zips are the ones that came through this
repository, not who built them: that is H-2962 on the spec page. The publisher's `SHA256SUMS` and signature are stored below
`publisher/` and never served at the protocol's URLs (no route matches a path there); the signature layer detects that signature with
the role `publisher` (signatures.md Q-SIG-440), so a repository's signature gate judges a provider zip by it: with `onlyVerified` a zip
is served only when the publisher's signature over the `SHA256SUMS` that names it verifies against an anchor, and a module archive,
which no signature can cover, is refused.

## The provider's documentation

The optional part `…_docs.tar.gz` of a provider publish is untrusted input like the zips (R-TF-023). It is spooled under the same
preamble and part rules, then read once by the documentation reader, never extracted:

| Check | Answer |
|---|---|
| No gzip-compressed tar; a link, a device; an absolute name, a `..` segment, a backslash, NUL or a control character, an empty or `.` segment; a name deeper than 16 folders | `422` `terraform_invalid_docs`, the rule named |
| More than 64 MiB uploaded, 10,000 entries, 5,000 pages, 16 MiB in a file or 64 MiB of Markdown; the 30-second read of R-ARCH-028 | `413` |
| No page in `docs/` nor in the legacy `website/docs/` | `422` `terraform_invalid_docs` |
| Any other file | passed over and counted, never stored as a page |

A refusal publishes nothing: the check runs before the commit, and the rows are written in the commit's transaction. The front matter is
read by a small parser of its own (keys `page_title`, `subcategory`, `description`, one line each, bounded); no YAML library sees the
bytes. Bytes that are no UTF-8 and a NUL are replaced in the page and in each decoded value (Q-TF-51480). A page's Markdown is cut at 500 KB and stored as text, and its bytes count into the repository's usage beside the files', so the
storage quota measures what the archive expands to, not only the compressed archive (R-STOR-049).

**What a reader gets.** A page is rendered by the README renderer of R-UI-008, which sanitizes the HTML and turns an external image into
a link; nothing of the archive is served as a file (the archive lies below `publisher/`, which no route matches). The pages are wiki
content (R-AUTHZ-034, Q-TF-81): the two operations answer `404` to a caller who reads the version but not the wiki, and the version
details leave `providerDocs` out for that caller. A virtual repository reads the set of the member its route takes, under that member's
wiki level.

## A remote's fetched documentation

A remote of the OpenTofu Registry fetches a provider version's documentation after it stored a zip (R-TF-024,
[docs_fetch.go](../../internal/formatdata/terraform/docs_fetch.go), [fetch.go](../../internal/formats/terraform/providerdocs/fetch.go)).
Nothing of it runs on a client's request, and nothing of it decides what a client installs.

```
zip stored ──▶ job (queue index) ──▶ api.opentofu.org index.json ──▶ withheld licence or blocked: nothing stored
                     │ background request of the remote          └──▶ page by page ──▶ Page(): UTF-8, no NUL, cut ──▶ tf_doc_pages
                     └ egress rules, outbound proxy, offline switch, no credential
```

- **Where it asks.** Only `api.opentofu.org`, which the preset lists as an extra host (`sendCredentials: false`): the remote's
  credential never goes there. A remote whose extra hosts lack the host, or whose egress rules refuse it, sends nothing, and the job
  fails without retries. The requests are the remote's background requests, so the offline switch, the outbound proxy and its TLS
  settings apply as to a fill. The host is in the preset's list for every remote of it, so a download answer of the registry may also
  name it.
- **What a fetched page may carry.** Whatever the provider's authors wrote in the `docs/` of their repository at the tag, as the
  registry copied it: Markdown with links anywhere and images. It is read as the publish's pages are: bytes that are no UTF-8 and a NUL
  are replaced, also in the decoded values, the front matter is read by the small parser of the publish, title, subcategory and description are bounded (512, 256
  and 4,096 bytes) also where they come from the index, and the Markdown is cut at 500 KB. The answers are bounded before they are read:
  the index at 8 MiB, a page at 2 MiB, at most 5,000 pages. A reader gets a page as a published one, through the README renderer of
  R-UI-008, sanitized, an external image as a link, under the remote's wiki level.
- **The licence.** A version whose index says `incompatible_license`, or that the registry blocks, stores nothing (Q-TF-95). The SPDX
  names are stored as one bounded line, the link only when it is an absolute `https` address; the tab shows the link with
  `rel="noopener noreferrer"`.
- **Quota.** A fetched page counts into the remote's usage as a published one does (R-STOR-049): a large provider's documentation (about
  2,500 pages for hashicorp/aws) is part of what the remote stores.

## The signing key

Every local Terraform repository gets an OpenPGP key, ECDSA on P-256, in the transaction that creates it (R-TF-008,
[Q-TF-9](../spec/formats/terraform.md#q-tf-9--a-generated-key-is-ecdsa-on-p-256)); a remote or a virtual
repository gets none. The private key is sealed with the stored-secret key ring, bound to the row's ID and the column
`tf_signing_keys.private_key` (R-ARCH-021), and a rotation of the key ring reseals it with the other sealed columns. It is opened on the
replica that takes a publish, for its signatures, and never leaves Quader: no route and no operation returns it; the management API's
read ([listTerraformSigningKeys](../developer/api-operations.md)) answers fingerprints, states, origins, times and the armored public key,
and needs `read` on the repository, as `signing-key.asc` does. Every change of a key is audited in its own transaction.

| Operation | Permission | What changes | Event |
|---|---|---|---|
| Create the first key | the creation of the repository (`repositories:write-config` or project Owner) | the hook generates the primary key in the creating transaction | `terraform.signing_key.created` |
| Sign a version | `deploy` on the provider's paths | the version stores the signature and the signing key's fingerprint | `package.published` |
| Sign a copied version | `deploy` on the target's paths (a copy or a move, `read` on the source) | the target's keys sign the copied `SHA256SUMS`, each signature a row | `package.published` (`copiedFrom`) |
| Generate or import the next key | `manage` on the repository | a `next` key; the job `terraform-resign` is queued | `terraform.signing_key.created` (`origin`) |
| Sign the stored versions | `manage` on the repository | a row of `tf_signatures` per version | none (the job's own record) |
| Promote the next key | `manage` on the repository | the old primary key is `retired` and its private key erased; the next key is `primary` | `terraform.signing_key.promoted` |
| Remove the next key | `manage` on the repository | the next key is `retired`, its private key and its signatures erased | `terraform.signing_key.retired` |
| List the keys | `read` on the repository | nothing | none |
| Fetch `signing-key.asc` | `read` on the repository | nothing | none |

Terraform pins no key: it trusts whichever key the download answer returns with a version. A key that leaked therefore adds little to an
attacker who does not also answer as the registry (TLS to the bound host is what the client relies on); it is replaced by a rotation
([R-TF-021](../spec/formats/terraform.md)):

```mermaid
sequenceDiagram
  participant A as Administrator (manage)
  participant Q as Quader
  participant C as Terraform / OpenTofu
  A->>Q: create or import the next key
  Q->>Q: terraform-resign signs every live version with it
  Note over Q: a publish now signs with both keys
  C->>Q: download answer (old key, its signature)
  A->>Q: promote (refused while a version is unsigned)
  Q->>Q: old key retired, private key erased
  C->>Q: download answer (new key, SHA256SUMS.<KEY ID>.sig)
```

- **An imported key** is opened once, before any transaction, and sealed like a generated one; its passphrase is never stored. The
  import takes an ECDSA key on P-256, P-384 or P-521 or an RSA key of 3072 bits or more that can sign, is not revoked, does not expire,
  was not created in the future and has no signing subkeys
  ([Q-TF-58](../spec/formats/terraform.md#q-tf-58--an-imported-key-is-an-ecdsa-key-or-an-rsa-key-of-3072-bits-or-more-that-quader-has-never-held));
  an EdDSA key is refused, because Terraform up to 1.5 cannot read it;
  a fingerprint any Terraform repository holds, in any state, is refused, so a retired key whose private half was erased never comes
  back by an import.
- **The promotion** waits until the next key has signed every live version, so after it no answer names the retired key for a live
  version and its private key can be erased at once.
- **A publish during the overlap** signs with both keys and checks at its commit that the keys are still those; a key change meanwhile
  answers `409`, so no version is committed with a signature of a key that is gone.
- **A copy signs only what the source's publish sealed.** The target renders `SHA256SUMS` from the digests of the zips the copy linked
  and signs it only when it is the copied `SHA256SUMS` byte for byte; the publish's signature by the source's key is not copied
  ([Q-TF-84](../spec/formats/terraform.md#q-tf-84--a-copied-provider-version-is-signed-with-the-targets-keys-every-signature-a-row)). A
  copy from a remote is refused: the target's key never vouches for an upstream's release. Whoever may deploy to the target could publish
  the same zips there; the copy adds no new way to get a signature (H-2962).
- **A client that compared the key ID** it prints (`key ID …`) with the old one sees the new ID after the promotion; Terraform and
  OpenTofu themselves install as before, and lock files keep their hashes.
- **A restore undoes a rotation made after its restore point.** The promotion erases the old key's private half in the database, but a
  backup taken before it holds the key sealed, as `primary`, and nothing replays the promotion (the events are not journaled), so the
  restored repository signs with it again. The restore runbook says to repeat every rotation made since
  ([backup-and-restore.md](../manual/operate/backup-and-restore.md#after-the-restore)); until the operator
  does, a key retired because it leaked signs again. Opening it still needs the key ring (H-3014).

## Discovery on a bound host

`/.well-known/terraform.json` is the only path the format declares at a host's root (`catalog.Facts.BoundPaths`). It answers only on a
host whose `host_roots` binds a Terraform repository, with that repository fixed; on any other host it is the `404` problem, so a host
bound to another format's repository is not opened to it. The document is a `read` of the bound repository, decided like every read.
An anonymous caller of a repository that is not public gets there the document with the service `login.v1` alone where the host offers
Terraform's login, and the `401` challenge where it does not
([Q-TF-92](../spec/formats/terraform.md#q-tf-92--an-anonymous-caller-who-may-not-read-the-repository-gets-loginv1-alone)): either way it
learns nothing about which repository the host serves, only that a login is offered. On an endpoint with `auth.anonymous: false` every
anonymous caller gets that answer: the format host refuses the anonymous subject there before the decision
([login-and-sessions.md](login-and-sessions.md#what-answers-without-a-credential-on-a-closed-installation)). The route reaches its handler for that caller only
because it is declared `AnswersAnonymous`, which the format contract allows on a computed `GET` read of a bound path alone, and the
handler asks the decision again, so a hidden repository's `404` and a signed-in caller's refusal never reach it
([ADR-550](../decisions.md#adr-550--the-format-contract-gains-a-route-an-anonymous-caller-may-reach-and-the-hosts-authorization-code-login)).
A refused token is counted and then answered there as an anonymous caller, where the host offers the login
([command-line-login.md](command-line-login.md#what-an-anonymous-caller-can-do)).
The document is also served below the repository's path, `/api/terraform/<project>/<key>/`, to whoever may read it. An anonymous caller,
who chooses the name there, hears the `401` before any lookup, for every name alike
([Q-ARCH-1602](../spec/architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)).
The service paths it names are the repository's full path, `/api/terraform/<project>/<key>/v1/modules/` and `…/v1/providers/`, which
every later request is decided on as on the shared host.

## The download grant

Terraform and OpenTofu fetch the URL of `X-Terraform-Get` and the three URLs of a provider's download answer without their credential.
The download answer is a `read` with the token; each URL carries the token's grant
([R-EP-021](../spec/endpoints.md#r-ep-021--download-grant-a-tokens-short-lived-url-for-a-client-that-sends-no-credential)): bound to the
token, to the host and to the escaped path of that one file, and valid until `qdr_exp`. Only the module archive route and the provider's
zip and file routes take a grant (`DownloadGrant`); a grant on any other route is `401`. At use the grant is decided as the token's own request, so
a revoked or expired token, or a permission withdrawn since, ends it at once; this holds for a CI token of the exchange as for a PAT.
An anonymous caller of a public repository and a session get the URL without a grant, and a request a grant authenticated gets none
either, so a grant never renews itself. The module and provider paths are drawn from the grammar of R-TF-003 (letters, digits, `-`, `_`,
`.`), so the escaped path the grant covers is the path the clients send. What the URL gives whoever holds it is H-2961 below; how the
grant's key is held is [tokens-and-credentials.md](tokens-and-credentials.md#download-grants).

**A zip by a signed link.** With the installation's delivery by signed links on, the grant's request for a provider zip may be answered
`307` to a link of the object store ([download-links.md](download-links.md)): the zip then reaches the client without Quader's download
check (R-STOR-013), and the client's own check stands in for it, the zip's SHA-256 against `shasum` and its line of the `SHA256SUMS`
whose signature it verifies with the answer's key (R-STOR-071, Q-TF-86). Those three come from Quader, never from the store, so a zip
altered in the bucket is refused by the client. `SHA256SUMS`, its signatures and a module archive, which no such digest covers, always
stream through Quader's check.

## Where the setup puts the token

The CLI configuration file expands no variable, so a snippet that wrote `${QUADER_TOKEN}` into it would send the reference as the token.
The setup's snippets put the token into `TF_TOKEN_<host>` of the reader's shell, which each client process reads and which leaves
nothing on disk; only for a bound host with a port, which no variable can name, the shell appends a `credentials` block with the token
expanded to `~/.terraformrc` or `~/.tofurc`, after `touch` and `chmod 600`, so the file is the reader's alone
([Q-TF-35](../spec/formats/terraform.md#q-tf-35--the-token-of-the-bound-host-goes-into-tf_token_host-per-shell-or-a-credentials-block-the-shell-writes)).
The CI snippet does the same in the job: the variable after the exchange, the block in the job's home for a port (never in the
workspace an artifact upload carries), and the revocation of the token as the job's last step (R-CI-017). A token written into the
block outlives the shell; removing it is the reader's ([H-3024](#h-3024--a-token-the-setup-writes-into-the-cli-configuration-stays-there)).

`terraform login <host>`, which the setup offers behind a fold, takes the token without the reader handling it: the approval page in the
browser mints a PAT that reads every Terraform repository the person reads, and the client stores it in plain text in
`~/.terraform.d/credentials.tfrc.json`. How the code travels and what the loopback exposes is
[command-line-login.md](command-line-login.md#terraforms-login-and-its-loopback); that the token is not bound to the host is
[H-3655](../spec/identity-and-authentication.md#h-3655--a-terraform-logins-token-reads-every-terraform-repository-of-the-person-not-only-the-hosts).

## Immutability and the tombstone

A version is never accepted again with other bytes: the same bytes are a repeat (`200`, nothing changes), other bytes, or for a provider
another set of platforms, are `409` `terraform_version_exists`. Deleting the archive, a provider zip or a version's folder deletes the
whole version and leaves a tombstone of the number; a tombstoned number is `409` `terraform_version_deleted` whatever the bytes, checked
before the stored version, so a lock file or a pipeline that pins the number never gets other bytes under it. A version in the trash keeps
its rows; restoring it brings the version back with its stored signature and clears its tombstone, and the purge of the trash deletes the
rows and keeps the tombstone. A restore signs a provider version with the keys that sign now only when the live zips hold the digests
its attributes name and the live `SHA256SUMS` is what they render, the bytes its publish already signed
([Q-TF-59](../spec/formats/terraform.md#q-tf-59--the-promotion-waits-until-the-next-key-has-signed-every-live-version)). There is no other way to clear a tombstone.

**The reindex.** `terraform-reindex` rebuilds the rows of modules from the stored archives' paths
([R-TF-011](../spec/formats/terraform.md)): it reads no archive, skips a tombstoned number and writes only what differs, so it cannot
bring a deleted version back or change a stored digest beyond the item's own. A provider version's rows are rebuilt only when its files
prove it: the stored `SHA256SUMS` is what the zips' digests render and its signature verifies under a key of the repository, retired
ones included ([Q-TF-57](../spec/formats/terraform.md#q-tf-57--the-reindex-rebuilds-a-provider-version-only-from-files-that-prove-it)).
It never rewrites a stored file and never signs a `SHA256SUMS` it did not check; it adds only the signature of a key that signs now to a
version it proved.

## A remote's upstream

A remote fetches a provider version from its upstream only through the verification of R-TF-016
([mirror_verify.go](../../internal/formats/terraform/mirror_verify.go), called by `BeforeArtifact` of
[remote.go](../../internal/formats/terraform/remote.go)), which does what Terraform does when it installs from a registry:

```
download answer ──keys──▶ signature over SHA256SUMS ──▶ line of the zip == shasum ──▶ zip's SHA-256 checked while it is fetched
        │ (no keys: SHA256SUMS alone)        │ fails: 502, nothing stored          │ fails: 502          │ fails: nothing stored
```

- The answer must name the platform asked for and the zip by the name R-TF-006 gives it, so the file a client asks for is the file the
  upstream signed; its URLs must be `http` or `https` without user information.
- A returned key below 2048 bits (RSA or DSA) refuses the version with `502` and the reason: its signature would prove nothing
  ([Q-DEB-380](../spec/formats/debian.md#q-deb-380--a-dsa-key-below-2048-bits-verifies-nothing-the-floor-of-rsa)). So does an RSA key above
  8192 bits ([Q-SIG-68460](../spec/signatures.md#q-sig-68460--every-rsa-key-entered-to-verify-with-has-2048-to-8192-bits)).
- An upstream's `SHA256SUMS` is held to its lines before it is taken apart (Q-ARCH-1555), so a file of millions of empty lines is refused
  at the cost of its own bytes (`502`), and the remote does not try it again.
- The remote's credential goes to the upstream's host only; the zips, `SHA256SUMS` and its signature come from the extra hosts of the
  remote, which never receive it (`sendCredentials: false` in both presets). A path whose `<hostname>` is not the upstream's is `404`
  before anything is fetched.
- A stored zip is checked as an uploaded one ([provider_zip.go](../../internal/formats/terraform/provider_zip.go)) and is served with the
  `h1:` and `zh:` hashes the client writes into its lock file. Once stored, Quader's members and visibility decide who reads it; the
  upstream's terms bound only what the remote fetches.
- The version's row names the fingerprint of the key that verified its `SHA256SUMS` in the newest check that passed
  (`tf_versions.signed_by`, [Q-TF-14790](../spec/formats/terraform.md#q-tf-14790--the-key-a-remote-version-names-is-the-newest-checks)),
  none for an upstream that returned no keys.
- The stored signature is also a signature of the role `registry` whose subject is the stored `SHA256SUMS`
  ([Q-SIG-499](../spec/signatures.md#q-sig-499--terraform-a-remotes-upstream-signature-is-a-registry-signature-of-the-sha256sums-that-covers-its-zips)):
  the signature checks verify it with the keys of the stored download answer, which make it `valid` and never trusted; an anchor that
  holds the upstream's key makes it trusted. The panel of a remote's zip lists the `SHA256SUMS` as the document that covers it. The
  remote keeps the newest `SHA256SUMS` of a version, so the panel reads its lines: one that no longer names the zip by its SHA-256 covers
  nothing ([Q-TF-15420](../spec/formats/terraform.md#q-tf-15420--a-remotes-zip-is-covered-only-while-the-stored-sha256sums-names-it)). The
  signature gate judges the zip as an artifact, and a registry signature passes nothing (signatures.md R-SIG-062): a remote with
  `onlyVerified` serves a provider only once a holder of the triage right released it.

## A remote's modules

A remote answers its upstream's module protocol ([R-TF-017](../spec/formats/terraform.md#r-tf-017--remote-modules)). The upstream's
download answer names where a version's source lies; Quader stores that answer as a document of the remote and decides by its form
([module_location.go](../../internal/formats/terraform/module_location.go)). No location ever reaches a client (the owner, 2026-12-15,
[Q-TF-100](../spec/formats/terraform.md#q-tf-100--no-location-outside-quader-reaches-a-client-an-https-archive-is-fetched-and-stored)):
every answer names Quader's archive, or refuses the version.

```
 upstream download answer ──▶ AcceptResponse: {"location": …} (bounded, no control character) ──▶ stored as metadata
      │
      ├─ GitHub at a ref ─────────▶ GET https://codeload.github.com/<o>/<r>/tar.gz/<ref>, without its top directory
      ├─ HTTPS archive ───────────▶ GET the address (archive and checksum taken off, the rest as written), stored as served
      ├─ Git over HTTPS ──────────▶ POST <repo>/git-upload-pack: ls-refs ──▶ stored refs ──▶ fetch of the commit, deepen 1
      │  (SSH of GitHub,             every object checked against the commit's id, the tree written as a tar.gz
      │   GitLab, Bitbucket)
      ├─ Git over SSH ────────────▶ the pinned host key, then git-upload-pack '<path>' with the same ls-refs and fetch
      ├─ s3:: / gcs:: ────────────▶ GET the object, signed (SigV4, a minted Google token) or anonymous
      ├─ hg:: ────────────────────▶ GET hgweb's /archive/<rev>.tar.gz, without its top directory and .hg_archival.txt
      ├─ http:// ─────────────────▶ as the HTTPS form, the archive marked terraform.unencryptedSource
      └─ anything else ───────────▶ 502 terraform_module_source_refused, the form named, the query and user information left out
      │
      ▼  every fetch through the remote's egress: a host that is neither the upstream's nor an extra host is 502 foreign_host_denied
 stored archive.tar.gz or archive.zip, checked as an upload's ──▶ answer: <repo URL>…/archive.<type>[//<dir>]?<grant>
```

**Which credential goes where.** The remote's credential (its basic or bearer secret, its headers, its client certificate) goes to the
upstream's host alone, and to an extra host only where the operator set `sendCredentials`; the engine decides this per request
([client.go](../../internal/proxy/upstream/client.go), R-REPO-043), not the format.

| Location | Host fetched | The remote's credential |
|---|---|---|
| GitHub at a ref | `codeload.github.com`, an extra host of both presets | never |
| GitLab's module registry, another Quader, a relative location | the upstream's own host | yes, with the location's own `token=` or grant |
| an HTTPS archive or a Git repository on another host | that host, which must be an extra host | only with `sendCredentials`; a host that demands one answers `401` or `403`, `502` to the client |
| Git over SSH on any other host | a host whose key `remote.sources.ssh.knownHosts` pins | never; the remote's SSH key or the location's `sshkey`, only after the host showed the pinned key; an RSA key signs with SHA-2 only, the host's as Quader's, and Quader's has 2048 bits or more ([Q-TF-790](../spec/formats/terraform.md#q-tf-790--git-over-ssh-signs-with-sha-2-only-and-an-rsa-sign-in-key-has-2048-bits-or-more)) |
| `s3::` | the object's host, which must be the upstream's or an extra host | never; the S3 key of `remote.sources.s3` for an S3 host of AWS or an extra host with `sendCredentials`, over HTTPS; the location's own key; else anonymous |
| `gcs::` | `www.googleapis.com`, which must be an extra host | never; a token of `remote.sources.gcs`, minted at `oauth2.googleapis.com` and sent to Google's storage hosts alone; else anonymous |
| credentials in the location (`https://user:pass@…`, `token=`, `sshkey=`, `aws_access_key_*`, another Quader's `qdr_exp`, `qdr_tid`, `qdr_sig`) | the location's host | in place of the remote's: the location's own, on the first hop to its host over HTTPS. No credential goes over HTTP to a host the operator did not choose for it: the remote's is sent only to its own upstream where that is `http://`, and a location's own only where the location lies on that same origin; on every other `http://` host a location with a credential is refused |

**Where the source credentials live.** The remote's own source access is `remote.sources`, three secret fields and the pinned host keys,
behind the advanced settings of the remote. Each secret is a value only (a `secretRef` is refused), sealed with the installation's key
ring at the write like the remote's password and shown again only as `{"set": true}` ([remote_sources.go](../../internal/repository/remote_sources.go)).
The client of the remote opens them when it is built and keeps them in the replica's memory, the minted Google token with them for at
most an hour; a key that does not open fails the remote as its password would (`502 upstream_secret_unavailable`), never into an
anonymous request. A write with another `url` asks for every kept key again, because the upstream's answers name what a key fetches; a
new pinned SSH host asks for the SSH key, a new extra host the S3 key or the Google token can go to for that key, a wider allow-list for its key
([Q-REPO-740](../spec/repositories-and-proxy.md#q-repo-740--a-changed-address-asks-for-the-keys-of-the-module-sources-again),
[Q-TF-120](../spec/formats/terraform.md#q-tf-120--a-new-further-host-asks-for-the-s3-or-the-google-key-again-only-where-the-key-can-go-to-it),
[Q-TF-22300](../spec/formats/terraform.md#q-tf-22300--a-wider-allow-list-asks-for-its-key-again)). A location's own credential is never stored
([Q-TF-108](../spec/formats/terraform.md#q-tf-108--a-credential-in-the-location-is-used-for-its-one-fetch-and-never-stored)):

```mermaid
flowchart LR
  U[upstream download answer] -->|credential taken off, credentials: true| D[stored download answer]
  U -->|read again for the archive's request| H[held for that request alone, without a client's request in the replica's memory until the download ends, at most a minute]
  H --> F[fetch of the source, the credential on its first hop]
  F --> A[stored archive]
  A --> C[client: Quader's archive address]
  D -.->|no credential| C
```

A held version is served from its stored archive, which needs neither the location nor its credential; a version not held yet reads
the location from the upstream again, and while the upstream cannot answer it is `502 upstream_error` with `Retry-After`. The URL map,
the refs document, the refusal's detail and the request log carry no credential: the log's addresses lose every query value and the
user information, a refusal names the location without its query and user information.

**What a source key reads.** The upstream's answer names the repository, bucket or object, and Quader stores what the key fetched and
serves it to every reader of the remote. So each key takes an allow-list, checked where the key is added to a request
([source.go](../../internal/proxy/upstream/source.go), [source_lists.go](../../internal/repository/source_lists.go),
[Q-TF-22290](../spec/formats/terraform.md#q-tf-22290--a-source-key-reads-only-what-its-allow-list-names)):

```mermaid
flowchart LR
  L[location of S3, Google or SSH] --> K{on the key's allow-list, or the list empty?}
  K -->|yes| S[fetched with the remote's key]
  K -->|no: an S3 or Google object| N[asked for without the key]
  K -->|no: an SSH repository| R[502, no connection]
```

The lists are empty by default: such a key reads whatever its own rights allow on its hosts. Fill the list in, or give the remote a key
that reads only the buckets and repositories of its modules; best both.

**A location that has ended.** The stored download answer is asked for again after the remote's metadata period (600 s by default for
Terraform). A location can stop working sooner. When its host answers Quader's fetch with `401` or `403`, the same request asks the
upstream for the download answer once more and fetches from the location it names now, once
([Q-TF-15410](../spec/formats/terraform.md#q-tf-15410--a-location-that-refuses-the-fetch-is-asked-for-once-more)). The new location passes
every check of the first: its form, the egress, the archive. If the upstream still names the same one, or the new one refuses too, the
client gets the refusal. A download without a client (the queue, a mirror, a sync) asks the upstream for the
location again when the stored one is older than a minute, before it waits for its turn. A location's credential is dropped from the
replica's memory when its download ends
([Q-TF-36010](../spec/formats/terraform.md#q-tf-36010--a-download-without-a-client-holds-a-locations-credential-in-memory-until-it-ends)).

**What a location can make Quader do.** It is the upstream's word. A hostile upstream can name any repository or archive on a host the
remote's egress reaches, as it could for a client without Quader; it cannot name a host outside the upstream, the extra hosts and the
pinned SSH hosts, a getter other than Git, S3, GCS and Mercurial, a subdirectory outside the archive, or a credential of its own making
that Quader keeps, and an object or a repository outside the allow-list of the remote's source key is not read with that key. It can name
an `http://` source, which Quader fetches as the owner decided (H-3739). The GitHub
form's `ref` is a name codeload's path carries as it is (no `..`, no leading `-`, no escaped segment), so its address is built from
validated parts only. A subdirectory never reaches a fetch: it goes into Quader's answer, after the archive's path, and the client
resolves it inside the archive it unpacked; its grammar (plain segments, none `.` or `..`, no glob, no escape) keeps it inside that
archive. A held version takes it from the archive's property `terraform.subdirectory`, which the fill writes for every source in the
format's reserved namespace (a client's write answers `422 reserved_property`, R-STOR-020) and which is read back through the same
grammar; an archive without it takes the stored download answer, never a guess
([Q-TF-99](../spec/formats/terraform.md#q-tf-99--a-held-module-archive-carries-its-subdirectory)).

**The Git fetch.** Quader speaks only `ls-refs` and one `fetch` of Git's smart HTTP, protocol version 2, with a client of its own
([git_source.go](../../internal/formats/terraform/git_source.go), [git_pack.go](../../internal/formats/terraform/git_pack.go),
[Q-TF-102](../spec/formats/terraform.md#q-tf-102--quader-fetches-a-git-location-over-smart-http-with-a-client-of-its-own)): no `git`,
no hooks, no configuration of the repository, no submodule (refused, as is a `.git` entry). The pack is untrusted
input: at most 64 MiB, 200,000 objects and a delta depth of 64, its trailer checked, nothing after it; each object's id is computed
from its bytes with a SHA-1 that detects the known collision attacks, and a commit with an object that shows one is refused
([Q-TF-15400](../spec/formats/terraform.md#q-tf-15400--an-object-made-for-a-sha-1-collision-refuses-the-commit)). The tree is read only
from the wanted commit down, so an object the pack carries that the commit does not name is never written, and the files written count
against 1 GiB, one blob under many names each time. The ref is resolved once and the commit kept ([Q-TF-103](../spec/formats/terraform.md#q-tf-103--a-git-ref-is-stored-as-the-commit-it-named-at-the-first-fetch)).

**The fetched archive.** It is untrusted input like an upload. GitHub's is rewritten
([module_repack.go](../../internal/formats/terraform/module_repack.go), Q-TF-61): the shared tar reader refuses hard links, devices and
names outside the archive and passes over only the PAX global header of `git archive`, first and with the comment alone
(Q-ARCH-1599), the format's bounds (entries, expanded bytes,
compression ratio, time) apply to the stream, every entry must lie in one top directory, the form GitHub serves, and the stored archive
holds each entry one level higher with its permission bits and no other header field of the upstream's. A Mercurial archive is rewritten
the same way. An archive of an HTTPS address, of S3 or of GCS is stored as served and read by the same bounded readers, a `zip` by the
zip reader, before it is committed. The engine answers the client only once
the archive is stored and inspected. A refusal is `502 upstream_failed` naming the rule; nothing is stored, and a replica does not fetch
the same refused bytes at every request ([remote-repositories.md](remote-repositories.md#what-is-stored-and-what-it-must-pass-first)). Only a `checksum=sha256:` binds a fetch (H-2965); a remote with `checksumPolicy: require` refuses every other module archive
(Q-TF-63).

**Symbolic links of a repository.** No archive Quader writes holds one: in GitHub's and Mercurial's rewrite and in a Git commit's archive a
link is stored as a copy of the file or the folder it names ([module_links.go](../../internal/formats/terraform/module_links.go),
[Q-TF-121](../spec/formats/terraform.md#q-tf-121--a-link-of-a-modules-repository-is-stored-as-a-copy-of-what-it-names)). Targets are
looked up among the entries of the archive, never on a file system. An absolute target, one that leaves the repository's root and a folder
that holds its own link are refused, and a link that names nothing in the archive is left out, or refused at the name of a configuration
file (H-5023). A target is followed over at most 40 links. The copies count against the 10,000 entries and 1 GiB before the first one is
written, so links that double a folder again and again end at the bound. In memory are at most 64 MiB of the upstream's compressed bytes
and 64 MiB of content to copy, each file's once. An archive stored as served keeps relative links that stay inside
it, also when followed through its other links (Q-TF-122, [Q-ARCH-56650](../spec/architecture.md#q-arch-56650--a-link-is-followed-through-the-other-links-of-its-archive-and-refused-when-its-way-leaves-it)): Quader reads through none
and shows none, an entry below one is refused, and a link in a zip is refused.

**What a reader gets.** The download answer, the version list and the archive are each a `read` on the module's path, decided as every
read; the archive's URL carries the token's grant as a local repository's does. A remote's delivery rules (its include and exclude
patterns) refuse a version or a module before the upstream is asked (Q-TF-64). Once stored, an archive is served by Quader's
permissions alone, whatever the upstream allowed.

**What the version's page shows.** The README and the submodules' and examples' views are read at the fill from the module's own root:
the subdirectory the stored download answer names, which the fill reads from the remote's cache and records on the archive, never the
archive's root of a monorepo
([Q-TF-89](../spec/formats/terraform.md#q-tf-89--a-remotes-module-of-a-subdirectory-is-documented-from-its-own-directory)). A fill
whose stored answer cannot be read stores the version without them rather than guess (Q-TF-89). Every such text is
wiki content (R-AUTHZ-034) and rendered as every README (R-UI-008).

## A virtual repository

A virtual repository holds no key, no file and no row of its own; every answer is a member's
([virtual_handlers.go](../../internal/formats/terraform/virtual_handlers.go),
[virtual_mirror.go](../../internal/formats/terraform/virtual_mirror.go)).

```
 reader ──read on the virtual──▶ plan of members (claims, include/exclude, R-AUTHZ-009 rule 2 per member)
      │ local members first, then remotes, each in member order
      ▼
 version list: merged, each version as its first member wrote it
 one version: first member that holds it ──▶ its archive or zips, SHA256SUMS, signature and key
      │ the member's own URLs are rewritten to the virtual's path, with a grant of the reader's token;
      │ a module's archive URL carries that member's tag (qdr_member) and keeps a remote's //<dir>; any other location is
      │ refused (502 terraform_module_source_refused), never handed on
      ▼
 a module's archive from the member its URL's tag stands for, a zip through the engine's tiers; a grant is decided as the token's own read of the
 virtual
```

- **No key of its own.** `signing-key.asc` and both upload routes are not routes of a virtual; a publish through it is a publish into
  the deploy target, with its deploy, gate, claims and shadowing check. A provider's answer carries the key of the member it came from,
  so the client's check is the member's signature, never one Quader made for the virtual.
- **A version is one member's.** The list names every member's versions, but the answer for one version, its files and its key come from
  one member, so a client never checks one member's zip against another's `SHA256SUMS`. A module, which no client checks by a digest,
  has its archive served by the member whose download answer named it, by the member in the archive's URL
  ([Q-TF-87](../spec/formats/terraform.md#q-tf-87--a-virtual-repositorys-archive-address-names-the-member-whose-download-answer-named-it)):
  never by a later member's cache. The grant does not cover that parameter; its holder can name another member only of those the plan
  admits for him, which he may read through the virtual repository anyway, and only for his own request.
- **The mirror's local provider only under a bound host.** A local member holds a provider as `<ns>/<type>`; the mirror serves it as
  `<host>/<ns>/<type>` only for a host the request's endpoint binds to that member or to the virtual
  ([Q-TF-68](../spec/formats/terraform.md#q-tf-68--the-mirror-serves-a-local-provider-for-a-host-the-requests-endpoint-binds)). A
  request for `registry.terraform.io/<ns>/<type>` therefore reaches only the remote of that registry, never a local provider of the
  same `<ns>/<type>`.
- **A first version asks the remotes.** A first publish of a name into a local member asks the shadowing check of every virtual that
  lists the member; versions the member holds only as copies of a remote's do not count (Q-REPO-8610). A remote whose upstream serves
  modules is asked for a module's name, so a first version of a name its upstream serves needs `manage`; a remote names no upstream
  address for a provider without a host, nor for a module when its upstream names no modules.v1, so for those the check answers "not served" without a request ([Q-REPO-538](../spec/repositories-and-proxy.md#q-repo-538--a-path-without-an-upstream-address-is-not-served)).
  The publish then claims the name exactly, so the virtual answers that name from that member alone.

## What this does not cover

### H-2961 · A download grant works for whoever holds its URL until it expires

Live for every download grant: Terraform's (R-TF-005, R-TF-007), bounded by `qdr_exp` (300 s by default), and the xorb links of a Xet
download from a Hugging Face repository (R-HF-034), each up to 65,544,000 bytes of the stored file for 3,600 s. A grant is bounded by its
token too: a revoked or expired token ends every grant at once, and the grant reads only what the token may read. The CI token's revocation
at the job's end closes the window for a pipeline. What makes it real: a client's log that others read, of a CI job that prints it at debug
level or exports OpenTofu's traces, which carry the URL (OpenTofu's install span records the full URL, `traceattrs.URLFull`; which log level
of Terraform or of hf_xet prints it is not verified).

### H-3014 · A holder of the stored-secret key ring and a database copy can sign for every Terraform repository

Live with R-TF-008 (TF-4). The private keys are sealed with the key ring every replica holds; whoever has both a copy of the database (a
dump, a backup, a replica's credentials) and the key ring opens each key and signs a `SHA256SUMS` of their choosing. Real only for an
attacker who also answers as the bound host to a client, because Terraform trusts whichever key the registry returns; the same holder
can already change what the repository serves. The Debian keys share it.

### H-3015 · The opened key of a publish stays in the replica's memory until the collector frees it

Live with R-TF-006 (TF-4). The publish opens the primary key for one signature; Go cannot overwrite the parsed key's private values, so
they stay in the replica's memory until they are collected. A reader of the process's memory (a core dump, a debugger, a swap file on a
node without encrypted swap) can find it; such a reader already holds the key ring of that replica (H-3014).

### H-3549 · A copied provider version whose rows are lost cannot be rebuilt by the reindex

Live with R-TF-011 (M8-11). A copied version's signatures are rows of `tf_signatures`, which go with its `tf_versions` row
(`ON DELETE CASCADE`), and its files hold no signature. When that row is lost while its items stay (a manual `DELETE`, a damaged
table), `terraform-reindex` finds nothing that proves the version and skips it (`providersSkipped`), and the download answer fails
until the version is copied or published again under another number, since its number stays live in the generic rows. A backup restores
`tf_versions` and `tf_signatures` together (R-BAK-004), so a restore does not reach it. Nothing is signed that was not checked: the gap
costs availability, not integrity. Storing the copied signatures as items of the version, so that the reindex could read them again, is
not taken: it would add files to every copied version for a loss that only a hand-made `DELETE` or a damaged table causes, both of which a
restore of the backup repairs. Accepted by the owner on 2026-12-15 ("(a) Restore reicht").

### H-3800 · After a backup restore, a version that lay in the trash across a promotion names the retired key

Live from the restore until the first replica's worker has run the reindex the replay queued
([Q-HA-587](../spec/ha-and-helm.md#q-ha-587--a-backups-replay-queues-the-terraform-reindex-for-a-provider-version-it-restores)). The
replay restores a provider version from the trash without signing it, since its item store holds no key ring. A version that was in the
trash at the snapshot, after a promotion, comes back with its publish's signature alone, and its download answer names that retired key
until `terraform-reindex` signs it with the primary key. The signature verifies, since the retired key's public half is restored with
it; a policy that pins the new key ID refuses the version in that window. One that lacks the next key's signature holds the promotion at
`409` `terraform_resign_incomplete` until the reindex or the re-signing job signs it.

### H-3024 · A token the setup writes into the CLI configuration stays there

Live with TF-5, for a bound host with a port only, and with TF-6 for every remote: its snippet `<client>.configure.mirror` writes the
credentials block of the mirror's host in every case. The snippet `terraform.configure.terraformrc` or `tofu.configure.tofurc` appends a
`credentials` block with the reader's token expanded to `~/.terraformrc` or `~/.tofurc`, mode `0600`. The file keeps the token after the
shell ends, until the reader removes the block or the token expires; a backup of the home or a second user with the reader's rights reads
it. A host on 443 takes `TF_TOKEN_<host>` instead and writes nothing. In a CI job the block is in the job's home and the token is revoked
as the job's last step; a job that fails before that step leaves the token valid until its lifetime ends (R-CI-016).

### H-3042 · An upstream that returns no keys is trusted on its TLS connection alone

Live with R-TF-016 (TF-6), real for an upstream that signs nothing (registry.opentofu.org answers some providers without keys). The zip
is held to the `SHA256SUMS` of the same upstream, which proves only that the two answers agree: whoever answers as the upstream on the
remote's TLS connection (a compromised registry, an interception proxy whose CA the installation trusts through
`proxy.outbound.tls.ca_files`) serves any provider. A client installing from that registry directly has the same exposure.
Its panel lists the `SHA256SUMS` as the covering document without a signature.

### H-3043 · The keys a remote verifies with come from the answer they verify

Live with R-TF-016 (TF-6). The keys are the download answer's own, as for a client that installs from the registry: the check proves
that the upstream signed what it served, not who published the provider. A registry that is compromised or serves a provider under a
publisher's name with its own key passes, and the version is stored and served to every reader of the remote. A remote pins no key of a
publisher: an anchor of the upstream's key changes how the panel reads the stored signature, not what the fill accepts.

### H-3083 · A provider's documentation passes no signature gate

Live with R-TF-023 (TF-PDOC), real for a repository whose signature gate is `onlyVerified`: the gate judges the zips by the publisher's
`SHA256SUMS` signature, but the documentation's archive is no artifact of the gate (`GateNone`) and the publisher's `SHA256SUMS` does not
name it. Whoever holds `deploy` and publishes a version whose zips an anchor signed can put any text beside them, links included. The
re-publish rule (Q-TF-80) keeps it from changing afterwards.

### H-3652 · A fetched documentation page is not tied to the provider it is shown beside

Live with R-TF-024 (FC-31), for every remote of the OpenTofu Registry. The zip is held to the verified `SHA256SUMS` (R-TF-016); its
documentation is the registry's copy of the provider repository's `docs/`, which no signature or digest covers. Whoever controls the
registry's answer on the remote's TLS connection, or the provider's repository at the tag the registry read, decides the text shown
beside a verified zip, links included. It cannot change what a client installs. The published case is
[H-3083](#h-3083--a-providers-documentation-passes-no-signature-gate).

### H-3653 · A fetched page is never fetched again

Live with R-TF-024 (FC-31). A set is fetched until it is complete and then kept as it was: a page the registry corrects, a page it later
withdraws and a version it later withholds for its licence or blocks stay in the remote as fetched. The licence is judged once, at the
fetch. Removing the version (R-TF-011) removes its set.

### H-2965 · A remote module is cached as its first fetch, with nothing to verify it against

Live with R-TF-017 (TF-7, LO-110). The registries announce no digest for a module, only a location. A location pinned to a commit
(`ref=<sha>`, the form the sample answers carry) fixes the content, a Git location's through every object's id; a location
naming a tag or a branch, or an HTTPS archive without `checksum=sha256:`, is cached as it was at the first fetch, and a poisoned first
fetch (a hostile answer the remote's TLS accepted, a tag moved before it) is kept and served to every later reader. The archive's checks
of R-TF-004 bound what such an archive can be, not what its configuration does.

### H-5023 · A stored GitHub archive is not the repository's clone in two points

Live with R-TF-017. The archive GitHub serves of a repository holds no file of a Git submodule, and a link whose target the archive does
not hold is left out of what Quader stores (Q-TF-121); in the modules read on 2026-12-24 every such link but one led into a submodule. A
client that clones the repository directly has both. Quader refuses the module only when the missing link has the name of a configuration
file; a configuration that needs another file of a submodule, or a submodule as a module source, fails at the client, which names the
path. The number of links left out and the first of them are in Quader's log, not on the version's page.

### H-3739 · An HTTP source without a checksum can be changed on its way, once, for good

Live with R-TF-017 (LO-112, Q-TF-109), real for a location of `http://` (`hg::http://`, an S3 endpoint over HTTP) without
`checksum=sha256:`. Anyone on the network path between Quader and that host can change the archive at the first fetch; Quader keeps
what it got (H-2965) and serves it to every reader. The archive carries `terraform.unencryptedSource` `true`, and the version's page says
**Fetched unencrypted** with what that means under its facts and names the repositories whose copy it is, whichever repository's row the
page describes (Q-UI-2184); a remote with `checksumPolicy: require` refuses such an
archive. A client fetching the same location directly has the same exposure on
every install.

### H-3048 · Without a claim, a later publish into an earlier member changes a module version's bytes through a virtual repository

Live with R-TF-020 (TF-8), real only for members whose `local.autoClaim` is off and whose name no manual claim covers. The version list
takes each version from the first member in the resolution order, so a version number that a later member already served and an
earlier member publishes afterwards is served from the earlier member from then on, with other bytes. A provider's lock file holds its
hashes, so the client refuses the other zips; a module has no lock file entry, and Terraform and OpenTofu install the other archive
under the same version. With `local.autoClaim` on, the default, the first version claims the name for its member and the virtual
repository answers that name from that member alone. A remote member that serves modules is such a later member: the shadowing check
asks for `manage` only before the member's first own version of a name its upstream serves, so a later version published into the local member that the
upstream also has replaces the upstream's archive for every client of the virtual repository.
The owner decided on 2026-12-11 to leave it so: `local.autoClaim`, on by default, is the protection
([decisions.md](../projektplan/decisions.md#2026-12-11--five-answers-the-model-check-llamacpps-token-the-release-tag-a-windows-job-a-modules-bytes)).

A name the local member holds only as copies of versions a remote fetched is no exception, in every format with claims: the copies claim
nothing, and the member's first own version of the name is checked and claims it
([Q-REPO-8610](../spec/repositories-and-proxy.md#q-repo-8610--the-first-version-that-is-no-upstreams-is-a-names-first-publish)).
What stays is `local.autoClaim` off; there a claim by hand or a pin rule closes it.
