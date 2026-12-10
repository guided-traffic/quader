# Terraform modules: archives, identity, discovery and the download grant

Status: built for the local class's modules ([R-TF-002 to R-TF-005, R-TF-010 and R-TF-011](../spec/formats/terraform.md)); the
developer view is [terraform.md](../developer/terraform.md). Providers, the signing key, remotes and virtual repositories are specified on
the same spec page and are not built; this page covers what runs.

Perspective: what a caller can put into a local Terraform repository through the upload route, what stands between an uploaded archive
and the stored rows, what a reader gets back on a bound host and by path, what the URL of a module's archive gives whoever holds it, and
what keeps a deleted version number from coming back. The mechanisms are the upload
([upload.go](../../internal/formats/terraform/upload.go)), the archive reader ([archive.go](../../internal/formats/terraform/archive.go)
over [internal/formats/untrusted](../../internal/formats/untrusted)), the commit and removal hooks
([hooks.go](../../internal/formats/terraform/hooks.go)), the data port ([internal/formatdata/terraform](../../internal/formatdata/terraform/store.go))
and its reindex ([reindex.go](../../internal/formatdata/terraform/reindex.go)).

## The boundary

```
 publisher (person, CI job): a token of the repository's endpoint
      │ PUT upload/modules/<ns>/<name>/<system>/<version>, the archive as the body
      ▼
 upload: name and version grammar ──▶ spool ──▶ archive reader (names only, bounded, nothing extracted)
      │   ──▶ deploy on the module's path ──▶ ownership of the name ──▶ tombstone ──▶ stored number
      ▼
 commit transaction: package row lock, tombstone and number again, claim, generic version, tf_versions and tf_files
      │
      ▼
 reader (Terraform, OpenTofu, curl) with a token, on a host bound to the repository or by path
      │ GET /.well-known/terraform.json, versions, download: read on the module's path
      ▼
 204, X-Terraform-Get: the archive's absolute URL + qdr_exp, qdr_tid, qdr_sig (the token's grant; none for anonymous)
      │ GET without a credential; the grant is checked, then decided as the token's own read
      ▼
 the archive byte for byte
      │
      ▼
 the client extracts the archive and runs its HCL with the pipeline's credentials (outside Quader)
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
under the package row's lock. Nothing but the upload route writes a module: a copy, a move or a raw write through `/files/` is refused
in `OnCommit`, so no stored file lacks the row that names it.

**What a reader gets.** The archive is served byte for byte with the digest stored at the commit; a read needs `read` on the module's
path, as every format's read does.

## Discovery on a bound host

`/.well-known/terraform.json` is the only path the format declares at a host's root (`catalog.Facts.BoundPaths`). It answers only on a
host whose `host_roots` binds a Terraform repository, with that repository fixed; on any other host it is the `404` problem, so a host
bound to another format's repository is not opened to it. The document is a `read` of the bound repository, decided like every read: an
anonymous caller of a repository that is not public gets the `401` challenge and learns nothing about which repository the host serves.
The service path it names is the repository's full path, `/api/terraform/<project>/<key>/v1/modules/`, which every later request is
decided on as on the shared host.

## The download grant

Terraform and OpenTofu fetch the URL of `X-Terraform-Get` without their credential. The download answer is a `read` with the token; its
URL carries the token's grant ([R-EP-021](../spec/endpoints.md#r-ep-021--download-grant-a-tokens-short-lived-url-for-a-client-that-sends-no-credential)):
bound to the token, to the host and to the escaped path of that one archive, and valid until `qdr_exp`. Only the archive route takes a
grant (`DownloadGrant`); a grant on any other route is `401`. At use the grant is decided as the token's own request, so a revoked or
expired token, or a permission withdrawn since, ends it at once. An anonymous caller of a public repository and a session get the URL
without a grant, and a request a grant authenticated gets none either, so a grant never renews itself. The module path is drawn from the
grammar of R-TF-003 (letters, digits, `-`, `_`, `.`), so the escaped path the grant covers is the path the clients send. What the URL
gives whoever holds it is H-2961 below; how the grant's key is held is
[tokens-and-credentials.md](tokens-and-credentials.md#what-this-does-not-cover).

## Immutability and the tombstone

A version is never accepted again with other bytes: the same bytes are a repeat (`200`, nothing changes), other bytes are `409`
`terraform_version_exists`. Deleting the archive deletes the version and leaves a tombstone of the number with the digest that was
deleted; a tombstoned number is `409` `terraform_version_deleted` whatever the bytes, checked before the stored version, so a lock file
or a pipeline that pins the number never gets other bytes under it. The archive in the trash keeps the row; restoring it from the trash
brings the version back and clears its tombstone, and the purge of the trash deletes the row and keeps the tombstone. There is no other
way to clear a tombstone.

**The reindex.** `terraform-reindex` rebuilds the rows from the stored archives' paths ([R-TF-011](../spec/formats/terraform.md)): it
reads no archive, skips a tombstoned number and writes only what differs, so it cannot bring a deleted version back or change a stored
digest beyond the item's own.

## What this does not cover

### H-2961 · A download grant works for whoever holds its URL until it expires

Live with R-TF-005 (TF-3); real for a CI job that prints client logs at debug level or exports OpenTofu's traces, which
carry the URL (OpenTofu's install span records the full URL, `traceattrs.URLFull`; which Terraform log level prints it is not verified). Bounded by
`qdr_exp` (300 s by default) and by the token: a revoked or expired token ends every grant at once, and the grant reads only what the token
may read. The CI token's revocation at the job's end closes the window for a pipeline.

### H-3006 · The signature gate of a Terraform repository passes every module

Live with TF-3, until TF-4. While the format stores modules alone it declares no signatures (signatures.md R-SIG-002), and the contract
asks such a format to answer `GateNone` for every item (R-SIG-063, kit check 18): a repository whose owner sets `onlyVerified`
(R-SIG-061) is accepted and still serves every module, unsigned as all modules are. TF-4 declares the provider signatures; from then on a
module archive is an artifact the gate judges, and the gate refuses it.
