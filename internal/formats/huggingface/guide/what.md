{{if eq .Class "local"}}{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} keeps the models your clients upload to it, with their branches and tags. A client reads a model as it reads one on the Hub, by the model's ID (`acme/tiny-model`) and a branch, a tag or a commit. A model is a package here, each commit a version, and every file of a commit is one of that version's.

A file exists here only in a commit: `hf upload` and the repository's **Upload files** make one; Quader refuses a file uploaded on its own and a copy from another repository. A commit is removed whole, and not while a branch or a tag names it.
{{else if eq .Class "virtual"}}{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} serves the models of its member repositories under one address. A model comes whole from one member: the first in the members' order that holds it, a local member before a remote's cache, and a remote's upstream last; two members' commits and branches are never mixed. An upload goes to its deployment target, as if addressed there.
{{else}}{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a cache of the Hugging Face Hub. A client asks it for a model as it asks the Hub, by the model's ID (`Qwen/Qwen2.5-0.5B-Instruct`) and a branch, a tag or a commit; Quader reads the Hub once, keeps every file it fetched by the commit it belongs to, and serves it from then on without asking the Hub again. A model is a package here, each commit a version.

Quader checks each file against the commit's listing before it keeps it: the SHA-256 of a large file, the git digest of a small one. A file that does not match is refused and not kept.
{{end}}
Every client built on `huggingface_hub` reads it: the CLI `hf`, transformers, diffusers, vLLM, SGLang, mlx_lm and TGI, and llama.cpp's `-hf`. Desktop apps that take no endpoint variable (LM Studio, Jan, GPT4All) cannot use it; they can load a file downloaded through it.
{{if eq .Class "remote"}}
The repository serves downloads only: nobody uploads to it. A file larger than 50 GB `huggingface_hub` reads by Xet, which Quader answers from the file it keeps.
{{end}}
