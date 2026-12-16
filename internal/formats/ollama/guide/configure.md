Ollama has no registry setting: the first part of a model's name is the host of its registry, and Ollama asks that host's `/v2/`. So a repository answers Ollama only on a host the installation binds to it, and one host serves one repository.
{{if .BoundHost}}
This repository's host is `{{.BoundHost}}`: a model of it is `{{.BoundHost}}/<namespace>/<model>:<tag>`.
{{if .BoundHostPrivate}}
`{{.BoundHost}}` resolves to a private address, and Ollama reads a model's files from such a host only through a proxy. Give the Ollama server `HTTPS_PROXY`, keep `{{.BoundHost}}` out of `NO_PROXY`, and restart it:

| Ollama runs as | Set the variable with |
|---|---|
| the Linux service | `sudo systemctl edit ollama.service`, under `[Service]` the line `Environment="HTTPS_PROXY=http://proxy.example.com:3128"`, then `sudo systemctl restart ollama` |
| the macOS app | `launchctl setenv HTTPS_PROXY http://proxy.example.com:3128`, then quit and start Ollama |
| Windows | the variable `HTTPS_PROXY` in your account's environment, then quit and start Ollama |
| a container | `-e HTTPS_PROXY=http://proxy.example.com:3128` |
{{end}}{{else if .Repository}}
No host is bound to this repository yet. An administrator binds one in `endpoints.<name>.hostRoots` of the installation's values, such as `ollama.example.com: {{.Repository}}`. Until then no Ollama client reaches it.
{{else}}
Name a model by the host your administrator bound to the repository (`endpoints.<name>.hostRoots` of the installation's values): `<host>/<namespace>/<model>:<tag>`.
{{end}}{{if eq .Class "virtual"}}
A model named without a host, such as `llama3.2:3b`, comes from the Ollama library, past Quader. Through this repository it is named with the repository's host and the library's namespace, `library`: `{{if .BoundHost}}{{.BoundHost}}{{else}}<host>{{end}}/library/llama3.2:3b`, from a member that is a remote of the Ollama library.
{{end}}
A remote, or a virtual repository with a remote member, fetches a model it does not hold yet only on an endpoint with `cacheFill: true`. A further endpoint has `false` by default; its bound host then serves only what the repository already holds.

Names compare without regard to case: `Team/Llama3.2` and `team/llama3.2` are one model.
