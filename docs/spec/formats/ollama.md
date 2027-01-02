# Ollama model registries

Status: built on 2026-12-12 (block L of [FULL.md](../../projektplan/FULL.md#l--local-llm-models-first-after-the-beta-features), row
L2): local, remote and virtual repositories on a bound host, the Ollama key, deletion and restore, the screens and setup, and the real
client's e2e set. Each requirement names the package that built it.

This page specifies how Quader serves Ollama: the format `ollama` with the classes `local`, `remote` and `virtual`; how an Ollama
client reaches a repository through a host bound to it; the token handshake that Ollama signs with its ed25519 key; how a blob is
answered so that Ollama's sixteen ranges of one URL read a private model; how models of any size are pushed and fetched; the remotes of
`registry.ollama.ai` and of Hugging Face's Ollama view; what the scans do with a model; the screens, the setup and the tests.
Mechanisms shared by all formats are owned by other pages and only refined here:

| Topic | Owner |
|---|---|
| A host bound to a repository, the `/v2/` of a format other than the registry root's, the download grant | [endpoints.md](../endpoints.md) (R-EP-006, R-EP-021, R-EP-022, R-EP-023) |
| The token service `/v2/_token`, registry tokens, the enforcement point below `/v2/` | [formats/oci.md](oci.md) (R-OCI-003 to R-OCI-005, R-OCI-043) |
| The Ollama key as a credential and the signed token request | [identity-and-authentication.md](../identity-and-authentication.md) (R-AUTH-049, R-AUTH-050) |
| Upload sessions and their bound, the spool, a large fill staged | [storage.md](../storage.md) (R-STOR-004, R-STOR-011, R-STOR-114, R-STOR-117, R-STOR-118) |
| Remote request path, flights, the withheld tail, redirects, presets, probes | [repositories-and-proxy.md](../repositories-and-proxy.md) (R-REPO-024 to R-REPO-029, R-REPO-039 to R-REPO-041, R-REPO-062, R-REPO-065, R-REPO-078) |
| The malware gate, the model check | [malware-scanning.md](../malware-scanning.md) (R-MAL-013, R-MAL-044, R-MAL-045) |
| The user's Ollama keys | [api-and-ui.md](../api-and-ui.md) (R-UI-284) |
| Format contract, kit, untrusted input | [architecture.md](../architecture.md) (R-ARCH-008, R-ARCH-010, R-ARCH-028) |

Covers: no catalog entry names Ollama, so every requirement covers `quader-only`.

External references, normative wherever this page does not say otherwise: Ollama's source at `github.com/ollama/ollama`, commit
`7a22a0ed3551e2183c077b251232c9b274753b02` of 2026-12-11 (after the release v0.40.22): [types/model/name.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/types/model/name.go),
[server/images.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/server/images.go),
[server/download.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/server/download.go),
[server/upload.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/server/upload.go),
[server/auth.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/server/auth.go),
[auth/auth.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/auth/auth.go),
[transfer/](https://github.com/ollama/ollama/tree/7a22a0ed3551e2183c077b251232c9b274753b02/transfer),
[manifest/](https://github.com/ollama/ollama/tree/7a22a0ed3551e2183c077b251232c9b274753b02/manifest),
[types/model/config.go](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/types/model/config.go),
[docs/faq.mdx](https://github.com/ollama/ollama/blob/7a22a0ed3551e2183c077b251232c9b274753b02/docs/faq.mdx); Hugging Face's
[Ollama page](https://huggingface.co/docs/hub/ollama).

## Conventions on this page

| Placeholder | Meaning |
|---|---|
| `<host>` | A host that the endpoint's `host_roots` binds to the Ollama repository (R-EP-006); `ollama.quader.example.com` (# example) |
| `<base>` | Quader's response base URL on that host, `https://<host>` |
| `<p>/<r>` | The project key and the repository key |
| `<root>` | `/v2/` on `<host>`; `/api/ollama/<p>/<r>/v2/` by path, which tools and tests use and no Ollama client can (Q-OLL-2) |
| `<name>` | A model's name in the repository, `<namespace>/<model>` (`library/llama3.2`, `bartowski/smollm2-135m-instruct-gguf`) |

Tags: [V-code] read in Ollama's source at the commit above; [V-live] one request to the public endpoint on 2026-12-11; [V-doc] read in
Ollama's documentation at the commit above; [V-e2e] seen by the e2e set (R-OLL-021) with the release v0.40.22; [I] inferred; [NV] not
verified.

## Client behaviour this page relies on

| Fact | Tag | Used by |
|---|---|---|
| A model's name is `[scheme://]host/namespace/model[:tag]`: the host 1 to 350 characters without `/`, the namespace 1 to 80 of `[A-Za-z0-9_-]` without `.`, model and tag 1 to 80 of `[A-Za-z0-9_.-]`, each starting with a letter, digit or `_`; defaults `registry.ollama.ai`, `library`, `latest`. Names compare without case (`EqualFold`) | [V-code] `ParseNameBare`, `isValidPart` | R-OLL-002 |
| Ollama has no registry or mirror setting: the host in a model's name is the only address, and the registry API's root is fixed at `/v2/` | [V-code] envconfig; [V-doc] | R-OLL-001 |
| The manifest pull is `GET /v2/<ns>/<model>/manifests/<tag>` with `Accept: application/vnd.ollama.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json`; the body is read whole, the digest computed from it, `Docker-Content-Digest` not read; 404 is "file does not exist", any other status from 400 up is printed as `<status>: <body>` | [V-code] `pullModelManifest`, `makeRequestWithRetry` | R-OLL-003, R-OLL-004 |
| On a 401 the client reads `realm`, `service` and `scope` of `WWW-Authenticate: Bearer …`, refuses a realm whose host (with port) is not the request's, and sends `GET <realm>?nonce&scope&service&ts` (query sorted) with `Authorization: <base64 SSH public key>:<base64 ed25519 signature>` over `GET,<that URL>,<base64(hex(sha256("")))>`, signed with `~/.ollama/id_ed25519` of the server process; it reads `{"token":…}` and repeats the request once with `Bearer` | [V-code] `server/auth.go`, `auth.Sign` | R-OLL-006 |
| Ollama sends no Basic credential and no token of its own: the only credential it can present is its key's signature | [V-code] `makeRequest` (Basic only from `Username`/`Password`, which nothing sets) | R-OLL-006 |
| A GGUF blob is pulled by `HEAD` (its `Content-Length`), one discovery `GET` with `Bearer` (30 s, same-origin redirects followed; the final answer must be 200 or 3xx and carry `Location`; a 200's body is closed unread), then up to 16 parallel `GET`s with `Range: bytes=a-b` of 100 MB to 1,000 MB each to that `Location`, **without `Authorization`**, reused for every part and every retry; a part stalled for 30 s is retried without limit; the SHA-256 is checked at the end | [V-code] `server/download.go` | R-OLL-007 |
| The discovery's `Location` and every part are checked by the public-address rule: the target must resolve to public addresses unless it is one of `ollama.com`, `ollama.ai`, `hf.co`, `huggingface.co`, `cloudflarestorage.com` (or below), an `HTTPS_PROXY` of the server process applies to it, or `--insecure` is given; the registry's own host is not exempt. `--insecure` also makes the registry `http://` | [V-code] `transfer.ValidateRedirectTarget`, `NewRedirectClient`; proxies since 2026-10-16 (#19065) | R-OLL-019 |
| A tensor model's blob (and a model list's child and the config of a `requires` check) goes through `transfer`: a `GET` that drains a 200's body and keeps the URL, or follows a same-host 3xx, then a `GET` with `Bearer` (same host only) and `Range: bytes=n-` to resume; a target on another host passes the public-address rule | [V-code] `transfer/download.go` `resolve` | R-OLL-007, [H-3111](#h-3111--a-tensor-models-blob-is-read-twice) |
| A model list `application/vnd.ollama.manifest.list.v2+json` names children `{mediaType, digest, runner, format}` without `size` (runners `mlx`, `llamacpp`, `ggml`); the client picks one and fetches it **as a blob** (`HEAD` then `GET` of `/blobs/<digest>`) | [V-code] `manifest/manifest.go`, `pullSelectedManifest` | R-OLL-004 |
| A GGUF push: `HEAD` of each blob (404 uploads); `POST /blobs/uploads/` (with `?mount=<digest>&from=<ns>/<model>` when the layer has `from`), 201 mounted, else `Docker-Upload-Location` or `Location`; `PATCH` parts of 100 MB to 1 GB with `Content-Range: <start>-<end>` (no `bytes=`) and `X-Redirect-Uploads: 1`, serial unless the server answers 307; `PUT ?digest=<d>&etag=<md5>-<n>` with no body; then `PUT /manifests/<tag>` | [V-code] `server/upload.go` | R-OLL-008, R-OLL-009 |
| `ollama pull` keeps the manifest it was served, its original bytes, as a blob under their own digest and lists that blob as one more layer in the manifest file it writes for the model; `ollama push` sends the original bytes back unchanged, so a pushed tag is the pulled manifest | [V-e2e] `olWrote` of the set | R-OLL-009, R-OLL-021 |
| A tensor push: `POST /blobs/uploads/?digest=<d>` with no body, `X-Redirect-Uploads: 2` and `X-Content-Length`; 201 means stored, 202 with a location opens a session; an optional `X-Direct-Upload-URL`; `PATCH` parts, a bodyless `PUT ?digest=`; a list is pushed after its children, which go up as blobs, with `Content-Type: application/vnd.ollama.manifest.list.v2+json` | [V-code] `transfer/upload.go` | R-OLL-008, R-OLL-009 |
| A manifest is `application/vnd.docker.distribution.manifest.v2+json` with a config `application/vnd.docker.container.image.v1+json` and layers `application/vnd.ollama.image.{model, projector, adapter, embed, template, system, license, params, messages, tensor, json, draft}` (and the older `prompt`), each layer with optional `from` and `name`, the manifest with optional `runner` and `format`. The config holds `model_format`, `model_family`, `model_families`, `model_type` (shown as the parameter size), `file_type` (the quantisation), `capabilities`, `context_length`, `requires`, `renderer`, `parser` and others | [V-code] `manifest/`, `types/model/config.go` | R-OLL-004, R-OLL-018 |
| `registry.ollama.ai` answers a manifest to a client that is not Ollama with 200, `application/vnd.docker.distribution.manifest.v2+json`, no `Docker-Content-Digest`, `Vary: Accept, User-Agent`; to an Ollama `User-Agent` with 401 `Bearer realm="https://registry.ollama.ai/v2/token",service="ollama",scope="-"`. `/v2/`, `tags/list` and `_catalog` answer 404; an unknown model or tag 404 `{"errors":[{"code":"MANIFEST_UNKNOWN",…}]}`; a blob `HEAD` 200 with `Content-Length`, its `GET` 307 to Cloudflare R2 with `X-Amz-Expires=86400`. The largest single blobs read: `deepseek-r1:671b` 404,430,186,848 bytes, `llama3.1:405b` 243,069,610,720, `gpt-oss:120b` 65,369,800,832, `llama3.3:70b` 42,520,398,528, `qwen3:32b` 20,201,240,160; all six manifests read were plain manifests, none a list | [V-live] | R-OLL-011 to R-OLL-013 |
| `hf.co/v2/…` answers 307 to `huggingface.co/v2/…`; there a manifest answers 200 with `Content-Type: application/json; charset=utf-8` and `mediaType` in the document; the GGUF layer's digest is the file's LFS SHA-256 and its blob answers 307 to `/<org>/<repo>/resolve/main/<file>.gguf`, then 302 to the CDN; generated blobs (config, template, params) answer 200 with the body and `Location: ?__sign=<token>`; a name in another case answers 307 to the canonical case; a private repository challenges with a realm on another host, which Ollama refuses (issue #15661, open) | [V-live]; [V-doc] the Hub's Ollama page | R-OLL-014 |
| The server's public key: `~/.ollama/id_ed25519.pub` (macOS), `/usr/share/ollama/.ollama/id_ed25519.pub` (Linux service), `C:\Users\<username>\.ollama\id_ed25519.pub` (Windows); a server variable is set with `launchctl setenv`, `systemctl edit ollama.service` or the user's environment; `HTTPS_PROXY` is the documented proxy variable | [V-doc] `docs/faq.mdx` | R-OLL-019 |

## Requirements

### R-OLL-001 · The format `ollama`, its classes and where a client reaches a repository
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1, OL-3, OL-2, OL-4): [internal/formats/ollama](../../../internal/formats/ollama) registered by
`internal/formats/all` with the classes `local`, `remote` and `virtual` (Q-OLL-18), `ollama` among `FormatName`, `LocalFormatName`,
`RemoteFormatName` and `VirtualFormatName` of the API, the two presets, the default artifact limit, `DownloadUnitImage`, `NoSignatures`, no runtimes, no dependencies and no version
line; `BoundRegistry` (OL-2) on the bound `/v2/` of OL-P1, integration `TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost`
([bound_test.go](../../../test/integration/ollamalocal/bound_test.go)).

Quader MUST offer the format `ollama` with the classes `local`, `remote` and `virtual` (Q-OLL-1, Q-OLL-4). Its client is Ollama (`ollama
pull`, `ollama push`, and every program that asks an Ollama server to pull).

| Fact | Value |
|---|---|
| ID, display name, layout | `ollama`, `Ollama`, `ollama` |
| Classes | `local`, `remote`, `virtual` |
| Protocol base path | `/api/ollama/{project}/{key}/`: the routes of R-OLL-003 below `v2/`, for tools and tests |
| The client's address | `<host>`: `/v2/` on a host bound to the repository (`catalog.Facts.BoundRegistry`, [endpoints.md](../endpoints.md) R-EP-022); a model is `<host>/<namespace>/<model>:<tag>` (Q-OLL-2) |
| Upstream presets ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)) | Ollama (`ollama`, `https://registry.ollama.ai/`, the default); Hugging Face GGUF (`huggingface-gguf`, `https://huggingface.co/`); no extra hosts: R2 and the Hub's CDN, to which a blob is redirected, receive no credential (R-REPO-039); `ollama.com` is the Ollama preset's catalogue host, read for a lookup alone ([Q-OLL-65](#q-oll-65--a-lookup-by-name-lists-the-tags-ollamacom-shows-of-the-model)); the preset `ollama` carries Ollama's terms (the note `ollama`, confirmed when a remote of `registry.ollama.ai` is created or switched on) |
| Upstream test | probe path `v2/`, the base of the protocol, for a registry of no preset; each preset asks the manifest of a small model's `latest`, the first request of a pull: `v2/library/all-minilm/manifests/latest` at `registry.ollama.ai`, `v2/bartowski/SmolLM2-135M-Instruct-GGUF/manifests/latest` at Hugging Face ([Q-REPO-629](#q-repo-629--the-ollama-presets-test-asks-a-small-models-manifest)); a key is first used at a model that needs it |
| Artifact limit of a new remote | `limits.maxArtifactBytes` 161,061,273,600, 150 GiB, the session bound's default (`DefaultMaxArtifactBytes`, Q-OLL-11) |
| Pattern subject, package names | `name`: `<namespace>/<model>` in lower case (R-OLL-002) |
| Settings | none |
| What one download is | an image's: one tag pulled with its blobs (`DownloadUnitImage`, R-OLL-016) |
| Signatures | none (`formats.NoSignatures`: Ollama has no signature of a model; a manifest names its blobs by digest) |
| Vulnerability data, runtimes, dependencies, a version line | none: `not_covered`, `NoDependencies`, `NoVersionLine` (tags such as `70b-instruct-q4_K_M` have no major and minor) |
| `PassThrough` | `true` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a blob is answered from the remote engine's answer, so a remote may pass it through; a tag's manifest stays stored as metadata; kit check 32 passes a layer through |

- An Ollama client reaches a repository only through a bound host, because the name has one segment for a namespace and one for a
  model and no room for a project and a repository (Q-OLL-2). An administrator binds the host (`host_roots`, R-EP-006); the repository's
  setup screen names it, or says that none is bound yet and which value binds one (R-OLL-019).
- `<root>` by path serves the same routes with Quader's own credentials (R-AUTH-001), for `curl` and the tests; it has no token
  handshake and no grant (R-OLL-006, R-OLL-007).
- The format is no mode of the OCI format and shares none of its code: it stands on the platform's registry services that the OCI format's
  phase built and that are no format's (Q-OLL-1).

Acceptance criteria:

- `GET /api/v1/formats` lists `ollama` with its three classes, its two presets and `defaultMaxArtifactBytes` 161,061,273,600
  (integration area `ollamalocal`, OL-2).
- With `host_roots: {ollama.quader.test: team/ollama-local}`, `GET /v2/library/x/manifests/1` on `ollama.quader.test` reaches the format's
  manifest route with `team/ollama-local` fixed; on an unbound host the same path keeps its OCI meaning (`NAME_UNKNOWN`) (unit,
  `internal/api/dispatch`, OL-P1; integration `ollamalocal`, OL-2).

### R-OLL-002 · Names, tags and digests
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1): [names.go](../../../internal/formats/ollama/names.go); unit
`TestR_OLL_002_NamesTagsAndDigestsFollowOllamasGrammar`, `TestR_OLL_002_TwoSpellingsOfANameAreOneModel` and the kit's path cases. The
first spelling's property `ollama.name` joins with the screens that show it (OL-5).

- **Grammar.** A name is `<namespace>/<model>`; a namespace 1 to 80 characters of `[A-Za-z0-9_-]`, model and tag 1 to 80 of
  `[A-Za-z0-9_.-]`, each starting with a letter, a digit or `_`, as Ollama's `isValidPart` reads them. A digest is `sha256:<64 hex>`. A
  name, a tag or a digest outside the grammar answers 404 `NAME_UNKNOWN`, `MANIFEST_UNKNOWN` or `BLOB_UNKNOWN`, as Ollama asks for
  nothing else.
- **Case** (Q-OLL-3). Ollama compares names without case, so Quader does: `Names.Normalize` folds a name and a tag to lower case, and
  the package, the version, the items and the patterns use the folded form. The screens show the spelling the first push or fill
  wrote (the property `ollama.name`). A remote asks its upstream in the spelling of the request, so `huggingface.co` answers its
  canonical case without a redirect where the client wrote it.
- **Packages and versions.** A package is a name; a version is a tag (R-OLL-005). A manifest by digest that no tag names has no version
  row, as in the OCI format.

Acceptance criteria:

- Unit (`internal/formats/ollama`): the grammar against a table of Ollama's own cases (a namespace with `.`, a model of 81 characters,
  a tag starting with `-` refused); `Library/Llama3.2` and `library/llama3.2` normalize to one name.

### R-OLL-003 · The routes a repository answers, and its error shape
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1) by path: [format.go](../../../internal/formats/ollama/format.go),
[errors.go](../../../internal/formats/ollama/errors.go); kit `TestR_OLL_003_Conformance`, fuzz `FuzzR_ARCH_028_Match`; the blob's
`Location` of R-OLL-007 by OL-2.

Below `<root>` (relative paths, `<ref>` a tag or a digest):

| Method | Path | Kind | Action | Classes |
|---|---|---|---|---|
| `GET`, `HEAD` | `<name>/manifests/<ref>` | `Metadata` by tag, `Download` by digest | `read` | all |
| `PUT` | `<name>/manifests/<ref>` | `Upload` | `deploy`; a moved tag also `overwrite` | local, virtual (its deploy target) |
| `GET`, `HEAD` | `<name>/blobs/<digest>` | `Download` (`DownloadGrant`, R-OLL-007) | `read` | all |
| `POST` | `<name>/blobs/uploads/` (`?digest=`, `?mount=&from=`) | `Upload` | `deploy` | local, virtual |
| `PATCH` | `<name>/blobs/uploads/<session>` | `Upload` | `deploy` | local, virtual |
| `PUT` | `<name>/blobs/uploads/<session>?digest=<d>` | `Upload` | `deploy` | local, virtual |

- A pull is a read by a caller who may download the model. A read of a tag's manifest by a caller who is refused its content
  (`content:metadata-read` alone) is the read of a document: at the main installation it counts no download, lists no tag and
  starts no background download ([Q-AUTHZ-42960](../authorization.md#q-authz-42960--a-download-is-counted-for-a-caller-who-may-download-the-item); kit `TestR_OLL_003_AReaderOfMetadataReadsAManifestByItsTagAndPullsNothing`).
  A manifest that embeds a blob's content (`data`, other than `{}`) is refused to a caller who may not read that blob
  ([oci.md](oci.md#q-oci-47190--a-manifest-that-embeds-a-blobs-content-is-refused-by-its-tag-to-who-may-not-read-the-blob) Q-OCI-47190;
  kit `TestR_OLL_003_AManifestThatEmbedsABlobIsReadByWhoMayReadTheBlob`).
- There is no tags list, no catalog, no referrers and no `DELETE`: Ollama sends none of them, and `registry.ollama.ai` answers none
  [V-live]. Every other path below `<root>` answers 404 `NAME_UNKNOWN`. `/v2/`, `/v2/_catalog` and `/v2/_token` on a bound host stay the
  core's (R-OCI-003, [R-EP-022](../endpoints.md#r-ep-022--the-v2-of-a-host-bound-to-a-repository-of-a-format-that-declares-it)).
- **Error shape.** The registry's: `{"errors":[{"code":…,"message":…,"detail":null}]}` with the codes and statuses of R-OCI-008
  (`NAME_UNKNOWN`, `MANIFEST_UNKNOWN`, `BLOB_UNKNOWN`, `BLOB_UPLOAD_UNKNOWN`, `BLOB_UPLOAD_INVALID`, `MANIFEST_INVALID`,
  `MANIFEST_BLOB_UNKNOWN`, `DIGEST_INVALID`, `SIZE_INVALID`, `UNAUTHORIZED`, `DENIED`, `UNSUPPORTED`, `TOOMANYREQUESTS`, `UNAVAILABLE`).
  A push whose tag is outside the grammar answers 400 `MANIFEST_INVALID`, one whose digest is 400 `DIGEST_INVALID`; a read of either is
  the 404 of R-OLL-002. A quota refusal is 413 `SIZE_INVALID`, as a registry answers it. Ollama prints a refusal's body as it came, so the
  `message` is a sentence a person reads: the malware gate's text, the reason of a 413, the key that is not registered (R-OLL-006).
  A `404` of an item takes its code from the route, `MANIFEST_UNKNOWN` on a manifest route and `BLOB_UNKNOWN` on a blob route, with the
  message "The resource does not exist.", for a missing item and a hidden one alike (R-AUTHZ-016, Q-ARCH-1260).
- A manifest answer carries `Content-Type` (the stored media type), `Content-Length` and `Docker-Content-Digest`; a blob answer
  `Content-Type: application/octet-stream`, `Content-Length`, `Accept-Ranges: bytes`, `Docker-Content-Digest` and, on a `GET` without
  `Range` on the bound host, the `Location` of R-OLL-007.

Acceptance criteria:

- Kit (`formattest.Run`): the routes and their examples, the error shape (check 19), the fuzzed match.

### R-OLL-004 · Manifests and model lists
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1): [manifest.go](../../../internal/formats/ollama/manifest.go) and
[inspect.go](../../../internal/formats/ollama/inspect.go) (kit check 6); unit `TestR_OLL_004_TheReaderReadsTheRegistriesManifests`,
`TestR_OLL_004_AListNamesItsChildrenWithoutSizes`, `TestR_OLL_004_TheReaderRefusesWhatIsNotAManifest`, fuzz `FuzzR_OLL_004_Parse`.
A model of a layer per tensor (2026-12-20, package OLL-FACTS): unit `TestR_OLL_004_AModelOfALayerPerTensorIsTakenWhole` (a tenth of a
second; 1,531 layers of about 10 bytes, generated). The sizes (2026-12-23, package SRF-OLLAMA-1): `references` of
[references.go](../../../internal/formats/ollama/references.go), unit `TestR_OLL_004_TheSizesOfAModelNeverWrap`.

- **Types.** Accepted are `application/vnd.docker.distribution.manifest.v2+json` (a model) and
  `application/vnd.ollama.manifest.list.v2+json` (a list). Any other type answers 400 `MANIFEST_INVALID`. The document's `mediaType`,
  where present, must equal the type the request names (R-OLL-009) or that the remote read (R-OLL-012).
- **The reader** is the format's own, on the platform's bounded JSON reader for untrusted input (`internal/formats/untrusted`, R-ARCH-028),
  and as strict as R-OCI-013 step 3: one key twice, a key that differs only in case from one read, a document that is not UTF-8 or has data
  after its value, and a size that is no plain integer are `MANIFEST_INVALID`; unknown fields, `from`, `name`, `runner` and `format`
  are kept as they came. A body above 4 MiB answers 413 `SIZE_INVALID`; at most 10,000 layers or children
  ([Q-OLL-71](#q-oll-71--a-model-names-up-to-10000-layers-and-a-download-stores-them-all)), the children of at most 4,095 different
  models ([Q-OLL-82](#q-oll-82--what-a-model-list-names-together-is-bounded)).
- **Sizes.** One digest named with two sizes is `MANIFEST_INVALID`. A sum of declared sizes stops at the largest number and never turns
  negative, in a push, a lookup and the version list
  ([Q-OLL-84](#q-oll-84--one-digest-has-one-size-and-a-sum-of-sizes-stops-at-the-largest-number)).
- **A model** has `schemaVersion` 2, a `config` and `layers`, each descriptor a valid digest, a non-negative integer `size` and a media
  type in RFC 6838's form. Layer types are not restricted beyond that form: Ollama adds types (`draft`, `json`), and a stored model must
  pull with the client that pushed it.
- **A list** has `schemaVersion` 2 and `manifests`, each child a digest and a media type; a child has no `size`, and `runner` and
  `format` are kept (Q-OLL-8). A child is a manifest that the client fetches as a blob of the name.

Acceptance criteria:

- Unit: a recorded manifest of `registry.ollama.ai` and one of Hugging Face's view are read with their layers and `from`; a list without
  sizes is read; each strictness case of R-OCI-013 step 3 is refused; fuzz `FuzzManifest` on the reader.

### R-OLL-005 · Storage layout, packages and the format's tables
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1): [paths.go](../../../internal/formats/ollama/paths.go), [hooks.go](../../../internal/formats/ollama/hooks.go),
[hooks_remove.go](../../../internal/formats/ollama/hooks_remove.go), [internal/formatdata/ollama](../../../internal/formatdata/ollama),
migration [00240_ollama.sql](../../../internal/meta/postgres/migrations/00240_ollama.sql); unit
`TestR_OLL_005_RemovingTheLastTagRemovesTheModelAndKeepsASharedBlob`, `TestR_OLL_005_RemovingAListTakesItsChildrenAndTheirBlobs`, and the
trash can's cases in [trash_test.go](../../../internal/formats/ollama/trash_test.go).

| Item path | Content | Path kind |
|---|---|---|
| `<name>/_manifests/sha256:<hex>` | a model or a list, the bytes as pushed or fetched; `media_type` its type | `Content` |
| `<name>/_tags/<tag>` | the bytes of the manifest the tag names (the same blob) | `Metadata` |
| `<name>/_blobs/sha256:<hex>` | a config, a layer, or a list's child | `Content` |
| `<name>/_tags` | the folder of the tags: the package's document (`PackageDocumentPath`; its protocol path is `<name>/manifests/latest`) | `Metadata` |

- A name has exactly two segments, so the layout's folder is always the third and never meets a name, though a part may start with `_`. A package is a name, a version a tag whose lead item is its tag
  item (R-STOR-039). A blob is stored once, whatever names, repositories and formats hold it (R-STOR-005): the GGUF that a
  Hugging Face remote, an Ollama remote and an OCI repository fetched is one object.
- **The names of the files** ([R-UI-283](../api-and-ui.md#r-ui-283--a-hash-is-a-detail), Q-UI-158560): in the files browser the manifest of a
  model or a list is named by the tags its caller is listed, every other file named by a digest by its model (`FileNames` of
  [file_names.go](../../../internal/formats/ollama/file_names.go)).
- **Tables** (data port `internal/formatdata/ollama`, migration of OL-1):

```sql
CREATE TABLE ollama_manifests (
  repo_id       bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name          text COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 3 AND 161),
  digest        bytea NOT NULL CHECK (octet_length(digest) = 32),   -- the manifest item's blob_sha256
  media_type    text NOT NULL CHECK (length(media_type) <= 255),
  size          bigint NOT NULL CHECK (size >= 0),
  content_size  bigint NOT NULL DEFAULT 0 CHECK (content_size >= 0), -- config and layers of a model
  created_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (repo_id, name, digest)
);

CREATE TABLE ollama_references (
  repo_id   bigint NOT NULL,
  name      text COLLATE "C" NOT NULL,
  manifest  bytea NOT NULL,
  target    bytea NOT NULL CHECK (octet_length(target) = 32),
  kind      text NOT NULL CHECK (kind IN ('blob', 'child')),        -- a config or layer; a list's child
  runner    text CHECK (length(runner) <= 64),                      -- a child's runner and format, as the list names them
  format    text CHECK (length(format) <= 64),
  PRIMARY KEY (repo_id, name, manifest, target),
  CHECK (kind = 'child' OR (runner IS NULL AND format IS NULL)),
  FOREIGN KEY (repo_id, name, manifest) REFERENCES ollama_manifests (repo_id, name, digest) ON DELETE CASCADE
);
CREATE INDEX ollama_references_target ON ollama_references (repo_id, name, target);
```

- The rows are written by the storage hooks in the transaction that writes the items, as the OCI format's are (R-OCI-007): `OnCommit`
  for a push and a fill, `OnItemsRemoved` with `ItemsEvent.Cascade` for a removal (the tags of a removed manifest, a list's children and
  blobs that no other manifest of the name references). They hold no blob reference; the items do. A list's child is recorded as
  `child` when the list is committed and its own references when the child is (Q-OLL-8).
- A removal follows the references (Q-OLL-19): a removed tag removes its version, and the manifest when no other tag names it; a
  removed manifest takes its tags, and its row stays while a kept list names it as a child whose blob is stored; a removed blob that a
  live manifest of the name still names is refused with 409 `DENIED`. A list's child goes when every file it is stored as goes, so the
  delete or the move of a whole name takes its lists. A removal into the trash takes what a delete takes into the same
  trash operation and keeps the rows ([Q-STOR-744](../storage.md#q-stor-744--a-cascade-follows-the-reason-of-its-removal)).
- **A manifest in the trash can** refuses no deletion into the trash can, and keeps its rows until the last file that holds it is purged
  ([Q-OLL-81](#q-oll-81--a-model-in-the-trash-can-refuses-no-deletion-into-it-and-keeps-its-rows-to-the-last-purge),
  [Q-STOR-757](../storage.md#q-stor-757--a-purge-leaves-a-path-that-holds-a-live-item-again)). A layer it shares stays for its restore and goes
  with the sweep of R-OLL-020.
- **A copy is a push of the same manifest** ([storage.md](../storage.md) R-STOR-019, R-STOR-119). A tag is copied with its closure: the
  manifest it names, a model's config and layers, and a list's children, each stored as a blob of the name, with their configs and
  layers ([Q-OLL-61](#q-oll-61--a-copied-tag-takes-its-manifest-a-lists-children-and-their-blobs-and-may-be-renamed)). It may land
  under another name and tag: digests do not change, so every path is the target name's. The platform links the items to the same
  blobs and reads no byte; the target writes the source's manifest and reference rows under its name, and a new tag publishes a version
  (package ownership and, for the name's first version, the auto claim); a tag the target holds already stays its version. A move removes
  from the source what the tag alone holds: what another tag or a manifest the move leaves still names (a layer two models share, the
  manifest another tag names) stays there and is reported as `kept_in_source` (`KeptByMove` of [move.go](../../../internal/formats/ollama/move.go),
  [storage.md](../storage.md) Q-STOR-778). A closure of more than 4096 manifests is refused (`copy_not_supported`), a list whose models name more configs and layers
  together than a push takes with `ollama_manifest_invalid` ([Q-OLL-82](#q-oll-82--what-a-model-list-names-together-is-bounded)), and a
  target name or tag outside the grammar with `invalid_name` or `invalid_version`. A remote copies only what its clients pulled: an item its cache does not hold is refused with `ollama_not_cached`
  ([Q-OLL-62](#q-oll-62--a-remote-copies-only-what-it-cached)).

Acceptance criteria:

- Unit with the kit's memory host: a push of a model writes its manifest row and one reference per blob; removing its last tag removes
  the manifest and the blobs no other manifest of the name references, and keeps a shared one.
- A list's tag copied under another name into another local repository is pulled there with its child and blobs; a moved tag leaves the
  template another tag shares (integration area `ollamalocal`).

- **Built** (M8-12, the copy): `VersionClosure` and `OnItemsCopied` of [copy.go](../../../internal/formats/ollama/copy.go) over the
  port's `TagTargets` and `CopyManifests` ([formatdata/ollama/copy.go](../../../internal/formatdata/ollama/copy.go), the statements
  `OllamaTagTargets`, `OllamaCopyManifests` and `OllamaCopyReferences` of [ollama.sql](../../../internal/meta/postgres/queries/ollama.sql));
  `Descriptor.CopyRenames`; what a move keeps, `KeptByMove` of [move.go](../../../internal/formats/ollama/move.go) (M8-L1). Unit: kit check
  31 (a list with its child), `TestR_STOR_119_TheClosureOfAnOllamaTag`, `TestR_STOR_119_AMoveOfAnOllamaTagKeepsWhatAnotherTagNames`; integration:
  `TestR_STOR_119_AnOllamaListIsCopiedUnderAnotherNameWithItsChild` of `ollamalocal`.

### R-OLL-006 · The token handshake on a bound host
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-12, package OL-2) on OL-P1's bound `/v2/` and OL-P2's key and signed request: the format declares
`BoundRegistry` in [format.go](../../../internal/formats/ollama/format.go); integration
`TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost` ([bound_test.go](../../../test/integration/ollamalocal/bound_test.go)), whose
client ([test/ollamaclient](../../../test/ollamaclient/client.go)) signs as `auth.Sign` signs.

```mermaid
sequenceDiagram
  participant O as Ollama server
  participant Q as Quader on <host>
  O->>Q: GET /v2/team/model/manifests/1 (no credential)
  Q-->>O: 401 Bearer realm="<base>/v2/_token",service="<host>",scope="repository:team/model:pull"
  O->>Q: GET /v2/_token?nonce=…&scope=…&service=…&ts=… with Authorization: <public key>:<signature>
  Note over Q: R-AUTH-050: ts window, nonce once, signature over the realm URL,<br/>the key by its hash, its owner's rights
  Q-->>O: 200 {"token": "qdr_rgt_…", …}
  O->>Q: GET /v2/team/model/manifests/1 with Bearer qdr_rgt_…
  Q-->>O: 200 manifest
```

- A request on a bound host that needs a credential it lacks answers 401 with the challenge of R-OCI-004 step 1 (`realm` the bound
  host's own `/v2/_token`, `service` the host, `scope` `repository:<name>:<actions>`), which Ollama reads: the realm's host is the
  request's (R-OCI-004's realm rule) [V-code].
- The token service takes Ollama's signed request (R-AUTH-050) and answers the registry token of R-OCI-005, named after the Ollama key
  that signed it; its scope's name is resolved in the bound repository ([R-OCI-043](oci.md#r-oci-043--the-registry-roots-services-for-the-format-bound-to-a-host)).
  A key Quader does not know answers 401 `UNAUTHORIZED` whose message names the key's fingerprint and says where a user adds it
  (`/user-settings/ollama-keys`, R-UI-284).
- A public repository is read without a challenge: Ollama's first request carries no credential, and an anonymous reader of a public
  level is admitted (R-AUTH-037), so a public model needs no key. Everything else (a private or internal repository, every push) needs a
  registered key.
- A Quader token sent directly (`curl -u x:$TOKEN`, `Bearer qdr_pat_…`) is accepted below `<root>` as R-OCI-004 accepts it below `/v2/`.

Acceptance criteria:

- Integration (`ollamalocal`, OL-2): a request of a private repository answers the challenge; the signed request (built with a test key
  as `auth.Sign` builds it) gets a token; the manifest answers with it; a key not registered gets 401 with the message; a public
  repository's manifest answers without a challenge.

### R-OLL-007 · Pulling a blob: its size, its body and the URL its parts read
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-12, package OL-2) on OL-P3's grant for a registry token's request: `blobLocation` in
[handlers_blob.go](../../../internal/formats/ollama/handlers_blob.go) for a local and a remote blob, the route's grant in
[format.go](../../../internal/formats/ollama/format.go); unit `TestR_OLL_007_ABlobsGetNamesTheURLItsPartsRead`
([handlers_blob_test.go](../../../internal/formats/ollama/handlers_blob_test.go)), integration
`TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost`. The 24 hours are asserted on the grant's `qdr_exp`, not on a fake clock; a
grant's expiry is R-EP-021's test.

- `HEAD` answers 200 with `Content-Length` and no body. `GET` without `Range` answers 200 with the body and, on the bound host, a
  `Location` header: the absolute URL of the same blob on the response base URL (Q-OLL-5), its path the request's own. `GET` with
  `Range: bytes=a-b` or `bytes=n-` answers 206 (R-STOR-012) without a `Location`. By path there is no `Location` (R-OLL-001): a tool
  there sends its credential with every request, and a Bastion, which keeps an answer by path, must never keep one reader's grant.
- **The `Location` authorizes the parts.** Ollama sends the parts without `Authorization` to the `Location` [V-code], so:

  | The `GET` was authenticated by | `Location` |
  |---|---|
  | a registry token (Ollama's) | the URL with a download grant bound to the Quader credential the token narrows, the Ollama key ([endpoints.md](../endpoints.md) R-EP-023) |
  | a Quader token sent directly | the URL with a download grant bound to that token (R-EP-021) |
  | a grant | the URL as requested, its grant included |
  | nothing (a public repository) | the URL without a grant |

- **The grant's life** is the route's own: 24 hours, never past the credential's expiry (`Route.DownloadGrantTTL`, R-EP-023, Q-OLL-6).
  Ollama reuses one URL for every part and every retry of a download, which for a model of tens of gigabytes runs for hours; a grant that
  ended inside a download would make the parts' bodies refusals, which Ollama writes into the file and finds only at the digest check
  [V-code: `downloadChunk` reads the body whatever the status].
- The `Location` of a request through a virtual repository names the virtual repository's blob (R-OLL-015).

Acceptance criteria:

- Integration (`ollamalocal`, OL-2): on a private repository, the recorded GGUF sequence (`HEAD`, the discovery `GET` with `Bearer`,
  three ranged `GET`s without `Authorization` to its `Location`) reads a blob of 3 KiB whole; the `Location`'s grant expires no earlier
  than 23 hours on; the same grant on another blob's path, or after the key's revocation, answers 401; the recorded `transfer` sequence
  (a drained `GET`, then a `GET` with `Bearer` and `Range: bytes=1024-`) reads it; a public model's `Location` carries no grant.
- Unit: the `Location` is the request's own path with a grant on the bound host, the URL as requested for a grant's request, and absent
  on `HEAD`, a `Range` request, by path and on a 404.

### R-OLL-008 · Pushing blobs: the GGUF path, the tensor path and mounts
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1) by path: [push.go](../../../internal/formats/ollama/push.go); unit
`TestR_OLL_008_TheGGUFPathUploadsInPartsAndFinishesWithoutABody`, `TestR_OLL_008_TheTensorPathAsksForEachBlobByItsDigest`,
`TestR_OLL_008_AMountLinksABlobOfAnotherNameOrOpensASession`, `TestR_OLL_008_AWrongDigestStoresNothing`,
`TestR_OLL_008_TheSourceOfAMountIsANameOfTheRepository`; the bound host's case by OL-2
(integration `TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost`, whose session URLs are the bound host's `/v2/`, and which mounts
with a registry token); `X-Content-Length` read at the start by LF-1 (`declaredLength`, [storage.md](../storage.md) R-STOR-117, Q-STOR-712).

Every blob upload is an upload session of the platform (R-STOR-011, `Host.Uploads()`), so it holds one part in the spool, whatever the
blob's size (R-OLL-010).

- **The GGUF path** [V-code `server/upload.go`]. `POST <name>/blobs/uploads/` opens a session: 202 with `Location` and
  `Docker-Upload-Location` (both the session URL; Ollama reads the second first). `PATCH` appends at the offset `Content-Range:
  <start>-<end>` names (a range that does not start at the received length answers 416); `X-Redirect-Uploads` is ignored and Quader never
  answers 307. `PUT …?digest=<d>` with no body finalizes; `etag` is ignored. The answer is 201 with `Location` naming the blob and
  `Docker-Content-Digest`.
- **The tensor path** [V-code `transfer/upload.go`] (Q-OLL-7). `POST <name>/blobs/uploads/?digest=<d>` with no body: 201 when the name
  already holds the blob (nothing is read), else 202 opening a session as above. `X-Content-Length` is the session's declared length: a
  blob above the session's bound answers 413 `SIZE_INVALID` on the `POST`, before a part is sent, and the session takes no byte beyond it;
  a value that is no decimal length answers 400 `BLOB_UPLOAD_INVALID`. No `X-Direct-Upload-URL` is offered. A `POST ?digest=` **with** a
  body is a monolithic upload as R-OCI-011 has it.
- **Mounts.** `POST …/uploads/?mount=<d>&from=<ns>/<model>` links the blob when `<from>` is a name of the same repository that holds it
  and the caller may read it (201); otherwise it opens a session (202), as R-OCI-012 does. A `from` that names no name (Ollama copies a
  layer's `from`, which can be a file path of the machine that created the model [V-live]) opens a session. A registry token needs `pull`
  on `<from>` beside `push` on the target, else the mount is an ordinary session (202) as if the source were not there
  ([oci.md Q-OCI-920](oci.md#q-oci-920--the-pull-check-on-a-mounts-source-is-made-for-every-route-that-takes-a-mount)). The challenge of
  the `POST` names both scopes and Ollama asks for each [V-live v0.40.22], so its push of a derived model still mounts the base's layers.
- **The bodyless `POST ?digest=`** asks no `pull` of the token: the tensor path sends it with a push token, and what its 201 says, a push
  grant learns as well from the manifest's `PUT` (`MANIFEST_BLOB_UNKNOWN` or not). Asking it would only make the client send again what
  the name holds.
- A blob whose received bytes do not hash to the digest answers 400 `DIGEST_INVALID` and is not stored.

Acceptance criteria:

- Unit (kit memory host): the GGUF sequence with three `PATCH`es and a bodyless `PUT`; the tensor `POST ?digest=` for a held blob (201)
  and a new one (202), whose `X-Content-Length` reaches the session's start, and one whose `X-Content-Length` is no number (400); a mount from a name of the repository (201) and from a path (202); a wrong digest (400).
- Integration (`ollamalocal`): a registry token with `push` on one name mounts from another name of the repository: 202 and nothing is
  linked; with `pull` on the source: 201.

### R-OLL-009 · Pushing manifests, tags and model lists
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-1): [handlers_manifest.go](../../../internal/formats/ollama/handlers_manifest.go),
[hooks.go](../../../internal/formats/ollama/hooks.go); unit `TestR_OLL_009_AModelWhoseLayerIsMissingIsRefused`,
`TestR_OLL_009_AListNeedsEachChildAndItsLayers`, `TestR_OLL_009_APushedTagRecordsItsPublishAndAMovedTagNeedsOverwrite`. What a push
costs (2026-12-23, package SRF-OLLAMA-1): [references.go](../../../internal/formats/ollama/references.go); unit
`TestR_OLL_009_AListReadsAndRecordsEachModelItNamesOnce`, `TestR_OLL_009_WhatAListNamesTogetherIsBounded`,
`TestR_OLL_009_APushChargesWhatItReadsToTheMemoryGuard`, `TestR_OLL_009_WhatCanBePushedCanBeCopied`.

`PUT <name>/manifests/<ref>` with `Content-Type` the manifest's type follows R-OCI-013 items 1 and 3 to 8 with the types of R-OLL-004:
the coarse `deploy` check before the body, every config and layer stored under the name (`MANIFEST_BLOB_UNKNOWN` otherwise) with the
size its descriptor names, the digest of the received bytes, a new or unchanged tag with `deploy`, a moved tag with `overwrite`, and
one transaction for the manifest item, the tag item, the rows and the version.

- **A list.** Each child must be stored under the name as a blob, and must read as a model whose config and layers are stored under the
  name (`MANIFEST_BLOB_UNKNOWN` naming the child otherwise); the list's commit records each child as `child` and the child's own references
  (Q-OLL-8). A child is never a version: the list's tag is.
- **What a push costs** follows the different files it names, not how often it names them: a child named many times is read, checked and
  recorded once ([Q-OLL-83](#q-oll-83--a-model-a-list-names-twice-is-read-and-recorded-once)), and what a list names together is bounded: 4,095
  models, 64 MiB of their manifests and 100,000 configs and layers, a shared one counted for each model
  ([Q-OLL-82](#q-oll-82--what-a-model-list-names-together-is-bounded)). Each parse, by its number of values, and what the push holds of the
  children, the files and their rows until it ends are charged to the replica's memory guard first ([Q-ARCH-1080](../architecture.md#q-arch-1080--the-work-memory-of-a-request-is-charged-to-the-guard-before-the-work-starts)).
- A new tag writes `package.published` with the tag as the version, the name's first with the auto claim's outcome and the
  shadowing check, as R-OCI-034 has it for an image; a moved tag is a write with `overwrite` (R-AUTHZ-029). A manifest pushed by its
  digest gives the name no version (R-OLL-002) and writes no `package.published`.

Acceptance criteria:

- Unit: a model whose layer is missing is refused; a list whose child is missing, or whose child names a missing layer, is refused; a
  list with two children is stored with both children's references; a list of 1,000 entries that name one model reads it once, in a local
  repository and through a virtual one, and is stored byte for byte; each bound of Q-OLL-82 refuses with its key.

### R-OLL-010 · Large models: what bounds a push and a fill
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-12, packages OL-2 and OL-3): a push's bound, the session bound of
[storage.md](../storage.md#r-stor-117--an-upload-session-is-bounded-by-a-size-of-its-own), tested for Ollama in
`TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost` (subtest `R-OLL-010`). The refusal names the bound in bytes and the key that raises
it, and a tensor push declaring more is refused at its `POST` (LF-1, R-STOR-117). A fill's bound is R-STOR-118's, built with the remote
(OL-3), tested in `TestR_OLL_013_Blobs` (subtest "a blob above the remote's limit is refused before its first byte, naming the remote").

| Ingest | Bounded by | With the defaults |
|---|---|---|
| A push of a blob (a session) | `storage.uploads.max_size` and the repository's `storage.maxUploadSize` ([storage.md](../storage.md) R-STOR-117) | 150 GiB: a push of `qwen3:235b`'s blob (132 GiB) is admitted, of `llama3.1:405b`'s (226 GiB) refused |
| A remote's fill of a blob | the remote's `limits.maxArtifactBytes` (150 GiB, Q-OLL-11); a fill above one part is staged in the object store, not in the spool ([storage.md](../storage.md) R-STOR-118) | `qwen3:235b`'s blob is fetched on the chart's spools of 18 GiB (`packages`) and 3 GiB (worker) |

- A push never holds a whole blob anywhere: a session stages its parts in the object store (R-STOR-011).
- Neither does a fill above one part (`storage.uploads.part_size`, 16 MiB): it is staged as a session's request is, verified, then
  finalized as a session (R-STOR-118); a fill of at most one part, a config or a text layer, is spooled as before (R-STOR-114).
- The session's bound and the remote's limit are the same number by default, so a model one Quader takes another Quader's remote of it
  fetches.
- A refusal of either kind reaches Ollama as `<status>: <body>` with the message that names the limit and the value to raise (R-OLL-003).

Acceptance criteria:

- Integration (`ollamalocal`, OL-2; the session's bound itself is tested once in OM-P1): with the configuration's smallest values,
  `storage.upload.max_size` 1 MiB, `storage.uploads.part_size` 5 MiB and `storage.uploads.max_size` 6 MiB, an Ollama push of a blob of
  5 MiB and 8 KiB (one session above one part) is stored, and a `PATCH` that declares 7 MiB is refused 413 `SIZE_INVALID` naming the
  bound and `storage.uploads.max_size` before its body is read. The refusal at the start is tested once, for every format, in
  [storage.md](../storage.md) R-STOR-117.
- A fill's staging is tested once in OM-P2, for every format; Ollama's remote adds no case of its own.

### R-OLL-011 · Remote repository: upstreams, presets and the remote's own key
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-3): [remotekey.go](../../../internal/formats/ollama/remotekey.go),
[formatdata/ollama/remote.go](../../../internal/formatdata/ollama/remote.go) (migration `00242_ollama_remote_keys.sql`),
[ollama_remote_key.go](../../../internal/api/v1/ollama_remote_key.go) (`GET …/repositories/{repoKey}/ollama/remote-key`), the engine's
`TokenSigner` (ADR-401); unit `TestR_OLL_011_TheSignedTokenRequest`, `TestR_OLL_011_TheAPIAnswersTheRemotesPublicKey`; integration
`TestR_OLL_011_TheRemotesOwnKey`. The block on the remote's tab Details (OL-5):
[ollama-remote-key.ts](../../../web/src/app/features/repositories/ollama-remote-key.ts); web unit `ollama-remote-key.spec.ts`.

```mermaid
sequenceDiagram
    participant R as Quader remote
    participant U as Upstream
    R->>U: GET /v2/<name>/manifests/<tag>
    U-->>R: 401 Bearer realm="https://<upstream host>/v2/token"
    Note over R: a realm on another host: 502 upstream_auth_failed
    R->>U: GET /v2/token?nonce&scope&service&ts, Authorization: <key>:<signature>
    U-->>R: 200 {"token": …}
    R->>U: the request again, Authorization: Bearer …
```

- **Upstreams.** A remote's `url` is an Ollama registry: `https://registry.ollama.ai/` (the default preset), Hugging Face's Ollama view
  `https://huggingface.co/` (R-OLL-014), another Quader's Ollama repository by its bound host, or any registry that speaks the protocol of
  the client facts above.
- **The remote's key** (Q-OLL-10). Every Ollama remote has an ed25519 key of its own, generated in the transaction that creates the
  remote and stored with its private key sealed by the stored-secret key ring (R-ARCH-021), as a Terraform repository's signing key is
  ([formats/terraform.md](terraform.md) R-TF-008): the table `ollama_remote_keys` (`repo_id`, `public_key`, `private_key` sealed,
  `created_at`), `secrets.Register("ollama_remote_keys", "repo_id", "private_key")`. A remote written without the repository service's
  hook, as `quader migrate` writes the presets of the project `upstream` without a key ring, gets its key at its first use, the API's read
  or a signature (Q-OLL-29). When the upstream answers 401 with a Bearer challenge whose realm's host is the upstream's, the remote signs
  the token request as Ollama does (R-AUTH-050's form) and uses the token; the engine sends the signature in place of a credential, to the
  upstream's origin alone (ADR-401), and keeps the token for its lifetime under the service and the scope. It never signs for a realm on
  another host (502 `upstream_auth_failed`). The remote's details show the public key in the form `ssh-ed25519 AAAA…`, with a copy action and the
  sentence that it is added at the upstream to read private models there (`https://ollama.com/settings/keys` for `registry.ollama.ai`, a
  user's Ollama keys at another Quader, R-UI-284; a service account holds none yet, R-AUTH-049).
- `registry.ollama.ai` answers a request that is not Ollama's without a challenge [V-live]; the key keeps a remote working if it starts
  to challenge every request [I].
- The remote sends `Accept: application/vnd.ollama.manifest.list.v2+json, application/vnd.docker.distribution.manifest.v2+json` and
  Quader's own `User-Agent`.
- A remote takes no push: the writes of R-OLL-003 answer 405 on it.

Acceptance criteria:

- Integration (`ollamaremote`, OL-3): a remote created from the preset holds a key whose public half the API answers and whose private
  half is sealed; a stub that challenges every request gets the signed token request, verifies it with that public key, and the manifest
  is fetched; a challenge whose realm is on another host is not followed (502 `upstream_auth_failed`).

### R-OLL-012 · Remote repository: manifests and lists by tag
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-3): [remote.go](../../../internal/formats/ollama/remote.go),
[remote_handlers.go](../../../internal/formats/ollama/remote_handlers.go); unit `TestR_OLL_012_TheTypeOfAFetchedManifest`, kit checks 4,
23 and 24; integration `TestR_OLL_012_ManifestsAndListsByTag`.

- **The media type** (Q-OLL-12). The answer's `Content-Type`, where it is one of the two types of R-OLL-004; where it is
  `application/json` (with any parameters), the document's `mediaType`; otherwise the fill is refused with 502 `upstream_failed`. The bytes
  are stored as they came, the digest is their SHA-256: `registry.ollama.ai` sends no `Docker-Content-Digest` [V-live], and Ollama
  hashes the bytes itself.
- A manifest by tag is a metadata entry with the remote's metadata period; its revalidation is a `GET` (the upstream sends no digest
  header to compare with a `HEAD`), and a changed digest stores the new manifest and moves the tag. A manifest by digest is immutable.
- **A list** is stored with its children recorded as `child`; a child is fetched when a client asks for it as a blob and recorded with
  its references then (Q-OLL-8). A remote's background download of a probed list (R-OLL-016) fetches every child and its blobs.
- A manifest whose config or layer the upstream does not serve is still stored: its blobs are fetched when asked (R-OCI-022's rule).
- A cloud model's stub (a config that names a `remote_host`, no layer) is fetched, stored and served as any model; its mark says what it
  is ([Q-OLL-68](#q-oll-68--a-pull-of-a-cloud-model-through-a-remote-passes-as-any-models), Q-OLL-66).

Acceptance criteria:

- Integration (`ollamaremote`): through `ollamastub`, a manifest labelled `application/json` is stored with the type its document names
  and served with it; a list's child is served as a blob and recorded; a tag moved at the stub is served moved after the period.

**The mark of a tag the registry no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored tag's manifest names its tag, which clears its mark, and the
registry's 404 or 410 for it marks the tag. No Ollama registry answers a tag list, so nothing else names a tag as gone. A person's
screen of a tag renews that tag's manifest stored past its period in the background; the model's screen renews nothing, having no list
to renew ([Q-REPO-627](../repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)).

### R-OLL-013 · Remote repository: blobs
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-3): [remote.go](../../../internal/formats/ollama/remote.go) (`DigestAddressed`, `VerifyAnnouncedDigests`);
integration `TestR_OLL_013_Blobs` and the blob case of `TestR_OLL_011_TheRemotesOwnKey`. The discovery's `Location` on the bound host
by OL-2 (`remoteBlobGet` in [remote_handlers.go](../../../internal/formats/ollama/remote_handlers.go)); unit subtest `R-OLL-013` of
`TestR_OLL_007_ABlobsGetNamesTheURLItsPartsRead`.

- A blob is fetched through the upstream's redirects (R2, the Hub's `resolve` and its CDN), which receive no credential (R-REPO-039),
  verified against the digest of its address before its last byte leaves (`DigestAddressed`, `VerifyAnnouncedDigests`, R-REPO-078 rule
  2), and stored once.
- **Ollama's parts on a cold blob.** The discovery `GET` leads the fill and gets its headers and `Location` as soon as the upstream
  answered; Ollama closes its body and sends its ranges, which are read while the blob arrives (R-REPO-026). Of a blob above one part, which
  is staged, a range the fetch has passed waits for the stored one
  ([H-2928](../repositories-and-proxy.md#h-2928--a-range-of-an-artifact-that-is-not-stored-waits-for-the-whole-artifact)). Ollama retries a stalled part every 30 seconds without limit, so the pull completes once the fill is stored [V-code, I].
- The bounds of R-OLL-010 apply; a refusal names the remote's limit.

Acceptance criteria:

- Integration (`ollamaremote`): a blob the stub serves through a 307 to a second stub host is fetched without the remote's token at the
  second host, verified, and served; one wrong byte is never stored; a blob above the remote's limit is refused before its first byte.

### R-OLL-014 · The Ollama view of Hugging Face
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-3): the preset in [format.go](../../../internal/formats/ollama/format.go); integration
`TestR_OLL_014_APullThroughTheHuggingFaceView`. The pull by hand through the real preset is not done yet.

Hugging Face serves an Ollama registry of its GGUF repositories, built on the fly (`hf.co/<org>/<repo>:<quant>`). Quader reaches it as an
**Ollama remote with the preset `huggingface-gguf`** (`https://huggingface.co/`), not as a view of a Hugging Face remote (Q-OLL-9,
[formats/huggingface.md](huggingface.md) Q-HF-59).

- A user writes `ollama pull <host>/<org>/<repo>:<quant>` against the host bound to that remote (`<quant>` such as `Q4_K_M`; `latest`
  is the Hub's default quantisation).
- What hf.co builds is passed through: the manifest (labelled `application/json`, R-OLL-012), the template, the params and the config it
  generates, which answer 200 with a `Location` of their own that Quader does not keep, and the GGUF, which redirects to `resolve` and the
  CDN (R-OLL-013). Quader builds nothing: the conversion of a chat template into Ollama's template is the Hub's.
- The GGUF's digest is its LFS SHA-256, so a file that a Hugging Face remote stored and the layer that this remote stores are one object
  [V-live, R-STOR-005].
- A private Hugging Face repository is not read: the Hub challenges with a realm on another host, which R-OLL-011 refuses as Ollama does,
  and the remote's key is an Ollama key, no account of the Hub. A remote of the format `huggingface` reads such a repository with a token
  ([formats/huggingface.md](huggingface.md) R-HF-009).

Acceptance criteria:

- Integration (`ollamaremote`): the stub's Hugging Face shape (a manifest as `application/json`, a generated template answered 200 with
  `Location: ?__sign=…`, the GGUF through two redirects) pulls through a remote of the preset's shape.
- Not in CI: one pull of `bartowski/SmolLM2-135M-Instruct-GGUF:Q4_K_M` (105 MB) through a remote of the real preset, by hand at the
  package's end, its result written into the plan.

### R-OLL-015 · Virtual repository: resolution and pushes
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-12, package OL-4): [virtual.go](../../../internal/formats/ollama/virtual.go), the write routes of
[format.go](../../../internal/formats/ollama/format.go) with the classes `local` and `virtual`, the deploy target in
[push.go](../../../internal/formats/ollama/push.go) and [handlers_manifest.go](../../../internal/formats/ollama/handlers_manifest.go); the
shadowing probe of a remote member (Q-OLL-51, the pushed tag since LF-3; a tag the remote stores since SW-10, [Q-OLL-63](#q-oll-63--a-tag-the-remote-stores-serves-the-name-in-the-shadowing-check);
no page of ollama.com since OLL-FACTS, [Q-OLL-75](#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else));
unit `TestR_REPO_065_WhatAProbeOfOllamaIsThroughAVirtualRepository`,
`TestR_REPO_048_TheShadowingProbeOfAnOllamaRemoteAsksForTheReferenceThePushNames`, `TestR_REPO_048_AModelWithoutLatestIsSeenByThePushedTag`,
`TestR_OLL_016_ARunAndAPushSendNoRequestToOllamaCom`, `TestR_REPO_048_AStoredTagOfAnOllamaRemoteIsItsStoredDocument`, the kit's checks
over the virtual adapter; integration
`TestR_OLL_015_OllamaPushesAndPullsThroughAVirtualRepository` ([virtual_test.go](../../../test/integration/ollamavirtual/virtual_test.go)).

```mermaid
flowchart LR
  C[Ollama] -->|"pull / push"| V["host bound to the virtual repository"]
  V -->|"tag: local members, then remote members"| L[local member]
  V --> R[remote member]
  V -->|"digest: locals, remotes' caches, remotes' upstreams"| L
  V -->|"blob sessions, manifests"| D["deploy target (a local member)"]
  R --> U[registry.ollama.ai / hf.co]
```

- A manifest by tag is answered by the first member in the order that has it (R-REPO's resolution; a refusal of a gate ends the walk,
  R-MAL-018); a manifest by digest and a blob by the first member that holds them, so a model's blobs come from the member that served
  its manifest when no member before it holds them.
- Pushes go to the deploy target (R-REPO-021): blob sessions, mounts and manifests, as R-OCI-028 has them. Without a deploy target a
  write answers 405 `UNSUPPORTED` (`no_deploy_target`) to a caller with `read` on the virtual repository, on the bound host too, whose
  token service grants `push` for it ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)). A manifest whose blobs the deploy target lacks links them from the member that holds
  them before it is checked, so `ollama push` of a model it pulled through the virtual repository sends only the manifest: its `HEAD` of
  each blob is answered by the member (R-OCI-028's link step). The first own version of a name is the shadowing check's (R-REPO-048; the same manifest again under a copied tag is none): a
  remote member that stores a tag of the name serves it, read from the cache without an upstream request (Q-OLL-63); otherwise the probe
  asks the upstream for the tag or digest the push names and, while that is not served, for `latest` (Q-OLL-51). It reads no page of
  ollama.com (Q-OLL-75), so a public model the upstream serves under neither is not seen ([H-4397](../../security/repository-model.md#h-4397--a-public-ollama-model-without-latest-is-claimed-by-the-first-push-of-another-tag)).
  A configuration change's check reads the stored tags the same way and asks for `latest`.
- One host bound to a virtual repository that holds a local repository and the remotes gives a team one address for every model it
  pulls and pushes (Q-OLL-4).
- The `Location` of a blob names the virtual repository's URL; its grant is bound to the caller's credential and decided at use on the
  virtual repository.
- A remote member fetches what it lacks only where the request's endpoint fills caches: a host bound on a further endpoint needs
  `cache_fill: true` ([endpoints.md](../endpoints.md) R-EP-019), otherwise the member serves what it holds.

Acceptance criteria:

- Integration (`ollamavirtual`, OL-4): a model in the local member and another through the remote member are pulled through the virtual
  repository's bound host, the GGUF's `Location` on that host; a push through it lands in the deploy target; a writer's push of a name
  the remote serves is refused and a manager's is taken with the remote's blobs linked; without a deploy target a push answers 405.

### R-OLL-016 · The upstream catalogue, probes and what one download is
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-3): [catalogue.go](../../../internal/formats/ollama/catalogue.go), [held.go](../../../internal/formats/ollama/held.go),
[probe.go](../../../internal/formats/ollama/probe.go), `OllamaDownloadVersions` of the data port; unit `TestR_OLL_016_TheLookupOfAName`,
`TestR_REPO_065_WhatAProbeOfOllamaIs`, kit checks 22 and 28; the probe through a virtual repository (OL-4)
`TestR_REPO_065_WhatAProbeOfOllamaIsThroughAVirtualRepository`. The tags of ollama.com's page and the cloud model (2026-12-18, package
OLL-LOOKUP): [library.go](../../../internal/formats/ollama/library.go), [cloud.go](../../../internal/formats/ollama/cloud.go); unit
`TestR_OLL_016_ATagsPageListsTheModelsOwnTags`, `TestR_OLL_016_ALookupByNameReadsTheTagsOllamaComLists`,
`TestR_OLL_016_ACloudModelIsReadFromItsConfig` (milliseconds, the recorded answers of
[testdata](../../../internal/formats/ollama/testdata): two tags pages trimmed to 2 and 6 KB, a manifest of 264 bytes and its config of
302 bytes); web unit "R-OLL-016 a cloud model of Ollama …" of `remote-upstream.spec.ts`; render `repository-ollama-upstream-lookup`. A
refused manifest (OLL-FACTS): unit `TestR_OLL_016_ALookupSaysWhyATagIsNotTaken`, web unit "R-OLL-016 a tag Quader does not accept …". The
facts of each tag (OLL-FACTS): [facts.go](../../../internal/formats/ollama/facts.go); unit
`TestR_OLL_016_ATagsPagesRowTellsItsFacts` (three pages recorded on 2026-12-20, cut to 2 to 4 KB),
`TestR_OLL_016_ALookupSaysTheSizeAndTheFormatsOfEachTag`, `TestR_OLL_016_TheFormatOfAModel`; integration
`TestR_OLL_012_ManifestsAndListsByTag` ("a held list tells its formats and the size of both"). The page at a person's lookup alone and
the tags kept for a run (OLL-FACTS, Q-OLL-75, Q-OLL-76): `listedTags` of [library.go](../../../internal/formats/ollama/library.go),
`ollama_listed_tags` (migration 00326); unit `TestR_OLL_016_ARunAndAPushSendNoRequestToOllamaCom`, the queue's subtest "a package
planned without the upstream's list is not called complete"; integration subtest "R-OLL-016 the tags a lookup listed are kept per model,
bounded and forgotten" of `TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage`; web unit "R-OLL-016 the sync of a model whose
tags only a lookup lists …".

- **Catalogue** (R-CUR-007, Q-OLL-13): the lookup by exact name; no search (`NoSearch`: "registry.ollama.ai and Hugging Face's Ollama
  view answer no search; enter a model's name, such as library/llama3.2"); no levels (`NoLevels`: a name names its namespace and its
  model at once). The lookup takes the names an `ollama run` command writes: a bare name of the library (`llama3.2`, read as
  `library/llama3.2`), a namespace's, either with `:<tag>` and with `ollama.com/`, `registry.ollama.ai/`, `hf.co/` or `huggingface.co/`
  before it; each preset links its site's search (ollama.com's, Hugging Face's GGUF models)
  ([R-CUR-029](../remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)).
  A package's versions are the tags the remote holds and:

  | The lookup | Requests | Versions |
  |---|---|---|
  | `name`, preset `ollama`, a person's lookup (the tab Upstream, a download's or a sync's preview) | `GET https://ollama.com/<name>/tags` (at most 2 MiB, no credential, Q-OLL-65), its tags kept (Q-OLL-76); the manifest of `latest` where the page lists it, of a filter that is a listed tag instead; and at most four reads of what is still unknown (Q-OLL-74): the tags the page names a cloud model's (`cloud`, `*-cloud`), the config of a held stub, the children of a list, then tags without the mark MLX | every tag the page links as `/<name>:<tag>`, in its order |
  | `name`, preset `ollama`, a run (a download's, a sync's), a check of a request, a screen's read again | no page (Q-OLL-75); the tags the last lookup kept, as above | the kept tags; none kept: the held ones and `latest`, and a run's bulk says that it is not the whole list (`bulk_tags_unlisted`) |
  | `name`, the page unreadable or without a tag and nothing kept, or another upstream | the manifest of `latest`, or of the filter where it is a tag (Q-OLL-30) | that tag where the upstream has it |
  | `name:tag` | the manifest of the tag | that tag |

  No registry answers a tags list [V-live]. At Hugging Face's preset and at any other upstream the catalogue therefore shows the held tags
  and `latest`, and finds another only when it is typed, also where the provider's site lists more.

  The tags page of ollama.com is a website, not an API. When its markup stops linking the tags, a lookup lists none of it and says no
  error: it goes on with the tags the last lookup kept (Q-OLL-76), or with `latest` where none are kept. A row whose words change loses the
  fact they told, and its tag stays. The tests read recorded pages and do not notice a redesign.

  What the lookup says of a tag comes from the most exact place it read, and nothing is guessed
  ([Q-OLL-73](#q-oll-73--a-lookup-says-each-tags-size-and-formats-from-the-most-exact-place-it-read)):

  | Fact (member of the API) | Manifest, read or held | The page's row | Neither |
  |---|---|---|---|
  | Size (`size`, `sizeApprox`) | exact: config and layers; of a list the sum of its children, which a download stores | rounded ("19GB"), one client's pull, never added to an exact one | none |
  | Formats (`builds`) | `gguf`, `mlx` (safetensors for Ollama's mlx runner), `safetensors`, each with its size: from `format` and `runner`, else the layers' types | `mlx` where the row carries the mark; a missing mark says nothing | none |
  | Context window, inputs (`contextWindow`, `inputs`) | | as the page writes them | none |

  Tags of one manifest, by the 12 digits of the digest the page shows, share what is known of it, and so do a list's child and the tag
  whose manifest it is. A listed tag the lookup did not read, one beyond `latest` and the four reads of Q-OLL-74, shows the page's rounded
  size and no format unless the row carries the mark MLX. Where such a tag is a list, a download stores every child, and the "about" of its
  preview (R-CUR-010) counts one client's pull; a tag that is typed or filtered is read. A held tag's facts come from the stored manifest
  and the rows of a list's stored children, without a request. The tab Upstream shows them as the column **Size**, the badges **GGUF** and
  **MLX**, and the context window and inputs once for the model where its tags agree
  ([remote-curation.md](../remote-curation.md#q-cur-305--a-versions-size-is-a-column-and-its-download-a-button-at-the-rows-end) Q-CUR-305,
  [api-and-ui.md](../api-and-ui.md#q-ui-2427--a-models-formats-are-badges-of-its-tag-what-every-tag-shares-is-said-once) Q-UI-2427). A model
  whose manifest names no layer has no size, and is flagged `cloud` where its config, read from the registry and checked against its digest,
  names a `remote_host` (Q-OLL-66), so a cloud model whose tag is not named `cloud` or `*-cloud` is flagged only once its manifest is read;
  a cloud tag's row offers no download into the cache, its Cache column says **Not stored** alone
  ([remote-curation.md](../remote-curation.md) R-CUR-024, Q-OLL-68). Hugging Face's preset answers `latest` with its default quantisation,
  so a repository's name without a tag is found [V-live 2026-12-18: `hf.co/bartowski/Llama-3.2-1B-Instruct-GGUF`, asked in lower case,
  answered after a redirect on the same host].
- **Of a model with a request** a reader who does not decide is shown a manifest, a list's children, a config or a layer only while a
  delivered tag holds it. What a waiting tag holds alone, and what no tag holds any more, is the deciders' until the decision
  ([Q-CUR-108150](../remote-curation.md#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)).
- **A tag whose manifest the reader refuses** (R-OLL-004) is there, and the lookup says what is wrong with it: a lookup of that tag, or
  of a name of which nothing else is known, answers 502 `upstream_failed` with the reader's reason; in a list the tag's row carries the
  reason (`refused` of the API) and offers no download; a download of it fails with the reason
  ([Q-OLL-72](#q-oll-72--a-manifest-the-reader-refuses-is-said-not-hidden)).
- **Probes** (R-REPO-065): `GET` and `HEAD` of a manifest by tag, each a version's probe; the background download fills the tag's blobs
  and, for a list, every child and its blobs, so a second pull under the malware switch finds them checked (R-MAL-017's reasoning). A read of a
  tag's manifest by a caller who is refused its content is no probe, no pull and lists no tag (R-OLL-003).
- **One download** is one tag pulled with its blobs (`DownloadUnitImage`, R-OPS-049); the data port resolves a blob's digest to the
  tags whose manifests name it, as the OCI data port's `DownloadVersions` does.
- **Version canon:** a tag in lower case.

Acceptance criteria:

- Kit check 22 with the catalogue fixture recorded from the stub; unit `TestR_REPO_065_WhatAProbeOfOllamaIs` and
  `…IsThroughAVirtualRepository`.

### R-OLL-017 · Scans: the malware gate and the model check, never the image scanner
Priority: **P2** · Covers: quader-only

Status: **Built** (2026-12-12, package OL-2): the platform's gate on every `Download` route and its model check, no code of the format's
own; integration `TestR_MAL_045_R_OLL_017_AnOllamaModelIsGatedByItsBlobs` ([malware_test.go](../../../test/integration/ollamalocal/malware_test.go)),
whose GGUF of 2 KiB is above the worker's ClamAV limit of 1 KiB and decided by `malware-model-check` alone. The version's `not_covered`
shows with the screens (OL-5).

- **Malware** ([malware-scanning.md](../malware-scanning.md) R-MAL-045): every blob, a config, a layer, a list's child, has its verdict;
  `GET` and `HEAD` of a blob and of a manifest by digest are gated, a manifest by tag is not. Ollama asks for a blob with `HEAD` first,
  whose answer has no body: a pull the gate refuses or holds ends with the status alone (`403`, `503`), and the screens show the reason. A
  GGUF layer (`model`, `projector`, `adapter`, `draft`) is read by the model check (R-MAL-044: the GGUF header, every key and tensor info,
  the code of its chat template), so a GGUF above ClamAV's limits that the check reads whole is `clean` by `malware-model-check`; the text
  layers (`template`, `system`, `license`, `params`, `messages`) and the config go to ClamAV. A `tensor` layer is checked as R-MAL-044 reads
  its content.
- **Vulnerabilities.** A model is never sent to the image scanner: the scanner takes manifests of repositories of the format `oci`
  (R-VULN-033), and an Ollama repository is not one. Every Ollama version is `not_covered`.

Acceptance criteria:

- Integration (`ollamalocal`, OL-2, the malware scanner's stand-in in process as the area `malware` runs it): a pushed model whose
  template layer is the EICAR stand-in serves its manifest and refuses that blob 403 `DENIED` with the text; the GGUF layer gets the
  model check's verdict; no `vuln_image_scan` row is written for the push.

### R-OLL-018 · A model on the package screens
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-5): [view_model.go](../../../internal/formats/ollama/view_model.go) (the version's metadata, read through the
port's `StoredFile`; the version's size, the model's and not the tag file's, by `ViewSizes` of [view.go](../../../internal/formats/ollama/view.go)),
[ollama-model.ts](../../../web/src/app/views/packages/ollama-model.ts) and the tab **Model** of
[package-version-view.ts](../../../web/src/app/views/packages/package-version-view.ts), the words of
[content-shape.ts](../../../web/src/app/views/repositories/content-shape.ts); unit `TestR_OLL_018_AModelsPageReadsItsConfigAndTextLayers`,
`TestR_OLL_018_ALongTextLayerIsShownInPartAndAListByItsChildren`; integration, the subtest R-OLL-018 of
`TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost` ([view_test.go](../../../test/integration/ollamalocal/view_test.go)), and for a withheld tag
`TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid`; web unit "An Ollama tag's page" of `package-version.spec.ts`; renders
`package-ollama-versions`, `package-version-ollama*`, `repository-ollama*`. A remote's tags (LF-3): the view `ollama_remote_tags` of
[00245](../../../internal/meta/postgres/migrations/00245_ollama_remote_tags.sql) and the statements that restate it
([Q-OLL-59](#q-oll-59--a-remotes-tag-is-listed-with-the-key-of-a-tag-the-format-does-not-rank)); unit
`TestR_OLL_018_ARemotesFetchedTagHasTheModelPage`, integration `TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage`
([versions_test.go](../../../test/integration/ollamaremote/versions_test.go)); renders `package-ollama-remote-versions`, `package-version-ollama-remote*`
(the tag a rule marked, its manifest's properties: storage.md Q-STOR-799, Q-OLL-64). A cloud model (OLL-LOOKUP, Q-OLL-66): the member
`cloud` of [view_model.go](../../../internal/formats/ollama/view_model.go), `storedCloud` of [view.go](../../../internal/formats/ollama/view.go),
`cloudNote` of [package-version-view.ts](../../../web/src/app/views/packages/package-version-view.ts); unit
`TestR_OLL_018_ACloudModelsPageNamesWhereItRunsAndNoSize` (milliseconds, the recorded manifest and config), web unit "R-OLL-018 a cloud
model says where it runs …" of `package-version.spec.ts`; render `package-version-ollama-cloud`. A tag stored without the config or a
text layer its page reads (a client that fetched the manifest alone) is incomplete, and its page takes the facts, the texts and the params
from the oldest copy of the same manifest digest that holds them (CARD-FOLLOW, [api-and-ui.md Q-UI-2413](../api-and-ui.md#q-ui-2413--an-incomplete-copy-is-described-by-a-complete-copy-of-the-same-content));
unit `TestR_OLL_018_ATagWithoutTheBlobsItsPageReadsIsIncomplete`. The bound of the texts (Q-OLL-15530): `textLayers` of
[view_model.go](../../../internal/formats/ollama/view_model.go); unit `TestR_OLL_018_AModelsPageReadsAtMostEightTexts`,
`TestR_OLL_018_TheTextsOfAPageAreChargedToTheMemoryGuard`, a web unit; render `package-version-ollama-texts`.

A model is named by its name and a version by its tag; a digest is a detail with a copy action ([api-and-ui.md](../api-and-ui.md)
R-UI-283).

| Where | What |
|---|---|
| The version's head | the tag and the total size, of a cloud model in its place "Cloud model: runs at ollama.com, nothing to download." (Q-UI-2388); the facts line of the platform's block of a model's facts ([api-and-ui.md](../api-and-ui.md) R-UI-287): parameters (`model_type`, written with its word: "8.0B parameters"), quantisation (`file_type`, such as `Q4_K_M`), format (`model_format` in the word a person knows: **GGUF**, **MLX (safetensors)** for Ollama's mlx runner, **Safetensors**), architecture (`model_family`), each where the config names it |
| Sections | the template, the system prompt, the parameters (`params`, as a table of its JSON members), the licence (each layer's text); a model list's children by runner and format |
| Commands | `ollama pull <host>/<name>:<tag>` (and `ollama run`), with the bound host the setup names (R-OLL-019) |
| Details | the model's other facts (the capabilities, such as `completion`, `tools`, `vision`, `thinking`; the context length where the config names one; the families; the minimum Ollama version, `requires`); the manifest's digest, each layer's media type, size and digest |

- The facts are the version's `metadata.modelFacts` (R-UI-287), read from the config blob (at most 64 KiB) when the page is shown, and the
  sections from the text layers (each shown up to 256 KiB, a longer one says so and links its download), through the blob store
  (Q-OLL-14); nothing of them is stored in a table. The page reads at most eight text layers and 1 MiB of them together, the licences last, and names the
  number of the others with a link to the tab **Files** ([Q-OLL-15530](#q-oll-15530--a-models-page-reads-at-most-eight-texts-and-1-mib-of-them)).
- A cloud model (Q-OLL-66) is a model whose config names a `remote_host`: its metadata member `cloud` names the host and the model there
  (content of the config, as `modelFacts` is), and its size is unknown in every list (`ViewSize.Unknown`), never the config's bytes. A
  tag no larger than 64 KiB is read for it once more, its manifest and config.
- A tag a restore's replay withholds (R-OLL-020) lies in the trash can, so it has no page and the screens list it nowhere; the read of the
  page's files (`OllamaStoredFile`) finds live items only.
- A tag a remote fetched is a version with the same page and size once a client pulled it or the probe's download stored its model, as
  an OCI remote's tag is ([oci.md](oci.md) R-OCI-036), its time the fetch's; before that, the catalogue's lookup (R-OLL-016). A replay
  acts in no remote (R-OLL-020), so nothing withholds a remote's tag.

Acceptance criteria:

- Web unit tests of the version page with a model and a list; renders of the version page in both schemes, wide and narrow, with
  realistic facts (render check `hash-primary` passes).

### R-OLL-019 · Client setup: the snippets and the guide
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-5): [setup.go](../../../internal/formats/ollama/setup.go) and [guide/](../../../internal/formats/ollama/guide/),
the server's answer whether a bound host is private in [bound_host.go](../../../internal/api/v1/bound_host.go)
([Q-OLL-45](#q-oll-45--the-server-resolves-a-bound-host-only-for-a-format-whose-text-asks)); unit `TestR_OLL_019_TheSetupOfABoundHost`,
`TestR_OLL_019_WhetherABoundHostIsPrivate`; renders `setup-ollama-local` (unbound, bound, the guide), `setup-ollama-remote`; the manual's
[ollama.md](../../manual/formats/ollama.md) with the shot `setup-ollama`. The private case is rendered by the unit test's snippets, not
in the profile, whose hosts are not bound.

The setup screen of a repository (R-UI's setup, `formats.Setup`) shows, with the bound host of the repository filled in:

```shell
# Pull (a public repository needs nothing else)
ollama pull ollama.quader.example.com/library/llama3.2:3b

# A private repository or a push: add the Ollama server's public key under User settings, Ollama keys (once per server)
cat /usr/share/ollama/.ollama/id_ed25519.pub   # Linux service; macOS: ~/.ollama/id_ed25519.pub

# Push a model of the server under the repository's host
ollama cp llama3.2:3b ollama.quader.example.com/team/llama3.2:3b
ollama push ollama.quader.example.com/team/llama3.2:3b
```

*(example; `ollama.quader.example.com` the bound host)*

- **Where the key lives**, per installation, from Ollama's FAQ [V-doc]: `~/.ollama/id_ed25519.pub` (macOS),
  `/usr/share/ollama/.ollama/id_ed25519.pub` (Linux service), `C:\Users\<username>\.ollama\id_ed25519.pub` (Windows), `/root/.ollama/…`
  in the container image. It is the key of the server process, not of the user who types `ollama`.
- **A private network.** When the bound host resolves to an address that is not public, the screen says that Ollama refuses to read
  a model's file from it unless a proxy applies, and shows how the server gets `HTTPS_PROXY` (and that the host must not be in
  `NO_PROXY`): `systemctl edit ollama.service` with `Environment="HTTPS_PROXY=http://proxy.example.com:3128"` (Linux),
  `launchctl setenv HTTPS_PROXY …` and a restart of the app (macOS), the user's environment (Windows), `-e HTTPS_PROXY=…` (container).
  Quader cannot answer differently, because every answer it could give names its own host. Without a proxy such a Quader serves a GGUF only
  to a pull with `--insecure`, which speaks `http://`; an Ollama older than its change of 2026-10-16 (#19065) has no exemption for a proxy
  [V-code]. Whether the host is private is the screen's question to the server, which resolves it.
- **No bound host.** The screen says that Ollama reaches a repository only through a host bound to it, names the `host_roots` value an
  administrator adds, and shows no command.
- **Cache fill on the host's endpoint.** A further endpoint has `cache_fill: false` by default (endpoints.md R-EP-019), so a remote, or
  a virtual repository with a remote member, bound on it serves only what it already holds. The note of an unbound repository, the
  guide and the manual say so in one line each and name `cacheFill: true` of the chart's endpoint for a host that should fill.
- **No token.** Ollama sends none, so the screen offers none: its credential row says that Ollama signs with the server's key and links
  **User settings › Ollama keys**; its address is the bound host, as a Terraform repository's is.
- A remote's screen also shows the remote's public key (R-OLL-011) in its details.
- **A virtual repository and the library** ([Q-UI-2199](../api-and-ui.md#q-ui-2199--a-virtual-guide-says-how-the-clients-own-defaults-come-through-it)): its guide says that a model named without a host
  comes from the Ollama library, past Quader, and through the repository is `<bound host>/library/<model>:<tag>` from a remote of the
  library.

Acceptance criteria:

- Unit `TestR_OLL_019_*` of the setup data; the guide's page; the manual's setup shot pair; renders of the setup with and without a
  bound host, public and private.

### R-OLL-020 · Deletion, and Ollama data in backups and restores
Priority: **P2** · Covers: quader-only

Status: **Built** (OL-7; on the platform's journal since 2026-12-22, package JOURNAL-OLLAMA):
[linker.go](../../../internal/formats/ollama/linker.go), [hooks_remove.go](../../../internal/formats/ollama/hooks_remove.go),
[hooks_replay.go](../../../internal/formats/ollama/hooks_replay.go), [restore.go](../../../internal/formats/ollama/restore.go),
[00345_ollama_replay_trash.sql](../../../internal/meta/postgres/migrations/00345_ollama_replay_trash.sql); the sweep (package SHARED-LAYER):
[formatdata/ollama/sweep.go](../../../internal/formatdata/ollama/sweep.go) on [layersweep](../../../internal/formatdata/layersweep/layersweep.go).

- A version (a tag) or a manifest is deleted through the management API and the screens (R-STOR-018); no Ollama command deletes on a
  registry. The hooks remove what no other manifest of the name references (R-OLL-005).
- **A layer no model names any more is removed by the task `ollama-sweep`** (`45 * * * *`, queue `maintenance`, exclusive), as OCI's is
  ([Q-OLL-80](#q-oll-80--a-sweep-takes-the-layer-that-only-deleted-models-shared)): once no manifest of the name names it, one in the trash
  can included, no unfinished upload of the name holds its digest, and it is older than `oci.unreferenced_blob_grace` (# default `24h`), in a
  local repository. That covers a layer two deleted models shared, a list's child, and what a push left that broke off before its manifest.
  Until then the layer stays stored and readable by its digest under the name.
- **A name that holds a model without its row keeps every file**, as OCI's does
  ([Q-OCI-71](oci.md#q-oci-71--the-sweep-removes-one-blob-item-per-transaction-under-the-lock-of-the-names-package-and-reads-the-references-again)):
  a manifest, live or in the trash can, or a list's child. The run logs the name once at `warn` and writes the row of a live one again from
  its stored bytes ([Q-OCI-362](oci.md#q-oci-362--the-sweep-writes-the-row-a-stored-manifest-lost)); a push of the model writes it too.

```mermaid
flowchart LR
  D1["model A deleted"] --> T["trash can:<br/>A, B and their own layers"]
  D2["model B deleted"] --> T
  D1 & D2 -.->|"the other one may be restored"| L["shared layer:<br/>stays, no model serves it"]
  T -->|"the last deletion that names it is purged"| S["ollama-sweep, hourly"]
  L --> S
  S -->|"asked again under the name's lock"| X["removed: audit event with the reason,<br/>journal entry, bytes freed by gc"]
```

- The sweep removes nothing while deletions are paused (R-HA-025) and ends with `paused`; its result holds `scanned`, `removed`, `kept`
  and `held`, the repositories where it left a name with the reason; `{"dryRun": true}` counts alone. Each file writes `artifact.deleted` with `reason: unreferenced` as the system actor `removal`, and each
  name's files one journal entry, which a restore replays (Q-ARCH-1532). `quader_ollama_sweep_blobs_removed_total` counts them.
- A remote's cached tag is removed by a cleanup rule as its cache evicts it, with the rows of what goes and no journal entry: a replay
  acts in no remote ([Q-OLL-64](#q-oll-64--a-rule-on-a-remote-ollama-repository-cleans-its-cached-tags-as-ocis-are-cleaned),
  storage.md R-STOR-039).
- `ollama_manifests` and `ollama_references` have the backup export class `data`.
- **After a restore a local repository serves every model and tag as the source did** (R-HA-054). The files of a model follow the platform's
  journal ([storage.md](../storage.md) Q-STOR-792), and its replay moves them through the trash can
  ([Q-OLL-77](#q-oll-77--a-models-files-follow-the-platforms-journal-and-a-push-is-journaled-by-its-tag)):

| After the backup | After the restore |
|---|---|
| a model or a tag was deleted | in the trash can; a pull answers 404 `MANIFEST_UNKNOWN`. An administrator restores it from there |
| it was restored from the trash can, pushed again, or moved away and back | served, also where the backup held it in the trash can |
| a tag was moved to a model the backup holds, or a new tag was set on one, a list's child included | the tag names that model |
| a tag was moved to a model first pushed after the backup | the tag names the model of the backup; the new one is lost with the time since the backup |
| that tag was then deleted | the tag is gone |

```mermaid
sequenceDiagram
  participant A as Administrator
  participant Q as Quader
  participant J as Revocation journal
  A->>Q: delete team/llama:1b
  Q->>J: artifact.deleted {removed: tag, manifest, its blobs}
  A->>Q: push team/llama:2b
  Q->>J: artifact.deployed {stored: the tag 2b}
  Note over Q: restore to a backup from before both
  J->>Q: 1b: every file of the entry, and the layers no served model names, into the trash can
  J->>Q: 2b: its manifest with all it names back from the trash can or live, then the tag
  Note over Q: 1b answers 404, 2b is served
```

- **A withheld model is gone as a whole**, by the rule the owner gave OCI images (Q-OCI-278): its config and the layers no served manifest
  of the name names go to the trash can with it and answer 404 `BLOB_UNKNOWN`; a layer a kept model shares stays
  ([Q-OLL-78](#q-oll-78--a-replayed-removal-is-refused-by-nothing-and-a-withheld-model-takes-its-layers-with-it)).
- **No model is served without a file it names**: the replay and a person's restore from the trash can bring a model back whole or not at all
  ([Q-OLL-79](#q-oll-79--a-restore-that-would-serve-a-model-without-a-file-it-names-is-refused)). The replay deletes nothing.
- A manifest is **served** when its own item is live, or when a live list names it and its blob is live: a list's children are blobs (R-OLL-013).
- Only signed entries are replayed (R-HA-054), and the replay checks each against the stored files: an entry may withhold a model or move a tag to
  another stored one, never bring in other bytes ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)).

Acceptance criteria:

- After `quader admin post-restore` on a copy of the database, each tag, each manifest by tag and by digest, and every blob a served manifest
  names are what the source served for each row of the table, and what only a model names that is not served answers 404; what the sweep took
  stays gone (`TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid`, area `ollamalocal`).
- The shared layer of two deleted models stays while either can be restored, and is gone with its trace after the last purge and a sweep. A
  push of a manifest alone, at the moment of the sweep, either keeps its files or is refused with `MANIFEST_BLOB_UNKNOWN`, never stored without
  one (`TestR_OLL_020_ALayerOnlyDeletedModelsSharedLeavesWithTheSweep`, `ollamalocal`).
- A model, a list's child and two models in the trash can without their rows keep every file of their names, the neighbour name is swept, and
  after a push each name is swept as before (the same test).

### R-OLL-021 · Test suites and their cost
Priority: **P2** · Covers: quader-only

Status: **Built**: the unit, kit and integration tiers of OL-1 to OL-4; the e2e set `ollama` with the real `ollama serve`
(OL-6): [ollama_test.go](../../../test/e2e/ollama_test.go), the image of [test/e2e/ollamaclients](../../../test/e2e/ollamaclients), the
stub and its proxy in the cluster from [deploy/dev/ollamastub.yaml](../../../deploy/dev/ollamastub.yaml), the leg `e2e (ollama)` and the
nightly's `format-ollama` ([e2e.md](../../developer/e2e.md#the-ollama-tests)). The renders are OL-5's.

| Tier | What | Data | Seconds [I] |
|---|---|---|---|
| Unit (`internal/formats/ollama`, `internal/formatdata/ollama`) | grammar, routes, the reader, hooks, the push sequences on the kit's memory host, probes, the lookup with ollama.com's tags, the setup data | recorded manifests, configs and tags pages of a few KB; blobs of bytes | 10 package seconds |
| Kit | `formattest.Run` with the format's fixtures (checks 11, 18, 19, 22, 24) | fixtures | 0.1 |
| Integration (`test/integration/ollamalocal`, `ollamaremote`, `ollamavirtual`, one shard) | R-OLL-006 to R-OLL-017 against the stack and `test/ollamastub` in process; R-OLL-020 through `quader admin post-restore` | blobs of bytes to 8 KiB; declared sizes for the bounds | 45 |
| e2e (`e2e (ollama)`) | `ollama pull` through a remote with `HTTPS_PROXY`, `ollama cp` and `ollama push` to a local repository with the pod's key registered, `ollama pull` of the pushed model through a virtual repository (Q-OLL-15) | a model of a 128-byte GGUF, four text layers and a config, about 2 KB with its manifest | the set 5.3 to 5.7 s and its step 34 to 38 s [V, locally]; the leg about 9 minutes in CI and in the nightly |
| Renders | the creation forms, the model's version page and a cloud model's, the lookup on the tab Upstream, the setup, the user's Ollama keys | one model with a list; the lookup's and the cloud tag's answers in the browser | 18 tests |

Every behaviour is tested once at the cheapest tier: the protocol sequences that no stock client sends in CI (the tensor push, a list,
the parts after a revocation) are recorded sequences in the integration tier; the e2e set is the one place the real client meets the
handshake, the grant and the public-address rule.

What the set showed of Ollama 0.40.22 [V-e2e], beside the manifest's row of the client facts: a push of six blobs signs twelve token
requests, one of the scope `pull` and one of `push` per blob.

## Test plan

The tiers, data and cost are R-OLL-021's; the plan states each package's share and what it adds to every leg
([test-cost.md](../../developer/test-cost.md) §17 and §30 to §33).

## Changes to other pages

Made in this change: R-EP-022, R-EP-023, Q-EP-108 to Q-EP-110, H-3116 and the host-roots table's row ([endpoints.md](../endpoints.md)); R-OCI-043 and Q-OCI-284
([formats/oci.md](oci.md)); R-AUTH-049, R-AUTH-050, Q-AUTH-681 to Q-AUTH-683 and H-3117 ([identity-and-authentication.md](../identity-and-authentication.md));
the session bound's default of 150 GiB in R-STOR-117 and Q-STOR-710 ([storage.md](../storage.md)), R-OCI-051 and Q-OCI-305
([formats/oci.md](oci.md)) and ADR-390, with this page named in R-STOR-118 and R-UI-287; R-UI-284 and Q-UI-1981
([api-and-ui.md](../api-and-ui.md)); R-MAL-045 ([malware-scanning.md](../malware-scanning.md)); Q-HF-59 and the Deferred line
([formats/huggingface.md](huggingface.md)); H-3118 ([bastion.md](../bastion.md), closed by Q-BAS-563 on 2026-12-14); the presets' rows in R-REPO-062's table; ADR-380 to
ADR-383; the page's row in
[spec/README.md](../README.md). Made by OL-3: the format's rows in R-OPS-049's and R-REPO-065's tables, the preset repositories in
R-REPO-066, `TokenSigner` in R-ARCH-008 (ADR-401), the sealed column in R-ARCH-021. Made by the packages that build L2 (the plan's
checklist): R-SIG-063's table, R-ARCH-003's tree, and the client-facing tables of the README.

## Deferred

The Ollama client's `ollama run` against Quader (it reads the stored model, which the pull's digest check already proved); the rest of
ollama.com's web pages (its search, a model's description, `ollama signin`; only a model's tags page is read, at a person's lookup, Q-OLL-65, Q-OLL-75);
a mirror pass over a whole upstream namespace (no upstream lists a namespace's models).

## Security notes

- **The key is the credential.** Quader stores only the public half of an Ollama key; the private half stays on the Ollama server. A key
  acts with its owner's rights within its scope, like a personal access token, and is revoked the same way (R-AUTH-049). Whoever can
  read `id_ed25519` of an Ollama server acts as that key's owner at Quader, as at ollama.com.
- **A blob's `Location` is a bearer URL for 24 hours** (R-EP-023): anyone who obtains it reads that one blob with the key's rights until
  it ends or the key is revoked; Ollama's server log can hold it, as Go's errors print a URL with its query [I]
  ([H-3116](../endpoints.md#h-3116--a-blobs-grant-is-a-bearer-url-for-24-hours)).
- The remote's private key is sealed with the stored-secret key ring and is used only to sign a token request to its own upstream's
  host (R-OLL-011).
- A model deleted after a backup is moved to the trash can by the restore's replay, never deleted by it; whoever holds the key ring can sign an entry that withholds a
  model or points its tag at another stored one at the next restore ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)).
- Model files are the upstream's or the pusher's content: the template, the system prompt and the licence are shown as text and never
  run by Quader; a GGUF is checked by the model check (R-OLL-017). Ollama's `from` of a layer can name a file path of the machine that
  built the model; it is stored as it came and shown nowhere.
- ollama.com's tags page is untrusted input read at a person's lookup alone (Q-OLL-65, Q-OLL-75): at most 2 MiB, scanned once for links
  of the model's own name, each tag held to the tag grammar of R-OLL-002; of a row's text, at most 8 KiB, only a size, a context window,
  inputs, a cut digest and the mark MLX in their fixed forms (Q-OLL-73), nothing else of the page kept or shown; the request carries no
  credential and follows a redirect only on ollama.com. What it listed is kept in `ollama_listed_tags` in the same fixed forms, and a run
  reads it back through the same tag grammar (Q-OLL-76). No push, run, worker or check reads the page. A cloud model's host is shown as
  text from its config (at most 255 bytes, never a link).

## Decisions

Each question below was decided by the development agent from the listed options; the choices stand until the owner objects.

### Q-OLL-1 · A format of its own, on the platform's registry services, reading its manifests itself

Status: **Decided by the development agent** on 2026-12-11, planning L2 — selected from the options below; it stands until the owner
objects.

Context: FULL.md's L2 names Ollama "a format of its own on the OCI format's internals (its manifest parser, blob store, upload sessions
and remote engine)". The OCI format's manifest reader (`internal/formats/oci/manifest`) imports `oci/rows` and reads image configs and
Helm charts; a format may not import a sibling's tree (R-ARCH-008, `formatAllowed` of
[imports.go](../../../internal/archtest/imports.go)). The blob store, upload sessions, the remote engine, the token service, registry
tokens, the enforcement point below `/v2/` and bound hosts are the platform's, no format's.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A mode of the OCI format | Ollama's routes and names inside `internal/formats/oci` | One package | The OCI format's tables, its image scanning (keyed on the format `oci`), its screens and its e2e leg all meet Ollama; five protocol differences become branches in a P1 format's hot path |
| (b) A format of its own on the platform's services, with its own reader of its manifests (chosen) | `internal/formats/ollama` with about 200 lines that read Docker schema 2 and the list on `internal/formats/untrusted` | No exception to R-ARCH-008; no edit of the OCI format; the image scanner never sees a model by construction; a constant addition to tests | The schema's reading exists twice, both on the same bounded reader |
| (c) As (b), importing the OCI reader through an allowlist entry | One reader | Shared hardening | A sibling import against R-ARCH-008's grain, with `oci/rows` behind it; L4 edits the same reader in parallel |
| (d) As (b), the reader moved to a neutral leaf first | One reader in the right place | Clean | A refactor of a built P1 format and every importer, in parallel with L4 |

**Choice:** (b). **Rationale:** what Ollama shares with OCI that is worth sharing is already the platform's; the schema reading is the small
part, and keeping it apart leaves L4 and the OCI format untouched. **Applied in the spec:** R-OLL-001, R-OLL-004; ADR-380.

### Q-OLL-2 · An Ollama client reaches a repository only through a host bound to it

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A bound host per repository, `/v2/` there the format's (chosen) | Ollama's grammar has exactly a namespace and a model; the upstream's namespace (`library`, a Hub organization) stays as written | An administrator binds a host per repository Ollama uses; a virtual repository makes it one per team (Q-OLL-4) |
| (b) Path mode, the namespace carrying `<p>--<r>` | No binding | A name no person writes; the upstream's namespace is lost |
| (c) A host bound to a project, the namespace a repository key | One host per project | A remote of `registry.ollama.ai` needs `library`, a Hugging Face remote the organization: both lost |

**Choice:** (a). The path `/api/ollama/<p>/<r>/v2/` stays for tools and tests (INV-6). **Applied in the spec:** R-OLL-001; R-EP-022.

### Q-OLL-3 · Names and tags are folded to lower case; the upstream is asked as the client wrote them

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Folded for storage and decisions, the first spelling shown, the request's spelling sent upstream (chosen) | Ollama treats `Llama3:8B` and `llama3:8b` as one model; a pattern or claim matches every spelling; the Hub answers its canonical case without a redirect | The screens keep one more property |
| (b) Stored as written | Nothing to fold | Two spellings make two packages that Ollama sees as one |
| (c) Folded, and sent upstream folded | Simplest | Every request to the Hub costs a redirect, and a registry that compares with case would miss |

**Choice:** (a). **Applied in the spec:** R-OLL-002.

### Q-OLL-4 · All three classes in L2

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

Context: each repository an Ollama client uses needs a host an administrator binds (`host_roots` is the endpoint's configuration, R-EP-006).

| Option | For | Against |
|---|---|---|
| (a) Local, remote and virtual (chosen) | One bound host per team serves its own models and every upstream it reads; the virtual class's resolution and deploy target are the platform's | About 1.5 builder-days (OL-4) |
| (b) Local and remote; virtual later | Smaller | A team needs a host per remote and one for its own models, each an administrator's change |

**Choice:** (a). **Applied in the spec:** R-OLL-001, R-OLL-015.

### Q-OLL-5 · A blob's GET answers 200 with its body and a Location that authorizes the parts

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 200, the body, and `Location` naming the same blob with a grant (chosen) | Every client gets the blob from one `GET`; Ollama finds its `Location` [V-code]; the Hub answers its generated blobs the same way [V-live] | Ollama closes the body unread: what the replica sent before the close is spent ([H-3111](#h-3111--a-tensor-models-blob-is-read-twice)) |
| (b) 307 to the grant URL, which answers 200 | A clean redirect | Ollama follows a same-origin redirect and then needs a `Location` on the 200 anyway; one more round trip |
| (c) 307 to a signed link of the object store (R-STOR-070) | No replica in the data path | Needs the switch, a public bucket, no encryption and no Bastion; its life is at most an hour (R-STOR-070) |

**Choice:** (a). **Applied in the spec:** R-OLL-007; ADR-383.

### Q-OLL-6 · The grant of a blob lives 24 hours

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

Context: Ollama reuses one URL for every part and retry of a blob; a part stalled for 30 s is retried without limit; a part whose
answer is a refusal is written into the file and found only at the digest check [V-code].

| Option | For | Against |
|---|---|---|
| (a) 24 hours, never past the credential's expiry, decided at every use (chosen) | Outlives the download of the largest model at modest speed; `registry.ollama.ai`'s R2 links live as long (86,400 s) [V-live]; a revoked key ends it at once | A bearer URL of one blob for a day (H-3116) |
| (b) `server.download_grant_ttl` (300 s, at most 3,600 s) | One rule | A download that runs longer fails at its end with a digest mismatch, and Ollama starts it again |

**Choice:** (a). **Applied in the spec:** R-OLL-007; R-EP-023; ADR-383.

### Q-OLL-7 · The tensor path's bodyless POST opens a session

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A `POST ?digest=` with no body: 201 when held, else 202 and a session; with a body: monolithic (chosen) | What `transfer/upload.go` expects [V-code]; the OCI rule for a body stays | The format's handler tells the two by the body |
| (b) As R-OCI-011: monolithic always | One rule | Every tensor push fails with a digest mismatch of the empty body |

**Choice:** (a). No `X-Direct-Upload-URL`: Quader has no second upload host. **Applied in the spec:** R-OLL-008.

### Q-OLL-8 · A model list's children are blobs, recorded at the list's commit

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) A child is a blob item of the name; the list records it as `child`, the child's commit its own references (chosen) | Ollama pushes and fetches children as blobs [V-code]; one item per child; the cascade removes a child with its last list | A child is read twice at a local push: as a blob and as a model |
| (b) A child is a manifest item | The OCI shape | Ollama asks `/blobs/<digest>` for it; a second address per child |

**Choice:** (a). **Applied in the spec:** R-OLL-004, R-OLL-005, R-OLL-009, R-OLL-012.

### Q-OLL-9 · The Ollama view of Hugging Face is a preset of the Ollama remote

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) An Ollama remote of `https://huggingface.co/`, the preset `huggingface-gguf` (chosen) | What the Hub builds is passed through: its template conversion, params and quantisation choice; nothing to build in Quader; the GGUF is one object with the Hugging Face remote's | Two remotes when a team wants both clients |
| (b) A view of Quader's Hugging Face remote, building Ollama manifests from stored GGUF files | One remote | Quader would rebuild the Hub's conversion of a chat template into Ollama's, its choice of the default quantisation and its params, and track them as they change |

**Choice:** (a). **Applied in the spec:** R-OLL-014; [formats/huggingface.md](huggingface.md) Q-HF-59.

### Q-OLL-10 · A remote holds an ed25519 key of its own, generated at its creation

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Generated in the creation's transaction, sealed, its public half shown (chosen) | Private models at ollama.com and a remote of another Quader work by registering one shown key; nothing to type | A sealed row per remote |
| (b) An uploaded private key | An existing account's key | A secret pasted into a form; the plain path gets a step |
| (c) No key | Nothing to build | A private upstream model is unreachable, and a remote stops if the upstream starts to challenge every request |

**Choice:** (a). **Applied in the spec:** R-OLL-011.

### Q-OLL-11 · A remote's artifact limit is the session bound's 150 GiB

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) 161,061,273,600 bytes, 150 GiB, the default of `storage.uploads.max_size` and of the OCI remote ([storage.md](../storage.md) Q-STOR-710, [oci.md](oci.md) Q-OCI-305) (chosen) | One number both ways: a model one Quader takes, another Quader's remote of it fetches; admits `qwen3:235b` (142 GB) and refuses `llama3.1:405b` (243 GB) and `deepseek-r1:671b` (404 GB), each an administrator's deliberate choice [V-live sizes] | Three times the Hugging Face remote's 50 GB |
| (b) 100 GB | A round number above `gpt-oss:120b` (65 GB) | Refuses `qwen3:235b`, which a push of the same Quader takes |
| (c) 50 GB, as Hugging Face | One value with that remote | Refuses `gpt-oss:120b`, a model a plain user pulls |
| (d) 500 GB | Everything of the library | One click fills hundreds of GB of storage; above what a push takes |

**Choice:** (a), a value in the field (ADR-358). **Applied in the spec:** R-OLL-001, R-OLL-010.

### Q-OLL-12 · A remote reads a manifest's type from its document when the upstream labels it JSON

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `Content-Type` when it is a manifest type, the document's `mediaType` when it is `application/json`, else refused (chosen) | The Hub's view labels its manifests `application/json` [V-live]; Ollama itself reads the document | — |
| (b) `Content-Type` only | Strict | The Hub's view is unusable |

**Choice:** (a). **Applied in the spec:** R-OLL-012.

### Q-OLL-13 · An upstream's tags are looked up by name

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The held tags, and a tag the person types, looked up with one manifest request (chosen) | No upstream lists tags [V-live]; one request per question | A person must know a tag (R-OLL-016) |
| (b) Read the tags from ollama.com's web pages | A list | A page is no API: it changes without notice, and it exists for one upstream |

**Choice:** (a). **Applied in the spec:** R-OLL-016. *Revised on 2026-12-18 for the preset `ollama`* by
[Q-OLL-65](#q-oll-65--a-lookup-by-name-lists-the-tags-ollamacom-shows-of-the-model): the owner's first lookup of a model without
`latest` found nothing, which costs more than a page that may change, since a page that lists nothing leaves this choice in place.

### Q-OLL-14 · A model's facts are read from its config and text layers when shown

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) Read from the blob store when the page is shown, bounded (chosen) | No column, no migration when Ollama adds a field; the OCI format reads an image's config the same way (R-OCI-040) | A read of up to five small blobs per version page |
| (b) Columns written at the commit | One read | A migration per new fact; a remote's rows need a backfill |

**Choice:** (a). **Applied in the spec:** R-OLL-018.

### Q-OLL-15 · The e2e set: `ollama pull`, `ollama cp` and `ollama push`, through a proxy, no `ollama run`

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

Context: the cluster's Quader resolves to a private address, so Ollama reads a GGUF from it only through a proxy (R-OLL-019).

| Option | Cost [I] | For | Against |
|---|---|---|---|
| (a) Pull through a remote, `cp` and push to a local repository, pull of it through a virtual repository; the server with `HTTPS_PROXY` to a CONNECT proxy of the test upstream (chosen) | The set about 30 s, a 128-byte GGUF | The real client meets the handshake, the grant, the parts and the public-address rule once each, on the path the setup screen documents | A proxy in the cluster's test upstream |
| (b) As (a), with `--insecure` instead of a proxy | As (a) | No proxy | `--insecure` makes the registry `http://`, a path no installation uses |
| (c) As (a), and `ollama run` of a real small model | Proves loading | 271 MB for `smollm2:135m`, CPU minutes; the digest check already proves the bytes |

**Choice:** (a). **Applied in the spec:** R-OLL-021. Built (OL-6): the proxy is the test upstream's, which opens every tunnel at the
cluster's edge; the set took 5.3 to 5.7 s, not the 30 s estimated.

### Q-OLL-16 · The client image carries the release's `ollama` binary alone

Status: **Decided by the development agent** on 2026-12-11 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) `bin/ollama` out of the release's `ollama-linux-<arch>.tar.zst`, pinned with its SHA-256 from `sha256sum.txt`, on a slim base (chosen) | The released binary, verified; an image of about 100 MB [I] | A cache miss downloads 1.7 GB (amd64) once [V: the release's assets] |
| (b) `go build` of the pinned commit | The source | CGO and C++ for minutes on every cache miss; a build that is not the release's |
| (c) The `ollama/ollama` image | Nothing to build | GPU libraries of gigabytes in a leg that runs no model |

**Choice:** (a); the builder measures (b) and takes it if its cache miss is cheaper. **Applied in the spec:** R-OLL-021.

Measured on 2026-12-12 on the development machine (`linux/arm64`, a load average of 20 on 20 cores) [V]: (a) 67 s on a cold build
cache, 62 s of it the fetch stage (the download of 1.7 GB about 40 s), 2 s warm, an image of 144 MB; (b) about 70 s of build steps (the
Go build 50 s) plus the pull of the Go image, and a binary that names itself 0.0.0 unless the release's linker flags are repeated. A cache
miss of (b) is not cheaper, so (a) stays.

### Q-OLL-17 · A tag is no ranked version: a model's tags are listed by their push

Status: **Decided by the development agent** on 2026-12-12, building OL-1 — selected from the options below; it stands until the owner
objects.

Context: a tag names a size and a quantisation (`3b`, `70b-instruct-q4_K_M`, `latest`), not a release; the package view orders versions by
the format's `Compare` and `SortKey`, and the lists by the newest first.

| Option | For | Against |
|---|---|---|
| (a) Every tag an unranked string: `Compare` by bytes, the sort key of an unranked version, no pre-release; the lists newest push first (chosen) | No order is invented; the screens show what was pushed last first, as the OCI format's tags | No "newest version" in the sense of a release |
| (b) Read a version out of a tag (`3.2`, `8b`) | Some tags would sort by size | Most tags are no version; a size is no release; the order would differ by model |

**Choice:** (a). **Applied in the spec:** R-OLL-002; [view.go](../../../internal/formats/ollama/view.go).

### Q-OLL-18 · The classes join with the packages that build them

Status: **Decided by the development agent** on 2026-12-12, building OL-1 — selected from the options below; it stands until the owner
objects.

Context: the plan gives OL-1 the presets, `DefaultMaxArtifactBytes` and `DownloadUnitImage`; the catalog accepts each of them only for a
format that declares the class `remote` (presets and the artifact limit are a remote's, R-REPO-062), and the remote is OL-3's.

| Option | For | Against |
|---|---|---|
| (a) OL-1 declares `local`; OL-3 adds `remote` with its presets, its limit and its download unit, OL-4 `virtual` (chosen) | The API never offers a class whose requests fail; each fact lands with the code that uses it | The plan's OL-1 row is narrower |
| (b) All three classes in OL-1 | The plan's row | A remote or virtual repository could be created and would answer every request with a refusal until OL-3 and OL-4 |

**Choice:** (a). **Applied in the spec:** R-OLL-001.

### Q-OLL-19 · A blob that a kept manifest names is not removed

Status: **Decided by the development agent** on 2026-12-12, building OL-1 — selected from the options below; it stands until the owner
objects.

| Option | For | Against |
|---|---|---|
| (a) The removal of such a blob is refused with 409 `DENIED`, naming the manifest; a manifest's removal cascades to the blobs and children no other manifest of the name names (chosen) | A stored model never loses a layer, so every tag pulls whole; the person removes the tag or the list first | A blob is removed in two steps when a model still names it |
| (b) The blob is removed and every manifest that names it with it | One step | Removing one layer takes every tag of every model that shares it, which nobody asked for |
| (c) The blob is removed and the manifests stay | The request as asked | Tags that answer and pulls that fail with `BLOB_UNKNOWN` |

**Choice:** (a). **Applied in the spec:** R-OLL-005.

### Q-OLL-29 · A remote written without its key gets it at its first use

Status: **Decided by the development agent** on 2026-12-12, building OL-3 — selected from the options below; it stands until the owner
objects.

Context: Q-OLL-10 generates the key in the transaction that creates the remote, through the repository service's creation hook, which
the replica's data port runs. `quader migrate` writes the presets of the project `upstream` (R-REPO-067) with no data port and no key ring:
the Job reads only the configuration.

| Option | For | Against |
|---|---|---|
| (a) The data port creates the key when a remote has none, at the API's read or at a signature, once: the insert does nothing on a conflict (chosen) | Every remote has its key when it is first needed, whoever wrote the row; the public half is shown before the first pull | A read of the API may write a row |
| (b) The migration Job gets the key ring | The key at creation everywhere | The Job sees a secret it never needed (R-REPO-077's rule that it reads only the configuration) |
| (c) A sweep at a replica's start | No write on a read | A preset switched on between two starts has no key; a second place that writes keys |

**Choice:** (a); the creation hook stays for every remote a user creates. **Applied in the spec:** R-OLL-011.

### Q-OLL-30 · A lookup without a tag asks the upstream for `latest`

Status: **Decided by the development agent** on 2026-12-12, building OL-3 — selected from the options below; it stands until the owner
objects. *Revised on 2026-12-18 (package OLL-LOOKUP):* at the preset `ollama` the lookup lists the tags of ollama.com's page first
([Q-OLL-65](#q-oll-65--a-lookup-by-name-lists-the-tags-ollamacom-shows-of-the-model)) and asks for `latest` only where the page lists it,
for its size; this choice holds for every other upstream and where the page lists nothing.

Context: R-OLL-016 looks a typed tag up with one manifest request. A person who types only a model's name, of a model the remote never
fetched, would find nothing: no upstream lists tags (R-OLL-016).

| Option | For | Against |
|---|---|---|
| (a) A filter that is no tag asks for `latest`, the tag Ollama pulls when none is named (chosen) | The name alone finds a model the upstream has, as `ollama pull <name>` does; one request | A model without `latest` is found only by a typed tag (at the preset `ollama` lifted by Q-OLL-65; glm-5.4, whose one tag is `cloud`, was not found on 2026-12-18) |
| (b) No request without a tag | No request a person did not type | The plain lookup of a name finds nothing on a new remote |

**Choice:** (a). **Applied in the spec:** R-OLL-016.

### Q-OLL-35 · A withheld model takes its own blobs with it, and a replica keeps the names with a mark in memory

Status: **Decided by the development agent** on 2026-12-12, building OL-7 — selected from the options below; it stands until the owner
objects.
Superseded on 2026-12-22 by
[Q-OLL-77](#q-oll-77--a-models-files-follow-the-platforms-journal-and-a-push-is-journaled-by-its-tag) and
[Q-OLL-78](#q-oll-78--a-replayed-removal-is-refused-by-nothing-and-a-withheld-model-takes-its-layers-with-it): what it withholds stands, the
mark and the set in memory are gone.

Context: R-OCI-033 names what a withheld manifest withholds; a model's blobs are its content, and a pull reads up to sixteen ranges of each
blob, so a check on every blob read must not cost a statement (R-ARCH-027).

| Option | For | Against |
|---|---|---|
| (a) The manifest, its tags and each blob of the name that no manifest without a mark names; the serve check asks the rows only for a name the replica's set `ollama_withheld_names` holds, or while the set is not read (chosen) | A withheld model is served by no route, a shared layer stays; a name without a mark costs nothing; the same shape as OCI's (Q-OCI-278) | A replica learns of a reinstate through the change area: until then it asks the rows, never refuses |
| (b) The manifest and its tags alone | Nothing to keep in memory | A withheld model's GGUF stays readable by its digest |
| (c) Facts read with the item, as OCI's manifests are | No set in memory | Kinds of the item lookup's facts for one format, in the platform's `servefacts` |

**Choice:** (a). **Applied in the spec:** R-OLL-020.

### Q-OLL-36 · A manifest is journaled when its row goes

Status: **Decided by the development agent** on 2026-12-12, building OL-7 — selected from the options below; it stands until the owner
objects.
Superseded on 2026-12-22 by
[Q-OLL-77](#q-oll-77--a-models-files-follow-the-platforms-journal-and-a-push-is-journaled-by-its-tag): the platform's journal names the
files, and `ollama.manifest.deleted` is an audit event without an entry.

Context: a manifest's item can go while its row stays: a kept list names it as a child whose blob is stored (R-OLL-005). A list's child can
go with its blob while it never had a manifest item.

| Option | For | Against |
|---|---|---|
| (a) Journal every manifest whose row a removal drops, a child included; a manifest that stays as a stored child is not journaled (chosen) | A replay withholds exactly what is gone from the name; a kept list stays whole after a restore | A tag removed with such a manifest comes back with a restore, naming a model that is still stored |
| (b) Journal every removed manifest item | The same rule as OCI's | A restore would withhold a model a kept list still names, and the list would lose its child's layers |

**Choice:** (a). **Applied in the spec:** R-OLL-020; [hooks_remove.go](../../../internal/formats/ollama/hooks_remove.go).

### Q-OLL-45 · The server resolves a bound host only for a format whose text asks

Status: **Decided by the development agent** on 2026-12-12 — selected from the options below; it stands until the owner objects.

| Option | For | Against |
|---|---|---|
| (a) The setup and the guide resolve the bound host on the server when a template or a section of the format names `.BoundHostPrivate`, within 2 s (chosen) | The page says what the client will meet without a question to the user; no other format pays a lookup | The server's resolver may differ from the client's (a split horizon) |
| (b) The browser decides from the host's name | No lookup | A name says nothing of its address |
| (c) Always show the proxy's step | Nothing to decide | The plain path of a public installation gains a step it never needs |

**Choice:** (a). A host that does not resolve answers false. **Applied in the spec:** R-OLL-019.

### Q-OLL-51 · The shadowing check asks a remote for the pushed tag, then for `latest`

Status: **Decided by the development agent** on 2026-12-12, building OL-4; revised the same day building LF-3, because the first choice,
option (b), left a model without `latest` unseen — selected from the options below; it stands until the owner objects.

Context: the shadowing check of R-REPO-048 probes a remote member for the name's package document, `<name>/_tags`. No upstream answers a
tags list (R-OLL-016). The first push of a name claims it (R-REPO-023), so the question is the name's, not the tag's: once claimed, the
virtual repository asks no remote for any tag of it.

| Option | For | Against |
|---|---|---|
| (a) The tag or digest the push names, then `latest` while that is not served (chosen) | Sees a model without `latest` by the tag a push names, and every model with `latest` whatever tag is pushed | Two probes for a name no remote serves; a model without `latest` that no remote stores a tag of is still missed when the first push names a tag the upstream lacks (H-4397, Q-OLL-63) |
| (b) The manifest of `latest` alone | One request; the tag Ollama pulls when none is named, as the lookup of Q-OLL-30 asks | A model without `latest` is not seen |
| (c) The pushed tag alone | The very tag | A first push of a tag the upstream lacks claims a served name and hides its tags |
| (d) Every first version undetermined, so only a holder of `manage` pushes it | Nothing passes unseen | A team's first push of every model of its own needs `manage` |

**Choice:** (a). A check that names no tag (a configuration change's, Q-REPO-502) asks for `latest`. **Applied in the spec:** R-OLL-015;
`shadowCheck` of [handlers_manifest.go](../../../internal/formats/ollama/handlers_manifest.go), `documentTarget` of
[remote.go](../../../internal/formats/ollama/remote.go).

**Revised on 2026-12-19** (package OLL-SHADOW): at the preset `ollama` the round of `latest` also read ollama.com's tags page of the model
where both manifests were not served ([Q-OLL-69](#q-oll-69--the-shadowing-check-reads-the-tags-page-ollamacom-lists-after-the-manifests)).
**Revised again on 2026-12-20** by the owner's decision [Q-OLL-75](#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else):
the check reads no page, and option (a)'s "against" holds at every upstream, the preset `ollama` included (H-4397).

### Q-OLL-59 · A remote's tag is listed with the key of a tag the format does not rank

Status: **Decided by the development agent** on 2026-12-12, building LF-3 — selected from the options below; it stands until the owner
objects.

Context: a remote's tags are cache entries; Q-OCI-215 lists an OCI remote's through the view `oci_remote_tags`. The generated key of an
entry, `tag_sort_key`, is OCI's order, which ranks a tag such as `3.2` or `v1` as a version; Ollama ranks none (Q-OLL-17).

| Option | For | Against |
|---|---|---|
| (a) A view `ollama_remote_tags` beside OCI's, its key computed from the tag as the format's `SortKey` writes it, a tag read by the walk of the unranked part on the index of the fetch time (chosen) | A remote lists its tags in the order a local repository lists its own; no column and no index for one format | The rules stand in the view and once more per entry in the statements, as OCI's do |
| (b) The view with `tag_sort_key` | No key of its own | A remote orders `3.2` above `latest` and a local repository the other way round |
| (c) A key per format generated on `remote_cache_entries` | An index on the key | A column every format's entries carry for one format's order, and a rewrite of every entry |

**Choice:** (a). **Applied in the spec:** R-OLL-018; [00245](../../../internal/meta/postgres/migrations/00245_ollama_remote_tags.sql),
[package_view.sql](../../../internal/meta/postgres/queries/package_view.sql), `CatalogueStoredVersions` of
[upstream_catalogue.sql](../../../internal/meta/postgres/queries/upstream_catalogue.sql), `OllamaStoredFile` and `OllamaVersionSizes`
of [ollama.sql](../../../internal/meta/postgres/queries/ollama.sql).

### Q-OLL-60 · A restore from the trash journals the models it brings back

Status: **Decided by the development agent** on 2026-12-14, building M8-P2 — selected from the options below; it stands until the owner
objects. **Built.**
Superseded on 2026-12-22 by
[Q-OLL-77](#q-oll-77--a-models-files-follow-the-platforms-journal-and-a-push-is-journaled-by-its-tag): the platform journals what a restore
brings back.

Context: as OCI's ([oci.md](oci.md) Q-OCI-339): the deletion is journaled at the trash (storage.md Q-STOR-760), and a backup's replay would
withhold a model a person restored from the trash on purpose.

| Option | For | Against |
|---|---|---|
| (a) `ollama.manifest.restored`, journaled, per manifest the restore brings back (a list's child that comes back with its blob included); its replay lifts the mark while the row and an item with the digest are stored (chosen) | The same rule as OCI and the reinstate; never admits other bytes | One more event and handler |
| (b) Journal nothing; `quader admin ollama reinstate` after a restore | Nothing to build | A restored model is withheld after every backup restore until someone acts |

**Choice:** (a). The Bastion feed yields no entry for the event, as for OCI's. **Applied in the spec:** R-OLL-020; [storage.md](../storage.md)
R-STOR-023.

### Q-OLL-61 · A copied tag takes its manifest, a list's children and their blobs, and may be renamed

Status: **Decided by the development agent** on 2026-12-14 (package M8-12) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a tag's version row leads with the tag item alone; the manifest, a list's children and the blobs belong to no version
(R-OLL-005). A copy of the version's items would leave a tag in the target that names nothing it holds.

| Option | For | Against |
|---|---|---|
| (a) A `VersionCopier` that walks the source's rows from the tag: the manifest, a list's children as blobs, every config and layer, bounded at 4096 manifests; the target's rows copied by SQL; renames allowed (chosen) | The target serves the tag whole at the commit; no byte read; the same rule as OCI's (Q-OCI-336); a promotion may rename (`team/llama:rc` to `prod/llama:1`) | A walk per copied tag |
| (b) The items of the version row | Nothing to build | The tag names a manifest the target does not hold |
| (c) No renames | The paths stay the source's | A promotion into a repository whose names differ is impossible, which OCI allows |

**Choice:** (a). The rename is stated once, `Descriptor.CopyRenames`, which the format list and the platform's check read. **Applied in
the spec:** R-OLL-005; [storage.md](../storage.md) R-STOR-119.

### Q-OLL-62 · A remote copies only what it cached

Status: **Decided by the development agent** on 2026-12-14 (package M8-12) — selected from the options below; it stands until the owner
objects. **Built.**

Context: a remote holds the tag document, the manifest and the blobs its clients pulled; a list's child for another runner may never have
been fetched.

| Option | For | Against |
|---|---|---|
| (a) An item of the closure the cache does not hold refuses the copy, item by item, with `ollama_not_cached` (chosen) | The target never holds a tag that names what it lacks; the message names what to pull first; as OCI's `oci_not_cached` | A list is copied only once every child was pulled |
| (b) The copy fetches what is missing | One step for the user | A copy that waits on an upstream, inside a transaction that must not (R-ARCH-019) |

**Choice:** (a). A remote's tag is a cached document, no item: the target's tag item is linked to the manifest item the document names.
**Applied in the spec:** R-OLL-005.

### Q-OLL-63 · A tag the remote stores serves the name in the shadowing check

Status: **Decided by the development agent** on 2026-12-15 (package SW-10, H-4397 narrowed) — selected from the options below; it stands
until the owner objects. **Built.**

Context: the shadowing check reads a remote member's stored package document first (R-REPO-048 steps 1 and 2) and probes its upstream
only when none is stored. Ollama's document `<name>/_tags` is the folder of the tags, which no upstream answers and no remote stores at
its own path; the remote stores one entry per tag it fetched below it. So the check read nothing stored, and the probe asked the upstream
for the pushed tag and `latest` alone (Q-OLL-51): a first push of a tag the upstream lacks, of a model the remote holds as `8b` only,
claimed the name and hid `8b` in the virtual repository.

| Option | For | Against |
|---|---|---|
| (a) The remote adapter declares its document a folder (`formats.FolderDocument`), and an entry stored below it counts as the stored document: one indexed read of the cache's rows (chosen) | A tag the remote holds keeps the name, whatever the upstream answers, also while the remote is offline; no upstream request; the publish's and a configuration change's checks alike | One optional interface more in the contract (ADR-581) |
| (b) Probe the upstream for every tag the remote stores | No contract change | One upstream request per stored tag; a tag the upstream dropped, which the remote still serves, is missed |
| (c) Count the manifests the remote caches (`<name>/_manifests/`) | An existing read (`CachedArtifacts`) | Misses a tag whose manifest was evicted, and a gone-marked entry |
| (d) Every format's document counts the entries below it | No interface | Changes the check of every format for one format's layout |

**Choice:** (a). A tag entry marked gone counts too, as a stored document does (Q-REPO-494). **Applied in the spec:** R-OLL-015,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048 step 1; `DocumentEntries` of
[remote.go](../../../internal/formats/ollama/remote.go), `vremotes.EntryState` of
[virtual_remotes.go](../../../internal/formathost/virtual_remotes.go), the statement `ProxyEntryBelow`. Tests:
`TestR_REPO_048_AStoredTagOfAnOllamaRemoteIsItsStoredDocument` (unit, microseconds, paths only) and the subtest "a tag the remote stores
keeps a writer's first push of the name out while the upstream answers none" of `TestR_OLL_015_OllamaPushesAndPullsThroughAVirtualRepository`
(integration `ollamavirtual`, a model of 256 B, the statement against PostgreSQL).

### Q-OLL-64 · A rule on a remote Ollama repository cleans its cached tags as OCI's are cleaned

Status: **Decided by the development agent** on 2026-12-15 (package SW-35, [storage.md](../storage.md) H-3691 closed) — selected from the
options below; it stands until the owner objects. **Built.** [storage.md](../storage.md) R-STOR-039.

Context: a remote's tag is a cache entry listed by `ollama_remote_tags` (Q-OLL-59), not a version row, so a cleanup rule on a remote
Ollama repository selected nothing. A remote OCI repository's tags are cleaned since SW-19 (oci.md Q-OCI-342): its units, marks on the
cache entry (Q-OCI-343) and a removal that takes what no other cached tag reaches. Ollama's cache has the same paths; three things differ:
a list's child is a blob of the name (Q-OLL-8), there are no attachments, and the format's storage hook keeps a remote's rows (it is a
local repository's, R-OLL-005), so `ollama_manifests` keeps a row whose item the unused-cache expiry took.

| Option | For | Against |
|---|---|---|
| (a) The OCI units, marks and graph over both views and both manifest tables, with what differs as a layout of the format (a child's item is its blob, no attachments, the removal drops the rows and a row without a live item holds nothing) (chosen) | One engine for both caches; the rule, the preview, the marks, the page and the figure work alike; a stale row never keeps a layer | A per-format layout in the cleanup engine |
| (b) Ollama's storage hook acts in a remote too and the removal leans on it | The rows go wherever a remote's manifest item goes | Changes the unused-cache expiry: a blob it takes while a kept manifest names it would be refused (409), and a tag entry outliving its manifest's item would lose its rows and its listing |
| (c) A cleanup of Ollama's own | Free to differ | Two copies of one reachability |

**Choice:** (a). A tag's last download is the latest of the items that hold its manifest, as OCI's; no tag is ranked (Q-OLL-17), so the
order and the latest are its fetch's. **Applied:** `cacheLayouts` of [cachedtags.go](../../../internal/cleanup/cachedtags.go), the
statements `CleanupCachedTagUnits`, `CleanupCachedManifests` and `CleanupCachedOllamaManifestsDelete` of
[cleanup.sql](../../../internal/meta/postgres/queries/cleanup.sql); tests in storage.md R-STOR-039.

### Q-OLL-65 · A lookup by name lists the tags ollama.com shows of the model

Status: **Decided by the development agent** on 2026-12-18 (package OLL-LOOKUP, revising Q-OLL-13 and Q-OLL-30 for the preset `ollama`) —
selected from the options below; it stands until the owner objects. **Built:** [library.go](../../../internal/formats/ollama/library.go),
the preset's `CatalogueHosts` in [format.go](../../../internal/formats/ollama/format.go), `Package` of
[catalogue.go](../../../internal/formats/ollama/catalogue.go); tests in R-OLL-016.

Context: the owner looked up `glm-5.4` on a remote of the library on 2026-12-18 and read "The upstream has no package named glm-5.4.";
ollama.com shows it with 60.2K downloads. The lookup asked for `latest`, which glm-5.4 does not have: its one tag is `cloud`
[V-live: `registry.ollama.ai/v2/library/glm-5.4/manifests/latest` 404 `MANIFEST_UNKNOWN`]. registry.ollama.ai answers no tags list
(`tags/list` 404), and neither does `ollama.com/v2/…`; ollama.com's page `/library/<model>/tags` lists every tag as a link
`/library/<model>:<tag>` (glm-5.4's one, llama3.2's 63 in 231 KB), and an unknown model's page answers 404.

```mermaid
flowchart LR
  L["lookup of a name, preset ollama"] --> P["GET ollama.com/&lt;name&gt;/tags<br/>≤ 2 MiB, no credential"]
  P -- "200 with links /&lt;name&gt;:&lt;tag&gt;" --> T["the listed tags, latest and the cloud ones read"]
  P -- "another status, too large, no link" --> M["GET &lt;name&gt;/manifests/latest (Q-OLL-30)"]
```

| Option | For | Against |
|---|---|---|
| (a) Read the model's tags page on ollama.com, its links of the model's own name only; where it cannot be read, ask for `latest` (chosen) | A name finds every tag a person sees on ollama.com, with one request; a page that changes lists nothing and the lookup is what it was | A website, not an API: a new markup empties the list without an error (R-OLL-016) |
| (b) Probe a list of usual tags (`latest`, `cloud`, sizes) | Asks only the registry | Guesses; a request per guess; misses every other tag |
| (c) Keep Q-OLL-30 | Nothing to build | A model without `latest` is not found by its name, the owner's case |

Where ollama.com sits in the remote's egress: the preset's **catalogue host** (`catalog.UpstreamPreset.CatalogueHosts`, as Docker Hub's
`hub.docker.com`, [remote-curation.md](../remote-curation.md) Q-CUR-15), not an `extraHosts` entry: the catalogue's reads reach it
without a credential and follow a redirect only on its own host, and a client's pull or a fill never reaches it, so a remote fetches
nothing more for a client than before. The capabilities name it in `hosts`. Since the owner's decision of 2026-12-20 the page is read at
a person's lookup alone ([Q-OLL-75](#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else)).

**Choice:** (a). **Applied in the spec:** R-OLL-016, the row Upstream presets of R-OLL-001. **Revised on 2026-12-20** (package
OLL-FACTS): of each row the size, the context window, the inputs, the cut digest and the mark MLX are read too
([Q-OLL-73](#q-oll-73--a-lookup-says-each-tags-size-and-formats-from-the-most-exact-place-it-read)).

**The owner's decision on Ollama's terms (2026-12-20, "option a", relayed by the coordinator of the package):** the page stays read when
a person looks a model up, and the creation of the remote points to the terms. Section 4 of Ollama's terms of service
(`https://ollama.com/terms`, "Last updated: August 2026" [V-live 2026-12-20]) lists among what a user may not do: "Use automated means to
access our services without permission". The spec states no legal conclusion; whether an installation's use needs a permission is its
operator's to check. Built (package OLL-FACTS): the preset `ollama` carries `catalog.PresetTerms` with the note `ollama` and the version
`2026-08-01` (the terms name a month; its first day stands for it), so the mechanism of
[R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format) shows the red mark with the note beside the preset, in
the upstream registries' list and on a registry's page, and asks for the confirmation when a remote of `registry.ollama.ai` is created,
switched on or moved there (`422 upstream_terms_required` without `termsAccepted`). The note, English: "Quader reads a model's tags from a
page of ollama.com when someone looks the model up. Section 4 of Ollama's terms of service does not allow automated access without
permission; whether your use needs one is yours to check." German: "Quader liest die Tags eines Modells von einer Seite von ollama.com,
wenn jemand das Modell nachschlägt. Abschnitt 4 der Nutzungsbedingungen von Ollama erlaubt automatisierten Zugriff nicht ohne
Berechtigung; ob Ihre Nutzung eine braucht, prüfen Sie selbst." The confirmation: "We have checked Ollama's terms for our use". The note
is true with [Q-OLL-75](#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else): no run, push or worker reads the
page. Hugging Face GGUF, on another host, carries no terms. Tested by "Ollama's terms (R-REPO-062)" of
[upstream-words.spec.ts](../../../web/src/app/features/repositories/upstream/upstream-words.spec.ts) and the catalog's registration.

### Q-OLL-66 · A cloud model is marked by its config and has no size

Status: **Decided by the development agent** on 2026-12-18 (package OLL-LOOKUP) — selected from the options below; it stands until the
owner objects. **Built:** [cloud.go](../../../internal/formats/ollama/cloud.go), `tagFacts` of
[catalogue.go](../../../internal/formats/ollama/catalogue.go), the member `cloud` of [view_model.go](../../../internal/formats/ollama/view_model.go),
`storedCloud` of [view.go](../../../internal/formats/ollama/view.go); tests in R-OLL-016 and R-OLL-018.

Context: `glm-5.4:cloud`'s manifest (264 bytes) names a config of 302 bytes and `"layers": []`; the config names
`"remote_host":"https://ollama.com","remote_model":"glm-5.4"` [V-live 2026-12-18]. `ollama pull glm-5.4:cloud` stores this stub and the
local Ollama sends every request to ollama.com. Typed as `glm-5.4:cloud`, the lookup showed a model of 302 bytes.

| Option | For | Against |
|---|---|---|
| (a) A model whose config names a `remote_host` is a cloud model: flagged `cloud` in the catalogue, the member `cloud` on its page, no size anywhere; a model of no layer has no size (chosen) | The reader learns what it is and that nothing is downloaded; Ollama's own field decides; the config is read only for a model of no layer, so a model with weights costs no request | One request more per cloud tag the lookup reads; a page's tag list must read the stored manifest of a tag no larger than a config |
| (b) Decide by the tag's name (`cloud`, `*-cloud`) | No request | A name is ollama.com's habit, not a fact; a model built `FROM` a cloud model keeps no such name |
| (c) Decide by "no layer" alone | No config read | A model with no weights but a system layer of its own would be missed; the host it runs at is not known |

**Choice:** (a). The config is read within 64 KiB and checked against its digest; one that cannot be read flags nothing.
**Applied in the spec:** R-OLL-016, R-OLL-018; [api-and-ui.md](../api-and-ui.md) Q-UI-2387, Q-UI-2388.

### Q-OLL-67 · Of the listed tags, the lookup reads latest and the ones ollama.com names as cloud models

Status: **Decided by the development agent** on 2026-12-18 (package OLL-LOOKUP) — selected from the options below; it stands until the
owner objects. **Built:** `askedTag` of [catalogue.go](../../../internal/formats/ollama/catalogue.go), `complete` of
[facts.go](../../../internal/formats/ollama/facts.go).

Context: the page names tags, not sizes a byte count can be taken from (it rounds, "2.0GB"), and not whether a tag is a cloud model.
The catalogue spends 30 upstream requests per person and minute (R-CUR-008); llama3.2 lists 63 tags.

| Option | For | Against |
|---|---|---|
| (a) The manifest of `latest` where listed (of a listed filter tag instead), and of at most four tags that are either named as cloud models by the page (`cloud`, `*-cloud`) or held and no larger than a config (chosen) | Two to six requests a lookup; the tag `ollama pull <name>` takes keeps its size; glm-5.4's and gpt-oss's cloud tags are marked | A listed tag besides those has no size until it is typed or filtered; a cloud tag ollama.com names otherwise is marked only when read (R-OLL-016) |
| (b) Every listed tag's manifest | Every size | 63 requests for llama3.2: twice a person's budget a minute |
| (c) No manifest beyond the page | One request | The default tag's size and every cloud mark lost |

**Choice:** (a). A failure of these reads leaves the tag as listed; only the asked tag's failure fails the lookup, as before.
**Applied in the spec:** R-OLL-016. **Revised on 2026-12-20** (package OLL-FACTS): the four reads not spent on cloud tags go to a list's
children and to tags without a mark ([Q-OLL-74](#q-oll-74--the-four-further-reads-of-a-lookup-go-to-cloud-tags-then-lists-then-tags-without-a-mark)).

### Q-OLL-68 · A pull of a cloud model through a remote passes as any model's

Status: **Decided by the development agent** on 2026-12-18 (package OLL-LOOKUP) — selected from the options below; it stands until the
owner objects. Nothing built: the remote serves the stub as it serves any manifest and config.

| Option | For | Against |
|---|---|---|
| (a) The stub is fetched, stored and served like every model; the mark says what it is (chosen) | It is what the upstream serves and what `ollama pull` asks for; the rules, the gates and the audit apply as to any tag | A team's remote hands out a model whose every use leaves the network to ollama.com, billed there |
| (b) Refuse a cloud model's manifest at the remote | Keeps traffic in the network | Decides for the user what Ollama allows; a delivery rule of the package does that already where wanted |

**Choice:** (a). Whoever wants no cloud model blocks its tag or name with a delivery rule
([remote-curation.md](../remote-curation.md) R-CUR-001). **Applied in the spec:** R-OLL-012.

What passes is a client's pull. The tab Upstream offers no download into the cache for a cloud tag (orchestrator, 2026-12-19, found in
the render `repository-ollama-upstream-lookup`): beside "Runs at the provider, nothing to download" the act contradicted the row. Built:
`cacheAct` of [upstream-package.ts](../../../web/src/app/features/repositories/upstream/upstream-package.ts); web unit "R-OLL-016 a cloud
model offers no download into the cache …" of `remote-upstream.spec.ts`. **Applied in the spec:** R-OLL-016;
[remote-curation.md](../remote-curation.md) R-CUR-024; [api-and-ui.md](../api-and-ui.md) Q-UI-2387.

### Q-OLL-69 · The shadowing check reads the tags page ollama.com lists, after the manifests

Status: **Decided by the development agent** on 2026-12-19 (package OLL-SHADOW, revising Q-OLL-51 for the preset `ollama`, H-4397
narrowed) — selected from the options below. **Superseded on 2026-12-20 by the owner's decision
[Q-OLL-75](#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else):** the check reads no page, and `ShadowList`,
`ReadShadowList`, the contract's `ShadowLister` and the engine's `probeList` are gone
([ADR-816](../../decisions.md#adr-816--the-format-contract-loses-the-list-page-ollamacom-is-read-at-a-persons-lookup-alone)).
The entry stays for the record.

Context: the lookup reads ollama.com's tags page since Q-OLL-65; the shadowing check still asked the registry for the pushed tag and
`latest` alone (Q-OLL-51). A first push of `glm-5.4:mytag` into a local repository beside an ollama.com remote passed the check although
ollama.com serves `glm-5.4` (as `glm-5.4:cloud`), and claimed the name (H-4397).

```mermaid
flowchart LR
  P["first push of name:tag"] --> T["GET …/manifests/&lt;tag&gt;"]
  T -- "404" --> L["GET …/manifests/latest"]
  L -- "404, preset ollama" --> W["GET ollama.com/&lt;name&gt;/tags<br/>≤ 2 MiB, no credential"]
  T -- "200" --> S[served]
  L -- "200" --> S
  W -- "200 linking a tag of the name" --> S
  W -- "404, or 200 linking none (Q-OLL-70)" --> N[not served]
  W -- "another status, unreadable" --> U["undetermined: manage decides, others 503"]
```

| Option | For | Against |
|---|---|---|
| (a) After the two manifest probes found nothing, read the page once, in the round of `latest`, through the engine at the preset's catalogue host (chosen) | Sees every model ollama.com lists, with no request more where a manifest answers; a configuration change's check gets it too, as its one round is `latest`'s | One request to ollama.com per first push of a name no manifest serves, which waits on it (H-4271, gone with Q-OLL-75); a contract interface more (ADR-758) |
| (b) The page first, the manifests only when it lists nothing | One request where the page lists the name | Every first push asks ollama.com, and a markup change decides alone |
| (c) The page as the probe's document (`ShadowProber`) | No contract change | The probe's request is the remote's: ollama.com would get its credential and signed handshake, and the host check refuses it |
| (d) Keep Q-OLL-51 | Nothing to build | The owner's case: a model without `latest` is claimed by the first push of another tag |

**Choice:** (a). A page that cannot be read is undetermined, handled as an undetermined probe: a holder of `manage` decides, every other
writer gets 503 `shadow_check_unavailable`. Another upstream lists no tags and reads nothing more (R-OLL-016). **Applied in the spec:**
R-OLL-015, Q-OLL-51, H-4397; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048.

### Q-OLL-70 · A tags page that links no tag of the name does not serve it

Status: **Decided by the development agent** on 2026-12-19 (package OLL-SHADOW) — selected from the options below. **Superseded on
2026-12-20 by [Q-OLL-75](#q-oll-75--ollamacoms-tags-page-is-read-at-a-persons-lookup-and-nowhere-else):** the check reads no page, so
nothing decides on one. The entry stays for the record.

Context: ollama.com answers 404 for a model it does not have; a page of 200 that links no `/<name>:<tag>` is either a model without tags or
a markup the reader no longer understands (R-OLL-016).

| Option | For | Against |
|---|---|---|
| (a) Not served (chosen) | The manifest probes ran already; a redesign of ollama.com does not turn every first push into 503 | After a redesign the check is as blind as before Q-OLL-69, without an error (H-4397, R-OLL-016) |
| (b) Undetermined | Nothing passes unseen | A redesign makes every writer's first push of a new name beside the remote answer 503 until a release reads the new markup |

**Choice:** (a). **Applied in the spec:** H-4397, R-OLL-016.

### Q-OLL-71 · A model names up to 10,000 layers, and a download stores them all

Status: **Decided by the development agent** on 2026-12-20 (package OLL-FACTS) — selected from the options below; it stands until the
owner objects. **Built:** `MaxDescriptors` of [manifest.go](../../../internal/formats/ollama/manifest.go), `formats.MaxProbeFiles` of
[remote.go](../../../internal/formats/remote.go).

Context: a model in safetensors has a layer per tensor. Measured on `registry.ollama.ai` on 2026-12-20: `muse-glimmer-1.5:30b-nvfp4`
1,531 layers in 316 KB, `x/z-image-turbo` 2,220 in 464 KB. The bound of 1,024 refused both, for a pull, a push and a lookup, and a
download ahead was cut at 1,000 files and reported as whole.

| Option | For | Against |
|---|---|---|
| (a) 10,000 descriptors, what an OCI image may name, and as many files of one download ([Q-REPO-363](../repositories-and-proxy.md#q-repo-363--what-bounds-one-background-download)) (chosen) | One bound for both registries; four times the largest model known; the 4 MiB of a manifest hold about 20,000 layers as Ollama writes them (211 bytes each), so the number, not the size, says no | What multiplies by it was made to bear it: see below |
| (b) 4,096 | A smaller worst case | Twice the largest model of today: the same defect again with the next one |
| (c) No bound beside the 4 MiB | Nothing to raise again | Descriptors of 100 bytes fit 40,000 times: rows, statements and file requests without a stated end |

What multiplies by the bound, and what holds it:

| Work | Per model | Bound |
|---|---|---|
| Rows of a push or a fill | one of `ollama_references` per layer | one statement for all |
| The check of a push | the items of the config and the layers | one statement for all |
| The children of a pushed list | one read and one parse per different child | 4,095 children, 64 MiB of manifests, 100,000 configs and layers, a shared one counted for each model (Q-OLL-82) |
| The fill of a small blob asks whether it is a list's child | one read of an index; before, every reference of every manifest that names the blob | `OllamaIsChild` |
| A removal asks which manifests name each blob | one statement for all targets; before, one per blob | `OllamaReferencedByAny` |
| A removal takes the items of a model, each with its event | 3.8 ms a layer, all in one transaction under the model's lock | none; measured below |
| A client's pull and push | two reads of a layer (H-3111), a `HEAD` and two writes of one | the caller's request figures ([H-4393](#h-4393--a-model-of-thousands-of-layers-can-run-into-the-endpoints-rate-class)) |
| The run of a download | one request per file, 30 minutes per attempt, the files stored before are not asked again | 10,000 files, then the row ends `bounded` |
| The row of a download | the files of its probe, read by the run alone; a list of rows comes without them | `RemoteDownloadList` |
| The version's page | the first 100 layers and the number of the others | `maxViewLayers` |
| The malware gate and the model check | one verdict per blob, as before | the queue's own |

Measured once on 2026-12-20 against the integration stack, layers of a few bytes, a pod without rate classes:

| Layers | The manifest's push | The delete of the model's last tag |
|---|---|---|
| 1,531 | 0.12 to 0.38 s | 5.9 to 6.1 s |
| 2,220 | 0.25 s | 8.5 s |
| 10,000 | 0.49 s | longer than the client's 30 s |

**Choice:** (a).

### Q-OLL-72 · A manifest the reader refuses is said, not hidden

Status: **Decided by the development agent** on 2026-12-20 (package OLL-FACTS) — selected from the options below; it stands until the
owner objects. **Built:** `refusedTag` of [catalogue.go](../../../internal/formats/ollama/catalogue.go), `VersionFacts.Refused`
([ADR-815](../../decisions.md#adr-815--the-format-contract-lists-one-file-more-than-a-download-stores-and-says-what-a-version-holds)).

Context: a lookup read a refused manifest as a missing tag, so a model that `ollama run` pulls from ollama.com was "not found" at Quader.

| Option | For | Against |
|---|---|---|
| (a) The asked tag's refusal is the lookup's answer; in a list it stands at the tag (chosen) | The reason is read where the person looks, and the other tags stay usable | A member of the API |
| (b) The refusal fails every lookup of the name | No new member | One refused tag hides a model of forty |
| (c) The tag listed without a word | Nothing to build | A download that fails later, for a reason known already |

**Choice:** (a).

### Q-OLL-73 · A lookup says each tag's size and formats from the most exact place it read

Status: **Decided by the development agent** on 2026-12-20 (package OLL-FACTS), after the owner asked the same day for the size and for MLX
or GGUF in the list ("wichtige Informationen mit denen wir die Darstellung deutlich verbessern könnten"), revising Q-OLL-65 and Q-OLL-67,
which read nothing of the page but its links — it stands until the owner objects. **Built:** `tagsOfPage` of
[library.go](../../../internal/formats/ollama/library.go), [facts.go](../../../internal/formats/ollama/facts.go),
`VersionFacts.SizeApprox` and `Builds`
([ADR-815](../../decisions.md#adr-815--the-format-contract-lists-one-file-more-than-a-download-stores-and-says-what-a-version-holds)).

Context: measured on 2026-12-20, the tags page the lookup reads anyway shows of every tag a rounded size in decimal units, the context
window, the inputs, 12 digits of the manifest's digest and, on some rows, "MLX". `muse-glimmer-1.5:latest` is a list of an MLX and a GGUF
model (19,300,097,401 and 19,234,564,765 bytes); its row shows "19GB" and no mark, as does an image model in safetensors.

| Option | For | Against |
|---|---|---|
| (a) Exact facts from manifests, the page's rounded size in a member of its own, the mark MLX taken and its absence not (chosen) | Every tag has a size; a sum of exact bytes stays exact; nothing is said that nothing told | Two members for a size; an unread tag without a mark has no format |
| (b) The page's size in `size` | One member | The preview of a download adds "19GB" to bytes and shows the sum as exact |
| (c) No mark means GGUF | A badge on every row | Wrong for a tag of both formats and for an image model |

A download into the cache stores every child of a list, so a list's `size` is the sum, and a rounded size counts once for each build in
the preview (`StoredApprox`). **Choice:** (a). **Applied in the spec:** R-OLL-016, [remote-curation.md](../remote-curation.md) R-CUR-007,
R-CUR-010.

### Q-OLL-74 · The four further reads of a lookup go to cloud tags, then lists, then tags without a mark

Status: **Decided by the development agent** on 2026-12-20 (package OLL-FACTS, revising Q-OLL-67) — selected from the options below; it
stands until the owner objects. **Built:** `complete` of [facts.go](../../../internal/formats/ollama/facts.go).

| Option | For | Against |
|---|---|---|
| (a) The bound of four stays; what it buys is ordered by what a person would miss most, and a filter leaves out the tags it hides (chosen) | No lookup sends more than one could before; `muse-glimmer-1.5` is told whole with three reads | A model of GGUF tags alone costs up to six requests instead of two, of the 30 a person has a minute; a tag after the fourth keeps the page's facts (R-OLL-016) |
| (b) The four for cloud tags alone | Two requests for most models | The list `latest`, the tag most people pull, has no exact size |
| (c) Every unmarked tag | Every format | 63 requests for llama3.2 |

**Choice:** (a). **Applied in the spec:** R-OLL-016.

### Q-OLL-75 · ollama.com's tags page is read at a person's lookup and nowhere else

Status: **Decided by the owner** on 2026-12-20, option 2 of the three the development agent put to him (1: no reading on a schedule, the
push's check stays; 2: literally only at a lookup, the push's check goes too; 3: as before). His words: "Ollama frage: Option B. Wir
sprechen hier aber nur über den Sonderfall von Ollama, richtig?" and then "Dann Option 2". He was told what it costs: a run on a schedule
refreshes the tags Quader already knows through the registry, as `ollama pull` does, and finds new tags only after the next lookup; a
public model without `latest` is no longer noticed when somebody pushes the same name with another tag. Supersedes
[Q-OLL-69](#q-oll-69--the-shadowing-check-reads-the-tags-page-ollamacom-lists-after-the-manifests) and
[Q-OLL-70](#q-oll-70--a-tags-page-that-links-no-tag-of-the-name-does-not-serve-it). **Built:** `listedTags` of
[library.go](../../../internal/formats/ollama/library.go), `discover.VersionsRequest.Lookup`, the API's `refresh` of the lookup,
`bulk_tags_unlisted` of [bulk.go](../../../internal/remotecuration/queue/bulk.go)
([ADR-816](../../decisions.md#adr-816--the-format-contract-loses-the-list-page-ollamacom-is-read-at-a-persons-lookup-alone)); tests in
R-OLL-016.

Context: Ollama's terms (`https://ollama.com/terms`, section 4) do not allow automated access to its services without permission. Before
this decision the page was read by a person's lookup, by the planner of every download and sync run, by the check of a request and by a
first push's shadowing check.

| Who reads the page | Before | Now |
|---|---|---|
| The lookup of the tab Upstream, a download's or a sync's preview | yes | yes |
| The tab's read of the same lookup again, every minute while it is open | yes, after the catalogue's 5 minutes | no (`refresh=true`) |
| A download's or a sync's run, "Run now", "Load every version" after its dialog | yes | no: the kept tags (Q-OLL-76) |
| The check of a request (Q-CUR-141) | yes | no |
| A first push's or a configuration change's shadowing check | yes (Q-OLL-69) | no |
| A copy, a change of a virtual repository's members, any worker | no | no |

A run of a model nobody has looked up (one created through the API) takes the tags the remote holds and `latest`, and its bulk ends with
the note `bulk_tags_unlisted`, never as done. The other formats' shadowing checks are unchanged.

### Q-OLL-76 · A lookup's tags are kept per model in a table of the format's own

Status: **Decided by the development agent** on 2026-12-20 (package OLL-FACTS), building Q-OLL-75 — selected from the options below; it
stands until the owner objects. **Built:** `ollama_listed_tags` (migration 00326), `ListedTags`, `KeepListedTags`, `ForgetListedTags`
of [remote.go](../../../internal/formatdata/ollama/remote.go).

Context: a run plans without a lookup, so the tags a lookup read have to outlive it, and on every replica.

| Option | For | Against |
|---|---|---|
| (a) A table of the format: one row per model, the page's rows as JSON, at most 1,000 tags and 1,000 models per repository, a 404 forgets the row (chosen) | Every replica and every run reads it; a repository's deletion takes it; data of a backup, so a sync runs on after a restore | A table and a migration |
| (b) The remote's cache, as a document of the model | No table | The cache serves clients and is evicted; Q-CUR-8 keeps the catalogue's reads out of it |
| (c) The catalogue's cache in memory | Nothing to store | One replica's, gone after 5 minutes: the run would find nothing |

**Choice:** (a). The oldest list beyond 1,000 models goes at the write that adds one. The rows hold what the page's reader read, in its
fixed forms; a tag read back passes the tag grammar again.

### Q-REPO-629 · The Ollama presets' test asks a small model's manifest

Status: **Decided by the development agent on 2026-12-17** (package CT-2, H-3928 closed), applying the owner's rule that a connection
test ends with a real request in the format's protocol and that a one-click preset failing its own test is broken — it stands until the
owner objects. Built: `ollamaProbePath` and `huggingFaceProbePath` of [format.go](../../../internal/formats/ollama/format.go), asked
through `UpstreamPreset.ProbePath` ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062). Tests:
`TestR_REPO_062_APresetsTestAsksWhatItsRegistryAnswers` (unit, a TLS stub answering `/v2/` with `404` and the preset's path with a
manifest of 707 bytes shaped as `registry.ollama.ai`'s; milliseconds) and the subtests of `TestR_REPO_062_RegisterRefusesPresetsThatBreakTheRules`
that ask a preset's probe path.

Context: the format's probe resource is `/v2/`, the base of the registry protocol. Neither preset answers it [V-live 2026-12-17]:
`registry.ollama.ai` with `404` `text/plain`, which failed the stage Format with `probe_not_found`; Hugging Face with `401` `text/plain`
and no challenge, which failed the stage Credential with `login_required`. Both answer a manifest of a public model with `200`:
`registry.ollama.ai/v2/library/all-minilm/manifests/latest` with `application/vnd.docker.distribution.manifest.v2+json`, 707 bytes, a
config and the layers `vnd.ollama.image.model`, `.license` and `.params`; `huggingface.co/v2/bartowski/SmolLM2-135M-Instruct-GGUF/manifests/latest`
with `application/json`, 707 bytes.

| Option | For | Against |
|---|---|---|
| (a) Each preset names the manifest of a small model's `latest` as its probe path; the format keeps `/v2/` for every other registry (chosen) | The test ends with the request a pull begins with; both presets pass; a self-hosted registry that answers `/v2/` keeps the protocol's base; one field per preset, the platform's (Q-MVN-33) | The model has to stay at the upstream: a removed `all-minilm` or a removed Hugging Face repository fails the test again |
| (b) The format declares a `404` of its probe resource the registry's answer | No model named | Passes an address that is no registry at all; Hugging Face's `401` still fails |
| (c) The format's probe resource is a model's manifest for every registry | One path | A self-hosted registry need not hold that model; it would fail where `/v2/` answers |

**Choice:** (a). `all-minilm` is one of the library's smallest models (46 MB); the Hugging Face repository is a public GGUF of the
smallest SmolLM2. The manifest's body is not read beyond the 64 KiB every probe reads; no blob is fetched. A registry
reached under any other URL, a private Ollama registry included, asks `/v2/` and fails at Format on a `404`, as before.
**Applied in the spec:** R-OLL-001 (the row Upstream test above), [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-062
(a preset's own probe).

### Q-OLL-77 · A model's files follow the platform's journal, and a push is journaled by its tag

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-OLLAMA) — selected from the options below; it stands until the
owner objects. Supersedes [Q-OLL-36](#q-oll-36--a-manifest-is-journaled-when-its-row-goes),
[Q-OLL-60](#q-oll-60--a-restore-from-the-trash-journals-the-models-it-brings-back) and the mark of Q-OLL-35.
**Built:** `StoredJournal` in the descriptor ([format.go](../../../internal/formats/ollama/format.go)), the format's `ItemLinker`
([linker.go](../../../internal/formats/ollama/linker.go), [architecture.md](../architecture.md) Q-ARCH-1533, Q-ARCH-1539). R-OLL-020.

Context: the replay marked a deleted manifest in place, moved none out of the trash can, and knew neither a deleted tag of a kept model nor a
moved one. Measured through `quader admin post-restore` on copies of the database, replay margin 1 s and 10 min: sequences of pushes,
deletions, restores, purges, copies and moves of models and lists, after which a client's view (each tag, each manifest by digest, every
blob) differs from the source's.

| Trash can | Sequences | Differ before (10 min) | Differ after | of these serve what the source does not, before / after |
|---|---|---|---|---|
| on | 88 | 51 (52) | 17 | 13 / 3 |
| off | 60 | 33 (34) | 15 | 11 / 3 |

After the change the margin makes no difference, and no served manifest names a file that is not served. What is left:

| Left after the change | Trash can on | off |
|---|---|---|
| first stored after the backup at that place: a new model, a list, a model moved to another repository | 13 | 15 |
| of these, a tag moved to such a model stays on the backup's; the bytes are the backup's | 2 | 2 |
| of these, a list's child tagged on its own stays readable as a blob when its list moved away; the same bytes are served by its digest | 1 | 1 |
| a layer two deleted models shared stays at the source until its sweep ([Q-OLL-80](#q-oll-80--a-sweep-takes-the-layer-that-only-deleted-models-shared)), not after the restore | 4 | 0 |

| What differed | Before | After |
|---|---|---|
| one of two tags of a model, or the tag of a list's child, deleted after the backup | served again | gone |
| a tag moved to a model of the backup, or a new tag on one | the old model, or missing | as at the source |
| in the trash can at the backup, restored or pushed again after it | missing | served |
| deleted and pushed again, or moved away and back | withheld until reinstated | served |

| Option | For | Against |
|---|---|---|
| (a) The platform's journal; a push is journaled by its tag, or by the manifest pushed by its digest, and the replay finds the rest from the manifest rows (chosen) | One object per push whatever the number of layers; the trash can is the one way back; OCI's mechanism | The format answers which files a file names |
| (b) The platform's journal with every stored file | Nothing to ask | An object per layer; a tensor model has thousands |
| (c) The mark stays, with events for tags beside it | The platform unchanged | Two ways back; a model in the trash can at the backup stays there |

Objects a push writes into the journal bucket, derived from the entries' form (one object of about 360 bytes per event with an entry):

| Journaled | Usual model: a tag, a manifest, a config, 4 layers | List of 2 such models | Tensor model of 1,531 layers |
|---|---|---|---|
| (b) every file | 7 | 14 | 1,534 |
| (a) the file the push was about | 1 | 1 | 1 |

**Choice:** (a). A list's children are pushed as blobs, so they write none. `ollama_tombstones`, its area and cache, the command `quader admin
ollama reinstate` and the events `ollama.manifest.restored` and `ollama.reinstate` are gone. `ollama.manifest.deleted` stays as an audit event
without an entry; it names the model where `artifact.deleted` names a path. Tests: `TestR_OLL_020_ATagNamesEveryFileOfItsModel`,
`TestR_OLL_020_AReplayedTagGetsItsVersionAndPublishesNothing` (unit), `TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid`
(`ollamalocal`).

### Q-OLL-78 · A replayed removal is refused by nothing, and a withheld model takes its layers with it

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-OLLAMA) — selected from the options below; it stands until the
owner objects. **Built:** [hooks_replay.go](../../../internal/formats/ollama/hooks_replay.go). R-OLL-020.

Context: as OCI's ([Q-OCI-359](oci.md#q-oci-359--a-replayed-removal-is-refused-by-nothing-and-a-withheld-image-takes-its-layers-with-it)): the removal
hook refuses a blob a manifest names and cascades downwards, and at a replay both are wrong. Ollama has one case more: the same bytes can be
a manifest and a list's child, a blob, at once.

| Option | For | Against |
|---|---|---|
| (a) The replay's removal refuses nothing, takes what still names the file (a manifest's tags, the served manifests that name a blob) and the layers no served manifest names any more; a child the list leaves behind is taken only where the entry names it (chosen) | "The source removed it" proves that nothing there named it; a child tagged after the backup keeps its files | The hook has a branch for the replay |
| (b) The hook as it is | No branch | An entry whose blobs sort before their manifest is refused; a list takes a child the source kept |

**Choice:** (a). The entry of a sweep ([Q-OLL-80](#q-oll-80--a-sweep-takes-the-layer-that-only-deleted-models-shared)) is replayed the same way. Test:
`TestR_OLL_020_AReplayedRemovalTakesWhatNamesTheFileAndTheLayersItLeavesUnnamed` (unit).

### Q-OLL-79 · A restore that would serve a model without a file it names is refused

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-OLLAMA) — selected from the options below; it stands until the
owner objects. **Built:** `OnItemsRestored` and `wholeWith` of [restore.go](../../../internal/formats/ollama/restore.go). R-OLL-020,
[storage.md](../storage.md) R-STOR-023.

Context: a replay takes the layer two deleted models shared with the second of them
([Q-OLL-78](#q-oll-78--a-replayed-removal-is-refused-by-nothing-and-a-withheld-model-takes-its-layers-with-it)), so the layer lies in the trash can under that
deletion. A person who restores the first alone would get a model whose layer answers 404, and `ollama pull` fails halfway.

| Option | For | Against |
|---|---|---|
| (a) The restore is refused with `ollama_manifest_blob_unknown`, which names the missing file (chosen) | OCI's rule; nothing broken is ever served; the replay needs the same check | The person restores the other deletion first, or pushes the model again |
| (b) Restore what is there | A push of the missing layer repairs it | A model that is listed and cannot be pulled |
| (c) Bring the file back from the other deletion | No refusal | A person's restore would undo a part of a deletion they did not name |

**Choice:** (a) for a person; the replay does (c), because the journal says that the source served the model. Test:
`TestR_OLL_020_ARestoredModelNeedsEveryFileItNames` (unit).

### Q-OLL-80 · A sweep takes the layer that only deleted models shared

Status: **Decided by the development agent on 2026-12-22** (package SHARED-LAYER) — selected from the options below; it stands until the
owner objects. **Built:** [formatdata/ollama/sweep.go](../../../internal/formatdata/ollama/sweep.go), the frame
[layersweep](../../../internal/formatdata/layersweep/layersweep.go), which `oci-sweep` uses for its blobs too. R-OLL-020.

Context: two models of a name share a layer. The deletion of the first leaves it to the second, the deletion of the second leaves it to the
first, which can still be restored. The purges touch what lies in the trash can, and the layer never did: it stayed stored for good. The
expensive case is a GGUF under two tags with different templates. Who takes a file that several owners share, read from the code:

| Format | Shared | Who takes it, and when |
|---|---|---|
| OCI | a config or a layer, by the manifests of an image name | `oci-sweep`, hourly: no manifest of the name names it, one in the trash can included, and it is older than 24 h (R-OCI-019). The deletion of a manifest takes no layer |
| Ollama | a config, a layer or a list's child, by the manifests of a model name | the deletion of the last model that names it, when none in the trash can does; otherwise nobody until this decision, now `ollama-sweep` by OCI's rule |
| Hugging Face | nothing: each commit has items of its own, equal bytes are one stored object | the garbage collection, once no item holds the object. Xet and LFS uploads are sessions, which expire |
| Conan | nothing: a recipe's or a binary's files belong to their revision | the deletion of the revision |
| conda, Debian | nothing: one file per package; a pool file's suites are rows of the file | the deletion of the file |

| Option | For | Against |
|---|---|---|
| (a) The purge of the last manifest that names a live layer takes the layer | At once, no task | A purge would reach a live file, which the contract forbids ([Q-STOR-760](../storage.md#q-stor-760--the-trash-is-the-deletion-a-purge-frees-what-an-operation-holds)) and the kit refuses; a push that heard "I have this layer" a moment ago has no grace; a layer of a push that broke off stays |
| (b) A sweep by OCI's rule, on one frame with OCI's (chosen) | One rule for both registries, one grace, one set of locks; what any path leaves behind goes, not this one case | The layer goes up to an hour after the last purge |
| (c) A model in the trash can holds no layer: the second deletion takes it | Smallest | The first model's restore is refused, although nothing it names was meant to go |

**Choice:** (b). Why nothing a live manifest names can go:

| What runs at the same moment | Why the layer stays, or the push fails whole |
|---|---|
| A push commits its manifest first | The sweep takes the name's package lock, as the push does, and asks the references again; then its removal waits for the rows the push holds `FOR SHARE`, and the hook asks once more |
| The sweep comes first | The push waits, reads its layers again in its transaction and answers `MANIFEST_BLOB_UNKNOWN`; the next push uploads the layer |
| A client heard of the layer with `HEAD` and has not pushed the manifest | The grace, for a layer younger than it ([H-4731](../../security/ollama-content.md#h-4731--a-layer-reused-after-the-grace-can-be-swept-before-its-manifest-arrives) for an older one) |
| A restore from the trash can | The trash can keeps the rows, so the layer is named until the last purge |
| A copy or a move into the name | The copied files are new, so the grace holds; the target's manifests name them |

**What if a manifest has no row?** Then its layers look unnamed, whatever lost the row, and the sweep deletes for good. So the frame leaves
such a name whole: the decision, its options and its cost stand in
[Q-OCI-71](oci.md#q-oci-71--the-sweep-removes-one-blob-item-per-transaction-under-the-lock-of-the-names-package-and-reads-the-references-again)
(amended 2026-12-22). Ollama's own part: a list's child counts by the list's reference, since it is stored as a blob; and a push of a stored
model or list writes the rows it lacks, the children's too (`recordStored` of
[handlers_manifest.go](../../../internal/formats/ollama/handlers_manifest.go), `TestR_OLL_005_APushWritesTheRowAStoredModelLost`, unit).

The grace is OCI's key `oci.unreferenced_blob_grace`: both answer the same question, how long a push may take between a layer and its
manifest. No screen changes: the repository's package list never showed such a layer, and the tab **Files** shows it as what it is, a file
under `_blobs`, until the sweep. Tests: `TestR_OLL_020_ALayerOnlyDeletedModelsSharedLeavesWithTheSweep` and the histories `swept*` of
`TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid` (`ollamalocal`).

### Q-OLL-81 · A model in the trash can refuses no deletion into it, and keeps its rows to the last purge

Status: **Decided by the development agent on 2026-12-22** (package SHARED-LAYER) — selected from the options below; it stands until the
owner objects. **Built:** `refuse`, `dropRow` and `onPurged` of [hooks_remove.go](../../../internal/formats/ollama/hooks_remove.go); OCI's
`stillHeld` and `removeRow` in its [hooks_remove.go](../../../internal/formats/oci/hooks_remove.go). R-OLL-005, R-OCI-007.

Context: two faults around the rows of a model in the trash can. The deletion of the shared layer, or of the name's whole folder, was refused
with 409 until a purge. And a model deleted twice lies in the trash can twice under one path: the purge of one deletion looked for a live
item only and dropped the rows the other one needs. Its restore then brought back a model that is served and whose layers no manifest names,
so a sweep takes them. OCI had the second fault, live with `oci-sweep` [V, unit tests of both formats before the change].

| Option | For | Against |
|---|---|---|
| (a) OCI's rule for a deletion into the trash can (Q-OCI-340): only a live manifest refuses. A permanent removal is refused by one in the trash can too. The rows go with the last file, live or in the trash can, that holds the manifest (chosen) | A person can delete what they see; nothing a restore needs is lost, since the later deletion is kept longer than the earlier one | A restore can ask for another one first (Q-OLL-79) |
| (b) Keep refusing | Nothing to build | "Restore or purge the other deletion first" for a layer that nobody uses |
| (c) Rows per deletion | No question of the last one | Another key for both tables and every read |

**Choice:** (a). A purge refuses nothing and takes no file besides, since the deletion put into the trash can all that went with it. Where the
trash can is off, a deletion leaves the rows and the layers of a model whose earlier deletion lies there; the last purge and the sweep take
them ([H-4732](#h-4732--with-the-trash-can-off-deleting-a-whole-name-can-cost-an-earlier-deletion-its-restore) is the exception). Tests:
`TestR_OLL_005_APurgeLeavesTheRowsAnotherFileNeeds`, `TestR_OLL_005_ALayerATrashedModelNamesIsDeletedIntoTheTrashAlone`,
`TestR_OLL_005_APermanentRemovalLeavesWhatADeletionInTheTrashNeeds`,
`TestR_OCI_007_AManifestKeepsItsRowWhileAnotherDeletionHoldsIt` (unit); OCI's history with the sweep behind it is a case of
`TestR_OCI_019_TheSweepRemovesOnlyUnreferencedBlobsAfterTheGrace` (`ocilocal`).

### Q-OLL-82 · What a model list names together is bounded

Status: **Decided by the development agent** on 2026-12-23 (package SRF-OLLAMA-1) — selected from the options below; it stands until the
owner objects. **Built:** `readList` of [manifest.go](../../../internal/formats/ollama/manifest.go), `readContents` of
[references.go](../../../internal/formats/ollama/references.go).

Context: each document was bounded, what a list's documents name together was not. 10,000 children of 4 MiB and 10,000 layers each are 40 GB
to read and 100 million layers to check in one push.

| What a list names together | Bound | Answer past it | Bound's key | Holds for |
|---|---|---|---|---|
| Different models | 4,095, with the list 4,096 manifests | 400 `MANIFEST_INVALID` | `model_list_children` | a push and a remote's fetch |
| Configs and layers of all its models, a file two models share counted for each | 100,000 | 400 `MANIFEST_INVALID`; a copy refuses the tag with `ollama_manifest_invalid` | `model_layers` | a push and the copy of a tag |
| Bytes of its models' manifests | 64 MiB | 413 `SIZE_INVALID` | `model_manifest_bytes` | a push |

| Option for the number of models | For | Against |
|---|---|---|
| (a) As many as a copy takes, 4,096 manifests with the list (Q-OLL-61) (chosen) | Whatever is stored can be copied and promoted | A list of more models than any known is refused |
| (b) 10,000, the entries of one document | One number | A list is stored that no copy takes |
| (c) A few hundred | A smaller worst case | A guess: nothing in the product needs it |

| Option for the rows of models that share their files (package SRF-OLLREFS-1, 2026-12-31; it stands until the owner objects) | For | Against |
|---|---|---|
| (a) Bound them: a file counts for each model that names it (chosen) | One number, checked before the first row; ten models of the most layers one manifest may have fit | A list past it is refused |
| (b) Write them in several transactions | No bound | A list could be read, and swept, half recorded; every reader of the rows would have to know that |

**Choice:** (a) for both. The rows are written in the push's one transaction; the bound was chosen so that this transaction stays short, measured once and
not a test. A real list names a handful of models. A remote fetches each child when a client asks for it, one blob at a time, so only the
first bound meets a fetch; its failure in the download queue is Quader's bound and is not retried (R-CUR-034).

A copy writes the same rows in one transaction, and a remote never held a list it cached against the second bound. So the walk of the
closure counts them too and refuses the tag past it with the push's code and sentence, before anything is written; other tags of the
same copy are taken (`takes` of
[references.go](../../../internal/formats/ollama/references.go), `TestR_OLL_009_ACopyCountsWhatAListsModelsName`).

### Q-OLL-83 · A model a list names twice is read and recorded once

Status: **Decided by the development agent** on 2026-12-23 (package SRF-OLLAMA-1) — selected from the options below; it stands until the
owner objects. **Built:** `namedBy` and `readContents` of [references.go](../../../internal/formats/ollama/references.go).

Context: each entry of a list was read, parsed, checked and written by itself, through a virtual repository twice. 1,000 entries of one model
were 1,000 reads (2,000 through a virtual repository), 1,000 writes of one row and a check of 4,000 files.

| Option | For | Against |
|---|---|---|
| (a) The list is stored byte for byte; its different children are read, checked and recorded once (chosen) | The digest is the client's; a list may name one file for two runners | The row of a child named twice keeps the first entry's runner and format |
| (b) Refuse a digest named twice | Nothing to count | A document the reader accepts and Ollama reads is refused |
| (c) Store the list without the second entry | One entry per row | Other bytes than were pushed: another digest |

**Choice:** (a). No Ollama client was run with such a list.

### Q-OLL-84 · One digest has one size, and a sum of sizes stops at the largest number

Status: **Decided by the development agent** on 2026-12-23 (package SRF-OLLAMA-1) — selected from the options below; it stands until the
owner objects. **Built:** `add` of [references.go](../../../internal/formats/ollama/references.go), `ContentSize` and `addSize` of
[manifest.go](../../../internal/formats/ollama/manifest.go), `tagLookup.list` of [facts.go](../../../internal/formats/ollama/facts.go), the
statement `OllamaVersionSizes`.

Context: a remote's manifest declares its sizes before any layer is there. Two layers of 2^62 bytes made a negative size, and one of nearly
2^63 made the version list of its model answer 500, as the statement added to it.

| Option | For | Against |
|---|---|---|
| (a) Sums stop at the largest number, and one digest with two sizes is refused as in OCI ([Q-OCI-366](oci.md#q-oci-366--a-manifest-that-names-one-digest-with-two-sizes-is-refused)) (chosen) | No screen and no list breaks; no size limit is invented | An absurd manifest shows an absurd size |
| (b) Refuse a manifest whose sum passes the largest number | Such a model is never shown | A lookup of the upstream has to show the tag anyway, so the sum needs the stop there too |

**Choice:** (a).

### Q-OLL-15530 · A model's page reads at most eight texts and 1 MiB of them

Status: **Decided by the development agent** on 2027-01-02 (SRF-OLLAMATEXTS-1) — selected from the options below; it stands until the
owner objects. **Built.** R-OLL-018. Q-OLL-14 stands: the page reads the layers when it is shown, each up to 256 KiB.

Context: a manifest may name any number of text layers. A model carries up to five: a template, a system prompt, parameters and licences.

| Option | For | Against |
|---|---|---|
| (a) The first eight in the order of the page's sections, the licences last, 1 MiB together; the others are named by their number (chosen) | A model's page is whole; what a page costs has a bound | A ninth text is read by its download |
| (b) A count alone | One number | Eight texts of 256 KiB are 2 MiB of a page nobody reads |
| (c) The texts one by one on request | No bound needed | A route and a control for what no model has |

**Choice:** (a).

- The parameters, which the page decodes into its table, are read first; so a bound leaves out a licence before any other text.
- The bytes read, the text made of them and the values of the parameters are charged to the request's memory guard before they are read,
  and stay charged until the request ends, or the step of a job that renders the page. A replica without room answers as for the
  manifest.
- `moreTexts` is a fact of the manifest, as `moreLayers` is. The page says it in one sentence that leads to the tab **Files**.
- The copy another repository lends (api-and-ui.md Q-UI-2413) is read by the same function.

**Applied in the spec:** R-OLL-018. Code: `textLayers` and `textsOf` of
[view_model.go](../../../internal/formats/ollama/view_model.go), [ollama-model.ts](../../../web/src/app/views/packages/ollama-model.ts).

## What this does not cover

### H-4732 · With the trash can off, deleting a whole name can cost an earlier deletion its restore

Component: the removal of R-OLL-005 (Q-OLL-81). Subject: a model of a local repository that lies in the trash can from before an administrator
switched the trash can off. Live. The model was pushed again and shares a layer with another live model, so the trash can does not hold that
layer. A permanent deletion that takes the model's tag alone leaves the layer; one that names the folder of the whole name takes it, as it
says. The restore of the earlier deletion is then refused with the missing file's name (Q-OLL-79); nothing broken is served. What makes it
real: the trash can switched off within its retention, and a name pushed again and deleted whole in that time. Read from a unit test on the
memory host, not from a running installation.

### H-3111 · A tensor model's blob is read twice

Component: Ollama's `transfer` download (R-OLL-007). Subject: a tensor model, a list's child, the config of a `requires` check. Live with
the first such model. `resolve` drains a 200's body before it reads the blob again with a range; only a redirect to another host avoids it,
and Quader redirects nowhere (Q-OLL-5). A GGUF's discovery likewise costs what the replica sent before Ollama closed the body. What makes
it real: tensor models of several GB; each costs twice its size in egress and in the replica's reads.

### H-3199 · Every request to an upstream that challenges reads and opens the remote's key

Component: the signed token request (R-OLL-011, ADR-401). Subject: a remote whose upstream challenges every request. Dormant:
`registry.ollama.ai` challenges only Ollama's own `User-Agent` [V-live], and the remote sends Quader's. The engine asks the format for the
token request before each request to an upstream whose challenge it remembers, and the format signs it then, so each such request reads the
key's row and opens it once, although the token is asked for once and reused. What makes it real: an upstream that challenges every
request, such as another Quader with private models; it costs a database read per upstream request, not a token request.

### H-4393 · A model of thousands of layers can run into the endpoint's rate class

Component: the request figures of a caller's profile ([usage-and-limits.md](../usage-and-limits.md) R-LIM-010) and the class of a further
endpoint (R-EP-015), which has Standard's by default. Subject: a person who pulls or pushes a model in safetensors. Live. A pull is two
requests a layer (H-3111), a push up to four. They pass at any speed up to the burst (4,000 for Standard, 1,000 without a credential) and
then at the figure's rate (200 and 50 a second). Ollama asks for up to 64 layers at a time and gives a layer six attempts within about a
second whatever `Retry-After` says [V-code `transfer/transfer.go`, 2026-12-20], so a longer `429` ends the command; a second push goes on
with what is stored. What makes it real: more than about 2,000 layers that arrive faster than a hundred a second for 20 s, a pull without a
credential faster than 25 layers a second, or a pull right after a push by the same caller, since both count in one window of 20 s.
Measured on 2026-12-26 with tiny layers under Standard: a push of 1,531, its second run and a pull of them by another person finish; the
pull right after the push by the same person got a `429` after 2,929 requests. `package_write` counts no blob upload,
on a bound host and below `/api/ollama/` alike ([Q-LIM-34980](../usage-and-limits.md#q-lim-34980--the-route-says-that-it-is-a-step-of-an-upload-not-the-path)).
