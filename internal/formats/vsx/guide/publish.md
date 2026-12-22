{{if eq .Client "ovsx"}}ovsx reads the token from `OVSX_PAT`. The token needs **deploy** on {{if eq .Class "virtual"}}the deployment target of this repository{{else}}the repository{{end}}:

```sh
export OVSX_PAT="${{.TokenEnvVar}}"
npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl {{trimslash .RegistryURL}}
```

{{else}}An editor publishes nothing. Package the extension with vsce and publish the `.vsix` with ovsx, which reads the token from `OVSX_PAT`. The token needs **deploy** on {{if eq .Class "virtual"}}the deployment target of this repository{{else}}the repository{{end}}:

```sh
export OVSX_PAT="${{.TokenEnvVar}}"
npx ovsx@1.5.0 publish acme.hello-1.0.0.vsix --registryUrl {{trimslash .RegistryURL}}
```

{{end}}Do not pass the token with `--pat`: a command line is visible to every user of the machine.

- An extension built for several target platforms is published with one `.vsix` for each.
- Add `--skip-duplicate` in a pipeline that may publish a version again.
- `ovsx create-namespace` is not needed: the repository keeps no namespaces, and the command succeeds without effect. To reserve a publisher's name for your team, a manager of the {{if eq .Class "virtual"}}deployment target{{else}}repository{{end}} claims `<publisher>.*` in its settings.
- A `.vsix` may be up to 256 MiB.

**From a pipeline without a token.** ovsx's trusted publishing works here: in a GitHub Actions job with `permissions: id-token: write`, or a GitLab CI job whose `id_tokens` sets `OVSX_ID_TOKEN`, `npx ovsx@1.5.0 publish <file>.vsix --registryUrl {{trimslash .RegistryURL}} --trusted-publishing` exchanges the job's ID token for a token that publishes this one extension and lives 15 minutes by default. It needs the CI system offered to the project by an administrator, and a mapping under the project's **CI identity** that grants the job **deploy** of the extension{{if eq .Class "virtual"}} in the deployment target and **read** of this repository{{end}}. Name Quader's base URL as the audience: in `OVSX_OIDC_AUDIENCE` on GitHub, as `aud` of the ID token on GitLab. ovsx's hint about `user-settings/trusted-publishers` names a page of open-vsx.org that Quader does not have: the mapping is the trust.
