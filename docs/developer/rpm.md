# The RPM format

The format `rpm` ([formats/rpm.md](../spec/formats/rpm.md)) is not registered yet. Built so far are its rule libraries (RPM-3): four
leaves under `internal/formats/rpm/` that read an RPM package as rpm reads it, order versions as rpm orders them, write a repository's
metadata as createrepo_c 1.2.6 writes it and read and merge an upstream's metadata within bounds, so that the format, its data port and its
jobs read a package one way. They declare themselves leaves in [layers.go](../../internal/archtest/layers.go); of Quader's packages, `repodata` imports
`rpmfile`, `rpmver` and `formats/untrusted`, the other three none.

```mermaid
flowchart LR
  P["package bytes<br/>(an upload, a fill)"] --> R["rpmfile.Read: lead, signature header,<br/>header; every count and offset<br/>checked before it is used"]
  R --> E["repodata.Render: the three entries<br/>of the package, createrepo_c's rules"]
  E --> F["Entries.Compress: one zstd frame<br/>per entry"]
  F --> W["repodata.Writer: head frame, the<br/>package frames, tail frame"]
  W --> M["repodata.RepoMD: repomd.xml<br/>over the files' Data"]
  U["an upstream's repomd.xml<br/>and primary"] --> S["ReadRepoMD, ReadPrimary:<br/>streamed, bounded, one row per package"]
  S --> G["Merge, MergeUpdateinfo,<br/>MergeComps, MergeModules"]
```

| File | Responsibility |
|---|---|
| [rpmfile/rpmfile.go](../../internal/formats/rpm/rpmfile/rpmfile.go) | `Read`: the lead, the signature header and its padding, the header; the `Package` of the tags the metadata needs (identity, text, sizes, the six dependency kinds and the four weak ones, files, the newest ten changelog entries, the signature tags), the header's byte range; the bounds of R-RPM-003 as constants (R-RPM-003, Q-RPM-36, Q-RPM-37) |
| [rpmfile/header.go](../../internal/formats/rpm/rpmfile/header.go) | One header structure: the magic, the index read before the store, the store read as its bytes arrive, each entry's type, count, alignment and end, strings ended by NUL, a tag once, no two entries over the same bytes; the typed accessors |
| [rpmver/rpmver.go](../../internal/formats/rpm/rpmver/rpmver.go) | `Compare` (rpmvercmp with `~` and `^`), `EVR`, `ParseEVR`, `CompareEVR`, `EVR.String` (the epoch only when not zero), `ValidName` (R-RPM-004) |
| [repodata/render.go](../../internal/formats/rpm/repodata/render.go), [deps.go](../../internal/formats/rpm/repodata/deps.go) | `Render`: a package's `<package>` element of `primary.xml`, `filelists.xml` and `other.xml`, byte for byte as createrepo_c writes it; the dependency filters, the changelog rules, the text cleaning and the escaping (R-RPM-005) |
| [repodata/files.go](../../internal/formats/rpm/repodata/files.go) | `Frame`, `Writer` (a metadata file from its frames, its checksum and size), `Attached` (a group, module or advisory file), `RepoMD` (R-RPM-005) |
| [repodata/stream.go](../../internal/formats/rpm/repodata/stream.go) | `Decompress` by the location's suffix, `Limits`, the streaming reader over `encoding/xml` with its token, element, depth and namespace bounds (R-RPM-016, Q-RPM-38) |
| [repodata/upstream.go](../../internal/formats/rpm/repodata/upstream.go) | `ReadRepoMD` (checksum kinds, relative locations, one entry per type) and `ReadPrimary` (a `PackageRow` per package with the element's own bytes) (R-RPM-016) |
| [repodata/merge.go](../../internal/formats/rpm/repodata/merge.go) | `Merge` (a NEVRA once, the first member wins, a claimed name only from its owner), `MergeUpdateinfo`, `MergeComps`, `MergeModules` (R-RPM-019, R-RPM-020, Q-RPM-39, Q-RPM-40) |
| [rpmtest/rpmtest.go](../../internal/formats/rpm/rpmtest/rpmtest.go) | `Build` of a small package from a `Spec`, and `Header`, `Lead`, `Signature`, `FileOf` for hand-made broken ones; its payload is no cpio archive, so rpm installs none of them |

**What is rpm's and createrepo_c's and what is Quader's.** The header layout, the tag numbers and types, rpmvercmp and the name grammar
are rpm 6.1's. Which dependencies enter `primary.xml`, the `pre` mark, the `libc.so.6` entry, the epoch split, the primary files, the ten
changelog entries and the cleaning of text are createrepo_c 1.2.6's, read from its source and pinned by the goldens. Quader's own: the
bounds (64 KiB signature header, 32 MiB header, 1,000,000 entries and array items, 64 KiB strings), the refusal of a header two readers
could read differently (Q-RPM-36), MD5 refused in an upstream's `repomd.xml`, the bounds of an upstream's XML (Q-RPM-38), and the merge
keys of comps and modules (Q-RPM-39, Q-RPM-40).

**Errors.** `rpmfile.Read` returns an `*Error` (`errors.Is(err, ErrMalformed)`) naming the part (lead, signature, header) and the rule;
the readers of `repodata` return an `*Error` under `ErrInvalid` naming the file and the rule. A failure of the source passes through. The
format will map them to its answers (RPM-4).

## The fixtures

[testdata/](../../internal/formats/rpm/testdata/) holds one binary and one source package built by rpmbuild and the metadata createrepo_c
wrote for them (`createrepo/`, decompressed), with each package's `rpm -qp --queryformat` answer. They are rebuilt by
[make-fixtures.sh](../../internal/formats/rpm/testdata/make-fixtures.sh) in a Fedora image pinned by digest (rpm 6.1.0, createrepo_c
1.2.6), with a fixed `SOURCE_DATE_EPOCH`, build host and revision, so a rebuild changes only what a new tool version changes.

## Tests

| Tier | Package: what | Data | Package seconds (measured 2026-12-17) |
|---|---|---|---|
| Unit | `rpmfile`: the fixtures read as `rpm -qp` reads them, the header range against createrepo_c's, truncation, the bounds refused before the bytes are read (a counting reader), every tag rule, the test writer read back (`TestR_RPM_003_*`); `FuzzR_RPM_003_Read` with the fixtures and test packages as seeds | the two fixtures (9.4 and 11.1 KB), packages of a few hundred bytes | 0.19 |
| Unit | `rpmver`: rpm's own `tests/rpmvercmp.at` table (91 rows), the EVR order and string, the name grammar (`TestR_RPM_004_*`) | strings | 0.17 |
| Unit | `repodata`: the entries of both fixtures equal to createrepo_c's byte for byte, the frames read as one document, the dependency and text rules, `repomd.xml` (`TestR_RPM_005_*`); the upstream readers and their 14 hostile cases (`TestR_RPM_016_*`), `FuzzR_RPM_016_ReadPrimary`; the merges (`TestR_RPM_019_*`, `TestR_RPM_020_*`) | the fixtures and goldens (12.6 KB), documents of a few hundred bytes | 0.21 |
