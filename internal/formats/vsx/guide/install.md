{{$id := "redhat.vscode-yaml"}}{{$v := "1.18.0"}}{{if ne .Class "remote"}}{{$id = "acme.hello"}}{{$v = "1.0.0"}}{{end}}{{if eq .Client "vscodium"}}Install from the extensions view, or from the command line:

```sh
codium --install-extension {{$id}}          # the newest version
codium --install-extension {{$id}}@{{$v}}   # a pinned one
```{{else if eq .Client "code-server"}}Install from the extensions view, or from the command line:

```sh
code-server --install-extension {{$id}}          # the newest version
code-server --install-extension {{$id}}@{{$v}}   # a pinned one
```{{else if eq .Client "ovsx"}}`ovsx get` downloads the `.vsix` into the current folder:

```sh
ovsx get {{$id}} --registryUrl {{trimslash .RegistryURL}}                          # the newest version
ovsx get {{$id}} --registryUrl {{trimslash .RegistryURL}} --versionRange {{$v}}    # a pinned one
ovsx get {{$id}} --registryUrl {{trimslash .RegistryURL}} --target linux-x64       # one target platform
```{{else}}Search the extensions view for the extension's ID, such as `{{$id}}`, and choose **Install**.{{end}}

The editor picks the `.vsix` of its own platform, and the universal one where the extension has no other.{{if ne .Class "local"}} A version younger than the {{if eq .Class "virtual"}}remote member's{{else}}repository's{{end}} minimum release age is not offered: the editor installs the one before.{{end}}
