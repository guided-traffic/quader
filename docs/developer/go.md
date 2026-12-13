# The Go format

The format `go` ([formats/go.md](../spec/formats/go.md)) will serve Go modules through the module proxy protocol. Built so far are its
rule libraries (GO-1): four leaves under `internal/formats/go/` that read a module path, a version, a `go.mod` and a module zip the way
the go command does, so that the format, its data port and its jobs read a module one way. They import golang.org/x/mod, never its `zip`
(which imports `os/exec`, refused by `CheckProcesses`, R-VULN-036), and declare themselves leaves in
[layers.go](../../internal/archtest/layers.go). The directory is `go`, a keyword: each leaf's package clause is its directory's name, and
the format's own package will have the clause `gomod` (Q-GO-1).

```mermaid
flowchart LR
  Z["zip of a publish (git archive)<br/>or of a fill (a module proxy)"] --> R["modzip.Read: modpath.Check, version.Check,<br/>untrusted.NewZip within the limits"]
  R --> K["the rules of x/mod/zip per file:<br/>prefix, clean, CheckFilePath, case folding, sizes;<br/>another module and vendor/ left out by the go line"]
  K --> M["gomodfile.Parse of the root go.mod:<br/>module line = the path; +incompatible only without"]
  M --> H["one pass over the kept files:<br/>h1: (dirhash.Hash1's lines), the README"]
  H --> W["WriteZip when Rewritten:<br/>files only, as zip.Create"]
```

| File | Responsibility |
|---|---|
| [modpath/modpath.go](../../internal/formats/go/modpath/modpath.go) | `Check` (`module.CheckPath`, at most 512 bytes); `Escape` and `Unescape` (`!` and the lower-case letter, one path one form), `EscapeVersion`, `UnescapeVersion`; `SplitMajor`; `Fold` and `Confused`, the case confusion a local repository refuses (Q-GO-2); `MatchPrefix`, the match of `GONOSUMDB` and `GOPRIVATE` (R-GO-003) |
| [version/version.go](../../internal/formats/go/version/version.go) | `Canonical` and `Check` (canonical, at most 128 bytes, `module.Check`'s agreement with the path, `+incompatible` only on v2 and up without a suffix); `CheckIncompatible` (Q-GO-7); `IsPseudo`, `IsPrerelease`; `Compare` and `Sort` (semver's precedence, the go command's sort); `SortKey`, the stored key of R-API-029 (R-GO-004) |
| [gomodfile/gomodfile.go](../../internal/formats/go/gomodfile/gomodfile.go) | `Parse` by `modfile.ParseLax`, as the go command reads a dependency's go.mod: the module line, `go`, `toolchain` (read from the syntax tree, which the lax parse passes over), requirements, retractions with their rationale, the `Deprecated:` paragraph; `Synthesize`, the go.mod of a module without one; `Hash`, `dirhash.Hash1` over the one file `go.mod` (R-GO-005) |
| [modzip/modzip.go](../../internal/formats/go/modzip/modzip.go) | `Read`: the rules of a module zip over `untrusted`'s reader, the go command's omissions, the root go.mod's checks, the `h1:` of the kept files and the README cut at 64 KiB; `Rewritten`, `LeftOut` and `WriteZip`, the zip of the kept files without folder entries (R-GO-005, Q-GO-23, Q-GO-24) |

**What is x/mod's and what is Quader's.** Paths, versions, their order, the go.mod parse, the file-name rule (`module.CheckFilePath`) and
a go.mod's hash are x/mod's functions called as they are. The zip rules are x/mod's `zip.checkFiles` and `checkZip` written again over
the bounded reader, because `zip` cannot be imported and reads files by name: the prefix, the clean and relative path, the case-folding
set, go.mod at the root, the bounds of 500 MiB and 16 MiB, the vendored-package rule of each Go version and the nested modules. The zip's
`h1:` is `dirhash.Hash1`'s algorithm over the SHA-256 of each file as the reader streams it, since `dirhash.HashZip` also opens a file by
name. Quader's own: a link is refused, not left out; the reader's bounds of entries and ratio (Q-GO-24); a go.mod that does not name the
module, or does not parse, refused; folder entries dropped (Q-GO-23).

**Errors.** `modzip.Read` returns an `*Error` (`errors.Is(err, ErrInvalid)`) that names the file below the module's root and the rule; a
bound of the reader is one too, with the reader's error under it (`untrusted.IsTooLarge`). A cancelled context and a failure of the
source pass through. The other leaves return errors under their own `ErrInvalid`. GO-2 maps them to one line of `text/plain` (Q-GO-8).

## Tests

| Tier | Package: what | Data | Package seconds (measured 2026-12-13; with `-race` as `make test` about 1.2 each) |
|---|---|---|---|
| Unit | `go/modpath`, `go/version`, `go/gomodfile`: tables of strings; the order against `semver.Sort` and the sort key's bytes for every pair (`TestR_GO_003_*`, `TestR_GO_004_*`, `TestR_GO_005_*`) | strings, two go.mod files inline | 0.3 for the three |
| Unit | `go/modzip`: zips built in the test, each also given to x/mod's `zip.CheckZip`, `zip.CreateFromDir`, `zip.Unzip` and `dirhash.HashZip`; the hostile cases (a path outside the prefix, case collisions, a file past its bound, more entries than the bound, a link, a file that inflates past its declared size, a ratio past 100:1) (`TestR_GO_005_*`) | zips of a few hundred bytes; 1 MiB of zeros deflated to about 1 KiB for the ratio, 64 KiB for the README's cut | 0.1 |
