{{if .Anonymous}}The repository answers without a credential: Terraform and OpenTofu need no token to install from it. A publish still needs one.
{{else}}Terraform and OpenTofu send a token with every request to a registry's host. Give it to them in one of these ways, as the snippets above do:

- In the environment, as {{with hostvar "TF_TOKEN_" .BoundHost}}`{{.}}`{{else}}`TF_TOKEN_<host>`{{end}}: the host with each `.` written `_`, each `-` written `__` and a name outside ASCII in its punycode form. Each run of the client reads it, so a new token takes effect at the next command and no file holds it. The name has no form for a port{{if .BoundHost}}{{if not (hostvar "TF_TOKEN_" .BoundHost)}}, and `{{.BoundHost}}` has one, so use the file below{{end}}{{end}}.
- In the `credentials` block of the CLI configuration file{{if .BoundHost}} for `{{.BoundHost}}`{{end}}: `~/.terraformrc` (`%APPDATA%\terraform.rc` on Windows) for Terraform, `~/.tofurc` (`%APPDATA%\tofu.rc`) for OpenTofu. The file expands no variable, so the snippet writes the block with the token in it and makes the file readable by you alone.
{{- if .CodeLogin}}
- By `terraform login {{if .BoundHost}}{{.BoundHost}}{{else}}<host>{{end}}` (`tofu login` for OpenTofu): the client opens the approval page in your browser, and once you approve it stores a token in `~/.terraform.d/credentials.tfrc.json` that reads every Terraform repository you can read. It needs a browser on the machine; a pipeline uses the variable.
{{- end}}

Use a token that may read this repository and nothing more. A pipeline exports the token of its exchange the same way, right after the exchange, and needs no credentials helper.
{{end}}
The clients fetch the archive of a module from the address the registry answers with, without the token: the address carries a download grant that ends with the token. The token is never written into a module address or a lock file.
