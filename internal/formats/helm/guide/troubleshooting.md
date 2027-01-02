Quader answers a refusal on Helm's addresses with `{"error": "<detail>"}`. Helm prints the status of a failed read; the push plugin and `curl --fail-with-body` print the detail.

| Status | Code | Why | What to do |
|---|---|---|---|
| 400 | `invalid_chart` | The archive is no chart Helm reads, its `Chart.yaml` is refused by Helm's checks, or its file name is not `<name>-<version>.tgz` of its `Chart.yaml` | Build the archive with `helm package`; the detail names the field |
| 400 | `invalid_chart` | The archive holds a file twice, and the two copies differ: a dependency lies in `charts/` both unpacked and as an archive | Remove one of the two and run `helm package` again |
| 400 | `invalid_provenance` | The provenance file is no signed message, or it names another archive's digest | Sign again with `helm package --sign` |
| 401 | `credentials_required` | The request carries no credential, and the repository is not open to anonymous readers | Add the repository with the token, as the configure snippet does |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and run `helm repo add --force-update` with it |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to upload, delete to delete | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first upload of this chart would replace a chart a remote member of a virtual repository serves | A holder of manage uploads it, or claims the name first |
| 404 | `not_found` | The chart, the version or the archive does not exist here or is hidden from you | Run `helm repo update quader`; check the chart's name |
| 405 | `method_not_allowed` | An upload to a remote repository, which takes none | Upload to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | An upload to a virtual repository without a deployment target | Upload to one of its local members |
| 409 | `helm_version_exists` | The chart version is published, in the trash, or was deleted with other bytes | Publish a new version |
| 409 | `helm_name_confused` | The repository holds a chart whose name differs from this one's only by case | Publish under the held chart's name |
| 409 | `helm_provenance_exists` | The version holds its provenance file already | Publish a new version to sign it again |
| 413 | `payload_too_large` | The archive is larger than the upload limit of the repository | Make the chart smaller; ask an administrator about the limit |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error or with no index, and nothing is cached | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent an archive whose digest is not the one its index names; nothing was kept | Tell an administrator; do not work around it |
| 502 | `foreign_host_denied` | The upstream's index names an archive on a host that is neither the upstream nor one of the remote's extra hosts | An administrator adds the host to the remote repository if it is trusted |
| 503 | `object_store_unavailable` | Quader cannot reach its object store; from a remote, the index that names the chart could not be stored | Retry later; tell an administrator when it persists |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is cached | Retry later |
| 507 | `quota_exceeded` | Quader's storage is full; from a remote, the index that names the chart could not be stored | Tell an administrator, who makes room |

`helm repo add` that fails with "is not a valid chart repository" read no `index.yaml` at the URL: the URL is the repository's, `{{.RegistryURL}}`, with its slash, not an archive's. `Error: no repository definition for …` names a dependency whose repository was never added.
