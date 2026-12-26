# Hugging Face

Cache models and datasets of the Hugging Face Hub for hf, datasets and llama.cpp, keep your own, and see which commits and files Quader holds.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Remote | the models and datasets of the Hub, or of a Hub-compatible upstream, each file checked against its commit's listing before it is kept | by the endpoint variable of the client: `HF_ENDPOINT` for `hf`, `huggingface_hub` and `datasets`, `MODEL_ENDPOINT` for llama.cpp |
| Local | the models and datasets your clients commit, with their branches and tags | the same variables |
| Virtual | its members' models and datasets at one address: each from the one member that has it, an upload into its deployment target | the same variables |

A model or a dataset is a package, each commit of it a version; a dataset's name starts with `datasets/`. A file of a local repository exists only in a commit: Quader refuses a file uploaded on its own and a copy into a local repository.

## Create a repository

**New Hugging Face repository** offers remote, local and virtual. A remote offers the Hub with `https://huggingface.co/` in the field; **Test connection** checks it before the repository is saved.

![The upstream of a new Hugging Face repository: the preset Hugging Face, the optional Hub access token and the Upstream details with the largest file](../shots/new-huggingface.light.webp)

| Field | Where | Value |
|---|---|---|
| **Hub access token (optional)** | the upstream | a token of a Hub account, for gated and private models |
| **Largest file in bytes** | **Upstream details** | `161061273600` # default (150 GiB); a larger file is refused before it is fetched |
| The cache periods | **Upstream details** | how long a branch's commit and an answer "not found" are kept before the Hub is asked again |
| **Start the download when a version is asked for** | **Upstream details** | on # default: a client that reads a model's information or a file's headers starts the download of the files and the model card in the background |
| **Files to download ahead** | **Advanced settings**, **Hugging Face settings** | `*.json`, `*.safetensors`, `*.txt`, `*.model`, `*.jinja` # default |

The token is the remote's one Hub account. **Everyone who may read the repository reads what that account may**: a gated model the account was granted, a private model it can see. Once Quader holds a file, its members and the repository's visibility alone decide who reads it.

## Configure the client

**Set up client** writes the variables. Use a Quader token with read access to the repository, not one of the Hub. `HF_TOKEN` holds it in the Hub's spelling, `hf_qdr…` (the token with `hf_` before it and without its underscores), because llama.cpp sends a token only in that form; `hf` takes either.

```sh
# example: the remote hf-models of the project platform
export HF_ENDPOINT=https://quader.example.com/api/huggingface/platform/hf-models
export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" | tr -d _)"
hf download Qwen/Qwen2.5-0.5B-Instruct
```

llama.cpp reads `MODEL_ENDPOINT`, with a trailing slash, before `HF_ENDPOINT`, and loads the commit the default branch names:

```sh
export MODEL_ENDPOINT=https://quader.example.com/api/huggingface/platform/hf-models/
export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" | tr -d _)"
llama-cli -hf Qwen/Qwen2.5-0.5B-Instruct-GGUF
```

## Upload to a local repository

Uploading needs a Quader token with **deploy** on the repository, deleting one with **delete**.

```sh
# example: the local hf-local of the project platform
export HF_ENDPOINT=https://quader.example.com/api/huggingface/platform/hf-local
export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" | tr -d _)"
hf repos create acme/tiny
hf upload acme/tiny ./tiny-config
hf repos tag create acme/tiny v1.0 -m "First release"
```

| Act | What Quader does |
|---|---|
| `hf repos create acme/tiny` | makes the model with an empty first commit on `main`; a name without an organisation lands under your user name |
| `hf repos create … --private` | refused in a repository others read: who reads a model is the repository's members and visibility |
| `hf upload` | creates the model if needed, then one commit on `main` or the branch `--revision` names, created from `main` |
| `hf repos branch create`, `hf repos tag create` | a branch from `main` or `--revision`; a tag. A branch and a tag never share a name; `main` stays |
| `hf repos delete acme/tiny`, or deleting the model's folder on the screen | the model goes to the trash can whole, with its branches and tags; a restore brings it back unless a model of its name exists again |

A text file of up to 10 MB travels inside the commit, a larger or binary one by Xet, or by LFS with `HF_HUB_DISABLE_XET=1` or without `hf_xet`.

### Upload files on the screen

**Upload files** on a local repository's page, or a virtual one's with a deployment target, makes one commit of chosen files or a folder:

| Field | Value |
|---|---|
| **Kind** | **Model** # default, or **Dataset** |
| **ID** | `organization/name`; a new one is created |
| **Branch** | `main` # default |
| **Summary** | `Upload files` # default; in English whatever the screen's language |

The browser hashes each file before it is sent. A file by LFS above the repository's upload limit, 150 GiB by default, is refused before a byte is sent.

## Datasets

`hf` names a dataset with `--repo-type dataset`; the Python library `datasets` reads `HF_ENDPOINT` and `HF_TOKEN` as well.

```sh
hf download --repo-type dataset stanfordnlp/imdb
hf upload --repo-type dataset acme/tickets ./data
```

```python
from datasets import load_dataset
tickets = load_dataset("acme/tickets")
tickets.push_to_hub("acme/tickets")
```

![A dataset's commit: the dataset card with the licence, the tasks and the rows on the facts line](../shots/huggingface-dataset.light.webp)

A dataset's pages say **Dataset card** where a model's say **Model card**, with **Tasks** and **Rows** on the facts line. A remote also holds the Hub's Parquet conversion, `refs/convert/parquet`, named **parquet conversion**. `hf datasets parquet` asks the Hub itself, with your token: use `hf download` instead.

## A model or dataset that was renamed

A remote answers an old name (`gpt2`) with a redirect to the current one (`openai-community/gpt2`), as the Hub does. What was stored before a rename stays listed under the old name; its files are fetched again.

A rule applies to the name a request carries: where only allowed packages are delivered, allow both names if clients use the old one. Start background downloads by the current name.

## Through a virtual repository

A virtual repository answers each model or dataset from one member: by a claim or pin rule, else a local member that holds it, then a
remote member that keeps it, then one whose upstream has it. Two members' commits are never mixed.

The upload commands above write into its deployment target, and every address the client gets back is the virtual repository's. Without a
target an upload answers `405 no_deploy_target`.

Creating a model a remote member already serves hides the upstream's model for every client. **That needs manage**: with deploy alone
`hf repos create` is refused with `shadows_remote_package`; with manage the audit log records the shadowed remote.

## Commits and files

A model's page lists its commits newest first by their date (**Committed**), named as the table shows, with when the repository stored them (**Fetched**, or **Published** in a local repository). A partly stored commit shows **1.9 GiB of 5.4 GiB**. The filter finds a commit by its hash or a branch's or tag's name.

| Name of a commit | When |
|---|---|
| main, v1.0 | the branch `main` and the tag `v1.0` resolve to it now |
| formerly main | the repository stored it through `main`, which names another commit now |
| Upload files, and the date | a commit of a local repository no branch or tag names any more: its summary and its date |
| Commit from and the date, or "today 10:15" | a client fetched it by its hash; the date is the Hub's |

A commit's **Details** tab shows its hash with a copy button.

A commit's **Files** tab lists the first 1,000 files with their size and whether Quader stores them; the fingerprint button opens a file's digest. A stored file's path is its download.

Both pages show only what the repository stored and refresh themselves.

## The model card

A model's card is the `README.md` of a commit, fetched with the files a client asked for when **Start the download when a version is asked for** is on.

| Where | What it shows |
|---|---|
| The model's page | the card of the latest commit, the one `main` names, headed by its name: **Model card of main, v1.0** |
| A commit's page | the tab **Model card**, and on the facts line the card's licence, **Base model** and **Task** |
| The tab **Upstream** of the repository, for a model Quader does not hold | the card the Hub serves for the model's default branch, read when you open it and not kept |

Quader shows the card's text, not its YAML header. A picture from another site is a link; one stored in the model is left out.

The card's text is the repository's wiki: only a reader of the wiki sees it ([Visibility](../administer/repositories.md#visibility)). The
facts line shows to every reader, and `README.md` downloads with the model's files.

## Limits

- A file larger than the repository's **Largest file in bytes** is refused before a byte is fetched.
- `huggingface_hub` reads a file larger than 50 GB (the server setting `huggingface.xet_read_threshold`) by Xet, which Quader answers
  from the file it keeps. The first Xet download of a file a remote does not keep waits up to six minutes.
  A Bastion keeps a file read by Xet only up to its largest object (`bastion.cache.max_object_bytes`, 2 GiB by default) and reads a
  larger one from the main installation for every reader.
- A file uploaded by Xet counts up to twice its size toward its uploader's staged bytes (the server setting
  `storage.uploads.max_staged_bytes`, 256 GiB by default) until its commit: upload a larger file with `HF_HUB_DISABLE_XET=1`.
- One LFS request covers about 1.5 TiB by default: commit fewer files or raise `storage.uploads.part_size`.
- One commit deletes at most 1,000 folders of a model with 100,000 files.
- A model's organisation and name have up to 96 characters each.
- A local model or dataset holds at most 10,000 branches and tags, also after a restore; a tag's message at most 4 KiB.
- Spaces are not served.
- Desktop apps without an endpoint variable (LM Studio, Jan, GPT4All) can only load a file downloaded through the repository.
