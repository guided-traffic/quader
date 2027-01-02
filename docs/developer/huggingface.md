# The Hugging Face format

The format `huggingface` ([formats/huggingface.md](../spec/formats/huggingface.md)) serves the Hugging Face Hub's API for models and
datasets to `huggingface_hub` (the CLI `hf`, transformers, diffusers, datasets) and to llama.cpp's `-hf`, which take the repository's
URL as their endpoint (`HF_ENDPOINT`, `MODEL_ENDPOINT`). It has the classes `local`, `remote` and `virtual`. A model is a package named
by its ID (`org/name`), a dataset the package `datasets/<id>`; a commit is a version, and every file of a commit an item of that version.
A commit is no release: the format ranks commits by their text for the delivery rules, and the screens name a commit by the branches
and tags that point at it. What it declares beside the other formats is in [format-capabilities.md](format-capabilities.md).

```mermaid
flowchart LR
  C["hf download / from_pretrained<br/>GET {id}/resolve/{rev}/{path}"] --> R["handlers.go: read on the model,<br/>revision → commit, delivery rules"]
  R --> L["local: rows of the data port<br/>(commits, listings, refs)"]
  R --> M["remote: model info, refs and listing<br/>as metadata; the file as an artifact"]
  R --> V["virtual: one member per package<br/>and request, never merged"]
  U["hf upload: preupload, LFS batch<br/>or Xet, then the commit"] --> W["commit.go: the commit's listing,<br/>files linked or spooled"]
```

A model and the dataset of the same ID are two packages and resolve apart; a dataset's routes and paths are the twins of a model's below
`datasets/` and `api/datasets/` (R-HF-040 to R-HF-042), and each path helper reads the type from the package name.

## The files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/huggingface/format.go) | The descriptor: classes, presets (huggingface.co), catalogue, settings, the route table of the remote class |
| [names.go](../../internal/formats/huggingface/names.go) | The grammars of a model or dataset ID, a revision and a file path, and the canonical paths (R-HF-002, R-HF-041). `ValidFilePath` is what a commit may store, `ValidListedPath` what an upstream's listing or a request may name (Q-HF-184) |
| [handlers.go](../../internal/formats/huggingface/handlers.go) | Every read route: model info, tree, paths-info, refs, `resolve`; the answer is rendered by the format, never passed through |
| [tree_pages.go](../../internal/formats/huggingface/tree_pages.go) | The pages of a tree longer than a remote reads of one page (`treePageBytes`): the cursor, a count of the answer's entries, and the `Link` to the next page by the commit (Q-HF-40760) |
| [errors.go](../../internal/formats/huggingface/errors.go), [refusal.go](../../internal/formats/huggingface/refusal.go) | The Hub's error shape (`{"error": …}`, `X-Error-Code`, `X-Error-Message`); the reading of the Hub's 401 and 403, a gated model included, whose masked listing [listing.go](../../internal/formats/huggingface/listing.go) turns into the same refusal |
| [remote.go](../../internal/formats/huggingface/remote.go), [listing.go](../../internal/formats/huggingface/listing.go), [inspect.go](../../internal/formats/huggingface/inspect.go) | The remote class: documents and their periods, a commit's listing page by page, every file verified against the listing (SHA-256 of an LFS file, git blob SHA-1 of a file in git); the ref and the date of a commit's first file, read by `InspectFill` from the stored documents, whose digest the commit compares ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) |
| [moved.go](../../internal/formats/huggingface/moved.go) | A name the upstream moved (R-HF-002, Q-HF-7510): `moveOf` reads it from the redirects behind an answer, `acceptName` makes the name document `names/…` of it, `storedName` asks that document before a handler reads any other, and `redirectMoved` wraps the handler of every read route and writes the `307`. Where a handler ends with the upstream's refusal of a gated model, `redirectMoved` asks for the name before it answers (Q-HF-26000). A new read route that names a package gets the wrapper; `TestR_HF_002_EveryReadRouteRedirectsAFormerName` runs its examples |
| [upstream_doc.go](../../internal/formats/huggingface/upstream_doc.go), [withoutxet.go](../../internal/formats/huggingface/withoutxet.go) | The one way an upstream's document is read: `readInfo` for every info, `parseRefs`, and the walks under the pages (`convertPage`, `walkPage`) and the search. Each counts before it decodes and charges a `workmem.Meter` its caller releases (Q-HF-189). `withoutXet` copies an info's text without its `xetHash` members (Q-HF-188) |
| [stored.go](../../internal/formats/huggingface/stored.go), [upstream_versions.go](../../internal/formats/huggingface/upstream_versions.go), [view_refresh.go](../../internal/formats/huggingface/view_refresh.go), [cleanup.go](../../internal/formats/huggingface/cleanup.go) | The stored path of a client's read; the commits the upstream still offers; the pages a screen renews; the commits a cleanup keeps |
| [local.go](../../internal/formats/huggingface/local.go), [repos.go](../../internal/formats/huggingface/repos.go), [routes_l3.go](../../internal/formats/huggingface/routes_l3.go) | The class local: `models/{id}/{commit}/{path}`, `create_repo` and `delete_repo`, the write routes of the classes local and virtual |
| [preupload.go](../../internal/formats/huggingface/preupload.go), [commit.go](../../internal/formats/huggingface/commit.go), [lfs.go](../../internal/formats/huggingface/lfs.go), [refs_write.go](../../internal/formats/huggingface/refs_write.go) | An upload: how each file travels, the NDJSON commit (`applyOps` returns the listing and the paths the commit changes, `authorizeFiles` decides `deploy` on each, Q-HF-732), the LFS batch into upload sessions, branches and tags (counted under the package row's lock, Q-HF-185) |
| [xet_token.go](../../internal/formats/huggingface/xet_token.go), [xet_write.go](../../internal/formats/huggingface/xet_write.go), [xet_read.go](../../internal/formats/huggingface/xet_read.go), [xet/](../../internal/formats/huggingface/xet/) | Xet: the tokens, the CAS upload of xorbs and shards, reads above the threshold synthesized from the stored file; the codecs |
| [virtual.go](../../internal/formats/huggingface/virtual.go) | The class virtual: a package resolves to one member per request, a write goes to the deployment target |
| [view.go](../../internal/formats/huggingface/view.go), [screens.go](../../internal/formats/huggingface/screens.go), [card.go](../../internal/formats/huggingface/card.go) | The package screens: the order of commits, the refs and size of a commit (a list of local commits reads their sizes in one statement and no files, Q-HF-56220), the stored current name of a renamed package (`storedMove`), the model or dataset card and its facts |
| [version_names.go](../../internal/formats/huggingface/version_names.go) | What a commit is known by where no version row is read, its refs and its date (`formats.VersionNamer`, Q-UI-128010, Q-UI-158560): the stored documents of a remote, `huggingface_refs` and `huggingface_commits` of a local repository, one read each |
| [catalogue.go](../../internal/formats/huggingface/catalogue.go), [catalogue_read.go](../../internal/formats/huggingface/catalogue_read.go), [catalogue_card.go](../../internal/formats/huggingface/catalogue_card.go) | The tab Upstream of a remote: the Hub's search, the lookup of a pasted name or command, the card of a model not held |
| [setup.go](../../internal/formats/huggingface/setup.go), [guide/](../../internal/formats/huggingface/guide/), [settings.go](../../internal/formats/huggingface/settings.go) | The setup snippets, the guide, the setting `downloadFiles` and its default |
| [port.go](../../internal/formats/huggingface/port.go), [internal/formatdata/huggingface](../../internal/formatdata/huggingface/) | The data port: a remote's generic rows; a local repository's tables `huggingface_commits`, `huggingface_commit_files`, `huggingface_refs` |

The web's part is the upload dialog of a local or virtual repository
([huggingface-upload-dialog.ts](../../web/src/app/features/repositories/content/huggingface-upload-dialog.ts)); the screens are the
platform's package screens with the format's view.

## Tests

| Test | Tier | What |
|---|---|---|
| `TestR_ARCH_010_R_HF_003_Conformance` ([conformance_test.go](../../internal/formats/huggingface/conformance_test.go)) | unit, the format contract's kit | every route, path, error shape and duty of the kit |
| The other `_test.go` of [internal/formats/huggingface](../../internal/formats/huggingface/) and [formatdata/huggingface](../../internal/formatdata/huggingface/) | unit | names, verification, the commit, LFS, Xet's codecs, the card, the rows |
| [huggingfacelocal](../../test/integration/huggingfacelocal/), [huggingfaceremote](../../test/integration/huggingfaceremote/), [huggingfacevirtual](../../test/integration/huggingfacevirtual/) | integration, against the stack and the counting test upstream | each class end to end in process |
| `make e2e SET=huggingface` | e2e, on the kind cluster | `hf` and llama.cpp's `llama-cli -hf` against the Hub test upstream and the three classes, models and one dataset ([e2e.md](e2e.md)) |

## What this page does not cover

The requirements and decisions are the spec's ([formats/huggingface.md](../spec/formats/huggingface.md)); the security notes are
[docs/security/huggingface.md](../security/huggingface.md).
