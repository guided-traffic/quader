{{if .Anonymous}}This repository is open to anonymous readers: Mix and rebar3 read it without a credential. A publish always needs a token.
{{else}}Mix and rebar3 read the token from `HEX_REPOS_KEY` and send it as it is, without a scheme, with every request; `mix hex.publish` sends `HEX_API_KEY`. Quader takes a Quader token in either. Hex writes neither into a file: set them in each shell or job, from a secret store or the CI's secrets.

In CI, set the variable from the CI's secret, then configure, fetch and publish:

```yaml
# GitHub Actions
env:
  {{.TokenEnvVar}}: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
steps:
  - run: |
      export HEX_REPOS_KEY="${{.TokenEnvVar}}"
      curl -fsS -H "Authorization: $HEX_REPOS_KEY" -o quader.pem {{.RegistryURL}}public_key
      mix hex.repo set hexpm --url {{trimslash .RegistryURL}} --public-key quader.pem --no-oauth-exchange
      mix deps.get
{{- if ne .Class "remote"}}
      HEX_API_URL={{.RegistryURL}}api HEX_API_KEY="${{.TokenEnvVar}}" mix hex.publish --yes
{{- end}}
```

A token that is present and wrong is refused with `401`; it never falls back to anonymous access.{{end}}
