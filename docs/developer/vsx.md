# The VS Code extension format

Status: the rule leaves are built (package VSX-1 of [vsx-plan.md](../projektplan/plans/vsx-plan.md)): extension IDs, versions, target
platforms, the gallery query's parser and the gallery's identifiers. The format itself, its classes and its screens come with VSX-3 and
later. The requirements are in [spec/formats/vsx.md](../spec/formats/vsx.md).

Three facts to have in your head first:

- **Open VSX's server decides what a name, a version and a platform are** (Q-VSX-38), not VS Code: a remote serves what Open VSX holds,
  and a local's extension can go to Open VSX as it is. Each leaf names the file and the commit its rule was read from.
- **Every comparison uses the folded ID** (Q-VSX-21); the ID keeps the spelling it came with.
- **The gallery's identifiers are derived, never stored** (Q-VSX-11, Q-VSX-35): one ID has one UUID in every repository of every
  installation.

## The leaves

They import nothing of Quader but `errs`, `versionkey` and each other:

| Leaf | What it answers | Read from |
|---|---|---|
| [names](../../internal/formats/vsx/names/names.go) | `ParseID`, `ValidNamespace`, `ValidName`: `<ns>.<ext>` of ASCII letters, digits, `_ - + $ ~`, 255 a part; `Fold`; `ExtensionUUID`, `PublisherUUID` (R-VSX-003, R-VSX-009) | Open VSX v1.5.0 `ExtensionValidator.java`, `NamingUtil.java` |
| [version](../../internal/formats/vsx/version/version.go) | `Parse` by semver.org's pattern, numbers up to 2147483647, 128 bytes; `Compare` by SemVer 2.0's precedence, build metadata ignored; `Key` for the stored order (R-VSX-003) | Open VSX v1.5.0 `SemanticVersion.java` |
| [platform](../../internal/formats/vsx/platform/platform.go) | The twelve target platforms; `ParseParam` takes an absent one as `universal` (R-VSX-003) | Open VSX v1.5.0 `TargetPlatform.java`; VS Code 1.151.1 lacks `win32-ia32` |
| [query](../../internal/formats/vsx/query/query.go) | `Read` and `Parse` of `POST extensionquery` within its bounds; the filter types, flags and sort keys by VS Code's numbers; `Filter.Lookup` tells a lookup from a search (R-VSX-007) | VS Code 1.151.1 `extensionGalleryManifestService.ts`, `extensionGalleryService.ts`; Open VSX v1.5.0 `ExtensionQueryParam.java` |

Open VSX's source is tag `v1.5.0`, commit `a2dd0d02439d`; VS Code's tag `1.151.1`, commit `5333c1dd6782`.

## The readers of a `.vsix`

They import nothing of Quader but `errs`, `untrusted` and each other; `sigzip` adds `filippo.io/edwards25519`:

| File | Responsibility |
|---|---|
| [vsix/vsix.go](../../internal/formats/vsx/vsix/vsix.go), [compare.go](../../internal/formats/vsx/vsix/compare.go) | `Read`: `extension/package.json` and `extension.vsixmanifest` through the untrusted zip, JSON and XML readers, 1 MiB each, both as written (`Info.Package`, `Info.Manifest`); `Disagreements` reports what they state differently, never resolves it; `Against` names each field of either member that differs from the requested publisher, name, version and platform (R-VSX-014, R-VSX-028, Q-VSX-41) |
| [sigzip/sigzip.go](../../internal/formats/vsx/sigzip/sigzip.go) | `Read`: `.signature.sig` of Open VSX's `.sigzip` (at most 16 members of 64 KiB); `ParseKey`: a PEM Ed25519 SubjectPublicKeyInfo; `Verifier`: an `io.Writer` beside the storage that checks pure Ed25519 while the `.vsix` streams, on `filippo.io/edwards25519`; `Invalid` refuses a fill, `KeyUnavailable` stores **Key unavailable** (R-VSX-015, Q-VSX-39, Q-VSX-40) |

Which member a fact comes from is the caller's choice: Open VSX takes the engine from `package.json` and the identity, platform, pre-release
flag, dependencies and pack from the manifest. The fixtures are real `vsce package` output (vsce 4.1.1) and one real open-vsx.org `.sigzip`
with its key; their versions, URLs and hashes are in each package's `testdata/README.md`.

## The gallery query's bounds

```mermaid
flowchart LR
  b["POST extensionquery"] --> r["query.Read<br/>64 KiB"] --> j["JSON object?<br/>members typed"]
  j -- "no" --> e400["400 vsx_invalid_query"]
  j --> c["10 filters, 1,024 criteria,<br/>pages of 1,024, values of 511"]
  c -- "past one" --> e413["413 vsx_query_too_large"]
  c --> q["Query: filters as sent,<br/>unknown types kept"]
```

The criteria and page bounds sit where 64 KiB of gallery UUIDs end, so an editor's update check of up to about a thousand extensions is
taken whole (Q-VSX-36). Each refusal's detail names the bound or the member.

## Tests

| Tier | Where | Data |
|---|---|---|
| Unit | `TestR_VSX_003_*` in `names`, `version`, `platform`: the ID rule and its fold, semver.org's valid and invalid strings held to Open VSX's own pattern, SemVer's precedence chains and the sort key, the platform list | tables in the tests |
| Unit | `TestR_VSX_009_*` in `names`: RFC 9562's example of version 5, the namespace's derivation, the UUIDs of two spellings | vectors computed with Python's `uuid.uuid5` |
| Unit | `TestR_VSX_007_*` in `query`: the bodies code-server 4.151.0 and VSCodium 1.143.17232 sent for an install and a pinned install, a search and an update check as VS Code's source builds them, each refusal, each bound at its value and one past it | [testdata](../../internal/formats/vsx/query/testdata) of 235 bytes each; bounds of declared counts |

The format has no integration area and no e2e leg yet (R-VSX-026, VSX-3 and VSX-10).
