{{if eq .Client "code-server"}}code-server sends the token of `authorizationHeaderToken` as `Authorization: Bearer` on every request to the gallery. The token needs **read** on the repository. Keep it in the environment of the service that starts code-server, never in a file others can read.{{if .Anonymous}} This repository is readable without one, so the snippet sets none.{{end}}{{else}}{{if and (eq .Client "ovsx") (eq .Class "local")}}`ovsx publish` and `ovsx unpublish` send the token of `OVSX_PAT`; `ovsx get` sends none.

{{end}}This {{if eq .Client "ovsx"}}tool's download{{else}}editor{{end}} sends no credential, so the repository's level must be **Public**: then anyone who reaches Quader reads its extensions. A private or internal repository answers every request with `401`, which the editor reports as an extension not found.

To keep a public repository within your organization's network, an administrator limits the endpoint that serves it with exposure rules.{{end}}
