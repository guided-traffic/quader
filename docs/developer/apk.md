# The apk format

Status: the leaves are built (package APK-1 of [apk-plan.md](../projektplan/plans/apk-plan.md)): the readers and writers of apk's
packages and indexes, the version order, their fuzz targets. The format itself (descriptor, routes, data port) is not; it comes with APK-2.
The requirements are in [spec/formats/alpine.md](../spec/formats/alpine.md).

## The leaves

Four packages below [internal/formats/apk](../../internal/formats/apk), written from apk's manual pages and from observed bytes
(Q-APK-13; apk-tools is GPL-2.0-only, nothing of it is copied). They import the standard library, `errs`, `untrusted` and each other; crypto
is `crypto/rsa`, `crypto/ecdsa` and `crypto/x509`.

```mermaid
flowchart LR
  pkg2[".apk v2<br/>gzip members"] --> apkfile
  pkg3[".apk v3<br/>ADB pckg"] --> adb
  ndx2["APKINDEX.tar.gz"] <--> apkindex
  ndx3["Packages.adb<br/>ADB indx"] <--> adb
  apkfile --> version
  adb --> apkfile
  adb --> version
  apkindex --> apkfile
  apkindex --> version
```

| Package | File | Responsibility |
|---|---|---|
| [version](../../internal/formats/apk/version) | [version.go](../../internal/formats/apk/version/version.go) | The version grammar and apk's order (R-APK-005): `Parse`, `Valid`, `Compare` |
| | [dependency.go](../../internal/formats/apk/version/dependency.go) | A dependency `<name>[<op><version>]`, `!` for a conflict; the match bits of the v3 schema (`Match`, `FromMatch`) |
| [apkfile](../../internal/formats/apk/apkfile) | [info.go](../../internal/formats/apk/apkfile/info.go) | `Info`, the package info both generations share; the identity `Q1`/`Q2` (`Checksum`, `ParseChecksum`); name and architecture rules; the two refusals `Invalid` (`apk_package_invalid`) and `InvalidIndex` (`content_refused`, Q-APK-22) |
| | [members.go](../../internal/formats/apk/apkfile/members.go) | `Members`: one gzip member at a time over one byte reader, the compressed bytes of each hashed (SHA-1, SHA-256, SHA-512) |
| | [apkfile.go](../../internal/formats/apk/apkfile/apkfile.go) | `Read`: a v2 package in one pass (R-APK-003): signature members, the control tar, the data member's SHA-256 against `datahash` |
| | [pkginfo.go](../../internal/formats/apk/apkfile/pkginfo.go) | `.PKGINFO`'s `key = value` lines |
| | [signature.go](../../internal/formats/apk/apkfile/signature.go) | A `.SIGN.<type>.<key>` member: its name, its check (`Verify`), its writing cut after the entry (`Sign`, `SignatureMember`) |
| [adb](../../internal/formats/apk/adb) | [adb.go](../../internal/formats/apk/adb/adb.go) | The schemas' field numbers; the bounded value decoder (an array under the object's tag too, Q-APK-19) |
| | [read.go](../../internal/formats/apk/adb/read.go) | The file (`ADB.`, `ADBd`; `ADBc` refused), its blocks, their order, padding and bounds |
| | [sign.go](../../internal/formats/apk/adb/sign.go) | `KeyID` (RSA, ECDSA P-256, Q-APK-23), the signed message, signing and verifying a signature block v0 |
| | [decode.go](../../internal/formats/apk/adb/decode.go) | `ReadPackage` (R-APK-004), `ReadIndex` and `Index.Verify` (R-APK-008) |
| | [write.go](../../internal/formats/apk/adb/write.go) | `WriteIndex`: `Packages.adb`, compressed, one signature block per signer |
| [apkindex](../../internal/formats/apk/apkindex) | [apkindex.go](../../internal/formats/apk/apkindex/apkindex.go) | `Write`, `IndexMember`, `Text`: `APKINDEX.tar.gz` as `apk index` writes it (R-APK-007); `Read` and `Index.Verify` for the remote |

What the readers keep to: every reader takes `untrusted.Limits`; a crossed bound is `413`, anything else `422`. One entry outside
R-APK-005 refuses a whole index (Q-APK-20). A v3 package's `DATA` blocks are read and dropped, not checked (H-4028).

## Fixtures

Each fixture is committed beside the script that made it; the scripts pin their images by digest and need Docker or the network.

| Fixture | Bytes | Made by |
|---|---|---|
| `apkfile/testdata/libjpeg-9f-r0.apk`, `kea-3.2.1-r1.apk` | 1,268, 1,281 | Alpine v3.25 `main/x86_64`, [fetch.sh](../../internal/formats/apk/apkfile/testdata/fetch.sh) |
| `apkfile/testdata/alpine-6165ee59.rsa.pub` | 800 | Alpine's key, out of `alpine:3.25.1` |
| `adb/testdata/464xlat-13.apk`, `openwrt-25.12.pem` | 4,751, 178 | OpenWrt 25.12.6 `x86_64/base` and the key of `openwrt/rootfs:x86-64-25.12.6`, [make-fixtures.sh](../../internal/formats/apk/adb/testdata/make-fixtures.sh) |
| `adb/testdata/Packages-rsa.adb`, `Packages-ecdsa.adb`, `keyids.txt`, `test-*.pub` | 997, 791 | `apk mkndx` of apk-tools 3.0.12 over `libjpeg-9f-r0.apk` (v2) and `464xlat-13.apk` (v3), signed with a test RSA and a test ECDSA P-256 key; the same script |
| `apkindex/testdata/APKINDEX.tar.gz` | 503 | `apk index --rewrite-arch x86_64` of apk-tools 2.14.13, compared byte for byte with 3.0.12's, [make-fixtures.sh](../../internal/formats/apk/apkindex/testdata/make-fixtures.sh) |
| `version/testdata/order.txt` | 200 pairs | `apk version -t` of apk-tools 3.0.12, [make-order.sh](../../internal/formats/apk/version/testdata/make-order.sh) |

## Tests

All unit tier, about 1 s for the four packages together, most of it the generation of the RSA test keys (2,048 bits, once per test
binary). The tests name their requirement (`TestR_APK_003_…`).

Fuzz targets, whose seeds run in every `go test`: `FuzzR_APK_003_Read` (apkfile), `FuzzR_APK_004_ReadPackage` and
`FuzzR_APK_008_ReadIndex` (adb), `FuzzR_APK_007_Read` (apkindex). Run one locally:

```sh
go test ./internal/formats/apk/adb -run '^$' -fuzz '^FuzzR_APK_004_ReadPackage$' -fuzztime 1m -fuzzminimizetime 1s  # example
```

Without `-fuzzminimizetime` go test spends up to a minute shrinking each new input of the 4,751-byte seed and reports 0 executions a
second meanwhile. The targets are not in a nightly job yet; R-APK-026 puts them there with the e2e set (APK-10).
