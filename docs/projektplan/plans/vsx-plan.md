# vsx · VS Code extensions for the editors that read an Open VSX registry, in the classes remote, local and virtual

> **State (2026-12-20):** specified, nothing built, no package in work; the second format of the owner's order of 2026-12-20 ("CRAN,
> Editor-Erweiterungen und Hex so einplanen"), built after Conan and after the next week's open security gaps; the local and the virtual
> class follow the remote by the owner's word of the same day ("Ja, lokal und virtuell nach VSX-10 einplanen"). Specified:
> [formats/vsx.md](../../spec/formats/vsx.md) (R-VSX-001 to R-VSX-034, Q-VSX-1 to Q-VSX-34, H-4430 to H-4449) and on the owning pages the
> preset's row of R-REPO-062 ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)), R-SIG-002's and R-SIG-044's rows
> ([signatures.md](../../spec/signatures.md)) and the ecosystem `VSCode` in R-VULN-003
> ([vulnerability-scanning.md](../../spec/vulnerability-scanning.md)). Thirteen packages, 33 builder-days; none changes the platform's
> contract. Two of the four questions for the owner are answered, two are open (below). A package that lands is deleted here in the same
> commit.

Written by the development agent on 2026-12-20 against `main` at `37bcc113f`, the local and the virtual class (VSX-11 to VSX-13) against
`ec7ff7d1b` the same day. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the source of VS Code 1.151.1 (tag `1.151.1`, commit `5333c1dd6782`), Open VSX's server and ovsx 1.5.0 (tag
`v1.5.0`, commit `a2dd0d02439d`), VSCodium 1.143.17232, code-server 4.151.0, Theia 1.78.0, or in the bundle of Kiro 1.7.61 (Code 1.145.0);
**[V-live]** one request to open-vsx.org or OSV, or one read of the page or terms named, on 2026-12-20; **[V-run]** code-server 4.151.0,
VSCodium 1.143.17232, VS Code 1.151.1's CLI, Kiro 1.7.61's CLI and ovsx 1.5.0, each run on 2026-12-20 in a container (`linux/arm64`)
against a stand-in gallery that logged every request; **[I]** computed or inferred. Builder-days and the seconds of tests to come are
estimates [I].

## Settled first: which editors can use Quader, what they send, what the terms allow

The brief's precondition, settled before the packages (the facts and their sources are the spec's table "Client behaviour this page relies
on"):

| Editor or tool | How it is pointed at another gallery | What it sends | Credential | Offered |
|---|---|---|---|---|
| VS Code 1.151.1 | only `extensions.gallery.serviceUrl` or the policy `ExtensionGalleryServiceUrl`, in the desktop workbench, for a signed-in account VS Code's check admits (a GitHub account of one of `product.json`'s `accessSKUs` or a GitHub Enterprise, from 1.137 an Entra work account); its CLI asks the Marketplace whatever is set [V-doc, V-run] | the gallery manifest at the service URL, then the gallery API | a bearer of Entra ID where the manifest asks; none for GitHub accounts [V-doc] | **no** (R-VSX-005, Q-VSX-5): not run with such an account |
| VSCodium 1.143.17232 | `VSCODE_GALLERY_*` or the user's `product.json` [V-run] | `POST extensionquery` (flags `950`, `439`), `Manifest`, `VSIXPackage` [V-run] | none; URL user information dropped [V-run] | yes, the level `public` |
| code-server 4.151.0 | `EXTENSIONS_GALLERY` [V-run] | the same [V-run] | `Bearer` from `authorizationHeaderToken` [V-run] | yes, any level |
| Kiro 1.7.61 | the policy `ExtensionGalleryServiceUrl`, `https` only, no account check; the CLI ignores it [V-doc, V-run] | the gallery API [V-doc] | none [V-doc] | yes, the level `public` |
| Devin Desktop (formerly Windsurf) | two user settings, a restart [V-live] | not seen | not known | yes, marked "not tested by Quader" (H-4443) |
| Cursor (Grok Build since 2026-11-30) | no documented setting; its own proxy of Open VSX [V-live] | — | — | **no** (Q-VSX-6) |
| Theia 1.78.0 | `VSX_REGISTRY_URL` [V-doc] | Open VSX's REST: `api/-/search`, `api/v2/-/query`, `files.download` [V-doc] | none | yes, the level `public` |
| ovsx 1.5.0 | `--registryUrl`, `OVSX_REGISTRY_URL` [V-doc] | `get`: `api/<ns>/<ext>` and the file [V-run]; `publish`: `api/version`, `api/-/size-limit`, `POST api/-/publish` chunked [V-run] | `get` none; `publish` Bearer (registry ≥ 1.3.0) or `?token=` [V-doc] | `get` yes; `publish` to a local, or through a virtual to its deploy target (R-VSX-027, VSX-11) |

**An unmodified VS Code cannot be pointed at Quader by its user.** Its CLI ignores the setting; its workbench takes another gallery only
for an organization whose accounts its check admits, and that path was not run here. The plan serves the editors that can and says so on
the setup page.

**The terms.** The Microsoft Visual Studio Marketplace and NuGet.org Terms of Use (last updated December 2026) [V-live] allow Marketplace
offerings only with Microsoft's products and forbid "a catalog, repository, mirror or feed of Offerings … including … using any such feed
with Cursor, other forks of Visual Studio Code, or any other product or service that is not an In-Scope Product and Service": **no
Marketplace preset**, and the remote reads Open VSX's REST API, which the Marketplace does not serve, so no remote can read it at all
(Q-VSX-7). Open VSX's Website Terms of Use (11 February 2021) and its Publisher Agreement 1.1 (September 2025) [V-live] grant the Eclipse
Foundation distribution "through multiple tiers of distribution" and license every extension to end users under its publisher's licence
(MIT where none is named): **the preset `open-vsx`**, bound by its anonymous rate limit (`x-ratelimit-limit: 10800` [V-live]). Cursor's and
Devin Desktop's galleries are product galleries whose terms were not read: no presets.

**Security, settled:** an extension runs unsandboxed with the developer's rights; the campaigns of 2025 and 2026 (the spec's security
notes, with sources) came as clones, as counterfeit namespaces, as packs and dependencies, and as updates of established extensions whose
publishers were taken over (OSV's `MAL-2026-2230` to `2232` and `MAL-2026-5161` and `5162` [V-live]). The plan answers each: publisher and
name rules, a minimum release age, OSV's `VSCode` records, the malware gate, identity and Open VSX's Ed25519 signature checked at every fill
(the editors offered check none themselves), and the control manifest that makes VSCodium and code-server remove what Quader blocks.

## vsx in one flow

An install from code-server's CLI through a remote of Open VSX, and a pinned install:

```mermaid
flowchart TB
  S["EXTENSIONS_GALLERY='{serviceUrl: …/api/vsx/acme/open-vsx/vscode/gallery,<br/>controlUrl: …/vscode/control, authorizationHeaderToken: $QUADER_TOKEN}'<br/>code-server --install-extension redhat.vscode-yaml"] --> Q["POST vscode/gallery/extensionquery<br/>ExtensionName redhat.vscode-yaml, flags 950 (VSX-4)"]
  Q --> D{"rows of the extension<br/>within the period?"}
  D -- "no" --> U["GET open-vsx.org/api/redhat/vscode-yaml<br/>and api/v2/-/query …includeAllVersions=true (VSX-3)"]
  U --> R["rows: versions × platforms, timestamps,<br/>engine, deps, pack, signature listed"]
  D -- "yes" --> F
  R --> F["filter: delivery rules, release age (7 days),<br/>exposure, malicious findings (VSX-6, VSX-7)"]
  F --> A["answer: newest delivered version, Quader's URLs,<br/>UUID v5 of the ID, no VsixSignature (VSX-4)"]
  A --> V["GET vscode/asset/…/2.0.0/Microsoft.VisualStudio.Services.VSIXPackage"]
  V --> ST{"stored?"}
  ST -- "no" --> FILL["fetch .vsix (302 to openvsx.eclipsecontent.org), .sha256, .sigzip, key<br/>check identity, digest, Ed25519 (VSX-2, VSX-3)"]
  FILL --> G
  ST -- "yes" --> G["malware gate, vulnerability block (VSX-6)"]
  G --> OK[".vsix to the editor"]
  C["GET vscode/control (VSX-7)"] --> M["malicious: blocked extensions and publishers<br/>→ the editor removes them"]
```

An organization's own extension, published through a virtual over a local and the remote, then installed from the same URL:

```mermaid
flowchart TB
  P["OVSX_PAT=$QUADER_TOKEN ovsx publish acme.hello-1.0.0.vsix<br/>--registryUrl …/api/vsx/acme/vsx-all"] --> V["GET api/version (maxExtensionSize) · GET api/-/size-limit (VSX-11)"]
  V --> U["POST api/-/publish → the deploy target vsx-own (VSX-12)"]
  U --> C["untrusted read, identity, once per version and platform,<br/>deploy, claims, shadowing check of a first publish (VSX-11)"]
  C --> K["commit: rows, auto claim acme.hello;<br/>malware gate, OSV, receipt attestation"]
  K --> E["code-server --install-extension acme.hello<br/>against …/vsx-all/vscode/gallery"]
  E --> M["merge per extension: claims first, so acme.hello<br/>comes from vsx-own and open-vsx is never asked (VSX-12)"]
```

## The platform, today and what the format needs

| Topic | Today [V] | What vsx needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| A remote's documents and files | `PrepareFill`, `OnFill`, `Rewrite`, `AcceptResponse`, `UpstreamQuery` of [remote.go](../../../internal/formats/remote.go) (lines 96 to 143) | Open VSX's REST documents with periods, files, the search passed through [V-live] | none | R-VSX-012, R-VSX-013 (VSX-3) |
| A read that takes a body | Hugging Face's `POST paths-info` is a `Metadata` route ([huggingface/format.go](../../../internal/formats/huggingface/format.go) line 254) and a Bastion `ReadWithBody` fact ([catalog/bastion.go](../../../internal/formats/catalog/bastion.go)) | `POST extensionquery` [V-run] | none | R-VSX-007, R-VSX-011 (VSX-3, VSX-4) |
| Untrusted archives and documents | `NewZip`, `ReadEntry`, `OpenEntry` with `Entries`, `Ratio`, `Deadline` ([untrusted/zip.go](../../../internal/formats/untrusted/zip.go), [limits.go](../../../internal/formats/untrusted/limits.go)), the JSON and XML readers ([json.go](../../../internal/formats/untrusted/json.go), [xml.go](../../../internal/formats/untrusted/xml.go)) | `extension/package.json`, `extension.vsixmanifest`, the `.sigzip`'s members, a web resource [V-doc] | none | R-VSX-014, R-VSX-015 (VSX-2) |
| Ed25519 | Go's standard library `crypto/ed25519.Verify` and `crypto/x509.ParsePKIXPublicKey` | pure Ed25519 over the whole `.vsix` [V-doc], a PEM `SubjectPublicKeyInfo` key [V-live] | none | R-VSX-015 (VSX-2) |
| The signature store | `signature_objects.scheme` takes a closed list (R-SIG-003); a scheme was added by a migration before ([00315_signature_scheme_gem_x509.sql](../../../internal/meta/postgres/migrations/00315_signature_scheme_gem_x509.sql)) | the scheme `openvsx-ed25519` | a migration `<n>_signature_scheme_openvsx.sql` | R-VSX-015 (VSX-6) |
| Rows and rendering | formats keep side tables in `internal/formatdata/<f>`, render from rows (R-ARCH-012), one migration per format | extensions, versions × platforms, foreign UUIDs | a migration `<n>_vsx.sql` (the next free number at landing; 00325 on `37bcc113f`) | R-VSX-013 (VSX-3) |
| Versions | SemVer leaves are per format (`cargo/semver`, `composer/semver`, `pub/pubver` in [layers.go](../../../internal/archtest/layers.go)) | SemVer 2.0 precedence | a leaf `formats/vsx/version` | R-VSX-003 (VSX-1) |
| Advisories | `vulnerabilityEcosystems()` lists thirteen ([config/vulnerabilities.go](../../../internal/config/vulnerabilities.go) line 115) | `VSCode` and its variant `VSCode:https://open-vsx.org` [V-live] | `VSCode` in the list; the variant matched by the format's adapter, as Composer's Drupal records | R-VSX-019 (VSX-6) |
| Blocking by publisher and name | the delivery rules of R-CUR-001 ([internal/remotecuration](../../../internal/remotecuration)) by `section`, `package`, `version` | a pattern `<ns>.*` per publisher | none | R-VSX-021 (VSX-7) |
| A minimum release age | none on the server: npm's is the client's (R-NPM-012); FULL.md G parks it "per format after npm" | versions younger than N days left out | a format setting (`SettingsSchema`) and the filter of the format's rendering | R-VSX-022 (VSX-7; the owner chose it on 2026-12-20, question 2) |
| The control manifest | no such route; `rules.Set` of [internal/remotecuration/rules](../../../internal/remotecuration/rules/rules.go) decides a name and a version (`Decide`, `Counts`, `Len`) and lists no rule | `GET vscode/control` with `malicious` [V-doc], which names each blocked extension and publisher | a `Computed` route of the format, and a listing of a set's block rules of the kinds `package` and `section` on `rules.Set` (found while planning the virtual class; the remote's manifest needs it as well) | R-VSX-023 (VSX-7) |
| Presets | `catalog.UpstreamPreset` with `ExtraHosts` ([catalog.go](../../../internal/formats/catalog/catalog.go) line 264) | `open-vsx` and its content host [V-live] | none | R-VSX-016 (VSX-3) |
| The connection test | stages and the format's `ProbeHinter` ([remote.go](../../../internal/formats/remote.go) line 632) | `api/version`, an extension document, four hints | none | R-VSX-017 (VSX-8) |
| The upstream catalogue | the port `Catalogue` ([catalogue.go](../../../internal/formats/catalogue.go) line 19) | `api/-/search` and the documents | none | R-VSX-018 (VSX-8) |
| Requests without a credential | the anonymous subject reads `public` (R-AUTH-037, R-AUTHZ-033) on an endpoint with `auth.anonymous` (R-EP-010) | the editors without a credential | none | R-VSX-006 (VSX-3) |
| Error bodies | the Bastion's shape `npm`, `{"error": …}` ([catalog/bastion.go](../../../internal/formats/catalog/bastion.go)) | Open VSX's `ResultJson` [V-doc] | none | R-VSX-011 (VSX-3) |
| The e2e leg's paths | the word rule of `format_paths` in [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `vsx` matches no tracked file below `internal/` and `cmd/` | a list that matches the format's files alone | none: the word rule | R-VSX-026, Q-VSX-1 (VSX-10) |
| The client in CI | client images by set in [client-images.sh](../../../.github/scripts/client-images.sh), pins in [versions.env](../../../tools/versions.env) | code-server 4.151.0 [V-run] | the set `vsx`, the pin `E2E_VSXCLIENTS_IMAGE` by digest | R-VSX-026, Q-VSX-24 (VSX-10) |
| The receipt attestation | `AttestationSubjects` and the declaration's `Attests` ([signatures.go](../../../internal/formats/signatures.go) lines 32 and 160), which `Register` asks of every format (R-SIG-044) | every `.vsix` named a subject | none; VSX-3 declares it with the format (this plan's first version left it out) | R-SIG-044's row (VSX-3) |
| Virtual resolution | `Resolver` ([virtual.go](../../../internal/formats/virtual.go) line 234: `Plan`, `KeepsAway`, `Artifact`, `Metadata` through the merged-metadata cache, `DeployTarget`, `ShadowCheck`) and `VirtualAdapter` (line 63: `Strategy`, `Merge`, `LocalDocument`, `ArtifactPrefix`) | one merged document per extension a query names; a search over the members; the virtual's manifest | none | R-VSX-031 to R-VSX-033 (VSX-12) |
| Writes through a virtual | the dispatcher's `redirectClass` hands a write route the virtual's class does not serve to the deploy target, `405 no_deploy_target` without one ([dispatcher.go](../../../internal/api/dispatch/dispatcher.go) line 555) | ovsx's publish, unpublish and `create-namespace` through the virtual | none; `api/-/size-limit`, a read, serves the class virtual and asks `DeployTarget` itself | R-VSX-032 (VSX-12) |
| A remote member's rules in a merge | `MemberDelivery` ([delivery.go](../../../internal/formats/delivery.go) line 82) | each member's block rules for the virtual's manifest | the listing of the control manifest's row | R-VSX-033 (VSX-12) |
| The page's upload | `ScreenPublisher` ([view.go](../../../internal/formats/view.go) line 102) and the token of [upload_tokens_api.go](../../../internal/api/v1/upload_tokens_api.go); a format without a `RawDeployer` takes nothing through `/files/` (`FilesSeam.RawDeploy`, [hooks.go](../../../internal/formathost/hooks.go) line 390) | **Upload extension** to `api/-/publish` | none | R-VSX-029 (VSX-11, VSX-13) |
| Copy, trash, removal | `ItemsCopier` ([copy.go](../../../internal/formats/copy.go)), `ItemsRestorer` and `RemovalLocker` ([formats.go](../../../internal/formats/formats.go) lines 401 and 456); `Register` refuses a local format with package names that declares neither a copier nor `NoCopy` | a copy, a restore, a delete beside a publish | none | R-VSX-029 (VSX-11) |
| Claims and the shadowing check | R-REPO-023's claims; R-REPO-048's check reads `PackageDocumentPath` ([formats.go](../../../internal/formats/formats.go) line 184) | `api/<ns>/<ext>`, which Open VSX answers `404` for an extension it lacks [V-doc] | none | R-VSX-028, R-VSX-032 (VSX-11, VSX-12) |

`ContractVersion` stays 28 ([formats.go](../../../internal/formats/formats.go) line 84 [V]): every hook the format uses exists.

**Where FULL.md, the catalogue and the spec differ from the code** (FULL.md's row is corrected in this change; the catalogue is not):

| FULL.md or the catalogue said | Read on 2026-12-20 | Verdict |
|---|---|---|
| FULL.md: "VS Code, Cursor, Kiro, Windsurf / Devin (remote)" | VS Code takes no gallery from its user, Cursor documents no setting [V-doc, V-run, V-live] | VSCodium, code-server, Kiro, Devin Desktop, Theia (R-VSX-004) |
| PKG-AI-018: upstreams Marketplace, Open VSX, Cursor's, Windsurf's | the Marketplace's terms forbid it [V-live]; the other two are product galleries | Open VSX alone (Q-VSX-8) |
| PKG-AI-018: `product.json` of the installation edited, updates disabled, the companion CLI does it | an update undoes it; the brief forbids it | settings, policies, environment (Q-VSX-4) |
| PKG-AI-018: `<repository URL>/_apis/public/gallery` | Theia and ovsx take an Open VSX URL [V-doc] | Open VSX's paths below the repository URL (Q-VSX-3) |
| PKG-AI-018: "the editors cannot send authentication headers" | code-server sends a Bearer [V-run] | Bearer where sent, `public` elsewhere (R-VSX-006) |
| PKG-AI-018: "VS Code cannot verify Open VSX signatures; users must install without verification" | true of VS Code [V-doc]; Quader checks the signature at the fill and lists no signature asset | Q-VSX-13 |
| PKG-AI-019: a reference token as the URL's last segment | R-AUTH-001 reads no credential from a path [V] | refused (Q-VSX-16) |
| PKG-AI-021 (Later): curation of IDE extensions | the delivery rules exist [V] | specified now (R-VSX-021 to R-VSX-023) |
| PKG-AI-018: "Classes: remote only. Local and virtual repositories are not supported." | the owner's word of 2026-12-20: local and virtual after VSX-10 | the three classes (Q-VSX-2; R-VSX-027 to R-VSX-034) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| VSX-1 | The leaves of names and the query: the ID rule and its fold (Open VSX's accepted characters read from its validator), SemVer 2.0 precedence, the target platforms, the gallery query's parser with its bounds, the UUID v5 of an ID and a namespace | R-VSX-003, R-VSX-007 (the parser), R-VSX-009 (the UUIDs) | `internal/formats/vsx/{names,version,platform,query}/`, `internal/archtest/layers.go` | unit: SemVer's precedence table, the bodies of code-server's and VSCodium's runs as fixtures (under 1 KB each), each bound; about 1 s | 2 | — |
| VSX-2 | The leaves of a `.vsix`: `extension/package.json` and `extension.vsixmanifest` read through the untrusted zip, JSON and XML readers (identity, engine, dependencies, pack, platform, the web-extension flag), the `.sigzip` reader and the Ed25519 check against a PEM key | R-VSX-014 (the reads), R-VSX-015 (the check) | `internal/formats/vsx/{vsix,sigzip}/`, `internal/archtest/layers.go` | unit: `.vsix` files of under 2 KB and keys generated in the test, each mismatch, a ratio bomb of declared size, a short signature, a key of another type; about 1 s | 2 | — |
| VSX-3 | The format with the class remote: descriptor and every catalog fact (the preset `open-vsx` with its extra host, the probe path, the settings schema with `minimumReleaseAge`, the scheme declared with `Attests` and `AttestationSubjects` naming every `.vsix`, which `Register` and kit check 18 ask, the Bastion facts with `ReadWithBody`), every route declared (answering `404` until VSX-4, VSX-5 and VSX-7), the store and its migration, the remote's reads of Open VSX's REST documents and files with periods, the redirect to the extra host, held versions, the fill's checks (identity, `.sha256`, signature), errors in `npm`'s shape, Bearer and anonymous reads; the counting stub; R-ARCH-003's tree, R-ARCH-005's, R-API-079's, R-AUTH-033's and R-STOR-071's rows, the format in `api/openapi.yaml`'s enums; `docs/developer/vsx.md` | R-VSX-001, R-VSX-002, R-VSX-006, R-VSX-011 to R-VSX-014, R-VSX-015 (the fill), R-VSX-016 | `internal/formats/vsx/{format,routes,remote,documents,fill,store,errors,bastion,paths,filter}.go` and the handlers' stubs in `{gallery,assets,restapi,control}.go`, `internal/formatdata/vsx/store.go`, `internal/meta/postgres/migrations/<n>_vsx.sql`, `internal/meta/postgres/queries/vsx.sql`, `internal/formats/all/all.go`, `internal/app/wire_vsx_remote.go`, `api/openapi.yaml`, `test/vsxstub/` on `test/stubkit`, `test/integration/vsxremote/`, `docs/spec/architecture.md`, `docs/spec/api-and-ui.md`, `docs/spec/identity-and-authentication.md`, `docs/spec/storage.md`, `docs/developer/vsx.md`; the generated `docs/developer/format-capabilities.md` and `docs/manual/reference/formats.md` (`make generate`, with the reasons `internal/tools/refdocs` asks of a format for what it does not do) | kit `TestR_VSX_001_Conformance`; integration `vsxremote` (`remote_test.go`, `fill_test.go`, `auth_test.go`, `routes_test.go`): one request per period, an absence, the redirect, a `429`, each refused fill, the three access paths; about 4 s | 4 | VSX-1, VSX-2 |
| VSX-4 | The gallery: the query answered from rows for name and ID lookups, the search through the upstream's `api/-/search`, the flags, the paging, Quader's URLs and IDs, a foreign UUID resolved and kept; `latest`, `item`, the asset routes, `unpkg` | R-VSX-007 to R-VSX-009 | `internal/formats/vsx/{gallery,assets,ids}.go`, `test/integration/vsxremote/{gallery,ids}_test.go` | unit: the renderer over rows, 0.3 s; integration (the install, pinned and search queries as code-server sends them, each asset, a foreign UUID); about 1.5 s | 3.5 | VSX-3 |
| VSX-5 | Open VSX's read API: the extension documents, `api/v2/-/query`, `api/-/query`, `api/-/search`, the files, `api/-/public-key`, `api/version`; a remote of a Quader repository | R-VSX-010 | `internal/formats/vsx/{restapi,restsearch}.go`, `test/integration/vsxremote/rest_test.go` | unit: the documents over rows, 0.2 s; integration (Theia's query and search, `ovsx get`, a remote of a Quader); about 1 s | 2 | VSX-3 |
| VSX-6 | Signatures and advisories: the scheme `openvsx-ed25519` in the store (migration, R-SIG-003's list) and the version's signature shown, kit check 18; OSV's `VSCode` in `vulnerabilityEcosystems()` and the adapter that matches both spellings by the folded ID; the malware gate's answers (kit check 17, R-MAL-016's row); R-VULN-038's list | R-VSX-015 (the store), R-VSX-019, R-VSX-020 | `internal/formats/vsx/{signatures,vulnerability}.go`, `internal/meta/postgres/migrations/<n>_signature_scheme_openvsx.sql`, `internal/config/vulnerabilities.go`, `test/integration/vsxremote/{advisory,malware}_test.go`, `docs/spec/signatures.md`, `docs/spec/malware-scanning.md`, `docs/spec/vulnerability-scanning.md` | unit: the match, 0.2 s; kit checks 17 and 18; integration (a record of the test's database refuses a version, the EICAR string in one member); about 1 s | 2.5 | VSX-3 |
| VSX-7 | Curation for the editors: the delivery rules over IDs and publishers in every answer and asset, the packs' and dependencies' decisions, the minimum release age (the owner's "Option A", question 2), the control manifest with the listing of a rule set's block rules it needs on `rules.Set` | R-VSX-021 to R-VSX-023 | `internal/formats/vsx/{filter,releaseage,control}.go`, `internal/remotecuration/rules/rules.go`, `test/integration/vsxremote/rules_test.go` | unit: the release age at a fixed clock, the manifest of three rules, 0.2 s; integration (a blocked publisher, a pack's blocked member, a one-day-old version, the manifest after a block); about 1 s | 2.5 | VSX-4 |
| VSX-8 | The connection test's two stages and four hints, the probe, the catalogue's `Search` and `Lookup`, the mirror by IDs and patterns, the preset's repository in the project `upstream`; R-REPO-065's, R-REPO-066's, R-CUR-023's and R-OPS-049's rows | R-VSX-017, R-VSX-018 | `internal/formats/vsx/{hint,catalogue,mirror}.go`, `test/integration/vsxremote/catalogue_test.go`, `docs/spec/repositories-and-proxy.md`, `docs/spec/remote-curation.md`, `docs/spec/operations-and-observability.md` | unit: the hints, 0.2 s; kit: probe and catalogue; integration (the test against the stub, a search, a mirror pass of two extensions); about 1 s | 1.5 | VSX-4 |
| VSX-9 | The screens and the setup: the snippets per editor (R-VSX-004), the level line and VS Code's sentence, the guide, `guide-titles.ts`, the creation flow with the preset, the extension's page (versions, platforms, pack and dependencies with their decisions, the signature, the readme), "Block this publisher" and "Block this extension", the renders and the manual's shot | R-VSX-004, R-VSX-005, R-VSX-024, R-VSX-025 | `internal/formats/vsx/{setup,view}.go`, `internal/formats/vsx/guide/`, `web/src/app/features/setup/clients.ts`, `web/src/app/features/guides/guide-titles.ts`, `web/src/app/shared/per-format.ts`, `web/src/app/features/repositories/` (creation), `web/src/app/views/packages/` (the extension's blocks), `docs/manual/` | unit (`vsx`): every snippet, 0.2 s; web unit under 1 s; renders `vsx-*` and `setup-vsx-*`, about 8 tests | 3 | VSX-7, VSX-8 |
| VSX-10 | The e2e set `vsx`: the client image (`test/e2e/vsxclients`, code-server 4.151.0 by digest with the forwarder), the stub in the cluster, the two cases, the leg's word in `FORMATS` and `format_paths`, `workflow_job_owner`, `pin_owner`, `e2e-vsx`, the nightly's `format-vsx`, the lanes' minutes, the screens' format list, test-cost.md's section | R-VSX-026 | `test/e2e/vsx_test.go`, `test/e2e/vsxclients/`, `deploy/dev/{vsxstub,vsx-clients}.yaml`, `deploy/dev/e2e.sh`, `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`, `.github/workflows/release.yml`, `.github/workflows/performance.yml`, `internal/tools/ciworkflows/`, `web/e2e/renders/selection.ts`, `docs/developer/test-cost.md` | e2e, two cases, two extensions of one file each; the step about 60 s, the leg about 9 runner-minutes | 2 | VSX-7 |
| VSX-11 | The local class: the class and its facts in `format.go` (claims and pins, the namespace rule `.`, `PackageDocumentPath` `api/<ns>/<ext>`, the `ScreenPublisher`, no `RawDeployer`), the four routes `api/-/size-limit`, `api/-/publish`, `api/<ns>/<ext>/delete`, `api/-/namespace/create` and `api/version`'s `maxExtensionSize`; the publish with the spool, R-VSX-028's checks and the commit writing the rows of VSX-3's tables (no migration of its own); the reads of R-VSX-030 and the search over rows; the unpublish, `ItemsRestorer`, `RemovalLocker`, `ItemsCopier`; `create-namespace`; the guide's section of the class (kit check 8 asks every class); R-AUTH-033's row; `docs/developer/vsx.md` | R-VSX-027 to R-VSX-030 | `internal/formats/vsx/{format,routes,publish,checks,local,localsearch,delete,copy,namespace}.go`, `internal/formats/vsx/guide/`, `test/integration/vsxlocal/`, `docs/spec/identity-and-authentication.md`, `docs/developer/vsx.md`; the generated capability pages | unit: the checks, the once-rule, the search's order, 0.5 s; kit checks 9, 18 and 31; integration `vsxlocal` (`publish_test.go`, `delete_test.go`, `reads_test.go`) with ovsx's and code-server's requests as logged; about 4 s | 4 | VSX-9, VSX-10 |
| VSX-12 | The virtual class: the class in `format.go`, `Virtual()` and its adapter (`Strategy`, `Merge` by version and platform, `LocalDocument`, `ArtifactPrefix`), the gallery's lookups and the REST reads through `Resolver.Metadata` per extension, the search over the members (`Plan`, `KeepsAway`), the assets through `Resolver.Artifact`, `api/-/size-limit` and `api/version` for the deploy target, the virtual's control manifest from each member's rules (`MemberDelivery` and VSX-7's listing) and claims, each member's release age; the guide's section of the class; test-cost.md's rows of `vsxlocal` and `vsxvirtual` | R-VSX-031 to R-VSX-033 | `internal/formats/vsx/{virtual,virtualsearch,virtualcontrol}.go`, changes in `{format,gallery,restapi,control,publish}.go`, `internal/formats/vsx/guide/`, `test/integration/vsxvirtual/`, `docs/developer/test-cost.md` | unit: the merge and the manifest, 0.3 s; kit check 5 and the explanation's check (Q-REPO-690); integration `vsxvirtual` (`merge_test.go`, `publish_test.go`, `rules_test.go`); about 4 s | 2.5 | VSX-11 |
| VSX-13 | The screens and the setup of a local and a virtual: the three creation flows, **Upload extension** (the format's API file and upload dialog), the setup's tab **ovsx publish** and the virtual's level line, the claim line in the details, a local version's **Not signed** and uploader, a virtual version's member; the renders and the manual | R-VSX-034 | `internal/formats/vsx/setup.go`, `web/src/app/api/vsx-api.ts`, `web/src/app/features/repositories/content/vsx-upload-dialog.ts`, `web/src/app/views/packages/` (the format's blocks), `docs/manual/` | unit (`vsx`): the tab, 0.1 s; web unit under 1 s; renders `new-vsx-*`, `repository-vsx-*`, `setup-vsx-*`, about 6 tests | 1.5 | VSX-12 |

vsx: 33 builder-days [I], 25 for the remote (VSX-1 to VSX-10) and 8 for the local and the virtual class (VSX-11 to VSX-13), where question 1
estimated 6.5: the unpublish, the copy and the namespaces' answer (1 day) and the virtual's control manifest and search over the members
(0.5) were not in that estimate. At most four builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | VSX-1 (0 to 2), VSX-3 (2 to 6), VSX-4 (6 to 9.5), VSX-7 (9.5 to 12), VSX-9 (12 to 15), VSX-11 (15 to 19), VSX-12 (19 to 21.5), VSX-13 (21.5 to 23) |
| 2 | VSX-2 (0 to 2), VSX-5 (6 to 8), VSX-8 (9.5 to 11) |
| 3 | VSX-6 (6 to 8.5) |
| 4 | VSX-10 (12 to 14) |

The longest chain is VSX-1 → VSX-3 → VSX-4 → VSX-7 → VSX-9 → VSX-11 → VSX-12 → VSX-13, about 23 days; the remote alone is usable after
VSX-10 and VSX-9, at day 15. VSX-11 starts after VSX-10, by the owner's word, and after VSX-9, which writes the guide
(`internal/formats/vsx/guide/`) that VSX-11 extends: kit check 8 fails a class the guide does not cover. VSX-11 to VSX-13 run one after
the other, as each changes `format.go` or builds on the class before. VSX-1 and VSX-2 are leaves of their own and run side by side.
Among the remote's packages, VSX-3 declares every route and writes `format.go` with every fact, the preset, the probe path, the settings
schema and the scheme included, so no later package of the remote changes `format.go`; it binds each route to a handler in the file of
the package that answers it
(`gallery.go`, `assets.go`, `restapi.go`, `control.go`, each answering `404` until then), so no later package of the remote changes
`routes.go`. VSX-4,
VSX-5 and VSX-6 start together on files of their own (`gallery.go`, `restapi.go`, `vulnerability.go`), each with its own test file in
`vsxremote`. VSX-7's filter is called by the renderers of VSX-4 and VSX-5 through `filter.go`, which VSX-3 writes as a pass-through and
VSX-7 alone changes, so VSX-7 changes neither renderer. The word `vsx` of the leg's list
starts with VSX-3's first shared file (`<n>_vsx.sql`), so VSX-10 adds no pattern that matches no file.

**What each package must not assume.** VSX-3 must not assume that an upstream answers with a `302` (another Quader and a private Open VSX
answer the file at once), that every version lists a signature, or that every row comes from an upstream's document (VSX-11 writes the
same rows from a publish); VSX-4 must not assume that a query names one extension, that its
criteria come in one filter, or that an editor sends `ExtensionName` once it holds a UUID; VSX-5 must not assume Theia's and ovsx's
members beyond what their sources read; VSX-6 must not assume that OSV's names are lower case or that a record names one version; VSX-7
must not assume a timestamp on a document of an upstream other than open-vsx.org; VSX-9 must not show Devin Desktop's snippet as tested;
VSX-10 must not assume network access from the client pod (the stub is the upstream); VSX-11 must not assume that a `.vsix`'s two
members agree, that ovsx sends a length, or that a retry sends other bytes; VSX-12 must not assume that a query names extensions of one
member, that the remote member is open-vsx.org, or that a member that blocks a publisher holds none of its names.

**Shared files to schedule** with the other formats in work (CRAN and Hex of the same order, Conan's packages): the migration numbers
(`<n>_vsx.sql`, `<n>_signature_scheme_openvsx.sql`, the next free ones at landing); `internal/tools/coverage/coverage_test.go` (the counts
are those of the commit that lands this plan's change); R-REPO-062's table and R-SIG-044's (this change) and R-REPO-066's
repositories (VSX-8); `internal/config/vulnerabilities.go` (VSX-6); `internal/remotecuration/rules/rules.go`, the listing of block rules
(VSX-7); `.github/scripts/{e2e-legs,client-images}.sh`, `tools/versions.env`,
`release.yml`, `performance.yml` and `lanes_test.go`'s `nightlyMinutes` (VSX-10); `web/e2e/renders/selection.ts`'s `FORMATS`,
`SCREEN_FORMATS` and budget (VSX-10 alone, so VSX-9 and VSX-10 run side by side); the generated capability pages
`docs/developer/format-capabilities.md` and `docs/manual/reference/formats.md` (every format's registering package writes them with
`make generate`; a conflict is resolved by running it again). `ContractVersion` is not raised.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-VSX-026). Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
(the means of five formats [V]) and §59, Composer's leg measured on 2026-12-19 [V]; vsx's numbers are estimates [I] that the packages
replace by measured ones in §17's table.

| Tier | vsx [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | about 5 (the leaves 2, the format 3) | 88 | about 1 s of the unit job's wall time |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | about 16 in three areas: `vsxremote` 8, `vsxlocal` 4, `vsxvirtual` 4 | 200 | about 16 s, spread over the shards the areas go into |
| e2e leg, minutes | about 9: the step about 60 s, the image's load and `make dev-up` the rest, as Cargo's leg with a larger image (§59: Composer's about 8 with an image of 223 MB) | 18 | 0 on a push that does not change the format's own files; about 9 runner-minutes on one that does |
| Client image | `codercom/code-server:4.151.0`, 1.02 GB unpacked on `linux/arm64` [V-run: `docker images`]; a build from the release tarball on a slim base may be smaller (VSX-10 measures) | — | 0 on other pushes: only vsx's leg loads it |
| Renders, tests / runner-minutes | about 14 / 2.5 (8 of the remote, 6 of VSX-13) | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 9 (`format-vsx`) | 18 | 0 |

- **What each e2e case shows that no cheaper tier does**: an editor's own gallery client reading Quader: its query and its flags, the
  asset it downloads, its Bearer from `EXTENSIONS_GALLERY`, a pin's second query, its words for a refused asset and for a `401`. The
  checks, the signature, the rules, the release age, the IDs, the REST API and the other editors' requests are the integration area's,
  with the requests as each client sent them (logged on 2026-12-20 [V-run]).
- **No e2e case for the local and the virtual class** (R-VSX-026): a virtual's gallery has the remote's shape, which the two cases show;
  the publish is ovsx's requests as logged, proven in `vsxlocal` and `vsxvirtual`; ovsx is not in the client image. The leg gains nothing.
- **No size.** Payloads are `.vsix` files of one `package.json` and one `extension.js` line, under 2 KB, built at test time; the bounds
  (64 KiB of query, 100 criteria, 1 MiB members, the zip's entries) are unit cases of declared sizes and counts, not data. Open VSX's
  256 MiB extensions are never fetched in a test.
- **The nightly's lane**: `format-vsx` joins the lane that ends first when VSX-10 lands (by `nightlyMinutes` of `lanes_test.go`; on
  `37bcc113f` lanes of 8 to 10 minutes per format set [V]).

**With 25 formats.** vsx adds constants and nothing per other format: three integration areas of about 16 s together, about 5 unit seconds, one leg of
about 9 runner-minutes that only its own paths start, one client image only that leg loads, and about 9 minutes in a lane of the nightly.
Under the structure §4.4 measured (every push starting every format's leg) a mean format cost about 28.6 runner-minutes per push and 25
formats 939 [V]; under the owner's rule of 2026-11-20 a push of shared code runs npm's leg alone, so vsx adds 0 to such a push and about 9
to its own.

## Screens

By the owner's "simple by default" (R-UI-067): **New VS Code extension repository** offers local, remote and virtual. The remote's plain
path is the key, **Upstream URL** (`https://open-vsx.org/` in the field; **Open VSX** as the one-click choice), **Authentication** at None and **Test
connection** with its stages (Registry, Extension API). Access is the members and the visibility; the setup says that VSCodium, Kiro,
Theia and Devin Desktop need the level Public. The release age (7 days in the field), the mirror, the periods and the delivery rules stay
in the details. An extension's page shows its display name and icon, the namespace with Open VSX's verified mark as the upstream's claim,
**Versions** by version and date with **Pre-release** marked, **Platforms**, **Extension pack** and **Dependencies** with each one's
decision, **Signature** ("Signed by the upstream registry, verified", **Not signed**, **Key unavailable**), **Install** per editor and the
readme; the `.vsix`'s SHA-256, the extension's UUID and the key's ID stand in the details with a copy action (R-UI-283). "Block this
publisher" and "Block this extension" stand on the page for whoever may write the rules. Rendered before landing in both schemes, wide and
narrow, with an extension of twelve versions, four platforms, a pre-release, a pack of three with one blocked, an unsigned version and a
deprecated extension, and the creation flow (hard rule 11). The local's plain path is the key; the virtual's the key, **Members** and
**Deploy target**; claims, pins and reservations stay in the details. **Upload extension** stands on a local and on a virtual with a
deploy target; the setup's tab **ovsx publish** sets `OVSX_PAT` from the environment, and the virtual's level line says that the editors
without a credential need it and every member Public. A local version shows **Not signed** and who uploaded it; a virtual's version its
member where the caller may read it (R-VSX-034, VSX-13).

## Questions for the owner

1. **Local and virtual repositories after the remote?** Answered on 2026-12-20: "Ja, lokal und virtuell nach VSX-10 einplanen". Planned as
   VSX-11 to VSX-13 (8 builder-days, the estimate of 6.5 corrected above), specified as R-VSX-027 to R-VSX-034 (Q-VSX-2).
2. **A minimum release age of 7 days for this format now?** Answered on 2026-12-20, of the options (a) a setting of the remote, 7 days in
   the field, in the details, (b) 0 in the field, (c) a condition of the delivery rules for every format: "Option A" (Q-VSX-19). VSX-7
   builds it; in a virtual each remote member applies its own setting and a local's versions are never held back (Q-VSX-33).
3. **Is there an account to run VS Code once against Quader?** VS Code takes a gallery other than Microsoft's only for a signed-in GitHub
   account of the plans its `product.json` lists (GitHub Enterprise and GitHub's business and enterprise seats) or an Entra work account.
   One run with such an account would show what VS Code sends and whether it can be offered (about 1.5 builder-days for the gallery
   manifest and the setup [I]). **Recommendation: not offered until such a run; if you or a customer has such an account, a run of an hour
   settles it** (H-4430).
4. **A registry signature of Quader's on a local extension, for `ovsx verify`?** Your rule of 2026-11-19 (R-SIG-044) brings a registry
   signature that a client checks with one command back to you. `ovsx verify <id> --registryUrl <repo>` is such a command, but only for
   Open VSX's own form: pure Ed25519 over the whole `.vsix`, a key at `api/-/public-key/<id>` [V-doc]. The installation's signing identity
   cannot make it (ECDSA or RSA only, R-SIG-045), so it would need a key per local repository with its rotation, a new scheme and the
   worker's signing, about 2 builder-days [I]; no editor checks it (H-4432), only `ovsx verify` and a remote of another Quader would.
   **Recommendation: no for now** (Q-VSX-29): every `.vsix` gets the receipt attestation of stage 2, a local version shows **Not signed**
   and who uploaded it, and `ovsx verify` says plainly that there is nothing to verify (H-4446).
