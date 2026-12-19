{{if .Anonymous}}This repository is open to anonymous readers: Composer reads it without a token. An upload always needs one.
{{else}}Quader reads the token as the password of Basic, with any user name, and as `Bearer`. Once Composer has it, it sends it with every request to `{{hostport .RegistryURL}}`, the archives' downloads included.

On your machine, the first `composer require` or `composer install` that reaches the repository stops at its `401` and asks for a user name and a hidden password: type any name, and the token as the password. Composer offers to store both in the global `auth.json` of its home folder, which every project of your user reads. The file holds the token in plain text: only you should be able to read it.

The setup leaves out the other ways, each for a reason:

- `composer config http-basic.<host>` and `bearer.<host>` take the token as an argument, which your shell's history and the process list keep.
- A token in the repository's address: Composer writes that address into `composer.lock`.
- `secure-http: false`: the token would travel in plain text.

In CI, Composer cannot ask. Give it the token in `COMPOSER_AUTH`, which holds what `auth.json` would, from the CI's secret:

```yaml
# GitLab CI
before_script:
  - |
    export COMPOSER_AUTH='{"bearer": {"{{hostport .RegistryURL}}": "'"${{.TokenEnvVar}}"'"}}'
```

```yaml
# GitHub Actions
- run: composer install --no-interaction
  env:
    COMPOSER_AUTH: '{"bearer": {"{{hostport .RegistryURL}}": "{{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}"}}'
```

A token that is present and wrong is refused with `401`; it never falls back to anonymous access.{{end}}
