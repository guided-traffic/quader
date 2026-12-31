Quader copies a tag into another OCI repository of the installation with everything the image needs: an index's platforms, every config and layer, and the signatures, SBOMs and attestations attached by referrer or by a `sha256-….sig` tag. No byte is copied, the digests stay, and so every signature still holds in the target. Quader's own receipt stays behind: the target gets its own. The target decides the copy as a push: you need the permission to read the source and to deploy to the target, and to overwrite as well when the target's tag names another image already. The target name and tag may differ from the source's, for example `staging/app:1.4.0-rc.2` copied as `release/app:1.4.0`.

The copy is a request of the management API, with a dry run first that lists what the target would refuse:

```shell
printf 'header = "Authorization: Bearer %s"\n' "${{.TokenEnvVar}}" | curl --config - -X POST -H "Content-Type: application/json" \
  -d '{"target": "<project>/<target repository>", "package": "<target name>", "version": "<target tag>", "dryRun": true}' \
  https://{{if .RegistryURL}}{{hostport .RegistryURL}}{{else}}<host>{{end}}/api/v1/projects/{{or .Project "<project>"}}/repositories/{{or .Key "<repository>"}}/packages/<name>/versions/<tag>/copy
```

curl reads the token from standard input, so it is no argument of the command. Without `dryRun` the copy runs; the answer counts the files and lists a message per item the target refused.

From a remote repository only what its cache holds is copied: a platform or a layer no client pulled through it refuses the copy with `oci_not_cached`. Pull the image through the remote first, or copy it from a repository that holds it whole.

A client can also copy through the registry, reading from the source and pushing to the target; the bytes then travel through the client:

| Tool | Command | What it copies |
|---|---|---|
| ORAS | `oras cp -r <source> <target>` | the image with every platform, and with `-r` its referrers: signatures, SBOMs and attestations come along |
| Buildx | `docker buildx imagetools create --tag <target> <source>` | the image with every platform; its referrers stay behind |

A reference is `<host>/<project>/<repository>/<name>:<tag>`.
