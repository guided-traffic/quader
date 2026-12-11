{{if .Repository}}`{{.Repository}}`{{else}}This repository{{end}} is a cache of the Hugging Face Hub. A client asks it for a model as it asks the Hub, by the model's ID (`Qwen/Qwen2.5-0.5B-Instruct`) and a branch, a tag or a commit; Quader reads the Hub once, keeps every file it fetched by the commit it belongs to, and serves it from then on without asking the Hub again. A model is a package here, each commit a version.

Quader checks each file against the commit's listing before it keeps it: the SHA-256 of a large file, the git digest of a small one. A file that does not match is refused and not kept.

Every client built on `huggingface_hub` reads it: the CLI `hf`, transformers, diffusers, vLLM, SGLang, mlx_lm and TGI, and llama.cpp's `-hf`. Desktop apps that take no endpoint variable (LM Studio, Jan, GPT4All) cannot use it; they can load a file downloaded through it.

The repository serves downloads only: nobody uploads to it. Quader serves files over plain HTTP and does not offer Xet, so `huggingface_hub` cannot download a single file larger than 50 GB through it.
