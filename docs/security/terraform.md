# Terraform: modules, providers, the signing key, discovery and the download grant

Status: built for the local class's modules and providers ([R-TF-002 to R-TF-008, R-TF-010 and
R-TF-011](../spec/formats/terraform.md)); the developer view is [terraform.md](../developer/terraform.md). Remotes, virtual repositories
and key rotation are specified on the same spec page and are not built; this page covers what runs.

Perspective: what a caller can put into a local Terraform repository through the two upload routes, what stands between an uploaded
archive or provider release and the stored rows, what Quader signs and with which key, where that key lives, what a reader gets back on a
bound host and by path, what the URLs a download answer hands out give whoever holds them, and what keeps a deleted version number from
coming back. The mechanisms are the uploads ([upload.go](../../internal/formats/terraform/upload.go),
[provider_upload.go](../../internal/formats/terraform/provider_upload.go)), the archive and zip readers
([archive.go](../../internal/formats/terraform/archive.go), [provider_zip.go](../../internal/formats/terraform/provider_zip.go) over
[internal/formats/untrusted](../../internal/formats/untrusted)), the commit and removal hooks
([hooks.go](../../internal/formats/terraform/hooks.go)), the signature declaration
([signatures.go](../../internal/formats/terraform/signatures.go)), the data port
([internal/formatdata/terraform](../../internal/formatdata/terraform/store.go)) with its keys
([keys.go](../../internal/formatdata/terraform/keys.go)) and its reindex ([reindex.go](../../internal/formatdata/terraform/reindex.go)),
and the management API's read of the keys ([terraform_keys.go](../../internal/api/v1/terraform_keys.go)).

## The boundary

```
 publisher (person, CI job): a token of the repository's endpoint
      │ PUT upload/modules/<ns>/<name>/<system>/<version>, the archive as the body
      │ PUT upload/providers/<ns>/<type>/<version>, multipart: zips, manifest, publisher's SHA256SUMS and .sig
      ▼
 upload: name and version grammar ──▶ spool ──▶ archive or zip reader (names only, bounded, nothing extracted)
      │   ──▶ publisher's SHA256SUMS against the uploaded files ──▶ deploy on every path ──▶ ownership ──▶ tombstone ──▶ stored number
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
and hard links, devices, sparse files, encrypted zip entries, compression methods other than store and deflate, a central directory two
readers read differently and a name used twice; the format refuses absolute names, `..` segments, drive letters, backslashes, NUL and
control characters, and empty or `.` segments, as go-getter would unpack the names. The bounds are the format's `untrusted.Limits`:
10,000 entries, a compression ratio of 100 per entry, 1 GiB expanded for the whole archive, and the read ends after 30 seconds
(R-ARCH-028). At least one `*.tf`, `*.tf.json`, `*.tofu` or `*.tofu.json` lies at the root. A refusal is `422` `terraform_invalid_archive`
naming the rule, a bound crossed is `413`; nothing is stored. The HCL is never parsed.

**The identity is the path's.** Namespace, name, target system and version come from the upload's path and are checked against the
grammar of R-TF-003 before the body is read; the archive's content names nothing Quader reads. The `deploy` permission, the ownership of
the name and the shadowing check of a first publish are decided on that identity before the commit and again in the commit transaction
under the package row's lock. Nothing but the upload routes writes a module or a provider: a copy, a move or a raw write through
`/files/` is refused in `OnCommit`, so no stored file lacks the row that names it.

**What a reader gets.** The archive is served byte for byte with the digest stored at the commit; a read needs `read` on the module's
path, as every format's read does.

## The provider release

A provider version is published in one multipart request (R-TF-006) and is sealed by it: no later request adds a platform. The parts are
named by their file names, each checked against the release's names before its body is read; at most 64 zips, the manifest, the
publisher's `SHA256SUMS` and its signature at most 64 KiB each, and the preamble before the first part at most 64 KiB. Each zip is read
by the shared zip reader as it is spooled, with the bounds measured on the largest public provider: 64 entries, 2 GiB unpacked, a ratio
of 100 per entry, 30 seconds; a regular file at the root named `terraform-provider-<type>…` is required, links and nested names are
refused, and every entry is streamed through SHA-256 for the `h1:` hash and never held in memory. A publisher's `SHA256SUMS` must name
every uploaded zip with its digest and nothing else (Q-TF-28), or the request is `422` `terraform_checksums_mismatch`.

**What Quader signs.** Quader renders `SHA256SUMS` from the digests it computed itself, never from the publisher's file, and signs it with
the repository's primary key (Q-TF-8). What the client's check proves is therefore that the zips are the ones that came through this
repository, not who built them: that is H-2962 on the spec page. The publisher's `SHA256SUMS` and signature are stored below
`publisher/` and never served at the protocol's URLs (no route matches a path there); the signature layer detects that signature with
the role `publisher` (signatures.md Q-SIG-440), so a repository's signature gate judges a provider zip by it: with `onlyVerified` a zip
is served only when the publisher's signature over the `SHA256SUMS` that names it verifies against an anchor, and a module archive,
which no signature can cover, is refused. That closed H-3006 on 2026-12-10, the gap of the modules-only format whose gate passed
everything.

## The signing key

Every local Terraform repository gets an RSA-3072 OpenPGP key in the transaction that creates it (R-TF-008); a remote or a virtual
repository gets none. The private key is sealed with the stored-secret key ring, bound to the row's ID and the column
`tf_signing_keys.private_key` (R-ARCH-021), and a rotation of the key ring reseals it with the other sealed columns. It is opened on the
replica that takes a publish, for the one signature, and never leaves Quader: no route and no operation returns it; the management API's
read ([listTerraformSigningKeys](../developer/api-operations.md)) answers fingerprints, states, times and the armored public key, and
needs `read` on the repository, as `signing-key.asc` does. The creation is recorded as `terraform.signing_key.created` with the
fingerprint.

| Operation | Permission | What changes | Event |
|---|---|---|---|
| Create the first key | the creation of the repository (`repositories:write-config` or project Owner) | the hook generates the primary key in the creating transaction | `terraform.signing_key.created` |
| Sign a version | `deploy` on the provider's paths | the version stores the signature and the signing key's fingerprint | `package.published` |
| List the keys | `read` on the repository | nothing | none |
| Fetch `signing-key.asc` | `read` on the repository | nothing | none |

Terraform pins no key: it trusts whichever key the download answer returns with a version. A key that leaked therefore adds little to an
attacker who does not also answer as the registry (TLS to the bound host is what the client relies on), and there is no operation yet to
replace a key (TF-9).

## Discovery on a bound host

`/.well-known/terraform.json` is the only path the format declares at a host's root (`catalog.Facts.BoundPaths`). It answers only on a
host whose `host_roots` binds a Terraform repository, with that repository fixed; on any other host it is the `404` problem, so a host
bound to another format's repository is not opened to it. The document is a `read` of the bound repository, decided like every read: an
anonymous caller of a repository that is not public gets the `401` challenge and learns nothing about which repository the host serves.
The service paths it names are the repository's full path, `/api/terraform/<project>/<key>/v1/modules/` and `…/v1/providers/`, which
every later request is decided on as on the shared host.

## The download grant

Terraform and OpenTofu fetch the URL of `X-Terraform-Get` and the three URLs of a provider's download answer without their credential.
The download answer is a `read` with the token; each URL carries the token's grant
([R-EP-021](../spec/endpoints.md#r-ep-021--download-grant-a-tokens-short-lived-url-for-a-client-that-sends-no-credential)): bound to the
token, to the host and to the escaped path of that one file, and valid until `qdr_exp`. Only the module archive route and the provider
file route take a grant (`DownloadGrant`); a grant on any other route is `401`. At use the grant is decided as the token's own request, so
a revoked or expired token, or a permission withdrawn since, ends it at once; this holds for a CI token of the exchange as for a PAT.
An anonymous caller of a public repository and a session get the URL without a grant, and a request a grant authenticated gets none
either, so a grant never renews itself. The module and provider paths are drawn from the grammar of R-TF-003 (letters, digits, `-`, `_`,
`.`), so the escaped path the grant covers is the path the clients send. What the URL gives whoever holds it is H-2961 below; how the
grant's key is held is [tokens-and-credentials.md](tokens-and-credentials.md#what-this-does-not-cover).

## Where the setup puts the token

The CLI configuration file expands no variable, so a snippet that wrote `${QUADER_TOKEN}` into it would send the reference as the token.
The setup's snippets put the token into `TF_TOKEN_<host>` of the reader's shell, which each client process reads and which leaves
nothing on disk; only for a bound host with a port, which no variable can name, the shell appends a `credentials` block with the token
expanded to `~/.terraformrc` or `~/.tofurc`, after `touch` and `chmod 600`, so the file is the reader's alone
([Q-TF-35](../spec/formats/terraform.md#q-tf-35--the-token-of-the-bound-host-goes-into-tf_token_host-per-shell-or-a-credentials-block-the-shell-writes)).
The CI snippet does the same in the job: the variable after the exchange, the block in the job's home for a port (never in the
workspace an artifact upload carries), and the revocation of the token as the job's last step (R-CI-017). A token written into the
block outlives the shell; removing it is the reader's ([H-3024](#h-3024--a-token-the-setup-writes-into-the-cli-configuration-stays-there)).

## Immutability and the tombstone

A version is never accepted again with other bytes: the same bytes are a repeat (`200`, nothing changes), other bytes, or for a provider
another set of platforms, are `409` `terraform_version_exists`. Deleting the archive, a provider zip or a version's folder deletes the
whole version and leaves a tombstone of the number; a tombstoned number is `409` `terraform_version_deleted` whatever the bytes, checked
before the stored version, so a lock file or a pipeline that pins the number never gets other bytes under it. A version in the trash keeps
its rows; restoring it brings the version back with its stored signature and clears its tombstone, and the purge of the trash deletes the
rows and keeps the tombstone. There is no other way to clear a tombstone.

**The reindex.** `terraform-reindex` rebuilds the rows of modules from the stored archives' paths
([R-TF-011](../spec/formats/terraform.md)): it reads no archive, skips a tombstoned number and writes only what differs, so it cannot
bring a deleted version back or change a stored digest beyond the item's own. It does not touch a provider version's rows.

## What this does not cover

### H-2961 · A download grant works for whoever holds its URL until it expires

Live with R-TF-005 (TF-3) and R-TF-007 (TF-4); real for a CI job that prints client logs at debug level or exports OpenTofu's traces,
which carry the URL (OpenTofu's install span records the full URL, `traceattrs.URLFull`; which Terraform log level prints it is not
verified). Bounded by `qdr_exp` (300 s by default) and by the token: a revoked or expired token ends every grant at once, and the grant
reads only what the token may read. The CI token's revocation at the job's end closes the window for a pipeline.

### H-3014 · A holder of the stored-secret key ring and a database copy can sign for every Terraform repository

Live with R-TF-008 (TF-4). The private keys are sealed with the key ring every replica holds; whoever has both a copy of the database (a
dump, a backup, a replica's credentials) and the key ring opens each key and signs a `SHA256SUMS` of their choosing. Real only for an
attacker who also answers as the bound host to a client, because Terraform trusts whichever key the registry returns; the same holder
can already change what the repository serves. The Debian keys share it.

### H-3015 · The opened key of a publish stays in the replica's memory until the collector frees it

Live with R-TF-006 (TF-4). The publish opens the primary key for one signature; Go cannot overwrite the parsed key's private values, so
they stay in the replica's memory until they are collected. A reader of the process's memory (a core dump, a debugger, a swap file on a
node without encrypted swap) can find it; such a reader already holds the key ring of that replica (H-3014).
Live with TF-3, until TF-4. While the format stores modules alone it declares no signatures (signatures.md R-SIG-002), and the contract
asks such a format to answer `GateNone` for every item (R-SIG-063, kit check 18): a repository whose owner sets `onlyVerified`
(R-SIG-061) is accepted and still serves every module, unsigned as all modules are. TF-4 declares the provider signatures; from then on a
module archive is an artifact the gate judges, and the gate refuses it.

### H-3024 · A token the setup writes into the CLI configuration stays there

Live with TF-5, for a bound host with a port only. The snippet `terraform.configure.terraformrc` or `tofu.configure.tofurc` appends a
`credentials` block with the reader's token expanded to `~/.terraformrc` or `~/.tofurc`, mode `0600`. The file keeps the token after the
shell ends, until the reader removes the block or the token expires; a backup of the home or a second user with the reader's rights reads
it. A host on 443 takes `TF_TOKEN_<host>` instead and writes nothing. In a CI job the block is in the job's home and the token is revoked
as the job's last step; a job that fails before that step leaves the token valid until its lifetime ends (R-CI-016).
