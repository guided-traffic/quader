{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a registry of Ollama models. Ollama pulls a model from it by its name, `<host>/<namespace>/<model>:<tag>`, and `ollama push` stores one under that name.

A model is its manifest, its config and its layers; a tag names one manifest. Pushing a tag again with other content moves the tag, which needs the right to overwrite.
