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
| a remote repository of Open VSX; **Test connection** reaches its `api/version` | works |
| a version's `.vsix`, `.sha256` and `.sigzip` at Open VSX's file paths, and the registry's public key | works |
| the editors' gallery: install, a pinned version, updates, search, an extension's details and icon | works; tried with code-server 4.151.0 |
| Open VSX's documents and search below `api/` (`ovsx get`, Theia) | not yet; answers `404` |
| **Set up client**, the extension's page, local and virtual repositories | not yet |

## Create a repository

**New VS Code extensions repository** asks the key and the upstream; **Open VSX** is filled in. Its files come from
`openvsx.eclipsecontent.org`, which receives no credential. Or an administrator switches on `upstream/open-vsx` in
[Upstream registries](../administer/upstream-registries.md).

![New VS Code extensions repository with the class Remote; Local and Virtual are not offered yet](../shots/new-vsx.light.png)

The details hold **Minimum release age**, 7 days by default. The value is kept, but not applied yet: a version younger than it is
still served.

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

## Point an editor at the gallery

The gallery is `<repository URL>/vscode/gallery`. **Set up client** does not show it yet; code-server takes it from its environment:

```sh
# example: the repository platform/open-vsx, readable without a token
R=https://quader.example.com/api/vsx/platform/open-vsx
export EXTENSIONS_GALLERY="{\"serviceUrl\":\"$R/vscode/gallery\",\"itemUrl\":\"$R/vscode/item\",\"resourceUrlTemplate\":\"$R/vscode/unpkg/{publisher}/{name}/{version}/{path}\"}"
code-server --install-extension redhat.vscode-yaml          # the newest version
code-server --install-extension redhat.vscode-yaml@1.18.0   # a pinned one
```

The extensions view searches through the gallery; a search asks Open VSX each time, so it finds nothing while Open VSX cannot be
reached. Installs and update checks of extensions the repository has read before are answered from Quader.

## What a remote checks

The first request for a `.vsix` fetches it from Open VSX. Before it is stored:

| Check | Refused with |
|---|---|
| The file's SHA-256 is the one Open VSX's `.sha256` states | `upstream_integrity_mismatch` |
| `extension/package.json` and `extension.vsixmanifest` name the ID, version and platform asked for | `upstream_package_mismatch` |
| Where Open VSX lists a signature, its `.sigzip` verifies the file by the registry's key | `vsx_upstream_signature_invalid` |

A refused file is not stored and is asked for again on the next request. A file without a listed signature is stored as not signed; one
whose key Open VSX does not serve, as **Key unavailable**.

| What | How a remote answers |
|---|---|
| A `.vsix`, `.sha256`, `.sigzip`, an extension's README, changelog, license and icon | fetched once, then served from Quader |
| A search of the extensions view | asked of Open VSX each time, never kept |
| Open VSX drops a version | a fetched `.vsix` stays served |
| Open VSX cannot be reached | what was fetched before is served |

## Refusals

| Code | Means |
|---|---|
| `unauthenticated`, `invalid_token` | no token, or one that is unknown, expired or revoked |
| `vsx_invalid_name`, `vsx_invalid_version`, `vsx_invalid_platform` | the path names no ID, version or target platform Open VSX accepts; nothing was asked of the upstream |
| `upstream_integrity_mismatch`, `upstream_package_mismatch`, `vsx_upstream_signature_invalid` | the upstream's file failed a check above; nothing was stored |
| `upstream_error` | Open VSX answered with an error or not at all, and the file was not stored before |
