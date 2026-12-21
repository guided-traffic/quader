# VS Code extensions

Publish extensions for the editors built on VS Code's code, and fetch Open VSX's.

| Class | What it serves at the repository's URL |
|---|---|
| Remote | the extensions of Open VSX or another Open VSX registry |
| Local | the extensions your team publishes |
| Virtual | its members' extensions in one gallery |

A package is the extension's ID, `<namespace>.<name>`, such as `redhat.vscode-yaml`; its case does not matter. A version has one `.vsix`
per target platform (`universal`, `linux-x64`, `darwin-arm64`, …).

## What works today

| Act | State |
|---|---|
| the editors' gallery: install, updates, search, details | works; tried with code-server 4.151.0 |
| Open VSX's API for `ovsx get`, Theia and another Quader's remote | works; tried with ovsx 1.5.0 |
| local, remote and virtual repositories; **Set up client**; the extension's page | works |
| the upload on the page of a local repository | not yet |

## Create a repository

**New VS Code extension repository** asks the class and the key; for a virtual one its **Members** and its **Deployment target**, for a remote
one its upstream, with **Open VSX** filled in. Its files come from `openvsx.eclipsecontent.org`, which gets no credential. Or an
administrator switches on `upstream/open-vsx` in [Upstream registries](../administer/upstream-registries.md).

![New VS Code extension repository with the class Remote and Open VSX as its upstream](../shots/new-vsx.light.webp)

The details hold **Minimum release age** under **Advanced settings** ([below](#minimum-release-age)).

**Test connection** shows the address, DNS, TCP, TLS, HTTP, credential and format stages, then two of its own:

| Stage | Asks | Shows | Fails when |
|---|---|---|---|
| **Registry** | `api/version` | the registry's version | the answer names no version |
| **Extension API** | `api/redhat/vscode-yaml` | its newest version, the request limit and what is left | `429`, or an answer that is no Open VSX document; a registry without the extension passes |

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
| over 256 MiB | `413 payload_too_large` |

- Each platform is a `.vsix` of its own.
- `ovsx unpublish acme.hello@1.0.0` moves a version to the trash can, without `@1.0.0` the whole extension; it needs **delete**.
- `ovsx create-namespace` succeeds and creates nothing. To keep a publisher's name for your team, claim `<publisher>.*` in the
  repository's settings.
- **Copy to…** takes a stored version of a remote into a local repository.
- A local version shows **Not signed**; the tab **Signatures** names its uploader.

## One gallery: a virtual repository

An editor reads one gallery URL. A virtual repository over your local one and a remote of Open VSX shows it your extensions beside the
public ones, and your pipeline publishes to it.

```sh
# example: the virtual repository platform/vsx-all over platform/vsx-own and platform/open-vsx
npx ovsx publish acme.hello-1.0.0.vsix --registryUrl https://quader.example.com/api/vsx/platform/vsx-all
```

| What | Where it comes from |
|---|---|
| an extension your local repository holds | the local repository alone; no remote is asked for its ID |
| another extension's versions | every member that holds it; a version two hold, from the first |
| a search | your extensions first, then Open VSX's |
| `ovsx publish`, `ovsx unpublish` | the deploy target; without one `405 no_deploy_target` |

- Each member keeps its rules: a block or a release age of a remote holds back that remote's versions only, and a readme follows the
  wiki of the repository it comes from.
- The first publish of an ID that a remote member serves needs **manage**.
- An editor without a token reads it only when every member is **Public**, your local one included.
- A remote that does not answer is left out; what only it may hold answers `502`.

## Who reads the readme

The readme is the repository's wiki ([Visibility](../administer/repositories.md#visibility)). A reader without it installs the extension
and sees no readme; the `.vsix` still holds its own.

## Search and mirror

The tab **Upstream** searches Open VSX: a word of an extension's ID, name or description. A lookup by ID lists the versions with their
sizes.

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

![Set up client of a VS Code extension repository, the tab VSCodium](../shots/setup-vsx.light.webp)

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


```sh
# example: the repository platform/open-vsx, readable without a token
R=https://quader.example.com/api/vsx/platform/open-vsx
ovsx get redhat.vscode-yaml -r "$R/"                  # the newest version
ovsx get redhat.vscode-yaml -v 1.18.0 -r "$R/"        # a pinned one
ovsx get redhat.vscode-yaml -t linux-x64 -r "$R/"     # one target platform
```

Neither ovsx nor Theia sends a token.

| Request | Answer |
|---|---|
| `api/<namespace>/<name>` | the newest version: its files, its versions, its platforms |
| `api/<namespace>/<name>/<version>`, `…/latest`, `…/pre-release` | that version |
| `api/v2/-/query?extensionId=<namespace>.<name>` | the extension's versions, at most 100 a page; a query that names no extension is refused |
| `api/-/search?query=<text>` | a remote asks Open VSX each time; a local searches its own |

Every answer names only what the reader may see and the rules let through.

## Block a publisher or an extension

The repository's delivery rules decide every extension by its ID ([Delivery of a remote repository](../administer/remote-repositories.md#delivery-of-a-remote-repository)):

| Rule | Blocks |
|---|---|
| section `badpub.*` | every extension of the publisher `badpub` |
| package `badpub.tool` | the extension, every version |
| version `badpub.tool` `1.2.0` | that version; the editor gets the one before |

The version's **Details** offer both blocks with **manage**. An editor sees:

| Act | Answer |
|---|---|
| install or search | the extension is not found |
| a download of its `.vsix` | `403 not_allowed_in_repository` with a link to the tab **Upstream** |
| an extension pack with a blocked member | the pack installs without it |
| an installed extension that is blocked later | VSCodium and code-server with `controlUrl` remove it and refuse to install it again |

`<repository URL>/vscode/control` lists for the editors the extensions and publishers of which the repository, or no member of a virtual
one, serves any version; editors keep it five minutes. A local repository's names extensions whose every version is reported as malicious.

## Minimum release age

A version the upstream published fewer days ago than **Minimum release age** is not offered: the editor installs and updates to the
version before, and a download of the young version answers `404`. **7** days is the value in the field; 0 offers every version at once.

| Case | Answer |
|---|---|
| the version was stored before the setting was raised | its `.vsix` stays served; it is listed once old enough |
| the upstream names no date | the age counts from the repository's first read |

The upstream writes the date; Quader cannot check it.

## What a remote checks

The first request for a `.vsix` fetches it from Open VSX. Before it is stored:

| Check | Refused with |
|---|---|
| The file's SHA-256 is the one Open VSX's `.sha256` states | `upstream_integrity_mismatch` |
| `extension/package.json` and `extension.vsixmanifest` name the ID, version and platform asked for | `upstream_package_mismatch` |
| Where Open VSX lists a signature, its `.sigzip` verifies the file by the registry's key | `vsx_upstream_signature_invalid` |

A refused file is not stored. A file without a listed signature is stored as not signed; one whose key is missing as **Key unavailable**,
and checked again once the remote has the key.

## Signature, advisories and malware

| What | What you see |
|---|---|
| Open VSX's signature | The stored `.vsix`'s page, section **Signatures**: **Origin confirmed by registry**, checked by the stored key ([Signatures](../security/signatures.md)) |
| Malicious extensions | osv.dev's reports of OpenSSF's malicious-packages, of Open VSX's extensions and of the Marketplace's, matched by ID and version; another registry's remote, and a claimed name of a local, once `vulnerabilities.matchPublicAdvisories` is `always` ([Management API](../reference/api.md#repositories)). A malicious version is refused before it is fetched ([Vulnerabilities](../security/vulnerabilities.md)) |
| Malware | Every `.vsix` is scanned with the files inside it. Malware refuses the `.vsix` and each file read from it ([Malware scanning](../security/malware-scanning.md)) |

A remote serves a stored file also when Open VSX drops the version or cannot be reached.

## Refusals

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked |
| `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | the path names no ID, version or target platform Open VSX accepts |
| `not_allowed_in_repository` | the delivery rules block the extension or the version |
| `malformed_request` | a query or search parameter Open VSX does not accept, or a query that names no extension |
| `upstream_integrity_mismatch`, `upstream_package_mismatch`, `vsx_upstream_signature_invalid` | the upstream's file failed a check above; nothing was stored |
| `upstream_error` | Open VSX answered with an error or not at all |
| `no_deploy_target` | publish to a local repository; the virtual one has no deploy target |
| `shadows_remote_package` | a remote member of a virtual serves this ID |
| `vulnerability_blocked` | a malicious-extension report names the version |
| `malware_found` | the scan found malware |
| `malware_check_pending`, `malware_not_checked` | the scan has not cleared it yet |
