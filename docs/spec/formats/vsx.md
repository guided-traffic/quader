# VS Code extension repositories

Status: specified on 2026-12-20 for the second of the formats of the owner's order of that day (CRAN, editor extensions, Hex); nothing of
it is built. Every requirement names the package of [vsx-plan.md](../../projektplan/plans/vsx-plan.md) that builds it (`VSX-<n>`); no
package changes the platform's contract, and the plan's table says what each shared mechanism already offers. Facts marked [V] were read
in the code at `37bcc113f` (2026-12-20).

This page specifies how Quader serves extensions of the VS Code extension API (`.vsix` files) to the editors built on VS Code's code that
read an extension gallery other than Microsoft's: the format `vsx` with the class `remote` (the owner's decision of 2026-12-20: remote
only, Open VSX as the upstream); the two protocols such an editor or tool speaks, the gallery API of the VS Code family and Open VSX's own
REST API; how a remote reads an Open VSX registry and checks every `.vsix` it stores, its Open VSX signature included; which editors can be
pointed at a repository and how, and that an unmodified VS Code cannot; what the terms of the Visual Studio Marketplace and of Open VSX
decide; and the security an organization gets for code that runs with each developer's rights: advisories, the malware gate, blocking by
publisher and name, a minimum release age and the list of blocked extensions an editor reads. Mechanisms shared by all formats are owned
by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the remote request path, flights, periods, the negative cache, failures and `429`, integrity, presets, probes, mirrors, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-005, R-REPO-024 to R-REPO-029, R-REPO-044, R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-066, R-REPO-079) |
| Ingestion, items, the trash can, quotas, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge, requests without a credential, the client authentication matrix | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-033, R-AUTH-037) |
| Visibility levels, actions, name patterns, the cache fill | [authorization.md](../authorization.md) (R-AUTHZ-003, R-AUTHZ-005, R-AUTHZ-033) |
| Endpoints, their anonymous ceiling, exposure, metadata URLs | [endpoints.md](../endpoints.md) (R-EP-003, R-EP-010, R-EP-012, R-EP-018) |
| Client setup, guides, the connection test, deprecation, dependencies, a hash as a detail | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-062, R-UI-049, R-UI-067, R-UI-283, R-UI-288) |
| Format contract, kit, untrusted input, the route table, rendering from rows | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| Advisories, the download block, refusals in the protocols' shapes | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-015, R-VULN-016) |
| The malware gate, signatures, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-003, R-SIG-022), [bastion.md](../bastion.md) (R-BAS-095) |
| Delivery rules, the upstream catalogue | [remote-curation.md](../remote-curation.md) (R-CUR-001 to R-CUR-003, R-CUR-007) |

Covers: [features/formats/ai-and-ide.md](../../features/formats/ai-and-ide.md#ide-extension-marketplaces) `PKG-AI-018`, `PKG-AI-019`
(refused, Q-VSX-16) and the Later entry `PKG-AI-021`. `PKG-AI-020` (JetBrains plugins) is a format of its own and not part of this page.

External references, normative wherever this page does not say otherwise: Open VSX's server and its REST API
([eclipse/openvsx](https://github.com/eclipse/openvsx), `RegistryAPI.java`, `adapter/VSCodeAPI.java`), its gallery adapter as VS Code's
gallery client reads it (`src/vs/platform/extensionManagement/common/extensionGalleryService.ts` of
[microsoft/vscode](https://github.com/microsoft/vscode)), VS Code's
[extensions in enterprise environments](https://code.visualstudio.com/docs/enterprise/extensions), the
[Microsoft Visual Studio Marketplace and NuGet.org Terms of Use](https://aka.ms/vsmarketplace-ToU),
Open VSX's [Website Terms of Use](https://open-vsx.org/terms-of-use) and the
[Eclipse Foundation Open VSX Publisher Agreement](https://www.eclipse.org/legal/documents/eclipse-openvsx-publisher-agreement.pdf).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<repo>` | The repository URL, `https://quader.example.com/api/vsx/<p>/<r>` *(example)*: an Open VSX registry URL, what Theia's `VSX_REGISTRY_URL` and ovsx's `--registryUrl` take; every route is below it |
| `<gallery>` | `<repo>/vscode/gallery`, the gallery service URL a VS Code family editor takes |
| `<p>/<r>` | The project key and the repository key; `open-vsx` is the example key of a remote |
| `<ns>`, `<ext>` | An extension's namespace (VS Code's "publisher") and name, as Open VSX and the editors write them: `redhat`, `vscode-yaml` |
| `<id>` | The extension ID `<ns>.<ext>`, `redhat.vscode-yaml`; compared without regard to case (R-VSX-003) |
| `<v>` | A version, SemVer 2.0: `1.18.0`, `2.1.2026121808` |
| `<tp>` | A target platform: `universal`, `web`, `win32-x64`, `win32-arm64`, `linux-x64`, `linux-arm64`, `linux-armhf`, `alpine-x64`, `alpine-arm64`, `darwin-x64`, `darwin-arm64` |

"An extension" is a package in Quader's sense, named by `<id>`; "a version" is `<v>` of it; a version has one `.vsix` per target platform
it was built for. "The editors" are the editors and tools of R-VSX-004.

Tags: [V] read in this repository's code at `37bcc113f`; [V-doc] read on 2026-12-20 in the source of VS Code 1.151.1 (tag `1.151.1`,
commit `5333c1dd6782`: `extensionGalleryService.ts`, `extensionGalleryManifest.ts`, `extensionManagement.ts`,
`abstractExtensionManagementService.ts`, the gallery manifest service of the workbench, `extensionsViewlet.ts`, and `product.json` of the
`linux-arm64` build), of Open VSX's server and its CLI ovsx 1.5.0 (tag `v1.5.0`, commit `a2dd0d02439d`: `RegistryAPI.java`,
`adapter/VSCodeAPI.java`, `publish/ExtensionVersionIntegrityService.java`, `json/ResultJson.java`, `cli/src/registry.ts`), of VSCodium
1.143.17232 (`docs/extensions.md` and its gallery patch), of code-server 4.151.0 (`docs/FAQ.md`, `patches/marketplace.diff`,
`patches/signature-verification.diff`), of Theia 1.78.0 (`ovsx-http-client.ts`, `vsx-extension-resolver.ts`, `vsx-environment-impl.ts`),
in the bundle and `product.json` of Kiro 1.7.61 (built on Code 1.145.0), and in the documentation pages named where a fact uses them;
[V-live] one request to open-vsx.org or OSV, or one read of the page named, on 2026-12-20; [V-run] the client named, run on 2026-12-20 in a
container against a stand-in gallery that logged every request: code-server 4.151.0 (`codercom/code-server:4.151.0`), VSCodium
1.143.17232 (`linux-arm64`), VS Code 1.151.1's CLI (`linux-arm64`), Kiro 1.7.61's CLI (`linux-arm64`) and ovsx 1.5.0 under Node 26
(`node:26-slim`); [I] inferred, proven by the test the requirement names.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| A VS Code family editor reads its gallery from `product.json`'s `extensionsGallery`: `serviceUrl`, `itemUrl`, `extensionUrlTemplate` (`…/{publisher}/{name}/latest`), `resourceUrlTemplate` (`…/{publisher}/{name}/{version}/{path}`), `controlUrl`; VS Code's own points at `marketplace.visualstudio.com/_apis/public/gallery`, VSCodium's and Kiro's at `open-vsx.org/vscode/gallery`, code-server's default at the same | [V-doc] `product.json` of each; code-server's `marketplace.diff` | R-VSX-002, R-VSX-008 |
| VS Code 1.151.1 takes another gallery only from the setting `extensions.gallery.serviceUrl` (application scope) or the policy `ExtensionGalleryServiceUrl`, in the desktop workbench only, and only for a signed-in account its account check admits: a GitHub account whose plan is one of `product.json`'s `accessSKUs` or whose organization is a GitHub Enterprise, or (from 1.137) a Microsoft Entra work or school account with `extensions.gallery.authProvider: microsoft`; it then reads the service URL as a gallery manifest (`resources`, `capabilities`). VS Code's documentation: "VS Code Server and VS Code for the Web are not supported", "Rehosting extension files does not remove the subscription and sign-in requirements" | [V-doc]; [the enterprise page](https://code.visualstudio.com/docs/enterprise/extensions) [V-live] | R-VSX-005 |
| VS Code 1.151.1's CLI (`code --install-extension`) ignores the setting and asks the Marketplace (`CONNECT marketplace.visualstudio.com:443`); Kiro 1.7.61's CLI ignores the policy and asks open-vsx.org | [V-run] | R-VSX-005, R-VSX-004 |
| Kiro's workbench takes the policy `ExtensionGalleryServiceUrl` without the account check ("Policy-bypass: skipping sign-in"), refuses a URL that is not `https`, and appends `/vscode/gallery` to a URL that names a host alone (Kiro 1.5.37 and later); the policy is set by `/etc/kiro/policy.json`, a macOS configuration profile or `Software\Policies\Microsoft\Kiro` on Windows | [V-doc] the bundle; [Kiro's page](https://kiro.dev/docs/ide/editor/extension-registry/) [V-live] | R-VSX-004 |
| VSCodium takes the gallery from `VSCODE_GALLERY_SERVICE_URL`, `VSCODE_GALLERY_ITEM_URL`, `VSCODE_GALLERY_EXTENSION_URL_TEMPLATE`, `VSCODE_GALLERY_RESOURCE_URL_TEMPLATE` and `VSCODE_GALLERY_CONTROL_URL`, or from a `product.json` in the user's configuration folder (`~/.config/VSCodium/` on Linux); both worked in its CLI. It sends no `Authorization` and drops a user and password in the URL | [V-doc]; [V-run] | R-VSX-004, R-VSX-006 |
| code-server takes the whole `extensionsGallery` from the JSON of `EXTENSIONS_GALLERY` and sends `Authorization: Bearer <authorizationHeaderToken>` on every gallery request when the member is set; its FAQ calls the use of Microsoft's marketplace "against their Terms of Use" | [V-doc] `marketplace.diff`, FAQ; [V-run] | R-VSX-004, R-VSX-006 |
| Devin Desktop (formerly Windsurf) reads the user settings `devin.marketplaceExtensionGalleryServiceURL` (default `https://marketplace.windsurf.com/vscode/gallery`) and `devin.marketplaceGalleryItemURL`, after a restart; by default it "downloads extensions from an Open VSX mirror" | [V-live] [Devin's page](https://docs.devin.ai/desktop/advanced); not run | R-VSX-004 |
| Cursor, renamed Grok Build on 2026-11-30, reads extensions through its own proxy of Open VSX; its documentation names no setting for another gallery, only team controls (a cooldown, an allow list, Open VSX signatures required) | [V-live] [its page](https://docs.grok.com/build/agents-window/help/customization/extensions); not run | R-VSX-004 |
| Theia reads `VSX_REGISTRY_URL` (default `https://open-vsx.org`) and asks Open VSX's REST API: `api/-/search` and `api/v2/-/query?extensionId=<id>&includeAllVersions=true&targetPlatform=<tp>`, then downloads `files.download` of the answer; it sends no credential | [V-doc] | R-VSX-004, R-VSX-010 |
| The install of a VS Code family editor: `POST <gallery>/extensionquery` with `Accept: application/json;api-version=3.0-preview.1`, one criterion `ExtensionName` (filter type 7), `Target` (8) `Microsoft.VisualStudio.Code` and `ExcludeWithFlags` (12) `4096`, flags `950` (latest version only, files, properties, asset URI) for the newest and `439` (all versions) for a pinned `@<v>`; then `GET <assetUri>/Microsoft.VisualStudio.Code.Manifest` and `GET <assetUri>/Microsoft.VisualStudio.Services.VSIXPackage?redirect=true&targetPlatform=<tp>&install=true`. Headers: `User-Agent: VSCode <version> (<product>)`, `X-Market-Client-Id`, `X-Market-User-Id` | [V-run] code-server, VSCodium | R-VSX-007, R-VSX-008 |
| An editor that knows an extension's gallery ID (every installed one) asks by `ExtensionId` (4) instead of the name; an editor's search sends `SearchText` (10), `Category` (5), `Tag` (1) or `Featured` (9) with a sort and a page | [V-doc] `extensionGalleryService.ts` | R-VSX-007, R-VSX-009 |
| An answer whose status is not `200` ends the install with the editor's own words: a `401` to the query is "Extension '<id>' not found." in code-server's CLI, with no prompt for a credential | [V-run] code-server | R-VSX-006, R-VSX-011 |
| VS Code checks a `.vsix`'s signature when the version lists `Microsoft.VisualStudio.Services.VsixSignature`, with Microsoft's chain (`vsce-sign`); an Open VSX signature fails it and the editor asks to "Install Anyway"; VSCodium and code-server switch the check off; Kiro ships no `vsce-sign` | [V-doc]; [VS Code's page](https://code.visualstudio.com/docs/editor/extension-marketplace#_the-extension-signature-cannot-be-verified-by-vs-code) [V-live] | R-VSX-015 |
| The control manifest at `controlUrl` (`malicious`, `deprecated`, `search`, `migrateToPreRelease`): the editor refuses to install a listed ID ("Can't install '<id>' extension since it was reported to be problematic.") and removes an installed one; an entry without a `.` names a publisher | [V-doc] `extensionGalleryService.ts`, `abstractExtensionManagementService.ts`, `extensionsViewlet.ts` | R-VSX-023 |
| ovsx 1.5.0: `ovsx get <id>` asks `GET api/<ns>/<ext>` and the file `files.download` without a credential; `ovsx publish` asks `GET api/version` first (a registry of 1.3.0 or later gets the token as `Bearer`, an older one as `?token=`), then `api/-/size-limit` and `POST api/-/publish` with a chunked body; an error body's `error` is printed | [V-doc] `registry.ts`; [V-run] | R-VSX-010, R-VSX-011 |

## The format

### R-VSX-001 · The format and its descriptor
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-3).

- **The format** `vsx` (Q-VSX-1), named **VS Code extensions** where a person reads it: repositories of the class `remote` alone (the
  owner, 2026-12-20, Q-VSX-2), served at `/api/vsx/<p>/<r>/`. The repository URL is an Open VSX registry URL (R-VSX-002).
- **The descriptor** declares: the display name; the OSV ecosystem `VSCode` (R-VSX-019); the probe path `api/version` and the one preset
  `open-vsx` (R-VSX-016, R-VSX-017); the signature scheme `openvsx-ed25519` in the role `registry` (R-VSX-015); no `RawDeployer`, no
  `ScreenPublisher`; no runtime; the Bastion's error shape `npm` and the query as a read with a body (R-VSX-011); the format setting
  `minimumReleaseAge` (R-VSX-022).
- **The package and its versions**: a package is an extension `<id>`; a version is `<v>`; a version holds one `.vsix` per target platform
  (R-VSX-003).

Acceptance criteria:

- Kit `TestR_VSX_001_Conformance`: the descriptor, the class, every route of R-VSX-002 answered.

### R-VSX-002 · The repository URL and the routes below it
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-3 declares every route; VSX-4, VSX-5 and VSX-7 answer them).

The routes are Open VSX's own paths below the repository URL (Q-VSX-3), so every tool that takes an Open VSX URL takes `<repo>` as it is:

| Route below `<repo>/` | Method | Kind | Answer |
|---|---|---|---|
| `vscode/gallery/extensionquery` | `POST` | Metadata, a read with a body | The gallery's query (R-VSX-007) |
| `vscode/gallery/{ns}/{ext}/latest` | `GET` | Metadata | The extension with its newest version, in the query's shape (R-VSX-008) |
| `vscode/item?itemName=<id>` | `GET` | Computed | `302` to the extension's page in Quader (R-VSX-008) |
| `vscode/asset/{ns}/{ext}/{v}/{assetType}` | `GET` | Download or Metadata | A file of the version (R-VSX-008) |
| `vscode/unpkg/{ns}/{ext}/{v}/{path...}` | `GET` | Download | A file inside the `.vsix`, the editor's web resources (R-VSX-008) |
| `vscode/control` | `GET` | Computed | The control manifest (R-VSX-023) |
| `api/{ns}/{ext}`, `api/{ns}/{ext}/{v}`, `api/{ns}/{ext}/{tp}`, `api/{ns}/{ext}/{tp}/{v}` | `GET` | Metadata | Open VSX's extension document (R-VSX-010) |
| `api/{ns}/{ext}/{v}/file/{name}`, `api/{ns}/{ext}/{tp}/{v}/file/{name}` | `GET` | Download or Metadata | A file of the version (R-VSX-010) |
| `api/-/search`, `api/-/query`, `api/v2/-/query` | `GET` | Volatile or Metadata | Open VSX's search and query (R-VSX-010) |
| `api/-/public-key/{id}` | `GET` | Metadata | The upstream's public key, as stored (R-VSX-015) |
| `api/version` | `GET` | Computed | `{"version": "1.5.0"}` (R-VSX-010) |

- Every other path below `<repo>/` is `404` in the shape of R-VSX-011. A write (`api/-/publish`, a namespace's creation, a delete) is `405`:
  the class is `remote` (R-VSX-001).
- `HEAD` answers every `GET` route without its body.

Acceptance criteria:

- Kit `TestR_VSX_001_Conformance`: each route's kind and example path; integration `vsxremote` (`routes_test.go`): every route of the
  table once, a write `405`, an unknown path `404`.

### R-VSX-003 · Extensions, versions and target platforms
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (packages VSX-1 and VSX-3).

- **The extension ID** is `<ns>.<ext>`; both parts are matched without regard to case, as Open VSX and the editors match them, and kept in
  the spelling of the upstream's document. Quader's name rule (R-REPO-005) folds to lower case: the patterns of the delivery rules, the
  exposure rules and the claims, the OSV names and the row key all compare the folded ID (Q-VSX-21). A name that is no `<ns>.<ext>` of the
  characters Open VSX accepts is `400` before any upstream request.
- **Versions** are SemVer 2.0, ordered by its precedence; a pre-release in the SemVer sense (`1.2.0-beta.1`) and Open VSX's pre-release
  flag (`preRelease`, a version the publisher marked for the editors' pre-release channel) are two facts, both kept and shown.
- **Target platforms**: a version has one `.vsix` per target platform of the list above; `universal` is the platform of a `.vsix` built for
  none. A version's facts (engine, dependencies, pack) are read per platform. The exposure rules' `versions` and `prereleases` dimensions
  (R-EP-012) take `<v>` and the SemVer pre-release.

Acceptance criteria:

- Unit `vsx/names`, `vsx/version`, `vsx/platform`: the ID rule and its fold, SemVer 2.0's precedence table, the platform list; under 1 s.

## Editors and access

### R-VSX-004 · The editors and how each reaches a repository
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-9 writes the setup of R-VSX-024; the facts are the table's).

Quader offers the editors and tools that take a gallery or registry URL from a setting, a policy or the environment that Quader's setup
can name, without a change to the installed program (Q-VSX-4):

| Editor or tool | Where the URL goes | Credential it sends | Reads the control manifest |
|---|---|---|---|
| VSCodium | `VSCODE_GALLERY_*` in the environment, or `product.json` in the user's configuration folder [V-run] | none [V-run] | yes, `VSCODE_GALLERY_CONTROL_URL` [V-doc] |
| code-server | `EXTENSIONS_GALLERY`, a JSON of `product.json`'s `extensionsGallery` [V-run] | `Bearer` from `authorizationHeaderToken` [V-run] | yes, its `controlUrl` [V-doc] |
| Kiro | the policy `ExtensionGalleryServiceUrl` [V-doc] | none [V-doc] | no: its `controlUrl` is empty and no policy sets it [V-doc] |
| Devin Desktop | the user settings `devin.marketplaceExtensionGalleryServiceURL` and `devin.marketplaceGalleryItemURL` [V-live] | not known: not run (H-4443) | not known |
| Theia | `VSX_REGISTRY_URL` of its backend [V-doc] | none [V-doc] | no |
| ovsx (`ovsx get`) | `--registryUrl` or `OVSX_REGISTRY_URL` [V-doc] | none for a read [V-run] | no |

- **Not offered**: VS Code itself (R-VSX-005); Cursor (Grok Build), which documents no setting for another gallery (Q-VSX-6); any setup that
  edits the `product.json` of an installed program (the catalogue's way), which an update undoes and which needs write access to the
  installation (Q-VSX-4).
- Each editor's CLI and extension view use the same gallery; an editor's own extensions view searches through Quader (R-VSX-007).

Acceptance criteria:

- e2e `vsx` (R-VSX-026) with code-server's CLI; the other editors' requests are the ones logged on 2026-12-20 [V-run], proven in the
  integration tier (`vsxremote`, `editors_test.go`) with each editor's headers and bodies.

### R-VSX-005 · VS Code itself is not served
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-9 writes the paragraph).

- An unmodified VS Code cannot be pointed at a Quader repository by its user: its CLI asks the Marketplace whatever the setting says
  [V-run], and its workbench takes another gallery only for a signed-in account its account check admits (the table above) [V-doc].
- Quader offers no VS Code setup (Q-VSX-5). The setup page names VS Code, says in one sentence that it reads extensions only from
  Microsoft's Marketplace or, for organizations with the GitHub or Microsoft Entra accounts VS Code asks for, from a private marketplace,
  and lists the editors of R-VSX-004. The policy path for such organizations is not offered until a run with such an account shows what
  VS Code sends (H-4430).
- The version page's download of a `.vsix` is the download every format's file has, not a VS Code setup.

Acceptance criteria:

- Unit (`vsx`, `setup_test.go`): the setup names no VS Code configuration; the render `setup-vsx` shows the paragraph.

### R-VSX-006 · Authentication: a Bearer token, or the public level
Priority: **P2** · Covers: PKG-AI-018, PKG-AI-019

Status: **Not built** (package VSX-3; R-AUTH-033's rows).

- **code-server** sends `Authorization: Bearer <token>` on every request; a read token (R-AUTH-022) reads what its principal may read. The
  setup puts the token in the environment of the code-server process, never in a file it writes (R-VSX-024).
- **VSCodium, Kiro, Theia and ovsx's reads send no credential** [V-run, V-doc], and Devin Desktop's is not known: such a request runs as
  the anonymous subject (R-AUTH-037) and reads a repository whose artifacts are `public` (R-AUTHZ-033) on an endpoint whose
  `auth.anonymous` is `true` (R-EP-010). An organization that wants its gallery reachable only inside its network gives the repository the
  level `public` and serves it through an endpoint of its network with exposure rules that admit that repository alone (R-EP-012); the
  setup says so (R-VSX-024, H-4431).
- A repository that is not `public` answers an anonymous request `401` with the challenge of R-AUTH-002 (R-AUTH-037); the editors print
  it as "not found" [V-run], so the setup shows the level the editor needs before the snippet.
- **No token in the URL** (PKG-AI-019 refused, Q-VSX-16): Quader never reads a credential from a path or a query (R-AUTH-001); a token in a
  gallery URL would stand in editor settings, policies and access logs. URL user information is dropped by VSCodium [V-run] and is no
  credential either.

Acceptance criteria:

- Integration `vsxremote` (`auth_test.go`): a Bearer read of a `private` repository, an anonymous read of a `public` one, an anonymous
  read of a `private` one `401`, a token in the path not read.

## The gallery

### R-VSX-007 · The gallery's query
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (packages VSX-1, the parser, and VSX-4).

`POST <gallery>/extensionquery` with a JSON body `{"filters": [{"criteria": [{"filterType", "value"}], "pageNumber", "pageSize",
"sortBy", "sortOrder"}], "flags"}`:

- **The body** is read within bounds (Q-VSX-9): at most 64 KiB, at most 10 filters, at most 100 criteria in a filter, a page size of at
  most 100, a value of at most 256 characters; past a bound `413` (R-ARCH-028). A body that is no such JSON is `400`.
- **Lookups** (Q-VSX-10): `ExtensionName` (7) and `ExtensionId` (4) are answered from the rows of R-VSX-013, after the remote has read
  each named extension's document (R-VSX-012); an extension the upstream does not know is left out of the answer, as Open VSX leaves it
  out. `Target` (8) other than `Microsoft.VisualStudio.Code` answers no extension; `ExcludeWithFlags` (12) excludes nothing (Quader holds
  no unpublished version).
- **A search** (`SearchText` 10, `Category` 5, `Tag` 1, a query without a lookup criterion) is passed to the upstream's `api/-/search`
  (R-VSX-012) with the text, the category, the page and the sort mapped to the upstream's `sortBy` (`relevance`, `timestamp`, `rating`, `downloadCount` [V-doc]), and its
  hits are rendered in the gallery's shape; `Featured` (9) answers no extension. A search is Volatile: never cached, never stored.
- **The flags** decide what each extension carries: every version or the newest alone (`IncludeLatestVersionOnly`), the newest stable
  and the newest pre-release (`IncludeLatestPrereleaseAndStableVersionOnly`), files, version properties, the asset URI, categories and
  tags. Statistics (install count, rating) are never carried (Q-VSX-22).
- **The answer** `{"results": [{"extensions": [...], "resultMetadata": [{"metadataType": "ResultCount", "metadataItems": [{"name":
  "TotalCount", "count"}]}]}]}`, `Content-Type: application/json`: per extension `extensionId` and `publisher.publisherId` (R-VSX-009),
  `extensionName`, `displayName`, `shortDescription`, `publisher.publisherName` and `displayName`, `publishedDate`, `lastUpdated`,
  `releaseDate`, `categories`, `tags`, `flags`; per version `version`, `targetPlatform`, `lastUpdated`, `assetUri` and `fallbackAssetUri`
  (both `<gallery>`'s asset route of R-VSX-008), `files` (`assetType`, `source`) and `properties` (`Microsoft.VisualStudio.Code.Engine`,
  `ExtensionDependencies`, `ExtensionPack`, `PreRelease`, `WebExtension`, `LocalizedLanguages`, `Microsoft.VisualStudio.Services.Links.Source`,
  `Branding.Color`, `Branding.Theme`), the members Open VSX's adapter writes [V-live]. Every URL is Quader's, built from the response base
  URL (R-EP-003, R-EP-018).
- **Delivery rules, the release age and exposure** filter every answer (R-VSX-021, R-VSX-022): a version that is not delivered is not
  listed, an extension with no delivered version is left out.

Acceptance criteria:

- Unit `vsx/query`: the parser over the bodies of code-server's and VSCodium's runs (flags `950`, `439`, the search of the extensions
  view), each bound; the renderer over rows; under 1 s.
- Integration `vsxremote` (`gallery_test.go`): the install query and the pinned query as code-server sends them, a search through the
  stub's search, an unknown extension left out.

### R-VSX-008 · The gallery's other routes: latest, item, assets and web resources
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-4).

- `vscode/gallery/{ns}/{ext}/latest` answers one extension with its newest delivered version, in the shape of R-VSX-007 with flags `950`.
- `vscode/item?itemName=<id>` answers `302` to the extension's page in Quader's UI (R-VSX-025), so an editor's "Marketplace" link stays in
  Quader (Q-VSX-12).
- `vscode/asset/{ns}/{ext}/{v}/{assetType}` with an optional `targetPlatform` (default `universal`) answers:

  | Asset type | Answer |
  |---|---|
  | `Microsoft.VisualStudio.Services.VSIXPackage` | The `.vsix` (Download), filled from the upstream on the first request (R-VSX-014); `redirect` and `install` are ignored |
  | `Microsoft.VisualStudio.Code.Manifest` | The version's `package.json`, read from the stored `.vsix` or fetched as the upstream's `manifest` file (Metadata) |
  | `Microsoft.VisualStudio.Services.Content.Details`, `.Content.Changelog`, `.Content.License`, `.Icons.Default`, `.VsixManifest` | The upstream's `readme`, `changelog`, `license`, `icon` and `vsixmanifest` files, fetched once and kept (Metadata) |

  `Microsoft.VisualStudio.Services.VsixSignature` and `.PublicKey` are not listed in the gallery's answers and answer `404` there
  (Q-VSX-13); Open VSX's REST answers carry them (R-VSX-010).
- `vscode/unpkg/{ns}/{ext}/{v}/{path...}` answers the member `extension/<path>` of the stored `.vsix`, read through the untrusted zip
  reader within the bounds of R-VSX-014, with the type of its extension; a member that is not there is `404`; a version not yet stored is
  filled first.
- Every asset passes the gates of a download: delivery rules, release age, the malware gate, the vulnerability block (R-VSX-019 to
  R-VSX-022).

Acceptance criteria:

- Integration `vsxremote` (`gallery_test.go`): `latest`, the item's redirect, each asset type, a web resource and a missing member.

### R-VSX-009 · The gallery's identifiers
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-4).

- An extension's `extensionId` is the UUID of version 5 of its folded `<id>` in a namespace UUID fixed by Quader, and a publisher's
  `publisherId` the same of its folded `<ns>` (Q-VSX-11): the same in every repository and every installation, kept by nobody, so an editor
  moved between Quader repositories keeps its IDs.
- An `ExtensionId` (4) query naming a UUID Quader did not issue (an extension installed from open-vsx.org carries Open VSX's) is resolved
  once through the upstream's `api/v2/-/query?extensionUuid=<uuid>` [V-live] and the pair is kept in a row of the repository, so the update
  check of an editor that moved from Open VSX to Quader finds its extensions; an answer that names nothing leaves the UUID out and is kept
  as absent for the negative period (R-REPO-028).

Acceptance criteria:

- Unit `vsx/query`: the UUIDs of two IDs that differ in case are equal; integration `vsxremote` (`ids_test.go`): a foreign UUID resolved
  through the stub once, then from the row.

### R-VSX-010 · Open VSX's read API
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-5).

The REST reads Theia and `ovsx get` send [V-doc, V-run], and that a remote of another Quader reads (R-VSX-012):

- `api/{ns}/{ext}[/{tp}][/{v}]`: Open VSX's extension document for the newest delivered version, or the one named: `namespace`, `name`,
  `version`, `targetPlatform`, `displayName`, `description`, `timestamp`, `preRelease`, `engines`, `dependencies`, `bundledExtensions`,
  `categories`, `tags`, `license`, `repository`, `homepage`, `bugs`, `verified`, `publishedWithTrustedPublishing`, `deprecated`,
  `replacement`, `downloadable`, `allVersions` (each `<v>` to its URL), `downloads` (each `<tp>` to its URL) and `files` (`download`,
  `signature`, `sha256`, `manifest`, `readme`, `changelog`, `license`, `icon`, `vsixmanifest`, `publicKey`), every URL Quader's. The exact
  members are those Theia's `VSXExtensionRaw` and ovsx's types read (VSX-5 reads them); statistics, reviews and `namespaceAccess` are not
  carried (Q-VSX-22).
- `api/v2/-/query` with `namespaceName`, `extensionName`, `extensionId`, `extensionVersion`, `extensionUuid`, `targetPlatform`,
  `includeAllVersions` (`true`, `false`, `links`), `size` and `offset` (at most 100), `api/-/query` likewise: answered from rows after the
  remote read the extension (R-VSX-012).
- `api/-/search` with `query`, `category`, `targetPlatform`, `size`, `offset`, `sortBy`, `sortOrder`, `includeAllVersions`: passed to the
  upstream's search as R-VSX-007 does, the hits filtered and their URLs Quader's.
- The files below `api/{ns}/{ext}/[{tp}/]{v}/file/{name}`: the `.vsix`, its `.sha256` and `.sigzip`, and the version's documents, as
  R-VSX-008 serves them.
- `api/version` answers `{"version": "1.5.0"}`, the Open VSX server version whose read API this page follows (open-vsx.org answers
  `v1.5.0-ef.1` with its size bounds and its trusted-publishing audience [V-live]; Quader carries none of them, as it takes no upload).

Acceptance criteria:

- Integration `vsxremote` (`rest_test.go`): Theia's query and search and `ovsx get`'s two reads as logged, a remote of a Quader
  repository through `httptest` (one extension, one version).

### R-VSX-011 · Error answers
Priority: **P2** · Covers: quader-only

Status: **Not built** (package VSX-3).

- Every refusal is `{"error": "<text>"}` of `application/json`, the member Open VSX's `ResultJson` writes and ovsx prints [V-doc], with
  `code` beside it where the platform names one (`{"error": <text>, "code": "malware_found"}`); the Bastion's shape is `npm`
  (R-BAS-095), which writes the same, and the query is declared a read with a body (`ReadWithBody`) [V] (Q-VSX-18).
- The editors print their own words for a failed request and never the body [V-run]; the version page and the audit log carry the
  reason.
- R-MAL-016's row: `403` `malware_found` and `malware_not_checked`, `503` `malware_check_pending` with `Retry-After`, at the `.vsix` and at
  a web resource; what an editor does with `Retry-After` was not run (H-4443).

Acceptance criteria:

- Kit check 17 (`R-ARCH-010 check 17 malware answers`) and the Bastion's shape case; unit (`vsx`, `errors_test.go`): every refusal's body.

## The remote class

### R-VSX-012 · The remote reads an Open VSX registry
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-3).

- **The upstream's protocol is Open VSX's REST API** (Q-VSX-7), at the remote's URL (`https://open-vsx.org/` for the preset): the
  extension's document `api/{ns}/{ext}` and its versions `api/v2/-/query?namespaceName=<ns>&extensionName=<ext>&includeAllVersions=true`
  (paged by `size` and `offset`) as documents with the metadata period (R-REPO-024), an absence with the negative period (R-REPO-028); the
  search `api/-/search` passed through (UpstreamQuery); the files `api/{ns}/{ext}/[{tp}/]{v}/file/{name}` as content.
- The upstream's gallery adapter (`vscode/gallery`) is never read, so no upstream that speaks only the gallery API can be a remote's
  upstream (R-VSX-016).
- **Redirects**: open-vsx.org answers a file with `302` to its content host `openvsx.eclipsecontent.org` [V-live]; the remote follows a
  redirect to one of the repository's extra hosts only (the preset's, R-VSX-016), without the credential.
- **The upstream's limits**: open-vsx.org answers an anonymous caller with `x-ratelimit-limit: 10800` [V-live] and with a `429` problem
  document beyond it [V-doc]; a `429` opens the circuit for its `Retry-After` and stored answers are served stale (R-REPO-029); Quader keeps no counter of
  its own of the upstream's limit (H-4441).
- **Credentials to the upstream**: none for open-vsx.org; a remote of another Quader or a private Open VSX sends the remote's credential
  as `Authorization: Bearer` (R-REPO-024's authentication).
- A version the upstream no longer lists stays served from what is stored and says so (R-REPO-079).

Acceptance criteria:

- Integration `vsxremote` (`remote_test.go`) against the counting stub `test/vsxstub`: one upstream request per period, an absence
  remembered, the redirect to an extra host followed and one to another host refused, a `429` with `Retry-After`, a removed version held.

### R-VSX-013 · Rows and rendering
Priority: **P2** · Covers: quader-only

Status: **Not built** (package VSX-3).

- The remote writes rows from the upstream's documents (R-ARCH-012): per extension its ID, display name, namespace, the upstream's facts
  of R-VSX-025; per version and target platform its timestamp (the upstream's `timestamp`, never Quader's clock), the pre-release flag, the
  engine, the dependencies and the pack, the web-extension flag, whether the upstream lists a signature, and once stored the `.vsix`'s
  item and its check (R-VSX-014, R-VSX-015); the foreign UUIDs of R-VSX-009.
- Every answer of R-VSX-007 to R-VSX-010 is rendered from the rows per request, filtered by the caller's delivery, exposure and the release
  age; a rendered answer is never stored.

Acceptance criteria:

- Unit (`formatdata/vsx`): rows from the stub's documents; integration `vsxremote`: an answer rendered for two callers of different
  exposure.

### R-VSX-014 · A `.vsix` is read as untrusted input and checked at the fill
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (packages VSX-2 and VSX-3).

At a remote's fill of a `.vsix`, before the item is stored (`PrepareFill`, `OnFill`):

- **The archive** is read through the untrusted zip reader of R-ARCH-028 (`NewZip`, `ReadEntry`) [V]: the central directory within the
  member count and ratio bounds; the members `extension/package.json` (at most 1 MiB, R-ARCH-028's JSON reader) and `extension.vsixmanifest`
  (at most 1 MiB, its XML reader) read with `ReadEntry`'s bound, under the reader's `Entries`, `Ratio` and `Deadline` of R-ARCH-028 [V];
  nothing is extracted. The bytes stream to storage while their SHA-256 is taken.
- **The identity**: `publisher`, `name` and `version` of `package.json` and `Identity` (`Publisher`, `Id`, `Version`, `TargetPlatform`) of
  `extension.vsixmanifest` equal the requested extension, version and platform; another answer is `502` `upstream_mismatch` and nothing is
  stored.
- **The digest**: the SHA-256 of the bytes equals the upstream's `.sha256` file of the version when the document lists one.
- **The size**: open-vsx.org takes a `.vsix` of up to 256 MiB (`maxExtensionSize` of `api/version`, its ceiling 1 GiB) [V-live]; the
  remote stores what the storage's bounds take and reads no more than the two members of it into memory.
- **The signature**: R-VSX-015.
- A refused fill stores nothing, answers the client `502` and records the reason on the repository's events (Q-VSX-15).

Acceptance criteria:

- Unit `vsx/vsix`: a `.vsix` of under 2 KB built in the test, each mismatch, a member above its bound, a ratio bomb of declared size;
  integration `vsxremote` (`fill_test.go`): each refusal of a fill from the stub.

### R-VSX-015 · Open VSX's signature
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (packages VSX-2, VSX-3 and VSX-6).

- **What Open VSX signs** [V-doc]: the whole `.vsix` with Ed25519 (RFC 8032, not the pre-hashed variant); the signature is the 64 bytes of
  the member `.signature.sig` of the version's `.sigzip`, beside `.signature.manifest` and an empty `.signature.p7s`; the key is a PEM
  `SubjectPublicKeyInfo` at `api/-/public-key/<uuid>` [V-live], named by the version's `files.publicKey`.
- **At the fill** the remote fetches the `.sigzip` (zip reader, members at most 64 KiB) and the key (a document of the metadata period) and
  checks the signature over the bytes before the item is stored; a signature that does not verify refuses the fill (`502`
  `upstream_signature_invalid`). A version whose document lists no signature is stored and shown **Not signed**; a key that is no Ed25519
  key, or that cannot be fetched, stores the version as **Key unavailable** and retries the check with the next fill of a document
  (Q-VSX-14).
- **What it proves**: that the `.vsix` is the one the upstream's API host signed, though open-vsx.org serves the file from another host
  [V-live]; the key comes from the same upstream, so it proves nothing against that upstream itself.
- **The store**: a signature object of the new scheme `openvsx-ed25519`, role `registry`, subject the `.vsix` by its SHA-256 (R-SIG-003),
  shown on the version page as "Signed by the upstream registry, verified" with the key's ID in the details (R-UI-283); R-SIG-002's row.
- **What the editors get**: the REST answers carry `signature` and `publicKey` as stored; the gallery's answers list neither (Q-VSX-13),
  so no editor asks the user to install a `.vsix` its own check refuses [V-doc].

Acceptance criteria:

- Unit `vsx/sigzip`: a key pair generated in the test, a good and an altered `.vsix`, a short signature, a key of another type; kit check 18
  (the declaration equals R-SIG-002's row); integration `vsxremote` (`fill_test.go`): a signed fill, an altered one refused, an unsigned one
  stored as **Not signed**.

### R-VSX-016 · The upstream preset and the Visual Studio Marketplace
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-3 registers the preset; VSX-8 the hint).

- **One preset** (R-REPO-062, Q-VSX-8): `open-vsx`, **Open VSX**, `https://open-vsx.org/`, the default, with the extra host
  `openvsx.eclipsecontent.org` that receives no credential [V-live]; no terms mark (Q-VSX-8).
- **No preset of the Visual Studio Marketplace**, and none of Cursor's or Devin Desktop's galleries. The Marketplace's Terms of Use (last
  updated December 2026) [V-live] allow its offerings with Microsoft's products alone: "Marketplace Offerings are intended for use only with
  In-Scope Products and Services and you may not install, reverse-engineer, import or use Marketplace Offerings in products and services
  except for the In-Scope Products and Services", and forbid access "through any means other than directly from Microsoft's publicly
  supported interfaces"; their Security Research Exception adds "you may not use Permitted Data or any Offering to create or operate a
  catalog, repository, mirror or feed of Offerings. This includes using a curated catalog or repository as a source from which Visual Studio
  Code installs or updates extensions, and using any such feed with Cursor, other forks of Visual Studio Code, or any other product or
  service that is not an In-Scope Product and Service."
- **Structurally**: a remote reads Open VSX's REST API alone (R-VSX-012), which the Marketplace does not serve; a remote whose URL is a
  Marketplace host fails its connection test with the hint of R-VSX-017.
- **Open VSX's terms** [V-live] allow what the preset does: the Website Terms of Use (11 February 2021) leave the extensions under their
  publishers' terms; the Publisher Agreement (version 1.1, September 2025) grants the Eclipse Foundation the right to "make available to
  end-users (including through multiple tiers of distribution)" (§3e), licenses every extension to end users under its publisher's
  licence, MIT where it names none (§4a), and lets the Foundation offer "for a fee, enhanced performance of the Registry for specific users"
  (§3g). Nothing in them forbids a caching proxy; the rate limit binds it (R-VSX-012).

Acceptance criteria:

- Unit (the catalog's `checkPresets`): the preset; kit: the preset's URL normalized.

### R-VSX-017 · The connection test
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-8).

The stages of R-UI-288, then two of the format: **Registry**, `GET api/version` (a JSON with `version`), and **Extension API**,
`GET api/redhat/vscode-yaml` with `x-ratelimit-remaining` read (Q-VSX-23). The format's hints:

| Seen | Hint |
|---|---|
| A host of the Visual Studio Marketplace (`marketplace.visualstudio.com`, `*.gallery.vsassets.io`, `*.vscode-unpkg.net`) | The Marketplace's terms allow its extensions only in Microsoft's products; Quader reads Open VSX registries |
| A URL that ends in `/vscode/gallery` | That is an editor's gallery address; enter the registry's address, without `/vscode/gallery` |
| HTML, or `api/version` absent | Not an Open VSX registry |
| `429` | The registry limits requests (`x-ratelimit-limit`); the test says when to try again |

Acceptance criteria:

- Unit (`vsx`, `hint_test.go`): each hint; kit: the probe; integration `vsxremote`: the test against the stub.

### R-VSX-018 · The upstream catalogue and the mirror
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-8).

- **The catalogue** (R-CUR-007): `Search` is the upstream's `api/-/search` (its first page of 50 hits, an ID the text names exactly first);
  `Lookup` and the versions are the extension's documents (R-VSX-012); sizes `perVersion` from `downloadSizes` where the upstream lists them.
- **The mirror** (R-REPO-052) takes extension IDs and patterns of R-REPO-005 and fetches each extension's newest delivered version of every
  platform the remote's setting names (default `universal` and the platforms its versions list); a pattern is expanded by the upstream's
  search, at most 1,000 extensions a pass.

Acceptance criteria:

- Kit: the catalogue's port; integration `vsxremote` (`catalogue_test.go`): a search, a lookup, one mirror pass over two extensions.

## Security

### R-VSX-019 · Advisories from OSV's `VSCode` ecosystem
Priority: **P2** · Covers: PKG-AI-021

Status: **Not built** (package VSX-6).

- OSV publishes the ecosystem `VSCode` [V-live]: `VSCode/all.zip` was 22,596 bytes with 21 records on 2026-12-20, every one an OpenSSF
  malicious-packages record (`MAL-`), named `<ns>.<ext>` with the versions it affects; a record of an extension on open-vsx.org carries the
  ecosystem `VSCode:https://open-vsx.org`, the others plain `VSCode`, read as the Marketplace's [I].
- The format's adapter imports `VSCode` (R-VULN-003) and matches both spellings to a version of a remote of open-vsx.org, the folded
  `<id>` and `<v>`; a remote of another upstream matches the plain records alone (Q-VSX-17). The records of 2026 name established
  publishers' extensions as well as clones: `aquasecurityofficial.trivy-vulnerability-scanner` 1.8.12 and 1.8.13, `checkmarx.ast-results`
  and `checkmarx.cx-dev-assist` on open-vsx.org (MAL-2026-2230 to MAL-2026-2232, 26 March 2026), `nrwl.angular-console` 18.95.0
  (MAL-2026-5161 and MAL-2026-5162, 1 June 2026) [V-live].
- A malicious finding blocks the version's download while the repository's `blockMalicious` holds (the default, R-VULN-015); the version
  stays listed (H-4435).
- No runtime: an extension declares the editor's engine, which is no runtime of R-VULN-056.

Acceptance criteria:

- Unit (`vsx`, `vulnerability_test.go`): the two spellings, the fold, the version match; integration `vsxremote` (`advisory_test.go`): a
  version named by a record of the test's database refused `403`.

### R-VSX-020 · The malware gate
Priority: **P2** · Covers: PKG-AI-021

Status: **Not built** (package VSX-6).

- Every `.vsix` passes the gate before its first delivery (R-MAL-013): the scanner reads the zip's members itself. The answers are R-MAL-016's
  row (R-VSX-011).
- What the gate finds is known malware by signature; the loaders of the campaigns of 2025 and 2026 (obfuscated JavaScript, invisible
  Unicode, a second stage fetched at run time) are found by advisories after the fact and held back by the release age before (H-4444).

Acceptance criteria:

- Kit check 17; integration `vsxremote` (`malware_test.go`): a `.vsix` with the EICAR string in one member refused.

### R-VSX-021 · Blocking by publisher and by name; packs and dependencies
Priority: **P2** · Covers: PKG-AI-021

Status: **Not built** (package VSX-7).

- **The delivery rules** of R-CUR-001 decide every extension and version, with the folded `<id>` as the package name: a `section` rule of
  `<ns>.*` blocks or allows a publisher, a `package` rule an extension, a `version` rule a version; the mode `onlyAllowed` makes the gallery
  an allow list. The screens offer "Block this publisher" and "Block this extension" on the extension's page (R-VSX-025).
- **Packs and dependencies**: an editor installs an extension's `extensionPack` members and `extensionDependencies` by asking the gallery
  for each [V-doc]; each request is decided on its own, so a blocked member is not delivered while the pack is. The version page lists both
  with each member's decision, and a pack or a dependency that is not delivered is marked there (H-4437). The campaign of March 2026 that
  delivered its payload through such members (Socket, below) is why the list is on the page.

Acceptance criteria:

- Integration `vsxremote` (`rules_test.go`): a blocked publisher's extension left out of the query and refused at its asset, a pack whose
  member is blocked.

### R-VSX-022 · A minimum release age
Priority: **P2** · Covers: PKG-AI-021

Status: **Not built** (package VSX-7; the owner's confirmation is asked in the plan).

- The format setting `minimumReleaseAge` of a remote, in days, **7** in the field when a repository is created (Q-VSX-19), 0 to 365, in the
  details of the repository, not in its creation flow: a version whose upstream `timestamp` is younger is not listed, not filled and
  answers `404` at its asset, as a version the upstream does not hold. A version already stored stays served.
- It holds back the newest version of an extension an editor would update to: VS Code family editors update extensions automatically by
  default, so a compromised release reaches every editor on the next update check; the takeovers of 2026 shipped as updates of
  established extensions (R-VSX-019). The value 7 is a judgement, not a measurement (Q-VSX-19).
- A version whose document carries no `timestamp` counts, for the release age alone, as published when the remote first saw it; the page
  shows no date for it (R-VSX-013).

Acceptance criteria:

- Unit (`vsx`, `releaseage_test.go`): the bound at a fixed clock; integration `vsxremote` (`rules_test.go`): a version of the stub one day
  old left out with the setting 7 and listed with 0.

### R-VSX-023 · The control manifest
Priority: **P2** · Covers: PKG-AI-021

Status: **Not built** (package VSX-7).

- `GET <repo>/vscode/control` answers the control manifest VS Code's code reads [V-doc]: `{"malicious": [...], "learnMoreLinks": {...},
  "deprecated": {}, "search": []}`. `malicious` lists each extension a `block` rule of kind `package` names and each publisher a `block` rule
  `<ns>.*` names, and each extension whose every listed version carries an open malicious finding; `learnMoreLinks` links each entry to its
  page in Quader. A version-level block is not listed: the manifest names extensions and publishers only, and an editor removes what it
  lists (Q-VSX-20).
- The setup of VSCodium and code-server sets the control URL (R-VSX-024): an editor then refuses the install of a listed extension and removes
  an installed one [V-doc]. Kiro, Devin Desktop and Theia read no control URL Quader's setup can set (H-4436).
- Computed per request from the rules, `Cache-Control: max-age=300`; the anonymous subject reads it wherever it reads the repository.

Acceptance criteria:

- Unit (`vsx`, `control_test.go`): the manifest of three rules and a finding; integration `vsxremote`: the manifest after a block.

## Clients and screens

### R-VSX-024 · The setup
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-9).

The setup page of a repository (R-UI-049), one tab per editor of R-VSX-004, the plain path first:

- **VSCodium**: the five `VSCODE_GALLERY_*` variables (`SERVICE_URL` `<gallery>`, `ITEM_URL` `<repo>/vscode/item`,
  `EXTENSION_URL_TEMPLATE` `<gallery>/{publisher}/{name}/latest`, `RESOURCE_URL_TEMPLATE` `<repo>/vscode/unpkg/{publisher}/{name}/{version}/{path}`,
  `CONTROL_URL` `<repo>/vscode/control`), and in the details the same as the user's `product.json` with its folder per system.
- **code-server**: `EXTENSIONS_GALLERY` with the same members and `authorizationHeaderToken` taken from `QUADER_TOKEN` of the environment;
  for a `public` repository without it.
- **Kiro**: the policy `ExtensionGalleryServiceUrl` `<gallery>`, as `/etc/kiro/policy.json` and with the Windows and macOS places named;
  `https` only.
- **Devin Desktop**: the two settings, then a restart; marked "not tested by Quader".
- **Theia**: `VSX_REGISTRY_URL=<repo>`; **ovsx**: `ovsx get <id> --registryUrl <repo>`.
- The level the editor needs stands above the snippets: "These editors send no credential: the repository's level must be Public"
  (R-VSX-006), with the link to the endpoint's exposure for an organization's network; R-VSX-005's paragraph on VS Code.
- No snippet holds a token's value or a credential in a URL; no snippet changes a program's installation.

Acceptance criteria:

- Unit (`vsx`, `setup_test.go`): every snippet with a public and a private repository; renders `setup-vsx-*`.

### R-VSX-025 · The screens
Priority: **P2** · Covers: PKG-AI-018

Status: **Not built** (package VSX-9).

- **New VS Code extension repository** (R-UI-067): the class remote alone; the key, **Upstream URL** with `https://open-vsx.org/` in the
  field and **Open VSX** as the one-click choice, **Authentication** at None, **Test connection** with its stages (R-VSX-017). The release age
  (R-VSX-022), the mirror, periods and delivery rules stay in the details.
- **An extension's page**: display name and icon, the namespace with Open VSX's verified mark labelled as the upstream's claim, description,
  licence, repository link, categories, **Versions** named by version and date with **Pre-release** marked, **Platforms** per version,
  **Extension pack** and **Dependencies** with each one's decision (R-VSX-021), **Signature** (R-VSX-015), **Install** (the setup's line of
  the chosen editor), the readme rendered by the markup renderer. The `.vsix`'s SHA-256, the extension's UUID and the key's ID stand in the
  details with a copy action (R-UI-283).
- Rendered before landing in both schemes, wide and narrow, with an extension of twelve versions, four platforms, a pre-release, a pack of
  three of which one is blocked, an unsigned version and a deprecated extension (hard rule 11).

Acceptance criteria:

- Renders `vsx-*` and `setup-vsx-*`; the manual's setup shot.

## Tests

### R-VSX-026 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Not built** (each package lands its own cases).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | IDs, versions, platforms, the query's parser and renderer, the `.vsix` and `.sigzip` readers, the Ed25519 check, the hints, the snippets, the control manifest, the release age; the kit's checks | `.vsix` files of under 2 KB and keys generated in the test | about 4 |
| Integration `vsxremote` | R-VSX-002, R-VSX-006 to R-VSX-023 | the counting stub `test/vsxstub`: three extensions of one or two versions, one for two platforms, signed with a key the stub generates | about 8 |
| e2e `e2e (vsx)` | two cases (Q-VSX-24) | the client image with code-server 4.151.0; the stub as upstream | the step about 60 s; the leg about 8 runner-minutes |

- **The e2e cases**, in the client pod with the stack's CA: (1) a `private` remote of the stub and `EXTENSIONS_GALLERY` with the token:
  `code-server --install-extension acme.hello` takes the newest version, `acme.hello@0.9.0` the pinned one, a blocked publisher's extension
  fails; (2) the same remote at `public`, without the token: the install succeeds, and at `private` again it fails as "not found".
- The set is `vsx`; it runs on a push only when the format's own files change (the word rule of `.github/scripts/e2e-legs.sh`; `vsx` matches
  no tracked file below `internal/` and `cmd/` today [V]), and in the nightly as `format-vsx`.
- **Not a test**: VSCodium's, Kiro's and ovsx's requests were logged on 2026-12-20 [V-run] and are proven in the integration tier with the
  requests as they send them.

## Changes to other pages

Made in this change: the preset's row in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); `VSCode` in R-VULN-003's list of ecosystems ([vulnerability-scanning.md](../vulnerability-scanning.md));
the page's rows in [spec/README.md](../README.md). Made by the packages that build the format (the plan's checklist): R-ARCH-003's tree,
R-ARCH-005's route row, R-API-079's row, R-AUTH-033's rows for code-server and the editors without a credential, and R-STOR-071's row (no
editor checks a digest of a `.vsix` it downloads [I]) (VSX-3); R-MAL-016's row,
R-SIG-003's scheme `openvsx-ed25519` (VSX-6); R-REPO-065's probe row, R-REPO-066's preset repository, R-CUR-023's row and R-OPS-049's row
(VSX-8); R-VULN-038's list of formats without a runtime (VSX-6).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| — | — | The classes `local` (an organization's own extensions, published with `ovsx publish` or on the page) and `virtual` (one gallery URL over a local and the remote): out by the owner's decision of 2026-12-20 (Q-VSX-2); an editor reads one gallery, so a local is of use only with a virtual over it. The plan asks the owner whether both follow the remote. |
| — | — | VS Code through the policy `ExtensionGalleryServiceUrl` for organizations whose accounts VS Code admits (R-VSX-005, H-4430). |
| PKG-AI-020 | P2 | JetBrains plugins: a format of its own, not planned here. |

## Security notes

- **An extension runs with the developer's rights**, unsandboxed, from the moment the editor activates it: it reads the workspace, the
  credentials of the user's tools and the network. Quader's part is to decide what reaches the editor: the delivery rules by publisher and
  name (R-VSX-021), the release age (R-VSX-022), the malware gate (R-VSX-020), the malicious records (R-VSX-019), the identity and signature
  checks of every `.vsix` (R-VSX-014, R-VSX-015), and the control manifest that has editors remove what Quader blocks (R-VSX-023).
- **What happened, and what each answers.** A fake "Solidity Language" extension on Open VSX, pushed up the search by its download count,
  stole about USD 500,000 from a developer using Cursor, reported in July 2025
  ([BleepingComputer](https://www.bleepingcomputer.com/news/security/malicious-vscode-extension-in-cursor-ide-led-to-500k-crypto-theft/));
  GlassWorm, self-spreading through stolen publisher tokens and code hidden in invisible Unicode, hit Open VSX in October 2025 and Open VSX
  rotated the tokens ([BleepingComputer](https://www.bleepingcomputer.com/news/security/open-vsx-rotates-tokens-used-in-supply-chain-malware-attack/));
  publish tokens of both registries had leaked in public repositories
  ([GBHackers](https://gbhackers.com/open-vsx-registry-responds-to-leaked-tokens/)); a publisher's account was taken over in January 2026
  and four of its extensions carried the GlassWorm loader
  ([Socket](https://socket.dev/blog/glassworm-loader-hits-open-vsx-via-suspected-developer-account-compromise),
  [The Hacker News](https://thehackernews.com/2026/02/open-vsx-supply-chain-attack-used.html)); 72 extensions delivered it in March 2026
  through `extensionPack` and `extensionDependencies` ([Socket](https://socket.dev/blog/open-vsx-transitive-glassworm-campaign),
  [CSO Online](https://www.csoonline.com/article/4145579/open-vsx-extensions-hijacked-glassworm-malware-spreads-via-dependency-abuse.html));
  73 "sleeper" clones followed in April 2026 ([Socket](https://socket.dev/blog/73-open-vsx-sleeper-extensions-glassworm),
  [BleepingComputer](https://www.bleepingcomputer.com/news/security/glassworm-malware-attacks-return-via-73-openvsx-sleeper-extensions/));
  77 counterfeit extensions in unclaimed namespaces named after Marketplace publishers were removed on 3 August 2026
  ([GBHackers](https://gbhackers.com/fake-open-vsx-extensions/)); Open VSX's own server had a flaw that let a forged request read a new
  token, CVE-2026-90882 ([SentinelOne](https://www.sentinelone.com/vulnerability-database/cve-2026-90882/)), and one that let a single
  click take over every extension ([bloom.security](https://bloom.security/blog/extension-possession-one-click-to-take-over-every-extension-on-open-vsx),
  date not read). Taken over publishers and updates of established extensions (the MAL records of R-VSX-019) are answered by the release
  age and the records; clones and counterfeit namespaces by publisher rules and the `onlyAllowed` mode; packs by the per-member decision.
- **Open VSX's "verified" mark** says the upstream checked a namespace's owner; Quader shows it as the upstream's claim and checks nothing of
  it (H-4445).
- **An anonymous gallery is readable by anyone who reaches the endpoint.** The editors without a credential need the level `public`; an
  organization limits who reaches it with the endpoint and its exposure rules (R-VSX-006).
- **An editor tells the gallery what it has installed**: its update check asks for every installed extension by ID, with
  `X-Market-User-Id` [V-run], so the request log of a repository says which developer machine runs which extensions. The headers are not
  stored beyond the request log's retention.
- **No credential in a URL** (R-VSX-006), and code-server's token stays in the environment of its process.
- **A `.vsix` is untrusted input**: read through the bounded zip, JSON and XML readers, never extracted (R-VSX-014).

## Decisions

Each question below was decided by the development agent from the listed options, but Q-VSX-2, which is the owner's; the choices stand
until the owner objects.

### Q-VSX-1 · A format of its own, `vsx`, named "VS Code extensions"

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: files of shared packages named after a format start its e2e leg by the word rule of `e2e-legs.sh` [V]; `vsx` matches no tracked
file below `internal/` and `cmd/` today [V]. A title names the thing (R-UI-067). The catalogue says "VS Code compatible extension
galleries".

| Option | For | Against |
|---|---|---|
| (a) ID `vsx`, display name "VS Code extensions", "New VS Code extension repository" (chosen) | The name every editor of the family and Open VSX use for what they install; the file type `.vsix`; the word rule works | A VS Code user may expect VS Code to work; the setup says it does not (R-VSX-005) |
| (b) Display name "Open VSX" | What VSCodium, Kiro and Theia call their gallery | Names the Eclipse Foundation's registry, which the repository is not; one upstream |
| (c) "Editor extensions" | Neutral | JetBrains plugins are editor extensions too and a format of their own (PKG-AI-020) |

**Choice:** (a). **Applied in the spec:** R-VSX-001, R-VSX-025, R-VSX-026.

### Q-VSX-2 · The class remote alone

Status: **Decided by the owner** on 2026-12-20 ("CRAN, Editor-Erweiterungen und Hex so einplanen", taking the recommendation: remote only,
Open VSX as the upstream).

Context: an editor reads one gallery URL [V-doc], so an organization's own extensions in a local repository reach an editor only through a
virtual repository over the local and the remote.

| Option | For | Against |
|---|---|---|
| (a) Remote only (chosen by the owner) | The need named: control, caching and scanning of public extensions | No place for an organization's own extensions |
| (b) Remote, local and virtual | One gallery for public and own extensions | More work before the first use; the plan asks the owner whether they follow |

**Choice:** (a). **Applied in the spec:** R-VSX-001, Deferred.

### Q-VSX-3 · The repository URL is an Open VSX registry URL

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Theia and ovsx take an Open VSX URL and append `api/…` [V-doc]; VS Code family editors take any service URL; Kiro appends
`/vscode/gallery` to a URL that names a host alone [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Open VSX's own paths below `<repo>/`: `vscode/gallery`, `vscode/asset`, `vscode/item`, `vscode/unpkg`, `api/…` (chosen) | Every tool that takes an Open VSX URL takes the repository URL as it is; a remote of a Quader is a remote of an Open VSX | Two prefixes below one URL |
| (b) The Marketplace's `_apis/public/gallery` (the catalogue) | What VS Code's own `product.json` names | Theia and ovsx could not use the repository; it suggests a Marketplace |

**Choice:** (a). **Applied in the spec:** R-VSX-002.

### Q-VSX-4 · The editors Quader offers

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the brief: "do not invent a workaround that edits a user's installation". Each editor's way was read or run (R-VSX-004).

| Option | For | Against |
|---|---|---|
| (a) The editors that take the URL from a setting, a policy or the environment: VSCodium, code-server, Kiro, Devin Desktop, Theia, and ovsx's reads (chosen) | Nothing of a program's installation changes; an update keeps the setting | Devin Desktop not run (H-4443) |
| (b) (a) and an edit of the installed `product.json` (the catalogue's way) | Reaches more editors | An update undoes it; it needs write access to the installation; the brief rules it out |
| (c) Only the editors run (VSCodium, code-server) | Every fact run | Kiro's policy and Theia's variable are read in their code and documentation |

**Choice:** (a). **Applied in the spec:** R-VSX-004, R-VSX-024.

### Q-VSX-5 · VS Code is not offered

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-VSX-005. VS Code's [licence](https://code.visualstudio.com/license) asks its user to "comply with any technical limitations in
the software that only allow you to use it in certain ways" [V-live]; the account check is such a limitation; no eligible account was at hand to run the policy path.

| Option | For | Against |
|---|---|---|
| (a) No VS Code setup; the setup says why in one sentence (chosen) | Says plainly what is true; offers nothing that was not run | VS Code's users get no gallery from Quader |
| (b) The policy path for organizations with eligible accounts | Reaches VS Code where its account check admits the users | Not run; what VS Code sends (a bearer of Entra ID, the gallery manifest's capabilities) not seen; Quader would answer a manifest whose use beside Microsoft's private marketplace was not read in its terms |
| (c) A `.vsix` download with `code --install-extension <file>` as the setup | Works today | An installed extension is then updated from the Marketplace by VS Code, outside Quader (not run) |

**Choice:** (a). **Applied in the spec:** R-VSX-005, H-4430.

### Q-VSX-6 · Cursor (Grok Build) is not offered

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: its documentation names no setting for another gallery and reads Open VSX through its own proxy [V-live]; only an edit of the
installed `product.json` would point it elsewhere.

| Option | For | Against |
|---|---|---|
| (a) Not offered (chosen) | Nothing that edits an installation | Its users get no gallery from Quader |
| (b) The `product.json` edit | Works until the next update | The brief rules it out |

**Choice:** (a). **Applied in the spec:** R-VSX-004.

### Q-VSX-7 · The remote reads Open VSX's REST API, not the gallery API

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: open-vsx.org serves both [V-live]; the REST API carries a version's timestamp, signature, key and checksum per file [V-live]; the
Marketplace serves the gallery API alone.

| Option | For | Against |
|---|---|---|
| (a) Open VSX's REST API (chosen) | The signature, the key, the `.sha256` and the timestamp per version; a remote of a Quader works; no Marketplace can be an upstream by construction | A gallery-only upstream (Devin's, Cursor's) cannot be read |
| (b) The upstream's gallery API, passed through with its URLs rewritten | Any gallery as upstream | The Marketplace too, which its terms forbid; no signature or timestamp; answers keyed by request bodies |

**Choice:** (a). **Applied in the spec:** R-VSX-012, R-VSX-016.

### Q-VSX-8 · One preset, Open VSX, with its content host

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-VSX-016. A preset carries terms (`UpstreamPreset.Terms`) where its provider asks something of its users (R-REPO-062) [V].

| Option | For | Against |
|---|---|---|
| (a) `open-vsx` with the extra host `openvsx.eclipsecontent.org`, no terms mark (chosen) | The one public registry whose terms allow it; its files' host [V-live]; its terms ask nothing of a user beyond the publishers' licences | — |
| (b) Also the Marketplace, Cursor's and Devin's galleries (the catalogue) | Larger catalogues | The Marketplace's terms forbid it; the other two are product galleries whose terms were not read and that speak the gallery API alone |

**Choice:** (a). **Applied in the spec:** R-VSX-016.

### Q-VSX-9 · The query's bounds

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the editors' queries hold one filter of a few criteria and pages of at most a few hundred [V-run, V-doc]; a query names
extensions Quader may have to read from the upstream.

| Option | For | Against |
|---|---|---|
| (a) 64 KiB, 10 filters, 100 criteria, pages of 100, values of 256 characters (chosen) | Far above what the editors send; bounds the upstream reads one query causes | — |
| (b) No bounds of the format | — | One body could make Quader read thousands of documents upstream |

**Choice:** (a). **Applied in the spec:** R-VSX-007.

### Q-VSX-10 · Lookups from rows, searches through the upstream

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Name and ID lookups from rows written from the upstream's documents; searches passed to the upstream's search (chosen) | Installs and update checks work from what is stored when the upstream is away; search ranks as the upstream does | A search needs the upstream |
| (b) Searches over Quader's rows alone | No upstream for a search | Only extensions someone already read would be found |

**Choice:** (a). **Applied in the spec:** R-VSX-007, R-VSX-010.

### Q-VSX-11 · Gallery IDs derived from the name

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: an editor asks for an installed extension by its gallery UUID [V-doc]; Open VSX's REST documents carry no UUID, its v2 query
resolves one [V-live].

| Option | For | Against |
|---|---|---|
| (a) UUID version 5 of the folded ID; a foreign UUID resolved through the upstream once and kept (chosen) | Stable across repositories and installations without storage; an editor moved from Open VSX keeps its update checks | A UUID of the Marketplace is resolved by nobody (H-4434) |
| (b) A random UUID per repository and extension | — | Stored; differs between repositories |
| (c) Open VSX's UUIDs, learned from its gallery API | The same as before the move | Reads a second upstream protocol for one field |

**Choice:** (a). **Applied in the spec:** R-VSX-009.

### Q-VSX-12 · The item link leads to Quader's page

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `302` to the extension's page in Quader (chosen) | The user stays in Quader and sees Quader's decision and signature | — |
| (b) The upstream's page | — | Sends the user outside Quader |

**Choice:** (a). **Applied in the spec:** R-VSX-008.

### Q-VSX-13 · The gallery's answers carry no signature asset

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: a VS Code family editor that lists `VsixSignature` checks it with Microsoft's chain, which an Open VSX signature fails [V-doc];
VSCodium and code-server switch the check off; Kiro ships no checker [V-doc]. Quader checks the signature at the fill (R-VSX-015).

| Option | For | Against |
|---|---|---|
| (a) Neither `VsixSignature` nor `PublicKey` in the gallery's answers; both in the REST answers (chosen) | No editor asks to install against its own failed check; the check happened at the fill; a REST reader can check again | An editor that could check Open VSX's signature itself is not given it (none of R-VSX-004) |
| (b) As open-vsx.org's adapter, both listed | The same as the upstream | VS Code's family asks "Install Anyway" where it checks |

**Choice:** (a). **Applied in the spec:** R-VSX-008, R-VSX-015.

### Q-VSX-14 · A version without a signature is served

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: open-vsx.org signs since it switched signing on; older versions carry none (H-4433). A signature that fails is another matter: it
refuses the fill (R-VSX-015).

| Option | For | Against |
|---|---|---|
| (a) Stored and shown **Not signed**; a key that cannot be read shown **Key unavailable** and checked again later (chosen) | Older versions stay installable; the page says what is true | An unsigned `.vsix` is checked by identity and digest alone |
| (b) Refused | Only signed content | Refuses versions an editor pins today |

**Choice:** (a). **Applied in the spec:** R-VSX-015.

### Q-VSX-15 · The fill's checks

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The `.vsix`'s identity against the request, the upstream's `.sha256`, the signature; nothing stored on a mismatch (chosen) | A `.vsix` served under another extension's name is refused also where it is unsigned | Two members read per fill |
| (b) The signature alone | Less reading | Unsigned versions unchecked |

**Choice:** (a). **Applied in the spec:** R-VSX-014.

### Q-VSX-16 · No token in the gallery URL

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the catalogue's PKG-AI-019 puts a read token in the URL's last segment for attribution; R-AUTH-001 reads no credential from a path
or a query [V].

| Option | For | Against |
|---|---|---|
| (a) Refused: Bearer where the editor sends one, the level `public` where it does not (chosen) | No token in settings, policies and logs; one rule for every format | No per-developer attribution for editors without a credential |
| (b) The catalogue's token in the path | Attribution | Contradicts R-AUTH-001; the token stands in every log |

**Choice:** (a). **Applied in the spec:** R-VSX-006.

### Q-VSX-17 · Which OSV records match

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: OSV names an Open VSX extension's records `VSCode:https://open-vsx.org` and the Marketplace's `VSCode` [V-live]; one ID may be
another publisher's on each registry (the counterfeit namespaces of August 2026).

| Option | For | Against |
|---|---|---|
| (a) A remote of open-vsx.org matches both spellings; another upstream the plain records (chosen) | A record of the same ID and version on either registry is worth a finding a triager can dismiss | A Marketplace record may name an extension that differs on Open VSX |
| (b) Only the upstream's own spelling | No finding from the other registry | `nrwl.angular-console` 18.95.0 would be missed where only one record existed |

**Choice:** (a). **Applied in the spec:** R-VSX-019.

### Q-VSX-18 · The error shape

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `{"error": <text>}`, the Bastion's `npm` shape (chosen) | Open VSX's own shape, which ovsx prints [V-doc]; an existing shape | The editors print none [V-run] |
| (b) Problem details | — | No client of this format reads them |

**Choice:** (a). **Applied in the spec:** R-VSX-011.

### Q-VSX-19 · A minimum release age of 7 days

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects. The plan
asks the owner to confirm it, since the platform's minimum release age is parked ([FULL.md](../../projektplan/FULL.md) G).

Context: the editors update extensions automatically by default; the takeovers of 2026 shipped as updates (R-VSX-019); the reports read
(the security notes) describe removals within days of a campaign's discovery, and none says how long after publication [I].

| Option | For | Against |
|---|---|---|
| (a) A setting of the remote, 7 days in the field, in the details (chosen) | Holds back a compromised update until the registry or OSV has caught it; one number to change | A security fix of an extension waits 7 days unless the setting is lowered |
| (b) 0 in the field | Nothing held back | The protection is off unless an administrator knows to switch it on |
| (c) A condition of the delivery rules for every format | One mechanism | A platform change outside this format, parked by the owner |

**Choice:** (a). **Applied in the spec:** R-VSX-022.

### Q-VSX-20 · The control manifest lists extensions and publishers, never versions

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the manifest names IDs and publishers and the editor removes what it names [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `block` rules of an extension or a publisher, and extensions whose every version carries a malicious finding (chosen) | An editor removes only what Quader blocks whole | A blocked version stays installed where it is (the version's download is refused) |
| (b) Also an extension of which one version is blocked | Removes a compromised update | Removes good versions of established extensions |

**Choice:** (a). **Applied in the spec:** R-VSX-023.

### Q-VSX-21 · IDs compared without case

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Folded to lower case for every comparison, kept in the upstream's spelling (chosen) | As Open VSX and the editors match; OSV's mixed case matches | — |
| (b) Exact case | — | `CodeInKlingon.git-worktree-menu` would miss its record when asked in lower case |

**Choice:** (a). **Applied in the spec:** R-VSX-003.

### Q-VSX-22 · No statistics

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) No install count, rating or review (chosen) | Quader counts nothing of the kind; the upstream's counts were the ranking the June 2025 theft abused | The editors' lists show no counts |
| (b) The upstream's counts | Familiar | Shows another registry's popularity as if it were a judgement |

**Choice:** (a). **Applied in the spec:** R-VSX-007, R-VSX-010.

### Q-VSX-23 · The connection test's stages

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `api/version`, then one extension document with the rate limit read (chosen) | Tells an Open VSX registry from a gallery, a web page and the Marketplace; shows the limit | One request more |
| (b) The gallery's query | What the editors send | The remote does not read it (Q-VSX-7) |

**Choice:** (a). **Applied in the spec:** R-VSX-017.

### Q-VSX-24 · code-server's CLI in the e2e set

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: one client image per format (CLAUDE.md, "A format adds a constant"); the gallery's protocol is VS Code's code in every editor of
the family [V-doc].

| Option | For | Against |
|---|---|---|
| (a) code-server 4.151.0 (chosen) | Runs headless; sends a Bearer, so both access paths are shown | Not a desktop editor |
| (b) VSCodium | The desktop editor | Electron's libraries in the image; no credential path |

**Choice:** (a). **Applied in the spec:** R-VSX-026.

## What this does not cover

### H-4430 · VS Code itself is not served

Component: the setup (R-VSX-005). Subject: VS Code 1.151.1. **Live** for every VS Code user: its CLI asks the Marketplace whatever is set,
its workbench takes another gallery only for an account its check admits, and that path was not run.

### H-4431 · Editors without a credential read only public repositories

Component: authentication (R-VSX-006). Subject: VSCodium, Kiro, Theia, ovsx's reads, and Devin Desktop unless it sends one. **Live**: an
organization's gallery for them is `public`; who reaches it is decided by the endpoint and its exposure, not by a token.

### H-4432 · The editors check no signature of what Quader serves

Component: signatures (R-VSX-015). Subject: every editor of R-VSX-004. **Live**: the check is Quader's at the fill; a `.vsix` is held to its
SHA-256 in storage, and no editor checks it again.

### H-4433 · Versions from before Open VSX signed are unsigned

Component: the fill (Q-VSX-14). Subject: older versions on open-vsx.org. **Live**: they are checked by identity and digest alone and shown
**Not signed**.

### H-4434 · A Marketplace UUID is resolved by nobody

Component: the IDs (R-VSX-009). Subject: an extension installed from the Visual Studio Marketplace into an editor that then reads Quader.
**Live** there: its update check names a UUID neither Quader nor Open VSX knows, so it is not updated until it is installed again.

### H-4435 · A blocked newest version is still listed

Component: the vulnerability block (R-VSX-019, R-VULN-015, H-311). Subject: a version with a malicious finding that is an extension's newest.
**Live**: an editor's install of the newest fails rather than taking the version before; the control manifest removes the extension only
when every version is blocked (Q-VSX-20).

### H-4436 · Kiro, Devin Desktop and Theia read no control manifest

Component: R-VSX-023. **Live** for them: an extension Quader blocks after it was installed stays installed there; its updates are refused.

### H-4437 · An editor installs a pack's other members

Component: R-VSX-021. Subject: an extension pack of which one member is blocked. **Live**: the editor installs the members that are
delivered and reports the one that fails; Quader cannot make the editor refuse the pack as a whole.

### H-4438 · Ratings, reviews and install counts are not served

Component: R-VSX-007 (Q-VSX-22). **Live**: the editors' lists show no counts or stars.

### H-4439 · The release age holds no exception per extension

Component: R-VSX-022. **Live**: a fix an organization needs at once is reached by lowering the setting for the repository, not for one
extension.

### H-4440 · A search needs the upstream

Component: R-VSX-007 (Q-VSX-10). **Live** while the upstream is unreachable: the extensions view finds nothing, while installs and update
checks of known extensions are answered from rows.

### H-4441 · Quader keeps no count of the upstream's rate limit

Component: R-VSX-012. Subject: open-vsx.org's 10,800 requests of an anonymous caller in its window [V-live]. **Live** at a first mirror pass
or a large organization's first day: the upstream's `429` opens the circuit and stored answers are served stale.

### H-4442 · Web extensions in a browser are not tested

Component: R-VSX-008. Subject: code-server's and other browser workbenches' web resources. **Live**: the route is served and unit-tested;
no browser loads an extension from it in a test.

### H-4443 · Devin Desktop and the editors' retries were not run

Component: R-VSX-004, R-VSX-011. Subject: Devin Desktop's requests and credential, and how each editor treats `503` with `Retry-After`.
**Live**: the setup marks Devin Desktop "not tested by Quader".

### H-4444 · The malware gate finds known malware, not new loaders

Component: R-VSX-020. Subject: obfuscated JavaScript, invisible Unicode and second stages fetched at run time. **Live**: such an extension
passes the gate; the release age and the malicious records are what hold it.

### H-4445 · Open VSX's verified mark is the upstream's claim

Component: R-VSX-025. Subject: a namespace open-vsx.org marks verified. **Live**: Quader shows the mark as the upstream's and checks nothing
of a namespace's owner.
