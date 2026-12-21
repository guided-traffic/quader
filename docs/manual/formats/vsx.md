# VS Code extensions

Publish your own extensions for the editors built on VS Code's code, and fetch Open VSX's through Quader.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Remote | Open VSX's extensions, or another Open VSX registry's; what a client fetched stays | the repository's URL |
| Local | the extensions your team publishes | the repository's URL |
| Virtual | not offered yet | |

A package is the extension's ID, `<namespace>.<name>`, such as `redhat.vscode-yaml`; its case does not matter. A version has one `.vsix`
per target platform (`universal`, `linux-x64`, `darwin-arm64`, …).

## What works today

| Act | State |
|---|---|
| the editors' gallery: install, a pinned version, updates, search, details | works; tried with code-server 4.151.0 |
| Open VSX's documents, files, queries and search below `api/` (`ovsx get`, Theia, another Quader's remote) | works; tried with ovsx 1.5.0 |
| a local repository: publish, unpublish, trash can, **Copy to…**, **Move to…** | works |
| a remote repository: connection test, the tab **Upstream**, mirror mode, blocking, the release age | works |
| signature, malicious-extension reports, malware scan; **Set up client**; the extension's page | works |
| the upload on the page of a local repository; virtual repositories | not yet |

## Create a repository

**New VS Code extension repository** offers **Local** and **Remote**. A local one asks the key alone, a remote one also the
upstream; **Open VSX** is filled in. Its files come from `openvsx.eclipsecontent.org`, which receives no credential. Or an administrator
switches on `upstream/open-vsx` in [Upstream registries](../administer/upstream-registries.md).

![New VS Code extension repository with the class Remote; Virtual is not offered yet](../shots/new-vsx.light.png)

The details hold **Minimum release age** under **Advanced settings** ([below](#minimum-release-age)).

**Test connection** shows the address, DNS, TCP, TLS, HTTP, credential and format stages, then two of its own:

| Stage | Asks | Shows | Fails when |
|---|---|---|---|
| **Registry** | `api/version` | the registry's version | the answer names no version |
| **Extension API** | `api/redhat/vscode-yaml` | whether the registry holds it, its newest version, the request limit and what is left | `429`, or an answer that is no Open VSX document; a registry without the extension passes |

The stage **Format** names a mistyped address, such as the Visual Studio Marketplace, whose terms allow Microsoft's products only.

## Publish an extension

`ovsx publish` sends a `.vsix` to a local repository. The token needs **deploy**:

```sh
# example: the repository platform/vsx-own
export OVSX_PAT="$QUADER_TOKEN"
npx ovsx publish acme.hello-1.0.0.vsix --registryUrl https://quader.example.com/api/vsx/platform/vsx-own
```

| Case | Answer |
|---|---|
| the same file again | accepted, so a retried pipeline passes |
| another file of a published version, or one that lies in the trash can | `409 vsx_version_exists`; `--skip-duplicate` goes on past the first |
| no `.vsix`, or two manifests that name different extensions | `400 vsx_invalid_package` |
| more than 256 MiB | `413 payload_too_large` |

- An extension for several platforms is one `.vsix` for each.
- `ovsx unpublish acme.hello@1.0.0` moves a version to the trash can, without `@1.0.0` the whole extension; it needs **delete**.
- `ovsx create-namespace` succeeds and creates nothing. To keep a publisher's name for your team, claim `<publisher>.*` in the
  repository's settings.
- **Copy to…** takes a stored version of a remote repository into a local one.
- A local version shows **Not signed**; the tab **Signatures** names who uploaded it.

## Who reads the readme

The readme is the repository's wiki ([Visibility](../administer/repositories.md#visibility)). A reader without the wiki installs the
extension and gets no readme on the page or in the editor; the `.vsix` still holds its own.

## Search and mirror

The tab **Upstream** searches Open VSX's `api/-/search`: a word of an extension's ID, name or description, the exact ID first. A lookup
by ID lists the versions with their sizes.

In mode **Mirror** a pass fetches, per extension:

| Setting | What the pass does |
|---|---|
| **Mirror only these packages** `redhat.vscode-yaml` | that extension |
| **Mirror only these packages** `redhat.*` | the extensions Open VSX's search finds for `redhat`, at most 1,000 a pass |
| empty | the extensions the repository holds already |
| **Versions per package** 0 | the newest version the rules and the release age let through, its `.vsix` of every platform |
| **Versions per package** n | the n newest such versions |

## Fetch a file

The repository's URL is `<base URL>/api/vsx/<project>/<repository>`. Below it stand Open VSX's paths:

```sh
# example: the repository platform/open-vsx
curl -fLO https://quader.example.com/api/vsx/platform/open-vsx/api/redhat/vscode-yaml/1.18.0/file/redhat.vscode-yaml-1.18.0.vsix
curl -fsS https://quader.example.com/api/vsx/platform/open-vsx/api/redhat/vscode-yaml/1.18.0/file/redhat.vscode-yaml-1.18.0.sha256
```

A file of a target platform has it in the path and in the name:
`…/api/<namespace>/<name>/linux-x64/<version>/file/<namespace>.<name>-<version>@linux-x64.vsix`. A read needs **read** on the
repository: a token as `Authorization: Bearer`, or none where the repository is public.

## Set up an editor

**Set up client** has a tab per editor:

| Editor | Where |
|---|---|
| VSCodium | `VSCODE_GALLERY_*` variables, or `product.json` |
| code-server | `EXTENSIONS_GALLERY`, with the token |
| Kiro | the policy `ExtensionGalleryServiceUrl` |
| Devin Desktop | two user settings; not tested by Quader |
| Theia | `VSX_REGISTRY_URL` |

All but code-server send no token: they read only a **Public** repository. VS Code reads only Microsoft's Marketplace.

![Set up client of a VS Code extension repository, the tab VSCodium](../shots/setup-vsx.light.png)

```sh
# example: code-server and the repository platform/open-vsx
R=https://quader.example.com/api/vsx/platform/open-vsx
export EXTENSIONS_GALLERY="{\"serviceUrl\":\"$R/vscode/gallery\",\"itemUrl\":\"$R/vscode/item\",\"resourceUrlTemplate\":\"$R/vscode/unpkg/{publisher}/{name}/{version}/{path}\",\"controlUrl\":\"$R/vscode/control\"}"
code-server --install-extension redhat.vscode-yaml@1.18.0
```

## The extension's page

A version's tab **Details** shows each platform's signature, and whether the repository's rules deliver each member of the pack and each
dependency.

## Read it with ovsx or Theia

The repository's URL is an Open VSX registry URL. ovsx downloads with it:

```sh
# example: the repository platform/open-vsx, readable without a token
R=https://quader.example.com/api/vsx/platform/open-vsx
ovsx get redhat.vscode-yaml -r "$R/"                  # the newest version
ovsx get redhat.vscode-yaml -v 1.18.0 -r "$R/"        # a pinned one
ovsx get redhat.vscode-yaml -t linux-x64 -r "$R/"     # one target platform
```

Neither ovsx nor Theia sends a token. A remote repository of another Quader takes the URL as its upstream.

| Request | Answer |
|---|---|
| `api/<namespace>/<name>` | the newest version: its files, its versions, its platforms |
| `api/<namespace>/<name>/<version>`, `…/latest`, `…/pre-release` | that version |
| `api/v2/-/query?extensionId=<namespace>.<name>` | the extension's versions, at most 100 a page; a query that names no extension is refused |
| `api/-/search?query=<text>` | a remote asks Open VSX each time; a local searches its own, the exact ID first |

Every answer names only what the reader may see and the rules let through, without download counts and ratings.

## Block a publisher or an extension

The repository's delivery rules decide every extension by its ID ([Delivery of a remote repository](../administer/remote-repositories.md#delivery-of-a-remote-repository)):

| Rule | Blocks |
|---|---|
| section `badpub.*` | every extension of the publisher `badpub` |
| package `badpub.tool` | the extension, every version |
| version `badpub.tool` `1.2.0` | that version; the editor gets the one before |

The version's **Details** offer both blocks to a holder of **manage**. An editor sees:

| Act | Answer |
|---|---|
| install or search | the extension is not in the gallery's answer, so the editor reports it as not found |
| a download of its `.vsix` | `403 not_allowed_in_repository` with a link to the tab **Upstream** |
| an extension pack with a blocked member | the pack installs without it |
| an installed extension that is blocked later | VSCodium and code-server with `controlUrl` remove it and refuse to install it again |

`<repository URL>/vscode/control` lists the blocked extensions and publishers for the editors, kept five minutes by each. It names a
whole extension or publisher only, never a version, and nothing of which the repository still delivers a version. A local repository's
names the extensions whose every version is reported as malicious.

## Minimum release age

A version the upstream published fewer days ago than **Minimum release age** is not offered: the editor installs and updates to the
version before, and a download of the young version answers `404`. **7** days is the value in the field; 0 offers every version at once.

| Case | Answer |
|---|---|
| the newest version is 1 day old, the setting 7 | the version before is the newest |
| the version was stored before the setting was raised | its `.vsix` stays served; it is listed once old enough |
| the upstream names no date | the age counts from the repository's first read |

The age is the date the upstream writes; Quader cannot check it.

## What a remote checks

The first request for a `.vsix` fetches it from Open VSX. Before it is stored:

| Check | Refused with |
|---|---|
| The file's SHA-256 is the one Open VSX's `.sha256` states | `upstream_integrity_mismatch` |
| `extension/package.json` and `extension.vsixmanifest` name the ID, version and platform asked for | `upstream_package_mismatch` |
| Where Open VSX lists a signature, its `.sigzip` verifies the file by the registry's key | `vsx_upstream_signature_invalid` |

A refused file is not stored. A file without a listed signature is stored as not signed; one whose key Open VSX does not serve, as **Key
unavailable**, and checked again once the remote stores the key.

## Signature, advisories and malware

| What | What you see |
|---|---|
| Open VSX's signature | The stored `.vsix`'s page, section **Signatures**: **Origin confirmed by registry**, "signer not trusted", and "The signature matches the content" by the key the remote stored. The key's ID and fingerprint are under **Technical details** ([Signatures](../security/signatures.md)) |
| Malicious extensions | osv.dev's reports of OpenSSF's malicious-packages, of Open VSX's extensions and of the Marketplace's, matched by ID and version; another registry's remote, and a claimed name of a local, once `vulnerabilities.matchPublicAdvisories` is `always` ([Management API](../reference/api.md#repositories)). A malicious version is refused before it is fetched ([Vulnerabilities](../security/vulnerabilities.md)) |
| Malware | Every `.vsix` is scanned with the files inside it. Malware found refuses the `.vsix`, its gallery asset and a web resource read from it ([Malware scanning](../security/malware-scanning.md)) |

A remote fetches a file once and serves it from then on, also when Open VSX drops the version or cannot be reached. Searches are asked of
Open VSX each time.

## Refusals

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked |
| `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | the path names no ID, version or target platform Open VSX accepts; nothing was asked of the upstream |
| `not_allowed_in_repository` | the repository's delivery rules block the extension or the version |
| `malformed_request` | a query or search parameter Open VSX does not accept, or a query that names no extension |
| `upstream_integrity_mismatch`, `upstream_package_mismatch`, `vsx_upstream_signature_invalid` | the upstream's file failed a check above; nothing was stored |
| `upstream_error` | Open VSX answered with an error or not at all |
| `vulnerability_blocked` | a malicious-extension report names the version; nothing was asked of the upstream |
| `malware_found` | the scan found malware |
| `malware_check_pending`, `malware_not_checked` | the scan has not cleared it yet |
