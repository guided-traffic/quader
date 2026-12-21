{{if eq .Client "vscodium"}}Install from the extensions view, or from the command line:

```sh
codium --install-extension redhat.vscode-yaml          # the newest version
codium --install-extension redhat.vscode-yaml@1.18.0   # a pinned one
```{{else if eq .Client "code-server"}}Install from the extensions view, or from the command line:

```sh
code-server --install-extension redhat.vscode-yaml          # the newest version
code-server --install-extension redhat.vscode-yaml@1.18.0   # a pinned one
```{{else if eq .Client "ovsx"}}`ovsx get` downloads the `.vsix` into the current folder:

```sh
ovsx get redhat.vscode-yaml --registryUrl {{trimslash .RegistryURL}}                          # the newest version
ovsx get redhat.vscode-yaml --registryUrl {{trimslash .RegistryURL}} --versionRange 1.18.0    # a pinned one
ovsx get redhat.vscode-yaml --registryUrl {{trimslash .RegistryURL}} --target linux-x64       # one target platform
```{{else}}Search the extensions view for the extension's ID, such as `redhat.vscode-yaml`, and choose **Install**.{{end}}

The editor picks the `.vsix` of its own platform, and the universal one where the extension has no other. A version younger than the repository's minimum release age is not offered: the editor installs the one before.
