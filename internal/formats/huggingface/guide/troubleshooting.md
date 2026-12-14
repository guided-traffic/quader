| What the client reports | Why | What to do |
|---|---|---|
| `401` | The repository is not public and `HF_TOKEN` holds no token, or one that is not valid | Set `HF_TOKEN` as the snippet does, from a valid Quader token |
| `404` with `RepoNotFound` | {{if eq .Class "local"}}The repository has no model of that ID{{else}}The Hub has no model of that ID, or the remote's account cannot read it{{end}} | Check the ID{{if ne .Class "local"}}; a private or gated model needs an account on the remote that can read it{{end}} |
| `404` with `RevisionNotFound` or `EntryNotFound` | The Hub has no such branch, tag or commit, or the commit has no such file | Check the revision and the file's path |
| `502` with `upstream_item_too_large` | The file is larger than the artifact limit of the repository | Ask an administrator to raise the limit |
| `502` with `upstream_integrity_mismatch` | The Hub sent a file that is not the one its commit lists; nothing was kept | Try again; if it stays, tell an administrator |
| A read timeout while another client downloads the same large file | The client waits without a byte while Quader fetches the file once for both | Raise `HF_HUB_DOWNLOAD_TIMEOUT` (seconds) for `huggingface_hub`, or try again once the other download ended |
| A download of a very large file fails after several minutes of `503` | The client reads such a file by Xet, and the repository has not stored it yet: Xet reads only a stored file, and the client waits at most six minutes | Download it again once the repository has it; an administrator can turn on **Start the download when a file is asked for without its content**, which makes the first attempt fetch it |
| The client reaches `huggingface.co` instead | The variable is not set in the client's environment, or set after `huggingface_hub` was imported | Set `HF_ENDPOINT` (`MODEL_ENDPOINT` for llama.cpp) before the client starts |
{{if ne .Class "remote"}}| `403` on `hf upload` | The token may read but not deploy{{if eq .Class "virtual"}} to the deployment target{{end}} | Ask an owner of the repository for the right to deploy |
{{if eq .Class "virtual"}}| `405` with `no_deploy_target` | The virtual repository has no deployment target | Upload to a local repository, or ask an administrator to set the target |
{{end}}| `412` on a commit | The branch moved since the client read it, and the commit named the head it was built on | Run `hf upload` again |
| `409` on deleting a commit | A branch or a tag names the commit | Delete or move the name first |
{{end}}