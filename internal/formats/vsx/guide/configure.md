{{if eq .Client "vscodium"}}VSCodium reads its gallery from five variables. Set them in your shell's profile, or in the environment that starts VSCodium:

```sh
export VSCODE_GALLERY_SERVICE_URL={{.RegistryURL}}vscode/gallery
export VSCODE_GALLERY_ITEM_URL={{.RegistryURL}}vscode/item
export VSCODE_GALLERY_EXTENSION_URL_TEMPLATE='{{.RegistryURL}}vscode/gallery/{publisher}/{name}/latest'
export VSCODE_GALLERY_RESOURCE_URL_TEMPLATE='{{.RegistryURL}}vscode/unpkg/{publisher}/{name}/{version}/{path}'
export VSCODE_GALLERY_CONTROL_URL={{.RegistryURL}}vscode/control
```

The same five as `extensionsGallery` of a `product.json` in your user folder hold for every way VSCodium starts: `~/.config/VSCodium/product.json` on Linux, `~/Library/Application Support/VSCodium/product.json` on macOS, `%APPDATA%\VSCodium\product.json` on Windows. The program's own `product.json` stays as it is.{{else if eq .Client "code-server"}}code-server reads the whole gallery from the JSON of `EXTENSIONS_GALLERY`. Set it before code-server starts, in its service's environment or the container's.{{if .RequiresAuth}} The member `authorizationHeaderToken` is sent as `Authorization: Bearer` on every request to the gallery; the snippet reads it from `{{.TokenEnvVar}}`.{{end}}

Of the editors here, code-server alone sends a token. A repository that is readable without one needs no `authorizationHeaderToken`.{{else if eq .Client "kiro"}}Kiro takes another gallery from the policy `ExtensionGalleryServiceUrl` alone:

| System | Where the policy goes |
|---|---|
| Linux | `/etc/kiro/policy.json` |
| macOS | a configuration profile of the domain Kiro names |
| Windows | `Software\Policies\Microsoft\Kiro` in the registry |

Kiro refuses an address that is not `https`. Its command line ignores the policy and asks open-vsx.org, so install from the extensions view.{{else if eq .Client "devin-desktop"}}Devin Desktop reads the gallery from two user settings. Add them to your user `settings.json`, then restart Devin Desktop.

Not tested by Quader: the settings are taken from Devin's documentation. Which credential Devin Desktop sends is not known, so the repository must be public.{{else if eq .Client "theia"}}Theia's backend reads the registry from `VSX_REGISTRY_URL`. Set it where the Theia application starts:

```sh
export VSX_REGISTRY_URL={{trimslash .RegistryURL}}
```

Theia asks Open VSX's REST API below that address and sends no credential.{{else}}ovsx reads the registry from `OVSX_REGISTRY_URL`, or from `--registryUrl` of each command:

```sh
export OVSX_REGISTRY_URL={{trimslash .RegistryURL}}
```

`ovsx get` sends no credential.{{end}}

VS Code itself is not offered: it reads extensions only from Microsoft's Marketplace or, for organizations with the GitHub or Microsoft Entra accounts VS Code asks for, from a private marketplace. Use VSCodium, code-server, Kiro, Devin Desktop, Theia or ovsx.
