# Two `.vsix` files packaged by `vsce package`

Packaged once, on 2026-12-21, by `@vscode/vsce` 4.1.1 (npm tarball `vscode-vsce-4.1.1.tgz`, SHA-256
`49c04d44061a9687a9dcb0820c5ee1090e8a9064a9d71ac620dca55eeba2f6a1`) under Node 26 in the official image
`node@sha256:e6bedef217677b276c591795e169840edd9096dbf13f29df8ef8d1856b8820bc` (`node:26-slim`, `linux/arm64`), with
`vsce package --no-dependencies`.

| File | Bytes | SHA-256 | Made from |
|---|---|---|---|
| `acme.hello-1.0.0.vsix` | 1,763 | `8ddafad7d0ea6129f2d67528f2d6da5da75e8942a5d9b5e367a98084642076e4` | `main`, `engines.vscode` `^1.90.0`, `extensionDependencies` `["acme.base"]` |
| `acme.pack-2.1.0-beta.1-linux-x64.vsix` | 1,766 | `368492d257233b287c9b118e7516f8be93c0abd0e580ddc21cf95c73b0c96887` | `browser`, `extensionPack` `["acme.hello", "Acme.Other"]`, `--target linux-x64 --pre-release` (vsce named it `…@linux-x64.vsix`) |

Each holds `extension.vsixmanifest`, `[Content_Types].xml`, `extension/LICENSE.txt`, `extension/package.json` and the entry point, deflated,
in that order. vsce wrote the web extension's manifest with the tag `__web_extension`, the kind `web`, `TargetPlatform="linux-x64"` and the
property `Microsoft.VisualStudio.Code.PreRelease` `true`. The tests that need the two members to disagree build their `.vsix` in the test
in the same order and from the same manifest template.

The reader was run once against a real `.vsix` of open-vsx.org that is too large to keep (80,864 bytes):
`markrobbins.keybindfocus` 1.0.1 (`https://open-vsx.org/api/markrobbins/keybindfocus/1.0.1/file/markrobbins.keybindfocus-1.0.1.vsix`,
answered with a `302` to `openvsx.eclipsecontent.org`, SHA-256 `4f8108416fc9fc34685d178e6b5e9360df2b40a38da772c7b373bd5bf2d47f0b`, equal
to its `.sha256` file), on 2026-12-21: both members read, publisher `markrobbins`, name `keybindfocus`, version `1.0.1`, engine `^1.70.0`,
platform `universal`, kind `workspace`, no disagreement, no mismatch with the identity asked for.
