The client prints Quader's sentence for a refused publish, a `401` and a `403`.

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `credentials_required` | The request carries no token, and the repository is not open to anonymous readers | Run `{{.Client}} pub token add` for this address |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and run `{{.Client}} pub token add` again: the client deleted its entry |
| 403 | `forbidden` | The token is valid and lacks the permission: read to fetch, deploy to publish | Ask a manager of the repository for the role |
| 403 | `shadows_remote_package` | The first publish of this package would replace a package a remote member of a virtual repository serves | A holder of manage publishes it, or claims the name first |
| 403 | `quota_exceeded` | The repository or its project is full | Delete what nobody needs; ask an administrator about the quota |
| 404 | `not_found` | The package or the version does not exist here or is hidden from you | Check the name and the address |
| 405 | `method_not_allowed` | A publish to a remote repository | Publish to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | A publish to a virtual repository without a deployment target | Publish to one of its local members |
| 409 | `pub_version_exists` | The version is published with other content, is in the trash or was deleted less than 90 days ago | Publish a new version |
| 409 | `pub_name_taken` | The repository holds the name in another spelling of case | Publish under the spelling the sentence names |
| 413 | `payload_too_large` | The archive is larger than the upload limit of the repository | Make it smaller; `.pubignore` leaves files out |
| 400 | `pub_invalid_name`, `pub_invalid_version`, `pub_invalid_constraint` | A name, a version or a dependency's constraint outside pub's rules | Fix what the sentence names |
| 422 | `pub_invalid_archive` | The archive cannot be read, or its `pubspec.yaml` is missing or invalid | Pack it again with `{{.Client}} pub publish`; the sentence names the entry and the rule |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error or with no pub listing, and nothing is cached | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent an archive whose SHA-256 is not the listing's; nothing was kept | Tell an administrator; do not work around it |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is cached | Retry later |

"url must be https://, insecure repositories cannot use authentication" comes from the client itself: it takes a token for an `https` address only.

"Got TLS error trying to find package" comes from the client too: it trusts the certificate authorities of the machine's certificate store alone and reads no `SSL_CERT_FILE`. Where Quader's certificate is of a private authority, add that authority to the store, on Debian and Ubuntu with `update-ca-certificates`.
