Composer has no publish command: a version is the zip of the package's source, uploaded with `PUT` to `{{.RegistryURL}}<vendor>/<package>/<version>.zip`. `composer archive --format=zip` writes the zip of the project's folder; `archive.exclude` in `composer.json` leaves out what does not belong in the package, such as `/vendor` and the tests. Quader reads the archive's `composer.json`: its `name` must be the path's, and a `version` it names must be the path's.{{if eq .Class "virtual"}} The virtual repository passes the upload to its deployment target.{{end}}

The repository's page takes the same archive with **Upload package**, and asks for the version where the archive's `composer.json` names none.

Upload from CI when a tag is pushed, with the tag as the version:

```yaml
# GitLab CI
publish:
  rules:
    - if: $CI_COMMIT_TAG
  script:
    - composer archive --format=zip --file=package
    - |
      curl --fail-with-body --config - -T package.zip "{{.RegistryURL}}acme/billing/$CI_COMMIT_TAG.zip" <<EOF
      user = "quader:${{.TokenEnvVar}}"
      EOF
```

```yaml
# GitHub Actions
on:
  push:
    tags: ['*']
jobs:
  publish:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - run: composer archive --format=zip --file=package
      - run: |
          curl --fail-with-body --config - -T package.zip "{{.RegistryURL}}acme/billing/$GITHUB_REF_NAME.zip" <<EOF
          user = "quader:${{.TokenEnvVar}}"
          EOF
        env:
          {{.TokenEnvVar}}: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
```

curl reads the token from its configuration on standard input, so it stands in no process list. A job that runs twice uploads the same archive again, which is accepted.
