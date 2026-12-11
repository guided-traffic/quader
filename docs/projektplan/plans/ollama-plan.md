# Ollama L2 · a format of its own on the platform's registry services

> **State (2026-12-12):** open, not started. Specified in this change: [formats/ollama.md](../../spec/formats/ollama.md) (R-OLL-001 to
> R-OLL-021, Q-OLL-1 to Q-OLL-16, H-3110 to H-3114) and the platform work L2 needs on the owning pages: R-EP-022, R-EP-023, Q-EP-108 to
> Q-EP-110 and H-3116 ([endpoints.md](../../spec/endpoints.md)); R-OCI-043 and Q-OCI-284 ([formats/oci.md](../../spec/formats/oci.md));
> R-AUTH-049, R-AUTH-050, Q-AUTH-681 to Q-AUTH-683 and H-3117 ([identity-and-authentication.md](../../spec/identity-and-authentication.md));
> R-UI-284 and Q-UI-1981 ([api-and-ui.md](../../spec/api-and-ui.md)); R-MAL-045 ([malware-scanning.md](../../spec/malware-scanning.md));
> Q-HF-59 ([formats/huggingface.md](../../spec/formats/huggingface.md)); H-3118 ([bastion.md](../../spec/bastion.md)); ADR-380 to
> ADR-383 ([decisions.md](../../decisions.md)). A push's bound, a large fill's staging and the block of a model's facts are L4's,
> packages OM-P1, OM-P2 and OM-P3 of [oci-models-plan.md](oci-models-plan.md) (R-STOR-117, R-STOR-118, R-UI-287); this change raised the
> session bound's default from 128 to 150 GiB (Q-STOR-710, Q-OCI-305). No question waits for the owner. A package that lands is deleted
> here in the same commit.

Written by the development agent on 2026-12-11 against `main` at `585d9c0c3` and aligned with L4's plan on 2026-12-12 against `9044c2366`,
from the research [llm-models.md](../llm-models.md) (sources of 2026-11-27), a reading of Ollama's `server/`, `transfer/`, `auth/`,
`manifest/` and `types/model/` at `7a22a0ed` (2026-12-11, after v0.40.22) and its FAQ, and a handful of anonymous reads of
registry.ollama.ai and hf.co on 2026-12-11 and 2026-12-12. Marks: **[V]** read in this repository's code, in Ollama's code or in a live
answer; **[I]** computed or inferred. Builder-days and seconds of tests to come are estimates [I].

## L2 in one flow

A pull of a private model through a remote, on the host bound to the remote:

```mermaid
sequenceDiagram
    participant O as Ollama server
    participant Q as Quader (ollama.example.com, bound to team/ollama)
    participant U as registry.ollama.ai
    participant R as R2
    O->>Q: GET /v2/library/llama3.2/manifests/3b
    Q-->>O: 401 Bearer realm="https://ollama.example.com/v2/_token"
    O->>Q: GET /v2/_token?nonce&scope&service&ts, Authorization: <key>:<signature>
    Note over Q: R-AUTH-050: ts, signature, then the key's row (R-AUTH-049)
    Q-->>O: {"token": "qdr_rgt_…"}
    O->>Q: GET manifests/3b, Bearer
    Q->>U: GET manifests/3b (Ollama's Accept; the remote's own key if challenged)
    Q-->>O: 200 manifest (the bytes as stored)
    O->>Q: HEAD blobs/sha256:…
    Q-->>O: 200 Content-Length
    O->>Q: GET blobs/sha256:…, Bearer
    Q->>U: GET blob
    U-->>Q: 307
    Q->>R: GET (no credential)
    Q-->>O: 200, Location: …/blobs/sha256:…?qdr_exp&qdr_tid&qdr_sig (24 h, R-EP-023)
    O->>Q: up to 16 GET with Range, no Authorization, to the Location
    Q-->>O: 206 parts
    O->>O: SHA-256 of the file
```

## The platform, today and what L2 needs

| Topic | Today [V] | What L2 needs | The smallest change | Specified (package) |
|---|---|---|---|---|
| `/v2/` on a bound host | `catalog.Facts.BoundPrefixes` derives `/v2/` for `RegistryRoot` alone, `BoundPaths` lie below `/.well-known/` ([bound.go](../../../internal/formats/catalog/bound.go)); `registryMatch` serves the registry root's format alone ([registry_target.go](../../../internal/api/dispatch/registry_target.go)); `BoundRepository(r, f)` reads a binding per format | Ollama's `/v2/<ns>/<model>/…` on the host of the model's name | a fact `BoundRegistry`: on a host bound to a repository of such a format, `/v2/<rest>` other than the core routes is that format's | R-EP-022, Q-EP-108 (OL-P1) |
| Token service and enforcement point | the scope grammar of [scope.go](../../../internal/auth/registrytoken/scope.go), the grantor and `enforce.go` of `internal/api/registry` resolve OCI names, by path or on a host bound to an OCI repository (R-OCI-029) | scopes of the bound format's names, the realm on the bound host | the scope's name resolved in the bound repository; the route's action from the bound format's routes | R-OCI-043, Q-OCI-284 (OL-P1) |
| Ollama's credential | `api_token.type` is `pat`, `sat`, `cit`, `bst` (migrations `00007`, `00033`); `defaultTokenTypes` is `[pat sat cit lnk]` ([endpoints.go](../../../internal/config/endpoints.go)); the stage reads `Bearer`, `Basic`, `Token` and the Hub spelling, no value without a scheme | the server's public key as a user's credential; the signed token request | a row of the type `olk` found by the key's fingerprint; the token service verifies the signature before any lookup | R-AUTH-049, R-AUTH-050, Q-AUTH-681 to Q-AUTH-683 (OL-P2) |
| A grant for the parts | R-EP-021's grant (`qdr_exp`, `qdr_tid`, `qdr_sig`) on routes of `Route.DownloadGrant` ([route.go](../../../internal/formats/route.go)), minted only for a PAT, SAT or CIT (Q-EP-107), life `server.download_grant_ttl` 300 s, at most 3,600 | a grant for a registry token's request that lives as long as a download of hours | the grant names the credential the registry token narrows; a route declares its life up to 24 h | R-EP-023, Q-EP-109, Q-EP-110 (OL-P3) |
| A push of a model | a session is bounded by `storage.upload.max_size` (10 GiB), the repository's limit and 10,000 parts (`stream` of [append.go](../../../internal/uploads/append.go)); it spools one part at a time; the finalize is a server-side copy in 1 GiB parts above 5 GiB, 2 min plus 1 s per 64 MiB ([copy.go](../../../internal/blob/s3/copy.go)); Ollama's client sets no timeout on the closing request (`makeRequest`, [V]) | blobs of 40 to 400 GB; `qwen3:235b`'s one GGUF is 142,154,073,664 bytes [V-live, 2026-12-12] | none in L2: L4's `storage.uploads.max_size`, 150 GiB | R-STOR-117, Q-STOR-710 (OM-P1 of [oci-models-plan.md](oci-models-plan.md)) |
| A remote's fill of a model | bounded by the remote's limit and the replica's whole spool (R-STOR-114); the chart's spools hold 18 GiB (`packages`) and 3 GiB (worker) | `qwen3:32b`'s 18.8 GiB and every larger model | none in L2: L4's staging of a fill above one part in the object store; the Ollama remote's limit is the session bound's 150 GiB | R-STOR-118, Q-STOR-711, ADR-390 (OM-P2); Q-OLL-11 (OL-1) |
| A model's facts on the version page | no block of a model's facts in `web/src/app/views/packages/` | parameters, quantisation, format, architecture from the config | none in L2: L4's block, fed by the format's `metadata.modelFacts` | R-UI-287, Q-UI-2001 (OM-P3); R-OLL-018 (OL-5) |
| A bodyless `POST ?digest=` | R-OCI-011 reads every `POST ?digest=` as a monolithic upload | Ollama's tensor path opens a session that way | the format's own handler; nothing shared changes | Q-OLL-7 (OL-1) |
| The image scanner | scans manifests of repositories of the format `oci` only (R-VULN-033) | a model is never an image | none | R-OLL-017 |
| The model check | `internal/malware/modelcheck` reads a GGUF's header by its content, whatever the format (R-MAL-044) | GGUF layers checked | none; the gate's routes are the format's | R-MAL-045 (OL-2) |
| Presets | preset ids are unique across formats; each preset is a well-known repository of the project `upstream`, created switched off (R-REPO-066) | `registry.ollama.ai` and Hugging Face's GGUF view | two presets; their well-known repositories reach an Ollama client once an administrator binds a host to them | R-REPO-062's rows, R-OLL-011, R-OLL-014 (OL-3) |
| The remote's key | sealed columns are declared with `secrets.Register` ([key.go](../../../internal/signing/key/key.go), `repository_secrets`) | a remote signs a token request when its upstream challenges | `ollama_remote_keys`, sealed | R-OLL-011, Q-OLL-10 (OL-3) |
| Restore withholding | every local format has a tombstone table and a journal kind (R-OCI-033) | the same for models | `ollama_tombstones`, `ollama.manifest.deleted` | R-OLL-020 (OL-7) |
| A Bastion | the handshake names a host's binding for the registry root's format alone (`bastionBoundRepository` of [wire_bastion.go](../../../internal/app/wire_bastion.go)) | — | none in L2 | H-3118 |
| Imports | a format imports no sibling's tree (`formatAllowed` of [imports.go](../../../internal/archtest/imports.go)); `internal/formats/oci/manifest` imports `oci/rows` | the manifest reader | the format's own reader on `internal/formats/untrusted` | Q-OLL-1, ADR-380 (OL-1) |

**Where the code and the sources differ from FULL.md and the research** (corrected in both in this change):

| FULL.md or llm-models.md said | Read on 2026-12-11 | Verdict |
|---|---|---|
| "on the OCI format's internals (its manifest parser, blob store, upload sessions and remote engine)" | the blob store, sessions, the remote engine and the token service are the platform's [V]; the manifest reader is the OCI format's and a format imports no sibling [V] | corrected: the platform's services, the format's own reader (ADR-380) |
| the Ollama view "on the Hugging Face format", which "needs a host-root binding" (L1's Q-HF-3) | hf.co is itself an Ollama registry that builds manifest, template and params; its GGUF is the LFS file [V-live] | corrected: an Ollama remote of the preset `huggingface-gguf` (Q-HF-59) |
| "a local class" | a team that uses Ollama needs one bound host for its own models and every upstream [I] | corrected: local, remote and virtual (Q-OLL-4) |
| difference 1: names of exactly `host/namespace/model:tag` on a host root | `ParseNameBare`, `isValidPart` [V-code]; names compare with `EqualFold` [V-code] | verified; refined: without case (Q-OLL-3) |
| difference 2: the token handshake signed with an ed25519 key, registered by a user | `server/auth.go`, `auth.Sign`: the realm's host must be the request's, the query sorted, `ts` and `nonce`, signed with the server process's `~/.ollama/id_ed25519` [V-code] | verified; refined: the key is the server's, not a person's |
| difference 3: a blob `GET` that must answer with a `Location` valid for the whole download, 16 ranges of one URL | `server/download.go`: `HEAD`, a discovery `GET` that follows same-origin redirects and needs a `Location` on its 200 or 3xx, then up to 16 parts **without `Authorization`**; a part's body is written whatever its status [V-code] | verified; refined: the `Location` must authorize the parts itself (R-EP-023) |
| difference 4: Ollama's own list type and layer media types, a list "which newer models use" | the list type and its children without size [V-code]; the six manifests read live, `gpt-oss`, `qwen3` and `deepseek-r1` among them, were plain manifests [V-live] | verified; "newer models use it" not verifiable, removed |
| difference 5: an upstream without a tags list | `/v2/`, `tags/list` and `_catalog` of registry.ollama.ai answer 404 [V-live] | verified |
| "a client in a private network needs `HTTPS_PROXY`" | the public-address rule applies to the blob's `Location`, the registry's own host included; an applicable `HTTPS_PROXY` exempts it since 2026-10-16 (#19065) [V-code] | refined: where Quader's host resolves to an address that is not public (H-3110) |

## Packages

| ID | Content | Requirements | Files | Tests: tier, data, seconds [I] | Builder-days [I] | Depends on |
|---|---|---|---|---|---|---|
| OL-P1 | The bound `/v2/` of a format that declares it, and the token service's scopes there | R-EP-022, R-OCI-043 | `internal/formats/catalog/` (`catalog.go`, `bound.go`), `internal/api/dispatch/` (`registry_target.go`, `registry.go`), `internal/api/registry/` (`token.go`, `grantor.go`, `enforce.go`, `catalog.go`), `internal/formats/formattest/testformat` (a fixture format that declares it), `docs/developer/formats.md` | unit (`internal/api/dispatch`, `internal/api/registry`, `internal/formats/catalog`): requests only, +2 s | 3 | — |
| OL-P2 | The Ollama key and the signed token request | R-AUTH-049, R-AUTH-050, R-OCI-043's credential | `internal/auth/ollamakey/` (new: parse, fingerprint, verify), `internal/auth/token/token.go` (`olk`), `internal/auth/stage.go`, `internal/api/registry/token.go`, a migration widening `api_token_type_check`, `internal/meta/postgres` (queries), `internal/config/endpoints.go` (`defaultTokenTypes`), `api/v1` (`/api/v1/ollama-keys`), `api/openapi.yaml` | unit (`internal/auth/ollamakey`): a fixed key and signature of bytes, +1 s; integration (`internal/meta/postgres`): one case, +3 s | 4 | — |
| OL-P3 | The grant of a registry token's request and a route's own grant life | R-EP-023 | `internal/formats/route.go`, `grants.go`, `formats.go` (the checks), `internal/auth/grant.go`, `internal/auth/downloadgrant/`, `internal/formathost` (`DownloadGrants`) | unit (`internal/formats`, `internal/auth`): +1 s | 2 | — |
| OL-1 | The format's frame: descriptor and facts (`BoundRegistry`, presets, `DefaultMaxArtifactBytes` 150 GiB, `DownloadUnitImage`, `NoSignatures`), names folded, routes, error shape, the manifest and list reader, the tables, the push of blobs (both paths) and of manifests and lists, registration, API enums, kit and fuzz | R-OLL-001 to R-OLL-005, R-OLL-008, R-OLL-009 | `internal/formats/ollama/` (`format.go`, `names.go`, `routes.go`, `errors.go`, `manifest.go`, `push.go`, `settings.schema.json`), `internal/formatdata/ollama/`, a migration (`ollama_manifests`, `ollama_references`), `internal/formats/all/`, `api/openapi.yaml`, `messages.de.xlf` | unit 8 s; kit 0.1 s; fuzz seeds of the reader in the unit run | 6 | — (its bound-host acceptance after OL-P1) |
| OL-2 | Serving on a bound host: the handshake, the blob's `Location` with its grant, the malware gate; the integration area of the local class | R-OLL-006, R-OLL-007, R-OLL-017, R-MAL-045; the integration criteria of R-OLL-001 to R-OLL-010 | `internal/formats/ollama/` (`blob.go`, `serve.go`), `test/integration/ollamalocal/` (a client of Ollama's request sequences, its signature as `auth.Sign` makes it) | integration 15 s; blobs of bytes to 8 KiB, declared sizes for the bounds | 4 | OL-1, OL-P1, OL-P2, OL-P3; L4's OM-P1 for R-OLL-010's case |
| OL-3 | The remote: upstreams, the two presets, the remote's key, manifests by tag with the type from the document, blobs through redirects, Hugging Face's view, catalogue lookup without search, probes, download unit, held, purger; the test upstream | R-OLL-011 to R-OLL-014, R-OLL-016 | `internal/formats/ollama/` (`remote.go`, `remotekey.go`, `catalogue.go`, `probe.go`, `held.go`), a migration (`ollama_remote_keys`), `internal/backup/fixup`, `test/ollamastub/` (on `test/stubkit`: registry.ollama.ai's and hf.co's shapes, a mode that challenges every request, the CONNECT proxy of OL-6), `test/integration/ollamaremote/` | unit 2 s; integration 12 s | 6 | OL-1; its integration area with OL-2's client; a fill above one part with L4's OM-P2 (no test of OL-3 needs it: its blobs are KiB) |
| OL-4 | The virtual class | R-OLL-015 | `internal/formats/ollama/virtual.go`, `test/integration/ollamavirtual/` | integration 8 s | 2 | OL-2, OL-3 |
| OL-5 | Screens, setup and guide, the user's Ollama keys | R-OLL-018, R-OLL-019, R-UI-284 | the per-format lists of `web/src` (checklist step 9), the creation forms with both presets, the version's `metadata.modelFacts` from the config and the page's sections, `/user-settings/ollama-keys`, the setup templates and guide, `guide-titles.ts`, `selection.ts`, the manual's shot | renders 16 tests (about 2.6 runner-minutes); web unit a few s; one shot pair of about 90 KB | 5 | OL-1 (API enums), OL-P2 (the keys' API), L4's OM-P3 (the block of a model's facts) |
| OL-6 | The e2e set, the client image and the leg | R-OLL-021 (e2e), Q-OLL-15, Q-OLL-16 | `test/e2e/ollama_test.go`, `test/e2e/ollamaclients/` (image: `bin/ollama` of the release, pinned by SHA-256), `deploy/dev/e2e.sh`, `.github/scripts/client-images.sh`, `e2e-legs.sh`, `internal/tools/ciworkflows/` (`e2elegs_test.go`, `lanes_test.go`), `release.yml` (`e2e-ollama`), `performance.yml` (`format-ollama`), [test-cost.md](../../developer/test-cost.md) §17's column | the set about 30 s, the leg about 10 minutes | 3 | OL-2, OL-3, OL-4 |
| OL-7 | Deletion and restore: tombstones, the journal kind, `quader admin ollama reinstate` | R-OLL-020 | `internal/formats/ollama/` (`delete.go`), a migration (`ollama_tombstones`), `internal/journal`, `cmd/quader` (the command) | integration 5 s (in `ollamalocal`) | 2 | OL-1 |
L2: 37 builder-days [I]. At most four builders (rules.md rule 10):

| Builder | Days 1 to 6 | Then |
|---|---|---|
| 1 | OL-1 | OL-2 (to day 10) |
| 2 | OL-P1, OL-P3 (to day 5) | OL-5 (day 6 to 11) |
| 3 | OL-P2 (to day 4) | OL-7 (day 7 to 8) |
| 4 | OL-3's test upstream, then OL-3 on OL-1's frame | OL-3 to day 12, OL-4 (to day 14), OL-6 (to day 17) |

The longest chain is OL-1 → OL-3 → OL-4 → OL-6, 17 builder-days. L4's packages lengthen it only if they have not landed when L2 needs
them: OM-P1 by day 6 (OL-2), OM-P3 by day 6 (OL-5); L4's own plan ends OM-P1 after 1 day, OM-P3 after 1.5 and OM-P2 after 5 [I]. OL-P1
to OL-P3 are format-free: they touch no format's code and run in no format's leg.

**Shared with L4** ([oci-models-plan.md](oci-models-plan.md), "Shared with L2"): OM-P1 (a session's bound), OM-P2 (a fill above one part
staged in the object store) and OM-P3 (the block of a model's facts) serve Ollama; L2 builds none of them and depends on them as the
packages' table says. OL-P1 to OL-P3 are Ollama's alone today, though nothing in them names it.

## The format checklist, step by step

[formats.md, "How to add a format"](../../developer/formats.md#how-to-add-a-format), each step for this format: **derived** when a test or
the registry gives it without a line of the format's own, **needed** when the format's package writes it.

| Step | For `ollama` | Derived or needed | Package |
|---|---|---|---|
| 1 | The spec page and its row in the spec README | needed, done in this change | — |
| 2 | `formats.Base`, `Descriptor` (facts with `BoundRegistry`, contract version, `Names`, `PropertyPrefix`, `DataPort`, `VersionFetch`: a model's manifest and blobs), `Routes`, `Match`, `Classify`, `PackageDocumentPath`, `Remote()`, `Virtual()`, `WriteError` in the registry's error shape | needed | OL-1 |
| 2 | `Signatures()`: `formats.NoSignatures` (no client checks one), kit check 18's cases, the rows of R-SIG-002 and R-SIG-063 | needed | OL-1 |
| 2 | Probes: `Descriptor.Probes` (a manifest by tag), `Probed` in their handlers, `ProbeContent`, the rows of `TestR_REPO_065_EveryFormatDeclaresItsProbes`, `TestR_REPO_065_WhatAProbeOfOllamaIs` and its virtual twin | needed | OL-3, OL-4 |
| 2 | Held (`held.go`) and kit check 24's `Held` case | needed | OL-3 |
| 2 | Upstream catalogue: `Lookup` of a name and tag, `NoSearch` (no upstream has a search API), `VersionCanon`, kit check 22's fixture from a few recorded answers of registry.ollama.ai and hf.co, the rows of `TestR_CUR_007` and `TestR_CUR_006`; no `ProbeHinter` | needed | OL-3 |
| 2 | `DownloadUnitImage`, its row in R-OPS-049 and in `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs` | needed | OL-3 |
| 2 | No `Route.ClientDigest` (Ollama checks the digest, but a signed link would leave the grant's host, Q-OLL-5); the row in `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` | needed | OL-1 |
| 2 | Settings: none beyond the classes' own; the schema, `formatMembers`, the OpenAPI's schemas, `go generate ./internal/formats/all` | needed | OL-1 |
| 2 | Runtimes: none, the row with its reason in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed` | needed (one row) | OL-1 |
| 2 | `NoVersionLine`; `NoDependencies`; the cleanup's protector for a list's children | needed | OL-1 |
| 2 | R-ARCH-003's tree line | needed, unheld | OL-1 |
| 3 | Side tables (`ollama_manifests`, `ollama_references`, `ollama_remote_keys`, `ollama_tombstones`), the data port, the purger `fixup.RegisterPurger`, the tables' backup export classes | needed | OL-1, OL-3, OL-7 |
| 4 | `all.go` | needed, held | OL-1 |
| 5 | `FormatName` and the classes' schemas in `api/openapi.yaml`, `make generate` | needed, held | OL-1 |
| 6 | Kit (`formattest.Run`), `FuzzMatch` and a fuzz target of the reader; the areas `ollamalocal`, `ollamaremote`, `ollamavirtual` (shards by the Makefile's rule); templates, guide, `guide-titles.ts`; `ollama` in `TestR_API_053_EveryFormatNamesItsClients` | needed | OL-1 to OL-5 |
| 7 | The e2e leg: set, client image, `FORMATS`, `format_paths`, `workflow_job_owner`, `pin_owner`, `e2eFormats`, both workflows, `nightlyMinutes`, `selection.ts` (`FORMATS`, `SCREEN_FORMATS`, `BUDGET` ≤ 12) | needed | OL-6 (`selection.ts` OL-5) |
| 8 | Bastion: the error shape of the registry in `catalog.Facts.Bastion`; a Bastion serves no bound `/v2/` of the format yet (H-3118) | the shape needed | OL-1 |
| 9 | The web's per-format lists (`FORMAT_CLIENTS`, `format-icon`, `formatAccent`, `EXAMPLES`, `capsOf`, `upstream-words`, `upstream-docs`, `content-shape`, `used-by`, `package-version-view`, `leads-with-documentation`, `CASE_FOLDED`, `BASTION_FORMATS`): the build fails until each names the format | needed | OL-5 |
| 10 | formats.md, repositories.md, the README's tables; R-REPO-066's list of well-known repositories (seventeen with the two presets); `make coverage`, `coverage -links`; the format's column in test-cost.md §17 with measured numbers | needed | each package; §17 by OL-6 |

## What it costs in CI

Against [test-cost.md §17](../../developer/test-cost.md#17-what-a-format-costs-per-tier-2026-12-09) (means of the five formats measured
then [V]); L2's numbers are estimates [I] that OL-6 replaces by measured ones.

| Tier | L2 [I] | Mean of §17 [V] | What every push gains [I] |
|---|---:|---:|---|
| Unit, package seconds | 10 (format) + 4 (OL-P1 to OL-P3) | 88 | about 3 s of the unit job's wall time (3,108 package seconds ran in 12.2 minutes, about 4.3 at once) |
| Kit | 0.1 | 0.5 | under 1 s |
| Integration, package seconds | 35 (`ollamalocal`, `ollamaremote`, `ollamavirtual`) + 3 (`internal/meta/postgres`, OL-P2) | 200 | about 38 s, over the shards the areas go into |
| e2e leg, minutes | about 10 | 18 | none: the leg runs only on a push that changes the format's own paths (`format_paths`), not on shared code (the owner, 2026-11-20) |
| Renders, tests / runner-minutes | 16 / 2.6 | 76 / 13 | at most 12 pairs on a push that does not change the format's screens |
| Manual screenshots, bytes | about 90,000 (one pair) | 111,186 | — |
| Nightly set, minutes | about 10, in the lane that ends first | 18 | — |

**With 25 formats.** The format adds these constants and nothing to another format's leg: no shared set, no matrix over formats, no leg
loads Ollama's image. A push of shared code runs the reference client's leg (npm) and no Ollama leg; the nightly runs every format's set,
25 at about §17's mean of 18 minutes is about 450 minutes spread over the lanes, to which Ollama's set adds about 10. The platform's tests
of OL-P1 to OL-P3 are format-free unit and integration cases and run once, whatever the number of formats; those of OM-P1 to OM-P3 are
L4's and counted there, and L2 adds no case of a large fill of its own (R-OLL-010).

**The leg** ([Q-OLL-15](../../spec/formats/ollama.md#q-oll-15--the-e2e-set-ollama-pull-ollama-cp-and-ollama-push-through-a-proxy-no-ollama-run)):
the Ollama server in a pod with `HTTPS_PROXY` to the CONNECT proxy of `test/ollamastub` (the cluster's Quader is at a private address,
H-3110); `ollama pull` of the stub's model through a remote, `ollama cp` and `ollama push` to a local repository with the pod's key
registered through the API, `ollama pull` of the pushed model through a virtual repository. The model is a GGUF of 128 bytes and three
text layers; no `ollama run`, whose load the digest check makes redundant. What only the real client shows, once each: the handshake, the
grant on the parts, the public-address rule.

**The client image** ([Q-OLL-16](../../spec/formats/ollama.md#q-oll-16--the-client-image-carries-the-releases-ollama-binary-alone)):
`bin/ollama` out of the release's `ollama-linux-amd64.tar.zst` (1,681,162,041 bytes [V], downloaded once per pinned version on a cache
miss), about 100 MB of image [I].

## Screens

By the owner's "simple by default" (2026-11-12, R-UI-067): "New Ollama repository" offers local, remote and virtual. The remote's form has
the two presets **Ollama** (chosen) and **Hugging Face GGUF**, the URL in the field and the connection test beside it; no account field
on the plain path (registry.ollama.ai's public models need none; the remote's own key, shown in its details, opens private ones).
Advanced settings: the artifact limit in a field for twelve digits with `161061273600` in it, the cache periods. Every form says that an
Ollama client reaches the repository only through a host an administrator binds, and names the `host_roots` value. The setup dialog
shows `ollama pull` with the bound host, and, for a private repository and a push, where the server's key lives and the user's
**Ollama keys** page. The version page shows a model's facts through L4's block (R-UI-287): parameters, quantisation, format and
architecture on the facts line, the capabilities, the context length and the minimum Ollama version in Details; its template, params and
licence as text; digests stand in its details (R-UI-283). Rendered before landing in both schemes, wide and narrow, with a model of a
GGUF, a template, params and a licence, and a list of two children (hard rule 11).

## Questions for the owner

None. Every choice L2 needed is one the rules answer; each stands as a decision of the development agent until the owner objects:
Q-OLL-1 to Q-OLL-16, Q-EP-108 to Q-EP-110, Q-OCI-284, Q-AUTH-681 to Q-AUTH-683, Q-UI-1981, Q-HF-59. A remote's fill of a model larger
than the spool is staged in the object store, as L4 decided for every format (Q-STOR-711, ADR-390) and builds in OM-P2.
