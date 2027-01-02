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
| the editors' gallery | works; tried with code-server 4.151.0 |
| Open VSX's API for `ovsx`, Theia and another Quader's remote | works; tried with ovsx 1.5.0 |

## Create a repository

**New VS Code extension repository** asks the class and the key; for a virtual one its **Members** and its **Deployment target**, for a remote
one its upstream, with **Open VSX** filled in. Its files come from `openvsx.eclipsecontent.org`, which gets no credential. Or an
administrator switches on `upstream/open-vsx` in [Upstream registries](../administer/upstream-registries.md).

![New VS Code extension repository with the class Remote and Open VSX as its upstream](../shots/new-vsx.light.webp)

**Test connection** asks the registry's search with the token. **Credential** fails on a refused or missing one.

| Stage | Asks | Shows | Fails when |
|---|---|---|---|
| **Registry** | `api/version` | the extensions listed, the version | no search page or no version |
| **Extension API** | `api/redhat/vscode-yaml` | its newest version, the request limit, what is left | `429` or no Open VSX document; a registry without it passes |
| **Signing key** | the key an extension is signed with | its ID | it is none of the **Upstream keys**; **Use this key** adds it |

**Format** names a mistyped address, such as the Visual Studio Marketplace's, or a missing repository of another Quader.

## Publish an extension

**Upload extension** on the repository's page takes one `.vsix`; the file names the extension, the version and the platform.

A pipeline publishes with `ovsx`, also [without a stored token](../use/vsx-trusted-publishing.md). **Set up client**, client
**ovsx**, shows these lines for your repository and creates the token, which needs **deploy**:

```sh
# example: the repository platform/vsx-own
export OVSX_PAT="$QUADER_TOKEN"
npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl https://quader.example.com/api/vsx/platform/vsx-own
```

| Case | Answer |
|---|---|
| the same file again | accepted |
| another file of a published or trashed version | `409 vsx_version_exists`; `--skip-duplicate` skips the first |
| no `.vsix`, or manifests that name different extensions or can be overwritten when unpacked | `400 vsx_invalid_package` |
| over 256 MiB, or `package.json` over 4 MiB | `413 payload_too_large` |

- `ovsx unpublish acme.hello@1.0.0` moves a version to the trash can, without `@1.0.0` the whole extension; it needs **delete**.
- `ovsx create-namespace` succeeds and creates nothing. To keep a publisher's name for your team, claim `<publisher>.*` under
  **Names** in the repository's settings.
- **Copy to…** takes a stored version of a remote into a local repository.
- A version's page shows **No signature** and, to your company, the uploader.

## One gallery: a virtual repository

An editor reads one gallery URL. A virtual repository over your local one and a remote of Open VSX shows it your extensions beside the
public ones, and takes your pipeline's publish. Its **Set up client** gives editors the address.

| What | Where it comes from |
|---|---|
| an extension your local repository holds | the local repository alone; no remote is asked for its ID |
| another extension's versions | every member that holds it; a version two hold, from the first |
| a search | your extensions first, then Open VSX's |
| **Upload extension**, `ovsx publish`, `ovsx unpublish` | the deployment target; without one `405 no_deploy_target` |

- Each member keeps its rules and its wiki: a block or a release age of a remote holds back that remote's versions only.
- The first publish of an ID that a remote member serves needs **manage**.
- An editor without a token reads it only when every member is **Public**.
- The page of a version names the **Member** it comes from, if you may read that one.
- A silent remote is left out; what only it may hold answers `502`.

## Who reads the readme

The readme is the repository's wiki ([Visibility](../administer/repositories.md#visibility)). A reader without it installs the extension
without a readme; the `.vsix` holds its own.

## Search and mirror

The tab **Upstream** searches Open VSX: a word of an extension's ID, name or description. A lookup by ID lists the versions and sizes.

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

Only code-server sends a token; the others need a **Public** repository. VS Code reads only Microsoft's Marketplace.

![Set up client of a VS Code extension repository, the tab VSCodium](../shots/setup-vsx.light.webp)

```sh
# example: code-server and the repository platform/open-vsx; a public one needs no authorizationHeaderToken
R=https://quader.example.com/api/vsx/platform/open-vsx
EXTENSIONS_GALLERY=$(cat <<EOF
{
  "authorizationHeaderToken": "${QUADER_TOKEN}",
  "serviceUrl": "$R/vscode/gallery",
  "itemUrl": "$R/vscode/item",
  "resourceUrlTemplate": "$R/vscode/unpkg/{publisher}/{name}/{version}/{path}",
  "controlUrl": "$R/vscode/control"
}
EOF
)
export EXTENSIONS_GALLERY
code-server --install-extension redhat.vscode-yaml@1.18.0
```

## The extension's page

A version's tab **Details** shows each platform's signature, and whether the rules deliver the pack's members and the dependencies.

## Read it with ovsx or Theia

```sh
# example: the repository platform/open-vsx, readable without a token
R=https://quader.example.com/api/vsx/platform/open-vsx
ovsx get redhat.vscode-yaml -r "$R/"                  # the newest version
ovsx get redhat.vscode-yaml -v 1.18.0 -r "$R/"        # a pinned one
ovsx get redhat.vscode-yaml -t linux-x64 -r "$R/"     # one target platform
```

`ovsx get` and Theia send no token.

| Request | Answer |
|---|---|
| `api/<namespace>/<name>` | the newest version |
| `api/<namespace>/<name>/<version>`, `…/latest`, `…/pre-release` | that version |
| `api/<namespace>/<name>/versions` | its versions' addresses |
| `api/v2/-/query?extensionId=<namespace>.<name>` | its versions, at most 100 a page |
| `api/-/search?query=<text>` | a remote asks Open VSX, a local itself |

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
| an installed extension that is blocked later | VSCodium and code-server with `controlUrl` remove it |

Editors read the blocks from `<repository URL>/vscode/control` and keep the list five minutes. A local
repository's names extensions whose every version is reported as malicious.

## Minimum release age

A version the upstream published fewer days ago than **Minimum release age** (**Advanced settings**, **7** at first) is not offered: the
editor installs the version before, and a download answers `404`. 0 offers every version at once.

| Case | Answer |
|---|---|
| stored before the setting was raised | its `.vsix` stays served; listed once old enough |
| the upstream names no date | the age counts from the repository's first read |
| the ID is in **Extensions without a minimum release age** | offered at once |

## What a remote checks

Before storing a `.vsix` or [passing it on](../administer/remote-without-a-copy.md):

| Check | Refused with |
|---|---|
| The file's SHA-256 is the one Open VSX's `.sha256` states | `upstream_integrity_mismatch` |
| `extension/package.json` and `extension.vsixmanifest` name the ID, version and platform asked for; no other file unpacks over them | `upstream_package_mismatch` |
| Where Open VSX lists a signature, its `.sigzip` verifies the file by the registry's key | `vsx_upstream_signature_invalid` |
| That key is one of the **Upstream keys**, if there are any | `vsx_upstream_key_untrusted` |
| A redirect leads to the registry's host or a further host of the repository | `foreign_host_denied` |

A file without a listed signature shows **No signature**; one whose key is missing, without upstream keys, **Key unavailable**.

### Upstream keys

**Upstream keys** (**Advanced settings**) names whose signature counts. **Open VSX** fills in its own; for another registry **Test
connection** offers the key: compare its fingerprint with the one its operator names. Add a new key below the old one, up to 8. Without
keys Quader takes the one the registry names.

## Signature, advisories and malware

| What | What you see |
|---|---|
| Open VSX's signature | The stored `.vsix`'s page, section **Signatures**: **Origin confirmed by registry**, checked by the stored key ([Signatures](../security/signatures.md)) |
| Malicious extensions | osv.dev's reports of Open VSX's and the Marketplace's extensions, matched by ID and version; for another registry, and a claimed name of a local, once `vulnerabilities.matchPublicAdvisories` is `always` ([Management API](../reference/api.md#repositories)). Refused before it is fetched ([Vulnerabilities](../security/vulnerabilities.md)) |
| Malware | A `.vsix` with malware inside is refused, and each file read from it ([Malware scanning](../security/malware-scanning.md)) |

A remote also serves a stored file when Open VSX drops the version or is unreachable.

## Refusals

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no valid token |
| `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | the path names none Open VSX accepts |
| `not_allowed_in_repository` | the delivery rules block the extension or the version |
| `malformed_request` | a parameter Open VSX refuses, or a query naming no extension |
| `upstream_integrity_mismatch`, `upstream_package_mismatch`, `vsx_upstream_signature_invalid`, `vsx_upstream_key_untrusted` | the upstream's file failed a check above |
| `foreign_host_denied` | a redirect led elsewhere; add the host as a further host if it is the registry's |
| `quota_exceeded`, `object_store_unavailable` | the full or unreachable object store did not take the versions; tell an administrator |
| `upstream_error` | Open VSX answered with an error, not at all, or beyond a bound |
| `shadows_remote_package` | a remote member of a virtual serves this ID |
| `vulnerability_blocked` | a malicious-extension report names the version |
| `malware_found` | the scan found malware |
| `malware_check_pending`, `malware_not_checked` | the scan has not cleared it yet |
