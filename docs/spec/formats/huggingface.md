# Hugging Face models and datasets

Status: L1 built on 2026-12-11, L3 on 2026-12-14 (block L of [FULL.md](../../projektplan/FULL.md#l--local-llm-models-first-after-the-beta-features),
rows L1 and L3). Package HF-12 built the format with its class
`remote` on 2026-12-11, tested at the unit and kit tier; HF-4 built the screens, HF-3 the test upstream and the integration area,
HF-5 the e2e leg with `hf` and llama.cpp and HF-7 the model card the same day. Each requirement names what is built. This page
specifies phase L1: a remote repository of the Hub's read API for models, without Xet; what L1 needs of the platform is on the
owning pages (R-REPO-078, R-STOR-114). L3 (R-HF-020 to R-HF-039, Q-HF-62 to Q-HF-81, specified on 2026-12-13 by package FC-10 of the
formats completion plan, built on 2026-12-14 by FC-11 to FC-20) adds the classes local and virtual: uploads by `hf upload` through the
LFS batch or Xet, branches and tags, removal, and Xet downloads of files above 50 GB. Datasets (R-HF-040 to R-HF-051, Q-HF-137 to
Q-HF-150, H-4300 to H-4305) were specified on 2026-12-19: the Hub's second repository type, served by the same repositories in every
class, each requirement naming its package of [huggingface-datasets-plan.md](../../projektplan/plans/huggingface-datasets-plan.md)
(`HFDS-<n>`); HFDS-1 built a dataset's names, paths and routes the same day (R-HF-041, R-HF-042), HFDS-2 the remote's datasets
without Xet and their probe (R-HF-043 in part, R-HF-044), HFDS-3 the local's datasets with their writes, LFS and Xet (R-HF-045, the rest of
R-HF-043), HFDS-4 the virtual's datasets and the catalogue's (R-HF-046, R-HF-048), HFDS-5 the dataset card's facts (R-HF-047), HFDS-6
the screens and the setup of datasets with the client `datasets` (R-HF-049, R-HF-050).

This page specifies how Quader serves the Hugging Face Hub's read API: the format `huggingface` for remote repositories of
`huggingface.co` or a Hub-compatible upstream; how a branch or tag resolves to a commit and why everything addressed by a commit is
immutable; how Quader answers `HEAD` of `resolve` itself with the headers the clients read; how files of up to 50 GB are fetched,
verified and stored; how the Hub's errors, gated models and rate limits reach a client; what a probe downloads; and the tests.
Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| Remote request path, flights, the withheld tail, bounds, credentials, redirects, presets, probes | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-033, R-REPO-039 to R-REPO-041, R-REPO-062, R-REPO-065, R-REPO-078) |
| Spool, commit, serving with `Range`, signed links | [storage.md](../storage.md) (R-STOR-004, R-STOR-005, R-STOR-012, R-STOR-070, R-STOR-071, R-STOR-114) |
| Delivery rules, the upstream catalogue, the download queue | [remote-curation.md](../remote-curation.md) (R-CUR-003, R-CUR-007, R-CUR-011) |
| Malware verdicts and the download gate | [malware-scanning.md](../malware-scanning.md) (R-MAL-001, R-MAL-008, R-MAL-013) |
| Format contract, kit, untrusted input | [architecture.md](../architecture.md) (R-ARCH-008, R-ARCH-010, R-ARCH-028) |
| What one download is | [operations-and-observability.md](../operations-and-observability.md) (R-OPS-049) |

Covers: [formats/huggingface.md](../../features/formats/huggingface.md) (`PKG-HF-*`); [Catalog coverage](#catalog-coverage) lists every
entry with what L1 builds, what stays for L3 and what is not offered.

External references, normative wherever this page does not say otherwise: [Hub API](https://huggingface.co/docs/hub/api),
[`huggingface_hub` constants.py](https://github.com/huggingface/huggingface_hub/blob/main/src/huggingface_hub/constants.py) and
[file_download.py](https://github.com/huggingface/huggingface_hub/blob/main/src/huggingface_hub/file_download.py),
[Hub rate limits](https://huggingface.co/docs/hub/rate-limits), [gated models](https://huggingface.co/docs/hub/models-gated),
[llama.cpp common/download.cpp](https://github.com/ggml-org/llama.cpp/blob/master/common/download.cpp),
[RFC 9110, section 14](https://www.rfc-editor.org/rfc/rfc9110#section-14) (ranges).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<base>` | Quader's public base URL of the endpoint the request arrived on; `https://quader.example.com` in examples (# example) |
| `<repo URL>` | `<base>/api/huggingface/<projectKey>/<repoKey>`, without a trailing slash: the value of `HF_ENDPOINT`; route paths below are relative to it |
| `{org}/{name}` | a model ID: `Qwen/Qwen2.5-0.5B-Instruct` (# example); in a dataset's route, a dataset ID: `stanfordnlp/imdb` (# example) |
| `datasets/{org}/{name}` | a dataset's package name, the path the Hub writes: `datasets/stanfordnlp/imdb` (# example, R-HF-041) |
| `{rev}` | a branch, a tag or a commit, as the client writes it in a URL (`main`, `v1.0`, `refs%2Fpr%2F1`) |
| `{commit}` | a commit: 40 lower-case hexadecimal characters |
| `$QUADER_TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys in examples (# example): the project `ml` with `hf` (remote of `https://huggingface.co/`). A client is
therefore pointed at Quader with `HF_ENDPOINT=https://quader.example.com/api/huggingface/ml/hf`.

Marks: [V] verified in this repository's code, with the file and function; [V-code], [V-doc], [V-live] as the research
[llm-models.md](../../projektplan/llm-models.md) marks them (sources read 2026-11-27); [V-read] read for this page on 2026-12-10;
[NV] not verified. A section sign (§2.2) names a section of llm-models.md. For datasets (R-HF-040 on, read at `main` `f5ad9cc8e`):
[V-doc] read on 2026-12-19 in the wheels of `huggingface_hub` 2.7.0 and `datasets` 5.2.0; [V-live] one request to `huggingface.co` on
2026-12-19; [V-run] the clients run on 2026-12-19 against a stand-in that logged every request (the third table below); [I] inferred,
proven by the test the requirement names.

Priorities: every requirement below is **P2** (catalog priority of `PKG-HF-*`), built first among the formats because the owner put block L
first after the beta features (2026-11-28, [decisions.md](../../projektplan/decisions.md#2026-11-28--local-llm-models-first-after-the-beta-features)).

## Client and library behaviour this page relies on

<details>
<summary>What the clients do, read in their sources, and what is not verified</summary>

| Fact | How it was verified | Where this page uses it |
|---|---|---|
| `huggingface_hub` builds every URL below `HF_ENDPOINT`: `{ENDPOINT}/api/models/…` and `{ENDPOINT}/{repo_id}/resolve/{revision}/{filename}`; transformers and diffusers download through it | [V-code] constants.py, transformers `utils/hub.py`, diffusers `hub_utils.py` (llm-models.md §2.2) | R-HF-001, R-HF-003 |
| The `HEAD` of `resolve` sends `Accept-Encoding: identity` and reads `X-Repo-Commit`, `X-Linked-Etag` else `ETag`, `X-Linked-Size` else `Content-Length`, `Location` and the Xet signals; a missing `X-Repo-Commit` or ETag is a hard error | [V-code] `get_hf_file_metadata` (§2.2) | R-HF-006 |
| The ETag is the file's identity and the client's cache key: the SHA-256 for LFS and Xet files, the git blob SHA-1 for files in git; the tree names them as `lfs.oid` and `oid` | [V-code] `hf_hub_url`; [V-live] `openai-community/gpt2` (§2.2) | R-HF-005 to R-HF-007 |
| `snapshot_download` on `main` reads `sha` of the model info (asserted 40 hex) and lists files by `tree/{rev}?recursive=true`, paged by `Link: rel="next"`; v0.25 to v0.36 read `siblings` of `revision/{rev}` | [V-code] `_snapshot_download.py` at main, v0.25.0, v0.36.0 (§2.2) | R-HF-004, R-HF-005 |
| `huggingface_hub` sends `main` when its caller names no revision (`DEFAULT_REVISION`: `hf_hub_download`, `snapshot_download`); only `model_info()` without a revision asks `api/models/{id}`, which the Hub answers with the body of `revision/main` | [V-code] huggingface_hub 1.13.0 `constants.py`, `file_download.py`, `_snapshot_download.py`, `hf_api.py`; [V-live] `hf-internal-testing/tiny-random-gpt2`, both bodies equal (2026-12-11) | R-HF-004 |
| `paths-info` is a form-encoded `POST` (`paths=…&paths=…`) | [V-code] `get_paths_info`; [V-live] (§2.2) | R-HF-005 |
| transformers asks for `tree/{rev}/additional_chat_templates`; the Hub answers 404 `EntryNotFound` | [V-code] `list_repo_templates`; [V-live] (§2.2) | R-HF-005 |
| Downloads read 10 MiB chunks and retry up to five times with `Range: bytes=<n>-`; a `200` to a range restarts; the final size is compared with the expected size; no SHA-256 is checked | [V-code] `http_get` (§2.2) | R-HF-007, R-HF-011 |
| Plain HTTP refuses a file over 50,000,000,000 bytes (`MAX_HTTP_DOWNLOAD_SIZE`) and asks for `hf_xet` | [V-code] file_download.py, constants.py (§2.2) | R-HF-011, R-HF-033 |
| Errors are typed by `X-Error-Code`: `RepoNotFound`, `RevisionNotFound`, `EntryNotFound`, `GatedRepo`, `EgressLimitReached`; a gated model without a token answers 401 `GatedRepo`; a missing file answers 404 `EntryNotFound` with `X-Repo-Commit`, which the client caches as an absence | [V-code] `hf_raise_for_status`; [V-live] (§2.2) | R-HF-010 |
| With `hf_xet` installed the client uses Xet for a file only when the answer carries `X-Xet-Hash` and `Link rel="xet-auth"` or `X-Xet-Refresh-Route`; `snapshot_download` skips the `HEAD` of a tree entry with `xetHash` and asks `xet-read-token` | [V-code] `parse_xet_file_data_from_response`, `_xet_file_metadata_from_tree_cache` (§2.3) | R-HF-008 |
| The Hub serves Xet-backed files over plain HTTP: `resolve` redirects to the CDN's bridge, which answers ranges with 206 | [V-doc] legacy-git-lfs; [V-live] (§2.3) | R-HF-006 |
| The client sends `Authorization: Bearer` from `HF_TOKEN`; the configured endpoint counts as a Hub origin; redirects are followed only to Hub origins and the token is dropped for another host | [V-code] `utils/_headers.py`, `_httpx2_follow_hub_redirects_with_backoff` (§2.5) | R-HF-009 |
| On a 429 the client sleeps for the `t` of the `RateLimit` field plus one second | [V-code] (§2.5) | R-HF-010 |
| llama.cpp takes its endpoint from `MODEL_ENDPOINT`, then `HF_ENDPOINT`; reads `api/models/{repo}/refs` for `main`'s `targetCommit`, then `api/models/{repo}/tree/{commit}?recursive=true` (the first page only), then `{repo}/resolve/{commit}/{path}` | [V-code] common.cpp, download.cpp (§2.5, §4) | R-HF-004, R-HF-005, R-HF-013 |
| llama.cpp sends `HF_TOKEN` as `Authorization: Bearer` only when it has the Hub's own form: `hf_`, 37 to 256 characters, letters and digits after the prefix; on `refs` and `tree` by `is_valid_hf_token`, on a file only then and to the endpoint's scheme, host and port; any other token is dropped with a warning, so a Quader token reaches Quader only in the Hub's spelling | [V-read] `api_get` and `is_valid_hf_token` of common/hf-cache.cpp, `download_opts_for_url` of common/arg.cpp at build 13186 (d3178706c); [V-live] the set `huggingface` on 2026-12-11: a private repository answers llama.cpp's `refs` 401 to `qdr_…` and 200 to the Hub spelling | R-HF-009, R-HF-013, [Q-HF-49](#q-hf-49--a-quader-token-in-the-hubs-spelling-on-every-route-of-the-format) |
| `huggingface_hub` 2.7.0 drops a trailing slash of `HF_ENDPOINT`; llama.cpp adds one to `MODEL_ENDPOINT` (or `HF_ENDPOINT`) where it lacks one | [V-live] `huggingface_hub.constants.ENDPOINT` in the e2e image; [V-read] `common_get_model_endpoint` of common/common.cpp at build 13186 | R-HF-013 |
| A second `hf download` of a file whose blob is in the cache sends only the `HEAD` of `resolve`; a first `snapshot_download` sends the revision info of `main`, one tree page, a `HEAD` and a `GET` of every file, also with `hf_xet` installed when no Xet signal comes | [V-live] the set `huggingface` on 2026-12-11, `huggingface_hub` 2.7.0 with `hf_xet` 1.8.2, read from Quader's request counters | R-HF-004 to R-HF-006, R-HF-008 |
| llama.cpp's `HEAD` reads `ETag`, `Content-Length` and `Accept-Ranges`, not `X-Linked-Etag`, `X-Linked-Size` or `X-Repo-Commit`; a fresh download sends no `Range`; a resume sends `Range: bytes=<n>-` only when a partial file exists and `Accept-Ranges` is not `none`; a `200` or `416` to it deletes the partial file and fails the attempt, which is retried (three attempts, 2 s and 4 s apart); no size and no hash is checked after the download | [V-read] `common_download_file_single_online` in download.cpp at `master` | R-HF-006, R-HF-011, Q-HF-7 |
| An anonymous request for an unknown model answers 401 without `X-Error-Code`, with `X-Error-Message: Invalid username or password.` and `WWW-Authenticate: Bearer`; `huggingface_hub` reads such a 401 as `RepositoryNotFoundError` unless the message is `Invalid credentials in Authorization header`. A recursive tree names the directories (`type: "directory"`, `size: 0`), before the files. `siblings` with `blobs=true` carry no `xetHash`. A file in git resolves by a 307 to `/api/resolve-cache/models/{repo}/{commit}/{path}?…` on the same host, with `X-Linked-Etag` and `X-Linked-Size` | [V-live] 2026-12-11, `hf-internal-testing/tiny-random-gpt2`, `hf-internal-testing/tiny-stable-diffusion-torch`, an unknown model; [V-code] `hf_raise_for_status` of `huggingface_hub` 1.13.0 | R-HF-005, R-HF-006, R-HF-010, R-HF-017 |
| `huggingface_hub`'s cache keeps blobs by ETag and snapshots by commit (`models--{org}--{name}/blobs/{etag}`, `snapshots/{commit}/…`), so a client that holds a blob sends no `GET` for it | [V-code] constants.py (§2.2) | Q-HF-6 |

Verified in this repository for this page: a route parameter keeps an encoded `/` inside its value ([route.go](../../../internal/formats/route.go),
`Params`); the probe path of the upstream test is a path, a query would be escaped into it ([probe.go](../../../internal/proxy/upstream/probe.go),
`probeURL`); the rest of the platform facts are cited where they are used.

Not verified, and to be proven by the package that builds the mechanism (each named in the plan):

- the default read timeouts of `huggingface_hub` (10 s by the catalog page, PKG-HF-008) and the statuses its download retries;
- llama.cpp's read timeout (set in `common_http_client`, not read);
- whether the Hub answers 401 or 403 to an account that has not accepted a gated model, and how it answers an anonymous request for a
  private model;
- the Hub's page size of a tree;
- whether a model's default branch can be other than `main` (a request without a revision is answered with `main`'s model info,
  R-HF-004);
- whether the Hub sends `Retry-After` with a 429.

</details>

<details>
<summary>What the clients do when they write, and when they read by Xet (L3), read in their sources on 2026-12-13</summary>

Sources: `huggingface_hub` 2.7.0 (tag `v2.7.0`, commit b91bdbd, the version of the e2e image), `xet-core` 1.8.2 (tag `v1.8.2`, commit
3ff166d, the crate of `hf_xet` 1.8.2), `@huggingface/hub` 2.18.1 of huggingface.js (commit 3cf437f), the Hub's documentation
(`hub-docs` commit 157fa0f) and git-lfs' batch API (`docs/api/batch.md`, commit 42fa3d0). File names below are of these trees.

| Fact | How it was verified | Where this page uses it |
|---|---|---|
| `hf upload` calls `create_repo(exist_ok=True)` and takes the repository ID from the answer's `url`; with `--revision` it reads that revision's model info and on `RevisionNotFound` creates the branch from `main`; then one `upload_folder`, one commit | [V-code] `cli/upload.py`, `hf_api.py` | R-HF-022, R-HF-026 |
| `create_repo` posts `api/repos/create` with `name`, `organization` (none for a one-segment ID), `type`, and `visibility` only when asked; the answer's `url` is parsed below the endpoint as `<namespace>/<name>`, a single segment refused; a 409 with `exist_ok` passes; a 409 whose text names "another conflicting operation" is sent again without end | [V-code] `hf_api.py` `create_repo`, `RepoUrl` | R-HF-022 |
| A commit that adds `README.md` first posts `api/validate-yaml` with `{content, repoType}` and reads the answer as JSON before its status | [V-code] `hf_api.py` `create_commit`, `_validate_yaml` | R-HF-025 |
| Preupload: `POST api/models/{id}/preupload/{rev}` with `files: [{path, sample, size}]` (`sample` the base64 of the first 512 bytes), 256 files a request; reads `path`, `uploadMode` (`lfs` or `regular`, checked), `shouldIgnore` (required) and an optional `oid`, compared with the SHA-256 (lfs) or the git blob SHA-1 (regular) to leave an unchanged file out; an empty file is sent `regular` | [V-code] `_commit_api.py` `_fetch_upload_modes`, `_local_oid` | R-HF-024 |
| With `hf_xet` importable and `HF_HUB_DISABLE_XET` unset, every `lfs` file is uploaded by Xet and the LFS batch is not asked; otherwise the LFS batch with `transfers: ["basic", "multipart"]`, 256 objects a request, every batch asked before the first byte is sent: one object's `error` ends the commit as `LFS batch API returned errors` with each `message`, and an object without `actions` is left out by its entry, a repeated one too | [V-code] `_commit_api.py` `_upload_files`, `_upload_lfs_files` | R-HF-027, R-HF-030 |
| The commit: NDJSON to `POST api/models/{id}/commit/{rev}` (`application/x-ndjson`): `header` `{summary, description, parentCommit?}`, `file` `{content, path, encoding}`, `lfsFile` `{path, algo, oid, size}` (an in-repository copy sends no `size`), `deletedFile`, `deletedFolder` `{path}`; the answer must carry `commitUrl` and `commitOid`, and `commitUrl` is cut at `/commit/` and parsed as the repository's URL; `parent_commit` matches 5 to 40 hexadecimal characters; a leading `/` is dropped, `..` and the folders `.git` and `.cache` are refused; a commit left empty is not sent | [V-code] `_commit_api.py` `_prepare_commit_payload`, `hf_api.py` `create_commit`, `CommitInfo`, `constants.py` `REGEX_COMMIT_OID` | R-HF-025 |
| A copy from another repository asks `api/{type}s/{repo}/lfs-files/duplicate` | [V-code] `hf_api.py` `_duplicate_lfs_files` | R-HF-021 |
| Branches and tags: `POST`/`DELETE api/models/{id}/branch/{branch}` (`{startingPoint?}`), `POST api/models/{id}/tag/{revision}` (`{tag, message?}`), `DELETE …/tag/{tag}`; a 409 with `exist_ok` passes; `main` cannot be deleted (docstring); `refs` reads `branches`, `converts`, `tags` | [V-code] `hf_api.py` | R-HF-026, R-HF-020 |
| `delete_repo`: `DELETE api/repos/delete` with `{name, organization, type?}`; a 404 with `missing_ok` passes | [V-code] `hf_api.py` | R-HF-022, R-HF-036 |
| A repository ID is `[namespace/]name`, each segment 1 to 96 of `A-Z a-z 0-9 _ . -` that starts and ends with a letter, a digit or `_`; `--`, `..` and a trailing `.git` are refused | [V-code] `utils/_validators.py` `validate_repo_id`, `REPO_ID_REGEX` | R-HF-002 |
| `ModelInfo` requires `id` alone; `foo.git` is no valid repository ID | [V-code] `hf_api.py`, `utils/_validators.py` | R-HF-020 |
| LFS batch: `POST {id}.git/info/lfs/objects/batch`, `application/vnd.git-lfs+json`, `{operation, transfers, objects: [{oid, size}], hash_algo: "sha256", ref?}`; per object `oid` and `size` required, no `actions` means stored and skipped, `error {code, message}`; multipart when `actions.upload.header.chunk_size` is set: the header's digit keys are the part URLs, as many as ⌈size / chunk_size⌉; each part a `PUT` without credential, one after another, whose `ETag` is required; the completion a `POST` of `{oid, parts: [{partNumber, etag}]}` without credential; basic a `PUT` without credential; `verify` a `POST` of `{oid, size}` with the token | [V-code] `lfs.py` | R-HF-027, R-HF-028 |
| huggingface.js asks `transfers` `basic`, `multipart` and optionally `xet`, `hash_algo: "sha_256"`, uses Xet only when the batch answers `transfer: "xet"`, asks 100 files a batch and sends them before the next batch, sends five parts at once without a retry, ends the commit at the first object's `error` with its `message`, and verifies nothing; it refuses an access token that does not start with `hf_` before it sends anything | [V-code] `packages/hub/src/lib/commit.ts`; the token and the five parts seen with 2.19.1 on 2027-01-02 | R-HF-027, R-HF-028 |
| git-lfs: `transfers`, `hash_algo`, `expires_in` and `expires_at` of an action; multipart is no git-lfs adapter | [V-doc] git-lfs `docs/api/batch.md` | R-HF-027 |
| hf_xet asks the write token at `{endpoint}/api/models/{id}/xet-write-token/{rev}` (`/None?create_pr=1` for a pull request) with the client's token and reads JSON `{accessToken, exp, casUrl}`; with no endpoint it takes the first answer's `casUrl` for the whole upload and ignores a refresh's; CAS requests carry the Xet token, never the client's | [V-code] `_commit_api.py` `_upload_xet_files`, `utils/_xet.py`; xet-core `cas_client/auth.rs`, `hub_client/types.rs`, `xet_pkg/src/xet_session/common.rs` | R-HF-029, R-HF-030 |
| `casUrl` is a prefix: every route is `{casUrl}/v1/…` or `{casUrl}/v2/…` | [V-code] xet-core `cas_client/remote_client.rs` | R-HF-030, R-HF-034 |
| Uploads: `GET v1/chunks/default/{hash}` (404 or any error: not found); `POST v1/xorb-grants/default/{hash}` (404: post the xorb itself); `POST v1/xorbs/default/{hash}` (`{was_inserted}`); `POST v2/shards` (404 or 501: v1); `POST v1/shards` (`{result, shard_hash?}`, no read timeout); every xorb is uploaded before the first shard | [V-code] xet-core `remote_client.rs`, `xet_data/src/processing/file_upload_session.rs` `finalize_inner` | R-HF-030, R-HF-031 |
| After an upload the client keeps its shards for 21 days in a cache whose directory is keyed by the whole `casUrl`; a later upload to the same `casUrl` names a xorb found there without uploading it | [V-code] xet-core `xet_data/src/processing/configurations.rs` `compute_cache_path`, `metadata_shard/constants.rs` | Q-HF-64 |
| A chunk's 8-byte header (version, compressed length, scheme 0 none / 1 LZ4 frame / 2 byte grouping and LZ4, uncompressed length); at most 128 KiB uncompressed; a xorb at most 8,192 chunks and 64 MiB; shards of about 64 MiB; a file entry's segments name a xorb and a chunk range; huggingface_hub always passes the SHA-256, so a shard carries the metadata extension | [V-code] xet-core `xet_core_structures/src/xorb_object/`, `metadata_shard/`; `_commit_api.py` `_sha256_arg` | R-HF-031, R-HF-032 |
| An uploaded xorb is its chunks without the footer; an uploaded shard is its header (footer size 0), the file section and the CAS section, each closed by an entry of all-ones hash, without lookup tables or footer; a hash is four little-endian 64-bit words, spelled in hexadecimal word by word, most significant digit first | [V-code] xet-core 1.8.2 `xet_data/src/processing/file_upload_session.rs` (`from_xorb(…, false, …)`), `metadata_shard/shard_file_handle.rs` `read_shard_to_bytes_remove_footer`, `merklehash/data_hash.rs` `hex`; the recorded fixtures of R-HF-032 | R-HF-032 |
| Downloads: huggingface_hub reads the first token from the headers `X-Xet-Cas-Url`, `X-Xet-Access-Token`, `X-Xet-Token-Expiration` at the `Link rel="xet-auth"` URL; hf_xet asks `v2/reconstructions/{id}`, then `v1` on 404 or 501, with a `Range` of the file; fetches each term's `url` without credential, one range per URL in v1; asks for new URLs on a 403; checks each term's uncompressed length and no hash of a chunk, a xorb or the file | [V-code] `utils/_xet.py`, `file_download.py`; xet-core `remote_client.rs` `get_file_term_data`, `xet_data/src/file_reconstruction/` | R-HF-033, R-HF-034 |
| hf_xet retries a 5xx, 408 or 429 up to 5 times within 6 minutes, 3 s apart and growing | [V-code] xet-core `retry_wrapper.rs`, `xet_runtime/src/config/groups/client.rs` | R-HF-034 |
| The batch reconstruction and `v2/file-chunk-hashes` are asked only by git_hf | [V-code] xet-core `git_hf/src/staging.rs` | R-HF-034 |
| Telemetry goes to `/v1/telemetry` at the host's root, not below `casUrl`, is never retried, and is off with `HF_HUB_DISABLE_TELEMETRY` | [V-code] xet-core `cas_client/telemetry/mod.rs`, `xet_runtime/src/config/groups/telemetry.rs` | R-HF-030 |
| The Hub's hard limit is 500 GB a file, files below 200 GB recommended; files above 10 MB go to large-file storage | [V-doc] hub-docs `docs/hub/storage-limits.md`, `repositories-getting-started.md` | Q-HF-68, Q-HF-72 |

Not verified, and to be proven by the package that builds the mechanism: the Hub's answer to a stale `parent_commit` (412 is
Quader's); whether the Hub refuses a regular file above 10 MB in a commit; the Hub's Xet token lifetime; whether hf_xet retries a shard
request cut by a dropped connection.

</details>

<details>
<summary>What the clients do with a dataset, read and run on 2026-12-19</summary>

Sources: `huggingface_hub` 2.7.0 with `hf_xet` 1.8.2, the versions of the e2e image, and `datasets` 5.2.0, the newest on PyPI on
2026-12-19 (released 2026-11-09), each read in its wheel [V-doc]; both run [V-run] in `python:3.15-slim-trixie` by the e2e image's digest
(`sha256:41ffdbb…`, Python 3.15.3) with numpy 2.5.5, pandas 3.1.2, pyarrow 26.0.1 and fsspec 2026.9.0, against a stand-in at
`HF_ENDPOINT=http://hub.test:8080/api/huggingface/ml/hf` that logged every request and answered as this page specifies, with a dataset
`acme/tickets` of a card, two Parquet files of 825 and 790 bytes and a branch `refs/convert/parquet`; [V-live] one request to
`huggingface.co` each, on 2026-12-19. File names below are of these wheels.

| Fact | How it was verified | Where this page uses it |
|---|---|---|
| `huggingface_hub` puts a type's prefix before a repository ID: `REPO_TYPES_URL_PREFIXES = {"dataset": "datasets/", "space": "spaces/", "kernel": "kernels/"}`; a dataset's API URLs are `api/datasets/{id}/…` (revision, tree, paths-info, refs, preupload, commit, branch, tag, `xet-write-token`, `xet-read-token`), its files `datasets/{id}/resolve/{rev}/{path}`, its LFS batch `datasets/{id}.git/info/lfs/objects/batch`; `DatasetInfo` requires `id` alone | [V-doc] `constants.py`, `hf_api.py`, `file_download.py`, `lfs.py` | R-HF-041, R-HF-042 |
| `hf download --repo-type dataset acme/tickets` sends `GET api/agent-harnesses` without its token, `GET api/datasets/acme/tickets/revision/main`, `GET …/tree/<commit>?recursive=true&expand=false`, then a `HEAD` and a `GET` of `datasets/acme/tickets/resolve/<commit>/<path>` per file, into `datasets--acme--tickets/snapshots/<commit>` of its cache; run again, only the first two | [V-run] | R-HF-042, R-HF-043 |
| `load_dataset("acme/tickets")` sends a `HEAD` and a `GET` of `datasets/acme/tickets/resolve/main/README.md`; a `HEAD` of `…/resolve/<commit>/tickets.py` (a dataset script; answered 404); `GET api/datasets/acme/tickets/revision/<commit>`; a `HEAD` of `…/.huggingface.yaml`; the viewer's `info` (the next row); `GET …/tree/<commit>/data?recursive=false&expand=false` and `GET …/tree/<commit>?recursive=false&expand=false`; a `HEAD` of `…/dataset_infos.json`; then a `HEAD` and a `GET` of each data file by commit. Run again from its cache: the same requests up to the last `HEAD`, no data file. With `streaming=True` the data files by `Range: bytes=0-824`, twice for the file of 825 bytes. With `revision="refs/convert/parquet"`: a `HEAD` of `resolve/refs%2Fconvert%2Fparquet/README.md`, then `revision/refs%2Fconvert%2Fparquet`, then everything by that revision's commit, the tree of its folder `default` with `recursive=true` | [V-run] | R-HF-043, R-HF-051 |
| `datasets` asks `GET <HF_ENDPOINT with "://" replaced by "://datasets-server.">/info?dataset=<id>` with the reader's token (`get_authentication_headers_for_url` of a URL below `HF_ENDPOINT`) and a timeout of 100 s, when the revision is `main` or none and neither `data_dir` nor `data_files` is given; any failure falls back to the repository's files (`except Exception`). `USE_PARQUET_EXPORT = True` is a constant: no variable turns the request off | [V-doc] `utils/_dataset_viewer.py`, `load.py`, `config.py`; [V-run]: `GET http://datasets-server.hub.test:8080/api/huggingface/ml/hf/info?dataset=acme/tickets` with `Authorization`, answered 404, and the load went on | Q-HF-143, H-4300 |
| `datasets` reads `HF_ENDPOINT` itself and keeps a trailing slash: `HUB_DATASETS_URL = HF_ENDPOINT + "/datasets/{repo_id}/resolve/{revision}/{path}"`; `huggingface_hub` strips one | [V-doc] `datasets` `config.py`, `huggingface_hub` `constants.py` | R-HF-050 |
| `datasets` 5.2.0 runs no dataset script: a `{name}.py` in the commit raises "Dataset scripts are no longer supported"; the `HEAD` of it must answer `EntryNotFound` | [V-doc] `load.py` | R-HF-043 |
| A `data_files` entry of a card that is an absolute URL is read through that URL's own file system, not below `HF_ENDPOINT` | [V-doc] `data_files.py` `resolve_pattern` | H-4302 |
| `HfFileSystem`, and with it pandas' `read_parquet("hf://datasets/acme/tickets/data/…")`, sends `GET api/datasets/acme/tickets` (no revision), `GET …/tree/main/data?recursive=false&expand=false` and `GET datasets/acme/tickets/resolve/main/<path>` with `Range: bytes=0-824` and `bytes=4-824`, each answered 206 | [V-run] | R-HF-043, R-HF-051 |
| `hf upload --repo-type dataset acme/new ./data` posts `api/repos/create` with `{"name": "new", "organization": "acme", "type": "dataset"}`, `api/validate-yaml` with `{content, "repoType": "dataset"}`, `api/datasets/acme/new/preupload/main`; with `HF_HUB_DISABLE_XET=1` the LFS batch `datasets/acme/new.git/info/lfs/objects/batch` (`transfers: ["basic", "multipart"]`), the object's `PUT` without its credential and `api/datasets/acme/new/commit/main`; with `hf_xet` it asks `GET api/datasets/acme/new/xet-write-token/main` after the preupload. It prints the `commitUrl` it was answered, `…/datasets/acme/new/commit/<sha>` | [V-run] | R-HF-045 |
| `list_dataset_parquet_files` and `hf datasets parquet` ask `https://datasets-server.huggingface.co/parquet`, a constant (`DATASETS_SERVER_ENDPOINT`) that `HF_ENDPOINT` does not change, with the token `HF_TOKEN` names; `hf datasets sql` hands the token to DuckDB's `hf` extension as a secret | [V-doc] `constants.py`, `hf_api.py`, `cli/datasets.py`, `_dataset_viewer.py`; where DuckDB's extension sends it [NV] | H-4301 |
| A dataset's refs name `branches`, `converts` and `tags`; `stanfordnlp/imdb`: `converts: [{"name": "parquet", "ref": "refs/convert/parquet", "targetCommit": "ffbabfbb…"}]`; `revision/refs%2Fconvert%2Fparquet` answers that commit, whose files are `.gitattributes` and `plain_text/{test,train,unsupervised}/0000.parquet`, without `cardData` | [V-live] `api/datasets/stanfordnlp/imdb/refs`, `…/revision/refs%2Fconvert%2Fparquet` | R-HF-043 |
| A dataset info has the members `_id`, `author`, `cardData`, `createdAt`, `description`, `disabled`, `downloads`, `gated`, `id`, `lastModified`, `likes`, `private`, `sha`, `siblings`, `tags`, `usedStorage` among others; imdb's `cardData` names `license: [other]`, `task_categories: [text-classification]`, `size_categories: [10K<n<100K]`, `configs` and `dataset_info` | [V-live] `api/datasets/stanfordnlp/imdb` | R-HF-043, R-HF-047 |
| A gated dataset's info and `README.md` answer anyone; a `HEAD` of a data file without an account answers 401 with `X-Error-Code: GatedRepo`, `WWW-Authenticate: Bearer` and "Access to dataset … is restricted. You must have access to it and be authenticated to access it." | [V-live] `bigcode/the-stack-smol` (`gated: "auto"`) | R-HF-043 |
| A former name of a model or a dataset, and a name in another case, answers `307` on every route asked, with a relative `Location` that is the same path under the current name with the query kept, and the text "Temporary Redirect. Redirecting to …": `GET` and `HEAD api/models/gpt2` to `/api/models/openai-community/gpt2`; `api/datasets/imdb` with `/revision/main`, `/tree/main?recursive=true&expand=false` and `/refs`, and `HEAD datasets/imdb/resolve/main/README.md`, to the same under `stanfordnlp/imdb`; `api/models/OpenAI-Community/GPT2` to `/api/models/openai-community/gpt2` | [V-live] on 2026-12-26, seven anonymous requests | R-HF-002 |
| The Hub's search of datasets, `api/datasets?search=imdb&limit=3`, answers a list of `{id, gated, private, lastModified, downloads, …}` and `Link: rel="next"` with a cursor; the answers carry `RateLimit: "api";r=…;t=…` as a model's do | [V-live] | R-HF-048 |
| GLUE's card, a dataset of eleven configurations, is 35,296 bytes | [V-live] `X-Linked-Size` of `datasets/nyu-mll/glue/resolve/main/README.md` | Q-HF-3640 |
| The `datasets` library and its dependencies add about 80 MB of wheels (pyarrow 51.9 MB, numpy 15.3 MB, pandas 11.6 MB, for `linux/arm64`) and 327 MB to the installed packages (43.8 MB with `hf` alone, 370.7 MB with `datasets`) | [V-run] `du` of `site-packages` | Q-HF-149 |

Not verified, and to be proven by the package that builds the mechanism: whether Polars' and DuckDB's own `hf://` readers read
`HF_ENDPOINT`; the
Hub's page size of a dataset's tree; a convert other than `parquet`.

</details>

## Requirements

### R-HF-001 · The format `huggingface`, its class and the repository address
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-002, PKG-HF-012

Status: **Built** (HF-12): [internal/formats/huggingface](../../../internal/formats/huggingface) registered by `internal/formats/all`,
with `huggingface` among `FormatName`, `LocalFormatName` and `RemoteFormatName` of the API; integration `TestR_HF_001_TheFormatsListNamesHuggingface`
([huggingfaceremote](../../../test/integration/huggingfaceremote), HF-3); e2e
`TestHuggingFace_R_HF_001_HfDownloadsAModelAndAFileAndAgainFromItsCache` (set `huggingface`, HF-5).

Quader MUST offer the format `huggingface` with the classes `remote` and, from L3, `local` and `virtual` (Q-HF-1, Q-HF-2, R-HF-020, R-HF-035). Its clients are `huggingface_hub` with everything
built on it (the CLI `hf`, transformers, diffusers, vLLM, SGLang, mlx_lm, TGI) and llama.cpp's `-hf`.

| Fact | Value |
|---|---|
| ID, display name, layout | `huggingface`, `Hugging Face`, `huggingface` |
| Classes | `remote`, `local` (R-HF-020, FC-11), `virtual` (R-HF-035, FC-18) |
| Protocol base path | `/api/huggingface/{project}/{key}/` |
| Upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) | Hugging Face (`huggingface`, `https://huggingface.co/`, the default), no extra hosts: the CDN a download is redirected to receives no credential (R-REPO-039); the well-known repository `upstream/huggingface` follows (R-REPO-066) |
| Upstream test | probe path empty: the upstream URL itself (Q-HF-3) |
| Cache periods of a remote | metadata 600 s, not-found 300 s (Q-HF-5) |
| Artifact limit of a new remote | `limits.maxArtifactBytes` 161,061,273,600 (150 GiB, Q-HF-68; 50,000,000,000 before R-HF-033, Q-HF-11) |
| Pattern subject, package names | `name`: the model ID `{org}/{name}` (R-HF-002); normalization is the identity |
| Priority members, pin rules, claims | `pinsAndClaims`: a virtual resolves a model by R-REPO-019 and R-REPO-023 (R-HF-035); a local repository's first create of a model is the first publish of a name (R-HF-022, R-REPO-048) |
| Package document | `api/models/{org}/{name}`, the model info |
| `VerifyAnnouncedDigests`, `ChecksumAlwaysVerified`, `ChecksumRequireUnsupported` | `true`: a file's digest comes from its commit's listing, which its address names (Q-HF-9); a file in git announces no SHA-256 (Q-HF-34) |
| `DownloadUnit` | `DownloadUnitVersion`: the files of one commit that one caller fetches at once (R-OPS-049) |
| Data port | [internal/formatdata/huggingface](../../../internal/formatdata/huggingface): the tables of a local repository's commits, listings, branches and tags (R-HF-020, migration 00268); it reads the generic rows of the commits a remote holds for the view, and holds the replica's cache of commit listings `huggingface_listings` ([Q-HF-18](#q-hf-18--a-commits-listing-is-stored-page-by-page-and-kept-merged-in-the-replicas-cache)) and of stored documents' content `huggingface_documents` ([Q-HF-54](#q-hf-54--a-stored-documents-content-is-kept-in-the-replicas-cache-by-its-blob)) |
| Settings | the member `huggingface` of the repository document: `downloadFiles` (R-HF-012) |
| Error shape | `npm` (`{"error": "<message>"}`) with the Hub's headers (R-HF-010) |
| Signatures | none: `formats.NoSignatures`, the clients check no signature |
| Bastion | the error shape above, the replay headers `X-Error-Code`, `X-Error-Message`, `X-Linked-Etag`, `X-Linked-Size`, `X-Repo-Commit`, `X-Xet-Hash`, and `paths-info` as a read with a body |
| Exposure rules, vulnerability matching | none in L1 |
| `Wiki` | `true`: the body of a commit's model card is wiki content (R-HF-018, R-AUTHZ-034, [Q-HF-122](#q-hf-122--the-model-cards-body-is-wiki-content-and-the-format-says-so)); a repository's settings offer its wiki level |
| `PassThrough` | `true` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a file is answered from the remote engine's answer; a remote that passes files through names no Xet signal and refuses a Xet read ([Q-HF-134](#q-hf-134--a-remote-that-passes-files-through-serves-them-over-http-only)); kit check 32 |

**Address.** The repository URL is the client's endpoint, with its path ([Q-HF-3](#q-hf-3--the-repository-url-is-the-clients-endpoint-with-a-path-and-l1-binds-no-host-root)):

```shell
export HF_ENDPOINT=https://quader.example.com/api/huggingface/ml/hf      # example
export HF_TOKEN=$QUADER_TOKEN
hf download Qwen/Qwen2.5-0.5B-Instruct
```

No host-root binding is offered in L1: every L1 client takes an endpoint with a path. Raw file access (`/files/<projectKey>/<repoKey>/…`,
INV-6) reads the stored files and documents at their canonical paths (R-HF-002).

Acceptance criteria:

- `GET <base>/api/v1/formats` lists `huggingface` with the class `remote`, the base path above and the one preset (integration,
  `huggingfaceremote`).
- `hf download` of a stub model through the address above writes every file of the model into the client's cache (e2e, R-HF-017).

### R-HF-002 · Names, revisions and canonical paths
Priority: **P2** · Covers: PKG-HF-004, PKG-HF-009

Status: **Built** (HF-12): [names.go](../../../internal/formats/huggingface/names.go); unit `TestR_HF_002_NamesAndRevisions` and the kit's
path cases. 96 characters a segment and the trailing `.git` since SW-8
([Q-HF-124](#q-hf-124--a-model-id-is-what-the-pinned-clients-validate_repo_id-takes)), the model columns of a local repository widened
to 193 bytes by [00276](../../../internal/meta/postgres/migrations/00276_huggingface_model_width.sql).

- **Model ID.** What the client's `validate_repo_id` takes [V-code]: one or two segments joined by `/`, each of 1 to 96 characters
  `A-Z a-z 0-9 . _ -`, not starting or ending with `.` or `-`, without `--` or `..`, the whole not ending in `.git`
  ([Q-HF-124](#q-hf-124--a-model-id-is-what-the-pinned-clients-validate_repo_id-takes)). Another string is no name: 404 `RepoNotFound`. A one-segment
  name is passed to the upstream as written. The first segment `api`,
  `datasets`, `spaces`, `kernels` and `buckets` is refused as a name, because the routes below or the Hub's other repository types take
  those words (R-HF-042); so is a second segment that is a word of
  the routes (`resolve`, `revision`, `tree`, `refs`, `paths-info`, `xet-read-token`; from L3 also `preupload`, `commit`, `branch`, `tag`,
  `xet-write-token`) or a commit, so that every request path reads one
  way ([Q-HF-17](#q-hf-17--a-second-segment-that-is-a-word-of-the-routes-is-no-model-name)). A local model's ID has two segments
  (R-HF-020).
- **A name the upstream moved** ([Q-HF-7510](#q-hf-7510--a-former-name-is-answered-with-a-redirect-to-the-current-one)): where the upstream answers a
  request by one name with a redirect, within its origin, to the same route under another valid name, the asked one is a former name and no
  package. A remote stores nothing the redirect leads to under it, only the current name, kept for the metadata period and asked again
  after it with a `HEAD` of the info. Every read route (the info, a revision, the refs, the tree, `paths-info`, a file by `GET` and `HEAD`, the
  Xet read token, and a dataset's twins) answers the former name with `307` and `Cache-Control: no-store`; its `Location` is a relative
  reference with an absolute path: the address the client used, the same route under the current name, the query as it came. The
  client's next request is decided on the current name. A redirect to another route, to `api/resolve-cache`, to the CDN or to another
  origin moves no name (R-REPO-039); one to the same route under a string that is no name is 502 `upstream_failed`.
  A document stored before the move is not answered stale once the upstream names the current one (R-REPO-029). A background download
  or a pass that asks by a former name ends at once with the code `upstream_package_renamed`, its failure names the current one, and the
  package's waiting downloads are not tried (R-CUR-011). The tab **Upstream** finds a package by its
  former name under the current one.
- **Revision.** A branch, a tag or a commit, one path segment; an encoded `/` stays inside it (`refs%2Fpr%2F1`) [V: `Params`]. A string of
  40 hexadecimal characters is a commit, compared in lower case; anything else names a branch or a tag and resolves to a commit by R-HF-004.
  A revision holds no control character or backslash, is not `.` or `..` and has at most 255 bytes; its `/` is escaped again in the
  stored path, so it never adds a segment.
- **File path.** Segments joined by `/`, none empty, `.` or `..`, no control characters, at most 1,024 bytes; another path answers 404
  `EntryNotFound`.
- **A name a write stores**, a new branch, a new tag or a commit's file, also keeps the rules of a request's path (R-ARCH-005,
  `formats.CheckPath`): no bidirectional control, no empty, `.` or `..` segment, none above 255 bytes; another answers 400. An upstream's
  listing may name a file that breaks them, which is neither served nor stored
  ([Q-HF-184](#q-hf-184--a-name-that-comes-in-a-body-keeps-the-rules-of-a-name-in-a-url-an-upstreams-listing-does-not-have-to)).
- **Canonical paths** (Q-HF-6):

  | What | Stored at | Kind |
  |---|---|---|
  | A file of a commit | `models/{org}/{name}/{commit}/{path}` | artifact, immutable |
  | Model info at a commit | `api/models/{org}/{name}/revision/{commit}` | metadata, immutable |
  | Model info at a branch or tag; a request without a revision reads `main`'s (R-HF-004) | `api/models/{org}/{name}/revision/{rev}` | metadata, 600 s |
  | Model info without a revision: the mirror's discovery, and an unknown model told from an unknown revision (R-HF-010) | `api/models/{org}/{name}` | metadata, 600 s |
  | The listing of a commit (R-HF-005) | `api/models/{org}/{name}/tree/{commit}` | metadata, immutable |
  | The refs | `api/models/{org}/{name}/refs` | metadata, 600 s |
  | The current name of a name the upstream moved | `names/models/{id}` | metadata, 600 s |

- **Coordinates.** The package is the model ID; a version is a commit. A version's screen names the branches and tags that resolve to it
  in the stored refs (R-HF-014). A dataset's paths are the twins below `datasets/` and `api/datasets/` (R-HF-041).

Acceptance criteria (unit): the grammar's table of names, revisions and paths, each refused case with its error code; the names a write
stores beside those a listing may hold; the canonical path of each row above from a request; which redirect moves a name
(`TestR_HF_002_WhichRedirectOfTheUpstreamMovesAName`), the redirect of every read route's examples
(`TestR_HF_002_EveryReadRouteRedirectsAFormerName`), a name learned, kept and asked again
(`TestR_HF_002_AFormerNameIsLearnedKeptAndAskedAgain`). Integration (`huggingfaceremote`,
`TestR_HF_002_AFormerNameIsAnsweredWithTheCurrentOne`): a former name leaves its name alone in the store, a rule holds for the name each
request carries, a name moved while its documents are stored redirects after the period. e2e: `hf download` by a former name.

### R-HF-003 · The routes
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-007, PKG-HF-018

Status: **Built** (HF-12): [format.go](../../../internal/formats/huggingface/format.go), [handlers.go](../../../internal/formats/huggingface/handlers.go);
the kit's route checks and `FuzzR_ARCH_028_Match`.

| Request | Answer | Requirement |
|---|---|---|
| `GET`, `HEAD api/models/{org}/{name}` and `…/revision/{rev}` | the model info as the upstream wrote it, its members in their order and spelling, every `xetHash` member removed; `sha` is the commit R-HF-004 resolved | R-HF-004, R-HF-008 |
| `GET api/models/{org}/{name}/tree/{rev}[/{path}]` with `recursive`, `expand`, `cursor`, `limit` | the entries of the commit's listing under `path`, in one page, or in pages past 16 MiB | R-HF-005 |
| `POST api/models/{org}/{name}/paths-info/{rev}` (form `paths`, `expand`) | the entries of the listing the form names | R-HF-005 |
| `GET api/models/{org}/{name}/refs` | the upstream's refs | R-HF-004 |
| `HEAD {org}/{name}/resolve/{rev}/{path}` | the headers of R-HF-006, from the listing | R-HF-006 |
| `GET {org}/{name}/resolve/{rev}/{path}` | the file, with `Range` | R-HF-006, R-HF-011 |
| `GET api/whoami-v2` | `{"type": "user", "name": "<the caller's username>"}`, 401 for an anonymous caller | R-HF-009 |
| `api/models/{org}/{name}/xet-read-token/…`, `spaces/…`, any other path | 404 `EntryNotFound`; from L3 `xet-read-token` answers by R-HF-029; `datasets/…` and `api/datasets/…` are a dataset's twins of these rows (R-HF-042) | R-HF-008 |
| A write to a path of a route above (`PUT`, `POST` or `DELETE` of a model info, a file) | 405 `method_not_allowed`: a remote is read-only | — |
| A write to a path of no route above (`POST …/commit/…`, `…/preupload/…`, `api/repos/create`, an LFS batch) | 404 `EntryNotFound`, as every other path ([Q-HF-19](#q-hf-19--a-write-to-a-path-of-no-route-answers-404)); from L3 the write routes of R-HF-021, which answer 405 on a remote | — |

Request kinds (R-REPO-003): `resolve` is the artifact; model info, tree, paths-info and refs are metadata; `whoami-v2` is
the caller's own answer, `Volatile` and `no-store` (R-HF-009). A `POST` of `paths-info` is a metadata read: it is answered from the stored
listing and sends no `POST` upstream.

Acceptance criteria (unit, `formattest` example per route; kit check of route matching): every row matches its examples and no other;
`api/models/a/b/resolve/main/x` is no `resolve` of a model `api/models`, because the name grammar refuses `api` as its first segment.

### R-HF-004 · A revision resolves to a commit
Priority: **P2** · Covers: PKG-HF-009, PKG-HF-012

Status: **Built** (HF-12) at the unit and kit tier: the resolution, the refs filtered by the delivery rules (kit check 23); the `Held` case
is no kit case (`NoHeld`: a commit the upstream no longer names has no name to list it under); integration
`TestR_HF_004_ABranchNamesOneCommitAtATime` and `TestR_HF_004_AModelTheUpstreamDroppedAnswersItsLastCommit` (HF-3). A request without a
revision reads the stored model info of `main` (unit `TestR_HF_004_TheDefaultBranchNamesOneCommitWhateverTheClientAsks`, HF-3). The cleanup protection (FC-21,
`CleanupProtected` of [cleanup.go](../../../internal/formats/huggingface/cleanup.go)): unit
`TestR_HF_004_ACleanupRuleKeepsEveryCommitARefNames`, integration `TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames`.

- A request that names a branch, a tag or no revision reads the stored model info of that revision (`…/revision/{rev}`; without a
  revision `…/revision/main`, the revision `huggingface_hub` sends when its caller names none) within its cache period of 600 s, else
  fetches it from the upstream, and takes its `sha` as the commit
  ([Q-HF-5](#q-hf-5--a-branch-or-tag-resolves-by-a-stored-model-info-for-600-s-everything-a-commit-addresses-is-immutable)). The model
  info a client reads and the `X-Repo-Commit` of a `resolve` it sends next come from the same stored document, so they name one commit.
- A `sha` that is not 40 hexadecimal characters refuses the document, and so does a document past a bound of R-HF-016: 502.
- A request that names a commit reads the model info at that commit, stored once and kept: it never expires and is never revalidated.
- **Held.** When the upstream answers 404 for a branch, a tag or the model, while the repository holds files of the commit it last
  resolved the name to, the stored model info answers and its commit stays resolvable: a remote keeps what it holds
  ([Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted), kit check 24's `Held` case).
- **The mark of a commit the Hub no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored model info, a revision's info and the refs name commits the Hub
  offers, which clears their marks; nothing lists every commit, and a commit no branch names is still served by its hash, so only the Hub's
  404 or 410 marks: for a model's info every held commit, for the info at a commit that commit. A person's screen of the model renews
  the model info and the refs (the refs a commit shows) and, on a commit's screen, the info at that commit, each stored past its period,
  in the background ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)).
  A remote serves models and datasets (R-HF-043), whose pages a screen renews as a model's; `spaces/…` answers 404 (R-HF-008), so no
  Space is a package of it.
- **A former name of a gated model is redirected before the refusal is answered**: where the upstream refuses a read with `GatedRepo`, the
  remote asks for the name first, once a metadata period, and answers a name that moved with the redirect of R-HF-002, any other with the
  refusal ([Q-HF-26000](#q-hf-26000--a-former-names-page-says-the-stored-current-name-and-a-gated-former-name-is-redirected)). A refusal by a
  rule of Quader comes before any request to the upstream and names no other name.
- **Refs** pass through with the metadata period; their `targetCommit` values are not rewritten. llama.cpp resolves `main` by them; the
  commit it then names reads by the rule above. They are a stored document of their own, so for up to one period after a push llama.cpp can
  fetch the commit before it while `hf` fetches the one after, each download consistent in itself.
- **Delivery rules** (R-CUR-003) decide per model and per commit: a refused model answers 403 `not_allowed_in_repository` on every route,
  a refused commit on every route that names it or resolves to it, in the Hub's shape (R-HF-010); the refs list only the branches and
  tags whose commits the rules deliver, as every format's documents list only delivered versions ([delivery.go](../../../internal/formats/delivery.go)).
- **Cleanup.** A cleanup rule (R-STOR-038) never removes a commit that a branch, a tag or a named revision resolves to in the remote's
  stored documents, `main` included: each name at the commit its newest stored document names (the refs, the model info of the default
  branch, the model info at a revision), as the model's page shows it (Q-HF-40), with the protection `ref` and the name. A name the
  remote learned the upstream deleted protects nothing
  ([Q-HF-15490](#q-hf-15490--a-name-the-remote-learned-its-upstream-deleted-protects-no-commit)). The protection
  follows what the remote stored, not the Hub
  ([Q-HF-82](#q-hf-82--a-cleanup-rule-keeps-the-commit-each-name-resolves-to-in-the-remotes-stored-documents)); a model info at a commit,
  the ref a commit was stored through (Q-HF-42) and a listing protect nothing. The documents are read without the package's lock
  ([Q-HF-83](#q-hf-83--the-stored-refs-are-read-without-the-packages-lock-and-a-read-past-its-bounds-fails-the-run)), and a read past the
  bounds of R-HF-014 fails the run instead of protecting nothing.

  | Upstream | What the remote stores after it read the name again | Protected by the name |
  |---|---|---|
  | `main` moves from A to B | the model info of `main` names B | B; A only while another name resolves to it |
  | the tag `v1` of C is deleted; a client had resolved `v1` | the refs without `v1`, or the upstream's `404` for `revision/v1` and another document of the model confirmed after it; `revision/v1` held (Held above) | nothing; the remote answers `v1` with C while C's files are stored |
  | the tag `v1` of C is deleted; only the refs listed it | the refs without `v1` | nothing: the remote no longer resolves `v1` |
  | the model is deleted | every document held | every commit a stored name resolves to |
  | nothing read again since the move | the old documents | the old commits: the remote still answers with them |

Acceptance criteria (integration, `huggingfaceremote`, stub of R-HF-017):

- `GET api/models/t/tiny` and `HEAD t/tiny/resolve/main/config.json` name the same commit; after the stub moves `main` to a second commit,
  both name the first until the period ends and the second after it, never one of each.
- With the stub answering 404 for `t/tiny` after a file of commit C was fetched, `GET api/models/t/tiny/revision/main` answers C.
- With commit A of `main` stored and two commits stored by their hash after the stub moved `main`, a rule `keepNewest: 1` removes the
  commit neither the order keeps nor a name resolves to and keeps A.

### R-HF-005 · The listing of a commit: tree and paths-info
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-018

Status: **Built** (HF-12): [listing.go](../../../internal/formats/huggingface/listing.go); unit `TestR_HF_005_*` over a tree page
recorded from the Hub; integration `TestR_HF_005_AListingOfThreeUpstreamPagesIsServedInOnePage` (HF-3). The pass of paths-info: unit
`TestR_HF_005_OnePassOverTheListingAnswersEveryPath`. The pages of a long tree:
[tree_pages.go](../../../internal/formats/huggingface/tree_pages.go); unit
`TestR_HF_005_ATreeLongerThanAPageIsAnsweredInPagesARemoteReads`, `TestR_HF_005_TheChildrenOfAFolderArePagedByTheAnswersEntries`,
`TestR_HF_005_ACursorQuaderDidNotWriteIsRefused`.

- **One listing per commit** ([Q-HF-8](#q-hf-8--a-commits-listing-is-fetched-whole-stored-once-and-served-in-one-page-while-it-fits-one)): the first request
  that needs a commit's entries fetches `api/models/{org}/{name}/tree/{commit}?recursive=true` from the upstream, every page (`Link:
  rel="next"`). Each page is stored as it arrives, as one document under the listing's path whose variant is the page's cursor, with
  the cursor of the next page beside its entries; the pages are merged when read and kept merged in the replica's cache
  ([Q-HF-18](#q-hf-18--a-commits-listing-is-stored-page-by-page-and-kept-merged-in-the-replicas-cache)). Each entry keeps `type`,
  `path`, `oid`, `size` and `lfs` (`oid`, `size`, `pointerSize`); every other member, `xetHash` among them, is dropped.
- **Tree.** `tree/{rev}[/{path}]` answers from the listing: with `recursive=true` every entry below `path`, else its direct children
  (directories as entries of `type: "directory"`, derived from the paths), sorted as the upstream sorted them, in one page without `Link`
  while the answer fits one page of a remote (R-HF-016: 16 MiB less 64 KiB, about 55,000 entries with paths of 100 bytes). A longer answer
  is written in pages: each but the last carries `Link: <…>; rel="next"` with the tree's address by its commit and a `cursor`, the number
  of entries the pages before held ([Q-HF-40760](#q-hf-40760--a-tree-longer-than-one-page-of-a-remote-is-answered-in-pages)).
  `huggingface_hub` follows it as it does on the Hub [V-code 1.13.0 `_pagination.py`]; llama.cpp reads the first page [V-code]. A cursor
  that names no entry of the answer is refused with `400`. `limit` changes nothing, and
  `expand=true` is answered with the same entries (the Hub's extra members are not kept). A `path` that is neither a file nor a directory
  of the listing answers 404 `EntryNotFound` with `X-Repo-Commit`.
- **Paths-info** answers the entries of the paths the form names, each once and in the form's order; a path the listing lacks is left out,
  as the Hub does. One pass over the listing answers every path.
- A listing above the bounds of R-HF-016 is refused: 502.

Acceptance criteria:

- Unit: a recursive and a non-recursive tree of a three-level fixture, a sub-path, `additional_chat_templates` absent (404 `EntryNotFound`
  with `X-Repo-Commit`), a paged upstream listing merged into one page, `xetHash` gone from every entry; a listing past a page's
  bound answered in pages a remote's reader reads, by a lowered bound.
- Integration (`huggingfaceremote`): a stub model whose tree spans three upstream pages is served in one page; a second request sends
  nothing upstream.

### R-HF-006 · `resolve`: the file and its headers
Priority: **P2** · Covers: PKG-HF-007, PKG-HF-018

Status: **Built** (HF-12): unit `TestR_HF_006_AHeadOfAFileIsAnsweredFromTheListing` and the kit's content cases; integration
`TestR_HF_006_AFileIsFetchedByItsCommitThroughTheUpstreamsRedirects` (HF-3); e2e `TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache`
and the cache case of `TestHuggingFace_R_HF_001_…`: `hf` takes a file again from its cache with one `HEAD`, which Quader answers without a
request to the upstream (HF-5).

- **`HEAD` is answered from the listing** ([Q-HF-7](#q-hf-7--quader-answers-head-of-resolve-from-the-listing-and-never-forwards-it)): Quader
  resolves the revision (R-HF-004), finds the path in the commit's listing (R-HF-005) and answers `200` without asking the upstream for
  the file:

  | Header | Value |
  |---|---|
  | `X-Repo-Commit` | the commit |
  | `ETag`, `X-Linked-Etag` | `"<oid>"`: `lfs.oid` (the SHA-256) of an LFS file, else `oid` (the git blob SHA-1); the same value in both, because llama.cpp reads `ETag` [V-read] |
  | `Content-Length`, `X-Linked-Size` | the size of the listing |
  | `Accept-Ranges` | `bytes` |
  | `Content-Type` | `application/octet-stream` |

  No `Location`, no `Link`, no `X-Xet-*` header. A path the listing lacks answers 404 `EntryNotFound` with `X-Repo-Commit`.
- **`GET`** serves the stored file at `models/{org}/{name}/{commit}/{path}` with `X-Repo-Commit` and the headers of a stored answer
  (R-STOR-012: `ETag` is the SHA-256, `Range` and `If-Range` honoured). On a miss the remote fetches `{upstream}/{org}/{name}/resolve/{commit}/{path}`,
  follows the redirect to the CDN without the credential (R-REPO-039) and verifies the body (R-HF-007). Revision and path come from the
  request, the commit from R-HF-004: the upstream is always asked by commit. Each request resolves the revision anew: a `GET` that names a
  branch serves the new commit's file, and names that commit, when the branch moved and its period ended after the client's `HEAD`. The first answer of a miss of an LFS file carries its
  SHA-256 as `ETag` already, so a Bastion keeps it ([bastion.md](../bastion.md#q-bas-588--the-first-answer-of-a-miss-carries-the-content-address-its-verification-binds)
  Q-BAS-588); a git file's first answer above 64 KiB has none, and a Bastion keeps it from its second read on.
- *Measured on 2026-12-16 through a Bastion* of the local profile: `hf download` of huggingface_hub 2.7.0 (Python 3.12.13) through
  `https://<bastion>/api/huggingface/<project>/<remote>`, from a remote of huggingface.co the main installation had not filled.
  `prajjwal1/bert-tiny` (5 files, 17,989,091 bytes): 2.02 s cold, 0.73 s again; every file equal to the Hub's SHA-256 of its LFS object
  or git blob SHA-1 of its file. The cold read left `pytorch_model.bin` unkept at the Bastion, which Q-BAS-588 fixed:
  `google/bert_uncased_L-2_H-128_A-2` (`model.safetensors`, `vocab.txt`, `README.md`, `.gitattributes`: 17,975,714 bytes) 2.23 s cold,
  0.41 s again with `model.safetensors` a hit. No file carried a Xet signal (the default threshold, R-HF-033). The client also asks
  `GET …/api/agent-harnesses` without its token; the Bastion answers it `401`, and the download goes on.
- The `ETag` of a `GET` of a git file is its SHA-256, not the `oid` the `HEAD` named. `huggingface_hub` keys its cache by the
  `HEAD`'s value [V-code]; llama.cpp fetches GGUF files, which the Hub keeps in LFS, so for them the two agree [I].
- **Signed links** are never used: the route declares no `ClientDigest`, because neither client checks a digest (R-STOR-071; R-STOR-070
  condition 1).
- **Ranges** of a stored file are served by R-STOR-012. A range of a file not yet stored is read while the file arrives (R-REPO-026); of
  one above one part, which is staged, it waits for the whole file where the fetch has passed it
  ([H-2928](../repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact)).

Acceptance criteria:

- Unit: the headers of a `HEAD` for an LFS file and a git file; 404 `EntryNotFound` with `X-Repo-Commit`; no `X-Xet-*`, `Link` or
  `Location`.
- Integration (`huggingfaceremote`): a `HEAD` sends no request upstream once the listing is stored; a `GET` of `resolve/main/…` fetches
  `resolve/<commit>/…` from the stub, follows its redirect to a second stub host without `Authorization`, and a `Range: bytes=4-` of the
  stored file answers 206.
- e2e: llama.cpp's `-hf` download of a stub GGUF ends with the file in its cache (R-HF-017).

### R-HF-007 · Every file is verified
Priority: **P2** · Covers: PKG-HF-007

Status: **Built** (HF-12): [inspect.go](../../../internal/formats/huggingface/inspect.go); unit `TestR_HF_007_AFileThatIsNotTheListingsIsNotStored`
(the gate's SHA-256 and the git blob check, of a model's files and a dataset's, R-HF-042), the kit's check 28 (a planned LFS file held to
its SHA-256).
The fill inspection reads the listing from the replica's cache (Q-HF-18), and from the remote's stored pages when the cache dropped it
while the file arrived ([Q-HF-2440](#q-hf-2440--a-listing-the-cache-dropped-during-a-transfer-is-read-again-from-the-stored-pages)); unit
`TestR_HF_007_AFillWhoseListingLeftTheCacheIsStillVerified`, integration `TestR_HF_007_ADownloadOutlivesTheReplicasCaches`. Integration
`TestR_HF_007_AFileWithOneWrongByteIsNeverStored` (HF-3); `require` is not applicable (HF-3, unit
`TestR_HF_007_NoChecksumPolicyButTheDefaultApplies`).

- An LFS file is verified against the SHA-256 of its listing entry, as a strong announced digest (R-REPO-041): a mismatch stores nothing,
  cuts the leader's client before the withheld tail and answers its followers 502 `upstream_integrity_mismatch`. A file the Hub keeps in
  Xet is listed with that `lfs.oid` beside its `xetHash` [V-live 2026-12-19: every weights file of `openai-community/gpt2`'s tree].
- A git file is verified against its git blob SHA-1 (`SHA-1("blob <size>\0" ‖ content)`) by the format's fill inspection
  (`InspectFill`), with the same outcome on a mismatch. The SHA-1 is one that detects a collision attack: a file it reports is not stored,
  whatever its listing names, and answers 502 `upstream_failed` as Quader's own refusal
  ([Q-HF-25990](#q-hf-25990--a-file-whose-git-hash-shows-a-collision-attack-is-refused); unit
  `TestR_HF_007_AFileMadeForACollisionIsNotStored`).
- `integrity.checksumPolicy` is `verify-if-available`: every file is verified whatever it says
  ([Q-HF-9](#q-hf-9--every-file-is-verified-lfs-files-by-sha-256-git-files-by-their-git-blob-sha-1)), so `ignore` and `pass-through` are
  refused (422 with the reason `not_for_kind`, `ChecksumAlwaysVerified`), and so is `require` (`ChecksumRequireUnsupported`): a file in git announces no
  SHA-256 and would be refused, the `config.json` of every model with it
  ([Q-HF-34](#q-hf-34--checksumpolicy-require-is-not-applicable-to-the-format)).

Acceptance criteria (unit for the git blob digest; integration, `huggingfaceremote`, for both mismatches: the stub serves one wrong byte,
the client's connection is cut, nothing is stored, a second request fetches again).

### R-HF-008 · No Xet
Priority: **P2** · Covers: PKG-HF-018

Status: **Built** (HF-12): unit `TestR_HF_004_TheModelInfoCarriesNoXetHash`, `TestR_HF_005_R_HF_016_AnUpstreamTreePageIsStoredWithTheMembersTheFormatKeeps`;
the info's text unit `TestR_HF_008_AnInfoKeepsItsTextWithoutXetHash`, `TestR_HF_008_AnInfoOfAMillionBytesOfNothingCostsOneCopy`;
integration `TestR_HF_008_NoXetSignalReachesAClient` (HF-3); e2e: `hf` with `hf_xet` 1.8.2 installed downloads every file of a model by a
`GET` of `resolve` (`TestHuggingFace_R_HF_001_…`, HF-5).

Quader MUST NOT send any Xet signal: no `X-Xet-*` header, no `Link` with `rel="xet-auth"` or `rel="xet-reconstruction-info"`, no
`xetHash` member in a document, no answer but 404 to `xet-read-token` ([Q-HF-4](#q-hf-4--no-xet-every-xet-signal-is-removed-and-files-over-50-gb-stay-out-of-reach)).
A client with `hf_xet` installed then downloads by plain HTTP; no client setting is needed. Upstream Xet headers on a redirect or a
document never reach a client, because Quader writes its own headers (R-HF-006), rebuilds the listing (R-HF-005) and leaves every
`xetHash` member out of an info while it answers it
([Q-HF-188](#q-hf-188--an-infos-xet-members-are-left-out-of-its-text-at-each-read)).

L3 makes one exception and nothing else: the `HEAD` of a file above `huggingface.xet_read_threshold` carries Quader's own two signals,
which lead to Quader's Xet token and reconstruction (R-HF-033, R-HF-034, built by FC-16 and FC-17). Every other answer stays as above,
and no upstream signal ever passes.

Acceptance criteria (integration, `huggingfaceremote`: the stub sends every Xet signal of the research's live capture; no answer of Quader
carries one. e2e: the `hf` client image has `hf_xet` installed and downloads by HTTP).

### R-HF-009 · Credentials: the client's and the upstream's
Priority: **P2** · Covers: PKG-HF-003, PKG-HF-013

Status: **Built** (HF-12): `whoami-v2`, unit `TestR_HF_009_WhoamiNamesTheCaller`, `Volatile` since 2026-12-26 so that a Bastion answers
each caller its own name ([Q-BAS-10460](../bastion.md#q-bas-10460--an-answer-that-names-its-caller-is-volatile-and-the-kit-asks-two-signed-in-callers)); the upstream's token is the engine's `authMode: bearer`.
Integration `TestR_HF_009_TheRemotesTokenReadsAModelOnlyItsAccountMayRead` (HF-3). The Hub spelling (HF-TOK): every route declares
`Route.HubTokenSpelling` ([format.go](../../../internal/formats/huggingface/format.go)); unit
`TestR_HF_009_EveryRouteOfTheFormatReadsTheHubSpelling` (the dispatcher), `TestR_HF_009_TheHubSpellingIsAQuaderTokenOnlyOnARouteThatDeclaresIt`
(the stage), integration `TestR_HF_009_APrivateRemoteReadsATokenInTheHubsSpelling`, e2e
`TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache` on a private remote.

- **Clients** send a Quader token as `Authorization: Bearer` from `HF_TOKEN`; Quader reads it as every Bearer token (R-AUTH-001). A
  public repository is read anonymously. Every route also reads the token in the Hub's spelling, `hf_qdr<type><rest>`, the one form
  llama.cpp sends ([R-AUTH-022](../identity-and-authentication.md#r-auth-022--token-types-and-format),
  [Q-HF-49](#q-hf-49--a-quader-token-in-the-hubs-spelling-on-every-route-of-the-format)); `hf` sends either. `api/whoami-v2` answers the
  caller's username, so `hf auth login --token` accepts a Quader token in either spelling: the client needs `name` alone and stores the
  token as `oauth-<name>`, since the answer has no `auth.accessToken.displayName` [V-code `_validate_and_save_token` of `_login.py`,
  huggingface_hub 2.7.0]. The client's token never leaves Quader: Quader answers every route itself and never
  redirects a client to the upstream or the CDN. The one redirect it answers leads to the same repository of Quader, from a former name to
  the current one (R-HF-002).
- **The upstream** is reached anonymously or with one Hub access token per remote: `authMode: bearer` with the token as the password
  (R-REPO-033), sent to `huggingface.co` only, never to the CDN (no extra host receives it, R-REPO-039). The token gives every reader of
  the remote what its Hub account may read: its private models and the gated models it accepted
  ([Q-HF-15](#q-hf-15--a-gated-model-is-read-with-the-remotes-one-hub-account); the catalog's security note of PKG-HF-013).

Acceptance criteria (integration, `huggingfaceremote`: a stub model that answers only to the remote's token is read by a Quader token; the
stub's CDN host receives no `Authorization`; an anonymous `whoami-v2` answers 401).

### R-HF-010 · Errors in the Hub's shape
Priority: **P2** · Covers: PKG-HF-018

Status: **Built** (HF-12): the shape, `RepoNotFound`, `RevisionNotFound`, `EntryNotFound` with `X-Repo-Commit` and the rate limit's
headers, Quader's and the upstream's ([errors.go](../../../internal/formats/huggingface/errors.go), unit
`TestR_HF_010_ErrorsTakeTheHubsShape`); the two rows of an upstream refusal through the engine's reader of R-REPO-078 rule 3
([refusal.go](../../../internal/formats/huggingface/refusal.go), unit `TestR_HF_010_AnUpstreamRefusalIsReadAsTheHubsAnswer`). The
upstream's message serves only to tell the Hub's 401 without a code from its 401 of a refused credential; no upstream text reaches a
client. A 403 with `RepoNotFound`, a 401 of a refused credential and every other 401 or 403 stay the engine's 502 `upstream_auth_failed`.
A model the upstream does not have answers `RepoNotFound` also when it is asked by a revision (unit
`TestR_HF_010_AnUnknownModelIsNoUnknownRevision`). Integration `TestR_HF_010_RecordedClientSequencesMeetTheHubsAnswers` (HF-3). Every row
holds for a dataset's twins, and `GatedRepo`'s message names a dataset as a dataset (HFDS-1, unit
`TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins`).

Every error on a route of the format carries the body `{"error": "<message>"}` and the headers `X-Error-Message: <message>` and, where a
row names one, `X-Error-Code` ([Q-HF-10](#q-hf-10--errors-in-the-hubs-shape-an-upstream-refusal-the-format-reads-is-its-own-answer)). A
message repeats at most 255 bytes of a name, the longest a branch may have (unit `TestR_HF_010_AMessageCutsTheNameItRepeats`):

| Case | Status | `X-Error-Code` |
|---|---|---|
| No such model at the upstream, also when it is asked by a revision, or a model the caller may not read in the Quader repository (R-AUTHZ-016) | 404 | `RepoNotFound` |
| The upstream answers 401 to a model route without `X-Error-Code` and with a message other than `Invalid credentials in Authorization header`: an anonymous request for an unknown model, answered `Invalid username or password.` [V-live 2026-12-11]; for a private one the same is expected [NV] | 404 | `RepoNotFound` |
| No such revision | 404 | `RevisionNotFound` |
| No such file in a known commit | 404, with `X-Repo-Commit` | `EntryNotFound` |
| The upstream answers 401 or 403 with `X-Error-Code: GatedRepo` | 403; the message names the model or the dataset by its type and says that the remote's Hub account must accept its conditions on the Hub | `GatedRepo` |
| The upstream or Quader limits the rate (R-REPO-029; the engine's 503 `upstream_rate_limited` included, whose wait is the upstream's `Retry-After` or the `t` of its `RateLimit`, R-REPO-078 rule 4) | 429 with `Retry-After` and `RateLimit: "quader";r=0;t=<seconds>`, which the client waits for [V-code] | — |
| A file above the limit, or above the spool where it is held whole (R-HF-011) | 502 `upstream_item_too_large` | — |
| Every other answer of the engine (R-REPO-029) | its status | — |

The three `404`s say "The resource does not exist." and keep their cause in the log, so the code alone tells them apart. A `404` that names
no code of its own is `RepoNotFound` on a route that names a model or a dataset and `EntryNotFound` on any other, read from the route the
dispatcher matched (`formats.RouteOf`); a refusal made before a route runs matches the request's path again (unit
`TestR_HF_010_A404IsNamedByItsRoute`). A model the caller may not read answers `RepoNotFound` like a missing model; a file a grant hides in a model the caller reads answers `EntryNotFound` with the
commit like a file the commit lacks, by `GET` and by `HEAD`; `X-Repo-Commit` stands on a successful answer and on `EntryNotFound` alone
(R-AUTHZ-016, Q-ARCH-1260; unit `TestR_AUTHZ_016_AFileHiddenInAReadableModelAnswersAsAMissingOne`, kit check 30).

An upstream refusal that the format reads as an answer of its own is neither counted against the upstream's circuit nor negatively cached
(R-REPO-078 rule 3). The Quader 401 of a protected repository keeps its `WWW-Authenticate` challenge.

Acceptance criteria (unit, the table from stub answers; integration, `huggingfaceremote`: `huggingface_hub`'s request sequence for a
gated model, recorded in the test, ends with 403 `GatedRepo`).

### R-HF-011 · Large files
Priority: **P2** · Covers: PKG-HF-007, PKG-HF-012

Status: **Built** (HF-12) for the format's part: the 50 GB value of a new remote (ADR-358) and the refusal of a file the listing declares
larger at the `HEAD` and before the fetch of the `GET`; a stored file's path names its commit, so the format declares it addressed by its
digest (`AddressedByDigest` of [refusal.go](../../../internal/formats/huggingface/refusal.go), unit
`TestR_HF_011_AFileOfACommitIsAddressedByItsDigest`) and an LFS file's tail leaves at verification (R-REPO-078 rule 2); a file in git
announces no SHA-256 and keeps its tail until the commit. The spool, streaming and commit rows are the engine's (R-REPO-078,
R-STOR-114, R-STOR-118); integration `TestR_HF_011_AFileOf49GB` (HF-3).

- **Limit.** A new remote of the format holds `limits.maxArtifactBytes: 161061273600` (150 GiB) as the value in the field
  ([Q-HF-68](#q-hf-68--xet-reads-start-at-the-clients-50-gb-and-a-new-repository-holds-150-gib); 50,000,000,000, the client's own limit,
  before the Xet reads of R-HF-033, [Q-HF-11](#q-hf-11--a-remotes-artifact-limit-is-50-gb-the-clients-own-limit-as-a-value-in-the-field)).
  A file the listing declares larger is refused at the `HEAD` and the `GET` with 502 `upstream_item_too_large`, before any byte is fetched.
- **Spool.** A fill is bounded by the remote's limit, not by `storage.upload.max_size` (R-STOR-114). A file above one part is staged in the
  object store and holds one part of the spool at a time, since the fill hook reads an LFS file's size alone
  ([storage.md](../storage.md) R-STOR-118, `InspectsStagedFill` of [inspect.go](../../../internal/formats/huggingface/inspect.go),
  [ADR-392](../../decisions.md#adr-392--a-formats-fill-hook-may-say-that-it-reads-a-staged-fills-size-and-digests-alone)); a file in git
  above one part is refused, which only a part size below 10 MiB allows
  ([H-3170](../storage.md#h-3170--a-hugging-face-file-in-git-above-one-part-is-refused-when-the-part-size-is-lowered)).
- **Streaming.** The leader's client receives the body while it arrives and the withheld tail once the body is verified, not after the
  commit (R-REPO-078 rule 2); a background download a client asks for at the same time yields to the client (R-REPO-078 rule 1).
- **Commit.** A file of 50 GB is committed in parts raised to fit the object store's 10,000 (R-STOR-006), within
  `storage.upload.commit_deadline` (one hour by default) when the object store takes 14 MB/s or more.
- **Ranges and resumes** follow R-HF-006: a resume of a stored file is a 206; a resume of a staged file another fetch still transfers is read from
  its newest bytes (storage.md R-STOR-118), and waits where the fetch has passed it
  ([H-2927](../repositories-and-proxy.md#h-2927--a-client-waits-without-a-byte-for-an-artifact-another-client-is-fetching-or-any-fetch-is-committing)).

Acceptance criteria — "large" is tested by a declared size and a few streamed bytes, never by a large body:

- Integration (`huggingfaceremote`): a listing entry of 49,000,000,000 bytes on a remote with the default limit, on a replica whose spool
  budget is 1 GiB, is admitted (R-STOR-118); the stub announces that `Content-Length`, streams 128 KiB, none of them
  among the file's last 64 KiB, and stops once the client has them: its connection is cut, nothing is stored, the budget is free again.
  On a remote whose limit is 10 GiB it answers 502 `upstream_item_too_large` at the `HEAD`, without a request for the file.
- Unit (internal/proxy): the leader's client of a verified body receives its last byte while the commit is held on purpose (R-REPO-078).

### R-HF-012 · Probes and what they download
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-007

Status: **Built** (HF-12): the probes of [handlers.go](../../../internal/formats/huggingface/handlers.go) and the setting of
[settings.go](../../../internal/formats/huggingface/settings.go); unit `TestR_REPO_065_WhatAProbeOfHuggingFaceIs`,
`TestR_HF_012_DownloadFilesMatchesAsFromPretrainedReads`.

The format's probes ([R-REPO-065](../repositories-and-proxy.md#r-repo-065--a-probe-starts-the-background-download-of-its-version),
[Q-HF-12](#q-hf-12--the-model-info-of-one-revision-and-a-head-of-one-file-are-the-probes)):

| Probe | What is downloaded |
|---|---|
| `GET`, `HEAD api/models/{org}/{name}` and `…/revision/{rev}` | the files of the commit whose paths match `huggingface.downloadFiles`, and the model card (R-HF-018); none when no path matches |
| `HEAD {org}/{name}/resolve/{rev}/{path}` | the file and the model card (R-HF-018) |

The tree and paths-info are no probes: a client reads them to choose among the files. `huggingface.downloadFiles` is a list of patterns
in the advanced settings of a remote, the value in the field `*.json, *.safetensors, *.txt, *.model, *.jinja` (`*` within a path segment,
`**` across segments; at most 64 patterns of at most 256 characters). The background download's bounds are R-REPO-065's: 10,000 files and
`limits.maxArtifactBytes` in sum.

Acceptance criteria: unit `TestR_REPO_065_WhatAProbeOfHuggingFaceIs` with `formattest.MemRemote`; the row of
`TestR_REPO_065_EveryFormatDeclaresItsProbes`.

### R-HF-013 · Client setup and the guide
Priority: **P2** · Covers: PKG-HF-008

Status: **Built** (HF-12): [setup.go](../../../internal/formats/huggingface/setup.go) and the guide's five sections; llama.cpp's snippet
sets `MODEL_ENDPOINT` and `HF_TOKEN` with `export` as `hf`'s does, and its version is a comment, because `-hf` loads what `main` names;
the Python use is in the guide's configure section. The e2e clients run the snippets as the API renders them (HF-5). Both snippets write
`HF_TOKEN` in the Hub's spelling (HF-TOK), and the guide says why; unit `TestR_HF_013_TheSnippetsHFTokenIsTheTokenInTheHubsSpelling`
runs the line in sh, bash and zsh.

The setup snippets ([Q-HF-13](#q-hf-13--the-setup-names-the-endpoint-and-the-token-no-timeouts)), each with the repository URL and the
caller's token:

| Client | Snippet |
|---|---|
| `hf` and `huggingface_hub` (transformers, diffusers, vLLM, SGLang, mlx_lm, TGI) | `export HF_ENDPOINT=<repo URL>` and `export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" \| tr -d _)"`; `hf download <org>/<name>`: a remote's example is a model of the Hub, a local or a virtual repository's `acme/my-model` (Q-HF-121) |
| Python | the same variables, then `snapshot_download("<org>/<name>")` or `AutoModel.from_pretrained("<org>/<name>")` |
| llama.cpp | `export MODEL_ENDPOINT=<repo URL>` and the same `HF_TOKEN`; `llama-cli -hf <org>/<name>`, a local or a virtual repository's example `acme/my-model-GGUF` |

`HF_TOKEN` is the token in the Hub's spelling, made in the shell from `QUADER_TOKEN` (`printf` and `tr` work in sh, bash and zsh alike):
llama.cpp drops a token in another form, and the guide's sign-in section says so in one sentence.

The guide (R-API-053) names the clients, the snippets, that desktop apps which take no endpoint variable (LM Studio, Jan, GPT4All) cannot
use Quader but can load a file downloaded through it, that files over 50 GB are read by Xet, which Quader answers
from the stored file (R-HF-034), and, under troubleshooting, `HF_HUB_DOWNLOAD_TIMEOUT` for a download that waits behind another client's
fetch (H-2927) and a Xet download of a file a remote has not stored yet (H-3522).

Acceptance criteria: kit check 8 (templates and guide); `TestR_API_053_EveryFormatNamesItsClients` names `hf` and `llama.cpp`; the e2e
clients run the snippets as rendered (R-HF-017).

### R-HF-014 · Screens
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-012

Status: **Built** (HF-4): the creation form's token and largest file ([upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts),
[upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts)); the data of the screens from the stored documents
([screens.go](../../../internal/formats/huggingface/screens.go), the store's `Documents`); the commits' refs and declared size behind
`include=refs` and `include=declaredSize` of the version list; the model page ([model-commit.ts](../../../web/src/app/views/packages/model-commit.ts))
and the commit's files ([model-files.ts](../../../web/src/app/views/packages/model-files.ts)); the read of a model's background downloads
([model-downloads.ts](../../../web/src/app/features/packages/model-downloads.ts)), which asks only the remotes among the repositories that
hold the model, found once by the list of repositories (FC-46; web unit `model-downloads.spec.ts`). The naming of a commit (UI-HASH): the ref and the date
recorded at the first file ([hooks.go](../../../internal/formats/huggingface/hooks.go) `OnCommit`, `origin` of screens.go, Q-HF-42), the
names of [commit-name.ts](../../../web/src/app/views/packages/commit-name.ts) and the checksums button of
[hash-details.ts](../../../web/src/app/shared/ui/hash-details.ts). The latest commit (Q-HF-53): `ViewLatest` of
[view.go](../../../internal/formats/huggingface/view.go) over the port's `LatestFacts`, one statement for a page's models, and the
replica's cache of stored documents (Q-HF-54); integration `TestR_HF_014_AModelsLatestIsTheCommitItsDefaultBranchNames`. A local model's
latest is the commit its `main` names, read by the repository's id and class the host passes with each version (FC-46: `repoOfVersion` of
[formathost/view.go](../../../internal/formathost/view.go), `Topology.Version` of the read model); unit
`TestR_HF_014_TheLatestVersionIsAskedWithItsRepositorysClass`. The order of
the commits (HF-SORT, Q-HF-55): the column **Committed** and its key in [package-versions-model.ts](../../../web/src/app/views/packages/package-versions-model.ts),
`newestCommitsFirst` of [commit-name.ts](../../../web/src/app/views/packages/commit-name.ts) for an opened model. The Bastion's list
(FC-23, Q-HF-91): the builder's `versions` of [builder.go](../../../internal/bastionmain/catalogue/builder.go) and the model's documents
in its fingerprint ([bastion.md](../bastion.md) Q-BAS-566); integration
`TestR_HF_014_R_BAS_105_TheBastionsListOfAModelNamesAndDatesEachCommit`, the render `bastion-model-versions`. Unit `TestR_HF_014_*`; the web unit tests of
`package-detail.spec.ts`, `package-version.spec.ts`, `upstream-settings.spec.ts`, `package-versions-model.spec.ts`, `model-files.spec.ts`
and `commit-name.spec.ts`; the renders `new-huggingface-remote`, `setup-huggingface`, `repository-huggingface`, `package-huggingface-versions`,
`package-version-huggingface-files`, `package-version-huggingface-held`, `package-version-huggingface-details`,
`package-version-huggingface-card` and `package-version-huggingface-former` against the seed's stub of the Hub
([models.ts](../../../web/e2e/renders/models.ts): a branch that moved and a commit fetched by its hash beside the three named ones). The
model card on both pages is R-HF-018's (HF-7). The rows of the download queue and of the running downloads name a commit by the same refs
and date (`VersionNames` of [version_names.go](../../../internal/formats/huggingface/version_names.go), bounded,
[api-and-ui.md](../api-and-ui.md) Q-UI-128010), and so does a commit's folder in a repository's files, of a remote and of a local repository
([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail), Q-UI-158560; integration
`TestR_HF_020_TheReadRoutesAnswerFromLocalCommits`). A deleted commit of a local repository is named by its time in the trash can, and
"Commit" in the audit log (`committedAt` of the deletion, `ListTrashOperations` of
[trash_restore.sql](../../../internal/meta/postgres/queries/trash_restore.sql); integration
`TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes`, the renders `trash-huggingface` and `admin-audit-commit`).

By the owner's product rules ("simple by default, details on demand", 2026-11-12, [R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **Creation.** "New Hugging Face repository" offers the class remote; the preset **Hugging Face** is the one-click upstream with
  `https://huggingface.co/` in the field, the connection test beside it, and an optional **Hub access token** (for private and gated
  models). The advanced settings hold `limits.maxArtifactBytes` (a field for twelve digits, `161061273600` in it), `downloadFiles` and the
  cache periods.
- **A commit is named as a person knows it, never by its hash** ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail)):
  by the branches and tags that resolve to it now (`main, v1.0`; [Q-HF-40](#q-hf-40--the-refs-of-a-commit-are-read-from-the-stored-model-infos-and-refs));
  one no ref names any more by the ref it was stored through ("formerly main",
  [Q-HF-42](#q-hf-42--the-ref-a-commit-was-stored-through-and-its-date-are-recorded-on-its-version)); one a client named by its hash
  alone by the upstream's date of the commit ("Commit from 3 Dec 2026, 10:00", on the reader's today "Commit from today 10:00",
  [Q-HF-183](#q-hf-183--a-commits-name-on-the-readers-today-says-today-in-lower-case)); the date is the `lastModified` of a stored
  model info that names it, recorded with the ref when the commit's first file is stored, without a request upstream.

  | The commit | Its name |
  |---|---|
  | `main` and `v1.0` resolve to it | main, v1.0 |
  | stored through `main`, which names another commit now | formerly main |
  | fetched by its hash, model info of 3 Dec 2026 10:00 | Commit from 3 Dec 2026, 10:00 |
  | the same, read on 3 Dec 2026 | Commit from today 10:00 |
  | neither ref nor date recorded | Commit stored 5 Dec 2026, 14:20 |

- **The latest commit is the one the default branch names** ([Q-HF-53](#q-hf-53--a-models-latest-commit-is-the-one-its-default-branch-names)):
  a commit's hash says nothing of its age, and `main` is what `hf download` and llama.cpp load. The format names it to the package view
  (`ViewLatest`, [ADR-370](../../decisions.md#adr-370--the-format-contract-gains-the-formats-own-choice-of-a-packages-latest-version)):

  | The remote holds | Latest |
  |---|---|
  | the commit `main` names by the newest stored refs, model info or model info at `main` | that commit |
  | no commit of `main` (a client fetched by a hash or another branch) | the stored commit with the newest upstream date (`committedAt`) |
  | no date either, or the caller may read none of these | the highest hash, the order of the versions |

- **Model page** (the package view): the model ID; **Latest** names the package's latest commit by its name, as the package list, a
  repository's content and the search do (`latestRefs`, `latestCommittedAt` of the package, which the adapter's summary describe reads
  without the listing); its versions are the commits the remote holds, each by its name, with the size held of the commit's declared size
  ("1.9 GiB of 5.4 GiB" while a file is not stored, the size alone once every one is), and so does a model opened in a repository's
  content; the model card of the latest commit, headed by
  its name (R-HF-018, [Q-HF-56](#q-hf-56--a-models-page-reads-its-card-from-the-packages-latest-commit)); the setup dialog.
- **A version leaves the package lists with its last cached file**; the next fetch brings it back
  ([Q-ARCH-205420](../architecture.md#q-arch-205420--a-remotes-version-leaves-the-lists-with-its-last-cached-file)).
- **The order of the commits** ([Q-HF-55](#q-hf-55--a-models-commits-are-listed-newest-first-by-their-date-never-by-their-hash)): the
  model page and a model opened in a repository's content list the commits newest first by the upstream's date (`committedAt`), shown in
  the column **Committed**; the column **Commit** sorts nothing, since the server's order of the versions is the hashes'. A Bastion's
  model page lists the same names, dates and sizes ([Q-HF-91](#q-hf-91--the-bastions-list-of-a-models-commits-carries-their-refs-dates-and-declared-sizes)).
  A list whose commits carry no date has no column **Committed** and opens on **Fetched**, newest first.

  | Column | Holds | Sorts |
  |---|---|---|
  | **Commit** | the commit's name and the size held | nothing |
  | **Committed** | the upstream's date; none where the remote recorded none | newest first by default; an undated commit as the oldest, of two the one stored later first |
  | **Fetched** | when the remote stored the commit; beside **Committed** no column below 64 rem, a line of each stacked row | both ways |
- **Version page**: opens on the tab **Model card** when the commit holds one (R-HF-018), its licence, base model and task on the facts
  line (R-HF-019); the heading and the breadcrumb name the commit by its name; the commit's hash, with its copy action, is a fact of the
  tab **Details**; the address keeps the hash. The tab **Files** lists the commit's files from its listing, each with path, size and
  whether it is stored, its digest (a large file's SHA-256, a small file's git blob ID) in the file's details; a file not stored is
  listed, not linked. A path is shown without the bidirectional controls the upstream's listing may give it, so it reads in the order of
  its characters (Q-HF-184; `shownPath` of model-files.ts), and so are the names of branches and tags (`refName` of commit-name.ts); a
  client's commands name the commit. The page lists the first 1,000 files by path and says how many the listing names
  ([Q-HF-39](#q-hf-39--a-commits-page-lists-the-first-1000-files-of-its-listing)).
- **The page of a package the upstream has renamed names the current name**, from the name the remote has stored
  ([Q-HF-26000](#q-hf-26000--a-former-names-page-says-the-stored-current-name-and-a-gated-former-name-is-redirected)). The page says what
  the remote stored last: it changes with the next request by the former name, which asks the upstream again once the name's period has
  ended. The name is the fact **Moved to** under **Package details**, a link where the remote holds that package and the reader may read
  it, else text, and under it "The upstream has this model under another name now. A download by the former name is redirected."
- Both pages read only what the remote stored (the model infos, the refs, the listings and the current name of a renamed package): opening them sends no request upstream.
- The page shows what it loads with the owner's spinner and reads itself again while a background download of the model runs
  (R-UI-213, R-UI-217; [Q-HF-41](#q-hf-41--a-models-pages-learn-of-its-background-download-from-the-remotes-queue)).
- The creation form's largest file is the field every remote has in its **Upstream details**
  ([Q-UI-1950](../api-and-ui.md#q-ui-1950--the-largest-file-of-a-remote-is-a-field-of-its-upstream-details-in-every-format)): for this
  format it holds `161061273600` (twelve digits).

Acceptance criteria: render tests of the creation form, the model page and the version page in both schemes, wide and narrow, with a
model of three commits and 20 files (renders, within the budget of 12 pairs, R-HF-017).

### R-HF-015 · Replicas, backups, audit and metrics
Priority: **P2** · Covers: quader-only

Status: **Built** (HF-12): the purger `huggingface-remote` ([internal/backup/fixup/huggingface.go](../../../internal/backup/fixup/huggingface.go)),
which empties a remote's items and cache entries; the replica's cache of listings is a registered cache (R-ARCH-018, R-ARCH-032). The
upstream catalogue's search answers with the hint `huggingFace` (ADR-360).

A remote adds nothing of its own: its state is items and cache entries, so it runs on n replicas, through a drain and without Valkey
as every remote does (R-REPO-026); a restore without the remote caches empties it through its purger (R-BAK-008); its fills write the
populate event of R-AUTHZ-029 and count in the engine's metrics with `format="huggingface"`. A local repository's commits, listings and
names are data of the backup ([tables.go](../../../internal/formatdata/huggingface/tables.go), R-BAK-004); none of its removals is
journaled (R-HF-036).

Acceptance criteria: unit `TestR_HF_015_ALocalsTablesAreDataAndARemoteHasNone` (the migrations create the three tables of a local and none
of a remote, each registered as data) and `TestR_BAK_008_TheFormatsRegisterTheirPurgers`.

### R-HF-016 · Limits for untrusted content
Priority: **P2** · Covers: quader-only

Status: **Built** (HF-12, SRF-HFDOC-1): the bounds of [listing.go](../../../internal/formats/huggingface/listing.go) and
[upstream_doc.go](../../../internal/formats/huggingface/upstream_doc.go), and the form of `paths-info`; unit `TestR_HF_005_*`,
`TestR_HF_016_*`, `TestR_ARCH_005_WhatIsReadOfAnUpstreamsDocumentIsCharged`, the kit's crafted inputs.

The upstream's documents are untrusted (R-ARCH-028):

| Bound | Default | Where |
|---|---|---|
| Model info, refs, one page of a listing | 16 MiB | remote fill |
| Model info: JSON values | 1,000,000 | remote fill, every read |
| Refs: branches, tags and converts together | 10,000 | remote fill, every read |
| A commit's listing: entries / bytes / upstream pages | 100,000 / 64 MiB / 1,000 | R-HF-005 |
| One page of a listing: entries | 100,000 | remote fill, every read |
| One page of a tree Quader answers | 16 MiB less 64 KiB | R-HF-005 |
| A path (R-HF-002's file path, not the rules of a stored name) / an `oid` / an `lfs.oid` | 1,024 bytes / 40 hex / 64 hex | R-HF-005 |
| A size | 0 to 2^53 − 1 | R-HF-005 |
| A form of `paths-info`: paths | 1,000 | R-HF-005 |

A bound an upstream document crosses answers 502 and stores nothing. A count is compared before the entry past it is decoded, a page is
refused at its first bad entry, and what a reader keeps, and the answer of `tree` and `paths-info` while it is written, is charged to the
replica's memory guard
([Q-HF-189](#q-hf-189--an-upstreams-document-is-counted-before-it-is-decoded-an-info-up-to-1000000-values)). The kit's
crafted-input corpus adds: a listing with `..` in a path, a duplicate path, an `oid` of the wrong length, a negative size, a `sha` that is
no commit, and a tree page whose `Link` points to another host (refused: pages are fetched only from the upstream's origin).

A model info lists every file of its commit and has no pages: above 16 MiB (100,000 files with paths of about 150 bytes) a remote of
another Quader refuses it. A remote of another Quader names the address that Quader gives its clients: the next page's address is on it.
A local commit is held to 100,000 files, not to the length of its tree: one whose pages together pass 64 MiB is served by the local and
refused by a remote in front of it.

### R-HF-017 · Test suites
Priority: **P2** · Covers: quader-only

Status: **Built**: the test upstream [test/hfstub](../../../test/hfstub) and the integration area
[huggingfaceremote](../../../test/integration/huggingfaceremote) (HF-3); the e2e set `huggingface` with the clients `hf` and llama.cpp
(HF-5): [huggingface_clients_test.go](../../../test/e2e/huggingface_clients_test.go),
[huggingface_downloads_test.go](../../../test/e2e/huggingface_downloads_test.go), the images of
[test/e2e/huggingfaceclients](../../../test/e2e/huggingfaceclients), the stub in the cluster from
[deploy/dev/hfstub.yaml](../../../deploy/dev/hfstub.yaml), the leg `e2e (huggingface)` and the nightly's `format-huggingface`
([e2e.md](../../developer/e2e.md#the-hugging-face-tests)).

Each behaviour once, at the cheapest tier that shows it ([Test plan](#test-plan)); payloads of bytes to kilobytes; "large" by a declared
size and a few streamed bytes. The test upstream `test/hfstub` is built on `test/stubkit` and generates its models in code: three tiny
models (a safetensors model of four files, a GGUF model, a gated model), a branch that moves, a tree of three pages, every Xet signal,
a redirect to a second host for LFS files, a model card with a front matter of the three facts (R-HF-018, R-HF-019),
`additional_chat_templates` absent, and the rate limit of `stubkit`. It answers as the Hub
answered on 2026-12-11 and is stricter where the Hub showed less
([Q-HF-33](#q-hf-33--the-test-upstream-generates-its-models-and-answers-as-the-hub-answered-on-2026-12-11)). The stub's GGUF is a header
without tensors, so `llama-cli -hf` ends after its download with exit status 1 and `failed to load model` for the file of its cache; the
e2e set asserts that end, the file and its digest.

### R-HF-018 · The model card is the README of its commit
Priority: **P2** · Covers: quader-only

Status: **Built** (HF-7): [card.go](../../../internal/formats/huggingface/card.go), the card in the probes of
[handlers.go](../../../internal/formats/huggingface/handlers.go), the README of [screens.go](../../../internal/formats/huggingface/screens.go)
read through the data port's `File`, the upstream's card in [catalogue_card.go](../../../internal/formats/huggingface/catalogue_card.go);
unit `TestR_HF_018_*`, `TestR_CUR_028_TheCardOfAModelTheRemoteDoesNotHoldIsReadAtItsCommit`, kit check 15 of `TestR_ARCH_010_R_HF_003_Conformance`
(no protocol answer of a content case holds the card's body for a caller who may not read the wiki, Q-HF-122); integration
`TestR_HF_018_AModelCardIsHeldWithItsCommit`; the web unit tests of `package-detail.spec.ts`, `package-version.spec.ts` and `upstream-docs.spec.ts`; the render
`package-version-huggingface-card`. The card's relative images: `ReadmeBase` of screens.go, `ReadmeOf` of
[service.go](../../../internal/packages/view/service.go), the images resolver of [render.go](../../../internal/packages/readme/render.go);
unit `TestR_HF_018_ALinkedImageIsTheResolversOrItsAlternativeText` (renderer), `TestR_HF_018_ACardsRelativeImageIsItsStoredFileOrItsAlternativeText`
(the README answer), integration `TestR_HF_018_AModelCardIsHeldWithItsCommit`.

A model's card is the file `README.md` of a commit: a YAML front matter of facts, then Markdown. By the owner's rule of 2026-11-25
(R-CUR-028: "Doku die mit zum Format gehört und regelmäßig vorhanden ist, soll auch bei uns umgesetzt werden") it is the model's README.

```mermaid
flowchart LR
  C[client: HEAD of a file or a model info] --> P[probe: README.md, optional, and the files]
  P --> S[(the commit's files)]
  S --> V[version page and model page: the body]
  U[upstream: README.md at the commit] --> T[tab Upstream: the body, not stored]
```

- **Held with the commit** ([Q-HF-47](#q-hf-47--the-model-card-is-fetched-with-the-commit)). Every probe of a commit (R-HF-012) downloads
  the card when the commit's listing names a `README.md` of at most 1 MiB. It is verified against the listing (R-HF-007) and stored as a
  file of the commit, so a client's `hf download` of it is served from the store. The card is optional to the download
  ([Q-HF-60](#q-hf-60--a-model-cards-failure-fails-no-background-download)): one the upstream fails to serve, or whose bytes do not match
  the listing, is not stored, and the download stores the other files and ends done. A card above 1 MiB is neither fetched ahead nor shown.
- **The README answer.** When a stored commit holds the card, the version's `hasReadme` is true and its README answer
  (`/api/v1/packages/{id}/versions/{commit}/readme`, R-API-029) is the card's body. The front matter is stripped: a line `---` first (after
  an optional byte order mark) up to the next line `---`, each line ending in spaces or a carriage return at most. A first `---` that is
  never closed is no front matter: the whole text is the body. The renderer and its sanitizer are R-UI-008's; the README is wiki content
  (R-AUTHZ-034, Q-HF-122), the file `README.md` through `resolve` an artifact. Every repository's copy of a commit is the same content:
  where the copy the page describes lacks the card (a remote that stored a file of it without downloads on probes), the page shows the
  card and its facts of another copy the reader may read ([api-and-ui.md Q-UI-2411](../api-and-ui.md#q-ui-2411--a-version-page-reads-the-readme-from-another-copy-of-the-same-content)).
- **Images.** An external image is a link ("N external images are shown as links", `ExternalImagesBlocked`) unless its origin is one of
  `ui.readme.external_image_origins`. A relative image (`![Accuracy](assets/chart.png)`, a file of the same commit) shows the commit's
  stored file through its content route (`/api/v1/projects/{p}/repositories/{r}/content/models/{id}/{commit}/assets/chart.png`, which the
  session authenticates) where the remote holds it and the reader may read it; otherwise its alternative text stands in its place and the
  page asks nobody for it, the Hub least of all. A path that leaves the commit (`../`) or starts at the root is never resolved. The format
  names the commit as the card's base (`ViewData.ReadmeBase`, [Q-ARCH-1261](../architecture.md#q-arch-1261--a-readme-names-the-base-its-relative-images-resolve-against));
  the README's tag changes with the stored files its images name.

```mermaid
flowchart LR
  I["![alt](assets/chart.png)"] --> Q{stored in the commit and readable?}
  Q -->|yes| S["img: the content route of the stored file"]
  Q -->|no| A["the alt text, no request"]
```
- **Model page.** It shows the card of the package's latest commit (`latestVersion`, the one `main` names, Q-HF-53), headed by its name
  as **Latest** names it ("Model card of main, v1.0", [Q-HF-56](#q-hf-56--a-models-page-reads-its-card-from-the-packages-latest-commit)):
  no hash names it.
- **A model the remote does not hold** (the tab **Upstream**, R-CUR-028): the card of the commit the lookup named, read through and not
  stored (`discover.Documented.Readme`). A commit is read as it is; a branch, a tag or no revision resolves by its model info, which the
  lookup read. One request beyond the lookup, `{org}/{name}/resolve/{commit}/README.md` with the remote's account, at most 1 MiB
  (`discover.MaxReadmeBytes`); a 404 or 410, or a card that is all front matter, shows none. A relative image of such a card is its
  alternative text, as a stored card's image the remote has not stored ([api-and-ui.md Q-UI-2067](../api-and-ui.md#q-ui-2067--a-model-card-the-remote-does-not-hold-shows-its-relative-images-as-their-alternative-text)).
- **The lookup of the tab Upstream** reads a model's page on the Hub, `huggingface-cli download` and `hf download` (`--revision` the
  version), `git clone` and `from_pretrained("…")` as the model they name, answers the model in the Hub's spelling of its ID, and answers a
  gated model whose terms the remote's account has not accepted by the head commit its info names, its refs answering `401`
  ([remote-curation.md Q-CUR-294](../remote-curation.md#q-cur-294--a-gated-model-is-shown-by-its-head-where-its-refs-are-refused)).
- **No card.** Where a commit's tab **Model card** or the tab Upstream shows no card, its sentence names the card: "This commit has no
  model card to show.", "This model has no model card to show." ([Q-HF-125](#q-hf-125--a-model-without-a-card-says-so-in-the-cards-words)).

Acceptance criteria:

- Unit: a front matter is stripped, a malformed one leaves the text, a card above 1 MiB is not probed, a stored commit's README is its
  card's body and a commit without a card has none (`TestR_HF_018_*`); the catalogue reads the card at the commit through a stub upstream
  and resolves a branch and the default branch first (`TestR_CUR_028_TheCardOfAModelTheRemoteDoesNotHoldIsReadAtItsCommit`), and its
  relative image is its alternative text (`TestR_CUR_028_AnUpstreamsReadmeIsSanitizedAsTheMarkupItIs`).
- Integration (`huggingfaceremote`): a client's download through a remote with `downloadOnProbe` stores the card with the commit; the
  README answer is the body without the front matter; a commit whose listing has no `README.md` has none and the upstream is not asked
  for one; a card whose bytes differ from the listing is not stored and the client's download is served as before.
- Renders: the model page and the version page with a card, both schemes, wide and narrow, English and German.

### R-HF-019 · The facts of the card on the plain path
Priority: **P2** · Covers: quader-only

Status: **Built** (HF-7): `readCardFacts` of [card.go](../../../internal/formats/huggingface/card.go) and `addCard` of
[screens.go](../../../internal/formats/huggingface/screens.go); unit `TestR_HF_019_TheFactsOfAFrontMatter`; integration
`TestR_HF_018_AModelCardIsHeldWithItsCommit`; the facts line of [package-version-view.html](../../../web/src/app/views/packages/package-version-view.html).

Of the front matter, the version page's facts line shows three facts beside the size; everything else of it stays out of the plain view
("simple by default, details on demand", R-UI-067), and no hash is shown.

| Front matter | The version's member | Shown as |
|---|---|---|
| `license` (a name or a list); `other` is replaced by `license_name` where the card names one | `licenses` | the licence, as every format's |
| `base_model` (a model ID or a list; an entry that is no model ID is left out) | `metadata.baseModels` | "Base model" / "Base models" |
| `pipeline_tag` (one value) | `metadata.task` | "Task" |

The front matter is untrusted (R-ARCH-028): it is decoded into a node tree and walked, never into values. A front matter above 512 KiB or
100,000 nodes ([Q-HF-3640](#q-hf-3640--a-front-matter-is-read-up-to-512-kib-and-100000-nodes)), with an anchor, an alias, an explicit tag or a merge key, or that is no mapping gives no facts; a value is a printable text
of at most 256 bytes, a list keeps its first 16. The facts are no wiki content: every reader of the version sees them.

Acceptance criteria: unit `TestR_HF_019_TheFactsOfAFrontMatter` (scalars and lists, `license_name`, a duplicate key, the refusals above);
the integration case of R-HF-018 reads the three facts of the stub's card; the web unit test of `package-version.spec.ts`.

### R-HF-020 · The class local: models, commits, branches and tags
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-005

Status: **Built** (FC-11): [local.go](../../../internal/formats/huggingface/local.go), the port's rows
[internal/formatdata/huggingface/local.go](../../../internal/formatdata/huggingface/local.go) over the tables `huggingface_commits`,
`huggingface_commit_files` and `huggingface_refs` (migration 00268, each on the commit's version row, so a trashed version hides its
commit, listing and names); unit `TestR_HF_020_LocalReadsAnswerFromTheCommitRows`, the kit with the class local, integration
`TestR_HF_020_TheReadRoutesAnswerFromLocalCommits` ([huggingfacelocal](../../../test/integration/huggingfacelocal)). The commit route
(R-HF-025, FC-12) hands the files of a commit to one ingest commit, the first file carrying the commit (`huggingface.LocalCommit`), whose
`OnCommit` raises the version, records the commit and its listing, moves the branch and decides the claim (R-AUTHZ-018); a file without a
commit is refused 409 ([Q-HF-87](#q-hf-87--a-file-of-a-local-repository-arrives-only-in-a-commit)). A commit that holds no file, the
first commit of `create_repo` among them, is a version without an item
([Q-HF-92](#q-hf-92--a-commit-that-holds-no-file-is-a-version-without-an-item)). The format declares
`NoCopy` (Q-STOR-741): a copy into a local repository answers 422 `copy_not_supported`, because a model's file exists only in a commit its
client made.

A local repository holds the models its clients upload and serves them on L1's read routes. How an upload travels, in one picture:

```mermaid
flowchart LR
  C["hf upload"] --> R["create_repo, preupload"]
  R -->|"hf_xet installed"| X["Xet: xorbs and shards<br/>into an upload of its own"]
  R -->|"HF_HUB_DISABLE_XET=1"| L["LFS batch: parts<br/>into an upload session"]
  R -->|"small text files"| N["inline in the commit"]
  X --> S["the file, whole, by SHA-256,<br/>held for the commit"]
  L --> S
  S --> K["commit: one transaction<br/>moves the branch"]
  N --> K
```

- **A model** is created by `create_repo` (R-HF-022) with a first commit on `main` that holds no file
  ([Q-HF-73](#q-hf-73--a-model-is-created-with-a-first-commit-on-main-that-holds-no-file-a-one-segment-name-lands-under-the-caller)), so
  its model info, its refs and a new branch work at once, as on the Hub. Its ID has two segments; the second does not end in `.git`,
  which the client refuses too [V-code], so `{org}/{name}.git/info/lfs/…` reads one way.
- **A commit** is a row and never changes: its ID, 40 hexadecimal characters drawn at random
  ([Q-HF-76](#q-hf-76--commit-ids-are-drawn-at-random-and-a-parent-commit-is-a-prefix-of-the-branchs-head)), the model, the parent,
  `summary`, `description`, the principal, the time, and its listing: per file the path, the size, the SHA-256, whether it is an LFS file
  (R-HF-023), and a regular file's git blob SHA-1, by the SHA-1 of R-HF-007 that detects a collision attack.
- **A file** of a commit is an item at `models/{org}/{name}/{commit}/{path}` (R-HF-002) of the commit's version. A file a commit keeps
  from its parent is linked again by its content address, and no byte is copied (R-STOR-005,
  [Q-HF-78](#q-hf-78--a-local-commits-files-are-items-of-the-commit)). The gross size counts it once per commit: 20 commits of a
  10 GB model that change only its card count 200 GB while 10 GB are stored, and a storage quota counts the gross size (R-STOR-029).
- **Branches and tags** are rows that name a commit (R-HF-026); `main` always exists. A branch or a tag resolves at each request: the
  rows are the truth, and no period of R-HF-004 applies. A commit resolves for good.
- **Reads** answer from the rows with L1's routes, headers and errors:

  | Route | The local answer |
  |---|---|
  | model info | `id`, `modelId`, `author` (the first segment), `sha`, `lastModified`, `createdAt`, `private`: a client without a token is refused, by the repository it addressed on the endpoint it came on (`Host.ReadableAnonymously`); `true` also for a public repository on an endpoint that refuses a request without a credential, and through a public virtual repository over a member that is not public (R-AUTHZ-009 rule 6), `disabled: false`, `gated: false`, `downloads: 0`, `likes: 0`, `tags: []`, `siblings` (`rfilename` each); the client's `ModelInfo` requires `id` alone [V-code] |
  | tree, paths-info | L1's shape (R-HF-005), the files alone: a folder is derived where a non-recursive tree names it, and a recursive tree lists no folder entry, which needs a git tree's id ([Q-HF-94](#q-hf-94--a-local-recursive-tree-lists-no-folder-entry)). An LFS file's `oid` is the git blob SHA-1 of its pointer (`version https://git-lfs.github.com/spec/v1`, `oid sha256:<hex>`, `size <n>`, one per line), its `lfs` the SHA-256, the size and the pointer's size, as the Hub names them |
  | refs | `branches` and `tags` (`name`, `ref` as `refs/heads/…` or `refs/tags/…`, `targetCommit`), `converts: []`, and `pullRequests: []` with `include_prs=1` |
  | `HEAD`, `GET` of `resolve` | R-HF-006's headers from the listing; the stored item |

- **The latest commit** is the one `main` names (Q-HF-53).

Acceptance criteria:

- Unit (`internal/formats/huggingface`, milliseconds): the model info, `private` false once the repository is public; a tree of an LFS
  and a regular file whose pointer `oid` equals the vector `git hash-object` gives; refs with a tag. Through a public virtual repository
  the model info of a public local member is `private` while a remote member is private, and not once every member is public
  (`TestR_HF_020_AModelInfoIsPrivateWhereACallerWithoutATokenIsRefused`).
- Kit (`formattest.Run` with the class local, about 2 s): the checks of R-ARCH-010 over a model seeded through the data port.
- Integration (area `huggingfacelocal`, new, about 2 s): the read routes over commits seeded through the data port, `resolve` by branch,
  tag and commit. A public repository's model info is not `private` on the default endpoint, with a token and without; on a further
  endpoint that refuses a request without a credential it answers 401 without a token and `private` with one. In `huggingfacevirtual`,
  the model info of the public local member read through the public virtual repository, whose remote member is private, answers 401
  without a token and `private` with one, read of the member itself not `private`.

### R-HF-021 · The routes of the classes local and virtual
Priority: **P2** · Covers: PKG-HF-005, PKG-HF-018

Status: **Built** (FC-11, FC-12, FC-13, FC-15): [routes_l3.go](../../../internal/formats/huggingface/routes_l3.go) declares every row;
each write declares the class local, to which `Routes` adds the class virtual (R-HF-035), `create_pr` 400 on every one. FC-12 built the
rows of R-HF-022 to R-HF-026, FC-13 the LFS rows of R-HF-027 and R-HF-028, FC-15 the Xet write rows of R-HF-029 and R-HF-030; the Xet
token and the Xet reads answer since FC-17 (R-HF-029, R-HF-034); the pages redirect since FC-19
([Q-HF-115](#q-hf-115--a-models-and-a-commits-url-answer-302-to-its-page-and-read-nothing)); unit
`TestR_HF_021_WriteRoutesServeTheClassesLocalAndVirtual` and the kit's route checks, whose check 9 drives every built write. The class
virtual's half of each row is R-HF-035's (FC-18).

| Request (below `<repo URL>`) | Classes | Action | Requirement, package |
|---|---|---|---|
| the reads of R-HF-003 | all | read | R-HF-020, R-HF-035 |
| `POST api/repos/create`, `DELETE api/repos/delete` | local, virtual | `deploy`, `delete` | R-HF-022, FC-12 |
| `POST api/validate-yaml` | local, virtual | read, a write's kind (Q-HF-88) | R-HF-025, FC-12 |
| `POST api/models/{org}/{name}/preupload/{rev}` | local, virtual | `deploy` | R-HF-024, FC-12 |
| `POST api/models/{org}/{name}/commit/{rev}` | local, virtual | `deploy` | R-HF-025, FC-12 |
| `POST`, `DELETE api/models/{org}/{name}/branch/{branch}`; `POST …/tag/{rev}`, `DELETE …/tag/{tag}` | local, virtual | `deploy`, `delete` | R-HF-026, FC-12 |
| `POST {org}/{name}.git/info/lfs/objects/batch` | local, virtual | `deploy` | R-HF-027, FC-13 |
| `PUT`, `POST {org}/{name}.git/info/lfs/objects/{oid}/{size}[/{part}]`, `POST …/{size}/verify` | local, virtual | `deploy`, by an upload grant | R-HF-028, FC-13 |
| `GET api/models/{org}/{name}/xet-write-token/{rev}` | local, virtual | `deploy` | R-HF-029, FC-15 |
| `GET`, `POST api/xet/write/{org}/{name}/{session}/…` | local, virtual | `deploy`, by a Xet token | R-HF-030, FC-15 |
| `GET api/models/{org}/{name}/xet-read-token/{rev}` | all | read | R-HF-029, FC-17 |
| `GET api/xet/read/{id}/{commit}/v1/reconstructions/{sha256}`, `GET …/v2/reconstructions/{id}`; `GET api/xet/read/{id}/{commit}/xorbs/{sha256}/{n}` | all | read, by a Xet token; by a grant | R-HF-034, FC-17 (Q-HF-98, Q-HF-100) |
| `GET {org}/{name}`, `GET {org}/{name}/commit/{commit}` | all | read | a redirect to the model's or the commit's page, R-HF-037, FC-19 |

- A write route on a remote answers 405 `method_not_allowed`: a remote is read-only (Q-HF-19 revised). On a virtual without a deployment
  target it answers 405 `no_deploy_target` (R-REPO-021).
- `create_pr=1` on any write answers 400: pull requests are not offered
  ([Q-HF-81](#q-hf-81--what-l3-does-not-offer-pull-requests-git-copies-from-another-repository-the-cards-check)).
- `spaces/…`, `api/models/{org}/{name}/lfs-files/duplicate`, `…/commits/…`, `…/settings`, git's smart HTTP below `{org}/{name}.git/`
  and every other path answer 404 `EntryNotFound`; `datasets/…` and `api/datasets/…` are a dataset's twins of every row above
  (R-HF-042).
- The routes a client calls without its credential take an upload grant (the LFS objects) or a grant minted for a Xet token's request
  (the xorb links); the CAS routes take a Xet token
  ([ADR-486](../../decisions.md#adr-486--the-urls-a-hugging-face-client-calls-without-its-credential-take-an-upload-grant-or-a-xet-token)).
  Every route reads the Hub spelling of a Quader token (Q-HF-49).

Acceptance criteria: the kit's route checks with examples per row; unit: a write route on a remote answers 405, `create_pr=1` 400.

### R-HF-022 · `create_repo` and `delete_repo`
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-12): [repos.go](../../../internal/formats/huggingface/repos.go); unit `TestR_HF_022_CreateRepoAndDeleteRepo`,
integration `TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes` ([huggingfacelocal](../../../test/integration/huggingfacelocal)). Two
creates of one ID meet at the package row's lock, where the second finds the first's version and answers the 409. A create is audited by
its write decision, its claim and `package.published`; a delete by the removal of each file. The shadowing check of the first create
(FC-18): `shadowCheck` in [repos.go](../../../internal/formats/huggingface/repos.go), the event in
[audit.go](../../../internal/formatdata/huggingface/audit.go); unit `TestR_HF_022_TheFirstCreateOfAModelIsCheckedForShadowing`,
integration `TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers`
([huggingfacevirtual](../../../test/integration/huggingfacevirtual)). Every commit writes `package.published` with its files
([Q-HF-117](#q-hf-117--every-commit-is-recorded-as-the-publish-of-a-version)), the create's with its claim and, on an undetermined check
a `manage` holder passed, `shadowCheck: undetermined` (FC-19, FC-46: `RecordPublished` in
[audit.go](../../../internal/formatdata/huggingface/audit.go), called by `recordLocalCommit` of
[local.go](../../../internal/formats/huggingface/local.go)); unit `TestR_HF_022_R_REPO_048_EachCommitIsRecordedAsAPublishTheCreateWithItsGuards`,
`TestR_HF_025_CommitWritesOnTheBranchHead`. H-3641 is closed.

`POST api/repos/create` with `{"name", "organization", "type", "visibility"}`, all but `name` optional:

- **The ID** is `{organization}/{name}`, and without `organization` `{username}/{name}`: the client refuses a one-segment URL in the
  answer [V-code], so a one-segment name lands under the caller as on the Hub (Q-HF-73). A username or an ID outside R-HF-002's grammar
  answers 400 that names the form `<org>/<name>`. `"type": "dataset"` creates a dataset (R-HF-045); any other `type` than `model` or
  `dataset` answers 400: Spaces and kernels are not offered.
- **A new model** gets its first commit (R-HF-020) and the answer 200 `{"url": "<repo URL>/{org}/{name}"}`, with the address the client
  used (a virtual's through a virtual).
- **An existing model** answers 409 `{"error": "…", "url": "<repo URL>/{org}/{name}"}`; the client with `exist_ok` passes [V-code]. Two
  creates of one ID at once: one creates, the other answers that 409. Quader never answers the Hub's "another conflicting operation",
  which the client sends again without end [V-code].
- **`visibility`** ([Q-HF-74](#q-hf-74--a-private-model-asked-of-a-repository-others-read-is-refused)): who reads a model is the
  repository's members and visibility. `"private"` asked of a repository whose visibility is `internal` or `public` answers 400 saying who
  reads its models; every other value, and any value for an existing model, is ignored, as are `resourceGroupId`, `region` and every
  other member.
- **The first create of an ID** in a local repository is the first publish of a name (R-REPO-048): the format supports claims, its
  package name is the model ID and its document the model info `api/models/{org}/{name}`. Where a remote member of a virtual repository
  that holds the local one serves the ID, a `deploy` holder gets 403 `shadows_remote_package` and a `manage` holder creates it, audited.
  The probe reads the Hub's 401 for an unknown model as not served (R-HF-010's `ReadRefusal`, read by the engine's probe [V]
  [probe.go](../../../internal/proxy/probe.go)), so an anonymous remote decides it. The client with `exist_ok` answers a 403 by reading
  the model info and gives up only when that fails too [V-code] `hf_api.py` `create_repo`.

`DELETE api/repos/delete` with `{"name", "organization", "type"}` removes the model (R-HF-036) and answers 200; an unknown model answers
404 `RepoNotFound`, which the client with `missing_ok` passes [V-code].

A create needs `deploy` on the model's path, a delete `delete`, both the model's ownership (R-AUTHZ-018); a model the
caller may not read answers 404 `RepoNotFound` (R-AUTHZ-016).
Both are audited as a publish and a removal are.

Acceptance criteria: unit: the ID's placement, the 409's body, the refusal of `private`; integration (`huggingfacelocal`, within FC-12's
3 s): `create_repo` with `exist_ok` twice, `delete_repo` and then `RepoNotFound`.

### R-HF-023 · How a file is named in a commit: regular or LFS
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-12): `uploadMode` in [preupload.go](../../../internal/formats/huggingface/preupload.go); unit
`TestR_HF_023_UploadModeOfAFile`. A regular file above 10,000,000 bytes in a commit answers 400 (R-HF-038).

A file travels one of two ways, and the listing names it so (R-HF-005): **regular**, its content inline in the commit and its ETag the git
blob SHA-1; **LFS**, uploaded before the commit by the LFS batch or Xet and its ETag the SHA-256. Quader decides it in the preupload's
answer ([Q-HF-72](#q-hf-72--preupload-sends-a-file-by-lfs-above-10-mb-or-when-its-sample-holds-a-nul-byte)):

| The file | Way |
|---|---|
| more than 10,000,000 bytes | LFS |
| a NUL byte in its sample (the first 512 bytes) | LFS |
| empty, or any other | regular |

| Example (# example) | Way |
|---|---|
| `config.json`, 2 KB of text | regular |
| `tokenizer.json`, 9 MB of text | regular |
| `tokenizer.model`, 500 KB, binary | LFS |
| `model.safetensors`, 2 GB | LFS |

Acceptance criteria: unit: the table, a sample with its only NUL at byte 511, a file of exactly 10,000,000 bytes.

### R-HF-024 · Preupload
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-12): [preupload.go](../../../internal/formats/huggingface/preupload.go); unit
`TestR_HF_024_PreuploadAnswersModesAndTheHeadsOIDs`, `TestR_HF_025_ACommitIsDecidedOnEveryFileItChanges`, the integration case of R-HF-025.

`POST api/models/{org}/{name}/preupload/{rev}` with `{"files": [{"path", "sample", "size"}], "gitIgnore", "gitAttributes"}` answers
`{"files": [{"path", "uploadMode", "shouldIgnore", "oid"}]}`, every requested path in its order:

- `uploadMode`: `lfs` or `regular` by R-HF-023.
- `shouldIgnore`: `false` for every file. Quader keeps no ignore rules and reads neither `gitIgnore` nor `gitAttributes`.
- `oid`: for a path the head of `{rev}` holds, its SHA-256 (an LFS file) or its git blob SHA-1 (a regular file), so the client leaves an
  unchanged file out [V-code]. Only for a caller who may read the model; never for another model's path.
- The model must exist (404 `RepoNotFound`) and `{rev}` must be one of its branches (404 `RevisionNotFound`).
- The caller needs `deploy` on the model and on every path asked about, else 403: a path the commit would refuse is refused before a byte
  is uploaded ([Q-HF-732](#q-hf-732--a-commit-is-decided-on-every-file-it-changes-and-its-listing-is-not-filtered)).

Acceptance criteria: unit: the answer's order, the `oid` of a changed and of an unchanged file, no `oid` for a caller without read, 403
for a path the caller may not deploy to; the
integration case of R-HF-025 runs through it.

### R-HF-025 · The commit
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-12, FC-13 the `lfsFile` from an upload): [commit.go](../../../internal/formats/huggingface/commit.go);
unit `TestR_HF_025_CommitReaderHoldsTheBodyToItsForm`, `TestR_HF_025_CommitWritesOnTheBranchHead`, `TestR_HF_025_AMovedHeadAnswers412`,
`TestR_HF_028_ObjectsTravelIntoUploadSessions`, `TestR_HF_025_ACommitSpoolsEachFileOnce`,
`TestR_HF_025_TheFoldersACommitDeletesWalkABoundedNumberOfFiles`, `TestR_HF_025_ACommitIsDecidedOnEveryFileItChanges`, `FuzzR_HF_038_CommitReader`, the kit's check 9;
integration
`TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes`, its LFS file seeded through the item store, and
`TestR_HF_028_ObjectsAreUploadedByLFSAndCommitted`. An `lfsFile` takes first the caller's own upload of its SHA-256 for the model, assembled
([Q-HF-102](#q-hf-102--an-lfs-objects-session-is-found-by-the-caller-the-model-and-the-sha-256)), which the commit links and so ends; else
a file a live commit of the model stores and the caller may read (Q-HF-65): to anyone else the answer is the 400 of an unknown file. A file kept from the parent and an LFS file the model stores reach the commit by their digests, no
byte copied ([ADR-532](../../decisions.md#adr-532--a-format-commits-a-file-its-repository-stores-by-the-files-digests-without-its-bytes)).
The body is read line by line as it arrives, held to the upload limit as its bytes arrive, and each regular file is spooled once
([Q-HF-127](#q-hf-127--a-commits-body-is-read-as-it-arrives-and-each-regular-file-is-spooled-once)); a commit without `parentCommit` whose
branch moves meanwhile is built again on the new head ([Q-HF-95](#q-hf-95--a-commit-without-parentcommit-is-built-again-on-a-moved-head-three-times-at-most)).

`POST api/models/{org}/{name}/commit/{rev}`, `Content-Type: application/x-ndjson`, one JSON object `{"key", "value"}` per line:

| `key` | `value` | What Quader does |
|---|---|---|
| `header`, the first line and once | `summary` (required), `description`, `parentCommit` | kept with the commit |
| `file` | `path`, `content` (base64), `encoding: "base64"` | a regular file, stored with its SHA-256 and git blob SHA-1; content made for a SHA-1 collision answers 400 naming the path (Q-HF-25990) |
| `lfsFile` | `path`, `algo: "sha256"`, `oid`, `size` (absent for a copy within the repository) | the file whose SHA-256 is `oid`: an upload this caller holds for this model (R-HF-028, R-HF-031), or a file the model already stores; anything else answers 400 naming the path ([Q-HF-75](#q-hf-75--a-commit-takes-an-lfs-file-the-caller-uploaded-for-the-model-or-the-model-already-holds)) |
| `deletedFile` | `path` | the path leaves the listing; 404 `EntryNotFound` when the parent lacks it |
| `deletedFolder` | `path`, a trailing `/` allowed | every path below it leaves; 404 when none does |

- **The listing** is the parent's (the head of `{rev}`), less the deletions, plus the files; for one path a later line wins. A path
  follows R-HF-002's rule of a name a write stores and has no segment `.git`. Each `deletedFolder` walks the listing as it stands; the
  walks of one commit are bounded together ([Q-HF-731](#q-hf-731--the-folder-deletions-of-a-commit-walk-at-most-100000000-files)), and
  the operations end with the request.
- **Permission.** The caller needs `deploy` on the model and on the stored path of every file the commit adds, replaces or deletes, each
  path below a deleted folder too; the first one not held answers 403 and nothing is stored. A file kept from the parent is not asked
  ([Q-HF-732](#q-hf-732--a-commit-is-decided-on-every-file-it-changes-and-its-listing-is-not-filtered)).
- **Summary and description** hold no control character other than tab, line feed and carriage return (R-HF-038).
- **`parentCommit`** (Q-HF-76): 5 to 40 hexadecimal characters, as the client allows [V-code], compared without case as a prefix of the
  head of `{rev}`; another head answers 412 naming it. Without it the commit goes on the head its transaction finds, so two commits on one
  branch never lose one.
- **One transaction** writes the commit, links its items (an upload's session ends there: R-STOR-011 finalize steps 3 and 4) and moves
  `{rev}`. A refusal leaves no commit; a regular file stored before it is an unreferenced blob for the collection.
- **The answer** is 200 `{"commitUrl": "<repo URL>/{org}/{name}/commit/{commit}", "commitOid": "{commit}"}`. The client cuts
  `commitUrl` at `/commit/` and parses the rest below its endpoint [V-code], so the URL keeps the address the client used.
- `{rev}` must be a branch: a tag or a commit answers 400, an unknown branch 404 `RevisionNotFound`, an unknown model 404 `RepoNotFound`.
  `hot_reload` is ignored.
- **The card's check.** A commit with `README.md` is preceded by `POST api/validate-yaml` `{"content", "repoType"}` [V-code], which
  answers 200 `{"errors": [], "warnings": []}`: Quader checks no card (Q-HF-81) and reads its facts bounded where it shows them
  (R-HF-019). The client reads that answer as JSON before its status, so every answer of the route is JSON in the format's shape.
- A commit's files are scanned as every uploaded artifact (R-MAL-001, the model check of R-MAL-044) and its version is published as
  every format's: audited, with its change events.

Acceptance criteria:

- Unit: the reader over every kind of line; a second `header`, an unknown key, a line above its bound, a `file` above 10,000,000 bytes;
  a stale and a five-character `parentCommit`; a file the caller may not deploy to added, replaced, deleted, deleted with its folder and
  sent by LFS (403 each), and kept while another changes (200); a commit of 200 one-byte files stages 200 bytes; a body past the upload limit answers 413,
  counted as it arrives or refused by its `Content-Length`.
- Integration (`huggingfacelocal`, about 3 s with R-HF-022 and R-HF-026, files of a few KiB): `create_repo`, preupload, a commit of a
  regular file, an LFS file of R-HF-028 and a `README.md` after its check; a stale `parentCommit` refused; the second commit's listing
  keeps the first's unchanged file without a new blob.

### R-HF-026 · Branches and tags
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-12, FC-20 the e2e case): [refs_write.go](../../../internal/formats/huggingface/refs_write.go); unit
`TestR_HF_026_BranchesAndTagsAreCreatedAndDeleted`, `TestR_HF_026_ATagsNameAndMessageAreHeldToTheirRules`,
`TestR_HF_026_AModelTakesNoNamePastItsBound`, integration `TestR_HF_026_AModelsNamesAreCountedWhileTheirCommitIsLive` and the case of
R-HF-025, e2e
`TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual`. A name's write is audited by its write decision. A name with
`/` travels as one encoded segment (`feature%2Fx`, as `hf` quotes it [V-code] `hf_api.py` `create_branch`, `create_commit`) and is read
back by it (FC-46): integration `TestR_HF_026_ABranchWithASlashIsWrittenAndReadByItsEncodedName`.

| Request | Answer |
|---|---|
| `POST api/models/{org}/{name}/branch/{branch}` `{"startingPoint"}` | 200 `{}`: the branch at the commit `startingPoint` resolves to (a branch, a tag or a commit of the model; without it `main`'s head); 409 when the name is taken, which the client with `exist_ok` passes [V-code]; an unknown starting point 404 `RevisionNotFound` |
| `DELETE …/branch/{branch}` | 200; `main` answers 409: the client's documentation says `main` cannot be deleted [V-code], the status is Quader's |
| `POST …/tag/{rev}` `{"tag", "message"}` | 200 `{}`: the tag, with its message, at the commit `{rev}` resolves to; 409 when taken |
| `DELETE …/tag/{tag}` | 200 |

- **Names** ([Q-HF-77](#q-hf-77--branch-and-tag-names-read-one-way-main-stays-a-tag-does-not-move)): R-HF-002's revision grammar, not
  40 hexadecimal characters (that is a commit) and not starting with `refs/`; a branch and a tag never share a name (409). A tag's name
  comes in the body and keeps the rules of a branch's in the URL
  ([Q-HF-184](#q-hf-184--a-name-that-comes-in-a-body-keeps-the-rules-of-a-name-in-a-url-an-upstreams-listing-does-not-have-to)).
  A `/` in a name is sent encoded in its segment and answered as `refs/heads/feature/x` in the refs.
- **Number** ([Q-HF-185](#q-hf-185--a-new-name-past-10000-branches-and-tags-is-refused-and-so-is-a-restore)): a model holds
  at most 10,000 branches and tags, those a deleted model left in the trash not among them. A new name past that answers 422
  `huggingface_too_many_refs` with the bound; a taken name still answers 409.
- A tag never moves: it is deleted and created again.
- A create needs `deploy`, a delete `delete` on the model's path. A deleted name is no trash entry: it holds no content (R-HF-036).

Acceptance criteria: unit: the names; integration (within R-HF-025's 3 s): a branch from a tag, a tag on it, `main` kept; a branch
`feature/x` written and read by its encoded name; e2e (R-HF-039): `hf upload --revision dev` creates `dev`.

### R-HF-027 · The LFS batch
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-13): `lfsBatch` of [lfs.go](../../../internal/formats/huggingface/lfs.go), the 413 of an object asked ahead of any
session through `UploadSessions.PartSize` (R-STOR-117), the URLs' grants through `Host.UploadGrants`; unit
`TestR_HF_027_TheBatchAnswersEachObject`; integration `TestR_HF_028_ObjectsAreUploadedByLFSAndCommitted`. One lookup of each kind per
batch (FC-44): `UploadSessions.FindMany` (`UploadFindDeclaredMany`) and `HuggingFaceLocalFilesBySHA256`, which joins each file's live item;
integration `TestR_HF_027_ABatchLooksItsObjectsUpOnce`. The bound of a batch's parts and the answer written object by object (SRF-LFS-1):
`batch.plan` and `batch.write`; unit `TestR_HF_027_ABatchIsBoundedInItsPartsAndWrittenByObject`.

`POST {org}/{name}.git/info/lfs/objects/batch` (`application/vnd.git-lfs+json`) with `{"operation", "transfers", "objects": [{"oid",
"size"}], "hash_algo", "ref"}` answers in that media type `{"transfer", "objects", "hash_algo": "sha256"}`:

- `operation` other than `upload` answers 422. `hash_algo` may be `sha256` (huggingface_hub) or `sha_256` (huggingface.js) [V-code]; any
  other answers 422. `ref` is not read.
- Per object, in its order:

  | The object | Its entry |
  |---|---|
  | a file this model stores, to a caller who may read the model, or an upload this caller holds for it, of this size | `{"oid", "size"}` without `actions`: the client skips it [V-code] |
  | at most `storage.uploads.part_size` | `actions.upload.href`: the object's URL (R-HF-028); `actions.verify` |
  | larger | `actions.upload.header`: `chunk_size` = `storage.uploads.part_size` and the keys `00001` to the last part, ⌈size / chunk_size⌉, each the part's URL; `href` the completion's URL; `actions.verify` |
  | above the session's bound (R-STOR-117) | `error: {"code": 413, "message"}` naming the key that raises it |
  | an object this batch named before with the same `size`, which got its actions there | `{"oid", "size"}` without `actions`: the first mention carries the upload |
  | past the 100,000 parts one batch gets addresses for, all its objects together, an object of one part counted as one; a smaller object after it may still fit | `error: {"code": 413, "message"}`: fewer files in one commit, or a larger `storage.uploads.part_size` ([Q-HF-187](#q-hf-187--a-batch-gets-the-addresses-of-100000-parts-and-is-written-object-by-object)) |
  | an `oid` that is no 64 lower-case hexadecimal characters, a negative `size` | `error: {"code": 422, "message"}` |

- **Nothing stored elsewhere is ever "already stored"**
  ([Q-HF-65](#q-hf-65--no-route-tells-a-caller-what-is-stored-outside-its-own-model-and-upload)): only the model's own files and the
  caller's own uploads skip.
- `transfer` is `multipart` when an entry is, else `basic`; never `xet`, so huggingface.js uploads by LFS
  ([Q-HF-63](#q-hf-63--both-write-paths-and-huggingfacejs-stays-on-lfs)). Each action carries `expires_in`, its grant's remaining life.
- Every object is decided before the first byte. The answer is then written object by object, each signed in its turn, with the work
  memory of the batch's largest object charged first: a replica without room answers 503 `server_busy`. A failure after the first object
  cuts the connection, so no half answer reads as a whole one.

Acceptance criteria: unit: each row of the table, both spellings of `hash_algo`; the integration case is R-HF-028's.

A batch costs a constant number of statements, whatever its number of objects: the caller's sessions of the batch's SHA-256s, then the
model's files of those no assembled session holds, each with its live item, one statement each.

```mermaid
flowchart LR
  B[batch of n objects] --> S["UploadFindDeclaredMany<br/>sessions by SHA-256"] --> F["HuggingFaceLocalFilesBySHA256<br/>files and their live items"] --> P["PathsAllowed<br/>cached grants"] --> D["plan<br/>at most 100,000 parts"] --> A["n entries<br/>signed and written one by one"]
```

Measured once on a batch of 1,000 objects, three rounds each, before and after (the integration stack, 2026-12-14, Apple M1 Ultra with 20
cores, a shared machine at a load average of 39 to 48; the statements counted per request by the replica's tracer, the time at the client):

| The batch | Before: statements | Before: time | After: statements | After: time |
|---|---|---|---|---|
| 1,000 objects not stored | 2,002: `UploadFindDeclared` and `HuggingFaceLocalFileBySHA256` per object, `HuggingFaceLocalModelExists` and `QuotaAdmission` once | 12.2 s, 14.3 s, 15.0 s | 4: `UploadFindDeclaredMany`, `HuggingFaceLocalFilesBySHA256`, the model's check and `QuotaAdmission` | 0.17 s, 0.19 s, 0.26 s |
| 1,000 files of the model | 3,001: those two and `GetLiveItem` per object, the model's check once | 21.2 s, 21.9 s, 12.8 s | 3: the two lookups and the model's check | 0.30 s, 0.31 s, 0.69 s |

The counts leave out the token's and the system state's cache refreshes that fell into a round (3 statements each). The read check of each
file costs no statement (its grants are cached). The lookup reads the model's commits by their unique index and each commit's listing by its primary key, so its read is the model's
file rows, never a table's; an index on `sha256` stays out, measured with the plans beside the statement in
[huggingface_local.sql](../../../internal/meta/postgres/queries/huggingface_local.sql).

### R-HF-028 · LFS transfers into an upload session
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-13): `lfsObject`, `lfsComplete` and `lfsVerify` of [lfs.go](../../../internal/formats/huggingface/lfs.go) over the
session held for a later commit ([held.go](../../../internal/uploads/held.go),
[ADR-537](../../decisions.md#adr-537--an-upload-session-declares-its-blobs-sha-256-at-its-start-and-waits-assembled-for-the-commit-of-another-request)),
the upload grant's signer (`NewUploadSigner` of [downloadgrant](../../../internal/auth/downloadgrant/grant.go)), its verifier in the
authentication stage (`byGrant` of [grant.go](../../../internal/auth/grant.go)) and `Route.UploadGrant`; unit
`TestR_HF_028_ObjectsTravelIntoUploadSessions`, `TestR_HF_028_ExactReaderHoldsABodyToItsPart`,
`TestR_HF_028_AnUploadGrantIsBoundToItsPartAndItsOwnKeys`, `TestR_HF_028_TheStageTakesAnUploadGrantOnlyOnAnUploadRoute`,
`TestR_HF_028_TheDispatcherNamesTheRoutesThatTakeAnUploadGrant`, `TestR_HF_028_RegisterTakesTheUploadGrantOnlyOnAWrite`; integration
`TestR_HF_028_ObjectsAreUploadedByLFSAndCommitted`.

The URLs of R-HF-027 lie below `{org}/{name}.git/info/lfs/objects/{oid}/{size}`. The client sends no credential to them [V-code], so each
carries an upload grant: R-EP-021's form, bound to the batch request's token, the URL's path and host, alive for the rest of
`storage.uploads.session_max_age`, at most 24 h and never past the token's expiry
([Q-HF-70](#q-hf-70--the-urls-of-an-lfs-upload-carry-a-grant-of-the-batch-requests-token), ADR-486).

| Request | What Quader does |
|---|---|
| `PUT …/{oid}/{size}`, basic | the body is the object, staged as a session of one part |
| `PUT …/{oid}/{size}/{n}`, part n | appended to the session at (n − 1) · `chunk_size`; answers `ETag: "<oid>-<n>"`, which names the part ([Q-HF-103](#q-hf-103--an-lfs-parts-etag-names-the-part-not-its-bytes)) |
| `POST …/{oid}/{size}` `{"oid", "parts"}`, the completion | the parts must be 1 to n with the ETags answered; finalize steps 1 and 2 of R-STOR-011 bring the session to `assembled`; a SHA-256 or size that is not the object's answers 400 and aborts it |
| `POST …/{oid}/{size}/verify` `{"oid", "size"}`, with the client's token | 200 when the caller's upload of the object is assembled or the model stores it; 404 otherwise |

- **The session** (R-STOR-011) starts with the first request that carries bytes, so a batch of 256 objects opens none ahead; it declares
  `size` (R-STOR-117: above the bound 413 before a byte is read) and binds the caller, the repository, the model and the oid, by which every
  later request and the commit find it
  ([Q-HF-102](#q-hf-102--an-lfs-objects-session-is-found-by-the-caller-the-model-and-the-sha-256)). Each request is decided as the grant's
  token's own, `deploy` on the model's path, every time. A body of another length than its part, and bytes that are not the object, answer
  400 and end the session; of a part the session received in part (a cut request) the retry writes only the rest.
- **Parts in order** ([Q-HF-71](#q-hf-71--an-lfs-part-that-arrives-early-waits-for-its-turn)): a session takes bytes in order. A part that
  arrives before its predecessor is complete waits, its body unread, until its turn, at most 5 minutes, then 409; a part already received
  answers its ETag without reading the body (a retry). huggingface_hub sends parts one by one, huggingface.js five at once [V-code].
  *Measured on 2027-01-02* with `@huggingface/hub` 2.19.1 (`uploadFile`, Node.js 26.14.0) against a local repository at the smallest
  `storage.uploads.part_size`, 5 MiB: one file of 28,311,675 bytes in six parts, five `PUT`s in flight at once over one HTTP/2
  connection; the commit followed, and the file read back had an equal SHA-256. With 2.18.1 three parts passed the same way on
  2026-12-16.
- **Held for the commit:** an assembled session waits for the commit that names its oid (R-HF-025). One no commit takes expires as any
  session (`session_ttl`, `session_max_age`); until then its bytes count toward the caller's `storage.uploads.max_staged_bytes`.

```mermaid
sequenceDiagram
  participant C as hf with HF_HUB_DISABLE_XET=1
  participant Q as Quader at the repo URL
  participant S as object store
  C->>Q: POST api/models/acme/m/preupload/main
  Q-->>C: model.safetensors lfs
  C->>Q: POST acme/m.git/info/lfs/objects/batch
  Q-->>C: chunk_size, part URLs 00001 to 00003 with grants, verify
  loop each part, no credential
    C->>Q: PUT objects/oid/size/n
    Q->>S: UploadPart into the session
    Q-->>C: 200 with ETag
  end
  C->>Q: POST objects/oid/size with the parts
  Q->>S: last part, complete, SHA-256 checked
  Q-->>C: 200, the upload assembled
  C->>Q: POST objects/oid/size/verify with HF_TOKEN
  Q-->>C: 200
  C->>Q: POST api/models/acme/m/commit/main with an lfsFile line
  Q->>S: copy to the content address, item linked
  Q-->>C: commitUrl and commitOid
```

Acceptance criteria:

- Unit (milliseconds): a grant on another path, another part or expired; a part that arrives early and waits; the retry of a received part;
  a completion that lacks a part; an oid the bytes do not match.
- Integration (`huggingfacelocal`, about 2 s): a basic object of 2 KiB, and an object of 5 MiB and 1 KiB in two parts of S3's least part
  size (5 MiB) sent second part first, each then committed.

### R-HF-029 · The Xet tokens
Priority: **P2** · Covers: PKG-HF-015

Status: **Built** (FC-17 the read token, FC-15 the write token): [xet_read.go](../../../internal/formats/huggingface/xet_read.go)
`xetReadToken`, [xet_token.go](../../../internal/formats/huggingface/xet_token.go) `xetWriteToken` and the answer both share, the kind Xet
of [registrytoken/xet.go](../../../internal/auth/registrytoken/xet.go), the issuer of [app/wire_xet.go](../../../internal/app/wire_xet.go),
the dispatcher's `xetCeiling` ([ADR-535](../../decisions.md#adr-535--the-format-contract-carries-the-xet-token-and-a-ranged-read-of-a-stored-item));
unit `TestR_HF_029_TheXetReadTokenAnswersBothForms`, `TestR_HF_029_TheXetWriteTokenAnswersInBothForms`,
`TestR_HF_029_AXetTokenIsARegistryTokenOfItsOwnKind`, `TestR_HF_029_AXetTokenOutsideItsRuleIsRefused`,
`TestR_HF_029_AXetTokenIsAcceptedOnAXetRouteAlone`, `TestR_HF_009_TheHubSpellingIsAQuaderTokenOnlyOnARouteThatDeclaresIt`,
`TestR_HF_029_AXetTokenIsIssuedForThePresentedQuaderToken`, `TestR_HF_029_TheXetRoutesTakeTheXetToken`,
`TestR_HF_029_RegisterTakesTheXetTokenOnAGetOrPostAlone`.

| Request | Who | The token's grant, `casUrl` |
|---|---|---|
| `GET api/models/{org}/{name}/xet-write-token/{rev}` | `deploy` on the model; `{rev}` a branch of an existing model; an anonymous caller gets 401 | `push` on the model; `<repo URL>/api/xet/write/{org}/{name}/{session}`, a new session ID of a random nonce and a tag of the caller and the model ([Q-HF-109](#q-hf-109--the-xet-tokens-binding-and-the-casurls-session-id)) |
| `GET api/models/{id}/xet-read-token/{rev}` | read on the model, anonymous on a public repository; a caller of a session, a client certificate or a grant gets 403 | `pull` on the model; `<repo URL>/api/xet/read/{id}/{commit}`, the commit `{rev}` resolves to ([Q-HF-98](#q-hf-98--the-read-tokens-casurl-names-the-commit)) |

- **Both forms** stand in each answer: the body `{"accessToken", "exp", "casUrl"}` that hf_xet reads, and the headers `X-Xet-Cas-Url`,
  `X-Xet-Access-Token`, `X-Xet-Token-Expiration` that huggingface_hub reads for a download [V-code]; `exp` in Unix seconds.
- **The token** ([Q-HF-69](#q-hf-69--the-xet-access-token-is-a-registry-token-of-its-own-kind), ADR-486) is a registry token of R-OCI-005's
  form, keys and checks, of the kind Xet: the principal or anonymous, the Quader token it narrows, the endpoint, a grant of one entry
  (the repository, the model, `pull` or `push`; an anonymous token `pull` alone) and the readable claim `x`. It lives 900 s, never past
  the token it narrows. The stage accepts it only on a route that declares `Route.XetToken` (R-HF-030, R-HF-034) and accepts no other
  registry token there; below `/v2/` it refuses a Xet token. The dispatcher holds a request it authenticated to its one entry, `pull` on a
  read route and `push` on a write route; a CAS write route takes the Xet token alone, any other credential answers 404 there.
- hf_xet asks the write token again before `exp` and keeps the first answer's `casUrl` [V-code]: a refresh's new session ID creates
  nothing, because a session exists from its first CAS request (R-HF-030).
- `create_pr=1` (the client asks `…/xet-write-token/None?create_pr=1` [V-code]) answers 400 (R-HF-021).
- Both tokens are issued only for a PAT, SAT or CI token the request presents itself (`Authorization`, also in the Hub spelling), or for
  an anonymous reader: the binding is that token's SHA-256, which the stage compares at each CAS request, so a revocation ends the Xet
  token within the token cache's bound. A session, a client certificate, a registry token or a grant gets 403
  ([Q-HF-109](#q-hf-109--the-xet-tokens-binding-and-the-casurls-session-id)).

Acceptance criteria: unit: both forms of each token; the claims, an anonymous token of `push` refused; a Xet token refused below `/v2/`
and an OCI registry token refused on a CAS route; a CAS write without the Xet token 404; the token's end with its Quader token's
revocation. The integration cases are R-HF-030's and R-HF-034's.

### R-HF-030 · The Xet upload and its CAS routes
Priority: **P2** · Covers: PKG-HF-005, PKG-HF-015

Status: **Built** (FC-15): [xet_write.go](../../../internal/formats/huggingface/xet_write.go), the grouped held sessions of
[held.go](../../../internal/uploads/held.go) (ADR-541); unit `TestR_HF_030_EachCASRouteAnswers`, integration
`TestR_HF_030_AXetUploadIsPostedAndCommitted` (`huggingfacelocal`).

A Xet upload is a session of its own, named by its `casUrl` ([Q-HF-64](#q-hf-64--a-xet-upload-has-a-casurl-of-its-own)). Its session ID is
a random nonce and a tag of the caller and the model ([Q-HF-109](#q-hf-109--the-xet-tokens-binding-and-the-casurls-session-id)): a
request of another principal or for another model answers 404, as for an unknown session (R-STOR-011 step 1). Each xorb is an upload
session held under the grouped binding of the model, the session and its hash
([Q-HF-108](#q-hf-108--a-xet-uploads-xorbs-are-held-sessions-of-one-group-removed-by-the-shard-that-reads-them), ADR-541), which only
its principal finds; the first xorb creates the group. hf_xet keeps an upload's shards for 21 days in a cache directory named by
the `casUrl` [V-code], so each upload leaves a directory of its own on the uploader's machine, a small part of the bytes sent, and an
upload that was cut off and is sent again, under a new `casUrl`, sends its xorbs again. Below `<repo URL>/api/xet/write/{org}/{name}/{session}`:

| Request | Answer |
|---|---|
| `GET v1/chunks/default/{hash}` | 404, always (Q-HF-65): the client then uploads its xorbs [V-code] |
| `POST v1/xorb-grants/default/{hash}` | 404: the client posts the xorb itself [V-code] |
| `POST v1/xorbs/default/{hash}` | the body, a xorb of at most 65 MiB that R-HF-032's reader takes, stored below the session under its hash: `{"was_inserted": true}`; a hash this session holds: `{"was_inserted": false}`; too large 413, no xorb 400 |
| `POST v2/shards` | 501: the client sends v1 [V-code] |
| `POST v1/shards` | the shard, at most 128 MiB: each file it names is reassembled (R-HF-031); `{"result": 1}` |
| any other path below the session | 404 |

- The xorbs count toward the caller's `storage.uploads.max_staged_bytes` and the upload, whatever its xorbs, as one session toward
  `max_open_sessions` (R-STOR-117, ADR-541); a xorb that would cross the bound answers 413 or 429 naming the key. Each xorb is one of the
  caller's live sessions, of which it holds 16,384 at the default ([Q-STOR-1420](../storage.md#q-stor-1420--a-principal-holds-a-bounded-number-of-live-sessions-across-every-repository)): a xorb above that answers 429.
- **The end:** a shard whose files are all held removes the xorbs it read; the files wait for the commit as LFS uploads do (R-HF-028). A
  xorb no shard reads, and a file no commit takes, expire as upload sessions (`session_ttl`, `session_max_age`, R-STOR-011 Expiry); a
  later shard of the same upload that names a xorb an earlier one read answers 400 naming the xorb, and the upload fails. hf_xet sends
  several shards only for an upload whose file entries pass one shard's size, about 64 MiB of entries; the uploader sends such an upload
  again in parts, or with `HF_HUB_DISABLE_XET=1`.
- hf_xet's telemetry goes to `/v1/telemetry` at the host's root [V-code]: no route of the format; Quader answers 404 and the client drops
  it without a retry.

```mermaid
sequenceDiagram
  participant C as hf with hf_xet
  participant Q as Quader at the repo URL
  participant S as object store
  C->>Q: POST api/repos/create, then preupload
  Q-->>C: url, model.safetensors lfs
  C->>Q: GET api/models/acme/m/xet-write-token/main with HF_TOKEN
  Q-->>C: accessToken, exp, casUrl api/xet/write/acme/m/session
  C->>Q: GET casUrl/v1/chunks/default/hash with the Xet token
  Q-->>C: 404, always
  C->>Q: POST casUrl/v1/xorb-grants/default/hash
  Q-->>C: 404
  C->>Q: POST casUrl/v1/xorbs/default/hash
  Q->>S: the xorb below the session
  Q-->>C: was_inserted true
  C->>Q: POST casUrl/v2/shards
  Q-->>C: 501
  C->>Q: POST casUrl/v1/shards
  Q->>S: chunks decoded and joined, SHA-256 checked, staged; xorbs removed
  Q-->>C: result 1
  C->>Q: POST api/models/acme/m/commit/main with an lfsFile line
  Q->>S: copy to the content address, item linked
  Q-->>C: commitUrl and commitOid
```

Acceptance criteria: unit: each row's answer, the binding to the principal and the model, the bound; integration (`huggingfacelocal`, about
2 s, under 200 KiB): the xorb and shard recorded with hf_xet (R-HF-032's fixtures) posted through the routes, then the file's commit; the
chunk lookup's 404 for a chunk the repository holds; another principal's request into the session answers 404.

### R-HF-031 · A shard's files are reassembled and held by SHA-256
Priority: **P2** · Covers: PKG-HF-015

Status: **Built** (FC-15): `shard` and `reassemble` of [xet_write.go](../../../internal/formats/huggingface/xet_write.go); unit
`TestR_HF_031_*` over the recorded fixtures and a synthetic shard of five xorbs; the integration case is R-HF-030's.

- **Reassembly.** For each file entry of a shard, in order: each segment names a xorb of this session and a range of its chunks; the chunks
  are decoded (R-HF-032), their length checked against the segment's, and appended to an upload session of the file (R-STOR-011) that
  binds the caller, the repository and the model. A xorb the session lacks answers 400 naming it: xorbs are never looked for outside it
  (Q-HF-65).
- **The SHA-256** is computed while the file is written and compared with the shard's metadata extension, which huggingface_hub always
  fills [V-code]; a mismatch answers 400 and aborts the file. A file without the extension refuses the shard with 400 before anything is
  held: its session is opened by the SHA-256 ([Q-HF-107](#q-hf-107--a-shards-file-carries-its-sha-256)).
- **Held for the commit** in `assembled`, as an LFS upload (R-HF-028). A shard can name one chunk many times, so a file is bounded and
  counted by its own size (R-STOR-117, `max_staged_bytes`), beside the xorbs it came from; what a shard decodes to is not bounded
  against the bytes sent ([H-5017](#h-5017--a-small-shard-can-make-a-replica-write-a-file-of-the-largest-size)).
- Nothing hashes a chunk or a xorb: no BLAKE3, no chunker
  ([Q-HF-66](#q-hf-66--a-shards-files-are-reassembled-at-the-shards-upload-and-checked-by-sha-256-without-blake3)). A wrong xorb hash in
  a shard spoils only the caller's own file, which its SHA-256 catches.
- Progress is recorded per part of the file's session, so a shard request cut by a drain continues where it stopped when it is sent again.
  The client sends a shard without a read timeout [V-code]; the reassembly reads each xorb from its session into the spool, keeps the
  four most recent, and writes the file once, so its time grows with the file as a finalize's copy does (R-STOR-117). A shard whose
  segments read its xorbs more than twice each and eight more is refused with 400
  ([H-3637](#h-3637--a-shard-whose-files-return-to-many-xorbs-in-turn-is-refused)).
- A file the model already stores, or whose session is assembled, is not written again.

Acceptance criteria: unit (about 1 s): a shard of two files that share a xorb, a segment past its xorb's end, a missing xorb, a SHA-256
mismatch, a reassembly cut and continued; the integration case is R-HF-030's.

### R-HF-032 · The codecs of Xet's objects
Priority: **P2** · Covers: PKG-HF-015

Status: **Built** (FC-14): [internal/formats/huggingface/xet](../../../internal/formats/huggingface/xet); unit `TestR_HF_032_*` over the
recorded fixtures ([testdata/README.md](../../../internal/formats/huggingface/xet/testdata/README.md)) and the fuzz targets
`FuzzR_HF_032_ReadXorb`, `FuzzR_HF_032_ReadShard`. The CAS write routes read them (FC-15).

The leaf `internal/formats/huggingface/xet/` reads and writes, by xet-core 1.8.2's definitions [V-code]:

| Object | Read | Written |
|---|---|---|
| chunk | the 8-byte header: version 0, compressed length (3 bytes, little-endian), scheme (0 none, 1 LZ4 frame, 2 byte grouping by 4 then LZ4 frame), uncompressed length (3 bytes); at most 128 KiB uncompressed and 256 KiB compressed | scheme 0 alone (R-HF-034) |
| xorb | its chunks one after another up to its end, or up to a footer `XETBLOB`, which an upload does not carry; at most 8,192 chunks and 64 MiB uncompressed | — |
| shard | the header (tag, version 2), the file entries (segments of xorb hash, flags, bytes, first and end chunk; verification entries; the SHA-256 extension) up to their closing entry; the CAS section is skipped; an upload carries no lookup tables or footer, and what follows the CAS section is not read | — |

```
xorb    [h c0][h c1] … [h cN] (XETBLOB footer, only on disk)     h: 8-byte header
shard   header | file: header, segments, verification, SHA-256 | … | all-ones | CAS: header, entries | … | all-ones
segment xorb hash, flags, bytes, chunks start to end (exclusive)
```

- Decoding is bounded by the headers: no chunk decompresses beyond its declared length, and a declared length above its bound refuses the
  object (R-ARCH-028). The shard's reader takes the caller's bound and trusts no count beyond the bytes left; it holds about the file
  section it read. No BLAKE3 and no content-defined chunker
  ([Q-HF-67](#q-hf-67--xet-reads-serve-xorbs-synthesized-from-the-stored-file-without-a-chunk-index)); the LZ4 frame is
  `github.com/pierrec/lz4/v4`, BSD-3-Clause ([Q-HF-84](#q-hf-84--the-lz4-frame-of-a-xet-chunk-is-decoded-by-pierreclz4v4)).
- A hash is four little-endian 64-bit words; its text, as a URL names a xorb, spells each word most significant digit first [V-code]. The
  SHA-256 extension is held the same way: its text is the file's SHA-256.
- Fixtures: a xorb and a shard of two small files, recorded once with hf_xet 1.8.2, under 200 KiB in `testdata/`.

Acceptance criteria: unit (about 1 s): the fixtures read back to their files; a header above the bound, a cut chunk, scheme 3 and a
segment past its xorb refused; R-ARCH-028's fuzz targets over the xorb and shard readers.

### R-HF-033 · Xet reads above the threshold: the signals and the limit
Priority: **P2** · Covers: PKG-HF-007, PKG-HF-015

Status: **Built** (FC-16): `writeXetSignals` of [xet_read.go](../../../internal/formats/huggingface/xet_read.go), the setting of
[config/huggingface.go](../../../internal/config/huggingface.go), the limit of [format.go](../../../internal/formats/huggingface/format.go);
unit `TestR_HF_033_AFileAboveTheThresholdSignalsXet`; integration `TestR_HF_034_ARemotesFileIsReadByXet`,
`TestR_HF_034_ALocalFileIsReadByXet`, whose `HEAD`s carry both signals for 2 MiB and none for 512 KiB. *Built on 2026-12-15 (LO-50,
[Q-HF-132](#q-hf-132--a-files-get-carries-the-xet-signals-of-its-head)):* the `GET`'s `200` carries them too, with `X-Linked-Etag` and `X-Linked-Size` (`commitWriter`, `writeEntryHeaders`,
`remoteEntryHeaders`); unit `TestR_HF_006_AGetsAnswerCarriesTheLinkedHeadersOfItsHead`; integration (area `bastion`)
`TestR_HF_034_AFileAboveTheThresholdIsReadByXetThroughABastion`.

- **The threshold.** `huggingface.xet_read_threshold` (# default `50000000000`, the client's `MAX_HTTP_DOWNLOAD_SIZE` [V-code]; 1 MiB to
  50,000,000,000). A `HEAD` of `resolve` for a larger file adds `X-Xet-Hash: <the file's SHA-256>` and
  `Link: <<repo URL>/api/models/{org}/{name}/xet-read-token/{commit}>; rel="xet-auth"`, in every class (a remote's from the listing, also
  before the file is stored). A file at or below it gets neither (R-HF-008). No tree carries `xetHash`, so `snapshot_download` sends the
  `HEAD` [V-code]. `GET` of `resolve` serves every file by HTTP as before; its `200` carries the same two signals, and for every file
  `X-Linked-Etag` and `X-Linked-Size`, so that a cache that keeps it answers the `HEAD` with them (Q-HF-132). Only a file in LFS signals: a file in git names no SHA-256
  ([Q-HF-97](#q-hf-97--only-a-file-in-lfs-signals-xet)). Nor does a file of a remote that passes files through (`cache.storeArtifacts:
  false`): it keeps no copy to read through Xet, and its client downloads the file over HTTP
  ([Q-HF-134](#q-hf-134--a-remote-that-passes-files-through-serves-them-over-http-only)). `huggingface_hub` refuses a plain download
  above 50,000,000,000 bytes [V-code], so it fetches such a file only through a remote that stores it; another HTTP client fetches it here
  too.
- **The limit** ([Q-HF-68](#q-hf-68--xet-reads-start-at-the-clients-50-gb-and-a-new-repository-holds-150-gib)): a new remote's
  `limits.maxArtifactBytes` becomes 161,061,273,600 (150 GiB), the most a staged fill and an upload session hold at the default part size
  (10,000 × 16 MiB, R-STOR-117, R-STOR-118); a local repository's bound is the session's. The Hub's own limit, 500 GB a file [V-doc], needs
  a larger `storage.uploads.part_size` and `max_size`, which the operator raises together.

Acceptance criteria: unit: the headers one byte below, at and above the threshold; integration (`huggingfaceremote`, about 1 s): with the
threshold at 1 MiB a stored 2 MiB file's `HEAD` carries both signals and a 512 KiB file's none.

### R-HF-034 · A stored file's reconstruction
Priority: **P2** · Covers: PKG-HF-015

Status: **Built** (FC-17): `xetReconstruction`, `xetNoV2`, `xetXorb` and `reconstruct` of
[xet_read.go](../../../internal/formats/huggingface/xet_read.go), the 403 of an expired grant in
[auth/grant.go](../../../internal/auth/grant.go); unit `TestR_HF_034_TheReconstructionIsArithmetic`,
`TestR_HF_034_AXorbsBytesDecodeToTheFile`, `TestR_HF_034_AStoredFileIsReadByXet`, `TestR_HF_034_AnExpiredXorbLinkAnswers403`,
`TestR_HF_034_AReconstructionNamesABoundedNumberOfXorbs`; integration
`TestR_HF_034_ALocalFileIsReadByXet`, `TestR_HF_034_ARemotesFileIsReadByXet`; e2e (FC-20)
`TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual`: `hf download` of a 2 MiB file of a local repository by Xet.
At a Bastion **built** (FC-45, [bastion.md](../bastion.md#q-bas-570--a-bastion-serves-a-xet-read-the-main-installation-answers-the-token-and-the-reconstruction-the-bastion-synthesizes-the-xorbs-from-the-file-it-keeps) Q-BAS-570): the synthesis is the leaf [xet/synth.go](../../../internal/formats/huggingface/xet/synth.go),
which both sides call; unit `TestR_HF_034_ABastionsAskForTheSourceGetsTheStoredFile`,
`TestR_HF_034_ABastionSynthesizesAXorbFromTheFileItKeeps`; integration
`TestR_HF_034_AFileAboveTheThresholdIsReadByXetThroughABastion`. With `downloadOnProbe` off **built** (SW-8,
[Q-HF-123](#q-hf-123--a-xet-reconstruction-starts-its-files-download-whatever-downloadonprobe-says)): `formats.Probe.Download`, read by
`switchedOff` of [formathost/probe.go](../../../internal/formathost/probe.go); unit
`TestR_REPO_065_ADownloadStartsItsBackgroundDownloadWhereDownloadOnProbeIsOff` and `TestR_HF_034_AStoredFileIsReadByXet`. On a remote that
passes files through **built** (LO-10, [Q-HF-134](#q-hf-134--a-remote-that-passes-files-through-serves-them-over-http-only)): a
reconstruction and a link of a file it does not store answer `422` and start no download (`passesThrough`, `errXetPassThrough`); unit
`TestR_HF_034_ARemoteThatPassesFilesThroughServesThemOverHTTPOnly`.

Below `<repo URL>/api/xet/read/{id}/{commit}`, the read token's `casUrl`
([Q-HF-98](#q-hf-98--the-read-tokens-casurl-names-the-commit)); every route has the kind `Volatile`
([Q-HF-100](#q-hf-100--every-xet-read-is-volatile)):

| Request | Answer |
|---|---|
| `GET v1/reconstructions/{sha256}`, optionally `Range: bytes=a-b` of the file | the v1 answer below for a file of the commit with this SHA-256 the caller may read; else 404; a range beyond the end and several ranges 416, more than 16,384 xorbs 413 |
| `GET v2/reconstructions/{id}` | 501: hf_xet asks v1 [V-code] |
| `GET v1/reconstructions?file_id=…`, `v2/file-chunk-hashes/…` | 404: only git_hf asks them [V-code] |
| `GET xorbs/{sha256}/{n}` with one `Range`, or none for the whole xorb | the bytes of the synthesized xorb n, without a credential, by its grant; a xorb past the file's last 404 |

- **Synthesized xorbs** (Q-HF-67): nothing is chunked or stored for Xet. The file is cut into chunks of 65,536 bytes, the last shorter,
  each written with scheme 0 behind its header; xorb n holds chunks 1,000 · n to 1,000 · n + 999 (at most 65,544,000 bytes, within the
  client's 64 MiB); its hash is the hexadecimal SHA-256 of `quader xet xorb v1`, the file's SHA-256 and n (8 bytes, big-endian). Every
  offset is arithmetic.

  ```
  file      | c0 | c1 | … | c999 | c1000 | …        chunks of 65,536 bytes
  xorb 0    [h c0][h c1] … [h c999]                h: the 8-byte header, scheme 0
  xorb 1    [h c1000] …
  ```

- **Who reads it:** the reconstruction and each xorb are decided as a download of the file they belong to
  ([architecture.md](../architecture.md) Q-ARCH-140600): a caller who may not download the file gets the `404` of a missing one, no link and no
  background download. Unit `TestR_HF_034_AXetReadIsDecidedAsADownloadOfItsFile`.
- **The v1 answer** for bytes a to b: `offset_into_first_range` is a − 65,536 · ⌊a / 65,536⌋; one term per xorb the range touches
  (`hash`, `unpacked_length`, `range` `{start, end}` of chunk indexes within the xorb, `end` exclusive); `fetch_info[hash]` one entry with
  that `range`, the xorb's `url` and `url_range` `{start, end}`, the bytes of those chunks in the xorb, `end` inclusive [V-code].
- **Its bound** is its own, whatever size a listing declares and whatever the remote's limit says: 16,384 xorbs, about 1.07 TB of the
  file, in every class ([Q-HF-730](#q-hf-730--a-reconstruction-names-at-most-16384-xorbs)). The bound, the item and the refusal of a remote
  that passes files through are asked before a term is built or a link signed, and the answer is charged to the request's work memory.
- **The link** carries a grant naming the Quader token the read token narrows (ADR-486), alive 3,600 s. An expired grant answers 403, on
  which hf_xet asks for the reconstruction again [V-code], and counts no failed credential; every other refusal is R-EP-021's. The body
  is read by one range from the stored file after the checks of its download (`Items.Check`: the malware gate, the vulnerability block,
  the signature gate), the headers between its chunks. The hash names the bytes, and the commit may list them under several names. The
  malware gate reads a verdict for a pickle's name or for any other ([malware-scanning.md](../malware-scanning.md) R-MAL-002), so the
  checks are asked for two names at the most, however many the commit lists: the file's own, and before it the first listed name of a
  pickle where the file's own is none. A refusal, or a wait without a verdict, of either ends the read, and a verdict the first waited for
  decides the second (`checkXetItem`; unit `TestR_HF_034_AXetReadIsCheckedUnderBothReadingsOfItsBytes`,
  `TestR_MAL_013_AStoredFileIsCheckedUnderTheNameItIsAskedFor`). A `Range` of several ranges answers 416, since v1 names one per URL. Each
  link is a transfer of the download limits ([usage-and-limits.md](../usage-and-limits.md) R-LIM-007): checked against the byte budgets,
  paced and holding a parallel lease as a file's `GET` does.
- **A download** is counted once, at a reconstruction whose range starts at the file's first byte
  ([Q-HF-101](#q-hf-101--a-xet-read-counts-one-download-at-the-reconstruction-of-the-files-first-byte)).
- **Through a Bastion** the token route and the reconstructions are forwarded and render their URLs on the Bastion's host; a xorb's
  `GET` that carries a Bastion's ask for the source (`formats.Request.SourceMaxBytes`) is answered, after the same checks, with the stored
  file when it is at most the ask's size, and with the xorb otherwise. The Bastion keeps the file and synthesizes the xorbs itself
  ([Q-HF-118](#q-hf-118--a-bastions-ask-for-a-xorbs-source-is-answered-with-the-stored-file), [bastion.md](../bastion.md#q-bas-570--a-bastion-serves-a-xet-read-the-main-installation-answers-the-token-and-the-reconstruction-the-bastion-synthesizes-the-xorbs-from-the-file-it-keeps) Q-BAS-570).
- **A remote's file not stored yet:** the reconstruction answers from the listing and starts the file's background download (R-REPO-065);
  a link starts it again when none runs and answers 503 with `Retry-After: 30` until the file is stored
  ([Q-HF-99](#q-hf-99--a-remotes-file-not-stored-starts-its-background-download-at-the-reconstruction)). Both are downloads, not probes,
  so `downloadOnProbe` does not hold the download back
  ([Q-HF-123](#q-hf-123--a-xet-reconstruction-starts-its-files-download-whatever-downloadonprobe-says)). hf_xet retries a 503 for up to 6 minutes
  [V-code]; a longer fetch fails the download ([H-3522](#h-3522--a-xet-download-of-a-remotes-file-that-is-not-stored-fails-while-the-fetch-outlasts-the-clients-retries)).

Acceptance criteria: unit (milliseconds): the answer for a range across a xorb's end, the last short chunk, the 416, a link's bytes
decoded by R-HF-032; integration (`huggingfacelocal` and `huggingfaceremote`, about 1.5 s): with the threshold at 1 MiB a stored 2 MiB
file's reconstruction and links decode to the file, and an expired link answers 403; e2e (R-HF-039): `hf download` of a 2 MiB file by
Xet. This closes H-2921 for both classes.

### R-HF-035 · The class virtual
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-014

Status: **Built** (FC-18): [virtual.go](../../../internal/formats/huggingface/virtual.go); `Routes` gives every write row of R-HF-021
the class virtual and runs it on the deployment target (`onTarget`), every read route with a model resolves it to one member first
(`throughMember`); the answer names the member in `Quader-Resolved-From` unless the endpoint's rules hide it. Unit
`TestR_HF_035_AModelResolvesToOneMember`, `TestR_HF_035_AClaimThatPinsAModelToTheRemote`,
`TestR_HF_035_AWriteThroughTheVirtualRunsOnTheDeploymentTarget`, `TestR_REPO_065_WhatAProbeOfHuggingFaceIsThroughAVirtualRepository`,
`TestR_EP_023_AXetTokensRequestThroughAVirtualRepositoryGrantsLinksBelowIt`; integration
`TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers` ([huggingfacevirtual](../../../test/integration/huggingfacevirtual)). A
write keeps the virtual as the addressed repository
([Q-HF-112](#q-hf-112--a-write-through-a-virtual-runs-on-the-target-and-keeps-the-virtual-as-the-addressed-repository)). The Xet write
rows of FC-15 get the class and the target the same way, with no code of their own.

```mermaid
flowchart LR
  C[client] -->|read| V[virtual]
  C -->|write| V
  V -->|claims, pins, then 1. local holds it| L[local member]
  V -->|2. cache holds its document| R[remote member]
  V -->|3. upstream has it| U[upstream of a remote]
  V -->|write as if addressed to it| T[deployment target]
```

- **Reads** ([Q-HF-79](#q-hf-79--a-virtual-resolves-a-model-to-one-member-writes-go-to-the-deployment-target-and-answer-with-the-virtuals-address)):
  a model resolves to one member per request: R-REPO-019's members in order after claims and pin rules (R-REPO-023), the first that holds
  it, a local member with the model, then a remote member whose cache holds its document, then the remote members' upstreams. Every route
  of the request answers from that member: model info, listing, files, refs. A request that names a commit goes to the member that holds
  it. Two members' commits and branches are never merged. A remote member holds a name its upstream moved: the answer is the redirect of
  R-HF-002 to the virtual's own address. A local member that has a package of that name, or claims it, goes first as ever.
- **Writes**, every write row of R-HF-021, run on the deployment target as if addressed to it (R-REPO-021); without one 405
  `no_deploy_target`. Each answer names the virtual's address (`url`, `commitUrl`, the LFS URLs, `casUrl`), because the client parses
  them below the endpoint it was given [V-code]. A write for a model the target does not hold answers 404 `RepoNotFound` whose message
  names the target: after a create refused by the shadowing check (R-HF-022) the client finds the remote member's model through the
  virtual and goes on to the preupload, which ends there.
- **Xet:** the write token's session belongs to the target; the read token and the links read the resolving member's file, a remote
  member's by R-HF-034.
- A probe through the virtual reaches the resolving remote member (R-REPO-065).
- The resolution explanation (R-REPO-019) reads a client's path as the document or file it addresses, a file or a listing named by a
  branch as the branch's model info
  ([Q-HF-182](#q-hf-182--a-clients-path-reads-as-the-document-the-request-is-decided-on)).

Acceptance criteria: unit: the resolution over a local and a remote member with one model, a claim that pins it to the remote;
integration (area `huggingfacevirtual`, new, about 2 s): a model of a local and one of a remote member read through the virtual; a commit
through the virtual lands in the target and its `commitUrl` names the virtual.

### R-HF-036 · Removal and the trash
Priority: **P2** · Covers: PKG-HF-005

Status: **Built** (FC-11, FC-12): a commit's removal, its trash and its restore, the 409 for a commit a name names and for part of a
commit's files ([Q-HF-86](#q-hf-86--a-commits-files-are-removed-together)), and the cleanup protection of every named commit
([cleanup.go](../../../internal/formats/huggingface/cleanup.go)); unit `TestR_HF_036_ACommitIsRemovedWholeAndNotWhileNamed` and the
kit's removal replay (FC-11). `delete_repo` and `OnItemsRestored` in [repos.go](../../../internal/formats/huggingface/repos.go), which
tells a model created again by the first commit of its history
([Q-HF-93](#q-hf-93--a-model-created-again-is-told-by-the-first-commit-of-its-history)); unit
`TestR_HF_036_RestoreOverARecreatedModelAnswersPackageExists`, integration `TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes` (FC-12). A
commit that holds no file follows the trashed files of its history, with its names (LO-3,
[Q-HF-126](#q-hf-126--a-deleted-models-commits-that-hold-no-file-follow-the-trashed-files-of-their-history)); integration
`TestR_HF_036_AnEmptiedModelComesBackFromTheTrashWithItsNames`. The removal of a model's last file takes those commits in the storage hook,
so the screen's delete and a backup's replay take the model whole as `delete_repo` does (LO-126, [Q-HF-128](#q-hf-128--the-removal-of-a-models-last-file-takes-its-commits-that-hold-no-file)): `emptyCommitsFollow` of
[local.go](../../../internal/formats/huggingface/local.go); unit `TestR_HF_036_TheRemovalOfAModelsLastFileTakesItsEmptyCommits`,
integration `TestR_HF_036_AModelRemovedOnTheScreenGoesToTheTrashWhole`.

| What | How | The trash (R-STOR-022) |
|---|---|---|
| a model | `delete_repo`, or its delete on the screen | every commit, file, branch and tag in one trash operation; the removal of its last file trashes a commit that holds no file with them (Q-HF-126, Q-HF-128) |
| a commit | the version's delete on the screen or the API (R-STOR-018), a cleanup rule | its files and its version row; a commit a branch or a tag names answers 409 naming them, and a cleanup rule keeps it (the protection `ref` of R-HF-004, which reads the local's refs once FC-11 stores them) |
| a branch, a tag | R-HF-026 | none: a name holds no content |
| a file | `deletedFile`, `deletedFolder` in a commit | none: the new commit leaves it out, earlier commits keep it |

- A trashed commit, its listing and its refs are invisible to every route; a restore brings them back with their items through
  `OnItemsRestored` (R-STOR-023). A name is one row of the model, which a model created again under the ID takes with its first commit. So a
  commit writes its names into its version's attributes when it goes to the trash can (`keepNames`), and its restore puts back those no
  live commit holds (`giveNamesBack`). A restore that would bring the model above 10,000 names restores nothing and names
  `huggingface_too_many_refs` ([Q-HF-185](#q-hf-185--a-new-name-past-10000-branches-and-tags-is-refused-and-so-is-a-restore)).
  A restore of a model or a dataset whose ID was created again since restores nothing and names
  `package_exists` for each of its files, the trash can's answer for a refused unit
  ([Q-HF-80](#q-hf-80--a-model-is-removed-to-the-trash-as-one-operation-a-commit-a-ref-names-is-not-removed-alone)).
  The trash can's page says each of the two in a sentence with what to delete first (`restoreRefusalText` of
  [trash-model.ts](../../../web/src/app/features/repositories/trash/trash-model.ts)).
- A removal and a restore are journaled by the item store, as for every format
  ([storage.md](../storage.md#q-stor-792--the-platform-journals-every-formats-removal-and-restore-and-its-replay-goes-through-the-trash-can)
  Q-STOR-792): a backup's replay moves a removed commit's or model's files into the trash again through the format's hooks, which take
  its version rows and refs with them, and brings back what a restore from the trash brought back. A commit's files stand in one entry
  and one batch of the delete job, so the hook takes them together at the replay as at the removal
  ([storage.md](../storage.md#q-stor-800--an-overwrite-is-journaled-on-its-own-event-and-an-entry-holds-whole-versions) Q-STOR-800); a
  commit too large for one entry is journaled in parts the replay withholds together
  ([Q-STOR-805](../storage.md#q-stor-805--a-version-too-large-for-one-entry-is-journaled-in-parts-that-the-replay-withholds-together)). A
  move out of the repository, to a quarantine repository say, is journaled as its removal
  ([storage.md](../storage.md#q-stor-801--a-move-journals-its-sources-removal-on-its-own-artifactmoved) Q-STOR-801).
- A remote's cache bypasses the trash (Q-STOR-745).

Acceptance criteria: unit: the 409 for a commit a ref names; integration (`huggingfacelocal`, with M8-P1's trash): `delete_repo`, the model
gone from every route, the replay of its `artifact.deleted` entries answering 404 and of its restore's `artifact.restored` entry 200 again,
and a restore refused once the ID exists again.

### R-HF-037 · Screens and setup of the classes local and virtual
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-005, PKG-HF-014

Status: **Built** (FC-19). The creation form offers the three classes from the descriptor. A local commit's metadata (`describeLocal` in
[screens.go](../../../internal/formats/huggingface/screens.go)) carries its refs, its summary and its date; the list's `include=refs`
carries `commitSummary`; `commitName` in [commit-name.ts](../../../web/src/app/views/packages/commit-name.ts) names it. **Upload files**:
[huggingface-upload-dialog.ts](../../../web/src/app/features/repositories/content/huggingface-upload-dialog.ts) over
[huggingface-api.ts](../../../web/src/app/api/huggingface-api.ts)
([Q-HF-113](#q-hf-113--the-screens-upload-files-drives-the-formats-own-write-routes-with-an-upload-token)), a file by LFS hashed in slices
by [sha256-stream.ts](../../../web/src/app/shared/sha256-stream.ts) (LO-16, [Q-HF-135](#q-hf-135--the-screen-hashes-a-file-in-slices-with-a-sha-256-of-its-own), web unit
`sha256-stream.spec.ts`; dialog states `huggingface-upload-chosen` and `huggingface-upload-hashing`). The snippet `hf.publish` and
the guide's section `publish` in [setup.go](../../../internal/formats/huggingface/setup.go); the redirects in
[routes_l3.go](../../../internal/formats/huggingface/routes_l3.go). Unit `TestR_HF_037_TheUploadSnippetOfALocalAndAVirtualRepository`,
`TestR_HF_037_TheModelsAndTheCommitsURLRedirectToTheirPages`, `TestR_HF_037_R_UI_283_ALocalCommitIsNamedByItsNamesElseItsSummary`,
`TestR_HF_037_AListReadsTheSizeOfEachCommitAndNoFiles`; web
unit `huggingface-api.spec.ts`, `huggingface-upload-dialog.spec.ts`, `commit-name.spec.ts`, `repository-content.spec.ts`. The model's page
names a commit no branch or tag names by its summary as the branch's list does (FC-46: `commitSummary` of
[package-versions-model.ts](../../../web/src/app/views/packages/package-versions-model.ts), web unit `package-versions-model.spec.ts`). The
renders (FC-46) `package-huggingface-local` (the model, the commit by its refs, the commit by its summary), `setup-huggingface-local` and
`setup-huggingface-virtual`, against the seed's local model of three commits on `main` with the tag `v1.0` and the branch `experiment`,
written through the format's own routes (`seedLocalModel` of [models.ts](../../../web/e2e/renders/models.ts)).

By the owner's product rules ("simple by default, details on demand", R-UI-067):

| Screen | Plain path | Details on demand |
|---|---|---|
| "New Hugging Face repository" | the class (remote, local, virtual), the key, members and visibility | a virtual's members and deployment target; a remote's as today |
| A local model | its files, branches and tags by name, its card; **Upload files** makes one commit of the chosen files on a branch, `main` in the field | a commit's hash with its copy action (R-UI-283) |
| A local commit | named by its branches and tags, else by its summary and date ("Upload folder using huggingface_hub, 13.12.2026 10:00"), the same on its branch's list | the hash in **Details** |
| Setup of a local or virtual repository | `export HF_ENDPOINT=<repo URL>`, `HF_TOKEN` as R-HF-013, `hf upload acme/my-model ./my-model`, and `hf download acme/my-model`, a model of the repository ([Q-HF-121](#q-hf-121--a-local-or-a-virtual-repositorys-download-example-names-a-model-of-the-repository)) | `HF_HUB_DISABLE_XET=1` for an upload by LFS |

- The model's URL and the commit URL `hf upload` prints answer a browser with a redirect to the model's and the commit's page (R-HF-021,
  [Q-HF-115](#q-hf-115--a-models-and-a-commits-url-answer-302-to-its-page-and-read-nothing)), below `/ui/` on the web interface's
  origin ([Q-HF-129](#q-hf-129--a-models-and-a-commits-url-redirect-to-the-page-on-the-web-interfaces-origin)): integration
  `huggingfacelocal`, `TestR_HF_025_AModelIsWrittenThroughTheWriteRoutes` follows the created model's URL to its page, three requests.
  On an endpoint whose `ui_base_url` is empty there is no page to send the browser to, and both URLs answer `404`
  ([endpoints.md](../endpoints.md) Q-EP-113).
- A list names each commit's size, the sum of its files' sizes, and reads no commit's files; the commit's own page lists them
  ([Q-HF-56220](#q-hf-56220--a-list-of-commits-reads-their-sizes-in-one-statement)).
- The guide names both ways a file travels and that Xet needs nothing set.
- **Upload files** asks the model's ID, the branch (`main` in the field) and the summary (`Upload files` in the field, in English in every
  language: the commit's message in the model's history, as its hint says, [Q-HF-136](#q-hf-136--the-summarys-default-is-the-english-upload-files-whatever-the-readers-language)), takes files or a
  folder, whose files keep their paths below it, and makes one commit of files of any size: the browser holds a slice of 64 MiB of a file,
  never the whole, and a line under the progress names the file being hashed; the progress and a refusal are brought into the dialog's
  view, which scrolls on a phone ([Q-HF-135](#q-hf-135--the-screen-hashes-a-file-in-slices-with-a-sha-256-of-its-own)). The server's bounds stand: a file by LFS up to `storage.uploads.max_size`
  and the repository's `storage.maxUploadSize` (150 GiB by default, R-HF-038), refused with `413` by the batch before a byte is sent.
- A stored file's download URL in the API (`downloadUrl`, R-API-029) and a Bastion's `contentUrl` are its `resolve` URL by commit
  ([Q-HF-116](#q-hf-116--a-stored-files-download-url-is-its-resolve-url-by-commit)).

Acceptance criteria: web unit tests (about 1 s); renders in both schemes, wide and narrow (about 8 tests): the creation form with each
class, a local model with two branches and a tag, the upload dialog, the setup.

### R-HF-038 · Limits for untrusted uploads
Priority: **P2** · Covers: quader-only

Status: **Built** (FC-12, FC-13, FC-15): the rows of the bodies of `create_repo`, `delete_repo`, a branch and a tag, `validate-yaml`, preupload
and the commit, in [commit.go](../../../internal/formats/huggingface/commit.go), [preupload.go](../../../internal/formats/huggingface/preupload.go)
and [refs_write.go](../../../internal/formats/huggingface/refs_write.go); unit `TestR_HF_025_CommitReaderHoldsTheBodyToItsForm`,
`TestR_HF_024_PreuploadAnswersModesAndTheHeadsOIDs`, `FuzzR_HF_038_CommitReader`; the LFS rows (FC-13) in
[lfs.go](../../../internal/formats/huggingface/lfs.go), unit `TestR_HF_027_TheBatchAnswersEachObject`,
`TestR_HF_027_ABatchIsBoundedInItsPartsAndWrittenByObject` and `TestR_HF_028_ObjectsTravelIntoUploadSessions`; the Xet rows (FC-15) in
[xet_write.go](../../../internal/formats/huggingface/xet_write.go), unit `TestR_HF_030_EachCASRouteAnswers`, `TestR_HF_031_AShardThatDoesNotReadBackIsRefused`.

Every upload is untrusted input (R-ARCH-028):

| Input | Bound | Beyond |
|---|---|---|
| `create_repo`, `delete_repo`, branch and tag bodies | 64 KiB | 413 |
| `validate-yaml` body | 16 MiB | 413 |
| preupload | 1,000 files (the client sends 256 [V-code]), 1 MiB of body, a sample of 512 bytes | 400 |
| commit: one line, the operations, the body | 16 MiB, 100,000, the repository's `storage.maxUploadSize` and `storage.upload.max_size`, counted as it arrives | 400, 400, 413 |
| commit: a `file` decoded, `summary`, `description` | 10,000,000 bytes, 1 KiB, 64 KiB | 400 |
| a tag's message ([Q-HF-186](#q-hf-186--a-tags-message-has-at-most-4-kib-and-the-three-texts-hold-no-control-characters)) | 4 KiB | 400 |
| `summary`, `description`, a tag's message: control characters | tab, line feed and carriage return | 400 |
| a new branch's or tag's name, a commit's file path | R-HF-002's rule of a name a write stores | 400 |
| branches and tags of a model | 10,000 ([Q-HF-185](#q-hf-185--a-new-name-past-10000-branches-and-tags-is-refused-and-so-is-a-restore)) | 422 |
| commit: the listing it makes | R-HF-016's 100,000 entries | 400 |
| commit: the files its `deletedFolder` lines walk, each line the whole listing (Q-HF-731) | 100,000,000 | 400 |
| a reconstruction's answer (R-HF-034, Q-HF-730) | 16,384 xorbs | 413 |
| LFS batch | 1,000 objects, 1 MiB of body | 400 |
| LFS batch: the parts of all its objects | 100,000 (Q-HF-187) | 413 in the entry of each object past them |
| an LFS object, a reassembled file | the session's bound (R-STOR-117) | 413 |
| a xorb, a shard | 65 MiB, 128 MiB | 413 |
| a shard's reads of its xorbs | twice each and eight more | 400 |
| a chunk | 128 KiB uncompressed, 256 KiB compressed | 400 |
| the bytes staged, the sessions open | `storage.uploads.max_staged_bytes`, `max_open_sessions` | 413, 429 |
| the caller's live sessions on every repository, each xorb one | one per 16 MiB of `max_staged_bytes`, at least 16,384 ([Q-STOR-1420](../storage.md#q-stor-1420--a-principal-holds-a-bounded-number-of-live-sessions-across-every-repository)) | 429 |

The kit's crafted inputs add: a commit line that is no JSON, a path with `..` and one with `.git`, an `lfsFile` oid of 63 characters, a
shard whose segment points past its xorb, a chunk whose header declares 129 KiB.

Acceptance criteria: unit per row; R-ARCH-028's fuzz targets over the NDJSON reader and the shard reader.

### R-HF-039 · The test suites of L3
Priority: **P2** · Covers: quader-only

Status: **Built** (FC-11 to FC-20, the renders FC-46): the tiers below; the e2e case
`TestHuggingFace_R_HF_039_HfUploadsBranchesAndReadsByXetAndThroughAVirtual`
([huggingface_upload_test.go](../../../test/e2e/huggingface_upload_test.go), FC-20), with the threshold at 1 MiB in the dev profile
([values-dev.yaml](../../../deploy/dev/values-dev.yaml)). Seconds measured on the development machine
([test-cost.md](../../developer/test-cost.md#49-what-l3s-client-cases-add-fc-20-2026-12-14), sections 44 to 47).

| Tier | What | Data | Seconds |
|---|---|---|---|
| Unit (`internal/formats/huggingface`, `…/xet`) | rows, routes, the NDJSON reader, the preupload rule, names, LFS answers and grants, Xet tokens and routes, reassembly, codecs, the reconstruction's arithmetic | JSON fixtures; Xet fixtures under 200 KiB | the package 0.9 to 1.1 (0.3 before L3) |
| Kit | `formattest.Run` with the class local | fixtures | 0.16 |
| Integration `huggingfacelocal` (new area) | R-HF-020, R-HF-022, R-HF-024 to R-HF-031, R-HF-034, R-HF-036 | files of a few KiB; one LFS object of 5 MiB and 1 KiB; one file of 2 MiB | the package 11.7 |
| Integration `huggingfacevirtual` (new area) | R-HF-035 | a few KiB | the package 3.7 |
| Integration `huggingfaceremote` | R-HF-033 and R-HF-034 for a remote | one file of 2 MiB | 4.1 more, 2.5 of it a token's expiry |
| e2e set `huggingface` | `hf upload` with `HF_HUB_DISABLE_XET=1` (LFS) and with `hf_xet` (Xet) into a local repository, each read back; `hf upload --revision dev` creating the branch and `hf repos tag create` a tag on it, read back by the tag; `hf download` of the 2 MiB file by Xet; `hf download` through a virtual of its local member's model and its remote member's | files of 0.1 to 4 KiB, one of 2 MiB | 10.9 to 11.5 more |
| Renders | R-HF-037: `package-huggingface-local` and its two walks, `setup-huggingface-local`, `setup-huggingface-virtual` | one model of three commits, two branches and a tag; files of bytes, one LFS file of 4 KiB | 3 screens, 7 states |
| Web unit (FC-19) | R-HF-037: the upload's calls, the dialog, the commit's name, the toolbar | bytes | about 1 |

With 25 formats nothing changes for another format: the cases stay in the format's own areas and its own leg, which no shared push starts.

### R-HF-040 · Datasets: the format's second repository type
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-005, PKG-HF-012

Status: **Built** (HFDS-1 to HFDS-4, HFDS-6): the package `datasets/{id}` beside the model in every class, the twins of the probes and of
the Bastion's reads with a body in the descriptor ([format.go](../../../internal/formats/huggingface/format.go)); unit
`TestR_HF_041_ADatasetsNamesPathsAndUpstreamURLs`, `TestR_REPO_065_EveryFormatDeclaresItsProbes`, kit check 19; the remote's half
(R-HF-043), a model and a dataset of one ID two packages through one remote (integration
`TestR_HF_043_ARemoteServesTheHubsDatasets`); the local's half (R-HF-045, HFDS-3), a model and a dataset of one ID two packages of one
local repository (integration `TestR_HF_045_ALocalDatasetIsWrittenBesideTheModelOfItsID`); the virtual's half (R-HF-046, HFDS-4); the
client `datasets` in the descriptor (R-HF-050, HFDS-6; `TestR_API_053_EveryFormatNamesItsClients`). Specified on 2026-12-19 with
[huggingface-datasets-plan.md](../../projektplan/plans/huggingface-datasets-plan.md); R-HF-040 to R-HF-051 say what is a dataset's own,
and every requirement above holds for a dataset, with "dataset" for "model", where these do not say otherwise.

Quader MUST serve the Hub's datasets (`repo_type="dataset"`) as the format's second repository type, beside the model, in the classes
`remote`, `local` and `virtual`, at the same repository URL ([Q-HF-137](#q-hf-137--a-dataset-is-a-second-repository-type-of-the-format-huggingface-on-this-page-and-at-the-same-endpoint)).

- **One repository serves both** ([Q-HF-138](#q-hf-138--one-repository-serves-models-and-datasets-with-no-setting)). A process reads one
  `HF_ENDPOINT` [V-doc: `huggingface_hub`'s `constants.ENDPOINT` and `datasets`' `config.HF_ENDPOINT`, read once at import], and a training
  script loads its model and its dataset through it. No setting chooses the kind; a pattern does: a delivery rule's (R-CUR-003) or a
  permission's (R-AUTHZ-006) pattern `datasets/**` names the datasets, as an include or an exclude.
- **The package** is the dataset's name as the Hub writes its path, `datasets/{org}/{name}`
  ([Q-HF-139](#q-hf-139--a-datasets-package-name-is-datasetsorgname)): a dataset and a model of one ID are two packages, as on the Hub
  ("a dataset and a model with the same ID are different objects", PKG-HF-018).
- **Clients:** `hf` and `huggingface_hub` (`hf download --repo-type dataset`, `hf upload --repo-type dataset`,
  `snapshot_download(repo_type="dataset")`, and `HfFileSystem`, through which pandas reads `hf://datasets/…`), and the library `datasets`
  (`load_dataset`, `push_to_hub`) [V-run]. llama.cpp reads models only.
- **Catalog facts** of R-HF-001 hold for both kinds: the classes, the preset with its one-click choice and its connection test (R-UI-288),
  which reads the Hub whatever kind a client asks, the periods, the limit, the checksum facts, `DownloadUnit`,
  `PassThrough`, `Wiki`, the error shape. A dataset adds the client `datasets` (R-HF-050), the twins of the probes (R-HF-044) and of the
  Bastion's reads with a body (R-HF-042). The setting `huggingface.downloadFiles` and the facts `base_model` and `pipeline_tag` are a
  model's.

```mermaid
flowchart LR
  S["HF_ENDPOINT=&lt;repo URL&gt;"] --> M["api/models/acme/x, acme/x/resolve/…<br/>package acme/x"]
  S --> D["api/datasets/acme/x, datasets/acme/x/resolve/…<br/>package datasets/acme/x"]
  M & D --> R["one repository: remote, local or virtual"]
```

Acceptance criteria: unit: the descriptor names the client `datasets` and the twins of the probes and the Bastion's routes; integration
(`huggingfaceremote`): a model and a dataset of one ID through one remote, two packages.

### R-HF-041 · A dataset's names and canonical paths
Priority: **P2** · Covers: PKG-HF-004, PKG-HF-009

Status: **Built** (HFDS-1): [names.go](../../../internal/formats/huggingface/names.go) reads a package name with its repository type
(`nameOf`, `ValidPackage`), and every path helper, `parseStored`, `Classify` and the upstream's URLs of
[remote.go](../../../internal/formats/huggingface/remote.go) take it; unit `TestR_HF_041_ADatasetsNamesPathsAndUpstreamURLs` and the
kit's path, name and canonical cases of a dataset. A screen's renewal of a dataset's documents and the cleanup protection of its named
commits read its paths by the same helpers (R-HF-043).

- **Dataset ID** `{org}/{name}`: R-HF-002's grammar, which `validate_repo_id` applies to every type [V-doc]; a local dataset's ID has two
  segments, as a local model's.
- **Package name** `datasets/{id}`. No model ID begins with `datasets/`, since R-HF-002 refuses the first segment `datasets`
  (`reservedFirst` of [names.go](../../../internal/formats/huggingface/names.go) [V]), so the two kinds' names never meet, in the
  package rows, the claims or a pattern.
- **Revisions** as R-HF-002; a convert ref (`refs/convert/parquet`) is a branch of the Hub's converter, written encoded as one segment
  (`refs%2Fconvert%2Fparquet`, R-HF-043).
- **Canonical paths**, the twins of R-HF-002's:

  | What | Stored at | Kind |
  |---|---|---|
  | A file of a commit | `datasets/{org}/{name}/{commit}/{path}` | artifact, immutable |
  | Dataset info at a commit | `api/datasets/{org}/{name}/revision/{commit}` | metadata, immutable |
  | Dataset info at a branch or tag; a request without a revision reads `main`'s | `api/datasets/{org}/{name}/revision/{rev}` | metadata, 600 s |
  | Dataset info without a revision | `api/datasets/{org}/{name}` | metadata, 600 s |
  | The listing of a commit | `api/datasets/{org}/{name}/tree/{commit}` | metadata, immutable |
  | The refs | `api/datasets/{org}/{name}/refs` | metadata, 600 s |
  | The current name of a name the upstream moved (R-HF-002) | `names/datasets/{id}` | metadata, 600 s |

- **Coordinates:** the package is `datasets/{id}`, a version a commit; raw file access (INV-6) reads these paths.
- **Bounds:** R-HF-016's and R-HF-038's, unchanged: a commit's listing of 100,000 entries among them
  ([H-4305](#h-4305--a-commit-of-more-than-100000-files-cannot-be-read-through-a-remote)).

Acceptance criteria (unit): the grammar's cases of a dataset; the canonical path of each row from a request; `datasets/x` as a model's ID
refused; a dataset and a model of one ID two packages.

### R-HF-042 · The routes of a dataset
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-007, PKG-HF-018

Status: **Built** (HFDS-1): `datasetRoutes` of [format.go](../../../internal/formats/huggingface/format.go) makes every twin from its
model route, its grammar the model route's on the path with the type's prefix taken out, its handler the model route's; the names of
[routes_l3.go](../../../internal/formats/huggingface/routes_l3.go) and format.go. Since HFDS-3 every twin acts as its model route,
the writes, the LFS routes, the Xet token and the Xet reads included (R-HF-045). Unit `TestR_HF_042_EveryModelRouteHasADatasetTwin`,
`TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins` (with a file's Xet signals and its reconstruction),
`TestR_HF_021_WriteRoutesServeTheClassesLocalAndVirtual`; the kit's route checks with an example of every twin and a content case of
every read twin over a remote. `New` builds the routes once, so a request's match does not build them again.

Every route of R-HF-003 and R-HF-021 that names a model has a twin for a dataset
([Q-HF-140](#q-hf-140--a-datasets-routes-are-twins-of-the-models-with-names-of-their-own)): its path puts `datasets/` before the ID where
the client writes the type so, and its name has `dataset` where the model route's has `model` or nothing [V-doc, V-run: the table of
client facts above].

| Request (below `<repo URL>`) | The model's row | Route names |
|---|---|---|
| `GET`, `HEAD api/datasets/{org}/{name}` and `…/revision/{rev}` | R-HF-003, R-HF-004 | `huggingface.dataset.get`, `huggingface.dataset.revision.get` |
| `GET api/datasets/{org}/{name}/tree/{rev}[/{path}]`; `POST …/paths-info/{rev}` | R-HF-005 | `huggingface.dataset.tree.get`, `huggingface.dataset.paths_info.post` |
| `GET api/datasets/{org}/{name}/refs` | R-HF-004 | `huggingface.dataset.refs.get` |
| `HEAD`, `GET datasets/{org}/{name}/resolve/{rev}/{path}` | R-HF-006 | `huggingface.dataset.file.get` |
| `POST api/datasets/{org}/{name}/preupload/{rev}`, `…/commit/{rev}` | R-HF-024, R-HF-025 | `huggingface.dataset.preupload.post`, `huggingface.dataset.commit.post` |
| `POST`, `DELETE api/datasets/{org}/{name}/branch/{branch}`; `POST …/tag/{rev}`, `DELETE …/tag/{tag}` | R-HF-026 | `huggingface.dataset.branch.post`, `….branch.delete`, `….tag.post`, `….tag.delete` |
| `POST datasets/{org}/{name}.git/info/lfs/objects/batch`; `PUT`, `POST …/objects/{oid}/{size}[/{part}]`, `POST …/{size}/verify` | R-HF-027, R-HF-028 | `huggingface.dataset.lfs.batch.post`, `….lfs.object.put`, `….lfs.object.post`, `….lfs.verify.post` |
| `GET api/datasets/{org}/{name}/xet-write-token/{rev}`, `…/xet-read-token/{rev}` | R-HF-029 | `huggingface.dataset.xet_write_token.get`, `….xet_read_token.get` |
| `GET`, `POST api/xet/write/datasets/{org}/{name}/{session}/…`; `GET api/xet/read/datasets/{id}/{commit}/…` | R-HF-030, R-HF-034 | `huggingface.dataset.xet_write.get`, `….xet_write.post`, `….xet_reconstruction.get`, `….xet_reconstruction_v2.get`, `….xet_xorb.get` |
| `GET datasets/{org}/{name}`, `GET datasets/{org}/{name}/commit/{commit}` | R-HF-037 | `huggingface.dataset_page.get`, `huggingface.dataset_commit_page.get` |

- Kinds of request, actions, classes, `HubTokenSpelling`, upload grants and Xet tokens are the model route's; a one-segment legacy name
  has the twins a one-segment model ID has, and a former name of a dataset redirects as a model's does (R-HF-002).
- **Shared, no twin:** `api/repos/create` and `api/repos/delete` (the body's `type` names the kind, R-HF-045), `api/validate-yaml` (its
  `repoType`), `api/whoami-v2`.
- **Still 404 `EntryNotFound`:** `api/datasets` without an ID (the Hub's list and search that `hf datasets ls` reads; `api/models` has no
  route either [V: the templates of [format.go](../../../internal/formats/huggingface/format.go)]), `info` and `parquet` (the dataset
  viewer's, Q-HF-143), `spaces/…`, `kernels/…`, `buckets/…`, a dataset's `lfs-files/duplicate`, `…/commits/…`, `…/settings` and git's
  smart HTTP.
- **A path reads one way:** no model route takes a first segment `datasets` (R-HF-002), and the twins take only that.
- **The Bastion** reads a dataset's `paths-info` with its body: its `ReadWithBody` gains `/api/datasets/{name}/paths-info/{rev}` and
  `/api/datasets/{org}/{name}/paths-info/{rev}`; the replay headers are the model's.

Acceptance criteria: the kit's route checks with examples of every twin; unit: a dataset's path matches its twin and no model route, a
write twin on a remote answers 405, `create_pr=1` 400, `api/datasets` and `info` 404 `EntryNotFound`.

### R-HF-043 · A remote of the Hub's datasets
Priority: **P2** · Covers: PKG-HF-007, PKG-HF-012, PKG-HF-013

Status: **Built** (HFDS-2, HFDS-3): the remote reads a dataset with the model's handlers and their kind (HFDS-1), and the test upstream's
datasets of R-HF-051 show it; integration `TestR_HF_043_RecordedDatasetSequencesReplay` replays the recorded sequences of `hf download`,
`load_dataset` and `HfFileSystem` (by `main`, again from the cache, streaming by ranges, by `refs/convert/parquet`) with each answer's
status, `X-Repo-Commit`, error code and range, and `TestR_HF_043_ARemoteServesTheHubsDatasets` the refs' `converts` filtered by a delivery
rule, the gated dataset read with the remote's account and refused with 403 `GatedRepo` naming the dataset without, a model and a dataset
of one ID. A dataset's file above the threshold is read by Xet as a model's since HFDS-3: `writeXetSignals` of
[xet_read.go](../../../internal/formats/huggingface/xet_read.go) names its signals and the Xet read twins answer (unit
`TestR_HF_042_ADatasetsReadsAnswerThroughItsTwins`, the kit's content cases of a remote's dataset); a remote that passes files through
serves a dataset's over HTTP only, as a model's (R-HF-033).

A remote reads a dataset as it reads a model, from its upstream's `api/datasets/{id}/…` and `datasets/{id}/resolve/{commit}/{path}`
[V-live], with R-HF-004's resolution, periods, held commits, R-REPO-079's mark and the cleanup protection; R-HF-005's one listing per commit;
R-HF-006's `HEAD` from the listing and `GET` by commit; R-HF-007's verification; R-HF-009's credentials; R-HF-010's errors; R-HF-011's
limits; the Xet reads above the threshold of R-HF-033 and R-HF-034. A screen of a dataset renews its info and refs as a model's does
(Q-REPO-627). What a dataset adds:

- **Convert refs** ([Q-HF-142](#q-hf-142--a-remote-serves-refsconvertparquet-as-a-revision-quader-converts-nothing)). The Hub writes a
  dataset's Parquet conversion on the branch `refs/convert/parquet` and names it in the refs' `converts` (`{name, ref, targetCommit}`)
  [V-live]. A client asks it as a revision, encoded (`revision/refs%2Fconvert%2Fparquet`, `resolve/refs%2Fconvert%2Fparquet/…`) [V-run];
  the remote resolves it as a branch, with the period of 600 s, and stores its commit's files by commit. The refs keep `converts` filtered
  by the delivery rules as they filter `branches` and `tags`, as a model's refs already are (`keep` of
  [handlers.go](../../../internal/formats/huggingface/handlers.go) [V]). Quader converts nothing.
- **Gated datasets** ([Q-HF-15](#q-hf-15--a-gated-model-is-read-with-the-remotes-one-hub-account); the owner's rule that a remote's
  restrictions end where the data is stored). The Hub answers a gated dataset's info and card to anyone and its data files `401 GatedRepo`
  without an account that accepted its conditions [V-live]. The remote reads them with its one Hub account; once a file is stored, Quader's
  members, visibility and permissions alone decide who reads it. Without an account that accepted, the answer is R-HF-010's 403
  `GatedRepo`, whose message names the dataset's conditions. A dataset's licence is shown on its version (R-HF-047) and enforced by
  nothing, as a model's.
- **The absences `datasets` asks for:** a `HEAD` of `{name}.py`, `.huggingface.yaml` and `dataset_infos.json` that the commit lacks answers
  404 `EntryNotFound` with `X-Repo-Commit`, which the client caches as an absence [V-run]; a dataset script in a commit is refused by
  `datasets` itself [V-doc].
- **Ranges:** `HfFileSystem` and `load_dataset(streaming=True)` read a Parquet file by ranges [V-run]; a range of a stored file is a 206
  (R-STOR-012), a range of a file not yet stored is read while it arrives (R-REPO-026), or waits for the whole file where that is staged and
  the fetch has passed the range
  ([H-2928](../repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact)).
- **Data on another host** named by the card is read by the client from there
  ([H-4302](#h-4302--a-dataset-whose-card-names-data-on-another-host-is-read-from-that-host)).
- The model check of the malware scanning
  ([R-MAL-044](../malware-scanning.md#r-mal-044--the-model-check-a-pickles-imports-the-headers-of-safetensors-and-gguf)) reads a dataset's
  files as a model's: by the file's type, whatever the kind.

Acceptance criteria (integration, `huggingfaceremote`, the test upstream's datasets of R-HF-051): `hf download`'s sequence, and
`load_dataset`'s and `HfFileSystem`'s, recorded on 2026-12-19, replayed (by `main`, again from the cache, streaming, by
`refs/convert/parquet`), each answer with its status, `X-Repo-Commit` and error code; the gated dataset read with the remote's account and
refused with 403 `GatedRepo` without; the refs' `converts` without a convert whose commit a delivery rule refuses.

### R-HF-044 · What a probe of a dataset downloads
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-007

Status: **Built** (HFDS-2): `commitProbe` of [handlers.go](../../../internal/formats/huggingface/handlers.go) hands over a dataset
commit's card alone, and nothing for a commit without one; unit `TestR_REPO_065_WhatAProbeOfHuggingFaceIs` with the twins, integration
`TestR_HF_043_ARemoteServesTheHubsDatasets` (its subtest R-HF-044, which also reads the version page's card and licence while an older copy
of the commit lacks the card, [api-and-ui.md Q-UI-2411](../api-and-ui.md#q-ui-2411--a-version-page-reads-the-readme-from-another-copy-of-the-same-content)).

The twins of R-HF-012's probes ([R-REPO-065](../repositories-and-proxy.md#r-repo-065--a-probe-starts-the-background-download-of-its-version),
[Q-HF-141](#q-hf-141--a-probe-of-a-datasets-info-downloads-its-card-alone)):

| Probe | What is downloaded |
|---|---|
| `GET`, `HEAD api/datasets/{org}/{name}` and `…/revision/{rev}` | the dataset card (R-HF-047), nothing else |
| `HEAD datasets/{org}/{name}/resolve/{rev}/{path}` | the file and the card |

`huggingface.downloadFiles` is not read for a dataset. `hf download` and `load_dataset` send a `HEAD` before the `GET` of every data file
they read [V-run], so each starts that file's download, and only the files a client reads are fetched. The bounds are R-REPO-065's.

Acceptance criteria: unit `TestR_REPO_065_WhatAProbeOfHuggingFaceIs` with the twins; integration (`huggingfaceremote`): a probe of a
dataset's info on a remote with `downloadOnProbe` stores the card and no data file, and the version's page shows the card and its
licence while another remote holds the commit first without it.

### R-HF-045 · A local dataset is created, committed and removed as a model
Priority: **P2** · Covers: PKG-HF-005, PKG-HF-015

Status: **Built** (HFDS-3): `repoTypeOf` and `repoID` of [repos.go](../../../internal/formats/huggingface/repos.go) read the body's
`type` into the package name, which every handler, LFS session, Xet token and Xet session already took; the twins act as their model
routes ([format.go](../../../internal/formats/huggingface/format.go)); migration
[00318](../../../internal/meta/postgres/migrations/00318_huggingface_datasets.sql) renames the column `model` to `package` of 1 to 202
bytes (`MaxPackageBytes` of [names.go](../../../internal/formats/huggingface/names.go)), and the port's queries
([huggingface_local.sql](../../../internal/meta/postgres/queries/huggingface_local.sql)) and methods (`LocalPackageExists`,
`LocalPackageNames`) name the package. Unit `TestR_HF_045_CreateRepoAndDeleteRepoByType`,
`TestR_HF_045_ADatasetsWritesAnswerWithItsAddresses`, `TestR_HF_045_WhatAModelHoldsOpensNoDatasetOfItsID`, `TestR_HF_029` of
[xet_test.go](../../../internal/api/dispatch/xet_test.go) (a model's Xet token 404 on its dataset's twins),
`TestR_HF_021_WriteRoutesServeTheClassesLocalAndVirtual`; the kit's change and content cases of the class local over a dataset;
integration `TestR_HF_045_ALocalDatasetIsWrittenBesideTheModelOfItsID`.

A local repository holds the datasets its clients upload as it holds models (R-HF-020 to R-HF-031, R-HF-036, R-HF-038):

- **`create_repo`** with `"type": "dataset"` creates `datasets/{organization}/{name}`, or `datasets/{username}/{name}` without an
  organization (Q-HF-73), with its first commit on `main`, and answers `{"url": "<repo URL>/datasets/{org}/{name}"}`, which the client
  parses as a dataset [V-doc: `RepoUrl`; V-run]. A `type` other than `model` or `dataset` (`space`, `kernel`) answers 400. `delete_repo`
  with `"type": "dataset"` removes the dataset; a model of the same ID stays.
- **`validate-yaml`** with `"repoType": "dataset"` answers no errors, as for a model (Q-HF-81).
- **The writes** of R-HF-042's twins act as the model's and answer with the dataset's addresses: the commit's `commitUrl`
  `<repo URL>/datasets/{org}/{name}/commit/{commit}`, the LFS links below `datasets/{org}/{name}.git/`, the `casUrl` below
  `api/xet/write/datasets/{org}/{name}/` [V-run: `hf upload --repo-type dataset` printed the `commitUrl` it was answered].
- **Bindings:** an LFS object's session (Q-HF-102), a Xet token and its session (Q-HF-109) bind the caller and the package name, so what
  was granted for a model opens no dataset of the same ID, and the reverse.
- **Refs:** `converts: []`; `refs/convert/parquet` answers 404 `RevisionNotFound`
  ([Q-HF-142](#q-hf-142--a-remote-serves-refsconvertparquet-as-a-revision-quader-converts-nothing)), so `load_dataset` reads the files the
  uploader committed.
- **Tables:** the rows of migration 00268 name the package: the column `model` of `huggingface_commits` and `huggingface_refs` becomes
  `package`, of 1 to 202 bytes (`datasets/` and R-HF-002's 193) ([Q-HF-148](#q-hf-148--the-local-tables-name-the-package-the-column-model-becomes-package-of-202-bytes)).
- Removal, the trash, restore, cleanup, the naming of a commit, the shadowing check and the claim of the first create (R-REPO-048, by the
  package name) are a model's. `NoCopy`'s sentence names a model's or a dataset's file.

Acceptance criteria: unit: `create_repo` by type, each answer's address, a Xet token of a model refused for the dataset of its ID; the kit
with the class local over a dataset; integration (`huggingfacelocal`): a dataset created and committed with a text file inline and a
binary file of 1 KiB by LFS and by Xet, read back by branch and by commit; a model and a dataset of one ID side by side; `delete_repo` of
the dataset leaves the model.

### R-HF-046 · A dataset through a virtual repository
Priority: **P2** · Covers: PKG-HF-014

Status: **Built** (HFDS-4): `resolvePackage` of [virtual.go](../../../internal/formats/huggingface/virtual.go) resolves the package name
a route names, so a dataset's claims, pins and tiers are its own and a model and the dataset of its ID resolve apart; the writes run on
the target through `onTarget`, and a 404 of the target names the dataset; the shadowing check asks for the package's document
(`PackageDocumentPath`, `api/datasets/{id}`). Unit `TestR_HF_046_ADatasetResolvesToOneMemberByItsPackageName`,
`TestR_HF_046_ADatasetsWritesThroughTheVirtualRunOnTheDeploymentTarget`, `TestR_REPO_065_WhatAProbeOfHuggingFaceIsThroughAVirtualRepository`
with a dataset's probes; integration `TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers` with the dataset's cases of
[datasets_test.go](../../../test/integration/huggingfacevirtual/datasets_test.go), the shadowing check among them: the remote's dataset
needs `manage`, the dataset of a model's ID the remote serves does not.

A virtual repository resolves a dataset to one member as it resolves a model (R-HF-035, Q-HF-79): by its package name through the claims
and pin rules, then the first local member that holds it, a remote member whose cache holds its document, the remote members' upstreams.
Every route of the request answers from that member; a write runs on the deployment target and answers with the virtual's addresses; a
probe reaches the resolving remote member. The shadowing check of a first create (R-HF-022) asks the remote members for
`api/datasets/{id}`.

Acceptance criteria: unit: a dataset over a local and a remote member, a claim that pins it to the remote; integration
(`huggingfacevirtual`): a local member's dataset and a remote member's read through the virtual, a commit through the virtual landing in
the target with the virtual's `commitUrl`.

### R-HF-047 · The dataset card and its facts
Priority: **P2** · Covers: quader-only

Status: **Built** (HFDS-5): `readCardFacts` of [card.go](../../../internal/formats/huggingface/card.go) reads a dataset's facts by its
type, `addCard` of [screens.go](../../../internal/formats/huggingface/screens.go) writes `metadata.tasks` and `metadata.sizeCategory`;
unit `TestR_HF_047_TheFactsOfADatasetCard`, `TestR_HF_047_ADatasetOfManyConfigurationsShowsItsFacts`; integration `TestR_HF_043_ARemoteServesTheHubsDatasets`' case "R-HF-044 a probe of the
dataset's info stores its card alone" reads the three facts from the probe's copy. The words **Tasks** and **Rows** of the version page
are R-HF-049's (HFDS-6).

A dataset's card is the `README.md` of its commit, held and shown as a model card (R-HF-018): every probe holds it (R-HF-044), at most
1 MiB, its body the version's README and wiki content, its relative images the commit's stored files, and the tab **Upstream** shows the
card of a dataset the remote does not hold. Of its front matter the version page's facts line shows three facts
([Q-HF-144](#q-hf-144--a-dataset-card-shows-its-licence-its-tasks-and-its-rows)), with the bounds and refusals of R-HF-019:

| Front matter | The version's member | Shown as |
|---|---|---|
| `license` (a name or a list); `other` replaced by `license_name` where the card names one | `licenses` | the licence |
| `task_categories` (a list, the first 16) | `metadata.tasks` | "Task" / "Tasks" |
| `size_categories`, its first value of the Hub's set `n<1K`, `1K<n<10K`, …, `100B<n<1T`, `n>1T`; any other value is left out | `metadata.sizeCategory` | "Rows": "fewer than 1K", "1K–10K", …, "100B–1T", "more than 1T" |

imdb's card names `other`, `text-classification` and `10K<n<100K` [V-live]. `base_model` and `pipeline_tag` are not read for a dataset;
`configs`, `dataset_info`, `language` and the rest stay out of the plain view (R-UI-067).

Acceptance criteria: unit: the three facts of the test upstream's card and of crafted front matters, a value outside the set left out, the
refusals of R-HF-019; integration (`huggingfaceremote`): the card held with the dataset's commit, its README and facts.

### R-HF-048 · The upstream catalogue's datasets
Priority: **P2** · Covers: quader-only

Status: **Built** (HFDS-4): `Search` of [catalogue.go](../../../internal/formats/huggingface/catalogue.go) with its cursor of both kinds,
`ReadLookup` of [catalogue_read.go](../../../internal/formats/huggingface/catalogue_read.go), which also reads `repo_type="dataset"`
beside a `repo_id` and a model's `hf://` path; `Package`, `VersionProbe` and `Readme`
([catalogue_card.go](../../../internal/formats/huggingface/catalogue_card.go)) take the package name. Unit
`TestR_HF_048_AHuggingFaceLookupReadsADatasetsTexts`, `TestR_HF_048_ASearchPageListsModelsThenDatasets`,
`TestR_HF_048_ADatasetsVersionsProbeAndCardAreReadUpstream`; the kit's check 22 over the Hub's searches for `imdb`, recorded on
2026-12-19 (`testdata/catalogue/search-*`).

The catalogue of a remote ([R-CUR-007](../remote-curation.md), R-CUR-028, R-CUR-029) knows datasets
([Q-HF-147](#q-hf-147--the-catalogue-looks-datasets-up-and-searches-models-and-datasets-together)):

- **Lookup** reads as the dataset `datasets/{org}/{name}`: its page on the Hub (`huggingface.co/datasets/{org}/{name}`, with
  `/tree/{rev}`, `/blob/{rev}/…` or `/resolve/{rev}/…`, `{rev}` the version), `hf download {org}/{name} --repo-type dataset` and
  `huggingface-cli download` with it (`--revision` the version), a line of Python with `load_dataset("{org}/{name}")`,
  `hf://datasets/{org}/{name}` and `datasets/{org}/{name}` as typed. A gated dataset whose refs answer 401 is shown by the head commit its
  info names, as a gated model ([Q-CUR-294](../remote-curation.md#q-cur-294--a-gated-model-is-shown-by-its-head-where-its-refs-are-refused)).
- **Search** asks the Hub's search of models and of datasets for each page (`api/models?search=`, `api/datasets?search=` [V-live]) and
  lists the models, then the datasets by their package names; while both go on each asks for half the page, the models the larger half,
  and once one has ended the other asks for the whole page
  ([Q-HF-151](#q-hf-151--a-search-page-asks-each-kind-for-half-of-it)); a kind whose search the upstream answers `404` has ended, so a
  Hub-compatible upstream without datasets searches its models alone and one without models' search fills the page with datasets, while
  a `404` of both and any other failure fail the search (unit `TestR_HF_048_ASearchOfAKindTheUpstreamLacksHasEnded`); the page's cursor
  carries both of the Hub's cursors; private and
  disabled entries are left out as today ([catalogue.go](../../../internal/formats/huggingface/catalogue.go) `Search` [V]).
- A dataset's versions, its version probe and the card of a dataset the remote does not hold read `api/datasets/…` and
  `datasets/{id}/resolve/{commit}/README.md` as a model's do.

Acceptance criteria: unit: the lookup's texts of a dataset, a model's page still read as the model; a search page over a recorded model
and dataset answer, its cursor to the next page of each; the card of a dataset not held read at its commit.

### R-HF-049 · Screens of a dataset
Priority: **P2** · Covers: PKG-HF-001

Status: **Built** (HFDS-6): `isDataset`, `hubId`, `hubKind` and `rowsText` of
[model-commit.ts](../../../web/src/app/views/packages/model-commit.ts), `refName` of
[commit-name.ts](../../../web/src/app/views/packages/commit-name.ts), the words of the package's, the version's and the tab
**Upstream**'s pages, the choice of [huggingface-upload-dialog.ts](../../../web/src/app/features/repositories/content/huggingface-upload-dialog.ts)
and a dataset's addresses in [huggingface-api.ts](../../../web/src/app/api/huggingface-api.ts); the server names a convert's commit by
its ref, `refsFrom` of [screens.go](../../../internal/formats/huggingface/screens.go) (unit
`TestR_HF_049_ADatasetsConvertRefNamesItsCommit`). A repository's content says "Models and datasets", "Model or dataset"
([content-shape.ts](../../../web/src/app/views/repositories/content-shape.ts)). Web unit: `model-commit.spec.ts`, `commit-name.spec.ts`,
`package-detail.spec.ts`, `package-version.spec.ts`, `upstream-docs.spec.ts`, `huggingface-upload-dialog.spec.ts`,
`huggingface-api.spec.ts`, `repository-content.spec.ts`; renders `package-huggingface-dataset`, `package-version-huggingface-dataset-card`,
`package-version-huggingface-dataset-convert`, the state `dataset` of `repository-huggingface-upload` and `repository-huggingface`,
against the seed's dataset `acme/support-tickets` of [models.ts](../../../web/e2e/renders/models.ts).

By the owner's product rules ("simple by default, details on demand", R-UI-067; a hash is a detail, R-UI-283):

- A dataset is a package named `datasets/{org}/{name}`. The web reads the kind from that name, which no model's has
  ([Q-HF-145](#q-hf-145--the-screens-read-a-packages-kind-from-its-name)), and says "dataset" where a model's pages say "model": the tab
  **Dataset card**, "Dataset card of main", "This dataset has no dataset card to show.", "This commit has no dataset card to show.".
- A dataset's page and a commit's page are a model's (R-HF-014, R-HF-037): commits named by their branches and tags, newest first by date,
  the size held, the tab **Files**; a commit a convert ref names is named by the convert ("parquet conversion"), its hash in **Details**.
- The facts line holds the licence, **Tasks** and **Rows** (R-HF-047).
- **Upload files** asks first whether the files are a **Model** or a **Dataset**, with **Model** chosen, then the ID, the branch and the
  summary ([Q-HF-150](#q-hf-150--the-upload-dialog-asks-for-a-model-or-a-dataset-with-model-chosen)).
- The creation form gains nothing: no setting is a dataset's.

Acceptance criteria: web unit tests of the kind, the words and the upload's choice; renders in both schemes, wide and narrow: a dataset's
page and its commit's page with the card, a convert commit in the list, the setup with the client `datasets`, against the seed's dataset
of two commits on `main` and its convert ref.

### R-HF-050 · Client setup and the guide for datasets
Priority: **P2** · Covers: PKG-HF-008

Status: **Built** (HFDS-6): the client `ClientDatasets` of [format.go](../../../internal/formats/huggingface/format.go), the snippets of
[setup.go](../../../internal/formats/huggingface/setup.go) and the guide's sections ([guide/](../../../internal/formats/huggingface/guide/));
the web's client and captions in [clients.ts](../../../web/src/app/features/setup/clients.ts), a version's commands by its Hub ID and
kind ([Q-HF-152](#q-hf-152--a-datasets-commands-name-it-by-its-hub-id-and-the-kind-dataset)) in
[version-command.ts](../../../web/src/app/views/packages/version-command.ts). Unit `TestR_HF_050_TheSnippetsOfDatasetsInEveryClass`,
`TestR_HF_050_ADatasetsVersionIsInstalledByItsIDAndItsKind` ([setup_huggingface_test.go](../../../internal/api/v1/setup_huggingface_test.go)),
`TestR_API_053_EveryFormatNamesItsClients`, kit check 8; web unit `clients.spec.ts`, `version-command.spec.ts`; renders
`setup-huggingface-datasets`, `setup-huggingface-datasets-local`, `setup-huggingface-datasets-virtual`. Not verified: `push_to_hub`
against Quader; no test runs the library `datasets` ([Q-HF-149](#q-hf-149--the-e2e-set-reads-datasets-with-hf-and-hffilesystem-and-datasets-is-replayed-at-the-integration-tier)).

The client `datasets` joins `hf` and llama.cpp ([Q-HF-146](#q-hf-146--the-setup-offers-the-client-datasets)):

| Client | Snippet |
|---|---|
| `datasets` | `export HF_ENDPOINT=<repo URL>` without a trailing slash and `HF_TOKEN` as R-HF-013's; in the script `load_data.py` (language `python`, coloured as Python, R-UI-121) `load_dataset("<org>/<name>")`: a remote's example a dataset of the Hub (`stanfordnlp/imdb`), a local or a virtual repository's `acme/my-dataset`; publish (local, virtual): `dataset.push_to_hub("acme/my-dataset")` in `push_data.py` |
| `hf` | as R-HF-013; the guide adds `hf download --repo-type dataset <org>/<name>` and, for a local or a virtual repository, `hf upload --repo-type dataset acme/my-dataset ./data` |

- `datasets` keeps a trailing slash of `HF_ENDPOINT` and adds `/datasets/…` to it [V-doc], so the snippet writes none, as R-HF-013's.
- The guide's sections name both kinds (what the repository holds; "Download a model or a dataset"; "Upload a model or a dataset") and,
  under troubleshooting, the viewer's request `load_dataset` sends with the token
  ([H-4300](#h-4300--load_dataset-sends-the-readers-token-to-datasets-server-and-quaders-host)) and that `hf datasets parquet` asks the
  Hub ([H-4301](#h-4301--hf-datasets-parquet-sends-the-readers-quader-token-to-the-hubs-viewer)), and that `refs/convert/parquet` exists
  in a remote only.

Acceptance criteria: kit check 8 (templates and guide); `TestR_API_053_EveryFormatNamesItsClients` names `hf`, `datasets` and
`llama.cpp`; unit: every snippet of the three classes.

### R-HF-051 · The tests of datasets
Priority: **P2** · Covers: quader-only

Status: **Built** (HFDS-2 to HFDS-7): the test upstream's datasets (unit `TestR_HF_051_TheStubsDatasets` of
[test/hfstub](../../../test/hfstub/stub_test.go)), the cases of `huggingfaceremote` (R-HF-043, R-HF-044), the local's unit, kit and
`huggingfacelocal` cases (R-HF-045), the virtual's unit and `huggingfacevirtual` cases (R-HF-046), the card's and the catalogue's unit
cases (R-HF-047, R-HF-048), and the e2e case `TestHuggingFace_R_HF_051_HfReadsADatasetAndUploadsOne`
([huggingface_datasets_test.go](../../../test/e2e/huggingface_datasets_test.go), HFDS-7; 9.0 s, up to 18 s under load,
[test-cost.md](../../developer/test-cost.md#68-what-the-hugging-face-datasets-client-case-adds-hfds-7-2026-12-19)); its two
`hf download` lines are the setup's for the kind dataset (`hf.install.dataset`, `hf.install.dataset.local`), as R-HF-001's are the
model's, so a change of the snippet is what the client runs (HFDS-FOLLOW; 10.4 s with the two reads,
[test-cost.md](../../developer/test-cost.md#72-what-a-commands-buttons-name-pythons-colours-the-panels-height-and-the-dataset-cases-commands-add-hfds-follow-2026-12-19)). The web unit tests and the renders of R-HF-049 and
R-HF-050 (HFDS-6).

Each behaviour once, at the cheapest tier that shows it; payloads of bytes; seconds estimated [I] until the packages measure them in
[test-cost.md](../../developer/test-cost.md):

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit (`internal/formats/huggingface`, `internal/formatdata/huggingface`) | names and paths, the twins, the upstream's URLs, the probes, the card's facts, the catalogue's texts and search, `create_repo` by type, the bindings | fixtures of bytes | under 0.5 more for the packages |
| Kit | the twins' examples, the class local over a dataset | fixtures | under 0.1 |
| Test upstream `test/hfstub` | the dataset `t/tickets` (a card with the three facts; two Parquet files of 825 and 777 bytes on `main`; the convert ref `refs/convert/parquet` with `default/train/0000.parquet` and `default/test/0000.parquet`, as the recorded run's), the gated dataset `t/gated-tickets`, the model `t/tickets` of the dataset's ID | generated in code; the Parquet bytes a constant of under 2 KB, made once with pyarrow 26.0.1 | 0.04 |
| Integration `huggingfaceremote` | R-HF-040, R-HF-043, R-HF-044, R-HF-047; the recorded sequences of `hf download`, `load_dataset` and `HfFileSystem` replayed as transformers' are ([sequences_test.go](../../../test/integration/huggingfaceremote/sequences_test.go)) | the test upstream's datasets | 5.4 to 7.5 more (HFDS-2, measured) |
| Integration `huggingfacelocal` | R-HF-045 | a text file and a binary file of 1 KiB by LFS; the recorded Xet xorb of 51 KiB and shard of 1 KiB | 3.1 to 3.8 more (HFDS-3, measured) |
| Integration `huggingfacevirtual` | R-HF-046 | the same | about 1.5 more |
| e2e set `huggingface` | one case: `hf download --repo-type dataset t/tickets` through the private remote, again from the client's cache, and with `--revision refs/convert/parquet`; `HfFileSystem` reads a Parquet file's first four bytes (`PAR1`) by a range; `hf upload --repo-type dataset` of one file into the local repository and its `hf download` through the virtual | the test upstream's dataset; one file of 1 KiB | 9.0 more for the set, up to 18 under load (HFDS-7, measured) |
| Renders | R-HF-049, R-HF-050: `package-huggingface-dataset`, `package-version-huggingface-dataset-card` with the tab `datasets` of its panel, `package-version-huggingface-dataset-convert`, the state `dataset` of `repository-huggingface-upload`, `setup-huggingface-datasets` of each class; the manual's shot `huggingface-dataset` | the seed's dataset `acme/support-tickets` of the renders' stub Hub: two commits on `main`, the convert ref, files of bytes | 6 screens, 12 states, 72 pictures; 22 s of render tests locally (HFDS-6, measured) |
| Web unit | the kind, the words, the upload's choice: 12 tests | the fake's dataset of three commits | 0.25 (HFDS-6, measured) |

- No client image gains the library `datasets`
  ([Q-HF-149](#q-hf-149--the-e2e-set-reads-datasets-with-hf-and-hffilesystem-and-datasets-is-replayed-at-the-integration-tier)): its
  requests, recorded with `datasets` 5.2.0 on 2026-12-19 against a stand-in that answered as this page specifies [V-run], are replayed in
  `huggingfaceremote`.
- With 25 formats nothing changes for another format: the cases stay in the format's own areas and its own leg, which no shared push
  starts, and the leg's images are unchanged.

Acceptance criteria: the rows above; the format's section of test-cost.md with the measured seconds.

## Test plan

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit (`internal/formats/huggingface`) | grammar, routes, listing merge and filtering, `HEAD` headers, git blob digest, error mapping, probes, the card's front matter and facts, the cleanup protection | JSON fixtures of a few KB; two recorded cards of 4.9 and 17 KB | 50 package seconds |
| Kit (`formattest.Run`, `FuzzMatch`) | the checks of R-ARCH-010 with the format's fixtures: routes, catalogue (check 22), held (check 24), error shape (check 19) | fixtures | 0.5 |
| Unit and kit, the class local (FC-11) | R-HF-020's reads and digests, R-HF-021's write routes and their 501, R-HF-036's removal of a commit; the kit with the class local beside remote | the kit's twin; files of 2 to 127 bytes | under 0.1 [V] |
| Integration (`test/integration/huggingfacelocal`) | R-HF-020: the read routes over two commits seeded through the item store and the data port, by branch, tag and commit | four files of a few dozen bytes | 3.4 to 6.8 for the package [V], weight 7 |
| Unit and integration, the class virtual (FC-18; `test/integration/huggingfacevirtual`) | R-HF-035: the resolution over a local and a remote member, a pin to the remote, the writes on the target and their addresses, the probe; R-HF-022's shadowing check; over HTTP a commit through the virtual, a remote's model read through it, a create a remote serves refused to `deploy` and audited for `manage` | the kit's twin; files of a few bytes | unit under 10 ms; the package 3.7 [V], weight 5 |
| Integration (`test/integration/huggingfaceremote`, shard c) | R-HF-001, R-HF-004 to R-HF-011, R-HF-018 against the stack and `hfstub` in process, a cleanup rule that keeps `main`'s commit | bytes to KB; one declared size of 49 GB, 128 KiB streamed | 80; 15 measured [V] |
| e2e (`e2e (huggingface)`) | `hf download` (snapshot and one file, a second run from the client's cache), llama.cpp `-hf` of a GGUF, each on a private remote with the snippet's `HF_TOKEN`; L3's case of R-HF-039 (FC-20, 10.9 to 11.5 s more); the dataset case of R-HF-051 (HFDS-7, 9.0 s more, up to 18 s under load) | four files of 1.5 KB, one GGUF of 112 bytes; L3's files of a few KiB and one of 2 MiB; the stub's dataset and one file of 1 KiB | the set 9 to 10 s (20.6 to 21.4 s with L3's case, 28.3 s with the dataset's), the step 1 to 2 minutes, the leg 3.8 to 4.7 minutes locally [V]; the leg about 9 minutes in CI and in the nightly [I] |
| Renders | creation form, model page, version page with its card, setup | one model of three commits | 40 tests |

L3 adds R-HF-039's rows, measured: under 1 unit package second, about 20 integration seconds in two new areas and one existing, 11
seconds in the format's own e2e set, and about 8 renders; no other format's leg gains a second.

Datasets add R-HF-051's rows, estimated [I] where no package measured them: under 0.5 unit package seconds, about 7.5 integration
seconds in the three existing areas, 9 seconds in the format's own e2e set with its images unchanged (measured), and about 6
renders; no other format's leg gains a second.

## Catalog coverage

| Entry | Priority | Where |
|---|---|---|
| PKG-HF-001 | P2 | the classes `remote` (R-HF-001) and `local` (R-HF-020); `virtual` (R-HF-035) in L3; datasets in every class (R-HF-040, R-HF-049) |
| PKG-HF-002 | P2 | R-HF-001 |
| PKG-HF-003 | P2 | R-HF-009 |
| PKG-HF-004 | P2 | R-HF-002; a dataset's names R-HF-041 |
| PKG-HF-005 | P2 | L3: R-HF-020 to R-HF-031, R-HF-036; datasets R-HF-040 (in part), R-HF-045; no layout of the catalog's companion tool |
| PKG-HF-006 | P2 | R-HF-003 to R-HF-005, R-HF-012; a dataset's R-HF-042, R-HF-044 |
| PKG-HF-007 | P2 | R-HF-006, R-HF-007, R-HF-011; above 50 GB by Xet in L3 (R-HF-033, R-HF-034), and through a virtual too (R-HF-035), unlike the catalog; a dataset's R-HF-042 to R-HF-044 |
| PKG-HF-008 | P2 | R-HF-013, without the catalog's timeouts (Q-HF-13); the client `datasets` R-HF-050 |
| PKG-HF-009 | P2 | R-HF-002: storage by commit; a dataset's R-HF-041 |
| PKG-HF-010, PKG-HF-011 | Later | not offered: another product's older layout; Quader has no such content to import |
| PKG-HF-012 | P2 | R-HF-001, R-HF-004, R-HF-011; any Hub-compatible upstream, not `huggingface.co` alone; datasets R-HF-040, R-HF-043, data on another host not kept (H-4302) |
| PKG-HF-013 | P2 | R-HF-009; a gated or private dataset R-HF-043 |
| PKG-HF-014 | P2 | L3: R-HF-035; a dataset R-HF-046 |
| PKG-HF-015 | P2 | L1 sends no Xet signal (R-HF-008); L3 writes by Xet (R-HF-029 to R-HF-032) and reads above the threshold (R-HF-033, R-HF-034); a dataset's R-HF-045 |
| PKG-HF-016 | P2 | not offered: the catalog's companion tool is another product's |
| PKG-HF-017 | P2 | [malware-scanning.md](../malware-scanning.md) R-MAL-044: a model check of Quader's own whose verdict counts under the switch (Q-HF-16); a dataset's files by the same check (R-HF-043), unlike the catalog |
| PKG-HF-018 | P2 | R-HF-003 (the read endpoints); R-HF-021 (the write endpoints of L3); a dataset's twins R-HF-042 |

## Changes to other pages

Made in this change: R-REPO-078, Q-REPO-510 to Q-REPO-513, H-2927 and H-2928 ([repositories-and-proxy.md](../repositories-and-proxy.md)),
R-STOR-114, Q-STOR-700, Q-STOR-701 and H-2926 ([storage.md](../storage.md)), H-2929 ([malware-scanning.md](../malware-scanning.md)), the
row and the protocol line of this page in [spec/README.md](../README.md). Made by the packages that build L1 (the plan's checklist): the
format's row in R-OPS-049's table, in R-REPO-062's preset table and R-REPO-066's list of presets, in R-REPO-065's probe table, in
R-SIG-063's table, R-ARCH-003's tree line, and the catalog fact `DefaultMaxArtifactBytes` beside `DefaultMetadataTTLSeconds` (Q-HF-11).

L3, made in its specification (package FC-10): [security/huggingface.md](../../security/huggingface.md) and its row in
[security/README.md](../../security/README.md), this page among R-STOR-117's users ([storage.md](../storage.md)), [ADR-486](../../decisions.md#adr-486--the-urls-a-hugging-face-client-calls-without-its-credential-take-an-upload-grant-or-a-xet-token).
Made by the packages that build it:

| Page | Change | Package |
|---|---|---|
| [architecture.md](../architecture.md) R-ARCH-008 | `Route.UploadGrant`, `Host.UploadGrants` and the held session's methods of `UploadSessions` (made by FC-13); `Route.XetToken`, `Host.XetTokens` and `RegistryTokenGrant` allowed on a `XetToken` route outside `v2/` (made by FC-17); `UploadSessions.FindBound` and `Read`, `GroupedBinding`, `BindingPackage` (made by FC-15) | FC-13, FC-15, FC-17, made |
| [endpoints.md](../endpoints.md) R-EP-021, R-EP-023 | the upload grant beside the download grant (made by FC-13); a Xet token's request gets a grant for the xorb link | FC-13, made; FC-17 |
| [storage.md](../storage.md) R-STOR-011, R-STOR-117 | the session held for a later commit (ADR-537); this page among R-STOR-117's built users (made by FC-13); the grouped binding, `FindBound` and `Read` (ADR-541, made by FC-15) | FC-13, FC-15, made |
| [formats/oci.md](oci.md) R-OCI-005, [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-001 | the registry token's kind Xet (claim `x`), accepted only on `XetToken` routes, made by FC-17 and written down with FC-15's `push` | FC-15, made |
| [storage.md](../storage.md) Q-STOR-741 | Hugging Face declares `NoCopy` for its commits, no longer for "no local class" | FC-11, made |
| [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-078 | the format's classes (made by FC-11); the catalog fact `DefaultMaxArtifactBytes` 161,061,273,600 | FC-11, FC-16 |

Datasets, made in their specification (2026-12-19): R-REPO-065's row of the format names a dataset's probes
([repositories-and-proxy.md](../repositories-and-proxy.md)); the route and index rows of this page in [spec/README.md](../README.md).
Made by the packages that build them ([huggingface-datasets-plan.md](../../projektplan/plans/huggingface-datasets-plan.md)):

| Page | Change | Package |
|---|---|---|
| [security/huggingface.md](../../security/huggingface.md) | the package name in a write's bindings; H-4300 and H-4301 named where the setup is | HFDS-3, HFDS-6, made |
| [developer/test-cost.md](../../developer/test-cost.md), [developer/e2e.md](../../developer/e2e.md) | the seconds of R-HF-051's rows; the dataset case of the set `huggingface` | HFDS-7 |
| the manual's page [hugging-face.md](../../manual/formats/hugging-face.md) | datasets: download, upload, `load_dataset` | HFDS-6, made |

## Deferred

Spaces, kernels and storage buckets (`spaces/…`, `kernels/…`, `buckets/…`); the dataset viewer's API and a conversion of a local
dataset to Parquet ([Q-HF-142](#q-hf-142--a-remote-serves-refsconvertparquet-as-a-revision-quader-converts-nothing),
[Q-HF-143](#q-hf-143--the-dataset-viewers-api-is-not-offered)); the Hub's list and search of datasets below the repository URL
(`api/datasets`, `hf datasets ls`, R-HF-042); what L3 does not offer
([Q-HF-81](#q-hf-81--what-l3-does-not-offer-pull-requests-git-copies-from-another-repository-the-cards-check)). Ollama's view of the Hub (`hf.co/{org}/{name}:{quant}`) is not this format's: it is an
Ollama remote of the preset `huggingface-gguf` ([formats/ollama.md](ollama.md) R-OLL-014, Q-HF-59). Later: a remote's link of an unchanged file of a new commit to the stored one by its SHA-256 (Q-HF-6).

## Security notes

- The remote's Hub token is a read token of one account; every reader of the remote reads what that account may, a gated model that
  account accepted included: once a file is stored, Quader's permissions alone decide who reads it (R-HF-009, Q-HF-15).
- No client credential leaves Quader: Quader redirects a client only within the repository it asked, from a former name to the current
  one, and the upstream's token never reaches the CDN (R-HF-002, R-HF-009).
- A Quader token in the Hub's spelling (`hf_qdr…`) is the same secret as the token: it opens what the token opens, on this format's
  routes only, and a Hub-style secret scanner flags it as a Hub token; the scanner pattern of R-AUTH-022 names both spellings (Q-HF-49).
- Every file is verified against its commit's listing before a client receives its last byte (R-HF-007), a file in git by a SHA-1 that
  detects a collision attack (Q-HF-25990); the listing itself is trusted as the upstream sent it over TLS, as every remote's metadata is
  (R-REPO-041).
- A model card is the upstream's content: its body goes through the README renderer and sanitizer, its front matter is walked as a
  bounded node tree without anchors, aliases or tags, and only three short facts leave it (R-HF-018, R-HF-019).
- Weight files in pickle form can carry code that runs when they are loaded; the model check of the malware scanning reads every
  import and finds one that is malicious: one that runs a program or code, unpickles a further pickle, opens the network or touches the
  file system ([R-MAL-044](../malware-scanning.md#r-mal-044--the-model-check-a-pickles-imports-the-headers-of-safetensors-and-gguf)). It
  judges a GGUF file's chat template, a NumPy file's objects and a Keras file's layers too. A
  training checkpoint's own classes (transformers' `TrainingArguments`, a scikit-learn estimator) are no malware: they are shown as the
  verdict's detail.
- L3's write path, its tokens, grants and bounds are a perspective of their own:
  [security/huggingface.md](../../security/huggingface.md). In short: only `deploy` on a model's path writes it; a Xet token opens one
  model of one repository, `pull` or `push`, for 900 s; an upload URL works without the client's credential until its session ends, and
  the SHA-256 of every file decides its integrity; no route tells a caller what is stored outside its own model and uploads (Q-HF-65).
- Datasets add no credential and no route of another kind: a gated dataset is read with the remote's one account and, once
  stored, read by Quader's permissions alone (R-HF-043, Q-HF-15); an LFS session and a Xet token bind the package name, so a grant for a
  model opens no dataset of the same ID (R-HF-045). Two clients send the reader's token where Quader does not answer: `load_dataset` to
  `datasets-server.` and Quader's host ([H-4300](#h-4300--load_dataset-sends-the-readers-token-to-datasets-server-and-quaders-host)), and
  `hf datasets parquet` to the Hub's viewer ([H-4301](#h-4301--hf-datasets-parquet-sends-the-readers-quader-token-to-the-hubs-viewer)).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects, except
[Q-HF-78](#q-hf-78--a-local-commits-files-are-items-of-the-commit), which is open for the owner and written with its recommended option.

### Q-HF-1 · One format `huggingface` at `/api/huggingface/`, on the page `formats/huggingface.md` with the prefix `R-HF`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `huggingface`, display name "Hugging Face" (chosen) | `/api/huggingface/<project>/<repo>` | Names the protocol's origin in full; the catalog page's name | A longer URL in `HF_ENDPOINT` |
| (b) `hf` | `/api/hf/<project>/<repo>` | The ecosystem's own short form (`hf`, `HF_*`, `hf.co`) | Unclear to a reader who does not know the abbreviation; the ID is read in lists and metrics |

**Choice:** (a).

**Rationale:** the ID is read in the format list, the metrics and the URL by people who choose a format, not only by those who know the
CLI; the URL is pasted once into a variable.

**Applied in the spec:** R-HF-001; [spec/README.md](../README.md).

### Q-HF-2 · L1 builds the class `remote` for models; local, virtual, datasets and Xet are L3

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Remote, models only (chosen) | The read path of block L's row L1 | What FULL.md's L1 names; every L1 client downloads | No push of a team's own models before L3 |
| (b) Remote and local | Uploads too | Teams keep fine-tuned models | Uploads go through Xet whenever `hf_xet` is installed (§2.3): without Xet every uploader must set `HF_HUB_DISABLE_XET=1` |

**Choice:** (a). Nothing in L1 forecloses (b): commits, listings and ETags come from stored per-commit documents that a local repository
can write itself.

**Applied in the spec:** R-HF-001, [Deferred](#deferred), [Catalog coverage](#catalog-coverage).

**Revised** on 2026-12-13 (package FC-10 of the formats completion plan): L3 specifies (b) and the class `virtual` (R-HF-020 to
R-HF-039); datasets stay deferred. **Revised** on 2026-12-19 by
[Q-HF-137](#q-hf-137--a-dataset-is-a-second-repository-type-of-the-format-huggingface-on-this-page-and-at-the-same-endpoint): datasets are
specified in every class (R-HF-040 to R-HF-051).

### Q-HF-3 · The repository URL is the client's endpoint, with a path, and L1 binds no host root

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `HF_ENDPOINT=<base>/api/huggingface/<project>/<repo>` (chosen) | The clients build every URL below the endpoint | `huggingface_hub` and llama.cpp take a path [V-code]; every repository on one host | — |
| (b) A host-root binding (`HF_ENDPOINT=https://hf.quader.example.com`) | A host per repository, routes from `/` | Ollama's `hf.co` view needs it (L2) | The format's root routes (`/{org}/{name}/resolve/…`) are no literal patterns of R-EP-006's bound hosts; a dispatcher change for no L1 client |

**Choice:** (a). The upstream test probes the upstream URL itself (an empty probe path): the probe path cannot carry a query [V: `probeURL`],
`api/whoami-v2` would report `login_required` for every remote without a token, and a wrong token shows at the first request as
`upstream_auth_failed`.

**Applied in the spec:** R-HF-001, R-HF-013; [Deferred](#deferred). Ollama's view needs no binding of this format
([Q-HF-59](#q-hf-59--ollamas-view-of-the-hub-is-an-ollama-remote-not-a-binding-of-this-format)).

### Q-HF-4 · No Xet: every Xet signal is removed, and files over 50 GB stay out of reach

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Remove every signal; plain HTTP for every client (chosen) | Headers rewritten, `xetHash` dropped, `xet-read-token` 404 | The client falls back by itself [V-code]; no client setting | Files over 50 GB fail in `huggingface_hub` (H-2921) |
| (b) Pass the Xet signals through | Clients fetch xorbs from the Hub's CAS directly | Files over 50 GB work | Nothing is cached or verified by Quader; the client needs the Hub's network |
| (c) Implement Xet's read side | `xet-read-token`, reconstructions, xorb ranges at Quader | Every size | A second protocol with its own hashing; L3 by FULL.md |

**Choice:** (a).

**Applied in the spec:** R-HF-005, R-HF-006, R-HF-008.

**Revised** on 2026-12-13 (package FC-10): L3 builds (c) above the client's 50 GB alone, with xorbs synthesized from the stored file and
no hashing of Xet's own ([Q-HF-67](#q-hf-67--xet-reads-serve-xorbs-synthesized-from-the-stored-file-without-a-chunk-index)); below the
threshold (a) stands, and no upstream signal passes in any level.

### Q-HF-5 · A branch or tag resolves by a stored model info for 600 s; everything a commit addresses is immutable

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 600 s for a name, never expiring for a commit (chosen) | The model info of a branch is a metadata document; a commit's documents and files are kept | A moved branch shows within ten minutes; the period of the other formats' indexes (Debian 600 s); commits cost no request again | Up to ten minutes behind the Hub |
| (b) 7,200 s, the catalog's period | Fewer upstream requests | — | Two hours behind a fix pushed to `main` |
| (c) Ask the upstream on every request | Always current | — | One API request per client request against the anonymous limit of 500 per five minutes per address (§2.5) |

**Choice:** (a). The model info and the `X-Repo-Commit` come from one stored document, so a client never sees two commits within one
period; a commit the upstream no longer has stays served while its files are held (Q-REPO-494).

**Applied in the spec:** R-HF-001, R-HF-002, R-HF-004.

### Q-HF-6 · Files are stored by commit; a file unchanged in a new commit is fetched again in L1

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `models/{org}/{name}/{commit}/{path}`; an unchanged file of a new commit is transferred again, stored once by its content address (chosen) | No index of digests | Simple; the blob store keeps one copy (R-STOR-005); a client that holds the blob sends no `GET` [V-code] | A fresh client of a new commit makes the remote transfer its weights once more |
| (b) The same paths, an unchanged file linked by `SharedContent` from the commit before | No second transfer | Saves the transfer | A data port of (commit, path, oid) for the lookup; built when the cost is measured |
| (c) Paths by revision name (`…/main/…`) | The catalog's layout | — | A moved branch would replace stored bytes; immutable content becomes mutable |

**Choice:** (a), with (b) deferred.

**Applied in the spec:** R-HF-002, [Deferred](#deferred).

### Q-HF-7 · Quader answers `HEAD` of `resolve` from the listing and never forwards it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) From the commit's listing (chosen) | Headers built by the format | Answers at once, also for a file not yet stored; `ETag` and `X-Linked-Etag` agree, which llama.cpp needs [V-read]; one listing serves every file | The listing must be fetched first (one paged request per commit) |
| (b) Forward the upstream's `HEAD` (R-REPO-025's rule for a miss) | The engine copies a few headers | No listing needed | The engine follows the redirect to the CDN, whose `ETag` is the Xet hash [V-live]; `X-Repo-Commit` and `X-Linked-*` are not copied; a resolver request per file |

**Choice:** (a).

**Applied in the spec:** R-HF-006.

### Q-HF-8 · A commit's listing is fetched whole, stored once and served in one page while it fits one

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) All pages merged into one document, served in one page while it fits one (chosen) | `tree` and `paths-info` answered from it | llama.cpp reads only the first page and finds its file in a large repository; one document per commit | A repository of many files costs memory once (bounded, R-HF-016) |
| (b) Pages stored and served as the upstream pages them | `Link` rewritten to Quader | Mirrors the Hub | llama.cpp misses files beyond page one; the cursor is the Hub's |

**Choice:** (a). What does not fit one page is answered in pages of Quader's own
([Q-HF-40760](#q-hf-40760--a-tree-longer-than-one-page-of-a-remote-is-answered-in-pages)).

**Applied in the spec:** R-HF-005.

### Q-HF-9 · Every file is verified: LFS files by SHA-256, git files by their git blob SHA-1

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Always verified (chosen) | `ChecksumAlwaysVerified`; the git digest in `InspectFill` | The listing of a commit addresses its files; neither client checks a digest [V-code, V-read] | — |
| (b) By `integrity.checksumPolicy` | `ignore` possible | — | A digest the address names is always verified (R-REPO-041) |

**Choice:** (a).

**Applied in the spec:** R-HF-001, R-HF-007.

### Q-HF-10 · Errors in the Hub's shape; an upstream refusal the format reads is its own answer

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `{"error"}` (the `npm` shape) with `X-Error-Code` and `X-Error-Message`; `RepoNotFound` and `GatedRepo` of the upstream read by the format (chosen) | The client raises its typed errors | `huggingface_hub` raises `RepositoryNotFoundError`, `GatedRepoError`, caches `EntryNotFound` [V-code]; no new shape for a Bastion | Needs R-REPO-078 rule 3 |
| (b) Problem details | Quader's default | No format code | The client raises a generic HTTP error; an absent optional file is not cached as absent, so every load asks again |

**Choice:** (a). The engine's rate-limit refusal is answered 429 with a `RateLimit` field because that is what the client waits for [V-code].

**Applied in the spec:** R-HF-010.

### Q-HF-11 · A remote's artifact limit is 50 GB, the client's own limit, as a value in the field

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 50,000,000,000 for a new remote of the format (chosen) | A catalog fact `DefaultMaxArtifactBytes` that a create without the member stores, as the cache periods are stored | A 70B model's GGUF of 40 GB works without a setting; the limit no client can exceed anyway | The spool must hold it (R-STOR-114 names the value to raise) |
| (b) The system value (10 GiB) | Nothing new | — | A 13B model in 16 bits fails on the first use, with an error about a limit the plain user never set |

**Choice:** (a).

**Applied in the spec:** R-HF-001, R-HF-011; the catalog fact and its storing in [R-REPO-040](../repositories-and-proxy.md#r-repo-040--size-and-concurrency-limits) (built, HF-1; the format declares its value when it registers).

**Revised** on 2026-12-13 (package FC-10): with Xet reads the value becomes 161,061,273,600 (150 GiB), the most an upload session and a
staged fill hold at the default part size
([Q-HF-68](#q-hf-68--xet-reads-start-at-the-clients-50-gb-and-a-new-repository-holds-150-gib)).

### Q-HF-12 · The model info of one revision and a `HEAD` of one file are the probes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Model info → the files of `downloadFiles`; `HEAD` of `resolve` → the file (chosen) | A per-repository list, as OCI's platforms (R-REPO-065) | The owner's rule (a request that names one version or file); the list keeps a probe from fetching every quantisation of a GGUF repository | A client that fetches right after its probe meets the background download (R-REPO-078 rule 1 makes it yield) |
| (b) Every file of the commit | No setting | Simplest | A GGUF repository holds 20 quantisations of 5 to 50 GB each |
| (c) The tree as a probe too | More triggers | — | A client reads the tree to choose among files, as npm reads a packument |

**Choice:** (a), the value in the field `*.json, *.safetensors, *.txt, *.model, *.jinja`: what `from_pretrained` reads of a
safetensors model at its top level.

**Applied in the spec:** R-HF-012.

### Q-HF-13 · The setup names the endpoint and the token, no timeouts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `HF_ENDPOINT` (llama.cpp: `MODEL_ENDPOINT`) and `HF_TOKEN` (chosen) | Two lines | Quader answers a `HEAD` at once and streams a fill (R-HF-006, R-REPO-078), so the client's timeouts hold | A wait behind another client's fetch can still exceed them (H-2927) |
| (b) Also `HF_HUB_ETAG_TIMEOUT=86400`, `HF_HUB_DOWNLOAD_TIMEOUT=86400` (the catalog) | Four lines | Hides the waits | Hides them for good: a hung download waits a day; llama.cpp has no such variable |

**Choice:** (a); the guide names `HF_HUB_DOWNLOAD_TIMEOUT` under troubleshooting.

**Applied in the spec:** R-HF-013.

### Q-HF-14 · The e2e clients are `hf` and llama.cpp

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `hf` (`huggingface_hub` with `hf_xet`) and llama.cpp (chosen) | Two images | The two request sequences that differ: model info, paged tree, `HEAD`, `GET` with its retries; refs, the first tree page, `ETag` and llama.cpp's own range rule | transformers' own requests (`additional_chat_templates`, the optional files) are tested at the integration tier from its recorded sequence |
| (b) Also transformers | A third image | The library most users run | It downloads through `huggingface_hub`; its image carries a framework for one more request shape |

**Choice:** (a).

**Applied in the spec:** R-HF-017; the plan's CI cost.

### Q-HF-15 · A gated model is read with the remote's one Hub account

Status: **Decided by the owner on 2026-12-10**: "Genau das ist nämlich was ich überschreiben will, ich habe einen Hugging Face Account,
darum lasse ich ein Modell freischalten und dann können wir das herunterladen. Und dann kann es bei uns jeder leseberechtigte Lesen.
Einschränkungen die Remotes auferlegen Hebeln wir konsequent aus, sobald die Daten bei uns liegen gelten unsere Freigaben." The rule
holds for every remote (`CLAUDE.md`, "Product").

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The remote's token; every reader reads what its account accepted (chosen) | As private models (PKG-HF-013) | No new mechanism; the screen says beside the token field whose acceptance every reader uses | One person's acceptance serves everybody who may read the remote, which is the point |
| (b) A per-user Hub token, stored in Quader, sent for gated models | Each person accepts for themselves | Faithful to the Hub's rule | Carries the upstream's restriction past the store, which the owner's rule ends |
| (c) Refuse gated models | 403 `GatedRepo` always | No shared acceptance | Llama, Gemma and Mistral's gated models are unreachable |

**Choice:** (a).

**Applied in the spec:** R-HF-009, R-HF-010, [Deferred](#deferred); to a gated dataset R-HF-043 (2026-12-19).

### Q-HF-16 · A model file is checked by a check of Quader's own, whose verdict counts

Status: **Decided by the owner on 2026-12-10** (the plan's question 1, his choice of the recommended option).

ClamAV does not open a weight file above `malware.scanner.max_file_size` (1 GiB) and does not scan one above `malware.max_size` (4 GiB),
so under **Only checked artifacts can be downloaded** a remote of models does not work; and it does not read the one way a weight file
carries code, a pickle that imports functions it calls on load (H-2929 of [malware-scanning.md](../malware-scanning.md), closed).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) ClamAV alone | Large files released by hand under the switch | Nothing to build | The switch and model remotes exclude each other; pickles served unread |
| (b) A model check of Quader's own whose verdict counts (chosen) | safetensors and GGUF: the header read and bounded, no code possible (a GGUF file's chat template is judged since 2026-12-27, Q-MAL-45600); a pickle (`.bin`, `.pt`, `.ckpt`, `.pkl`, PyTorch's zip): its opcodes walked once as a stream, every import named, `malicious` for one outside a list of what weights need (since 2026-12-11 for a malicious one, Q-MAL-147); ClamAV still scans what it can | Reads what makes a model file dangerous; the switch works for models; one pass, no memory of the file's size | A verdict that is not ClamAV's; the list of allowed imports needs care |
| (c) The format's weight files exempt from the switch | Served whatever the switch says | No work | Opens the gap the switch exists to close |

**Choice:** (b), package HF-6 of Hugging Face L1.

**Applied in the spec:** PKG-HF-017 above; [malware-scanning.md](../malware-scanning.md#r-mal-044--the-model-check-a-pickles-imports-the-headers-of-safetensors-and-gguf)
R-MAL-044 and Q-MAL-143 to Q-MAL-146, built on 2026-12-11 (package HF-6), which close H-2929. The owner narrowed what is `malicious`
the same day ("Es ist natürlich nur infected was auch infected ist."): an import is malicious by the list of what is malicious, and every
other import is the verdict's detail (Q-MAL-147 to Q-MAL-152, package MAL-MC2).

### Q-HF-17 · A second segment that is a word of the routes is no model name

Status: **Decided by the development agent on 2026-12-11**, building HF-12.

`gpt2/resolve/main/x` and `api/models/gpt2/refs` name a one-segment model; a two-segment ID `gpt2/resolve` would make the same path read
two ways.

| Option | For | Against |
|---|---|---|
| (a) A second segment that is a word of the routes or a commit is refused as a name (chosen) | Every path reads one way; the Hub has no such model [NV] | A model so named could not be read |
| (b) The longest match wins | No name refused | One path, two answers, depending on what the upstream holds |

**Choice:** (a). **Applied in the spec:** R-HF-002.

### Q-HF-18 · A commit's listing is stored page by page and kept merged in the replica's cache

Status: **Decided by the development agent on 2026-12-11**, building HF-12.

The engine stores what the upstream answers per request and does not keep a `Link` header; a listing of a large model spans pages.

| Option | For | Against |
|---|---|---|
| (a) Each page stored as it arrives, its variant the cursor, the next cursor beside its entries; merged on read and kept merged in the replica's registered cache `huggingface_listings` (128 MiB, an hour's safety period), which the data port holds (chosen) | Uses the engine's fill as every document; a `HEAD` reads no stored page twice; the fill inspection of a git file finds the oid the gate read | A listing not in the cache is read from its pages again |
| (b) One document merged by the format before it is stored | One read | A fill that spans several upstream requests, which the engine does not offer |

**Choice:** (a). A format package keeps no state of its own (R-ARCH-032), so the cache is the data port's. **Applied in the spec:**
R-HF-001, R-HF-005, R-HF-007.

### Q-HF-19 · A write to a path of no route answers 404

Status: **Decided by the development agent on 2026-12-11**, building HF-12.

| Option | For | Against |
|---|---|---|
| (a) The routes match the reads alone: a write to a route's path answers 405, a write to any other path 404 `EntryNotFound` (chosen) | Nothing to declare per write endpoint of the Hub | `huggingface_hub`'s upload names an absent entry instead of a read-only repository |
| (b) A refusing route per write endpoint (`commit`, `preupload`, `api/repos/create`, the LFS batch) answering 405 | The client's message names the cause | Routes of an API Quader does not offer, to keep in step with the Hub |

**Choice:** (a) for L1; L3 adds the class `local`, whose writes are routes of their own. **Applied in the spec:** R-HF-003.

**Revised** on 2026-12-13 (package FC-10): the write routes of L3 are declared for every class, so on a remote they answer 405
`method_not_allowed`, the cause (b) wanted named; a write to any other path still answers 404 (R-HF-021).

### Q-HF-39 · A commit's page lists the first 1,000 files of its listing

Status: **Decided by the development agent on 2026-12-11**, building HF-4.

A listing may name 100,000 files (R-HF-005); the version's details carry the files of the page in one answer.

| Option | For | Against |
|---|---|---|
| (a) The first 1,000 by path, and the count of the listing; the page says "The first 1,000 of n files, by path" (chosen) | One answer of at most about 200 KB; a model's weights and configuration are far fewer | A file past the first 1,000 is not on the page; a client still reads it |
| (b) Every file | The whole listing | A details answer of up to 20 MB, and a page that scrolls for minutes |
| (c) A paged list of its own | Every file reachable | An endpoint and a list for what no model of the Hub's top 100 needs [NV] |

**Choice:** (a). **Applied in the spec:** R-HF-014.

### Q-HF-40 · The refs of a commit are read from the stored model infos and refs

Status: **Decided by the development agent on 2026-12-11**, building HF-4.

The remote stores the model info of each revision a client asked for, and the refs when a client listed them; the Hub can move a branch.

| Option | For | Against |
|---|---|---|
| (a) A name resolves to the commit its newest stored model info names (the default model info is `main`); its kind is the stored refs' (branch, tag), `revision` for a name the refs do not list (chosen) | What the remote last learned, without a request upstream; a moved branch shows at its new commit once a client asked | A branch no client asked for since it moved shows at its old commit |
| (b) The refs alone | One document | A branch a client resolved but never listed has no ref on the page |
| (c) A request to the upstream when the page opens | Always current | A page that reaches the internet and fails while the upstream does |

**Choice:** (a). **Applied in the spec:** R-HF-014; the version list's `include=refs` ([api-and-ui.md](../api-and-ui.md) R-API-029).

### Q-HF-41 · A model's pages learn of its background download from the remote's queue

Status: **Decided by the development agent on 2026-12-11**, building HF-4.

A model's page reads itself again fast while a background download of the model runs (R-UI-213); the pages are views the Bastion composes
too, which have no remote repository's queue (R-UI-223).

| Option | For | Against |
|---|---|---|
| (a) The page asks each repository that holds the model for one row of its queue filtered by the name, through a place `MODEL_DOWNLOADING` the main installation's pages provide; a waiting or running row reads the page every few seconds, slower the longer it runs; a refusal is none (chosen) | One small request a minute; the Bastion provides nothing and reads at its idle minute | A reader who may not read the queue sees the page at its idle minute |
| (b) A member of the version that says a download runs | One read | A member of the package API for what the queue already says |
| (c) Always fast while the page is open | No read of the queue | A request every three seconds for a page whose content does not change |

**Choice:** (a). **Applied in the spec:** R-HF-014.

### Q-HF-33 · The test upstream generates its models and answers as the Hub answered on 2026-12-11

Status: **Decided by the development agent** (HF-3) — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Recorded answers replayed | The Hub's bodies and headers of a few public models, kept in the repository | The Hub's exact bytes | Blobs of real models in the repository; no branch that moves, no gated or private model under the test's control, no 49 GB file, no 429 |
| (b) Generated models, answered as the Hub answers (chosen) | `test/hfstub` generates six models in code and computes every digest (git blob, tree and commit SHA-1, SHA-256, Xet hash) from their bytes; statuses, headers and error bodies as the Hub sent them | Kilobytes; consistent by construction and shown by its unit tests; a moved branch, a 429, a cut stream and a refusal on demand | Drifts when the Hub changes; compared with the live Hub by hand |
| (c) Only what Quader is built to ask | A stub shaped by the format's code | Less code | Shows nothing the code does not expect: the anonymous 401 without `X-Error-Code`, the 307 to `resolve-cache`, the directory entries |

**Choice:** (b).

**Rationale:** what the Hub does unasked (the 307 of a file in git, the 401 that names no code) is what a stub written from Quader's
side would miss. Where the Hub showed nothing or less, the stub is stricter, so that a missed removal fails: every LFS file carries every
Xet signal (`X-Xet-Hash`, `X-Xet-Refresh-Route`, `Link rel="xet-auth"`), `siblings` with `blobs=true` name `xetHash` too, the CDN refuses a
request that carries `Authorization` (400), and an account that has not accepted a gated model gets 403 `GatedRepo`.

**Applied in the spec:** R-HF-017; R-HF-010's row of an anonymous 401; the client table.

### Q-HF-34 · `checksumPolicy: require` is not applicable to the format

Status: **Decided by the development agent** (HF-3) — selected from the options below; it stands until the owner objects.

R-REPO-041's `require` refuses an artifact without an announced SHA-256 or stronger digest. The Hub announces a SHA-256 for an LFS file
alone; a file in git carries its git blob SHA-1, which the format checks (R-HF-007). A remote with `require` would refuse `config.json`
and every other file in git, so that no model loads.

| Option | For | Against |
|---|---|---|
| (a) The catalog fact `ChecksumRequireUnsupported`, as NuGet's: creating or updating a remote with `require` answers 422 `not_applicable` (chosen) | One fact; the refusal at the setting names the cause; every file is verified whatever the policy (`ChecksumAlwaysVerified`) | `require` cannot be chosen, also for a model of LFS files alone |
| (b) The engine counts the format's git blob check as meeting `require` | `require` usable | Weakens R-REPO-041's "SHA-256 or stronger" for one format; an engine change for a setting that adds nothing here |
| (c) `require` left as it is | No change | A remote that serves no model, found at the first download |

**Choice:** (a). Every file of the format is compared with its commit's listing before a client receives its last byte, so `require`
would add nothing but the refusal. **Applied in the spec:** R-HF-007; R-REPO-041's `require` row.

### Q-HF-42 · The ref a commit was stored through and its date are recorded on its version

Status: **Decided by the development agent on 2026-12-11**, building UI-HASH.

A commit is named by its refs, and by the ref it was known under once none names it ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail));
the stored model info of a branch is replaced when the branch moves, so the old commit's ref and date are gone from the documents.

| Option | For | Against |
|---|---|---|
| (a) When the commit's first file is stored, its version's attributes record the ref whose newest stored document named the commit and the `lastModified` of a stored model info that names it, the one at the commit first; the screens read them by the version's id (chosen) | No table and no migration (the attributes are the generic rows' JSON); read in the commit's transaction from what the remote stored just before, no request upstream | The ref is the one most recently confirmed, which is the client's in every flow of `huggingface_hub` and llama.cpp but not proven for a client that resolves two refs at once |
| (b) A table of the refs each commit was ever named by, written at every fill of a model info | Every former ref | A table and a migration, and rows for commits the remote never stores |
| (c) Read at screen time from the stored documents alone | Nothing recorded | A moved branch leaves its old commit with no name and no date: the case the rule is for |

**Choice:** (a). The kind `former` of a version's refs carries the recorded ref while no current ref names the commit; `committedAt` of the
version list (`include=refs`) and of the version's metadata carries the date. **Applied in the spec:** R-HF-014; [api-and-ui.md](../api-and-ui.md)
R-API-029.

### Q-HF-47 · The model card is fetched with the commit

Status: **Decided by the development agent on 2026-12-11**, building HF-7.

llama.cpp fetches one weight file and `from_pretrained` the configuration and the weights; neither fetches `README.md`, so a commit a
remote holds would have no card for most models.

| Option | For | Against |
|---|---|---|
| (a) Fetched with the commit: the last file of every probe of the commit, verified and stored (chosen) | The card is there when the page opens, from the store; one request of kilobytes per commit; the page sends nothing upstream (R-HF-014); `hf download` of it is served from the store | A commit fetched by a `GET` without a probe, or through a remote with `downloadOnProbe` off, has a card only if a client fetched it |
| (b) Read live from the upstream when the page opens | Every held commit shows its card | A page that reaches the internet and fails while the upstream does; a request per view through the remote's account; a card of a commit the upstream dropped is gone |
| (c) Only what a client fetched | Nothing to build | Most commits show no card |

**Choice:** (a). Every client sends a `HEAD` or a model info before its `GET` (the recorded sequences of R-HF-010), so the probe is the
first request of a commit in practice. A failure of the card fails none of the files ([Q-HF-60](#q-hf-60--a-model-cards-failure-fails-no-background-download)).
**Applied in the spec:** R-HF-012, R-HF-018.

### Q-HF-48 · A model's page shows the card of the commit `main` names

Status: **Decided by the development agent on 2026-12-11**, building HF-7.

A model's versions are commits; the "latest version" of the package list is the greatest hash, which says nothing of a commit's age.

| Option | For | Against |
|---|---|---|
| (a) The commit the branch `main` names, else the latest commit; the heading names the branch (chosen) | What `hf download` and llama.cpp load by default; no hash in the heading | The card waits for the page's list of commits |
| (b) The latest version | Every format's rule | A hash chosen by its letters, possibly an old commit |
| (c) The newest commit by the date it was stored | A recent card | Not what a client loads; a date of the store, not of the model |

**Choice:** (a). **Applied in the spec:** R-HF-014, R-HF-018. Since [Q-HF-53](#q-hf-53--a-models-latest-commit-is-the-one-its-default-branch-names)
the latest commit is the one `main` names wherever the remote holds it, so (a) and (b) name the same commit; the page reads it from the
package since [Q-HF-56](#q-hf-56--a-models-page-reads-its-card-from-the-packages-latest-commit).

### Q-HF-49 · A Quader token in the Hub's spelling on every route of the format

Status: **Decided by the owner on 2026-12-11** (option b: "Quader nimmt sein eigenes Token auf den HF-Routen auch als 'hf_qdrpat<Rest>'
an. Dasselbe Token, dieselbe Prüfsumme, kein neues Secret; der Setup-Snippet gibt diese Schreibweise aus.");
[ADR-368](../../decisions.md#adr-368--a-quader-token-has-a-second-spelling-the-hugging-face-hubs-read-only-on-the-routes-that-declare-it).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep H-3068 open | llama.cpp reads a public repository; the guide names `hf download` and `llama-cli -m` | Nothing changes | llama.cpp's `-hf` cannot read an internal or private repository |
| (b) The Hub spelling of the same token on the format's routes (chosen) | `hf_qdr<type><rest>`, mapped back by the stage where `Route.HubTokenSpelling` says so | One secret; the checksum still rejects look-alikes offline; no new type, INV-8 unchanged | A second pattern for secret scanners; the shell line of the snippet is longer |
| (c) A token type of its own with an `hf_` prefix | A second secret, issued for this format | A form the Hub's own scanners know | A second secret per user, a prefix outside `qdr_`, and a type that exists for one client's form check |

**Choice:** (b). The spelling exists for `pat`, `sat` and `cit`, the types a client sends; it is read on every route of the format, since
llama.cpp sends it on `refs`, `tree` and `resolve` and `hf` may hold it from `hf auth login`. The snippet makes it in the shell:
`export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" | tr -d _)"`. llama.cpp drops a token in Quader's own spelling with a warning, so its
request is anonymous and a private repository answers 401; the guide says why `HF_TOKEN` holds the Hub's spelling.

**Applied in the spec:** R-HF-009, R-HF-013, H-3068 (closed); [R-AUTH-001](../identity-and-authentication.md#r-auth-001--credential-sources-and-precedence),
[R-AUTH-022](../identity-and-authentication.md#r-auth-022--token-types-and-format), [R-BAS-019](../bastion.md#r-bas-019--credentials-at-the-bastion).

### Q-HF-53 · A model's latest commit is the one its default branch names

Status: **Decided by the development agent on 2026-12-11**, building HF-LATEST; it stands until the owner objects.

The lists, the model's page and its Latest named the highest hash the latest commit
(H-3073, closed by this decision): a commit no ref names any more
("formerly preview") could be the model's Latest. The Hub's model info resolves the default branch and names no other, and the Hub's default
branch is `main`.

| Option | For | Against |
|---|---|---|
| (a) The commit `main` names by the newest stored document that names it; where the remote holds none, the stored commit with the newest upstream date; else the order of the versions (chosen) | What a client loads by default; read from the documents and dates the remote stored, no request upstream; a moved branch names its new commit | Two statements per page beside the summary, the format's and the read of the named rows (Q-HF-54 keeps the documents' content from being read twice) |
| (b) The newest commit by the upstream's date | One attribute | A commit of another branch pushed later is the Latest though `main` is what a client loads |
| (c) The commit stored last | Nothing to read | A client that fetches an old commit by its hash makes it the Latest |

**Choice:** (a). The format names both commits, `main`'s first, and the package view shows the first the caller may read in the
repository the order chose (ADR-370). **Applied in the spec:** R-HF-014; [api-and-ui.md](../api-and-ui.md) R-API-029, Q-UI-1960.

### Q-HF-54 · A stored document's content is kept in the replica's cache by its blob

Status: **Decided by the development agent on 2026-12-11**, building HF-LATEST; it stands until the owner objects.

The summary of a page of models and the question of their latest commits (Q-HF-53) read the same model infos and refs; each read of a
document's content is a read of its blob (one statement and the object store), two per model and question.

| Option | For | Against |
|---|---|---|
| (a) The data port keeps the content of a document of at most 1 MiB by its blob's SHA-256 in the registered cache `huggingface_documents` (32 MiB, an hour's safety period) (chosen) | A blob's content is fixed by its digest: no change invalidates an entry and no replica answers differently; a page read again reads no blob | 32 MiB per replica |
| (b) One read per request shared by the summary and the question | No memory beyond the request | The format would hand state between two calls of the view, which a format package keeps none of (R-ARCH-032) |
| (c) Read twice | Nothing to build | Two blob reads per model on every page |

**Choice:** (a). Measured once on a page of 50 models with two stored commits each (the integration stack, 2026-12-11, 60 reads, two
rounds, a shared machine): 160 statements and a median of 0.55 s per read before HF-LATEST, 63 statements and 0.13 s after
(`HuggingFaceLatestFacts` and `PackageViewVersions` added, the 100 blob reads gone once the documents are kept; the summary's 50
`HuggingFaceStoredDocuments` stay). **Applied in the spec:** R-HF-014, the data port's row of the format's parts.

### Q-HF-55 · A model's commits are listed newest first by their date, never by their hash

Status: **Decided by the development agent on 2026-12-11**, building HF-SORT; it stands until the owner objects.

The server's order of a model's versions is the hashes' (the format's `SortKey`), and the lists showed it: the model page opened on
"Commit ↓", a repository's content on the ten highest hashes, so a commit no ref names ("formerly preview") could stand above `main`'s and
the newest commit could be cut from the ten. A hash orders nothing a person knows (R-UI-283).

| Option | For | Against |
|---|---|---|
| (a) The browser sorts by the upstream's date (`committedAt`), shown in a column **Committed**; the column **Commit** sorts nothing; a model opened in a repository's content reads every commit and shows the ten newest (chosen) | The order is the one the row shows; no API change; the package page already reads every commit (Q-UI-452), and a remote holds the commits clients asked for, tens, one request of 500 | An opened model reads all its commits, not ten |
| (b) A sort `committedAt` of the version list, every page read whole and sorted on the server | API clients get the order too | Every page describes every commit of the model; a generic sort only one format fills; the package page sorts in the browser all the same |
| (c) The format's order is the date (`SortKey` from the commit's date) | `-version` is right everywhere | The key is made of the version's text alone; a contract change and a rewrite of every stored key |
| (d) The column **Commit** sorts by the date, no column of its own | One column fewer | "Commit ↓" reads as an order of commits, and the date that decides it shows only for a commit no ref names |

**Choice:** (a). A commit without a recorded date sorts as the oldest, of two such the one stored later first; the store's date keeps
its column **Fetched**, which gives its room below 64 rem (Q-UI-308), where the table would else stand as blocks at 1024 px. The API's
`sort=-version` stays the format's order. **Applied in the spec:** R-HF-014; [api-and-ui.md](../api-and-ui.md)
R-UI-110, R-UI-052, R-UI-283.

### Q-HF-56 · A model's page reads its card from the package's latest commit

Status: **Decided by the development agent on 2026-12-11**, building HF-SORT; it stands until the owner objects.

The page found the commit `main` names in its list of commits ([Q-HF-48](#q-hf-48--a-models-page-shows-the-card-of-the-commit-main-names)),
so the card waited for the list, and the page worked out a second time what the server's Latest already says (Q-HF-53).

| Option | For | Against |
|---|---|---|
| (a) The card of the package's `latestVersion`, headed by its name as **Latest** names it (`latestRefs`, `latestCommittedAt`) (chosen) | One rule, the server's, for Latest and the card; the card is read beside the list, not after it; a remote without `main`'s commit shows the card of the commit Latest names | The heading reads "Model card of main, v1.0" where it read "Model card of main" |
| (b) Keep finding `main` in the list | Nothing to change | Two rules that can disagree; the card waits for every commit |

**Choice:** (a). **Applied in the spec:** R-HF-014, R-HF-018.

### Q-HF-59 · Ollama's view of the Hub is an Ollama remote, not a binding of this format

Status: **Decided by the development agent on 2026-12-11** (the plan of L2) — selected from the options below; it stands until the owner
objects.

Context: Q-HF-3 and the Deferred section said that Ollama's view (`hf.co/{org}/{name}:{quant}`) needs a host-root binding of this format.
Read in Ollama's source and against `hf.co` on 2026-12-11: the view is an Ollama registry the Hub builds on the fly (manifest, template,
params, config), and its GGUF is the repository's LFS file ([formats/ollama.md](ollama.md) R-OLL-014).

| Option | For | Against |
|---|---|---|
| (a) An Ollama remote of `https://huggingface.co/`, the preset `huggingface-gguf` of the format `ollama` (chosen) | The Hub's own conversion of the chat template, its params and its default quantisation are passed through; this format binds no host and builds nothing; the GGUF is one stored object with this format's file | Two remotes where a team uses both clients |
| (b) A host-root binding of this format that builds Ollama's manifests from stored GGUF files | One remote | Quader would rebuild what the Hub generates and follow it as it changes; the format's root routes are no literal patterns of a bound host (Q-HF-3) |

**Choice:** (a). Q-HF-3's choice (a) stands; its option (b) is no longer needed for Ollama. **Applied in the spec:**
[Deferred](#deferred); [formats/ollama.md](ollama.md) R-OLL-014, Q-OLL-9.

### Q-HF-60 · A model card's failure fails no background download

Status: **Decided by the development agent on 2026-12-13**, building FU-8; it stands until the owner objects.

The card rode last on every probe of a commit (Q-HF-47), and the background download fails its row at the first file that fails other
than by a refusal ([background_download.go](../../../internal/formathost/background_download.go) [V]): a card the upstream answered with a
5xx, or whose bytes did not match the listing, marked the download failed and retried it after the client's files were stored.

| Option | For | Against |
|---|---|---|
| (a) The format's `ProbeContent` fetches the card through the run's upstream and drops a failure of the card's own; the files are the probe's content (chosen) | The format's code alone; the row ends done with the client's files; a pre-emption, a wait, a rate limit, the shutdown and an offline remote still end the run | The card is fetched before the files, not after; it is not named among the files of an examination |
| (b) A per-file "optional" mark on `formats.Path` that the engine counts as a refusal | Any format could mark a file optional | A change of the contract and the engine for one file of one format; the queue's row would have to carry the mark |
| (c) Fetch the card in a job of its own after the download | The download's files are untouched | A job, its queue and its failures for one file of kilobytes |

**Choice:** (a). **Applied in the spec:** R-HF-018.

### Q-HF-62 · A file is stored whole by its SHA-256; a xorb lives only in its upload

Status: **Decided by the development agent on 2026-12-13** (package FC-10 of the formats completion plan) — selected from the options
below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Whole files (chosen) | A Xet upload is reassembled into its files, each stored at its content address as every format's file; the xorbs leave with the upload | One stored form for both write paths and every class; HTTP reads, verification, scanning, quota and replicas stay as they are (R-STOR-005) | No dedup of chunks between two versions of a file; a Xet upload writes each file once more ([H-3521](#h-3521--a-xet-upload-stages-a-file-twice)) |
| (b) Xet's store | Xorbs and shards kept as the Hub keeps them; a file is its reconstruction | Dedup of chunks across commits; Xet reads from stored xorbs | Every HTTP read, scan and verification reconstructs; a second stored form beside the platform's; BLAKE3 and Xet's Merkle hashes to check every chunk |
| (c) Both | (a) and the xorbs kept | Xet reads from stored xorbs | Twice the bytes |

**Choice:** (a). A file unchanged between two commits is still stored once: the new commit links it by its content address (R-HF-020).
**Applied in the spec:** R-HF-020, R-HF-030, R-HF-031, R-HF-034.

### Q-HF-63 · Both write paths, and huggingface.js stays on LFS

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The LFS batch and Xet; the batch never answers `transfer: "xet"` (chosen) | `huggingface_hub` writes by Xet when `hf_xet` is installed and by LFS with `HF_HUB_DISABLE_XET=1`; huggingface.js writes by LFS | Every client uploads with no setting [V-code]; huggingface.js keeps the path it takes without a `xet` answer, so its own Xet writer needs no test | Two write paths to build and test |
| (b) LFS alone | No Xet routes | One path | `huggingface_hub` with `hf_xet` installed (§2.3) never asks the batch [V-code]: every uploader would set `HF_HUB_DISABLE_XET=1` |
| (c) Xet alone | No LFS batch | One path | huggingface.js and `HF_HUB_DISABLE_XET=1` fail; every upload is reassembled |

**Choice:** (a). **Applied in the spec:** R-HF-027, R-HF-028, R-HF-030.

### Q-HF-64 · A Xet upload has a casUrl of its own

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One `casUrl` per write token, `…/api/xet/write/{org}/{name}/{session}` (chosen) | A session ID drawn when the token is minted; its row exists from the first CAS request | hf_xet keys its shard cache by the whole `casUrl` and skips a xorb that cache names [V-code]: a new `casUrl` per upload never names a xorb the session does not hold | One cache directory per upload in the client, and an interrupted upload starts again (R-HF-030) |
| (b) One `casUrl` per repository | `…/api/xet/write` | The client's cache saves bytes across uploads | The client skips xorbs of earlier uploads for 21 days, so Quader would keep every xorb after its commit: Xet's store, Q-HF-62 (b) |
| (c) One per model and principal, xorbs kept for a period | `…/write/{org}/{name}` | A resumed upload reuses its xorbs | A period of its own for xorbs, which still ends before the client's 21 days and then fails the shard |

**Choice:** (a). **Applied in the spec:** R-HF-029, R-HF-030.

### Q-HF-65 · No route tells a caller what is stored outside its own model and upload

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No probe (chosen) | The chunk lookup and the xorb grant answer 404 always; a xorb new to the session answers `was_inserted: true`; "already stored" (a batch entry without `actions`, `verify` 200, preupload's `oid`) only for the model's own files a reader may read and the caller's own uploads | No answer says whether another model, repository or principal holds a hash; no commit claims a file its caller never sent | A file another model holds is sent again; it is still stored once (R-STOR-005) |
| (b) Dedup across the instance, as the Hub answers | The chunk lookup answers a shard for any stored chunk | Fewer bytes sent | Whoever may write anywhere learns whether any content exists in the instance: a probe across tenants by hash |
| (c) Dedup within the repository | Lookups answer for the repository's files | Fewer bytes within a repository | Needs Xet's store (Q-HF-62 (b)); a caller whose permission covers some paths learns of the others |

**Choice:** (a). **Applied in the spec:** R-HF-024, R-HF-027, R-HF-028, R-HF-030, R-HF-031;
[security/huggingface.md](../../security/huggingface.md).

### Q-HF-66 · A shard's files are reassembled at the shard's upload and checked by SHA-256, without BLAKE3

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) At `POST v1/shards`, checked by the SHA-256 of the shard's extension and then by the commit's `oid` (chosen) | The file is whole before the commit, which links it as it links an LFS upload | The shard request is the one hf_xet sends without a read timeout [V-code]; nothing of Xet's hashing is built | The hashes a client names for xorbs and chunks are not checked: a wrong one spoils only the caller's own file, which its SHA-256 then refuses |
| (b) At the commit | Reassembly when the commit names the file | — | The commit would wait for every file's reassembly in one request |
| (c) Every xorb and chunk checked by BLAKE3 and Xet's Merkle hash | Xet's own integrity at the upload | A corrupt xorb is refused at once | A keyed BLAKE3, the chunker's boundaries and the Merkle tree, kept in step with xet-core, for a check the SHA-256 already makes |

**Choice:** (a). **Applied in the spec:** R-HF-031, R-HF-032.

### Q-HF-67 · Xet reads serve xorbs synthesized from the stored file, without a chunk index

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Synthesized xorbs (chosen) | Chunks of 65,536 bytes stored with scheme 0, 1,000 chunks a xorb, hashes derived from the file's SHA-256 and the xorb's number | Nothing computed or stored ahead; every offset is arithmetic; the bytes are read from the stored file by range; hf_xet checks no hash on a download [V-code] | A hf_xet that checks hashes would refuse them ([H-3517](#h-3517--a-hf_xet-that-checks-hashes-on-download-refuses-quaders-synthesized-xorbs)); no dedup in the client's chunk cache |
| (b) A chunk index per file | Content-defined chunks with their BLAKE3 hashes, computed once per file above the threshold | Xet's real hashes | A chunker, BLAKE3 Merkle hashing, an index per file and its backfill (the plan's FC-16), for files above 50 GB alone |
| (c) The Hub's CAS for reads | The Hub's signals passed | Nothing at Quader | Q-HF-4 (b)'s objections: nothing cached or verified, the client needs the Hub |

**Choice:** (a). 65,536 bytes is within the client's 128 KiB a chunk, and 1,000 chunks (65,536,000 bytes, 65,544,000 with their headers)
within its 64 MiB a xorb. **Applied in the spec:** R-HF-032, R-HF-034.

### Q-HF-68 · Xet reads start at the client's 50 GB and a new repository holds 150 GiB

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Threshold 50,000,000,000 as a setting; limit 161,061,273,600 (150 GiB) (chosen) | Below the threshold every client reads by HTTP as in L1; above it by Xet | Xet only where `huggingface_hub` cannot read by HTTP [V-code]; llama.cpp and every HTTP reader keep their path; tests set the threshold to 1 MiB; 150 GiB is what an upload session and a staged fill hold at the default part size (10,000 × 16 MiB, R-STOR-117, R-STOR-118) | A file between 150 GiB and the Hub's 500 GB needs the operator to raise `storage.uploads.part_size` and `max_size` |
| (b) Xet for every LFS file, as the Hub signals | The Hub's path | One path for `hf` | Every download through the reconstruction; HTTP readers still need HTTP, so two paths for every file |
| (c) The plan's 500 GB | The Hub's limit | Every file the Hub holds | A value in the field that fails: above about 156 GiB an upload session needs parts above 16 MiB, and a remote's staged fill is refused above 10,000 parts |

**Choice:** (a). **Applied in the spec:** R-HF-001, R-HF-011, R-HF-014, R-HF-033.

### Q-HF-69 · The Xet access token is a registry token of its own kind

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A registry token of the kind Xet (chosen) | R-OCI-005's form, keys and checks; one grant entry, the claim `x`, 900 s; accepted on `Route.XetToken` routes alone | Nothing stored; the key ring and the incarnation sign it; a revocation of the token it narrows stops it within the token cache's bound, as every registry token; one stolen opens one model of one repository for 15 minutes | The authentication stage reads registry tokens in a second place |
| (b) The client's Quader token as `accessToken` | Nothing new | — | The full credential in hf_xet's requests and logs, opening everything the token opens |
| (c) A token row per upload or read | Revocable by itself | — | A write per token; a new token type in R-AUTH-001 |

**Choice:** (a), [ADR-486](../../decisions.md#adr-486--the-urls-a-hugging-face-client-calls-without-its-credential-take-an-upload-grant-or-a-xet-token).
**Applied in the spec:** R-HF-029, R-HF-030, R-HF-034.

### Q-HF-70 · The URLs of an LFS upload carry a grant of the batch request's token

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An upload grant (chosen) | R-EP-021's form with an info of its own, bound to the token, the path and the host, alive for the rest of `session_max_age`, at most 24 h; `PUT` and `POST` on `Route.UploadGrant` routes alone | The client sends no credential to these URLs [V-code]; each request is decided as the token's own; a revocation ends it within the token cache's bound | Whoever holds a URL writes into that one object's session until it ends; the SHA-256 decides what is kept ([H-3518](../../security/huggingface.md#h-3518--an-upload-url-works-for-whoever-holds-it-until-its-session-ends)) |
| (b) `Authorization` in the action's `header` | git-lfs' way | — | `huggingface_hub` sends no header of an action [V-code] `lfs.py`; for multipart the header holds the part URLs |
| (c) URLs with an unguessable session ID and no grant | Nothing new | — | No principal to decide and count the bytes for; no end by revocation |

**Choice:** (a), [ADR-486](../../decisions.md#adr-486--the-urls-a-hugging-face-client-calls-without-its-credential-take-an-upload-grant-or-a-xet-token).
**Applied in the spec:** R-HF-027, R-HF-028.

### Q-HF-71 · An LFS part that arrives early waits for its turn

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An early part waits, its body unread, at most 5 minutes; a received part answers its ETag (chosen) | The session takes the parts in order (R-STOR-011) | huggingface.js's five parts at once succeed without the retry it lacks [V-code]; the SHA-256 is computed as the bytes arrive | Four connections wait, and the upload runs at one connection's speed ([H-3524](#h-3524--parallel-lfs-parts-are-taken-one-at-a-time)) |
| (b) 416 for a part out of order, R-STOR-011's answer | Nothing new | — | huggingface.js retries nothing [V-code]: every upload of more than one part fails |
| (c) Parts in any order into the object store's multipart upload | Parallel writes | Throughput | The SHA-256 needs a second read of the assembled object; R-STOR-011's session changes for one format |

**Choice:** (a). 5 minutes holds four parts of 16 MiB queued behind a slow one at about 224 KB/s. **Applied in the spec:** R-HF-028.

### Q-HF-72 · Preupload sends a file by LFS above 10 MB or when its sample holds a NUL byte

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) LFS above 10,000,000 bytes or with a NUL byte in the sample (chosen) | The Hub's documented size [V-doc] and git's test for a binary file, on the 512 bytes the client sends | Text stays inline; weights and small binaries (`tokenizer.model`) go by LFS with their SHA-256 | A text file above 10 MB goes by LFS where the Hub's `.gitattributes` may keep it in git |
| (b) The repository's `.gitattributes`, as the Hub reads them | The Hub's own rule | Same answer as the Hub | A parser of git's attribute patterns for a choice that changes only how a file travels |
| (c) Every file by LFS | One way | — | A 2 KB `config.json` through the batch or Xet; listings without git blob ETags |

**Choice:** (a). **Applied in the spec:** R-HF-023, R-HF-024.

### Q-HF-73 · A model is created with a first commit on main that holds no file; a one-segment name lands under the caller

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An empty first commit; `{username}/{name}` for one segment; 409 with `url` (chosen) | `create_repo` makes `main` at a commit without files | Model info, refs and a new branch work at once: `hf upload --revision dev` creates `dev` from `main` [V-code]; the client parses `url` as two segments [V-code] | A version without files in the model's list until the first upload |
| (b) The model exists from its first upload | No empty commit | — | `--revision dev` on a new model finds no `main` to branch from |
| (c) A first commit with `.gitattributes`, as the Hub's [NV] | The Hub's tree | — | A file Quader never reads, with the Hub's patterns to keep in step |
| (d) A one-segment name refused | No placement rule | — | `hf upload my-model ./dir`, the common call, fails |

**Choice:** (a). **Applied in the spec:** R-HF-020, R-HF-022.

### Q-HF-74 · A private model asked of a repository others read is refused

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `private` on an internal or public repository answers 400; every other value is ignored (chosen) | Who reads a model is the repository's members and visibility | No client believes a model private that others read | `hf repo create --private` on a public repository fails, with a message saying who reads |
| (b) `visibility` always ignored | Nothing to decide | — | A model asked private is public without a word |
| (c) A visibility per model | The Hub's model | — | Access outside the members and visibility, against the plain path (R-UI-067) |

**Choice:** (a). **Applied in the spec:** R-HF-022.

### Q-HF-75 · A commit takes an LFS file the caller uploaded for the model, or the model already holds

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The caller's own assembled upload for the model, or a file the model holds at any commit (chosen) | An unchanged file and an in-repository copy (no `size`) work | No commit claims a hash its caller never sent | A copy from another model is uploaded again |
| (b) Any stored file of the instance by SHA-256 | Copies across models and repositories | No upload for a known file | Knowing a hash yields the file: a read without permission |
| (c) Any file of the repository | Copies between models of one repository | — | A permission that covers some paths is passed by; `huggingface_hub` copies across repositories by `lfs-files/duplicate`, not offered (Q-HF-81) |

**Choice:** (a). **Applied in the spec:** R-HF-025.

### Q-HF-76 · Commit IDs are drawn at random, and a parent commit is a prefix of the branch's head

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 40 random hexadecimal characters; `parentCommit` of 5 to 40 characters compared as a prefix of the head, without case; another head 412 (chosen) | No git objects | The client's grammar for a commit [V-code]; IDs no one guesses | Not git's IDs, which no client of L3 computes (git is not offered, Q-HF-81) |
| (b) git's SHA-1 over a tree and commit object | The Hub's IDs | A git client could check them | git's object model per commit, for a git Quader does not serve |
| (c) `parentCommit` of 40 characters alone | Exact | — | The client sends 5 or more [V-code] |

**Choice:** (a). **Applied in the spec:** R-HF-020, R-HF-025.

### Q-HF-77 · Branch and tag names read one way, main stays, a tag does not move

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) R-HF-002's revision grammar, not 40 hexadecimal characters, not `refs/`; one name for one branch or tag; `main` kept; a tag never moves (chosen) | Create needs `deploy`, delete `delete` | A `{rev}` in a URL resolves to one thing; a tag names what a release named | A branch and a tag of one name, which git allows, are refused |
| (b) Branches and tags apart, as git keeps them | git's freedom | — | `resolve/v1/…` names two commits; the Hub's precedence is not verified [NV] |
| (c) Tags that move | Fewer steps for a moving label | — | A pinned revision changes under its readers |

**Choice:** (a). What a name may hold beyond the grammar is [Q-HF-184](#q-hf-184--a-name-that-comes-in-a-body-keeps-the-rules-of-a-name-in-a-url-an-upstreams-listing-does-not-have-to);
how many a model holds is [Q-HF-185](#q-hf-185--a-new-name-past-10000-branches-and-tags-is-refused-and-so-is-a-restore).
**Applied in the spec:** R-HF-026.

### Q-HF-78 · A local commit's files are items of the commit

Status: **Decided by the owner on 2026-12-14**: option (a), the gross size counted once per commit, by his rule of 2026-12-03 "Immer
Brutto".

Context: a new commit keeps most files of its parent. The answer decides what a quota on a Hugging Face repository counts, which no
client source answers: the clients see the same listing either way.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every file of a commit is an item of the commit's version; an unchanged file is linked again by its content address (chosen) | One version per commit, whole | Every per-version operation works as in every format: a cleanup rule frees the weights of old commits, the trash takes a commit, a version's page lists its files; the bytes are stored once | The gross size (R-STOR-029) counts an unchanged file once per commit: 20 commits of a 10 GB model count 200 GB (R-HF-020) |
| (b) One item per distinct file; a commit's listing names items of earlier commits | A version holds its changed files | The gross size is the stored bytes | Removing an old commit could free a file a newer commit lists: every cleanup, trash and copy checks every later listing, unlike every other format |

**Choice:** (a). Its cost is in a number the quota reads; the cost of (b) is in what a removal may delete.
**Applied in the spec:** R-HF-020, R-HF-036.

### Q-HF-79 · A virtual resolves a model to one member, writes go to the deployment target and answer with the virtual's address

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One member per model and request (chosen) | R-REPO-019's order after claims; every route of the request from that member | A model's commits, listing and files come from one place | A model of one ID in a local and a remote member shows only one of them; the first upload of an ID a remote member serves needs `manage` (R-REPO-048) |
| (b) Members' refs and listings merged | One view of all | — | Two `main`s conflict; a commit's listing from two sources has no identity |
| (c) Writes refused through a virtual | Nothing to route | — | Against R-REPO-021's deployment target and one endpoint per team |

**Choice:** (a). **Applied in the spec:** R-HF-035.

### Q-HF-80 · A model is removed to the trash as one operation; a commit a ref names is not removed alone

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A model's removal trashes everything in one operation; a commit a branch or tag names answers 409; a restore over a model or a dataset created again answers 409 `package_exists` (chosen) | — | No ref names a missing commit; a restore never mixes two histories | A named commit is removed only after its refs |
| (b) A commit's removal moves its branches to its parent | — | One step | History a client pinned changes without its act |
| (c) A restore merged into the new model | — | Nothing refused | Two `main`s |

**Choice:** (a). **Applied in the spec:** R-HF-036.

### Q-HF-81 · What L3 does not offer: pull requests, git, copies from another repository, the card's check

Status: **Decided by the development agent on 2026-12-13** (package FC-10) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not offered (chosen) | `create_pr=1` answers 400; git's smart HTTP, `lfs-files/duplicate`, the commits list, settings and datasets 404; `validate-yaml` answers no errors | `hf upload` and the write calls of `huggingface_hub` work; a client that needs the rest fails with an answer that names it | No review flow, no `git clone`, no copy across repositories |
| (b) Pull requests | `refs/pr/N` and discussions | A review flow | A second write model with its own refs and pages |
| (c) git over HTTP | `git clone` of a model | git's tools | A git server: objects, packs, pointer files |
| (d) `validate-yaml` checks the card | The Hub's warnings | — | The Hub's metadata schema to keep in step; Quader reads the card bounded where it shows it (R-HF-019) |

**Choice:** (a). **Applied in the spec:** R-HF-021, R-HF-025, [Deferred](#deferred). **Revised** on 2026-12-19 by
[Q-HF-137](#q-hf-137--a-dataset-is-a-second-repository-type-of-the-format-huggingface-on-this-page-and-at-the-same-endpoint): datasets are
offered (R-HF-042); the rest of (a) stands for them too.

### Q-HF-82 · A cleanup rule keeps the commit each name resolves to in the remote's stored documents

Status: **Decided by the development agent on 2026-12-14** (package FC-21) — selected from the options below; it stands until the owner
objects.

A remote stores the refs when a client listed them and the model info of each revision a client named; the Hub moves and deletes branches
and tags. The core keeps only a model's highest commit by its text (R-STOR-038), which is no commit a client asks for by name.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The names of the stored documents, each at the commit its newest document names, as the model's page shows them (chosen) | A moved name protects the commit the remote learned last; a deleted name protects its commit while the remote answers the name with it (Held) | Exactly the commits the remote answers a name with; one reading of the documents for the page and the rule, no request upstream | A name no client asked for since it moved keeps its old commit; a deleted name held kept its commit from every rule (until [Q-HF-15490](#q-hf-15490--a-name-the-remote-learned-its-upstream-deleted-protects-no-commit)) |
| (b) The stored refs alone | — | One document | `huggingface_hub` never reads the refs: `main` of a remote only `hf` reads is protected by nothing |
| (c) The Hub's refs, read at the run | — | Always the Hub's names | A run that fails while the upstream does, and a held name the remote still answers loses its commit |

**Choice:** (a). **Applied in the spec:** R-HF-004; [storage.md](../storage.md) R-STOR-038;
[ADR-499](../../decisions.md#adr-499--a-branch-or-tag-a-hugging-face-remote-stores-protects-its-commit-from-a-cleanup-rule).

### Q-HF-83 · The stored refs are read without the package's lock, and a read past its bounds fails the run

Status: **Decided by the development agent on 2026-12-14** (package FC-21) — selected from the options below; it stands until the owner
objects.

The engine asks a protector again after it took the package's row lock, which holds back a writer that takes it (an npm dist-tag). A remote
writes a model info or the refs as a cache entry, without the package's lock, and before the commit's files.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the documents as they are committed when the engine asks; a read past R-HF-014's bounds fails the call (chosen) | A name the remote moves between that read and the removal's commit is learned by the next run ([H-3553](#h-3553--a-name-the-remote-moves-during-a-removal-can-name-a-commit-whose-files-are-gone)) | No lock on the path of every metadata fill; nothing protected is removed because a model's documents were too many to read | The window of one transaction |
| (b) Every fill of a model info or the refs takes the package's row lock | — | No window | A lock on the hot read path of every client, waiting behind a cleanup's removal |
| (c) Past the bounds, protect nothing | — | The run goes on | It removes `main`'s commit of a model with many documents |

**Choice:** (a). **Applied in the spec:** R-HF-004.

### Q-HF-84 · The LZ4 frame of a Xet chunk is decoded by pierrec/lz4/v4

Status: **Decided by the development agent on 2026-12-14** (package FC-14) — selected from the options below; it stands until the owner
objects.

Schemes 1 and 2 store LZ4 frames as lz4_flex writes them [V-code]. The repository has no list of allowed licences; every module of the
build is under Apache-2.0, MIT, BSD-2-Clause or BSD-3-Clause, one under MPL-2.0 ([signatures.md](../signatures.md)), and the image is built
with `CGO_ENABLED=0`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `github.com/pierrec/lz4/v4` v4.1.35 (chosen) | A Go LZ4 module without cgo | BSD-3-Clause (LZ4's own code BSD-2-Clause); no dependency of its own; the whole frame format: concatenated frames, linked blocks, checksums; assembly decoders for amd64 and arm64; fuzzed upstream | One module more; a crafted frame may declare 4 MiB blocks, which the decoder holds once per chunk |
| (b) A frame decoder of Quader's own over the block format | No module | — | A second parser of a compression format to fuzz and keep right, for what (a) does |
| (c) A cgo binding of liblz4 | The reference library | — | The image is built without cgo |

**Choice:** (a). The reader copies the decoder's output into a buffer of the declared length and stops at the first byte past it.
**Applied in the spec:** R-HF-032.

### Q-HF-91 · The Bastion's list of a model's commits carries their refs, dates and declared sizes

Status: **Decided by the development agent on 2026-12-14** (package FC-23) — selected from the options below; it stands until the owner
objects.

A Bastion's model page is the main installation's view (R-UI-228) over the catalogue's list of the package's versions, which the builder
read without `include=refs`: every commit was named "Commit stored …", undated, and the list opened on **Fetched** (Q-HF-55). The page of a
version and the package's **Latest** carried the names already, from the version's metadata and `latestRefs`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The builder reads every package's list with `include=refs` and `include=declaredSize`, as the main installation's model page asks (chosen) | The catalogue's list is the main installation's answer, with the members it already has | No interface change: the document's members are the API's (`PackageVersionSummary`), which the shared view reads; one query for every format, whose adapters answer the members as none | Every list's read describes the details, which `include=digest` makes it do already |
| (b) The same, for a model's list alone | — | A format other than Hugging Face asks for nothing new | A format test in the builder for members every other format answers as none |
| (c) The Bastion's application reads the names from each version's document | No builder change | — | One document per commit for a list where [bastion.md](../bastion.md) R-BAS-118 reads one |

**Choice:** (a). The interface version stays 26: no route, type or member of the interface changes; a list's rows are the management
API's shape, which a Bastion serves as the builder wrote them (R-BAS-103) and whose `refs` and `committedAt` its application already reads. A ref that moves reaches the Bastion's list at the builder's next run after the remote
stored the document that moved it ([bastion.md](../bastion.md) Q-BAS-566). **Applied in the spec:** R-HF-014; [bastion.md](../bastion.md)
R-BAS-104.

### Q-HF-86 · A commit's files are removed together

Status: **Decided by the development agent on 2026-12-14** (package FC-11) — selected from the options below; it stands until the owner
objects.

A removal through the items API, `/files/` or a job can name single files of a commit (R-STOR-018); the commit's listing names every
file (R-HF-020).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A removal that takes some of a commit's files and leaves others answers 409; the commit goes when its last file goes (chosen) | One commit, one unit, as its version is | The listing never names a file the repository lost; a version's delete, a cleanup rule and a model's delete take whole commits anyway | A single file of a commit is not removed by the items API: a new commit leaves it out (R-HF-025's `deletedFile`) |
| (b) The file goes, the listing keeps it | — | Any removal passes | `resolve` of a listed file answers 404 and `hf download` of the snapshot fails |
| (c) The file goes and the listing drops it | — | The listing stays true | A commit changes after it was made: its ID no longer names one tree |

**Choice:** (a). A file a later event of the same removal takes counts as taken (`ItemsEvent.InScope`).
**Applied in the spec:** R-HF-036.

### Q-HF-87 · A file of a local repository arrives only in a commit

Status: **Decided by the development agent on 2026-12-14** (package FC-11) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The storage hook refuses a file that comes without its commit with 409; the commit route hands the commit to the first file's commit (chosen) | `PUT` through `/files/` and every upload that is no commit is refused | A model's tree is always a commit's; one transaction writes the commit's rows, its items and the branch | No plain upload of a model's file |
| (b) A file uploaded alone makes a commit of its own on `main` | — | `curl` uploads | A commit per file, a summary nobody wrote, and a second write path beside R-HF-025 |

**Choice:** (a). It is the same answer as a copy's (`NoCopy`, Q-STOR-741).
**Applied in the spec:** R-HF-020.

### Q-HF-88 · A route of L3 not yet built answers 501, a Xet read or a page 404

Status: **Decided by the development agent on 2026-12-14** (package FC-11) — selected from the options below; it stands until the owner
objects.

R-HF-021's table is declared whole by FC-11 so that the packages beside it own only their handlers.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A write answers 501 once the caller holds the route's action on the model, `create_pr` 400 first; the Xet token, the Xet reads and the pages answer 404 `EntryNotFound` (chosen) | The answers each package replaces | `huggingface_hub` falls back to the plain download on a 404 of a Xet read, as on L1 (R-HF-008); a 501 names an operation that exists and is not built | A client that writes learns no more than "not built" |
| (b) Every route of L3 answers 404 until built | — | One answer | A write looks like a wrong address |
| (c) Declare a route only with its handler | — | Nothing answers before it works | Every package edits the one route table, and the kit's route checks change with each |

`POST api/validate-yaml` is a step of a commit: it has the kind upload with the action read, so a virtual sends it to its deployment
target with the commit and a Bastion refuses it as a write.

**Choice:** (a). **Applied in the spec:** R-HF-021. The Xet token and the Xet reads answer since package FC-17 (R-HF-029, R-HF-034); the
pages redirect since FC-19 ([Q-HF-115](#q-hf-115--a-models-and-a-commits-url-answer-302-to-its-page-and-read-nothing)).

### Q-HF-97 · Only a file in LFS signals Xet

Status: **Decided by the development agent on 2026-12-14** (package FC-16) — selected from the options below; it stands until the owner
objects.

R-HF-033 signals Xet for a file above the threshold. A file in git names a git blob SHA-1 and no SHA-256 (R-HF-005), and the reconstruction
finds a file by its SHA-256.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A file in git gets no signal whatever its size (chosen) | `X-Xet-Hash` names the SHA-256 of the listing's `lfs` | The hash a client sends back is the one the reconstruction finds; the Hub keeps every large file in LFS | A threshold set below a file in git reads it by HTTP |
| (b) Hash a file in git to signal it | — | Every file above the threshold reads alike | A read of the whole file at a `HEAD` |

**Choice:** (a). **Applied in the spec:** R-HF-033.

### Q-HF-98 · The read token's `casUrl` names the commit

Status: **Decided by the development agent on 2026-12-14** (package FC-17) — selected from the options below; it stands until the owner
objects.

A reconstruction names a file by its SHA-256 alone, and a remote's file not stored yet is known only from its commit's listing (its size,
its path).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `casUrl` is `<repo URL>/api/xet/read/{id}/{commit}`, the commit of the token route's revision (chosen) | Every Xet read names the listing it reads; the grammar is read from the end, so a model of one segment (`gpt2`) reads as one of two | One listing read per request, by its commit, as every immutable read (R-HF-005); a commit the delivery rules refuse is refused at the read | A token is asked per commit, as the `Link` of a `HEAD` names one anyway |
| (b) `casUrl` without the commit, the file found by its SHA-256 among the model's stored files | The spec's first form | — | A remote's file not stored has no row to find; every listing of the model would be searched |

**Choice:** (a). **Applied in the spec:** R-HF-021, R-HF-029, R-HF-034.

### Q-HF-99 · A remote's file not stored starts its background download at the reconstruction

Status: **Decided by the development agent on 2026-12-14** (package FC-17) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The reconstruction answers from the listing and tells the remote of a probe of the file; each link tells it again and answers 503 with `Retry-After: 30` until the file is stored (chosen) | R-REPO-065's probe and its background download | The download starts one request earlier; what the remote fetches is decided as for every probe (`downloadOnProbe`, the cache's `storeArtifacts`, the delivery rules) | A remote with `downloadOnProbe` off starts nothing (H-3625, closed by [Q-HF-123](#q-hf-123--a-xet-reconstruction-starts-its-files-download-whatever-downloadonprobe-says)) |
| (b) A link fetches the file itself | — | Works whatever the settings | A fetch of up to 150 GiB inside one xorb request, retried by six clients' links at once |

**Choice:** (a). **Applied in the spec:** R-HF-034. *Amended on 2026-12-14 by SW-8
([Q-HF-123](#q-hf-123--a-xet-reconstruction-starts-its-files-download-whatever-downloadonprobe-says)):* the reconstruction and its links
are downloads, not probes, so `downloadOnProbe` no longer holds the download back.

### Q-HF-100 · Every Xet read is volatile

Status: **Decided by the development agent on 2026-12-14** (package FC-17) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The token route, both reconstructions and the xorb route have the kind `Volatile` (chosen) | Passed per request, kept by no Bastion or cache (R-BAS-013) | A token and a link with a grant are one caller's; a xorb is bytes the format writes, with no content address of a stored item (kit check 3); no Bastion keeps a token; a xorb stays a transfer of the download limits, admitted by `ItemStore.OpenRange` ([usage-and-limits.md](../usage-and-limits.md) R-LIM-007) | A Bastion fetches every xorb again |
| (b) The token `Computed`, the reconstruction `Metadata`, the xorb `Download` | The kinds of their shapes | — | A Bastion would keep one caller's token and grants for the next; a `Download` must serve a stored item through `Items.Serve` |

**Choice:** (a). **Applied in the spec:** R-HF-021, R-HF-034. *Amended on 2026-12-14 by FC-45
([Q-HF-118](#q-hf-118--a-bastions-ask-for-a-xorbs-source-is-answered-with-the-stored-file)):* the xorb route stays `Volatile`, and a
Bastion's ask for its source is answered with the stored file, which the Bastion keeps; its "Against" no longer holds for a file within
the Bastion's largest object. *Amended on 2026-12-30:* volatile is the response's class; the decision is an artifact's
([architecture.md](../architecture.md) Q-ARCH-140600).

### Q-HF-101 · A Xet read counts one download at the reconstruction of the file's first byte

Status: **Decided by the development agent on 2026-12-14** (package FC-17) — selected from the options below; it stands until the owner
objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A reconstruction whose range starts at byte 0 counts one download of the stored file (chosen) | `Items.RecordDownload` | One count per `hf download`, as a `GET` of `resolve` counts one; a resumed download, whose range starts later, counts none | A reconstruction a client asks again after an expired link counts again; a remote's file not stored yet at that request counts none |
| (b) Count each xorb | — | Every byte counted | A file of 100 GB counts 1,526 downloads |
| (c) Count none | — | — | A model read by Xet shows no downloads |

**Choice:** (a). **Applied in the spec:** R-HF-034.

### Q-HF-92 · A commit that holds no file is a version without an item

Status: **Decided by the development agent on 2026-12-14** (package FC-12) — selected from the options below; it stands until the owner
objects.

`create_repo`'s first commit holds no file (Q-HF-73), and a commit that deletes every file holds none either. Every other commit's
version is made by the ingest commit of its first file.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A version row without a lead item, written with its commit, its listing and the branch in one transaction of its own (chosen) | The ingest commit is for files; an empty commit needs none | Model info, refs and a branch work at once; no placeholder file in the tree | The trash holds items, so an empty commit follows the trashed files of its history ([Q-HF-126](#q-hf-126--a-deleted-models-commits-that-hold-no-file-follow-the-trashed-files-of-their-history)) |
| (b) A hidden placeholder item per empty commit | Every commit has a lead | The trash takes and restores it | A file no listing names, kept out of every read, count and quota by a rule of its own |
| (c) An empty commit refused | — | Nothing to keep | `create_repo` has no commit to put `main` on (Q-HF-73) |

**Choice:** (a). **Applied in the spec:** R-HF-020, R-HF-036.

### Q-HF-93 · A model created again is told by the first commit of its history

Status: **Decided by the development agent on 2026-12-14** (package FC-12) — selected from the options below; it stands until the owner
objects.

A restore over a model or a dataset whose ID was created again since answers `package_exists` (Q-HF-80). The restore sees versions: the
restored ones and the live ones beside them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every commit's version records `root`, the first commit of its model's history; a restored version whose root differs from a live one's refuses the restore (chosen) | One attribute, written once | A restore of part of a model's commits beside the rest passes; one over a new history is refused, the empty first commit purged or not | — |
| (b) Any live version refuses the restore | — | Nothing to record | A commit trashed alone (Q-HF-86) could never be restored while its model lives |
| (c) A model generation counter in the side tables | — | Explicit | A column and a migration for what one attribute says |

**Choice:** (a). **Applied in the spec:** R-HF-036.

### Q-HF-94 · A local recursive tree lists no folder entry

Status: **Decided by the development agent on 2026-12-14** (package FC-12) — selected from the options below; it stands until the owner
objects.

The Hub's recursive tree lists a folder as an entry with a git tree's id. Quader keeps no git trees (Q-HF-76).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The files alone, as FC-11 built (chosen) | No folder entry in a recursive tree; a non-recursive tree derives its folders | No client of L3 needs them: `snapshot_download` keeps the files of the tree, `list_repo_files` (which `hf upload --delete` reads) too, and `hf upload` reads preupload's `oid` [V-code] `_snapshot_download.py`, `hf_api.py` | A client that counts folders sees none |
| (b) Folder entries with an `oid` of Quader's own | The Hub's entry count | — | An `oid` that is no git tree's id, which no client can check |
| (c) git tree ids computed per commit | The Hub's answer | — | git's object model for one field no client reads |

**Choice:** (a). **Applied in the spec:** R-HF-020.

### Q-HF-95 · A commit without parentCommit is built again on a moved head, three times at most

Status: **Decided by the development agent on 2026-12-14** (package FC-12) — selected from the options below; it stands until the owner
objects.

A commit's listing is built from the head before its transaction, which stores its new files; the transaction finds the head again under
the model's lock.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A head that moved meanwhile refuses the transaction; without `parentCommit` the commit is built again on the new head, at most three times, then 412; with it, 412 at once (chosen) | Q-HF-76's "the head its transaction finds" | Two commits on one branch never lose one, and the listing is always the parent's | Under a burst of commits on one branch a commit can fail after three rounds |
| (b) The listing built inside the transaction | — | No round | The new files' spools and the kept files' reads inside the model's lock, which holds every writer of the model |
| (c) The last commit wins | — | Simple | A file one client committed silently leaves the branch |

**Choice:** (a). **Applied in the spec:** R-HF-025.

### Q-HF-102 · An LFS object's session is found by the caller, the model and the SHA-256

Status: **Decided by the development agent on 2026-12-14** (package FC-13) — selected from the options below; it stands until the owner
objects.

The URLs of an object carry no session (the batch opens none, R-HF-028), its parts reach any replica, and the commit names the object by
its oid alone (R-HF-025).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The session declares the SHA-256 at its start; one live session per principal, addressed repository, model and SHA-256, found by that key (chosen) | `Hold` and `Find` of R-STOR-011's held session ([ADR-537](../../decisions.md#adr-537--an-upload-session-declares-its-blobs-sha-256-at-its-start-and-waits-assembled-for-the-commit-of-another-request)) | No table and no migration: the finalize's `digest` column, the principal's live-session index; another caller's upload of the same object is never found (Q-HF-65) | Two clients of one token uploading the same object share one session; the session takes the bytes in order, so the second writes nothing |
| (b) A session ID in the URLs, minted by the batch | The batch opens the sessions | A lookup by ID | A batch of 256 objects opens 256 sessions ahead of any byte; the commit, which names only the oid, still needs (a)'s lookup |
| (c) A table of its own from the oid to the session | — | The session row unchanged | A second row with the session's life to keep in step with it |

**Choice:** (a). **Applied in the spec:** R-HF-025, R-HF-028; [storage.md](../storage.md) R-STOR-011.

### Q-HF-103 · An LFS part's ETag names the part, not its bytes

Status: **Decided by the development agent on 2026-12-14** (package FC-13) — selected from the options below; it stands until the owner
objects. It changes R-HF-028's first wording, an ETag of the part's SHA-256.

`huggingface_hub` copies each part's `ETag` into the completion and compares nothing [V-code] `lfs.py`; the object's SHA-256, checked when
the session is assembled, decides what is stored.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `"<oid>-<n>"` (chosen) | The part's number of the object | The retry of a received part is answered without reading its body ([Q-HF-71](#q-hf-71--an-lfs-part-that-arrives-early-waits-for-its-turn)); the completion checks every ETag exactly without storing one | The ETag says nothing about the part's bytes |
| (b) The part's SHA-256 | R-HF-028's first wording | An ETag of the content | A retry must read its body again to answer; the completion can check only the ETags' form unless every part's digest is stored |
| (c) The object store's ETag of the part | S3's own | — | Part n of the object is not part n of the session's multipart upload, which cuts its own parts and tails (R-STOR-011) |

**Choice:** (a). **Applied in the spec:** R-HF-028.

### Q-HF-112 · A write through a virtual runs on the target and keeps the virtual as the addressed repository

Status: **Decided by the development agent on 2026-12-14** (package FC-18) — selected from the options below; it stands until the owner
objects.

Every answer of a write names the virtual's address (R-HF-035): `url`, `commitUrl`, the LFS URLs, the upload grants bound to them, and the
Xet token's `casUrl`. Each is built from the request's addressed repository.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The local handler on the target as a member of the virtual: `Request.Member`, the virtual stays the addressed repository (chosen) | One wrapper around every write row (`onTarget`) | The URLs, grants and tokens name the virtual with no line in a handler; FC-13's and FC-15's rows serve through the virtual unchanged; a write is decided on the target as the dispatcher decided it, through the virtual's gate as a read through it is | A token scope must still name the target for the write: the lift of Q-AUTHZ-163 is a read's alone |
| (b) `Request.WriteTarget`, as OCI and Ollama do | The target as if addressed directly | A read inside a write is decided on the target alone | Every handler that builds a URL, a grant or a token needs the virtual's key passed beside the request; FC-15's rows would need code of their own |
| (c) A 307 to the target's address | No delegation | Nothing to build | The client parses the answers below the endpoint it was given [V-code], so it would build its next requests on the target's address |

**Choice:** (a). **Applied in the spec:** R-HF-035.

### Q-HF-107 · A shard's file carries its SHA-256

Status: **Decided by the development agent on 2026-12-14** (package FC-15) — selected from the options below; it stands until the owner
objects. It changes R-HF-031's first wording, under which the computed SHA-256 stood for a file without the extension.

A file is held, as an LFS object is, in an upload session opened by its SHA-256 before its first byte (R-HF-028, ADR-537); huggingface_hub
always passes the SHA-256, so every shard it sends carries the extension [V-code] `_commit_api.py` `_sha256_arg`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A file without the extension refuses the shard with 400 before anything is held (chosen) | The session opens by the shard's SHA-256 | One pass over the xorbs; the same session as LFS; the commit's `oid` still decides | A client of xet-core alone that omits the SHA-256 cannot upload; none writes to a Hugging Face endpoint without huggingface_hub |
| (b) Decode the file once to compute the SHA-256, then again into its session | — | Takes every shard | Each file read and decoded twice |
| (c) Spool the file, then hold it | — | One decode | A third copy of every file staged beside the xorbs and the session (H-3521) |

**Choice:** (a). **Applied in the spec:** R-HF-031.

### Q-HF-108 · A Xet upload's xorbs are held sessions of one group, removed by the shard that reads them

Status: **Decided by the development agent on 2026-12-14** (package FC-15,
[ADR-541](../../decisions.md#adr-541--upload-sessions-of-one-group-count-once-and-a-session-can-be-found-by-its-binding-and-read-back)) —
selected from the options below; it stands until the owner objects. It changes R-HF-030's first wording, under which the xorbs were removed
when commits had linked every file.

A shard reads its xorbs at random (each segment a range of a xorb's chunks), after every xorb of the upload has arrived, possibly on
another replica.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Each xorb an upload session of its own, held under the binding of the model, the session and its hash, joined by a unit separator, and found by it; the sessions of one group count once toward `max_open_sessions`; the shard removes the xorbs it read once its files are held (chosen) | `Hold`, `Assemble`, `FindBound`, `Read` of R-STOR-011 | No table and no migration; staged bytes, expiry and cleaning as every session; a xorb only its principal finds (Q-HF-65) | A later shard that names a xorb an earlier one read fails (R-HF-030); a xorb is read back into the spool for its shard |
| (b) One session for the whole upload, every xorb appended | One row | — | A shard would read an open multipart upload at random; a xorb's offset needs a table |
| (c) A xorb as a blob of the content store | Reads by digest | — | A xorb becomes content any caller's shard could name, against Q-HF-65; collected by reference |
| (a′) As (a), the xorbs removed when the commit takes the files | — | A later shard finds them | The commit does not know which xorbs a file came from; they stay staged until expiry |

**Choice:** (a). **Applied in the spec:** R-HF-030, R-HF-031; [storage.md](../storage.md) R-STOR-011, R-STOR-117.

### Q-HF-109 · The Xet token's binding and the casUrl's session ID

Status: **Decided by the development agent on 2026-12-14** (package FC-15) — selected from the options below; it stands until the owner
objects.

R-HF-029 binds a Xet token to the Quader token it narrows (the read token's binding,
[ADR-535](../../decisions.md#adr-535--the-format-contract-carries-the-xet-token-and-a-ranged-read-of-a-stored-item), which the write token
shares), and R-HF-030 answers 404 to another principal's request into a session, which no row records before its first xorb.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The token is bound to the SHA-256 of the PAT, SAT or CI token the token route's request presents; the session ID is 128 random bits and a 128-bit tag, the SHA-256 of the caller (as its upload sessions are scoped), the model and the nonce (chosen) | The stage verifies the binding as for every registry token; a CAS request checks the tag before a byte | A revocation ends the token within the token cache's bound; another caller's or model's request is 404; no row | A session, a registry token or a grant gets no Xet token (403); the tag is no secret, it only separates callers whose scopes the sessions separate anyway |
| (b) A row per session at the token route | — | A lookup | A row per refresh, which hf_xet ignores [V-code] |
| (c) No tag: the scope separates the callers | — | Nothing to compute | Another caller's request runs as an upload of its own instead of 404 |

**Choice:** (a). **Applied in the spec:** R-HF-029, R-HF-030; [security/huggingface.md](../../security/huggingface.md).


### Q-HF-113 · The screen's Upload files drives the format's own write routes with an upload token

Status: **Decided by the development agent on 2026-12-14** (package FC-19) — selected from the options below; it stands until the owner
objects.

R-HF-037 asks for one commit of chosen files from the screen. The screen's other uploads send a client's publish to the format's routes
with the caller's upload token of five minutes (Q-ANS-140); a Hugging Face repository has no `/files/` address.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The browser calls create, branch, preupload, the LFS batch and its grants, and the commit, as `hf upload` does, with the upload token (chosen) | `huggingface-api.ts`; `ScreenPublish` of the format answers its protocol base | Every check of a commit is the client's: no second write path; a virtual sends it to its deployment target as it sends a client's | A file by LFS is hashed in the browser, whole in memory: the screen takes up to 1 GB a file and names `hf upload` above it |
| (b) A management API route that takes the files and commits on the server | One request | Any size, streamed | A second write path whose checks, audit and claims must stay the commit's |
| (c) The Xet upload from the browser | — | The client's default way | Needs FC-15's routes and a Xet client in the browser |

**Choice:** (a). **Applied in the spec:** R-HF-037. *The bound of 1 GB ended on 2026-12-16 (LO-16): the browser hashes a file in slices
([Q-HF-135](#q-hf-135--the-screen-hashes-a-file-in-slices-with-a-sha-256-of-its-own)).*

### Q-HF-114 · A file above the Xet threshold stays out of a Bastion's reach until the Bastion serves Xet

Status: **Decided by the development agent on 2026-12-14** (package FC-19) — selected from the options below; it stands until the owner
objects.

H-3626: `huggingface_hub` reads a file above the threshold by Xet alone, and a Bastion reads no Xet token. The brief asked whether plain
HTTP is the simplest correct answer.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The Bastion drops the Xet signals and serves the file by plain HTTP | As for a file below the threshold | Nothing new in the Bastion | The client refuses a plain download above 50,000,000,000 bytes [V-code] `constants.py` `MAX_HTTP_DOWNLOAD_SIZE`: it answers only an installation that lowered the threshold, never the default |
| (b) The Bastion serves Xet: it reads the Xet token, forwards the read token's question, and serves the reconstruction and the xorbs from the file it keeps | R-HF-034 at the Bastion | Closes H-3626 for every size | More than a day: a credential kind of the Bastion's own, grants it mints, a new interface version (bastion.md R-BAS-019, R-BAS-052) |
| (c) The gap stays, stated exactly, and (b) is a package of its own (chosen) | H-3626's text names what ends it | No half answer ships | A file above 50 GB is read from the main installation |

**Choice:** (c), with (b) the recommendation for a package of its own. **Applied in the spec:** H-3626. *Option (b) built on 2026-12-14 by
FC-45 ([bastion.md](../bastion.md#q-bas-570--a-bastion-serves-a-xet-read-the-main-installation-answers-the-token-and-the-reconstruction-the-bastion-synthesizes-the-xorbs-from-the-file-it-keeps) Q-BAS-570), without the Bastion's own credential kind and grants of the "Against": the main installation answers
the token and the reconstruction and verifies every xorb's grant; H-3626 is closed. What remains is the Bastion's
([security/bastion.md](../../security/bastion.md#h-3649--a-xet-read-file-above-the-bastions-largest-object-is-read-from-the-main-installation-for-every-xorb) H-3649).*

### Q-HF-115 · A model's and a commit's URL answer 302 to its page and read nothing

Status: **Decided by the development agent on 2026-12-14** (package FC-19) — selected from the options below; it stands until the owner
objects. It ends Q-HF-88's 404 of the pages.

`hf upload` prints `<repo URL>/{org}/{name}/commit/{commit}` [V-code], and a person opens it in a browser.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) 302 to the model's or the commit's page in the addressed repository's project, `Cache-Control: no-store`, without reading the model (chosen) | The dispatcher's read decision is the only check | The page decides what the reader sees, a model that does not exist included; no read beside the page's | A model that does not exist redirects first and answers on its page |
| (b) Read the model first, 404 `RepoNotFound` for none | — | A client gets the Hub's answer | One read more for an address only a browser opens; the page reads it again |
| (c) An HTML page at the protocol address | — | No second request | A second UI beside the screens |

**Choice:** (a). **Applied in the spec:** R-HF-021, R-HF-037.

### Q-HF-116 · A stored file's download URL is its resolve URL by commit

Status: **Decided by the development agent on 2026-12-14** (package FC-19) — selected from the options below; it stands until the owner
objects.

The API built a file's `downloadUrl` as the protocol base and the stored path, `{id}/{commit}/{file}` (Q-HF-78), which no route matches;
a Bastion copies that URL's path into its `contentUrl`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An optional method of the format contract, `DownloadPath`, answers the path a client downloads a stored file at: `{id}/resolve/{commit}/{file}` (chosen) | [ADR-543](../../decisions.md#adr-543--the-format-contract-gains-the-path-a-client-downloads-a-stored-file-at) | The shared API stays free of a format's paths; the Bastion is fixed with the API | One more optional capability |
| (b) A case for the format in `packages_api.go` | — | Short | A format's layout in shared code |
| (c) Store files at the path of their `resolve` route | — | No mapping | Changes Q-HF-78's layout and every reader of it |

**Choice:** (a). **Applied in the spec:** R-HF-037; [architecture.md](../architecture.md) R-ARCH-008.
### Q-HF-117 · Every commit is recorded as the publish of a version

Status: **Decided by the development agent on 2026-12-14** (package FC-46) — selected from the options below; it stands until the owner
objects.

A local model's commit is a version (R-HF-020), but `package.published` was written for the model's create alone.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `package.published` for every commit, with its files; the create's with the guards of a first version (chosen) | `recordLocalCommit` records it in the commit's transaction | Every other format writes one per version; the audit log and a webhook see each version and who wrote it | An event per commit of a busy model |
| (b) The create alone (as built) | — | Fewer events | A model's versions after the first are invisible to the audit log's publishes and to a webhook |
| (c) Only a commit on `main`, or one a tag names | — | Fewer events for work on branches | A branch's commit is stored and served all the same; a tag moves later than its commit |

**Choice:** (a). **Applied in the spec:** R-HF-022; [security page](../../security/huggingface.md). A commit costs one row of the audit log
beside its files' own events, so a busy model costs what a busy package of any other format costs.

### Q-HF-118 · A Bastion's ask for a xorb's source is answered with the stored file

Status: **Decided by the development agent on 2026-12-14** (package FC-45) — selected from the options below; it stands until the owner
objects. Its entry in the decision log: [ADR-554](../../decisions.md#adr-554--the-format-contract-gains-a-bastions-ask-for-the-stored-file-a-volatile-answer-is-computed-from).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `xetXorb` answers a request with `SourceMaxBytes` at least the file's size with the stored file through `Items.Serve`, after `Items.Check`, without the caller's `Range` (chosen) | The route whose grant the main installation verifies hands out the file | No second address; the grant decides as for the xorb | A `Volatile` route serves a stored item (kit check 7 relaxed, ADR-554) |
| (b) The Bastion reads the file by `resolve` | A route that serves files already | No contract change | A xorb link carries a grant, no Quader token: the Bastion has no credential for `resolve` |
| (c) Nothing kept; every xorb passed through | As before | Nothing to build | The largest files cross the connection once per reader and xorb |

**Choice:** (a). A ranged read asks no gate, so the handler calls `Items.Check` first, for the file and for the xorb. **Applied in the
spec:** R-HF-034, Q-HF-100.

### Q-HF-121 · A local or a virtual repository's download example names a model of the repository

Status: **Decided by the development agent on 2026-12-14** (package RS-31) — selected from the options below; it stands until the owner
objects.

The download snippets named a model of the Hub (`Qwen/Qwen2.5-0.5B-Instruct`) for every class, which a local repository does not hold.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An install template per class: a remote's names a model of the Hub, a local or a virtual repository's the model the upload writes, `acme/my-model` (`hf.install.local`, `llama.cpp.install.local`) (chosen) | Go's setup does the same for its local and remote module | The example is one the repository can hold, the same name as the upload above it | Two templates per client |
| (b) The repository's first model where the screen knows one | The setup dialog reads a model list | A name the reader recognises | The dialog knows no package today; a read per opening for an example |
| (c) The Hub's model for every class (as built) | — | One template | A local repository's reader downloads a model it never holds |

**Choice:** (a). **Applied in the spec:** R-HF-013, R-HF-014; [setup.go](../../../internal/formats/huggingface/setup.go). A virtual
repository takes the local example too: its upload goes to its target, and the model it writes is the one the download then names.

### Q-HF-122 · The model card's body is wiki content, and the format says so

Status: **Decided by the development agent on 2026-12-14** (package RS-33) — selected from the options below; it stands until the owner
objects.

R-AUTHZ-034 and R-HF-018 call the card's body wiki content, and every surface that shows it asks the wiki (the README answer and
`hasReadme` through `Scope.MayReadWiki`, the tab Upstream through `mayReadUpstreamWiki`, a Bastion's catalogue through the public wiki),
while the format's facts said `Wiki: false`: a repository's settings offered no wiki level, and kit check 15 was skipped. No surface
showed the body to a caller who reads the artifacts and not the wiki (kit check 15 run over the format's content cases, 2026-12-14).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Wiki: true` (chosen) | The facts say what the gates already do; the settings offer the wiki level; check 15 holds every protocol answer | The level that decides who reads a card can be seen and set; Quader's own levels decide a stored card (the owner's rule of 2026-12-10) | The file `README.md` stays an artifact, so the level hides the rendered card and not the file (H-880) |
| (b) The card is no wiki content | The README answer of a model follows the artifacts | One level per model | The README answer would differ from every other format's; the spec and the gates change for nothing a reader gains |

**Choice:** (a). **Applied in the spec:** R-HF-001's facts, R-HF-018, R-AUTHZ-034; [format.go](../../../internal/formats/huggingface/format.go),
the fixture's `WikiSamples` of [conformance_test.go](../../../internal/formats/huggingface/conformance_test.go).

### Q-HF-123 · A Xet reconstruction starts its file's download whatever `downloadOnProbe` says

Status: **Decided by the development agent on 2026-12-14** (package SW-8) — selected from the options below; it stands until the owner
objects.

A remote's file above the Xet threshold that is not stored is fetched only by the background download its reconstruction starts
(Q-HF-99), and a remote whose `downloadOnProbe` is off started none: its links answered 503 until hf_xet gave up after 6 minutes
(H-3625). `downloadOnProbe` is about probes, requests that name content without fetching it; a reconstruction fetches the file.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The reconstruction and its links start the download as a download, not a probe (`formats.Probe.Download`, ADR-578) (chosen) | The host's decision skips the switch and keeps the rest: a remote that stores artifacts, the patterns, the populate permission, the queue, the limits | The file downloads on every remote that stores artifacts; the switch keeps its meaning for the format's probes | A field of the frozen contract |
| (b) `downloadOnProbe: false` is refused on this format | — | No contract change | The switch is lost for the model info and the `HEAD` of a file |

**Choice:** (a). The links' 503 keeps `Retry-After: 30`. **Applied in the spec:** R-HF-034; [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-065 step 1; [ADR-578](../../decisions.md#adr-578--a-request-that-downloads-a-file-starts-its-background-download-whatever-downloadonprobe-says).
It closes H-3625 for a remote that stores its files; one that passes them through serves them over HTTP only
(R-HF-033).

### Q-HF-124 · A model ID is what the pinned client's `validate_repo_id` takes

Status: **Decided by the development agent on 2026-12-14** (package SW-8) — selected from the options below; it stands until the owner
objects.

`ValidID` bounded an ID at 96 characters in all, so a model whose namespace and name were longer answered 404; `validate_repo_id` of
huggingface_hub 2.7.0 (`utils/_validators.py` at tag `v2.7.0`, the e2e image's version) allows 96 a segment and refuses an ID that ends
in `.git`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The client's rule: 96 characters a segment, its characters, `--`, `..`, a leading or trailing `-` or `.`, a trailing `.git` (chosen) | An ID the client sends is a name; one it refuses is none | Every model the client can name is reachable | The model columns of a local repository widen to 193 bytes (migration 00276) |
| (b) 96 in all | — | — | A model with a long organization is out of reach |

**Choice:** (a). **Applied in the spec:** R-HF-002; [names.go](../../../internal/formats/huggingface/names.go).

### Q-HF-125 · A model without a card says so in the card's words

Status: **Decided by the development agent on 2026-12-15** (package SW-45) — selected from the options below; it stands until the owner
objects.

A commit whose card the server answers none for keeps its tab **Model card** (Q-UI-2156), and the tab Upstream heads a model without a
card **Model card**; both said "This version has no README to show.", which names neither the heading nor the thing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The sentence names the card and what has none: "This commit has no model card to show." on a commit's page, "This model has no model card to show." on the tab Upstream (chosen) | Each place names what it shows: a commit's page one commit, the tab Upstream the model at its default branch | The heading, the tab and the sentence say the same thing | Two sentences more |
| (b) One sentence for both, "No model card to show." | — | One sentence | Says less than every other format's sentence |

**Choice:** (a). **Applied in the spec:** R-HF-018; `noReadme` of [package-version-view.ts](../../../web/src/app/views/packages/package-version-view.ts)
and of [upstream-docs.ts](../../../web/src/app/features/repositories/upstream/upstream-docs.ts).

### Q-HF-126 · A deleted model's commits that hold no file follow the trashed files of their history

Status: **Decided by the development agent on 2026-12-15** (package LO-3) — selected from the options below; it stands until the owner
objects.

A commit that holds no file (`create_repo`'s first commit, a commit that deletes every file) is a version without an item (Q-HF-92). The
trash can holds files: a restore and a purge take the files of one deletion and one model, with their version rows (R-STOR-023).
`delete_repo` deleted the itemless versions for good, so a model whose `main` or a tag named one came back without that name and answered
404 to its model info.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `delete_repo` trashes the empty commits with the files; a restore of a file of their history (the first commit they descend from, Q-HF-80) brings them back, the purge of its last trashed file deletes them (chosen) | The version row is trashed and restored as every version row; the commit, its empty listing and its names hang on it (migration 00268) | No table or column; the names come back from rows they never left | Restoring a commit deleted on its own before brings the model's empty commits back with it |
| (b) Record the names in the trash operation and write them back at the restore | A column of `trash_operations` | Precise to the deletion | A migration; the names point at commits that are gone, so the commits would be recorded too |
| (c) A trash operation on `package_versions`, set by the writer that trashes a version | Every version knows its deletion | Precise for every format | A migration and every format's writer changed for one format's case |
| (d) A hidden placeholder item per empty commit | Q-HF-92's option (b) | The trash takes it | Refused there: a file no listing names |

**Choice:** (a). What is kept: the version row, the commit row, its empty listing and every branch and tag on it, while a trashed file of
its history lies in the trash can, because only then can a restore bring the model back. A model that never held a file, and any model
while the trash can is off, leaves no file to restore by: its empty commits are deleted for good.

| When | The model's commits that hold no file |
|---|---|
| the removal of the model's last file (`delete_repo`, the screen, a backup's replay, Q-HF-128), a file of their history goes to the trash can | trashed with their names |
| that removal with the trash can off, or `delete_repo` of a model that never held a file | deleted |
| a removal that leaves a commit with a file | live |
| a restore of a file of their history | back with their names |
| the purge of the last trashed file of their history | deleted |

**Applied in the spec:** R-HF-036; `removeEmptyCommits`, `restoreEmptyCommits` of [repos.go](../../../internal/formats/huggingface/repos.go),
`purgeEmptyCommits` of [local.go](../../../internal/formats/huggingface/local.go).

### Q-HF-127 · A commit's body is read as it arrives, and each regular file is spooled once

Status: **Decided by the development agent on 2026-12-15** (package LO-3,
[ADR-629](../../decisions.md#adr-629--a-format-reads-a-body-it-parses-as-it-arrives-held-to-the-upload-limit)) — selected from the options
below; it stands until the owner objects.

The commit spooled its NDJSON body whole for the upload limit's 413, then spooled each regular file again from it: a file stood in the
replica's spool about 2.3 times (its base64 line and its decoded copy) against the budget and the caller's share of it (R-STOR-004).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read the body line by line through `Ingestor.Bound`, which counts its bytes against the upload limit; spool each regular file once (chosen) | The limit as before, checked as the bytes arrive | Each file staged once, nothing of the body | The contract grows by one method (ADR-629) |
| (b) Spool the body whole, then read it | As built by FC-12 | No contract change | A file staged 2.3 times |
| (c) Read the body unbounded, each file's spool bounded alone | — | No contract change | 100,000 lines of 16 MiB pass; no 413 for the body |

**Choice:** (a). The answer stays: a body past the repository's `storage.maxUploadSize` and `storage.upload.max_size` answers 413 in the
Hub's error shape, before a byte is read when its `Content-Length` says so; `huggingface_hub` raises it with the message. **Applied in the
spec:** R-HF-025, R-HF-038.

### Q-HF-128 · The removal of a model's last file takes its commits that hold no file

Status: **Decided by the development agent on 2026-12-15** (package LO-126) — selected from the options below; it stands until the owner
objects.

`delete_repo` took a model's commits that hold no file beside the removal of its files (Q-HF-126). The screen removes a model by deleting
its folder, and a backup's replay withholds a deletion by its files (storage.md Q-STOR-792): both pass only the storage hook
(`onLocalItemsRemoved`), which took the commits whose files went, so the empty commits stayed live with `main` and the tags on them. A model
whose `main` named one still answered its model info, with no file.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The hook takes the empty commits when the removal takes the model's last file, with Q-HF-126's rule (chosen) | `emptyCommitsFollow`: no live commit holds a file (a lead item, Q-HF-92) after the removal | One place that `delete_repo`, the screen and the replay all pass; Q-HF-126's queries, no migration | A commit's delete that takes the model's last file takes the model too |
| (b) A "delete model" action on the screen that calls `delete_repo`'s path | — | The screen's intent is explicit | A UI change; a folder's delete and the replay still leave the commits |
| (c) Leave it | — | — | The model stays half alive; no file is served, but `main` answers |

**Choice:** (a). The hook already treats a removal that takes every commit holding a file as the model's removal: it lets that removal
take a commit a name points at (Q-HF-80). With (a), the empty commits and their names follow, so `delete_repo`, the screen's delete of the
model's folder and a backup's replay of either end in the same state, and a restore of the files brings all of it back (Q-HF-126).

| The removal | The model's commits that hold no file |
|---|---|
| takes some commits, a commit with a file stays live | live |
| takes the last file, to the trash can | trashed with their names, back with the restore of a file of their history |
| takes the last file, the trash can off | deleted, unless a file of their history still lies in the trash can |
| one batch of several (a delete job, a replay of several entries) | the batch that takes the last file takes them |

A commit's delete (R-STOR-018) of the only commit that still holds a file takes the model with it, even when `main` names an empty commit:
a model without a file is no model a person keeps, and the commit's restore brings the model back whole. A model that never held a file
gives the hook nothing: `delete_repo` alone removes it.

**Applied in the spec:** R-HF-036; `emptyCommitsFollow` of [local.go](../../../internal/formats/huggingface/local.go),
`removeEmptyCommits` of [repos.go](../../../internal/formats/huggingface/repos.go).

### Q-HF-129 · A model's and a commit's URL redirect to the page on the web interface's origin

Status: **Decided by the development agent on 2026-12-15** (package LO-140) — it stands until the owner objects. It corrects
Q-HF-115's address.

Context: the redirect named `<response base URL>/projects/<project>/packages/huggingface/<org>/<name>`: without `/ui/`, which the router
answers `404`, and on a further endpoint the host of an endpoint that serves no web interface.

| Option | For | Against |
|---|---|---|
| (a) `LinkBuilder.Page("projects/<project>/packages/huggingface/<org>/<name>[@<commit>]")` (chosen) | The page opens, on the one origin of [endpoints.md](../endpoints.md) Q-EP-111; a Bastion's forward names the Bastion's own page | — |
| (b) Answer the model's URL with `404` | Nothing to build | The URL `hf upload` prints leads nowhere |

**Choice:** (a). **Applied in the spec:** R-HF-021, R-HF-037. Code: `pageRoute` of
[routes_l3.go](../../../internal/formats/huggingface/routes_l3.go).

### Q-HF-132 · A file's GET carries the Xet signals of its HEAD

Status: **Decided by the development agent on 2026-12-15** (package LO-50) — selected from the options below; it stands until the owner
objects.

Context: R-HF-033, [bastion.md](../bastion.md) R-BAS-054, [H-3649](../../security/bastion.md#h-3649--a-xet-read-file-above-the-bastions-largest-object-is-read-from-the-main-installation-for-every-xorb). Only the `HEAD` of `resolve` carried `X-Xet-Hash` and the token's
`Link`. A Bastion keeps a file from the `200` of a `GET` and answers every later `HEAD` of it from what it kept, so a file above the threshold
that a plain download had brought into its cache answered `huggingface_hub`'s `HEAD` without a signal, and the client refused the plain
download above 50,000,000,000 bytes.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `GET`'s `200` carries both signals by the `HEAD`'s rule, and the format's Bastion facts replay `Link` (chosen) | The `200` carries what the `HEAD` says of the file from its listing entry: `X-Linked-Etag`, `X-Linked-Size` and the signals above the threshold. A remote's `GET` reads the listing only from what the remote stores (the cache view), which its `HEAD` stored; it never asks the upstream for it | Every reader of the answer, a Bastion's cache included, holds what the `HEAD` says; no format name in the Bastion; `Link` is the format's only use of the header | A remote's `GET` without a stored listing (no `HEAD` before it) carries neither the linked headers nor the signals |
| (b) The Bastion forwards every `HEAD` of a Hugging Face file | — | Nothing changes at the main installation | One request to the main installation per `HEAD`, which the cache exists to save |
| (c) The Bastion writes the signals itself | — | No request | The threshold, the listing's LFS rule and the token route of the format written again in the Bastion |

**Choice:** (a). *Amended on 2026-12-15 (LO-50 rework):* the `200` carries `X-Linked-Etag` and `X-Linked-Size` too, so a kept entry answers the
`HEAD` with the identity and size `huggingface_hub` keys its cache by, as the main installation's `HEAD` does; the format's replay headers
already named both. A remote's `GET` reads the listing from the cache view alone, so a cached file is still served without a request to the
upstream (R-REPO-029, conformance check 24). **Applied in the spec:** R-HF-033; H-3649 (its last row closed); [bastion.md](../bastion.md) Q-BAS-575;
`commitWriter` and `writeEntryHeaders` of [handlers.go](../../../internal/formats/huggingface/handlers.go), `remoteEntryHeaders` of
[xet_read.go](../../../internal/formats/huggingface/xet_read.go), the replay headers of [format.go](../../../internal/formats/huggingface/format.go).

### Q-HF-134 · A remote that passes files through serves them over HTTP only

Status: **Decided by the development agent on 2026-12-16** (package LO-10) — selected from the options below; it stands until the owner
objects.

Context: [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595. Every route of a remote that answers a file asks
the remote engine for it, so the format can pass files through. A Xet read (R-HF-034) synthesizes its xorbs from the stored file, and a
remote's file not stored yet starts its background download at the reconstruction (Q-HF-99); a remote that passes files through stores
nothing and starts no download (Q-REPO-596), so its links would answer 503 until hf_xet gave up.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Declare pass-through; such a remote names no Xet signal, and a reconstruction or a link of a file it does not store answers `422 not_applicable` (chosen) | `writeXetSignals` leaves a remote with `cache.storeArtifacts: false` out; `errXetPassThrough` | Every file is served over HTTP, as the Hub's own HTTP download serves it; no client waits for a download that never starts | `huggingface_hub` refuses a plain download above 50,000,000,000 bytes, so such a file cannot be fetched with it (R-HF-033) |
| (b) Declare it and keep the signals | Nothing else changes | — | A file above the threshold answers 503 to hf_xet for 6 minutes, below 50 GB too when the threshold is lowered, although HTTP would serve it |
| (c) Do not declare it | The save refuses pass-through on a Hugging Face remote | Every file reads by Xet | A remote next to another cache stores every model again, for the sake of files above 50 GB alone |

**Choice:** (a). **Applied in the spec:** R-HF-033, R-HF-034, the table of facts; `passesThrough` and `errXetPassThrough` of
[xet_read.go](../../../internal/formats/huggingface/xet_read.go).

### Q-HF-135 · The screen hashes a file in slices with a SHA-256 of its own

Status: **Decided by the development agent on 2026-12-16** (package LO-16) — selected from the options below; it stands until the owner
objects.

Context: R-HF-037, Q-HF-113. WebCrypto's `digest` takes the whole input at once, so the screen read a file by LFS whole into memory and left
one above 1 GB to `hf upload`; a model's weights are usually larger (the owner, 2026-12-13: "Alle angefangenen Formate sollen vollständig
umgesetzt werden"). The deploy dialog of R-UI-012 hashed up to 256 MiB for the same reason.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) An incremental SHA-256 in TypeScript over slices of 64 MiB, on the page, yielding to the browser every 4 MiB (chosen) | [sha256-stream.ts](../../../web/src/app/shared/sha256-stream.ts), used by both uploads | No dependency, no build change; one slice in memory; the progress and **Cancel** stay live | Slower than native: 250 MB/s measured in Node 26 on the development machine, so about 40 s for 10 GB (derived) |
| (b) The same in a Web Worker | — | The page's thread stays free | The web build has no worker set up, and the UI's `require-trusted-types-for 'script'` asks a policy for a worker's address; the yields already keep the page responsive |
| (c) A WebAssembly hash from a dependency | — | Faster | A new dependency, and the UI's `script-src` (`internal/webui/csp.go`) refuses to compile WebAssembly |
| (d) Keep the bounds | — | Nothing to build | Most model files only by `hf upload` |

**Choice:** (a). The progress counts a file by LFS twice, once hashed and once sent, and its label says both; a line under it names the file
being hashed ("Computing the checksum of …"); **Cancel** stops the hash between two steps. **Applied
in the spec:** R-HF-037; [api-and-ui.md](../api-and-ui.md) R-UI-012 and Q-UI-16 (every file of the deploy dialog is hashed).

### Q-HF-136 · The summary's default is the English "Upload files", whatever the reader's language

Status: **Decided by the development agent on 2026-12-16** (package LO-16) — selected from the options below; it stands until the owner
objects.

Context: R-HF-037. **Upload files** prefills the summary with `Upload files`, and the German screen showed it in English beside German
labels. The summary is no word of the screen: it is the commit's message, which every reader of the model's history reads, through the
screen and through `huggingface_hub`, whose own default is English too (`Upload folder using huggingface_hub` [V-code] `hf_api.py`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Upload files` in every language, with a hint that names it the commit's message in the model's history (chosen) | `DEFAULT_SUMMARY` of `huggingface-api.ts`; the hint `hf.upload.summary-hint` in English and German | The history reads in one language whoever wrote to it, as the clients' defaults do; the hint says why the value is English; the field stays editable | A German reader sees one English value in a German form |
| (b) The default in the reader's language | `Dateien hochladen` on the German screen | The form reads in one language | One model's history mixes languages by who uploaded; a commit message is data that others read |
| (c) An empty field | The server writes no default | Nothing to translate | A required value without its default, against "a default is a value in the field" (CLAUDE.md) |

**Choice:** (a). **Applied in the spec:** R-HF-037.

### Q-HF-137 · A dataset is a second repository type of the format `huggingface`, on this page and at the same endpoint

Status: **Decided by the development agent on 2026-12-19** (the plan of datasets) — selected from the options below; it stands until the
owner objects.

Context: the Hub serves models and datasets under one host; `huggingface_hub` and `datasets` read one `HF_ENDPOINT` per process [V-doc];
a dataset's protocol is the model's with the type's prefix in each path [V-doc, V-run]. A second protocol of one format has a precedent
in NuGet v2 ([formats/nuget.md](nuget.md) R-NUGET-040).

| Option | For | Against |
|---|---|---|
| (a) A second repository type of `huggingface`: one endpoint, one page with a section, twins of the routes (chosen) | A script that loads a model and a dataset names one `HF_ENDPOINT`; one setup, one token, one preset, one remote with one Hub account and one share of the Hub's limit; the remote engine's use, the listing, the verification, Xet, the local tables and the screens serve both | The page grows by twelve requirements; the format's code carries a kind beside an ID |
| (b) A format of its own, `huggingface-datasets` at `/api/huggingface-datasets/…` | A page and a code package of its own | With one `HF_ENDPOINT` per process a script that loads a model and a dataset reads one of them past Quader, or not at all; two remotes of one Hub, with two accounts and two shares of its limit; every mechanism of the format twice |
| (c) Datasets in the format, specified on a page of their own | A shorter page | One format's requirements on two pages, whose decisions and gaps would cite each other across |

**Choice:** (a). **Applied in the spec:** R-HF-040 to R-HF-051.

### Q-HF-138 · One repository serves models and datasets, with no setting

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Every repository serves both kinds; a pattern of a delivery rule or a permission on `datasets/**` restricts one (chosen) | The plain path needs nothing; the one endpoint of a process reaches both; the patterns exist | A team that wants models only writes a pattern |
| (b) A setting of the kinds a repository serves, both by default | A switch a person sees | A setting nobody asked for (`CLAUDE.md`, "Product"), whose other values only answer 404 |
| (c) A repository holds one kind, chosen when it is created | Tidy lists | Two repositories and two endpoints for one script, which (a) of Q-HF-137 avoids |

**Choice:** (a). **Applied in the spec:** R-HF-040.

### Q-HF-139 · A dataset's package name is `datasets/{org}/{name}`

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `datasets/{org}/{name}`, the path the Hub writes (chosen) | Unique beside a model of the same ID; read as on the Hub's page and in `hf://datasets/…`; a pattern tells the kinds apart; R-HF-002 already refuses `datasets` as a model's first segment [V] | A longer name in a list |
| (b) The bare ID, with a column of its kind | The name a client passes | A model and a dataset of one ID meet in the package's unique name, its claim and every pattern |
| (c) The ID with a suffix (`acme/x@dataset`) | Short | A spelling no client and no page of the Hub uses |

**Choice:** (a). **Applied in the spec:** R-HF-040, R-HF-041, R-HF-049.

### Q-HF-140 · A dataset's routes are twins of the model's, with names of their own

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A twin of every route that names a model, at `api/datasets/…` and `datasets/…`, named `huggingface.dataset.*` (chosen) | Metrics, logs and the Bastion tell the kinds apart; each probe and each write is declared once per kind; the kit checks each | Twice the rows in the route table |
| (b) One route for both, the type a parameter (`api/{type}s/…`) | Half the rows | The parameter also matches `spaces` and `kernels`, which each handler must refuse; one route name for two kinds |

**Choice:** (a). **Applied in the spec:** R-HF-042.

### Q-HF-141 · A probe of a dataset's info downloads its card alone

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

Context: a dataset runs from kilobytes to terabytes; `hf download` and `load_dataset` send a `HEAD` before each data file's `GET` [V-run].

| Option | For | Against |
|---|---|---|
| (a) An info probe downloads the card; a file's `HEAD` the file and the card (chosen) | The files a client reads are downloaded ahead by its own `HEAD`s; nothing to set | A dataset read only through its info (`hf datasets info`) is held without its data |
| (b) `downloadFiles` for datasets too | One rule for both kinds | Its value in the field (`*.json, …`) matches a dataset's JSON shards: a probe of a large dataset would fetch it whole |
| (c) A second list of patterns for datasets | An expert chooses | A setting nobody asked for |

**Choice:** (a). **Applied in the spec:** R-HF-044.

### Q-HF-142 · A remote serves `refs/convert/parquet` as a revision; Quader converts nothing

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A remote passes the convert refs through as branches; a local answers `converts: []`; a convert's commit is named by its convert ("parquet conversion") (chosen) | `load_dataset(revision="refs/convert/parquet")` and `hf download --revision refs/convert/parquet` read what the Hub converted; nothing to build | A local dataset of CSV or JSON files has no Parquet twin |
| (b) Quader converts a local dataset's files to Parquet in a job | A local dataset behaves as the Hub's | A converter of every format `datasets` reads, the Hub's rules of configurations and splits, and commits Quader writes by itself |
| (c) Convert refs refused | — | The Parquet conversion is how a dataset once built by a script is read, since `datasets` runs no script [V-doc] |

**Choice:** (a). **Applied in the spec:** R-HF-043, R-HF-045, R-HF-049.

### Q-HF-143 · The dataset viewer's API is not offered

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

Context: `datasets` asks `info` at `datasets-server.` and the host of `HF_ENDPOINT`, `huggingface_hub` asks `parquet` at the Hub's own
viewer [V-doc]; neither request reaches Quader's endpoint, and `datasets` goes on without an answer [V-run].

| Option | For | Against |
|---|---|---|
| (a) Not offered; `datasets` falls back to the repository's files (chosen) | The fallback is the library's own and was seen to work; nothing for Quader to compute | Both requests and their token leave towards hosts Quader does not run (H-4300, H-4301) |
| (b) Quader answers `info` and `parquet` on a host `datasets-server.<host>` it binds | The token stays with Quader | A host binding and a certificate per endpoint; answers that need every Parquet file's schema and row count read by Quader; `hf datasets parquet` still asks the Hub |

**Choice:** (a). **Applied in the spec:** R-HF-042, [Deferred](#deferred).

### Q-HF-144 · A dataset card shows its licence, its tasks and its rows

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The licence, `task_categories` and `size_categories` (chosen) | What the Hub shows first of a dataset and what decides its use; three facts, as a model's | — |
| (b) Also `language`, `pretty_name` and the configurations | More at a glance | The plain view grows (R-UI-067) |
| (c) The licence alone | The least | The tasks and the size tell a person what the dataset is |

**Choice:** (a). **Applied in the spec:** R-HF-047.

### Q-HF-145 · The screens read a package's kind from its name

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A name that begins with `datasets/` is a dataset, read by one helper of the web (chosen) | Exact, since no model's name begins so (R-HF-002); no field of the API | A rule the web and the format share by their grammar |
| (b) A member `kind` in the package's and the version's answers | Explicit | A field of the API for one format's two kinds, in every list and search answer |

**Choice:** (a). **Applied in the spec:** R-HF-049.

### Q-HF-146 · The setup offers the client `datasets`

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A client `datasets` beside `hf` and llama.cpp, with `load_dataset` and `push_to_hub` (chosen) | The library most people load a dataset with is on the plain path; its snippet carries a dataset's example | A third client in the setup |
| (b) Only the guide names `load_dataset` | One client fewer | The commonest way to read a dataset is behind the guide |

**Choice:** (a). **Applied in the spec:** R-HF-050.

### Q-HF-147 · The catalogue looks datasets up and searches models and datasets together

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The lookup reads a dataset's page, its download command, `load_dataset` and `hf://datasets/…`; the search asks both of the Hub's searches for each page, models first (chosen) | A person who searches `imdb` finds the dataset without knowing the kinds; one search field | Two requests upstream for each page of a search, within the Hub's 500 per five minutes (H-2930) |
| (b) A kind switch beside the search | One request per page | A field on the plain path |
| (c) Datasets by lookup only | — | A dataset found only by its exact ID |

**Choice:** (a). **Applied in the spec:** R-HF-048.

### Q-HF-148 · The local tables name the package: the column `model` becomes `package`, of 202 bytes

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

Context: the column already repeats the version's package name (the comment of migration 00268 [V]); pre-alpha, a rename needs no data
migration (`CLAUDE.md`).

| Option | For | Against |
|---|---|---|
| (a) Rename `model` to `package` in `huggingface_commits` and `huggingface_refs` and widen it to 202 bytes (chosen) | The column holds what it says, the package name of either kind | A migration and the port's queries change |
| (b) A column `kind` beside the model ID | The ID as the client writes it | Every unique key, lookup and claim gains a column; the rows no longer hold the package name |
| (c) Keep `model`, widen it | The least change | A column `model` that holds datasets |

**Choice:** (a). **Applied in the spec:** R-HF-045.

### Q-HF-149 · The e2e set reads datasets with `hf` and `HfFileSystem`, and `datasets` is replayed at the integration tier

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

Context: what only a client shows is how it reads Quader's answers; the `hf` image has `huggingface_hub` with `HfFileSystem` and fsspec
([constraints-hf.txt](../../../test/e2e/huggingfaceclients/constraints-hf.txt) [V]); transformers' requests are replayed in
`huggingfaceremote` without a framework image ([test-cost.md](../../developer/test-cost.md) section 28).

| Option | For | Against |
|---|---|---|
| (a) `hf download` and `hf upload --repo-type dataset` and an `HfFileSystem` range in the image as it is; `load_dataset`'s requests, recorded on 2026-12-19, replayed in `huggingfaceremote` (chosen) | The image stays as it is; one client case of about 10 s; the precedent of transformers | A release of `datasets` that asks for something new is seen only when its requests are recorded again |
| (b) `datasets` in the `hf` image | The library itself in the leg | About 80 MB of wheels and 327 MB more of the image [V-run] for every run of the leg and of the nightly's set, for requests the integration tier answers already |
| (c) An image of its own for `datasets` | The `hf` image unchanged | A third image in the leg, at (b)'s cost |

**Choice:** (a). **Applied in the spec:** R-HF-051.

### Q-HF-150 · The upload dialog asks for a model or a dataset, with Model chosen

Status: **Decided by the development agent on 2026-12-19** — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A choice of **Model** and **Dataset** before the ID, **Model** chosen (chosen) | The kind in words, its default a value in the field | One more control |
| (b) An ID typed with `datasets/` | No control | Nobody guesses it |
| (c) A dialog for each kind | — | Two buttons for one act |

**Choice:** (a). **Applied in the spec:** R-HF-049.

### Q-HF-182 · A client's path reads as the document the request is decided on

Status: **Decided by the development agent** on 2026-12-19 (package STORED-PATH-2) — it stands until the owner objects. Code: `StoredPath`
of [stored.go](../../../internal/formats/huggingface/stored.go). Tests: the format's kit, check 3 (`storedPlans`,
[repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-690); `TestR_REPO_019_EachFormatsExampleIsExplainedAsItsRequestIsDecided`;
`TestR_HF_041_ADatasetsNamesPathsAndUpstreamURLs` (unit); `TestR_HF_035_AVirtualRepositoryReadsAndWritesThroughItsMembers` (integration).

Context: the explanation read `gpt2/resolve/main/config.json` as it was sent, a path no member stores (a file is stored below its
commit, `models/gpt2/<commit>/config.json`), so both the local member that served it and the remote whose cache held it read as a miss
(measured in `huggingfacevirtual`). `api/models/gpt2/revision/refs%2Fpr%2F1` lost its escaped `/` and read as no package. The mapping
existed only in the kit's fixture.

| Client's path (a model's; a dataset's twin alike) | Stored path the explanation reads |
|---|---|
| `api/models/{id}`, `…/refs`, `…/revision/{rev}` | the info, the refs, the revision's info, with the revision escaped as it is stored |
| `{id}/resolve/{commit}/{file}`, `api/models/{id}/tree/{commit}[/{path}]` | the commit's file, the commit's listing |
| a file or a tree named by a branch or a tag | the revision's info: only it names the commit, and the member is chosen by it (R-HF-035) |
| `api/whoami-v2`, a page, a Xet read, a write | none: `400 not_applicable` |

**Choice:** the format states the mapping as `formats.StoredPather`, and the fixture's `Canonical` goes. A path named by a branch could
also be refused, but a branch is what a client names most often. **Applied in the spec:** R-HF-035.

### Q-HF-183 · A commit's name on the reader's today says "today" in lower case

Status: **Decided by the development agent on 2026-12-19** (package TODAY-WORDS) — selected from the options below; it stands until the
owner objects. Code: `commitParts` of [commit-name.ts](../../../web/src/app/views/packages/commit-name.ts); the crawler's `CommitOf` of
[texts.go](../../../internal/bastion/gui/page/texts.go). Tests: `commit-name.spec.ts` (English and German, today and another day),
`TestR_UI_272_TheCrawlerTextsMatchTheApplicationsGermanWords`, `TestR_UI_283_AModelsCommitIsNamedInTheCrawlerText`.

Context: a commit named by its date read "Commit vom Heute 20:14 Uhr" and "Upload files, Today 20:14" on the day it was made: the
stamp's capital inside the name, and German's "vom" before a word that takes no article.

| Option | For | Against |
|---|---|---|
| **(a) "Commit from" and the stamp, today's word in lower case after the words; German "Commit vom" before a date, "Commit von" before "heute", two units chosen by `isToday` (chosen)** | The commit tag's words (api-and-ui.md Q-UI-2418) for the same kind of name; the stamp stays the formatter's | Two German units |
| (b) Keep "Commit of" in English | No English change | "Commit of today 10:00" does not read |

| The commit | English | German |
|---|---|---|
| fetched by its hash, read the same day | Commit from today 10:15 | Commit von heute 10:15 Uhr |
| the same, another day | Commit from 03.12.2026 10:15 | Commit vom 03.12.2026 10:15 |
| a local commit's summary | Upload files, today 10:15 | Upload files, heute 10:15 Uhr |
| stored, no date of its own | Commit stored today 10:15 | Commit gespeichert heute 10:15 Uhr |

**Choice:** (a). The Bastion's pages for crawlers write "Commit from 2026-11-29 17:45 UTC" and never today's word: the server knows no
reader's day (api-and-ui.md Q-UI-2419). **Applied in the spec:** R-HF-014.

### Q-HF-184 · A name that comes in a body keeps the rules of a name in a URL; an upstream's listing does not have to

Status: **Decided by the development agent on 2026-12-23** (package SRF-HF-1, SR-047 and SR-204 of the security review) — selected from
the options below; it stands until the owner objects. Code: `validRefName` of [refs_write.go](../../../internal/formats/huggingface/refs_write.go),
`ValidFilePath` and `ValidListedPath` of [names.go](../../../internal/formats/huggingface/names.go), `formats.CheckPath`. Tests:
`TestR_HF_002_NamesAndRevisions`, `TestR_HF_026_ATagsNameAndMessageAreHeldToTheirRules`.

Context: a tag's name and a commit's file paths come in a body, which `repository.CleanPath` never sees. A tag `a/../b` or a file with a
right-to-left override was stored, listed, and then refused by every route that names it in its URL, the delete included. What a commit
or a tag stores in a local repository is now held to that rule. The options are for a remote's listing, which passed the same check:

| Option | For | Against |
|---|---|---|
| (a) Local writes only; a listing keeps R-HF-016's rule (chosen) | One odd file name of an upstream takes no whole model away; the file itself is neither served nor stored, since a request's path and a background fill keep the rule | Such a name can stand in a listing; the screen shows it, and a branch's or tag's name, without its bidirectional controls (R-HF-014) |
| (b) Refuse the listing | One rule | A model becomes unreadable for one name with a left-to-right mark, which real file names hold |
| (c) Leave the entry out | A readable model | A client is told a model is complete that is not |

**Choice:** (a), the line `fillPath` of [mirror_host.go](../../../internal/formathost/mirror_host.go) takes: it refuses the one file and
the pass goes on. A format package reaches the rule through `formats.CheckPath`, an addition to the frozen format contract:
`ContractVersion` stays 35. **Applied in the spec:** R-HF-002, R-HF-016, R-HF-025, R-HF-026, R-HF-038.

### Q-HF-185 · A new name past 10,000 branches and tags is refused, and so is a restore

Status: **Decided by the development agent on 2026-12-23** (package SRF-HF-1, SR-047 of the security review) — selected from the options
below; it stands until the owner objects. Code: `checkNames` of [refs_write.go](../../../internal/formats/huggingface/refs_write.go),
`giveNamesBack` of [repos.go](../../../internal/formats/huggingface/repos.go), `HuggingFaceCountLocalRefs` and
`HuggingFaceLocalPackageNames` of [huggingface_local.sql](../../../internal/meta/postgres/queries/huggingface_local.sql). Tests:
`TestR_HF_026_AModelTakesNoNamePastItsBound`, `TestR_HF_026_AModelsNamesAreCountedWhileTheirCommitIsLive`.

Context: the refs route and the read of a cleanup run stop at `rows.MaxLocalRefs` (10,000), and no write counted. Past it the refs
answered 413 to every client, and the cleanup run failed for the whole page of models, so one writer stopped the cleanup of others.

| Option | For | Against |
|---|---|---|
| (a) The write is refused at the bound the readers have, 422 with the bound in the sentence; a restore from the trash past it is refused whole (chosen) | The answer comes to who causes it; no reader meets more than it reads | One count per new name, under the package row's lock |
| (b) A restore drops the names past the bound | The files come back at once | Names vanish unseen |
| (c) Readers in pages, no bound | No limit | The Hub's refs answer has no pages, and one model's names fill a cleanup run's memory |

**Choice:** (a). Names count while their commit is live, for the write and for the cleanup run alike: the names a deleted model left in the
trash do not add to those of the model created again under its ID. The refusal has a code of its own, `huggingface_too_many_refs`, which
the trash can's answer shows. **Applied in the spec:** R-HF-026, R-HF-036, R-HF-038.

### Q-HF-186 · A tag's message has at most 4 KiB, and the three texts hold no control characters

Status: **Decided by the development agent on 2026-12-23** (package SRF-HF-1, SR-047 and SR-321 of the security review) — selected from
the options below; it stands until the owner objects. Code: `maxTagMessage` and `plainText` of
[refs_write.go](../../../internal/formats/huggingface/refs_write.go), `Header` of [commit.go](../../../internal/formats/huggingface/commit.go).
Tests: `TestR_HF_026_ATagsNameAndMessageAreHeldToTheirRules`, `TestR_HF_025_CommitReaderHoldsTheBodyToItsForm`.

Context: a message of up to 64 KiB for each of a model's 10,000 names is 640 MiB of rows that no quota counts, read by every refs request
and written into one commit's attributes by the trash. Quader stores the message and answers it nowhere.

| Option | For | Against |
|---|---|---|
| (a) 4 KiB per message (chosen) | With Q-HF-185 at most about 40 MiB a model; no new counter | A longer annotation is refused |
| (b) A sum per model | Exact | One more query and one more bound to explain, for a text nobody reads |
| (c) Count it against the quota | Uniform | The quota counts files, not rows |

**Choice:** (a), and the refs read no longer loads the messages. A commit's summary and description and a tag's message are the caller's own
input, so a control character other than tab, line feed and carriage return is refused with 400 where their length is checked, not
replaced: U+0000 failed the statement in the database after the files were taken. **Applied in the spec:** R-HF-025, R-HF-038.

### Q-HF-187 · A batch gets the addresses of 100,000 parts and is written object by object

Status: **Decided by the development agent on 2026-12-23** (package SRF-LFS-1) — selected from the options below; it stands until the
owner objects. Code: `batch.plan`, `batch.write` and `maxBatchParts` of [lfs.go](../../../internal/formats/huggingface/lfs.go). Test:
`TestR_HF_027_ABatchIsBoundedInItsPartsAndWrittenByObject`.

Context: each part of an object is one signed address, a session has up to 10,000 parts, and nothing summed a batch's objects: a request
of about 100 KB from anyone who may `deploy` one model made up to 9.6 million addresses at the default limits, all in memory before the
first byte.

| Option | For | Against |
|---|---|---|
| **(a) Each object signed and written in its turn, at most 100,000 parts a batch (chosen)** | 256 files of 5 GB, a real batch of `huggingface_hub`, are about 76,500 parts of 16 MiB and pass; the memory is one object's | More than about 1.5 TiB in one batch needs a larger part size |
| (b) At most 20,000 parts | A smaller answer | Refuses the uploads the protocol is for |
| (c) Written in turn, no sum | Refuses nothing | One small request still costs 9.6 million signatures |
| (d) A part size that grows with the object | At most 1,000 parts an object | Moves the session's part positions and the wait of an early part (Q-HF-71), for a case nobody has shown |

**Choice:** (a), a constant: `storage.uploads.part_size` is the setting that raises what a batch may carry. Only uploads by LFS ask a
batch; `huggingface_hub` with `hf_xet` does not. The clients end the whole commit at the first refused object and show its `message`
alone, so the message begins with that.

Measured once with the production signer (Apple M1 Ultra, shared, load average about 30; objects of 150 GiB, 9,600 parts each; addresses of
about 300 bytes):

| Batch | Before: time, answer, heap | After: time, answer, heap |
|---|---|---|
| 10 objects | 0.33 s, 27 MiB, 117 MiB | 0.43 s, 27 MiB, 12 MiB, of which 11.4 MiB are charged |
| 100 objects | 2.7 s, 274 MiB, 1,105 MiB | 0.38 s, 27 MiB, 9 MiB; 90 objects refused |

**Applied in the spec:** R-HF-027, R-HF-038.

### Q-HF-188 · An info's Xet members are left out of its text at each read

Status: **Decided by the development agent on 2026-12-24** (package SRF-HFDOC-1, SR-012 of the security review) — selected from the
options below; it stands until the owner objects. Code: `withoutXet` of
[withoutxet.go](../../../internal/formats/huggingface/withoutxet.go).
Tests: `TestR_HF_008_AnInfoKeepsItsTextWithoutXetHash`, `TestR_HF_008_AnInfoOfAMillionBytesOfNothingCostsOneCopy`.

Context: every read of a model's info built the stored document as values to delete the `xetHash` members, then encoded it again. Measured
on 2026-12-24: an info of 1 MB of empty lists cost 56 MB per request, repeatable by every reader without the upstream.

| Option | For | Against |
|---|---|---|
| (a) At the read, one pass that copies the upstream's text without the members (chosen) | R-HF-008 is a rule about what leaves Quader, so it holds for whatever is stored and by whatever road it came (fill, mirror, restore); the stored document stays what the upstream sent | One pass per read |
| (b) Once, when the answer arrives | No work at a read | A second stored form and a rewriter of the arriving answer, for an info of at most 16 MiB; the rule then holds for one road only |
| (c) Both | — | Two places for one rule |

**Choice:** (a). A name counts by what it reads, so one written with escapes is left out as well. The copy is charged to the replica's
memory guard; an info without such a member is answered from the stored bytes. The answer keeps the upstream's order and spelling where it
had sorted keys before, so its `ETag` changes once. **Applied in the spec:** R-HF-003, R-HF-008.

### Q-HF-189 · An upstream's document is counted before it is decoded, an info up to 1,000,000 values

Status: **Decided by the development agent on 2026-12-24** (package SRF-HFDOC-1, SR-012 of the security review) — selected from the
options below; it stands until the owner objects. Code: [upstream_doc.go](../../../internal/formats/huggingface/upstream_doc.go),
`convertPage` and `walkPage` of [listing.go](../../../internal/formats/huggingface/listing.go). Tests:
`TestR_HF_016_AnInfoOfTooManyValuesIsRefused`, `TestR_HF_016_AnEntryPastAListsBoundIsNotDecoded`,
`TestR_HF_016_APageEndsAtItsFirstBadEntry`, `TestR_ARCH_005_WhatIsReadOfAnUpstreamsDocumentIsCharged`.

Context: an info had a bound in bytes alone, and the refs and a page were decoded whole before their entries were counted: 1 MB of empty
objects sent as a page cost 221 MB before its first entry was refused, and such a page is fetched again for every request. The info of
`HuggingFaceFW/fineweb`, 28,147 files, is 1.56 MB with 57,022 values, two a file (measured on 2026-12-24).

| Option | For | Against |
|---|---|---|
| (a) 1,000,000 values of an info; name 10,001 of the refs and entry 100,001 of a page refused before they are decoded (chosen) | A file of an info has at most 8 values, so a model of the 100,000 files a listing may have fits (800,000); the bounds of refs and listing stay | One more bound |
| (b) The general bound of 2,000,000 values ([R-ARCH-028](../architecture.md)) | No number of its own | Twice what a model that can be listed needs |
| (c) An info read as a stream, without a count | No refusal | Its readers want a few members, and the count is what bounds a value of many parts |

**Choice:** (a), fixed numbers without a setting. The refusal is a 502 with the bound's key, `upstream_document_values` or
`upstream_list_entries` ([remote-curation.md](../remote-curation.md) R-CUR-034), so a failed download names Quader's bound and is not tried again. The search and
the lookup of the tab **Upstream** read their lists the same way, and of the tags no more than a screen shows. What a reader keeps is
charged (Q-ARCH-1566), the page while it arrives and the answer of `tree` and `paths-info` included (some 45 MB for 100,000 files, whose
answer is 22.5 MB); a merged listing is charged until it is in the replica's cache, whose budget
counts it then. The commit of a first file (R-HF-014) reads nothing: the inspection
read the ref and the date before it, charged as well.
**Applied in the spec:** R-HF-004, R-HF-005, R-HF-016.

### Q-HF-730 · A reconstruction names at most 16,384 xorbs

Status: **Decided by the development agent on 2026-12-25** (package SRL-HFBOUNDS-1, SR-101 of the security review) — selected from the
options below; it stands until the owner objects. Code: `reconstructedXorbs` and `xetReconstruction` of
[xet_read.go](../../../internal/formats/huggingface/xet_read.go). Test: `TestR_HF_034_AReconstructionNamesABoundedNumberOfXorbs`.

Context: the answer has one term and one signed link per xorb of the size a listing declares, up to 2^53 - 1 bytes. The remote's artifact
limit alone bounded it, and that limit may be null or raised far.

| Option | For | Against |
|---|---|---|
| (a) The answer has a bound of its own, 16,384 xorbs, 413 beyond (chosen) | It holds for every class and whatever the settings say; no file of the Hub comes near 1 TB, and hf_xet asks by range | One more constant |
| (b) A null limit reads as the system's | The setting means the same at the `HEAD` and at the download | The answer is unbounded again once the limit is raised, which is wanted behaviour |

**Choice:** (a), about 1.07 TB of a file and 13 MB of answer. A range within the bound is served for a file of any size. The refusal is not
416, which a client may read as the end of the file, and not `upstream_item_too_large`, since the bound is Quader's. What refuses the
answer (the bound, a remote that passes files through) is asked first, and 2 KiB per xorb are charged to the replica's memory guard before
the first term. **Applied in the spec:** R-HF-034, R-HF-038.

### Q-HF-731 · The folder deletions of a commit walk at most 100,000,000 files

Status: **Decided by the development agent on 2026-12-25** (package SRL-HFBOUNDS-1, SR-104 of the security review) — selected from the
options below; it stands until the owner objects. Code: `applyOps` and `maxFolderWalk` of
[commit.go](../../../internal/formats/huggingface/commit.go). Test: `TestR_HF_025_TheFoldersACommitDeletesWalkABoundedNumberOfFiles`.

Context: a `deletedFolder` line compares every path of the listing with its prefix. 100,000 lines on a listing of 100,000 files are some
billion comparisons for a body of a few MiB.

| Option | For | Against |
|---|---|---|
| (a) A budget of walked files, 100,000,000 a commit (chosen) | 1,000 folders of a model of 100,000 files, and as many as a commit may name on a model of 1,000: it refuses only what costs the work | A script that deletes thousands of folders of a very large model splits its commit |
| (b) At most 1,000 `deletedFolder` lines | Simpler to say | The same worst case, and it refuses the small models too |
| (c) A tree of folders with counts, no bound | Exact | About 50 lines in place of a map, for a commit no client writes: the Hub's client writes one line per folder its caller names |

**Choice:** (a). The operations also end when the request does. **Applied in the spec:** R-HF-025, R-HF-038.

### Q-HF-151 · A search page asks each kind for half of it

Status: **Decided by the development agent on 2026-12-19** (package HFDS-4) — selected from the options below; it stands until the
owner objects.

Context: a page holds at most the limit the catalogue asks for (`discover.MaxSearchHits`, the kit's check 22), and the Hub's cursor
resumes only after a whole page of its own [V: the `Link` of `api/models` and `api/datasets`].

| Option | For | Against |
|---|---|---|
| (a) While both go on, each kind asks for half the page, the models the larger half; the other asks for the whole page once one has ended (chosen) | The first page shows both kinds, a dataset such as `imdb` among them (Q-HF-147); no hit is lost | A page of one asks the models alone until they end |
| (b) The models fill the page; the datasets follow once the models have ended | One request per page | A dataset is found only after every model that matches |
| (c) Each kind asks for the whole page | Twice the hits per request | A page of twice the limit |
| (d) Each kind asks for the whole page, the page cut to the limit | — | The hits past the cut are lost: the Hub's cursor cannot resume within its page |

**Choice:** (a). **Applied in the spec:** R-HF-048.

### Q-HF-152 · A dataset's commands name it by its Hub ID and the kind `dataset`

Status: **Decided by the development agent on 2026-12-19** (package HFDS-6) — selected from the options below; it stands until the
owner objects. Code: `hubId` and `hubKind` of [model-commit.ts](../../../web/src/app/views/packages/model-commit.ts), the templates of
the kind `dataset` in [setup.go](../../../internal/formats/huggingface/setup.go). Tests: `TestR_HF_050_ADatasetsVersionIsInstalledByItsIDAndItsKind`,
`version-command.spec.ts`, `clients.spec.ts`.

Context: a version's commands (R-API-030) render the format's install templates with the package's name and the version. A dataset's
package is `datasets/acme/tickets`, while `hf` and `datasets` name it `acme/tickets`, `hf` with `--repo-type dataset`, and llama.cpp
reads no dataset.

| Option | For | Against |
|---|---|---|
| (a) The web asks with the Hub ID and the kind `dataset`, which it reads from the name (Q-HF-145); the format's install templates of that kind write `hf download --repo-type dataset` and `load_dataset`, and the web offers `hf` and `datasets` (chosen) | The kind mechanism other formats use (a NuGet tool, an OCI model); the setup page, which asks no kind, offers `datasets` with its example | `datasets`' plain templates stand twice, once without a kind for the setup page |
| (b) An install template that claims the prefix `datasets/`, as an Ansible role's does (R-ANS-056) | No kind | The claim writes the package's display name, which a dataset has none of apart from its stored name |
| (c) Every client gets the templates of a kind it lacks without one | One template set | A NuGet library's command would show a tool's client again: the rule "none where the client has none for it" goes |

**Choice:** (a). **Applied in the spec:** R-HF-050.

### Q-HF-15490 · A name the remote learned its upstream deleted protects no commit

Status: **Decided by the development agent** on 2026-12-28 (GAP-71b); it stands until the owner objects. **Built:** `dropDeleted` of
[cleanup.go](../../../internal/formats/huggingface/cleanup.go), `gone_at` of the statement `HuggingFaceRefDocuments`
([huggingface.sql](../../../internal/meta/postgres/queries/huggingface.sql)). Tests:
`TestR_HF_004_ANameTheUpstreamDeletedKeepsNoCommit` (unit), the case "a deleted tag" of
`TestR_HF_004_ACleanupRuleKeepsTheCommitMainNames` (integration).

Context: a branch or tag a client had resolved stayed answered with its last commit after the upstream deleted it (Q-REPO-494), and
[Q-HF-82](#q-hf-82--a-cleanup-rule-keeps-the-commit-each-name-resolves-to-in-the-remotes-stored-documents) kept that commit from every
cleanup rule for good. A model whose branches the upstream rotates never freed one.

| Option | For | Against |
|---|---|---|
| (a) The newest statement about a name counts: refs confirmed after the name's own model info do not list it, or the upstream answered that the revision exists no longer while another document of the model was confirmed after that (chosen) | Both signs are stored already, no request and no migration; the name is still answered while the files stay | A name nobody asks for again, of a model whose refs nobody reads, keeps its commit until one of the two happens |
| (b) The upstream's `404` alone | One sign | A model that was deleted or closed answers `404` for each name, and a rule would then remove what the repository keeps for exactly that case |
| (c) Drop a name after a time without a confirmation | Also frees a name nobody asks for | A pinned tag nobody read lately loses its files though the upstream still has it |
| (d) Ask the upstream at the run | Always current | A run would fail with its upstream (Q-HF-82, option c) |

**Choice:** (a). Never dropped: `main`, since the model info of the default branch goes by that name whatever the upstream calls it; every
name of a model of which no document was confirmed since the answer. The refs' silence says nothing about a name that begins with `refs/`
(a pull request) or that may be an abbreviated commit, since the refs list neither. A name the upstream creates again protects from the next
read on. The model's page goes on showing the name, since the remote goes on answering it.

Not verified: how huggingface.co answers for each kind of deleted name; the tests use this repository's stub, which answers `404`. An
answer that is neither `404` nor `410` marks nothing, so the commit stays protected, and the answer of another address than the
repository's counts for none ([Q-REPO-206370](../repositories-and-proxy.md#q-repo-206370--a-cached-document-carries-the-address-it-was-asked-at)).
**Applied in the spec:** R-HF-004.

### Q-HF-40760 · A tree longer than one page of a remote is answered in pages

Status: **Decided by the development agent on 2027-01-01** (package SRF-HFTREEPAGES-1) — selected from the options below; it stands until
the owner objects. Code: [tree_pages.go](../../../internal/formats/huggingface/tree_pages.go), `tree` of
[handlers.go](../../../internal/formats/huggingface/handlers.go). Tests: `TestR_HF_005_ATreeLongerThanAPageIsAnsweredInPagesARemoteReads`,
`TestR_HF_005_TheChildrenOfAFolderArePagedByTheAnswersEntries`, `TestR_HF_005_ACursorQuaderDidNotWriteIsRefused` (unit).

Context: a commit's listing holds up to 64 MiB, and a remote, another Quader's included, reads 16 MiB of one page (R-HF-016). llama.cpp
reads the first page alone (Q-HF-8), `huggingface_hub` follows `Link: rel="next"` [V-code 1.13.0].

| Option | For | Against |
|---|---|---|
| (a) One page while the answer fits a page of a remote, pages with `Link` past it (chosen) | A remote reads the tree of every commit another Quader serves, up to its bound of a listing; an answer that fits is one page, which llama.cpp needs | llama.cpp sees the first 16 MiB of a longer one |
| (b) Pages of the Hub's size for every tree | The Hub's own form | llama.cpp misses the files past the first 1,000 |
| (c) A remote reads 64 MiB of one page | One page always | Four times the memory for a page of any upstream |
| (d) Refuse a commit whose tree is longer than a page | No pages | A dataset of 60,000 files could not be uploaded |

**Choice:** (a). The cursor is a count of entries: a commit's listing never changes, so every replica finds the same entry without keeping
anything between two pages. The next page is named by the commit, so a branch that moves between two pages does not mix two listings. Each
page is authorized and decided as the first is.

Not verified: no client was run against a tree of several pages of Quader's; that `huggingface_hub` follows them rests on its source.
**Applied in the spec:** R-HF-005, R-HF-016, Q-HF-8.

### Q-HF-56220 · A list of commits reads their sizes in one statement

Status: **Decided by the development agent** on 2027-01-02 (SRF-HFCOMMITSIZE-1) — selected from the options below; it stands until the
owner objects. **Built.** R-HF-037, R-HF-014.

Context: a list of a local model's or dataset's commits names the size of each. A commit holds the files of its whole tree.

| Option | For | Against |
|---|---|---|
| (a) One statement sums the sizes of the page's commits; the files are read for the commit's own page alone (chosen) | One answer of one number a commit; no column to keep | The database adds up the rows of the page's commits |
| (b) The sum in the commit's row | The database adds up nothing | A migration and a second place for a number the files hold |

**Choice:** (a). The statement reads the rows by the primary key (`version_id`, `path`), so no index is missing. Of the files a list takes the
size alone: the card, the number of files and their names are part of the commit's page.

**Applied in the spec:** R-HF-037. Code: `localSizes` of [screens.go](../../../internal/formats/huggingface/screens.go),
`HuggingFaceLocalCommitSizes` of [huggingface_local.sql](../../../internal/meta/postgres/queries/huggingface_local.sql). Tests:
`TestR_HF_037_AListReadsTheSizeOfEachCommitAndNoFiles` (unit), `checkCommitSizes` of `TestR_HF_020_TheReadRoutesAnswerFromLocalCommits`
(integration).

## What this does not cover

### H-2930 · An anonymous remote shares the Hub's limit of one address

Stage: the upstream (R-HF-009, Q-HF-5). Without a token the Hub limits by address: 500 API requests and 3,000 `resolve` requests per five
minutes (§2.5), for every user of the installation together. Live once L1 is built for a remote without a token. What makes it real: many
cold models at once; a free account's token doubles the API limit.

### H-3517 · A hf_xet that checks hashes on download refuses Quader's synthesized xorbs

Stage: R-HF-034 ([Q-HF-67](#q-hf-67--xet-reads-serve-xorbs-synthesized-from-the-stored-file-without-a-chunk-index)). xet-core 1.8.2 checks
each term's length and no hash [V-code]; Quader's xorb hashes are derived, not Xet's. Live since FC-17. What makes it real: a
release of hf_xet that checks a chunk's, a xorb's or a file's Xet hash on download; downloads above the threshold then fail while HTTP
below it works. The e2e case of R-HF-034 shows it with the new client image; Q-HF-67's option (b) answers it.

### H-3521 · A Xet upload stages a file twice

Stage: R-HF-030, R-HF-031 ([Q-HF-62](#q-hf-62--a-file-is-stored-whole-by-its-sha-256-a-xorb-lives-only-in-its-upload)). hf_xet sends
every xorb before the first shard and the xorbs stay until their shard has held the files, so an upload counts up to twice its size (its
xorbs are compressed) toward `storage.uploads.max_staged_bytes` (256 GiB by default, R-STOR-117): a Xet upload above about 128 GiB is
refused with 429 `upload_staging_limit`. Live since FC-15. What makes it real: a model file above 128 GiB uploaded by Xet at the default; the uploader sets
`HF_HUB_DISABLE_XET=1`, which stages it once, or the operator raises the bound.

### H-3522 · A Xet download of a remote's file that is not stored fails while the fetch outlasts the client's retries

Stage: R-HF-034. A link of a remote's file that is not stored yet answers 503 until the background download has it; hf_xet retries for
up to 6 minutes [V-code], and a file above 50 GB fetched from the upstream at less than about 139 MB/s takes longer. The background
download goes on, and a later `hf download` reads the stored file. Live since FC-17. What makes it real: the first download of a file
above the threshold through a remote.

### H-3524 · Parallel LFS parts are taken one at a time

Stage: R-HF-028 ([Q-HF-71](#q-hf-71--an-lfs-part-that-arrives-early-waits-for-its-turn)). huggingface.js sends five parts at once
[V-code]; Quader takes them in order, so the upload runs at one connection's speed while four wait. Live since FC-13. What
makes it real: a large upload by huggingface.js over a path where one connection is slower than the line.

### H-3553 · A name the remote moves during a removal can name a commit whose files are gone

Stage: R-HF-004, R-STOR-038 ([Q-HF-83](#q-hf-83--the-stored-refs-are-read-without-the-packages-lock-and-a-read-past-its-bounds-fails-the-run)).
A cleanup rule removes a stored commit no name resolves to in the transaction that asked for the protections; when a client's request makes
the remote read a branch again in that window, and the branch now names that commit, the branch names a commit whose files are gone. The
remote fetches them from the upstream at the next request, as it fetches every file it does not hold. Live for a Hugging Face remote with a
rule. What makes it real: a branch moved back to a commit the remote holds, read within the milliseconds of a removal; the files are lost
only when the upstream no longer serves the commit either.

### H-3637 · A shard whose files return to many xorbs in turn is refused

Stage: R-HF-031. The reassembly keeps four xorbs spooled; a file whose segments return to more xorbs in turn than that would read up to
65 MiB again for a segment of a few bytes, so a shard that reads its xorbs more than twice each and eight more is refused with 400. hf_xet
writes a file's new chunks into one xorb after another and refers back to earlier ones for repeated content, which the four cover. Live
since FC-15. What makes it real: a file whose repeated blocks first appeared in five or more different xorbs, interleaved; the uploader
sets `HF_HUB_DISABLE_XET=1`.

### Q-HF-732 · A commit is decided on every file it changes, and its listing is not filtered

Status: **Decided by the development agent on 2026-12-25** (package SRI-HFCOMMIT-1, SR-272 of the security review) — selected from the
options below; it stands until the owner objects. Code: `authorizeFiles` and `applyOps` of
[commit.go](../../../internal/formats/huggingface/commit.go), `preupload` of
[preupload.go](../../../internal/formats/huggingface/preupload.go). Test: `TestR_HF_025_ACommitIsDecidedOnEveryFileItChanges`.

Context: a commit was decided on the model alone, so a grant that excludes `**/*.pkl` from `deploy` refused nothing, while the same
pattern refuses a download. A write is decided on every file it writes or removes
([authorization.md](../authorization.md#q-authz-256--a-write-is-decided-on-every-file-it-writes-or-removes-whether-or-not-the-file-is-there)
Q-AUTHZ-256).

| Option | For | Against |
|---|---|---|
| (a) `deploy` on every path the operations add, replace or remove; the listing stays whole (chosen) | The rule of every format; `README.md` can be corrected on a model that holds an excluded file | A reader still learns an excluded file's name, size and hash from the listing |
| (b) As (a), for every file of the new listing | Simpler to state | A commit that changes one file is refused for another it does not touch |
| (c) As (a), and the listing, `paths-info` and the model info leave out what the caller may not read | Hides the name | A download of the model succeeds with files missing and says nothing; against the owner's Q-AUTHZ-255, by which a document lists all of a package to who may read it |

**Choice:** (a). A removed path needs `deploy` and not `delete`: the commit removes nothing that is stored, the earlier commit keeps the
file. `preupload` asks the same of its paths, so a client is refused before it uploads; the commit is the decision that counts, and it is
made again where the branch moved meanwhile. **Applied in the spec:** R-HF-024, R-HF-025; Q-AUTHZ-256.

### Q-HF-3640 · A front matter is read up to 512 KiB and 100,000 nodes

Status: **Decided by the development agent on 2026-12-25** (package GAP-49, which closed H-4304) — selected from the options below; it
stands until the owner objects. Code: `readCardFacts` of [card.go](../../../internal/formats/huggingface/card.go). Test:
`TestR_HF_047_ADatasetOfManyConfigurationsShowsItsFacts`.

Context: a dataset's front matter lists the features and the splits of each configuration, so a benchmark collection of some twenty
configurations passed the bound of 64 KiB and showed no licence, no tasks and no rows. Such a text holds a node per 8 bytes (measured on a
text written like GLUE's), so the second bound, 10,000 nodes, refused it as well from about 80 KB on.

| Option | For | Against |
|---|---|---|
| (a) 512 KiB and 100,000 nodes for every card, the tree charged to the memory guard before it is built (chosen) | One rule; both bounds admit the same cards; the guard sees up to some tens of MiB it did not see | A page of a very large card can answer `503 server_busy` on a full replica |
| (b) The same for a dataset's card alone, a model's stays at 64 KiB | The smallest change | Two rules, and a model's card with a long `model-index` keeps the fault |
| (c) 512 KiB, the nodes unchanged | One constant | Closes nothing: the node bound refuses the same cards |

**Choice:** (a). The count of what may begin a node (`yamlscan`) refuses a text of too many nodes before the tree is built. The card's own
bound, 1 MiB, stays. **Applied in the spec:** R-HF-019, R-HF-047.

### Q-HF-2440 · A listing the cache dropped during a transfer is read again from the stored pages

Status: **Decided by the development agent on 2026-12-25** (package BUNDLE-HF-1, row SRF-HFLISTING-1) — selected from the options below;
it stands until the owner objects. Code: `fillListing` of [inspect.go](../../../internal/formats/huggingface/inspect.go), `mergeStored` of
[screens.go](../../../internal/formats/huggingface/screens.go). Tests: `TestR_HF_007_AFillWhoseListingLeftTheCacheIsStillVerified`,
`TestR_HF_007_ADownloadOutlivesTheReplicasCaches`.

Context: a file is held to its commit's listing after its last byte arrived, and the listing was taken from the replica's cache alone. The
cache keeps a listing for an hour at most, less under its budget, and an administrator's flush empties it. A download that ended after
that was refused with a 502 and transferred again.

| Option | For | Against |
|---|---|---|
| (a) The fill inspection reads the listing again from the pages the remote stores (chosen) | No request to the upstream, no state of a transfer; holds whatever emptied the cache | One read of the stored pages at the end of such a transfer |
| (b) The gate keeps the listing for as long as the fill runs | No second read | The gate also runs for a `HEAD` and for a request that only waits, and the format learns of no transfer's end: a hook of the contract for one format |
| (c) A longer safety period | One number | The budget and a flush still drop it, and no period is as long as every transfer |

**Choice:** (a). The merged listing goes into the cache again. A remote that no longer stores the pages (a cleanup of unused documents that
ran meanwhile) still refuses the fill as retryable, 502 `upstream_failed`. **Applied in the spec:** R-HF-007.

### Q-HF-7510 · A former name is answered with a redirect to the current one

Status: **Decided by the development agent on 2026-12-26** (package GAP-18a, which closed H-4303) — selected from the options below; it
stands until the owner objects. Code: [moved.go](../../../internal/formats/huggingface/moved.go), `metadataAnswer` of
[metadata.go](../../../internal/proxy/metadata.go). Tests: `TestR_HF_002_WhichRedirectOfTheUpstreamMovesAName`,
`TestR_HF_002_EveryReadRouteRedirectsAFormerName`, `TestR_HF_002_AFormerNameIsAnsweredWithTheCurrentOne`.

Context: the Hub answers a request by a former name of a model or a dataset (`gpt2`, `datasets/imdb`, any renamed repository) with a
redirect to the same route under the current one. A remote followed it and stored the answer under the name that was asked for, so one
repository of the Hub was two packages of Quader, each with files and rules of its own.

| Option | For | Against |
|---|---|---|
| (a) `307` to the same route under the current name; the remote stores the name alone under the former one (chosen) | One package, one copy of its files, one set of rules; the Hub's own answer, which its clients follow; each request is decided on the name it carries | A round trip more for a former name; a client has to follow a relative redirect |
| (b) Follow inside and serve the current name's files at the former address, as the generic format does | No round trip more | The endpoint, the token scope and the rules decide on one name while another is served; every handler would have to decide twice |
| (c) Store under the asked name and compare the `id` of the info | The smallest change | The documents still stand under two names, and a read by commit reads no info |
| (d) Read the current name before the rules are asked | One round trip fewer than (a) | A rule on the former name silently stops holding |

**Choice:** (a). A former name of a gated model is redirected before the refusal is answered (Q-HF-26000). A rule, a claim or a grant on the former name decides the request by it, before the upstream is asked, and a refusal does
not tell the current name; nothing is delivered under the former name. A remote that delivers only what is allowed therefore needs both
names allowed for a client that asks by the former one, the current one alone for every other client. What was stored under a name before
the upstream moved it stays that package in the lists and the trash can; the format's routes redirect once the remote has learned the move.
What stays: an upstream that names no move within its origin
([H-5102](#h-5102--an-upstream-that-names-no-move-within-its-origin-still-yields-two-packages)), and files stored before a rename, which are
fetched again ([H-5103](#h-5103--what-was-stored-under-a-former-name-is-not-reused-for-the-current-one)).
The refs' validators are not kept: a conditional request for a moved document is answered from the current name's address, and refs name no
ID that would change with it. **Applied in the spec:** R-HF-002, R-HF-009, R-HF-035, R-HF-041, R-HF-042; R-REPO-029, R-REPO-039.

### Q-HF-25990 · A file whose Git hash shows a collision attack is refused

Status: **Decided by the development agent on 2026-12-31** (package SRF-HFPATHSINFO-1, row SRF-HFGITHASH-1) — selected from the options
below; it stands until the owner objects. Code: `gitBlobOID` of [inspect.go](../../../internal/formats/huggingface/inspect.go), which both
classes hash with. Test: `TestR_HF_007_AFileMadeForACollisionIsNotStored`.

Context: a file in git is held to the git blob SHA-1 its commit's listing names (Q-HF-9), and a local commit records that hash for its
regular files. The hash alone does not say whether another content has it too.

| Option | For | Against |
|---|---|---|
| (a) The SHA-1 of [Q-TF-15400](terraform.md#q-tf-15400--an-object-made-for-a-sha-1-collision-refuses-the-commit) at every place, and a file it reports is refused: a remote's with 502, a commit's with 400 (chosen) | One hash for Git's ids in the binary, no new module; the hash of every other file is the same | It knows the published attacks; about 2.5 times the time of the plain SHA-1, for files the Hub keeps below 10 MB |
| (b) As (a), and the file is stored with a note | Nothing is refused | A reader who trusts the hash is told nothing |
| (c) The SHA-256 of the file as its identity | A strong hash | The Hub's listing names none for a file in git, and clients key their cache by the hash it names |

**Choice:** (a). The refusal is Quader's own (R-CUR-034), so it carries `upstream_failed` and not `upstream_integrity_mismatch`: the file is
the one the listing names. A file in LFS is held to its SHA-256 and asks nothing of the SHA-1. **Applied in the spec:** R-HF-007, R-HF-020,
R-HF-025.

### Q-HF-26000 · A former name's page says the stored current name, and a gated former name is redirected

Status: **Decided by the development agent on 2026-12-31** (package SRF-HFMOVEDSHOWN-1, rows SRF-HFMOVEDREFS-1 and SRF-HFREFBIDI-1) —
selected from the options below; it stands until the owner objects. Code: `storedMove` of
[screens.go](../../../internal/formats/huggingface/screens.go), `redirectMoved` of [moved.go](../../../internal/formats/huggingface/moved.go),
[package-moved.ts](../../../web/src/app/views/packages/package-moved.ts). Tests: `TestR_HF_014_APageNamesTheCurrentNameOfARenamedPackage`,
`TestR_HF_004_AFormerNameOfAGatedModelIsRedirectedBeforeTheRefusal`, web unit `package-version.spec.ts`.

Context: a remote stores the current name of a package its upstream renamed under the former one (Q-HF-7510). The former package keeps its
page and its stored files (H-5103). A gated model's reads are refused by the upstream whatever name they carry.

*What the page says*

| Option | For | Against |
|---|---|---|
| (a) The current name the remote has stored, whatever its age (chosen) | No request for a page | Nothing until a client, a download or a pass has asked by the former name; a rename the upstream took back, or one of an upstream address the remote had before, stays on the page until the former name is asked for again |
| (b) Ask the upstream when the page opens | Always current | A request upstream for every view, which no page of a format makes |
| (c) Merge the two packages | One page | Two sets of rules and files under one name; Q-HF-7510 (a) keeps them apart |

*Which answer a gated former name gets*

| Option | For | Against |
|---|---|---|
| (a) The redirect, on every read route (chosen) | The client asks on by the name whose rules and whose access count; one question a metadata period | One `HEAD` before the first refusal of a period |
| (b) The refusal, as the upstream gives it | No question | The reader asks for access to a name that is none any more |

**Choice:** (a) in each. The stored name is a text of the upstream's, held to the grammar of a name; the page links it only where the
package list, asked as the reader for the remote that tells of the rename, answers with it: a package of that name in another repository of
the project is not the renamed one. **Applied in the spec:** R-HF-002, R-HF-004, R-HF-014, Q-HF-184, Q-HF-7510.

### H-5017 · A small shard can make a replica write a file of the largest size

Stage: R-HF-031. A shard may name one chunk of a xorb any number of times, so its files can decode to far more than was uploaded: each to
`storage.uploads.max_size`, decoded, hashed and staged before its SHA-256 is compared. `max_staged_bytes` is asked when a file starts, so
shards sent at once each pass it. No bound relates the decoded bytes to the uploaded ones: a file of one repeated chunk is sent in exactly
this form [V-code], and Quader cannot tell it apart before it has hashed the file. Subject: a holder of `deploy` on a model of a local
repository. Live since FC-15; nothing is disclosed and nothing wrong is stored. What makes it real: holders of `deploy` who are not
trusted, or a leaked Xet write token. Outside Quader, a rate limit on the write routes and a storage quota bound it.

### H-4300 · `load_dataset` sends the reader's token to `datasets-server.` and Quader's host

Stage: the setup (R-HF-050) and `datasets` 5.2.0 ([Q-HF-143](#q-hf-143--the-dataset-viewers-api-is-not-offered)). Subject: a person or CI
job that calls `load_dataset` with no revision or with `main`, and no `data_dir` or `data_files`. `datasets` asks
`https://datasets-server.<the host of HF_ENDPOINT>/<its path>/info?dataset=<id>` with the reader's token, the Quader token in the Hub's
spelling, and waits up to 100 s for an answer; no variable turns the request off [V-doc, V-run]. Where the name resolves to nothing, the
request fails at once and the load goes on from the repository's files. Live since HFDS-2 (2026-12-19). What makes it real: a name
`datasets-server.<host>` that resolves to a host other than Quader, a wildcard record of the domain among them: that host's operator
receives the token, and a host that takes the connection and stays silent holds every load for 100 s. A revision other than `main` skips
the request; the guide says both.

### H-4301 · `hf datasets parquet` sends the reader's Quader token to the Hub's viewer

Stage: the setup (R-HF-013, R-HF-050). Subject: a reader who has the setup's `HF_TOKEN`. `list_dataset_parquet_files`, which
`hf datasets parquet` calls, asks `https://datasets-server.huggingface.co/parquet` whatever `HF_ENDPOINT` says, with the token `HF_TOKEN`
names [V-doc]; `hf datasets sql` hands the token to DuckDB's `hf` extension, whose destination is not verified [NV]. Live since the setup of
HF-12 for anyone who runs those commands with it. What makes it real: Hugging Face receives a Quader token, which it refuses; its holder
could use it against Quader. The guide says that both commands ask the Hub.

### H-4302 · A dataset whose card names data on another host is read from that host

Stage: R-HF-043. `load_dataset` reads a card's `data_files` entry that is an absolute URL through that URL's own file system [V-doc], so
the bytes neither pass Quader nor are kept by a remote, as the catalog says of PKG-HF-012 ("only data stored on the Hub itself is"
cached). Live since HFDS-2 (2026-12-19). What makes it real: a dataset that points at a file on GitHub, in a bucket or on a university's server,
read from a network that reaches only Quader.

### H-4305 · A commit of more than 100,000 files cannot be read through a remote

Stage: R-HF-041, R-HF-005, R-HF-016. A remote fetches a commit's listing whole before it serves the commit's first file
([Q-HF-8](#q-hf-8--a-commits-listing-is-fetched-whole-stored-once-and-served-in-one-page-while-it-fits-one)) and refuses a listing above 100,000 entries or
1,000 upstream pages with 502. Datasets of many single files (images, audio clips) pass it, models seldom [I]; the Hub's own limits on the
number of files were not read for this page [NV]. Live since HFDS-2 (2026-12-19). What makes it real: an image dataset kept on the Hub as one file
per image rather than in Parquet files or archives.

### H-5102 · An upstream that names no move within its origin still yields two packages

Component: the remote's reading of a moved name (R-HF-002, `moveOf` of [moved.go](../../../internal/formats/huggingface/moved.go)). Subject:
a remote whose upstream answers a former name with the content itself, or redirects it to another origin. Quader reads a move only from a
redirect within the upstream's origin, so it stores such an answer under the name that was asked for: one repository of the upstream is
two packages, each with documents, files and rules of its own. Dormant with the preset: `huggingface.co` redirected every route asked
within its origin [V-live 2026-12-26]. What makes it real: the operator of another Hub-compatible upstream that answers so. What helps: the
upstream's own address in the remote where it redirects elsewhere, and a rule for each name in use.

### H-5103 · What was stored under a former name is not reused for the current one

Component: the redirect of a former name (R-HF-002, [Q-HF-7510](#q-hf-7510--a-former-name-is-answered-with-a-redirect-to-the-current-one)).
Subject: the readers of a model or a dataset the upstream renamed after the remote had stored it. The stored files stay in the package of
the former name, and a request by the current name fetches them from the upstream again. Once the remote has learned the move, a request by
the former name is answered with the redirect alone; while the upstream cannot be reached, the current name then answers an error for
whatever is not stored under it, although the bytes are stored under the former one. Live since GAP-18a (2026-12-26). What makes it real: a
rename at the upstream, then an outage or the offline mode. What helps: a download by the current name while the upstream answers.
