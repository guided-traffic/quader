{{if .Anonymous}}This repository answers anonymous readers: the clients need no token.
{{else}}Use a Quader token with read access to this repository{{if ne .Class "remote"}}, and the right to deploy for an upload{{end}}, not a token of the Hub: Quader signs in to the Hub with the account its administrator configured, and only Quader's members and visibility decide who reads what it keeps. The snippet writes it into `HF_TOKEN` in the Hub's spelling (`hf_qdr…`, the token with `hf_` before it and without its underscores), because llama.cpp sends a token only in the Hub's form; `hf` and `huggingface_hub` send either form.

`hf auth login --token` checks a token against Quader as it checks one against the Hub, and keeps it for later runs:

```sh
hf auth login --token "hf_$(printf %s "${QUADER_TOKEN}" | tr -d _)"
```
{{end}}
{{if ne .Class "local"}}A gated or private model or dataset of the Hub is read with the account the remote is configured with; the clients need no Hub token of their own for it.
{{end}}