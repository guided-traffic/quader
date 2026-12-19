{{if .Anonymous}}This repository is open to anonymous readers: Bundler and gem read it without a token. A push and a yank always need one.
{{else}}Quader reads the token as the password of Basic, under any user name; the snippets use `token`. A token that is present and wrong is refused with `401`; it never falls back to anonymous access.

{{if eq .Client "gem"}}gem sends a source's credential only from the user information of its address, so `gem sources --add` keeps the token in plain text in `~/.gemrc` and `gem sources` prints it. RubyGems has no other way. Use gem with a private repository only where nobody else reads your home directory or the command's output, and prefer Bundler: it keeps the token out of every file of the project.{{else}}`bundle config set --global {{bundlehost .RegistryURL}} …` keeps the token in `~/.bundle/config`, for every source on the host `{{bundlehost .RegistryURL}}`, a mirror on it included. `{{bundlevar .RegistryURL}}` gives the same credential from the environment: `BUNDLE_` and the host in upper case, each `.` written `__` and each `-` written `___`. Bundler sends it with every request and never writes it into `Gemfile.lock`, so the `Gemfile`'s source holds no secret.{{end}}

In CI, give the token from the CI's secret store:

```yaml
# GitLab CI
variables:
  {{bundlevar .RegistryURL}}: "token:${{.TokenEnvVar}}"
  GEM_HOST_API_KEY: "${{.TokenEnvVar}}"
```

```yaml
# GitHub Actions
env:
  {{bundlevar .RegistryURL}}: token:{{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
  GEM_HOST_API_KEY: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
```

`{{bundlevar .RegistryURL}}` serves `bundle install`; `GEM_HOST_API_KEY` serves `gem push` and `gem yank`, which send the token as it is, without a scheme.{{end}}
