# Terraform modules: archives, identity and immutability

Status: built for the local class's modules ([R-TF-002 to R-TF-004, R-TF-010 and R-TF-011](../spec/formats/terraform.md)); the
developer view is [terraform.md](../developer/terraform.md). Providers, the signing key, the bound host, the download grant, remotes and
virtual repositories are specified on the same spec page and are not built; this page covers what runs.

Perspective: what a caller can put into a local Terraform repository through the upload route, what stands between an uploaded archive
and the stored rows, what a reader gets back, and what keeps a deleted version number from coming back. The mechanisms are the upload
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
 reader (Terraform, OpenTofu, curl): read on the module's path ──▶ the version list and the archive byte for byte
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

### H-3006 · The signature gate of a Terraform repository passes every module

Live with TF-3, until TF-4. While the format stores modules alone it declares no signatures (signatures.md R-SIG-002), and the contract
asks such a format to answer `GateNone` for every item (R-SIG-063, kit check 18): a repository whose owner sets `onlyVerified`
(R-SIG-061) is accepted and still serves every module, unsigned as all modules are. TF-4 declares the provider signatures; from then on a
module archive is an artifact the gate judges, and the gate refuses it.
