| What the client reports | Why | What to do |
|---|---|---|
| `Invalid module registry hostname` | The first part of the module address is no host with a dot (`localhost` is none) | Use the bound host's full name |
| `Error accessing remote module registry` before any request | The host does not answer `/.well-known/terraform.json`: it is bound to no Terraform repository | Ask your operator to bind the host to the repository |
| `Failed to retrieve available versions` with `401` | The repository is not public and the client sent no valid token for the host | Check the name of `TF_TOKEN_<host>` or the host of the `credentials` block, and the token; a host with a port is named only by the `credentials` block, as `"<host>:<port>"` |
| `Failed to retrieve available versions` with `404` | The repository holds no version of the module, or the host is bound to another repository | Publish the module first; ask your operator which host is bound |
| A provider `does not have a package available for your current platform` | The version was published without a zip of the platform the client runs on | Publish a new version with that platform's zip: a version takes no platform later |
| `422` when publishing | The archive breaks a rule of a module archive, or a provider's file breaks a rule of a release (a part's name, a zip without the executable at its root, an uploaded `SHA256SUMS` that does not name every zip); the answer names it | Pack the configuration files at the archive's root, without links; upload the files of the release under the names goreleaser gives them |
