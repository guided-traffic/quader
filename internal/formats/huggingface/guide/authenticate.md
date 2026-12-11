{{if .Anonymous}}This repository answers anonymous readers: the clients need no token.
{{else}}Both clients send the token in `HF_TOKEN` as a Bearer token. Use a Quader token with read access to this repository, not a token of the Hub: Quader signs in to the Hub with the account its administrator configured, and only Quader's members and visibility decide who reads what it keeps.

`hf auth login --token` checks a token against Quader as it checks one against the Hub, and keeps it for later runs:

```sh
hf auth login --token "${QUADER_TOKEN}"
```
{{end}}
A gated or private model of the Hub is read with the account the remote is configured with; the clients need no Hub token of their own for it.
