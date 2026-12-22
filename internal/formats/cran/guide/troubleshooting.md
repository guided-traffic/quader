Quader answers a refusal with one line of plain text: its code, then a sentence. R prints only the status, as in `cannot open URL '…/PACKAGES': HTTP status was '401 Unauthorized'`; `curl --fail-with-body` prints the line.

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `unauthenticated` | The request carries no credential, and the repository is not open to anonymous readers | Write the `~/.netrc` line of the configure snippets, and `options(netrc)` |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and write the line again |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to upload | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first upload of this name would replace a package a remote member of a virtual repository serves | A holder of manage uploads it, or claims the name first |
| 404 | `not_found` | The package, the version or the path does not exist here or is hidden from you | Check the address: R takes the repository's root, not `src/contrib/` |
| 405 | `method_not_allowed` | An upload to a remote repository | Upload to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | An upload to a virtual repository without a deployment target | Upload to one of its local members |
| 409 | `cran_version_exists` | The directory holds this version, or one R holds equal, with other bytes, or holds it in the trash | Upload a new version |
| 409 | `cran_name_taken` | The repository holds the package under another spelling of its name | Upload it under that name |
| 413 | `payload_too_large` | The file is above the repository's bound | Ask an administrator about the bound |
| 422 | `cran_invalid_package` | The file is no R package Quader reads | Build it again; the sentence names the member and the rule |
| 422 | `cran_wrong_path` | The path is not the file's: another name, version, kind or R version | Upload it to the path the sentence names |
| 502 | `upstream_error` | The upstream answered with an error, and nothing is stored | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent a file that is not what its index entry says; nothing was kept | Tell an administrator; do not work around it |

"unable to access index for repository" means R read none of the three index files: the address is not a repository's root, or the request was refused. "package '…' is not available" means no index R read lists the name for this R: check the name's spelling, and that the virtual repository has the member that holds it.
