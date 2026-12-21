{{if .Anonymous}}This repository is open to anonymous readers: R, renv and pak read it without a credential. An upload always needs a token.
{{else}}R 4.6, renv and pak read the token from `~/.netrc` and send it as HTTP Basic. Quader takes a Quader token as the password whatever the user name is; the snippets use `quader`, the user pak's address names. The line names the host alone, without a port.

The snippet writes the line with `printf`, a builtin of the shell, so the token stands in no command line, no R file, no address and no lockfile. `~/.netrc` keeps it in plain text: the snippet makes the file yours alone. R before 4.6 reads no netrc file.

In CI, write the file from the CI's secret at the job's start, then restore and upload:

```yaml
# GitLab CI: {{.TokenEnvVar}} is a masked variable of the project
before_script:
  - install -m 600 /dev/null "$HOME/.netrc"
  - printf 'machine %s login quader password %s\n' {{bundlehost .RegistryURL}} "${{.TokenEnvVar}}" >> "$HOME/.netrc"
  - echo 'RENV_DOWNLOAD_METHOD=libcurl' >> "$HOME/.Renviron"
script:
  - Rscript -e 'renv::restore()'
  - R CMD build . && curl --fail-with-body --netrc -T *.tar.gz {{.RegistryURL}}src/contrib/
```

```yaml
# GitHub Actions
steps:
  - run: |
      install -m 600 /dev/null "$HOME/.netrc"
      printf 'machine %s login quader password %s\n' {{bundlehost .RegistryURL}} "${{.TokenEnvVar}}" >> "$HOME/.netrc"
      echo 'RENV_DOWNLOAD_METHOD=libcurl' >> "$HOME/.Renviron"
    env:
      {{.TokenEnvVar}}: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
  - run: Rscript -e 'renv::restore()'
```

A token that is present and wrong is refused with `401`; it never falls back to anonymous access.{{end}}
