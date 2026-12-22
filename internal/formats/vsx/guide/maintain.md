A version is deleted on its page, or with ovsx and a token that may **delete**{{if eq .Class "virtual"}} in the deployment target{{end}}:

```sh
export OVSX_PAT="${{.TokenEnvVar}}"
ovsx unpublish acme.hello@1.0.0 --registryUrl {{trimslash .RegistryURL}}
```

Without a version, ovsx deletes the whole extension. Deleted versions go to the trash can, where they can be restored.

A version in the trash still holds its place: a publish of it is refused with `409` until it is restored or deleted for good. **Copy to…** takes a version, with every target platform, into another local repository. An editor keeps a deleted version it has installed.
