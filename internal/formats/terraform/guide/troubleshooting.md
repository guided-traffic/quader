| What the client reports | Why | What to do |
|---|---|---|
| `Failed to retrieve available versions` with `404` | The host is not bound to this repository, or the repository holds no version of the module | Ask your operator which host is bound; publish the module first |
| `401` from the registry | The repository is not public and the client sent no valid token for the host | Check the `credentials` block's host name and the token |
| `Error accessing remote module registry` before any request | The host does not answer `/.well-known/terraform.json`: it is bound to no Terraform repository | Ask your operator to bind the host to the repository |
| `422` when publishing | The archive breaks a rule of a module archive; the answer names it | Pack the configuration files at the archive's root, without links |
