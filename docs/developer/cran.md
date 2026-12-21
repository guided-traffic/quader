# The CRAN format

Status: the leaves are built (packages CRAN-1 to CRAN-3 of [cran-plan.md](../projektplan/plans/cran-plan.md)): R's DCF, names, versions
and dependencies, R's serialization, and the reader of a package file. No route, class or screen exists yet; the format itself starts with
CRAN-4. The requirements are in [spec/formats/cran.md](../spec/formats/cran.md).

Three facts to have in your head first:

- **R's code is the protocol.** Each leaf follows R 4.6.2's source (`src/main/dcf.c`, `base/R/version.R`, `tools:::.split_dependencies`)
  and is held to R's own answers, a table `testdata/make.R` wrote once with the pinned `r-base` image. No test runs R.
- **Read as R reads, or refuse.** The DCF reader gives the value R gives, folded or kept white; where R's reading could not be written
  back (a repeated field, a name outside printable ASCII, a " ." that ends a field) it refuses with the field and the line (Q-CRAN-38).
- **Render only what reads back.** `Record.Check` refuses every value R would read otherwise; every index Quader serves passes it
  (R-CRAN-005).
- **A package file is never extracted.** `pkgfile` streams it through the untrusted readers, digests every member and holds only the
  DESCRIPTION and the sums files; its sums hold as R's own check holds them, or it is refused (Q-CRAN-46).

## A package file through the leaves

```mermaid
flowchart LR
  f["package file<br/>pkgfile.Read"] --> d["DESCRIPTION bytes<br/>at most 1 MiB"]
  f --> s["SHA256, MD5<br/>held to the members"]
  d --> p["dcf.Parse<br/>KeepWhite: DescriptionKeepWhite()"]
  p --> r["dcf.Record<br/>fields as R reads them"]
  r --> v["version.Parse(Version)<br/>version.ValidName(Package)"]
  r --> dep["version.ParseDependencies<br/>Depends, Imports, LinkingTo, …"]
  r --> w["dcf.Writer<br/>an index's records"]
  w --> o["PACKAGES<br/>R reads back every field"]
```

| R's rule | What the leaf does |
|---|---|
| CR and CRLF end a line; CR CR is two | `crReader` maps them as `Rconn_fgetc` does |
| `#` at the start of a line is a comment | skipped, also inside a value |
| a folded continuation line loses its blanks; " ." is an empty line before the next line | the same; a " ." that ends a field is refused |
| `keep.white` fields keep their lines whole | `Options.KeepWhite`; `DescriptionKeepWhite()` is R's list |
| a repeated field keeps the last value | refused (Q-CRAN-3) |
| any bytes before `:` name a field | 1 to 128 bytes of printable ASCII without `:` |
| `1.0-2` = `1.0.2`, `1.2` = `1.2.0` | `Compare` part by part, missing parts 0; `SortKey` drops trailing zero parts |

## The files

| File | Responsibility |
|---|---|
| [dcf/dcf.go](../../internal/formats/cran/dcf/dcf.go) | `Reader` and `Parse`: R's DCF with the bounds of R-DEB-034 (512 fields, 1 MiB a field) and 1 MiB a DESCRIPTION; `*Error` names the line and the field |
| [dcf/render.go](../../internal/formats/cran/dcf/render.go) | `Record.Check`, `Append`, `Bytes` and `Writer`: continuation lines of one space, " ." for an empty line, a blank line between records |
| [version/version.go](../../internal/formats/cran/version/version.go) | `ValidName`, `Parse`, `Compare`, `Canonical` (as R prints a version), `SortKey` for `versionkey` |
| [version/deps.go](../../internal/formats/cran/version/deps.go) | `ParseDependencies`, `Condition.Holds` for the six operators, `Holds` over a name's conditions (Q-CRAN-39) |
| [rds](../../internal/formats/cran/rds) | R's serialization: Encode/Write of a Matrix (PACKAGES.rds) and an Archive (Meta/archive.rds) as R 4.6.2 writes them, gzip when served; Read, the strict reader (versions 2 and 3; gzip, bzip2, xz or none; Limits of 256 MiB, 3,000,000 nodes, depth 16); DecodeArchive, an upstream's archive from the value read |
| [pkgfile/pkgfile.go](../../internal/formats/cran/pkgfile/pkgfile.go) | `Read`, `ReadTar` (a stream), `ReadZip` (a spool): the one top directory, the members digested, `Package`; `ArchiveOf` by the extension; `*Error` with its `Rule` and `Member` |
| [pkgfile/built.go](../../internal/formats/cran/pkgfile/built.go) | `ParseBuilt`: R's version, platform, date and OS type; `Minor` is the binary tree's `<x.y>` |
| [pkgfile/encoding.go](../../internal/formats/cran/pkgfile/encoding.go) | the DESCRIPTION's values to UTF-8 from UTF-8, latin1 (as Windows-1252) and latin2 (Q-CRAN-47) |
| [pkgfile/sha256.go](../../internal/formats/cran/pkgfile/sha256.go) | `SHA256` and `MD5` held to the members as R's `checkSHA256sums` and `checkMD5sums` (Q-CRAN-46) |

`dcf` and `version` import `versionkey` and the standard library; `rds` imports `errs` and `untrusted` (the bounded xz reader);
`pkgfile` imports `errs`, `untrusted`, `dcf`, `version` and `x/text`'s charmap. All are leaves (`internal/archtest/layers.go`).

## A package file through `pkgfile`

| Rule | Refused when | `Rule` |
|---|---|---|
| the archive | it does not read: a damaged stream, a link, a name used twice, data after its end | `RuleArchive` |
| the bounds | 100,000 members, 2 GiB inflated; DESCRIPTION 1 MiB, `SHA256` and `MD5` 16 MiB each, `SHA256.sig` 64 KiB | `RuleBound` (413) |
| the layout | a member outside the one top directory, a name not clean or with a backslash, no `<pkg>/DESCRIPTION`, `Package` not the top directory | `RuleLayout` |
| the DESCRIPTION | R's DCF refuses it (Q-CRAN-38); `Package` or `Version` missing or not R's | `RuleDescription` |
| the encoding | another `Encoding`, a byte that is no character of it, a C1 control character | `RuleEncoding` |
| `Built` | not four parts, R's version, a platform triplet and `unix` or `windows`; a binary-only archive without it | `RuleBuilt` |
| the sums | a line not R's, a member missing, another size or sum, a file `SHA256` leaves out, `SHA256.sig` without `SHA256` | `RuleSums` |

Every rule but the bounds is a `422` for the upload (R-CRAN-007); the member's name is in `Error.Member`. The end of the context and a
failure of the source pass through unwrapped.

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit, `cran/dcf` | `TestR_CRAN_004_*`: the 29 cases of `testdata/cases/` against R's `read.dcf` in both modes, Parse's one record, the bounds by declared sizes, each refusal with its line. `TestR_CRAN_005_*`: the renderer's bytes R read back (`cases/rendered.dcf`), every case's records read back, each refusal, the writer | cases of a few hundred bytes; the bounds as strings of 1 MiB built in the test |
| Unit, `cran/version` | `TestR_CRAN_003_*`: R's answers for 25 versions, 22 pairs with all six operators, 14 names and 10 dependency fields; the keys' order; each refusal with its entry and byte | `testdata/*.txt`, under 3 KB |
| Unit and fuzz, `cran/rds` | `TestR_CRAN_005_MatrixRDS`, `TestR_CRAN_009_ArchiveRDS`, `TestR_CRAN_018_StrictReader`, `FuzzR_CRAN_018_StrictReader`; about 0.3 s | `testdata/*.rds`, 64 to 1,133 bytes |
| Unit, `cran/pkgfile` | `TestR_CRAN_004_*`: each kind built in the test, the three files of R's own tools, the encodings, every refusal with its rule and member, `Built`; `FuzzR_CRAN_004_ReadTar` and `FuzzR_CRAN_004_ReadZip` | archives under 2 KB built in the test; `testdata/real/`, 13 KB |

To renew R's answers after an R release, raise the image in the `testdata/make.R` files and run them as their header says; a changed line of
`answers.txt` is a change of R's rules to read before the leaf follows it. The `.rds` fixtures are written once by `rds/testdata/make.R` in
`r-base@sha256:f5160a35…` without network, and no test runs R; a re-run changes the MD5sum and ctime literals in `rds_test.go`.
`pkgfile/testdata/make.sh` builds `tinydep` (and the `tinyhello` it imports) from `testdata/src/` with `R CMD build --md5 --sha256` and
`R CMD INSTALL --build`, the second time with `R_PLATFORM_PKGTYPE=linux.binary.trixie-arm64`, in the same image with `--network none`.
