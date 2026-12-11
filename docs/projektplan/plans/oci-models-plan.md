# OCI model artifacts L4 · models in the existing OCI format

> **State (2026-12-12):** open, not started. The owner put L4 into this session's scope on 2026-12-11. Specified in this change:
> [formats/oci.md, "Model artifacts"](../../spec/formats/oci.md#model-artifacts) (R-OCI-047 to R-OCI-052, Q-OCI-300 to Q-OCI-305, H-3140
> to H-3142) and the platform work L4 needs, each on its owning page:
> - [storage.md](../../spec/storage.md): R-STOR-117 and R-STOR-118, Q-STOR-710 and Q-STOR-711, H-3144;
> - [malware-scanning.md](../../spec/malware-scanning.md): R-MAL-046 and Q-MAL-157, with H-3145 in [security/malware-scanning.md](../../security/malware-scanning.md);
> - [vulnerability-scanning.md](../../spec/vulnerability-scanning.md): R-VULN-059, Q-VULN-366 and H-3143;
> - [api-and-ui.md](../../spec/api-and-ui.md): R-UI-287, Q-UI-2001 and Q-UI-2002;
> - [decisions.md](../../decisions.md): ADR-390 and ADR-391.
>
> No question waits for the owner. A package that lands is deleted here in the same commit.

Written by the development agent on 2026-12-12 against `main` at `9526f7692`. Sources:
- the research [llm-models.md](../llm-models.md) (sources of 2026-11-27);
- the clients' sources read on 2026-12-11: Docker Model Runner v1.2.10, v1.2.11 and `main`; `kit` v1.17.0; `modctl` v0.2.2, v0.2.3 and
  `main`; `oras` v1.4.0 with oras-go; RamaLama v0.26.0;
- Docker Hub's `ai/smollm2` (manifests and configs only, a handful of anonymous reads).

Marks: **[V]** read in this repository's code, in a client's source or in a live answer; **[I]** computed or inferred. Builder-days and
the seconds of tests to come are estimates [I].

## L4 in one flow

```mermaid
flowchart LR
  subgraph ways["Ways in"]
    P["push: Model Runner, modctl, oras<br/>POST + one PUT"]
    K["push: kit<br/>100 MiB PATCH chunks"]
    F["fill: Docker Hub ai/<br/>through the preset"]
  end
  P --> S["upload session<br/>storage.uploads.max_size 150 GiB<br/>(OM-P1)"]
  K --> S
  F --> G{"above one part?"}
  G -- no --> SP["spool, as today"]
  G -- yes --> ST["staged in the object store<br/>(OM-P2)"]
  S --> M["manifest"]
  SP --> M
  ST --> M
  M --> R{"model config or<br/>model artifactType?"}
  R -- yes --> MO["kind model, packaging, facts, files<br/>(OM-1, OM-2, OM-3)"]
  R -- "empty config" --> OT["kind other"]
  R -- "image config" --> IM["image: scanned as today"]
  MO --> NV["no image scan: N/A · Not an image"]
  OT --> NV
  MO --> MC["malware: ClamAV + model check,<br/>through a tar's entries (OM-P4)"]
```

## The clients, on the wire

As few clients as show a difference on the wire (CLAUDE.md, "Tests stay runnable"); what OCI already answers needs no client of its own.

| Client, version read | What it does on the wire [V, its source at that tag] | Already answered by OCI [V] | Tier (R-OCI-052) |
|---|---|---|---|
| Docker Model Runner v1.2.11 (`docker model`, standalone `dmr` with the same command tree) | containerd's resolver and pusher: `POST`, then the whole layer in one `PUT`; five layers at once; a token asked ahead for `pull,push` with Basic; `Range: bytes=<offset>-` resume that requires a 206; redirects followed. Its realm guard refuses a token realm on `localhost`, a Docker-internal name or a private, loopback or link-local address, and from v1.2.11 allows one on the registry's own authority (v1.2.10 refuses it). Credentials from `DOCKER_USERNAME` and `DOCKER_PASSWORD`, then `~/.docker/config.json`. `MODEL_RUNNER_REGISTRY_MIRRORS`: the mirror's `/v2/` is its URL's path plus `/v2` | the realm on the request's authority (R-OCI-003); sessions (R-OCI-011); 206 (R-OCI-010); the mirror through a bound host (R-OCI-029) | e2e set `oci`, one pod |
| `kit` v1.17.0 | below 100 MiB oras-go's `POST` and one `PUT`; at 100 MiB and more `PATCH` chunks of 100 MiB with `Content-Range: <start>-<end>` (not toward ghcr.io and two cloud providers' registries); each answer's `Range` read as exactly `0-<end>`; `OCI-Chunk-Min-Length` ignored; a 416 not handled; a 401 answered by one new token. Default layer: an uncompressed tar of the model's folder | the strict `Content-Range` and the `Range` of each answer (R-OCI-011, Q-OCI-111) | fixture (unit); the chunks replayed in process (integration, OM-6) |
| `modctl` v0.2.3 and `main` | oras-go's `HEAD`, monolithic push, the manifest by digest, then by tag; `--raw` true by default, one raw layer a file. Releases write `application/vnd.cnai.model.*`, `main` `application/vnd.cncf.model.*`, the same config document | the conformance suite's push and pull (R-OCI-035) | fixtures of both spellings (unit) |
| `oras` v1.4.0 | OCI 1.1: the empty config, `artifactType` (default `application/vnd.unknown.artifact.v1`), a file as `application/vnd.oci.image.layer.v1.tar` named by `org.opencontainers.image.title`, referrers with `OCI-Subject` | the conformance suite | fixtures of a file and a folder (unit) |
| RamaLama v0.26.0 | `car` and `raw` are images pushed and pulled by Podman; its reader of ModelPack artifacts reads anonymously only | Podman's case of the format | none (H-3142) |
| KServe modelcars | images the kubelet pulls | the format's Kubernetes case | none |
| Docker Hub `ai/` | `ai/smollm2:latest` a Docker model (a GGUF of 270,590,624 bytes and a licence), `:360m` and `:360m-safetensors` ModelPack with raw layers; no index read; `ai/gpt-oss:120b-f16` one GGUF layer of 65,369,017,728 bytes (llm-models.md §1) | the Docker Hub preset (R-OCI-021); `ai/smollm2` takes no `library/` (Q-OCI-14) | the closing run: manifests and configs only |

## The platform, today and what L4 needs

| Topic | Today [V] | What L4 needs | The smallest change | Specified |
|---|---|---|---|---|
| Image or not | `IsImage` of [signatures_gate.go](../../../internal/formats/oci/signatures_gate.go) counts a layer of the `application/vnd.docker.` or `application/vnd.oci.image.` family as a runtime's: a Docker model (`application/vnd.docker.ai.*`) and an ORAS file (`application/vnd.oci.image.layer.v1.tar` under the empty config) are images; their scan fails [I], and `onMissingData: block` refuses them with `vulnerability_data_missing` | a model and an artifact of the empty config are no image | the model rule and the empty config before the layer rule | R-OCI-047, R-VULN-059, Q-OCI-300, Q-VULN-366, ADR-391 (OM-1) |
| The kind | `artifactKind` of [view_facts.go](../../../internal/formats/oci/view_facts.go): image, helm-chart, signature, sbom, attestation, other; a model is `other` | `model` and `metadata.modelPackaging` | one case and the packaging | R-OCI-047 (OM-1) |
| A config's facts | `ConfigKind` and `ReadConfig` of [manifest/config.go](../../../internal/formats/oci/manifest/config.go) read an image's and a chart's config | a model's, by packaging | a third kind `model` on the same strict reader | R-OCI-048, Q-OCI-301 (OM-2) |
| A layer's name | `oci_manifests.blobs`: digest, type, size, foreign ([rows/facts.go](../../../internal/formats/oci/rows/facts.go)) | the path a layer names | `path` beside them | R-OCI-049, Q-OCI-302 (OM-2, OM-3) |
| A session's bound | `storage.upload.max_size` (10 GiB) bounds a single request and a session alike and must fit the spool, though a session spools one part; 10,000 parts of `storage.uploads.part_size` 16 MiB hold 156.25 GiB; `max_staged_bytes` 256 GiB | 65 GB layers through a session; Ollama's `qwen3:235b`, 142 GB, for L2 | `storage.uploads.max_size`, 150 GiB: the most 10,000 parts of 16 MiB hold, rounded down | R-STOR-117, Q-STOR-710, Q-OCI-305 (OM-P1) |
| A fill's spool | a fill spools the whole file (R-STOR-114, built); the chart's budgets: `packages` 18 GiB, worker 3 GiB; a larger fill is refused at once | Docker Hub's `ai/` layers of 65 GB on the chart's defaults | above one part, the session's staging in the object store | R-STOR-118, Q-STOR-711, ADR-390, closes H-2926 (OM-P2) |
| A new remote's limit | `catalog.Facts.DefaultMaxArtifactBytes` exists (Hugging Face: 50 GB); OCI sets none, so a remote holds the system's 10 GiB | 150 GiB as the value in the field, the session bound's number | the OCI fact | R-OCI-051, Q-OCI-305 (OM-6) |
| Chunked pushes | R-OCI-011 answers `Range: 0-<end>` (Q-OCI-111) | what `kit` reads | none; a test | R-OCI-051 (OM-6) |
| Resume | a stored blob answers 206 (R-OCI-010, R-STOR-012) | Model Runner's resume | none; a blob not stored waits for the whole fill (H-2928) | — |
| The token's realm | on the authority the request arrived on (R-OCI-003) | Model Runner v1.2.11's guard on a private network | none; a unit test; earlier versions stay out (H-3140) | R-OCI-050 (OM-4) |
| Malware | the model check (R-MAL-044, built) reads raw GGUF, safetensors and pickle blobs whole; ClamAV's `too_large` or `limits_exceeded` and a model-check `clean` give `clean`; a tar is split for `clamd`, an entry above `max_file_size` is `limits_exceeded`, the model check reads no tar | KitOps' default tar of weights above 1 GiB checked | the model check walks a tar's headers by ranges; the scanner gets the other entries' ranges | R-MAL-046, Q-MAL-157, H-3145 (OM-P4) |
| Clients | `FORMAT_CLIENTS` for `oci` in [clients.ts](../../../web/src/app/features/setup/clients.ts): Docker, Podman, Helm; `clientsOfKind` gives a chart Helm alone | the four model clients by packaging | three rules beside the chart's | R-OCI-050, Q-OCI-303, Q-UI-2002 (OM-4) |
| Screens | no block of a model's facts | four facts on the plain path, the rest in Details | a platform block of `metadata.modelFacts`, for L2's Ollama too | R-UI-287, Q-UI-2001 (OM-P3, OM-3) |
| e2e clients | the images Docker, Podman and cosign of `test/e2e/ociclients` | Model Runner | one image `dmr` | R-OCI-052, Q-OCI-304 (OM-5) |

### Where the sources differ from FULL.md and llm-models.md

Corrected in this change, in both files, dated 2026-12-11:
- `modctl`'s releases (v0.2.1 to v0.2.3) write the first names `application/vnd.cnai.model.*`; only its `main` writes `vnd.cncf` [V].
- Docker Hub's `ai/` ships ModelPack for GGUF too (`ai/smollm2:360m`), not only for safetensors and MLX [V-live].
- The research's "the OCI format already accepts all of them" holds for storing; the code takes a Docker model and an ORAS file for images
  [V].
- A spool sized for the largest file is not what L4 builds: a fill above one part is staged (Q-STOR-711).
- The model check (L1) already makes a raw weight file above ClamAV's limits `clean`; only tar layers stay `unscannable`.
- New, not in the research: Model Runner's realm guard (v1.2.11) and `kit`'s 100 MiB chunks.

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| OM-P1 | A session's own bound; the start's checks move to it; the admin guide's sizing | R-STOR-117 | `internal/config/storage.go`, `internal/uploads/append.go`, `service.go`, `docs/manual/operate/storage.md` | unit (`internal/config`, `internal/uploads`): KiB bodies, +0.5 s | 1 | — |
| OM-P2 | A fill above one part staged as a session of `origin` `fill`, verified, then finalized; the collection cleans a cut one | R-STOR-118 | `internal/proxy/fetch.go`, `internal/blob/store.go`, `internal/uploads/` (`rows.go`, `finalize.go`), the schema of `upload_sessions` | unit (`internal/proxy`, `internal/uploads`): part size 5 MiB, a 12 MiB stub body, +3 s; integration `proxy`: a declared 49 GB, one part and 64 KiB streamed, +3 s | 4 | — |
| OM-P3 | The platform's block of a model's facts: `metadata.modelFacts` in the API, the facts line's four and Details' rest | R-UI-287 (the block) | `api/openapi.yaml`, `web/src/app/views/packages/model-facts.ts` (new, beside `model-files.ts` of Hugging Face), `messages.de.xlf` | web unit (`model-facts.spec.ts`), milliseconds | 1.5 | — |
| OM-P4 | The model check walks an uncompressed tar's entries by ranges; the scanner gets the small entries' ranges; the verdict table | R-MAL-046 | `internal/malware/modelcheck/`, `internal/malware/job/`, `internal/malware/scanner/` | unit: tars of a few KiB, +2 s; integration `malware`: a tar of 6 KiB with `max_file_size` 1 KiB, +3 s | 3 | — |
| OM-1 | The model rule: kind `model`, `metadata.modelPackaging`, no image; the empty config no image; the fixtures the real tools made | R-OCI-047, R-VULN-059 | `internal/formats/oci/signatures_gate.go`, `view_facts.go`, `manifest/`, `testdata/models/` (manifests and configs of a few hundred bytes), `api/openapi.yaml` (the kind and the packaging), the kind's word in `web/src/app/views/packages/image-facts.ts` and `messages.de.xlf` | unit (`internal/formats/oci`), +0.5 s; integration `oci`: a GGUF of 112 bytes, +2 s | 1.5 | — |
| OM-2 | A model's config read as a third kind; `metadata.configs[…].model` and `metadata.modelFacts`; a layer's path in `oci_manifests.blobs` | R-OCI-048, R-OCI-049 (the path) | `internal/formats/oci/manifest/config.go`, `rows/`, `view_facts.go`, `image_facts.go` | unit (`manifest`), +0.5 s; integration in OM-1's case | 2 | OM-1 |
| OM-3 | The screens: the kind in lists, the version page, the tab Files by path or role, the facts through OM-P3's block; renders and the manual's shot | R-UI-287 (the OCI part), R-OCI-049 (the names) | `web/src/app/views/packages/` (`image-facts.ts`, `image-details.ts`, `package-version-view.ts`, a new `model-layers.ts`), `web/e2e/renders/screens.ts` and a seed of three models of a few KB, `docs/manual/` | web unit, milliseconds; renders about 6 tests (1 runner-minute); one shot pair of about 90 KB | 2 | OM-2, OM-P3 |
| OM-4 | The four clients: `Descriptor.Clients`, their templates, the version's commands by packaging, Set up client, the guide's part "Models" | R-OCI-050 | `internal/formats/oci/setup.go`, `guide/`, `web/src/app/features/setup/clients.ts`, `messages.de.xlf`, the row of `TestR_API_053_EveryFormatNamesItsClients` | unit, milliseconds; kit check 8, +0.01 s; web unit (`clients.spec.ts`) | 1.5 | OM-1 for the version's commands only |
| OM-5 | Model Runner in the e2e set `oci`; the closing run's `ai/smollm2` | R-OCI-052 | `test/e2e/ociclients/` (`Dockerfile.dmr`, `build.sh`, `check-pins.mjs`), `.github/scripts/client-images.sh`, `test/e2e/oci_clients_test.go`, `oci_closing_test.go` | e2e: a Docker model and a ModelPack of a 112-byte GGUF pushed, pulled and listed, about 45 s in the leg; closing run about 10 s on its dispatch, a few KB from Docker Hub | 3 | OM-1, OM-4 |
| OM-6 | The OCI remote's default limit, 150 GiB; `kit`'s chunks answered | R-OCI-051 | `internal/formats/oci/format.go`, `test/integration/oci/` | unit, milliseconds; integration `oci`: three chunks of 1 KiB, +1 s | 0.5 | OM-P2 |

L4: 20 builder-days [I]. At most four builders (rules.md rule 10):

| Builder | Packages in order | Ends after [I] |
|---|---|---|
| A | OM-P1, OM-P2, OM-6 (OM-P1 first: both touch `internal/uploads`) | 5.5 days |
| B | OM-1, OM-2, OM-3 | 5.5 days |
| C | OM-4, OM-5 (OM-5 starts once OM-1 has landed) | 4.5 days |
| D | OM-P3, OM-P4 (OM-P3 first: OM-3 needs it) | 4.5 days |

The longest chain of dependencies is OM-1 → OM-2 → OM-3, 5.5 builder-days; builder A's sequence is as long by choice, not by
dependency (OM-P2 → OM-6 is 4.5).

**What a builder settles first [I, not verified]:**
- OM-1: the fixtures are made once by the real tools against a local registry; `docker model package` may refuse a GGUF without tensors,
  in which case the GGUF of the fixtures and of OM-5 carries one tensor of a few bytes.
- OM-4: the KitOps layer's path, from the Kitfile, is read in the order `kit pack` writes the layers.
- OM-5: whether `dmr serve` reaches out for its inference backends at start; the case asserts push, pull and list, which need none, and
  runs with the cluster's network as the set does today.
- OM-P4: whether the scan listener answers a range; without it the scanner reads past the large entries (R-MAL-046).

## What it costs in CI

Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) [V]. L4 adds no format: its numbers
add to the OCI column and, for the OM-P packages, to the platform's tests, which run once whatever the number of formats.

| Tier | L4 [I] | OCI today [V] | Mean today [V] | What every push gains [I] |
|---|---:|---:|---:|---|
| Unit, package seconds | 1 (OM-1, OM-2, OM-4, OM-6) + 5.5 (OM-P1, OM-P2, OM-P4) | 50 | 88 | about 2 s of the unit job's wall time |
| Kit | 0.01 | 0.1 | 0.5 | none |
| Integration, package seconds | 3 (`oci`) + 3 (`proxy`) + 3 (`malware`) | 221 | 200 | about 3 s to each shard these areas go into |
| e2e leg, minutes | 0.75 | 22 | 18 | none: a push of shared code runs npm's leg, a push of OCI's own code the OCI leg with these 45 s |
| Renders, tests / runner-minutes | about 6 / 1 | 100 / 16 | 76 / 13 | at most the six, on a push that changes their screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 86,597 | 111,186 | — |
| Nightly set, minutes | 0.75 | 20 | 18 | — |
| Client images | `dmr`, about 150 MB, built from source | docker, podman, cosign | — | loaded only by the OCI leg and the OCI nightly set |

The OCI column's screenshots rise to about 177,000 bytes, above npm's 174,023: a model's version page is the one screen the guide's part
"Models" shows, and no image shot is replaced.

**With 25 formats:** unchanged. Model Runner runs in the OCI set alone; no leg loads its image but OCI's; no matrix over formats or
packagings (the three other clients are fixtures); the platform's tests of OM-P1, OM-P2 and OM-P4 are format-free and run once. L2
(Ollama) reuses OM-P1, OM-P2 and OM-P3 and adds only its own constants.

## Screens

By "simple by default" (R-UI-067) and "a hash is a detail" (R-UI-283), R-UI-287:
- A list's kind and the version page's heading say **Model**.
- The facts line beside the size shows at most four facts: parameters, quantisation, format, architecture ("361.82 M · IQ2_XXS/Q4_K_M ·
  GGUF · llama").
- Details holds every other fact and the layers.
- The tab Files names a layer by its path ("model-q4.gguf"), else by its role ("Weights (GGUF)"), each digest behind its checksums button.
- The version's commands offer the packaging's clients and no pull by digest. Set up client lists Docker Model Runner, modctl, KitOps and
  ORAS after Docker, Podman and Helm.

Rendered before landing in both schemes, wide and narrow, with a Docker model, a ModelPack and a KitOps model of a few KB each and a list
of images and models (hard rule 11).

## Shared with L2 (Ollama)

OM-P1, OM-P2 and OM-P3 serve Ollama too; L2's plan, [ollama-plan.md](ollama-plan.md), builds none of them and waits for them where its
packages need them. The session bound's default became 150 GiB on 2026-12-12 with L2's plan, before anything was built.

| Package | What Ollama takes from it |
|---|---|
| OM-P1 | its pushes go through the platform's upload sessions, bounded by `storage.uploads.max_size` (R-OLL-010); 150 GiB admits `qwen3:235b` |
| OM-P2 | its remote's fills of GGUF layers above one part are staged (R-OLL-010) |
| OM-P3 | its model page shows parameters, quantisation, format and architecture from `metadata.modelFacts` (R-OLL-018) |
| OM-1 | the rule's form, not its list: an Ollama manifest carries Docker's image config (`application/vnd.docker.container.image.v1+json`, [llm-models.md](../llm-models.md) §3.1), so R-OCI-047 keeps it an image; L2's own format decides by the `application/vnd.ollama.image.*` layers |

## Questions for the owner

None. Every choice L4 needed is one the rules answer; each stands as a decision of the development agent until the owner objects:
Q-OCI-300 to Q-OCI-305, Q-STOR-710, Q-STOR-711, Q-MAL-157, Q-VULN-366, Q-UI-2001, Q-UI-2002.

## Not verified

- The version of Model Runner that Docker Desktop bundles, so how many desktop users H-3140 reaches.
- Whether Model Runner follows a credential helper (`credsStore`) of `~/.docker/config.json`; it reads the file [V], the helper was not
  read.
- Whether `docker login` of the docker command line works on a host without an engine; the snippet's `configure` assumes it.
- Whether a store's server-side copy of 50 GB stays within `storage.upload.commit_deadline` (1 h); Q-STOR-711 is revisited if it does not.
- The sizes of the `dmr` image, and the 45 s of the e2e case, until OM-5 measures them.
