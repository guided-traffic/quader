Quader answers a refusal with Cargo's error list, whose `detail` Cargo prints after the status.

| Status | Code | Why | What to do |
|---|---|---|---|
| 400 | `cargo_invalid_name` | The crate's name is outside crates.io's rules | Rename the crate; the detail names the rule |
| 400 | `cargo_invalid_version` | The version is no Semantic Versioning 2.0 version | Set a version such as `1.2.3` |
| 400 | `cargo_invalid_requirement` | A dependency's version requirement is not one Cargo reads | Fix the requirement the detail names |
| 400 | `cargo_invalid_publish` | The publish's body is not the one Cargo writes, or the version's line in the index would be longer than 2 MiB; the detail says which | Publish with `cargo publish`; for the line, with fewer dependencies or features |
| 400 | `cargo_invalid_crate` | The `.crate` could not be read or crosses a bound | Package the crate again; the detail names the entry and the rule |
| 400 | `cargo_manifest_mismatch` | The `Cargo.toml` inside the `.crate` names another name or version, other dependencies or other features than the publish; the detail names the first difference | Publish the `.crate` that `cargo package` wrote for this version |
| 400 | `cargo_unsupported_dependency` | A dependency is one of Cargo's unstable artifact dependencies | Publish without it |
| 401 | `credentials_required` | The request carries no token, and the repository is not open to anonymous readers | Run `cargo login --registry {{registryname .Key}}`, or set the variable of the CI lines above |
| 401 | `invalid_token` | The token is malformed, unknown, expired or revoked | Create a new token and log in again |
| 403 | `forbidden` | The token is valid and lacks the permission: deploy to publish and yank | Ask for the permission, or use a token whose scope includes it |
| 403 | `shadows_remote_package` | The first publish of this crate would replace a crate a remote member of a virtual repository serves | A holder of manage publishes it, or claims the name first |
| 404 | `not_found` | The crate or the version does not exist here or is hidden from you | Check the name and the registry |
| 405 | `method_not_allowed` | A publish or a yank to a remote repository | Publish to a local repository, or through a virtual one |
| 405 | `no_deploy_target` | A publish or a yank to a virtual repository without a deployment target | Publish to one of its local members |
| 409 | `cargo_name_taken` | The repository holds the crate under another spelling of case or of `-` and `_` | Publish under the spelling the detail names |
| 409 | `cargo_version_exists` | The version is published with another `.crate`, or was and was deleted | Publish a new version |
| 409 | `conflict` | The version's line in the index, written again for the yank or the unyank, would be longer than 2 MiB | Delete the version instead, or leave it as it is |
| 413 | `payload_too_large` | The publish is larger than the upload limit of the repository | Make the crate smaller; ask an administrator about the limit |
| 429 | `rate_limited` | Too many requests, or too many rejected credentials from your address | Wait for the period of `Retry-After` |
| 502 | `upstream_error` | The upstream answered with an error or with no sparse index, and nothing is cached | Retry later; tell an administrator when it persists |
| 502 | `upstream_integrity_mismatch` | The upstream sent a `.crate` whose SHA-256 is not the one its line names; nothing was kept | Tell an administrator; do not work around it |
| 504 | `upstream_timeout` | The upstream did not answer in time, and nothing is cached | Retry later |

`no token found for '{{registryname .Key}}'` comes from Cargo itself, before any request: log in, or set the variable. `registry index was not found in any configuration` means the name in `--registry` or `registry =` is not the one of `[registries]`.
