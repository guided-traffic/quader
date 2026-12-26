conan prints Quader's code and sentence for a refused upload, such as `conan_revision_mismatch: The manifest names conanfile.py with another MD5.`; for other answers it prints the status.

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `unauthenticated` | The request carries no token, and the repository is not open to anonymous readers | Run `conan remote login {{registryname .Key}}` |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and log in again |
| 403 | `forbidden` | The token is valid and lacks the permission: read to install, deploy to upload, delete to remove | Ask a manager of the repository for the role |
| 403 | `shadows_remote_package` | The first upload of this recipe would replace one a remote member of a virtual repository serves | A holder of manage uploads it, or claims the name first |
| 404 | `not_found` | The recipe, the revision or the file does not exist here or is hidden from you | Check the reference and the remote |
| 405 | `method_not_allowed` | An upload or a removal at a remote repository | Upload to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | An upload to a virtual repository without a deployment target | Upload to one of its local members |
| 400 | `conan_invalid_reference` | A name, version, user or channel outside Conan's rule | Use lower-case letters, digits, `_`, `+`, `.` and `-` |
| 400 | `conan_invalid_upload` | A file conan does not upload, one that arrived damaged, or a binary whose recipe revision is not here | Upload the recipe first, then its binaries |
| 400 | `conan_revision_mismatch` | The revision's files are not what its manifest says | Create the package again and upload it |
| 400 | `conan_invalid_manifest`, `conan_invalid_conaninfo`, `conan_invalid_archive` | A file cannot be read, or an archive holds a link out of the package or is too large | Create the package again; the sentence names the file and the rule |
| 400 | `conan_revision_complete` | The revision is complete and the file has other bytes | Create a new revision |
| 400 | `conan_search_too_large` | The pattern matches more than 10,000 references, or a revision's binaries are too many to list | Name more of the recipe, or ask for one binary |
| 400 | `quota_exceeded` | The repository or its project is full | Delete what nobody needs; ask an administrator about the quota |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error, and nothing is stored | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent a file that is not what its revision says; nothing was kept | Tell an administrator; do not work around it |

"not a valid Conan remote" comes from conan itself: the URL answers, but not as a Conan 2 remote. Check that it ends in `/api/conan/<project>/<repository>` and that no proxy answers in Quader's place.
