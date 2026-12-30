Quader answers a refusal with one line of text, `<code>: <detail>`, which the clients print as they got it.

| Status | Code | Why | What to do |
|---|---|---|---|
| 400 | `invalid_filename` | The file's name is neither a wheel's nor a source distribution's (`.whl`, `.tar.gz`, `.zip`); eggs, `.exe` and `.tar.bz2` are not taken | Build the files with `python -m build`, `uv build` or `poetry build` |
| 400 | `invalid_distribution` | The archive could not be read, holds a file twice with different content, has no or two metadata files, or its metadata names another project or version than its file name or has a `Requires-Python` longer than 4,096 characters | Build the file again; the detail names the rule |
| 400 | `digest_mismatch` | The SHA-256 or MD5 the client sent is not the file's: the file changed on its way | Upload again |
| 400 | `digest_required` | The upload sent no digest | Use Twine, uv or Poetry, which send one |
| 400 | `attestation_invalid` | An attestation failed its check, or the upload's token is no CI job's; the detail names the attestation and the reason | Make the attestations in the CI job that uploads with its CI token; with a person's token, upload without them. If the detail says the public Sigstore root is out of use, upload again once an administrator sees it in use |
| 401 | `credentials_required` | The request carries no credential, and the repository is not open to anonymous readers | Set the credential as the configure snippet does |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to upload | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first upload of this project would replace a project a remote member of a virtual repository serves | A holder of manage uploads it, or claims the name first |
| 404 | `not_found` | The project, the version or the file does not exist here or is hidden from you | Check the name and the address; the index is the repository URL with `simple/` |
| 405 | `method_not_allowed` | An upload to a remote repository, which takes none | Upload to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | An upload to a virtual repository without a deployment target | Upload to one of its local members |
| 409 | `pypi_file_exists` | A file of this name is published, or was and was deleted, with other bytes | Publish a new version |
| 413 | `payload_too_large` | The file is larger than the upload limit of the repository | Make the file smaller; ask an administrator about the limit |
| 413 | `attestations_too_large` | The attestations of one file are longer than 256 KiB together | Attach fewer attestations to the file |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error or with no index page, and nothing is cached | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent a file whose SHA-256 is not the one its page announces; nothing was kept | Tell an administrator; do not work around it |
| 502 | `foreign_host_denied` | The upstream's page names a file on a host that is neither the upstream nor one of the remote's extra hosts | An administrator adds the host to the remote repository if it is trusted |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is cached | Retry later |

A client that sends no credential at all, though the configure snippet was followed, often reads another host's line of `~/.netrc` or another index's settings: `pip config list` and `uv` with `-v` show what they read.
