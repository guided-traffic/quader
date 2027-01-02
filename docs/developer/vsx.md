# The VS Code extension format

Status: the rule leaves (package VSX-1 of [vsx-plan.md](../projektplan/plans/vsx-plan.md)), the readers of a `.vsix` and its signature
(VSX-2), the format with the class remote (VSX-3), the gallery (VSX-4), Open VSX's read API (VSX-5), the signatures and advisories (VSX-6),
the curation (VSX-7), the connection test, the catalogue and the mirror (VSX-8), the screens and the setup (VSX-9), the class local
(VSX-11), the class virtual (VSX-12) and the screens and the setup of both (VSX-13) are built: every route declared, a remote's documents, pages of versions and fills with their checks, the query,
`latest`, `item`, the assets and `unpkg`, the extension's documents, the REST queries and search, a version's files, the store's check of
Open VSX's signature, OSV's `VSCode` records, the malware gate's answers, the minimum release age, the control manifest, the connection
test's stages, the upstream search, the mirror, the setup, the extension's page and the e2e set `vsx`; a local's publish, removal,
restore, copy, answers and search, the wiki level of a readme; a virtual's merge, search, control manifest and publish to its deploy
target; the page's upload. The requirements are in [spec/formats/vsx.md](../spec/formats/vsx.md).

Three facts to have in your head first:

- **Open VSX's server decides what a name, a version and a platform are** (Q-VSX-38), not VS Code: a remote serves what Open VSX holds,
  and a local's extension can go to Open VSX as it is. Each leaf names the file and the commit its rule was read from.
- **Every comparison uses the folded ID** (Q-VSX-21); the ID keeps the spelling it came with.
- **The gallery's identifiers are derived, never stored** (Q-VSX-11, Q-VSX-35): one ID has one UUID in every repository of every
  installation.
- **A remote stores Open VSX's paths with the ID folded** and asks the upstream at the address its page named: one extension is one set of
  paths whatever spelling a client asks with, and the upstream sees the spelling it wrote.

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
| [vsix/vsix.go](../../internal/formats/vsx/vsix/vsix.go), [compare.go](../../internal/formats/vsx/vsix/compare.go) | `Read`: `extension/package.json` and `extension.vsixmanifest` through the untrusted zip, JSON object and XML readers, up to 4 MiB (`MaxPackage`, its memory charged to the guard first, Q-VSX-4430) and 1 MiB (`MaxMember`), both as written (`Info.Package`, `Info.Manifest`); `Disagreements` reports what they state differently, never resolves it; `Against` names each field of either member that differs from the requested publisher, name, version and platform (R-VSX-014, R-VSX-028, Q-VSX-41). `open` refuses an archive in which an entry could take the place of one of the two when an editor unpacks it, also for `ReadAssets` (Q-VSX-118) |
| [sigzip/sigzip.go](../../internal/formats/vsx/sigzip/sigzip.go) | `Read`: `.signature.sig` of Open VSX's `.sigzip` (at most 16 members of 64 KiB); `ParseKey`, `ParseKeys`: one or up to 8 PEM Ed25519 SubjectPublicKeyInfos; `VerifyAny`: a signature by one of several keys; `Verifier`: an `io.Writer` beside the storage that checks pure Ed25519 while the `.vsix` streams, on `filippo.io/edwards25519`; `Invalid` refuses a fill, `KeyUnavailable` stores **Key unavailable** (R-VSX-015, Q-VSX-39, Q-VSX-40) |

Which member a fact comes from is the caller's choice: Open VSX takes the engine from `package.json` and the identity, platform, pre-release
flag, dependencies and pack from the manifest. The fixtures are real `vsce package` output (vsce 4.1.1) and one real open-vsx.org `.sigzip`
with its key; their versions, URLs and hashes are in each package's `testdata/README.md`.

## The class remote

```mermaid
flowchart LR
  c["GET …/api/redhat/vscode-yaml/1.18.0/file/….vsix"] --> m["match + refusal<br/>400 vsx_invalid_*"]
  m --> p["prepareVSIX: the version listed?<br/>.sha256, .sigzip, key stored"]
  p --> e["engine: one fetch,<br/>302 to the upstream's or an extra host only"]
  e --> d["held to the .sha256<br/>502 upstream_integrity_mismatch"]
  d --> i["InspectFill: identity<br/>502 upstream_package_mismatch"]
  i --> s["signature over the spool, by a key of upstreamKeys<br/>502 vsx_upstream_signature_invalid, vsx_upstream_key_untrusted"]
  s --> o["OnCommit: rows,<br/>Verified · No signature · Key unavailable"]
```

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/vsx/format.go) | `New`, the descriptor's facts (with `QueryCredential` `token`, ovsx's, refused by the stage, Q-VSX-112), the stored and download paths |
| [remote.go](../../internal/formats/vsx/remote.go) | `remoteFacts` (preset, probe path, periods, the `.sha256` always held, probes, catalogue, download unit); the adapter: the upstream's request per stored path, the bounds and types of the answers (each bound marked with `errs.WithBound`, as are the members of a `.vsix` and a `.sigzip`, R-CUR-034), `PrepareFill`, `OnFill`, `ListedVersions`, `DeletedVersions`, `DropDocumentRows` (R-VSX-012) |
| [documents.go](../../internal/formats/vsx/documents.go) | The upstream's extension document and pages of versions as read: members typed, the files' addresses for the URL map (R-VSX-012); `eachPage` reads at most 50 pages of 100 and refuses a list past them with `errs.WithBound` (R-CUR-034). `readPage` is the one reader of a page: it walks the members with a decoder and refuses entry 101 before it is decoded (`untrusted.WalkArray`, Q-VSX-780) |
| [paths.go](../../internal/formats/vsx/paths.go) | The stored layout: Open VSX's paths with the ID folded, a page as `api/v2/-/query/<ns>/<ext>/<offset>`, a key below `api/-/public-key/` |
| [routes.go](../../internal/formats/vsx/routes.go) | Every route of R-VSX-002 with its kind and examples; the match through the format's own parser; `refusing` answers a refused name, version or platform `400` before the handler (Q-VSX-47); the `.vsix` asset a Download, the other assets and `unpkg` Metadata (Q-VSX-64) |
| [restapi.go](../../internal/formats/vsx/restapi.go) | The `.vsix` (`handleFile`, a `HEAD` a probe), its `.sha256` and `.sigzip` (`handleFileDocument`) and a key, as stored (Q-VSX-46); a version's documents below `file/` under the names `files` gives them (Q-VSX-57) |
| [restquery.go](../../internal/formats/vsx/restquery.go) | `api/{ns}/{ext}[/{tp}][/{v}]` (`handleExtension`), `api/{ns}/{ext}[/{tp}]/versions` (`handleVersions`, Q-VSX-16930), `api/v2/-/query` and `api/-/query` (`answerQuery`: one extension, by ID or UUID, Q-VSX-55; pages of at most 100, Q-VSX-58), `versionAnswer`, the constant `api/version` (Q-VSX-110) |
| [restsearch.go](../../internal/formats/vsx/restsearch.go) | `api/-/search`: the parameters checked as Open VSX checks them, passed to the upstream without versions, each hit read as a lookup and rendered from the rows (R-VSX-010) |
| [restrender.go](../../internal/formats/vsx/restrender.go) | Open VSX's `ExtensionJson`, `SearchEntryJson` and page from the rows: `allVersions` in Open VSX's order, `versionAlias`, `files` and `downloads` with Quader's URLs; a member the rows do not hold left out (Q-VSX-56) |
| [gallery.go](../../internal/formats/vsx/gallery.go) | `handleQuery`: one result per filter, the lookups (Q-VSX-50) and the search through the upstream's `api/-/search` (Q-VSX-54), each extension read through the engine at most 8 at once; `latest`; `item`'s `302` to the package page; the answers' `ETag` (R-VSX-007, R-VSX-008) |
| [render.go](../../internal/formats/vsx/render.go) | The answer's shape from the rows: the flags' versions, files (only those the URL map holds, Q-VSX-52), properties, Quader's URLs and IDs |
| [ids.go](../../internal/formats/vsx/ids.go) | The `ExtensionId` criterion: Quader's UUIDs from the rows' IDs, a foreign one through the stored answer `api/v2/-/query/-/uuid/<uuid>` (Q-VSX-51) |
| [assets.go](../../internal/formats/vsx/assets.go) | `vscode/asset`: the `.vsix` as `handleFile` serves it, a version's documents (Q-VSX-52), a web resource; `vscode/unpkg`: a member of the stored `.vsix` read in ranged blocks, filled first (Q-VSX-53), through the replica's kept zip directory (`openHeld`, Q-VSX-16920); none of a `.vsix` that a remote without a copy does not hold (`storesNone`, Q-VSX-31060) |
| [control.go](../../internal/formats/vsx/control.go) | `vscode/control`: the manifest of the remote's rules from `rules.Set.BlockedNames`, an extension or a publisher only while the set delivers nothing of it (Q-VSX-60), `private, max-age=300` (Q-VSX-62) |
| [fill.go](../../internal/formats/vsx/fill.go) | `prepareVSIX` (the version listed, its `.sha256` as the digest the engine holds the bytes to, the `.sigzip` and the key stored first, a key outside `upstreamKeys` refused there); `InspectFill`: `vsix.Read` and `Against`, then `checkSignature` over the spool (Q-VSX-43), with the trusted keys alone where the remote has some (Q-VSX-9660); `Inspect` of a stored `.vsix` |
| [hooks.go](../../internal/formats/vsx/hooks.go) | `OnCommit`: the version's row per platform with the file and its signature's result (R-VSX-013) |
| [signatures.go](../../internal/formats/vsx/signatures.go) | The declaration (`openvsx-ed25519`, role `registry`, `Attests` every `.vsix`), `Detect` of the `.sigzip` beside its `.vsix`, `AttestationSubjects` (Q-VSX-45) |
| [catalogue.go](../../internal/formats/vsx/catalogue.go) | `Search` through the upstream's `api/-/search` (first page of 50, an exact ID pinned first, hint `vsxSearch`, Q-ARCH-1465); the lookup by exact ID over the pages with each version's summed `downloadSizes`; the guide `vsx` (Q-ARCH-1443) |
| [mirror.go](../../internal/formats/vsx/mirror.go) | `discover.Lister`: `MirrorNames` (the literal IDs, then each wildcard pattern's literal prefix through `api/-/search`, at most 1,000 hits a pass, Q-VSX-69); `MirrorPlan` (the newest kept version of every platform, Q-VSX-68; a pre-release by `Bounds.LeavesOut` of the number and the upstream's `preRelease`, which marks the item, Q-REPO-730) |
| [probe_hint.go](../../internal/formats/vsx/probe_hint.go) | The connection test, whose probe is `probeSearch` (Q-VSX-109): `ProbeHint` (Marketplace host, gallery address, absent repository, no registry, `429`) and the own stages `registry`, `extension` and `signingKey` (`ProbeStager`, Q-VSX-67, Q-VSX-9663); the table below |
| [errors.go](../../internal/formats/vsx/errors.go) | `WriteError`: `{"error", "code"}` as Open VSX's `ResultJson`; the challenge; the refusals of a fill (Q-VSX-44) |
| [filter.go](../../internal/formats/vsx/filter.go) | `versionFilter`: the release age every listed version passes beside `DocumentView` (the delivery rules and the endpoint's exposure) |
| [releaseage.go](../../internal/formats/vsx/releaseage.go) | `releaseAges`: the remote's age and its exceptions, `of` an extension (Q-VSX-9662); `heldBack` at a clock, from the upstream's `timestamp`, else the row's `seen_at` (Q-VSX-61); `objectHeldBack` before a fill of a `.vsix` or a version's document |
| [settings.go](../../internal/formats/vsx/settings.go), [settings.schema.json](../../internal/formats/vsx/settings.schema.json) | `minimumReleaseAge`: 7 days in the field, 0 to 365, a remote's alone; a value out of range or malformed reads as 7. `minimumReleaseAgeExceptions` and `upstreamKeys`, whose keys [validate_vsx.go](../../internal/repository/validate_vsx.go) reads when they are saved |
| [openvsxkeys](../../internal/formats/vsx/openvsxkeys/openvsxkeys.go) | open-vsx.org's key as served, the preset's `upstreamKeys`; a new key is a new file beside it, with its fingerprint in the test |
| [bastion.go](../../internal/formats/vsx/bastion.go), [presets.go](../../internal/formats/vsx/presets.go) | The Bastion's facts (`npm`'s error shape, the query a read with a body); the preset `open-vsx` with its content host |
| [store.go](../../internal/formats/vsx/store.go), [rows/rows.go](../../internal/formats/vsx/rows/rows.go) | The data port and its row types (leaf layer) |
| [formatdata/vsx/store.go](../../internal/formatdata/vsx/store.go) | The statements of [queries/vsx.sql](../../internal/meta/postgres/queries/vsx.sql) over the tables of [00328_vsx.sql](../../internal/meta/postgres/migrations/00328_vsx.sql) and the column `seen_at` of [00330_vsx_seen_at.sql](../../internal/meta/postgres/migrations/00330_vsx_seen_at.sql) ([database.md](database.md#the-vs-code-extension-tables-00328)) |
| [vsix/stored.go](../../internal/formats/vsx/vsix/stored.go), [formatdata/vsx/directories.go](../../internal/formatdata/vsx/directories.go) | `OpenStored`: a stored `.vsix` opened from its kept zip directory, else read and kept; the registered cache `vsx_zip_directories`, by SHA-256, 16 MiB, an hour (Q-VSX-16920) |
| [wire_vsx_remote.go](../../internal/app/wire_vsx_remote.go), [fixup/vsx.go](../../internal/backup/fixup/vsx.go) | The blob reader the data port reads a stored `.sigzip` and key with; the purge of a remote's cache after a restore |
| [vsxtest/vsxtest.go](../../internal/formats/vsx/vsxtest/vsxtest.go), [test/vsxstub](../../test/vsxstub/stub.go) | A `.vsix` of a few hundred bytes with its `.sha256`, `.sigzip` and key; the counting upstream on `test/stubkit` that answers as open-vsx.org, its files behind a `302` to a content host |

The connection test asks three requests, each once; the shared stages judge the probe, so a refused credential fails **Credential**
also against another Quader, whose `api/version` is a constant (Q-VSX-110):

| Stage | Request | Learns | Fails with |
|---|---|---|---|
| HTTP | `GET api/-/search?size=1`, with the credential | the status | `5xx` |
| Credential | none: the probe's answer | `credential` | `401`, `403`: `credential_refused`, `login_required` |
| Format | none: the probe's answer (`ProbeHint`) | `probePath` | `vsx_marketplace`, `vsx_gallery_address`, `vsx_registry_absent` (JSON `404`), `vsx_not_registry`, `vsx_rate_limited` |
| `registry` | `GET api/version` | `extensionsListed` (from the probe), `registryVersion` | `vsx_registry_unreadable`, `vsx_rate_limited` |
| `extension` | `GET api/redhat/vscode-yaml` | `held`, `latest`, the rate limit | `vsx_extension_unreadable`, `vsx_rate_limited` |
| `signingKey` | the document of the search's hit where the registry lacks that extension, then `GET api/-/public-key/<id>` | `extensionAsked`, `signatureListed`, `keyId`, `upstreamKeys`, `keyTrusted` or `keyServed` | `vsx_upstream_key_untrusted` with the key offered, `vsx_rate_limited` |

A version the upstream drops stays served from what is stored: a first page that holds every version speaks for every version, a longer
list's page names only the versions it lists (`Partial`), and the 404 of the extension's document names the extension as gone.

## The class local

```mermaid
flowchart LR
  o["ovsx publish,<br/>the page's upload"] --> s["spool, at most 256 MiB<br/>413 vsix_bytes"]
  s --> i["vsix.Read, identify<br/>400 vsx_invalid_package"]
  i --> a["deploy on the name"] --> n["admit: once per version<br/>and platform, 409"]
  n --> c["ownership, shadowing"] --> h["OnCommit under the name's lock:<br/>admit again, rows, claim, event"]
  h --> r["201 with the version's document"]
  t["trash, delete, purge,<br/>move, restore"] --> d["OnItemsRemoved,<br/>OnItemsRestored"] --> w[(rows)]
  y["copy"] --> z["OnItemsCopied: rows from<br/>vsx_files.contents"] --> w
  h --> w
```

| File | Responsibility |
|---|---|
| [publish.go](../../internal/formats/vsx/publish.go) | `api/-/size-limit`, `api/-/publish`: the bounded body, the checks in R-VSX-028's order, the commit, the answer; the shadowing check of a name's first publish (R-VSX-027) |
| [checks.go](../../internal/formats/vsx/checks.go) | `identify`: what the two members must agree on and what a row takes; `contentsOf`: the facts a row keeps, cut to their bounds (Q-VSX-85); `admit`: the once-rule, asked before the commit and in it (Q-VSX-26) |
| [delete.go](../../internal/formats/vsx/delete.go) | `api/<ns>/<ext>/delete` as `ovsx unpublish` sends it; the removal and the restore hooks: rows stay in the trash and go with the item, a generic version goes with its last live `.vsix`, the extension's row follows its newest live version (R-VSX-029) |
| [copy.go](../../internal/formats/vsx/copy.go) | `OnItemsCopied`: a copy from a local or a remote, held to what a publish is held to, without reading the `.vsix` |
| [trusted_publishing.go](../../internal/formats/vsx/trusted_publishing.go) | `api/-/trusted-publishing/token`: `ExchangeHandler`, which the composition root mounts beside npm's exchange; the body bounded, the name read, the host's `TrustedPublishing` asked for a token of the extension in the repository, ovsx's answer (R-VSX-027, Q-VSX-105) |
| [namespace.go](../../internal/formats/vsx/namespace.go) | `api/-/namespace/create`: a success without effect (Q-VSX-27) |
| [local.go](../../internal/formats/vsx/local.go) | A local's file, `.sha256` and documents out of the stored `.vsix` (Q-VSX-87); `wikiReadable`, `listedDocuments`, `readmeMember`: the readme by the wiki level, for a remote too (Q-VSX-86) |
| [localsearch.go](../../internal/formats/vsx/localsearch.go) | `localSearch`, `localHits`, `orderHits`, `page`: the matches found and ordered, those the caller may not read left out, then counted and cut (Q-VSX-88); the gallery's search and `api/-/search` |
| [control.go](../../internal/formats/vsx/control.go) | `localControl`: the extensions whose every version carries an open malicious finding |
| [formatdata/vsx/local.go](../../internal/formatdata/vsx/local.go) | The statements of a local's rows, the once-rule's look, the search, the audit event of a publish |

- One renderer serves every class: a handler renders a `listing` ([listing.go](../../internal/formats/vsx/listing.go)), whatever read it,
  and asks `rq.RepoRef().Class` where the source differs, never where the shape does.
- The once-rule runs twice: before the commit for the client's answer, under the name's lock for the truth. A publish that lost the race
  reads the winner: the same bytes are a repeat, other bytes `409`.
- Who asks for a readme is asked `Host.WikiReadable` once per extension, never per version.

## The class virtual

```mermaid
flowchart TB
  q["a lookup, a document,<br/>a file but the .vsix"] --> m["Resolver.Metadata<br/>api/ns/ext"]
  m -->|miss| p["a part per member: a local's rows (LocalDocument),<br/>a remote's pages and rows (readRemotePart)"]
  p --> r["its rules, its release age;<br/>stored versions alone without fill"]
  r --> f["firstPerPlatform:<br/>local, stored, remote; position"]
  f --> l["listing: versions, from, refused, partial"]
  m -->|hit| l
  l --> a["rendered for the caller;<br/>a file from the member l names"]
  v["the .vsix"] --> t["Resolver.Artifact: the same order"]
  s["a search, a UUID"] --> n["Resolver.Plan: the members"] --> w["one window: local hits,<br/>then each remote's upstream"]
  o["ovsx publish, size-limit"] --> d["writeTarget: the deploy target,<br/>405 without one"]
```

| File | Responsibility |
|---|---|
| [virtual.go](../../internal/formats/vsx/virtual.go) | `virtualAdapter`: `Merge` over the members' parts (R-VSX-031, Q-VSX-93); `fromMember`: a version's other files from the member the merge names (Q-VSX-94); `writeTarget` (R-VSX-032) |
| [listing.go](../../internal/formats/vsx/listing.go) | `listing`: an extension as every answer reads it, of any class; `missing`: why a version is not listed (Q-VSX-95) |
| [virtualsearch.go](../../internal/formats/vsx/virtualsearch.go) | The search as one window over the members, what may be asked of an upstream (Q-VSX-96), the count (`virtualHits.count`, Q-VSX-2800), the UUIDs |
| [virtualcontrol.go](../../internal/formats/vsx/virtualcontrol.go) | The control manifest: what no member serves (Q-VSX-97) |

- **The merged document names no caller.** The cache shares it between the callers of the same members; a readme, a URL and an exposure
  rule are decided when an answer reads it.
- **The merge ranks as the engine walks**: local, stored, remote, then position. Change one order and a version's `.vsix` comes from
  another member than its facts.
- **An upstream never sees a claimed name**: the plan leaves the member out of a lookup, `KeepsAway` is asked for each word of a search
  (`keptAway`, on a remote addressed directly too, Q-VSX-1690) and `searchguard.KeepsPackage` for each of its hits.
- `readRemotePart` reads through the member's own request, so the member's rules, settings and credentials apply, not the virtual's.

## Curation: rules, release age, control manifest

```mermaid
flowchart LR
  a["any answer that lists versions"] --> v["DocumentView:<br/>rules + exposure"] --> f["versionFilter:<br/>timestamp or seen_at ≥ age,<br/>or an exception"] --> r["render"]
  g["asset, file, document"] --> u["Undelivered: 403<br/>not_allowed_in_repository"] --> h["objectHeldBack: 404<br/>before the upstream is asked"]
  c["vscode/control"] --> b["rules.Set.BlockedNames"] --> m["malicious + learnMoreLinks"]
```

- Each request is decided alone: a pack is delivered while its blocked member is refused, and the pack's answer names the member as the
  upstream wrote it (Q-VSX-63).
- A stored young version stays served at its files and is listed once old enough (Q-VSX-61); the clock is read once per request.
- `seen_at` is set by the row's first insert and never by `VsxPutVersion`'s upsert; the twin of the unit tests keeps it the same way.

## Signatures, advisories and malware

```mermaid
flowchart LR
  f["fill: .sigzip + key stored,<br/>vsx_files.key_id"] --> d["Detect: candidate<br/>openvsx-ed25519, registry"]
  d --> v["signature-verify:<br/>SignatureUpstreamKeys"]
  k["remote_cache_entries<br/>api/-/public-key/&lt;id&gt;"] --> v
  a["anchors' Ed25519 keys"] --> v
  v --> r["valid untrusted · no_key"]
  k2["fill of a new key: OnFill → KeyStored"] --> rq["RecheckVSXKey: that remote's no_key<br/>of the key due, wake signature-verify"] --> v
```

| File | Responsibility |
|---|---|
| [scheme/openvsx/openvsx.go](../../internal/signatures/scheme/openvsx/openvsx.go) | `Check`: the `.sigzip` read with `sigzip.Read`, one `sigzip.Verifier` per known Ed25519 key, the `.vsix` streamed once; `valid` with the key's SHA-256 and Open VSX's ID, else `no_key`; no `signed_digest` (Q-VSX-66) |
| [store/checks.go](../../internal/signatures/store/checks.go), [signature_trust.sql](../../internal/meta/postgres/queries/signature_trust.sql) | `UpstreamKeys`: a vsx remote's key is the stored document at `api/-/public-key/<id>` of the `.vsix`'s `vsx_files.key_id`, read by `vsxKey`, then the remote's `vsx.upstreamKeys`; only for the signatures that remote attaches. `RecheckVSXKey` (`SignatureRecheckVSXKey`): a key the remote stores later makes that remote's `no_key` signatures of the key due (Q-VSX-70) and locks the due rows too, as `RecheckStoredKeys` does (Q-SIG-80730), called through the data port's `KeyStored`, wired in `recordedPorts` of [wire_formats.go](../../internal/app/wire_formats.go) |
| [sigzip/sigzip.go](../../internal/formats/vsx/sigzip/sigzip.go) | `KeyOf`: an anchor's parsed Ed25519 key as a `Key` the `Verifier` takes |
| [vulnerability.go](../../internal/formats/vsx/vulnerability.go) | The adapter of OSV's `VSCode`: the plain ecosystem and `VSCode:https://open-vsx.org`, the ID folded by `names.ParseID`, versions by SemVer's precedence (R-VSX-019, Q-VSX-65) |

The malware gate and the vulnerability block need nothing of the format: the `.vsix`, the gallery's `VSIXPackage` asset and a web resource
pass `Items().Check` or the item store's `Serve`, and a remote miss is gated by the `Package` and `Version` that `Classify` gives the
stored path (R-VSX-020). `WriteError` writes their codes in Open VSX's shape.

The verdict shows in the section **Signatures** of the stored `.vsix`'s page (render `files-vsx-signatures`, seeded by
[vsx.ts](../../web/e2e/renders/vsx.ts) with a stub of a registry).

## The gallery

```mermaid
flowchart LR
  q["POST extensionquery"] --> f{"filter"}
  f -- "ExtensionName, ExtensionId" --> l["lookup: names, UUIDs<br/>invalid left out"]
  l --> u["UUID not Quader's?<br/>stored answer of extensionUuid"]
  f -- "SearchText, Tag, Category" --> s["upstream api/-/search<br/>Volatile, ≤100 hits"]
  u --> r["read each extension:<br/>document + page (engine, fresh = no request)"]
  s --> r
  r --> v["DocumentView, versionFilter"] --> x["render from rows:<br/>flags, Quader's URLs and UUIDs"]
```

An answer is rendered per request and stored nowhere; a fresh extension costs no upstream request, so an update check of known
extensions asks the upstream nothing. A version's file is listed only where the URL map holds its upstream address. The assets of a
version answer from what the remote stores: the `.vsix` through the engine, its documents as Metadata documents, a web resource from the
stored `.vsix`.

To see an editor against a stack: `code-server` 4.151.0 (image `codercom/code-server:4.151.0`) with
`EXTENSIONS_GALLERY='{"serviceUrl":"<repo>/vscode/gallery","itemUrl":"<repo>/vscode/item","resourceUrlTemplate":"<repo>/vscode/unpkg/{publisher}/{name}/{version}/{path}"}'`,
then `code-server --install-extension <id>[@<version>]`; the extensions view searches. VS Code also reads
`<repo>/vscode/gallery/vscode/<ns>/<ext>/latest` first, which answers as `vscode/gallery/<ns>/<ext>/latest` (Q-VSX-59).

## Open VSX's read API

```mermaid
flowchart LR
  d["api/ns/ext[/tp][/v]"] --> g["authorize, delivery,<br/>view of the package"]
  q["api/v2/-/query, api/-/query"] --> p["parse: one extension<br/>by ID or UUID"] --> g
  g --> r["readExtension: document + pages<br/>(engine, fresh = no request)"]
  s["api/-/search"] --> u["upstream api/-/search<br/>every time, no versions"] --> h["each hit read as a lookup"]
  r --> k["keptVersions: view, release age"] --> o["restRenderer: objects,<br/>Quader's URLs"]
  h --> k
```

Theia, `ovsx get` and a remote of another installation read these routes; each answer is rendered from the rows for the caller, like
the gallery's. A version's documents are linked in `files` under the names the remote stores them by (`<ns>.<ext>-<v>.readme`), which the
file route answers as the gallery's asset does. To see a client against a stack: `ovsx get <id> [-v <version>] [-t <platform>] -r <repo>`
(ovsx 1.5.0 in the pinned Node image of `tools/versions.env`), or Theia with `VSX_REGISTRY_URL=<repo>`.

## The setup and the screens

| File | Responsibility |
|---|---|
| [setup.go](../../internal/formats/vsx/setup.go) | `clients()` and the snippets of VSCodium, code-server, Kiro, Devin Desktop, Theia and ovsx, and ovsx's publish of a local and a virtual (R-VSX-034); code-server's `EXTENSIONS_GALLERY` holds the token's line first, so a public repository's setup drops it and the JSON stays valid (R-VSX-024, Q-VSX-71); the publish of a pipeline without a token, GitHub Actions and GitLab CI, rendered only where the instance names an audience (`SetupData.CIAudience`, Q-VSX-108) |
| [guide.go](../../internal/formats/vsx/guide.go), [guide/](../../internal/formats/vsx/guide) | The guide's sections; `configure.md` names each editor's place per system and ends with why VS Code is not offered (R-VSX-005) |
| [view.go](../../internal/formats/vsx/view.go) | The view: the facts of the extension's document, each platform's row with its signature, the pack and the dependencies, the deprecation (Q-VSX-74); the readme and the icon read out of the stored `.vsix` (Q-VSX-72) |
| [vsix/asset.go](../../internal/formats/vsx/vsix/asset.go) | `ReadAssets`: the members the manifest names for the readme and the icon, each up to its bound, by ranged reads through the port's `Ranges` ([formatdata/vsx/view.go](../../internal/formatdata/vsx/view.go)) |
| [vsx-facts.ts](../../web/src/app/views/packages/vsx-facts.ts), [vsx-extension.ts](../../web/src/app/views/packages/vsx-extension.ts) | The version page's block: publisher, categories, engine, **Platforms** with each file's signature (Q-VSX-78), the UUID and key IDs as details; the members with their decisions, read by `deliveryDecision` of `PackageReads`; who uploaded a local's version and the member a virtual has it from, `vsxHolders` over the signature report (Q-VSX-103) |
| [client-setup.html](../../web/src/app/features/setup/client-setup.html), `vsx*` of [client-setup.ts](../../web/src/app/features/setup/client-setup.ts) | The level line per class, the address to give the editors, and on ovsx's tab the publish with its token's row and the claim's line (Q-VSX-101) |
| [vsx-api.ts](../../web/src/app/api/vsx-api.ts), [vsx-upload-dialog.ts](../../web/src/app/features/repositories/content/vsx-upload-dialog.ts), [problem-messages-vsx.ts](../../web/src/app/core/http/problem-messages-vsx.ts) | **Upload extension**: one `.vsix` to `api/-/publish` with the upload's token of five minutes; Open VSX's error shape read as a problem, each code with its sentence (Q-VSX-104) |
| [vsx-block-act.ts](../../web/src/app/features/packages/vsx-block-act.ts) | **Block this extension** and **Block this publisher**, the act at `VSX_BLOCK_ACT` for a holder of `manage` (Q-VSX-77) |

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
| Unit | `TestR_VSX_007_*`, `TestR_VSX_008_*`, `TestR_VSX_009_*` in `internal/formats/vsx` ([gallery_test.go](../../internal/formats/vsx/gallery_test.go)): the flags' versions and members, the filters, the lookups that leave out, the search's parameters, a foreign UUID, `latest`, `item`, a member of the stored `.vsix`, against the in-memory twin | `vsxtest` extensions of a few hundred bytes |
| Unit and kit | `TestR_VSX_001_Conformance` (the kit's checks for the class remote), `TestR_VSX_002_*`, `TestR_VSX_011_*`, `TestR_VSX_012_*`, `TestR_VSX_013_*`, `TestR_VSX_014_*`, `TestR_VSX_015_*`, `TestR_VSX_022_*`, `TestR_REPO_065_WhatAProbeOfVSXIs` in `internal/formats/vsx`, against the in-memory twin of the data port | `.vsix` files of a few hundred bytes and keys from `vsxtest`; one real extension document and page of open-vsx.org in [testdata](../../internal/formats/vsx/testdata) |
| Integration | `test/integration/vsxremote`: the routes and refusals, Bearer and anonymous reads, a fetch through the redirect with the upstream's counts, the side files, absence, a dropped version, `429`, each refused fill | the counting stub `test/vsxstub`, no request to open-vsx.org |
| Integration | `test/integration/vsxremote` (`gallery_test.go`, `ids_test.go`): the bodies code-server sends, an update check of fresh rows without an upstream request, a search, each asset, a web resource filled first, `latest` and `item`; a foreign UUID asked once and kept | the stub's search and `extensionUuid` answers; four versions of a few hundred bytes |
| Unit | `TestR_VSX_010_*` in `internal/formats/vsx` ([restapi_test.go](../../internal/formats/vsx/restapi_test.go)): an object over rows, the query's parameters and selection, the documents, queries and search through the kit's host, a version's documents below `file/`; `TestR_VSX_008_VSCodesFormOfTheLatestPathAnswersAsTheGallerys` | `vsxtest` extensions of a few hundred bytes |
| Integration | `test/integration/vsxremote` (`rest_test.go`): Theia's resolve and search and `ovsx get`'s reads as they send them; a remote of a repository of the installation, reached through a forwarder that stands for another installation | three versions of a few hundred bytes |
| Unit | `TestR_VSX_022_*` ([releaseage_test.go](../../internal/formats/vsx/releaseage_test.go)): the bound at a fixed clock, the setting's reading, a young version through the kit's host; `TestR_VSX_023_*` ([control_test.go](../../internal/formats/vsx/control_test.go)): the manifest of three rules and of rules it must not name, the route | `vsxtest` extensions of a few hundred bytes |
| Integration | `test/integration/vsxremote` (`rules_test.go`): a blocked publisher, a pack's blocked member, a version one day old with the default and with 0, the manifest before and after a block, through the management API's rules | six versions of a few hundred bytes |
| Unit | `TestR_VSX_019_*` in `internal/formats/vsx` ([vulnerability_test.go](../../internal/formats/vsx/vulnerability_test.go)): both spellings, the fold, a record's versions and every version; `TestR_SIG_006_OpenVSXSignatureIsCheckedOverTheWholeVsix` in `internal/signatures/scheme/openvsx` | four records of OSV's `VSCode` in [testdata/osv](../../internal/formats/vsx/testdata/osv), 0.8 to 2.2 KB; `vsxtest` keys |
| Integration | `test/integration/vsxremote` (`advisory_test.go`, `malware_test.go`, `remote_test.go`): a version a seeded record names refused before the upstream is asked, at the file and the gallery's asset; malware in one deflated member refused at the file, the asset and a web resource once scanned; a fill's signature read valid by the stored key | `test/osvstub`'s names, two rows each; the fake `clamd` with the malware scanner in process; one `.vsix` of about a kilobyte |
| Integration | `test/integration/signatures` (`upstream_keys_test.go`): a remote's stored key checks its own `.vsix` and no other remote's | two `.vsix` of under a kilobyte |
| Unit | `TestR_VSX_017_*` ([probe_hint_test.go](../../internal/formats/vsx/probe_hint_test.go)): each hint, each stage's verdict, the document's bound; `TestR_VSX_017_TheStageCredentialJudgesAVSXRemotesCredential` ([probe_vsx_test.go](../../internal/proxy/upstream/probe_vsx_test.go)): the whole test against a fake per credential case; `TestR_VSX_018_*` ([catalogue_test.go](../../internal/formats/vsx/catalogue_test.go)): the search's pinning, the sizes, the mirror's names and plan; `TestR_VSX_015_AKeyTheRemoteStoresRequeuesItsSignatures`; `TestR_VSX_015_AKeyStoredLaterWakesTheCheckOfItsSignatures` in `internal/signatures/store` | a fake upstream, answers of a few hundred bytes |
| Unit | `TestR_VSX_024_*`, `TestR_VSX_005_*` ([setup_test.go](../../internal/formats/vsx/setup_test.go)): every snippet for a public and a private repository, the JSON parsed, the token only in code-server's private one; `TestR_VSX_034_ALocalAndAVirtualArePublishedToWithOvsx`; `TestR_VSX_025_ReadsTheAssetsTheManifestNames` in `vsix`; web unit `vsx-facts.spec.ts`, `clients.spec.ts`, `client-setup.spec.ts`, `vsx-upload-dialog.spec.ts`, `vsx-api.spec.ts` | templates rendered in memory; a zip of four members built in the test |
| Integration | `test/integration/vsxremote` (`catalogue_test.go`, `fill_test.go`): the connection test's stages against the stub, a search and a lookup through the management API, a mirror pass of two extensions, a version Open VSX flags as a pre-release marked in the lists and left out of a download's preview without pre-releases (Q-VSX-114); a `no_key` signature checked again once the key is stored | eight versions of a few hundred bytes |
| Unit, `test/vsxstub` | `TestR_VSX_026_TheE2EStubServesItsExtensionsOnAnyHost`: the e2e stub's document, page, files and signatures under the name of its Service | three `.vsix` of about 1.2 KB |
| e2e | [test/e2e/vsx_test.go](../../test/e2e/vsx_test.go): code-server 4.151.0 in its pod against a remote of the stub in the cluster, with the setup's lines ([e2e.md](e2e.md#the-vs-code-extension-tests)) | the stub's three `.vsix` of about 1.2 KB |
| Unit | `TestR_VSX_027_*`, `TestR_VSX_028_*`, `TestR_VSX_008_TheReadmeIsReadByWhoReadsTheWiki` ([checks_test.go](../../internal/formats/vsx/checks_test.go)): what a publish refuses, the once-rule per platform, what a row keeps, the readme's routes without the wiki; the exchange of ovsx ([trusted_publishing_test.go](../../internal/formats/vsx/trusted_publishing_test.go)): its refusals before the exchange, the limiter, one answer whatever the repository holds; the constant `api/version` and the query credential ([version_answer_test.go](../../internal/formats/vsx/version_answer_test.go)); `TestR_VSX_030_TheOrderOfASearch` ([localsearch_test.go](../../internal/formats/vsx/localsearch_test.go)); the kit over the class local | `vsxtest.VSIXOf`, `.vsix` files of about 1 KB |
| Integration | [test/integration/vsxlocal](../../test/integration/vsxlocal): `publish_test.go` (the requests of `ovsx publish` with the token in the header alone, the constant `api/version` for every name and caller, `?token=` refused, the claim, the refusals, the page's upload), `trusted_test.go` (ovsx's exchange against the OIDC stub: no audience in `api/version`, the token's scope, a virtual's deploy target, the alike refusals), `delete_test.go` (unpublish, the trash, a copy and a move), `reads_test.go` (code-server's queries, the searches, Theia and `ovsx get`, the control manifest, the wiki level) | about twenty `.vsix` files of about 1 KB |
| Unit | `TestR_VSX_031_*`, `TestR_VSX_033_*`, `TestR_VSX_009_AVirtualResolvesAUUIDThroughItsMembers` ([virtual_test.go](../../internal/formats/vsx/virtual_test.go), [control_test.go](../../internal/formats/vsx/control_test.go)): the facts of the newest, a partial merge, each member's rules, release age and wiki, one window of a search, the manifest over members and claims; `TestR_REPO_065_WhatAProbeOfVSXIsThroughAVirtualRepository`; kit check 5 | rows and answers in memory, a test engine in place of the resolver |
| Integration | [test/integration/vsxvirtual](../../test/integration/vsxvirtual): `merge_test.go` (lookups, files and a search over a local and two remotes, a claimed name never asked of the stub, a foreign UUID, a failing remote), `publish_test.go` (ovsx's requests through the virtual, its refusals without a target, the shadowing check), `rules_test.go` (a block and a release age per member, the wiki level, the manifest) | the stub's two registries; `.vsix` files of a few hundred bytes |

The classes local and virtual have no e2e case: their gallery has the shape a remote's has.
