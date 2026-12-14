# Hugging Face

Cache models of the Hugging Face Hub for hf, huggingface_hub and llama.cpp, see which commits of a model Quader holds, and which of their files.

| Class | What it serves | How a client reaches it |
|---|---|---|
| Remote | the models of the Hub, or of a Hub-compatible upstream, each file checked against its commit's listing before it is kept | by the endpoint variable of the client: `HF_ENDPOINT` for `hf` and `huggingface_hub`, `MODEL_ENDPOINT` for llama.cpp |
| Local | the models your clients commit, with their branches and tags | the same variables |
| Virtual | its members' models at one address: each model from the one member that has it, an upload into its deploy target | the same variables |

A model is a package, each commit of it a version. A file of a local repository exists only in a commit: Quader refuses a file uploaded on its own and a copy into a local repository. A client creates and deletes a model, commits to a branch, and creates and deletes branches and tags. A commit takes text files of up to 10,000,000 bytes inline. A larger or binary file travels by LFS or Xet; `huggingface_hub` picks Xet when `hf_xet` is installed.

## Create a repository

**New Hugging Face repository** offers the Hub as its upstream with `https://huggingface.co/` in the field; **Test connection** checks it before the repository is saved.

![The upstream of a new Hugging Face repository: the preset Hugging Face, the optional Hub access token and the Upstream details with the largest file](../shots/new-huggingface.light.png)

| Field | Where | Value |
|---|---|---|
| **Hub access token (optional)** | the upstream | a token of a Hub account, for gated and private models |
| **Largest file in bytes** | **Upstream details** | `161061273600` # default (150 GiB); a larger file is refused before it is fetched |
| The cache periods | **Upstream details** | how long a branch's commit and an answer "not found" are kept before the Hub is asked again |
| **Start the download when a version is asked for** | **Upstream details** | on # default: a client that reads a model's information or a file's headers starts the download of the files and the model card in the background |
| **Files to download ahead** | **Advanced settings**, **Hugging Face settings** | `*.json`, `*.safetensors`, `*.txt`, `*.model`, `*.jinja` # default |

The token is the remote's one Hub account. **Everyone who may read the repository reads what that account may**: a gated model the account was granted, a private model it can see. Once Quader holds a file, its members and the repository's visibility alone decide who reads it.

## Configure the client

**Set up client** writes the variables for the repository you look at. Use a Quader token with read access to the repository, not a token of the Hub. `HF_TOKEN` holds it in the Hub's spelling, `hf_qdr…` (the token with `hf_` before it and without its underscores), because llama.cpp sends a token only in that form; `hf` takes either.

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

Point `HF_ENDPOINT` at the local repository and use a Quader token with **deploy** on it; deleting a model, a branch or a tag needs **delete**.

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
| `hf repos create acme/tiny` | makes the model with a first commit on `main` that holds no file; a name without an organisation (`hf repos create tiny`) lands under your user name; a model that exists is left as it is |
| `hf repos create … --private` | refused in a repository others read: who reads a model is the repository's members and visibility |
| `hf upload` | one commit on the branch (`main` unless `--revision` names another), with the files that changed; Quader draws the commit's hash |
| `hf repos branch create`, `hf repos tag create` | a branch from `main`, or from the revision `--revision` names; a tag on a branch. A branch and a tag never share a name, and `main` is not deleted |
| `hf repos delete acme/tiny` | the model with every commit, branch and tag goes to the trash can in one operation. Restored, it comes back with its commits that hold files; a model created again under the same name since is not overwritten: the restore refuses it with `model_exists` |

## Through a virtual repository

A virtual repository answers each model from one member: a claim or pin rule first, then the first local member that holds it, then a
remote member that keeps it, then a remote member whose upstream has it. Two members' commits are never mixed.

With `HF_ENDPOINT` at the virtual repository the commands above upload into its deploy target, and every address the client gets back is
the virtual repository's. Without a deploy target an upload answers `405 no_deploy_target`.

Creating a model a remote member already serves hides the upstream's model for every client. **That needs manage**: with deploy alone
`hf repos create` is refused with `shadows_remote_package`; with manage the audit log records the shadowed remote.

## A model's commits and files

A model's page lists the commits the repository holds, newest first by the Hub's date of the commit (**Committed**), each named by the branches and tags that resolve to it now, with when the repository stored its first file (**Fetched**). A model opened in the repository's list shows its ten newest the same way. A commit no branch or tag names any more keeps the name it was stored under: **formerly main**. A commit a client fetched by its hash alone is named by the Hub's date of the commit: **Commit of** and the date. **Latest**, the package list and the search name a model's latest commit the same way. The page also shows how much of the commit the repository holds: **1.9 GiB of 5.4 GiB** while files of the commit's listing are not stored, the size alone once every file is. The filter finds a commit by its hash or by a branch's or a tag's name.

| Name of a commit | When |
|---|---|
| main, v1.0 | the branch `main` and the tag `v1.0` resolve to it now |
| formerly main | the repository stored it through `main`, which names another commit now |
| Commit of and the date | a client fetched it by its hash; the date is the Hub's |

The hash of a commit is a detail: the commit's **Details** tab shows it whole, with a copy button, beside its branches and tags and the date of the commit. The address of a commit's page and every client command keep the hash.

A commit's **Files** tab lists every file of its listing with its size and whether Quader stores it. The fingerprint button at the end of the size opens the file's digest with a copy button: the SHA-256 of a large file, the git blob ID of a small one. A stored file's path is its download; a file not stored is listed without a link: a client that asks for it makes Quader fetch it. The tab lists the first 1,000 files by path and says how many the listing names.

Both pages read only what the repository stored, never the Hub, and read themselves again every few seconds while a background download of the model runs.

## The model card

A model's card is the `README.md` of a commit. Quader fetches it with the files a client asked for when **Start the download when a version is asked for** is on.

| Where | What it shows |
|---|---|
| The model's page | the card of the latest commit, the one `main` names, headed by its name: **Model card of main, v1.0** |
| A commit's page | the tab **Model card**, and on the facts line the card's licence, **Base model** and **Task** |
| The tab **Upstream** of the repository, for a model Quader does not hold | the card the Hub serves for the model's default branch, read when you open it and not kept |

Quader shows the card's text, not its header of facts (the YAML between the two `---` lines). A picture from another site is a link; a picture stored in the model itself is left out. A commit whose card the Hub did not serve, or that has none, shows no card; its files are stored and served as before, and the download ends done.

## Limits

- A file larger than the repository's **Largest file in bytes** is refused before a byte of it is fetched.
- `huggingface_hub` reads a file larger than 50 GB (the server setting `huggingface.xet_read_threshold`) by Xet, which Quader answers
  from the file it keeps. A remote fetches a file it does not keep yet first. With **Start the download when a version is asked for**
  on, the first Xet download starts that fetch and waits up to six minutes for it. With it off, download the file once by plain HTTP
  first. A file read by Xet cannot be downloaded through a Bastion.
- A file uploaded by Xet counts up to twice its size toward the staged bytes of its uploader (the server setting
  `storage.uploads.max_staged_bytes`, 256 GiB by default) until its commit: upload a larger file with `HF_HUB_DISABLE_XET=1`, by LFS.
- Datasets and Spaces are not served.
- Desktop apps that take no endpoint variable (LM Studio, Jan, GPT4All) cannot use the repository; they can load a file downloaded through it.
