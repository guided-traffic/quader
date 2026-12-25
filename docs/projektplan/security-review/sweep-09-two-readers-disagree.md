# Security review · sweep 9: Quader decides on one reading of a document and a client (or a second parser in Quader) takes another

Part of the [security review report](../SECURITY_REPORT.md). After the modules were read, the flaw classes their findings share
were named, and one reviewer per class searched the whole tree for further places of the same class, at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## The flaw class

Quader authorizes, names, filters or bounds by its own parse of a document and then serves the document, or the original bytes,
to a client whose parser reads it differently. Forms found: `encoding/json` into a struct matches member names without regard to
case and lets the last duplicate win, and `untrusted.UnmarshalJSON`/`CheckJSON` add no check, while the ecosystem's client reads
the exact name or the first; members kept as `json.RawMessage` (or unknown upstream members) are copied byte for byte into a
shared index beside the members Quader computed, including case variants of computed keys; an XML reader keeps the last
repetition of an element while the rewrite leaves the first in place; a pre-scan (zip central directory, JPEG markers, pickle,
tar) bounds its own walk and a second parser (`archive/zip`, `image/jpeg`) then reads more or other records; a file name that
splits two ways is decided on one reading; a field taken from the specification replaces a checked one; a looser second parser
on the Bastion than on the main installation. The correct sibling refuses duplicates and case variants and compares every field
of both readings: `jws.DecodeObject` for the JWS header, the conda shard reader, the NuGet package reader (`nupkg/scan.go`,
Q-NUGET-89: refuses a second end record, compares flags, method, sizes and data offset per entry), npm publish's own scan.

First seen in: [SR-022](module-08-os-and-infrastructure-formats.md#sr-022),
[SR-023](module-08-os-and-infrastructure-formats.md#sr-023), [SR-040](module-17-web-ui-and-untrusted-markup.md#sr-040),
[SR-063](module-01-http-edge.md#sr-063), [SR-111](module-07-language-formats.md#sr-111),
[SR-115](module-08-os-and-infrastructure-formats.md#sr-115), [SR-119](module-08-os-and-infrastructure-formats.md#sr-119),
[SR-120](module-08-os-and-infrastructure-formats.md#sr-120), [SR-194](module-17-web-ui-and-untrusted-markup.md#sr-194),
[SR-198](module-18-formats-added-later.md#sr-198), [SR-201](module-18-formats-added-later.md#sr-201),
[SR-261](module-02-authentication.md#sr-261), [SR-285](module-11-cryptography-and-signing.md#sr-285),
[SR-287](module-12-bastion.md#sr-287).

What the reviewer says it read: 50 sibling places listed; 33 read at the deciding function, 8 checked by grep only (Hex, Conan,
CRAN, RPM header, Go, PyPI index, Hugging Face remote, Bastion), 9 not read (NuGet remote, modelcheck, imagescan layout, the two
OpenPGP readers, avatar, the apk ADB reader against apk-tools, Maven metadata and jar, the already reported
RubyGems/Ansible/conda record readers, the signature and advisory documents); "Confirmed" covers the server path only, the
client behaviour each finding assumes was not run.

## Findings

4 Medium · 4 Low · 1 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-057](#sr-057) | Medium | Confirmed | A second info member of an upstream's classic conda index passes the base_url check and is served as stored |
| [SR-058](#sr-058) | Medium | Suspicion | The shared zip and tar readers take two names that differ only in letter case as two entries |
| [SR-059](#sr-059) | Medium | Confirmed | A plain RPM remote serves an upstream primary whose packages name an xml:base, and its own rows skip them |
| [SR-060](#sr-060) | Medium | Suspicion | An upstream's v3 apk index keeps its pkgname-spec, on a remote and as the first holder of a virtual's merge |
| [SR-238](#sr-238) | Low | Confirmed | A .vsix is held to its namespace by a case-insensitive, last-wins reading of package.json |
| [SR-239](#sr-239) | Low | Confirmed | A Cargo remote serves an upstream's index lines as they came and decides each by a case-insensitive reading |
| [SR-240](#sr-240) | Low | Confirmed | An npm remote checks a version entry's name and version on a case-insensitive reading and serves the entry's own |
| [SR-241](#sr-241) | Low | Suspicion | A Composer remote passes an upstream entry's transport-options and its kin beside the dist Quader wrote |
| [SR-317](#sr-317) | Info | Confirmed | A pub remote decides a version on the entry's version and serves the upstream's pubspec, which names its own |

<a id="sr-057"></a>

### SR-057: A second info member of an upstream's classic conda index passes the base_url check and is served as stored

- **Severity / CWE:** Medium / CWE-436
- **Status:** Confirmed for the server path (read: `PrepareFill`, `checkClassic`, `Reader.Next`, `topMember`,
  `handleRemoteRepodata`, `writeFilteredClassic`, `Rewrite`). Not run: that conda takes the last of two `info`
  members (Python's `json` does) and reads `info.base_url` (CEP-15; the spec's own H-4103 says it does), and that
  mamba's reader takes the first of two `base_url` members of one object.
- **Fixed:** 2026-12-24, by the change "a conda channel whose index sends clients to another server for its packages is
  recognised wherever the index says so" (package SRF-CONDA-2; R-CONDA-007, R-CONDA-012, R-CONDA-013, R-CONDA-018, Q-CONDA-79,
  Q-CONDA-80). A classic index is read to its end before it is stored: a `base_url`, `url` or `urls` that is not empty, at any
  depth, or a second `info` is refused with 502 `upstream_error`, which names the member and its place; the stored copy stays
  served. A shard is held to the same rule, and an index Quader builds leaves such a record out. Run by the builder with conda
  26.9.4, mamba 2.9.0 and 2.10.0 and pixi 0.87.0, about 50 cases: which form a client follows differs from client to client and
  from version to version, so one rule refuses them all. Of 36 indexes and 22 shards of the public channels none is refused.
  Measured by the builder: conda-forge's `linux-64` takes 1.9 to 2.0 s of one core. What stays is H-4103: a channel that needs
  such an address is not served. An uploaded package brings none into a channel of Quader's own since SRF-CONDAPLACE-1
  (Q-CONDA-4620).
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/conda/remote.go:371` (`checkClassic`, the loop at line 378, the check at 388),
  `remote.go:319` (`PrepareFill`), `remote.go:432` (`Rewrite`: a classic index is returned unchanged);
  `internal/formats/conda/repodata/repodata.go:194` (`topMember`: the refusal of a second `info` at line 201, the
  struct decode at line 211); `internal/formats/conda/handlers_remote.go:154` (`handleRemoteRepodata`, the copy of
  the stored bytes at line 223)
- **Description:** A conda remote refuses an upstream classic index whose `info` names a `base_url`, because "a
  client would fetch its files from that base and not from Quader" (Q-CONDA-43, H-4103). The check has two holes,
  and the stored bytes are what an unfiltered caller of a remote without delivery rules is sent
  (`io.Copy(w, rc)`).
  1. `checkClassic` reads the document only "until its info is read": `for !cr.InfoRead() { cr.Next() }`. With
     `info` first, as conda-index writes it, the loop ends at the first record. The reader would refuse a second
     top-level `info` ("names info twice"), but it never gets there. A document that holds a harmless `info`
     first and, behind its records, a second `info` with a `base_url` passes. A client that keeps the last of two
     members reads the second.
  2. The `info` that is read goes through `untrusted.UnmarshalJSON` into `struct{ Subdir, BaseURL }`. Two
     `base_url` members in the one `info`, the first with an address and the last empty, read as empty. A client
     that keeps the first reads the address.
  The paths that write the index anew are sound: `writeFilteredClassic`, the build under delivery rules and the
  virtual's merge read the whole document through `repodata.Reader`, which refuses the second `info`, and write
  an `info` of their own.
- **Trigger condition:** The upstream of a conda remote, or whoever answers in its place (conda channels are not
  signed), serves such a `repodata.json` or `repodata.json.zst`. No credential on Quader. The remote has no
  delivery rule, and the caller reads the whole repository (no per-name filter): the default.
- **Impact:** Clients of the remote fetch every package from a host the upstream names instead of through Quader:
  past the hold to the record's SHA-256 and size, the malware and vulnerability gates, the stored copy, the audit
  and the egress the installation allows. It is the case the `502` of H-4103 exists to prevent.
- **Fix recommendation:** Read the whole document in `checkClassic` (the reader streams; a remote's file lookup
  already scans it), so that a second `info` is refused, and read `info` with a reader of exact names that
  refuses a member named twice.
  ```go
  for { if _, err := cr.Next(); errors.Is(err, io.EOF) { break } else if err != nil { return invalidUpstream(...) } }
  ```
- **Regression test:** `internal/formats/conda`: `checkClassic` over (a) `info`, one record, a second `info` with a
  `base_url`, and (b) one `info` with `base_url` twice; both answer `502`. Bytes, microseconds.
- **Dependencies:** [SR-023](module-08-os-and-infrastructure-formats.md#sr-023),
  [SR-194](module-17-web-ui-and-untrusted-markup.md#sr-194) (one strict reader of member names serves both); Q-CONDA-43, H-4103,
  R-CONDA-013

<a id="sr-058"></a>

### SR-058: The shared zip and tar readers take two names that differ only in letter case as two entries

- **Severity / CWE:** Medium / CWE-436 (CWE-178)
- **Status:** Suspicion. Verified: both readers key their duplicate check on `path.Clean` of the name as written;
  `vsix.member` and the other manifest readers pick a member by its exact name; the NuGet reader, the Go module
  zip reader and npm's tarball reader refuse the case. Not verified: what each client does with such an archive
  (VS Code's extraction writing both entries to one file on Windows and macOS is the reviewer's knowledge of
  `vs/base/node/zip.ts`, not checked here).
- **Fixed:** by two changes. 2026-12-23, for a `.vsix`, by the change "a VS Code extension whose archive could unpack to another
  package.json than the one Quader checked is refused" (package SRF-VSX-1; R-ARCH-028, R-VSX-014, R-VSX-028, Q-ARCH-1586,
  Q-VSX-118). A publish and a remote's download refuse an archive in which another entry could take the place of
  `extension/package.json` or `extension.vsixmanifest`: another letter case, a backslash, a missing slash, an Info-ZIP Unicode
  Path field. The builder ran it with code-server 4.151.0 and eight files: the later entry replaced the one Quader had checked.
  Of 30 popular extensions of open-vsx.org the new rules refuse none. Two different names an entry gets from such fields are
  refused in every zip. Found beside it, and older: H-4917, an extension whose `package.json` is above 1 MiB is refused, GitLens
  among them (SRF-VSXMEMBER-1). 2026-12-24, for PyPI, Cargo, pub, CRAN, Composer, Helm, Ansible and Conda, by the change "a
  package whose metadata file has a twin that differs only in letter case is refused in every format" (package SRF-ARCHIVE-1;
  R-ARCH-028, Q-ARCH-1586, and the rule of each format's page): the member a format reads by its name has one spelling, and an
  archive with a second one is refused at the upload. Other files may still differ in letter case alone, against the
  recommendation below, which would refuse real packages. At a remote's fill only CRAN, Conda and Ansible answer 502; the other
  remotes store the file without its facts or read no archive there. npm, NuGet and Go refused such a twin before. Read by the
  builder with the old and the new reader: about 2,650 real packages of the eight formats, none refused by the new rule and each
  read the same. What stayed then, an entry below one of the archive's own links (H-4988), is refused at every upload since
  SRF-TARLINK-1, landed the same day, and at the fill of a remote but PyPI's and Helm's (Q-ARCH-1597).
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/untrusted/zip.go:541-549` (the key of `c.names`),
  `internal/formats/untrusted/tar.go:275-282` (`admit`, the key of `t.names`); a reader that depends on it:
  `internal/formats/vsx/vsix/vsix.go:125-135` (`member`: `e.Name == name`). The siblings that fold:
  `internal/formats/nuget/nupkg/nupkg.go:72` (`foldKey`), `internal/formats/go/modzip/modzip.go:269-272`
  (`foldSet`), `internal/formats/npm/tarball/tarball.go:452` ("differs from package.json only in letter case")
- **Description:** Both readers promise to refuse "what two readers could resolve differently: a name used twice".
  `extension/package.json` and `extension/Package.json` are two names to them. A client that unpacks onto a file
  system that ignores case (Windows, macOS by default; macOS also ignores the Unicode normalization form) writes
  both to one file, and the later entry wins. Quader reads the member with the exact name; the client ends with
  the other one on disk. For a `.vsix` that is the document the editor takes the extension's identity from at
  every start: the publish authorizes the namespace of the member Quader read, and the editor's own comparison
  of the archive's `package.json` with the gallery's identity reads the exactly named member too, then unpacks.
  The same holds for every reader of the 24 `NewZip` and the `NewTarGz` call sites that picks its manifest by
  name (`composer.json`, `METADATA`, `Chart.yaml`, `pubspec.yaml`, `Cargo.toml`, `MANIFEST.json`,
  `info/index.json`, `DESCRIPTION`): what Quader inspected, recorded and showed is not the file the client keeps.
- **Trigger condition:** A holder of `deploy` on a repository of a format that reads its archives through the
  shared readers (or an upstream behind a remote) sends an archive with a second member whose name differs from
  the manifest's only in case, placed after it. The client unpacks on a case-insensitive file system.
- **Impact:** For VS Code extensions (if the editor unpacks so): an extension published under a namespace the
  uploader holds runs under the ID of another publisher's extension, which the namespace rule, the claims and
  the shadowing check exist to prevent; an ID decides an extension's stored secrets and state. For the other
  formats: the metadata Quader holds of an archive (dependencies, scripts, license) is not what is installed.
- **Fix recommendation:** Fold the key of the duplicate check in both readers (`strings.ToLower` after
  `norm.NFC`, as `foldKey` of the NuGet reader does), refused as "used by two entries". Then drop the special
  cases of the NuGet, Go and npm readers.
- **Regression test:** `internal/formats/untrusted`: `NewZip` and `NewTarGz` over two entries `a/B.txt` and
  `a/b.txt` answer `Refused`; `internal/formats/vsx/vsix`: `Read` of a `.vsix` with `extension/Package.json`
  beside `extension/package.json` is refused. Bytes, microseconds.
- **Dependencies:** [SR-040](module-17-web-ui-and-untrusted-markup.md#sr-040) (same file, one change to the scan); R-ARCH-028,
  Q-NUGET-89

<a id="sr-059"></a>

### SR-059: A plain RPM remote serves an upstream primary whose packages name an xml:base, and its own rows skip them

- **Severity / CWE:** Medium / CWE-436
- **Status:** Confirmed for the server path (read: `Rewrite`, `PrepareFill`, `snapshotChecksum`, `parsePrimary`,
  `remoteRow`, the virtual's rule at `virtual_build.go:454`). Not run: that dnf and zypper fetch a package from the
  `xml:base` of its `location` (it is what `createrepo_c --baseurl` writes it for).
- **Fixed:** by three changes. 2026-12-24, by the change "an RPM repository whose metadata send dnf to another server is refused
  instead of passed on" (package SRF-RPMBASE-1; R-RPM-015, R-RPM-016, R-RPM-019, Q-RPM-212, Q-RPM-213). A `repomd.xml` or a
  metadata file whose location has an `xml:base`, or is an address, is refused with 502 `upstream_error` and not stored; the
  stored snapshot stays served. The builder ran dnf 4.20.0, dnf5 and zypper 1.14.102 against a bare repository. Rocky,
  AlmaLinux, CentOS Stream, Fedora 43, EPEL 10, Tumbleweed and Docker CE were read once each and none is refused. Files stored
  before are not examined again; a repository built with `--baseurl` is not served (H-4986). 2026-12-24, for the zchunk lists
  (`primary_zck` and its two siblings), by the change "the package lists Fedora serves in the zchunk format are examined like
  every other, and one that sends dnf to another server is refused" (package SRF-RPMZCK-1; R-RPM-016, R-RPM-019, Q-RPM-214,
  Q-RPM-215; H-4987 closed). A bounded reader takes what `createrepo_c` and `zck` write by default and refuses the rest of the
  format; metadata compressed as `.lzma` are refused too. The builder read the lists of Fedora 43, its updates and Rawhide once:
  each decompresses to the `open-checksum` of its `repomd.xml`, and none is refused. 2026-12-24, for the two forms against each
  other, by the change "an RPM repository whose zchunk package list is another list than its plain one is no longer passed on
  unnoticed" (package SRF-RPMZCKSAME-1; R-RPM-015, R-RPM-016, Q-RPM-216). Where a root names both forms of `primary`, the text
  of each is held at its fill to one checksum the root states; the form that is another text is 502 with the reason and not
  stored. The builder ran dnf5 5.4.6 through a remote of Fedora 45 and its updates, and 20 of 20 files of ten Fedora roots pass.
  What stays is H-5002: a form stored while no snapshot held it is served as stored. The SQLite form of the lists is passed on
  unread, held to its checksum; no client Quader serves reads it (H-5022, Q-RPM-217, package SRF-RPMPRIMARYDB-1).
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/rpm/remote.go:176` (`Rewrite`: unchanged), `remote.go:116` (`PrepareFill`: the
  checksum only), `remote.go:158` (`snapshotChecksum`: an entry with a base is passed over);
  `internal/formatdata/rpm/remote_parse.go:190` (`parsePrimary`), `remote_parse.go:265-272` (`remoteRow`: "ok is
  false for ... a location below another base"); the rule a virtual has: `internal/formatdata/rpm/
  virtual_build.go:386` and `:454`
- **Description:** A virtual RPM repository leaves out a remote member's package whose `location` has an
  `xml:base`, because the base "sends clients past the virtual: its patterns, claims and gate would not apply"
  (Q-RPM-38, R-RPM-016). A remote addressed directly has no such rule. Its `repomd.xml` and every metadata file
  are served as the upstream wrote them, held to their checksum only. The parse job reads the same `primary` and
  drops each package with an `xml:base` from its rows, so the package lists, the shadowing check, the advisories
  and the digest check of a fill never see it, while the client that reads the served `primary` fetches it from
  the base. The same holds one level up: a `data` entry of `repomd.xml` with an `xml:base` gets no checksum hold
  (`d.LocationBase == ""`) and is still served to the client inside the snapshot's `repomd.xml`.
- **Trigger condition:** The upstream of an RPM remote (signed by its key where `rpm.upstreamKeys` is set) writes
  `xml:base` on package locations or on a `data` entry. No credential on Quader.
- **Impact:** Packages are fetched from a host the upstream names: past Quader's delivery rules, malware gate,
  digest hold, audit and cache. The remote's screens list the root without those packages.
- **Fix recommendation:** Decide it once for both classes: refuse a root whose `repomd.xml` or `primary` names an
  `xml:base` (as conda's H-4103 does, `502` with the reason), or serve such a root from a build that drops the
  attribute, as the virtual's `Relocate` does.
- **Regression test:** `internal/formatdata/rpm`: `parsePrimary` over a primary with one `xml:base` package fails
  the root (or records it as refused); integration `rpmremote`: the stub's primary with a base answers `502`.
  Kilobytes, milliseconds.
- **Dependencies:** [SR-119](module-08-os-and-infrastructure-formats.md#sr-119) (the same attribute, the virtual's side);
  R-RPM-016, Q-RPM-38

<a id="sr-060"></a>

### SR-060: An upstream's v3 apk index keeps its pkgname-spec, on a remote and as the first holder of a virtual's merge

- **Severity / CWE:** Medium / CWE-436
- **Status:** Suspicion. Verified: no code of the remote reads `PkgnameSpec`; the remote serves the index "byte for
  byte"; the merge takes the first holder's value and writes it under the virtual's signature. Not verified: that
  apk 3 treats a `pkgname-spec` that holds `://` as an absolute address (the reviewer's memory of `apk-mkndx(8)`
  and `database.c`), and how it resolves `..` in a relative one.
- **Fixed:** 2026-12-24, by the change "an Alpine or OpenWrt package index that sends apk to another server is refused" (package
  SRF-APKSPEC-1; R-APK-015, R-APK-017, R-APK-018, Q-APK-84). An index whose `pkgname-spec` leaves its directory or names another
  server is refused with 502 `upstream_error` and the reason, after the signature check, at a remote's fill, in the connection
  test and for a member of a virtual repository; the stored index stays served. The suspicion held: run by the builder with
  apk-tools 3.0.12, apk read the index from one port and fetched the package from another. With `../../../elsewhere/` it stays
  on the same server. Read with the preset keys, 17 real indexes with 139,517 entries (Alpine 3.25 and edge, OpenWrt 25.12.6):
  none is refused. Not run: OpenWrt's own apk 3.0.5. What stays: the connection test and the tab Downloads word the refusal as
  that of a broken document (SRF-APKSTAGE-1, SRF-REFUSEDDOC-1).
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/apk/remote.go:166-194` (`PrepareFill`: `verifyIndex`, entries only),
  `remote.go:327` (`Rewrite`), `internal/formats/apk/handlers_remote.go:20-45` (`serveRemoteIndex`);
  `internal/formats/apk/merge.go:126-128` (`spec = f.v3.PkgnameSpec`), `merge.go:159` (`adb.WriteIndex`);
  `internal/formats/apk/adb/decode.go:112` (the value is read as a blob, no rule)
- **Description:** Quader's rows and gates take a package of a v3 index at `<dir>/<name>-<version>.apk` below the
  remote. The client takes it where the index's `pkgname-spec` says. The value is the upstream's, and nothing
  holds it to a path below the directory: not at the fill, not when the index is served, and not when a virtual
  repository makes a remote member's value the one of its merged `Packages.adb` and signs it with its own key.
- **Trigger condition:** The upstream of an apk remote (the holder of a key of `apk.upstreamKeys` where set)
  writes a `pkgname-spec` that is an absolute address or leaves the directory. Clients are apk 3 reading the v3
  index.
- **Impact:** If apk reads it so: every package of the directory is fetched from the address the upstream names,
  past Quader's gates, rules, audit and cache; through a virtual repository also under Quader's signature.
- **Fix recommendation:** In `verifyIndex` (and so in the merge) accept only a `pkgname-spec` that is empty or a
  relative pattern without `://`, `..`, a leading `/` and a backslash; `502` with the reason otherwise.
- **Regression test:** `internal/formats/apk`: `verifyIndex` of an ADB index written with
  `PkgnameSpec: "https://example.invalid/${name}-${version}.apk"` is refused; the merge with such a first holder
  is refused. About 1 KiB, milliseconds.
- **Dependencies:** [SR-115](module-08-os-and-infrastructure-formats.md#sr-115) (same reader); R-APK-015, R-APK-018

<a id="sr-238"></a>

### SR-238: A .vsix is held to its namespace by a case-insensitive, last-wins reading of package.json

- **Severity / CWE:** Low / CWE-436
- **Status:** Confirmed for the server path (read: `readPackage`, `Disagreements`, `Against`, `identify`, `store`,
  `deployTarget`, the two fills). Not run: the editor's side. Current VS Code compares the archive's
  `package.json` with the gallery's identity before it installs from a gallery and refuses a difference (the
  reviewer's knowledge); an older editor, another Open VSX client or an install from the downloaded file does not.
- **Fixed:** 2026-12-23, with SR-058, by the change "a VS Code extension whose archive could unpack to another package.json than
  the one Quader checked is refused" (package SRF-VSX-1; R-VSX-014, R-VSX-028, Q-ARCH-1587, Q-VSX-118): `package.json` is read
  by exact names, as the editor reads it, and a file that names its publisher, name, version or engines twice is refused, as is
  a manifest with two `Metadata` or two `Identity` elements.
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/vsx/vsix/vsix.go:140-174` (`rawPackage`, `readPackage`), `:210-235`
  (`rawManifest`: one `Identity` struct); `internal/formats/vsx/vsix/compare.go:35` (`Disagreements`), `:80`
  (`Against`); `internal/formats/vsx/checks.go:69-104` (`identify`); `internal/formats/vsx/publish.go:99-103`
  (`store`: `Authorize` on the manifest's ID); `internal/formats/vsx/fill.go:197`, `:295`
- **Description:** A publish takes the extension's ID from `extension.vsixmanifest` and requires `package.json` to
  name the same publisher, name and version (R-VSX-028); a fill requires both members to name what was asked for
  (R-VSX-014). `package.json` is read with `untrusted.UnmarshalJSON` into a struct, so `Publisher` counts for
  `publisher` and the last of two members wins. A `package.json` with `"publisher":"a","name":"x"` and, after
  them, `"Publisher":"b","Name":"y"` agrees with a manifest of `b.y`; the deploy decision, the ownership rule and
  the shadowing check run on `b.y`. An editor reads `publisher` and `name` exactly and runs the extension as
  `a.x`. The manifest's reader has the same shape (a second `Identity` or `Metadata` element fills the same
  struct; a prefixed `x:Publisher` attribute counts for `Publisher`); no client reading of it was found that
  differs.
- **Trigger condition:** A holder of `deploy` on any namespace of a VS Code extension repository, or the upstream
  of a remote. The victim installs with a client that does not compare the archive with the gallery.
- **Impact:** The check that binds the archive to the namespace the caller may write does not bind what the editor
  reads. Bounded by the editor's own comparison where it exists.
- **Fix recommendation:** Read `package.json` with exact member names and refuse a member named twice or one that
  equals `publisher`, `name` or `version` under case folding; read the manifest's `Metadata` and `Identity` as
  slices and refuse two, as `pom.rawProject` does.
- **Regression test:** `internal/formats/vsx/vsix`: `Read` of a `.vsix` whose `package.json` holds `publisher` and
  `Publisher` is refused; one with two `Identity` elements is refused. Bytes, microseconds.
- **Dependencies:** [SR-194](module-17-web-ui-and-untrusted-markup.md#sr-194) (this is its example caller, traced to the
  decision); [SR-058](#sr-058); R-VSX-014, R-VSX-028

<a id="sr-239"></a>

### SR-239: A Cargo remote serves an upstream's index lines as they came and decides each by a case-insensitive reading

- **Severity / CWE:** Low / CWE-436
- **Status:** Confirmed for the server path (read: `ParseLine`, `readLine`, `handleRemoteIndex`, `appendHeld`,
  `memberPart`, `firstPerVersion`, the download's gate by path). Not run: that Cargo reads `vers` exactly, skips a
  line it cannot parse and keeps the last line of a version (the reviewer's knowledge of its index reader).
- **Fixed:** 2026-12-25, by the change "a Cargo or npm remote decides a version on the same reading of the upstream's document
  that the client has" (package SRL-JSONMEMBERS-1; R-CARGO-016, Q-CARGO-740). The members of an index line are read by their
  exact names, each once; a line that names one twice is left out. A unit test holds it.
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/cargo/index/line.go:119-131` (`ParseLine`: `untrusted.UnmarshalJSON` into
  `Line`), `internal/formats/cargo/remote_index.go:70-88` (`readLine`), `:136-139` (`body.Write(l.raw)`);
  `internal/formats/cargo/virtual.go:184-230` (`memberPart`: `rules.Set.Decide(canonical, l.vers)`, `Line:
  string(l.raw)`), `:263` (`firstPerVersion`)
- **Description:** A line of an upstream's index file is read into a struct and, when it passes, written to the
  client byte for byte. A line with `"vers":"2.0.0"` and, after it, `"Vers":"1.0.0"` is version 1.0.0 to the
  delivery rules, the caller's read, the yank record and the virtual's per-version source rule, and version
  2.0.0 to Cargo. The same holds for `name`, `cksum`, `yanked` and `deps`. The download is safe: it is decided
  on the version of its path and on Quader's reading of the line, so the bytes of a version a rule holds back
  are not served. What leaks through is the index: a held-back or unreadable version is listed to the client,
  and in a virtual repository a remote member's line can stand, in Cargo's reading, for a version a local member
  holds, after the local line, so that Cargo takes the remote's checksum and dependencies for it and the local
  crate no longer verifies.
- **Trigger condition:** The upstream of a Cargo remote. For the second effect the remote is a member of a virtual
  repository beside a local member that holds the crate, and no claim keeps the name from the remote.
- **Impact:** A delivery rule or a narrower read does not hide a version from the index; a remote member can make
  a local member's version fail to install through the virtual repository. No content passes a gate.
- **Fix recommendation:** In `readLine` walk the line's top-level members once, refuse a member named twice and
  one that equals a member of `Line` only under case folding (the line is left out, as an unreadable one is).
- **Regression test:** `internal/formats/cargo`: `readIndex` over a line with `vers` and `Vers` reads no line of
  it. Bytes, microseconds.
- **Dependencies:** [SR-194](module-17-web-ui-and-untrusted-markup.md#sr-194); R-CARGO-015, R-CARGO-016, R-CARGO-019

<a id="sr-240"></a>

### SR-240: An npm remote checks a version entry's name and version on a case-insensitive reading and serves the entry's own

- **Severity / CWE:** Low / CWE-436
- **Status:** Confirmed for the server path (read: `Check`, `readVersions`, `Parse`, `Entry`, `Full`,
  `Abbreviated`, `merge.Do` to line 140, `BeforeArtifactWith`). Not verified: what an npm client does with an
  entry whose `name` or `version` is not the one it asked for.
- **Fixed:** 2026-12-25, by the same change as SR-239 (package SRL-JSONMEMBERS-1; R-NPM-024, Q-NPM-850). The members of a
  package document are read by their exact names, a document that names one of them twice is refused while the stored one stays,
  and each list beside its versions holds at most 100,000 entries. Unit tests hold it.
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/npm/remote/check.go:52-58` (`versionEntry`), `:201-214` (`readVersions`: the
  struct decode, `isString(e.Version, v)`, `isString(e.Name, name)`), `:216` (`dist`);
  `internal/formats/npm/remote/rewrite.go:50-78` (`Entry`: a map of exact names), `:39` (`abbreviatedFields`)
- **Description:** R-NPM-024 refuses an upstream document in which an entry's `version` is not its key or its
  `name` is not the package. The top level is walked by exact names, each entry is decoded into a struct. An entry
  with `"name":"other"` and, after it, `"Name":"<the package>"` passes; the rendering decodes the entry into a map
  and writes `name` as the upstream wrote it (the abbreviated form picks `name` and `version` by exact name and
  drops the variant). The same holds for `version`, and for `dist`: the integrity Quader records comes from the
  last of `dist` and `Dist`, the client's from `dist`. The tarball address is safe (the rendering sets
  `dist.tarball` by exact name), and the tarball is decided on its path. A second top-level `versions` object is
  read two ways inside Quader: `Check` records the versions of the last one, `Parse` serves the union; a version
  of the first object alone is listed and answers `404`.
- **Trigger condition:** The upstream of an npm remote, alone or as a member of a virtual repository.
- **Impact:** The two identity checks of R-NPM-024 do not hold for the document the client reads. No tarball
  passes a gate by it.
- **Fix recommendation:** Decode an entry in `readVersions` as `Entry` does (a map of exact names), refuse a member
  that equals `name`, `version` or `dist` only under case folding, and refuse a second `versions` member in
  `Check` and `Parse`.
- **Regression test:** `internal/formats/npm/remote`: `Check` of a document whose entry holds `name` and `Name`
  answers `npm_invalid_upstream_document`; one with two `versions` members too. Bytes, microseconds.
- **Dependencies:** [SR-108](module-07-language-formats.md#sr-108) (same functions); R-NPM-024, R-NPM-027

<a id="sr-241"></a>

### SR-241: A Composer remote passes an upstream entry's transport-options and its kin beside the dist Quader wrote

- **Severity / CWE:** Low / CWE-436
- **Status:** Suspicion. Verified: `rewriteEntry` drops `source` and `notification-url` only; a local's entry
  drops five keys "no repository may set" (`entry.kept`, Q-COMPOSER-15). Not verified: that Composer applies an
  entry's `transport-options` (TLS and HTTP options) to the download of its dist; the spec lists the key among
  those its loader reads.
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/composer/rewrite.go:264-275` (`rewriteEntry`),
  `internal/formats/composer/entry/entry.go:29-40` (`kept`, the list a local keeps)
- **Description:** A remote replaces an entry's `dist` with Quader's address and leaves "everything else ... as the
  upstream wrote it" (Q-COMPOSER-19). Among everything else are `transport-options`, `installation-source` and
  `default-branch`, which the local class refuses to carry because no repository may set them. They change how
  the client reads the entry Quader computed: with `transport-options` the upstream chooses the options of the
  request that fetches the archive from Quader.
- **Trigger condition:** The upstream of a Composer remote writes those keys into a version's entry.
- **Impact:** If Composer applies them: the client fetches Quader's archive, with its Quader credential, under TLS
  settings the upstream chose (peer verification off, another CA file).
- **Fix recommendation:** Drop the same keys in `rewriteEntry` that `kept` leaves out of a local's entry.
- **Regression test:** `internal/formats/composer`: `renderRemote` of an entry with `transport-options` writes none.
  Bytes, microseconds.
- **Dependencies:** none of the findings; Q-COMPOSER-15, Q-COMPOSER-19

<a id="sr-317"></a>

### SR-317: A pub remote decides a version on the entry's version and serves the upstream's pubspec, which names its own

- **Severity / CWE:** Info / CWE-436
- **Status:** Confirmed for the server path (read: `readUpstreamEntry`, `rewriteListing`, `appendEntry`). Not run:
  that the pub client takes a version's number and name from the entry's `pubspec`, not from its `version`.
- **Fixed:** 2026-12-25, by the change "a pub remote no longer lists a version whose pubspec names another package or another
  version" (package SRI-PUBLISTING-1; R-PUB-014, R-PUB-015, Q-PUB-310). The one entry is left out, not the listing. A unit test
  holds it. Its builder read eight listings of pub.dev with 1,412 versions once: none is left out.
- **Module:** Sweep: Quader decides on one reading of a document and a client (or a second parser in Quader) takes
  another
- **Location:** `internal/formats/pub/rewrite.go:120-151` (`readUpstreamEntry`: `pubspec` kept raw, never read),
  `:176` (`Pubspec: e.pubspec`), `internal/formats/pub/listing.go:127`
- **Description:** The listing a remote serves is rendered by Quader, with the upstream's `pubspec` object of each
  version copied in. The delivery rules, the caller's read, the order and `latest` use the entry's `version`; the
  `pubspec` carries a `name` and a `version` of its own that nothing compares with the entry. The archive is safe:
  its address is Quader's for the entry's version and a fill holds the archive's `pubspec.yaml` to that version.
- **Trigger condition:** The upstream of a pub remote lists an entry whose `pubspec` names another version.
- **Impact:** A client resolves a version number the rules did not decide; the bytes it gets are the ones Quader
  decided. An upstream gains nothing it could not do by mislabelling the archive itself.
- **Fix recommendation:** In `readUpstreamEntry` read `name` and `version` of the `pubspec` (exact names, each once)
  and leave out an entry where they are not the listing's name and the entry's version.
- **Regression test:** `internal/formats/pub`: `readUpstreamListing` leaves out and counts an entry whose `pubspec`
  names another version. Bytes, microseconds.
- **Dependencies:** none of the findings; R-PUB-015, R-PUB-016

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-4103 (`docs/spec/formats/conda.md`) | a classic index whose `info` names a `base_url` answers `502`; the first finding passes that check | Info | `internal/formats/conda/remote.go:371` |
| H-4348 (`docs/spec/formats/conan.md`) | a recipe's facts are read from its text, a value the recipe computes is left out; shown only, decides nothing | Info | `internal/formats/conan/recipe/recipe.go:1` |
| Q-COMPOSER-19 (`docs/spec/formats/composer.md`) | a remote keeps every key of an upstream entry but `source`, `notification-url` and `dist` | Low | `internal/formats/composer/rewrite.go:264` |

## Checked and found sound

| Defence | Where |
|---|---|
| Composer `composer.json` of an upload: own tree decoder, exact keys, a key named twice refused; only the loader's keys are kept | `internal/formats/composer/entry/tree.go`, `entry.go` |
| Composer remote document: entries re-read as PHP's `json_decode` reads them and written anew, `dist` rebuilt whole, the top level rebuilt | `internal/formats/composer/minify/minify.go`, `rewrite.go` |
| pub `pubspec.yaml`: node tree walked once, a key twice refused, tags and scalars by the client library's rules, JSON written by Quader | `internal/formats/pub/pubspec/pubspec.go`, `yaml.go` |
| Helm `Chart.yaml` and an upstream `index.yaml`: Helm's own reading reproduced (exact, then folded, the later key wins); the index is written anew | `internal/formats/helm/chart/decode.go`, `internal/formats/helm/index/read.go`, `write.go` |
| Maven POM: identity elements are slices, a second `groupId`, `artifactId`, `version` or `parent` refused | `internal/formats/maven/pom/pom.go:76-180` |
| Debian control data, an upstream `Packages` and the virtual's merge: a field named twice (any case) refused, a kept paragraph written anew | `internal/formats/deb/control/parse.go:129`, `internal/formats/deb/index/merge.go:214` |
| `.deb`: member order fixed, `control` twice in the control archive refused | `internal/formats/deb/debfile/debfile.go:52-236` |
| CRAN `DESCRIPTION` and `PACKAGES`: a field twice refused; RDS attributes twice refused | `internal/formats/cran/dcf/dcf.go:223`, `internal/formats/cran/rds/read.go:553` |
| apk `.PKGINFO` and a v2 index entry: a key or letter twice refused; `splitFile` has one reading of a file name | `internal/formats/apk/apkfile/pkginfo.go:48`, `internal/formats/apk/apkindex/apkindex.go:205`, `internal/formats/apk/routes.go:156` |
| Hex: Erlang terms, ETF maps and registry messages refuse a key or a singular field twice | `internal/formats/hex/erlterm/parse.go:181`, `internal/formats/hex/etf/decode.go:252`, `internal/formats/hex/registry/registry.go` |
| Conan manifest and `conaninfo.txt`: a path or a section twice refused | `internal/formats/conan/manifest/manifest.go:96`, `internal/formats/conan/conaninfo/conaninfo.go:77` |
| RPM header: a tag twice in the index refused | `internal/formats/rpm/rpmfile/header.go:74` |
| OCI manifests: the loose pre-read of `mediaType` and `schemaVersion` is followed by the strict tree (a key twice and case variants refused) on the same bytes | `internal/formats/oci/remote.go:505-540`, `internal/formats/oci/inspect.go:41`, `internal/formats/oci/manifest/tree.go:136`, `manifest.go:465` |
| Ollama manifests: own tree reader, a key twice and two keys that differ in case refused, since Ollama's Go decoder folds | `internal/formats/ollama/manifest.go:386-470` |
| npm publish and npm tarball: duplicate members refused; an entry that differs from `package.json` only in case refused | `internal/formats/npm/publish/scan.go:483`, `internal/formats/npm/tarball/tarball.go:452` |
| NuGet package reader and Go module zip: folded duplicate names refused | `internal/formats/nuget/nupkg/nupkg.go:72`, `internal/formats/go/modzip/modzip.go:269` |
| Terraform virtual merge keeps a member's entries raw; the clients (Terraform, OpenTofu) decode with the same Go decoder, so both read alike | `internal/formats/terraform/virtual.go:143-262` |
| Go proxy documents: `@v/list` read by `strings.Fields` as the client does, `.info` by the same decoder as the client | `internal/formats/go/handlers_remote.go:227`, `internal/formats/go/remote.go:161` |
| Terraform provider manifest: read by the registry only, never by a client | `internal/formats/terraform/provider_files.go:238` |
| Ansible version document of an upstream: rendered anew, `metadata` through a map of exact names, `dependencies` written by Quader | `internal/formats/ansible/galaxydoc/galaxydoc.go:279-440` |
| Hugging Face remote: no upstream document is served as it is | `internal/formats/huggingface/remote.go:141` |
| PyPI: the upstream's index page is parsed and rendered anew; a file name is split for a known project, else at the last hyphen as `packaging` does | `internal/formats/pypi/index/parse.go`, `internal/formats/pypi/dist/filename.go:145` |
| PyPI core metadata: the last of two `Name` or `Version` fields is held to the file name while pip reads the first, but pip itself refuses metadata that differs from the file name, and nothing else is decided on it | `internal/formats/pypi/dist/metadata.go:254-330` |
| Cargo `Cargo.toml`: the decoder matches `[package]` keys without case in map order, but Cargo refuses a crate whose manifest names another package, so nothing is gained | `internal/formats/cargo/crate/manifest.go:28-60` |
| conda remote: a record's `sha256` is read loosely, but the file is held to that reading and a client that reads another refuses the file | `internal/formats/conda/remote.go:783-801` |
| conda remote: a filtered or built classic index is written anew through the whole-document reader | `internal/formats/conda/delivery.go:194`, `internal/formats/conda/handlers_remote.go:176-214` |
| Tar: data after the archive's end and after the gzip stream refused, links and sparse files refused | `internal/formats/untrusted/tar.go:240-282`, `:422-448` |
| Helm, conda, Ansible, RPM, Debian file names: the name comes from the folder or the split has one reading | `internal/formats/helm/routes.go:192-236`, `internal/formats/conda/condapkg/filename.go:49`, `internal/formats/ansible/collection/names.go:48`, `internal/formats/rpm/paths.go:232`, `internal/formats/deb/paths.go:80` |
| The Bastion holds no format parser of its own beside the xorb numbers: a format gives it route templates only | `internal/formats/*/bastion.go`, `internal/formats/catalog/bastion.go` |

## Not reviewed

The places of this class the reviewer listed and did not read.

| Not read | Why |
|---|---|
| `internal/formats/nuget/remote/*`, `registration`, `merge`, `search_remote.go` beyond the reported finding | module 7 read them in four rounds; time |
| `internal/malware/modelcheck/*` (zip, tar and pickle walks against torch's and Python's readers) | module 14 read them in four rounds; time |
| `internal/vuln/imagescan/layout.go` (the layout a scanner reads) and `internal/vuln/sync/archive.go` | time; the manifest it reads passed the strict OCI reader when it was stored |
| `internal/openpgp` against `internal/signatures/scheme/openpgp` | module 11 compared the two cleartext readers; not read again |
| `internal/avatar/process.go` | reported; not read again |
| `internal/formats/apk/adb/*`: whether apk-tools reads an ADB file's objects as Quader's reader does (offsets, overlapping values) when a holder's file is signed again byte for byte | time; a binary format with two readers, worth a pass of its own |
| `internal/formats/maven/metadata/read.go`, `internal/formats/maven/jar/jar.go`, `internal/formats/vsx/sigzip`, `internal/formats/vsx/documents.go` past its structs | time; their output is rendered by Quader |
| `internal/formats/rubygems/*`, `internal/formats/ansible/collection/archive.go`, `internal/formats/conda/condapkg/*`, `internal/formats/conda/repodata/merge.go` | reported instances; not read again |
| Signature documents (`*/signatures*.go`, `attestations.go`, `rubygems/push.go`) and the advisory readers (`internal/vuln/osv`, `runtimeeol`) | time; no identity a client reads from the same bytes was seen in their structs |
| What each client really does with the documents named in the findings (conda, mamba, dnf, apk, Cargo, npm, Composer, pub, VS Code) | not verifiable statically; each finding says which behaviour it assumes |
| The remaining `json.Unmarshal` and `json.NewDecoder` call sites of `internal/formats` and `internal/formatdata` (572) one by one | time; the sweep went by format and by document, not by call site |

## Notes

- The class has one root in three shapes, and one fix per shape closes most instances: (1) a strict reader of JSON
  member names beside `untrusted.UnmarshalJSON` (exact names, a member twice refused, a case variant of a read
  member refused) for conda's `info` and record, the Ansible manifest, the Cargo line, the npm entry and the
  `.vsix`; (2) the case fold in the duplicate check of `untrusted/zip.go` and `untrusted/tar.go`; (3) one rule for
  a member of an upstream document that says where the client fetches (`base_url`, `xml:base`, `pkgname-spec`,
  `transport-options`): refuse it or drop it, in the remote as in the virtual.
- Three of the findings (`xml:base` on a plain RPM remote, apk's `pkgname-spec`, Composer's `transport-options`) are
  not two parsers of one member but a member Quader does not read at all and the client obeys. They are listed
  here because the result is the one the class names: Quader decides on its reading, the client acts on another.
- Sibling places listed: 50. Read at the deciding function: 33. Checked by grep only: 8 (Hex, Conan, CRAN, the RPM
  header, Go, the PyPI index, the Hugging Face remote, the Bastion). Not read: 9 (see the table above).
