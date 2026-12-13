# Hugging Face model repositories

Status: L1 built (block L of [FULL.md](../../projektplan/FULL.md#l--local-llm-models-first-after-the-beta-features), row L1) on
2026-12-11. Package HF-12 built the format with its class
`remote` on 2026-12-11, tested at the unit and kit tier; HF-4 built the screens, HF-3 the test upstream and the integration area,
HF-5 the e2e leg with `hf` and llama.cpp and HF-7 the model card the same day. Each requirement names what is built. This page
specifies phase L1: a remote repository of the Hub's read API for models, without Xet. Local and virtual repositories, datasets,
uploads and Xet are L3 and stay in [Deferred](#deferred); what L1 needs of the platform is on the owning pages (R-REPO-078, R-STOR-114).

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
| `{org}/{name}` | a model ID: `Qwen/Qwen2.5-0.5B-Instruct` (# example) |
| `{rev}` | a branch, a tag or a commit, as the client writes it in a URL (`main`, `v1.0`, `refs%2Fpr%2F1`) |
| `{commit}` | a commit: 40 lower-case hexadecimal characters |
| `$QUADER_TOKEN` | a Quader token (`qdr_pat_…`, `qdr_sat_…` or `qdr_cit_…`, INV-8) |

Project and repository keys in examples (# example): the project `ml` with `hf` (remote of `https://huggingface.co/`). A client is
therefore pointed at Quader with `HF_ENDPOINT=https://quader.example.com/api/huggingface/ml/hf`.

Marks: [V] verified in this repository's code, with the file and function; [V-code], [V-doc], [V-live] as the research
[llm-models.md](../../projektplan/llm-models.md) marks them (sources read 2026-11-27); [V-read] read for this page on 2026-12-10;
[NV] not verified. A section sign (§2.2) names a section of llm-models.md.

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
| Plain HTTP refuses a file over 50,000,000,000 bytes (`MAX_HTTP_DOWNLOAD_SIZE`) and asks for `hf_xet` | [V-code] file_download.py, constants.py (§2.2) | R-HF-011, H-2921 |
| Errors are typed by `X-Error-Code`: `RepoNotFound`, `RevisionNotFound`, `EntryNotFound`, `GatedRepo`, `EgressLimitReached`; a gated model without a token answers 401 `GatedRepo`; a missing file answers 404 `EntryNotFound` with `X-Repo-Commit`, which the client caches as an absence | [V-code] `hf_raise_for_status`; [V-live] (§2.2) | R-HF-010 |
| With `hf_xet` installed the client uses Xet for a file only when the answer carries `X-Xet-Hash` and `Link rel="xet-auth"` or `X-Xet-Refresh-Route`; `snapshot_download` skips the `HEAD` of a tree entry with `xetHash` and asks `xet-read-token` | [V-code] `parse_xet_file_data_from_response`, `_xet_file_metadata_from_tree_cache` (§2.3) | R-HF-008 |
| The Hub serves Xet-backed files over plain HTTP: `resolve` redirects to the CDN's bridge, which answers ranges with 206 | [V-doc] legacy-git-lfs; [V-live] (§2.3) | R-HF-006 |
| The client sends `Authorization: Bearer` from `HF_TOKEN`; the configured endpoint counts as a Hub origin; redirects are followed only to Hub origins and the token is dropped for another host | [V-code] `utils/_headers.py`, `_httpx2_follow_hub_redirects_with_backoff` (§2.5) | R-HF-009 |
| On a 429 the client sleeps for the `t` of the `RateLimit` field plus one second | [V-code] (§2.5) | R-HF-010 |
| llama.cpp takes its endpoint from `MODEL_ENDPOINT`, then `HF_ENDPOINT`; reads `api/models/{repo}/refs` for `main`'s `targetCommit`, then `api/models/{repo}/tree/{commit}?recursive=true` (the first page only), then `{repo}/resolve/{commit}/{path}` | [V-code] common.cpp, download.cpp (§2.5, §4) | R-HF-004, R-HF-005, R-HF-013 |
| llama.cpp sends `HF_TOKEN` as `Authorization: Bearer` only when it has the Hub's own form: `hf_`, 37 to 256 characters, letters and digits after the prefix; on `refs` and `tree` by `is_valid_hf_token`, on a file only then and to the endpoint's scheme, host and port; any other token is dropped with a warning, so a Quader token reaches Quader only in the Hub's spelling | [V-read] `api_get` and `is_valid_hf_token` of common/hf-cache.cpp, `download_opts_for_url` of common/arg.cpp at build 13186 (d3178706c); [V-live] the set `huggingface` on 2026-12-11: a private repository answers llama.cpp's `refs` 401 to `qdr_…` and 200 to the Hub spelling | R-HF-009, R-HF-013, [H-3068](#h-3068--llamacpp-sends-no-quader-token-so-it-reads-only-a-public-repository) |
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
- how the Hub answers a one-segment legacy name (`gpt2`) and a case variant of a name (a redirect is expected);
- whether the Hub sends `Retry-After` with a 429.

</details>

## Requirements

### R-HF-001 · The format `huggingface`, its class and the repository address
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-002, PKG-HF-012

Status: **Built** (HF-12): [internal/formats/huggingface](../../../internal/formats/huggingface) registered by `internal/formats/all`,
with `huggingface` among `FormatName` and `RemoteFormatName` of the API; integration `TestR_HF_001_TheFormatsListNamesHuggingface`
([huggingfaceremote](../../../test/integration/huggingfaceremote), HF-3); e2e
`TestHuggingFace_R_HF_001_HfDownloadsAModelAndAFileAndAgainFromItsCache` (set `huggingface`, HF-5).

Quader MUST offer the format `huggingface` with the class `remote` (Q-HF-1, Q-HF-2). Its clients are `huggingface_hub` with everything
built on it (the CLI `hf`, transformers, diffusers, vLLM, SGLang, mlx_lm, TGI) and llama.cpp's `-hf`.

| Fact | Value |
|---|---|
| ID, display name, layout | `huggingface`, `Hugging Face`, `huggingface` |
| Classes | `remote`; `local` and `virtual` are L3 (Q-HF-2) |
| Protocol base path | `/api/huggingface/{project}/{key}/` |
| Upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) | Hugging Face (`huggingface`, `https://huggingface.co/`, the default), no extra hosts: the CDN a download is redirected to receives no credential (R-REPO-039); the well-known repository `upstream/huggingface` follows (R-REPO-066) |
| Upstream test | probe path empty: the upstream URL itself (Q-HF-3) |
| Cache periods of a remote | metadata 600 s, not-found 300 s (Q-HF-5) |
| Artifact limit of a new remote | `limits.maxArtifactBytes` 50,000,000,000 (Q-HF-11) |
| Pattern subject, package names | `name`: the model ID `{org}/{name}` (R-HF-002); normalization is the identity |
| Priority members, pin rules, claims | no: no class `virtual` and no `local` in L1 |
| Package document | `api/models/{org}/{name}`, the model info |
| `VerifyAnnouncedDigests`, `ChecksumAlwaysVerified`, `ChecksumRequireUnsupported` | `true`: a file's digest comes from its commit's listing, which its address names (Q-HF-9); a file in git announces no SHA-256 (Q-HF-34) |
| `DownloadUnit` | `DownloadUnitVersion`: the files of one commit that one caller fetches at once (R-OPS-049) |
| Data port | [internal/formatdata/huggingface](../../../internal/formatdata/huggingface): no table of its own; it reads the generic rows of the commits a remote holds for the view, and holds the replica's cache of commit listings `huggingface_listings` ([Q-HF-18](#q-hf-18--a-commits-listing-is-stored-page-by-page-and-kept-merged-in-the-replicas-cache)) and of stored documents' content `huggingface_documents` ([Q-HF-54](#q-hf-54--a-stored-documents-content-is-kept-in-the-replicas-cache-by-its-blob)) |
| Settings | the member `huggingface` of the repository document: `downloadFiles` (R-HF-012) |
| Error shape | `npm` (`{"error": "<message>"}`) with the Hub's headers (R-HF-010) |
| Signatures | none: `formats.NoSignatures`, the clients check no signature |
| Bastion | the error shape above, the replay headers `X-Error-Code`, `X-Error-Message`, `X-Linked-Etag`, `X-Linked-Size`, `X-Repo-Commit`, and `paths-info` as a read with a body |
| Exposure rules, vulnerability matching | none in L1 |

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
path cases.

- **Model ID.** One or two segments joined by `/`, each of `A-Z a-z 0-9 . _ -`, not starting or ending with `.` or `-`, without `--` or
  `..`, at most 96 characters in all (the client's `validate_repo_id` [NV]). Another string is no name: 404 `RepoNotFound`. A one-segment
  name is passed to the upstream as written; a redirect the upstream answers is followed (R-REPO-039) [NV]. The first segment `api`,
  `datasets` and `spaces` is refused as a name, because the routes below take those words; so is a second segment that is a word of
  the routes (`resolve`, `revision`, `tree`, `refs`, `paths-info`, `xet-read-token`) or a commit, so that every request path reads one
  way ([Q-HF-17](#q-hf-17--a-second-segment-that-is-a-word-of-the-routes-is-no-model-name)).
- **Revision.** A branch, a tag or a commit, one path segment; an encoded `/` stays inside it (`refs%2Fpr%2F1`) [V: `Params`]. A string of
  40 hexadecimal characters is a commit, compared in lower case; anything else names a branch or a tag and resolves to a commit by R-HF-004.
  A revision holds no control character or backslash, is not `.` or `..` and has at most 255 bytes; its `/` is escaped again in the
  stored path, so it never adds a segment.
- **File path.** Segments joined by `/`, none empty, `.` or `..`, no control characters, at most 1,024 bytes; another path answers 404
  `EntryNotFound`.
- **Canonical paths** (Q-HF-6):

  | What | Stored at | Kind |
  |---|---|---|
  | A file of a commit | `models/{org}/{name}/{commit}/{path}` | artifact, immutable |
  | Model info at a commit | `api/models/{org}/{name}/revision/{commit}` | metadata, immutable |
  | Model info at a branch or tag; a request without a revision reads `main`'s (R-HF-004) | `api/models/{org}/{name}/revision/{rev}` | metadata, 600 s |
  | Model info without a revision: the mirror's discovery, and an unknown model told from an unknown revision (R-HF-010) | `api/models/{org}/{name}` | metadata, 600 s |
  | The listing of a commit (R-HF-005) | `api/models/{org}/{name}/tree/{commit}` | metadata, immutable |
  | The refs | `api/models/{org}/{name}/refs` | metadata, 600 s |

- **Coordinates.** The package is the model ID; a version is a commit. A version's screen names the branches and tags that resolve to it
  in the stored refs (R-HF-014). `models/` leaves room for `datasets/` in L3.

Acceptance criteria (unit): the grammar's table of names, revisions and paths, each refused case with its error code; the canonical path of
each row above from a request.

### R-HF-003 · The routes
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-007, PKG-HF-018

Status: **Built** (HF-12): [format.go](../../../internal/formats/huggingface/format.go), [handlers.go](../../../internal/formats/huggingface/handlers.go);
the kit's route checks and `FuzzR_ARCH_028_Match`.

| Request | Answer | Requirement |
|---|---|---|
| `GET`, `HEAD api/models/{org}/{name}` and `…/revision/{rev}` | the model info as the upstream wrote it, every `xetHash` member removed; `sha` is the commit R-HF-004 resolved | R-HF-004 |
| `GET api/models/{org}/{name}/tree/{rev}[/{path}]` with `recursive`, `expand`, `cursor`, `limit` | the entries of the commit's listing under `path`, in one page | R-HF-005 |
| `POST api/models/{org}/{name}/paths-info/{rev}` (form `paths`, `expand`) | the entries of the listing the form names | R-HF-005 |
| `GET api/models/{org}/{name}/refs` | the upstream's refs | R-HF-004 |
| `HEAD {org}/{name}/resolve/{rev}/{path}` | the headers of R-HF-006, from the listing | R-HF-006 |
| `GET {org}/{name}/resolve/{rev}/{path}` | the file, with `Range` | R-HF-006, R-HF-011 |
| `GET api/whoami-v2` | `{"type": "user", "name": "<the caller's username>"}`, 401 for an anonymous caller | R-HF-009 |
| `api/models/{org}/{name}/xet-read-token/…`, `datasets/…`, `api/datasets/…`, `spaces/…`, any other path | 404 `EntryNotFound` | R-HF-008 |
| A write to a path of a route above (`PUT`, `POST` or `DELETE` of a model info, a file) | 405 `method_not_allowed`: a remote is read-only | — |
| A write to a path of no route above (`POST …/commit/…`, `…/preupload/…`, `api/repos/create`, an LFS batch) | 404 `EntryNotFound`, as every other path ([Q-HF-19](#q-hf-19--a-write-to-a-path-of-no-route-answers-404)) | — |

Request kinds (R-REPO-003): `resolve` is the artifact; model info, tree, paths-info and refs are metadata; `whoami-v2` is other. A
`POST` of `paths-info` is a metadata read: it is answered from the stored listing and sends no `POST` upstream.

Acceptance criteria (unit, `formattest` example per route; kit check of route matching): every row matches its examples and no other;
`api/models/a/b/resolve/main/x` is no `resolve` of a model `api/models`, because the name grammar refuses `api` as its first segment.

### R-HF-004 · A revision resolves to a commit
Priority: **P2** · Covers: PKG-HF-009, PKG-HF-012

Status: **Built** (HF-12) at the unit and kit tier: the resolution, the refs filtered by the delivery rules (kit check 23); the `Held` case
is no kit case (`NoHeld`: a commit the upstream no longer names has no name to list it under); integration
`TestR_HF_004_ABranchNamesOneCommitAtATime` and `TestR_HF_004_AModelTheUpstreamDroppedAnswersItsLastCommit` (HF-3). A request without a
revision reads the stored model info of `main` (unit `TestR_HF_004_TheDefaultBranchNamesOneCommitWhateverTheClientAsks`, HF-3; it closes
[H-3067](#h-3067--the-model-info-of-the-default-branch-and-that-of-main-can-name-two-commits)).

- A request that names a branch, a tag or no revision reads the stored model info of that revision (`…/revision/{rev}`; without a
  revision `…/revision/main`, the revision `huggingface_hub` sends when its caller names none) within its cache period of 600 s, else
  fetches it from the upstream, and takes its `sha` as the commit
  ([Q-HF-5](#q-hf-5--a-branch-or-tag-resolves-by-a-stored-model-info-for-600-s-everything-a-commit-addresses-is-immutable)). The model
  info a client reads and the `X-Repo-Commit` of a `resolve` it sends next come from the same stored document, so they name one commit.
- A `sha` that is not 40 hexadecimal characters refuses the document: 502 (R-HF-016).
- A request that names a commit reads the model info at that commit, stored once and kept: it never expires and is never revalidated.
- **Held.** When the upstream answers 404 for a branch, a tag or the model, while the repository holds files of the commit it last
  resolved the name to, the stored model info answers and its commit stays resolvable: a remote keeps what it holds
  ([Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted), kit check 24's `Held` case).
- **Refs** pass through with the metadata period; their `targetCommit` values are not rewritten. llama.cpp resolves `main` by them; the
  commit it then names reads by the rule above.
- **Delivery rules** (R-CUR-003) decide per model and per commit: a refused model answers 403 `not_allowed_in_repository` on every route,
  a refused commit on every route that names it or resolves to it, in the Hub's shape (R-HF-010); the refs list only the branches and
  tags whose commits the rules deliver, as every format's documents list only delivered versions ([delivery.go](../../../internal/formats/delivery.go)).

Acceptance criteria (integration, `huggingfaceremote`, stub of R-HF-017):

- `GET api/models/t/tiny` and `HEAD t/tiny/resolve/main/config.json` name the same commit; after the stub moves `main` to a second commit,
  both name the first until the period ends and the second after it, never one of each.
- With the stub answering 404 for `t/tiny` after a file of commit C was fetched, `GET api/models/t/tiny/revision/main` answers C.

### R-HF-005 · The listing of a commit: tree and paths-info
Priority: **P2** · Covers: PKG-HF-006, PKG-HF-018

Status: **Built** (HF-12): [listing.go](../../../internal/formats/huggingface/listing.go); unit `TestR_HF_005_*` over a tree page
recorded from the Hub; integration `TestR_HF_005_AListingOfThreeUpstreamPagesIsServedInOnePage` (HF-3).

- **One listing per commit** ([Q-HF-8](#q-hf-8--a-commits-listing-is-fetched-whole-stored-once-and-served-in-one-page)): the first request
  that needs a commit's entries fetches `api/models/{org}/{name}/tree/{commit}?recursive=true` from the upstream, every page (`Link:
  rel="next"`). Each page is stored as it arrives, as one document under the listing's path whose variant is the page's cursor, with
  the cursor of the next page beside its entries; the pages are merged when read and kept merged in the replica's cache
  ([Q-HF-18](#q-hf-18--a-commits-listing-is-stored-page-by-page-and-kept-merged-in-the-replicas-cache)). Each entry keeps `type`,
  `path`, `oid`, `size` and `lfs` (`oid`, `size`, `pointerSize`); every other member, `xetHash` among them, is dropped.
- **Tree.** `tree/{rev}[/{path}]` answers from the listing: with `recursive=true` every entry below `path`, else its direct children
  (directories as entries of `type: "directory"`, derived from the paths), sorted as the upstream sorted them, in one page without `Link`.
  `expand=true` is answered with the same entries (the Hub's extra members are not kept). A `path` that is neither a file nor a directory
  of the listing answers 404 `EntryNotFound` with `X-Repo-Commit`.
- **Paths-info** answers the entries of the paths the form names; a path the listing lacks is left out, as the Hub does.
- A listing above the bounds of R-HF-016 is refused: 502.

Acceptance criteria:

- Unit: a recursive and a non-recursive tree of a three-level fixture, a sub-path, `additional_chat_templates` absent (404 `EntryNotFound`
  with `X-Repo-Commit`), a paged upstream listing merged into one page, `xetHash` gone from every entry.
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
  request, the commit from R-HF-004: the upstream is always asked by commit.
- The `ETag` of a `GET` of a git file is its SHA-256, not the `oid` the `HEAD` named. `huggingface_hub` keys its cache by the
  `HEAD`'s value [V-code]; llama.cpp fetches GGUF files, which the Hub keeps in LFS, so for them the two agree [I].
- **Signed links** are never used: the route declares no `ClientDigest`, because neither client checks a digest (R-STOR-071; R-STOR-070
  condition 1).
- **Ranges** of a stored file are served by R-STOR-012. A range of a file not yet stored waits for the whole file (R-REPO-025,
  [H-2928](../repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact)).

Acceptance criteria:

- Unit: the headers of a `HEAD` for an LFS file and a git file; 404 `EntryNotFound` with `X-Repo-Commit`; no `X-Xet-*`, `Link` or
  `Location`.
- Integration (`huggingfaceremote`): a `HEAD` sends no request upstream once the listing is stored; a `GET` of `resolve/main/…` fetches
  `resolve/<commit>/…` from the stub, follows its redirect to a second stub host without `Authorization`, and a `Range: bytes=4-` of the
  stored file answers 206.
- e2e: llama.cpp's `-hf` download of a stub GGUF ends with the file in its cache (R-HF-017).

### R-HF-007 · Every file is verified
Priority: **P2** · Covers: PKG-HF-007

Status: **Built** (HF-12): [inspect.go](../../../internal/formats/huggingface/inspect.go); unit `TestR_HF_007_AFileThatIsNotTheListingsIsNotStored`.
The fill inspection reads the listing from the replica's cache (Q-HF-18); a listing the cache no longer holds refuses the fill as
retryable (502 `upstream_failed`). Integration `TestR_HF_007_AFileWithOneWrongByteIsNeverStored` (HF-3); `require` is not applicable
(HF-3, unit `TestR_HF_007_NoChecksumPolicyButTheDefaultApplies`).

- An LFS file is verified against the SHA-256 of its listing entry, as a strong announced digest (R-REPO-041): a mismatch stores nothing,
  cuts the leader's client before the withheld tail and answers its followers 502 `upstream_integrity_mismatch`.
- A git file is verified against its git blob SHA-1 (`SHA-1("blob <size>\0" ‖ content)`) by the format's fill inspection
  (`InspectFill`), with the same outcome on a mismatch.
- `integrity.checksumPolicy` is `verify-if-available`: every file is verified whatever it says
  ([Q-HF-9](#q-hf-9--every-file-is-verified-lfs-files-by-sha-256-git-files-by-their-git-blob-sha-1)), so `ignore` and `pass-through` are
  refused (422 `not_applicable`, `ChecksumAlwaysVerified`), and so is `require` (`ChecksumRequireUnsupported`): a file in git announces no
  SHA-256 and would be refused, the `config.json` of every model with it
  ([Q-HF-34](#q-hf-34--checksumpolicy-require-is-not-applicable-to-the-format)).

Acceptance criteria (unit for the git blob digest; integration, `huggingfaceremote`, for both mismatches: the stub serves one wrong byte,
the client's connection is cut, nothing is stored, a second request fetches again).

### R-HF-008 · No Xet
Priority: **P2** · Covers: PKG-HF-018

Status: **Built** (HF-12): unit `TestR_HF_004_TheModelInfoCarriesNoXetHash`, `TestR_HF_005_AnUpstreamTreePageIsStoredWithTheMembersTheFormatKeeps`;
integration `TestR_HF_008_NoXetSignalReachesAClient` (HF-3); e2e: `hf` with `hf_xet` 1.8.2 installed downloads every file of a model by a
`GET` of `resolve` (`TestHuggingFace_R_HF_001_…`, HF-5).

Quader MUST NOT send any Xet signal: no `X-Xet-*` header, no `Link` with `rel="xet-auth"` or `rel="xet-reconstruction-info"`, no
`xetHash` member in a document, no answer but 404 to `xet-read-token` ([Q-HF-4](#q-hf-4--no-xet-every-xet-signal-is-removed-and-files-over-50-gb-stay-out-of-reach)).
A client with `hf_xet` installed then downloads by plain HTTP; no client setting is needed. Upstream Xet headers on a redirect or a
document never reach a client, because Quader writes its own headers (R-HF-006) and rebuilds the listing (R-HF-005).

Acceptance criteria (integration, `huggingfaceremote`: the stub sends every Xet signal of the research's live capture; no answer of Quader
carries one. e2e: the `hf` client image has `hf_xet` installed and downloads by HTTP).

### R-HF-009 · Credentials: the client's and the upstream's
Priority: **P2** · Covers: PKG-HF-003, PKG-HF-013

Status: **Built** (HF-12): `whoami-v2`, unit `TestR_HF_009_WhoamiNamesTheCaller`; the upstream's token is the engine's `authMode: bearer`.
Integration `TestR_HF_009_TheRemotesTokenReadsAModelOnlyItsAccountMayRead` (HF-3). The Hub spelling (HF-TOK): every route declares
`Route.HubTokenSpelling` ([format.go](../../../internal/formats/huggingface/format.go)); unit
`TestR_HF_009_EveryRouteOfTheFormatReadsTheHubSpelling` (the dispatcher), `TestR_HF_009_TheHubSpellingIsAQuaderTokenOnlyOnARouteThatDeclaresIt`
(the stage), integration `TestR_HF_009_APrivateRemoteReadsATokenInTheHubsSpelling`, e2e
`TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache` on a private remote.

- **Clients** send a Quader token as `Authorization: Bearer` from `HF_TOKEN`; Quader reads it as every Bearer token (R-AUTH-001). A
  public repository is read anonymously. Every route also reads the token in the Hub's spelling, `hf_qdr<type><rest>`, the one form
  llama.cpp sends ([R-AUTH-022](../identity-and-authentication.md#r-auth-022--token-types-and-format),
  [Q-HF-49](#q-hf-49--a-quader-token-in-the-hubs-spelling-on-every-route-of-the-format)); `hf` sends either. `api/whoami-v2` answers the
  caller's username, so `hf auth login --token` accepts a Quader token in either spelling [NV: the members the client needs]. The client's token never leaves Quader: Quader answers every route itself and never
  redirects a client to the upstream or the CDN.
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
`TestR_HF_010_AnUnknownModelIsNoUnknownRevision`). Integration `TestR_HF_010_RecordedClientSequencesMeetTheHubsAnswers` (HF-3).

Every error on a route of the format carries the body `{"error": "<message>"}` and the headers `X-Error-Message: <message>` and, where a
row names one, `X-Error-Code` ([Q-HF-10](#q-hf-10--errors-in-the-hubs-shape-an-upstream-refusal-the-format-reads-is-its-own-answer)):

| Case | Status | `X-Error-Code` |
|---|---|---|
| No such model at the upstream, also when it is asked by a revision, or a model the caller may not read in the Quader repository (R-AUTHZ-016) | 404 | `RepoNotFound` |
| The upstream answers 401 to a model route without `X-Error-Code` and with a message other than `Invalid credentials in Authorization header`: an anonymous request for an unknown model, answered `Invalid username or password.` [V-live 2026-12-11]; for a private one the same is expected [NV] | 404 | `RepoNotFound` |
| No such revision | 404 | `RevisionNotFound` |
| No such file in a known commit | 404, with `X-Repo-Commit` | `EntryNotFound` |
| The upstream answers 401 or 403 with `X-Error-Code: GatedRepo` | 403; the message says that the remote's Hub account must accept the model's conditions on the Hub | `GatedRepo` |
| The upstream or Quader limits the rate (R-REPO-029; the engine's 503 `upstream_rate_limited` included, whose wait is the upstream's `Retry-After` or the `t` of its `RateLimit`, R-REPO-078 rule 4) | 429 with `Retry-After` and `RateLimit: "quader";r=0;t=<seconds>`, which the client waits for [V-code] | — |
| A file above the limit, or above the spool where it is held whole (R-HF-011) | 502 `upstream_item_too_large` | — |
| Every other answer of the engine (R-REPO-029) | its status | — |

The three `404`s say "The resource does not exist." and keep their cause in the log, so the code alone tells them apart. A model the caller
may not read answers `RepoNotFound` like a missing model; a file a grant hides in a model the caller reads answers `EntryNotFound` with the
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

- **Limit.** A new remote of the format holds `limits.maxArtifactBytes: 50000000000`, the client's own limit, as the value in the field
  ([Q-HF-11](#q-hf-11--a-remotes-artifact-limit-is-50-gb-the-clients-own-limit-as-a-value-in-the-field)). A file the listing declares
  larger is refused at the `HEAD` and the `GET` with 502 `upstream_item_too_large`, before any byte is fetched.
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
- **Ranges and resumes** follow R-HF-006: a resume of a stored file is a 206; a resume of a file another fetch still transfers waits
  ([H-2927](../repositories-and-proxy.md#h-2927--a-client-waits-without-a-byte-for-an-artifact-another-client-is-fetching-or-any-fetch-is-committing)).

Acceptance criteria — "large" is tested by a declared size and a few streamed bytes, never by a large body:

- Integration (`huggingfaceremote`): a listing entry of 49,000,000,000 bytes on a remote with the default limit, on a replica whose spool
  budget is 1 GiB, is admitted (R-STOR-118); the stub announces that `Content-Length`, streams 128 KiB, twice the tail a remote withholds
  until the body is verified, and stops: the client receives bytes and its connection is cut, nothing is stored, the budget is free again.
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
`**` across segments; at most 64 patterns of at most 256 characters). The background download's bounds are R-REPO-065's: 1,000 files and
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
| `hf` and `huggingface_hub` (transformers, diffusers, vLLM, SGLang, mlx_lm, TGI) | `export HF_ENDPOINT=<repo URL>` and `export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" \| tr -d _)"`; `hf download <org>/<name>` |
| Python | the same variables, then `snapshot_download("<org>/<name>")` or `AutoModel.from_pretrained("<org>/<name>")` |
| llama.cpp | `export MODEL_ENDPOINT=<repo URL>` and the same `HF_TOKEN`; `llama-cli -hf <org>/<name>` |

`HF_TOKEN` is the token in the Hub's spelling, made in the shell from `QUADER_TOKEN` (`printf` and `tr` work in sh, bash and zsh alike):
llama.cpp drops a token in another form, and the guide's sign-in section says so in one sentence.

The guide (R-API-053) names the clients, the snippets, that desktop apps which ignore `HF_ENDPOINT` cannot use Quader
([H-2924](#h-2924--desktop-apps-that-ignore-hf_endpoint-cannot-use-quader)), that files over 50 GB need Xet, which Quader does not offer
([H-2921](#h-2921--files-over-50-gb-are-out-of-reach-for-huggingface_hub)), and, under troubleshooting,
`HF_HUB_DOWNLOAD_TIMEOUT` for a download that waits behind another client's fetch (H-2927).

Acceptance criteria: kit check 8 (templates and guide); `TestR_API_053_EveryFormatNamesItsClients` names `hf` and `llama.cpp`; the e2e
clients run the snippets as rendered (R-HF-017).

### R-HF-014 · Screens
Priority: **P2** · Covers: PKG-HF-001, PKG-HF-012

Status: **Built** (HF-4): the creation form's token and largest file ([upstream-settings.ts](../../../web/src/app/features/repositories/upstream-settings.ts),
[upstream-words.ts](../../../web/src/app/features/repositories/upstream/upstream-words.ts)); the data of the screens from the stored documents
([screens.go](../../../internal/formats/huggingface/screens.go), the store's `Documents`); the commits' refs and declared size behind
`include=refs` and `include=declaredSize` of the version list; the model page ([model-commit.ts](../../../web/src/app/views/packages/model-commit.ts))
and the commit's files ([model-files.ts](../../../web/src/app/views/packages/model-files.ts)); the read of a model's background downloads
([model-downloads.ts](../../../web/src/app/features/packages/model-downloads.ts)). The naming of a commit (UI-HASH): the ref and the date
recorded at the first file ([hooks.go](../../../internal/formats/huggingface/hooks.go) `OnCommit`, `origin` of screens.go, Q-HF-42), the
names of [commit-name.ts](../../../web/src/app/views/packages/commit-name.ts) and the checksums button of
[hash-details.ts](../../../web/src/app/shared/ui/hash-details.ts). The latest commit (Q-HF-53): `ViewLatest` of
[view.go](../../../internal/formats/huggingface/view.go) over the port's `LatestFacts`, one statement for a page's models, and the
replica's cache of stored documents (Q-HF-54); integration `TestR_HF_014_AModelsLatestIsTheCommitItsDefaultBranchNames`. The order of
the commits (HF-SORT, Q-HF-55): the column **Committed** and its key in [package-versions-model.ts](../../../web/src/app/views/packages/package-versions-model.ts),
`newestCommitsFirst` of [commit-name.ts](../../../web/src/app/views/packages/commit-name.ts) for an opened model. Unit `TestR_HF_014_*`; the web unit tests of
`package-detail.spec.ts`, `package-version.spec.ts`, `upstream-settings.spec.ts`, `package-versions-model.spec.ts`, `model-files.spec.ts`
and `commit-name.spec.ts`; the renders `new-huggingface-remote`, `setup-huggingface`, `repository-huggingface`, `package-huggingface-versions`,
`package-version-huggingface-files`, `package-version-huggingface-held`, `package-version-huggingface-details`,
`package-version-huggingface-card` and `package-version-huggingface-former` against the seed's stub of the Hub
([models.ts](../../../web/e2e/renders/models.ts): a branch that moved and a commit fetched by its hash beside the three named ones). The
model card on both pages is R-HF-018's (HF-7).

By the owner's product rules ("simple by default, details on demand", 2026-11-12, [R-UI-067](../api-and-ui.md#r-ui-067--three-kinds-of-user-the-plain-user-the-power-user-and-the-administrator)):

- **Creation.** "New Hugging Face repository" offers the class remote; the preset **Hugging Face** is the one-click upstream with
  `https://huggingface.co/` in the field, the connection test beside it, and an optional **Hub access token** (for private and gated
  models). The advanced settings hold `limits.maxArtifactBytes` (a field for eleven digits, `50000000000` in it), `downloadFiles` and the
  cache periods.
- **A commit is named as a person knows it, never by its hash** ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail)):
  by the branches and tags that resolve to it now (`main, v1.0`; [Q-HF-40](#q-hf-40--the-refs-of-a-commit-are-read-from-the-stored-model-infos-and-refs));
  one no ref names any more by the ref it was stored through ("formerly main",
  [Q-HF-42](#q-hf-42--the-ref-a-commit-was-stored-through-and-its-date-are-recorded-on-its-version)); one a client named by its hash
  alone by the upstream's date of the commit ("Commit of 3 Dec 2026, 10:00"); the date is the `lastModified` of a stored model info
  that names it, recorded with the ref when the commit's first file is stored, without a request upstream.

  | The commit | Its name |
  |---|---|
  | `main` and `v1.0` resolve to it | main, v1.0 |
  | stored through `main`, which names another commit now | formerly main |
  | fetched by its hash, model info of 3 Dec 2026 10:00 | Commit of 3 Dec 2026, 10:00 |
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
- **The order of the commits** ([Q-HF-55](#q-hf-55--a-models-commits-are-listed-newest-first-by-their-date-never-by-their-hash)): the
  model page and a model opened in a repository's content list the commits newest first by the upstream's date (`committedAt`), shown in
  the column **Committed**; the column **Commit** sorts nothing, since the server's order of the versions is the hashes'. A list whose
  commits carry no date (the Bastion's) has no column **Committed** and opens on **Fetched**, newest first.

  | Column | Holds | Sorts |
  |---|---|---|
  | **Commit** | the commit's name and the size held | nothing |
  | **Committed** | the upstream's date; none where the remote recorded none | newest first by default; an undated commit as the oldest, of two the one stored later first |
  | **Fetched** | when the remote stored the commit; beside **Committed** no column below 64 rem, a line of each stacked row | both ways |
- **Version page**: opens on the tab **Model card** when the commit holds one (R-HF-018), its licence, base model and task on the facts
  line (R-HF-019); the heading and the breadcrumb name the commit by its name; the commit's hash, with its copy action, is a fact of the
  tab **Details**; the address keeps the hash. The tab **Files** lists the commit's files from its listing, each with path, size and
  whether it is stored, its digest (a large file's SHA-256, a small file's git blob ID) in the file's details; a file not stored is
  listed, not linked. The page lists the first 1,000 files by path and says how many the listing names
  ([Q-HF-39](#q-hf-39--a-commits-page-lists-the-first-1000-files-of-its-listing)).
- Both pages read only what the remote stored (the model infos, the refs and the listings): opening them sends no request upstream.
- The page shows what it loads with the owner's spinner and reads itself again while a background download of the model runs
  (R-UI-213, R-UI-217; [Q-HF-41](#q-hf-41--a-models-pages-learn-of-its-background-download-from-the-remotes-queue)).
- The creation form's largest file is the field every remote has in its **Upstream details**
  ([Q-UI-1950](../api-and-ui.md#q-ui-1950--the-largest-file-of-a-remote-is-a-field-of-its-upstream-details-in-every-format)): for this
  format it holds `50000000000`.

Acceptance criteria: render tests of the creation form, the model page and the version page in both schemes, wide and narrow, with a
model of three commits and 20 files (renders, within the budget of 12 pairs, R-HF-017).

### R-HF-015 · Replicas, backups, audit and metrics
Priority: **P2** · Covers: quader-only

Status: **Built** (HF-12): the purger `huggingface-remote` ([internal/backup/fixup/huggingface.go](../../../internal/backup/fixup/huggingface.go)),
which empties a remote's items and cache entries; the replica's cache of listings is a registered cache (R-ARCH-018, R-ARCH-032). The
upstream catalogue's search answers with the hint `huggingFace` (ADR-360).

The format adds nothing of its own: its state is items and cache entries, so it runs on n replicas, through a drain and without Valkey
as every remote does (R-REPO-026); a restore without the remote caches empties it through its purger (R-BAK-008); its fills write the
populate event of R-AUTHZ-029 and count in the engine's metrics with `format="huggingface"`.

Acceptance criteria: `TestR_BAK_008_TheFormatsRegisterTheirPurgers` (unit).

### R-HF-016 · Limits for untrusted content
Priority: **P2** · Covers: quader-only

Status: **Built** (HF-12): the bounds of [listing.go](../../../internal/formats/huggingface/listing.go) and the form of `paths-info`;
unit `TestR_HF_005_*`, the kit's crafted inputs.

The upstream's documents are untrusted (R-ARCH-028):

| Bound | Default | Where |
|---|---|---|
| Model info, refs | 16 MiB | remote fill |
| A commit's listing: entries / bytes / upstream pages | 100,000 / 64 MiB / 1,000 | R-HF-005 |
| A path / an `oid` / an `lfs.oid` | 1,024 bytes / 40 hex / 64 hex | R-HF-005 |
| A size | 0 to 2^53 − 1 | R-HF-005 |
| A form of `paths-info`: paths | 1,000 | R-HF-005 |

A bound an upstream document crosses answers 502 and stores nothing. The kit's crafted-input corpus adds: a listing with `..` in a path,
a duplicate path, an `oid` of the wrong length, a negative size, a `sha` that is no commit, and a tree page whose `Link` points to
another host (refused: pages are fetched only from the upstream's origin).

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
unit `TestR_HF_018_*`, `TestR_CUR_028_TheCardOfAModelTheRemoteDoesNotHoldIsReadAtItsCommit`; integration
`TestR_HF_018_AModelCardIsHeldWithItsCommit`; the web unit tests of `package-detail.spec.ts` and `package-version.spec.ts`; the render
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
  (R-AUTHZ-034), the file `README.md` through `resolve` an artifact.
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

The front matter is untrusted (R-ARCH-028): it is decoded into a node tree and walked, never into values. A front matter above 64 KiB or
10,000 nodes, with an anchor, an alias, an explicit tag or a merge key, or that is no mapping gives no facts; a value is a printable text
of at most 256 bytes, a list keeps its first 16. The facts are no wiki content: every reader of the version sees them.

Acceptance criteria: unit `TestR_HF_019_TheFactsOfAFrontMatter` (scalars and lists, `license_name`, a duplicate key, the refusals above);
the integration case of R-HF-018 reads the three facts of the stub's card; the web unit test of `package-version.spec.ts`.

## Test plan

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit (`internal/formats/huggingface`) | grammar, routes, listing merge and filtering, `HEAD` headers, git blob digest, error mapping, probes, the card's front matter and facts | JSON fixtures of a few KB; two recorded cards of 4.9 and 17 KB | 50 package seconds |
| Kit (`formattest.Run`, `FuzzMatch`) | the checks of R-ARCH-010 with the format's fixtures: routes, catalogue (check 22), held (check 24), error shape (check 19) | fixtures | 0.5 |
| Integration (`test/integration/huggingfaceremote`, shard c) | R-HF-001, R-HF-004 to R-HF-011, R-HF-018 against the stack and `hfstub` in process | bytes to KB; one declared size of 49 GB, 128 KiB streamed | 80; 15 measured [V] |
| e2e (`e2e (huggingface)`) | `hf download` (snapshot and one file, a second run from the client's cache), llama.cpp `-hf` of a GGUF, each on a private remote with the snippet's `HF_TOKEN` | four files of 1.5 KB, one GGUF of 112 bytes | the set 9 to 10 s, the step 1 to 2 minutes, the leg 3.8 to 4.7 minutes locally [V]; the leg about 9 minutes in CI and in the nightly [I] |
| Renders | creation form, model page, version page with its card, setup | one model of three commits | 40 tests |

The plan states each package's share and what it adds to every leg.

## Catalog coverage

| Entry | Priority | L1 |
|---|---|---|
| PKG-HF-001 | P2 | the class `remote` (R-HF-001); `local` and `virtual` in L3 |
| PKG-HF-002 | P2 | R-HF-001 |
| PKG-HF-003 | P2 | R-HF-009 |
| PKG-HF-004 | P2 | R-HF-002 |
| PKG-HF-005 | P2 | L3 (uploads need the class `local`; with `hf_xet` installed they need Xet) |
| PKG-HF-006 | P2 | R-HF-003 to R-HF-005, R-HF-012 |
| PKG-HF-007 | P2 | R-HF-006, R-HF-007, R-HF-011 |
| PKG-HF-008 | P2 | R-HF-013, without the catalog's timeouts (Q-HF-13) |
| PKG-HF-009 | P2 | R-HF-002: storage by commit |
| PKG-HF-010, PKG-HF-011 | Later | not offered: another product's older layout; Quader has no such content to import |
| PKG-HF-012 | P2 | R-HF-001, R-HF-004, R-HF-011; any Hub-compatible upstream, not `huggingface.co` alone |
| PKG-HF-013 | P2 | R-HF-009 |
| PKG-HF-014 | P2 | L3 (the class `virtual`) |
| PKG-HF-015 | P2 | L3: Quader sends no Xet signal (R-HF-008) |
| PKG-HF-016 | P2 | not offered: the catalog's companion tool is another product's |
| PKG-HF-017 | P2 | [malware-scanning.md](../malware-scanning.md) R-MAL-044: a model check of Quader's own whose verdict counts under the switch (Q-HF-16) |
| PKG-HF-018 | P2 | R-HF-003 (the read endpoints) |

## Changes to other pages

Made in this change: R-REPO-078, Q-REPO-510 to Q-REPO-513, H-2927 and H-2928 ([repositories-and-proxy.md](../repositories-and-proxy.md)),
R-STOR-114, Q-STOR-700, Q-STOR-701 and H-2926 ([storage.md](../storage.md)), H-2929 ([malware-scanning.md](../malware-scanning.md)), the
row and the protocol line of this page in [spec/README.md](../README.md). Made by the packages that build L1 (the plan's checklist): the
format's row in R-OPS-049's table, in R-REPO-062's preset table and R-REPO-066's list of presets, in R-REPO-065's probe table, in
R-SIG-063's table, R-ARCH-003's tree line, and the catalog fact `DefaultMaxArtifactBytes` beside `DefaultMetadataTTLSeconds` (Q-HF-11).

## Deferred

L3 of block L: the classes `local` (uploads by LFS with `HF_HUB_DISABLE_XET=1`, or Xet) and `virtual`; datasets (`datasets/…`,
`api/datasets/…`); Xet for downloads over 50 GB. Ollama's view of the Hub (`hf.co/{org}/{name}:{quant}`) is not this format's: it is an
Ollama remote of the preset `huggingface-gguf` ([formats/ollama.md](ollama.md) R-OLL-014, Q-HF-59). Later: a link of an unchanged file of a new commit to the stored one by its SHA-256 (Q-HF-6).

## Security notes

- The remote's Hub token is a read token of one account; every reader of the remote reads what that account may, a gated model that
  account accepted included: once a file is stored, Quader's permissions alone decide who reads it (R-HF-009, Q-HF-15).
- No client credential leaves Quader: Quader never redirects a client, and the upstream's token never reaches the CDN (R-HF-009).
- A Quader token in the Hub's spelling (`hf_qdr…`) is the same secret as the token: it opens what the token opens, on this format's
  routes only, and a Hub-style secret scanner flags it as a Hub token; the scanner pattern of R-AUTH-022 names both spellings (Q-HF-49).
- Every file is verified against its commit's listing before a client receives its last byte (R-HF-007); the listing itself is trusted
  as the upstream sent it over TLS, as every remote's metadata is (R-REPO-041).
- A model card is the upstream's content: its body goes through the README renderer and sanitizer, its front matter is walked as a
  bounded node tree without anchors, aliases or tags, and only three short facts leave it (R-HF-018, R-HF-019).
- Weight files in pickle form can carry code that runs when they are loaded; the model check of the malware scanning reads every
  import and finds one that is malicious: one that runs a program or code, unpickles a further pickle, opens the network or touches the
  file system ([R-MAL-044](../malware-scanning.md#r-mal-044--the-model-check-a-pickles-imports-the-headers-of-safetensors-and-gguf)). A
  training checkpoint's own classes (transformers' `TrainingArguments`, a scikit-learn estimator) are no malware: they are shown as the
  verdict's detail.

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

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

### Q-HF-8 · A commit's listing is fetched whole, stored once and served in one page

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) All pages merged into one document, served in one page (chosen) | `tree` and `paths-info` answered from it | llama.cpp reads only the first page and finds its file in a large repository; one document per commit | A repository of many files costs memory once (bounded, R-HF-016) |
| (b) Pages stored and served as the upstream pages them | `Link` rewritten to Quader | Mirrors the Hub | llama.cpp misses files beyond page one; the cursor is the Hub's |

**Choice:** (a).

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

**Applied in the spec:** R-HF-009, R-HF-010, [Deferred](#deferred).

### Q-HF-16 · A model file is checked by a check of Quader's own, whose verdict counts

Status: **Decided by the owner on 2026-12-10** (the plan's question 1, his choice of the recommended option).

ClamAV does not open a weight file above `malware.scanner.max_file_size` (1 GiB) and does not scan one above `malware.max_size` (4 GiB),
so under **Only checked artifacts can be downloaded** a remote of models does not work; and it does not read the one way a weight file
carries code, a pickle that imports functions it calls on load (H-2929 of [malware-scanning.md](../malware-scanning.md), closed).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) ClamAV alone | Large files released by hand under the switch | Nothing to build | The switch and model remotes exclude each other; pickles served unread |
| (b) A model check of Quader's own whose verdict counts (chosen) | safetensors and GGUF: the header read and bounded, no code possible; a pickle (`.bin`, `.pt`, `.ckpt`, `.pkl`, PyTorch's zip): its opcodes walked once as a stream, every import named, `malicious` for one outside a list of what weights need (since 2026-12-11 for a malicious one, Q-MAL-147); ClamAV still scans what it can | Reads what makes a model file dangerous; the switch works for models; one pass, no memory of the file's size | A verdict that is not ClamAV's; the list of allowed imports needs care |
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
`export HF_TOKEN="hf_$(printf %s "${QUADER_TOKEN}" | tr -d _)"`.

**Applied in the spec:** R-HF-009, R-HF-013, H-3068; [R-AUTH-001](../identity-and-authentication.md#r-auth-001--credential-sources-and-precedence),
[R-AUTH-022](../identity-and-authentication.md#r-auth-022--token-types-and-format), [R-BAS-019](../bastion.md#r-bas-019--credentials-at-the-bastion).

### Q-HF-53 · A model's latest commit is the one its default branch names

Status: **Decided by the development agent on 2026-12-11**, building HF-LATEST; it stands until the owner objects.

The lists, the model's page and its Latest named the highest hash the latest commit
([H-3073](../api-and-ui.md#h-3073--a-models-latest-commit-is-the-highest-hash-not-the-default-branchs)): a commit no ref names any more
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

## What this does not cover

### H-2921 · Files over 50 GB are out of reach for `huggingface_hub`

Stage: `resolve` (R-HF-008, R-HF-011). The client refuses a plain-HTTP download over 50,000,000,000 bytes and asks for Xet, which Quader
does not offer (Q-HF-4). Live once L1 is built. What makes it real: a model file above 50 GB (the Hub allows up to 500 GB a file); most
GGUF repositories split at 50 GB.

### H-2923 · A branch that moves between a client's `HEAD` and its `GET` serves the new commit's file

Stage: R-HF-004, R-HF-006. `huggingface_hub` sends its `GET` to the revision it named in the `HEAD`; when the stored model info of that
branch expires between the two and the upstream moved the branch, the `GET` serves the new commit's file, whose size the client checks
against the `HEAD`'s and refuses. Live once L1 is built; the window is the milliseconds between the two requests at the end of a 600 s
period. What makes it real: a push to `main` while a client downloads it; the client's retry succeeds.

### H-2924 · Desktop apps that ignore `HF_ENDPOINT` cannot use Quader

Stage: client setup (R-HF-013). LM Studio, Jan and GPT4All take no endpoint variable ([llm-models.md](../../projektplan/llm-models.md) §3.2, §5). Live. What makes it real: a team
that runs those apps; they can sideload a file downloaded through Quader.

### H-2930 · An anonymous remote shares the Hub's limit of one address

Stage: the upstream (R-HF-009, Q-HF-5). Without a token the Hub limits by address: 500 API requests and 3,000 `resolve` requests per five
minutes (§2.5), for every user of the installation together. Live once L1 is built for a remote without a token. What makes it real: many
cold models at once; a free account's token doubles the API limit.

### H-3067 · The model info of the default branch and that of `main` can name two commits

**Closed on 2026-12-11** by HF-3 (R-HF-004): a request without a revision reads the stored model info of `main`, the document a
`resolve/main/…`, a `tree/main` and `snapshot_download()` read, so the model info, a file and a snapshot by `main` name one commit
(unit `TestR_HF_004_TheDefaultBranchNamesOneCommitWhateverTheClientAsks`). What remains: the refs (`api/models/{id}/refs`) are a document
of their own with the same period, and llama.cpp resolves `main` by them; for up to one period after a push llama.cpp can fetch the commit
before it while `hf` fetches the one after, each download consistent in itself. Live for a model that two kinds of client read.

### H-3068 · llama.cpp sends no Quader token, so it reads only a public repository

**Closed on 2026-12-11** by HF-TOK ([Q-HF-49](#q-hf-49--a-quader-token-in-the-hubs-spelling-on-every-route-of-the-format), ADR-368):
every route of the format reads a Quader token in the Hub's spelling `hf_qdr<type><rest>`, which passes llama.cpp's form check, and the
snippets write `HF_TOKEN` in it; llama.cpp downloads from a private remote (e2e `TestHuggingFace_R_HF_006_LlamaCppDownloadsAGGUFIntoItsCache`,
integration `TestR_HF_009_APrivateRemoteReadsATokenInTheHubsSpelling`). What remains: a user who writes `HF_TOKEN` by hand with the token
as Quader issued it gets llama.cpp's warning and a 401, which the troubleshooting table's `401` row answers.
