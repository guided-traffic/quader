{{if .Anonymous}}The repository answers without a credential: Terraform and OpenTofu need no token to install through it.
{{else}}The clients send the token of the mirror's host with every request to the mirror. The snippet above writes it into a `credentials` block for `{{hostport .RegistryURL}}` beside the `provider_installation` block: the file expands no variable, so the shell writes the block with the token in it and makes the file readable by you alone.

Use a token that may read this repository and nothing more. The registry's own account, if the remote has one, stays in Quader: the clients never see it.
{{end}}
The clients fetch a zip from the address the mirror answers with, without the token: the address carries a download grant that ends with the token.
