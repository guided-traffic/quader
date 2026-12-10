{{if .Anonymous}}The repository answers without a credential: Terraform and OpenTofu need no token to install from it. A publish still needs one.
{{else}}Terraform and OpenTofu send a token with the requests to a registry's host. Put it into the `credentials` block of the CLI configuration file for the host the module addresses name, as the snippet above does: `~/.terraformrc` (`%APPDATA%\terraform.rc` on Windows) for Terraform, `~/.tofurc` (`%APPDATA%\tofu.rc`) for OpenTofu. Use a token that may read this repository and nothing more; a pipeline uses its own CI token.
{{end}}
The clients fetch the archive of a module from the address the registry names, without the token. The token is never written into a module address or a lock file.
