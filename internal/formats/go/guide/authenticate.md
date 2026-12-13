{{if .Anonymous}}This repository is open to anonymous readers: the go command reads it without a credential. A publish always needs a token.
{{else}}The go command reads credentials from `~/.netrc` (`GOAUTH=netrc`, its default) and sends them as HTTP Basic, only over `https`. Quader takes a Quader token as the password whatever the user name is; the snippets use `quader`. The line names the host as the go command looks it up, with the port when the address has one: `{{hostport .RegistryURL}}`.

The snippet writes the line with `printf`, a builtin of the shell, so the token stands in no command line the process list shows. `~/.netrc` keeps it in plain text: the snippet makes the file yours alone. On Windows the go command reads `%USERPROFILE%\_netrc`.

In CI, write the line into a file of the job and point `NETRC` at it:

```yaml
# GitLab CI
before_script:
  - printf 'machine %s login quader password %s\n' "{{hostport .RegistryURL}}" "${{.TokenEnvVar}}" > "$CI_PROJECT_DIR/.netrc"
  - export NETRC="$CI_PROJECT_DIR/.netrc"
```

```yaml
# GitHub Actions
- run: |
    printf 'machine %s login quader password %s\n' "{{hostport .RegistryURL}}" "${{.TokenEnvVar}}" > "$RUNNER_TEMP/.netrc"
    echo "NETRC=$RUNNER_TEMP/.netrc" >> "$GITHUB_ENV"
  env:
    {{.TokenEnvVar}}: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
```

A token that is present and wrong is refused with `401`; it never falls back to anonymous access. After a `401` the go command reads `~/.netrc` again and retries once.{{end}}
