# VS Code extension repositories

Status: specified on 2026-12-20 for the second of the formats of the owner's order of that day (CRAN, editor extensions, Hex); the rule
leaves of VSX-1 (R-VSX-003, R-VSX-007, R-VSX-009 in part), the readers of VSX-2, the class remote of VSX-3, the gallery of VSX-4,
Open VSX's read API of VSX-5, the curation of VSX-7, the connection test, the catalogue and the mirror of VSX-8, the setup and the page of
VSX-9, the e2e set of VSX-10, the class local of VSX-11, the class virtual of VSX-12 and the screens and the setup of both of VSX-13 are built (each requirement's status line says what of it). Every requirement names the package of [vsx-plan.md](../../projektplan/plans/vsx-plan.md) that builds it (`VSX-<n>`); no
package changes the platform's contract, and the plan's table says what each shared mechanism already offers. Facts marked [V] were read
in the code at `37bcc113f` (2026-12-20), those of the local and the virtual class (R-VSX-027 to R-VSX-034) at `ec7ff7d1b` the same day.

This page specifies how Quader serves extensions of the VS Code extension API (`.vsix` files) to the editors built on VS Code's code that
read an extension gallery other than Microsoft's: the format `vsx` with the classes `remote`, `local` and `virtual` (the owner's decisions
of 2026-12-20: Open VSX as the upstream; local and virtual after the remote, Q-VSX-2); the two protocols such an editor or tool speaks, the
gallery API of the VS Code family and Open VSX's own REST API; how a remote reads an Open VSX registry and checks every `.vsix` it stores,
its Open VSX signature included; how an organization publishes its own extensions to a local repository with `ovsx publish` or on the
page, and how a virtual repository gives the editors one gallery over both; which editors can be
pointed at a repository and how, and that an unmodified VS Code cannot; what the terms of the Visual Studio Marketplace and of Open VSX
decide; and the security an organization gets for code that runs with each developer's rights: advisories, the malware gate, blocking by
publisher and name, a minimum release age and the list of blocked extensions an editor reads. Mechanisms shared by all formats are owned
by other pages and only refined here:

| Topic | Owner |
|---|---|
| Repository model, classes, keys, patterns, the remote request path, flights, periods, the negative cache, failures and `429`, integrity, presets, probes, mirrors, a version the upstream no longer offers | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-005, R-REPO-024 to R-REPO-029, R-REPO-044, R-REPO-052, R-REPO-062, R-REPO-065, R-REPO-066, R-REPO-079) |
| Virtual resolution and its merge, the deploy target, claims and pin rules, the shadowing check of a first publish | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-017 to R-REPO-021, R-REPO-023, R-REPO-048) |
| Ingestion, items, copies, the trash can, quotas, signed download links | [storage.md](../storage.md) (R-STOR-003, R-STOR-007, R-STOR-019, R-STOR-022, R-STOR-071) |
| Credentials, the 401 challenge, requests without a credential, the client authentication matrix | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-001, R-AUTH-002, R-AUTH-033, R-AUTH-037) |
| Visibility levels, actions, name patterns, the cache fill, the virtual's gate, package ownership | [authorization.md](../authorization.md) (R-AUTHZ-003, R-AUTHZ-005, R-AUTHZ-008, R-AUTHZ-009, R-AUTHZ-018, R-AUTHZ-033) |
| Endpoints, their anonymous ceiling, exposure, metadata URLs | [endpoints.md](../endpoints.md) (R-EP-003, R-EP-010, R-EP-012, R-EP-018) |
| Client setup, guides, the connection test, deprecation, dependencies, a hash as a detail | [api-and-ui.md](../api-and-ui.md) (R-API-030, R-API-062, R-UI-049, R-UI-067, R-UI-283, R-UI-288) |
| Format contract, kit, untrusted input, the route table, rendering from rows | [architecture.md](../architecture.md) (R-ARCH-005, R-ARCH-010, R-ARCH-012, R-ARCH-028) |
| Advisories, the download block, refusals in the protocols' shapes | [vulnerability-scanning.md](../vulnerability-scanning.md) (R-VULN-003, R-VULN-015, R-VULN-016) |
| The malware gate, signatures, the receipt attestation, the Bastion | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-016), [signatures.md](../signatures.md) (R-SIG-002, R-SIG-003, R-SIG-022, R-SIG-044), [bastion.md](../bastion.md) (R-BAS-095) |
| Delivery rules, the upstream catalogue | [remote-curation.md](../remote-curation.md) (R-CUR-001 to R-CUR-003, R-CUR-007) |

Covers: [features/formats/ai-and-ide.md](../../features/formats/ai-and-ide.md#ide-extension-marketplaces) `PKG-AI-018`, `PKG-AI-019`
(refused, Q-VSX-16) and the Later entry `PKG-AI-021`. `PKG-AI-020` (JetBrains plugins) is a format of its own and not part of this page.
PKG-AI-018 names the class remote alone; the local and the virtual class go beyond it by the owner's word (Q-VSX-2).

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
| `<tp>` | A target platform: `universal`, `web`, `win32-x64`, `win32-ia32`, `win32-arm64`, `linux-x64`, `linux-arm64`, `linux-armhf`, `alpine-x64`, `alpine-arm64`, `darwin-x64`, `darwin-arm64` (Open VSX's twelve; VS Code knows all but `win32-ia32`) |

"An extension" is a package in Quader's sense, named by `<id>`; "a version" is `<v>` of it; a version has one `.vsix` per target platform
it was built for. "The editors" are the editors and tools of R-VSX-004.

Tags: [V] read in this repository's code at `37bcc113f`, for R-VSX-027 to R-VSX-034 at `ec7ff7d1b`; [V-doc] read on 2026-12-20 in the
source of VS Code 1.151.1 (tag `1.151.1`,
commit `5333c1dd6782`: `extensionGalleryService.ts`, `extensionGalleryManifest.ts`, `extensionManagement.ts`,
`abstractExtensionManagementService.ts`, the gallery manifest service of the workbench, `extensionsViewlet.ts`, and `product.json` of the
`linux-arm64` build), of Open VSX's server and its CLI ovsx 1.5.0 (tag `v1.5.0`, commit `a2dd0d02439d`: `RegistryAPI.java`,
`adapter/VSCodeAPI.java`, `publish/ExtensionVersionIntegrityService.java`, `json/ResultJson.java`, `cli/src/registry.ts`; for the local
class `publish/PublishExtensionVersionHandler.java`, `ExtensionProcessor.java`, `ExtensionValidator.java`, the folder `scanning/`, and
ovsx's `publish.ts`, `http.ts`, `unpublish.ts`, `create-namespace.ts` and `verify.ts`), of VSCodium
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
| Unpacking a `.vsix`: the editor drops the text `extension` from the front of an entry's name, without asking for a slash behind it, writes the rest into the extension's folder and skips every other entry. `yauzl` 3.3.1, its zip reader, reads a backslash as a slash and prefers an Info-ZIP Unicode Path field (0x7075) to the name. An entry behind `extension/package.json` replaced it on disk when it was named `extensionpackage.json`, `extension\package.json`, or by such a field; and, on a volume that ignores case (a folder of a Mac's APFS mounted into the container), `extension/Package.json` or `extension/package.jſon`. `extension/package.json.` stayed a file of its own. `extension.vsixmanifest` becomes `.vsixmanifest`, where a later `extension/.vsixmanifest` replaced it | [V-run] code-server 4.151.0 (Code 1.151.0, `linux-arm64`), `--install-extension` of eight files, 2026-12-23 | R-VSX-014, R-VSX-028 |
| Theia reads `VSX_REGISTRY_URL` (default `https://open-vsx.org`) and asks Open VSX's REST API: `api/-/search` and `api/v2/-/query?extensionId=<id>&includeAllVersions=true&targetPlatform=<tp>`, then downloads `files.download` of the answer; it sends no credential | [V-doc] | R-VSX-004, R-VSX-010 |
| The install of a VS Code family editor: `POST <gallery>/extensionquery` with `Accept: application/json;api-version=3.0-preview.1`, one criterion `ExtensionName` (filter type 7), `Target` (8) `Microsoft.VisualStudio.Code` and `ExcludeWithFlags` (12) `4096`, flags `950` (latest version only, files, properties, asset URI) for the newest and `439` (all versions) for a pinned `@<v>`; then `GET <assetUri>/Microsoft.VisualStudio.Code.Manifest` and `GET <assetUri>/Microsoft.VisualStudio.Services.VSIXPackage?redirect=true&targetPlatform=<tp>&install=true`. Headers: `User-Agent: VSCode <version> (<product>)`, `X-Market-Client-Id`, `X-Market-User-Id` | [V-run] code-server, VSCodium | R-VSX-007, R-VSX-008 |
| An editor that knows an extension's gallery ID (every installed one) asks by `ExtensionId` (4) instead of the name; an editor's search sends `SearchText` (10), `Category` (5), `Tag` (1) or `Featured` (9) with a sort and a page | [V-doc] `extensionGalleryService.ts` | R-VSX-007, R-VSX-009 |
| An answer whose status is not `200` ends the install with the editor's own words: a `401` to the query is "Extension '<id>' not found." in code-server's CLI, with no prompt for a credential | [V-run] code-server | R-VSX-006, R-VSX-011 |
| VS Code checks a `.vsix`'s signature when the version lists `Microsoft.VisualStudio.Services.VsixSignature`, with Microsoft's chain (`vsce-sign`); an Open VSX signature fails it and the editor asks to "Install Anyway"; VSCodium and code-server switch the check off; Kiro ships no `vsce-sign` | [V-doc]; [VS Code's page](https://code.visualstudio.com/docs/editor/extension-marketplace#_the-extension-signature-cannot-be-verified-by-vs-code) [V-live] | R-VSX-015 |
| The control manifest at `controlUrl` (`malicious`, `deprecated`, `search`, `migrateToPreRelease`): the editor refuses to install a listed ID ("Can't install '<id>' extension since it was reported to be problematic.") and removes an installed one; an entry without a `.` names a publisher | [V-doc] `extensionGalleryService.ts`, `abstractExtensionManagementService.ts`, `extensionsViewlet.ts` | R-VSX-023 |
| ovsx 1.5.0: `ovsx get <id>` asks `GET api/<ns>/<ext>` and the file `files.download` without a credential; `ovsx publish` asks `GET api/version` first, with no credential (a Basic login to a proxy alone, where `OVSX_USERNAME` and `OVSX_PASSWORD` are set); a registry that answers 1.3.0 or later gets the token as `Bearer` alone, one whose version is older or cannot be read gets it as `?token=` beside the header on `api/-/namespace/create`, `verify-pat`, `size-limit`, `publish` and `delete`, the exchange's token included; then `api/-/size-limit` and `POST api/-/publish` with a chunked body; an error body's `error` is printed | [V-doc] `registry.ts`; [V-run] | R-VSX-010, R-VSX-011 |
| ovsx 1.5.0's publish in detail: with `OVSX_PAT` set it prompts for nothing and asks no `verify-pat`; it reads `{"maxSize"}` of `api/-/size-limit?namespace=&extension=` and refuses a larger file before sending it, and publishes anyway with a warning when that answer fails; any status outside `2xx` with a JSON body ends the command with the body's `message` or `error`; `--skip-duplicate` takes an error that ends in "is already published." as done; a `201`'s `namespace`, `name`, `version` and `targetPlatform` are printed ("Published acme.hello v1.0.0"). `ovsx unpublish` sends `POST api/<ns>/<ext>/delete` with `allVersions=true` or a JSON list of `{"version", "targetPlatform"}` and prints `success`; `ovsx create-namespace` sends `POST api/-/namespace/create` with `{"name"}` and prints "Created namespace <name>" on any success; `ovsx verify` fetches `files.signature` and `files.publicKey` and checks Ed25519 over the whole `.vsix`, and says "is not signed by the registry - there is nothing to verify." without them | [V-doc] `publish.ts`, `http.ts`, `unpublish.ts`, `create-namespace.ts`, `verify.ts` | R-VSX-027 to R-VSX-029 |
| ovsx 1.5.0's trusted publishing: without `OVSX_PAT` it exchanges when `--trusted-publishing` or `OVSX_TRUSTED_PUBLISHING` says so, or by itself where an ID token is at hand (`--idToken`/`OVSX_ID_TOKEN`, or GitHub Actions' `ACTIONS_ID_TOKEN_REQUEST_URL` and `_TOKEN`); the audience is `--oidcAudience`/`OVSX_OIDC_AUDIENCE`, else `trustedPublishingAudience` of an anonymous `api/version`, else the registry URL; it posts `{"namespace", "extension", "token", "registrationCode"}` to `api/-/trusted-publishing/token` with no credential, reads `value` and `expiresTimestamp` of the answer, retries a `502`, `503` or `504` twice, prints the body's `error` of a refusal with a hint to `<registry>/user-settings/trusted-publishers`, takes a token per extension, and exchanges once more on a `401` of the publish; it refuses a registry that is neither `https` nor loopback | [V-doc] `trusted-publishing.ts`, `oidc.ts`, `registry.ts`, `publish.ts`, `util.ts` | R-VSX-027, R-VSX-034 |
| Open VSX's server reads a published `.vsix`'s platform from the manifest's `Identity` `TargetPlatform` (`universal` without it) and its pre-release flag from the property `Microsoft.VisualStudio.Code.PreRelease`; it refuses a version that exists with "Extension <id> … is already published." (`400`) and keeps a removed version's number reserved; `api/<ns>/<ext>` of an extension it does not hold is `404`; its publish runs the checks of `scanning/`: secrets by gitleaks rules, similar names, namespace ownership, blocklists, malicious zips | [V-doc] `ExtensionProcessor.java`, `PublishExtensionVersionHandler.java`, `RegistryAPI.java`, `scanning/` | R-VSX-028, R-VSX-032, H-4448 |

## The format

### R-VSX-001 · The format and its descriptor
Priority: **P2** · Covers: PKG-AI-018

Status: **Built in part** (VSX-3: the format `vsx` with the class remote and every fact of its descriptor, `remoteFacts` and `Descriptor`
of [format.go](../../../internal/formats/vsx/format.go) and [remote.go](../../../internal/formats/vsx/remote.go), kit
`TestR_VSX_001_Conformance`; VSX-6: the OSV ecosystem `VSCode` declared and matched, R-VSX-019; VSX-11: the class local and its facts,
VSX-12: the class virtual, `virtualFacts` of [virtual.go](../../../internal/formats/vsx/virtual.go); kit `TestR_VSX_001_Conformance` over the
three classes; VSX-13: their setup, R-VSX-034).

- **The format** `vsx` (Q-VSX-1), named **VS Code extensions** where a person reads it: repositories of the classes `remote`, `local` and
  `virtual` (the owner, 2026-12-20, Q-VSX-2; local and virtual built after the remote), served at `/api/vsx/<p>/<r>/`. The repository URL is
  an Open VSX registry URL (R-VSX-002).
- **The descriptor** declares: the display name; the OSV ecosystem `VSCode` (R-VSX-019); the probe path `api/version` and the one preset
  `open-vsx` (R-VSX-016, R-VSX-017); the signature scheme `openvsx-ed25519` in the role `registry` (R-VSX-015) and the receipt attestation's
  subjects (R-SIG-044); no runtime; the Bastion's error shape `npm` and the query as a read with a body (R-VSX-011); the format setting
  `minimumReleaseAge` of a remote (R-VSX-022); a `ScreenPublisher` on
  `api/-/publish` and no `RawDeployer` (Q-VSX-25); claims and pin rules (`PinsAndClaims`), no priority members; the namespace rule
  `namespace` with the separator `.`, as Ansible's (R-UI-220); the package document `api/<ns>/<ext>` (`PackageDocumentPath`, R-REPO-048);
  an `ItemsCopier`, an `ItemsRestorer` and a `RemovalLocker` (R-VSX-029); wiki content, a version's readme (`Wiki`, Q-VSX-73); a
  `VirtualAdapter` (R-VSX-031).
- **The package and its versions**: a package is an extension `<id>`; a version is `<v>`; a version holds one `.vsix` per target platform
  (R-VSX-003).

Acceptance criteria:

- Kit `TestR_VSX_001_Conformance`: the descriptor, the class, every route of R-VSX-002 answered.

### R-VSX-002 · The repository URL and the routes below it
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (VSX-3: every route of the remote declared in [routes.go](../../../internal/formats/vsx/routes.go); the
`.vsix`, its `.sha256`, its `.sigzip` and a key answered (Q-VSX-46); VSX-4: the gallery's routes; VSX-5: Open VSX's read routes and
VS Code's form of `latest` (Q-VSX-59); integration `vsxremote` (`routes_test.go`);
VSX-7: `vscode/control` (R-VSX-023) and the asset route split into a download and a metadata route (Q-VSX-64); VSX-11: the last four of
the table, `405` with `Allow` at a remote, and every read of the table at a local; integration `vsxlocal`; VSX-12: every route of the
table at a virtual, `api/-/size-limit` of the kind Admin (Q-VSX-98); integration `vsxvirtual`; GAP-62: the lists of versions).

The routes are Open VSX's own paths below the repository URL (Q-VSX-3), so every tool that takes an Open VSX URL takes `<repo>` as it is:

| Route below `<repo>/` | Method | Kind | Answer |
|---|---|---|---|
| `vscode/gallery/extensionquery` | `POST` | Metadata, a read with a body | The gallery's query (R-VSX-007) |
| `vscode/gallery/{ns}/{ext}/latest`, `vscode/gallery/vscode/{ns}/{ext}/latest` | `GET` | Metadata | The extension with its newest version, in the query's shape (R-VSX-008, Q-VSX-59) |
| `vscode/item?itemName=<id>` | `GET` | Computed | `302` to the extension's page in Quader (R-VSX-008) |
| `vscode/asset/{ns}/{ext}/{v}/Microsoft.VisualStudio.Services.VSIXPackage` | `GET` | Download | The `.vsix` (R-VSX-008) |
| `vscode/asset/{ns}/{ext}/{v}/Microsoft.VisualStudio.Code.WebResources/{path...}` | `GET` | Metadata | A file inside the `.vsix`, the editor's web resources (R-VSX-008, Q-VSX-64) |
| `vscode/asset/{ns}/{ext}/{v}/{assetType}[/{path...}]` | `GET` | Metadata | Another file of the version, a document (R-VSX-008, Q-VSX-64) |
| `vscode/unpkg/{ns}/{ext}/{v}/{path...}` | `GET` | Metadata | A file inside the `.vsix`, the editor's web resources (R-VSX-008, Q-VSX-64) |
| `vscode/control` | `GET` | Computed | The control manifest (R-VSX-023) |
| `api/{ns}/{ext}`, `api/{ns}/{ext}/{v}`, `api/{ns}/{ext}/{tp}`, `api/{ns}/{ext}/{tp}/{v}` | `GET` | Metadata | Open VSX's extension document (R-VSX-010) |
| `api/{ns}/{ext}/versions`, `api/{ns}/{ext}/{tp}/versions` | `GET` | Metadata | The versions of the extension, each with the URL of its document (R-VSX-010, Q-VSX-16930) |
| `api/{ns}/{ext}/{v}/file/{name}`, `api/{ns}/{ext}/{tp}/{v}/file/{name}` | `GET` | Download or Metadata | A file of the version (R-VSX-010) |
| `api/-/search`, `api/-/query`, `api/v2/-/query` | `GET` | Volatile or Metadata | Open VSX's search and query (R-VSX-010) |
| `api/-/public-key/{id}` | `GET` | Metadata | The upstream's public key, as stored (R-VSX-015) |
| `api/version` | `GET` | Computed | `{"version": "1.5.0"}`, one constant answer for every repository and every caller (R-VSX-010, R-VSX-027, Q-VSX-110) |
| `api/-/size-limit` | `GET` | Admin, the action `deploy` | `{"maxSize": …}` of a local, of a virtual for its deploy target (R-VSX-027, Q-VSX-98) |
| `api/-/publish` | `POST` | Upload | A publish to a local; through a virtual to its deploy target (R-VSX-027, R-VSX-032) |
| `api/{ns}/{ext}/delete` | `POST` | Delete | `ovsx unpublish` in a local; through a virtual in its deploy target (R-VSX-029) |
| `api/-/namespace/create` | `POST` | Admin, the action `deploy` | `ovsx create-namespace`, answered without effect (R-VSX-029) |

- Every other path below `<repo>/` is `404` in the shape of R-VSX-011. The last four routes serve the class local; a virtual acts on its
  deploy target for each of them (R-VSX-032): it answers the size limit and the publish itself, and the dispatcher's `redirectClass` [V]
  hands the target the other two; a remote
  answers all four `405` with `Allow`, as the dispatcher answers a route its class does not serve [V].
- `HEAD` answers every `GET` route without its body.

Acceptance criteria:

- Kit `TestR_VSX_001_Conformance`: each route's kind and example path; integration `vsxremote` (`routes_test.go`): every route of the
  table once, a write `405`, an unknown path `404`; `vsxlocal` and `vsxvirtual`: the last four routes in their classes.

### R-VSX-003 · Extensions, versions and target platforms
Priority: **P2** · Covers: PKG-AI-018

Status: **Built in part** (VSX-1: the leaves [names](../../../internal/formats/vsx/names/names.go),
[version](../../../internal/formats/vsx/version/version.go) and [platform](../../../internal/formats/vsx/platform/platform.go) with
`400 vsx_invalid_name`, `vsx_invalid_version` and `vsx_invalid_platform`, unit `TestR_VSX_003_*`; VSX-3: the refusal on every route before
any upstream request, `refusal` of [routes.go](../../../internal/formats/vsx/routes.go) (Q-VSX-47), the row key of the folded ID and the
pre-release flag kept in the rows, [00328_vsx.sql](../../../internal/meta/postgres/migrations/00328_vsx.sql)). Not built: the exposure's
dimensions over the rendered answers (VSX-4, VSX-5).

- **The extension ID** is `<ns>.<ext>`; both parts are matched without regard to case, as Open VSX and the editors match them, and kept in
  the spelling of the upstream's document. Quader's name rule (R-REPO-005) folds to lower case: the patterns of the delivery rules, the
  exposure rules and the claims, the OSV names and the row key all compare the folded ID (Q-VSX-21). A name that is no `<ns>.<ext>` of the
  characters Open VSX accepts (ASCII letters, digits, `_`, `-`, `+`, `$` and `~`, 1 to 255 a part, the namespace not `-` alone, one dot;
  Q-VSX-38) is `400 vsx_invalid_name` before any upstream request.
- **Versions** are SemVer 2.0 as Open VSX holds them (its numbers at most 2147483647; at most 128 bytes, Quader's bound; Q-VSX-38),
  ordered by SemVer's precedence, build metadata ignored; a pre-release in the SemVer sense (`1.2.0-beta.1`) and Open VSX's pre-release
  flag (`preRelease`, a version the publisher marked for the editors' pre-release channel) are two facts, both kept and shown, and either
  makes the version a pre-release in Quader's lists, its latest version and a download's bounds (Q-VSX-114, Q-VSX-115).
- **Target platforms**: a version has one `.vsix` per target platform of the list above; `universal` is the platform of a `.vsix` built for
  none, and of a request that names none. A version's facts (engine, dependencies, pack) are read per platform. The exposure rules' `versions` and `prereleases` dimensions
  (R-EP-012) wait until the decision point reads the stored flag: `Register` refuses them beside the flag (Q-VSX-116).

Acceptance criteria:

- Unit `vsx/names`, `vsx/version`, `vsx/platform`: the ID rule and its fold, SemVer 2.0's precedence table, the platform list; under 1 s.

## Editors and access

### R-VSX-004 · The editors and how each reaches a repository
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (2026-12-21, package VSX-9): the clients of `clients()` and their snippets in
[setup.go](../../../internal/formats/vsx/setup.go), the guide of [guide.go](../../../internal/formats/vsx/guide.go) with each editor's
places, the tabs of [clients.ts](../../../web/src/app/features/setup/clients.ts) (Q-VSX-71); unit
`TestR_VSX_024_EverySnippetWithAPublicAndAPrivateRepository`, web unit `clients.spec.ts`, render `setup-vsx-remote`.

Quader offers the editors and tools that take a gallery or registry URL from a setting, a policy or the environment that Quader's setup
can name, without a change to the installed program (Q-VSX-4):

| Editor or tool | Where the URL goes | Credential it sends | Reads the control manifest |
|---|---|---|---|
| VSCodium | `VSCODE_GALLERY_*` in the environment, or `product.json` in the user's configuration folder [V-run] | none [V-run] | yes, `VSCODE_GALLERY_CONTROL_URL` [V-doc] |
| code-server | `EXTENSIONS_GALLERY`, a JSON of `product.json`'s `extensionsGallery` [V-run] | `Bearer` from `authorizationHeaderToken` [V-run] | yes, its `controlUrl`, but without the `Bearer` [V-run]: of a private repository it reads Quader's `401` (H-4626) |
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

Status: **Built** (2026-12-21, package VSX-9): the paragraph `setup-vsx-vscode` of
[client-setup.html](../../../web/src/app/features/setup/client-setup.html) on every tab, and the guide's last line per editor; unit
`TestR_VSX_005_TheSetupNamesNoVSCodeConfiguration`, render `setup-vsx-remote`.

- An unmodified VS Code cannot be pointed at a Quader repository by its user: its CLI asks the Marketplace whatever the setting says
  [V-run], and its workbench takes another gallery only for a signed-in account its account check admits (the table above) [V-doc].
- Quader offers no VS Code setup (Q-VSX-5). The setup page names VS Code, says in one sentence that it reads extensions only from
  Microsoft's Marketplace or, for organizations with the GitHub or Microsoft Entra accounts VS Code asks for, from a private marketplace,
  and lists the editors of R-VSX-004. The policy path for such organizations is not offered until a run with such an account shows what
  VS Code sends.
- The version page's download of a `.vsix` is the download every format's file has, not a VS Code setup.

Acceptance criteria:

- Unit (`vsx`, `setup_test.go`): the setup names no VS Code configuration; the render `setup-vsx` shows the paragraph.

### R-VSX-006 · Authentication: a Bearer token, or the public level
Priority: **P2** · Covers: PKG-AI-018, PKG-AI-019

Status: **Built** (VSX-3: the dispatcher's credential and the anonymous subject, the challenge of
[errors.go](../../../internal/formats/vsx/errors.go), R-AUTH-033's rows; integration `vsxremote` (`auth_test.go`)).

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

Status: **Built in part** (VSX-1: the parser [query](../../../internal/formats/vsx/query/query.go) with its bounds,
`400 vsx_invalid_query` and `413 vsx_query_too_large`, unit `TestR_VSX_007_*` over the bodies code-server 4.151.0 and VSCodium 1.143.17232
sent; VSX-4: the lookups, the search, the flags and the answer with each caller's exposure, `handleQuery` of
[gallery.go](../../../internal/formats/vsx/gallery.go) and the renderer of [render.go](../../../internal/formats/vsx/render.go), unit
`TestR_VSX_007_*` against the in-memory twin, integration `vsxremote` (`gallery_test.go`); code-server 4.151.0 installed, pinned and
searched through it once [V-run]; VSX-7: the minimum release age in every answer beside the delivery rules, `versionFilter` of
[filter.go](../../../internal/formats/vsx/filter.go), unit `TestR_VSX_022_*`, integration `vsxremote` (`rules_test.go`)).

`POST <gallery>/extensionquery` with a JSON body `{"filters": [{"criteria": [{"filterType", "value"}], "pageNumber", "pageSize",
"sortBy", "sortOrder"}], "flags"}`:

- **The body** is read within bounds (Q-VSX-9, Q-VSX-36): at most 64 KiB, at most 10 filters, at most 1,024 criteria in a filter, a page
  size of at most 1,024, a value of at most 511 characters; past a bound `413 vsx_query_too_large` (R-ARCH-028). A body that is no such JSON
  is `400 vsx_invalid_query`. An unknown filter type is kept and narrows nothing; an absent or zero page number is the first page, an absent
  or zero page size 20, as Open VSX's adapter takes them (Q-VSX-37).
- **Lookups** (Q-VSX-10, Q-VSX-50): `ExtensionName` (7) and `ExtensionId` (4) are answered from the rows of R-VSX-013, after the remote
  has read each named extension's document and page (R-VSX-012), which a fresh row answers without an upstream request. Every lookup
  criterion of a filter adds its extension, in the order asked, each once; the filter's page does not cut a lookup, and each filter has
  one result. A name that is no valid ID, a value of `ExtensionId` that is no UUID and an extension the upstream does not know are left
  out of the answer, as Open VSX leaves them out; none refuses the query, so one bad entry of an update check does not hide the others.
  `Target` (8) other than `Microsoft.VisualStudio.Code` answers no extension; `ExcludeWithFlags` (12) excludes nothing (Quader holds no
  unpublished version).
- **A search** (`SearchText` 10, `Category` 5, `Tag` 1, a query without a lookup criterion) is passed to the upstream's `api/-/search`
  (R-VSX-012) with the text, the category, the page and the sort mapped to the upstream's `sortBy` (`relevance`, `timestamp`, `rating`, `downloadCount` [V-doc]), and its
  hits are rendered in the gallery's shape; `Featured` (9) answers no extension. A search is Volatile: never cached, never stored. A page
  holds at most 100 hits, Open VSX's largest; `TotalCount` is the upstream's `totalSize`; each hit is read and rendered as a lookup is
  (Q-VSX-54). An upstream that cannot be reached answers an empty page (H-4440).
- **The flags** decide what each extension carries: every version or the newest alone (`IncludeLatestVersionOnly`), the newest stable
  and the newest pre-release (`IncludeLatestPrereleaseAndStableVersionOnly`), files, version properties, the asset URI, categories and
  tags. Statistics (install count, rating) are never carried (Q-VSX-22): the editors' lists show no counts and no stars.
- **The answer** `{"results": [{"extensions": [...], "resultMetadata": [{"metadataType": "ResultCount", "metadataItems": [{"name":
  "TotalCount", "count"}]}]}]}`, `Content-Type: application/json`: per extension `extensionId` and `publisher.publisherId` (R-VSX-009),
  `extensionName`, `displayName`, `shortDescription`, `publisher.publisherName` and `displayName`, `publishedDate`, `lastUpdated`,
  `releaseDate`, `categories`, `tags`, `flags`; per version `version`, `targetPlatform`, `lastUpdated`, `assetUri` and `fallbackAssetUri`
  (both `<gallery>`'s asset route of R-VSX-008), `files` (`assetType`, `source`: the manifest and the `.vsix` always, the `.vsixmanifest`,
  the details, the changelog, the license and the icon where the upstream lists them, Q-VSX-52) and `properties`
  (`Microsoft.VisualStudio.Code.Engine`, `ExtensionDependencies`, `ExtensionPack`, `PreRelease`, `WebExtension`,
  `Microsoft.VisualStudio.Services.Links.Source`), the members of Open VSX's adapter [V-live] that the rows hold; `LocalizedLanguages` and
  the branding are not carried, the rows hold neither. A version of another platform than `universal` names it in its files' URLs
  (`?targetPlatform=`). Every URL is Quader's, built from the response base URL (R-EP-003, R-EP-018).
- **Delivery rules, the release age and exposure** filter every answer (R-VSX-021, R-VSX-022): a version that is not delivered is not
  listed, an extension with no delivered version is left out.

Acceptance criteria:

- Unit `vsx/query`: the parser over the bodies of code-server's and VSCodium's runs (flags `950`, `439`), the search of the extensions view
  and an update check as VS Code's source builds them, each bound; unit `vsx`: the renderer over rows, each flag, a lookup that leaves out
  what names nothing, the search's parameters; under 1 s.
- Integration `vsxremote` (`gallery_test.go`): the install query and the pinned query as code-server sends them, an update check of fresh
  rows without an upstream request, a search through the stub's search, an unknown extension left out.

### R-VSX-008 · The gallery's other routes: latest, item, assets and web resources
Priority: **P2** · Covers: PKG-AI-018

Status: **Built in part** (VSX-4: `latest` and `item` of [gallery.go](../../../internal/formats/vsx/gallery.go), the assets and `unpkg`
of [assets.go](../../../internal/formats/vsx/assets.go), unit `TestR_VSX_008_*`, integration `vsxremote` (`gallery_test.go`); VSX-5: VS
Code's form of `latest`, unit `TestR_VSX_008_VSCodesFormOfTheLatestPathAnswersAsTheGallerys`; VSX-7: the release age at every asset,
[releaseage.go](../../../internal/formats/vsx/releaseage.go), and the route `vsx.gallery.asset` split in two (Q-VSX-64), kit
`TestR_VSX_001_Conformance` with a content case of each metadata route; VSX-11: a local's answers out of its stored `.vsix`, `serveHeld*` of
[local.go](../../../internal/formats/vsx/local.go), and the wiki level at every route that hands out a readme, unit
`TestR_VSX_008_TheReadmeIsReadByWhoReadsTheWiki`, integration `vsxlocal` (`reads_test.go`) and `vsxremote` (`gallery_test.go`); GAP-62: the
kept zip directory, [stored.go](../../../internal/formats/vsx/vsix/stored.go), unit `TestR_VSX_008_AStoredVSIXsDirectoryIsReadOnce`; a lost
`.vsix`, unit `TestR_VSX_008_ALostVSIXIsFetchedAgain`, integration `vsxremote` (`gallery_test.go`); a remote without a copy, unit `TestR_VSX_008_ARemoteWithoutACopyReadsNoMemberOfAVSIX`). The
malware gate and the vulnerability block of the `.vsix` asset
and of a web resource are the file route's (VSX-6, integration `vsxremote`, `advisory_test.go` and `malware_test.go`).

- `vscode/gallery/{ns}/{ext}/latest` answers one extension with its newest delivered version, in the shape of R-VSX-007 with flags `950`.
  VS Code 1.151 builds `<gallery>/vscode/{publisher}/{name}/latest` from `serviceUrl` and reads it before its query [V-run]; that path
  answers the same (Q-VSX-59), as open-vsx.org answers it, though Open VSX's server maps only the shorter one.
- `vscode/item?itemName=<id>` answers `302` to the extension's page in Quader's UI (R-VSX-025), so an editor's "Marketplace" link stays in
  Quader (Q-VSX-12).
- `vscode/asset/{ns}/{ext}/{v}/{assetType}` with an optional `targetPlatform` (default `universal`) answers:

  | Asset type | Answer |
  |---|---|
  | `Microsoft.VisualStudio.Services.VSIXPackage` | The `.vsix` (Download), filled from the upstream on the first request (R-VSX-014); `redirect` and `install` are ignored |
  | `Microsoft.VisualStudio.Code.Manifest` | The upstream's `manifest` file, fetched once and kept (Metadata); where the upstream lists none, the member `extension/package.json` of the stored `.vsix` |
  | `Microsoft.VisualStudio.Services.Content.Details`, `.Content.Changelog`, `.Content.License`, `.Icons.Default`, `.VsixManifest` | The upstream's `readme`, `changelog`, `license`, `icon` and `vsixmanifest` files, fetched once and kept (Metadata); `404` where the upstream lists none (Q-VSX-52). A local's: the member its `.vsix`'s manifest names for the type (Q-VSX-87) |
  | `Microsoft.VisualStudio.Code.WebResources/{path...}` | The member `{path}` of the stored `.vsix`, as `unpkg` answers it |

  `Microsoft.VisualStudio.Services.VsixSignature` and `.PublicKey` are not listed in the gallery's answers and answer `404` there
  (Q-VSX-13); Open VSX's REST answers carry them (R-VSX-010).
- `vscode/unpkg/{ns}/{ext}/{v}/{path...}` answers the member `{path}` of the stored `.vsix`, which begins with `extension/` as the paths of
  VS Code's web extensions do (Q-VSX-53), read through the untrusted zip reader, at most 16 MiB, with the type of its extension; a member
  that is not there or lies outside `extension/` is `404`; a version not yet stored is filled first, and a member is read only from a
  `.vsix` whose stored check holds. Each replica keeps the zip directories of the archives read last, so the next member of a `.vsix` costs
  the reading of that member alone (Q-VSX-16920).
- A remote with `cache.storeArtifacts: false` answers a member of a `.vsix` it does not hold `404` and fetches nothing for it, and so the
  manifest of a version for which the upstream lists none
  (H-5304, [Q-VSX-31060](#q-vsx-31060--a-remote-without-a-copy-answers-no-file-inside-a-vsix-it-does-not-hold)); every other asset is answered as on any
  remote.
- A web resource and an `unpkg` path are parts of the `.vsix` and are decided as its download ([architecture.md](../architecture.md)
  Q-ARCH-140600). The manifest and the other named files of a version are documents, decided on their own paths, also where an upstream lists no
  manifest and it is read out of the stored `.vsix`. Unit `TestR_VSX_008_AMemberIsDecidedAsTheDownloadOfItsVSIX`. The routes of the
  documents declare that they read content as a document; the web resources and `unpkg` declare nothing, so the host hands them a `.vsix`
  only after a read of it was allowed ([architecture.md](../architecture.md) Q-ARCH-149870). A `.vsix` that is not stored is fetched for a
  document only where the caller may read the `.vsix` (R-AUTHZ-008).
- **A version's readme is the repository's wiki** (R-AUTHZ-034, Q-VSX-73, Q-VSX-86). A caller who reads the artifacts and not the wiki
  gets no readme anywhere: no answer of the gallery or of Open VSX's API lists it, `Content.Details` and the `readme` below `file/` are
  `404`, and so is the readme's member through `unpkg` and `WebResources`. The changelog, the licence and the icon stay artifacts, and the
  `.vsix` itself holds its readme, as every archive does (H-880).
- The `.vsix` alone is a download and passes a download's gates: delivery rules, release age, the malware gate, the vulnerability block
  (R-VSX-019 to R-VSX-022). A version's documents, its web resources and the members of `unpkg` are answered on routes of the kind Metadata
  (Q-VSX-64). A member is read out of the stored `.vsix` by ranges, and each such read is a transfer (R-LIM-007). A member is read only from
  a stored `.vsix` whose item checks hold, so a `.vsix` the malware gate or the vulnerability block refuses gives no member either; a
  document only at an address the upstream's version lists. Both answer only for a version the delivery rules deliver and, until it is
  stored, the release age lets through. A member's first read of a remote's version fills the `.vsix` as the file's own download does: the
  fill is an artifact's `GET`, so step 9a decides it with the parallel lease (R-LIM-022), whatever the kind of the route. A request that
  waits for that fill reads nothing of the file but its member. A remote's stored `.vsix` whose object is lost is fetched again the same way,
  once, by a request for one of its members as by its own download
  ([R-REPO-025](../repositories-and-proxy.md#r-repo-025--remote-request-path)).

Acceptance criteria:

- Integration `vsxremote` (`gallery_test.go`): `latest`, the item's redirect, each asset type, a web resource and a missing member.

### R-VSX-009 · The gallery's identifiers
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (VSX-1: `ExtensionUUID` and `PublisherUUID` of [names](../../../internal/formats/vsx/names/names.go), unit
`TestR_VSX_009_TheGallerysIdentifiersAreUUIDsOfTheFoldedNames`; VSX-4: the identifiers in the answers and a foreign UUID resolved and
kept, [ids.go](../../../internal/formats/vsx/ids.go), unit `TestR_VSX_009_*`, integration `vsxremote` (`ids_test.go`)).

- An extension's `extensionId` is the UUID of version 5 of the UTF-8 bytes of its folded `<id>` in the namespace UUID
  `a306056c-5d9e-5f24-bba8-0bdd4adf9583`, and a publisher's `publisherId` the same of its folded `<ns>` (Q-VSX-11, Q-VSX-35): the same in every repository and every installation, kept by nobody, so an editor
  moved between Quader repositories keeps its IDs.
- An `ExtensionId` (4) value that is Quader's UUID of an extension the repository holds a row of is answered from the rows without an
  upstream request. Any other UUID (an extension installed from open-vsx.org carries Open VSX's) is resolved through the upstream's
  `api/v2/-/query?extensionUuid=<uuid>&size=1` [V-live]; its answer is kept as the remote's document `api/v2/-/query/-/uuid/<uuid>` for
  the metadata period, as every document (Q-VSX-51), so the update check of an editor that moved from Open VSX to Quader finds its
  extensions. An answer that names nothing leaves the UUID out and is kept the same way; the upstream's `404` for the negative period
  (R-REPO-028). The answer names the extension by the UUID asked, which VS Code compares with the one it holds. Quader's UUID of an
  extension the repository has not read yet is asked as a foreign one: the upstream knows none of Quader's, so it is left out for the
  metadata period, and VS Code then asks by the name [V-doc] and finds the extension. An extension installed from the Visual Studio
  Marketplace holds a UUID neither Quader nor Open VSX knows, and VS Code compares the UUIDs where both sides have one [V-doc], so it is
  not updated until it is installed again from the repository [I] (Q-VSX-11).

Acceptance criteria:

- Unit `vsx/names`: the UUIDs of two IDs that differ in case are equal; integration `vsxremote` (`ids_test.go`): a foreign UUID resolved
  through the stub once, then from the kept answer.

### R-VSX-010 · Open VSX's read API
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (VSX-5: the extension's documents and the queries of [restquery.go](../../../internal/formats/vsx/restquery.go), the
search of [restsearch.go](../../../internal/formats/vsx/restsearch.go), the shapes of [restrender.go](../../../internal/formats/vsx/restrender.go),
the version's documents below `file/` of [restapi.go](../../../internal/formats/vsx/restapi.go); unit `TestR_VSX_010_*`, kit
`TestR_VSX_001_Conformance`, integration `vsxremote` (`rest_test.go`); ovsx 1.5.0 run once against the stack, 2026-12-21 [V-run]; VSX-7:
the release age in every answer, `versionFilter` of [filter.go](../../../internal/formats/vsx/filter.go); GAP-62: the list of versions,
`handleVersions` of restquery.go).

The REST reads Theia and `ovsx get` send [V-doc, V-run], and that a remote of another Quader reads (R-VSX-012), each answered from the rows
after the remote read the extension through its engine, through the caller's view (delivery, exposure, VSX-7's filter):

```mermaid
flowchart LR
  T[Theia, ovsx, another Quader] -->|api/ns/ext, api/v2/-/query| R[remote]
  T -->|api/-/search| R
  R -->|document and pages, once per period| U[upstream]
  R -->|search, every time| U
  R --> W[rows] --> A[answer: Quader's URLs, the versions the view keeps]
```

- `api/{ns}/{ext}[/{tp}][/{v}]`: Open VSX's `ExtensionJson` of one version: the newest (none or `latest`), the newest marked as a
  pre-release (`pre-release`) or the one named, of the platform named or of any (universal first). Members: `namespace`, `name` (the
  upstream's spelling), `version`, `targetPlatform`, `preRelease`, `timestamp`, `displayName`, `namespaceDisplayName`, `description`,
  `publishedBy`, `verified`, `versionAlias`, `allVersions` (`latest`, `pre-release`, then each version newest first, to its URL),
  `files`, `downloads` (each platform of the version to its `.vsix`), `engines`, `categories`, `tags`, `license`, `homepage`,
  `repository`, `bugs`, `dependencies`, `bundledExtensions`, `deprecated`, `downloadable`. A member the rows do not hold is left out
  (Q-VSX-56): `extensionKind`, the trusted-publishing mark, `namespaceUrl`, `reviewsUrl`, and `publishedBy` where the upstream's object has
  none; so is `replacement`, whose URL is the upstream's page. Statistics, reviews and `namespaceAccess` are not carried (Q-VSX-22), so
  Theia shows no download count and no rating. Every URL is Quader's. An extension or a version the upstream does not have, or that the view
  hides, is `404`; a package or a version the delivery rules refuse is their refusal, before the upstream is asked.
- `files`: `download` and `manifest` always (the manifest read from the `.vsix` where the upstream lists none, R-VSX-008), `sha256` and
  `signature` with `publicKey` where the upstream lists them, `readme`, `changelog`, `license`, `icon` and `vsixmanifest` where the
  upstream lists them (Q-VSX-52), each below `file/` under Quader's name of it (Q-VSX-57).
- `api/{ns}/{ext}[/{tp}]/versions`: `offset`, `totalSize` and `versions`, each version the view keeps once, newest first, to the URL of its
  document (of the platform named, or of any); `size` (default 18, at most 1,000, a page of at most 100) and `offset` as in the queries. An
  extension without a kept version answers as its document does; a platform it has no version for is an empty list (Q-VSX-16930).
- `api/v2/-/query` and `api/-/query` with `extensionId` or `namespaceName` and `extensionName` (which `extensionId` must not contradict),
  `extensionUuid` (resolved as R-VSX-009 resolves one), `namespaceUuid`, `extensionVersion`, `targetPlatform`, `includeAllVersions`
  (`true`, `false`, `links` of v2, `links` its default; a boolean of v1, `false` its default), `size` (default 100, at most 1,000, a page
  of at most 100, Q-VSX-58) and `offset` (at most 2,147,483,647, as in the search, Q-VSX-119): one extension's versions (Q-VSX-55), every one newest first where all are asked, else the newest
  of each platform, universal first; v2's objects carry their `url` and `allVersions` only for `links`, v1's always `allVersions`.
  `totalSize` counts what the parameters select. An extension the caller may not read, the view hides or the upstream does not have is an
  empty page; a query that names no extension (`namespaceName` or `namespaceUuid` alone, or no parameter) is `400` with the parameters it
  needs, where Open VSX lists the namespace's or the registry's versions; no client is known to ask one (Q-VSX-55). `namespaceUuid` beside
  an extension is Quader's of the namespace (R-VSX-009), and Open VSX's selects nothing; a parameter Open VSX refuses is `400` with Open
  VSX's sentence.
- `api/-/search` with `query`, `category`, `targetPlatform`, `size` (default 18, a page of at most 100), `offset`, `sortBy`, `sortOrder`,
  `includeAllVersions`: passed to the upstream's search without versions, each hit read as R-VSX-007 reads a search's hit and rendered
  from the rows as Open VSX's `SearchEntryJson` (its newest version of the platform asked, its `.vsix` and icon, `allVersions` with each
  version's engine where asked); a hit the caller may not read, the view hides or the upstream does not have is left out; `offset` and
  `totalSize` are the upstream's. `query` and `category` hold at most 511 characters each, as a value of the gallery's query (R-VSX-007),
  else `400` ([Q-API-640](../api-and-ui.md#q-api-640--a-search-text-holds-at-most-256-characters-in-every-list)). An upstream that cannot be
  reached answers an empty page (H-4440), and so does a search a word of which is a protected ID, which is not sent (Q-VSX-1690).
- The files below `api/{ns}/{ext}/[{tp}/]{v}/file/{name}`: the `.vsix`, its `.sha256` and `.sigzip` (R-VSX-012, R-VSX-015), and the
  version's documents as R-VSX-008 serves them.
- `api/version` answers `{"version": "1.5.0"}`, the Open VSX server version whose API this page follows (open-vsx.org answers
  `v1.5.0-ef.1` with its size bounds and its trusted-publishing audience [V-live]). It is a constant answer (`Route.Constant`,
  [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-723): the same bytes for every repository name and every caller,
  before any lookup and with no credential read, so it names no size bound and no audience (Q-VSX-110).
- Not served: `api/{ns}/{ext}/version-references`, `api/{ns}` and the other routes of Open VSX's API outside R-VSX-002's table; no client
  of R-VSX-004 is known to ask them.

Acceptance criteria:

- Unit `TestR_VSX_010_*`: the objects over rows, the query's parameters and its selection, the documents, queries and search through the
  kit's host; kit: the documents and the queries list the kept version alone under the delivery rules and are refused under a package's
  refusal; integration `vsxremote` (`rest_test.go`): Theia's query and search and `ovsx get`'s reads as they send them, a remote of a
  repository of the installation as another installation reads it.

### R-VSX-011 · Error answers
Priority: **P2** · Covers: quader-only

Status: **Built in part** (VSX-3: the body `{"error", "code"}` of `WriteError` in [errors.go](../../../internal/formats/vsx/errors.go),
the Bastion's facts of [bastion.go](../../../internal/formats/vsx/bastion.go) with `ReadWithBody`; unit
`TestR_VSX_011_ErrorsAreOpenVSXsResultJSON`, integration `vsxremote`; VSX-6: R-MAL-016's answers and the vulnerability block at the
`.vsix`, the gallery's asset and a web resource, kit check 17, integration `vsxremote`, `malware_test.go` and `advisory_test.go`).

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

Status: **Built** (VSX-3: the documents, the pages of versions and the files with their periods, the redirect, `429` and held
versions, [remote.go](../../../internal/formats/vsx/remote.go) and [documents.go](../../../internal/formats/vsx/documents.go);
integration `vsxremote` (`remote_test.go`); VSX-4 and VSX-5: the search passed through, `search` of
[gallery.go](../../../internal/formats/vsx/gallery.go) and [restsearch.go](../../../internal/formats/vsx/restsearch.go); a remote of a
repository of another installation, integration `vsxremote` (`rest_test.go`), read anonymously; the Bearer credential to an upstream is
the engine's (R-REPO-024) and was not run against a vsx upstream).

- **The upstream's protocol is Open VSX's REST API** (Q-VSX-7), at the remote's URL (`https://open-vsx.org/` for the preset): the
  extension's document `api/{ns}/{ext}` and its versions `api/v2/-/query?namespaceName=<ns>&extensionName=<ext>&includeAllVersions=true`
  (paged by `size` and `offset`, at most 50 pages of 100, a list past them refused with its bound, R-CUR-034; a page of more than the 100
  entries asked for is no page: `502`, refused with its bound before entry 101 is read, the stored copy stays, Q-VSX-780) as documents with the
  metadata period (R-REPO-024), an absence with the negative period (R-REPO-028); the
  search `api/-/search` passed through (UpstreamQuery) unless the search guard keeps a word of it (Q-VSX-1690); the files `api/{ns}/{ext}/[{tp}/]{v}/file/{name}` as content.
- The upstream's gallery adapter (`vscode/gallery`) is never read, so no upstream that speaks only the gallery API can be a remote's
  upstream (R-VSX-016).
- **Redirects**: open-vsx.org answers a file with `302` to its content host `openvsx.eclipsecontent.org` [V-live]; the remote follows a
  redirect only to the upstream's own host and to an entry of `remote.extraHosts` (Q-VSX-9661). Any other target is not asked: `502`
  `foreign_host_denied`, whose detail names the host. The credential goes to the upstream's own host and to an extra host marked to receive
  it; the preset's extra host is not (R-VSX-016).
- **The upstream's limits**: open-vsx.org answers an anonymous caller with `x-ratelimit-limit: 10800` [V-live] and with a `429` problem
  document beyond it [V-doc]. A mirror pass reads what is left from each answer and leaves the last tenth to the clients (R-REPO-054,
  [Q-REPO-38640](../repositories-and-proxy.md#q-repo-38640--a-mirror-pass-leaves-the-last-tenth-of-its-upstreams-limit-to-the-clients)).
  A client's request that meets a `429` opens the circuit for its `Retry-After`, and stored answers are served stale (R-REPO-029); the
  remote's pace (R-REPO-3270) bounds the clients' requests where one is set.
- **Credentials to the upstream**: none for open-vsx.org; a remote of another Quader or a private Open VSX sends the remote's credential
  as `Authorization: Bearer` (R-REPO-024's authentication).
- A version the upstream no longer lists stays served from what is stored and says so (R-REPO-079).

Acceptance criteria:

- Integration `vsxremote` (`remote_test.go`) against the counting stub `test/vsxstub`: one upstream request per period, an absence
  remembered, the redirect to an extra host followed without the credential, a `429` with `Retry-After`, a removed version held.
- Unit (`upstream`, `redirect_hosts_test.go`): a redirect to the upstream's host and to an extra host followed, one to another host not
  asked.

### R-VSX-013 · Rows and rendering
Priority: **P2** · Covers: quader-only

Status: **Built** (VSX-3: the rows `vsx_extensions`, `vsx_versions` and `vsx_files` of
[00328_vsx.sql](../../../internal/meta/postgres/migrations/00328_vsx.sql), written by `OnFill` and `OnCommit`
([hooks.go](../../../internal/formats/vsx/hooks.go)) through [formatdata/vsx](../../../internal/formatdata/vsx/store.go); unit
`TestR_VSX_013_*` against the in-memory twin, integration `vsxremote` against PostgreSQL; VSX-4: the gallery's answers rendered from the
rows, `render.go`; VSX-5: Open VSX's REST answers rendered from the rows, `restrender.go`; VSX-7: the column `seen_at` of
`vsx_versions`, [00330_vsx_seen_at.sql](../../../internal/meta/postgres/migrations/00330_vsx_seen_at.sql) (Q-VSX-61); VSX-11: a local's rows and the
columns `contents` and `assets` of `vsx_files`,
[00338_vsx_file_contents.sql](../../../internal/meta/postgres/migrations/00338_vsx_file_contents.sql) (Q-VSX-85, ADR-896), integration
`vsxlocal`).

- The remote writes rows from the upstream's documents (R-ARCH-012), a page's in one transaction of at most 100 versions (Q-VSX-780): per extension its ID,
  display name, namespace, the upstream's facts
  of R-VSX-025; per version and target platform its timestamp (the upstream's `timestamp`, never Quader's clock), when the remote first
  wrote the version's row (`seen_at`, read by the release age alone, Q-VSX-61), the pre-release flag, the
  engine, the dependencies and the pack, the web-extension flag, whether the upstream lists a signature, and once stored the `.vsix`'s
  item and its check (R-VSX-014, R-VSX-015). A foreign UUID of R-VSX-009 is no row: the upstream's answer is kept as the remote's
  document (Q-VSX-51).
- Every answer of R-VSX-007 to R-VSX-010 is rendered from the rows per request, filtered by the caller's delivery, exposure and the release
  age; a rendered answer is never stored.
- A local repository's rows are the same, written by the commit of a publish (R-VSX-027): the timestamp is the commit's, the signature is
  none (Q-VSX-29), the foreign UUIDs none. One renderer serves both classes (R-VSX-030).
- A stored `.vsix`'s row keeps what the file says of itself (Q-VSX-85): the ID as written, the names and texts, the engine, the
  dependencies and the pack, and which documents it holds. A local's answers and a copy into a local are written from it without opening
  the file; a local extension's own facts are those of its newest live version.

Acceptance criteria:

- Unit (`formatdata/vsx`): rows from the stub's documents; integration `vsxremote`: an answer rendered for two callers of different
  exposure.

### R-VSX-014 · A `.vsix` is read as untrusted input and checked at the fill
Priority: **P2** · Covers: PKG-AI-018

Status: **Partly built** (VSX-2: the reads of the two members within the untrusted readers' bounds, both members as written, their
disagreements reported and each fact compared with the identity asked for, `Read`, `Info.Disagreements` and `Info.Against` of
[vsix.go](../../../internal/formats/vsx/vsix/vsix.go) and [compare.go](../../../internal/formats/vsx/vsix/compare.go); VSX-3: the fill that
calls them, `InspectFill` of [fill.go](../../../internal/formats/vsx/fill.go), the digest held to the `.sha256` by the engine, the refusals
`502` `upstream_package_mismatch` and `upstream_integrity_mismatch` with the engine's event (Q-VSX-44); integration `vsxremote`
(`fill_test.go`)).

At a remote's fill of a `.vsix`, before the item is stored (`PrepareFill`, `OnFill`):

- **The archive** is read through the untrusted zip reader of R-ARCH-028 (`NewZip`, `ReadEntry`) [V]: the central directory within the
  member count and ratio bounds; the members `extension/package.json` (at most 4 MiB, Q-VSX-4430; R-ARCH-028's JSON reader) and
  `extension.vsixmanifest` (at most 1 MiB, its XML reader) read with `ReadEntry`'s bound, under the reader's `Entries`, `Ratio` and `Deadline` of R-ARCH-028 [V];
  nothing is extracted. The bytes stream to storage while their SHA-256 is taken.
- **One reading** (Q-VSX-118): an archive in which another entry could take the place of either member when an editor unpacks it, and a
  member that says twice who the extension is, are refused as an archive that does not read. `package.json` is read by exact names.
- **The identity**: `publisher`, `name` and `version` of `package.json` and `Identity` (`Publisher`, `Id`, `Version`, `TargetPlatform`) of
  `extension.vsixmanifest` equal the requested extension, version and platform; another answer is `502` `upstream_package_mismatch` and
  nothing is stored.
- **Both members as written**: each fact is kept as each member states it (the engine, the dependencies, the pack and the web flag
  besides the identity), and a fact they state differently is reported with both values, never resolved; the caller decides which member
  it takes a fact from (Open VSX takes the engine from `package.json` and the rest from the manifest [V-doc]).
- **The digest**: the SHA-256 of the bytes equals the upstream's `.sha256` file of the version when the document lists one; another is
  `502` `upstream_integrity_mismatch`, the engine's code of a digest that does not hold (Q-VSX-44).
- **The size**: open-vsx.org takes a `.vsix` of up to 256 MiB (`maxExtensionSize` of `api/version`, its ceiling 1 GiB) [V-live]; the
  remote stores what the storage's bounds take and reads no more than the two members of it into memory.
- **The signature**: R-VSX-015.
- A refused fill stores nothing, answers the client `502` and records the reason on the repository's events (Q-VSX-15).
- Passed through, a `.vsix` is checked the same way; a file that fails is not delivered whole.

Acceptance criteria:

- Unit `vsx/vsix`: a `.vsix` of under 2 KB built in the test, each mismatch, a member above its bound, a ratio bomb of declared size, each
  spelling of a member (`TestR_VSX_014_AMemberHasOneSpellingInTheArchive`), an identity named twice or in another case
  (`TestR_VSX_014_TheIdentityIsReadAsTheEditorReadsIt`);
  integration `vsxremote` (`fill_test.go`): each refusal of a fill from the stub.

### R-VSX-015 · Open VSX's signature
Priority: **P2** · Covers: PKG-AI-018

Status: **Partly built** (VSX-2: the `.sigzip`'s reader and the streaming Ed25519 check against a PEM key, `Read`, `ParseKey`,
`Verifier`, `Invalid` and `KeyUnavailable` of [sigzip.go](../../../internal/formats/vsx/sigzip/sigzip.go); VSX-3: the fetch of the
`.sigzip` and the key before the fill, the check over the spooled bytes and the result **Verified**, **No signature** or **Key unavailable**
in the version's row, `checkSignature` of [fill.go](../../../internal/formats/vsx/fill.go) (Q-VSX-43), the scheme `openvsx-ed25519`
admitted by the store (Q-VSX-45); integration `vsxremote` (`fill_test.go`). VSX-6: the store's check of `openvsx-ed25519` with the key
the remote stored, `Check` of [openvsx.go](../../../internal/signatures/scheme/openvsx/openvsx.go) and the query
`SignatureUpstreamKeys` (Q-VSX-66), shown in the section **Signatures** of the stored `.vsix`'s page; unit `TestR_SIG_006_OpenVSXSignatureIsCheckedOverTheWholeVsix`,
integration `signatures` and `vsxremote` (`remote_test.go`). 2026-12-26, package GAP-35: the setting `upstreamKeys`, `trustedKeys` of
[settings.go](../../../internal/formats/vsx/settings.go), and the preset's key,
[openvsxkeys](../../../internal/formats/vsx/openvsxkeys/openvsxkeys.go)).

- **What Open VSX signs** [V-doc]: the whole `.vsix` with Ed25519 (RFC 8032, not the pre-hashed variant); the signature is the 64 bytes of
  the member `.signature.sig` of the version's `.sigzip`, beside `.signature.manifest` and an empty `.signature.p7s`; the key is a PEM
  `SubjectPublicKeyInfo` at `api/-/public-key/<uuid>` [V-live], named by the version's `files.publicKey`.
- **At the fill** the remote fetches the `.sigzip` (zip reader, members at most 64 KiB) and the key (a document of the metadata period) and
  checks the signature over the bytes before the item is stored, in constant memory (Q-VSX-39, Q-VSX-43); a signature that does not
  verify refuses the fill (`502` `vsx_upstream_signature_invalid`, Q-VSX-44), and so does a `.sigzip` that does not read, lacks `.signature.sig` or holds a
  signature of another length than 64 bytes (Q-VSX-40). A version whose document lists no signature is stored and shown with **No signature**; a
  key that is no Ed25519 key, or that cannot be read or fetched, stores the version as **Key unavailable** and retries the check with the
  next fill of a document (Q-VSX-14).
- **The keys that may sign** are the remote's setting `upstreamKeys` (Q-VSX-9660): up to 8 Ed25519 keys as PEM, read when they are saved
  (`422`, `public_key`), open-vsx.org's from the preset (R-VSX-016).

  | The remote's keys | The version's key | A listed signature |
  |---|---|---|
  | some | is one of them | has to verify with it |
  | some | is another | `502` `vsx_upstream_key_untrusted`, before the `.vsix` is asked for; nothing is stored |
  | some | not served, or not readable | has to verify with one of the remote's, else `502` `vsx_upstream_key_untrusted` |
  | none | any | has to verify with it; a key that cannot be read is **Key unavailable** |

  A version that lists no signature is stored as **No signature** in every row (H-4433). What is stored stays served when the setting changes.
  A key taken out stays out after a restore, which disables a remote left without one
  ([Q-REPO-61180](../repositories-and-proxy.md#q-repo-61180--the-upstream-keys-of-every-format-are-one-part-and-a-remote-left-with-weaker-keys-is-disabled)).
- **What it proves**: with upstream keys, that the holder of one of them signed the `.vsix`, whoever answers at the upstream's address.
  Without, only that it is the one the upstream's API host signed, though open-vsx.org serves the file from another host [V-live].
- **The store**: a signature object of the scheme `openvsx-ed25519`, role `registry`, subject the `.vsix` by its SHA-256 (R-SIG-003). The
  store's check reads it with the key the remote stored for the version, an upstream's key: **Valid**, no trust anchor knowing it
  (Q-VSX-66). The section **Signatures** of the stored `.vsix`'s page shows it as **Origin confirmed by registry**, **Registry
  signature verified** (Q-UI-2590), with the sentence of its verdict, and the key's ID and fingerprint in the technical details
  (R-UI-283); a version whose key the remote has not stored reads **Registry signature, key unavailable**, until the remote stores the key,
  which has the signature checked again (Q-VSX-70). The version page's tab **Signatures** shows the same
  report, and its table **Platforms** names each platform's file **Registry signature verified**, **Registry signature, key
  unavailable**, **No signature** or **Not stored yet** (Q-VSX-78, Q-VSX-102). R-SIG-002's row.
- **What the editors get**: the REST answers carry `signature` and `publicKey` as stored; the gallery's answers list neither (Q-VSX-13),
  so no editor asks the user to install a `.vsix` its own check refuses [V-doc].

Acceptance criteria:

- Unit `vsx/sigzip`: a key pair generated in the test, a good and an altered `.vsix`, a short signature, a key of another type; kit check 18
  (the declaration equals R-SIG-002's row); integration `vsxremote` (`fill_test.go`): a signed fill, an altered one refused, an unsigned one
  stored with **No signature**, a remote with upstream keys that takes what one of them signs and refuses another key's.
- Unit (`vsx`, `fill_test.go`): each row of the table of the keys.

### R-VSX-016 · The upstream preset and the Visual Studio Marketplace
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (VSX-3: the preset `open-vsx` with its extra host, [presets.go](../../../internal/formats/vsx/presets.go); unit
`checkPresets`, kit. 2026-12-21, package VSX-8: the hint of a Marketplace host, R-VSX-017. 2026-12-26, package GAP-35: the preset's key).

- **One preset** (R-REPO-062, Q-VSX-8): `open-vsx`, **Open VSX**, `https://open-vsx.org/`, the default, with the extra host
  `openvsx.eclipsecontent.org` that receives no credential [V-live]; no terms mark (Q-VSX-8). It fills `upstreamKeys` with open-vsx.org's
  key `14ccb407-4e79-41ed-be5a-6d608325c45a`, as open-vsx.org served it on 2026-12-21 [V-live] (Q-VSX-9660).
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

- Unit (the catalog's `checkPresets`): the preset; `openvsxkeys`: the key's fingerprint; kit: the preset's URL normalized.

### R-VSX-017 · The connection test
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (2026-12-21, package VSX-8): the hints and the stages, [probe_hint.go](../../../internal/formats/vsx/probe_hint.go)
(`ProbeHinter`, `ProbeStager`); unit `TestR_VSX_017_…` of [probe_hint_test.go](../../../internal/formats/vsx/probe_hint_test.go) and
[probe_vsx_test.go](../../../internal/proxy/upstream/probe_vsx_test.go), the probe of R-REPO-065 in the kit, integration `vsxremote`
([catalogue_test.go](../../../test/integration/vsxremote/catalogue_test.go), [rest_test.go](../../../test/integration/vsxremote/rest_test.go)).
The probe is the search since 2026-12-22 (package VSX-CRED, Q-VSX-109).

The probe is `GET api/-/search?size=1` with the remote's credential (Q-VSX-109): the search, which Open VSX answers to whoever may read
the registry and a Quader repository answers itself, unlike its constant `api/version` (Q-VSX-110). The stages of R-UI-288 judge it: a
`401` or `403` fails **Credential** with `credential_refused`, or `login_required` without a credential, with the search's request and
answer. Then three stages of the format, each asking once what no stage before asked:

| Stage | Asks | Passes with | Fails with |
|---|---|---|---|
| **Registry** | reads the probe's answer, then `GET api/version` | `extensionsListed` (the search's `totalSize`), `registryVersion` | `vsx_registry_unreadable`: no search page, or no version; `429`: the hint below |
| **Extension API** | `GET api/redhat/vscode-yaml` (Q-VSX-23) | `held`, `latest`, `x-ratelimit-limit` and `x-ratelimit-remaining` where sent; a JSON `404` passes with `held: no` (Q-VSX-67) | `vsx_extension_unreadable`; `429`: the hint below |
| **Signing key** (Q-VSX-9663) | `GET api/-/public-key/<id>`, the key that extension names; where the registry does not hold it, the document of the search's first hit before | `extensionAsked`, `signatureListed`, `keyId`, `upstreamKeys` (their number, or `none`), `keyTrusted`; without a signature, or with `keyServed: no`, it passes and says so | `vsx_upstream_key_untrusted`, with the key offered for `upstreamKeys`, its fingerprint in the offer's details (R-UI-283); `429`: the hint below |

The format's hints, of the stage **Format**:

| Seen | Hint |
|---|---|
| A host of the Visual Studio Marketplace (`marketplace.visualstudio.com`, `*.gallery.vsassets.io`, `*.vscode-unpkg.net`) | The Marketplace's terms allow its extensions only in Microsoft's products; Quader reads Open VSX registries |
| A URL that ends in `/vscode/gallery` | That is an editor's gallery address; enter the registry's address, without `/vscode/gallery` |
| A JSON `404` or `410` of the search (`vsx_registry_absent`) | No registry answers its search here; on a Quader instance the repository does not exist, is disabled, or the account may not read it |
| HTML, or another `404` or `410` of the search | Not an Open VSX registry |
| `429` | The registry limits requests (`x-ratelimit-limit`); the test says when to try again |

Acceptance criteria:

- Unit (`vsx`, `probe_hint_test.go`): each hint and each stage's verdict; unit (`upstream`, `probe_vsx_test.go`): the whole test against
  a fake per case, a wrong token, none, the right one, a missing repository and open-vsx.org; integration `vsxremote`: the test against the
  stub, and against repositories of the installation: a public one and a token that may read pass, a wrong token fails the stage
  Credential with `credential_refused`, none with `login_required`, a repository that does not exist or that the token may not read fails
  the stage Format with `vsx_registry_absent`.

### R-VSX-018 · The upstream catalogue and the mirror
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (2026-12-21, package VSX-8): [catalogue.go](../../../internal/formats/vsx/catalogue.go) (the search hint `vsxSearch`,
Q-ARCH-1465) and [mirror.go](../../../internal/formats/vsx/mirror.go); unit `TestR_VSX_018_…` of
[catalogue_test.go](../../../internal/formats/vsx/catalogue_test.go), kit check 22, integration `vsxremote`
([catalogue_test.go](../../../test/integration/vsxremote/catalogue_test.go)).

- **The catalogue** (R-CUR-007): `Search` is the upstream's `api/-/search` (its first page of 50 hits, an ID the text names exactly first,
  from its document where the page does not name it); `Lookup` and the versions are the extension's documents (R-VSX-012); sizes
  `perVersion`, the sum of the platforms' `downloadSizes` where the upstream lists them. A registry without `api/-/search` offers no search
  for the cache period (R-CUR-008).
- **The mirror** (R-REPO-052) takes extension IDs and patterns of R-REPO-005 and fetches each extension's newest version that the delivery
  rules, `includePrereleases` and the release age let through, the n newest with `maxVersionsPerPackage` n, with the `.vsix` of every
  platform the version lists (Q-VSX-68). A pre-release is one by its number or by the upstream's `preRelease`
  ([repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-730). A pattern with a wildcard is expanded by the upstream's search of its literal prefix, at most
  1,000 hits a pass (Q-VSX-69). The field **Versions per package** says so in a hint of its own: `0` keeps the newest version alone
  (Q-VSX-76).

```mermaid
flowchart LR
  I["include: acme.one, acme.tw*"] --> N["names: acme.one, then<br/>api/-/search?query=acme.tw"]
  N --> P["plan: api/acme/two and its pages"]
  P --> K["the newest kept version:<br/>its .vsix of every platform"]
```

Acceptance criteria:

- Kit: the catalogue's port; integration `vsxremote` (`catalogue_test.go`): a search, a lookup, one mirror pass over two extensions.

## The local class

An organization's own extensions, published with `ovsx publish` or uploaded on the page. An editor reads one gallery, so they reach the
developers through a virtual repository over the local and a remote (R-VSX-031); a local alone serves a gallery of the organization's
extensions only.

```mermaid
flowchart LR
  P["OVSX_PAT=… ovsx publish acme.hello-1.0.0.vsix<br/>--registryUrl …/api/vsx/acme/vsx-all"] --> V["GET api/version · GET api/-/size-limit"]
  V --> U["POST api/-/publish (chunked .vsix)"]
  U --> T["the virtual's deploy target:<br/>the local vsx-own (R-VSX-032)"]
  T --> C["read the .vsix as untrusted input · identity ·<br/>once per version and platform · deploy, claims,<br/>shadowing check of a first publish (R-VSX-028)"]
  C --> K["commit: rows, auto claim acme.hello ·<br/>malware gate, OSV, receipt attestation"]
  K --> G["editors read the virtual's gallery:<br/>acme.hello from vsx-own, the rest from open-vsx"]
```

### R-VSX-027 · A local repository takes `ovsx publish`
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package VSX-11): `handleSizeLimit` and `handlePublish` of
[publish.go](../../../internal/formats/vsx/publish.go); unit `TestR_VSX_027_*`, kit `TestR_VSX_001_Conformance`, integration `vsxlocal`
(`publish_test.go`). The token in the header alone (2026-12-22, package VSX-TOKENURL): `versionAnswer` of
[restquery.go](../../../internal/formats/vsx/restquery.go) on `routeVersion` of [routes.go](../../../internal/formats/vsx/routes.go),
`QueryCredential` of [format.go](../../../internal/formats/vsx/format.go), refused by the authentication stage (R-AUTH-001); unit
`TestR_VSX_027_TheVersionIsOneConstantAnswerThatTakesTheTokenInTheHeader`,
`TestR_VSX_027_TheStageRefusesOvsxsQueryTokenExceptOnABastionsForward`, integration `vsxlocal`. Trusted publishing (2026-12-21,
package VSX-TRUST): `ExchangeHandler` of [trusted_publishing.go](../../../internal/formats/vsx/trusted_publishing.go), mounted by
[wire_trusted_publishing.go](../../../internal/app/wire_trusted_publishing.go), the binding of `bindPackageIn` of
[exchange_scope.go](../../../internal/ci/exchange_scope.go) and `CIScope.PublishesPackageIn` of
[ci_scope.go](../../../internal/authz/ci_scope.go); unit `TestR_VSX_027_*` of those packages, integration `vsxlocal` (`trusted_test.go`).

ovsx 1.5.0 publishes to a local repository unchanged, with the repository URL as its registry (Q-VSX-25):

```sh
export OVSX_PAT="$QUADER_TOKEN"                                                    # example: a Quader token with deploy
npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://quader.example.com/api/vsx/acme/vsx-own   # example
```

- **`GET api/version`** answers `{"version": "1.5.0"}` to every caller of every repository name, a `private` one included (Q-VSX-110):
  ovsx reads it without a credential [V-doc] `registry.ts` and then sends its token as `Authorization: Bearer` alone, never in the URL.
  With `OVSX_PAT` set ovsx prompts for nothing and asks no `verify-pat` [V-doc], which Quader does not serve (Q-VSX-25).
- **`GET api/-/size-limit?namespace=<ns>&extension=<ext>`** answers `{"maxSize": 268435456}` to a caller who may deploy to the repository,
  `401` or `403` in the shape of R-VSX-011 to anyone else; ovsx refuses a larger file before it sends it [V-doc]. The bound is 256 MiB,
  open-vsx.org's `maxExtensionSize` [V-live] (Q-VSX-28). The query's extension, where it names one, is what the caller must be allowed to
  deploy.
- **`POST api/-/publish`**, `Content-Type: application/octet-stream`, the `.vsix` as the body, chunked or with a length [V-doc]: the action
  `deploy`; the body is spooled while it streams (`Ingestor.Spool` [V]) and its SHA-256 taken; past 256 MiB the answer is `413` with the
  bound `vsix_bytes` (R-CUR-034) before more is read; then R-VSX-028's checks and the commit. A success is `201` with `Location: <repo>/api/<ns>/<ext>[/<tp>]/<v>` and the
  version's document of R-VSX-010, from which ovsx prints "Published acme.hello v1.0.0" [V-doc]; a caller who may deploy and not read
  gets the document of the version published and learns of no other. A refusal is `{"error": <text>, "code":
  <code>}`, whose text ovsx prints whatever the status [V-doc].
- A version built for several target platforms is several publishes, one `.vsix` each, as ovsx sends them [V-doc].
- **A token in the query** (`?token=`) is refused: on an endpoint that admits anonymous requests any request below `/api/vsx/` that
  carries one answers `401 credentials_required` with the challenge and "A credential in the query of the address is not accepted: send it
  in the Authorization header.", which ovsx prints, before any credential is read, the header's included (Q-VSX-112, R-AUTH-001). The
  token is not looked up and the request log redacts it (`token` of `log.request.redact_query_params`). ovsx's `X-OpenVSX-Token`, which it
  sends only beside a Basic login to a proxy in front of the registry [V-doc], is not read: the setup names `OVSX_PAT` alone (R-VSX-034).

**Trusted publishing.** ovsx 1.5.0 without `OVSX_PAT`, run with `--trusted-publishing`, in a GitHub Actions job that may request an ID
token, or with `OVSX_ID_TOKEN` set, exchanges the CI job's ID token for a token of the registry and publishes with it [V-doc]
`trusted-publishing.ts`, `oidc.ts`, `registry.ts`. Quader answers that exchange below every repository of the format with the CI exchange
of [ci-federation.md](../ci-federation.md) R-CI-007, the one npm's trusted publishing uses (R-NPM-022, Q-VSX-105):

```mermaid
sequenceDiagram
  accTitle: ovsx's trusted publishing to a Quader repository
  accDescr: ovsx takes an ID token for the audience the job names from the CI system, posts it to the repository's exchange and publishes with the short-lived token it gets in the header.
  participant J as ovsx in a CI job
  participant C as CI system
  participant Q as Quader
  J->>Q: GET api/version
  Q-->>J: {"version": "1.5.0"}: the token goes in the header
  J->>C: ID token for OVSX_OIDC_AUDIENCE (server.base_url)
  J->>Q: POST api/-/trusted-publishing/token {namespace, extension, token}
  Q->>Q: CI exchange: issuer, signature, audience, claims, mappings;<br/>deploy of the extension in this repository?
  Q-->>J: 201 {value: qdr_cit_…, expiresTimestamp}
  J->>Q: POST api/-/publish, Bearer qdr_cit_…
```

- **`POST api/-/trusted-publishing/token`**, `{"namespace", "extension", "token", "registrationCode"}` as JSON and no credential [V-doc]:
  the extension's name is checked as a publish checks it (R-VSX-003) and the ID token goes through the CI exchange: its issuer, signature,
  audience and claims, the limiters, the mappings. `registrationCode`, which completes a registration on open-vsx.org, is not read.
- **The token** is a CI token whose grants are cut to the one extension in the repository of the path: `read` and `deploy` of it in a local
  repository; in a virtual one `read` and `deploy` in its deploy target and `read` through the virtual, the gate of R-AUTHZ-009 rule 5
  (Q-CI-149). Its lifetime is `ci.token.default_ttl` (15 minutes) cut by every term of R-CI-016: the owning mapping's maximum, the
  issuer's, `ci.token.max_ttl` and the ID token's remaining lifetime. The answer is `201 {"value": "qdr_cit_…", "expiresTimestamp": "<RFC 3339>"}`, `Cache-Control: no-store`, whose
  `value` ovsx publishes with as `Bearer`; a `401` of the publish makes ovsx exchange once more [V-doc] `publish.ts`.
- **A refusal** is R-VSX-011's shape, which ovsx prints: `400` for a body that is no such JSON or a name outside Open VSX's rule, `401`
  without an ID token or for one the exchange refuses (issuer, signature, audience, a claim, an expired or replayed token), `403` when no
  mapping grants `deploy` of the extension there, `413` past 64 KiB, `429` and `503` with `Retry-After`, which ovsx retries twice for a
  `503` [V-doc]. A repository that does not exist, is of another format, is disabled, or is a remote or a virtual without a deploy target
  answers the same `403` as one the mappings do not grant: the route looks up no repository (Q-VSX-105).
- **The audit** is the exchange's: `ci.exchange.succeeded` with `package` `{"format": "vsx", "name": "<ns>.<ext>", "repository":
  "<project>/<key>"}`, a refusal `ci.exchange.denied` with its reason, and the publish under the job's CI identity. The limiter per client
  address runs before the body is read, the one per subject after the token's validation (R-CI-021).
- **The route** is the family `ci_exchange` (R-EP-005), answered by the role `packages` where the endpoint's surface holds `ci_exchange`, as
  npm's below a registry URL (ha-and-helm.md Q-HA-72 (b)); the authentication stage reads no credential on it (R-AUTH-001), and it stays
  open in the read-only mode (R-OPS-024). With `ci.exchange.enabled` off it answers `404`; Quader has no setting of the format's own for it
  (Q-VSX-107).
- **The audience** ovsx asks for is `OVSX_OIDC_AUDIENCE`, else `trustedPublishingAudience` of `api/version`, else the registry URL
  [V-doc]. Quader's `api/version` names none (Q-VSX-110), so the setup names `server.base_url`, the first default audience of a CI issuer
  (R-CI-001), in `OVSX_OIDC_AUDIENCE` and in GitLab's `id_tokens` (R-VSX-034, Q-VSX-108, Q-VSX-111). A job that names none asks for the
  registry URL, which an issuer with its defaults refuses: `401`.

Acceptance criteria:

- Integration `vsxlocal` (`publish_test.go`), the requests as ovsx 1.5.0 sent them on 2026-12-20 [V-run]: `api/version`, `size-limit`, a
  chunked publish of a `.vsix` of under 2 KB with the token in the header alone, the `201` and its `Location`; `413` by a declared length;
  a caller without `deploy` `403`; `api/version` the same bytes for a `private` and a `public` repository, one that does not exist and every
  caller; a request with `?token=` `401` with or without the header.
- Integration `vsxlocal` (`trusted_test.go`), the exchange as ovsx 1.5.0's source sends it [V-doc], with the CI federation tests' issuer
  double: `api/version` names no audience and takes the token in the header; the exchange's token publishes the mapped extension in the local repository and through the
  virtual one over it, and not another extension; another extension, another repository and one that does not exist answer the same
  `403` and issue no token; an ID token for another audience `401`. Unit: the handler's refusals before the exchange and its answer, the
  binding to the repository (`internal/ci`), the decision of the deploy target (`internal/authz`), the route's family and the
  authentication stage.

### R-VSX-028 · What a publish checks
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package VSX-11): `identify` and `admit` of [checks.go](../../../internal/formats/vsx/checks.go), `OnCommit`
of [hooks.go](../../../internal/formats/vsx/hooks.go); unit `TestR_VSX_028_*`, kit checks 9, 18 and 31 of `TestR_VSX_001_Conformance`,
integration `vsxlocal` (`publish_test.go`, `delete_test.go`).

Before the commit, in this order:

- **The archive** is read as at a fill (R-VSX-014): the untrusted zip reader, `extension/package.json` (at most 4 MiB, Q-VSX-4430) and
  `extension.vsixmanifest` (at most 1 MiB), nothing extracted. A body that is no such zip, that lacks either member, spells one of them a second way or names
  the extension twice in one (Q-VSX-118) is `400` `vsx_invalid_package`; a member past its bound is `413`.
- **The identity**: `publisher`, `name` and `version` of `package.json` equal `Publisher`, `Id` and `Version` of the manifest's
  `Identity`, the names compared without case; the target platform is the `Identity`'s `TargetPlatform`, `universal` without it, and the
  pre-release flag the property `Microsoft.VisualStudio.Code.PreRelease`, as Open VSX reads them [V-doc]. A difference is `400`
  `vsx_invalid_package` naming both values.
- **The rules of R-VSX-003**: the ID's characters and length, SemVer 2.0, a platform of the list; else `400`, in Open VSX's words where
  it has them ("Invalid semantic version. See https://semver.org/.") [V-doc], followed by what the `.vsix` names. An editor version of
  more than 255 bytes and more than 1,000 dependencies or bundled extensions are `413` with their bounds, `vsix_engine_bytes` and
  `vsix_references`; a longer text that is only shown is cut (Q-VSX-85).
- **Once per version and platform** (Q-VSX-26): the same bytes again (the same SHA-256) answer as the first publish did, so a retry
  succeeds; other bytes are `409` `vsx_version_exists` with "Extension <ns>.<ext> <v> is already published." (`@<tp>` after the version
  for a platform other than `universal`), the sentence ovsx's `--skip-duplicate` takes as done [V-doc]; a version in the trash is `409`
  with the same code and a sentence that names its restore. A version purged from the trash may be published again with any bytes.
- **The checks of every publish**: `deploy` on the name (the patterns, package ownership R-AUTHZ-018), the claims and the auto claim of a
  name's first publish (R-REPO-023), the shadowing check of a first publish where a virtual repository over the local has a remote member
  that serves the name (R-REPO-048, R-VSX-032), the quota. Their refusals take the shape of R-VSX-011.
- The once-rule, the ownership and the first publish are decided again under the name's lock, in the transaction of the commit, so two
  publishes at once store one file.
- **After the commit**, as for every format: the malware gate before the first delivery (R-MAL-013, R-VSX-020), OSV's records by the
  folded ID in both spellings (Q-VSX-34), the receipt attestation of stage 2 (R-SIG-044). Quader adds **no registry signature** to a
  local `.vsix` (Q-VSX-29, H-4446): the version shows **No signature** with its uploader as the origin, named to internal callers (R-SIG-010), and its REST document
  lists no `signature` and no `publicKey`.
- Open VSX's own publish checks for secrets, similar names, namespace ownership and blocklists are not run (H-4448).

Acceptance criteria:

- Unit (`vsx`, `checks_test.go`): the identity's agreement, each refusal, the platform and the pre-release flag, over `.vsix` files built
  in the test; kit check 18: the attestation's subject is every `.vsix`. Integration `vsxlocal` (`publish_test.go`, `delete_test.go`): a
  refusal as ovsx prints it, the repeat, other bytes `409` and `--skip-duplicate`'s sentence, a version in the trash, the auto claim. The
  malware gate over a local's `.vsix` is the gate of every item, shown by kit check 17 and by `vsxremote` (`malware_test.go`).

### R-VSX-029 · The page's upload, deleting, copying and namespaces
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package VSX-11: [delete.go](../../../internal/formats/vsx/delete.go),
[copy.go](../../../internal/formats/vsx/copy.go), [namespace.go](../../../internal/formats/vsx/namespace.go), the server's side of the
page's upload; kit `TestR_VSX_001_Conformance`, integration `vsxlocal` (`delete_test.go`, `publish_test.go`); VSX-13: the upload dialog,
[vsx-upload-dialog.ts](../../../web/src/app/features/repositories/content/vsx-upload-dialog.ts) over
[vsx-api.ts](../../../web/src/app/api/vsx-api.ts); web unit `vsx-upload-dialog.spec.ts`, `vsx-api.spec.ts`, render `repository-vsx-upload`).

- **The page's upload** (`ScreenPublisher`, Q-VSX-25): **Upload extension** on a local repository and on a virtual one with a deploy
  target sends the chosen `.vsix` to `api/-/publish` with the short-lived token the management API issues for it
  ([upload_tokens_api.go](../../../internal/api/v1/upload_tokens_api.go) [V]); R-VSX-028's checks run and the dialog shows a refusal's
  sentence. There is no deploy by path: a `PUT` below `/files/<p>/<r>/` into a vsx repository answers `409` with the platform's sentence that
  names the protocol and the repository's address below `/api/vsx/` (no `RawDeployer`; `FilesSeam.RawDeploy` of
  [hooks.go](../../../internal/formathost/hooks.go) [V]).
- **`ovsx unpublish <id>[@<v>]`** sends `POST api/<ns>/<ext>/delete`, with `allVersions=true` for the whole extension or a JSON list of
  `{"version", "targetPlatform"}` [V-doc]. It needs the action `delete` and package ownership; the versions go to the trash can (R-STOR-022) with
  their rows; the answer is `{"success": <one line per version deleted>}`, which ovsx prints, and an empty `success` where nothing was
  deleted, which ovsx prints as "Nothing to delete for <id>" [V-doc]. An entry without a platform means every platform of the version; a
  version the caller may not delete refuses the whole request. The trash can restores a version with its rows (`ItemsRestorer`);
  `RemovalLocker` keeps a delete and a publish of one version apart.
- **A copy or a move** into another local vsx repository (`ItemsCopier`, R-STOR-019) carries the version's rows and runs R-VSX-028's
  checks in the target: the once-rule, the claims, the shadowing check. A remote's stored `.vsix` may be copied into a local, so a vetted
  public version becomes the organization's; it has **No signature** there, as the registry's signature stays with the remote (Q-VSX-29).
- **Namespaces** (Q-VSX-27): Quader keeps none. `POST api/-/namespace/create` (`ovsx create-namespace`) answers `201` `{"success": "<p>/<r>
  keeps no namespaces; <ns> needs none."}` to a caller who may deploy, so a script written for Open VSX runs on; ovsx prints "Created
  namespace <ns>" for any success [V-doc]. Who may publish new names under a namespace is a claim of `<ns>.*` with a reservation of its
  owners (R-REPO-023), set by a holder of `manage` in the repository's details; the setup says so (R-VSX-034).

Acceptance criteria:

- Integration `vsxlocal` (`delete_test.go`): an unpublish of one version and of all, a restore, a copy refused by other bytes in the
  target, a move; (`publish_test.go`): `create-namespace`'s answer, the page's upload as the browser sends it. The upload dialog's web unit
  is R-VSX-034's.

### R-VSX-030 · What a local repository serves
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (2026-12-21, package VSX-11): [local.go](../../../internal/formats/vsx/local.go),
[localsearch.go](../../../internal/formats/vsx/localsearch.go), `localControl` of [control.go](../../../internal/formats/vsx/control.go);
unit `TestR_VSX_030_*`, kit `TestR_VSX_001_Conformance`, integration `vsxlocal` (`reads_test.go`).

Every read route of R-VSX-002 answers from the local's own rows (R-VSX-013), in the shapes of R-VSX-007 to R-VSX-010:

- the gallery's lookups, `latest`, the assets and `unpkg` from the stored `.vsix`; a version's date is its publish's; its documents are the members its manifest names (Q-VSX-87);
- **a search** (`SearchText`, `Category`, `Tag`, `api/-/search`) over the rows: the text against the ID, the display name, the
  description and the tags; the exact ID first, then IDs that begin with the text, then the rest by ID; the sorts by date and by name, and
  `rating` and `downloadCount` as `relevance`, since Quader counts neither (Q-VSX-22); the hits, their number and their pages are those the
  caller may read (Q-VSX-88);
- a foreign UUID (R-VSX-009) is resolved by no upstream and left out; a virtual over the local and a remote resolves it (R-VSX-031);
- `api/-/public-key/{id}` is `404`: a local holds no key (Q-VSX-29);
- no release age: it is a setting of a remote (R-VSX-022);
- the control manifest lists the local's extensions whose every version carries an open malicious finding (R-VSX-023).

Acceptance criteria:

- Integration `vsxlocal` (`reads_test.go`): the install and the pinned query as code-server sends them, a search, Theia's query and
  `ovsx get` against the local, a foreign UUID left out, the control manifest after a finding of the test's database.

## The virtual class

### R-VSX-031 · A virtual repository is one gallery over its members
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (2026-12-21, package VSX-12): `virtualAdapter` of [virtual.go](../../../internal/formats/vsx/virtual.go), what every
class's answers read of [listing.go](../../../internal/formats/vsx/listing.go), the search and the UUIDs of
[virtualsearch.go](../../../internal/formats/vsx/virtualsearch.go); unit `TestR_VSX_031_*`, `TestR_VSX_009_AVirtualResolvesAUUIDThroughItsMembers`,
kit `TestR_VSX_001_Conformance` (check 5), integration `vsxvirtual` (`merge_test.go`).

An editor reads one gallery URL [V-doc]; a virtual repository over a local and a remote of Open VSX gives it the organization's
extensions and the public ones at that URL. Its members are vsx repositories of every class, a nested virtual's included (R-REPO-017,
R-REPO-018). After R-REPO-019 steps 1 to 5 (the gate, the patterns, **claims and pin rules first**, the members the caller reads, their
order), per extension (Q-VSX-30):

| Answer | From |
|---|---|
| The versions: the gallery's lookups and `latest`, the REST documents, `api/v2/-/query` | the union over the members of each version and target platform, each from the first member in tier and position that holds it (R-REPO-019 step 6, R-REPO-020); "the newest" over the union |
| The extension's facts: display name, description, categories, tags, icon, links, the verified mark | the member whose version is the newest of the union, as Open VSX keeps them per version [V-doc] |
| A `.vsix` | the tier walk of R-REPO-019, which ends at the member whose version the answer listed, with `Quader-Resolved-From` |
| A version's documents, its `.sha256` and `.sigzip`, a web resource | the member whose version the answer listed, as that member answers it, with `Quader-Resolved-From` (Q-VSX-94) |
| A key of `api/-/public-key/<id>` | the first remote member that has it |
| A foreign UUID (R-VSX-009) | the first remote member that resolves it |

- **A remote member's part** is what the remote itself would list: its document and its pages of versions through its own engine, then its
  rows, without what its rules and its release age hold back (Q-VSX-93). For a caller who may not fill the member, and where it cannot be
  read, the part is the versions it stores.
- **Where the merge does not list a version**: the refusal of the first member whose rules hold it back, `502` where a member could not be
  asked, else `404` (Q-VSX-95).
- **The gallery's query** asks the merged document of each extension it names (`Resolver.Metadata` per extension [V]), at most the 100
  criteria of Q-VSX-9; each is kept in the merged-metadata cache and dropped by a local member's publish (R-REPO-020's `rev_seq` check).
- **A search** (Q-VSX-31): the local members' hits from their rows (R-VSX-030) first, whatever their match, then the remote members' through
  their upstreams, without a hit that a claim or a pin rule keeps away from the member that found it (`searchguard.KeepsPackage` [V], the
  exact ID, [Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)); each ID
  once, from the member the virtual would serve it from. A page is the window of that list: the remote members are asked from the offset
  past the local members' hits; a remote hit left out leaves its page shorter; `TotalCount` is the sum of the members' counts, less the hits
  left out of a window that reaches the end of the list ([Q-VSX-2800](#q-vsx-2800--a-window-that-reaches-the-end-counts-the-hits-it-lists)):
  while more hits follow the page it counts those left out too. An extension two remote members find is one hit of a page, may come again on
  a later page, and is counted twice there. A text or category with a word that a claim, a pin rule or a delivery rule keeps away from a
  remote member is not sent to its upstream (Q-VSX-1690), and a member the caller may not fill is not searched (Q-VSX-96).
- A remote member that cannot be read is left out and the merge is partial (R-REPO-020): `Cache-Status: quader; detail=partial`; a merge
  that lists no version is `502`, not `404`.
- The gallery IDs are the same in every member and in the virtual (Q-VSX-11): an editor moved from a remote's URL to the virtual's keeps
  its extensions' IDs and their updates.

Acceptance criteria:

- Unit (`vsx`, `virtual_test.go`): the merge over parts in any order, the newest's facts, a member the caller may not fill, a member that
  cannot be read; kit check 5.
- Integration `vsxvirtual` (`merge_test.go`), a local and a remote of the stub: a name of the local served from it and never asked of the
  stub (its claim); a name of the stub served from the stub; a pinned version; a search with a hit of each; a foreign UUID resolved
  through the remote member; a remote member that fails.

### R-VSX-032 · A publish through the virtual goes to its deploy target
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package VSX-12): `writeTarget` of [virtual.go](../../../internal/formats/vsx/virtual.go), `handlePublish` and
`handleSizeLimit` of [publish.go](../../../internal/formats/vsx/publish.go), the sentence of `405` in
[errors.go](../../../internal/formats/vsx/errors.go); integration `vsxvirtual` (`publish_test.go`).

- `api/-/publish`, `api/<ns>/<ext>/delete` and `api/-/namespace/create` through the virtual act on its deploy target (R-REPO-021)
  and need the action there (R-AUTHZ-009); `api/-/size-limit` answers for the target (Q-VSX-98), `api/version` is the constant of every repository (Q-VSX-110). The `Location` and the document of a publish's answer are the virtual's own addresses, so ovsx stays at the URL it was given. A
  virtual without a deploy target answers the three writes `405` `no_deploy_target` with `Allow: GET, HEAD` and "<p>/<r> has no deploy
  target; publish to a local repository.", which ovsx prints; its `api/-/size-limit` answers the same `405`.
- **The shadowing check** of a name's first publish (R-REPO-048) asks each remote member the virtual would ask for the name for the
  format's package document `api/<ns>/<ext>` (`PackageDocumentPath`), which Open VSX answers `404` for an extension it does not hold
  [V-doc]. A name that open-vsx.org serves, such as a fork published under the public extension's own ID, needs `manage` or
  `content:bypass`; anyone else gets `403` `shadows_remote_package` with the platform's sentence. Once published, the name is claimed and
  the remote is not asked for it again (R-REPO-023).

Acceptance criteria:

- Integration `vsxvirtual` (`publish_test.go`): ovsx's requests through the virtual land in the target and the version is listed by the
  virtual at once; without a target `405` and its sentence; a first publish of a name the stub serves refused for `deploy` and taken for
  `manage`.

### R-VSX-033 · Curation across the members, and what the editors see
Priority: **P2** · Covers: PKG-AI-021

Status: **Built** (2026-12-21, package VSX-12): `readRemotePart` of [virtual.go](../../../internal/formats/vsx/virtual.go), `virtualControl` of
[virtualcontrol.go](../../../internal/formats/vsx/virtualcontrol.go); unit `TestR_VSX_033_*`, integration `vsxvirtual` (`rules_test.go`).

- **Delivery rules** are the remote members' (R-CUR-003): each member's rules decide its part of the merge and its assets; a refusal is
  "not found" of that member and the walk goes on; where nothing serves the request, the first member's refusal is the answer (R-REPO-019
  step 7). A virtual has no rules of its own.
- **The minimum release age** (Q-VSX-33, after the owner's choice of Q-VSX-19): each remote member applies its own `minimumReleaseAge` to
  the versions it contributes, by its upstream's `timestamp` (R-VSX-022). A version a member holds back is one that member does not hold,
  so another member that holds it may serve it. A local member's versions are never held back. The virtual has no setting of its own: its
  answers and its pages show what the members let through.
- **The control manifest** of the virtual (Q-VSX-32) lists what the virtual serves nothing of: an extension when every remote member the
  virtual would ask for it blocks it by a rule, no local member holds it and no claim or pin rule keeps it away from those members; a
  publisher `<ns>` when every such remote member blocks `<ns>.*`, no local member holds an extension of `<ns>` and no claim or pin rule of
  `<ns>.*` keeps its names away from them (Q-VSX-97); and an extension whose every version the virtual lists carries an open malicious
  finding. A local member counts whether or not the caller reads it. An editor would otherwise remove the organization's own extension.
  That a blocked name is not listed can tell that some member holds it, which R-AUTHZ-009 rule 4 accepts for every format. A publisher blocked in a remote member whose namespace a local
  member also uses is not listed (H-4447).
- **A readme** is read by the wiki level of the member the version comes from (R-AUTHZ-034), whatever the virtual's own: a reader without
  that member's wiki gets the version without one.
- **What the editors see**: the gallery of R-VSX-007 to R-VSX-010 with the organization's extensions beside the public ones, through the
  setup of R-VSX-024 with the virtual's URL. An editor without a credential reads the virtual only when it and every member are `public`
  (R-REPO-019 step 1, R-VSX-006), so the organization's extensions are then readable by whoever reaches the endpoint; the setup says so
  (R-VSX-034). A version's signature is its member's: the upstream's from a remote, **No signature** from a local (Q-VSX-29).

Acceptance criteria:

- Unit (`vsx`, `control_test.go`): the virtual's manifest over members, rules and claims: a publisher blocked in the remote and used by
  the local, an extension blocked in both of two remotes and in one of them.
- Integration `vsxvirtual` (`rules_test.go`): a version of the stub one day old not listed with the remote member's 7, a local version
  published a second ago listed; an extension blocked in the remote refused through the virtual; the manifest after a block.

## Security

### R-VSX-019 · Advisories from OSV's `VSCode` ecosystem
Priority: **P2** · Covers: PKG-AI-021

Status: **Built** (VSX-6: the adapter of [vulnerability.go](../../../internal/formats/vsx/vulnerability.go), `VSCode` in
`vulnerabilityEcosystems()` of [vulnerabilities.go](../../../internal/config/vulnerabilities.go) and `open-vsx.org` in its
`public_upstreams`; unit `TestR_VSX_019_RealVSCodeRecordsMatchBothSpellingsByTheFoldedID` against four records of OSV's in
[testdata/osv](../../../internal/formats/vsx/testdata/osv), integration `vsxremote` (`advisory_test.go`)).

- OSV publishes the ecosystem `VSCode` [V-live]: `VSCode/all.zip` was 22,596 bytes with 21 records on 2026-12-20, every one an OpenSSF
  malicious-packages record (`MAL-`), named `<ns>.<ext>` with the versions it affects; a record of an extension on open-vsx.org carries the
  ecosystem `VSCode:https://open-vsx.org`, the others plain `VSCode`, read as the Marketplace's [I].
- The format's adapter imports `VSCode` (R-VULN-003) and matches both spellings to a version of every repository, the folded `<id>` and
  `<v>`, the ID read by Open VSX's rule whatever case the record writes it in (Q-VSX-17, Q-VSX-65); an entry of another qualifier is left
  out. A remote of open-vsx.org is matched by default, a remote of another upstream once its `matchPublicAdvisories` is `always`
  (R-VULN-010). The records of 2026 name established
  publishers' extensions as well as clones: `aquasecurityofficial.trivy-vulnerability-scanner` 1.8.12 and 1.8.13, `checkmarx.ast-results`
  and `checkmarx.cx-dev-assist` on open-vsx.org (MAL-2026-2230 to MAL-2026-2232, 26 March 2026), `nrwl.angular-console` 18.95.0
  (MAL-2026-5161 and MAL-2026-5162, 1 June 2026) [V-live].
- A local repository's versions match both spellings (Q-VSX-34): a public extension published again under its own ID is checked as a
  remote's would be. A virtual's version carries the findings of the member that serves it.
- A malicious finding blocks the version's download while the repository's `blockMalicious` holds (the default, R-VULN-015); the version
  stays listed, and an editor's install of a blocked newest version fails rather than taking the one before
  ([H-311](../vulnerability-scanning.md#h-311--a-block-refuses-the-download-not-the-resolution-or-an-earlier-install)).
- No runtime: an extension declares the editor's engine, which is no runtime of R-VULN-056.

Acceptance criteria:

- Unit (`vsx`, `vulnerability_test.go`): the two spellings, the fold, the version match; integration `vsxremote` (`advisory_test.go`): a
  version named by a record of the test's database refused `403`.

### R-VSX-020 · The malware gate
Priority: **P2** · Covers: PKG-AI-021

Status: **Built** (VSX-6: the gate of the platform at the `.vsix`, the gallery's asset and a web resource, the answers of
`WriteError` in [errors.go](../../../internal/formats/vsx/errors.go); kit check 17, integration `vsxremote` (`malware_test.go`)).

- Every `.vsix` passes the gate before its first delivery (R-MAL-013): the scanner hands the `.vsix` to `clamd` whole, which reads the zip's
  members itself (R-MAL-007). A web resource is a member of the stored `.vsix` and passes the `.vsix`'s gate. The answers are R-MAL-016's
  row (R-VSX-011).
- What the gate finds is known malware by signature; the loaders of the campaigns of 2025 and 2026 (obfuscated JavaScript, invisible
  Unicode, a second stage fetched at run time) are found by advisories after the fact and held back by the release age before (H-4444).

Acceptance criteria:

- Kit check 17; integration `vsxremote` (`malware_test.go`): a `.vsix` with the stand-in of the EICAR string (`clamdtest.Malware`, as no file
  of the tree may hold EICAR itself, R-MAL-031) in one deflated member refused once scanned.

### R-VSX-021 · Blocking by publisher and by name; packs and dependencies
Priority: **P2** · Covers: PKG-AI-021

Status: **Built** (VSX-3 to VSX-5: the delivery rules in every answer and at every asset, `Undelivered` and `DocumentView` in
[gallery.go](../../../internal/formats/vsx/gallery.go), [restquery.go](../../../internal/formats/vsx/restquery.go),
[restapi.go](../../../internal/formats/vsx/restapi.go) and [assets.go](../../../internal/formats/vsx/assets.go), kit check 23; VSX-7:
each member of a pack and each dependency decided on its own request (Q-VSX-63), integration `vsxremote` (`rules_test.go`); VSX-9: the
version page's members with their decisions and "Block this publisher" and "Block this extension" (Q-VSX-77), web unit
`vsx-facts.spec.ts`, render `package-version-vsx-details`).

- **The delivery rules** of R-CUR-001 decide every extension and version, with the folded `<id>` as the package name: a `section` rule of
  `<ns>.*` blocks or allows a publisher, a `package` rule an extension, a `version` rule a version; the mode `onlyAllowed` makes the gallery
  an allow list. The screens offer "Block this publisher" and "Block this extension" on the extension's page (R-VSX-025).
- **Packs and dependencies**: an editor installs an extension's `extensionPack` members and `extensionDependencies` by asking the gallery
  for each [V-doc]; each request is decided on its own, so a blocked member is not delivered while the pack is, and the pack's answer names
  its members as the upstream wrote them (Q-VSX-63). The version page lists both
  with each member's decision, and a pack or a dependency that is not delivered is marked there (H-4437). The campaign of March 2026 that
  delivered its payload through such members (Socket, below) is why the list is on the page.

Acceptance criteria:

- Integration `vsxremote` (`rules_test.go`): a blocked publisher's extension left out of the query and refused at its asset, a pack whose
  member is blocked.

### R-VSX-022 · A minimum release age
Priority: **P2** · Covers: PKG-AI-021

Status: **Built** (VSX-3: the setting with its default, [settings.schema.json](../../../internal/formats/vsx/settings.schema.json);
VSX-7: `releaseAge`, `heldBack` and `objectHeldBack` of [releaseage.go](../../../internal/formats/vsx/releaseage.go), `versionFilter` of
[filter.go](../../../internal/formats/vsx/filter.go) in every answer that lists versions, the check before a fill of the `.vsix` and of
a version's document, the column `seen_at` (Q-VSX-61); unit `TestR_VSX_022_*`, integration `vsxremote` (`rules_test.go`)). The owner's
decision of 2026-12-20, Q-VSX-19. 2026-12-26, package GAP-35: the exceptions, `releaseAges` of `releaseage.go`.

- The format setting `minimumReleaseAge` of a remote, in days, **7** in the field when a repository is created (Q-VSX-19), 0 to 365, in the
  details of the repository, not in its creation flow: a version whose upstream `timestamp` is younger is not listed, not filled and
  answers `404` at its asset, as a version the upstream does not hold. A version already stored stays served at its files and is listed
  once it is old enough (Q-VSX-61). The age is the upstream's word (H-4579).
- The format setting `minimumReleaseAgeExceptions` of a remote names extensions the age does not hold back, each `<ns>.<name>` compared
  folded, at most 256, none by default (Q-VSX-9662): their versions are listed, filled and mirrored at once. The delivery rules, the
  signature, the advisories and the malware gate decide them as before.
- It is a setting of the remote alone: a local repository has none, as its versions are the organization's own, and a virtual repository
  has none of its own; each remote member holds back what it contributes by its own setting (R-VSX-033, Q-VSX-33).
- It holds back the newest version of an extension an editor would update to: VS Code family editors update extensions automatically by
  default, so a compromised release reaches every editor on the next update check; the takeovers of 2026 shipped as updates of
  established extensions (R-VSX-019). The value 7 is a judgement, not a measurement, which the owner took on 2026-12-20 (Q-VSX-19).
- A version whose document carries no `timestamp` counts, for the release age alone, as published when the remote first wrote its row
  (`seen_at`, Q-VSX-61); the page shows no date for it (R-VSX-013).

Acceptance criteria:

- Unit (`vsx`, `releaseage_test.go`): the bound at a fixed clock, an extension of the exceptions; integration `vsxremote` (`rules_test.go`): a version of the stub one day
  old left out with the setting 7 and listed with 0.

### R-VSX-023 · The control manifest
Priority: **P2** · Covers: PKG-AI-021

Status: **Built in part** (VSX-7: `handleControl` and `manifestOf` of [control.go](../../../internal/formats/vsx/control.go), the
rule set's listing `BlockedNames` of [rules.go](../../../internal/remotecuration/rules/rules.go) (Q-ARCH-1464), the entries of Q-VSX-60
and the answer's period of Q-VSX-62; unit `TestR_VSX_023_*` and `TestR_CUR_001_TheSetListsTheRulesThatBlockANameWhole`, kit
`TestR_VSX_001_Conformance` with a content case of the route, integration `vsxremote` (`rules_test.go`); VSX-11: a local's manifest, integration `vsxlocal`
(`reads_test.go`). Not built: a remote's extensions of an open malicious finding).

- `GET <repo>/vscode/control` answers the control manifest VS Code's code reads [V-doc]: `{"malicious": [...], "learnMoreLinks": {...},
  "deprecated": {}, "search": []}`. `malicious` lists each extension a `block` rule of kind `package` names while no `version` rule's
  `allow` delivers a version of it, each publisher a `block` rule `<ns>.*` names while no rule's `allow` names an extension below `<ns>.`
  (Q-VSX-60, H-4577), and each extension whose every listed version carries an open malicious finding; `learnMoreLinks` links each entry to
  the repository's Upstream tab in Quader, filtered to it. A version-level block is not listed: the manifest names extensions and
  publishers only, and an editor removes what it lists (Q-VSX-20). `deprecated` and `search` stay empty (Q-VSX-62).
- The setup of VSCodium and code-server sets the control URL (R-VSX-024): an editor then refuses the install of a listed extension and removes
  an installed one [V-doc]. code-server reads it without its token, so only where the repository is readable without a credential (H-4626). Kiro, Devin Desktop and Theia read no control URL Quader's setup can set (H-4436).
- Computed per request from the rules of the replica's snapshot, `Cache-Control: private, max-age=300` (Q-VSX-62); the anonymous subject
  reads it wherever it reads the repository.
- A local repository has no delivery rules (R-CUR-001): its manifest lists only its extensions whose every version carries an open
  malicious finding (R-VSX-030), each linked to its page in Quader. A virtual repository's manifest is R-VSX-033's.

Acceptance criteria:

- Unit (`vsx`, `control_test.go`): the manifest of three rules and a finding; integration `vsxremote`: the manifest after a block.

## Clients and screens

### R-VSX-024 · The setup
Priority: **P2** · Covers: PKG-AI-018

Status: **Built** (2026-12-21, package VSX-9): [setup.go](../../../internal/formats/vsx/setup.go),
[guide](../../../internal/formats/vsx/guide), the level line of [client-setup.html](../../../web/src/app/features/setup/client-setup.html)
(Q-VSX-71); unit `TestR_VSX_024_EverySnippetWithAPublicAndAPrivateRepository`, `TestR_VSX_024_TheInstallTakesAVersion`, renders
`setup-vsx-remote` and `setup-vsx-private`. The level line stands on the tab of each editor that sends no credential, not over every
tab: code-server sends one.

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
- A local and a virtual repository add the publish (R-VSX-034); a virtual's setup is the one to give the editors.

Acceptance criteria:

- Unit (`vsx`, `setup_test.go`): every snippet with a public and a private repository; renders `setup-vsx-*`.

### R-VSX-025 · The screens
Priority: **P2** · Covers: PKG-AI-018

Status: **Built in part** (2026-12-21, package VSX-9): the view of [view.go](../../../internal/formats/vsx/view.go) with the readme and
the icon read out of the stored `.vsix` (Q-VSX-72, its directory kept, Q-VSX-16920), the block of
[vsx-extension.ts](../../../web/src/app/views/packages/vsx-extension.ts) with each platform's signature (Q-VSX-78), the members'
decisions and the acts of [vsx-block-act.ts](../../../web/src/app/features/packages/vsx-block-act.ts) (Q-VSX-77), the deprecation's
banner (Q-VSX-74), the title by the format's singular (Q-UI-2513 of [api-and-ui.md](../api-and-ui.md)); unit
`TestR_VSX_025_ReadsTheAssetsTheManifestNames`, kit check 11, web unit `vsx-facts.spec.ts`, renders `package-vsx*`,
`package-version-vsx*`, `new-vsx-remote`; VSX-11: the repository's wiki level decides who reads the readme, on the page and in the
gallery (Q-VSX-73); PRE-MARK: **Pre-release** of Open VSX's flag in the lists, their filter, the latest version and the version's page
alike, by the stored flag (Q-VSX-114), integration `vsxremote`.

- **New VS Code extension repository** (R-UI-067): the remote's plain path is the key, **Upstream URL** with `https://open-vsx.org/` in the
  field and **Open VSX** as the one-click choice, **Authentication** at None, **Test connection** with its stages (R-VSX-017). The release age
  (R-VSX-022), the mirror, periods and delivery rules stay in the details. The local and the virtual class: R-VSX-034.
- **An extension's page**: display name and icon, the namespace with Open VSX's verified mark labelled as the upstream's claim, description,
  licence, repository link, categories, **Versions** named by version and date with **Pre-release** marked, **Platforms** per version,
  **Extension pack** and **Dependencies** with each one's decision (R-VSX-021), **Signature** (R-VSX-015), **Install** (the setup's line of
  the chosen editor), the readme rendered by the markup renderer. The `.vsix`'s SHA-256, the extension's UUID and the key's ID stand in the
  details with a copy action (R-UI-283).
- Rendered before landing in both schemes, wide and narrow, with an extension of twelve versions, four platforms, a pre-release, a pack of
  three of which one is blocked, an unsigned version and a deprecated extension (hard rule 11).

Acceptance criteria:

- Renders `vsx-*` and `setup-vsx-*`; the manual's setup shot.

### R-VSX-034 · The screens and the setup of a local and a virtual repository
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-21, package VSX-13): the snippet `ovsx.publish` of [setup.go](../../../internal/formats/vsx/setup.go), the level
line, the address and the claim's line of [client-setup.html](../../../web/src/app/features/setup/client-setup.html) (Q-VSX-101),
[vsx-upload-dialog.ts](../../../web/src/app/features/repositories/content/vsx-upload-dialog.ts), the refusals of
[problem-messages-vsx.ts](../../../web/src/app/core/http/problem-messages-vsx.ts) (Q-VSX-104), the uploader and the member of
[vsx-extension.ts](../../../web/src/app/views/packages/vsx-extension.ts) (Q-VSX-102, Q-VSX-103); unit
`TestR_VSX_034_ALocalAndAVirtualArePublishedToWithOvsx`, web unit `vsx-upload-dialog.spec.ts`, `vsx-api.spec.ts`, `client-setup.spec.ts`,
`vsx-facts.spec.ts`, renders below. The publish of a pipeline by trusted publishing (2026-12-21, package VSX-TRUST): the snippets
`ovsx.github-actions.publish` and `ovsx.gitlab-ci.publish` and their folds (Q-VSX-108); unit `TestR_VSX_034_APipelinePublishesWithoutAToken`,
web unit `client-setup.spec.ts`, render `setup-vsx-local`.

- **New VS Code extension repository** offers local, remote and virtual (R-UI-067). The local's plain path is the key; the virtual's the
  key, **Members** and **Deployment target**. Claims, pin rules and reservations stay in the details.
- **Upload extension** on a local and on a virtual with a deploy target (R-VSX-029), with the setup's `ovsx publish` line under it. The
  dialog takes one `.vsix`, says which version it published with a link to it, and says a refusal in words that name what to do.
- **The setup** of a local and a virtual gains the step **Publish** on ovsx's tab (Q-VSX-101): `export OVSX_PAT="${QUADER_TOKEN}"`, then
  `npx ovsx@1.5.0 publish <file>.vsix --registryUrl <repo>`, with `--skip-duplicate` named for a pipeline that may publish a version again;
  no token's value and no `--pat` on a command line, which a process list shows. A virtual without a deploy target has no publish. The
  editors' tabs of R-VSX-024 stand with the repository's URL; the virtual's setup says it is the address to give the editors, and its level
  line names the members as well: "This editor sends no credential: this repository and every member must be Public" (R-VSX-033). One line in
  the details: "To keep your publisher name from public extensions, claim `<publisher>.*` in the settings of" the local repository a publish
  goes to, linking its section **Names** (R-REPO-023).
- **A pipeline's publish without a token** stands under the token's, each in a closed fold (Q-VSX-108): **In GitHub Actions, no token**, a
  job with `permissions: id-token: write` and `OVSX_OIDC_AUDIENCE: <server.base_url>` that runs `npx ovsx@1.5.0 publish <file>.vsix
  --registryUrl <repo> --trusted-publishing`; **In GitLab CI, no token**, a job whose `id_tokens` sets `OVSX_ID_TOKEN` with `aud:
  <server.base_url>` and runs the same command on a protected tag. Each says in one sentence that an administrator maps the job to the
  extension first (R-VSX-027). Neither stands where `ci.exchange.enabled` is off or on a Bastion's setup.
- **An extension's page** of a local shows **No signature** (Q-VSX-102) and, to an internal caller, who uploaded each version (Q-VSX-29);
  any other reads "Uploaded" ([Q-SIG-2240](../signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)); of a virtual, each
  version's member where the caller may read it (R-REPO-019, Q-VSX-103).
- Rendered before landing as R-VSX-025 says, with the three creation flows, a local extension of three versions, the upload dialog with a
  refusal, and a virtual's extension with versions from a local and a remote member.

Acceptance criteria:

- Unit (`vsx`, `setup_test.go`): the ovsx tab and the virtual's guide; web unit: the level line, the upload dialog, the version page's two
  facts; renders `new-vsx-local`, `new-vsx-virtual`, `repository-vsx-upload`, `repository-vsx-virtual`, `setup-vsx-local`,
  `setup-vsx-virtual`, `package-vsx-own`, `package-version-vsx-own`.

## Tests

### R-VSX-026 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built** for the e2e set (VSX-10: the client image [test/e2e/vsxclients](../../../test/e2e/vsxclients/Dockerfile), the stub's
e2e process `NewE2E` of [e2e.go](../../../test/vsxstub/e2e.go) and [cmd/vsxstub](../../../test/vsxstub/cmd/vsxstub/main.go),
`TestR_VSX_026_VSXClients` and `TestR_VSX_026_VSXCases` of [vsx_test.go](../../../test/e2e/vsx_test.go), the job `e2e (vsx)` and the
nightly's `format-vsx`; Q-VSX-79 to Q-VSX-81). The unit, kit and integration rows are each package's own cases (VSX-1 to VSX-9 the unit
cases, the kit and `vsxremote`, VSX-11 `vsxlocal`, VSX-12 `vsxvirtual`).

By the owner's rule "Tests stay runnable" ([CLAUDE.md](../../../CLAUDE.md)), each behaviour once, at the cheapest tier that shows it:

| Tier | Cases | Data | Seconds [I] |
|---|---|---|---|
| Unit and kit | IDs, versions, platforms, the query's parser and renderer, the `.vsix` and `.sigzip` readers, the Ed25519 check, the hints, the snippets, the control manifest, the release age; the kit's checks | `.vsix` files of under 2 KB and keys generated in the test | about 4 |
| Integration `vsxremote` | R-VSX-002, R-VSX-006 to R-VSX-023 | the counting stub `test/vsxstub`: three extensions of one or two versions, one for two platforms, signed with a key the stub generates | about 8 |
| Integration `vsxlocal` | R-VSX-027 to R-VSX-030, with ovsx's and code-server's requests as logged; ovsx's trusted publishing with the issuer double (`trusted_test.go`) | `.vsix` files of under 2 KB built in the test; four ID tokens of a few hundred bytes | about 6 |
| Integration `vsxvirtual` | R-VSX-031 to R-VSX-033 | a local and two remotes of the stub, at most six extensions a case | about 9 |
| e2e `e2e (vsx)` | two cases (Q-VSX-24) | the client image with code-server 4.151.0, 712 MB (Q-VSX-79); the stub as upstream, three `.vsix` of under 2 KB | go test 16.5 s [V]; the step 87 s [V]; the leg about 9 runner-minutes [I] |

- **The e2e cases**, in the client pod with the stack's CA: (1) a `private` remote of the stub and `EXTENSIONS_GALLERY` with the token:
  `code-server --install-extension acme.hello` takes the newest version, `acme.hello@0.9.0` the pinned one, a blocked publisher's extension
  fails; (2) the same remote at `public`, without the token: the install succeeds, and at `private` again it fails as "not found".
- The set is `vsx`; it runs on a push only when the format's own files or its pins change (the word rule of `.github/scripts/e2e-legs.sh`;
  the scheme `openvsx` stays shared code, Q-VSX-81), and in the nightly as `format-vsx` in lane 2.
- code-server's CLI asks no host but the gallery's [V-run: every name its Node looked up during an install, 2026-12-21], so the pod needs
  no `hostAliases`; it reads the control manifest without its `Bearer` (H-4626), which the case asserts of no other request.
- **No e2e case for the local and the virtual class**: the gallery a virtual answers has the shape a remote's has, which the e2e cases
  show with code-server; the publish is ovsx's requests as logged, proven in `vsxlocal` and `vsxvirtual`; ovsx is not in the client image.
  The leg gains no second and no image.
- **Not a test**: VSCodium's, Kiro's and ovsx's requests were logged on 2026-12-20 [V-run] and are proven in the integration tier with the
  requests as they send them.

## Changes to other pages

Made in this change: the preset's row in R-REPO-062's table ([repositories-and-proxy.md](../repositories-and-proxy.md)); R-SIG-002's row
([signatures.md](../signatures.md)); `VSCode` in R-VULN-003's list of ecosystems ([vulnerability-scanning.md](../vulnerability-scanning.md));
the page's rows in [spec/README.md](../README.md); with the local class, R-SIG-044's row of the receipt attestation
([signatures.md](../signatures.md)). Made by VSX-3: R-ARCH-003's tree, R-ARCH-005's route row, R-API-079's row, R-AUTH-033's rows for
code-server and the editors without a credential, R-STOR-071's row (no editor checks a digest of a `.vsix` it downloads [I]), and, ahead
of the plan, the scheme `openvsx-ed25519` in R-SIG-001's list (Q-VSX-45), R-REPO-065's probe row, R-REPO-066's preset repository,
R-REPO-079's row, R-OPS-049's row, the guide `vsx` of R-CUR-029 (Q-ARCH-1443). Made by VSX-7: R-STOR-071's row without
`vsx.gallery.unpkg` (Q-VSX-64), the rule set's listing in R-ARCH-008's text (Q-ARCH-1464). Made by VSX-6: R-MAL-016's row, R-SIG-003's
list and R-SIG-006's row of the scheme, R-VULN-003's list of ecosystems imported and R-VULN-038's list of formats without a runtime. Made
by VSX-8: R-CUR-023's row, Q-CUR-166's hint `vsxSearch`, R-REPO-065's probe and stage rows, R-REPO-066's count, R-OPS-049's mirror
cell. Made by VSX-9: Q-UI-2513 of [api-and-ui.md](../api-and-ui.md), the singular of a plural format name before a noun. Made by VSX-11:
R-AUTH-033's row for `ovsx publish`, R-AUTHZ-034's row of the readme. Made by VSX-12: R-AUTHZ-034's row for a virtual. Made by
VSX-TRUST: R-CI-007's binding to a repository (Q-CI-149) of [ci-federation.md](../ci-federation.md), R-AUTH-001's exchange routes
([identity-and-authentication.md](../identity-and-authentication.md)), R-EP-005's family `ci_exchange` ([endpoints.md](../endpoints.md)),
Q-HA-72's routes ([ha-and-helm.md](../ha-and-helm.md)), R-ARCH-008's `Host.TrustedPublishing` and `SetupData.CIAudience` (Q-ARCH-1502),
R-API-030's `.CIAudience` ([api-and-ui.md](../api-and-ui.md)), R-NPM-022's port ([npm.md](npm.md)).
Made by PRE-MARK: Q-ARCH-1507 of [architecture.md](../architecture.md) with R-ARCH-008's checks 11, 22 and 28, R-API-029 and
Q-API-433 of [api-and-ui.md](../api-and-ui.md), R-CUR-007 and R-CUR-010 of [remote-curation.md](../remote-curation.md).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| — | — | VS Code through the policy `ExtensionGalleryServiceUrl` for organizations whose accounts VS Code admits (R-VSX-005). |
| PKG-AI-020 | P2 | JetBrains plugins: a format of its own, not planned here. |

## Security notes

- **An extension runs with the developer's rights**, unsandboxed, from the moment the editor activates it: it reads the workspace, the
  credentials of the user's tools and the network. Quader's part is to decide what reaches the editor: the delivery rules by publisher and
  name (R-VSX-021), the release age (R-VSX-022), the malware gate (R-VSX-020), the malicious records (R-VSX-019), the identity and signature
  checks of every `.vsix` (R-VSX-014, R-VSX-015) against the keys the remote was given (Q-VSX-9660), and the control manifest that has editors remove what Quader blocks (R-VSX-023).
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
- **A `.vsix` is untrusted input**: read through the bounded zip, JSON and XML readers, never extracted (R-VSX-014), a published one as a
  filled one (R-VSX-028).
- **An organization's own IDs and a public registry** (dependency confusion): anyone may publish `acme.internal-tool` to open-vsx.org,
  where unclaimed namespaces were taken before (the 77 counterfeit extensions above). In a virtual repository the local's first publish
  of a name claims it, so the remote is never asked for it again (R-REPO-023); a claim of `<ns>.*` keeps a whole namespace away from the
  remote before its first publish, and a first publish of a name the remote already serves needs `manage` (R-REPO-048, R-VSX-032). Who may
  publish under a namespace is the claim's reservation; Quader keeps no namespaces of its own (Q-VSX-27).
- **A pipeline publishes without a stored secret** by trusted publishing (R-VSX-027): the job's ID token, validated by the CI exchange,
  becomes a token for one extension in one repository that lives minutes; a job that matches no mapping, or a mapping that does not grant
  `deploy` of the extension there, gets the same `403` below every repository key. What the mapping trusts is the CI system's claims
  ([ci-federation.md](../ci-federation.md)); a mapping that matches too many jobs lets each of them publish the extension.
- **A gallery without a credential shows the organization's extensions too**: an editor that sends none reads a virtual only when every
  member is `public` (R-VSX-033), so the local's extensions are readable by whoever reaches the endpoint; the endpoint and its exposure
  decide who that is (R-VSX-006).

## Decisions

Each question below was decided by the development agent from the listed options, but Q-VSX-2 and Q-VSX-19, which are the owner's; the
choices stand until the owner objects.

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

### Q-VSX-2 · The classes remote, local and virtual, local and virtual after the remote

Status: **Decided by the owner** on 2026-12-20, in two answers: first "CRAN, Editor-Erweiterungen und Hex so einplanen", taking the
recommendation of the remote alone with Open VSX as the upstream; then, asked whether local and virtual repositories should follow the
remote, "Ja, lokal und virtuell nach VSX-10 einplanen".

Context: an editor reads one gallery URL [V-doc], so an organization's own extensions in a local repository reach an editor only through a
virtual repository over the local and the remote.

| Option | For | Against |
|---|---|---|
| (a) Remote only | The need named: control, caching and scanning of public extensions | No place for an organization's own extensions |
| (b) Remote, local and virtual, local and virtual planned after the remote's last package VSX-10 (chosen by the owner) | One gallery for public and own extensions; the remote's rows, renderers and checks serve all three | More work: VSX-11 to VSX-13 of the plan |

**Choice:** (b). **Applied in the spec:** R-VSX-001, R-VSX-002, R-VSX-027 to R-VSX-034.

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

**Choice:** (a). **Applied in the spec:** R-VSX-005, the Deferred table.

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

**Choice:** (a) 64 KiB and 10 filters; Q-VSX-36 raised the criteria, page and value bounds to 1,024, 1,024 and 511. **Applied in the spec:** R-VSX-007.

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
| (a) UUID version 5 of the folded ID; a foreign UUID resolved through the upstream once and kept (chosen) | Stable across repositories and installations without storage; an editor moved from Open VSX keeps its update checks | A UUID of the Marketplace is resolved by nobody |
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
| (a) Stored and shown with **No signature**; a key that cannot be read shown **Key unavailable** and checked again later (chosen) | Older versions stay installable; the page says what is true | An unsigned `.vsix` is checked by identity and digest alone |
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

**Choice:** (a), amended by Q-VSX-65: every repository matches both spellings. **Applied in the spec:** R-VSX-019.

### Q-VSX-18 · The error shape

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `{"error": <text>}`, the Bastion's `npm` shape (chosen) | Open VSX's own shape, which ovsx prints [V-doc]; an existing shape | The editors print none [V-run] |
| (b) Problem details | — | No client of this format reads them |

**Choice:** (a). **Applied in the spec:** R-VSX-011.

### Q-VSX-19 · A minimum release age of 7 days

Status: **Decided by the owner** on 2026-12-20: asked, since the platform's minimum release age is parked
([FULL.md](../../projektplan/FULL.md) G), to choose among the three options below, the owner answered "Option A".

Context: the editors update extensions automatically by default; the takeovers of 2026 shipped as updates (R-VSX-019); the reports read
(the security notes) describe removals within days of a campaign's discovery, and none says how long after publication [I].

| Option | For | Against |
|---|---|---|
| (a) A setting of the remote, 7 days in the field, in the details (chosen by the owner) | Holds back a compromised update until the registry or OSV has caught it; one number to change | A security fix of an extension waits 7 days unless the setting is lowered |
| (b) 0 in the field | Nothing held back | The protection is off unless an administrator knows to switch it on |
| (c) A condition of the delivery rules for every format | One mechanism | A platform change outside this format, parked by the owner |

**Choice:** (a). **Applied in the spec:** R-VSX-022, R-VSX-033 (Q-VSX-33: in a virtual, each remote member's own setting).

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

**Choice:** (a); since Q-VSX-109 the probe is the search, and the stage Registry asks `api/version`. **Applied in the spec:** R-VSX-017.

### Q-VSX-24 · code-server's CLI in the e2e set

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: one client image per format (CLAUDE.md, "A format adds a constant"); the gallery's protocol is VS Code's code in every editor of
the family [V-doc].

| Option | For | Against |
|---|---|---|
| (a) code-server 4.151.0 (chosen) | Runs headless; sends a Bearer, so both access paths are shown | Not a desktop editor |
| (b) VSCodium | The desktop editor | Electron's libraries in the image; no credential path |

**Choice:** (a). **Applied in the spec:** R-VSX-026.

### Q-VSX-25 · A local takes Open VSX's publish route and the page's upload, no deploy by path

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: ovsx 1.5.0 publishes through `api/version`, `api/-/size-limit` and `POST api/-/publish` [V-doc, V-run]; a `ScreenPublisher`
names a client's publish route for the page's upload [V]; a format without a `RawDeployer` takes nothing through `/files/` [V].

| Option | For | Against |
|---|---|---|
| (a) Open VSX's routes (`api/version`, `api/-/size-limit`, `api/-/publish`, `api/<ns>/<ext>/delete`), the page's upload through `api/-/publish`, no deploy by path (chosen) | ovsx and every pipeline written for Open VSX publish unchanged; one route and one set of checks for both ways in | A generic upload to `/files/` does not publish; `verify-pat` is not served, so ovsx's prompt for a token cannot check it (the setup sets `OVSX_PAT`) |
| (b) (a) and a deploy by path at the `.vsix`'s canonical path (`RawDeployer`) | A generic upload tool works | A second way in at a path no tool of the ecosystem knows |
| (c) The page's upload alone | Less to build | No pipeline can publish |

**Choice:** (a). **Applied in the spec:** R-VSX-001, R-VSX-027, R-VSX-029.

### Q-VSX-26 · A version once per platform; a retry succeeds; no tombstone

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Open VSX refuses every second publish of a version and keeps a removed version's number reserved [V-doc]; ovsx's
`--skip-duplicate` reads its sentence [V-doc]; no editor checks a digest of a `.vsix` it downloads (R-STOR-071's row [I]); pub keeps a
tombstone for 90 days because `pubspec.lock` names the SHA-256 (formats/pub.md Q-PUB-9).

| Option | For | Against |
|---|---|---|
| (a) The same bytes again a success, other bytes `409` with Open VSX's sentence, a version back with any bytes once purged from the trash (chosen) | A pipeline's retry and `--skip-duplicate` work; a version published by mistake can be replaced after its purge | Two machines may hold different bytes under one version where one was replaced |
| (b) Open VSX's rule: a number reserved for ever | No version ever changes its bytes | Contradicts the trash can's restore and purge; a mistaken number is lost for ever |
| (c) pub's tombstone of 90 days | Familiar on Quader | Protects a digest no editor checks |

**Choice:** (a). **Applied in the spec:** R-VSX-028.

### Q-VSX-27 · No namespaces; `create-namespace` answers a success

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: Open VSX refuses a publish to a namespace that was not created, with "Use the 'create-namespace' command" [V-doc]; Quader decides
who publishes a new name under a pattern by a claim's reservation (R-REPO-023) and who publishes a name by package ownership
(R-AUTHZ-018) [V].

| Option | For | Against |
|---|---|---|
| (a) No namespaces; `create-namespace` answers `201` without effect to a caller who may deploy; a claim of `<ns>.*` with a reservation decides who publishes under it (chosen) | A script written for Open VSX runs on; the platform's claims are the namespace's ownership, with no second mechanism | ovsx prints "Created namespace <ns>" though nothing was created |
| (b) `create-namespace` writes the claim `<ns>.*` | The client's command does the work | A client command that changes the repository's configuration needs `manage`; a pipeline's deploy token fails at it |
| (c) `404` | Says plainly there are none | A script that creates its namespace first fails |

**Choice:** (a). **Applied in the spec:** R-VSX-029.

### Q-VSX-28 · 256 MiB per `.vsix`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 256 MiB, answered by `api/version` and `api/-/size-limit` (chosen) | open-vsx.org's own bound [V-live]: what it takes, a local takes; ovsx refuses a larger file before sending it | Not adjustable |
| (b) A setting of the repository | Adjustable | A setting only an expert needs, for a bound the public registry holds too |
| (c) The platform's artifact bound, 10 GiB by default | No new number | A 10 GiB body before any check; ovsx's own check says nothing useful |

**Choice:** (a). **Applied in the spec:** R-VSX-027.

### Q-VSX-29 · No registry signature of Quader's on a local `.vsix`

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects. By the
owner's rule of 2026-11-19 (R-SIG-044) a registry signature that a client checks with one command comes back to the owner as a decision
of its own; `ovsx verify` is such a command, so the plan asks the owner (vsx-plan.md, question 4).

Context: Open VSX signs with pure Ed25519 over the whole `.vsix`, its key at `api/-/public-key` [V-doc]; Quader's signing identity is
ECDSA or RSA and refuses Ed25519 (R-SIG-045) [V]; no editor of R-VSX-004 checks a registry signature (H-4432); `ovsx verify` checks Open
VSX's form [V-doc].

| Option | For | Against |
|---|---|---|
| (a) None; the receipt attestation of stage 2 for every `.vsix`; the version shows **No signature** and its uploader, to internal callers since Q-SIG-2240 (chosen) | Nothing made that no editor reads; no key per repository | `ovsx verify` against Quader fails for a local version (H-4446), and a remote of this repository stores it **Not signed** |
| (b) A key per repository, Ed25519, in Open VSX's form | `ovsx verify` and a remote of another Quader check it | A key per repository with its rotation, a new scheme and the worker's signing, for one command and no editor |
| (c) The installation's identity | One key | Its key types are not Ed25519, and Open VSX's form knows no other |

**Choice:** (a). **Applied in the spec:** R-VSX-028, R-VSX-030, R-VSX-033.

### Q-VSX-30 · The virtual merges by version and platform; the newest version's member gives the facts

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: R-REPO-020 takes each version's entry from the member tier resolution picks; with automatic claims a name a local holds is
asked of no remote at all (R-REPO-023), so the two options differ for names without a claim and for two remotes.

| Option | For | Against |
|---|---|---|
| (a) The union, each version and platform from the first member in tier order, the facts from the member of the newest version (chosen) | The platform's rule; a version pinned in any member is found; the facts shown belong to the version shown | The facts move between members as the newest version does |
| (b) The first member that holds the extension serves it whole | Simple | A remote's newer versions of an unclaimed name stay hidden behind a local's older ones |

**Choice:** (a). **Applied in the spec:** R-VSX-031.

### Q-VSX-31 · The virtual's search lists the local members' hits first

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The local members' hits, then the remote members', claims and pins applied, each ID once (chosen) | The organization's extensions are found first; a remote's hit of a claimed name is never shown | No ranking across members |
| (b) The remote's search alone | One ranking | The organization's own extensions are never found by a search |
| (c) Interleaved by a score | One list | The members' scores do not compare: the upstream's is its own |

**Choice:** (a). **Applied in the spec:** R-VSX-031.

### Q-VSX-32 · The virtual's control manifest lists only what the virtual serves nothing of

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: an editor removes every installed extension the manifest names, and an entry without a `.` names a whole publisher [V-doc].

| Option | For | Against |
|---|---|---|
| (a) An extension or publisher only where every remote member the virtual would ask blocks it and no local member holds or claims it; extensions whose every listed version is malicious (chosen) | An editor never removes what the virtual still serves, the organization's own extensions included | A publisher blocked in the remote whose namespace a local also uses is not removed (H-4447) |
| (b) The union of the members' manifests | Every block reaches the editors | A remote's block of a namespace the organization publishes under would remove the organization's extensions from every editor |
| (c) None in a virtual | Simple | Nothing blocked after an install is ever removed through a virtual |

**Choice:** (a). **Applied in the spec:** R-VSX-033.

### Q-VSX-33 · The release age in a virtual is each remote member's own

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

Context: the owner chose a setting of the remote (Q-VSX-19).

| Option | For | Against |
|---|---|---|
| (a) Each remote member's setting for what it contributes; none for a local member; no setting of the virtual (chosen) | One place, the one the owner chose; an organization's own fix is installable at once | Two remotes with different settings hold one version back differently |
| (b) A setting of the virtual as well | Another age per audience | A second place the owner's choice does not name |
| (c) The remote's setting for a local member's versions too | One rule | Holds back the organization's own releases for a week |

**Choice:** (a). **Applied in the spec:** R-VSX-022, R-VSX-030, R-VSX-033.

### Q-VSX-34 · A local's versions match OSV's records in both spellings

Status: **Decided by the development agent** on 2026-12-20 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Both spellings, as a remote of open-vsx.org (chosen) | A public extension published again under its own ID is checked | An organization's ID equal to a public one gets the public one's findings, which a triager dismisses |
| (b) None | An organization's own extension has no public record | A public extension published again is unchecked |

**Choice:** (a). **Applied in the spec:** R-VSX-019, R-VSX-028.

### Q-VSX-35 · The gallery identifiers' namespace UUID and input

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: Q-VSX-11 derives the identifiers from the folded names "in a namespace UUID fixed by Quader" and left the UUID and the bytes
open. A namespace holds no dot and an ID always one (Q-VSX-38), so a namespace's input never equals an ID's.

| Option | For | Against |
|---|---|---|
| (a) The UUID of version 5 of RFC 9562's URL namespace and `https://guided-traffic.com/products/quader/vsx`, `a306056c-5d9e-5f24-bba8-0bdd4adf9583`; the input the UTF-8 bytes of the folded ID or namespace, nothing added (chosen) | Anyone can derive the namespace again; one namespace serves both identifiers without a prefix | Bound to a URL, which only names it |
| (b) A random UUID of version 4 | No URL | Its origin is a number on this page alone |
| (c) Open VSX's way | — | Its identifiers are random or its upstream gallery's, and stored (`VSCodeIdService.java` [V-doc]): nothing to derive |

**Choice:** (a). **Applied in the spec:** R-VSX-009.

### Q-VSX-36 · A query's bounds take an editor's update check whole

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: VS Code's update check asks every installed extension in one query: one `ExtensionId` criterion each, `Target` and
`ExcludeWithFlags` added, and a page size equal to their count (`getExtensions` and `queryRawGalleryExtensions` of VS Code 1.151.1
[V-doc]). Q-VSX-9's 100 criteria and pages of 100 refused the whole check of an editor with more than 98 extensions. A UUID criterion is 64
bytes, so 64 KiB hold about 1,020. Open VSX accepts IDs of two parts of 255 characters [V-doc].

| Option | For | Against |
|---|---|---|
| (a) 64 KiB kept; 1,024 criteria in a filter, pages of 1,024, values of 511 characters (chosen) | The body bound decides for an update check, up to about a thousand extensions; every ID Open VSX accepts fits a value | One query may make Quader read up to about a thousand documents upstream on a remote that holds none of them |
| (b) Q-VSX-9's numbers | Fewer upstream reads per query | An editor with more than 98 extensions gets no update at all |
| (c) A larger page answered in part | — | The editor takes a missing extension as one the gallery lacks |

**Choice:** (a). **Applied in the spec:** R-VSX-007.

### Q-VSX-37 · An unknown filter type is kept; absent paging takes Open VSX's defaults

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: the editors send only the filter types the gallery lists, VS Code's defaults when it lists none [V-doc]; Open VSX's adapter
reads the types it knows and ignores the rest, takes a page number below 1 as the first page and a page size of 0 or less as 20 [V-doc].

| Option | For | Against |
|---|---|---|
| (a) An unknown type kept and narrowing nothing; an absent or zero page number the first page, an absent or zero page size 20; negative numbers refused (chosen) | Answers what Open VSX answers; a type a later editor adds does not fail its install | A criterion the gallery cannot honour is silently without effect |
| (b) An unknown type `400` | Says plainly what is not served | An editor that adds a type would fail every query |

**Choice:** (a). **Applied in the spec:** R-VSX-007.

### Q-VSX-38 · Names, versions and platforms as Open VSX's server takes them

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: Open VSX's server takes a namespace and a name of `[\w\-\+\$~]+` (Java's `\w` is ASCII letters, digits and `_`) of at most 255
characters, a namespace not `-` alone, an ID split at one dot (`ExtensionValidator.java`, `NamingUtil.java` [V-doc]); a version by
semver.org's pattern with numbers Java's `Integer.parseInt` reads (`SemanticVersion.java` [V-doc]); twelve target platforms
(`TargetPlatform.java` [V-doc]). VS Code's own pattern is narrower (letters, digits and `-`, starting with a letter or digit) and it knows
no `win32-ia32` (`extensionManagement.ts` [V-doc]).

| Option | For | Against |
|---|---|---|
| (a) Open VSX's server rules; versions at most 128 bytes, Quader's bound (chosen) | A remote serves every extension Open VSX holds; a local's extension can be published to Open VSX as it is | An ID VS Code's pattern refuses is served to an editor, which then cannot install it |
| (b) VS Code's pattern and platforms | Only what the editors install | Extensions Open VSX holds would be `400` at a remote |
| (c) SemVer without a bound on the numbers | semver.org's rule alone | Versions no Open VSX holds or takes |

**Choice:** (a). **Applied in the spec:** R-VSX-003.

### Q-VSX-39 · The signature is checked while the `.vsix` streams, on filippo.io/edwards25519

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: pure Ed25519 signs the whole `.vsix` [V-doc]; Go's `crypto/ed25519.Verify` takes the message as one slice, and Open VSX and ovsx
read the file into memory to check it [V-doc]. A `.vsix` may be 256 MiB (R-VSX-014), and the fill streams it to storage. The verifier's
side of pure Ed25519 hashes the message once: `k = SHA-512(R || A || M)`. `filippo.io/edwards25519` v1.2.0 is already in the module graph
(through the MySQL driver of sqlc), and Go's own verification runs on a copy of it.

| Option | For | Against |
|---|---|---|
| (a) A `Verifier` that is written beside the storage and hashes as the bytes pass, then checks `[k](-A) + [S]B = R` as `crypto/ed25519` does, on `filippo.io/edwards25519` (chosen) | Constant memory per fill; the bytes are read once; a module already in the graph, now a direct one | Twenty lines of verification outside the standard library, held to it by a test that compares both on good and damaged signatures |
| (b) The whole `.vsix` in memory, `crypto/ed25519.Verify` | The standard library alone | Up to 256 MiB per fill held at once, against R-VSX-014's "no more than the two members" |
| (c) The `.vsix` read back from storage into memory after the stream | The standard library; the stream unchanged | The same memory as (b) and a second read of the object |

**Choice:** (a). **Applied in the spec:** R-VSX-014, R-VSX-015. Built: `Verifier` of
[sigzip.go](../../../internal/formats/vsx/sigzip/sigzip.go) (ADR-856).

### Q-VSX-40 · A `.sigzip` that does not read refuses the fill; a key that does not read leaves the key unavailable

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: R-VSX-015 named the signature that does not verify and the key of another type; it did not name a `.sigzip` that is no zip,
lacks `.signature.sig` or holds a signature of another length, nor a key that is no PEM. Open VSX answers `false` for a signature of
another length [V-doc]; ovsx fails without `.signature.sig` [V-doc].

| Option | For | Against |
|---|---|---|
| (a) Each `.sigzip` that does not yield a 64-byte signature counts as a signature that does not verify and refuses the fill; a key that does not read counts as one of another type, **Key unavailable** (chosen) | The upstream listed a signature and served none that checks: nothing unchecked is stored; a key is fetched again, a stored `.vsix` is not | A `.sigzip` the upstream damaged blocks the version until it serves it whole |
| (b) Such a `.sigzip` stores the version with **No signature** | The version is installable | A listed signature that is replaced by junk passes as "never signed" |

**Choice:** (a). **Applied in the spec:** R-VSX-015. Built: `Invalid` and `KeyUnavailable` of
[sigzip.go](../../../internal/formats/vsx/sigzip/sigzip.go).

### Q-VSX-41 · An optional fact of `package.json` of another type reads as none

Status: **Decided by the development agent** on 2026-12-21 — selected from the options below; it stands until the owner objects.

Context: `package.json` is written by a publisher; vsce copies `engines.vscode`, `extensionDependencies` and `extensionPack` into the
manifest (vsce 4.1.1's `out/package.js`, read and run on 2026-12-21). Open VSX reads `package.json` as a tree and takes an engine that is
not a string as none [V-doc].

| Option | For | Against |
|---|---|---|
| (a) `engines.vscode`, `extensionDependencies`, `extensionPack` and `browser` of another type read as none; the identity's members must be strings (chosen) | A real extension with an odd optional member is still read; the difference to the manifest is reported as a disagreement | A wrong type is not named as such |
| (b) Any member of another type refuses the `.vsix` | Strict | Refuses what Open VSX serves |

**Choice:** (a). **Applied in the spec:** R-VSX-014. Built: `readPackage` of [vsix.go](../../../internal/formats/vsx/vsix/vsix.go).

### Q-VSX-43 · The signature is checked over the spooled `.vsix`, in the fill's hook

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-3 — selected from the options below; it stands until
the owner objects.

Context: Q-VSX-39 chose a `Verifier` written beside the storage, so the bytes are read once. The format contract hands a format no writer
in a fill's stream: `InspectFill` gets the spooled artifact, whose `Open` reads the spool again and never the object store
([hooks.go](../../../internal/formats/hooks.go)), and `StreamsFill` lets the bytes reach the client while they arrive, with the hook run
before the last of them go out ([remote.go](../../../internal/formats/remote.go)). The plan changes no contract (the plan's first
paragraph).

| Option | For | Against |
|---|---|---|
| (a) `InspectFill` streams the spool through `sigzip.Verify`, which feeds Q-VSX-39's `Verifier` (chosen) | Constant memory; no contract change; the check sees the bytes the item will hold, after the engine held them to the `.sha256` | The spool is read a second time, from local disk |
| (b) A contract hook that tees a fill's bytes into a format's writer | One read | A change of the platform's contract for one format, which the plan rules out |
| (c) The `.vsix` read into memory in the hook | The standard library | Up to 256 MiB per fill (Q-VSX-39 (b)) |

**Choice:** (a). **Applied in the spec:** R-VSX-015. Built: `checkSignature` of [fill.go](../../../internal/formats/vsx/fill.go); unit
`TestR_VSX_015_TheSignatureOfAFetchedVsixIsCheckedBeforeItIsStored`, integration `vsxremote` (`fill_test.go`).

### Q-VSX-44 · A refused fill answers the platform's codes, and one of the format's own for the signature

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-3 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-014 and R-VSX-015 named the codes `upstream_mismatch` and `upstream_signature_invalid`, which no code of
[codes.go](../../../internal/errs/codes.go) carries. The platform has `upstream_package_mismatch` for an artifact that names another
package (NuGet, pub, RubyGems, Conda, Debian), `upstream_integrity_mismatch` for bytes that do not match the digests a format announced
(the engine's, [artifact.go](../../../internal/proxy/artifact.go)), and a code per format for an upstream's signature that does not verify
(`apk_`, `rpm_`, `deb_upstream_signature_invalid`).

| Option | For | Against |
|---|---|---|
| (a) `upstream_package_mismatch` for the identity, the engine's `upstream_integrity_mismatch` for the `.sha256`, `vsx_upstream_signature_invalid` for the signature, classed with the integrity failures (chosen) | One code per meaning across the formats; the download screen's words and the failure's class come with them | The spec's two names change |
| (b) New platform codes `upstream_mismatch` and `upstream_signature_invalid` | The spec's names | Two codes beside existing ones that mean the same; a signature code without the format's prefix that three formats do not use |

**Choice:** (a); the code `vsx_upstream_key_untrusted` of a key outside the remote's came with Q-VSX-9660. **Applied in the spec:** R-VSX-014, R-VSX-015. Built: `upstreamMismatch` and `signatureInvalid` of
[errors.go](../../../internal/formats/vsx/errors.go), `CodeVSXUpstreamSignatureInvalid` of [codes.go](../../../internal/errs/codes.go) and
its row of [failure.go](../../../internal/proxy/failure.go).

### Q-VSX-45 · The store admits the scheme `openvsx-ed25519` with the remote; its check comes with VSX-6

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-3 — selected from the options below; it stands until
the owner objects.

Context: the plan put the scheme in the store with VSX-6. `Register` and kit check 18 ask every format for its declaration and its
`Detect` (R-SIG-002), and the store writes a detected candidate's scheme into `signature_objects`, whose `CHECK` refuses a scheme it does
not list. Without the scheme, the first fill of a signed `.vsix` fails in the store.

| Option | For | Against |
|---|---|---|
| (a) `Detect` names the `.sigzip` with the scheme `openvsx-ed25519`; the format's migration admits it; the store's verdict stays **Scheme not supported** until VSX-6 checks it (chosen) | The store keeps the signature from the first fill; VSX-6 adds the check and nothing else | Until VSX-6 the store shows no verdict for a signature the fill already checked (H-4519, closed by VSX-6: Q-VSX-66) |
| (b) `Detect` finds nothing until VSX-6 | No scheme before its check | The declaration names a signature that nothing detects; kit check 18 wants a candidate |
| (c) The scheme `unknown` until VSX-6 | No migration of the list | A wrong row VSX-6 has to rewrite |

**Choice:** (a). **Applied in the spec:** R-VSX-015; [signatures.md](../signatures.md) R-SIG-001's list of schemes. Built: `Detect` of
[signatures.go](../../../internal/formats/vsx/signatures.go), the `CHECK` of
[00328_vsx.sql](../../../internal/meta/postgres/migrations/00328_vsx.sql).

### Q-VSX-46 · The routes a remote answers before VSX-4 and VSX-5

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-3 — selected from the options below; it stands until
the owner objects.

Context: VSX-3 declares every route and answers them `404` until VSX-4, VSX-5 and VSX-7 (the plan). A route has one kind, and R-VSX-002's
file route is "Download or Metadata". A remote's fill needs the `.sha256`, the `.sigzip` and the key stored before it, and `ovsx verify`
reads them below the repository.

| Option | For | Against |
|---|---|---|
| (a) The file route split into the `.vsix` (Download) and its other files (Metadata); the `.vsix`, the `.sha256`, the `.sigzip` and the key answered as stored; every other route `404` "This repository does not answer this request yet." (chosen) | What the fill stores is served at once; the delivery rules, quotas and exposure see a download as one | Part of R-VSX-010 lands before VSX-5 |
| (b) Every route `404` until its package | The plan's cut | A remote stores files it cannot serve; the integration area could not show a fill |

**Choice:** (a). **Applied in the spec:** R-VSX-002. Built: the routes of [routes.go](../../../internal/formats/vsx/routes.go),
`handleFile`, `handleFileDocument` and `handlePublicKey` of [restapi.go](../../../internal/formats/vsx/restapi.go), `notServedYet` of
[errors.go](../../../internal/formats/vsx/errors.go).

### Q-VSX-47 · A path with a part Open VSX refuses routes and answers `400`

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-3 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-003 refuses a name, a version or a platform outside Open VSX's rules `400` "before any upstream request". A route's match
decides whether the path is the format's at all; a path that matches no route is `404` (R-VSX-002). Open VSX's paths below `api/-/` are
its own (search, query, key, publish) and never an extension's.

| Option | For | Against |
|---|---|---|
| (a) The match takes a refused part and marks it; every handler refuses the marked path `400 vsx_invalid_name`, `vsx_invalid_version` or `vsx_invalid_platform` before it reads; a segment of `api/-/` is never a namespace (chosen) | The client reads which part is wrong; nothing reaches the upstream | The match parses each part twice |
| (b) A refused part matches no route | One parse | `404` for a typo in a version, against R-VSX-003 |

**Choice:** (a). **Applied in the spec:** R-VSX-003. Built: `refusing` and `refusal` of [routes.go](../../../internal/formats/vsx/routes.go);
unit `TestR_VSX_002_EveryPathOfTheTableIsOneRoute`, integration `vsxremote` (`routes_test.go`).

### Q-VSX-48 · The redirect to the content host follows the platform's rule for every remote

Status: **Superseded** on 2026-12-26 by [Q-VSX-9661](#q-vsx-9661--a-redirect-leads-only-to-the-upstreams-host-and-its-extra-hosts).
Decided by the development agent on 2026-12-21 in building package VSX-3.

Context: R-VSX-012 said a remote follows a redirect to an extra host only. The engine follows a redirect to any host for every format
(R-REPO-039) and sends the credential only to the upstream's host and to the extra hosts that are marked to receive it; no format limits
the hosts a redirect may name.

| Option | For | Against |
|---|---|---|
| (a) The platform's rule: any host, the credential only where R-REPO-039 sends it (chosen) | One rule for every remote; the content host gets no credential; a private Open VSX behind another CDN works without a setting | A taken-over upstream can send the remote to any host (answered by Q-VSX-9661); the `.sha256` and the signature still hold the bytes |
| (b) A format hook that refuses a redirect to a host that is not an extra host | What R-VSX-012 said | A change of the platform's contract for one format, which the plan rules out; an upstream that moves its content host breaks every remote |

**Choice:** (a). **Applied in the spec:** R-VSX-012. Built: no code of the format; integration `vsxremote` (`remote_test.go`): the redirect
followed without the credential.

### Q-VSX-49 · The minimum release age is a field before it applies

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-3 — selected from the options below; it stands until
the owner objects.

Context: the plan puts the setting `minimumReleaseAge` in VSX-3's schema and its effect in VSX-7. A remote created between the two keeps
the value 7 and serves every version.

| Option | For | Against |
|---|---|---|
| (a) The field with its default, in the details; its description says it is kept and not applied yet (chosen) | A remote created now holds the owner's value when VSX-7 lands; the screen says what it does today | A field without an effect until VSX-7 |
| (b) No field before VSX-7 | No field without an effect | A remote created before VSX-7 has no value, and the default would have to be written into it later |

**Choice:** (a). **Applied in the spec:** R-VSX-022. Built: [settings.schema.json](../../../internal/formats/vsx/settings.schema.json);
unit `TestR_VSX_022_TheMinimumReleaseAgeIsAValueInTheField`. Since VSX-7 the value applies, and the field's description says what it
does (R-VSX-022, Q-VSX-61).

### Q-VSX-50 · A lookup answers what its criteria name and leaves out what names nothing

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-4 — selected from the options below; it stands until
the owner objects.

Context: VS Code's update check puts every installed extension into one filter, those with a UUID as `ExtensionId`, the others as
`ExtensionName`, with a page size of their count [V-doc]. VSX-1 parses a value of any text; R-VSX-003 refuses an ID outside Open VSX's
rule `400` on a path. Open VSX's adapter leaves out what it does not find.

| Option | For | Against |
|---|---|---|
| (a) Every criterion adds its extension, each once, the page does not cut a lookup; a name that is no valid ID, a value that is no UUID and an unknown extension are left out (chosen) | One bad entry does not hide the updates of the others; the editor's page size is what it asked | A typo in a query is not reported |
| (b) A value outside the rule refuses the query `400` | The same rule as a path | One extension installed from elsewhere under an odd name stops every update check |
| (c) The filter's page cuts the lookups too | Paging as for a search | An update check of more extensions than its page size would lose some |

**Choice:** (a). **Applied in the spec:** R-VSX-007. Built: `lookup` of [gallery.go](../../../internal/formats/vsx/gallery.go); unit
`TestR_VSX_007_ALookupLeavesOutWhatNamesNoExtension`.

### Q-VSX-51 · A foreign UUID's answer is kept as the remote's document

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-4 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-009 keeps the pair of a foreign UUID and its extension "in a row"; the plan gave VSX-4 no migration. The remote engine
keeps every document it reads with its period, its negative entry and its stale serving (R-VSX-012).

| Option | For | Against |
|---|---|---|
| (a) The upstream's answer for `extensionUuid=<uuid>` stored as the document `api/v2/-/query/-/uuid/<uuid>` of the remote, read again after the metadata period (chosen) | No table and no migration; the period, the offline serving and the deletion of a remote's cache are the engine's | A lookup reads the document, not an index; the pair can change at the upstream within a period |
| (b) A table `vsx_foreign_uuids` written at the first answer | A join | A migration, a second cache with its own expiry and its own cleanup |
| (c) Asked every time | Nothing kept | One upstream request per installed extension per update check |

**Choice:** (a). **Applied in the spec:** R-VSX-009, R-VSX-013. Built: `foreignUUID` of [ids.go](../../../internal/formats/vsx/ids.go),
the path in `UpstreamRequest` of [remote.go](../../../internal/formats/vsx/remote.go); integration `vsxremote` (`ids_test.go`).

### Q-VSX-52 · A version's documents are the remote's documents, listed where the upstream lists them

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-4 — selected from the options below; it stands until
the owner objects.

Context: Open VSX's version object lists `manifest`, `vsixmanifest`, `readme`, `changelog`, `license` and `icon` among its `files`
[V-live]; an editor reads the details, the changelog and the icon on opening an extension.

| Option | For | Against |
|---|---|---|
| (a) Each a document of the remote at `<ns>.<ext>-<v>[@<tp>].<kind>`, fetched from the address the version lists, kept with its period; listed in an answer only where the version lists it; the manifest from `extension/package.json` of the stored `.vsix` where none is listed (chosen) | Fetched once; no answer names a file that is not there; the manifest is always there, as VS Code needs it | A document is fetched on its first read, not with the `.vsix` |
| (b) Every document read from the stored `.vsix` | One source | The `.vsix` is filled to show a README; the icon's and the readme's paths inside it vary |
| (c) Passed through without storing | Nothing kept | One upstream request per view |

**Choice:** (a). **Applied in the spec:** R-VSX-007, R-VSX-008. Built: the file kinds of [paths.go](../../../internal/formats/vsx/paths.go),
`serveVersionDocument` of [assets.go](../../../internal/formats/vsx/assets.go), `Mapped` of the store.

### Q-VSX-53 · A web resource is read from the stored `.vsix`

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-4 — selected from the options below; it stands until
the owner objects.

Context: VS Code for the Web reads a web extension's files through `resourceUrlTemplate` with paths below `extension/` [V-doc]; Open VSX
serves them from the `.vsix`.

| Option | For | Against |
|---|---|---|
| (a) The member at the path asked, which begins with `extension/`, read from the stored `.vsix` through the untrusted zip reader, at most 16 MiB; a version not stored is filled first (chosen) | The bytes are those the fill checked; no second copy | The zip's directory is read before the member; Q-VSX-16920 keeps it |
| (b) The members unpacked at the fill and stored as items | One read per file | A copy of every web extension; many small items |

**Choice:** (a). **Applied in the spec:** R-VSX-008. Built: `serveMember` and `readMember` of
[assets.go](../../../internal/formats/vsx/assets.go); unit `TestR_VSX_008_AMemberIsReadFromTheStoredVSIX`. *Amended on 2026-12-30:* a web
resource and an `unpkg` path are parts of the `.vsix` and are decided as its download.

### Q-VSX-54 · A search's page is at most 100 hits, each read as a lookup

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-4 — selected from the options below; it stands until
the owner objects.

Context: the extensions view asks for 50 hits [V-run]; Open VSX's search takes at most 100 [V-doc]. A hit of the upstream's search names
its newest version, not the versions and platforms the rows hold.

| Option | For | Against |
|---|---|---|
| (a) The page size within 1 to 100; each hit read as a lookup (document and page, at most 8 at once) and rendered from the rows; `TotalCount` the upstream's `totalSize` (chosen) | A hit renders as an install will see it, with Quader's IDs, exposure and delivery | A first search of 50 unknown extensions asks the upstream about 100 times |
| (b) Hits rendered from the search's answer alone | One upstream request | Another shape than the lookups; no platforms; exposure and delivery decided on less |

**Choice:** (a). **Applied in the spec:** R-VSX-007. Built: `search` and `searchParams` of [gallery.go](../../../internal/formats/vsx/gallery.go);
unit `TestR_VSX_007_ASearchIsPassedToTheUpstreamsSearch`.

### Q-VSX-55 · A REST query names one extension

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-5 — selected from the options below; it stands until
the owner objects.

Context: Open VSX's `api/v2/-/query` and `api/-/query` take any combination of their parameters and answer every version of the
registry that matches, a namespace's or all of them [V-doc] (`LocalRegistryService.query`). A remote holds rows only of the extensions it
has read; Theia, ovsx and a downstream Quader always name one extension (by ID, by namespace and name, or by UUID) [V-doc].

| Option | For | Against |
|---|---|---|
| (a) The query names one extension, by `extensionId`, `namespaceName` with `extensionName`, or `extensionUuid`; anything else `400` with the parameters it needs (chosen) | Every client of this page is answered; the answer is the extension's, read through the engine like a lookup; a client that asks more learns why | A namespace's listing by query is not served |
| (b) A query of a namespace passed to the upstream's query and its hits read as lookups | Open VSX's answer for a namespace | A page of a namespace's hundreds of versions read one extension at a time; no client of this page asks it |
| (c) Such a query answered with an empty page | No `400` | Says "none" where the repository does not know; a client cannot tell the difference |

**Choice:** (a). **Applied in the spec:** R-VSX-010. Built: `parseRESTQuery` and `answerQuery` of
[restquery.go](../../../internal/formats/vsx/restquery.go); unit `TestR_VSX_010_TheParametersOfAQueryAreOpenVSXs`.

### Q-VSX-56 · An object carries the members the rows hold

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-5 — selected from the options below; it stands until
the owner objects.

Context: Open VSX's `ExtensionJson` has about 50 members [V-doc]; the rows of R-VSX-013 hold an extension's facts as the upstream's newest
object wrote them and per version its platform, timestamp, pre-release flag, engine, dependencies, pack and listed files. Theia reads
`publishedBy` beside `verified` to show who published [V-doc] (`vsx-extensions-model.ts`); `extensionKind`,
`publishedWithTrustedPublishing`, `namespaceUrl`, `reviewsUrl` and the statistics are in no row; `replacement` is kept for the extension's
page alone.

| Option | For | Against |
|---|---|---|
| (a) The members the rows hold, `publishedBy` kept with the facts; one the rows do not hold left out; `downloadable` always `true` (chosen) | No member says something the repository does not know; one more fact in the facts' JSON, no column | Theia shows no download count and no rating (Q-VSX-22); an `extensionKind` the upstream sent is not passed on |
| (b) Each object read from the upstream's stored page and its URLs rewritten | Every member the upstream wrote | A second rendering beside the rows; the view's filter would have to rewrite `allVersions` and `downloads` of a document it does not own |

**Choice:** (a). **Applied in the spec:** R-VSX-010. Built: `restObject` and `object` of
[restrender.go](../../../internal/formats/vsx/restrender.go), `publishedBy` in `extensionRow` of
[documents.go](../../../internal/formats/vsx/documents.go); unit `TestR_VSX_010_AnObjectIsRenderedFromTheRows`.

### Q-VSX-57 · A version's documents are served below `file/` under Quader's names

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-5 — selected from the options below; it stands until
the owner objects.

Context: Open VSX names a version's documents below `file/` by the names inside the `.vsix` (`package.json`, `README.md`, `icon.png`)
[V-live]. The remote stores each as `<ns>.<ext>-<v>[@<tp>].<kind>` beside the `.vsix` (VSX-4, Q-VSX-52), and the gallery's assets answer
them from there.

| Option | For | Against |
|---|---|---|
| (a) `files` names each document by its stored name, `<ns>.<ext>-<v>[@<tp>].readme` and so on, and the file route answers that name as the gallery's asset does (chosen) | One stored path and one answer per document; the URL in `files` is the one served; no name of the `.vsix`'s members parsed from the upstream's URL | A client that builds Open VSX's name itself gets `404`; none of this page's does, they follow `files` [V-doc] |
| (b) Open VSX's names, read from the upstream's URLs, mapped to the stored paths | The same paths as open-vsx.org | A second name per document, kept in a row; an upstream's member name in Quader's path |

**Choice:** (a). **Applied in the spec:** R-VSX-010. Built: `fileOf` of [routes.go](../../../internal/formats/vsx/routes.go),
`handleFileDocument` of [restapi.go](../../../internal/formats/vsx/restapi.go); unit
`TestR_VSX_010_AVersionsDocumentsAreServedUnderTheNamesOfItsFiles`.

### Q-VSX-58 · A REST page holds at most 100 objects

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-5 — selected from the options below; it stands until
the owner objects.

Context: Open VSX takes `size` from 0 to 1,000 and refuses more [V-doc] (`RegistryAPI.java`); Theia asks 5, then doubles to 100 [V-doc];
the remote reads the upstream's versions in pages of 100 (`pageSize`), the gallery's search at most 100 hits (Q-VSX-54).

| Option | For | Against |
|---|---|---|
| (a) `size` checked as Open VSX checks it, the page cut to 100; `totalSize` counts all, so a client pages on (chosen) | A client's valid request is answered; one page of a search reads at most 100 extensions; the same bound as the gallery's | A client that asks 500 gets 100 and must page |
| (b) Open VSX's bound alone, 1,000 | A page as large as asked | A search of 1,000 hits reads 1,000 extensions through the engine in one request |
| (c) `400` above 100 | Says the bound | Refuses what open-vsx.org answers |

**Choice:** (a). **Applied in the spec:** R-VSX-010. Built: `parseRESTQuery` of [restquery.go](../../../internal/formats/vsx/restquery.go),
`restSearchParams` of [restsearch.go](../../../internal/formats/vsx/restsearch.go); unit `TestR_VSX_010_TheParametersOfAQueryAreOpenVSXs`,
`TestR_VSX_010_ASearchIsPassedToTheUpstreamAndRenderedFromTheRows`.

### Q-VSX-59 · VS Code's form of `latest` is a route

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-5 — selected from the options below; it stands until
the owner objects.

Context: VS Code 1.151 builds `<serviceUrl>/vscode/{publisher}/{name}/latest` from its gallery's manifest
(`extensionGalleryManifestService.ts`) and reads it before its query [V-run]. Open VSX's server 1.5.0 maps only
`/vscode/gallery/{ns}/{ext}/latest` (`VSCodeAPI.java`) [V-doc], yet open-vsx.org answers
`vscode/gallery/vscode/redhat/vscode-yaml/latest` with `200` and the same body as the shorter path [V-live 2026-12-21, two requests each].

| Option | For | Against |
|---|---|---|
| (a) The path a route of its own, answered by the handler of `latest` (chosen) | The editor gets the answer open-vsx.org gives; one request less to fail; no namespace collides, as the path has five segments and `latest`'s four | A route Open VSX's server does not declare |
| (b) `404`, as VSX-4 answered | Open VSX's server as written | The editor's read fails where open-vsx.org answers it, and it falls back to its query |

**Choice:** (a). **Applied in the spec:** R-VSX-002, R-VSX-008. Built: `parseGallery` and the route `vsx.gallery.latest.vscode` of
[routes.go](../../../internal/formats/vsx/routes.go); unit `TestR_VSX_002_EveryPathOfTheTableIsOneRoute`,
`TestR_VSX_008_VSCodesFormOfTheLatestPathAnswersAsTheGallerys`.

### Q-VSX-60 · The control manifest names only what the repository delivers nothing of

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-7 — selected from the options below; it stands until
the owner objects.

Context: an editor removes every installed extension the manifest names, and of a publisher every extension [V-doc]. A rule set can
block an extension and allow one of its versions, or block `<ns>.*` and allow one extension below it; a section's pattern can also be
of another shape (`acme.legacy-*`, `*`).

| Option | For | Against |
|---|---|---|
| (a) An extension's `block` only while no `version` rule's `allow` delivers a version of it; a publisher only by `<ns>.*` and only while no `allow` names an extension below `<ns>.` (chosen) | An editor never removes an extension the repository still delivers | A publisher blocked but for one extension is not removed where installed (H-4577) |
| (b) Every `block` of kind `package` and `section` as written | Removes more | Removes extensions the repository serves, which the editor then installs and removes again |
| (c) Every name the rules keep from delivery, the mode `onlyAllowed` included | Complete | The manifest of an allow list would have to name every extension of the upstream |

**Choice:** (a). **Applied in the spec:** R-VSX-023. Built: `manifestOf` of [control.go](../../../internal/formats/vsx/control.go);
unit `TestR_VSX_023_TheManifestOfThreeRules`.

### Q-VSX-61 · The release age counts from the upstream's timestamp, else from the row's first write

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-7 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-022 counts a version's age from the upstream's `timestamp` and, where none is written, from when the remote first saw it.
The rows held no such time: `vsx_versions` is written again with each page the remote reads.

| Option | For | Against |
|---|---|---|
| (a) A column `seen_at` of `vsx_versions`, set by the row's first insert and kept by each later write; read by the release age alone (chosen) | Survives every re-read of the pages and every replica; no clock of a request decides it | A migration, `00330_vsx_seen_at.sql` |
| (b) The stored time of the page's document | No migration | A page's document is replaced with each period, so a version would never age |
| (c) A version without a timestamp is never held back | Nothing to store | An upstream that writes none passes every update at once |

A version already stored stays served at its files whatever its age (the spec's "a version already stored stays served"), and every
answer that lists versions leaves it out until it is old enough: a list names the same versions for every request of a period.

**Choice:** (a). **Applied in the spec:** R-VSX-013, R-VSX-022. Built: `heldBack` and `objectHeldBack` of
[releaseage.go](../../../internal/formats/vsx/releaseage.go), the column in
[00330_vsx_seen_at.sql](../../../internal/meta/postgres/migrations/00330_vsx_seen_at.sql) (ADR-878); unit
`TestR_VSX_022_TheReleaseAgeHoldsBackAYoungVersionAtAFixedClock`.

### Q-VSX-62 · The control manifest is kept five minutes, privately, and names nothing deprecated

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-7 — selected from the options below; it stands until
the owner objects.

Context: whether a caller may read the manifest is the repository's policy, and the rules change at a manager's word. VS Code's
`deprecated` member marks an extension as deprecated, with a replacement or a setting [V-doc]; the rows hold no deprecation, and the
upstream's mark is its own opinion.

| Option | For | Against |
|---|---|---|
| (a) `Cache-Control: private, max-age=300`; `deprecated` and `search` empty (chosen) | A shared cache never hands a private repository's manifest to another caller; a block reaches an editor within five minutes; nothing is listed that no rule of the organization says | An upstream's deprecation is not shown in the editor |
| (b) `max-age=300` as the spec wrote it | Shared caches may keep it | A proxy between editors and Quader serves it to callers the repository does not admit |
| (c) `deprecated` from the upstream's `deprecated` flag | The editor shows the upstream's advice | A column and a fill of its own; only extensions the remote has read; the upstream's word in Quader's list |

**Choice:** (a). **Applied in the spec:** R-VSX-023. Built: `controlCacheControl` of
[control.go](../../../internal/formats/vsx/control.go); unit `TestR_VSX_023_TheControlRouteAnswersTheManifestOfTheRemotesRules`.

### Q-VSX-63 · A pack and a dependent are answered as the upstream wrote them

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-7 — selected from the options below; it stands until
the owner objects.

Context: an editor installs the members of a pack and the dependencies of an extension by asking the gallery for each [V-doc]. The
gallery's property `Microsoft.VisualStudio.Code.ExtensionPack` and `ExtensionDependencies`, and Open VSX's `bundledExtensions` and
`dependencies`, name them.

| Option | For | Against |
|---|---|---|
| (a) Each request decided on its own; the pack's and the dependent's answers name every member as the upstream wrote it (chosen) | The editor reports the member it could not install by name; the answer is the same for every caller and does not leak which rules apply | The pack installs in part (H-4437); a dependent installs and fails to activate without its dependency |
| (b) The blocked members left out of the lists | The pack installs without an error | The editor installs a pack silently in part and a dependent without its dependency, and nobody sees why |
| (c) The pack and the dependent refused with their member | Nothing installs in part | One block reaches every pack and every extension that names it; the decision of one name depends on others' |

**Choice:** (a). **Applied in the spec:** R-VSX-021. Built: no code of its own; the renderers pass the lists on
([render.go](../../../internal/formats/vsx/render.go), [restrender.go](../../../internal/formats/vsx/restrender.go)); integration
`vsxremote` (`rules_test.go`): the pack delivered with its blocked member named, the member refused.

### Q-VSX-64 · The `.vsix` is the gallery's one download; its documents and members are metadata

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-7 — selected from the options below; it stands until
the owner objects.

Context: VSX-4 declared one asset route of the kind Download for the `.vsix`, a version's documents and the web resources, and `unpkg`
as a Download (H-4540 of VSX-4). The kind decides the admission, the download limits and the malware gate of a request (R-LIM-036,
R-MAL-013).

| Option | For | Against |
|---|---|---|
| (a) `vsx.gallery.asset` (Download) for `Microsoft.VisualStudio.Services.VSIXPackage` alone; `vsx.gallery.asset.document` and `vsx.gallery.unpkg` (Metadata) for the rest (chosen) | Every route has one kind; a README is metadata as every format's document is; the `.vsix`'s gates stay the download's | A member's first read waits until the whole `.vsix` is stored, at most 256 MiB; the fill and the member's read are admitted as the file's download is (R-LIM-007, R-LIM-022) |
| (b) One route of the kind Download, as VSX-4 left it | One route | Documents counted and paced as downloads and not gated as one, the gap VSX-4 named |
| (c) Members as a Download route, documents as metadata | None over (a): the fill is admitted as a download on either route | A web extension's every file counted as a download of the `.vsix` |

**Choice:** (a). **Applied in the spec:** R-VSX-002, R-VSX-008. Built: the routes `vsx.gallery.asset`, `vsx.gallery.asset.document` and
`vsx.gallery.unpkg` of [routes.go](../../../internal/formats/vsx/routes.go); unit `TestR_VSX_002_EveryPathOfTheTableIsOneRoute`,
`TestR_LIM_036_R_LIM_009_EveryRouteOfEveryFormatCountsByItsKind` of [limits_kinds_test.go](../../../internal/formats/all/limits_kinds_test.go), kit `TestR_VSX_001_Conformance`.

### Q-VSX-65 · Every repository matches OSV's records in both spellings

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-6 — selected from the options below; it stands until
the owner objects.

Context: Q-VSX-17 (a) let a remote of another upstream than open-vsx.org match the plain records alone. The adapter declares one
ecosystem and reads an entry by its name; which spellings a version matches would have to be chosen per repository. A remote of another
upstream is `not_covered` until its `matchPublicAdvisories` is `always` (R-VULN-010), and such an upstream is in practice a mirror of
open-vsx.org or another installation of Quader.

| Option | For | Against |
|---|---|---|
| (a) Both spellings for every repository, the name folded (chosen) | One adapter; a mirror of open-vsx.org is checked as open-vsx.org is; a remote of another upstream matches only where its owner chose `always` | A remote of a Marketplace mirror gets Open VSX's records of the same ID, which a triager dismisses |
| (b) Per repository, by the upstream's host, as apk's keys of a remote are read | Q-VSX-17 as written | A key of the evaluation per repository for 21 records; a mirror of open-vsx.org misses its own records |

**Choice:** (a). **Applied in the spec:** R-VSX-019, Q-VSX-17. Built: `AdvisoryName` and `AdvisoryQualifiedName` of
[vulnerability.go](../../../internal/formats/vsx/vulnerability.go); unit `TestR_VSX_019_RealVSCodeRecordsMatchBothSpellingsByTheFoldedID`.

### Q-VSX-66 · The store checks the signature with the key the remote stored, as an upstream's key

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-6 — selected from the options below; it stands until
the owner objects.

Context: the fill checks the signature with the key of the version's `files.publicKey` and stores the key as a document at
`api/-/public-key/<id>` (R-VSX-015); the version's row names the key's ID (`vsx_files.key_id`). The store's check of a signature runs
later, in the job `signature-verify`, and reads keys from the trust anchors and from what a remote announces (R-SIG-006, as npm's keys
document). Pure Ed25519 hashes the signature's point and the key with the whole message, so no digest of the `.vsix` can be kept for a
later check with another key.

| Option | For | Against |
|---|---|---|
| (a) The key the remote stored for the version is an upstream's key: **Valid**, untrusted; the anchors' Ed25519 keys are tried too; no key that verifies is **No key** (chosen) | The store says what the fill proved, with the same key; the remote's own key, not another remote's | A key the remote stores after the check does not decide it again (H-4580) |
| (b) The store copies the fill's result | No second read of the `.vsix` | Two verdicts of one signature, one of them unchecked by the store |
| (c) The store checks with anchors only | No key from the upstream in the store | Every signature of Open VSX reads **No key** unless an administrator copies the registry's key into an anchor |

**Choice:** (a). A signature no key verifies is **No key**, not **Invalid**: with a key of the scheme alone the check cannot tell another
key from other content, as `public-key`'s (Q-SIG-115). The scheme's migration is 00328's (Q-VSX-45): the plan's migration 00341 is not
needed. **Applied in the spec:** R-VSX-015; [signatures.md](../signatures.md) R-SIG-003, R-SIG-006. Built: `Check` of
[openvsx.go](../../../internal/signatures/scheme/openvsx/openvsx.go), `KeyOf` of
[sigzip.go](../../../internal/formats/vsx/sigzip/sigzip.go), the query `SignatureUpstreamKeys` of
[signature_trust.sql](../../../internal/meta/postgres/queries/signature_trust.sql) and `vsxKey` of
[checks.go](../../../internal/signatures/store/checks.go); unit `TestR_SIG_006_OpenVSXSignatureIsCheckedOverTheWholeVsix`, integration
`signatures` (`upstream_keys_test.go`) and `vsxremote` (`remote_test.go`).

### Q-VSX-67 · The connection test's extension stage passes on the registry's own 404

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-8 — selected from the options below; it stands until
the owner objects.

Context: the stage **Extension API** asks `api/redhat/vscode-yaml` (Q-VSX-23). A registry of an organization's own extensions, or another
Quader, answers Open VSX's API and holds no such extension.

| Option | For | Against |
|---|---|---|
| (a) A JSON `404` or `410` passes with the fact `held: no`; a `429` fails with the hint; any other answer fails (chosen) | The stage proves the API answers; a private registry passes | The stage reads no version of such a registry |
| (b) Every answer but a `200` fails | One rule | A working private registry fails its test |
| (c) Ask the first hit of a search instead | Reads a document of any registry | Two requests, and a registry without a search fails |

**Choice:** (a). **Applied in the spec:** R-VSX-017. Built: `probeDocument` of
[probe_hint.go](../../../internal/formats/vsx/probe_hint.go); unit `TestR_VSX_017_TheExtensionStageReadsOneDocument`.

### Q-VSX-68 · The mirror stores the newest kept version of each extension, of every platform

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-8 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-018 names the newest delivered version and "the platforms the remote's setting names"; a remote has no such setting. An
extension on open-vsx.org may list hundreds of versions, each for up to ten platforms, and `maxVersionsPerPackage` defaults to `0`, all.

| Option | For | Against |
|---|---|---|
| (a) The newest version that the delivery rules, `includePrereleases` and the release age let through, the n newest with `maxVersionsPerPackage` n; every platform it lists (chosen) | What the editors install; the release age and the rules spare their requests; no setting to add | `0` means one version here, not all |
| (b) Every version, as `0` says for other formats | One meaning of `0` | Hundreds of `.vsix` per extension against Open VSX's rate limit |
| (c) A platform setting of the remote | A team on one platform stores less | A setting a plain user never needs (CLAUDE.md, "simple by default") |

**Choice:** (a). A version without a `timestamp` is left to the fill's own check of the release age (R-VSX-022). **Applied in the spec:**
R-VSX-018. Built: `MirrorPlan` of [mirror.go](../../../internal/formats/vsx/mirror.go); unit
`TestR_VSX_018_ThePlanIsTheNewestDeliveredVersionOfEveryPlatform`.

### Q-VSX-69 · A pattern is expanded by the upstream's search of its literal prefix

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-8 — selected from the options below; it stands until
the owner objects.

Context: Open VSX lists no extension IDs but by its search (`api/-/search`, at most 100 hits a page [V-doc]); a mirror's include may hold
`redhat.*`.

| Option | For | Against |
|---|---|---|
| (a) The literal IDs first; then per pattern the search's pages of its literal prefix, at most 1,000 hits a pass, every ID checked with the scope; past the bound the pass ends truncated with a note (chosen) | Patterns work; the bound keeps one pass from reading the whole registry | The search matches words, so a prefix may find IDs the pattern refuses (left out by the scope) |
| (b) Literal IDs only, as Conan's mirror | No search | `redhat.*` mirrors nothing |
| (c) No bound | Every match | `*` reads the whole registry each pass |

**Choice:** (a). A registry without the search ends the patterns with a note; the extensions the repository holds are added by the engine
as for every format. **Applied in the spec:** R-VSX-018. Built: `MirrorNames` of [mirror.go](../../../internal/formats/vsx/mirror.go);
unit `TestR_VSX_018_TheMirrorNamesLiteralIDsThenThePatternsSearch`.

### Q-VSX-70 · A key the remote stores has its No key signatures checked again

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-8 — selected from the options below; it stands until
the owner objects.

Context: a `.vsix` stored while its key could not be read reads **No key** in the store (Q-VSX-66); pure Ed25519 keeps no digest for the
trust step, so only a check with the content decides it again (H-4580).

| Option | For | Against |
|---|---|---|
| (a) The fill of a key document whose bytes are new makes that remote's `no_key` signatures of `openvsx-ed25519` whose `.vsix` names the key due, in the fill's transaction, and wakes `signature-verify` (chosen) | Exact: only the signatures that waited for this key; no new job | A key that arrives through another remote does not help this one, as the key is that remote's (Q-VSX-66) |
| (b) Re-check every `no_key` signature of the scheme on a schedule | Catches anchors too | Reads every such `.vsix` again each time |
| (c) Keep a digest for a later check | The trust step could decide it | Pure Ed25519 has none (R-SIG-012) |

**Choice:** (a). **Applied in the spec:** R-VSX-015, H-4580. Built: the query `SignatureRecheckVSXKey` of
[signature_trust.sql](../../../internal/meta/postgres/queries/signature_trust.sql), `RecheckVSXKey` of
[checks.go](../../../internal/signatures/store/checks.go), `KeyStored` of the port
([store.go](../../../internal/formatdata/vsx/store.go)) called by `OnFill` of [remote.go](../../../internal/formats/vsx/remote.go); unit
`TestR_VSX_015_AKeyStoredLaterWakesTheCheckOfItsSignatures`, `TestR_VSX_015_AKeyTheRemoteStoresRequeuesItsSignatures`, integration
`vsxremote` (`fill_test.go`).

### Q-VSX-71 · The setup's snippets: each editor's own place, the token line first, the GUI editors by the Extensions view

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-024 names each editor's place. code-server's `EXTENSIONS_GALLERY` is one JSON value; a public repository's setup drops
every line that holds the token's reference. Kiro, Devin Desktop and Theia have no install command that reads the gallery.

| Option | For | Against |
|---|---|---|
| (a) One snippet per editor at its place; code-server's JSON in a here-document with `authorizationHeaderToken` on its first line; the GUI editors' install step the ID for the Extensions view; a version page offers VSCodium, code-server and ovsx (chosen) | A public repository's JSON stays valid when the token line goes; each step is what the editor does | Three of six tabs have no command to copy |
| (b) code-server's JSON on one line, as the manual had it | One line | The token cannot be dropped without breaking the JSON |
| (c) Every editor on the version page | One list | Kiro's command line ignores its policy; the GUI editors have no command |

**Choice:** (a). Devin Desktop is marked "not tested by Quader" (H-4443). **Applied in the spec:** R-VSX-004, R-VSX-024. Built:
[setup.go](../../../internal/formats/vsx/setup.go), [clients.ts](../../../web/src/app/features/setup/clients.ts); unit
`TestR_VSX_024_EverySnippetWithAPublicAndAPrivateRepository`, web unit `clients.spec.ts`.

### Q-VSX-72 · The readme and the icon are read out of the stored `.vsix` by ranged reads

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: a `.vsix` holds the readme and the icon its manifest names; it may be 256 MiB (Q-VSX-28). A local repository has no upstream to
ask for them.

| Option | For | Against |
|---|---|---|
| (a) The members of the universal `.vsix`, else the first platform's, read through the store's ranged blob reads: the readme up to 64 KiB, the icon up to 1 MiB (chosen) | A few small reads of the directory and two members; the same for every class | A version whose `.vsix` is not stored yet shows neither (H-4581) |
| (b) The upstream's README and icon files, fetched at the page | Shown before a `.vsix` is fetched | A page view asks the upstream; a local has none |
| (c) The whole `.vsix` read at each view | Simple | Up to 256 MiB for a page |

**Choice:** (a). **Applied in the spec:** R-VSX-025. Built: `ReadAssets` of [asset.go](../../../internal/formats/vsx/vsix/asset.go),
`ViewAssets` of [store.go](../../../internal/formats/vsx/store.go), the port's ranged reads of
[view.go](../../../internal/formatdata/vsx/view.go); unit `TestR_VSX_025_ReadsTheAssetsTheManifestNames`, kit check 11.

### Q-VSX-73 · The readme stays in the artifacts part until the gallery's routes ask the wiki check

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: the page's README (R-API-029) is gated by the repository's wiki level ([authorization.md](../authorization.md) R-AUTHZ-034),
but the gallery has served the same readme since VSX-4 as an asset (`Content.Details`), as a member of the `.vsix` (`unpkg`,
`WebResources`) and as a file of Open VSX's API, none of which asks the wiki check. With the facts' `Wiki` false a repository's wiki
level is its artifacts level (`baseline.Wiki = baseline.Artifacts` of `internal/repository/visibility.go`), so both paths answer the same
callers.

| Option | For | Against |
|---|---|---|
| (a) `Wiki` false: the readme is read by who reads the artifacts, on the page and in the gallery alike (chosen) | No route answers a caller the page refuses; nothing new on the gallery's routes | A repository offers no wiki level of its own for extensions (H-4608) |
| (b) `Wiki` true now | The wiki level is offered | The gallery's three routes would serve the readme to a caller the page refuses, until each asks the wiki check; kit check 15 fails on them |
| (c) `Wiki` true with the gallery's readme routes asking `Host.WikiReadable` | The level is offered and holds everywhere | Work on the routes of VSX-4 and the kit's fixture, outside this package |

**Choice:** (a) with package VSX-9; **(c) since package VSX-11** (the same day), which asks the wiki check at every route that hands out
a readme (Q-VSX-86) and closes H-4608. **Applied in the spec:** R-VSX-008, R-VSX-025 and the row of R-AUTHZ-034. Built: `Wiki` in
[format.go](../../../internal/formats/vsx/format.go), `wikiReadable` of [local.go](../../../internal/formats/vsx/local.go); kit check 15,
unit `TestR_VSX_008_TheReadmeIsReadByWhoReadsTheWiki`.

### Q-VSX-74 · A deprecated extension is shown with the page's own words

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: Open VSX deprecates a whole extension and names a replacement by the address of its page; it gives no message.

| Option | For | Against |
|---|---|---|
| (a) The whole extension deprecated, the replacement only where the address is an extension's page; the banner's sentence the UI's, in the reader's language (chosen) | No English sentence made up by the server; a link only to what is an extension | A replacement on another site is not named |
| (b) A message composed by the server | One field | English on a German page |

**Choice:** (a). **Applied in the spec:** R-VSX-025. Built: `deprecationOf` of [view.go](../../../internal/formats/vsx/view.go), the
banner of [package-version-view.html](../../../web/src/app/views/packages/package-version-view.html); render
`package-version-vsx-deprecated`.

### Q-VSX-76 · The mirror's Versions per package says what 0 means here

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: `0` keeps the newest version alone for this format (Q-VSX-68), all for the others; the field's hint said "0 means all".

| Option | For | Against |
|---|---|---|
| (a) A hint of the format's own: the newest versions, each with every platform's file, 0 the newest alone (chosen) | The field says what the pass does | One more sentence to translate |
| (b) The common hint | No change | It says the opposite of what happens |

**Choice:** (a). The value stays in the field. **Applied in the spec:** R-VSX-018. Built:
[mirror-settings.ts](../../../web/src/app/features/repositories/mirror-settings.ts); render `repository-settings-vsx-remote`.

### Q-VSX-77 · The members' decisions are asked of the remote that holds the version; the blocks are its rules

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-021 lists each member of a pack and each dependency with its decision; the page offers "Block this publisher" and "Block
this extension".

| Option | For | Against |
|---|---|---|
| (a) Per named ID the delivery check `POST …/delivery-rules/check` of the first remote that holds the version; the blocks a `package` rule of the ID and a `section` rule `<namespace>.*` of that remote, confirmed, for a holder of `manage` (chosen) | The words of the rules that decide; the rules the tab Upstream lists | One request per named ID; a version rule is not shown |
| (b) The decisions computed in the view | One request | A second implementation of the rules |
| (c) The blocks as a dialog of the tab Upstream | One place | Two clicks away from the extension seen |

**Choice:** (a). **Applied in the spec:** R-VSX-021, R-VSX-025. Built: `deliveryDecision` of
[package-reads.ts](../../../web/src/app/api/package-reads.ts),
[vsx-block-act.ts](../../../web/src/app/features/packages/vsx-block-act.ts); web unit `vsx-facts.spec.ts`, render
`package-version-vsx-details`.

### Q-VSX-78 · Each platform's file names its signature in words of the registry

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-9 — selected from the options below; it stands until
the owner objects.

Context: a stored `.vsix` is signed by Open VSX, not by its publisher. A file whose only signature is a registry's must not read "no
signature".

| Option | For | Against |
|---|---|---|
| (a) Per platform: **Registry signature verified**, **Registry signature, key unavailable**, **No signature** (none listed; the word is Q-VSX-102's), **Not stored yet**; the key ID in the details (chosen) | Says whose signature it is; the hash-like ID is a detail (R-UI-283) | Four words |
| (b) One badge for the version | Short | Platforms differ |

The word for a file without one is **No signature** since Q-VSX-102.

**Choice:** (a). **Applied in the spec:** R-VSX-015, R-VSX-025. Built:
[vsx-extension.ts](../../../web/src/app/views/packages/vsx-extension.ts); web unit `vsx-facts.spec.ts`, renders
`package-version-vsx-details`, `package-version-vsx-keyless`, `package-version-vsx-unsigned`.

### Q-VSX-79 · code-server's release archive on Debian slim is the e2e set's client image

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-10 — selected from the options below; it stands until
the owner objects.

Context: the plan measured `codercom/code-server:4.151.0` at 1.02 GB unpacked on `linux/arm64` [V-run] and left the build from the release
archive to be measured; every kind leg loads its client image into the cluster ("A format adds a constant", CLAUDE.md).

| Option | For | Against |
|---|---|---|
| (a) The project's `code-server-<v>-linux-<arch>.tar.gz` of GitHub's release, checked against its SHA-256, unpacked on the pinned `debian:13-slim` in a first stage (chosen) | 712 MB on `linux/arm64` [V]: about 300 MB less to save, restore and load in every leg; the archive carries its own Node, and the image holds nothing else but the forwarder | Two SHA-256s to move by hand with a release |
| (b) `codercom/code-server:<v>` by digest | One pin that Renovate moves | 1.02 GB; `sudo`, `git`, `dumb-init` and a user of the image's that the pod does not need |

**Choice:** (a). The build refuses an archive of another digest and a release that prints another version. **Applied in the spec:**
R-VSX-026. Built: [test/e2e/vsxclients](../../../test/e2e/vsxclients/Dockerfile), the pins `E2E_VSXCLIENTS_*` of
[versions.env](../../../tools/versions.env).

### Q-VSX-80 · The e2e set blocks a publisher by a delivery rule and keeps the release age's default

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-10 — selected from the options below; it stands until
the owner objects.

Context: case one shows that code-server does not install a blocked publisher's extension (R-VSX-021); the remote's minimum release age
is 7 days in the field (Q-VSX-19).

| Option | For | Against |
|---|---|---|
| (a) The test writes the section rule `badpub.*` with `block` through the management API; the stub's versions carry timestamps of April to June 2026, signed with one key, so the default of 7 days holds nothing back (chosen) | The repository is what a plain user creates; the rule is the one **Block this publisher** writes | The release age is not shown by the client (it is the integration tier's) |
| (b) The remote created with `minimumReleaseAge: 0` | Independent of timestamps | A setting no plain repository has |

**Choice:** (a). **Applied in the spec:** R-VSX-026. Built: `newVSXEnv` of [vsx_test.go](../../../test/e2e/vsx_test.go), `NewE2E` of
[e2e.go](../../../test/vsxstub/e2e.go).

### Q-VSX-81 · The scheme of Open VSX's signature starts no vsx leg

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-10 — selected from the options below; it stands until
the owner objects.

Context: the leg selector's word rule takes every file of a shared package whose name holds `vsx` as a word; the store's check of
`openvsx-ed25519` lives in `internal/signatures/scheme/openvsx`, where the word stands after `open` without a separator.

| Option | For | Against |
|---|---|---|
| (a) The scheme stays shared code, as Conan's signing plugin does (chosen) | The set asserts nothing of a stored signature: the check runs in the worker after the install, and its cases are the unit and integration tiers' | A change of it starts npm's leg, which shows nothing of it either |
| (b) The scheme on vsx's list | The format's own file starts its leg | The leg would run without showing the change |

**Choice:** (a). **Applied in the spec:** R-VSX-026. Built: the comment and the list `vsx` of `format_paths` in
[e2e-legs.sh](../../../.github/scripts/e2e-legs.sh); `TestE2ELegsOfAPush`.

### Q-VSX-85 · A stored `.vsix`'s row keeps what the file says of itself

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-11 — selected from the options below; it stands until
the owner objects.

Context: a local has no document of an upstream. Its answers name the extension's display name, texts, links, categories and tags, and
the documents a version has; a search reads them for every extension; a copy into a local writes rows from a source that may be a remote,
whose version rows hold less. The plan expected no migration.

| Option | For | Against |
|---|---|---|
| (a) Two columns of `vsx_files`, `contents` and `assets`, written when a `.vsix` is stored, by every class (chosen) | No answer and no copy opens a `.vsix`; a remote's stored version is copied with what its file says | A migration (00338); up to 2 MiB a row, bytes to a few kilobytes for a real extension |
| (b) Read the `.vsix` for each answer | No column | A zip directory read per version and answer; a search would open every file |
| (c) The facts on the version's row, a local's alone | One table less touched | A copy from a remote reads the file inside the copy's transaction |

**Choice:** (a). What is compared is held whole or refused: the ID, the version, the platform, at most 1,000 dependencies and 1,000
bundled extensions, an engine of at most 255 bytes. What is only shown is cut: names and the licence at 255 bytes, the description and the
links at 2,048, the categories and tags at 100 each. **Applied in the spec:** R-VSX-013, R-VSX-028, ADR-896. Built: `contentsOf` of
[checks.go](../../../internal/formats/vsx/checks.go),
[00338_vsx_file_contents.sql](../../../internal/meta/postgres/migrations/00338_vsx_file_contents.sql); unit
`TestR_VSX_028_ARowKeepsWhatTheVSIXSays`.

### Q-VSX-86 · What the wiki level holds back: the readme on every route, asked once per extension

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-11 — selected from the options below; it stands until
the owner objects.

Context: the readme leaves a repository as a listed file, as the gallery's asset, below `file/` and as a member of the `.vsix` through
`unpkg` and `WebResources`. The members are named by path, so the readme there is whichever file the manifest names, or one called so.

| Option | For | Against |
|---|---|---|
| (a) One question per extension (`Host.WikiReadable`); without it the readme is not listed, its routes are `404`, and a member is the readme when the manifest names it or it is `extension/readme` with any ending, in any case; a manifest that does not read holds the member back (chosen) | The levels hold whichever way an editor asks; a refusal tells no more than a missing readme | One read of the manifest per member asked by a caller without the wiki |
| (b) The documents' routes alone | Less work | `unpkg/…/extension/README.md` serves what the page refuses |
| (c) `403` for the readme | Names the reason | An editor shows an error where a version without a readme shows an empty page |

**Choice:** (a). The changelog, the licence and the icon stay artifacts, and the `.vsix` keeps its readme (H-880). **Applied in the
spec:** R-VSX-008, R-AUTHZ-034. Built: `wikiReadable` and `readmeMember` of [local.go](../../../internal/formats/vsx/local.go).

### Q-VSX-87 · A local version's documents are the members its manifest names

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-11 — selected from the options below; it stands until
the owner objects.

Context: a remote passes on the files its upstream made of a `.vsix`; a local has the `.vsix` alone.

| Option | For | Against |
|---|---|---|
| (a) `Content.Details` and its like answer the member `extension.vsixmanifest` names for the type, the two manifests by their fixed names, read from the stored `.vsix` once its item's checks hold (chosen) | What vsce packed is what the editor shows; a file the malware gate refuses gives no document; nothing stored twice | A member read per document; the zip directory is kept (Q-VSX-16920) |
| (b) Unpack the documents at the publish into items of their own | A plain read | Items no client asked for, in the quota, the trash and every copy |

**Choice:** (a). **Applied in the spec:** R-VSX-008, R-VSX-030. Built: `serveHeldDocument` of
[local.go](../../../internal/formats/vsx/local.go).

### Q-VSX-88 · A local's search counts and pages what the caller may read

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-11 — selected from the options below; it stands until
the owner objects.

Context: a gallery's search answers a page and the number of all hits. Name patterns and an endpoint's view can hide some of them.

| Option | For | Against |
|---|---|---|
| (a) The store finds the matches, the format orders them, leaves out what the caller may not read, then counts and cuts the page (chosen) | The number and the pages tell nothing of a hidden extension; every order of R-VSX-030 in one place | Every match is read for each page (H-4637) |
| (b) The page cut in the database | One page read | The count names what the caller may not read, or a page is short |

**Choice:** (a). **Applied in the spec:** R-VSX-030. Built: [localsearch.go](../../../internal/formats/vsx/localsearch.go); unit
`TestR_VSX_030_TheOrderOfASearch`.

### Q-VSX-93 · A remote member's part of the merge is what the remote itself lists

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-12 — selected from the options below; it stands until
the owner objects.

Context: the engine hands the format each remote member's document `api/<ns>/<ext>`. It names one version whole and the others by address;
the pages of versions are further documents.

| Option | For | Against |
|---|---|---|
| (a) The merge reads the member's pages through the member's own engine and its rows, as the remote answers itself, and applies the member's rules and release age there; what one caller may not see is left out when the merge is read (chosen) | One reading of a remote, whoever asks; the merge is one cache entry for every caller of the same members | A page is asked in the merge, on top of the document; a version that comes of age waits for the entry to expire (H-4648) |
| (b) The merge parses each upstream document alone | No row read | The document lacks each version's platforms and dates, which the gallery and the release age need |

**Choice:** (a). **Applied in the spec:** R-VSX-031, R-VSX-033. Built: `readRemotePart` of
[virtual.go](../../../internal/formats/vsx/virtual.go); unit `TestR_VSX_033_EachMembersRulesDecideItsOwnVersions`.

### Q-VSX-94 · A version's other files come from the member the merge names

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-12 — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The `.vsix` by the engine's tiers; its `.sha256`, `.sigzip`, documents and web resources from the member whose version the merge lists, as that member answers them (chosen) | A readme meets its member's wiki level and a `.sha256` is of the bytes the virtual serves; a local's documents, which are members of its `.vsix`, need no path of their own | Each such request reads the merge, from its cache most of the time (H-4647) |
| (b) The engine's tiers for every file | One way | A walk ends at the first member that has the file: a readme of one member beside the `.vsix` of another, and the wiki level of neither asked |

**Choice:** (a). **Applied in the spec:** R-VSX-031, R-VSX-033. Built: `fromMember` of
[virtual.go](../../../internal/formats/vsx/virtual.go); unit `TestR_VSX_033_AReadmeIsShownByTheWikiOfItsMember`, integration `vsxvirtual`.

### Q-VSX-95 · A version the merge does not list says why

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-12 — selected from the options below; it stands until
the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The refusal of the first member whose rules hold the version back, `502` where a member could not be asked, else `404` (chosen) | R-REPO-019 step 7 for a single version: a block is told as a block, and an upstream that is down is not a version that does not exist | The merge keeps which member refused which version |
| (b) `404` for each | Simple | A blocked version reads as one never published, and an editor drops an extension while its upstream is down |

**Choice:** (a). **Applied in the spec:** R-VSX-031. Built: `listing.missing` of
[listing.go](../../../internal/formats/vsx/listing.go); unit `TestR_VSX_031_AMemberThatCannotBeReadLeavesTheMergePartial`, integration
`vsxvirtual`.

### Q-VSX-96 · What a search through a virtual asks of a remote's upstream

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-12 — selected from the options below; it stands until
the owner objects.

Context: Q-VSX-31 has the search ask the remote members past the local hits. A search sends the reader's words to the upstream.

| Option | For | Against |
|---|---|---|
| (a) The window's part of each remote member, one hit where the window ends before it, since only its answer says how many it has; no text that is the name of an extension kept away from the member; no member the caller may not fill (chosen) | An internal extension's name never reaches a public registry; a page asks for no more than it shows | One request for a count alone |
| (b) Every remote member from its first hit, merged and cut | No extension twice on two pages | Page n costs n pages of each upstream |

**Choice:** (a). **Applied in the spec:** R-VSX-031. Built: `remoteHits` of
[virtualsearch.go](../../../internal/formats/vsx/virtualsearch.go); unit `TestR_VSX_031_ASearchIsOneWindowOverTheMembers`.

### Q-VSX-97 · The virtual's control manifest asks the plan of each blocked name

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-12 — selected from the options below; it stands until
the owner objects.

Context: Q-VSX-32 lists what every remote member "the virtual would ask" blocks. `KeepsAway`, which R-VSX-033 named, answers yes for a
block of the member as for a claim, so it cannot tell the two apart.

| Option | For | Against |
|---|---|---|
| (a) The resolver's plan of each blocked ID, and for a publisher the plan of a name below it that nobody publishes; every local member's holdings read, whoever asks (chosen) | Patterns, pins and claims decide as they do for a request; the list is the same for each caller of the same members | A claim of one name below a publisher does not keep the publisher off the list; the virtual serves nothing of that name either, as no local member holds it |
| (b) The claims read by the format | Every claim below a publisher counts | A second reading of the routing beside the engine's |

**Choice:** (a). **Applied in the spec:** R-VSX-033. Built: `addBlocked` of
[virtualcontrol.go](../../../internal/formats/vsx/virtualcontrol.go); unit `TestR_VSX_033_TheManifestOfAVirtualNamesWhatItServesNothingOf`,
integration `vsxvirtual` (`rules_test.go`).

### Q-VSX-98 · The size limit is decided as the write it precedes

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-12 — selected from the options below; it stands until
the owner objects.

Context: a write to a virtual repository is decided on its deploy target by the kind of its route. `api/-/size-limit` was a computed read
with the action `deploy`, which asked for `deploy` on the virtual itself: a developer with `deploy` on the target alone was refused, and a
virtual without a target answered `403` in place of `405`.

| Option | For | Against |
|---|---|---|
| (a) The kind Admin, a write without content (chosen) | The target's grant, the `405` without one and the refusal while Quader takes no writes come from the platform; ovsx learns each before it sends the file | The question counts as one write request of a publish |
| (b) The action `read`, `deploy` asked by the handler | Counts as a read | A caller who may deploy and not read is refused the size limit and not the publish |

**Choice:** (a). **Applied in the spec:** R-VSX-002, R-VSX-027, R-VSX-032. Built: `writeRoutes` of
[routes.go](../../../internal/formats/vsx/routes.go); integration `vsxvirtual` (`publish_test.go`).

### Q-VSX-101 · ovsx's publish is a step of ovsx's tab, with a token of its own

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-13 — selected from the options below; it stands until
the owner objects.

Context: R-VSX-034 named a tab **ovsx publish**. The setup page has one tab per client and the steps Configure, Install and Publish in it
(R-UI-121); ovsx has its tab since VSX-9. Its reads send no token (R-VSX-006), its publish does.

| Option | For | Against |
|---|---|---|
| (a) The step **Publish** on the tab **ovsx**; there the token's row stands beside the level line, its token may always publish, and no value can be written into the snippet; an editor's tab has no Publish (chosen) | One place per client, as every format has it; the one token of the page is for the one thing that needs it | Who reads VSCodium's tab first finds the publish one choice further; the repository's page shows its line under **Upload extension** |
| (b) A seventh client "ovsx publish" | The words of the requirement | One tool twice in the list; the version page would offer it as a way to install |
| (c) The step on every editor's tab | Found at once | An editor publishes nothing |

A virtual without a deploy target has no Publish. Who may read its configuration sees on ovsx's tab why, with the link to the settings
(R-UI-123), as for every format. The setup page takes no pasted token on ovsx's tab: R-VSX-034 wants the value in no snippet.

**Choice:** (a). **Applied in the spec:** R-VSX-034, R-VSX-024. Built: `ovsx.publish` of [setup.go](../../../internal/formats/vsx/setup.go),
`vsxPublishes` of [client-setup.ts](../../../web/src/app/features/setup/client-setup.ts); web unit `client-setup.spec.ts`.

### Q-VSX-102 · A file no registry signed reads "No signature"

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-13 — selected from the options below; it stands until
the owner objects.

Context: Q-VSX-78 and R-VSX-034 said **Not signed**; the signature badge of every format, the tab **Signatures** and the status badge say
**No signature** (Q-SIG-423), on the same page.

| Option | For | Against |
|---|---|---|
| (a) **No signature** everywhere, the same text unit as the badge (chosen) | One word for one thing, one German word | Q-VSX-78's table changes a word |
| (b) **Not signed** in the table of platforms | Nothing changes | Two words for one state on one page |

A file the registry signed keeps **Registry signature verified** or **Registry signature, key unavailable** (Q-VSX-78). The word's tooltip
says both ways a file comes to have none: its upstream lists none, or it was uploaded to a local repository.

**Choice:** (a). **Applied in the spec:** R-VSX-015, R-VSX-028, R-VSX-034. Built: `signatureWord` of
[vsx-extension.ts](../../../web/src/app/views/packages/vsx-extension.ts); web unit `vsx-facts.spec.ts`.

### Q-VSX-103 · The version's block names the uploader and the member from the signature report

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-13 — selected from the options below; it stands until
the owner objects.

Context: the page of a version is a project's, not a repository's: its table **Repositories** lists every holder the caller may read, a
virtual and its members beside each other, and does not say which member a virtual has the version from. The version's signature report
(R-SIG-034) carries both facts already: a local's origin, and the members of a virtual that hold the version **and** that the caller may
read.

| Option | For | Against |
|---|---|---|
| (a) The block of the extension reads the report where a local or a virtual holds the version: **Origin** "Uploaded by …", **Member** "`p/own` of `p/all`" (chosen) | No new server path; the member's permission is decided where it is already | One request more on that page, the one the tab **Signatures** makes |
| (b) A new member of the version document | One read | An API change for every format, asked for by one |
| (c) The table **Repositories** alone | Nothing to build | It does not say which of two members a virtual serves from |

To a caller who is not told who uploaded, **Origin** reads "Uploaded" (Q-SIG-2240). A version only a remote holds keeps its block as it was. While Quader hides its repositories (a Bastion, R-UI-274) the block asks nothing.

**Choice:** (a). **Applied in the spec:** R-VSX-034. Built: `vsxHolders` of
[vsx-facts.ts](../../../web/src/app/views/packages/vsx-facts.ts); web unit `vsx-facts.spec.ts`, render `package-version-vsx-own`.

### Q-VSX-104 · A refused upload says what to do, and the server's sentence names what

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-13 — selected from the options below; it stands until
the owner objects.

Context: the publish route answers Open VSX's shape, `{"error", "code"}` (R-VSX-011), which the screens did not read as a refusal with a
code.

| Option | For | Against |
|---|---|---|
| (a) The upload's API turns the answer into the screens' problem; each code has a sentence in the reader's language that ends in what helps; the server's own stands under it (chosen) | The dialog reads as every other upload; the English detail names the version, the field or the bound | Six sentences |
| (b) The server's sentence alone | No text to keep | English only, and it names no way out |

A bound's refusal (`payload_too_large`) of any upload now says that the server's message names the limit.

**Choice:** (a). **Applied in the spec:** R-VSX-029, R-VSX-034. Built: `vsxFailure` of [vsx-api.ts](../../../web/src/app/api/vsx-api.ts),
[problem-messages-vsx.ts](../../../web/src/app/core/http/problem-messages-vsx.ts); web unit `vsx-upload-dialog.spec.ts`, `vsx-api.spec.ts`.

### Q-VSX-105 · ovsx's exchange is the CI exchange, bound to the extension in the repository of its path

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-TRUST — selected from the options below; it stands
until the owner objects.

Context: ovsx 1.5.0 posts a CI job's ID token to `api/-/trusted-publishing/token` below the registry URL (R-VSX-027) and publishes to the
same repository with the token it gets. npm's trusted publishing already trades an ID token through the CI exchange for a token of one
package (R-NPM-022), bound to no repository: it may publish the package to any npm local repository the mapping grants.

| Option | For | Against |
|---|---|---|
| (a) The composition root mounts the route beside npm's exchange below a registry URL; it validates the request's shape and hands the ID token, the extension and the repository of the path to the CI exchange through the format contract's port, which binds the token to the extension there (Q-CI-149) and refuses a repository it does not know as one the mappings do not grant (chosen) | One trust path, one validation, one audit; the token cannot publish elsewhere; nothing tells a caller which repositories exist; the route is outside the dispatcher, whose coarse check would refuse a caller without a credential | The exchange gains a field; the route is a second family's below `/api/vsx/` (as npm's below `/api/npm/`) |
| (b) As (a), bound to the extension in every local repository of the format, as npm's | The binding npm has | ovsx names one repository; a job allowed to publish an extension in two repositories gets a token for both |
| (c) A format route of the dispatcher with an identity flag (ADR-334) | Inside the dispatcher | An identity route is a `Volatile` read of its repository, no write |
| (d) An exchange of the format's own | — | A second trust path (INV-10 of [ci-federation.md](../ci-federation.md)) |

**Choice:** (a). **Applied in the spec:** R-VSX-027, Q-CI-149 of [ci-federation.md](../ci-federation.md), R-AUTH-001, R-EP-005,
Q-HA-72. Built: [trusted_publishing.go](../../../internal/formats/vsx/trusted_publishing.go),
[wire_trusted_publishing.go](../../../internal/app/wire_trusted_publishing.go); unit `TestR_VSX_027_*`, integration `vsxlocal`.

### Q-VSX-106 · `api/version` names the audience to whoever may read the repository

Status: **Superseded** on 2026-12-22 by [Q-VSX-110](#q-vsx-110--apiversion-is-one-constant-answer-for-every-repository-and-every-caller) and
[Q-VSX-111](#q-vsx-111--the-setup-names-the-audience-and-apiversion-names-none): `api/version` is one constant answer and names no
audience. Was: **Decided by the development agent** on 2026-12-21 in building package VSX-TRUST.

Context: ovsx asks its ID token for `trustedPublishingAudience` of `api/version`, which it reads without a credential, else for the
registry URL [V-doc]. A CI issuer allows `server.base_url` and `npm:<host>` by default (R-CI-001); the registry URL is neither.

| Option | For | Against |
|---|---|---|
| (a) `api/version` of a repository that takes a publish names `server.base_url` while the exchange is on; the route stays a read decided like every read, and the setup names the audience in `OVSX_OIDC_AUDIENCE` and GitLab's `id_tokens` (chosen) | An issuer with its defaults takes the audience; a `public` repository needs no setting in the job; an anonymous caller learns nothing new of a repository it may not read | On a repository an anonymous caller may not read, ovsx falls back to the registry URL unless the job names the audience, and adds its token to the query (ended by Q-VSX-110 and Q-VSX-112) |
| (b) As (a), and `api/version` answers an anonymous caller who may not read the repository (`Route.AnswersAnonymous`, ADR-550) | ovsx finds the audience on every repository and sends no token in the query | An anonymous caller learns which keys name an existing repository: one answers `200`, another `404`, where today both answer `401` |
| (c) No audience in `api/version`; the issuer allows each repository's URL | Nothing to answer | An issuer setting per repository; a job that publishes to two repositories needs two |

**Choice:** (a), until Q-VSX-110. Its `handleVersion` and `Host.TrustedPublishing().Audience()` are gone.

### Q-VSX-107 · No setting of the format's own for trusted publishing

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-TRUST — selected from the options below; it stands
until the owner objects.

Context: npm has `npm.trusted_publishing.enabled` and `token_ttl` (R-NPM-022), from before the exchange's own lifetime applied to a
package-bound token.

| Option | For | Against |
|---|---|---|
| (a) None: `ci.exchange.enabled` and an endpoint's surface without `ci_exchange` switch it off; the lifetime is `ci.token.default_ttl` cut by R-CI-016, and a mapping's `max_ttl_seconds` shortens it per job (chosen) | No setting an operator has to find; the lifetime follows the exchange's rules everywhere | An operator cannot switch ovsx's exchange off and leave the generic exchange on |
| (b) `vsx.trusted_publishing.enabled` and `token_ttl` as npm's | The same shape as npm | Two settings no operator asked for; a second lifetime beside the exchange's |

**Choice:** (a). **Applied in the spec:** R-VSX-027.

### Q-VSX-108 · The setup names the pipeline's publish without a token as a second way, with the audience

Status: **Decided by the development agent** on 2026-12-21 in building package VSX-TRUST — selected from the options below; it stands
until the owner objects.

Context: R-UI-067: the plain path first, details on demand. ovsx's tab has the step **Publish** with a token (Q-VSX-101).

| Option | For | Against |
|---|---|---|
| (a) Two snippets under the token's publish, each in a closed fold: a GitHub Actions job and a GitLab CI job, each with the audience `server.base_url` named, rendered only while the exchange is on (chosen) | The token's way stays the plain one; a pipeline's author finds a file to copy; the audience works on every repository (Q-VSX-106) | Two more snippets on ovsx's tab; neither works before an administrator's mapping, which each says |
| (b) A paragraph of the guide alone | Nothing more on the tab | No file to copy |
| (c) The pipeline's way first | The way without a secret | Needs an issuer and a mapping first, which a plain user does not have |

**Choice:** (a). **Applied in the spec:** R-VSX-034, R-API-030. Built: `ovsx.github-actions.publish` and `ovsx.gitlab-ci.publish` of
[setup.go](../../../internal/formats/vsx/setup.go), `SetupData.CIAudience`, the folds of
[clients.ts](../../../web/src/app/features/setup/clients.ts); unit `TestR_VSX_034_APipelinePublishesWithoutAToken`, web unit
`client-setup.spec.ts`.

### Q-VSX-109 · The connection test's probe is the registry's search, so the stage Credential judges the credential

Status: **Decided by the development agent** on 2026-12-22 in building package VSX-CRED — selected from the options below; it stands until
the owner objects. Built: `ProbePath` `api/-/search?size=1` in [remote.go](../../../internal/formats/vsx/remote.go), `ProbeHint` and
`probeRegistry` of [probe_hint.go](../../../internal/formats/vsx/probe_hint.go), a query in a probe path (`probeURL` of
[probe.go](../../../internal/proxy/upstream/probe.go)); unit `TestR_VSX_017_TheHintsNameAMistypedAddress`,
`TestR_VSX_017_TheRegistryStageReadsTheSearchAndAsksTheVersion`, `TestR_VSX_017_TheStageCredentialJudgesAVSXRemotesCredential`,
integration `vsxremote` ([rest_test.go](../../../test/integration/vsxremote/rest_test.go)). Supersedes Q-VSX-113.

Context: the probe was `api/version`, which a Quader repository answers with one constant for every name and every caller (Q-VSX-110). Q-VSX-113
had the stage Registry ask the search with the credential, so against another Quader the stage Credential passed whatever the token, and a
refused one failed a stage later as `vsx_registry_refused` [V]. R-UI-288: each stage says what it learned, a
refused credential is the stage Credential's.

| Option | For | Against |
|---|---|---|
| (a) The probe is `api/-/search?size=1`; the shared stage Credential judges its `401`/`403`; the stage Registry reads its page and asks `api/version`; a probe path may carry a query (chosen) | The refusal fails where it belongs, with its request and answer, and no format code judges it; three requests as before, none asked twice; open-vsx.org answers the search to an anonymous caller, `200`, 1016 bytes [V-live 2026-12-22] | A probe path with a query replaces the URL's own query for this request, as every request of the format does |
| (b) Keep `api/version` as the probe and let the format name a second path the stage Credential asks | The probe stays the version | A new field of the contract and a fourth request; the stage Credential asks twice |
| (c) Keep Q-VSX-113 | Nothing to change | The refusal stays a stage late, under a code of the format |

**Choice:** (a). **Applied in the spec:** R-VSX-017; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024's hint table.

### Q-VSX-110 · `api/version` is one constant answer for every repository and every caller

Status: **Decided by the development agent** on 2026-12-22 in building package VSX-TOKENURL — selected from the options below; it stands
until the owner objects. Built: `routeVersion` of [routes.go](../../../internal/formats/vsx/routes.go) with `versionAnswer` of
[restquery.go](../../../internal/formats/vsx/restquery.go); unit `TestR_VSX_027_TheVersionIsOneConstantAnswerThatTakesTheTokenInTheHeader`,
integration `vsxlocal` and `vsxvirtual` (`publish_test.go`). [ADR-912](../../decisions.md#adr-912--ovsx-sends-its-token-in-the-header-alone-and-a-token-in-the-query-of-a-vs-code-extension-request-is-refused).

Context: ovsx 1.5.0 reads `api/version` with no credential and adds its token as `?token=` to every request that carries one when the
answer fails or names a version below 1.3.0 [V-doc] `registry.ts` `tokenQuery`. From VSX-11 (2026-12-21) the route was a read decided
like every read, so a `private` or `internal` repository answered it `401` and every publish to one put the token into its URL, a PAT and
the exchange's token alike. Quader never read it, and its log redacts `token`; a proxy in front of Quader logs the URL as it came.

| Option | For | Against |
|---|---|---|
| (a) A constant answer (`Route.Constant`), `{"version": "1.5.0"}`, without `maxExtensionSize` and `trustedPublishingAudience` (chosen) | ovsx sends its token in the header to every repository; every name gets the same bytes before any lookup, so an anonymous caller learns nothing of any repository; the mechanism and its checks exist | No size bound in it: ovsx 1.5.0 reads one there only from a registry below 1.3.0 and asks `api/-/size-limit` with its token; no audience (Q-VSX-111); a remote's connection test of a Quader upstream learns nothing of the repository from it, so its probe is the search (Q-VSX-109) |
| (b) The constant to an anonymous caller, the read with the size bound to one with a credential | A reader gets the size bound | The stage reads a credential on a constant route; ovsx sends none there, so no client gets the field |
| (c) As (a), with the audience from the configuration | A job needs no `OVSX_OIDC_AUDIENCE` | A constant answer is made of constant expressions alone (archtest `CheckConstantAnswers`); a configuration value opens that rule for every format |
| (d) The read, answered to an anonymous caller (`Route.AnswersAnonymous`, ADR-550) | The per-repository fields stay | `200` against `404` tells which keys name a repository (Q-VSX-106 (b)) |

**Choice:** (a). **Applied in the spec:** R-VSX-010, R-VSX-027, R-VSX-032; [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-003, Q-REPO-725. Supersedes Q-VSX-106 with Q-VSX-111.

### Q-VSX-111 · The setup names the audience, and `api/version` names none

Status: **Decided by the development agent** on 2026-12-22 in building package VSX-TOKENURL — selected from the options below; it stands
until the owner objects. Built: `SetupData.CIAudience` and the snippets of [setup.go](../../../internal/formats/vsx/setup.go), unchanged;
integration `vsxlocal` (`trusted_test.go`). [ADR-912](../../decisions.md#adr-912--ovsx-sends-its-token-in-the-header-alone-and-a-token-in-the-query-of-a-vs-code-extension-request-is-refused).

Context: ovsx asks its ID token for `--oidcAudience`/`OVSX_OIDC_AUDIENCE`, else `trustedPublishingAudience` of `api/version`, else the
registry URL [V-doc] `trusted-publishing.ts`. A CI issuer allows `server.base_url` and `npm:<host>` by default (R-CI-001); the registry
URL is neither. The constant `api/version` (Q-VSX-110) can name no audience.

| Option | For | Against |
|---|---|---|
| (a) The setup keeps `OVSX_OIDC_AUDIENCE: <server.base_url>` and GitLab's `id_tokens` `aud` (chosen) | An issuer with its defaults takes it; nothing of the configuration in a constant | A job written by hand without it asks for the registry URL and gets `401` |
| (b) The exchange also takes the registry URL of its path as audience | No variable in the job | Overrides the issuer's `allowed_audiences`, which an administrator set |
| (c) The setup drops the variable | One line less | ovsx then asks for the registry URL, which the exchange refuses |

**Choice:** (a). **Applied in the spec:** R-VSX-027, R-VSX-034.

### Q-VSX-112 · A token in the query of a VS Code extension request is refused

Status: **Decided by the development agent** on 2026-12-22 in building package VSX-TOKENURL — selected from the options below; it stands
until the owner objects. Built: `QueryCredential` of [format.go](../../../internal/formats/vsx/format.go), read by
`Dispatcher.QueryCredentialRefused` of [dispatcher.go](../../../internal/api/dispatch/dispatcher.go) and refused in
[stage.go](../../../internal/auth/stage.go); unit `TestR_AUTH_001_ACredentialInTheQueryIsRefusedBeforeAnyIsRead`,
`TestR_AUTH_001_AQueryCredentialIsNamedBelowThePrefixOfTheFormatThatDeclaresIt`,
`TestR_VSX_027_TheStageRefusesOvsxsQueryTokenExceptOnABastionsForward`, integration `vsxlocal`. [ADR-912](../../decisions.md#adr-912--ovsx-sends-its-token-in-the-header-alone-and-a-token-in-the-query-of-a-vs-code-extension-request-is-refused).

Context: ovsx still adds `?token=` where it cannot read `api/version` (H-4684). No other client of the format sends a credential in the
query: code-server sends a header, VSCodium, Kiro, Theia and `ovsx get` none (R-AUTH-001's table). Ignored, a token in the URL fails
nothing, so nobody learns it leaked.

| Option | For | Against |
|---|---|---|
| (a) `401 credentials_required` with the challenge before any credential is read, on an endpoint that admits anonymous requests; a Bastion's forward and a closed endpoint are decided by their header (chosen) | The token in the URL never authenticates and is not looked up; the publish fails where its user sees it, with the sentence that says what to do | The request has reached a proxy's log already (H-4684); the two exceptions leave ovsx's query there (H-4685) |
| (b) Ignored, as before | Nothing fails | The leak stays silent |
| (c) Refused everywhere | One rule | On a closed endpoint `api/version` is `401` (Q-REPO-724), at a Bastion of it too, so ovsx always adds the query there: no publish would pass |

**Choice:** (a). **Applied in the spec:** R-VSX-027; [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-001;
[architecture.md](../architecture.md) Q-ARCH-1505.

### Q-VSX-113 · The stage Registry asks the registry's search with the remote's credential

Status: **Superseded** on 2026-12-22 by [Q-VSX-109](#q-vsx-109--the-connection-tests-probe-is-the-registrys-search-so-the-stage-credential-judges-the-credential):
the search is the probe, so the stage Credential judges the credential; `vsx_registry_refused` is gone and `vsx_registry_absent` is a
hint of the stage Format. A query in the stages' `Fetch` ([probe_own.go](../../../internal/proxy/upstream/probe_own.go)) stays.

Context: the connection test's probe is `api/version`. A Quader repository answers it with one constant for every name and every caller
(Q-VSX-110), so against a Quader address the stages Credential and Registry passed whatever the repository and the credential were, and a
missing repository passed the stage Extension too, whose JSON `404` reads as "not held" (Q-VSX-67). R-UI-288 wants each stage to say what
it learned.

| Option | For | Against |
|---|---|---|
| (a) The stage Registry asks `api/-/search?size=1` with the remote's credential: Open VSX's page passes and names `extensionsListed`; `401`, `403` fail with `vsx_registry_refused`, `404`, `410` with `vsx_registry_absent`, each with its request and answer (chosen) | Every Open VSX registry answers its search to whoever may read it [V-doc], and a Quader repository answers it itself; one small request | One request more for every test; the stage Credential still passes on a Quader address, whose probe is the constant |
| (b) `api/-/size-limit` | A Quader repository answers it itself | It needs `deploy`, which a remote's account rarely has; open-vsx.org answers it only to a publisher's token |
| (c) The probe path itself a route of the repository | The stage Credential judges the credential | A probe path carries no query, so the search would ask open-vsx.org's default page of 18 hits; the version would need a request of its own |
| (d) The stage Extension tells Quader's `repository_not_found` from Open VSX's `404` | No request more | Reads one product's error code; a wrong credential on a public repository still passes |

**Choice:** (a), until Q-VSX-109.

### Q-VSX-114 · Open VSX's pre-release flag makes a version a pre-release everywhere

Status: **Decided by the development agent** on 2026-12-22 in building package PRE-MARK — selected from the options below; it stands
until the owner objects. Built: `prereleaseFlag` of [view.go](../../../internal/formats/vsx/view.go) declared in
[format.go](../../../internal/formats/vsx/format.go), `joinVersion` of [hooks.go](../../../internal/formats/vsx/hooks.go) and the copy of
[copy.go](../../../internal/formats/vsx/copy.go) hand it in `NewVersion.Prerelease`
([architecture.md](../architecture.md) Q-ARCH-1507). Tests: kit checks 11 and 22 over the fixture's flagged `1.4.0`, integration
`vsxremote`.

Context: `1.5.1` with `preRelease` showed **Pre-release** on its page, but not in the lists, and it was the latest version and a download
without pre-releases took it (H-4607, now closed). The editors offer such a version on their pre-release channel [I].

| Option | For | Against |
|---|---|---|
| (a) Either fact makes a pre-release, stored with the version (chosen) | The lists, the filter, the latest, the page and a download's bounds say what the editors do | One flag more in the row's meaning |
| (b) The number alone | Nothing to build | The page and the lists disagree; a flagged version is called latest |
| (c) The flag alone | Open VSX's own word | `1.2.0-beta.1` would be stable, unlike every other SemVer format |

**Choice:** (a). **Applied in the spec:** R-VSX-003, R-VSX-025.

### Q-VSX-115 · The `.vsix` that creates a version decides its flag

Status: **Decided by the development agent** on 2026-12-22 in building package PRE-MARK — selected from the options below; it stands
until the owner objects. Built: `commitPublish` and `commitFill` of [hooks.go](../../../internal/formats/vsx/hooks.go).

Context: Quader keeps one row per version, Open VSX one per version and platform; each `.vsix` carries its own flag.

| Option | For | Against |
|---|---|---|
| (a) The `.vsix` that creates the version decides; a later platform joins as it is (chosen) | One write, at the version's creation; ovsx publishes the platforms of a version with one flag [I] | A version whose platforms disagree shows the first one's |
| (b) Any platform's flag makes it a pre-release | No platform's word is lost | An update of the stored flag at every join, for a case no publisher's tool makes |

**Choice:** (a). The facts of each platform keep their own flag. **Applied in the spec:** R-VSX-003.

### Q-VSX-116 · The exposure's versions wait for a decision point that reads the stored flag

Status: **Decided by the development agent** on 2026-12-22 in building package PRE-MARK — selected from the options below; it stands
until the owner objects. Built: the refusal of `PrereleaseFlag` beside `Exposure.Versions` in
[catalog.go](../../../internal/formats/catalog/catalog.go). Test: `TestR_REPO_003_RegisterRefusesAMalformedEntry`.

Context: `catalog.Versioning.Prerelease` answers by the number alone. VSX has no exposure adapter today: a rule on a VSX repository is
refused and an endpoint with rules shows none of it, so no rule let a flagged version through. The planned exposure (VSX-4, VSX-5) would
have, under a rule without pre-releases.

| Option | For | Against |
|---|---|---|
| (a) `Register` refuses the flag with `Exposure.Versions` until the decision point reads the stored flag (chosen) | A rule can never expose what the lists call a pre-release | The exposure's versions of VSX need that work first |
| (b) Leave it to the exposure's package | Nothing now | The leak returns silently with it |

**Choice:** (a). **Applied in the spec:** R-VSX-003.

### Q-VSX-118 · A `.vsix` unpacks to the `package.json` Quader checked

Status: **Decided by the development agent** on 2026-12-23 (package SRF-VSX-1) — selected from the options below; it stands until the
owner objects. Built: `open`, `unpacksAsNamed`, `readPackage` and `readManifest` of [vsix.go](../../../internal/formats/vsx/vsix/vsix.go).

Context: the editor takes who an extension is from the unpacked `package.json`. A later entry under another spelling replaced it there
(Client behaviour), and `Publisher` after `publisher` won in Quader's reading alone, so a file could pass as one publisher's and run as
another's (SR-058, SR-238).

| Option | For | Against |
|---|---|---|
| (a) No two names of a `.vsix` may differ only in letter case | One rule | Misses the missing slash, the backslash and the Unicode Path field, which need no disk that ignores case; refuses harmless files |
| (b) The two members have one spelling (Q-ARCH-1586), and an entry lands where its name says (chosen) | Exactly the two files the checks rest on, by the editor's own reading | One rule that is the editor's own |
| (c) Only the comparison of the editor before an install from a gallery | Nothing to build | None for an install from a file |

**Choice:** (b).

| Refused | Because |
|---|---|
| Another spelling of `extension/package.json`, of `extension.vsixmanifest` or of the folder `extension` | Q-ARCH-1586 |
| A top-level name that begins with `extension` and is neither `extension.vsixmanifest` nor below `extension/` | The editor drops `extension` and keeps the rest |
| `extension/.vsixmanifest` | The editor writes the manifest there; `vsce` packs no such file |
| `publisher`, `name`, `version` or `engines` twice in `package.json`; two `Metadata` or two `Identity` elements | Two readers may take different ones |

`package.json` is read by exact names, as the editor reads it: `Publisher` beside `publisher` counts for nothing. A spelling the editor
was not seen to follow, such as a dot at the end, is refused too. The documents a manifest names (readme, icon) are only shown and are not
held to one spelling. Run once over 30 popular extensions of open-vsx.org on 2026-12-23 (11 to 4,906 entries): these rules refuse none, and
the names cost at most 6.4 ms. The largest `package.json` among them holds 1.07 MiB (Q-VSX-4430).

**Applied in the spec:** R-VSX-014, R-VSX-028.

### Q-VSX-119 · A search and a query take an offset of at most 2,147,483,647

Status: **Decided by the development agent** on 2026-12-23 (package SRF-VSX-1) — selected from the options below; it stands until the
owner objects. Built: `maxOffset` of [restquery.go](../../../internal/formats/vsx/restquery.go).

Context: `offset` had no upper bound, and its sum with `size` overflowed near the largest integer: `500` and a stack in the log (SR-199).

| Option | For | Against |
|---|---|---|
| (a) `400` "offset: parameter must not exceed 2147483647" (chosen) | The wording and the check `size` has; the bound of the gallery's page number | A number no list reaches is refused instead of answered empty |
| (b) Cut the sum in both pagers | An empty page for any number | The number still goes to the upstream of a remote |

**Choice:** (a). An offset within the bound and past the end is an empty page with the total.
**Applied in the spec:** R-VSX-010.

### Q-VSX-780 · A page of an upstream's versions holds at most the 100 entries asked for

Status: **Decided by the development agent** on 2026-12-25 (package SRL-VSXPAGE-1) — selected from the options below; it stands until the
owner objects. Built: `readPage` of [documents.go](../../../internal/formats/vsx/documents.go).

Context: a remote asks for 100 entries a page and took any number. An entry of three bytes is an object of about 500 in memory, and each
entry is a statement of the page's transaction, so one answer within the byte bound could take a replica's memory (SR-232).

| Option | For | Against |
|---|---|---|
| (a) Read the list entry by entry and refuse entry 101 before it is decoded (chosen) | Bounds the memory and the statements at the one reader every caller uses | A registry that ignores `size` and sends all at once does not work through a remote; none is known |
| (b) Count after the whole page is decoded | One line | The memory is spent when the count is taken |

**Choice:** (a). The refusal is the `502` of an answer that is no document of its kind, with the bound `upstream_list_entries`, so a
download names the bound as Quader's and does not retry it (R-CUR-034). `offset`, `totalSize` and `extensions` are read by their exact
names, and one named twice makes the page unreadable. What one entry holds in its own lists is not counted.
**Applied in the spec:** R-VSX-012, R-VSX-013.

### Q-VSX-1690 · A search with a word that is a protected extension ID is not sent

Status: **Decided by the development agent on 2026-12-25** (package SRL-SEARCHGUARD-1) — selected from the options below; it stands until
the owner objects.

Context: the search guard (R-CUR-002) was asked only through a virtual repository (Q-VSX-96), and only for the whole text. The two
searches of a remote addressed directly, the gallery's and `api/-/search`, sent their text as typed.

| Option | For | Against |
|---|---|---|
| (a) The search's words become a member of `formats.Query`, and the host asks the guard | No call in the format | A change of the format contract for what an existing call does |
| **(b) The format asks `Resolver.KeepsAway` before it queries, as the virtual search does (chosen)** | An existing call; the answer both handlers give without their upstream | A new format has to make the call, which kit check 23 finds |

**Choice:** (b), both searches ask the guard for each word. The text and the category are read word by word, `acme.secret tools` as `acme.secret` and `tools`, on the remote and
through a virtual repository. A word that is no extension ID keeps nothing away. A kept search is an empty page on the remote; through a
virtual repository the member adds nothing.

**Applied in the spec:** R-VSX-010, R-VSX-012, R-VSX-031; [remote-curation.md](../remote-curation.md) Q-CUR-1350. Code: `keptAway` of
[restsearch.go](../../../internal/formats/vsx/restsearch.go), asked by [gallery.go](../../../internal/formats/vsx/gallery.go) and
[virtualsearch.go](../../../internal/formats/vsx/virtualsearch.go). Tested by `TestR_VSX_012_ASearchForAProtectedExtensionStaysHere` and
`TestR_VSX_031_ASearchIsOneWindowOverTheMembers`.

### Q-VSX-2800 · A window that reaches the end counts the hits it lists

Status: **Decided by the development agent on 2026-12-25** (package SRF-CARGOTOTAL-1) — selected from the options below; it stands until
the owner objects.

Context: through a virtual repository `TotalCount` and `totalSize` were the sum of the members' counts, also of the hits the page leaves out:
a search that found one claimed extension answered no hit and a count of 1.

| Option | For | Against |
|---|---|---|
| **(a) A window that reaches the end of the members' hits counts none it leaves out; an earlier one states the sum (chosen)** | An empty answer says 0; a client that pages by the count still reaches every hit | An earlier window counts hits it does not list |
| (b) Every window takes out what it leaves out | One rule | An editor reads as many pages as the first count says, and would miss the last hits |
| (c) Each page is filled from the upstream until it is whole | Exact pages | Every page reads the upstream from its start |

**Choice:** (a). The hits of a local member are counted after each was decided, as before (Q-VSX-88).

**Applied in the spec:** R-VSX-031. Code: `virtualHits.count` of [virtualsearch.go](../../../internal/formats/vsx/virtualsearch.go). Tested
by `TestR_VSX_031_ASearchIsOneWindowOverTheMembers` (unit).

### Q-VSX-4430 · A `package.json` of a `.vsix` may hold 4 MiB

Status: **Decided by the development agent on 2026-12-25** (package BUNDLE-RATIO-1) — selected from the options below; it stands until
the owner objects.

Context: `package.json` and the manifest were held to 1 MiB each. An extension's commands, menus and settings stand in its `package.json`:
GitLens 2026.12.230408 of open-vsx.org has one of 1,118,706 bytes, so it could be neither published nor fetched through a remote. Read
from 30 popular extensions of open-vsx.org on 2026-12-23 [V]: the next largest `package.json` holds 334,941 bytes, the largest
`extension.vsixmanifest` 7,414.

| Option | For | Against |
|---|---|---|
| **(a) 4 MiB for `package.json`; 1 MiB stays for the manifest and for each document it names (chosen)** | Takes the largest seen with 3.7 times its size to spare; only the member that needs it gets it | Two bounds |
| (b) 4 MiB for every member | One number | A readme or icon of 4 MiB is held in memory for a page; no manifest comes near 1 MiB |
| (c) `package.json` read as a stream, only the members needed | No bound on its size | The identity must be known to stand once in it (Q-VSX-118), so all of it is read anyway |

**Choice:** (a). The ratio of the entry and the JSON reader's 64 levels and 2,000,000 values stay. A crafted `package.json` costs up to 20
times its size in memory while it is read (79 MiB for 4 MiB; GitLens 6 MiB) [V], so 20 times its size is
charged to the replica's memory guard before it is read (Q-ARCH-1080): without room the request waits, then is `503` `server_busy`.

**Applied in the spec:** R-VSX-014, R-VSX-028, architecture.md R-ARCH-028. Code: `MaxPackage` and `packageJSON` of
[vsix.go](../../../internal/formats/vsx/vsix/vsix.go). Tested by `TestR_VSX_014_AnExtensionWithManyCommandsIsRead` and
`TestR_VSX_014_AMemberAboveItsBoundCarriesTheBound` (unit).

### Q-VSX-9660 · A remote's upstream keys say who may sign, and the preset carries Open VSX's

Status: **Decided by the development agent on 2026-12-26** (package GAP-35) — selected from the options below; it stands until the owner
objects.

Context: the check of R-VSX-015 took the key from the upstream it checks, so an upstream that is taken over signs with a key of its own.
RPM, Debian, apk and Hex remotes hold their upstream's keys as a setting. The key of open-vsx.org was read once, on 2026-12-21, for one
extension [V-live]; that every version there is signed with it is not measured [I]. A registry of an organization's own has its own key,
and one that signs nothing has none.

| Option | For | Against |
|---|---|---|
| **(a) An optional setting `upstreamKeys`; where it holds keys, a listed signature has to verify with one of them; the preset fills in open-vsx.org's (chosen)** | A new remote of Open VSX trusts one key from the start; a registry of another key, or of none, works as before | A new key of open-vsx.org stops new versions until it is added; the test and the refusal name it |
| (b) The first key seen is kept | No setting to fill | Trusts whoever answers first; a changed key still needs a person |
| (c) The setting is required | No remote without keys | A registry that signs nothing could not be a remote |
| (d) With keys, a version without a signature is refused too | An upstream could not leave the signature out | Refuses what Open VSX published before it signed (Q-VSX-14) |

**Choice:** (a). Up to 8 keys, so a new key stands beside the old one for a while. The key's ID is not compared, only the key itself. What
the remote stored before stays served, and the store checks a stored signature with the setting's keys and the one the remote stored.
A URL that leaves the preset takes its key out of the form, and a create with the preset's URL stores it (R-REPO-062).

**Applied in the spec:** R-VSX-015, R-VSX-016, H-4433, H-4580, signatures.md R-SIG-006. Code: `ParseKeys` and `VerifyAny` of
[sigzip.go](../../../internal/formats/vsx/sigzip/sigzip.go), `checkSignature` of [fill.go](../../../internal/formats/vsx/fill.go),
[validate_vsx.go](../../../internal/repository/validate_vsx.go). Tested by `TestR_VSX_015_OnlyAnUpstreamKeySignsAVsix` (unit) and
`vsxremote` (`fill_test.go`).

### Q-VSX-9661 · A redirect leads only to the upstream's host and its extra hosts

Status: **Decided by the development agent on 2026-12-26** (package GAP-35) — selected from the options below; it stands until the owner
objects. Supersedes [Q-VSX-48](#q-vsx-48--the-redirect-to-the-content-host-follows-the-platforms-rule-for-every-remote).

Context: a remote followed a redirect to any host the egress rules admit, so an upstream could have Quader ask a host nobody named.
R-REPO-039 lets a format hold redirects to fewer hosts. open-vsx.org redirects its files to `openvsx.eclipsecontent.org` alone [V-live],
which the preset lists.

| Option | For | Against |
|---|---|---|
| **(a) A fact of the format, `RedirectsHeldToHosts`; the outbound client refuses the hop before it is sent (chosen)** | One rule for metadata, files, the connection test and the mirror; another format can declare it | A registry that moves its content host needs the new host as an extra host |
| (b) A check in the format after the answer | No change of the contract | The foreign host was asked already |
| (c) The rule for every format | One rule | Registries that redirect to object storage under changing names would fail |

**Choice:** (a). A registry whose files stand on another host, such as another Quader that answers with signed storage links, needs that
host among the remote's further hosts; the refusal and the connection test name it.

**Applied in the spec:** R-VSX-012, repositories-and-proxy.md R-REPO-039. Code: `RedirectsHeldToHosts` of
[catalog.go](../../../internal/formats/catalog/catalog.go), `build` of [clients.go](../../../internal/proxy/upstream/clients.go). Tested by
`TestR_VSX_012_ARedirectLeadsOnlyToTheUpstreamAndItsExtraHosts` (unit).

### Q-VSX-9662 · The release age has exceptions by exact extension ID

Status: **Decided by the development agent on 2026-12-26** (package GAP-35) — selected from the options below; it stands until the owner
objects.

Context: a fix that an organization needs at once was reached only by lowering the release age for the whole repository.

| Option | For | Against |
|---|---|---|
| **(a) A list of exact IDs in the advanced settings (chosen)** | One extension passes, every other waits; the list shows who was let through | An entry stays until somebody removes it |
| (b) Patterns such as `redhat.*` | A publisher in one line | Lets through names the publisher has not published yet, which a taken-over account would use |
| (c) One version of one extension | The narrowest | A new entry for each fix; an editor needs the version now, not after a second setting |

**Choice:** (a), at most 256 IDs, compared folded as every ID is (Q-VSX-21).

**Applied in the spec:** R-VSX-022, R-VSX-018. Code: `releaseAges` of [releaseage.go](../../../internal/formats/vsx/releaseage.go). Tested
by `TestR_VSX_022_AYoungVersionIsNotListedNotFetchedAndAnswers404` (unit).

### Q-VSX-9663 · The connection test reads the signing key and offers it

Status: **Decided by the development agent on 2026-12-26** (package GAP-35) — selected from the options below; it stands until the owner
objects.

Context: a remote whose keys do not fit its registry passes a test that asks only documents, and then refuses every download.

| Option | For | Against |
|---|---|---|
| **(a) A stage of its own, **Signing key**, that reads the key as a fill does, fails where it is none of the remote's, and offers it (chosen)** | The mismatch shows before the repository is saved, with the fingerprint to compare and one click to take the key, as RPM's (Q-RPM-95) | One request more, two where the registry lacks `redhat.vscode-yaml` |
| (b) A fact of the stage Extension API | No stage more | A failure of the key reads as a failure of the API |
| (c) Nothing | No request | The first editor finds it |

**Choice:** (a). The offer adds the key to those the remote has. A remote without keys passes and shows the key's ID.

**Applied in the spec:** R-VSX-017, repositories-and-proxy.md R-REPO-065. Code: `probeSigningKey` of
[probe_hint.go](../../../internal/formats/vsx/probe_hint.go). Tested by
`TestR_VSX_017_TheSigningKeyStageHoldsTheRegistrysKeyToTheUpstreamKeys` (unit).

### Q-VSX-16920 · A replica keeps the zip directories of the `.vsix` files read last

Status: **Decided by the development agent on 2026-12-27** (package GAP-62) — selected from the options below; it stands until the owner
objects.

Context: a web resource, a local version's document and an extension's page each read members of a stored `.vsix`. Each read the zip
directory and the header of every file again, for an archive of many small files almost the whole archive.

| Option | For | Against |
|---|---|---|
| **(a) The checked directory in a registered cache of the replica, by the SHA-256 of the `.vsix` (chosen)** | The next member costs one ranged read; a digest's directory never changes, so nothing is invalidated; the memory guard counts it | Each replica reads it once; requests that open an archive at the same time each read it |
| (b) The directory in PostgreSQL, written at the fill | One reading for all replicas | A row of up to megabytes per `.vsix`, most of which no browser asks for |
| (c) The members unpacked at the fill | Plain reads | Refused in Q-VSX-53 |

**Choice:** (a): at most 16 MiB on a replica, each directory for at most an hour after it was read. Every request still passes the item's
checks and the delivery rules; the cache decides nothing. A member's bytes are held to the checksum the directory names.

**Applied in the spec:** R-VSX-008, R-VSX-025, [architecture.md](../architecture.md) R-ARCH-018's list. Code: `ZipDirectory` of
[zipkept.go](../../../internal/formats/untrusted/zipkept.go), `OpenStored` of [stored.go](../../../internal/formats/vsx/vsix/stored.go),
`vsx_zip_directories` of [directories.go](../../../internal/formatdata/vsx/directories.go). Tested by
`TestR_VSX_008_AStoredVSIXsDirectoryIsReadOnce` (unit).

### Q-VSX-16930 · The list of an extension's versions is a page of the kept versions, without aliases

Status: **Decided by the development agent on 2026-12-27** (package GAP-62) — selected from the options below; it stands until the owner
objects.

Context: `ovsx get -v <range>` asks `api/{ns}/{ext}/versions` where no key of `allVersions` satisfies the range [V-doc]. The shape is Open
VSX's `VersionsJson` as known when this was built [I]; it was not compared with an answer of open-vsx.org.

| Option | For | Against |
|---|---|---|
| **(a) From the rows, through the caller's view, each version once with its document's URL, in pages (chosen)** | No request of its own to the upstream; hides what every other answer hides | A caller that wants all of a long list asks for several pages |
| (b) Passed through to the upstream | The upstream's own answer | Names versions the rules hold back, with the upstream's URLs; a local has no upstream |
| (c) With `latest` and `pre-release`, as `allVersions` has them | One shape for both | `totalSize` would count names that are no versions |

**Choice:** (a). An extension of which the view keeps nothing answers as its document does, with the refusal's reason.

**Applied in the spec:** R-VSX-002, R-VSX-010. Code: `handleVersions` of [restquery.go](../../../internal/formats/vsx/restquery.go),
`restVersions` of [restrender.go](../../../internal/formats/vsx/restrender.go). Tested by
`TestR_VSX_010_TheVersionsOfAnExtensionAreListedFromTheRows` (unit), the kit, `vsxremote` and `vsxlocal`.

### Q-VSX-31060 · A remote without a copy answers no file inside a `.vsix` it does not hold

Status: **Decided by the development agent on 2027-01-02** (package SRF-PASSTHROUGH-2) — selected from the options below; it stands until
the owner objects. R-VSX-008, R-VSX-014. Built: `storedVSIX` and `storesNone` of [assets.go](../../../internal/formats/vsx/assets.go). Tests:
`TestR_VSX_008_ARemoteWithoutACopyReadsNoMemberOfAVSIX`, kit check 32 in `TestR_VSX_001_Conformance` (unit).

Context: with `cache.storeArtifacts: false` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044) a remote stores no
`.vsix`. The web resources of an extension, and the manifest of a version for which the upstream lists none, are read out of the stored one.

| Option | For | Against |
|---|---|---|
| (a) `404`, before anything is fetched; a `.vsix` stored earlier serves its members (chosen) | Installing an extension works in every editor; no archive crosses the network for one file | An editor in a browser cannot load an extension's files from such a remote |
| (b) The `.vsix` is fetched for each member and read in memory | Everything answers | An archive of up to hundreds of megabytes for each of an extension's files |
| (c) The format refuses the mode | Nothing to answer differently | A remote loses the mode for what most editors never ask |

**Choice:** (a). The settings page says so beside the box ([api-and-ui.md](../api-and-ui.md) Q-UI-2177). A stored `.vsix` whose object is
lost answers its own `503` and is not fetched again for a member.

**Applied in the spec:** R-VSX-008, R-VSX-014, [repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-595.

## What this does not cover

### H-4431 · Editors without a credential read only public repositories

Component: authentication (R-VSX-006). Subject: VSCodium, Kiro, Theia, ovsx's reads, and Devin Desktop unless it sends one. **Live**: an
organization's gallery for them is `public`; who reaches it is decided by the endpoint and its exposure, not by a token.

### H-4432 · The editors check no signature of what Quader serves

Component: signatures (R-VSX-015). Subject: every editor of R-VSX-004. **Live**: the check is Quader's at the fill; a `.vsix` is held to its
SHA-256 in storage, and no editor checks it again.

### H-4433 · Versions from before Open VSX signed are unsigned

Component: the fill (Q-VSX-14). Subject: older versions on open-vsx.org, and any version an upstream lists without a signature, also on a
remote with upstream keys (Q-VSX-9660). **Live**: they are checked by identity and digest alone and shown with **No signature**, so an
upstream that is taken over can leave the signature of a new version out. The release age and the delivery rules hold it back.

### H-4436 · Kiro, Devin Desktop and Theia read no control manifest

Component: R-VSX-023. **Live** for them: an extension Quader blocks after it was installed stays installed there; its updates are refused.

### H-4437 · An editor installs a pack's other members

Component: R-VSX-021. Subject: an extension pack of which one member is blocked. **Live**: the editor installs the members that are
delivered and reports the one that fails; Quader cannot make the editor refuse the pack as a whole.

### H-4440 · A search needs the upstream

Component: R-VSX-007 (Q-VSX-10). **Live** while the upstream is unreachable: the extensions view finds nothing, while installs and update
checks of known extensions are answered from rows.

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

### H-4446 · A local `.vsix` carries no registry signature

Component: R-VSX-028 (Q-VSX-29). Subject: every version of a local repository. **Live** since
VSX-11: `ovsx verify <id> --registryUrl <repo>` answers "is not signed by the registry - there is nothing to verify." [V-doc], and a remote
of another Quader stores the version with **No signature**. The receipt attestation of stage 2 is the evidence of what Quader received; no editor
checks either (H-4432).

### H-4447 · A publisher blocked in a remote member stays installed where a local member uses its namespace

Component: the virtual's control manifest (R-VSX-033, Q-VSX-32). Subject: a publisher `<ns>` that a remote member blocks by `<ns>.*` while
a local member of the same virtual holds or claims names below `<ns>.`. **Live** since VSX-12 in such a virtual: the
manifest does not name the publisher, so VSCodium and code-server do not remove what they installed of it from the remote; its downloads
and updates are refused.

### H-4448 · Open VSX's publish checks are not a local's

Component: R-VSX-028. Subject: Open VSX 1.5.0's checks at a publish (secrets by gitleaks rules, similar names, namespace ownership,
blocklists, malicious zips, the classes of `scanning/` [V-doc]). **Live** since VSX-11: a local's publish runs the untrusted reader, the
identity's checks and, after the commit, the malware gate and OSV's records alone, so a `.vsix` with a leaked secret in it, or a name made
to look like another's, is stored. ovsx's trusted publishing is served since VSX-TRUST (R-VSX-027).

### H-4684 · ovsx puts its token into the URL where it cannot read `api/version`

Component: R-VSX-027. Subject: ovsx 1.5.0 adds `?token=<token>` beside the header when its read of `api/version` fails [V-doc]
`registry.ts`: a network error, a timeout, a proxy that refuses the path. **Live**, narrowed by Q-VSX-112: Quader refuses that request with
`401` and looks the token up nowhere, but a proxy in front of Quader has logged the URL with it. What helps: rotate a PAT that was sent so;
the exchange's token lives minutes.

### H-4685 · Behind a Bastion and on a closed endpoint ovsx still puts its token into the URL

Component: R-VSX-027, Q-VSX-112. Subject: an endpoint with `auth.anonymous: false` answers `api/version` `401` (Q-REPO-724), and so does a
Bastion of an installation whose default endpoint is such a one; a Bastion's replica before its first handshake answers it `503`. ovsx then
adds `?token=` to its publish. Every other Bastion answers `api/version` itself ([R-BAS-019](../bastion.md#r-bas-019--credentials-at-the-bastion)), and ovsx
sends the header alone. **Live**: the stage does not refuse such a request on a closed endpoint, so the publish works and is decided by its
header; a Bastion refuses it as every write. The token reaches the URL a proxy or the Bastion sees, and Quader's request log redacts it.
The owner left it so on 2026-12-22 ("Option B, wir sind nicht verantwortlich für schlecht konfigurierte Reverse-Proxys oder schlecht konfiguriertes Logging", [decisions.md](../../projektplan/decisions.md#2026-12-22--ovsxs-token-in-a-url-stays-the-clients-behind-a-bastion-and-on-a-closed-endpoint)): what a proxy in front or a log keeps of a URL is its operator's to configure. On a closed endpoint nothing
ends it short of a header ovsx sends before it knows the version.

### H-4678 · ovsx's hint after a refused exchange names a page Quader does not have

Component: R-VSX-027, R-VSX-034. Subject: on a refused exchange ovsx prints the answer's `error` and a hint to register the publisher at
`<registry>/user-settings/trusted-publishers` [V-doc] `trusted-publishing.ts`, a page of open-vsx.org's web interface; on Quader that URL
is a `404`. **Live**: the error itself names the reason where `ci.exchange.expose_reason` is on, the guide and the setup say the mapping
is the trust, and **Test with claims** of a project's CI identity shows which leaf failed.

### H-4577 · A publisher blocked but for one extension stays installed

Component: the control manifest (R-VSX-023, Q-VSX-60). Subject: a remote whose rules block `<ns>.*` and allow an extension below
`<ns>.`, an extension blocked whose one version is allowed, and a section of another shape than `<ns>.*` (`acme.legacy-*`, `*`), and the
mode `onlyAllowed`. **Live** for such a remote: the manifest names neither the publisher nor the extensions the pattern or the mode keeps
from delivery, so VSCodium and code-server do not remove what they installed of them; their downloads and updates are refused.

### H-4579 · The release age is the upstream's word

Component: R-VSX-022 (Q-VSX-61). Subject: a version whose upstream `timestamp` lies in the past. **Live** for every remote: an upstream
that is taken over, or a registry that writes an old `timestamp` for a new version, passes the version at once; the release age counts
from `seen_at` only where no `timestamp` is written. A `timestamp` in the future holds the version back until it is past and then the
setting's days.

### H-4580 · A signature whose key is added as an anchor later stays No key

Component: the store's check of `openvsx-ed25519` (R-VSX-015, Q-VSX-66, Q-VSX-70). Subject: a `.vsix` whose signature read **No key**.
**Live** for every remote: a key the remote stores later has the signature checked again (Q-VSX-70), as a change of its `upstreamKeys` does
([Q-SIG-80720](../signatures.md#q-sig-80720--a-change-of-a-remotes-upstream-keys-has-its-signatures-checked-again)), but an Ed25519 anchor added later does
not decide it again, since pure Ed25519 keeps no digest for the trust step to check against (R-SIG-012).

### H-4581 · An extension's readme and icon show once its `.vsix` is stored

Component: the view (R-VSX-025, Q-VSX-72). Subject: a remote's version no client fetched yet. **Live** for every remote: its page shows
the facts of the upstream's document, but no readme and no icon until a `.vsix` of the version is stored.

### H-4582 · No Used by

Component: the view (R-VSX-025). Subject: every extension. **Live**: the page does not list the extensions whose pack or dependencies
name this one.

### H-4626 · code-server reads a private repository's control manifest without its token

Component: the control manifest (R-VSX-023) and code-server's setup (R-VSX-024). Subject: code-server 4.151.0 against a `private` or
`internal` repository. **Live** for every such repository: code-server sends `authorizationHeaderToken` with the gallery's requests but not
with its read of `controlUrl` [V-run: the e2e set's records, `GET vscode/control` `401` without a credential], so it never learns of a
blocked extension and does not remove one it installed before the block. Its downloads and updates of the extension are refused all the
same (R-VSX-021).

### H-4637 · A search of a local reads every extension it finds

Component: the search over rows (R-VSX-030, Q-VSX-88). Subject: a local repository. **Live**: a search without a text reads the ID, the
name and the date of every extension the repository holds, and the regular expression of a text is matched against each of them without
an index. It costs nothing worth naming at tens or hundreds of extensions;
what makes it real is a local of many thousands.

### H-4638 · An administrator cannot put a local extension on the control manifest

Component: the local's control manifest (R-VSX-023, R-VSX-030). Subject: an extension of a local repository. **Live**: the manifest lists
it once every version carries an open finding of a malicious package. An extension whose name a claim covers, as the auto claim of a first
publish does, is matched against no public advisory unless `matchPublicAdvisories` is `always`. No rule of the repository blocks a local
extension, so an administrator who wants an editor to remove one has no way to put it on the list. Deleting it stops new installs and
leaves the installed ones.

### H-4647 · A stored version a member holds back keeps its `.vsix` and loses its documents in a virtual

Component: a version's files through a virtual (R-VSX-031, Q-VSX-94). Subject: a version a remote member stored before its release age
held it back. **Live** in a virtual over such a remote: the `.vsix` is served, as the remote itself serves it (R-VSX-022), while its
`.sha256`, its documents and its web resources answer `404`, since the merge does not list the version. An editor asks for neither before
the version is listed.

### H-4648 · A version that comes of age appears in a virtual once its merge expires

Component: the merge kept (R-VSX-033, Q-VSX-93). Subject: a version whose release age ends while the merged document is kept. **Live**: the
remote lists it at once, the virtual when the entry expires: after the virtual's `mergedMetadataTtlSeconds`, two hours by default, or the
member's metadata period, whichever ends first. A change of the setting or of a rule drops the entry at once.

### H-4674 · A registry that reads no credential on its search passes any credential

Component: the connection test (R-VSX-017, Q-VSX-109). Subject: a remote of open-vsx.org, or of another Open VSX that serves its reads
to everyone, with a token set. **Live**: open-vsx.org answers the search `200` with the same page to an anonymous caller and to a wrong
Bearer token [V-live 2026-12-22], so the stage Credential passes a token the registry never reads; the remote's reads work, for they need
none. A Quader repository that the token may not read answers `404`, as for one that does not exist, so the test fails the stage Format
with `vsx_registry_absent`, not the stage Credential: the installation names no repository's existence to who may not read it.

### H-5304 · A remote without a copy answers no manifest its upstream does not list

Component: the asset and file routes of a version's documents (R-VSX-008, R-REPO-044,
[Q-VSX-31060](#q-vsx-31060--a-remote-without-a-copy-answers-no-file-inside-a-vsix-it-does-not-hold)). Subject: a version for which the
upstream names no manifest among its files, on a remote with `cache.storeArtifacts: false`. **Live** for such a remote; dormant with the
default, which stores the `.vsix` and reads the manifest from it. The manifest answers `404`, and so do the web resources of every version;
the `.vsix` itself is delivered and checked, and a `.vsix` stored before the box was cleared serves both as before. What ends it: the box
**Keep a copy of every downloaded artifact**.
