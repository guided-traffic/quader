Give a model the server holds a name on the repository's host with `ollama cp`, then push that name. Ollama uploads the layers the repository does not hold yet, then the manifest; the server's key must be registered and allowed to deploy.
{{if .BoundHost}}
```shell
ollama cp llama3.2:3b {{.BoundHost}}/team/llama3.2:3b
ollama push {{.BoundHost}}/team/llama3.2:3b
```
{{end}}