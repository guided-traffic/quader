{{if eq .Class "local"}}Add this repository as a remote of its own; conan keeps asking its other remotes for everything else:

```sh
conan remote add {{registryname .Key}} {{trimslash .RegistryURL}}
```

For ConanCenter's recipes through Quader too, add {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository,{{else}}a virtual repository of your project{{end}} in place of this one.{{else}}Make this repository conan's first remote and switch ConanCenter off, so every recipe comes through Quader:

```sh
conan remote add {{registryname .Key}} {{trimslash .RegistryURL}} --index 0
conan remote disable conancenter
```

Keep one remote. With ConanCenter beside this repository, conan takes a recipe from whichever remote answers first, and a public recipe could take the place of your own.{{end}}

The remote's name is free; the snippets name it `{{registryname .Key}}`, after the repository's key. conan joins its paths to the URL itself, so write it without a slash at the end. `conan remote list` shows the remotes in their order.

Left out on purpose: `conan remote add --insecure`, which turns off the check of Quader's certificate. Where the certificate is of a private authority, name that authority's file in conan's `global.conf` as `core.net.http:cacert_path=<file>`.
