Quader answers a refusal with one line, `<code>: <sentence>`, which gem prints as it comes and Bundler names with its status.

| Status | Code | Why | What to do |
|---|---|---|---|
| 401 | `credentials_required` | The request carries no token, and the repository is not open to anonymous readers | Set the credential of the snippets above, or the variable of the CI lines |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and set it again |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to push and yank | Ask a manager of the repository for the role Developer |
| 403 | `shadows_remote_package` | The first push of this gem would replace a gem a remote member of a virtual repository serves | A holder of manage pushes it, or claims the name first |
| 404 | `not_found` | The gem or the version does not exist here, is yanked or is hidden from you | Check the name and the source. A remote knows a file under the upstream's name alone: a gem of `mswin32` is not at `x86-mswin32` |
| 405 | `method_not_allowed` | A push or a yank to a remote repository | Push to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | A push or a yank to a virtual repository without a deployment target | Push to one of its local members |
| 409 | `rubygems_name_taken` | The repository holds the gem under another spelling of case | Push under the spelling the sentence names |
| 409 | `rubygems_version_exists` | The file of this version and platform, or its build for this platform and Ruby, is published with other bytes, was and was deleted, or equals a published version in RubyGems' order (`1.0` and `1.0.0`) | Push a new version |
| 413 | `payload_too_large` | The push is larger than the upload limit of the repository | Make the gem smaller; ask an administrator about the limit |
| 422 | `rubygems_invalid_gem` | The `.gem` could not be read or crosses a bound | Build the gem again with `gem build`; the sentence names the entry and the rule |
| 422 | `rubygems_invalid_name`, `rubygems_invalid_version`, `rubygems_invalid_platform`, `rubygems_invalid_requirement` | A name, a version, a platform or a dependency's requirement outside RubyGems' rules, or a file name that reads as another gem's | Fix what the sentence names |
| 422 | `rubygems_yank_platform` | A yank with `--platform` of a version with files of several platforms | Yank without `--platform`, or delete the one file |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error or with no gem source, and nothing is cached | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent a `.gem` whose SHA-256 is not the one its line names; nothing was kept | Tell an administrator; do not work around it |
| 502 | `upstream_package_mismatch` | The upstream sent another gem, version or platform than the file's name says; nothing was kept | Tell an administrator; do not work around it |
| 503 | `unavailable` | A virtual repository's first build is not ready yet | Retry after the period of `Retry-After` |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is cached | Retry later |

Bundler's own words: "Authentication is required for {{bundlehost .RegistryURL}}" means it sent no credential, "Bad username or password" that the token was refused. A `bundle install` that cannot find a locked version names a version yanked or deleted since the lock was written.
