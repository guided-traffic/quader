| What the client reports | Why | What to do |
|---|---|---|
| `401` | The repository is not public and `HF_TOKEN` holds no token, or one that is not valid | Set `HF_TOKEN` to a valid Quader token |
| llama.cpp: `GET failed (401): This endpoint requires an authenticated caller.` | The repository is not public: llama.cpp drops a Quader token | Read the model through a public repository, or download it with `hf` and load the file with `llama-cli -m` |
| `404` with `RepoNotFound` | The Hub has no model of that ID, or the remote's account cannot read it | Check the ID; a private or gated model needs an account on the remote that can read it |
| `404` with `RevisionNotFound` or `EntryNotFound` | The Hub has no such branch, tag or commit, or the commit has no such file | Check the revision and the file's path |
| `502` with `upstream_item_too_large` | The file is larger than the artifact limit of the repository | Ask an administrator to raise the limit |
| `502` with `upstream_integrity_mismatch` | The Hub sent a file that is not the one its commit lists; nothing was kept | Try again; if it stays, tell an administrator |
| A read timeout while another client downloads the same large file | The client waits without a byte while Quader fetches the file once for both | Raise `HF_HUB_DOWNLOAD_TIMEOUT` (seconds) for `huggingface_hub`, or try again once the other download ended |
| `huggingface_hub` asks for Xet, or refuses a file over 50 GB | Quader serves files over plain HTTP and does not offer Xet | Load the model's split files, which most GGUF repositories offer below 50 GB |
| The client reaches `huggingface.co` instead | The variable is not set in the client's environment, or set after `huggingface_hub` was imported | Set `HF_ENDPOINT` (`MODEL_ENDPOINT` for llama.cpp) before the client starts |
