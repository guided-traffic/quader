Quader answers a refusal on Go's addresses with one line of text, `<code>: <detail>`, which the go command prints as the server's response.

| Status | Code | Why | What to do |
|---|---|---|---|
| 400 | `invalid_module` | The zip is no module zip, a file breaks the go command's rules, its `go.mod` names another module, or its prefix is not `<module>@<version>/` of the URL | Zip the tag with the snippet's `git archive` line; the detail names the file and the rule |
| 400 | `invalid_module` for `golang.org/toolchain` | The go command checks every Go toolchain against the checksum database, and a local repository passes none through | Get toolchains through a remote of the public proxy; without internet install Go on the machine and set `GOTOOLCHAIN=local` |
| 401 | `credentials_required` | The request carries no credential, and the repository is not open to anonymous readers | Add the `~/.netrc` line; the go command sends it only over `https` |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and write it into `~/.netrc` |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to publish, delete to delete | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first publish of this module would replace a module a remote member of a virtual repository serves | A holder of manage publishes it, or claims the path first |
| 403 | `not_allowed_in_repository` | A rule of the remote holds the version back | Use another version, or ask an administrator about the rule |
| 403 | `populate_not_permitted` | You may read the remote and not fill its cache, or the remote is offline. The version is not stored yet, or it is stored and the remote requires the checksum database, which has not verified it | Have someone who may fill the cache download the version once while the remote is online, or ask for the permission |
| 403 | `go_sumdb_not_relayed` | The go command asked whether the repository passes a checksum database through, and it does not, here or for you | Set `GOSUMDB` as the configure step shows; name your own modules' prefixes in `GONOSUMDB` |
| 404 | `not_found` | The module or the version does not exist here or is hidden from you; for a lookup in the checksum database, a module private to this repository | Check the path and the version; add a private module's prefix to `GONOSUMDB` |
| 405 | `method_not_allowed` | An upload to a remote repository, which takes none | Upload to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | An upload to a virtual repository without a deployment target | Upload to one of its local members |
| 409 | `go_version_exists` | The version is published, in the trash, or was deleted with other files | Publish a new version |
| 409 | `go_path_confused` | The repository holds a module whose path differs from this one's only by case | Publish under the held module's path |
| 413 | `payload_too_large` | The zip is larger than the upload limit of the repository | Make the module smaller; ask an administrator about the limit |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream, or the checksum database the answer names, answered with an error; the file is not served | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent a file whose hash is not the checksum database's; nothing was kept | Tell an administrator; do not work around it |
| 502 | `upstream_digest_missing` | The remote requires the checksum database, and the database does not hold this version | Use a version the database holds, or ask an administrator |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is stored | Retry later |

`verifying module: … 404 Not Found` on a `sumdb/` address names a module the checksum database cannot check through this repository: a module of yours (add its prefix to `GONOSUMDB`), or any module where the repository passes no database through (ask an administrator to set the remote's checksum database). `SECURITY ERROR` means a download's hash differs from `go.sum` or the database: never delete `go.sum` to get past it.
