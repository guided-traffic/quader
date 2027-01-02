# The Ollama format

The format `ollama` ([formats/ollama.md](../spec/formats/ollama.md)) keeps and serves Ollama models. Package OL-1 built its frame with the
class `local`, OL-3 the class `remote` of `registry.ollama.ai` and Hugging Face's Ollama view; both are reached by path at
`/api/ollama/<project>/<key>/v2/`, and OL-2 serves them at `/v2/` of a host bound to the repository (`BoundRegistry`, R-EP-022), which is
what an `ollama` client needs. The format imports no sibling: it stands on the platform's upload sessions, item store and package rows
(Q-OLL-1, ADR-380).

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/ollama/format.go) | The descriptor and its facts (folded paths, the registry's error shape, `NoSignatures`), the routes below `v2/` and `Match` |
| [names.go](../../internal/formats/ollama/names.go) | Ollama's grammar of a name, a tag and a digest; folding to lower case (R-OLL-002) |
| [paths.go](../../internal/formats/ollama/paths.go) | The layout `<name>/_manifests/`, `_tags/`, `_blobs/`; `Classify`; the package document `<name>/_tags`; `StoredPath` (a client's path below `v2/` to the layout's, Q-REPO-689) |
| [manifest.go](../../internal/formats/ollama/manifest.go), [inspect.go](../../internal/formats/ollama/inspect.go) | The strict reader of a model and of a model list on `internal/formats/untrusted` (R-OLL-004); `Inspect` for kit check 6 |
| [handlers_manifest.go](../../internal/formats/ollama/handlers_manifest.go), [handlers_blob.go](../../internal/formats/ollama/handlers_blob.go) | Reads of manifests and blobs; the `GET` of a tag whose manifest embeds a blob (`refuseEmbedded`, Q-OCI-47190); a blob's `GET` on the bound host names the URL its parts read, with a grant (`blobLocation`, R-OLL-007); the manifest push, which checks every reference before it commits (R-OLL-009) |
| [references.go](../../internal/formats/ollama/references.go) | What a push names, each digest once, and what reading it may cost: `readContents` reads a list's models once within the bounds of Q-OLL-82, `chargeParse` charges a parse by its values (`workmem.JSONCost`; every parse of a manifest is charged so, and its refusal, `untrusted.NoRoom`, is passed on as it is), `checkReferences` asks for every file in one statement |
| [push.go](../../internal/formats/ollama/push.go) | The blob push: a session, the bodyless `POST ?digest=` of the tensor path, a monolithic upload, a mount (R-OLL-008); `MountSource`, the one parser of a mount's `from`, which the registry root checks a token's `pull` with (Q-OCI-920) |
| [hooks.go](../../internal/formats/ollama/hooks.go), [hooks_remove.go](../../internal/formats/ollama/hooks_remove.go) | `OnCommit` writes the rows and the version; `OnItemsRemoved` cascades along the references (R-OLL-005, Q-OLL-19) and records `ollama.manifest.deleted` |
| [copy.go](../../internal/formats/ollama/copy.go), [internal/formatdata/ollama/copy.go](../../internal/formatdata/ollama/copy.go) | The copy of a tag (R-OLL-005, Q-OLL-61): `VersionClosure` walks the rows from the tag (`TagTargets`, a list's children as blobs, at most 4096 manifests and, over a list's models, `maxListBlobs` configs and layers; a remote's missing item `ollama_not_cached`, Q-OLL-62), `OnItemsCopied` copies the rows (`CopyManifests`) and gives a new tag its version; the descriptor states `CopyRenames` |
| [linker.go](../../internal/formats/ollama/linker.go) | `ItemLinker`: which files of a push the journal names, what a tag points at, and every file a model or a list names (Q-OLL-77) |
| [hooks_replay.go](../../internal/formats/ollama/hooks_replay.go) | The removal a backup's replay repeats: what still names a removed file, and the layers no served manifest names (Q-OLL-78) |
| [restore.go](../../internal/formats/ollama/restore.go) | `OnItemsRestored`: the revision, and the refusal of a model that would miss a file (Q-OLL-79) |
| [view.go](../../internal/formats/ollama/view.go), [view_model.go](../../internal/formats/ollama/view_model.go) | The package view: a tag is an unranked version, newest push first (Q-OLL-17), its size the model's (`ViewSizes`); a tag's page reads its manifest, config and text layers through `StoredFile` into `metadata` (R-OLL-018, Q-OLL-14; at most eight texts and 1 MiB of them, charged to the memory guard, Q-OLL-15530), names its content by the manifest's digest and is incomplete without one of those blobs, so the page takes them from another copy (Q-UI-2413); a withheld tag lies in the trash can and is listed nowhere. A remote's tag is a version of the view `ollama_remote_tags` ([00245](../../internal/meta/postgres/migrations/00245_ollama_remote_tags.sql), Q-OLL-59) under the negative ID of its cache entry, read by the same two port calls |
| [file_names.go](../../internal/formats/ollama/file_names.go) | The words for a manifest's file, the tags the caller is listed (`formats.FileNamer`, Q-UI-158560): one statement (`OllamaManifestTags`) for a page of manifests, 20 tags of each, and further rounds for a manifest with more tags and fewer than three names; at most 1,000 tags of a manifest and 4,000 in all |
| [setup.go](../../internal/formats/ollama/setup.go), [guide/](../../internal/formats/ollama/guide) | The client's snippets and guide; a bound host that resolves to an address that is not public adds the proxy's step, which [bound_host.go](../../internal/api/v1/bound_host.go) answers (R-OLL-019, Q-OLL-45) |
| [remote.go](../../internal/formats/ollama/remote.go), [remote_handlers.go](../../internal/formats/ollama/remote_handlers.go) | The remote adapter: the upstream request, the type of a fetched manifest (Q-OLL-12), the fill and its rows; the remote's reads of a tag, a digest and a blob (R-OLL-012, R-OLL-013) |
| [virtual.go](../../internal/formats/ollama/virtual.go) | The virtual class (R-OLL-015): the walk over the members, a digest's three tiers, `writeRequest` (the deploy target), `linkFromMembers`, the link step of a manifest's blobs from the members, for a list its children first and then their blobs |
| [remotekey.go](../../internal/formats/ollama/remotekey.go) | The challenge's reader and the signed token request, only for a realm on the upstream's own host (R-OLL-011, ADR-401) |
| [catalogue.go](../../internal/formats/ollama/catalogue.go), [facts.go](../../internal/formats/ollama/facts.go), [held.go](../../internal/formats/ollama/held.go), [probe.go](../../internal/formats/ollama/probe.go) | The upstream catalogue by name (Q-OLL-30); what it says of each tag, from a manifest, a list's children, the page's row or a tag of the same manifest, and the four reads that complete it (Q-OLL-73, Q-OLL-74); the tags a remote holds, the probes and the version canon (R-OLL-016) |
| [library.go](../../internal/formats/ollama/library.go), [cloud.go](../../internal/formats/ollama/cloud.go) | The rows of ollama.com's tags page of a model: `tagsOfPage` is its one reader, `listedTags` its one caller, which reads the page only for a person's lookup or a preview (`VersionsRequest.Lookup`) and keeps the rows per model through `listKeeper` for the planner of a bulk or a sync (Q-OLL-65, Q-OLL-75, Q-OLL-76); a cloud model by its config's `remote_host` (Q-OLL-66) |
| [rows/](../../internal/formats/ollama/rows/rows.go) | The values that cross the data port (leaf); [rows/remote.go](../../internal/formats/ollama/rows/remote.go) the key's wire form, fingerprint, the token request's signed text and its `Authorization` value; the port signs (Q-ARCH-1503) |
| [internal/formatdata/ollama](../../internal/formatdata/ollama/store.go) | The data port over `ollama_manifests` and `ollama_references` ([00240_ollama.sql](../../internal/meta/postgres/migrations/00240_ollama.sql)); [remote.go](../../internal/formatdata/ollama/remote.go) the remote's key in `ollama_remote_keys` ([00242_ollama_remote_keys.sql](../../internal/meta/postgres/migrations/00242_ollama_remote_keys.sql)), sealed, created at the remote's creation or its first use (Q-OLL-29), the held tags, the download's versions, the purge after a restore; the tags a lookup listed in `ollama_listed_tags` ([00326_examination_files.sql](../../internal/meta/postgres/migrations/00326_examination_files.sql)), one row per model, at most 1,000 per repository (`KeepListedTags`, `ListedTags`, `ForgetListedTags`, Q-OLL-76) |
| [internal/api/v1/ollama_remote_key.go](../../internal/api/v1/ollama_remote_key.go) | `GET …/ollama/remote-key`: the public half and its fingerprint |
| [web/…/ollama-model.ts](../../web/src/app/views/packages/ollama-model.ts), [ollama-remote-key.ts](../../web/src/app/features/repositories/ollama-remote-key.ts), [profile-ollama-keys.ts](../../web/src/app/features/profile/profile-ollama-keys.ts) | The tab **Model** of a tag's page, the remote's key on its tab **Details**, the user's Ollama keys (R-OLL-018, R-OLL-011, R-UI-284); the renders' seed and walks in [web/e2e/renders/ollama.ts](../../web/e2e/renders/ollama.ts) |

## A push

```mermaid
sequenceDiagram
    participant C as Ollama
    participant F as Format
    participant U as Upload sessions
    participant H as Hooks (one transaction)
    C->>F: HEAD blobs/<d>
    F-->>C: 404
    C->>F: POST blobs/uploads/ (?digest=, ?mount=&from=)
    F->>U: Start, or Link when held or mounted
    F-->>C: 202 Location, or 201
    C->>F: PATCH parts, PUT ?digest= without a body
    F->>U: Append, Finalize (digest checked)
    F-->>C: 201 Docker-Content-Digest
    C->>F: PUT manifests/<tag>
    F->>F: read the manifest, check every blob and child
    F->>H: commit the manifest item and the tag item
    H->>H: rows, references checked again, version, package.published
    F-->>C: 201
```

A list's children are pushed as blobs before the list; the list's commit writes a row for each child with the child's own references
(Q-OLL-8). The tag item holds the same bytes as the manifest item, so a pull by tag needs one read.

## A pull through a remote

```mermaid
sequenceDiagram
    participant C as Client
    participant Q as Remote
    participant U as Upstream
    participant S as Object store or CDN
    C->>Q: GET manifests/<tag>
    Q->>U: GET manifests/<tag> (Quader's User-Agent)
    U-->>Q: 200, or 401 and the signed token request first
    Q-->>C: the manifest with the type its document names
    C->>Q: GET blobs/<d>
    Q->>U: GET blobs/<d> (the token, if one was needed)
    U-->>Q: 307 to the object store, or the Hub's resolve and its CDN
    Q->>S: GET without any credential
    S-->>Q: the bytes, verified against <d> before the last one leaves
    Q-->>C: the blob
```

A remote's writes answer 405. The remote's key is opened by the data port for one signature and never reaches the format; the engine
sends the signature in place of a credential, to the upstream's origin alone, and keeps the token for its lifetime.

A tag the remote fetched is a version of the package screens once a client pulled it (the GET counts on the manifest's item under its
digest) or the probe's download stored the model: the view `ollama_remote_tags` lists the entry as `oci_remote_tags` lists an image's tag,
with the key of a tag the format does not rank (Q-OLL-59), and `package_version_listing` is the union of the three. The statements of
[package_view.sql](../../internal/meta/postgres/queries/package_view.sql) and `CatalogueStoredVersions` restate its rules per entry; a
remote's tag is read in the unranked part of the order alone. `OllamaStoredFile` reads the tag's path from the entry's document and the
other files from the remote's items, `OllamaVersionSizes` the manifest the entry holds.

## A pull on the bound host

```mermaid
sequenceDiagram
    participant C as Ollama
    participant S as Stage
    participant F as Format
    C->>S: GET /v2/<name>/manifests/<tag>
    S-->>C: 401 Bearer realm=<host>/v2/_token (private repository only)
    C->>S: GET /v2/_token?… signed with its key
    S-->>C: 200 registry token, narrowed from the Ollama key
    C->>F: HEAD, then GET /v2/<name>/blobs/<d> with Bearer
    F-->>C: 200 Location: <same URL>?qdr_exp&qdr_tid&qdr_sig (24 h)
    C->>S: GET <Location> with Range, no Authorization
    S->>F: authenticated by the grant (path checked)
    F-->>C: 206 the part
```

The grant names the Ollama key, so revoking the key ends every part's read. By path there is no `Location`: a tool there sends its
credential each time, and a Bastion keeps answers by path. Links of a bound-registry format on its bound host are the host's `/v2/`
(`protocolBase` in [host.go](../../internal/formathost/host.go)), so a push's session URLs stay where the registry token is accepted.

## Through a virtual repository

The format walks the members itself, as OCI does: a manifest by tag asks each member's own handler in order; a manifest by digest and a
blob ask the local members, then the remote members' caches, then the upstreams of those the caller may fill. `Quader-Resolved-From`
names the member that answered. A write resolves the deploy target (`writeRequest`) and keeps the addressed request for the session and
every link, so a session URL and a blob's `Location` stay on the virtual repository's host and its grant is decided there.

```mermaid
sequenceDiagram
    participant C as Ollama
    participant V as Virtual (bound host)
    participant L as Deploy target
    participant R as Remote member
    C->>V: HEAD /v2/<name>/blobs/<d>
    V->>R: cached? (after the local members)
    R-->>C: 200
    C->>V: PUT /v2/<name>/manifests/<tag>
    V->>L: link each blob the target lacks from the member that holds it
    V->>V: shadowing check of a first version (a tag the remote stores, else probes: the pushed tag, then latest)
    V->>L: commit the manifest and the tag
    V-->>C: 201
```

A remote member fills only where the endpoint has `cache_fill: true` (R-EP-019); the bound host in `ollamavirtual` sets it.

## Removal

`LockRemoval` locks the package before the items go. A removed tag removes its version and, when no other tag names it, the manifest
item; the manifest's removal drops its row unless a kept list names it as a child, and cascades to the blobs and children no other
manifest of the name names. A blob that a live manifest names is refused with 409 `DENIED` (`refuse`). A removal into the trash cascades as a
delete does and keeps every row; a manifest an earlier step of the same chain of cascades took counts as removed (`withRemoved`
of [hooks_remove.go](../../internal/formats/ollama/hooks_remove.go)).

| A manifest in the trash can | Code |
|---|---|
| counts for a cascade: a layer it names stays live | `holders` |
| refuses no deletion into the trash can, and every permanent one ([Q-OLL-81](../spec/formats/ollama.md#q-oll-81--a-model-in-the-trash-can-refuses-no-deletion-into-it-and-keeps-its-rows-to-the-last-purge)) | `refuse` |
| keeps its row until the last file that holds it is purged: its own item or a list's child, live or of any deletion | `onPurged` with `stillStored` (`ItemsEvent.Held`), `dropRow` with `manifestFiles` |

**What nobody names any more** goes with the task `ollama-sweep` ([sweep.go](../../internal/formatdata/ollama/sweep.go), Q-OLL-80): the
statements `OllamaSweepRepositories`, `OllamaUnnamedBlobs`, `OllamaUnrecordedManifests` and `OllamaBlobStillUnnamed` of
[ollama.sql](../../internal/meta/postgres/queries/ollama.sql) under the frame [layersweep](../../internal/formatdata/layersweep/layersweep.go),
wired by `startOllamaSweep` ([wire_formats.go](../../internal/app/wire_formats.go)). A row a stored manifest lost is written again by
`Format.RecordStored` ([hooks.go](../../internal/formats/ollama/hooks.go)), a list's child from its blob. The rest is [OCI's](oci.md), which runs on the same frame.

Every manifest that leaves its name writes `ollama.manifest.deleted` (`recordDeleted`), an audit event without a journal entry.

**After a restore** the item store replays the platform's journal ([items.md](items.md)) through these hooks, with `Replay` set
([Q-OLL-77](../spec/formats/ollama.md#q-oll-77--a-models-files-follow-the-platforms-journal-and-a-push-is-journaled-by-its-tag), [Q-OLL-78](../spec/formats/ollama.md#q-oll-78--a-replayed-removal-is-refused-by-nothing-and-a-withheld-model-takes-its-layers-with-it)):

| Entry | What the format does |
|---|---|
| a removal | `OnItemsRemoved` refuses nothing. `replayed` cascades to what still names a file, `withholdLayers` to the layers no served manifest names, and to no child of a list: the entry names those that went |
| a restore, a push by digest | `NamedBy` lists what the files name, from the references the trash keeps; the item store brings all of it back or nothing |
| a push by tag | `PointsAt` names the manifest and, as its `Twin`, the blob a list's child is; the item store stores the manifest from it when it holds no other (Q-ARCH-1539), then links the tag; `OnCommit` gives it a version, without a claim and without `package.published` |

A manifest is served at its own item, or as the blob a live list names (`served`, `liveChildren`). Both paths can hold the same model, so
a change here asks for both.

## Tests

| Test | Tier | Data |
|---|---|---|
| `TestR_OLL_002_*`, `TestR_OLL_004_*`, `FuzzR_OLL_004_Parse` | unit | the grammar's table; two recorded manifests of 860 B and about 600 B |
| `TestR_OLL_003_Conformance`, `FuzzR_ARCH_028_Match` | kit on the memory host | the fixture's examples |
| `TestR_OLL_005_*`, `TestR_OLL_008_*`, `TestR_OLL_009_*`, `TestR_OLL_020_*` | unit on the kit's memory host ([mem_test.go](../../internal/formats/ollama/mem_test.go)); what the trash can holds in [trash_test.go](../../internal/formats/ollama/trash_test.go) | blobs of a few bytes |
| `TestR_OLL_009_AListReadsAndRecordsEachModelItNamesOnce`, `TestR_OLL_009_APushChargesWhatItReadsToTheMemoryGuard`, `TestR_OLL_009_WhatAListNamesTogetherIsBounded`, `TestR_OLL_009_WhatCanBePushedCanBeCopied`, `TestR_OLL_004_TheSizesOfAModelNeverWrap` | unit on the kit's memory host ([list_push_test.go](../../internal/formats/ollama/list_push_test.go)), 0.03 s together | lists of 1,000 and 4,095 entries (170 and 700 KB), as the count is the point; models of a few bytes |
| `TestR_OLL_011_TheSignedTokenRequest`, `TestR_OLL_012_TheTypeOfAFetchedManifest`, `TestR_OLL_016_TheLookupOfAName`, `TestR_REPO_065_WhatAProbeOfOllamaIs` | unit, the remote's twin in [mem_remote_test.go](../../internal/formats/ollama/mem_remote_test.go) | recorded manifests of `test/ollamastub` |
| `TestR_OLL_016_ATagsPagesRowTellsItsFacts`, `TestR_OLL_016_ALookupSaysTheSizeAndTheFormatsOfEachTag`, `TestR_OLL_016_TheFormatOfAModel` | unit ([facts_test.go](../../internal/formats/ollama/facts_test.go)), under 0.01 s each | the tags pages of muse-glimmer-1.5, gpt-oss and x/z-image-turbo recorded on 2026-12-20, cut to 2 to 4 KB; models of some bytes made at run time |
| `TestR_OLL_016_ATagsPageListsTheModelsOwnTags`, `TestR_OLL_016_ALookupByNameReadsTheTagsOllamaComLists`, `TestR_OLL_016_ACloudModelIsReadFromItsConfig`, `TestR_OLL_018_ACloudModelsPageNamesWhereItRunsAndNoSize` | unit ([library_test.go](../../internal/formats/ollama/library_test.go), [view_model_test.go](../../internal/formats/ollama/view_model_test.go)) | ollama.com's tags pages of glm-5.4 and llama3.2 trimmed to 2 and 6 KB, glm-5.4:cloud's manifest and config, recorded on 2026-12-18 ([testdata](../../internal/formats/ollama/testdata)) |
| kit checks 4, 22, 23, 24, 28 | kit ([remote_conformance_test.go](../../internal/formats/ollama/remote_conformance_test.go)) | two tags of a few bytes |
| `TestR_OLL_011_TheAPIAnswersTheRemotesPublicKey` | unit (`internal/api/v1`) | a generated key |
| [test/integration/ollamaremote](../../test/integration/ollamaremote) | integration against the stack and `test/ollamastub` in process | GGUFs of 128 bytes, text layers of bytes |
| `TestR_OLL_007_ABlobsGetNamesTheURLItsPartsRead` | unit, a fake grant issuer, a local and a remote host | a blob of 31 B |
| `TestR_OLL_006_OllamaPushesAndPullsThroughTheBoundHost` | integration `ollamalocal`, one replica, the client of [test/ollamaclient](../../test/ollamaclient/client.go) | models of 3 KiB and 512 B; one blob of 5 MiB and 8 KiB for the session bound (R-OLL-010) |
| `TestR_OLL_018_AModelsPageReadsItsConfigAndTextLayers`, `TestR_OLL_018_ALongTextLayerIsShownInPartAndAListByItsChildren`, `TestR_OLL_018_ATagWithoutTheBlobsItsPageReadsIsIncomplete` | unit on the kit's memory host ([view_model_test.go](../../internal/formats/ollama/view_model_test.go)) | a config and text layers of bytes; one template of 256 KiB and 10 bytes for the bound |
| `TestR_OLL_018_AModelsPageReadsAtMostEightTexts`, `TestR_OLL_018_TheTextsOfAPageAreChargedToTheMemoryGuard` | unit on the kit's memory host ([view_model_test.go](../../internal/formats/ollama/view_model_test.go)) | 200 layers of one byte; five of 256 KiB and a few bytes for the bound of the bytes |
| the subtests R-OLL-018 of `TestR_OLL_006_*` ([view_test.go](../../test/integration/ollamalocal/view_test.go)) | integration `ollamalocal`, on the shared installation: the statements `OllamaStoredFile` and `OllamaVersionSizes` | the test's model of 3 KiB and a list of about 200 B; 0.4 s |
| `TestR_OLL_018_ARemotesFetchedTagHasTheModelPage` | unit on the kit's memory host ([view_model_test.go](../../internal/formats/ollama/view_model_test.go)), the twin told the listed tag | a model of bytes |
| `TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage` | integration `ollamaremote` ([versions_test.go](../../test/integration/ollamaremote/versions_test.go)): the view, the list's statements, `OllamaStoredFile` and `OllamaVersionSizes` of a remote's tag, also of one whose manifest claims the largest size (0.03 s, one row changed) | the stub's `library/smollm2:135m`, about 2 KiB; 2.8 s with the stack's start |
| `TestR_OLL_019_TheSetupOfABoundHost`, `TestR_OLL_019_WhetherABoundHostIsPrivate` | unit ([setup_test.go](../../internal/formats/ollama/setup_test.go), [bound_host_test.go](../../internal/api/v1/bound_host_test.go)) | a fake resolver and literal addresses, no lookup |
| web unit: "An Ollama tag's page", "Ollama keys", "An Ollama remote's key", `OllamaKeysOffer`, the setup's Ollama case | unit (`web/`, fakes of [fakes-ollama.ts](../../web/src/app/api/testing/fakes-ollama.ts)) | fixtures of bytes |
| renders `*ollama*` ([ollama.ts](../../web/e2e/renders/ollama.ts)) | the UI profile, 17 screens, 6 of them in a push's selection | a model of 8.8 KiB, its MLX child of about 6.5 KiB, an embedding model; three Ollama keys; a model of about 6 KiB a remote fetched from a local repository of the profile ([cached.ts](../../web/e2e/renders/cached.ts)) |
| `TestR_MAL_045_R_OLL_017_AnOllamaModelIsGatedByItsBlobs` | integration `ollamalocal`, the clamd stand-in and the model check in process | a GGUF of 2 KiB, the EICAR stand-in as template |
| `TestR_REPO_065_WhatAProbeOfOllamaIsThroughAVirtualRepository`, `TestR_REPO_048_TheShadowingProbeOfAnOllamaRemoteAsksForTheReferenceThePushNames`, `TestR_REPO_048_AModelWithoutLatestIsSeenByThePushedTag` | unit ([probe_test.go](../../internal/formats/ollama/probe_test.go), [virtual_test.go](../../internal/formats/ollama/virtual_test.go)); the pushes on the kit's memory host with a resolver that builds the probe through the remote adapter and records every URL it asks | recorded manifests of `test/ollamastub`; models of bytes |
| `TestR_OLL_016_ARunAndAPushSendNoRequestToOllamaCom` | unit ([listed_test.go](../../internal/formats/ollama/listed_test.go)), under 0.01 s: a planner's call before and after a lookup, a lookup that reads the page and one that finds no model, and a push through the shadowing probe, each counting the requests to ollama.com (Q-OLL-75) | the recorded tags page of 6 KB; manifests of `test/ollamastub` |
| the subtest R-OLL-016 of `TestR_OLL_018_ARemotesFetchedTagsAreVersionsWithTheModelPage` | integration `ollamaremote` ([versions_test.go](../../test/integration/ollamaremote/versions_test.go)): `ollama_listed_tags` keeps a model's tags, holds 1,000 models a repository, replaces and forgets a row (Q-OLL-76) | 1,001 rows of one tag each, written by one statement |
| `TestR_REPO_048_AStoredTagOfAnOllamaRemoteIsItsStoredDocument` | unit ([virtual_remotes_folder_test.go](../../internal/formathost/virtual_remotes_folder_test.go)): the virtual engine's seam reads a stored tag as the stored `<name>/_tags` (Q-OLL-63), and asks no upstream | paths only |
| `TestR_OLL_015_OllamaPushesAndPullsThroughAVirtualRepository` | integration `ollamavirtual`, one replica, `test/ollamastub` in process, the client of [test/ollamaclient](../../test/ollamaclient/client.go) | a model of 1 KiB, two of 256 B, the stub's model of 128 B |
| `TestR_OLL_020_APostRestoreServesEveryModelAsTheSourceDid` | integration `ollamalocal`, an installation of its own: `quader admin post-restore` on a copy of the database (`testenv.RestorePoint`), the client's view before and after | 16 model names, files of a few hundred bytes |
| `TestR_OLL_020_ALayerOnlyDeletedModelsSharedLeavesWithTheSweep` | integration `ollamalocal`, on the shared installation ([sweep_test.go](../../test/integration/ollamalocal/sweep_test.go)): the sweep's statements, its locks against a push in the middle of it, and a model without its row | models of four files of a few hundred bytes; 6.6 s |
| `TestR_OLL_021_OllamaClient`, `TestR_OLL_021_PullPushPull` | e2e, set `ollama` ([ollama_test.go](../../test/e2e/ollama_test.go)): the real `ollama serve` of the pinned release behind the test upstream's CONNECT proxy, a remote, a local and a virtual repository on bound hosts ([e2e.md](e2e.md#the-ollama-tests)) | the stub's `library/smollm2:135m`: a GGUF of 128 B, four text layers and a config |

The package runs in about 0.4 s, the area `ollamaremote` in about 9 to 16 s, the area `ollamalocal` in about 28 s (shard A; 19 s measured before the sweep, whose tests add 9 s); its tests
of the bound host share one installation ([shared_test.go](../../test/integration/ollamalocal/shared_test.go)), each with names of its own.
The e2e set takes about 5 s (the whole step with the stub and the pod 34 to 38 s), its leg `e2e (ollama)` about 9 minutes in CI.
