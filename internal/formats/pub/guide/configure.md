{{if eq .Class "local"}}Name this repository at the packages it holds, in the project's `pubspec.yaml`; every other package still comes from pub.dev:

```yaml
dependencies:
  acme_core:
    hosted: {{.RegistryURL}}
    version: ^1.2.0
```

For pub.dev's packages through Quader too, set `PUB_HOSTED_URL` to {{if .ProjectVirtual}}`{{.ProjectVirtual}}`, this project's virtual repository{{else}}a virtual repository of your project{{end}}.{{else}}`PUB_HOSTED_URL` makes this repository the default host: every dependency that names no host of its own comes through it. Set it where `{{.Client}} pub` runs, in your shell's profile or the CI job's environment.

To take one package from here and the rest from pub.dev, leave the variable unset and name this repository at that package:

```yaml
dependencies:
  acme_core:
    hosted: {{.RegistryURL}}
    version: ^1.2.0
```{{end}}

This short form of `hosted` needs `sdk: ">=2.15.0"` or later under `environment`. The long form reads in every SDK:

```yaml
dependencies:
  acme_core:
    hosted:
      name: acme_core
      url: {{.RegistryURL}}
    version: ^1.2.0
```{{if eq .Client "flutter"}}

`PUB_HOSTED_URL` is for packages. The Flutter SDK's own downloads follow `FLUTTER_STORAGE_BASE_URL`. Quader serves them from a generic remote repository with the upstream **Flutter SDK**; its **Set up client** page has the line.{{end}}
