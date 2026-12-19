`hf upload acme/my-model ./my-model` creates the model if it does not exist yet and makes one commit of the folder's files on `main`; `--revision dev` commits to the branch `dev`, which it creates from `main` when it is missing. `hf upload --repo-type dataset acme/my-dataset ./data` does the same for a dataset, and `dataset.push_to_hub("acme/my-dataset")` of `datasets` commits a dataset's Parquet files. The token needs the right to deploy to {{if eq .Class "virtual"}}the deployment target of this repository: the upload lands there{{else}}this repository{{end}}. `hf` prints the commit's URL, which opens the commit's page here.

A large file travels one of two ways, and neither needs a setting:

| Way | When | What Quader does |
|---|---|---|
| Xet | `hf_xet` is installed, as it is with `huggingface_hub` by default | takes the file's chunks into an upload of its own and puts the file together before the commit |
| LFS | `hf_xet` is not installed, or `HF_HUB_DISABLE_XET=1` is set | takes the file whole, or in parts for a large one, before the commit |

A file of up to 10 MB without a NUL byte goes inside the commit itself. Quader stores every file whole by its SHA-256, so a file reads the same whichever way it came. A person can also upload files on the repository's page with **Upload files**: one commit of the chosen files on a branch, of a model or a dataset.

Branches and tags are `hf`'s: `hf repos branch create acme/my-model dev` and `hf repos tag create acme/my-model v1.0` name a commit, with `--repo-type dataset` a dataset's; a branch moves with each commit to it, a tag stays.
