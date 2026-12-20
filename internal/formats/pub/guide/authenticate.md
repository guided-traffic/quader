{{if .Anonymous}}This repository is open to anonymous readers: `{{.Client}} pub` reads it without a token. A publish always needs one.
{{else}}`{{.Client}} pub token add {{.RegistryURL}} --env-var {{.TokenEnvVar}}` stores the variable's name. The client reads the token from `{{.TokenEnvVar}}` at each request and sends it below this address alone; the token itself stands in no file and no command. `dart pub` and `flutter pub` share the entry.

Without `--env-var` the command asks for the token and keeps it in plain text in `pub-tokens.json` of Dart's configuration directory (`~/.config/dart` on Linux). Use that form only where nobody else reads your home directory.

In CI, give the token from the CI's secret store:

```yaml
# GitLab CI: {{.TokenEnvVar}} is a masked variable of the project
{{if ne .Class "local"}}variables:
  PUB_HOSTED_URL: "{{.RegistryURL}}"
{{end}}before_script:
  - {{.Client}} pub token add {{.RegistryURL}} --env-var {{.TokenEnvVar}}
```

```yaml
# GitHub Actions
env:{{if ne .Class "local"}}
  PUB_HOSTED_URL: {{.RegistryURL}}{{end}}
  {{.TokenEnvVar}}: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
steps:
  - run: {{.Client}} pub token add {{.RegistryURL}} --env-var {{.TokenEnvVar}}
```

A token is never written into `pubspec.yaml` or `pubspec.lock`. Tokens need a Dart SDK of 2.15 or later and an `https` address. A request answered with `401` makes the client delete its entry: run `{{.Client}} pub token add` again.{{end}}
