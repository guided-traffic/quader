# Hugging Face datasets · the format's second repository type in every class

> **State (2026-12-19):** specified, nothing built, no package in work. Specified in this change:
> [formats/huggingface.md](../../spec/formats/huggingface.md) (R-HF-040 to R-HF-051, Q-HF-137 to Q-HF-150, H-4300 to H-4305; the
> page's earlier text that kept datasets deferred revised), R-REPO-065's row of the format
> ([repositories-and-proxy.md](../../spec/repositories-and-proxy.md)) and the route and index rows of [spec/README.md](../../spec/README.md).
> A dataset is a second repository type of the format `huggingface`, not a format of its own (Q-HF-137). Seven packages, none of them a
> change of the platform; no migration but one rename of the format's own column, no change of the format contract. No question for the
> owner is open. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-19 against `main` at `f5ad9cc8e`. Marks: **[V]** read in this repository's code or a test's
record; **[V-doc]** read in the wheels of `huggingface_hub` 2.7.0 (the e2e image's) and `datasets` 5.2.0 (the newest on PyPI on
2026-12-19); **[V-live]** one request to `huggingface.co` on 2026-12-19; **[V-run]** `hf`, `huggingface_hub` 2.7.0 with `hf_xet` 1.8.2,
`datasets` 5.2.0 and pandas 3.1.2 run on 2026-12-19 in `python:3.15-slim-trixie` by the e2e image's digest (Python 3.15.3) against a
stand-in that logged every request and answered as the spec says; **[I]** computed or inferred. Builder-days and the seconds of tests to
come are estimates [I].

## Datasets in one flow

A training script reads a model and a dataset through one virtual repository over a local and a remote of the Hub; a team uploads its
own dataset through the same repository:

```mermaid
flowchart TB
  E["export HF_ENDPOINT=…/api/huggingface/ml/hf-all<br/>export HF_TOKEN=hf_qdr… (R-HF-013, R-HF-050)"] --> M["AutoModel.from_pretrained(&quot;acme/x&quot;)<br/>api/models/acme/x, acme/x/resolve/…"]
  E --> L["load_dataset(&quot;acme/tickets&quot;)"]
  L --> R1["HEAD, GET datasets/acme/tickets/resolve/main/README.md"]
  L -.-> V["GET datasets-server.&lt;host&gt;/…/info with the token:<br/>not Quader's; the load goes on (H-4300)"]
  R1 --> R2["api/datasets/acme/tickets/revision/&lt;commit&gt;, tree/&lt;commit&gt;[/data]"]
  R2 --> R3["HEAD, GET datasets/acme/tickets/resolve/&lt;commit&gt;/data/…parquet"]
  R3 --> VR{"virtual: package datasets/acme/tickets<br/>claims, pins, first member (HFDS-4)"}
  VR -- "local" --> LO["rows of the package, files by commit (HFDS-3)"]
  VR -- "remote" --> RE["api/datasets/… of the Hub, 600 s; files by commit,<br/>verified against the listing (HFDS-1, HFDS-2)"]
  RE --> G{"gated?"}
  G -- "the remote's account accepted" --> ST["stored: Quader's permissions decide (Q-HF-15)"]
  G -- "no" --> F["403 GatedRepo"]
  U["hf upload --repo-type dataset acme/tickets ./data"] --> C["api/repos/create {type: dataset}, preupload,<br/>LFS batch or Xet, commit: datasets/… (HFDS-3)"]
  C --> T["the deployment target"]
```

## The platform, today and what datasets need

| Topic | Today [V] | What datasets need | The smallest change | Specified (package) |
|---|---|---|---|---|
| Names and stored paths | the grammar refuses `datasets` as a model's first segment (`reservedFirst` of [names.go](../../../internal/formats/huggingface/names.go)); `FilePath`, `ModelInfoPath`, `RevisionInfoPath`, `ListingPath`, `RefsPath` and `parseStored` know `models/` and `api/models/` | the package `datasets/{id}`, its files at `datasets/{id}/{commit}/…`, its documents at `api/datasets/{id}/…` [V-doc, V-run] | a kind in the parsed name; each path helper and `parseStored` take it | R-HF-041, Q-HF-139 (HFDS-1) |
| Routes | read templates `/api/models/{model...}/…` and `/{model...}/resolve/…` ([format.go](../../../internal/formats/huggingface/format.go)), the writes, LFS, Xet and pages of [routes_l3.go](../../../internal/formats/huggingface/routes_l3.go), named `huggingface.model.get` and so on | the client's dataset paths, `api/datasets/…`, `datasets/…`, `datasets/{id}.git/info/lfs/…` [V-doc, V-run] | a twin of each route with its own name, the same handlers with the kind; the write twins answer 501 until HFDS-3, as FC-11 declared L3's | R-HF-042, Q-HF-140 (HFDS-1) |
| The upstream's URLs | `upstreamURL` of [remote.go](../../../internal/formats/huggingface/remote.go) builds `api/models/…` and `{id}/resolve/{commit}/…` from the stored path | `api/datasets/…`, `datasets/{id}/resolve/{commit}/…` [V-live] | the kind from the parsed path | R-HF-043 (HFDS-1) |
| Refs and convert refs | the refs of a remote keep `branches`, `tags` and `converts` a delivery rule delivers (`keep` of [handlers.go](../../../internal/formats/huggingface/handlers.go)); a local answers `converts: []` ([local.go](../../../internal/formats/huggingface/local.go)) | `refs/convert/parquet` as a revision [V-live, V-run] | none: an encoded `/` stays in a revision (R-HF-002) | R-HF-043, Q-HF-142 (HFDS-2) |
| Probes | `Probes` of the descriptor on `RouteModel`, `RouteRevision`, `RouteFile`; the info probe downloads `huggingface.downloadFiles`' matches and the card ([settings.go](../../../internal/formats/huggingface/settings.go)) | the twins; the card alone for a dataset's info | the twins declared; the probe's handler reads the kind | R-HF-044, Q-HF-141 (HFDS-1, HFDS-2) |
| A local repository's rows | `huggingface_commits` and `huggingface_refs` with a column `model` of 1 to 193 bytes that repeats the package name (migrations 00268 and 00276) | a package name of up to 202 bytes | one migration: the column renamed `package`, its check widened; the port's queries | R-HF-045, Q-HF-148 (HFDS-3) |
| Bindings of a write | an LFS object's session is found by the caller, the model and the SHA-256 (Q-HF-102); a Xet session's tag binds the caller and the model ([xet_token.go](../../../internal/formats/huggingface/xet_token.go)) | the same for a dataset, never across the kinds | the package name in place of the model ID | R-HF-045 (HFDS-3) |
| The card and its facts | `readCardFacts` of [card.go](../../../internal/formats/huggingface/card.go): `license`, `base_model`, `pipeline_tag`, bounded node tree | `task_categories`, `size_categories` [V-live] | a second set of facts for a dataset | R-HF-047, Q-HF-144 (HFDS-5) |
| The upstream catalogue | `Search` asks `api/models?search=` with the Hub's cursor ([catalogue.go](../../../internal/formats/huggingface/catalogue.go)); the lookup refuses a first segment `datasets` (`notModel` of [catalogue_read.go](../../../internal/formats/huggingface/catalogue_read.go)) | `api/datasets?search=` [V-live]; a dataset's page, command and Python line | both searches in a page, a cursor of two; the lookup's dataset texts | R-HF-048, Q-HF-147 (HFDS-4) |
| The virtual repository | `throughMember` and the claims of [virtual.go](../../../internal/formats/huggingface/virtual.go) resolve a model ID | a package name | the package name in place of the model ID | R-HF-046 (HFDS-4) |
| The Bastion | `ReadWithBody` names `api/models/…/paths-info/{rev}` | the dataset's `paths-info` | two templates in the descriptor | R-HF-042 (HFDS-1) |
| The web | `MODEL_FORMAT` of [model-commit.ts](../../../web/src/app/views/packages/model-commit.ts) chooses "Model card" and the model's words; **Upload files** of [huggingface-upload-dialog.ts](../../../web/src/app/features/repositories/content/huggingface-upload-dialog.ts) writes models | a dataset's words; an upload of a dataset | a helper that reads the kind from the name; a choice in the dialog | R-HF-049, Q-HF-145, Q-HF-150 (HFDS-6) |
| Clients and setup | `Clients` `hf` and `llama.cpp`; the snippets and guide of [setup.go](../../../internal/formats/huggingface/setup.go); `TestR_API_053_EveryFormatNamesItsClients` of [clients_test.go](../../../internal/formats/all/clients_test.go) | the client `datasets` | a client, its snippets, the guide's sentences | R-HF-050, Q-HF-146 (HFDS-6) |
| The e2e leg | the set `huggingface` with the images `hf` (222 MB) and llama.cpp; `format_paths` of [e2e-legs.sh](../../../.github/scripts/e2e-legs.sh) matches `internal/formats/huggingface/`, `internal/formatdata/huggingface/`, `test/hfstub`, `test/e2e/huggingface_` | a dataset case | none: the set, its paths, its images and its nightly lane stay | R-HF-051, Q-HF-149 (HFDS-7) |

**Where FULL.md, the catalog and the spec differ** (FULL.md and README.md are the orchestrator's to correct; the spec is corrected in
this change):

| FULL.md, README.md or the catalog said | Read on 2026-12-19 | Verdict |
|---|---|---|
| FULL.md: a row "Hugging Face datasets" of its own; L1 and L3 "datasets are deferred" | one `HF_ENDPOINT` per process [V-doc]; the protocol is the model's with the type's prefix [V-doc, V-run] | a second repository type of `huggingface` (Q-HF-137); its row is this plan's seven packages |
| README.md: "Hugging Face datasets · `datasets`, `huggingface_hub` · later" | — | the row turns into the format's when HFDS-6 lands |
| Catalog PKG-HF-005: "Unspecified: whether the model or dataset has to exist before the first upload" | `hf upload` calls `create_repo` first [V-run] | as a model: created with a first commit on `main` (Q-HF-73, R-HF-045) |
| Catalog PKG-HF-009 and 010: a dataset's storage in "a separate `datasets/` top folder" of an older layout | — | `datasets/{org}/{name}/{commit}/…`, by commit as a model (R-HF-041) |
| Catalog PKG-HF-012: "Datasets whose Hub repository only points to data hosted elsewhere are not cached" | `datasets` reads an absolute URL of a card through that URL's own file system [V-doc] | the same, a gap (H-4302) |
| Catalog PKG-HF-017: "scanning of datasets is not covered yet" | the model check of R-MAL-044 reads a file by its type [V: the spec] | a dataset's files are checked as a model's (R-HF-043) |
| Catalog PKG-HF-018: "a dataset and a model with the same ID are different objects" | — | two packages, `acme/x` and `datasets/acme/x` (Q-HF-139) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| HFDS-1 | The kind: the parsed name with its kind, the package `datasets/{id}`, every path helper and `parseStored`; the twin of every read, write, LFS, Xet and page route with its name (the writes 501 until HFDS-3); the read handlers with the kind (info, revision, tree, paths-info, refs, `HEAD` and `GET` of a file, the 404 rows); the upstream's URLs; the probes' twins declared; the Bastion's two templates; R-HF-010's `GatedRepo` message by kind; the kit's examples of every twin | R-HF-040, R-HF-041, R-HF-042 | `internal/formats/huggingface/{names,format,routes_l3,handlers,remote,errors}.go`, `internal/formats/huggingface/{handlers,class_local,conformance}_test.go`, `internal/formats/huggingface/fixture_test.go` | unit: the grammar, the paths, a dataset's path matching its twin alone, the 404 rows, the upstream's URLs, about 0.2 s; kit: every twin's example, under 0.1 s | 2.5 | — |
| HFDS-2 | The remote's datasets: the test upstream's `t/tickets` (card, two Parquet files, the convert ref) and `t/gated-tickets`; the info probe's card alone; the replay of the recorded `hf download`, `load_dataset` and `HfFileSystem` sequences; a model and a dataset of one ID through one remote | R-HF-043, R-HF-044 | `internal/formats/huggingface/handlers.go` (the probe), `internal/formats/huggingface/probe_test.go`, `test/hfstub/{corpus,serve}.go` (the Parquet bytes a constant of the corpus), `test/hfstub/stub_test.go`, `test/integration/huggingfaceremote/{datasets,sequences}_test.go` | unit: the probe's twins, 0.1 s; `test/hfstub` under 0.5 s; integration `huggingfaceremote`: the sequences, the convert ref, the gated dataset, the probe, the refs' filter, about 3 s, files under 2 KB | 2 | HFDS-1 |
| HFDS-3 | The local datasets: the migration (`model` renamed `package`, 1 to 202 bytes; checksum line), the port's queries; `create_repo` and `delete_repo` by `type`; the write twins on: preupload, commit, branches and tags, the LFS batch and objects, the Xet write token and CAS routes, the Xet read twins; the answers' addresses; the bindings by package name; `NoCopy`'s sentence; the kit with the class local over a dataset | R-HF-045 | `internal/meta/postgres/migrations/<n>_huggingface_datasets.sql`, `internal/meta/postgres/testdata/migration-checksums.txt`, `internal/meta/postgres/queries/{huggingface,huggingface_local}.sql`, `internal/formatdata/huggingface/*.go`, `internal/formats/huggingface/{repos,commit,preupload,refs_write,lfs,xet_token,xet_write,xet_read,local}.go`, their tests, `test/integration/huggingfacelocal/datasets_test.go`, `docs/security/huggingface.md` | unit: `create_repo` by type, the addresses, a model's Xet token refused for its dataset, about 0.3 s; kit; integration `huggingfacelocal`: a dataset by LFS and by Xet beside a model of its ID, `delete_repo`, about 3 s, files of 1 KiB | 2.5 | HFDS-1 |
| HFDS-4 | The virtual and the catalogue: a dataset resolved to one member by its package name, the writes on the target, the shadowing check of `api/datasets/{id}`; the lookup's dataset texts, both searches in a page with a cursor of two, a dataset's versions, version probe and card read upstream | R-HF-046, R-HF-048 | `internal/formats/huggingface/{virtual,catalogue,catalogue_read,catalogue_card}.go`, their tests, `internal/formats/huggingface/testdata/catalogue/` (a recorded search page of datasets, under 4 KB), `test/integration/huggingfacevirtual/datasets_test.go` | unit: the resolution, the lookup's texts, the search's pages and cursor, about 0.2 s; integration `huggingfacevirtual`: a local and a remote member's dataset, a commit through the virtual, about 1.5 s | 1.5 | HFDS-2, HFDS-3 |
| HFDS-5 | The dataset card's facts: `task_categories` and `size_categories` with the licence, the view's members `metadata.tasks` and `metadata.sizeCategory` | R-HF-047 | `internal/formats/huggingface/{card,screens}.go`, `internal/formats/huggingface/card_test.go` | unit: the facts and their refusals, under 0.1 s; the integration case is HFDS-2's card | 1 | HFDS-1 |
| HFDS-6 | Screens and setup: the client `datasets` (descriptor, the web's list), its snippets for the three classes, the guide's sentences and troubleshooting, the web's kind helper and words (**Dataset card**, the facts **Tasks** and **Rows**, the convert commit's name), **Upload files**' choice of **Model** and **Dataset**, the seed's dataset, the renders, the manual's page and shot | R-HF-049, R-HF-050 | `internal/formats/huggingface/{format,setup}.go`, `internal/formats/huggingface/guide/*.md`, `internal/formats/huggingface/setup_test.go`, `internal/formats/all/clients_test.go`, `web/src/app/features/setup/clients.ts`, `web/src/app/views/packages/{model-commit,package-version-view,package-detail-view,commit-name}.*` with their specs, `web/src/app/features/repositories/content/huggingface-upload-dialog.ts`, `web/src/app/api/huggingface-api.ts`, `web/src/locale/messages*.xlf`, `web/e2e/renders/models.ts`, `docs/manual/formats/hugging-face.md`, `docs/security/huggingface.md` | unit: the snippets, 0.1 s; web unit about 1 s; renders: a dataset's page, its commit's page with the card, the setup, about 6 tests | 2 | HFDS-4, HFDS-5 |
| HFDS-7 | The e2e case in the set `huggingface`: `hf download --repo-type dataset` through the private remote, again from the cache, by `refs/convert/parquet`; an `HfFileSystem` range of `PAR1`; `hf upload --repo-type dataset` into the local repository and its download through the virtual; the seconds in test-cost.md, the case in e2e.md | R-HF-051 | `test/e2e/huggingface_datasets_test.go`, `docs/developer/test-cost.md`, `docs/developer/e2e.md` | e2e: one case of six steps, the stub's files and one of 1 KiB, about 10 s | 1 | HFDS-4 |

Hugging Face datasets: 12.5 builder-days [I]. At most three builders, and no two at once in the same file:

| Builder | Packages, in days from the start |
|---|---|
| 1 | HFDS-1 (0 to 2.5), HFDS-3 (2.5 to 5), HFDS-4 (5 to 6.5), HFDS-6 (6.5 to 8.5) |
| 2 | HFDS-2 (2.5 to 4.5), HFDS-7 (6.5 to 7.5) |
| 3 | HFDS-5 (2.5 to 3.5) |

The longest chain is HFDS-1 → HFDS-3 → HFDS-4 → HFDS-6, about 8.5 days. HFDS-1 declares every route and every descriptor fact but the
client, so HFDS-2, HFDS-3 and HFDS-5 run side by side in files of their own: HFDS-2 the probe in `handlers.go`, the test upstream and the
remote's area; HFDS-3 the write files, the port and the migration; HFDS-5 `card.go` and `screens.go`. HFDS-4 waits for both classes' reads
and writes; HFDS-6 changes `format.go` again for the client alone, after HFDS-1 left it; HFDS-7 needs the virtual's dataset and no screen.
Of the shared pages, HFDS-3 and HFDS-6 touch `docs/security/huggingface.md` one after the other; no package touches another spec page.

**Shared files to schedule:** the migration's number is the next free one when HFDS-3 lands (`00317` is the newest on `main` at
`f5ad9cc8e` [V]; other plans take numbers too), with its line in `migration-checksums.txt`; the coverage counts change in this change
only (1,944 requirements, 348 of them P2), a package changes status lines, not counts; no preset row (the preset `huggingface` serves
both kinds), no line of `e2e-legs.sh` (the format's paths already match every file of the plan [V]), no nightly lane (the set
`huggingface` keeps its lane and gains seconds), no `ContractVersion` (no interface of the contract changes: the kind lives in the
format's own names and routes, `ViewData.Metadata` is the format's).

**What each package must not assume.** No test reads `huggingface.co`: the test upstream generates its datasets, and the recorded
sequences are the stand-in's log of 2026-12-19, written into the test as transformers' are. "Large" stays R-HF-011's declared size; a
dataset of many files is a bound of R-HF-016 tested with a declared listing, never with files. The Parquet fixtures are bytes made once by
pyarrow 26.0.1 and kept as a constant of the test upstream; no test needs pyarrow.

## The tests and what they cost in CI

Each behaviour once, at the cheapest tier (R-HF-051). Against the format's measured column of
[test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) and its sections 28, 29 and 44 to 47 [V]; the
numbers for datasets are estimates [I] that the packages replace by measured ones:

| Tier | Datasets add [I] | Hugging Face today [V] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---:|---|
| Unit, package seconds | about 0.5 | 1.7 (L1), 0.9 to 1.1 for the package after L3 | 88 | nothing measurable |
| Kit | under 0.1 | 0.04, 0.16 with the class local | 0.5 | nothing measurable |
| Integration, package seconds | about 7.5: `huggingfaceremote` 3, `huggingfacelocal` 3, `huggingfacevirtual` 1.5 | 15 (L1), about 20 more with L3 | 200 | about 7.5 s over the shards the three areas are in |
| e2e leg, minutes | about 0.2 (one case of about 10 s in the set `huggingface`) | about 9 [I]; the set 20.6 to 21.4 s locally (§47) | 18 | 0 on a push that does not change the format's own files; about 10 s on one that does |
| Client images | none added; the `hf` image stays at 222 MB, which (b) of Q-HF-149 would have raised by 327 MB [V-run] | 222 and 886 MB | — | 0 |
| Renders, tests / runner-minutes | about 6 / 1 | 3 screens, 7 states for L3 | 76 / 13 | at most the selection's pairs on a push that does not change the screens |
| Manual screenshots, bytes | about 110,000 (one pair, the setup with `datasets`) | — | 111,186 | — |
| Nightly set, minutes | about 0.2 more in `format-huggingface` | 7.5 [V] (nightly 49350391071) | 18 | 0 |

- **What the e2e case shows that no cheaper tier does**: `hf` and `HfFileSystem` reading Quader's answers for a dataset: the cache
  `datasets--…`, the `X-Repo-Commit` and ETags of a dataset's files, the convert ref by its encoded name, a range served to fsspec, and the
  `commitUrl` `hf upload` parses as a dataset's. The classes, the merge, the bindings, the probes, the facts and the refusals are the
  integration areas' and the unit tier's; `load_dataset`'s order of requests and its fallback after the viewer's failure are replayed in
  `huggingfaceremote` from the run of 2026-12-19 [V-run].
- **No size.** The dataset's files are two Parquet files of about 800 bytes and a card of a few hundred; the upload is one file of 1 KiB.
  The listing's bound of 100,000 entries is a unit case of a declared listing.

**With 25 formats.** Datasets add constants to their own format and nothing per other format: about 7.5 integration seconds in three
existing areas, half a unit second, about 10 seconds in a leg that only the format's own paths start, no client image, and a fifth of a
minute in a lane of the nightly. No package changes shared code beyond the format's own directories, its port, its migration and its
column, so no push of shared code runs npm's leg for them. Under the structure §4.4 measured (every push starting every format's leg) a
mean format cost about 28.5 runner-minutes per push and 25 formats 939 [V]; datasets add about 10 seconds to the one leg of their format.

## Screens

By the owner's "simple by default" (R-UI-067): nothing new to create. **New Hugging Face repository** stays as it is: no class, field or
switch of datasets; a repository serves both kinds. A dataset is a package named `datasets/{org}/{name}`, listed beside the models; its
page and a commit's page are a model's with a dataset's words: the tab **Dataset card** (the card of `main`'s commit, "Dataset card of
main"), the commits named by their branches and tags, newest first, "parquet conversion" for the commit a convert ref names, the facts
line with the licence, **Tasks** and **Rows** ("10K–100K"), the tab **Files**; the hash stands in **Details** (R-UI-283). The setup offers
`hf`, `datasets` and llama.cpp; the `datasets` snippet ends in `load_dataset("stanfordnlp/imdb")` for a remote and
`load_dataset("acme/my-dataset")` for a local or a virtual repository. **Upload files** asks **Model** or **Dataset** first, **Model**
chosen. Rendered before landing in both schemes, wide and narrow, with the seed's dataset of two commits on `main`, a convert ref and a
card with the three facts (hard rule 11).

## Questions for the owner

None. The nearest to one is Q-HF-137, a dataset as a second repository type of `huggingface` rather than a format of its own: a client
process reads one `HF_ENDPOINT` for models and datasets alike [V-doc], so a format of its own would send a training script's model or its
dataset past Quader; the decision follows from the clients, as NuGet v2 followed from its clients. Next to it, Q-HF-143 leaves the dataset
viewer's API out, which leaves `load_dataset`'s request with the token to `datasets-server.<host>` (H-4300) outside Quader's reach: the
guide names it, and a binding of that host would cost a certificate per endpoint and a Parquet reader for a request the library already
falls back from.
