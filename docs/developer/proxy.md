# The pull-through proxy

The remote class of [R-REPO-024 to R-REPO-049](../spec/repositories-and-proxy.md). This page has one section per part: the upstream
clients, the cache invalidation of remote repositories and the engine that answers a request for a remote repository (the request
path, the flights, the circuit, the fill). Code: [internal/proxy](../../internal/proxy/).

## What a format adds to the engine

A format's `RemoteAdapter` also answers `ExpectsType` (media types the engine does not block, R-REPO-042) and `BeforeArtifact` (the format's marks and
the digests its metadata announces, run before every road to a remote artifact, including the cached tier of a remote member of a virtual repository; Q-NPM-33); both have defaults in the embeddable `formats.RemoteBase` (they were optional interfaces found by type assertion, Q-ARCH-254). `FillEvent.FetchedAt` is the
`fetched_at` the upsert writes, so a format that records facts decides with the comparison the upsert uses (Q-NPM-32); a fill whose format keeps the stored document renews the entry that is
there. `Request.CacheView` is set by the dispatcher from `<key>~cache`, and `Host.Authorize` refuses a name a global claim covers on a remote repository (Q-NPM-37).
`RemoteFetcher.Exchange` sends one request of a format through a remote's upstream client outside the cache, the advisory request of an npm audit
(`Engine.Exchange` in [exchange.go](../../internal/proxy/exchange.go)): the client's egress rules, trust store, redirect rules and credential policy apply, a
transport failure is classified as a fetch's and an egress or TLS refusal is a security event, but no fetch slot is taken and the circuit is neither read
nor moved, because the provider may be another host than the upstream (Q-NPM-62). An offline repository answers `proxy.ErrOffline` (`formats.ErrOffline`)
and sends nothing; the upstream log record has no `flight_role`. npm: [npm.md](npm.md).
`RemoteFetcher.IntegrityMismatch` records that a stored artifact is not what its format knows of it (a Go version's stored file its checksum
database contradicts, Q-GO-45): `Engine.IntegrityMismatch` in [artifact.go](../../internal/proxy/artifact.go) writes `proxy.integrity_mismatch`
with the path and the stored bytes' SHA-256 and counts the mismatch, the event `fillRefused` writes for a fill the format refused
(R-REPO-041, ADR-636). The format refuses the request itself; the call never fails. `RemoteFetcher.DownloadRefused` lists a client's
download the format refused itself after the upstream answered (the generic remote's two refusals of a name that moves, Q-GENERIC-41840):
`Engine.DownloadRefused` in [failure.go](../../internal/proxy/failure.go) writes it as `clientFailure` writes a failed fetch.

`FillEvent.Upstream` is the `remote.url` the document's request was built from. The repository's may be another by the time the fill commits; a
format that records facts of its upstream compares the two in the fill's transaction (Debian's release, Q-DEB-45090, ADR-937). For a format
with a `NameServer` the engine compares them itself (`AddressBound` below).

`FillEvent.Held`, `DropFiles` and `RecordReplaced` let the fill of a document take a file the upstream replaced (generic R-GENERIC-021, ADR-920):
`HeldArtifacts` in [held.go](../../internal/proxy/held.go) reads the entries' blobs and recorded validators by a plain read in the fill's
transaction, without their locks, since `DropFiles` takes them in the removal's order; the host writes the event with its audit recorder
(`recordReplaced` in [formathost/remote.go](../../internal/formathost/remote.go)). `RemoteFetcher.MayAsk` tells a format whether a request may
contact the upstream, without an audited denial. `RemoteFetcher.MetadataSince` is `Metadata` for a stored document the upstream must have been
asked for after a given time (apk's index after a change of its keys, ADR-925); the discovery of a mirror pass uses it with its start.

A format that reads a file itself calls `RemoteFetcher.FetchOwn` ([fetch_own.go](../../internal/formathost/fetch_own.go)); `Artifact` is for the
client's response alone, which `CheckClientWriters` of [clientwriter.go](../../internal/archtest/clientwriter.go) checks. An own fetch sets
neither `Request.Streamed` nor `Uncounted`, and a stored file passes `serve` of [ingest.go](../../internal/formathost/ingest.go) with every
check and no record (R-STOR-015). An own fetch with `keep` 0 gets no arriving file and returns from `serve` after `Admit`, before the open.

Capabilities only some formats have are optional interfaces of the adapter, read off it once by `formats.Register` into `formats.RemoteCaps`
(`formats.RemoteCapabilities(id)`), and adapted by `formathost` to `proxy.Adapter` (Q-ARCH-267, Q-ARCH-268):

| Interface | The format says | The engine does |
|---|---|---|
| `catalog.Facts.UpstreamEvidence` (through `proxy.SettingsChecked`) | the settings its documents are checked with (Hex's keys) | `holdRepository` in [metadata.go](../../internal/proxy/metadata.go) shares the lock of the repository's settings (`cluster.LockSettings`) and takes its row `FOR KEY SHARE` before the entry, so an update of those settings, which drops the documents, and a fill wait for each other in one order (Q-REPO-722) |
| `formats.NameServer` (through `proxy.AddressBound`) | names from its stored indexes, for the shadowing check | `holdRepository` takes the same lock and row in a fill, in the renewal after a `304` and before a `404` marks a stored document gone (`markGone`, `versionsDeleted`), and refuses an answer of another address than the row's `remote.url`: `503` with `Retry-After`, cause `errAddressLeft`, nothing stored, no stale copy ([Q-REPO-85600](../spec/repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now)). An answer to an earlier configuration version than the row's is refused the same way while an invalidation of all the repository stores is on record, cause `errSettingsLeft`; there the stored copy may answer as stale. `stillAsked` makes both comparisons before a `404` is remembered ([Q-REPO-192540](../spec/repositories-and-proxy.md#q-repo-192540--an-answer-to-the-settings-before-a-change-is-not-stored-for-the-shadowing-check)) |
| `formats.Discoverer` | `DiscoveryDocument()` names a metadata document (NuGet's service index); `ParseDiscovery` parses it | `fetcher.discover` resolves it with `Engine.Metadata` before the fetch takes its slot (also for a `HEAD` and a probe), `Adapter.Discover` returns the adapter bound to the parsed data, and every call of the fetch gets it as `RemoteContext.Discovery`; the request for the document itself has none |
| `formats.FillInspector` | `InspectsFill(p)` declares the hook for a path; `InspectFill` reads the spooled artifact | no stream for the leader's client unless the path streams (`FillStreamer` below); the hook runs after the digest check and before the commit, and again when the commit finds a stored document the hook read replaced (`commitInspected`, below); its result is `CommitSpec.Payload`, which `formathost` turns into `CommitEvent.Inspection`, and the digests the check held the body to are `CommitSpec.Verified`, the hook's `CommitEvent.Verified` (Q-ARCH-1381); its error is the answer of every request of the flight, 502, and nothing is stored |
| `formats.FillStreamer` | `StreamsFill(p)`: the hooked artifact may be large (a Debian package file, a Go module zip, a Maven main JAR, a `.vsix`) | the leader's client is streamed to as without a hook (`proxy.StreamedFill`, `inspectedHeld` in [artifact.go](../../internal/proxy/artifact.go)); the hook runs before the withheld tail goes out, and its refusal aborts that client's response as a digest mismatch does |
| `formats.DigestAddressed` | `AddressedByDigest(p)`: the path fixes the digest the body is verified against (Debian's by-hash paths, OCI's blobs and manifests by digest, a Hugging Face file of a commit) | `Request.DigestFixed` (`digestFixed` in [formathost/remote.go](../../internal/formathost/remote.go)); with a SHA-256 or stronger that binds, `tailAtVerification` in [artifact.go](../../internal/proxy/artifact.go) sends the leader's client the withheld tail once the body is verified, inspected and through `Request.BodyGate`, before the commit (R-REPO-078 rule 2) |
| `formats.DocumentNamedArtifacts` | `NamingDocument(p)`: the artifact's upstream address is only the URL map's row of the document named, its package's (PyPI's project page names hashed file paths, Q-REPO-552) or the repository's one (Helm's `index.yaml`, Q-REPO-570) | `Engine.documentFirst` in [engine.go](../../internal/proxy/engine.go), before a client's fetch, a `HEAD`, a lost item's refill and a pass's fill: with no row it fills that document (variant `""`, the package `Classify` gives it) through `Engine.metadata`, so its freshness, negative entry and flight apply and two files share one document fetch, then reads the map again; still none is 404 with no upstream request. `buildRequest` in [fetch.go](../../internal/proxy/fetch.go) refuses such a path without a row before the format derives a request; `fetcher.recordsRow` in [metadata.go](../../internal/proxy/metadata.go) takes its row from the naming document alone and keeps it where it equals the derived address |
| `formats.RefusalReader` | `ReadRefusal(p, status, header)` reads an upstream's 401 or 403 as missing or as the format's own refusal (`formats.UpstreamRefusal`); a zero value reads nothing | `fetcher.readRefusal` and `refused` in [classify.go](../../internal/proxy/classify.go), called by `respond` in [fetch.go](../../internal/proxy/fetch.go), by the `HEAD` in [artifact.go](../../internal/proxy/artifact.go) and by the probe: missing is the 404 with a negative entry, a refusal is the request's answer, not cached; neither moves the circuit (R-REPO-078 rule 3, ADR-357). Hugging Face implements it ([refusal.go](../../internal/formats/huggingface/refusal.go)); a query keeps the 502 |
| `formats.VersionLister`, with `StoredDeletion` and `RevisionDeletion` | `ListedVersions(p, variant, data)` names the versions a stored document lists (from its fill's `Prepared.Data`), `Partial` or `Every`; `DeletedVersions(p, variant)` the package and version a document's 404 or 410 took with it; `StoredDeletion.DeletedStoredVersions` answers in its place for a document the cache held (Q-REPO-661: Cargo's spellings); `RevisionDeletion.RevisionsDeleted` marks the single revisions it took in the format's rows, in the same transaction (Q-REPO-727: Conan's) | `formathost` implements `proxy.DocumentHook` (`DocumentStored` gets `StoredDocument.Data`) and `proxy.DeletionHook` (`DocumentDeleted`, called by `versionsDeleted` in [fetch.go](../../internal/proxy/fetch.go) after a document's 404 or 410, in its own transaction, with `stored` from the fetch's stored entry not yet gone; an error is logged and changes no answer); [upstream_gone.go](../../internal/packages/upstream_gone.go) marks and clears `version_upstream_gone`. No request of its own (R-REPO-079, ADR-684) |
| `formats.ViewRefresher` | `ViewPages(pkg, version)` names the stored pages (path, variant) a screen of the package renews, and with a version those of that version's screen; `RefreshPage(ctx, PageRefresh)` renews one through the given background upstream restricted to what the remote stores (`PageRefresh.StoredUpstream`; `formats.RefreshDocument`: the page's `Document` through it) | `Engine.PageState` in [metadata.go](../../internal/proxy/metadata.go) says whether the page is stored and current; `MirrorHost.RefreshView` in [formathost/view_refresh.go](../../internal/formathost/view_refresh.go), asked by the package API for each remote the reader may make fill, renews each page stored past its period once per replica and 30 s, at most 32 at a time, never for an offline remote nor for one that does not store its format's discovery document, each on a ticket of the memory guard of its own (`formathost.Options.Detach`) (R-REPO-027, Q-REPO-625, Q-REPO-626, Q-REPO-627, ADR-691) |
| `formats.SharedContent` | `SharedSource(ctx, data, repo, p)` names another path of the repository whose content `p` is entitled to (OCI: a blob another image name holds, Q-OCI-280) | `fetcher.linkShared` in [shared.go](../../internal/proxy/shared.go), the fetch's first act: when the item there is usable and carries the strong digest the request expects, `items.CommitLinked` links it to `p` with the entry, the populate and `artifact.cached` events (`entryWriter`), and the flight ends `stored`, `linked`; nothing is sent and no slot or budget is taken. Anything else leaves the request to fetch. A client's miss on a remote that is offline by its own mode or whose circuit is open is linked the same way by `Engine.linkOrRefuse` (after the negative entry, the populate check and the vulnerability gate), and refused as before when nothing is linked or under the global offline switch |
| `formats.StagedFillInspector` | `InspectsStagedFill(p)`: the hook of a `FillInspector` reads the artifact's size and digests alone (storage.md R-STOR-118, ADR-392) | `proxy.StagedFill`, `hookTakesStaged` and `fetcher.stages` in [staged.go](../../internal/proxy/staged.go): a fill above one part is staged in the object store as an upload session is and the hook gets a `Spooled` that cannot be opened; every other hooked artifact is spooled whole |
| `formats.UnlistedFillInspector` | `InspectsUnlistedFill(p)`: the hook of a `FillInspector` refuses nothing and only learns what the metadata do not say yet (an RPM package's name and version, ADR-924) | `proxy.UnlistedFill` and `inspects` in [types.go](../../internal/proxy/types.go): the hook runs only where the request carries no announced digest (`Request.Expected`) and the remote stores the artifact; every other fetch of it is one without a hook, so a listed package above one part is staged and a pass-through one is not spooled for it |
| `formats.Authenticator`, with `StoodChallengeReader` and `TokenSigner` | the token handshake of a 401 challenge (R-REPO-033): `TokenRequest` and `ReadToken`; `StoodChallengeReader` reads a 401 that stood after it as missing (Q-OCI-127); `TokenSigner` signs the token request itself (ADR-401) | `proxy.Authenticator`, `StoodReader` and `TokenSigner` in [authenticator.go](../../internal/proxy/authenticator.go): the engine sends the token request through the repository's client, keeps the token per replica (`CacheUpstreamTokens`) and remembers the last challenge to send the token before the next 401; a stood 401 the format reads as missing is a 404 with a negative entry |
| `formats.CredentialExchanger` | `ExchangeRequest` and `ReadExchange`: the stored credential is a refresh token that a single-sign-on realm exchanges for a short-lived one (R-ANS-019) | `proxy.CredentialExchanger` in [credential_exchange.go](../../internal/proxy/credential_exchange.go): before the first request the realm is called through the repository's client, the token is cached under the credential's digest and sent in its place, and a 401 of the upstream exchanges once more |
| `formats.Revalidator` | `RevalidationRequest` and `Unchanged`: an expired stored document is revalidated by a request of the format's own kind (OCI's `HEAD`, R-OCI-022) | `fetcher.revalidate` in [revalidate.go](../../internal/proxy/revalidate.go), for a metadata fetch with an undamaged stored copy: a 2xx that `Unchanged` accepts renews the freshness without a body; the engine reads every other status itself; without the interface the conditional `GET` |
| `formats.AppendOnlyDocuments` | `AppendsOnly(p, variant)`: the upstream only appends to the document between rewrites of its own (RubyGems' `versions`) | `fetcher.appendTail` in [append.go](../../internal/proxy/append.go), in `inSlot` before the revalidation, for an expired, undamaged stored copy: `Range: bytes=<size-1>-` with the stored validators; `tailDecision` reads the answer, `appendTo` joins the stored bytes and the tail at the overlapping byte, the spool's SHA-256 is held to `Repr-Digest` or `Digest`, and `fillDocument` in [metadata.go](../../internal/proxy/metadata.go) stores the result as any fill; a `416`, another range, no digest, another first byte or digest make the next `GET` unconditional and whole (the flow in R-REPO-027, ADR-741). Tested by `proxytest.Adapter.AppendOnly` |
| `formats.RedirectNamer` | `NamesByRedirect(p, variant)`: the document is the name a redirect within the upstream's origin gives the path (Q-ARCH-1176, the generic remote's name that moves, and its question whether a stored file changed) | `fetcher.namesByRedirect` and `fetcher.pastOrigin` in [fetch.go](../../internal/proxy/fetch.go): the request follows redirects within the origin alone; the redirect to another origin is followed once more without a credential (`outbound.FollowPastOrigin`, Q-GENERIC-51), and its 2xx, else the redirect, is the answer `AcceptResponse` turns into the document. `fetcher.ask` in [question.go](../../internal/proxy/question.go) repeats the question as a `GET` where the upstream takes no `HEAD` |
| `formats.ShadowProber` | `ShadowProbe(rc, doc)` names the document the shadowing probe asks in place of a package document whose status says nothing, with the most bytes of its body it reads; `ReadShadowProbe` decides served, not served or undetermined (a NuGet v2 feed's first page, ADR-731) | `Engine.Probe` in [probe.go](../../internal/proxy/probe.go) over `proxy.ShadowProbeReader` ([formathost/shadow_probe.go](../../internal/formathost/shadow_probe.go)): the probe asks that document, reads at most the bound plus one byte and takes the format's verdict; an address it cannot build, a body it cannot read and every other verdict are `Undetermined` |

The engine ([engine.go](../../internal/proxy/engine.go) and the fetch around it) consults no other interface of `RemoteCaps`. These are
read by the format host, the composition root, the API or the upstream client's probe (architecture.md R-ARCH-008):

| Interface | Read by |
|---|---|
| `formats.LeadFillInspector` | the merger of a virtual repository's metadata (`lead: caps.FillLead` in [formathost/virtual.go](../../internal/formathost/virtual.go)): a remote member's version counts as cached only by a cached lead file (R-AUTHZ-008) |
| `formats.FillBinder` | the request of an artifact (`formatChecked` in [formathost/remote.go](../../internal/formathost/remote.go)): a hooked artifact the format holds to a digest announced for another file goes out with `Request.FormatChecked`, so `admitsDigests` in [integrity.go](../../internal/proxy/integrity.go) leaves `require` to the hook (Helm's provenance file, Q-HELM-46060); a staged or unlisted artifact is never bound |
| `formats.MirrorLister` | the mirror ([formathost/mirror_host.go](../../internal/formathost/mirror_host.go), [internal/mirror](../../internal/mirror/)) |
| `formats.FactsGate` | the delivery check of a cached artifact from the rows the item lookup read (`remote.gateWith` in [formathost/remote.go](../../internal/formathost/remote.go)); generic, which has no such rows, compares a stored file that is due with the upstream's there and sets `Refreshed`, so that the host reads the item again (`revisit` in [revisit.go](../../internal/formats/generic/revisit.go)); Composer names the version of an archive under a hash that is not stored (`BeforeArtifactWith` in [remote.go](../../internal/formats/composer/remote.go)) |
| `formats.NameServer` | the shadowing check of a virtual repository from the rows of a remote's indexes ([formathost/name_servers.go](../../internal/formathost/name_servers.go)), asked with `NameQuery.Offline` (Q-ARCH-1470) and, for the scope a virtual repository had before a change, with `NameQuery.StoredOnly` (`rowsAlone`, Q-REPO-205360): an offline remote serves only what it stores, and a stored index never parsed stays unknown; a "not served" names the stored documents it goes by (`NameAnswer.Rests`), whose state `Remotes.IndexStates` reads (`Engine.DocumentStates`: stored, current, covered by an invalidation, its age): `rowsQuestion` of [formathost/name_renewals.go](../../internal/formathost/name_renewals.go) has those that are due renewed first, by one conditional request of `nameIndexes.renew`, and decides by the names parsed before (`NameAnswer.Former`) while a renewed document's lists wait for their parse ([Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)); `RemoteSettings` and `Upstream` carry the remote's format settings and its `remote.url`, from which apk reads the directories the remote names (ADR-946); [virtual.go](../../internal/formathost/virtual.go) and [mirror_host.go](../../internal/formathost/mirror_host.go) read whether a format has a package document from it |
| `formats.NameIndexer` | the index sets a publish has to have read, each with its stored index or none (apk, Conda); those without one are asked for, those whose stored index is due are renewed (`nameIndexes.need`): `besidePackages` of [formathost/name_servers.go](../../internal/formathost/name_servers.go) reads them and the rows, at most twice, or three times where only the second reading names a set to ask for (a stored index found lost), and the sets once more after the rows before it answers "not served"; a configuration change asks them once per pair, for the first file of each held name (`Held`, Q-REPO-8360); `nameIndexes.ask` of [formathost/name_indexes.go](../../internal/formathost/name_indexes.go) asks `Remotes.Cached` whether the remote delivers the name, then for each set, four at a time, probes its indexes in turn without a package and fetches the first that is there as `system:mirror`. Questions for one set at the same time share a flight; each file the upstream lacks is noted at once in the cache `name_index_absent` for `notFoundTtlSeconds` (ADR-945); a set of which the upstream refused a file is decided by `refusedSets` once all sets of the asking ended, by a later read or one `control` probe and then `refusedAgain`, one more request for the file refused last (Q-REPO-153590), and is held with its refusal until then; a set that was not settled is held in the cache `name_index_doubt` for the answer's `Retry-After`, with its reason (Q-REPO-8240) |
| `formats.NameRenewer` | the renewal of the documents that name the lists of a `NameServer` (Debian, RPM): `rowsQuestion.queue` calls it once for a pair of a configuration change and waits for the documents and their parse; at a publish at most once a minute per replica, remote and scope, and goes by the rows there are ([ADR-953](../decisions.md#adr-953--a-name-server-names-the-documents-its-answer-rests-on)) |
| `formats.DocumentSpeller` | the further paths of a remote's package document in the shadowing check (`ShadowSpellings` in [formathost/virtual.go](../../internal/formathost/virtual.go), `serves` in [virtual/shadow.go](../../internal/virtual/shadow.go)): each read and probed, the first served decides (Q-REPO-660) |
| `formats.FolderDocument` | the stored state of a remote's package document in the shadowing check (`vremotes.EntryState` in [formathost/virtual_remotes.go](../../internal/formathost/virtual_remotes.go)): an entry below a folder document, read by `Engine.StoredBelow`, counts as the document (ADR-581) |
| `formats.SignatureFetcher` | the background fetch of a remote's signatures ([app/wire_signature_fetch.go](../../internal/app/wire_signature_fetch.go), signatures.md R-SIG-026) |
| `formats.SignatureTargeter` | the target of the fetch a signature gate asks for (generic; [app/wire_signature_gate.go](../../internal/app/wire_signature_gate.go), R-SIG-067) |
| `formats.Catalogue` | the upstream catalogue ([app/wire_upstream_catalogue.go](../../internal/app/wire_upstream_catalogue.go)) and the download queue ([formathost/background_download.go](../../internal/formathost/background_download.go)); the engine only lends it the unstored read of a document (`Peruse` in [catalogue_upstream.go](../../internal/proxy/catalogue_upstream.go)) |
| `formats.VersionProber` | the run of a version's download ([formathost/background_download.go](../../internal/formathost/background_download.go), remote-curation.md R-CUR-011) |
| `formats.IndexReader` | the download queue's read of a level's index ([formathost/background_download.go](../../internal/formathost/background_download.go)) and [api/v1/remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go) |
| `formats.ProbeHinter` | the upstream test (`Entry.Hint` of [formats.go](../../internal/formats/formats.go), read by the upstream client's probe in [proxy/upstream/probe.go](../../internal/proxy/upstream/probe.go), R-REPO-024) |
| `formats.ProbeCandidates` | the files the upstream test asks in order until one answers, in place of the format's probe path and its fallback (`Entry.ProbePaths`, asked by `http` of [proxy/upstream/probe.go](../../internal/proxy/upstream/probe.go)); what was asked reaches the format's own stages as `ProbeRun.Tried` |
| `formats.ProbeStager` | the upstream test's own stages of a format after Format and Signature (`Entry.Stages`, `Entry.Stage`, run by `own`, `fetch` and `ask` of [proxy/upstream/probe_own.go](../../internal/proxy/upstream/probe_own.go), architecture.md Q-ARCH-1462) |

The URL map (`remote_url_map`) addresses a metadata path as it does an artifact (the non-inlined page of a listing), under the same foreign-host rule.
`Engine.upstreamURL` reads a row of the repository's `remote.url` alone (`remote_url`, Q-REPO-206370).
`Request.MaxBytes` (a format's `MaxDocumentBytes`, required of every remote format) bounds a metadata document only; the smallest of it, the
repository's and the installation's limit applies (`sizeLimit` in [limit.go](../../internal/proxy/limit.go), Q-REPO-742).
`RemoteFetcher.Query` passes a `Volatile` request (a package search) through and keeps its answer for the period the format asks
(`Engine.Query` in [query.go](../../internal/proxy/query.go), R-ARCH-013 step 6, Q-ARCH-270). The format's `RemoteAdapter.UpstreamQuery` builds the upstream
request and `AcceptResponse` checks the response; the engine owns everything else. Unlike `Exchange` it takes a fetch slot of the repository's query
share (`acquireQuery`, a quarter of the share), is refused while the repository's circuit or the queries' own circuit is open (503
`upstream_assumed_offline`, or `upstream_pause` after a 429), and counts a 2xx and a transport or 5xx failure toward the queries' circuit only ([querycircuit.go](../../internal/proxy/querycircuit.go),
Q-REPO-498); the URL
must be on the upstream's host or an `extraHosts` entry (`Allowed`), and an egress or TLS refusal is the same security event. A 404 or 410 is `errs.NotFound`
and writes no negative entry. Without a current copy, a repository that may not contact its upstream (offline, `proxy.global_offline`, the cache view,
`only-if-cached`) and a caller whose populate check refuses (R-AUTHZ-008, R-EP-019: counted in `quader_endpoint_cache_fill_refused_total`) get
`formats.ErrOffline` and no request leaves. A current copy is served to every caller; `QueryResult.Body` is shared with the cache and must not be changed.
For a format with a `Discoverer`, the host's `Build` ([internal/formathost/query.go](../../internal/formathost/query.go) `discovery`) resolves the discovery
document with `Engine.Metadata`, the request's mode and a populate check whose refusal is not audited, and hands the parsed form to `UpstreamQuery` as
`RemoteContext.Discovery`; a refusal is the query's `ErrOffline` (Q-ARCH-282). NuGet's forwarded search is the first user (R-NUGET-016).

## The upstream clients

Package [internal/proxy/upstream](../../internal/proxy/upstream/): the HTTP client of each remote repository, the credentials it
sends, the cache that keeps it, and the upstream test. It sits in the domain layer: it imports `internal/outbound` (the factory,
the only place that builds an HTTP client, R-ARCH-002), `internal/repository` (the settings) and `internal/secrets`.

### Files

| File | Responsibility |
|---|---|
| [clients.go](../../internal/proxy/upstream/clients.go) | `Clients`, `New`, `For` (cached per repository and `config_version`, built only for the stored version), `Ephemeral` (uncached, for the unsaved test), the build of an outbound client from the settings, `buildConfigured` (an account of `repositories.upstream_accounts` for a repository of the project `upstream`, `Options.Accounts`, R-REPO-077: the declaration's `authMode` in the client's settings, the username and the password from their files), `contact` (which of a remote's requests name the installation's contact address, `Options.Contact`, sent through `outbound.WithContact`, R-REPO-11280), the registered cache `proxy_upstream_clients` |
| [client.go](../../internal/proxy/upstream/client.go) | `Client` (`HTTP`, `Settings`, `Origin`, `Allowed`, `Close`), the `guard` transport that fails a request whose credential cannot be resolved |
| [secret.go](../../internal/proxy/upstream/secret.go) | the credential: `secretValue` (fixed, or a value read again after `RefreshInterval`: a reference, or a declared account's file, `newFileSecret`), `resolver` (the file `<domain>/<name>` under `config_as_code.secrets_dir`), `credential.binding` (the hop policy's `Bound`: a reference goes only to its domain), the `Authorization` header (a username from a file where the account is declared), `secretUnavailable` |
| [probe.go](../../internal/proxy/upstream/probe.go) | `TestSaved`, `TestUnsaved`, the probe request, `Classify` and the codes of the result |

### How a client is built

`Clients.For(ctx, repository, settings)` returns the client of a repository in its current `config_version`, building it on a miss. Concurrent
misses of one key share one build; the build belongs to every caller and does not end with the first one's request. `build` applies the settings
to `outbound.Factory.Client(PurposeRemote, …)`:

| Setting | Option |
|---|---|
| `connectTimeoutMs`, `readTimeoutMs` | `WithConnectTimeout`, `WithResponseHeaderTimeout` |
| `proxy.max_redirects` | `WithMaxRedirects` |
| `sourceNetwork` | `WithLocalPrefix(prefix, nil)`: the replica's first interface address inside the prefix, re-enumerated every 60 s; none: `outbound.ErrSourceNetworkUnavailable`, no fallback |
| `outboundProxy.mode: direct` | `WithDirect` |
| `privateAddresses: false` (a format without package names, `RemoteSettings.PrivateAddressesDenied`) | `WithoutPrivateAddresses`: the private ranges are refused beside the address policy, `allow_cidrs` does not lift it (R-GENERIC-033) |
| `url`, `extraHosts[].sendCredentials`, `forwardAuthOnRedirect`, the credential | `WithHopPolicy(&outbound.CredentialPolicy{Origin, SendCredentials, ForwardOnRedirect, Headers})` |
| `clientCertificate` (R-REPO-034) | `WithNamedClientCertificate(name)`: the factory asks its `CertificateSource` (the replica's snapshot of [internal/clientcerts](../../internal/clientcerts/)) at each handshake the server asks a certificate in; it is presented only on a hop that the `CredentialPolicy` as `ClientCertPolicy` gives the credential and whose host matches the certificate's hosts (Q-REPO-593), and such hops go through a transport of their own, every other hop through one without the certificate (Q-REPO-594); a name the snapshot lacks fails the request (`upstream_secret_unavailable`) |
| `headers` (R-REPO-036) | the custom headers of the credential (`customHeader`, [secret.go](../../internal/proxy/upstream/secret.go)), a sensitive value read from its secret row on every request, sent by the same `CredentialPolicy.Headers` |
| the repository's qualified name (`<projectKey>/<repoKey>`) | `WithLogAttrs(repo)` |

The credential reaches the wire only through `CredentialPolicy.Headers`, which reads the current secret on every request. Nothing that builds
a request for an upstream sets `Authorization`: the policy removes any header of that name from every hop and adds the credential where the
rule allows (R-REPO-033, R-REPO-039), never on a hop that is not `https` while the origin is `https` (Q-ARCH-224). The client's transport is wrapped in `guard`, which fails a request with `502 upstream_secret_unavailable`
before it is sent when the credential cannot be resolved, so a vanished secret file never becomes an anonymous request that the upstream
answers with 401.

### Secrets

`authMode: none` reads nothing. Otherwise `buildSaved` reads the repository's rows (`repository.SecretStore`, the field `/remote/password`):

- a sealed value is opened with `repository.OpenSecret` under the row key `(repository id, field)`; a value that was moved, sealed under a key
  the ring lacks or damaged fails;
- a reference is read again by `secretValue.get` when its last read is `RefreshInterval` (10 s) old, `RetryInterval` (1 s) after a failure,
  so a rotated file reaches the next request on every replica without a new client (Q-REPO-89). The rules of R-OPS-029 are checked again when
  the reference is read, so a row written around the API cannot make the client read a file outside a domain folder of `secrets_dir`;
- a reference's folder binds it (Q-REPO-493): `credential.binding` is the hop policy's `Bound`, so a hop the policy would credential
  to a host outside the domain (the origin, a `sendCredentials` host, a redirect with `forwardAuthOnRedirect`) is refused before
  `Decorate` and the request fails with the 502 below, naming the host. A hop over plain http is refused the same way, a loopback address
  aside (`repository.Confidential`, Q-REPO-810).

A failure is `502 upstream_secret_unavailable` (`errs.CodeUpstreamSecretUnavailable`), logged once when the build fails with the cause (the log
line names the repository and the field, never the value); the text for the client names the repository only. `Clients` remembers the refusal
for 5 s. The `Ephemeral` client of the unsaved test takes the inline value or a reference from the request and reads no row. Whether
the request may name a reference is the repository service's to decide before the probe: the section of a restricted caller
(`Caller.Restricted`, an Owner of the project without `repositories:write-config`) never reaches `Ephemeral` with one (`UpstreamTestUnsaved`
through `remoteWriteRules`, Q-REPO-127), so the client has no rule of its own about the caller.

**The background check** ([secret_check.go](../../internal/proxy/upstream/secret_check.go), R-REPO-033, Q-REPO-497) finds a file
before a request does. `wireProxy` starts `SecretCheck` on every role; `Start` returns at once and no readiness check reads it.

```mermaid
flowchart LR
  T["every RefreshInterval (10 s)"] --> L["snapshot: enabled remotes"]
  L --> R{"secretRef or declared account?"}
  R -- no --> X["no state, series deleted"]
  R -- yes --> F["read the files (resolver, AccountFileValue)"]
  F -- fails --> U["state unresolved, gauge 1, one Warn per new reason"]
  F -- reads --> OK["state resolved, gauge 0, Info after a failure"]
```

`State(repoID)` answers the API's `credentialCheck` (`repositories_credential.go`), shown only for the configuration version the pass
read; the read's `ETag` carries its mark (`repositoryETag`). A sealed value is not checked: the key ring's canary at start covers it.

### The cache

`proxy_upstream_clients` is a registered cache (R-ARCH-018, R-ARCH-032, R-REPO-049) in the area `repo_config`, keyed by `(repository id,
config_version)`, bounded to 2,048 entries, with `cache.snapshot_safety_ttl` as its `SafetyTTL`. A `repo_config` change evicts the clients of
that repository's older versions only (the payload is `{id, key, op, version}`, read by `repository.ChangeEviction`; a deletion drops every client of the repository, and a replica applies every change twice, at once and again with the change-log poll, so a client built after the first application survives the second, Q-NUGET-94; a delivery rule's change names the version it found and evicts no client); a payload that carries no version and is no deletion's is unreadable, and an unreadable payload flushes the cache. A client is stored with `Cache.Set`, not `Cache.Load`, so that a change of another repository during a build does not cost the next request a build. A build that a change of its own repository overtook (the eviction's predicate over the builds in flight; every build on a flush) is refused like a build for another version and its client is closed: the cache never holds what the eviction would have dropped. When a newer version of a repository is built, the
idle connections of the older one are closed. A change of a secret value moves `config_version` (Q-REPO-88), so a rotated sealed value is a
new key. `buildSaved` reads the repository's version with its secret rows, also for a remote without a secret, and refuses a build for another
version (`ErrVersionNotStored`, Q-REPO-8400): the caller holds a repository that a change replaced, and is answered `503 unavailable` to
retry; the refusal is not remembered. A build that panics is the internal error of everybody who waits for it, and the next call builds. A pass or a background run reads its repository again (`repository.ReadStored`,
[mirror.md](mirror.md#a-repository-that-changes-during-a-run)).

### `Allowed`

`Client.Allowed(u)` is the foreign-host check of R-REPO-043: a URL that leaves an `https` upstream for `http` is `502 insecure_redirect` first
(Q-ARCH-224); then the host of `u` must be the upstream's (same host name and effective port, with the default ports of the two schemes treated
as equal, so an `http` upstream's document may move to `https`) or match an `extraHosts` pattern (`path.Match` over the lower-case host);
otherwise the answer is `502 foreign_host_denied` and the engine sends no request. It is for URLs that come out of upstream metadata; redirects
are decided by the hop policy and the egress rules. A format that declares `catalog.Facts.RedirectsHeldToHosts` (VS Code extensions,
[Q-VSX-9661](../spec/formats/vsx.md#q-vsx-9661--a-redirect-leads-only-to-the-upstreams-host-and-its-extra-hosts)) has the same host rule on each redirect too: `build` adds
`outbound.WithRedirectCheck`, whose refusal is `502 foreign_host_denied`, and names the host in the connection test's `foreign_redirect`.

### The upstream test

`Clients` implements `repository.UpstreamProber`. `TestSaved` and `TestUnsaved` of [probe.go](../../internal/proxy/upstream/probe.go)
return an `outbound.TestResult` and hand each stage to the caller's `outbound.Progress` as it is decided (R-UI-288, Q-REPO-628): the
recorder of [conntest.go](../../internal/outbound/conntest.go) measures Address, DNS, TCP and TLS on a fresh pool of the repository's own
client, and the package adds `testStages`: HTTP, Credential and Format, methods of `probeCheck`. Every failure is a stage's `reason`, never
an error of the call. An offline repository, the global offline mode (`Options.Offline`), a credential that cannot be unsealed and an
address that is no URL fail Address before anything is sent (`refused`, `refusedBuild`); `settingsFacts` puts the repository's private
addresses, source network and client certificate on Address, and with a `sourceNetwork` the local address of the connection
(`httptrace.GotConn`) is the fact `sourceAddress` there.

- **HTTP** (`http`) sends one GET of the format's `ProbePath` below the upstream URL, or of a preset's own where the URL is that
  preset's (`ProbePathFor`: Google Maven, Ollama's two, Ubuntu's three; `probeURL`; the URL itself when the path is empty, the host's
  root for OCI; a query after the path's `?` replaces the URL's: VS Code extensions' `api/-/search?size=1`), with
  `outbound.Call{Repo, FlightRole: "probe"}` for the upstream log, and passes any answer below `500`. A
  refused redirect is `too_many_redirects`, `insecure_redirect` or `foreign_redirect`; any other error is the recorder's.
- **Credential** (`credential`) names how the hop policy's header went (`credential`: `none`, `basic`, `bearer`, never a value). The
  `401` of a format with `Facts.ProbeChallengeReachable` that carries a Bearer challenge is the login of R-REPO-064 (`tokenLogin`):
  `bearerParams` reads the realm and the service, `Client.Allowed` decides whether the realm's host may be asked
  (`token_service_not_allowed` or `token_service_insecure` naming the host, no request, otherwise), `Client.CredentialHost` whether it
  receives the credential (`credential_withheld` otherwise), and only then, for `authMode: basic` with a credential, one `GET` of the
  realm with the `service` and no `scope` goes out; `tokenVerdict` reads `200` with a token as accepted, `401` and `403` as
  `credential_refused`, anything else as `token_service_failed`, and keeps no token. Without a credential the login is not asked and the
  stage passes. Any other `401` or `403` is `credential_refused` with a credential and `login_required` without.
- **Format** (`format`) names the probe path or the file asked (Q-REPO-546) and gives the answer to the format's `catalog.Entry.Hint`,
  when the format has one and the stage Credential followed no Bearer challenge (a challenge is the registry's API, whatever page it
  carries: Quay's `/v2/` is `text/html`) (ADR-329): `formats.Register` derives it from the remote adapter's optional
  `formats.ProbeHinter`, which reads a `catalog.ProbeAnswer` (the address asked, the status, the media type, the header, at most 64 KiB of the body and `Cut` when there was more;
  `WebPage` tells a page for a browser) and gives `hint`, a code and a sentence. A hint fails the stage with its code; so does a `404` or
  `410` (`probe_not_found`) and another error status (`probe_error`). The hooks are the `probe_hint.go` of the formats with **Hint** in
  [format-capabilities.md](format-capabilities.md#the-upstream-of-a-remote).

The body is read once, in the stage HTTP (`readProbe`): the first 64 KiB for every format, beyond them up to what the format's verifier or its
own stages read. Each larger buffer is charged to the replica's memory guard before it is made and given back when the test ends
(`probeCheck.work`). A verifier charges what it builds with `ProbeAnswer.Charge`, given back when the stage Signature ends. A stage of
the format's own charges through its context. A refusal fails the stage that asked with `server_busy` (`noRoom`), whatever the verdict says
([Q-REPO-69060](../spec/repositories-and-proxy.md#q-repo-69060--what-a-connection-test-holds-is-charged-to-the-replicas-memory-guard)).

A format's own stages follow (`formats.ProbeStager`, Q-ARCH-1462): each gets the probe's answer up to its `ProbeStageBytes`, what the
stage before carried, and `Fetch`, a GET below the upstream through the test's client (a path, with a query after its `?` where it has
one) whose `request` and `status` become the stage's facts and whose answer its exchange; `Fetch` streams the body to the format's writer, keeps its first 64 KiB and ends at 1 GiB
(`maxStageFetchBytes`). `Facts.ProbeFallbackPath` is asked when the probe path answers `404` or `410`; the fact `probePath` names the
document that answered. A format with `formats.ProbeCandidates` (apk) names the files itself: `404`, `410` and a refusal go on to the next,
any other answer ends the asking, and only the one that answers is read whole. `Facts.ProbeSignedFile` is the file beside the probe's file that carries its signature within (Debian's `InRelease`),
asked where that file or its detached signature answers `404` or `410`, whatever named it, and verified by the signature it carries. `Facts.ProbeBelow` is the template of the one file the test's `path` may name, with a place holder for what a
person names: a folder (RPM, Q-RPM-27630) or a suite (Debian, Q-DEB-76160; `ProbePath` of
[repository/upstream.go](../../internal/repository/upstream.go)). Without a `path` the test asks what `formats.ProbePather` reads in the
settings, else the preset's probe path, else the format's (`Entry.ProbePathOf`). `Settings` are the format's settings of the test's body, so a stage checks with the keys of a form that is not
saved yet (Q-ARCH-1492). CRAN's `index` and `file`, VS Code extensions' `registry` and `extension`, Hex's `keys` and `names`,
RubyGems' `index` and Conda's `index` are the stages built ([cran/probe_hint.go](../../internal/formats/cran/probe_hint.go), [vsx/probe_hint.go](../../internal/formats/vsx/probe_hint.go),
[hex/probe_hint.go](../../internal/formats/hex/probe_hint.go), [rubygems/probe_hint.go](../../internal/formats/rubygems/probe_hint.go),
[conda/probe_stage.go](../../internal/formats/conda/probe_stage.go) and [probe_classic.go](../../internal/formats/conda/probe_classic.go)).
A stage judges an address without asking it with `Answer.MayReach`, the host rule of `Ask`.

What a stage may ask (Q-ARCH-33800):

| | `Fetch` | `Ask` |
|---|---|---|
| Address | a path below the upstream URL | an address on any host the repository may reach (`Client.Allowed`: the upstream's or a further host), else `foreign_host_denied` with nothing sent |
| Read | whole, at most 1 GiB, streamed to the format's writer | the first 64 KiB |

`ProbeStageBytes` 0 hands the stages the probe's first 64 KiB, however long the answer is.

The messages are built from the code and the host, never from the error text of the request, which repeats the URL; addresses pass
`addressOf` (scheme, host, port and path: a query or user information never leaves the process). A stage's exchange holds the first KiB of
the answer, with every form of `Client.credentialValues` replaced (`encodedForms` of
[probe_body.go](../../internal/proxy/upstream/probe_body.go), handed to the recorder by `outbound.WithSecrets`); a token service's `200`
is concealed. The test touches no circuit state: this package has no handle on it. A new case of the probe adds its row to
`TestR_UI_288_TheStagesOfAnUpstreamTest` of [probe_stages_test.go](../../internal/proxy/upstream/probe_stages_test.go).

### Wiring

[wire_proxy.go](../../internal/app/wire_proxy.go) builds `Clients` (the outbound factory, `repository.NewSecretStore`, the key ring, the cache
registry, `config_as_code.secrets_dir`) inside the `M2 upstream` marker and binds it to the repository service with `Service.Bind`. The step
is called from the `M2 proxy` marker of the bootstrap, after the repository component.

### Tests

| Tier | Where | Proves |
|---|---|---|
| unit | [upstream_test.go](../../internal/proxy/upstream/upstream_test.go) | Basic and Bearer arrive at a TLS test upstream, references (file, variable, rotation, vanishing, escape attempts), sealed values (copied, moved, damaged, unknown key), the hop policy on a redirect, `Allowed`, the cache and its eviction, the source network with an injected lister, the upstream test (reachable, 401, DNS error, `egress_denied`, untrusted certificate, refused, timeout, offline), `Classify`; [probe_handshake_test.go](../../internal/proxy/upstream/probe_handshake_test.go) the login at a token service reached under a second name (`factoryWith` dials `example.com:<port>` to it); [probe_hint_test.go](../../internal/proxy/upstream/probe_hint_test.go) the answer the format's hook reads and the hint it carries |
| unit | [secret_check_test.go](../../internal/proxy/upstream/secret_check_test.go) | the background check: a missing reference file and a declared account's file set the gauge and log once over several passes, the state carries version, reason, time and replica, a file that appears clears it, a sealed or disabled repository is not checked, a repository that leaves the snapshot loses its series, `Start` returns before a pass ends |
| integration | [test/integration/repository/remote_test.go](../../test/integration/repository/remote_test.go) | the same against PostgreSQL: nothing of a secret in any table or audit event, a copied sealed value, a rotation and `ResealSecrets`, the upstream test leaving the circuit alone |
| integration | [test/integration/api/upstream_test.go](../../test/integration/api/upstream_test.go) | both operations over HTTP with the contract validator |

### Decisions

[Q-REPO-88 to Q-REPO-91](../spec/repositories-and-proxy.md#q-repo-88--a-secret-field-reads-set-true-and-keeps-its-value-in-repository_secrets).

## Cache invalidation

An invalidation makes the cached metadata (scope `metadata`), the cached misses (`negative`) or both
(`all`) of a remote repository under a path prefix count as expired. It deletes nothing and touches no
cache entry: it is one row in `remote_cache_invalidations`, so invalidating a million entries costs one
insert and a count. Each replica holds the rows in memory and answers the engine's question per request
without a query.

```mermaid
flowchart LR
  API["POST …/cache/invalidate"] --> TX["one transaction: insert row, count,<br/>Notify(cache_invalidation), audit"]
  TX --> PG[("remote_cache_invalidations<br/>cluster_change")]
  PG -- "poll within epoch_poll_interval" --> SETB["Set on every replica"]
  TX -- "Valkey message (early)" --> SETB
  TX -- "after commit, at once" --> SETA["Set of the writing replica"]
  SETA --> ENG["engine: MetadataValid / NegativeValid"]
  SETB --> ENG
  FOLD["task proxy-invalidation-fold<br/>(worker)"] -- "expires_at, voided_at, folded_at, delete" --> PG
  FOLD -- "Notify(del)" --> SETB
```

### Files

| File | Responsibility |
|---|---|
| [prefix.go](../../internal/proxy/invalidation/prefix.go) | `CheckPrefix` (the grammar of a prefix, Q-REPO-100), `Covers` (whole segments), the scopes |
| [payload.go](../../internal/proxy/invalidation/payload.go) | The payload of the change area `cache_invalidation` and its kinds (Q-OPS-154) |
| [set.go](../../internal/proxy/invalidation/set.go) | `Set`: the replica's copy of the rows, the matcher (`Matcher`), the `cluster.Listener`, the reload loop |
| [store.go](../../internal/proxy/invalidation/store.go) | The load of the rows through the sqlc queries |
| [service.go](../../internal/proxy/invalidation/service.go) | `Service.Invalidate` (the write side) and `Service.Entries` (the entry list of R-REPO-032) |
| [fold.go](../../internal/proxy/invalidation/fold.go) | `Folder` and the job kind and task `proxy-invalidation-fold` |
| [invalidation.sql](../../internal/meta/postgres/queries/invalidation.sql) | Every statement of the package |
| [cache_api.go](../../internal/api/v1/cache_api.go) | The two operations of the management API |
| [wire_invalidation.go](../../internal/app/wire_invalidation.go) | The wiring: one component with the set, the service and the folder |

### What the engine calls

The engine (R-REPO-025 steps 4 and 8) takes a `invalidation.Matcher`. `*invalidation.Set` implements it,
and `(*app.App).InvalidationMatcher()` returns the replica's set (nil on a replica without a client
listener, which serves no proxy request).

```go
package invalidation

type Matcher interface {
	// MetadataValid reports whether a metadata entry of the repository that was last
	// validated at validatedAt still counts: no invalidation of scope metadata or all
	// whose prefix covers path is newer than validatedAt.
	MetadataValid(repoID int64, path string, validatedAt time.Time) bool

	// NegativeValid reports whether a negative entry whose upstream request was sent at
	// sentAt (the "c" of the Valkey value, R-REPO-028) still counts: no invalidation of
	// scope negative or all with a covering prefix was created later than sentAt minus 5 s.
	NegativeValid(repoID int64, path string, sentAt time.Time) bool
}
```

Both answer from memory, take no lock and allocate nothing (about 30 ns with 50,000 rows). Rules for
the caller:

- `repoID` is the repository's identity column (`remote_cache_entries.repo_id`, the `<repo id>` of the
  negative key), not its key. `path` is the canonical path of the entry, the one stored in
  `remote_cache_entries.path`.
- `validatedAt` is the `validated_at` that the engine read from the entry, so the comparison is against a
  time the database wrote. If the engine stamps `validated_at` with a replica clock, the comparison needs
  the allowance that negative entries have (Q-REPO-101).
- An entry for which `MetadataValid` is false is expired for this request whatever its `expires_at` says:
  the engine revalidates it conditionally and serves the stale copy if the upstream fails (INV-11,
  R-REPO-027). An entry that is refreshed gets a new `validated_at` and counts again; nothing else has to
  be done.
- A negative entry for which `NegativeValid` is false is ignored like a malformed one (R-REPO-028). The
  entry is not deleted from Valkey.
- `Remote.flightKey` names the flight, its lock and the negative entry of a path, with the request's `remote.url` in it: what one address
  answered is found by no request of another (Q-REPO-85600).
- A request for the cache view (`<key>~cache`) and `Cache-Control: only-if-cached` ignore expiry and
  negative entries (R-REPO-032), so they do not ask the matcher.
- An artifact is never invalidated; do not ask for one.

The matcher is empty and answers "valid" until `Set.Start` has loaded the rows. The wiring starts it at
step 8, before the listener opens, and a failing load stops the start-up.

### The write side

`Service.Invalidate(ctx, caller, repo, prefix, scope) (int64, error)`:

| Class of `repo` | What happens | Answer |
|---|---|---|
| remote | One transaction: insert the row (its time is `clock_timestamp()`, Q-REPO-101), count the covered metadata entries (scope `negative`: 0), `Notify(cache_invalidation, {k: add, …})`, record `repository.cache_invalidated` | the count |
| virtual | `Notify(cache_invalidation, {k: virt, r: <virtual id>, p, s})` and the audit event; no row. The merged-metadata cache of the virtual engine consumes the change ([`ParsePayload`](../../internal/proxy/invalidation/payload.go)) | 0 |
| local | Nothing is written | `422 not_applicable` |

A prefix or scope that is invalid answers `422 validation_failed` with the pointer. A repository whose
lifecycle is not `active` is `404 repository_not_found`. The audit record is part of the transaction: a
failing recorder rolls the row and the epoch back (R-OPS-015). The operation is allowed in read-only mode;
the API document declares it so (`x-quader-maintenance: allowed`, R-OPS-024), and nothing in this code consults the mode.

### Reaching the other replicas

The area `cache_invalidation` is a change area with payload version 1
([areas.go](../../internal/cluster/areas.go)); its `cluster_epoch` row is seeded by migration 00014. A
payload is `{"k","r","i","p","s","t"}` ([payload.go](../../internal/proxy/invalidation/payload.go)); the
prefix is base64url because the payload is limited to 1 KiB and `json.Marshal` writes `<` as six bytes.

| Kind | Written by | A replica's `Set` |
|---|---|---|
| `add` | `Invalidate` on a remote repository | applies the row from the payload, without a query; applying twice changes nothing |
| `del` | the fold task, after it deleted rows | reloads that repository's rows from PostgreSQL |
| `virt` | `Invalidate` on a virtual repository | ignores it |
| `reload` | `InvalidateNegativeEverywhereTx`, the negative part of `POST /api/v1/system/caches/flush` (R-OPS-047, [Q-OPS-484](../spec/operations-and-observability.md#q-ops-484--the-negative-part-is-one-statement-and-one-reload-not-a-change-per-repository)), after one `INSERT … SELECT` wrote a `negative` row for every active remote | reloads every repository |
| unknown, or unreadable | a newer build | reloads every repository |

The poll applies a change within `cluster.epoch_poll_interval`; the Valkey message is an early eviction
and the writing replica applies its own change right after the commit. A `FlushArea` (a gap in the change
log, an epoch that went backwards, an unknown payload version) reloads everything, and so does the timer
`cache.snapshot_safety_ttl`, which covers the rows that the cascade of a repository deletion removed
without a notice. A reload merges the rows that arrived by payload while its query ran, so a row is never
lost to the race; a failed reload keeps what is in memory and tries again. **A row leaves memory only when
a reload no longer finds it in the database**: an `all` row whose fold is late must keep invalidating
(R-REPO-045), so the set is bounded by the table and never drops a row by itself.

### The fold task

`proxy-invalidation-fold` (Q-OPS-153) is a scheduled task on the `maintenance` queue, exclusive, every five
minutes unless `maintenance.tasks.proxy-invalidation-fold` says otherwise; it can be started with
`POST /api/v1/system/tasks/proxy-invalidation-fold/run`. One run:

1. For each unfolded row, oldest first, in batches of 5,000 entries, each batch a transaction:
   `expires_at = LEAST(expires_at, row time)` and `voided_at = GREATEST(voided_at, row time)` for the metadata
   entries under the prefix with `validated_at` before the row time that lack one of the two, locked in key order
   and not skipped (Q-REPO-103). A refresh of an entry takes `voided_at` from the rows itself
   (`ProxyMetadataUpsert`, `ProxyMetadataRenew`), and `DocumentStates` reads it (Q-REPO-192010), against `upstream_gone_at` where the document
   is marked gone (`answeredAt`, Q-REPO-206360). Then `folded_at` is set. A `negative` row has nothing to fold and is marked at once.
2. For each row that is due, one more fold pass, then the delete, and a `Notify(del)` per repository in the
   same transaction. Due is: a `metadata` row one hour after `folded_at`; a `negative` or `all` row 86,405 s
   after `created_at` (`NegativeRetention`), the largest `notFoundTtlSeconds` plus the clock allowance, and
   only if it is folded.

The task is idempotent and resumable by the columns alone. The clock of the retention checks is an option
of `Folder`, which is how the tests move time. It takes about 70 s for a million entries on the
integration stack; the call that created the row does not wait for it.

### The management API

| Operation | Declaration | Handler |
|---|---|---|
| `POST /api/v1/projects/{projectKey}/repositories/{repoKey}/cache/invalidate` | `action: manage` on the path's repository; the system administrator, and the roles `maintainer` and `owner` in the repository's project, hold it | `InvalidateRepositoryCache` |
| `GET /api/v1/projects/{projectKey}/repositories/{repoKey}/cache/entries` | `authenticated: true`; the handler admits a holder of `repositories:read-config` or of `manage` and applies the endpoint ceiling to both (Q-OPS-155) | `ListCacheEntries` |

Both live in [cache_api.go](../../internal/api/v1/cache_api.go) and follow the shared authorization step:
the request's holder (`edge.Access`) is the one the step took, and the handler asks it. The services
arrive in `v1.Options.Cache` (`CacheServices`); a nil member answers 503. The entry list pages by
`(path, variant)` with the cursor of R-API-010 and lists `kind=metadata` (default) or `kind=artifact`; it
answers `422 not_applicable` for a repository that is not remote. It reads PostgreSQL: it is a
diagnostic, not a request path.

### Wiring

[wire_invalidation.go](../../internal/app/wire_invalidation.go) builds one component, `invalidation`, at the
M2 proxy marker of step 8: the `Set` (only on a replica with a client listener), the `Service` and the
`Folder`. It adds no field to `App`: the accessors find the component in the list of started ones. The
registration lines in the core files are three, each inside an `M2 proxy` marker:
`a.wireInvalidation(ctx, infra)` in [app.go](../../internal/app/app.go) (the bootstrap),
`Cache: a.cacheAPI()` in the same file (the handler options) and `a.registerInvalidationJobs(r)` in
[wire_jobs.go](../../internal/app/wire_jobs.go) (the job registry).

### Tests

| Test | Tier | Requirement |
|---|---|---|
| `internal/proxy/invalidation` unit tests (`TestCovers`, `TestCheckPrefix`, `TestMatcher`, `TestSetApplyChange`, `TestSetReload`, `TestSetLoop`, `TestPayloadFitsAChangeMessage`) | unit | R-REPO-045, R-REPO-028 allowance, R-ARCH-018 payload limit |
| `internal/api/v1` `TestCacheAPI` | unit, answers validated against the OpenAPI document | R-API-024, R-REPO-032, R-API-003 |
| `test/integration/repository` `TestInvalidationAtScale` (1,000,000 entries, under 1 s, one row) | integration | R-REPO-045 |
| `test/integration/repository` `TestInvalidationPrefixes`, `TestInvalidationNegativeRetention` (86,405 s with a test clock), `TestInvalidationRetention`, `TestInvalidationService`, `TestCacheEntryList` | integration | R-REPO-045, R-REPO-032, R-OPS-015 |
| `test/integration/coordination` `TestInvalidationPropagation` (two replicas: without Valkey, with the Valkey client unavailable, with Valkey) | integration | R-OPS-021 |
| `test/integration/files` `TestR_API_024_CacheOperations` (the real decision point, two replicas) | integration | R-API-024, R-REPO-032 |

Not covered here, and owned by the engine's package: the conditional upstream request after an invalidation
and the stale copy served while the stub is down (R-REPO-045 acceptance), because they need the engine.
The variant of R-OPS-021 with Valkey really stopped belongs to the end-to-end set; here the client is
unavailable through an unreachable Sentinel, which is the same path of the client.

### Security notes

- `manage` on the repository is the only permission that invalidates (or the administrator role); the
  call is the one way to cut a forged negative entry short without a Valkey credential (H-49).
- An invalidation can force a conditional upstream request for every cached package of a repository. The
  rate limit of the management API applies, and the call is audited with the prefix, the scope and the
  count.
- The entry list shows the upstream URLs a repository was fetched from (without user info, R-REPO-025);
  it is open to the holders of `repositories:read-config` and `manage` only.

## The engine

Package [internal/proxy](../../internal/proxy/): the request path of [R-REPO-025](../spec/repositories-and-proxy.md), the collapsing protocol
of R-REPO-026, freshness, the negative cache, failure handling and the circuit (R-REPO-027 to R-REPO-031), the cache view (R-REPO-032),
the limits and verification of R-REPO-040 to R-REPO-042 and the observability of R-REPO-047. It is a domain package and knows no format:
the format reaches it through [formathost/remote.go](../../internal/formathost/remote.go), which adapts a `formats.RemoteAdapter` to
`proxy.Adapter` for one request and the decision point to `proxy.Populate` (Q-ARCH-200).

```mermaid
flowchart TD
  R["Metadata / Artifact"] --> E{"entry: artifact, or fresh and not invalidated?"}
  E -- yes --> H["serve: hit"]
  E -- no --> V["cache view / only-if-cached: stored or 404 / 504"]
  V --> G["gone package (R-REPO-029): stored document as stored, else 404"]
  G --> O["offline: stale or 404 not_cached_offline"]
  O --> C["circuit open: stale or 503"]
  C --> N["negative entry (L1, then Valkey): a stored document as stored (upstream-gone), else 404"]
  N --> P{"may fill?"}
  P -- no --> S["stale, else 403 populate_not_permitted"]
  P -- yes --> M{"refused here less than 5 minutes ago?"}
  M -- yes --> A["stale, else the same 502"]
  M -- no --> F["collapse: in-process flight, FlightLock, re-check"]
  F --> X["fetch: slots, circuit, request, classify, verify"]
  X --> T["fill transaction: entry, OnFill, URL map, populate event"]
  T --> L["release(stored | failed)"]
```

### Files

| File | Responsibility |
|---|---|
| [types.go](../../internal/proxy/types.go) | `Request`, `Remote`, `Document`, `Adapter`, `SettingsChecked`, `AddressBound`, `Populate`, the URL builder `UpstreamBase` (every segment encoded again) |
| [engine.go](../../internal/proxy/engine.go) | `Options`, `New`, `Drain`/`Quiesce`, the cheap steps (offline, fill check), the gone-package gate, `EntryState`, `CachedArtifacts` |
| [metadata.go](../../internal/proxy/metadata.go) | `Metadata`, `EnsureCurrent`, freshness, the document answer, the metadata fill transaction and the URL map |
| [artifact.go](../../internal/proxy/artifact.go) | `Artifact`, `Cached`, `HEAD`, the artifact fetch, the entry written in the item commit (`entryWriter`), the immutability checks |
| [recommit.go](../../internal/proxy/recommit.go) | `commitInspected`: a commit given up with `errs.DocumentChanged` is repeated after another inspection of the same body, `errs.DocumentTries` in all, for a spooled and a staged fill; the upstream is asked nothing. A staged body whose hook reads bytes (`UnlistedFill`) is not inspected again: the retryable 503 stands ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) |
| [passthrough.go](../../internal/proxy/passthrough.go) | pass-through (R-REPO-044): `passesThrough` (a client's artifact on a remote with `cache.storeArtifacts: false`), `passArtifact` (the fetch outside every flight, under the client's context), `passStreamed` (through `blob.Hasher`, no spool) and `passSpooled` (held, inspected, small or of unknown length); a hook that reads the digests alone is not asked about a body an announced digest binds (`hookNeedless`), and one that is asked reads no stored document (`RemoteContext.PassesThrough`), `passRefusal` (`Request.BodyGate`), `errPassThrough` (`Fill`'s refusal); nothing commits, `flightResult.passed`; `uncounted` tells the host before the status line that the body is not stored (`Request.Uncounted`, also before the replay of a held fill the object store refused), so a Bastion's marking does not say counted (Q-BAS-576) |
| [shared.go](../../internal/proxy/shared.go) | `linkShared`: the link of content the repository holds under another path, before a fetch sends anything; `linkOrRefuse`: the same link for a miss while the remote is offline or its circuit is open (`SharedContent`, Q-OCI-280) |
| [unstored.go](../../internal/proxy/unstored.go) | what the object store does not take, unavailable or full (`blob.NotTaken`, R-STOR-036, Q-REPO-15340): `notTaken` ends a verified artifact's fetch (the gate, then `passThrough` or `replay`), `unstoredDocument` keeps a document in memory, charged to each reader (H-5305), and `fetchedDocument` decides who has it: on a full store the stored copy answers while it may be stale, `unstoredAnswer` is the `503` or the store's own `507` of who needs the file stored, `unnamedUnstored` the same two for what only the unwritten rows could say: `fetchedDocument` puts it on the document (`Document.NotStored`), `documentFirst` and the host (`formats.GateOverUnstored`) answer it ([Q-REPO-15560](../spec/repositories-and-proxy.md#q-repo-15560--what-a-document-the-object-store-did-not-take-names-is-refused-as-not-stored-and-its-addresses-are-recorded)), `addMappings` adds the document's URL-map rows, once a minute per replica (`addedMaps`), `unstoredOutcome` what the overview records. A staged file comes here with `stagedFill.Unstored` too: a part was refused, and `ingestStaged` had asked the stager to read on for a client (`FillOptions.ReadOn`); `notTaken` keeps its stage (`stagedFill.Keep`) when the body passed and the client has it |
| [flight.go](../../internal/proxy/flight.go) | the in-process flight, `lead` (Acquire, Wait, re-check, bypass), `recheck` |
| [uses.go](../../internal/proxy/uses.go) | the use of a metadata entry (R-REPO-046): `useDue` (a client's request of an entry whose recorded use is an hour old), the buffer `uses` (one statement `ProxyMetadataUsed` per flush and repository, every minute, `Engine.Flush` at shutdown, one flush at a time: `flushslot.Slot`), `UseLag`, which `remote-cache-cleanup` adds to the period (Q-REPO-600) |
| [lost.go](../../internal/proxy/lost.go) | a cached item whose object is missing or damaged: the refill of an artifact (`refillArtifact`) and of a document read whole or as a stream (`refill`), the `503 content_unavailable` of a request that cannot fill it (`lostContent`, `lostOr`), the `503 object_store_unavailable` of a stored document's read the store breaks off (`storedBytesError`, R-STOR-036), the `429` of one without room in its download limit (R-LIM-022), the log line (Q-REPO-202, Q-REPO-203) |
| [fetch.go](../../internal/proxy/fetch.go), [classify.go](../../internal/proxy/classify.go) | one fetch: slots, circuit, request, the retry, classification of the outcome (R-REPO-029 table). `fetcher.exchanged` returns the repository's share when the upstream exchange ends (the body spooled in `artifact` and `metadata`, the start of `notModified` and `notFound`); `defer hold.release()` in `run` returns the rest after the commit. A fetch under a background slot calls `exchanged` on the slot's hold only for the item the slot was taken for. `fetcher.slotWait` is the `slot_wait_ms` of the upstream record (Q-REPO-235, Q-REPO-236) |
| [pace.go](../../internal/proxy/pace.go) | the pace of a remote (R-REPO-3270): `Engine.turn`, the one function that takes a turn of the upstream's host and waits for it, right before a request leaves. It is called by `fetcher.takeTurn` in `send` (fetches, revalidations, queries, `HEAD`, probes), `Engine.Get` (discovery, the tab **Upstream**) and `Engine.Exchange`. An `unsentError` ends an exchange nothing was sent of: `fetcher.notSent` gives step 9a's request back, and neither circuit nor negative cache nor download queue hears of it. `pauseForTurn` waits, and the download the request belongs to says until when meanwhile (`DownloadTracker.Waits`, [upstream-downloads.md](upstream-downloads.md)). A new way to the upstream calls `turn` too. The turns are `kv.Pace` ([valkey.md](valkey.md#the-pace-of-an-upstream-host)) |
| [authenticator.go](../../internal/proxy/authenticator.go), [revalidate.go](../../internal/proxy/revalidate.go) | the token handshake of a format (`Authenticator`, `Engine.token`, `Engine.authenticate`, the registered cache `proxy_upstream_tokens`, the shared request per token) and the revalidation by the format's own request (`Revalidator`, `fetcher.revalidate`): see "The token handshake and the revalidation request" below |
| [append.go](../../internal/proxy/append.go) | the tail refresh of a document the upstream only appends to (`AppendOnly`, `fetcher.appendTail`, `tailDecision`, `appendTo`, `announcedSHA256`): see the row of `formats.AppendOnlyDocuments` above |
| [question.go](../../internal/proxy/question.go) | `ask`, the request of a fetch, and a `HEAD`, a client's of a file that is not stored or the question of a name, as a `GET` whose body is not read for an upstream that answers a `HEAD` `405` or `501`; what the replica remembers of such upstreams (Q-REPO-233810, Q-GENERIC-41830) |
| [head.go](../../internal/proxy/head.go) | `keepHead`, `keptAddress`: the one place that cuts what is kept of an answer's head, right after the exchange. Code that sends a request of its own calls it before it reads a header (Q-REPO-743) |
| [limit.go](../../internal/proxy/limit.go) | `sizeLimit`: the limit of an item and whose it is; the refusal that names both (R-REPO-040) |
| [exchange.go](../../internal/proxy/exchange.go) | `Exchange`: one request of a format outside the cache, through the repository's client, without slot or circuit (Q-NPM-62) |
| [query.go](../../internal/proxy/query.go) | `Query`: the pass-through of a `Volatile` request under slot, circuit and egress rules, the registered cache `proxy_query_results`, the in-process collapse of identical queries (`queryOnce`, Q-ARCH-270), which ends also when the query panics (`leadQuery`) |
| [querycircuit.go](../../internal/proxy/querycircuit.go) | the circuit of a remote's pass-through queries, per replica in memory: distinct URLs, at most 100 keys, a probe after the period; the repository's circuit is only read (Q-REPO-498) |
| [state.go](../../internal/proxy/state.go) | the per-repository state cache (circuit, gone documents), the probe slot, `markGone`; a note of the offline switch (`offline.IsSwitchChange`) is not its |
| [offline/offline.go](../../internal/proxy/offline/offline.go) | the global offline switch of R-REPO-031: `Switch` (`On` = the key or the row, an atomic copy per replica reloaded on its note of `upstream_state`, on a flush and every minute), `Set` (`If-Match`, the note, `proxy.global_offline_changed`, the journal entry when it switches on), the replay of that entry; `Cut`, the epoch that ends when the switch takes hold on the replica (Q-REPO-606), or a `Hold` does (read-only maintenance without cache filling, Q-OPS-495); `globalOffline` and `offlineCut` of [wire_keys.go](../../internal/app/wire_keys.go) hand `On` to the engine, the mirror engine and the upstream test, and `Cut` to the engine (`Options.OfflineCut`: `fetcher.epoch` runs every upstream exchange under it, `cutOff` refuses the fill's commit after it) |
| [negative.go](../../internal/proxy/negative.go) | the negative L1 and its readers' validation (R-REPO-028) |
| [refused.go](../../internal/proxy/refused.go) | what the replica remembers of its refusals (R-REPO-040, Q-REPO-744): `refusedBefore` (the question), `refusalCounts` (what ends a note), `fetcher.refuse` (the one end of a fetch whose bytes were refused: the client's failed download and the note), `noteRefusal` (which class holds at once, which at the same bytes again, and that a digest only the format's check knows is noted never), `fetcher.accept` (hashes the body under a format's own reader, so that its refusal at the end names the bytes) |
| [staged.go](../../internal/proxy/staged.go) | the staged fill (R-STOR-118): `Stager` (the replica's `*uploads.Service`), `stages` (above one part, and no fill hook that reads the body: `StagedFill`), `ingest`, `offerWindow` (the window of the spool that everybody but the leader's stream reads), `commitStaged` (the item commit on the staged blob, the session's end in its transaction) |
| [resume.go](../../internal/proxy/resume.go) | the continuation of a cut fill (R-STOR-118): `seekStage` finds the stage and waits for one whose claim runs out, for a client's fetch before its slot (`seekStageFirst`), `resume` claims it before the request, `ranged` asks for the rest, `sameFile` compares the answer, `dropStage` drops with a reason, `stageFacts` says what a later fill checks, `sourceKey` the address and the account, `settleStaging` the drain |
| [staged_bound.go](../../internal/proxy/staged_bound.go) | the bound on staged fills (R-STOR-118, Q-STOR-716): `stagedBound` (the replica's reserved bytes in total and per caller, `proxy.staged_fills`), `inStagedRoom` (reserve an announced length before the first byte, give back on every end), `stagedRoom` (raise the room of an unknown length, asked by the stager before each part), `stagedRefused` (503, the caller's as the leader's own; `spool_busy` for a background request; 502 above the share; the counter and the log line) |
| [takeover.go](../../internal/proxy/takeover.go) | a client's take-over of a background fetch: cut it or wait for its end (Q-REPO-731, Q-REPO-733), the pace of its body, the time to store a file, the log line and the counters of a cut one |
| [beside.go](../../internal/proxy/beside.go) | a client's fetch that outlasts the wait of another replica (R-REPO-026 step 4, Q-REPO-85320): `announceLong` and `outlasts` (the holder marks its lock), `lookBeside` (the waiter fetches beside it) |
| [farpart.go](../../internal/proxy/farpart.go) | a part far into a file that follows such a fetch past the bound (R-REPO-026 step 4, Q-REPO-142110): `firstByte` and `farPart` (which request is one), `follow` (the holder says whether its fetch moves unpaced), `waitsOn` (who answers for a wait past the bound), `unfollowed` (what ends it) |
| [arriving.go](../../internal/proxy/arriving.go) | a file read while the spool receives it, whole or the newest bytes of a staged one (R-REPO-026): `offers` and `arrives` (the fetch hands it to its flight, which holds it for its leader: `hold`, `claim`), `awaitReading` and `readArriving` (a request reads it), `arrivingReader` (the bytes, the withheld tail, the gate; `goOn`: the stored blob behind a window, `beginStored`: its first byte before the status line), `arriving` (released, unstored or ended; the downloads it counts) |
| [integrity.go](../../internal/proxy/integrity.go), [body.go](../../internal/proxy/body.go) | digests, the withheld tail (`stream`), the size limit, the idle timeout of a body |
| [background.go](../../internal/proxy/background.go), [fill.go](../../internal/proxy/fill.go), [get.go](../../internal/proxy/get.go) | the background request of a mirror's pass (`Priority == PriorityBackground`): its outcomes (`ErrPreempted`, `*BackgroundWait`, `*upstream.RateLimitError`), `Engine.Fill`, `Engine.Get`, the signal `mirror_yield`, which a request marked `IgnoresYield` (the fetch of a remote's signatures, Q-SIG-501) does not wait for and is not pre-empted by, and the take-over of a background fetch with the signal `flight_takeover`; read [mirror.md](mirror.md#the-remote-engines-side-c1) |
| [caller_slots.go](../../internal/proxy/caller_slots.go) | one caller's part of the fetch slots (R-REPO-040, Q-REPO-38290): `callerPart` and `callerShort` (the count), `slotRefusal` (what was short, and the sentence), `clientSlot` (every client's acquisition: the wait, the counter, the log line), `ownShare` (a refusal that is the leader's own), `contest` (another caller waits for the same file), `mayTakeOver` (a caller without room takes no background fetch over) |
| [slots.go](../../internal/proxy/slots.go) (`slotHold`: `exchanged` returns the repository's share and the background count, `release` the replica's slot; `acquireFor` takes a client's from the line of the waiters, `walk` gives each waiter that fits its slot from the front on (Q-REPO-131340), `shortOf` says what is short). A walk runs with the slots' lock held, at an arrival, when something is given back (`freed`) and on the first waiter's tick, and asks `bgSlot.joined`: no caller of `exchanged`, `release` or `preemptRun` holds a `bgSlot`'s lock, [probe.go](../../internal/proxy/probe.go), [cachestatus.go](../../internal/proxy/cachestatus.go), [metrics.go](../../internal/proxy/metrics.go), [store.go](../../internal/proxy/store.go) | fetch slots, `Probe`, the `Cache-Status` header, metrics, the reads of the sqlc queries |
| [proxy.sql](../../internal/meta/postgres/queries/proxy.sql) | every statement of the engine |
| [proxytest/](../../internal/proxy/proxytest/) | a counting adapter, a counting TLS upstream and a counting `Populate`, for tests that need no format |

### The token handshake and the revalidation request

A format whose upstream authenticates with a token service (a container registry) implements `formats.Authenticator`; one whose expired
documents are revalidated by a request of its own (OCI: a `HEAD`) implements `formats.Revalidator`. `Register` finds both
(`RemoteCaps.Auth`, `RemoteCaps.Revalidate`), and [formathost/remote.go](../../internal/formathost/remote.go) adapts them to `proxy.Authenticator`
and `proxy.Revalidator` (the adapter answers `ok` false for a format without them). The rules are R-REPO-033 (the handshake bullet),
R-OCI-021 and R-OCI-022; [ADR-165](../decisions.md#adr-165--the-remote-engine-carries-out-the-formats-token-handshake-and-head-revalidation) is the decision.

```mermaid
sequenceDiagram
  participant E as fetcher.send
  participant U as upstream origin
  participant F as format (TokenRequest, ReadToken)
  participant T as token service (realm)
  opt a challenge of the repository is remembered and the request is to the origin
    E->>F: TokenRequest(orig, path, remembered challenge)
    F-->>E: request, key
    Note over E,T: a token under (repo, config version, digest of key, service, credential) is used, else fetched first (host check, credential by the hop policy, 64 KiB, ReadToken)
  end
  E->>U: request (with the token, else the credential by the hop policy)
  U-->>E: 401 + challenge
  Note over E: a challenge is remembered after its token was accepted, from the origin only; a failed pre-emptive step forgets it
  E->>F: TokenRequest(orig, path, 401 challenge)
  Note over E,T: a token held and not the rejected one is used, else one fresh handshake
  E->>U: retry with the token
  U-->>E: 2xx, or 401 (a fresh token: the 401 stands)
```

| What | Where |
|---|---|
| The request before it is sent, and the retry loop | `Engine.preemptive`, `Engine.authenticate`, called by `fetcher.send` (a fetch, a revalidation request), by `Engine.get` (`Get.Auth`, a mirror's discovery request) and through the fetcher of `Engine.Query` (`QueryRequest.Auth`); `Exchange` runs none |
| The token lookup, the host check, the single request per key (in a goroutine of its own, ended by the engine's shutdown) | `Engine.token`, `Engine.tokenOnce`, `Engine.leadToken`, `Engine.requestToken`, `tokenKeyOf` |
| The count of the requests to a token service | `quader_oci_upstream_token_requests_total{repo,outcome}` (R-OCI-034), counted in `Engine.token` around `Engine.requestToken` by `tokenOutcome`: `ok`, `denied` (the service's 401 or 403), `failed`; a held token counts nothing, and the credential exchange of `credential_exchange.go` is no handshake and counts nothing |
| The token on the wire | `outbound.WithAuthorization` in [hop.go](../../internal/outbound/hop.go): the policy sends it to the origin only, in place of the credential |
| The per-replica caches | `proxy_upstream_tokens` and `proxy_upstream_challenges` (`registerTokens`); key `{repo, config version, digest}` and `{repo, config version}`; dropped for older versions by the `repo_config` change handler; `Engine.dropToken` removes a rejected value and no other |
| A handshake error is the answer | `handshakeError` (the failure and the token service's host, or the mirror's rate limit), read by `classifyError` and `fetcher.transportFailure`; no circuit; the security event names the token service's host |
| The revalidation request | `fetcher.revalidate`, called in `inSlot` before the conditional `GET`, derived from the engine's GET (`plainRequest`); a 2xx that the format calls unchanged goes through `notModified` (`ProxyMetadataRenew`, which makes an entry of another address one of the asked address here, Q-REPO-206370), one it calls changed makes the next GET unconditional |
| The adapter in tests | [proxytest/handshake.go](../../internal/proxy/proxytest/handshake.go): `Adapter.Auth`, `Adapter.HeadRevalidation`, `Tokens`, `Upstream.TokenService`, `Upstream.Challenge`, `Upstream.As` (a second upstream reached under another host name, `example.com` names, for the credential rules) |

To give a new format a handshake: implement `formats.Authenticator` on its remote adapter (`TokenRequest` takes the scope, and so the key, from the
request and the path, and the realm and the service from the challenge, which may be the last one the engine remembered; `ReadToken` reads the answer and returns the `Authorization` value and the lifetime), give each
upstream preset whose realm is on another host that host with `SendCredentials: true` (`catalog.UpstreamPreset.ExtraHosts`, R-REPO-062), and test it against
`proxytest` first. The format never sets `Authorization` itself, never opens a connection and never decides which host receives the
credential.

### The collapsing protocol in code

`collapse` joins the in-process flight of the key or leads one. The leader's flight runs in its own goroutine on a context detached from
the client (it ends only at `Quiesce`), so a client that leaves does not stop a fetch others wait for. `lead` is R-REPO-026 steps 3 to 6:
re-check (steps 4 to 8), `Acquire`, `Wait` and re-check in a loop bounded by `proxy.fetch_wait_timeout_seconds`, a bypass with its reason
(`valkey_unavailable`, `wait_timeout`, `holder_long`, `draining`) when no lock can be had, after one more re-check where a wait ended without the holder's
outcome, the fetch, and `Release` with `stored` or `failed`, deferred
once the lock is held, so a panic gives the hold back too (`releaseHold` stands in for it in a test). A draining
replica never calls `Acquire`; it waits for another replica's flight, no longer than the bound, and fetches under its own single-flight otherwise. The re-check counts an
entry whose `validated_at` differs from the one the request read first as fresh, so a period of 0 does not make every waiter fetch again.

A follower takes the flight's error as its own answer: `errs.ForRequest` puts its request ID where the leader's stands. It looks again and leads or
fetches for itself instead, at most `maxRounds` times, where the outcome is the leader's own: its budget, its share of the spool, or the
refusal of settings older than the follower's (`flight.staleSettings`, Q-REPO-8400). After the last round it fetches outside any flight
(`fetchDirect`), which nobody joins. That fetch runs as a flight's does (`runDetached`): on a goroutine of its own, left by a request whose
client has gone or whose refresh timeout ended, and waited for by `Quiesce`.

A client's request takes an artifact from a background fetch whose exchange runs (R-REPO-078 rule 1, [background.go](../../internal/proxy/background.go)).
It pre-empts that fetch alone and opens no yield window (Q-REPO-604): only a client fetch that waits for a slot raises `mirror_yield`.
The upstream sees two requests then, and the upstream log a `flight_role` `mirror` whose `error` says that a client took it over, before the
client's `waiter` or `follower`; what the cut one costs is in R-REPO-026, and its replica logs `a background fetch was cut` with it.
A flight pre-empted or abandoned while `Acquire` is on its way ends there in `lead`, counts no bypass and fetches nothing; `Acquire`
gave back a key its `SET` took meanwhile (Q-REPO-618), so the client's own flight acquires at once.

| Where the background fetch runs | The client's request | Code |
|---|---|---|
| this replica | joins the flight and takes over the leader's running background fetch (`flight.bg`); a cut flight ends with `own: ErrPreempted`, so the client leads the next round | `preemptFlight`, `takeOver`, `runFlight` |
| another replica | finds the lock held, reads its token's mark `.bg`, raises `flight_takeover` with the flight's key, marked `.from=<n>`, `.held`, `.part` or `.staged` by what a fetch of the client's own would send it early (`clientOf`, `takeoverPayload`), before `Wait` (once a second per flight and kind of mark), and at each look at the lock what the holder does not know yet (`tellsMore`, over `flight.asks`); the holder looks the key up in its flights and takes that fetch over; a cut one releases `failed` | `acquireFlight` (`AcquireBackground`), `raiseTakeover` (`kv.FlightLock.Marks`), `onTakeover` |

A background fetch past its exchange has left `slots.runs` (`exchanged`), so neither path pre-empts it and the client waits for its commit (H-2927).
Both paths end in `Engine.takeOver` of [takeover.go](../../internal/proxy/takeover.go), which cuts the fetch or lets the client wait (Q-REPO-731, Q-REPO-733):

| Step | Code |
|---|---|
| the body of an artifact is counted, a background one's from its request on, a client's from its first byte on where it holds the lock | `fetcher.measure`, `transfer.add` |
| what is left at the pace of the last second, and the time to store the file, within `takeoverGrace` (2 s)? | `almostDone`, `transfer.left`, `settling.estimate` |
| is the client held (`client.held`): by its request, by the fetch (`transfer.holdsClient`: no length, or a stage that reaches past the first byte the client asks for), or because `transfer.stages` decides whether its own fetch would send it a byte early? A timer looks at the fetch and again as long as it moves; no read answered for 2 s cuts it with `errStalled` | `watch`, `moving`, `transfer.silence` |
| was the background fetch of the file, a staged one or one without an answer yet, taken over within `proxy.fetch_wait_timeout_seconds`? Then every client waits as a held one; one whose answer says that the file is spooled is cut at the next look | `takenBefore`, `takenOver`, `waitedFor`, `watch` |
| neither: `slots.preemptRun` with the cause `errTakenOver` | `takeOver` |
| almost done: a timer that cuts it with `errOverdue` when its exchange has not ended by then, and the lock's expiry at `takeoverLockTTL` (1 s) | `takeOver`, `kv.FlightHold.Shorten` |
| the fetch is awaited from then on: no slot shortage and no end of its pass ends it | `flight.awaited` |
| a waiter of another replica whose `proxy.fetch_wait_timeout_seconds` is over looks at the entry, asks again and waits on for an artifact while a background holder's lock is marked | `Engine.waitsOn` |
| the flight's end stops the timer and counts the outcome; a commit teaches the time to store where the fetch wrote to no client's stream and no caller's rate paced it | `endTakeover`, `fetcher.settled` |

A client that asks for a part behind the stage is not held, since its own fetch continues the stage and gives it the window (Q-REPO-166280); `streamsTo` therefore asks for a stream itself: a second fetch beside another replica's begins at the file's start and brings a part no sooner.
A background fetch offers its file to nobody: with Compose the loss stays one spooled file fetched again, and a client of the whole file that meets a staged part waits for the commit.
A flight takes a background fetch over only where the request that leads it has a free place among the fetch slots and room for a part on its share of the spool (`mayTakeOver`, `Spool.PartFits`): the fetch that follows is that request's own. The mark names what all its waiting clients would get (`takesOver`).

A client's fetch that will outlast that bound says so, and a whole download on another replica fetches beside it (Q-REPO-85320, [beside.go](../../internal/proxy/beside.go));
a part far into the file follows it while it moves unpaced (Q-REPO-142110, [farpart.go](../../internal/proxy/farpart.go)). The lock's two marks: `.watched`, set once, says that the fetch goes on; `.free` behind it, set and taken back, that it moves and nothing of its own request paces it.
The lock's marks are read together, by one `kv.FlightLock.Marks` for each look.

| Side | Step | Code |
|---|---|---|
| holder | after 250 ms of an announced body, then every 0.5 s: does the rest at the last second's pace, with the storing, outlast the bound, or is the upstream silent? Then the lock is marked, once | `announceLong`, `outlasts` (`transfer.eta`, `settling.whole`), `Engine.shorten` |
| holder | with each of those looks, until the flight ends: has the upstream kept no read waiting for 2 s (a fetch that stores is not silent), and does neither the client nor the caller's rate pace the fetch? | `Engine.follow` (`moving`, `transfer.isPaced`, which asks `fetcher.pacedNow`), `kv.FlightHold.Follow` |
| waiter | counts the clients of its flight that would read a fetch of their own from the first byte, and those that are no part far into the file | `Engine.counts`: `flight.streams` (`streamsTo`), `flight.near` (`farPart`) |
| waiter | looks at the mark when the wait begins and every 2 s; with such a client and no background holder it ends the wait, repeats the checks and fetches (`holder_long`); the fetch asks for no stage (`reqState.beside`, `fetcher.resume`) | `lookBeside`, `errBeside`, `waitOnce` |
| waiter | at the bound's end, with parts far into the file alone and `.free` on the lock, it looks at the entry, renews the bound and waits on; its look ends that wait when the mark is gone or another request joined (`errFollowed`), and `lead` fetches (`wait_timeout`) | `waitsOn`, `unfollowed`, `lookBeside` |
| waiter | every other flight keeps the bound | `lead` |

`errTakenOver`, `errOverdue` and `errStalled` are `ErrPreempted` to `errors.Is`: only the log tells them apart.
Only the item a slot was taken for leads in the background (`slotLeader`): a discovery document resolved under the slot is led like a client's.
A `context.Canceled` in the result of a flight, or of `fetchDirect` (the fetch outside a flight), while the engine is quiesced is the
shutdown, whichever step saw it first (the entry read, the circuit check, the wait for a holder): `quiesced` turns it into a
`shutting_down` error (a deadline is left as it is), because a raw cancellation reads as a failure of the item to a mirror pass
(docs/developer/mirror.md, "The shutdown"). `detached` cancels at once when the engine is already quiesced, and `Fill` does not repeat
a client's flight that failed with `shutting_down`.
`flight_role` is defined in Q-REPO-92.

**Who ended a request.** `ownEnd` ([classify.go](../../internal/proxy/classify.go)) is the one place that decides it, before the error is read
(R-REPO-029, Q-REPO-53350, Q-REPO-53360). It asks the context the engine was *called* with, so a caller may end its context as it likes.

| What happened | Failure | Circuit |
|---|---|---|
| The body was idle for `readTimeoutMs`, or the caller's context is alive | `classifyTransport`: the upstream's or the connection's | as in the table of R-REPO-029 |
| The engine is quiesced | `shutting_down` | no |
| The caller's context ended, by whatever cause | `unavailable`, with that cause as the error's cause; no failed download is recorded | no |

A new path to the upstream passes `transportFailure` or `classifyError` the context it was given, never one it derived with a bound of the
engine's: a probe passes its caller's and not the one with the probe's time, the token handshake passes the engine's own.

A client gets the file while it arrives when the request is a `GET` and `fillHeld` says no: no `HoldFill` (a strict malware
gate or a signature gate, set by the host; a provisional vulnerability verdict, set by `Artifact` from `GateMiss`, R-VULN-015; `unstoredMiss` then makes `BodyGate` ask the gate again for a body the object store did not take), no fill hook for the path that does not stream it (`inspectedHeld`: a `FillInspector` path without
`StreamedFill`), and an announced length longer than the withheld tail (64 KiB). How depends on where the bytes go:

| The fill | The leader | A follower | Who paces the fetch |
|---|---|---|---|
| spooled | reads the arriving file (below) | the same | the upstream, within the caller's figure |
| staged (`fetcher.stages`) | reads the window, which waits for it (`fetcher.ledWindow`, `blob.Leader`); where its caller's part of the spool has no room for one, or only the stored file answers it, the fetch writes to it (`fetcher.tees`, `stream`); one that asked for a part, or leads a continued fill, reads the window as a follower | reads the window (`fetcher.offerWindow`), or waits for the stored entry where that has let it go | the upstream; the leader beyond a window, or without one ([H-5145](../spec/repositories-and-proxy.md#h-5145--the-first-client-of-a-staged-fill-above-the-window-paces-it)) |

A pass-through ([passthrough.go](../../internal/proxy/passthrough.go)) writes to its one client through the same `stream`, at that client's pace, or, once it
lies whole in the spool, without a fetch slot (`passSpooled`, as `replay` does where the object store is unavailable or full). What a client paces is bounded by its
caller's part of the slots ([caller_slots.go](../../internal/proxy/caller_slots.go)).
`fetcher.slowedByLeader` keeps a transfer its client slowed from counting toward the circuit (`bodyFailure`, Q-REPO-31370); `fetcher.pacedNow`
says that its leader paces it now. Everything else is served from the
stored entry like a waiter, with every header of a stored answer. A streamed answer carries the headers the host names in `Request.Headers`
(`Accept-Ranges`, `Cache-Control`), not the validators but `streamedETag` (Q-NUGET-86, Q-BAS-588). Before the last 64 KiB leave:

| Step | Where | A refusal |
|---|---|---|
| the announced digests | `verify` in `artifactBody` | `integrityMismatch`, the stream cut |
| the format's hook of a streamed path | `InspectFill` in `artifactBody` | `fillRefused`, the stream cut |
| the gate of the body's digest | `Request.BodyGate` in `tailAtVerification` (Q-REPO-726) | the gate's error, the stream cut; the body is still stored |
| the commit, unless the address fixes the digest (`DigestAddressed` above: the tail then leaves in `tailAtVerification`) | `items.Commit`, then `finishTail` | the flight's error, the stream cut |

**The readers of an arriving file.** The host sets `Request.Arriving` for a request that the facts before the last byte can answer
([formathost/arriving.go](../../internal/formathost/arriving.go), `edge.AsksArriving`); the engine calls its `Serve` with the file.

```mermaid
sequenceDiagram
  participant F as the fetch (fetcher.artifact)
  participant A as flight.arriving
  participant R as a reader (awaitReading)
  F->>A: arrives: the spool's Arrival or a staged file's Window, media type, digest
  A-->>R: arrived closes, Retain on the reader's share of the spool (for the leader in arrives)
  F->>A: bytes, as the spool writes them
  A-->>R: every byte before the last 64 KiB
  alt checked and stored (or tailFree before the commit)
    F->>A: Window.End once stored, then release
    R->>R: its own BodyGate
    A-->>R: the last 64 KiB
    opt the window let the reader go (ErrPassed) or ended (ErrEnded)
      R->>R: settled, then Blobs.Open(digest, range)
    end
  else refused, failed, lost
    F->>A: end without release
    A-->>R: errWithheld
  end
  R->>A: Release: the last one lets the spool file go
  opt withheld or refused by the gate
    F-->>R: the flight ends (holdCut)
    R->>R: cut, or the flight's result when nothing was written
  end
```

`arrivingReader.open` keeps the byte it waited for and `WriteTo` writes it first: a window or an arrival whose body failed gives back
nothing, what had arrived before included, so a second read of that byte could fail behind the status line. What was written, by a
reader or by the leader's `stream`, is flushed before the handler cuts (`flushTo`), since the server drops what it still buffers.

`offers` says no for a background fetch, a held fill and the refill of a lost item. A staged fill offers a `blob.Window`
([window.go](../../internal/blob/window.go)), a ring of `proxy.staged_fills.read_window` bytes that the body reaches before the leader's
stream (`bodySink`). It starts behind the staged bytes of a continued fill, and there is none where the spool gives no room. A reader it has
let go gets `blob.ErrPassed`: before its first byte it falls back to the flight's result, after it `goOn` lets the window go, waits for
`settle` (not for `release`, which can come before the commit) and reads the blob of the fetch's own digest. `artifactBody` ends the window
once the file is stored, and a reader inside it goes the same way with `blob.ErrEnded`, which `windowReader` counts as `read`. `End` stands
before `release`: a reader that waits for the last 64 KiB wakes on `release`, and would else have them from the window or the blob as the
goroutines run. A file that is released and not stored keeps its window for the readers inside. A
reader that has written nothing falls back to the flight's result, so a short fill shows no change; so does one whose share of the spool
the file would pass (Q-STOR-21380). A fetch refused for its caller's share ends as step 9a's refusal does: `reqState.share` for its
leader, an outcome of the leader's own for the flight, so whoever joined fetches for itself (`fetcher.shareHeld`). Both hold for the
discovery document a fetch needs first: a copy `withStatus` makes of a `limits.BudgetError` stays one, and `run` asks `isBudget`. `release` and `end` are the only two
ends: a new way out of `fetcher.artifact` needs neither, since `end` is deferred. A reader learns of a refusal before the flight has left the
engine's table, so `holdCut` waits for the flight before the handler cuts: the client's next request leads a flight of its own.

A new place that refuses what the upstream sent ends with `fetcher.refuse`, also where `AcceptResponse` read of the body;
before a byte of it was read, with `clientFailure` alone (`admitBody`). `accept` hashes from the first byte, so a refusal knows whether the
same bytes were refused before, and keeps the transfer's own failure, which `admitBody` judges in place of what the format says of it. A format whose `AcceptResponse` finds that the upstream has the document under another name returns an error that wraps
`errs.ErrUpstreamMoved`: `admitBody` stores nothing and counts no failure, `metadataAnswer` does not fall back to the stored copy, and
`mapFill` and `mapGate` of [mirror_host.go](../../internal/formathost/mirror_host.go) end the package of a pass (R-REPO-029, R-REPO-039). The class `Describe` gives the refusal decides whether it is remembered at once: give `content_refused` or `bound` only
to what the bytes alone decide.

`stream.finish` is idempotent, so the tail goes out once. With the object store unavailable or full a body that was held back (a hook, or a body within
the tail) is replayed from the spool once verified and passed by `BodyGate` (`fetcher.replay`). A failure after the status line is
`panic(http.ErrAbortHandler)` in the handler goroutine, which the format dispatcher lets through: the client has the announced length and
less than the body (measured by `TestR_REPO_041_AStreamedFillACheckRefusesReachesItsClientCut`). The stream is the request's, not the
flight's: `detach` ends its share before the handler returns. Per format, what is held and what streams:
[remote-repositories.md](../security/remote-repositories.md#what-the-first-client-receives-before-the-checks-end).

### State per replica (R-ARCH-032, R-REPO-049)

| State | Registered as | Kept fresh by |
|---|---|---|
| circuit and gone documents of a repository | cache `proxy_upstream_state`, area `upstream_state` | a change reloads the repository in the background; the writer takes the state from `RETURNING` |
| negative L1 | cache `proxy_negative_l1` (`proxy.negative_l1_entries`) | nothing: readers validate window and invalidations |
| remembered refusals | cache `proxy_refusals` (4,096 notes, 5 minutes) | nothing: readers validate the period, `config_version`, the announced digests and invalidations |
| index sets an upstream lacks, of the shadowing check ([formathost/name_indexes.go](../../internal/formathost/name_indexes.go)) | cache `name_index_absent` (12,288 notes, one per missing file and one per set refused with the proof, at most 24 hours) | nothing: a note carries its end, and its key the remote's `config_version` |
| index sets of the shadowing check that were asked for and not settled ([formathost/name_indexes.go](../../internal/formathost/name_indexes.go)) | cache `name_index_doubt` (4,096 notes, at most a minute) | nothing: a note carries its end, and its key the remote's `config_version` |
| folders of a Conda or an Alpine remote the upstream catalogue found refused or missing ([formathost/folder_notes.go](../../internal/formathost/folder_notes.go), Q-CUR-18550) | cache `catalogue_folder_notes` (4,096 notes, at most 24 hours) | nothing: a note carries its end, and its key the remote's `config_version` |
| forms of an index an upstream refuses while it serves another, of Conda and Alpine remotes ([formats/refused_forms.go](../../internal/formats/refused_forms.go)) | plain field `refused` of the format (`RefusedForms`, 4,096 notes, at most `notFoundTtlSeconds`) | nothing: a note carries its end, and its key the remote's `serving_version` |
| bytes of metadata by digest | cache `proxy_metadata_bytes` (`proxy.metadata_cache_bytes`) | nothing: content-addressed |
| answers of pass-through queries | cache `proxy_query_results` (`proxy.query_cache_bytes`, 8 MiB; entries live at most the period of the call and one hour), area `repo_config` | the key carries `config_version`, so a change of the repository drops its entries of older versions only (`repository.ChangeEviction`), a delivery rule's change, which leaves the version, none, a deletion all of them, a payload that carries no version is unreadable and flushes the cache, and the poll's second application of a change keeps what was fetched after the first; a fetched answer is stored with `Cache.Set`, without the fill rule's epoch check ([Q-NUGET-94](../spec/formats/nuget.md#q-nuget-94--a-forwarded-answer-fetched-under-the-remotes-current-configuration-outlives-both-applications-of-a-change)) |
| flights, query calls, probe slots, fetch slots, the running background fetches, the yield windows of `mirror_yield` and the circuits of the queries | plain fields of the engine | end with the process |
| the metadata uses noted since the last flush | plain field `uses`, write-only | flushed every minute and at shutdown (step 6); a crash loses one batch |

### The fill

A metadata document: `PrepareFill` (outside any transaction), then `blob.Commit` with a link function that locks the entry, runs
`OnFill`, upserts the entry (the newer `fetched_at` wins unless `OnFill` answered `FillReplaceStored`, Q-REPO-120), records the URL map only when this fill's document was stored (Q-REPO-119)
and writes the populate event. Document and artifact alike store the address of the answer and whether the remote's upstream is a preset of
its format, the address asked on that preset's host or one it names, and the remote without a credential of its own
(`fetchedFrom`, `presetReaches`, `Client.SendsCredential`, asked of `Options.Catalog`, [Q-CUR-93310](../spec/remote-curation.md#q-cur-93310--whether-every-reader-may-be-told-a-files-address-is-decided-at-the-fetch-and-stored-with-the-file)).
The engine sends no `metadata_changed` signal: the format's `OnFill` does, with the package it stored
(Q-REPO-116). An artifact: `items.Commit` (origin `fill`, `MayOverwrite`) with an `Extra` that locks the entry, refuses another digest
(`proxy.upstream_digest_changed`), inserts the entry and writes the populate and `artifact.cached` events. No transaction is open during a
transfer, a wait or an extension.

A document's entry names the `remote.url` it was asked at (`remote_url`, R-REPO-027, Q-REPO-206370). `getEntry` and `documentEntries` compare
it with the remote's in one place (`entry.asked`); an entry of another address is `moved`, with a `TTL` of at most 0. A mark of another
address (`gone_remote_url`) is none there: `GoneAt` is set only where the remote's own address answered 404 or 410.

| Place | What it does with a moved entry |
|---|---|
| `fresh`, `storedStatus`, `pageState` | expired; a current page only where this address answered that it has the document no longer |
| `fetcher.request`, `appendTail` | asked for whole: no validators, no tail |
| `recheck` | no flight's answer to a waiter, which fetches |
| `mayServeStale` | served while the address cannot be asked, within `cache.maxStaleSeconds`; without that bound only once this address answered 404 or 410 |
| `discover`, the format host's `discovery`, `passUpstream.document` | not bound (`DiscoveryRefused`): the fetch, the query or the pass fails as the upstream's, a probe is undetermined; `Engine.Query` answers `ErrOffline` where the refusal's cause is `errUnasked` and the query may not contact the upstream |
| `catalogueUpstream.held` | a discovery document counts as not stored and is read from the address, unstored |
| a format that reads a discovery document itself in a request (Terraform's `addressedDiscovery`) | by `formats.RemoteDocument.OfAnotherAddress`, the same refusal |
| `fillLink` (`standing`) | of two addresses' answers the one of the address the repository has now stands; it reads that address once, unlocked, where the two differ |
| `fillDocument`, `notModified` | read back after the exchange: answered as a stale copy (`ofAsked`), so `EnsureCurrent` says `Unknown` |
| `goneDocument`, `EntryState` | a mark counts where its `gone_remote_url` is the repository's address; the gone set of `repoState` holds the address beside the variant |
| `documentFirst` | `Document.NotStored`: a file the document alone could name is refused as not stored; `Document.unasked`: a file the document alone could name is answered as a failure of the upstream |
| `ProxyMetadataRenew` | renews an entry of the asked address; one that `Unchanged` compared by digest becomes one of it; a mark of another address stays |
| `ProxyMetadataMarkGone`, `versionsDeleted` | by `validated_at`: only the entry the fetch had read; the mark takes the asked address and replaces none of the address the repository has now |

`ViewRefresher` ([view_refresh.go](../../internal/formathost/view_refresh.go)) only asks whether the discovery document is stored; its
fetch goes through `discover`.

An artifact above `storage.uploads.part_size` (or of unknown length) is staged when the engine has a `Stager` and no fill hook reads its
body (`StagedFill`): `admitBody` skips the spool's admission, `ingest` hands the body to `uploads.Service.StageFill`, which writes it part by
part into a session of `origin` `fill`, and the checks above run on its digests (`blob.Hashed`). `commitStaged` then finalizes the session
with the item commit as its `CommitFunc`; a deferred `Fill.Close` aborts it on every other path, but for a cut: `StageFill` then answers
a `CutError` and leaves the row with its parts, which the next fill of the path continues, not a fetch beside a running one ([resume.go](../../internal/proxy/resume.go)). A fill of at most one part comes back
spooled and takes the path above. `inStagedRoom` holds the fill's room and gives it back when the fill ends, however it ends:

| Room | An announced length | An unknown one |
|---|---|---|
| the staged bytes, within `proxy.staged_fills.max_bytes` and its caller's share of it (the subject of `f.charge`) | the whole length, before the first byte | `FillOptions.Room`, asked for two parts when the body goes on behind the first and for one more before each further part; its `*stagedRefusal` comes back through `bodyFailure` to `stagedRefused` |
| one part on the caller's share of the spool (`Request.spoolKey`, `blob.PartHold`), none for a stage that holds every byte | `Spool.HoldPart`, before the first byte; refused, the fetch ends in `shareHeld` | `FillOptions.Caller` counts the first part as a spooled body; `Spool.KeepPart` at the first call of `Room` |

The steps of a client's fetch of such a file (`fetcher.run`, `inSlot`): the discovery document, step 9a, the stage of a cut fill and the wait
for its claim, the slot, the circuit, the claim of the stage, the request, whose address is read under the slot.

```mermaid
flowchart LR
  A["admitBody"] --> S{"stages?"}
  S -- no --> P["spool whole"] --> V["verify, hook"] --> C["items.Commit"]
  S -- yes --> G["StageFill: parts"] --> V2["verify, hook on digests"] --> CS["commitStaged: finalize, items.Commit"]
```

### Lost content (R-STOR-027, Q-REPO-202 to Q-REPO-204)

A cached item whose object is gone from the store, or failed verification, is a cache miss. How the engine tells:

- **The mark.** `blob.Store.Open` marks the blob `missing` when the store answers "no such object", and looks once more after the mark so that a
  concurrent repair stays (Q-STOR-151, [blob-store.md](blob-store.md)). From then on the item lookup (`GetLiveItem`, `items.Item.ContentStatus`) and
  the entry lookup (`ProxyEntryGet`, `entry.ContentStatus`) carry the status in the statement they make anyway: `hitOf` classifies an artifact
  `hitDamaged`, `entry.Damaged` a document. A `missing` one is looked for in the store again first, at most once per blob and 30 s across
  replicas (`classify` through `items.Store.Usable`, `metadata` through `blob.Store.RecheckMissing`, Q-STOR-153): an object that is back is a hit
  again and costs no upstream fetch. The engine of a `View` asks no store. `recheck` does not count a damaged entry as stored, and `fetcher.request` sends no validators for a
  damaged document (a `304` would renew an entry without bytes).
- **The first read.** A hit is served before anything knows: `edge.ServeItem` returns the error of the open unwritten, `Artifact` sees
  `items.ContentLost`, reads the item again and fills it when it is marked (served once more when it reads ok: another request filled it).
  A document is read by the format after `Metadata` returned: `storedDocument` wraps `Bytes` and `Open`, and a lost object fills the document
  again once for the request as it came (`refill`), served only when the upstream's copy has the digest the request read (Q-REPO-203); a stream
  that breaks after its first byte is not filled again. What such a read answers is marked as the request's own (`errs.Own` of
  [own.go](../../internal/errs/own.go): every error of `refill`, and a loss or damage of `storedObjectError` and `storedBytesError`), so the
  formats' joined loads do not hand it to another caller (Q-ARCH-1360); any other error of the store is not. The fill's
  own documents (`document`) do not refill; their loss is the `503` and the mark makes the next request fill.
- **The fill.** An ordinary one, through `collapse` (one flight per cluster). The commit of the same content writes the object again (the commit
  protocol's repair, R-STOR-005). An artifact keeps its recorded digest: `artifactEntry` refuses another one (`proxy.upstream_digest_changed`) and the
  answer is the `503`. Nothing streams to the leader's client during an artifact's refill, so every outcome is a clean answer.
- **The backoff** (Q-REPO-205). A fill that commits and leaves the item lost (the recorded digest kept; a format that kept the stored document, which
  `fetcher.metadata` reports as `flightResult.unrepaired`) calls `noteUnrepaired`: for `unrepairedBackoff` (5 minutes) `backedOff` makes
  `refillArtifact`, `Fill` and `beforeFetch` answer `unrepairedError` (`503`, the rest of the 5 minutes as `Retry-After`) without a fetch. The map is
  the replica's (`Engine.unrepaired`, bounded like `throttled`). The flight is released stored; `waitOnce` answers a request that found the item lost
  (`reqState.lost`), waited for that flight and finds it lost still (`reqState.sawLost`, set by `recheck`) the same way, so a waiter on another replica
  does not fetch it again. `digestChanged` writes `proxy.upstream_digest_changed` once an hour per item and pair of digests on a replica.
- **The answer.** A client's request that cannot fill (cache view, `only-if-cached`, offline, circuit, negative entry, populate check, upstream failure)
  gets `503 content_unavailable` with `Retry-After` (the cause's, else 30 s) and a detail that names why: `lostContent`; `lostOr` keeps the miss's own
  answer for a mirror's pass and for an item that is not lost. A lost document beside a negative entry answers the `503` too (`beforeFetch`). `Cached`
  answers a lost item with a `503` that `IsLost` recognises (Q-REPO-205): `formathost`'s remote request path and the mirror's `Fill` take it as a
  miss and fill, the explanation as not cached, and the cache tier of [internal/virtual](../../internal/virtual/artifact.go) as the member's
  transient failure, as it takes a `content_unavailable` of a remote member's hit before the first byte (Q-REPO-204): the walk goes on, and the `503`
  is the answer when no member serves the item, also for a caller who may not fill the member. A pass that joined a client's flight reads a lost
  item again (`filled`): still lost is a failure, never Present.
- **The format's gate** (`lostGate` of [formathost/remote.go](../../internal/formathost/remote.go)). `BeforeArtifact` asks `Remote().Cached` whether the
  file is stored. In the gate of a fetch, a client's or a pass's, `Cached` answers the lost file itself as not stored, so the format reads the
  documents that name its digest. A gate that fails for a client's lost file answers the `503`, which says so where the upstream no longer lists
  the file, or the caller's `429` (`errs.LostUnfilled`). A handler that asks `Cached` outside that gate meets the `503` and treats it as a file
  that is not stored (`serveVSIX` of VSX, `fetchManifest` of Conan, `distVersion` of Composer, `shardBytes` of Conda). A handler that answers a
  stored file's digest or checksum answers the `503`.
- **The log.** `noteDamaged`: repository, path, digest and status, once a minute per item and replica. The blob store logs the digest and counts
  `quader_storage_blobs_damaged_total{status="missing"}`, which `QuaderBlobMissing` reads.

### A probe starts the download

A request that names exactly one version or file of a remote without fetching its content (R-REPO-065, W-25) runs this path:

```text
format handler (a declared probe, answered with success; remote or virtual)
  └─ rq.Host.Remote().Probed(ctx, rq, formats.Probe{Name, Version, Files, Document, Digest, Download, Held})   returns at once
       formathost/probe.go  precheck: remote, not disabled, stores artifacts, downloadOnProbe (not for a Download or a Held),
                            may contact the upstream, request mode normal
                            (a virtual repository: enabled, a resolver, request mode normal)
       └─ goroutine (at most 16 per replica, 10 s each)                                               decideFor
            virtual only: servingMember ─ Resolver.Plan for the first file ─ a local member holds it: local
            ─ the first remote member whose cache holds it ─ else the first fillable member whose gate (CacheView) announces it,
            else the first the gate does not refuse ─ rq.Member(member) ─ precheck on the member
            decide (on the member's request for a virtual repository)
            patterns and claims per file ─ MayPopulateOn (question) ─ Cached per file until one is missing
            ─ Downloads.Queued (a waiting or running row of the version; the bound of waiting rows)
            ─ limits.Charge.AdmitProbe (step 9a of the probe's caller, counted nowhere; the ticket of its class's ceiling);
              for a Held AdmitHeld (the same, one upstream request of the caller counted; given back when no row was made)
            ─ Downloads.AddProbe (a row of origin probe, with that ticket and the Download mark)
row of remote_download, started by queue.Service (remotecuration/queue)        app/wire_remote_downloads.go
job remote-download (queue downloads, one attempt, exclusive per row)
  └─ MirrorHost.RunDownload                                                       formathost/background_download.go
       limits.Engine.Resume(ticket) ─ the pass upstream with the charge and the populate of system:background-download
       ─ the row's probe, else formats.VersionProber.VersionProbe (the step plan)
       ─ RemoteAdapter.ProbeContent (OCI reads the manifests through u.Artifact) ─ fillPath per file, in the window,
         at most 10,000 files and limits.maxArtifactBytes in sum ─ MarkBackgroundDownloaded on the probe's document
  └─ queue.Service.Finish: the row's state, counters and failure (proxy.Describe), the next rows of the repository
```

- **A held read** (Q-REPO-8570) is the one caller of `Probed` that answered with a refusal: OCI's `bringHeldTag` and `bringHeldDigest` hand it
  over when `errs.AwaitsScan` says that a scan ends the refusal, a digest the cache does not hold only once `FetchOwn` has stored it and
  the gate still refuses it (`heldDigest`, Q-OCI-70660).
- **The charge.** `proxy.Request.Charge` carries the resumed charge into `fetcher.run`, which calls `Charge.Exchange` instead of step 9a: the
  first exchange was counted at the decision, every further one at the flush ([usage-and-limits.md](usage-and-limits.md), Q-LIM-54).
- **The patterns.** `MirrorHost.fillPath` refuses a file the repository's patterns do not admit (`mirror.RefusedPatterns`), for passes and
  background downloads alike (Q-REPO-365).
- **The listing.** A completed download whose probe was answered from a metadata entry sets `remote_cache_entries.background_sha256` to the
  digest the entry held (`ProxyMarkBackgroundDownloaded`); the view `oci_remote_tags` lists such a tag (migration 00083, R-API-081).
- **Through a virtual repository** (Q-REPO-367). The decision runs on the request derived for the member (`Request.Member`), so the member's
  settings decide and the job is the member's; the charge in the context is the probe's, whose place and budget key stage 7 resolved at
  the virtual repository, and `Charge.StartBackground(memberID)` counts the member's ceiling and records the usage at the member. The
  member search asks no upstream: the gate runs on a copy of the member request with `CacheView` set.
- **The queue.** Since the download queue (remote-curation.md R-CUR-013) a probe's download is a row of `remote_download`, run like every
  row of it; the developer page [remote-curation.md](remote-curation.md#r4--downloads-ahead-and-the-queue) has the queue, its run and its
  failures. A failure of an exchange carries its words as the cause of the engine's error (`proxy.Exchange`, [failure.go](../../internal/proxy/failure.go));
  `proxy.Describe` maps any error of a fill to the class, the step and the code of R-CUR-011, and the leader of a client's flight records
  its failure through `Options.ClientFailures` (Q-CUR-84). A copy's failed fetch is described by it too, under an attempt log of its own
  ([files.md](files.md#copy-and-move), Q-STOR-21860).
- **The attempt's record** (R-CUR-034, Q-CUR-311). [attemptlog.go](../../internal/proxy/attemptlog.go) keeps the last answer of the
  upstream an attempt saw: method, address without query, status, content type (at most 100 bytes), the bytes read and announced, the
  time, the host that answered, and whether the body was read whole. It never keeps a header, a cookie, a token or a body. The three
  places that read an answer (`sendOnce` of [fetch.go](../../internal/proxy/fetch.go), `Engine.Get`, `Engine.Exchange`) call
  `recordAnswer`, which wraps the body to count it. The record is a value of the context (`WithAttemptLog`): a job's run installs it
  (`RunDownload`, the bulk's `expand` through `Attempts.Attempt`), and `Engine.fetch` installs one where none is; a flight's detached
  context keeps it. `Begin` starts a new file, so an earlier file's answer never classifies a later failure; the first `Begin` keeps the
  plan's last answer, and a failure keeps both as its `exchanges` with the run's trace (R-CUR-035). A client's fetch begins its record at
  once, so its answer is the file's, and a document its `PrepareFill` refuses is its failure. An answer the engine has to cut after its first bytes ends in
  `http.ErrAbortHandler`, which says nothing: `cutBy` notes the reason just before, and `AttemptLog.Cut` gives it to a caller inside the
  process that runs a route, a copy's fetch. A stored document past its period that is answered for want of a renewal is no error either:
  `unrenewed` notes why where `metadata` and `metadataAnswer` decide it, and `AttemptLog.Unrenewed` gives it to a copy that needs the
  document renewed (Q-PYPI-7170); nor is an artifact the object store did not take, which its reader got whole: `AttemptLog.Unstored` gives a
  copy the store's error (`notKept`, R-STOR-019); `Sent` says whether a request went out. `Describe(ctx, err)` reads
  it: a format's unspecific code (`upstream_error`, `upstream_failed`, an error of no shape of Quader's) after a success read whole is
  `upstream_invalid` at `parse`, after any other answer the class of its status. A bound marked with `errs.WithBound` anywhere in the
  cause chain is `bound`, side `quader`, whatever code a wrapper gave it; a refusal of a reader's anywhere in the chain (`errs.RefusalOf`: `content_refused`, a mark
  `errs.WithOwnRule`, or an error of the kind Invalid or Unprocessable below the wrapper's) is `content_refused` with the reader's own
  sentence, unless the wrapper's code has a class of its own (`refusedByReader`,
  [Q-CUR-46470](../spec/remote-curation.md#q-cur-46470--what-a-reader-of-quaders-refuses-is-quaders-refusal-whatever-its-wrapper-says)).
  Each format marks its own bounds where it decides them
  ([formats.md](formats.md#how-to-add-a-format), Q-CUR-317), the shared readers theirs; every key says who raises it (Q-CUR-27530), and a reader that words a bound itself asks `errs.BoundIs` for the one it means. Every code
  raised with an upstream kind has a row of `codeRows`; `TestR_CUR_034_EveryUpstreamCodeHasItsClass` reads the syntax trees of the formats and the engine and fails a code
  without one. `Failure.Recourse` decides the retry (`settle` and the bulk's expansion in the queue, Q-CUR-312).
- **Metrics.** `quader_remote_downloads_total{repo,origin,outcome}` with the origin `probe` for the decisions (`ProbeCounter`, the queue's
  metrics); `local` is a probe through a virtual repository whose local member holds the version.
- **Tests.** The format's probes: `TestR_REPO_065_*` in each format's `probe_test.go`, with `formattest.MemRemote.ProbesSeen`; the table of every
  format in [all_test.go](../../internal/formats/all/all_test.go), and that every format with the class `remote` has its probe tests in
  [checklist_test.go](../../internal/formats/all/checklist_test.go); the charge in [background_test.go](../../internal/limits/background_test.go);
  the whole path against the OCI stub in [probe_test.go](../../test/integration/ociremote/probe_test.go) (a replica of the role `all`, which runs
  the row's job, and the row of origin probe with its counters); the member search in [probe_test.go](../../internal/formathost/probe_test.go); through a virtual repository against the stubs in
  [probe_virtual_test.go](../../test/integration/ociremote/probe_virtual_test.go) and
  [remote_probe_virtual_test.go](../../test/integration/npm/remote_probe_virtual_test.go).
- **Why NuGet, Ansible Galaxy and Debian through a virtual repository have unit tests only.** What a format adds there is which of its
  answers through the virtual repository is a probe and which files it names: `TestR_REPO_065_WhatAProbeOf…IsThroughAVirtualRepository`
  in each format's `probe_test.go` (OCI's tells it on the request of the remote member whose answer the walk served, the others on the
  virtual repository's). What follows, the member search and the decision on the member, is shared code: once at the unit tier
  (`TestR_REPO_065_AProbeThroughAVirtualRepositoryIsTheProbeOfTheMemberThatServesIt` in
  [probe_test.go](../../internal/formathost/probe_test.go)) and twice in integration, npm's case for the probe told on the virtual
  repository and OCI's for the one told on the member. A further format adds its unit case, not an integration case.
- **The rules on the background path.** A remote has no include and exclude patterns ([remote-curation.md](../spec/remote-curation.md)
  R-CUR-002). A mirror pass asks only for a name its scope (`remote.mirror.include`) covers and of which the delivery rules deliver a
  version, and fills only a version they deliver (`MirrorHost.Admits`, `admitted` and `mirrorScope` in
  [mirror_host.go](../../internal/formathost/mirror_host.go), held by `TestR_CUR_017_TheMirrorAdmitsWhatItsScopeAndTheRulesAdmit`); a
  probe's background download is a download ahead and is not refused by the rules (R-CUR-014). The integration case
  `TestR_REPO_065_TheSwitchAndTheRulesStopABackgroundDownload` holds the read's own refusal of a blocked image, which never reaches the
  decision.
- **Step 5a, the delivery rules before a fill** (R-REPO-025, R-CUR-003). `remote.request` ([remote.go](../../internal/formathost/remote.go))
  decides the descriptor the format's `Classify` gives the path on the replica's snapshot and sets `proxy.Request.Undelivered`; the engine
  answers it for a document whether or not it is stored ([metadata.go](../../internal/proxy/metadata.go)) and for an artifact that is not
  stored ([artifact.go](../../internal/proxy/artifact.go)). A stored artifact is decided at the serve point, the fourth check of
  `gate.Serve` (`rulesRefusal` in [signature_gate.go](../../internal/formathost/signature_gate.go)). The documents the format's gate reads
  for an artifact are not refused (`artifactFlow`): the artifact decides. A background request and a system read are not refused.
  A file whose facts key's kind carries the version the rules compare (`servefacts.Kind.VersionInFacts`: a Debian pool file and an RPM
  package file, whose names have no epoch) is decided by `UndeliveredFile` ([delivery.go](../../internal/formats/delivery.go)): by its package before
  the fill, by the version the gate's facts name after the gate and before the upstream is asked (`fileUndelivered` of [delivery_file.go](../../internal/formathost/delivery_file.go)), and at the serve
  point by the version the item lookup's facts name: the stored file's version row, which its fill took from its control data (R-DEB-036) or from its row or header (R-RPM-016). What neither
  names is held (`holdUndecided`) and decided there; where the request stores nothing (`reads`) it is a 404 at once.
  A file whose version only its stored row says (`PathInfo.VersionInRow`, a Composer archive under a hash) is decided by that version:
  `rowFacts` of [signature_gate.go](../../internal/formathost/signature_gate.go) reads it at the serve point and, for a file whose object is lost,
  before it is fetched again (`decideStored`); for one that is not stored the format's gate names it in `ServeFacts.RowVersion`. Only a remote
  with delivery rules has the row read.
  A file the rules let pass by a row its bytes are not held to (`Request.Held`) waits for the stored one too (`waitsForFile`).

### Wiring

[wire_proxy_engine.go](../../internal/app/wire_proxy_engine.go) is the area `proxy-engine` (a component with `Drain`, `Quiesce` and `Flush`); its
inputs are the upstream clients, the invalidation set, the item store and the replica count. The format host takes it as `Options.Engine`.
The format host of a client listener also takes `Options.Downloads` (the download queue a probe inserts its row into) and
`Options.ProbeMetrics` ([wire_remote_downloads.go](../../internal/app/wire_remote_downloads.go)).

### Binding to the virtual engine

[formathost/virtual_remotes.go](../../internal/formathost/virtual_remotes.go) implements `virtual.Remotes` over the engine (`NewVirtualRemotes`),
and the area `virtual-engine` takes it ([wire_virtual_engine.go](../../internal/app/wire_virtual_engine.go)), as does the virtual engine a
`worker` has over its own engine for the shadowing check of its jobs ([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)). Per call it builds the engine's
request for the member (the format's adapter, the kind from the format's classification of the path) with a populate check that answers the
`MayFill` the virtual engine decided; `Engine.Peek` supplies `Negative`, `Offline` and `CircuitOpenFor` of the explanation. A fill made for a
virtual request records its allowed populate event with the grant reason of the caller (the call carries no grant index to name sources).
`Engine.FillRefused(endpoint)` is bound to `virtual.Options.FillRefused`: the virtual engine counts in the engine's
`quader_endpoint_cache_fill_refused_total` the remote members it does not ask for an artifact because the endpoint does not fill caches
(R-EP-019, Q-EP-58); the engine counts its own refusals in `mayFill`.

### Tests

| Tier | Where | Proves |
|---|---|---|
| unit | [proxy_test.go](../../internal/proxy/proxy_test.go) | the URL builder (`%2e%2e`, `a b`), the `Cache-Status` forms, digest policies, the withheld tail, the size limit, the idle timeout, slot shares, the classification table, the negative readers, `withStatus` |
| unit | [staged_bound_test.go](../../internal/proxy/staged_bound_test.go) | R-STOR-118 (Q-STOR-716): with fills that block on a channel, the replica's bound and a caller's share, 503 with `Retry-After`, `spool_busy` for a mirror's pass, 502 above the share; the room back after a stored, a failed and a panicking fill, also through `artifact` with a stager that blocks. Milliseconds, no body |
| unit | [fill_memory_test.go](../../internal/proxy/fill_memory_test.go) | R-ARCH-005 ([Q-ARCH-1566](../spec/architecture.md#q-arch-1566--what-a-remotes-fetch-reads-counts-against-the-replicas-memory)): a format's read refused by the memory guard is 503 `server_busy` for a client, or the stale copy, a wait of 5 s for a background request, and no failed download; nor is a shutdown during its wait. Milliseconds, two bytes |
| unit | [verified_test.go](../../internal/proxy/verified_test.go) | R-REPO-041, Q-ARCH-1381: a fill's commit carries the digests the body was held to (`heldTo`): the announced ones where they bind, none where the policy ignores them or none were announced |
| unit | [held_test.go](../../internal/proxy/held_test.go) | R-REPO-041, Q-NUGET-86: `fillHeld`, a body within the withheld tail is answered from the stored entry and not streamed, a longer one streams unless the format inspects it or the host holds the fill |
| unit | [staged_parts_test.go](../../internal/proxy/staged_parts_test.go) | R-STOR-004, R-STOR-118: the part of a staged fill on its caller's share, refused before a byte of the body and back after a stored, failed, panicking and cut fill; a fill of unknown length and a background one; the wait for a stage's claim holds no slot. 256 KiB bodies, 0.1 s |
| unit | [full_store_test.go](../../internal/proxy/full_store_test.go) | R-REPO-025, R-STOR-036, R-MAL-013: what an object store that is unavailable or full does not take: an artifact, a document, a staged file a part of which is refused, with and without a window (R-STOR-118), a ranged request that waited, a background fill, a body of unknown length, a digest the gate refuses, and a quota that is not the store's. 400 KB bodies, 0.2 s |
| unit | [arriving_test.go](../../internal/proxy/arriving_test.go) | R-REPO-026, R-REPO-041, R-REPO-078, R-MAL-013, R-LIM-006, R-STOR-036: readers of a file whose second half the upstream holds back: parts and wholes, the tail, a refusal, a lost race, the gate, a stalled reader, the bytes charged, what waits, an object store that is down; a first client that takes nothing, leaves, or asks for what only the stored file answers; the next request of a client that was cut; a fetch that fails between the first bytes of an answer and its status line, also of a staged file. 256 KiB bodies, 0.7 s |
| unit | [staged_window_test.go](../../internal/proxy/staged_window_test.go) | R-REPO-026, R-STOR-118: readers of a staged file: a part, a second client, a reader the window passed before and after its first byte (stored, refused, not stored), one that still reads when the file is stored, a caller whose own body needs its share, no window, a continued fill. `Engine.stageFill` takes the stager's place, since only `internal/uploads` makes a `Fill`. 256 KiB bodies, 0.1 s |
| unit | [slowclient_test.go](../../internal/proxy/slowclient_test.go) | R-REPO-025, R-REPO-029: a staged transfer that breaks off after it waited for its client is not counted, one its client did not slow is, on a clock of the test. 256 KiB bodies, 0.05 s |
| unit | [spool_share_test.go](../../internal/proxy/spool_share_test.go) | R-STOR-004: a fetch beyond its caller's share is refused and who joined it fetches on its own; a reader beyond its share is answered from the store; a background fetch counts on nobody; a document falls back to its stored copy. 256 KiB bodies, 0.1 s |
| unit | [edge/arriving_test.go](../../internal/api/edge/arriving_test.go) | R-REPO-026: which requests an arriving file answers, and that it answers them as a stored one |
| integration | [arriving_test.go](../../test/integration/proxy/arriving_test.go) | R-REPO-026 through the format host: a part and a second, whole request while the upstream's body is open. 300 KiB, 0.5 s |
| unit | [provisional_test.go](../../internal/proxy/provisional_test.go) | R-VULN-015 (Q-APK-11880, Q-RPM-20100): a provisional miss sends no byte before the commit and is answered by the serve point, a settled one streams, a remote that passes through holds nothing; a block on the file name's version is left to the serve point and refuses where the body is not stored |
| unit | [remote_test.go](../../internal/formathost/remote_test.go) | mode, settings member, currency of the bridge |
| unit | [virtual_remotes_verify_test.go](../../internal/formathost/virtual_remotes_verify_test.go) | R-REPO-041 through the binding to the virtual engine: the request for a remote member binds the digests where the format binds them for the remote itself (an npm tarball and document), whatever the member's `checksumPolicy`, and a Debian pool file follows the policy, for `Metadata` and `Cached` |
| unit | [caller_slots_test.go](../../internal/proxy/caller_slots_test.go), [slots_spooled_test.go](../../internal/proxy/slots_spooled_test.go) | R-REPO-040, R-REPO-055, R-REPO-078: one caller's part of the slots, its wait and its refusals; another caller's request for the same file or query; a query that panics leaves its key free; no take-over without room; no slot while a spooled file is written to its client. Up to 256 KiB a file, 0.1 s together |
| unit | [slots_order_test.go](../../internal/proxy/slots_order_test.go) | R-REPO-040, R-REPO-055 (Q-REPO-131340): the line's order, what holds nobody back, a slot that meets the end of its request, a contested wait, which waiter takes a background fetch's place |
| unit | [slots_exchange_test.go](../../internal/proxy/slots_exchange_test.go) | R-REPO-040, R-REPO-055 (Q-REPO-235): the repository's share returns when the exchange ends and the replica's slot when the fetch ends, a background fetch past its exchange is not pre-empted by a client or the signal, the counters' invariants through the parts, a hold pre-empted before its exchange changes nothing afterwards |
| unit | [querycircuit_test.go](../../internal/proxy/querycircuit_test.go) | R-ARCH-013, R-REPO-029, R-REPO-040 (Q-REPO-498): a failing search host opens the queries' circuit after five distinct URLs, one repeated URL counts once, the repository's circuit is not written; the probe, the 429, the bound of 100 keys; the query share of a quarter |
| unit | [callerend_test.go](../../internal/proxy/callerend_test.go) | R-REPO-029 (Q-REPO-53350, Q-REPO-53360): a probe and a query whose caller cancels, with a cause or without, or is past its deadline count toward no circuit; a silent upstream and a patient caller count; the table of `ownEnd`; an exchange its caller left and one past its own time |
| unit | [slots_cap_test.go](../../internal/proxy/slots_cap_test.go) | R-REPO-040 (Q-REPO-496): a repository's share is capped at `max(1, limit / 4)` of the replica whatever its budget, and a repository at its cap leaves the other slots to other repositories. A slot test that needs the replica's limit spent takes `fill` holds of repositories of their own, and one that needs a background slot takes it with `takeBackground`, which fails at once instead of waiting forever ([preempt_test.go](../../internal/proxy/preempt_test.go)) |
| unit | [slotwait_test.go](../../internal/outbound/slotwait_test.go) | R-OPS-011: `slot_wait_ms` and `pace_wait_ms` are a remote record's fields (a wait, 0, null) and absent from other purposes |
| unit | [pace_test.go](../../internal/proxy/pace_test.go) | R-REPO-3270 with a clock that a wait moves: who waits, who is refused and what is given back, the background, every way to the upstream within one value, a client that asks in a row, other hosts, a circuit that opens during a wait |
| integration | [pace_test.go](../../test/integration/proxy/pace_test.go) | R-REPO-3270 on the real Valkey: two remotes of one stub share its turns, `detail=stale-pace`, `503 upstream_paced` |
| integration | [slots_commit_test.go](../../test/integration/proxy/slots_commit_test.go) | R-REPO-040, R-REPO-055, R-OPS-011 with a commit held back on purpose (a `commitGate` around the item or blob store): the upstream's share does not wait for the commit of a tarball or a document, the bound of `limits.maxConcurrentFetches` and of `proxy.max_concurrent_fetches` holds with every commit held, a background fill that is storing is not pre-empted, the discovery document under a background slot keeps the item's share, `slot_wait_ms` of a queued fetch |
| unit | [preempt_test.go](../../internal/proxy/preempt_test.go) | R-REPO-055: a client fetch pre-empts the youngest background fetch and takes its slot at once, a joined fetch and a fetch of another repository are left, a waiting client keeps the background from starting, the yield with a fake clock, a fetch that ignores it, the signal, the throttling of the raise; R-REPO-054: the classification of a background answer as a rate limit, a client's staying as it is, the outcomes that are the leader's own, the wait for an open circuit |
| unit | [takeover_test.go](../../internal/proxy/takeover_test.go) | R-REPO-055, R-REPO-078 rule 1 (Q-REPO-604) on the large-file world and a bus that hands every message to every subscriber: after a take-over on the fetch's replica, and after one through `flight_takeover` from another, the remote's next background request takes its slot at once; the message pre-empts that flight's fetch alone, a key of no flight nothing, a message that names no flight does nothing. 0.2 s, 80 KiB bodies |
| unit | [takeover_wait_test.go](../../internal/proxy/takeover_wait_test.go) | R-REPO-078 rule 1 (Q-REPO-731) on the large-file world with a clock and a timer of the test: two clients that wait for a fetch that is almost done, the four that are cut at once, one that stalls, one asked for from another replica; the pace of a transfer; how a wait past the bound behind another replica's background fetch ends without its release (Q-REPO-734): Valkey fails, the lock cannot be read, a drain, the last client gone, a pre-emption, a stored answer, an open circuit, a remembered refusal. 80 KiB bodies. Which fetch teaches the time to store: three staged bodies of 8 MiB, 0.1 s |
| unit | [takeover_held_test.go](../../internal/proxy/takeover_held_test.go) | R-REPO-078 rule 1 (Q-REPO-733, Q-REPO-734) in the same world: who is held, the waits for a fetch that moves, the cuts of one that does not, a held client beside one that streams, the signal's mark. 80 KiB bodies |
| unit | [takeover_part_test.go](../../internal/proxy/takeover_part_test.go) | R-REPO-078 rule 1 (Q-REPO-166280) in the world of a staged file with a stager that keeps what a cut fill staged: a part behind the stage is read before the file is stored, one in it or without room for a part waits, and so does one whose file was taken over just before; what a waiting flight tells the holder at its looks; a part is no reason to fetch beside another replica. 256 KiB bodies |
| unit | [beside_test.go](../../internal/proxy/beside_test.go) | R-REPO-026 step 4 (Q-REPO-85320) with a clock, a timer and a lock of the test: when a holder marks its lock, which flight fetches beside it and asks for no stage, which keeps the bound; behind a background fetch, the wait past the bound (Q-REPO-734) |
| unit | [farpart_test.go](../../internal/proxy/farpart_test.go) | R-REPO-026 step 4 (Q-REPO-142110) in the world of a staged file, with the same lock: which parts follow a fetch that moves unpaced and which keep the bound, what ends the wait past it, what the holder says of a fetch that is paced, silent, storing or drained. 256 KiB bodies |
| unit | [largefiles_test.go](../../internal/proxy/largefiles_test.go) | R-REPO-078 against an `httptest` upstream, a real spool and a commit held on purpose: a client pre-empts a background fetch in its exchange, raises no signal and has its first byte within a second, one past its exchange is waited for (rule 1); the tail at verification for a SHA-256 the address fixes, not for a SHA-1, an address that fixes nothing or a refusing `BodyGate` (rule 2); a reader's 401 as missing and 403 as the format's refusal, counted against the transactions of a 404 and a 503 (rule 3). 0.6 s, 80 KiB bodies |
| unit | [ratelimit_test.go](../../internal/proxy/upstream/ratelimit_test.go), [valkey_flight_test.go](../../internal/cluster/kv/valkey_flight_test.go) | R-REPO-078 rule 4: the `t` of `RateLimit`, `Retry-After` beside it, several policies, a quoted comma, the cap; rule 1: the lock's `.bg` mark, and `Marks` |
| integration | [largefiles_test.go](../../test/integration/proxy/largefiles_test.go) | R-REPO-078 rules 1 and 2 across a client replica and a worker on the real Valkey: a background download trickling 1 KiB per 100 ms is pre-empted through `flight_takeover`, the worker's next background fill of the remote is stored at once (no yield window, Q-REPO-604), the client's first byte within 2 s, its whole 96 KiB body before its held commit ends. 1.4 s. A worker that dies while a client waits for its almost finished download holds it no longer (Q-REPO-732). 96 KiB, 2.5 s. A range asked while a worker downloads the file waits past its bound for that download (Q-REPO-733, Q-REPO-734). 96 KiB, 1.4 s. R-REPO-026: beside a client's fetch that goes on, another replica fetches the whole file at once and a part at the bound's end (Q-REPO-85320). 256 KiB spooled and 5 MiB staged, each fetched twice, 2.9 to 5.5 s. A part far into the file follows it past the bound, and the upstream is asked once (Q-REPO-142110). 96 KiB, 2.7 s |
| integration | [mirror_test.go](../../test/integration/proxy/mirror_test.go), [mirror_host_test.go](../../test/integration/proxy/mirror_host_test.go) | R-REPO-054, R-REPO-055, R-REPO-057 against the real engine, the object store and Valkey: see [mirror.md](mirror.md#tests) |
| unit | [fillrefused_test.go](../../internal/proxy/fillrefused_test.go) | `FillRefused` counts per endpoint (R-EP-019) |
| unit | [streamed_gate_test.go](../../internal/proxy/streamed_gate_test.go) | R-MAL-013, Q-REPO-726: a streamed fill whose address fixes no digest asks `BodyGate` once before its tail; a refusal leaves the client without the last 64 KiB and the body stored |
| integration | [cut_test.go](../../test/integration/vsxremote/cut_test.go) | R-REPO-041 with a client: a `.vsix` of 97 KiB refused by its identity check or by the malware gate of a known-infected digest reaches it as `200`, its length and 32 KiB |
| unit, integration | [uses_test.go](../../internal/proxy/uses_test.go), [uses_test.go](../../test/integration/proxy/uses_test.go) | R-REPO-046: one write per flush and repository, a failed batch kept, the loop's period, the shutdown's flush after the quiesce, what is a use; against PostgreSQL a client's hit of a document used two hours ago moves `last_used_at`, one used ten minutes ago and a mirror's pass do not |
| unit | [lost_test.go](../../internal/proxy/lost_test.go) | R-STOR-027: what counts as lost, the `503 content_unavailable` and its `Retry-After`, a pass and a healthy item keep the miss's answer, a document's lost object is `503`, a corrupt one `500`, the refill of a document's bytes only on the request path and once per digest, an item marked missing whose object is back is a hit and a `View` asks no store, `IsLost` tells the cache tier's answer apart, the backoff of an unrepaired item (Q-REPO-205), what a read of a lost document answers is marked as its request's own (Q-REPO-203) |
| unit | [discovery_budget_test.go](../../internal/proxy/discovery_budget_test.go) | R-LIM-022: a refusal of step 9a that met the discovery document answers its leader, and the request that waited fetches under its own budget |
| unit | [formathost/lost_gate_test.go](../../internal/formathost/lost_gate_test.go) | R-REPO-025: a format's gate prepares the fetch of a lost artifact, of a client and of a mirror's pass |
| unit | [lost_budget_test.go](../../internal/proxy/lost_budget_test.go) | R-LIM-022, R-STOR-027: a lost file asked for by a caller whose upstream requests are used up is `429` with the window's `Retry-After`, by `GET`, `HEAD` and where the document is read first; another caller who waited gets the file |
| integration | [npm/remote_lost_test.go](../../test/integration/npm/remote_lost_test.go), [nuget/remote_lost_test.go](../../test/integration/nuget/remote_lost_test.go) | R-STOR-027, R-HA-024 (finding F-62): the object behind a cached tarball, package document, `.nupkg`, version list and service index is deleted from the stack's S3; each is filled again from the counting upstream with its bytes (directly, through a virtual repository, on a replica that does not hold a document's bytes), once for 20 concurrent requests over two replicas, and answers `503 content_unavailable` with `Retry-After` while the upstream is down; a local tarball's loss is `503` and marks the blob; a mark heals once the object is back (Q-STOR-153): a local tarball is still `503` inside the interval and `200` with its bytes after it, a remote's tarball and document are served again without an upstream request; through a virtual repository a caller who may not fill the remote gets `503` for a lost tarball (missing or corrupt), never `404`, and its merged document still lists the version (Q-REPO-205, Q-REPO-206) |
| integration | [proxy/lost_test.go](../../test/integration/proxy/lost_test.go) | Q-REPO-205 at the engine: a lost artifact whose upstream serves other bytes is fetched once per replica and backoff, with one `proxy.upstream_digest_changed`, and a pass meets the backoff; a pass that joins a client's refill that left the item lost is not Present; a document the format keeps lost is fetched once per backoff; a lost document beside a negative entry answers `503` |
| unit | [change_test.go](../../internal/repository/change_test.go) | `ChangeEviction`: which configuration versions a `repo_config` payload drops, shared by `proxy_query_results` and `proxy_upstream_clients` (Q-NUGET-94) |
| unit | [remote_caps_test.go](../../internal/formathost/remote_caps_test.go), [remote_caps_test.go](../../internal/formats/remote_caps_test.go) | the adapter binds the parsed discovery data without changing the adapter it was called on; the hook is declared per path, reads the spooled body and its inspection travels as the commit payload; `Register` records the optional interfaces |
| integration | [hook_test.go](../../test/integration/proxy/hook_test.go) | R-NUGET-015 at the engine: a refusal answers 502 to 40 concurrent requests and stores nothing, no byte before the hook accepted (with a control that streams without one), the object store down, the payload at the storage hook; R-NUGET-014: the discovery document is resolved once, a repository with one fetch slot does not wait for itself, a missing, unparsable or unpopulatable document; R-REPO-043: a mapped metadata path and its foreign host; the metadata-only bound |
| integration | [query_test.go](../../test/integration/proxy/query_test.go) | the pass-through: cache, period, collapse, offline and fill refusal, circuit, foreign host and credentials, flush by `repo_config`, a copy of the current configuration through both applications of its change and through another repository's change during the fill (Q-NUGET-94), two replicas, through the `Host` |
| unit | [authenticator_test.go](../../internal/proxy/authenticator_test.go) | R-REPO-033 at the engine without PostgreSQL (`Engine.Get` against a challenging registry and a token service): the retry, the cache per key, the expiry 10 s before the lifetime (60 s without one), the configuration version, one fresh handshake after a rejected cached token, the second `401`, the 64 KiB bound, one request for concurrent callers, the realm on another host, `authMode: bearer`, the failures of the service |
| unit | [authorization_test.go](../../internal/outbound/authorization_test.go), [quota_test.go](../../internal/proxy/upstream/quota_test.go), [remote_credential_hosts_test.go](../../internal/repository/remote_credential_hosts_test.go), [remote_handshake_test.go](../../internal/formathost/remote_handshake_test.go) | the token goes to the origin only; the quota header `0;w=21600`; `sendCredentials` on the proposed credential hosts; the adapter's hand-over to the format |
| integration | [handshake_test.go](../../test/integration/proxy/handshake_test.go) | R-REPO-033 and R-REPO-027 through `Metadata` and `Artifact` with PostgreSQL: the credential reaches the realm only on a `sendCredentials` host, never a foreign one; the token does not follow a redirect; a token per replica; a new configuration version; the `HEAD` revalidation renews the freshness row, fetches a changed document, treats `404` and `503` as a conditional `GET` does, and runs the handshake for its own `401` |
| integration | [test/integration/proxy](../../test/integration/proxy/) | R-REPO-025 order and download order (R-ARCH-013); R-REPO-026 on two replicas (100 requests, killed and cancelled holders, draining, polling without messages, foreign locks, duplicate fills); R-REPO-027 to R-REPO-032; R-REPO-040 to R-REPO-043; R-REPO-047, R-OPS-011; R-AUTHZ-008 and R-EP-019 at the engine |
| integration | [cachefill_test.go](../../test/integration/endpoints/cachefill_test.go) | R-EP-019 through the whole request path (dispatcher, Host populate check, engine) on a replica with a further endpoint and a counting upstream |

The variants that need the real outage (Valkey stopped, `SIGKILL` of a pod, `kubectl drain`, S3 stopped, `FLUSHALL`) are end-to-end tests: here Valkey
is unavailable through a client whose Sentinels do not answer, the holder is a second client that is closed, and the object store fails through a
wrapper. Not tested here: the criteria with a `sourceNetwork` on two pods (R-REPO-024), `npm` clients, the dispatcher setting `CacheView`.

### Decisions

[Q-REPO-92 to Q-REPO-99](../spec/repositories-and-proxy.md#q-repo-92--the-role-of-an-upstream-request-in-the-flight-is-how-its-request-came-to-send-it),
[Q-ARCH-200 to Q-ARCH-204](../spec/architecture.md#q-arch-200--the-engine-takes-a-format-through-its-own-adapter-and-the-populate-check-through-an-interface),
[Q-ARCH-267](../spec/architecture.md#q-arch-267--a-format-inspects-a-fetched-artifact-before-it-is-stored-and-no-byte-goes-out-before-it-did),
[Q-ARCH-268](../spec/architecture.md#q-arch-268--upstream-addressing-follows-a-discovery-document-the-engine-resolves-and-the-url-map-holds-metadata-paths),
[Q-ARCH-269](../spec/architecture.md#q-arch-269--a-format-can-declare-that-checksumpolicy-require-is-unsupported),
[Q-REPO-202 to Q-REPO-204](../spec/repositories-and-proxy.md#q-repo-202--a-cached-item-whose-object-is-lost-is-a-cache-miss-filled-again-from-the-upstream-or-503-content_unavailable)
(lost content),
[ADR-165](../decisions.md#adr-165--the-remote-engine-carries-out-the-formats-token-handshake-and-head-revalidation) with
[Q-REPO-255](../spec/repositories-and-proxy.md#q-repo-255--a-handshake-token-goes-to-the-upstream-origin-only-and-the-realm-is-asked-under-the-credential-rule),
[Q-REPO-256](../spec/repositories-and-proxy.md#q-repo-256--the-quota-header-is-read-by-its-integer-before-the-first-semicolon),
[Q-OCI-80](../spec/formats/oci.md#q-oci-80--the-token-cache-is-read-after-the-challenge-and-a-rejected-cached-token-is-replaced-once),
[Q-OCI-81](../spec/formats/oci.md#q-oci-81--a-head-that-is-not-a-2xx-is-the-engines-answer-and-a-2xx-that-is-not-unchanged-is-a-get) and
[Q-ARCH-350](../spec/architecture.md#q-arch-350--the-tokens-of-upstream-handshakes-are-a-registered-per-replica-cache-never-stored) (the handshake and the revalidation request).

### Security notes

- The engine never sets `Authorization` on a request; the client's hop policy adds the credential (R-REPO-033), and the token of a handshake travels as a mark of the request's context that the policy sends to the origin only. The host of a token request is checked with `Client.Allowed` before anything is sent, and its credential goes to that host on the first hop only. The upstream URL of an artifact comes from
  the recorded map only after `Client.Allowed` accepted its host, and no client path can choose a host (R-REPO-043).
- The URL builder encodes every canonical segment again and refuses `.` and `..`: a client that sent `%252e%252e` cannot make Quader request `..`
  with the upstream credentials.
- A value read from Valkey (a negative entry, a lock) can only make a request answer 404 or wait: at most `proxy.fetch_wait_timeout_seconds`, or for an artifact while the lock carries a background holder's marks, and for a part far into one while it carries the mark of a client's fetch that moves unpaced;
  the probe of a shadowing check reads neither (R-ARCH-030).
- A refused fill (`populate_not_permitted`, an endpoint without `cache_fill`) writes no negative entry and sends no request.
- A lost item is filled again only by a request that may fill the cache, through the same checks as a miss (populate check, vulnerability
  block, egress); the refill cannot replace an artifact's recorded digest, so an upstream that serves other bytes after a loss gets nothing
  stored (R-REPO-041).
- A format with a fill hook has no unverified or uninspected byte on the wire: nothing leaves before `InspectFill` accepted the body, so a package whose
  declared identity differs from the requested one (R-NUGET-015) is refused for the leader as for every waiter and never stored.
- The discovery document is trusted as far as any upstream metadata is: the addresses it names pass `Client.Allowed` (the upstream origin or an
  `extraHosts` entry) before a request is sent, and the document of a caller who may not fill the cache is only read when it is already stored.
