{{if .Anonymous}}This repository is open to anonymous readers: conan reads it without a login. An upload always needs one.
{{else}}`conan remote login {{registryname .Key}} <user>` asks for the password at conan's hidden prompt: type a token. The user name is free. conan trades the token at Quader for the one it sends from then on, and keeps it in plain text in `.conan.db` of its home folder (`~/.conan2`). Use that form only where nobody else reads your home folder.

`conan remote login -p <token>` is left out: the token would stand in the shell's history and in the process list. So is `credentials.json`, a file with the token in it.

In CI, give the token from the CI's secret store in the two variables conan reads for this remote, and stop at a missing credential instead of waiting at a prompt:

```yaml
# GitLab CI: {{.TokenEnvVar}} is a masked variable of the project
variables:
  CONAN_LOGIN_USERNAME_{{envname (registryname .Key)}}: "ci"
  CONAN_PASSWORD_{{envname (registryname .Key)}}: "${{.TokenEnvVar}}"
before_script:
  - echo "core:non_interactive=True" >> "$(conan config home)/global.conf"
  - conan remote add {{registryname .Key}} {{trimslash .RegistryURL}}{{if ne .Class "local"}} --index 0
  - conan remote disable conancenter{{end}}
  - conan remote auth {{registryname .Key}}
```

```yaml
# GitHub Actions
env:
  CONAN_LOGIN_USERNAME_{{envname (registryname .Key)}}: ci
  CONAN_PASSWORD_{{envname (registryname .Key)}}: {{"${{"}} secrets.{{.TokenEnvVar}} {{"}}"}}
steps:
  - run: |
      echo "core:non_interactive=True" >> "$(conan config home)/global.conf"
      conan remote add {{registryname .Key}} {{trimslash .RegistryURL}}{{if ne .Class "local"}} --index 0
      conan remote disable conancenter{{end}}
      conan remote auth {{registryname .Key}}
```

A job that trades its CI system's ID token for a Quader token sets the password in its script, before `conan remote auth`: `export CONAN_PASSWORD_{{envname (registryname .Key)}}="${{.TokenEnvVar}}"`.

The variables name the remote in upper case with `-` written `_`. A revoked or expired token is answered with `401`; conan then logs in again from the variables or the prompt, or stops with "Conan interactive mode disabled".{{end}}
