{{if eq .Class "local"}}{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} keeps the models your clients commit to it, with their branches and tags. A client reads a model as it reads one on the Hub, by the model's ID (`acme/tiny-model`) and a branch, a tag or a commit. A model is a package here, each commit a version, and every file of a commit is one of that version's.

A file exists here only in a commit: Quader refuses a file uploaded on its own and a copy from another repository. A commit is removed whole, and not while a branch or a tag names it.

Quader does not take a client's commit yet: `hf upload`, `create_repo` and the creation of a branch or a tag answer `501 Not Implemented` until a later release builds them.
{{else}}{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a cache of the Hugging Face Hub. A client asks it for a model as it asks the Hub, by the model's ID (`Qwen/Qwen2.5-0.5B-Instruct`) and a branch, a tag or a commit; Quader reads the Hub once, keeps every file it fetched by the commit it belongs to, and serves it from then on without asking the Hub again. A model is a package here, each commit a version.

Quader checks each file against the commit's listing before it keeps it: the SHA-256 of a large file, the git digest of a small one. A file that does not match is refused and not kept.
{{end}}
Every client built on `huggingface_hub` reads it: the CLI `hf`, transformers, diffusers, vLLM, SGLang, mlx_lm and TGI, and llama.cpp's `-hf`. Desktop apps that take no endpoint variable (LM Studio, Jan, GPT4All) cannot use it; they can load a file downloaded through it.
{{if ne .Class "local"}}
The repository serves downloads only: nobody uploads to it. Quader serves files over plain HTTP and does not offer Xet, so `huggingface_hub` cannot download a single file larger than 50 GB through it.
{{end}}
