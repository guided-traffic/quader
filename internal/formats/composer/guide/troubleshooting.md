Quader answers a refusal with `{"error": …, "code": …}`, whose first 200 bytes Composer prints after the status.

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `credentials_required` | The request carries no token, and the repository is not open to anonymous readers | Run Composer in a terminal and type the token at its password prompt, or set `COMPOSER_AUTH` as the CI lines above do |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and replace it in `auth.json` |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to upload and abandon | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first upload of this package would replace a package a remote member of a virtual repository serves | A holder of manage uploads it, or claims the name first |
| 404 | `not_found` | The package, the version or the archive does not exist here or is hidden from you | Check the name and the repository |
| 405 | `method_not_allowed` | An upload to a remote repository | Upload to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | An upload to a virtual repository without a deployment target | Upload to one of its local members |
| 409 | `composer_version_exists` | The version is uploaded with another archive, or was and was deleted | Upload a new version |
| 409 | `composer_too_many_versions` | The package holds 20,000 versions, the most its metadata lists | Delete versions nobody installs |
| 413 | `payload_too_large` | The archive is larger than the upload limit of the repository | Leave out what the package does not need with `archive.exclude`; ask an administrator about the limit |
| 422 | `composer_invalid_name`, `composer_invalid_version` | The path names no Composer package or version, or a dev version | Upload a tagged version at `<vendor>/<package>/<version>.zip` |
| 422 | `composer_invalid_archive` | The zip holds no `composer.json` Composer would read, at its root or in its only folder, or its entry in the package's document would not stay 4 KiB below 1 MiB | Write the archive with `composer archive`; shorten the text the message speaks of |
| 422 | `composer_archive_mismatch` | The archive's `composer.json` names another package or version than the path | Upload it at the path the detail names |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error or is no Composer 2 repository, and nothing is cached | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent an archive whose SHA-1 is not the `shasum` its metadata names; nothing was kept | Tell an administrator; do not work around it |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is cached | Retry later |

"You must be using the interactive console to authenticate" comes from Composer itself, in CI or a script: set `COMPOSER_AUTH`. "Your configuration does not allow connections to http://…" means the repository's address is not HTTPS: use the `https` address of **Set up client**.
