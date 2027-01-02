# The Helm format

The format `helm` ([formats/helm.md](../spec/formats/helm.md)) serves chart repositories. It is registered with the class `local`: a
repository takes ChartMuseum's upload API (`POST api/charts`, the push plugin's form or a raw body) and a deploy through `/files/`, stores
the archive at `charts/<name>/<name>-<version>.tgz` beside its provenance file `<archive>.prov` and serves both; a version is published
once, and its row stays as the tombstone of a deleted one. `index.yaml` is rendered from the rows at the request (HELM-3), and
`DELETE api/charts/<name>/<version>` removes a version with its `.prov`. A version's page reads its facts and the archive's README and
values, and the platform deprecates a version (HELM-7). A remote repository reads its upstream's `index.yaml` once per fill into rows
and serves Quader's index rendered from them (HELM-4, [below](#the-remote)). A virtual repository merges its members' rows into one
index and sends uploads to its deploy target (HELM-6, [below](#the-virtual)). The screens are [below](#the-screens) (HELM-8). Four leaves
read a chart's name, its version and its `Chart.yaml` and
write an index one way for the format, its data port and the remote's parse (HELM-1); they import nothing of the format host. The files
of an archive, the image list and the provenance file are read by `internal/formats/chartarchive`, the leaf the format `oci` shares
(Q-ARCH-1195, Q-ARCH-1210).

```mermaid
flowchart LR
  P["POST api/charts<br/>(form fields chart and prov, or raw body)<br/>PUT /files/…/charts/&lt;name&gt;/&lt;archive&gt;"] --> U["upload.go: spool,<br/>chartarchive.Read"]
  U --> L["chart.Load, CheckFileName,<br/>version.Parse; chartarchive.ParseProvenance<br/>and the archive's digest"]
  L --> D["publish: deploy, ownership,<br/>the version once, case, shadowing"]
  D --> C["Commit: the archive,<br/>the .prov its companion"]
  C --> H["hooks.go OnCommit: package lock,<br/>revision row, checks again,<br/>version, properties, helm_versions,<br/>runtimes, dependencies, event"]
  PV["POST api/prov<br/>PUT …/&lt;archive&gt;.prov"] --> UP["upload_prov.go: the version live<br/>with the digest, once"] --> HP["OnCommit: package lock,<br/>the version again, LinkItem"]
  X["DELETE api/charts/&lt;name&gt;/&lt;version&gt;"] --> R
  R["remove, trash, restore"] --> HR["hooks.go: the row's state,<br/>the version, the revision;<br/>Cascade of the .prov"]
  G["GET charts/&lt;name&gt;/&lt;archive&gt;[.prov]"] --> S["read decision, the stored item"]
  I["GET index.yaml"] --> IX["handlers_local.go: revision → key → 304<br/>or rendition, else IndexRows →<br/>PathsDecision, then per batch → index.Writer"]
  DP["PUT/DELETE …/deprecation"] --> DE["deprecation.go: deploy, lock,<br/>helm_versions.chart deprecated,<br/>revision, event"]
  CP["copy or move of a version<br/>(the archive and its .prov linked)"] --> CO["copy.go OnItemsCopied: package lock,<br/>revision row, the upload's checks,<br/>version, helm_versions row copied, event"]
```

The index of a caller who reads the whole repository is kept in the replica's rendition cache under the repository's revision, and its
ETag is a hash of that key, so a `304` costs one indexed query. Any other caller renders on every request, and its ETag takes the body's
digest too (Q-HELM-30). The rows come from one statement that returns the revision with them (`HelmIndexRows`), so a rendering is keyed
by the revision of its own rows.

The checks run twice: before the commit, outside any transaction, so a refusal costs no lock; and in `OnCommit` after the repository's
row of `helm_index_revisions` is locked by raising it, so two uploads of one version, or of two spellings of one name, cannot both pass.
Every hook takes the package row lock first and the revision row last. An act of several charts holds all their package rows before its
first hook (`LockPackages`, R-HELM-012).

## The remote

The remote engine owns the request path, freshness, collapsing, the negative cache and the circuit; the format adds what Helm needs
around one document, the upstream's `index.yaml` (R-HELM-013).

```mermaid
flowchart LR
  F["engine: GET &lt;url&gt;index.yaml<br/>(fresh 600 s)"] --> A["AcceptResponse: Content-Length<br/>above 128 MiB → 502"]
  A --> PF["PrepareFill (no transaction):<br/>workmem.Charge 20×bytes, index.Read,<br/>entry sums vs RemoteEntrySums"]
  PF --> MP["Mappings: charts/&lt;name&gt;/&lt;archive&gt;[.prov]<br/>→ the entry's URL, changed entries only"]
  PF --> OF["OnFill (fill transaction): sums again,<br/>PutRemoteEntries, DropRemoteEntries,<br/>RaiseRevision, metadata_changed"]
  G["GET charts/&lt;name&gt;/&lt;archive&gt;"] --> BA["BeforeArtifact: the entry's digest<br/>(404 when the index lists none)"]
  BA --> CF["OnCommit, origin fill (remote_fill.go):<br/>version, properties, helm_versions"]
  I["GET index.yaml"] --> RI["handlers_remote.go: HelmRemoteIndexRows<br/>(entries ∪ held versions), delivery rules,<br/>serveIndex as a local's"]
```

- **Changed entries only.** Each entry's row carries a SHA-256 over everything the row says (`entryRow`). A fill compares the sums with
  the stored ones outside the transaction to decide the URL map's rows, and again inside it to decide the rows it writes, so an index
  that changed nothing writes nothing and leaves the revision, and with it every replica's rendition, alone.
- **A held version stays.** `HelmRemoteIndexRows` lists the upstream's entries joined with the remote's own `helm_versions` (the stored
  archive's digest wins) and adds the held versions the upstream dropped (R-REPO-029).
- **The bound costs no buffer.** `AcceptResponse` refuses an announced length above `MaxDocumentBytes` before a byte is read;
  `PrepareFill` checks the stored length before it reads, then charges 4 times the index to the replica's guard, and `index.Read` 20
  times what it parses at once (Q-HELM-3810).
- **The purge of a restore** (`helm-remote` of [fixup/helm.go](../../internal/backup/fixup/helm.go)) empties each remote's stored files
  through the storage delete path, then its cache entries, its entry rows and its version rows, and raises the revision.
- **Pulled forward from HELM-5**, because the class remote does not register without them: the probe (a `HEAD` of a listed archive), the
  catalogue's `Lookup` and `VersionProbe`, and the delivery rules on the index (the kit's check 23 with `Listings`).
- **A row another fill changed** (Q-HELM-34): two fills of one remote can overlap, and the one whose document the engine keeps may not be
  the one that recorded an entry's URL map rows. `OnFill` writes a changed row whose addresses its own `PrepareFill` did not record with
  an empty sum, so the next fill finds it changed and records them.
- **The cache view** (`<key>~cache/index.yaml`) reads `HelmIndexRows`, the versions the remote stores, and no entry of the upstream's.

### Names, the shadowing check and the mirror (HELM-5)

Everything a remote knows by chart name is read from the rows of its stored index; nothing parses the index again.

```mermaid
flowchart LR
  SC["shadowing check (R-REPO-048)"] -->|"asked again while the fill runs, at most 10 s"| NS["names_server.go ServesName:<br/>HelmRemoteServesName"]
  NS -->|no index stored, online| Q["QueueIndexFill → job helm-remote-index<br/>(queue index, one per repository)"]
  NS -->|no index stored, NameQuery.Offline| NO["not served, no job"]
  Q --> FI["FillIndex: Document(index.yaml)<br/>through the background upstream"]
  FI --> R[("helm_remote_entries")]
  NS --> R
  MP["mirror pass"] --> MN["mirror.go MirrorNames: Document once per page,<br/>HelmRemoteChartNames or the include's literals"]
  MN --> R
  MP --> PL["MirrorPlan: the chart's rows, newest first"]
  PL --> R
  S["upstream search"] --> SI["catalogue.go searchIndex:<br/>HelmRemoteSearch over name, description, keywords"]
  SI --> R
```

- **Served, known, unknown.** A name is served when an entry row or a live version of the remote has it, known when the remote holds an
  index at all; neither queues the fill and answers unknown. The engine's bridge ([formathost/name_servers.go](../../internal/formathost/name_servers.go))
  asks again while the fill runs, at most 10 s, and only then answers `503 shadow_check_unavailable` (R-REPO-048). A run of the job whose
  remote holds its index by then does nothing: a later question may have queued it again while the first ran.
- **The search folds case in Quader** (R-HA-013): each word reaches `HelmRemoteSearch` as `textfold.Pattern` writes it, matched with `~`
  against the name, the description and the keywords; nothing of a word is an operator.
- **The hint and the search** are attached together with their sentences (Q-HELM-33): `ProbeHint` of
  [probe_hint.go](../../internal/formats/helm/probe_hint.go) answers `helm_index_expected` or `helm_index_unreadable`, and
  `CatalogueCaps` declares `Search` with the hint `discover.SearchHintHelmIndex` (`helmIndex`, ADR-453). A new code or hint is a member
  of [api/openapi.yaml](../../api/openapi.yaml) (a hint in the list of `ConnectionTestStage.reason`, a search hint in an enum) and needs its
  sentence in `connection-test-words.ts` or `upstream-words.ts` of `web/`; the server-texts spec asks for a hint's own sentence, the switch of
  `upstream-words.ts` names a search hint exhaustively.

## The virtual

Helm's index is one document for the whole repository, so the format merges it in its handler from the members' rows, as the local and
the remote render theirs, and declares `FirstMatch` to the platform (Q-HELM-35). `Merge` of the adapter is the same pick over member
documents, for the kit's check 5.

```mermaid
flowchart LR
  I["GET index.yaml"] --> PL["Resolver().Plan: members after<br/>claims, tier, position, fill right"]
  PL --> RF["a remote the caller may fill:<br/>Remote().Metadata (fresh 600 s)"]
  RF --> K{"reads every<br/>member whole?"}
  K -->|yes| RC["key: members' ids, revisions,<br/>settings, rules → rendition;<br/>a hit's claim lines checked again"]
  K -->|no| RN["render; ETag key + body digest"]
  RC & RN --> PK["per member: IndexRows or<br/>RemoteIndexRows, delivery rules, then<br/>KeepsPackage per name → pick → PathsAllowed"]
  F["GET charts/&lt;name&gt;/&lt;archive&gt;[.prov]"] --> W["first member that lists the version:<br/>local Items().Serve; remote Artifact<br/>or, without the fill right, Cached"]
  U["POST api/charts, api/prov"] --> DT["dispatcher → deploy target<br/>(route of the class local)"]
  X["DELETE api/charts/…"] --> N["handleDelete: 405"]
```

- **The claims after the rows.** `part` reads a member's rows first and asks for the claims of their charts then: the claims may be read
  from the database, and the rows' transaction holds a connection. A repository's own index has too many rows to keep: `renderIndex`
  prepares its decision first (`Host.PathsDecision`) and decides each batch in memory.
- **A remote's kept index and the claims** ([claimed.go](../../internal/formats/helm/claimed.go)): one archive path per chart is kept under
  the key with `@charts`. A hit decides these paths again; the refused ones enter the key and so the `ETag`, sealed by
  `ReadScope.Seal`, never by a hash of the format's own (Q-HELM-20981, Q-ARCH-88660). Without a key the index is kept for no one.
- **The claim lines.** A kept rendition starts with one line per decision of `searchguard.KeepsPackage` it made (`<member> <0|1> <name>`), then a NUL,
  then the body. A hit asks the resolver again for each line, in memory; a claim set or dropped by hand, which raises no member's
  revision, renders anew. The `ETag` holds the lines sealed, as above.
- **A failing member** is left out with its stored versions, the index carries `Cache-Status: quader; detail=partial`, and it is not kept.
- **A file** is served from the first member whose rows list the version, so it comes from the member whose entry the index took. When no
  member lists it, each remote the caller may fill reads its index once (the engine's freshness applies) and the walk runs again.

## The screens

The web reads a chart as a chart whichever format stores it (Q-UI-2030): `chartOf` of
[image-facts.ts](../../web/src/app/views/packages/image-facts.ts) takes a Helm version's top-level `metadata.chart` and an OCI chart's
configuration alike, and `CHART_FORMATS` of [package-version-view.ts](../../web/src/app/views/packages/package-version-view.ts) shows the
same blocks for both, with **Images** and **Provenance** for Helm.

| File | Responsibility |
|---|---|
| [helm-api.ts](../../web/src/app/api/helm-api.ts) | **Upload chart** (Q-HELM-36): reads `Chart.yaml` with `readTopEntry` of [tar-gz.ts](../../web/src/app/api/tar-gz.ts), puts the archive at its path through `/files/`, follows `canonicalPath` once, puts the `.prov` beside it; a `.prov` that fails is `provenanceFailure` of a published chart, and `publishProvenance` sends one alone (Q-HELM-31990) |
| [helm-upload-dialog.ts](../../web/src/app/features/repositories/content/helm-upload-dialog.ts) | The dialog of the repository's toolbar: an archive and its `.prov`, the outcome with a link to the version, or with the reason why the `.prov` is not stored and a field for another |
| [deprecation-dialog.ts](../../web/src/app/features/packages/deprecation-dialog.ts) | Helm's deprecation sets the flag alone, no message field (Q-UI-2060) |
| [clients.ts](../../web/src/app/features/setup/clients.ts), [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts) | The setup's tabs and captions, the guide's titles |
| [repository-create.html](../../web/src/app/features/repositories/repository-create.html) | The line to **New OCI repository** on Helm's form (Q-UI-2031) |
| [helm.ts](../../web/e2e/renders/helm.ts) | The renders' charts: two versions of a chart (one deprecated), a second chart, the signed fixture with its `.prov` |

## Files

| File | Responsibility |
|---|---|
| [format.go](../../internal/formats/helm/format.go) | The descriptor (R-HELM-001), the name rule of patterns, `Inspect` of a stored archive or `.prov` |
| [bastion.go](../../internal/formats/helm/bastion.go) | The Bastion's facts (R-HELM-023): the error shape |
| [routes.go](../../internal/formats/helm/routes.go) | The six routes of R-HELM-002, `ArchivePath`, `Classify` (`index.yaml` `NameFiltered`, Q-HELM-43), the archive's `GET` (R-HELM-008) |
| [handlers_local.go](../../internal/formats/helm/handlers_local.go) | `index.yaml` (R-HELM-006, R-HELM-007): key, ETag, `304`, rendition, the render in batches; `indexReader`, the caller's read scope: a reader of some charts gets them rendered for the request alone, no rendition, an ETag of the key and the body (Q-HELM-43, Q-HELM-44); the `.prov`'s `GET`; `DELETE api/charts/<name>/<version>` (R-HELM-012) |
| [upload.go](../../internal/formats/helm/upload.go) | `POST api/charts` (R-HELM-009), `RawDeploy` and `ScreenPublish` (R-HELM-011) with `canonicalPath` in the refusal of a wrong path (Q-HELM-36), decided before the body where the path names a chart (Q-HELM-80), the checks and the decision before the commit (R-HELM-010) |
| [setup.go](../../internal/formats/helm/setup.go) | The clients `helm` and `helm-push` and their snippets (R-HELM-020): the token on standard input (Q-HELM-24), the plugin's pinned release `PushPluginVersion` |
| [guide.go](../../internal/formats/helm/guide.go), [guide/](../../internal/formats/helm/guide/) | The guide's sections per class and client (R-UI-049); troubleshooting names Quader's error codes |
| [upload_prov.go](../../internal/formats/helm/upload_prov.go) | A provenance file: `POST api/prov`, the `PUT` of a `.prov` (decided on its path before the body, Q-HELM-80), the check against the archive, `commitProv` (R-HELM-023) |
| [signatures.go](../../internal/formats/helm/signatures.go) | The declaration, `Detect` of a `.prov` (subject the archive, content the cleartext), `Gate`, `AttestationSubjects` (R-SIG-002, R-SIG-044, R-SIG-063) |
| [chartarchive/provenance.go](../../internal/formats/chartarchive/provenance.go) | `ParseProvenance`, in the leaf the format `oci` shares: a provenance file as Helm reads it, the cleartext, the chart's name and version, the archive's digest under `files` |
| [hooks.go](../../internal/formats/helm/hooks.go) | `OnCommit`, `OnItemsRemoved` (with the `.prov`'s cascade), `OnItemsRestored`: the version, its row and the repository's revision in the transaction of the item; `LockPackages`, the package rows of an act of several charts first |
| [copy.go](../../internal/formats/helm/copy.go) | `OnItemsCopied` (R-HELM-012, Q-HELM-38): a copied version refused where the remote's fill could not read the archive as an upload does (`checkCopiedChart`, Q-HELM-901), then decided as an upload of its archive under the target's revision row, its `helm_versions` row copied by `HelmCopyVersion`, the `.prov` read through the port (`StoredProvenance`), held to the archive as an upload's (`checkCopiedProv`, Q-HELM-900) and linked; the same archive again takes a missing `.prov` (Q-HELM-39); `sayUnknownProvenance`: the note `helm_provenance_unknown` at a version out of a remote whose index no longer lists it, copied without a `.prov` (Q-HELM-15280) |
| [errors.go](../../internal/formats/helm/errors.go) | ChartMuseum's `{"error": …}` with the Basic challenge (Q-HELM-22) |
| [store.go](../../internal/formats/helm/store.go), [rows/rows.go](../../internal/formats/helm/rows/rows.go) | The data port and its row types |
| [view.go](../../internal/formats/helm/view.go) | The version order and sort key; `Find`; `Describe` in the OCI chart's shape (Q-HELM-31): `chart`, `images`, `digest`, and `chartFiles` and the README for a details read from the row (`ViewVersions` with files, Q-HELM-42), never from the archive; the deprecation of `Chart.yaml` or the platform |
| [deprecation.go](../../internal/formats/helm/deprecation.go) | `Deprecator` (R-HELM-012): one version, the flag alone, a `Chart.yaml`'s never cleared; the flag in `helm_versions.chart` with the revision in one transaction (Q-HELM-32) |
| [dependencies.go](../../internal/formats/helm/dependencies.go), [cleanup.go](../../internal/formats/helm/cleanup.go) | `DependencyRanges` by Helm's constraint check, `RangeUnknown` for what it does not read (`""`, `latest`); `VersionLiner`: three numbers, one line |
| [chartarchive/images.go](../../internal/formats/chartarchive/images.go) | `ImagesOf`, in the same leaf: the list of `artifacthub.io/images` within 64 entries of 512 bytes, the rest counted, a text that is no list `Invalid`; `Sanitize`, Helm's text rule, which `chart` applies too |
| [formatdata/helm/facts.go](../../internal/formatdata/helm/facts.go) | The extractors `Runtimes` (`kubeVersion`) and `Dependencies` (no row for `oci://`, `file://`), `PutVersionFacts` at the upload, the task `describe`'s sources, the view's reads and the deprecation's update ([queries/helm_view.sql](../../internal/meta/postgres/queries/helm_view.sql)) |
| [formatdata/helm/store.go](../../internal/formatdata/helm/store.go) | The port over `helm_versions` and `helm_index_revisions` ([00249_helm.sql](../../internal/meta/postgres/migrations/00249_helm.sql), [queries/helm.sql](../../internal/meta/postgres/queries/helm.sql)); `package.published` |
| [names/names.go](../../internal/formats/helm/names/names.go) | The name rule of `helm create` (R-HELM-003): `Check`; `Fold` and `Confused` for the case confusion a store refuses (Q-HELM-3) |
| [version/version.go](../../internal/formats/helm/version/version.go) | Versions through `github.com/Masterminds/semver/v3`, Helm's library (R-HELM-004): `Parse`, `Original`, `Canonical`, `Compare`, `SortKey`; `Order`, the index's order (precedence, then the newer upload); `ParseConstraint`, `Admits`; `Select`, the version `helm install --version` takes |
| [chartarchive.go](../../internal/formats/chartarchive/chartarchive.go) | The files at a chart archive's root (R-HELM-005, Q-ARCH-1195): `Read` with the members asked for; `Chart.yaml` and `requirements.yaml` refused above their bounds and the walk Helm's loader agrees with, README and `values.yaml` cut at 64 KiB; a file packed twice read once where its copies are equal (Q-HELM-46; the upload's sentence for copies that differ is `refusalWords` of [upload.go](../../internal/formats/helm/upload.go)); [docs.go](../../internal/formats/chartarchive/docs.go): `Docs`, the README and values both formats keep with a chart's row, and `ReadDocs` (Q-HELM-42, Q-OCI-348) |
| [chart/chart.go](../../internal/formats/helm/chart/chart.go) | The `Chart.yaml` model (R-HELM-005): `Load` with Helm's validation and the bounds, `*Error` naming the file and the field of the `400`, `ArchiveName`, `CheckFileName`; its JSON is the version's facts |
| [chart/decode.go](../../internal/formats/helm/chart/decode.go) | Helm's reading of YAML over the YAML module's node tree (Q-HELM-26): YAML 1.1 scalars, a number's text as Helm makes it, keys without regard to case, aliases and merge keys within 100,000 nodes |
| [index/index.go](../../internal/formats/helm/index/index.go) | The index model (`Header`, `Entry`, `Chart`), `ArchiveURL`, `Sort`, `Write` and the streaming `Writer` (R-HELM-006, Q-HELM-7) |
| [index/write.go](../../internal/formats/helm/index/write.go) | An entry's fixed shape in Helm's field order, the quoting every YAML reader takes |
| [remote.go](../../internal/formats/helm/remote.go) | The class remote's descriptor rows and its adapter (R-HELM-013): `AcceptResponse`, `ExpectsType`, `PrepareFill` with the URL map rows, `OnFill`, `BeforeArtifact`, `NamingDocument`; `droppedFile`: of a version the index does not list, the `.prov` alone passes, while the remote holds the archive (Q-HELM-15280) |
| [remote_fill.go](../../internal/formats/helm/remote_fill.go) | `InspectFill` (streamed): the spooled archive read as an upload's, a refusal of its content kept instead of answered; `commitFill`: an archive or `.prov` a fill stored becomes the chart's version, its properties and its `helm_versions` row, with the archive's facts, README and values, or the entry's facts and why the archive was not read (Q-HELM-901); `heldProvenance`: under `integrity.checksumPolicy: require` a `.prov`, which `BindsFill` names, is read and held to the digest of its archive (`archiveSum`: the stored archive's, else its index row's; Q-HELM-46060). `heldArchive`: the live version row of an archive under the path's spelling, which the gate and the hold both ask. `LeadsFill` names the archives alone, so a stored `.prov` makes no version count as cached. `joinStoredProvenance`: an archive's commit links the `.prov` stored before it to its version |
| [remote_store.go](../../internal/formats/helm/remote_store.go), [rows/remote.go](../../internal/formats/helm/rows/remote.go) | The port's methods of the entry rows and their row type |
| [handlers_remote.go](../../internal/formats/helm/handlers_remote.go) | Quader's index of a remote over `HelmRemoteIndexRows` with the delivery rules, a reader of some charts filling by `WithRepositoryFill` (Q-HELM-43); an archive or `.prov` through the engine, the probe |
| [catalogue.go](../../internal/formats/helm/catalogue.go) | The upstream catalogue (R-HELM-014): `Lookup` by name and `VersionProbe` over the entry rows; `Search` through `searchIndex`; `CatalogueCaps`; `Bind` takes the data port |
| [presets.go](../../internal/formats/helm/presets.go) | The one upstream preset, Prometheus Community (R-HELM-014, Q-HELM-17), a repository of the project `upstream` |
| [probe_hint.go](../../internal/formats/helm/probe_hint.go) | `ProbeHint`: the connection test's reading of an answer to `index.yaml`, the codes `HintIndexExpected` and `HintIndexUnreadable` |
| [names_server.go](../../internal/formats/helm/names_server.go) | `ServesName`, the shadowing check over the rows (R-HELM-015, Q-HELM-20); `FillIndex`, the job's work |
| [mirror.go](../../internal/formats/helm/mirror.go) | The mirror's `Lister` (R-HELM-016): `listing` and `names`, a chart's plan from its rows |
| [formatdata/helm/remote_names.go](../../internal/formatdata/helm/remote_names.go) | The port's names, search and served queries ([queries/helm_remote_names.sql](../../internal/meta/postgres/queries/helm_remote_names.sql)); the job `helm-remote-index`, wired in [wire_helm_remote.go](../../internal/app/wire_helm_remote.go) |
| [virtual.go](../../internal/formats/helm/virtual.go) | The class virtual's descriptor rows and adapter (R-HELM-017): `FirstMatch`, `Merge`, `pick`, the first member per canonical version |
| [handlers_virtual.go](../../internal/formats/helm/handlers_virtual.go) | The virtual's `index.yaml`: members (planned anywhere in each, `WithRepositoryFill`), refresh, key, rendition with its claim lines, parts, read filter, a narrow reader's key without the revision and no rendition (Q-HELM-43); its archives and `.prov` from the member that lists them |
| [index/read.go](../../internal/formats/helm/index/read.go) | `Read`: an upstream index as Helm reads it, bounded (128 MiB, 32 MiB parsed at once, 100,000 versions, a node budget), the entries Helm skips counted; `HoldCost` |
| [index/pieces.go](../../internal/formats/helm/index/pieces.go) | `cut`: the index cut at its charts, so that about 1 MiB is parsed at a time; the marker that proves a cut (Q-HELM-3810) |
| [chart/reader.go](../../internal/formats/helm/chart/reader.go) | The walk `Read` uses: maps, lists, text and an entry's fields in one pass, with the node budget's `ErrBudget` |
| [formatdata/helm/remote.go](../../internal/formatdata/helm/remote.go) | The port over `helm_remote_entries` ([00251_helm_remote.sql](../../internal/meta/postgres/migrations/00251_helm_remote.sql), [queries/helm_remote.sql](../../internal/meta/postgres/queries/helm_remote.sql)); `PurgeRemoteCaches` |
| [test/helmstub](../../test/helmstub/stub.go) | The counting test upstream: an index per directory, archives relative or on a second host, a huge index never held, an archive answered `429`; the e2e set's corpus ([corpus.go](../../test/helmstub/corpus.go)), its process ([cmd/helmstub](../../test/helmstub/cmd/helmstub/main.go)) with the control API ([control.go](../../test/helmstub/control.go)) |

## Tables

| Table | A row is | Written by |
|---|---|---|
| `helm_versions` | a chart version of a local repository, or one a remote stored, keyed by its canonical form: the name as written and folded, the version as written, the archive's SHA-256 and size, the facts of `Chart.yaml` (jsonb, with `deprecated` set or removed by the platform), the state `live`, `trashed` or `deleted` (the tombstone that keeps the digest) | `OnCommit`, `OnItemsRemoved`, `OnItemsRestored`; `Deprecate` |
| `package_runtimes`, `package_dependencies` | the version's `kubeVersion` as `kubernetes`, its dependencies by name and range (the platform's tables) | `OnCommit` through `PutVersionFacts`; the task `describe` |
| `helm_index_revisions` | a repository's revision of its index, raised by every commit, removal and restore (a registered revision column) | the same hooks |
| `helm_remote_entries` | an entry of a remote's upstream index, keyed by name and canonical version: the version as written, the digest and `created` (null when the entry has none), the chart's facts (jsonb), the SHA-256 of the row (`entry_sha256`) | `OnFill`; the purge |

All three cascade with their repository and are purged with a retired one (`upstream_repository_purge`, redefined by 00251).

## Tests

| Test | Tier, data | Seconds |
|---|---|---|
| `TestR_HELM_001_Conformance`, `FuzzR_ARCH_028_Match` | kit over the in-memory twin of the port ([mem_test.go](../../internal/formats/helm/mem_test.go)); archives of about 260 bytes built in the test, `.prov` files signed with an Ed25519 key made once; check 11 over five versions and six ranges | 0.09 |
| `TestR_HELM_006_*`, `TestR_HELM_009_*` to `TestR_HELM_012_*`, `TestR_HELM_023_R_HELM_008_AProvenanceFile` of `helm` | unit, the same archives and `.prov` files | under 0.01 each |
| `TestR_HELM_023_*` of `chartarchive` | unit, signed texts of a few lines, one key per case | under 0.01 |
| `TestR_HELM_012_AVersionIsDeprecated…`, `TestR_HELM_021_*` of `helm` | unit over the twin's facts ([facts_mem_test.go](../../internal/formats/helm/facts_mem_test.go)); archives of about 900 bytes | under 0.01 each |
| `TestR_HELM_022_*` of `chartarchive` and `formatdata/helm` | unit, annotation and `Chart.yaml` texts of a few lines | under 0.01 each |
| `TestR_HELM_021_AnUploadKeepsItsReadmeAndValuesAndTheViewReadsTheRow`, `TestR_HELM_021_ARemotesArchiveIsReadByItsFill` of `helm` | unit over the twin's facts, the fill's inspection before its commit; archives of 1 to 70 KiB | under 0.01 each |
| `TestR_HELM_003_*` | unit, strings | under 0.01 |
| `TestR_HELM_004_*` | unit, strings | under 0.01 |
| `TestR_HELM_005_*` | unit, `Chart.yaml` texts of a few lines; one of 128 KiB; an alias bomb of 300 bytes | 0.01 (0.09 with the race detector) |
| `TestR_HELM_005_*`, `TestR_OCI_042_*` of `chartarchive` | unit, archives of 110 to 340 bytes built in the test (the cases at a bound inflate to 64 to 128 KiB) | under 0.01 (0.1 package, 1.3 with the race detector) |
| `TestR_HELM_006_*` | unit, the golden [index.yaml](../../internal/formats/helm/index/testdata/index.yaml) of three charts (3 KiB), its strict decode into a copy of Helm's types, the writer's allocations | 0.01 |
| `TestR_HELM_009_TheChartRepositoryAPI`, `TestR_HELM_010_AVersionIsPublishedOnce` of [helmlocal](../../test/integration/helmlocal/) | integration, one installation each, about 25 requests with archives of about 250 bytes | 1.0 and 1.1 |
| `TestR_HELM_006_R_HELM_007_TheIndexOfALocalRepository` of helmlocal | integration, a second replica, about ten requests | 3.9 |
| `TestR_HELM_023_AProvenanceFileIsStoredServedAndVerified` of helmlocal | integration, a worker replica, the fixture of [testdata/](../../test/integration/helmlocal/testdata/): an archive of 211 bytes, its `.prov` of 556 bytes, the public key | 1.4 |
| `TestR_HELM_012_ACopy…`, `TestR_HELM_012_ACopiedProvenance…`, `TestR_HELM_012_AnArchiveAnUploadWouldRefuse…` of `helm` ([copy_test.go](../../internal/formats/helm/copy_test.go)); the kit's check 31 | unit over the twin, keyed by repository: two repositories on one port, signed archives of about 260 bytes | under 0.01 each |
| `TestR_HELM_012_ACopiedChartKeepsItsDigestItsProvenanceAndItsDeprecation` of helmlocal | integration, one installation, two local repositories, the signed fixture and one archive of about 250 bytes, about ten requests: the copy's SQL and the deprecation it carries | 2.7 |
| `TestR_HELM_022_AVersionsFactsReachThePlatform` of helmlocal | integration, one installation, two archives of 900 and 300 bytes, about ten requests: the store's SQL the twin stands in for | 3.2 |
| `TestR_HELM_013_*` of `helm/index` | unit, indexes of a few hundred bytes to 20 KB; 100,001 empty entries (about 500 KB); 13 seeds of a fuzz target | 0.08 |
| `TestR_HELM_013_*`, `TestR_REPO_065_WhatAProbeOfHelmIs` of `helm` | unit over the twin, indexes of about 1 KB and archives of a few hundred bytes; the body of 128 MiB and one byte is a counter, never a buffer | under 0.01 each |
| the kit's remote checks 4, 22, 23, 24 and 28 in `TestR_HELM_001_Conformance` ([remote_conformance_test.go](../../internal/formats/helm/remote_conformance_test.go)) | kit, the same index and archives | part of its 0.11 |
| `TestR_HELM_014_*`, `TestR_HELM_015_*`, `TestR_HELM_016_*`, `TestR_HELM_013_ARowAnotherFillChangedIsMappedAtTheNextFill` of `helm` ([remote_names_test.go](../../internal/formats/helm/remote_names_test.go)) | unit over the twin ([remote_names_mem_test.go](../../internal/formats/helm/remote_names_mem_test.go)); an index of about 900 bytes, answers of a few hundred bytes | under 0.01 each |
| `TestR_HELM_013_ARemoteServesAnUpstreamIndex` of [helmremote](../../test/integration/helmremote/) | integration, one installation, ten remotes over the stub (one with an account, one a mirror, one a member of a virtual beside a local), 22 versions of about 300 bytes on three host names | 3.4 to 3.5 warm with the first five remotes, 10.1 on a cold first run; HELM-5's five cases 0.6 to 1.3 of it; the two charts the index dropped (Q-HELM-15280) 2.0 on a loaded host |
| `TestR_HELM_013_TheProvenanceFileOfAHeldArchive…`, `TestR_HELM_012_ACopyOfAChartItsUpstreamDropped…` of `helm` ([withdrawn_test.go](../../internal/formats/helm/withdrawn_test.go)) | unit over the twin: the gate of a remote after a refresh left a held chart out, the note of its copy; an index of three entries, archives of a few hundred bytes | under 0.01 each |
| `TestR_HELM_017_*`, `TestR_HELM_018_*`, `TestR_REPO_065_WhatAProbeOfHelmIsThroughAVirtualRepository` of `helm`; the kit's check 5 ([virtual_test.go](../../internal/formats/helm/virtual_test.go)) | unit over fakes of the port and the resolver: three members, seven rows; the kit over the twin, two members | under 0.01 each; part of the kit's 0.11 |
| `TestR_HELM_020_*` of `helm` ([setup_test.go](../../internal/formats/helm/setup_test.go)); the kit's check 8 over the snippets and the guide | unit, the templates of three classes rendered with and without a token; the kit renders each template and guide section | under 0.01 each; check 8 about 0.1 of the kit |
| `TestR_HELM_017_AVirtualRepositoryMergesItsMembersAndTakesUploads` of [helmvirtual](../../test/integration/helmvirtual/) | integration, one installation, one replica, a local and a remote over the stub, two virtuals, eight archives of about 300 bytes (four on the stub), the first versions uploaded through the virtual, about 15 requests | 2.44 to 2.74, median 2.50 (the package 3.50 to 3.85) in 11 warm runs on a quiet host (2026-12-17, load 5 to 14 on 20 cores); 6.4 (the package 7.4) on a freshly started instance, whose first stack builds the migrated template ([Q-ARCH-581](../spec/architecture.md#q-arch-581--every-stack-of-the-in-process-harness-is-a-clone-of-a-migrated-template-with-identity-rows-of-its-own)) for about 3.6 s before the first case; 13.3 to 41.4 at machine loads of 34 to 92 |

`go test ./internal/formats/helm/index/ -run Golden -update` writes the golden index again. `go run
./test/integration/helmlocal/testdata/gen.go` makes the signed fixture again with a new key. The cases of Helm's YAML reading are what
Helm 4.3.1's own decode returned for the same texts; that run is not a test (it needs Helm's module).

<!-- HELM-9: the e2e set -->
### The e2e set `helm` (HELM-9)

`make e2e SET=helm` runs `helm` and its push plugin against one installation on kind ([the Helm tests](e2e.md#the-helm-tests)):

```mermaid
flowchart LR
  T["helm_test.go<br/>helm, helm cm-push, curl"] --> L["helm-local"]
  T --> V["helm-all<br/>(virtual)"] --> L
  V --> R["helm-remote"] --> S["helmstub,<br/>helmstub-cdn"]
  T --> F["helm-frozen<br/>(fills for deploy)"] --> S
```

| File | Responsibility |
|---|---|
| [test/e2e/helm_test.go](../../test/e2e/helm_test.go) | `TestR_HELM_019_R_HELM_024_HelmAndThePushPlugin`: the installation, a helm home per case, the signed chart made in the test, the four cases |
| [deploy/dev/helmstub.yaml](../../deploy/dev/helmstub.yaml) | The stub in the cluster: two Services on 443, one certificate, the control token's Secret |
| [Makefile](../../Makefile) `helm-push`, `helm-stub-image` | The plugin of `HELM_PUSH_VERSION` into `.bin/helm-push-<pin>/cm-push` with its Helm 4 manifest, checked against the release's checksums; the stub's image |

The plugin re-packages what it pushes and sends the field `chart` alone, so a signed chart goes up with `curl -F chart=@… -F prov=@…`,
and it does not read the CA file `helm repo add` stored, so every `helm cm-push` of the set passes `--ca-file`.
