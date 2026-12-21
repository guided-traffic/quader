# VS Code extensions

Fetch VS Code extensions from Open VSX through Quader, each extension file checked once and then served from Quader.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Remote | Open VSX's extensions, or another Open VSX registry's; what a client fetched stays | the repository's URL |
| Local, Virtual | not offered yet | |

A package is the extension's ID, `<namespace>.<name>`, such as `redhat.vscode-yaml`; its case does not matter. A version has one `.vsix`
per target platform (`universal`, `linux-x64`, `darwin-arm64`, …).

## What works today

| Act | State |
|---|---|
| a remote repository of Open VSX; **Test connection** reads its version and one extension | works |
| the tab **Upstream**: search Open VSX, look an extension up by its ID | works |
| mirror mode: extension IDs and patterns, the newest version of every platform | works |
| a version's `.vsix`, `.sha256` and `.sigzip` at Open VSX's file paths, and the registry's public key | works |
| the editors' gallery: install, a pinned version, updates, search, an extension's details and icon | works; tried with code-server 4.151.0 |
| Open VSX's documents, queries and search below `api/` (`ovsx get`, Theia, another Quader's remote) | works; tried with ovsx 1.5.0 |
| blocking a publisher or an extension; the list of blocked extensions the editors read; the minimum release age | works |
| Open VSX's signature on the stored `.vsix`'s page, malicious-extension reports of osv.dev, the malware scan | works |
| **Set up client**; the extension's page | works |
| local and virtual repositories | not yet |

## Create a repository

**New VS Code extension repository** asks the key and the upstream; **Open VSX** is filled in. Its files come from
`openvsx.eclipsecontent.org`, which receives no credential. Or an administrator switches on `upstream/open-vsx` in
[Upstream registries](../administer/upstream-registries.md).

![New VS Code extension repository with the class Remote; Local and Virtual are not offered yet](../shots/new-vsx.light.png)

The details hold **Minimum release age** under **Advanced settings** ([below](#minimum-release-age)).

**Test connection** shows the address, DNS, TCP, TLS, HTTP, credential and format stages, then two of its own:

| Stage | Asks | Shows | Fails when |
|---|---|---|---|
| **Registry** | `api/version` | the registry's version | the answer names no version |
| **Extension API** | `api/redhat/vscode-yaml` | whether the registry holds it, its newest version, the request limit and what is left | `429`, or an answer that is no Open VSX document; a registry without the extension passes |

The stage **Format** names a mistyped address: the Visual Studio Marketplace (its terms allow its extensions in Microsoft's products
only), an editor's gallery address ending in `/vscode/gallery`, or a page that is no Open VSX registry.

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

A version's tab **Details** shows each platform's signature and the pack and dependencies, each **Delivered**, **Blocked** or **Not
delivered** by the repository's rules.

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
| `api/-/search?query=<text>` | asked of Open VSX each time; each hit shown as Quader holds it |

Every answer names only what the reader may see and the repository's rules let through. Download counts and ratings are not shown.

## Block a publisher or an extension

The repository's delivery rules decide every extension by its ID ([Delivery of a remote repository](../administer/remote-repositories.md#delivery-of-a-remote-repository)):

| Rule | Blocks |
|---|---|
| section `badpub.*` | every extension of the publisher `badpub` |
| package `badpub.tool` | the extension, every version |
| version `badpub.tool` `1.2.0` | that version; the editor gets the one before |

The version's **Details** offer **Block this extension** and **Block this publisher** to a holder of **manage**.

What an editor sees of a blocked extension:

| Act | Answer |
|---|---|
| install or search | the extension is not in the gallery's answer, so the editor reports it as not found |
| a download of its `.vsix` | `403 not_allowed_in_repository` with a link to the tab **Upstream** |
| an extension pack with a blocked member | the pack and its other members install; the blocked member does not |
| an extension that depends on a blocked one | it installs, but does not start without its dependency |
| an installed extension that is blocked later | VSCodium and code-server with `controlUrl` remove it and refuse to install it again |

`<repository URL>/vscode/control` lists the blocked extensions and publishers for the editors, kept five minutes by each. It names a
whole extension or publisher only, never a version, and nothing of which the repository still delivers a version.

## Minimum release age

A version the upstream published fewer days ago than **Minimum release age** is not offered: the editor installs and updates to the
version before, and a download of the young version answers `404`. **7** days is the value in the field; 0 offers every version at once.

| Case | Answer |
|---|---|
| the newest version is 1 day old, the setting 7 | the version before is the newest |
| the version was stored before the setting was raised | its `.vsix` stays served; it is listed once old enough |
| the upstream names no publication date | the age counts from when the repository first read the version |

The age is the date the upstream writes; Quader cannot check it.

## What a remote checks

The first request for a `.vsix` fetches it from Open VSX. Before it is stored:

| Check | Refused with |
|---|---|
| The file's SHA-256 is the one Open VSX's `.sha256` states | `upstream_integrity_mismatch` |
| `extension/package.json` and `extension.vsixmanifest` name the ID, version and platform asked for | `upstream_package_mismatch` |
| Where Open VSX lists a signature, its `.sigzip` verifies the file by the registry's key | `vsx_upstream_signature_invalid` |

A refused file is not stored and is asked for again on the next request. A file without a listed signature is stored as not signed; one
whose key Open VSX does not serve, as **Key unavailable**; its signature is checked again once the remote stores the key.

## Signature, advisories and malware

| What | What you see |
|---|---|
| Open VSX's signature | The stored `.vsix`'s page, section **Signatures**: **Origin confirmed by registry**, "signer not trusted", and "The signature matches the content" by the key the remote stored. No trust anchor knows Open VSX's key, so the file carries no badge. The key's ID and fingerprint are under **Technical details**. A version whose key Open VSX did not serve says that no key of the signer is known ([Signatures](../security/signatures.md)) |
| Malicious extensions | osv.dev's reports of OpenSSF's malicious-packages, of Open VSX's extensions and of the Marketplace's, matched by ID in any case and version. A remote of open-vsx.org is matched; a remote of another registry once its `vulnerabilities.matchPublicAdvisories` is `always` ([Management API](../reference/api.md#repositories)). A malicious version is refused before it is fetched ([Vulnerabilities](../security/vulnerabilities.md)) |
| Malware | Every `.vsix` is scanned with the files inside it. Malware found refuses the `.vsix`, its gallery asset and a web resource read from it ([Malware scanning](../security/malware-scanning.md)) |


| What | How a remote answers |
|---|---|
| A `.vsix`, `.sha256`, `.sigzip`, an extension's README, changelog, license and icon | fetched once, then served from Quader |
| A search of the extensions view or of the tab **Upstream** | asked of Open VSX each time, never kept |
| Open VSX drops a version | a fetched `.vsix` stays served |
| Open VSX cannot be reached | what was fetched before is served |

## Refusals

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked |
| `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | the path names no ID, version or target platform Open VSX accepts; nothing was asked of the upstream |
| `not_allowed_in_repository` | the repository's delivery rules block the extension or the version |
| `malformed_request` | a query or search parameter Open VSX does not accept, or a query that names no extension |
| `upstream_integrity_mismatch`, `upstream_package_mismatch`, `vsx_upstream_signature_invalid` | the upstream's file failed a check above; nothing was stored |
| `upstream_error` | Open VSX answered with an error or not at all, and the file was not stored before |
| `vulnerability_blocked` | a malicious-extension report names the version; nothing was asked of the upstream |
| `malware_found` | the scan found malware in the `.vsix` |
| `malware_check_pending`, `malware_not_checked` | only checked artifacts may be downloaded here and the scan has not cleared it |
