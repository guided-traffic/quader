# The format contract

How a package format plugs into Quader: the contract in [internal/formats](../../internal/formats/), the registry, the `Host` a format
reaches the core through, the storage hooks, the dispatcher that serves `/api/<format>/<projectKey>/<repoKey>/…`, and how to add a format.
Requirements: [R-ARCH-005, R-ARCH-007 to R-ARCH-010, R-ARCH-014](../spec/architecture.md), [R-REPO-003](../spec/repositories-and-proxy.md),
[R-EP-018](../spec/endpoints.md), the hooks table of [storage.md](../spec/storage.md). Decisions:
[Q-ARCH-188, Q-ARCH-189, Q-ARCH-193, Q-ARCH-211 to Q-ARCH-217](../spec/architecture.md#decisions), [Q-GENERIC-7](../spec/formats/generic.md).

The conformance kit (`internal/formats/formattest`) and the resource limits and readers for untrusted content (`internal/formats/untrusted`) have
their own sections below: [Conformance kit](#conformance-kit) and [Untrusted content](#untrusted-content).

## What has to be in your head first

- **A format is a Go package that implements `formats.Format` and imports almost nothing.** The archtest allowlist
  ([imports.go](../../internal/archtest/imports.go), `formatAllowed`) lets a format import the contract, `formats/catalog`, `errs`, `config`,
  `observability` and the shared leaves that list names, each with the requirement that justifies it (`formats/untrusted`,
  `formats/versionkey`, `formats/indexbuild`, `formats/indexhold`, `formats/docstamp`, `formats/searchguard`, `formats/cachedversions`, `formats/yamlscan`, `formats/scripttext`, `formats/membertag`, `workmem`, `upstreamurl` and more). Core types reach it as aliases of the contract (`formats.Action`, `formats.Path`, `formats.Tx`) and
  as fields of the request (`rq.Subject`, `rq.Index`, `rq.Repo`), so it never names `authz`, `repository` or `meta`.

**Memory of a read.** A format that builds more than a small, bounded structure from bytes it did not write charges it before it
builds it (R-ARCH-005): `workmem.Charge(ctx, n)` where the size is known, a `workmem.NewMeter(ctx, step)` with `Add` per entry where it
shows only while reading. It gives the charge back when the structure is garbage and returns the refusal as it is (`503 server_busy`).
What the structure leaves behind for the end of the work, such as `Prepared.Data` for a fetch's commit, it charges with `workmem.Hold(ctx, n)`,
which nobody gives back but the end of the request, the step or the fetch ([Q-ARCH-192340](../spec/architecture.md#q-arch-192340--what-a-fetch-keeps-until-its-commit-is-charged-until-then-and-a-stored-document-the-cache-does-not-keep-is-charged-by-the-engine)).
A document read with `RemoteDocument.Bytes` is counted by the engine. What `Upstream` hands out is charged by the host; a format charges what
it builds of it. It stays charged until the work asks `Upstream` again; a build says `workmem.Last(ctx).Release()` where its reading is over and
its work goes on ([Q-ARCH-192350](../spec/architecture.md#q-arch-192350--what-a-job-is-handed-is-charged-until-it-asks-for-the-next)). All count in a request, in the hooks of a remote's fetch (`PrepareFill`) and in a job ([Q-ARCH-179560](../spec/architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)).
A job that reads one archive or document after the other opens a scope for each, `ctx, end := workmem.Scope(ctx)` with `defer end()`, so its
charges do not add up over the run, and passes the refusal on: it is no refusal of the file (`untrusted.NoRoom`). `ProbeVerify` of the connection
test has no context: it charges with its answer's `Charge` and stops at the error; the test gives the charge back and words the refusal
([ADR-939](../decisions.md#adr-939--a-connection-tests-verifier-charges-what-it-builds)).

**Requests for members and targets.** `rq.Repo` is the repository the call acts on; `rq.Addressed()` is the key the client addressed (a virtual repository on a request
for one of its members, else `rq.Repo.Key`) and the `Coordinate.Addressed` of every decision the Host makes about the request. A format never sets it: it derives a request
with `rq.Member(m)` (a member of `rq.Repo`; refused for a repository that is none; the audit forwarder of npm does so) or `rq.WriteTarget(t)` (a read that stands for a
write, `GET {name}?write=true`: no addressed key, so a token scope has to name the deployment target). The unexported field behind it is the only state, and the
only writer is `Member` (Q-ARCH-252, [Q-AUTHZ-165](../spec/authorization.md)).
- **A format runs no SQL.** Its generic package rows go through the `PackageWriter` the event or `Host.Write` hands it; its own side
  tables go through a data port it declares (`Descriptor.DataPort`), implemented by a domain package
  (`internal/formatdata/<id>`) and bound by the composition root ([Q-ARCH-193](../spec/architecture.md#decisions)). The `Tx` it
  receives is opaque: it cannot unwrap it.
- **`packages.rev_seq` is the writer's job, not the format's.** Every `PackageWriter` call that writes generic rows raises the revision of
  that package, once per transaction ([Q-ARCH-212](../spec/architecture.md#decisions)). A change that writes only side rows calls
  `BumpRevision`.
- **The core owns the headers, the checks and the transaction.** `formats.ServeRoute` wraps every `Download`, `Metadata`, `Computed` and
  `Volatile` route in the content headers of R-ARCH-007 (`Volatile` without `Content-Disposition`, Q-ARCH-258); the dispatcher runs the key shape, the clean path, the match, the index and the coarse
  check before a handler sees the request; `Host.Ingest().Commit` runs the hook in the item's transaction.
- **A format whose protocol is `/files/` has no prefix.** `/files/` is the raw view of every repository, served by the generic layer
  ([Q-GENERIC-7](../spec/formats/generic.md)). Such a format's routes (`catalog.Facts.ServedAtFiles`) are a file's `GET` of its remote and
  virtual repositories only; the raw handler hands those reads to `Dispatcher.ServeFiles` after its clean path and its Bastion marking
  ([Q-ARCH-1172](../spec/architecture.md#q-arch-1172--a-format-whose-protocol-is-files-serves-its-remote-and-virtual-classes-through-routes-the-raw-handler-hands-over)),
  with a `folder` callback that answers a route's `404` with the `301` to a virtual repository's folder (R-GENERIC-029). Tier (c) of a
  virtual repository fills a remote member of such a format through that format's route, with a request made for the member
  (`tiers.filesRoute`, [Q-GENERIC-46](../spec/formats/generic.md#q-generic-46--a-remote-member-of-the-files-protocol-is-filled-by-its-formats-route)).
- **The contract is frozen** ([ADR-141](../decisions.md#adr-141--the-format-contract-is-frozen-at-version-1)): an addition to its
  exported surface is a decision block (`Q-`) of the specification or an ADR, a breaking change is an ADR, and
  [testdata/contract.txt](../../internal/formats/testdata/contract.txt) is regenerated in the same change ([Changing the contract](#changing-the-contract)). The comment of `ContractVersion` in
  [formats.go](../../internal/formats/formats.go) names each version with its ADR or its decision.
- **A format keeps nothing parsed of its own.** What is worth keeping of a stored document from one request to the next goes through
  `Host.Readings()` with `formats.LoadReading`: the key is the document's digest, the weight the bytes the reading holds, the budget
  `cache.reading_bytes` ([Keeping what was parsed](#keeping-what-was-parsed)).
- **Unbound seams fail closed.** `Claim` and `AutoClaim` refuse until the composition root binds the ownership rule and the namespace auto
  claim ([Q-ARCH-215](../spec/architecture.md#decisions)); it binds both ([wire_formats.go](../../internal/app/wire_formats.go)), so a format with package
  names publishes under the rule. `AutoClaim` returns the `AutoClaimResult` that the publish's audit event records.
- **Per-replica state of a format hangs off the Host.** A format is registered once per process; a process may hold several replicas (the integration tests do).
  A format that reads `quader.yaml` or exports metrics implements `Bind(host, cfg, metrics)`, which the composition root calls with the Host it built
  (`hostBinder` in [wire_formats.go](../../internal/app/wire_formats.go)); the format keeps the result per Host, never in a package variable (npm: [bind.go](../../internal/formats/npm/bind.go)).

## Files

### `internal/formats` (the contract, edge layer)

| File | Responsibility |
|---|---|
| [formats.go](../../internal/formats/formats.go) | `ContractVersion`, the aliases and constants, `Format`, `Descriptor`, `Register` / `Validate` / `CatalogEntry`, `Lookup`, `List`, `Descriptors`, the optional capabilities (`ItemsRestorer`, `Capabilities`, `CapabilitiesOf`, `CapabilitiesFor`; `Descriptor.NoCopy`, `Descriptor.CopyRenames`; `Descriptor.StoredJournal`, the platform journals each stored file, Q-ARCH-1523; `Descriptor.MarksUnread`, the commit hook marks a file an upload would refuse, Q-STOR-8750; the remote adapter's `Discoverer`, `FillInspector` and `FillStreamer` are declared in remote.go) |
| [copy.go](../../internal/formats/copy.go) | the copy of a version (R-STOR-019, R-STOR-119, ADR-480): `ItemsCopier` (`OnItemsCopied`, the target's rows of one unit in the copy's transaction, with `CopyEvent` and `CopiedItem`; its `Packages` writer decides `Claim` and `AutoClaim` for the copy's caller, Q-STOR-762, and claims no name of a version a remote fetched, Q-REPO-5380; the host asks `Claim` itself where the hook did not and a file arrived, Q-STOR-861, and `AutoClaim` for the name's first own version, Q-REPO-8610) and `VersionCopier` (`VersionClosure`, the source items and target paths of a version, with `CopyVersion` and `ClosureItem`, whose `Refusal` refuses the version item by item, Q-OCI-336, and whose `Document` names a document a remote stores in place of an item; `CopyVersion.Path` and `.Target` are the path the copy names and its target, for a format that copies parts of a version, Q-ARCH-1403) and `MoveKeeper` (`KeptByMove`, the closure items a move leaves in the source because a kept version there still names them, ADR-506) and `CopyFetcher` (`CopyFetches`, the files a copy out of a remote fetches first, as `CopyFetch`: with `Listing` the upstream's list, after which it is asked again, with `Optional` one the version is whole without, Q-STOR-36070; `CopyFetchFailed`, the code and the sentence of what the version lacks without one: the host adds why the fetch failed, so a format names no cause, Q-STOR-21860, ADR-927); `CopyEvent.Say` puts a note on a version the hook takes, of the closed list `CopyNoteCode` (ADR-926); `CopyEvent.TargetConfig` carries the target's settings and `CopiedItem.Replaced` an overwrite's replaced content (ADR-489); a format without a copier declares `Descriptor.NoCopy`, and a closure that renames states `Descriptor.CopyRenames`, without which the platform refuses a rename (Q-STOR-771). `PropertyUnread` ends the property by which a remote marks a file an upload would refuse, with the upload's code as the value (`untrusted.UnreadCode`); the host refuses a copy out of a remote that holds a marked file before the hook runs, so a copier checks no mark (`refuseUnread`, Q-STOR-2210). `PropertyUnreadBy` ends the stamp the second read writes beside the mark, the job alone. The format list says `copies` (an `ItemsCopier`) and `renames` (`CopyRenames`), which the copy dialog reads (R-UI-013) |
| [formats.go](../../internal/formats/formats.go), `PackagesLocker` | needed by a format whose hooks take a row every publish writes (a revision, a directory, a root) in the body, after the package row: `LockPackages` takes the package rows of an act of several packages first, by name, none for one package and none in a remote whose fill holds an item's row when it asks for the package's ([Q-STOR-60750](../spec/storage.md#q-stor-60750--an-act-of-several-packages-takes-all-their-package-rows-before-its-first-unit); Helm, CRAN, RPM). A format whose shared row is taken in the pre-commit step needs none |
| [document_read.go](../../internal/formats/document_read.go) | `DocumentRead`: what a `FillInspector` or a `VersionCopier` read of a stored document, with its digest; `Of` gives it to the hook while the stored digest is the same, else `errs.DocumentChanged` ([Q-ARCH-150040](../spec/architecture.md#q-arch-150040--what-a-hook-needs-of-a-stored-document-is-read-before-its-transaction-and-the-documents-digest-compared-in-it)) |
| [reread.go](../../internal/formats/reread.go) | `CommitReread` and `ErrStillUnread`: the commit hook run again over a stored file that carried the mark (Q-STOR-8750, [the second read](#the-second-read-of-an-unread-file)); the handler and the kit both call it |
| [scope.go](../../internal/formats/scope.go) | The repositories a request may name: `ServeRoute` puts them in the handler's context, `RepositoryAllowed` is the check of the stores and the package writer (Q-ARCH-260) |
| [route.go](../../internal/formats/route.go) | `Route` (with `ClientDigest`, whether every client checks the route's body against a digest, R-STOR-071, `DownloadGrant`, whether the route's URLs take a download grant, R-EP-021, and `RegistryTokenGrant` and `DownloadGrantTTL`, a registry token's grant and the grants' life, R-EP-023, and `Constant`, the one answer of a path read without a credential, Q-ARCH-1500, and `UploadStep`, a request that publishes nothing by itself, Q-LIM-34980, and `ContentAsDocument`, a route that reads content as a document, Q-ARCH-140600), `ConstantAnswer`, `RouteKind`, `Params`, `Template`, `MatchRoutes`, `Request`, `Refusal` (`WithRefusal`, `RefusalFrom`), `EndpointFacts`, `Target`, `PathKind`, `PathInfo` (with `NameFiltered`, a document of many names served filtered by name, Q-AUTHZ-456: Conda's indexes and shards, Cargo's search, Helm's `index.yaml`, RubyGems' `versions`, `names` and specs files, an Ansible remote's API root, role lookup and role search; not the signed indexes of Debian, RPM and apk, Q-AUTHZ-457) |
| [host.go](../../internal/formats/host.go) | `Host` (with `PathsAllowed`, the listing form of `Authorize` for many paths, ADR-174, `PathsDecision`, the same prepared before rows are read, Q-HELM-20980, `DownloadGrants`, ADR-340, `Files`, ADR-525, `XetTokens`, ADR-535, and `TrustedPublishing`, ADR-909; `ItemStore.OpenRange` reads one range of a stored item) and its parts: `Ingestor`, `ItemStore`, `PackageStore`, `LinkBuilder` (its `RepositoryAt` reads a registry's address on any endpoint, Q-EP-3280), `RenditionCache` (its `Load` renders a key once while in flight, ADR-725) |
| [readings.go](../../internal/formats/readings.go) | `ReadingCache` (`Load`, `Put`), `ReadingKey`, `LoadReading`, `ReadingsOf`, `NoReadings`: what a format keeps parsed of stored documents (ADR-942, [Keeping what was parsed](#keeping-what-was-parsed)) |
| [grants.go](../../internal/formats/grants.go) | `DownloadGrants` (`URL(rq, rawURL)`: the absolute URL with a grant for the request's token, or unchanged where the request has none to give) and `NoDownloadGrants` (R-EP-021) |
| [xet.go](../../internal/formats/xet.go) | `XetTokens` (`Issue`: a Xet token for the request's caller, narrowed to one repository and one model, ADR-535) and `NoXetTokens`; a route that takes the token sets `Route.XetToken` |
| [trusted_publishing.go](../../internal/formats/trusted_publishing.go) | `TrustedPublishing` (`Audience`, `Admit`, `Exchange`: a client's native trusted publishing over the CI exchange, which the composition root builds), `TrustedExchange` (the format, the package, the repository it binds or none, the ID token, the lifetime), `TrustedToken` and `NoTrustedPublishing`; npm's and ovsx's exchange routes use it (R-NPM-022, R-VSX-027, ADR-909) |
| [handover.go](../../internal/formats/handover.go) | `FileHandover` (`Remote` is the upstream URL of a remote of the request's project the hand-over serves; `ServeFile` answers the request with a file of a `/files/` format's remote or virtual repository, decided for the caller there), `NoFileHandover`, `CleanPath` (a path built for another route, checked as that route will) and `CheckPath` (a decoded name from a body, checked before it is stored as a request's path is); the dispatcher implements it ([dispatch/handover.go](../../internal/api/dispatch/handover.go), R-NPM-034) |
| [hooks.go](../../internal/formats/hooks.go) | The storage-hook types: `RepoRef`, `ItemRef`, `CommitEvent` (`Reread` says that the file was stored before and is read again, Q-STOR-8750), `ItemsEvent`, `Inspection`, `PackageWriter`, `OwnershipWrite` |
| [scripts.go](../../internal/formats/scripts.go) | `ScriptCarrier`, `ScriptFile`, `PickScriptFile` and `ScriptRuns`: the scripts of a package file (ADR-949, [below](#the-scripts-of-a-package-file)) |
| [remote.go](../../internal/formats/remote.go) | `RemoteAdapter`, `RemoteFetcher` and their types, among them `RemoteDocument`, read whole by `Bytes` or as a stream by `Open` (Q-REPO-649), `Exchange` and `ErrOffline` for a request outside the cache (Q-NPM-62), `Query`/`QueryResult` for the pass-through of a `Volatile` request with the engine's cached answer (`RemoteAdapter.UpstreamQuery` builds the request; Q-ARCH-270) `Gate`, the artifact gate as a method of the fetcher (Q-ARCH-272), and `IntegrityMismatch`, the security event of a stored artifact the format found contradicted (ADR-636), and `DownloadRefused`, the failed download of a client the format refused itself (Q-GENERIC-41840), and `MayAsk` with `FillEvent.Held` and `RecordReplaced` for a stored file the upstream replaced (ADR-920), and `MetadataSince` for a stored document a changed setting refuses (ADR-925), and `FetchOwn`: a format that reads a file itself calls it, `Artifact` is for the client's response alone (R-STOR-015) (the engine is internal/proxy, bridged by [internal/formathost/remote.go](../../internal/formathost/remote.go)); `DocumentRowsDropper` with `RemovedDocuments`: the rows a fill parsed from the documents `remote-cache-cleanup` removes, dropped in its transaction, stated by `Descriptor.DocumentRows` (Q-STOR-787) |
| [virtual.go](../../internal/formats/virtual.go) | `VirtualAdapter` (with `ArtifactPrefix`, Q-ARCH-272), `MemberDocument`, `Resolver` (with `Plan`, `KeepsAway` and `ReadScope` for a format that fans out over the members, Q-ARCH-271) and their types; `ReadSet`, a caller's read of a repository as a value (Q-ARCH-80570), and `ReadScope.Seal` for a format's own marks (Q-ARCH-88660) |
| [exposure.go](../../internal/formats/exposure.go) | `ExposureAdapter` (the version syntax and the dimensions), `ExposureView` (`Package`, `Version`) |
| [inpackage.go](../../internal/formats/inpackage.go) | `inPackage`, the test of a path pattern inside a package that `CatalogEntry` derives into `catalog.Entry.InPackage` from the format's `Classify` and `PackageDocumentPath` (Q-AUTHZ-255) |
| [setup.go](../../internal/formats/setup.go) | `Client`, `SetupTemplate` (with `VersionSpec`, `InString` and `FileIs`), `SetupData`, the four spellings of the token reference (`SetupTokenRef`, `SetupTokenRefWin`, `SetupTokenRefPS`, `SetupTokenRefProp`) and `SetupPackageRef` with its parts `SetupPackageHeadRef` and `SetupPackageLeafRef` (before and after the name's last `/` or `:`), `SetupVersionRef` |
| [guide.go](../../internal/formats/guide.go) | `GuideSection`, `GuideData`, the topics (`GuideTopics`, `RequiredGuideTopics`), `GuideRepositoryPlaceholder`, `ExecuteGuide` (the one parser the API and the kit use), `AppliesTo` |
| [decision.go](../../internal/formats/decision.go) | `DecisionKind`, the request kind a decision is asked with, `ReadsContent`, whether a request reads stored content, `NeedsArtifactRead`, whether what a request is handed needs a decision first (Q-ARCH-149870), and the declaration `ContentAsDocument` (Q-ARCH-140600) |
| [serve.go](../../internal/formats/serve.go) | `ServeMode`, `ServeRoute`, `ServeConstant`, `RouteKind.WrapsContent`, `Base` |
| [addressed.go](../../internal/formats/addressed.go) | The error of a virtual route on an endpoint with rules as its caller reads it (R-EP-018) |
| [member_tag.go](../../internal/formats/member_tag.go) | `MemberTag`, the name of a virtual repository's member in an answer, and `MemberByTag`, the request of the active member that carries it (R-EP-018, Q-EP-44290) |
| [signatures.go](../../internal/formats/signatures.go) | `SignatureAdapter` (the declaration with what Quader attests, the detector, the classification of the gate, `Gate`, and what Quader's receipt attestation is about, `AttestationSubjects`; every format returns it from `Signatures()`), `GateKind`, `GateItem`, `GateSubject`, `GateNoneFor`, `AttestationItem`, `AttestationSubject`, `AttestNoneFor`, the optional `AttestationReferrer` with `ReferrerFile` and the reasons `ReferrerHidesSignature`, `ReferrerNoAPI` (OCI), `SignatureDeclaration` (with `ReadToSign` and `ArtifactName` for the gate, Q-SIG-211, Q-SIG-213), `SignatureKind`, `SignatureCandidate`, `SignatureLocator`, `SignatureEvent`, `SignatureContent`, the roles, schemes, sources and locators of signatures.md, `NoSignatures`, `MaxSignatureRaw` ([signatures.md](signatures.md)) |
| [deprecation.go](../../internal/formats/deprecation.go) | `Deprecation` and `DeprecationAlternate` (the state `ViewData` carries with the summary), the optional `DeprecationFinder` (the stored versions that are deprecated, for the list's filter) and `Deprecator` (the write of the management operation, decided by the format through `Host.Write`), `DeprecationSubject`, `DeprecationChange`, `MaxDeprecationMessage` (R-API-085, ADR-286). Which formats implement which: [format-capabilities.md](format-capabilities.md#packages-and-versions); a format with the finder alone reads a deprecation its own documents carry (an OCI Helm chart's `Chart.yaml`, Q-API-444; a Go module's `go.mod`); a format that gains a deprecation adds the two methods and its summary member |
| [marks.go](../../internal/formats/marks.go) | `AuthorizeMark` (the right a mark of a copied version takes, [Q-REPO-233980](../spec/repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)), `LiveVersion` |
| [yank.go](../../internal/formats/yank.go) | `Yank` (the state `ViewData.Yanked` carries with the summary), the optional `Yanker` (the write of the management operation, decided by the format through `Host.Write`), `YankChange`, `MaxYankReason` (R-API-085). Which formats implement it: [format-capabilities.md](format-capabilities.md#packages-and-versions) |
| [contract_spec_test.go](../../internal/formats/contract_spec_test.go), [testdata/contract.txt](../../internal/formats/testdata/contract.txt) | The written contract equals the code (the Go blocks of R-ARCH-008/009 against the package, Q-ARCH-254), every exported name is on a spec page, and the frozen surface of `internal/formats` and `internal/formats/catalog` equals the generated file (ADR-141, Q-ARCH-280) |

### The packages around it

| Package | Responsibility |
|---|---|
| [internal/formats/catalog](../../internal/formats/catalog/) | The facts of every format, the name rule, the exposure facts and the compiled settings schema with `Entry.ValidateSettings` (a leaf layer); `Register` fills it. [bastion.go](../../internal/formats/catalog/bastion.go): `BastionFacts`, the core's `RepresentationHeaders` and `PerRequestHeaders` and the rules `Register` applies to them ([What a Bastion needs of a format](#what-a-bastion-needs-of-a-format)); [bound.go](../../internal/formats/catalog/bound.go): `Facts.BoundPrefixes`, `WellKnownPrefix` and the rules of `Facts.BoundPaths` ([A path at the root of a bound host](#a-path-at-the-root-of-a-bound-host)); [refused.go](../../internal/formats/catalog/refused.go): `Facts.RefusesKey` and the rules of `Facts.RefusedKeys` |
| [internal/formats/untrusted](../../internal/formats/untrusted/) | `Limits`, `DefaultLimits`, `Tighten`, and the bounded readers of R-ARCH-028 (see [Untrusted content](#untrusted-content)) |
| [internal/formats/yamlscan](../../internal/formats/yamlscan/) | `Indicators` and `TreeCost`: the count that bounds a YAML document's node tree before `go.yaml.in/yaml/v3` builds it, and the tree's cost a reader charges to the memory guard (RubyGems, pub, Ansible's documentation; Q-GEMS-34, Q-ANS-174, Q-ANS-175) |
| [internal/formats/cachedversions](../../internal/formats/cachedversions/) | `Settle`: what `OnItemsRemoved` of a remote does where a version is no more than its stored files, as Hugging Face, Terraform and Go do: a version without a live file goes, one with a file left gets its lead (Q-ARCH-205420) |
| [internal/formats/membertag](../../internal/formats/membertag/) | `Of` and `Valid`: the hash behind `formats.MemberTag`, a leaf because the jobs that build a virtual repository's index write it too |
| [internal/formats/scripttext](../../internal/formats/scripttext/) | `Of`: the kept text of a script of a package file, with its four kinds and the three of a script named without its text, its bound and the counts of what was left out; `Kept`: the scripts of one file as they are stored, names and interpreters cleaned (`Label`), the whole within its bounds or none; `Shown` and `Label`: the rule for a text and for a name, also of a package's other texts (Q-DEB-73940); `Names`: the scripts over a version's files; `Labels`: a file's label, with its folder where two have the same; `Watch`, `Kind`, `Once`: a trigger's name with what it watches and without ([below](#the-scripts-of-a-package-file)) |
| [internal/formats/formattest](../../internal/formats/formattest/) | The conformance kit: the in-memory `Host`, the checks (1 to 13 and 15 to 43), the fuzz helpers (see [Conformance kit](#conformance-kit)); `crafted/` generates the hostile inputs, `testformat/` is the kit's own format with one named defect per check |
| [internal/formats/generic](../../internal/formats/generic/) | The generic format: the route `generic.get` of its remote class ([remote.go](../../internal/formats/generic/remote.go), [names.go](../../internal/formats/generic/names.go), [revisit.go](../../internal/formats/generic/revisit.go), which follows a file the upstream replaced, [checksum.go](../../internal/formats/generic/checksum.go)) and its virtual class ([virtual.go](../../internal/formats/generic/virtual.go)), `Classify`, a paths-only exposure adapter, the curl setup templates ([setup.go](../../internal/formats/generic/setup.go)) and the guide of curl ([guide.go](../../internal/formats/generic/guide.go), [guide/](../../internal/formats/generic/guide/)) |
| [internal/formats/all](../../internal/formats/all/all.go) | Registers every format at compile time (R-ARCH-010) |
| [internal/httpserver/content](../../internal/httpserver/content/content.go) | The content-header wrapper (`File`, `Index`, `Document`); `caller.ContentWriterFor` is the request-aware call |
| [internal/packages](../../internal/packages/) | The generic package rows: `Store` (reads), `Writer` (writes, raises `rev_seq` once per package per transaction), `RestoredAt`; statements in [packages.sql](../../internal/meta/postgres/queries/packages.sql) |
| [internal/api/dispatch](../../internal/api/dispatch/) | The dispatcher: [dispatcher.go](../../internal/api/dispatch/dispatcher.go) (routing and the request path), [errors.go](../../internal/api/dispatch/errors.go) (the error shape of a prefix), [bound.go](../../internal/api/dispatch/bound.go) (`BoundRepository(r, f)`, the bound paths), [registry_target.go](../../internal/api/dispatch/registry_target.go) (the match below `/v2/`, `RegistryBinding`), [files.go](../../internal/api/dispatch/files.go) and [files_read.go](../../internal/api/dispatch/files_read.go) (the deploy and the read `/files/` hands over) |
| [internal/formathost](../../internal/formathost/) | The `Host` ([host.go](../../internal/formathost/host.go)), the item-store adapters ([ingest.go](../../internal/formathost/ingest.go)), the `PackageWriter` adapter and the ownership seams ([writer.go](../../internal/formathost/writer.go)), the storage hooks and the files seam ([hooks.go](../../internal/formathost/hooks.go)), the data-port bindings ([bind.go](../../internal/formathost/bind.go)), links, download grants ([grants.go](../../internal/formathost/grants.go)), renditions, the reading cache ([readings.go](../../internal/formathost/readings.go)), the loads in flight both share ([flights.go](../../internal/formathost/flights.go)), per-request state, the stubs of a Host built without the engines ([stubs.go](../../internal/formathost/stubs.go); every call refuses, the shadowing check included), and the bridge from the virtual engine to `formats.Resolver` ([virtual.go](../../internal/formathost/virtual.go), [virtual.md](virtual.md)) |
| [internal/app/wire_formats.go](../../internal/app/wire_formats.go) | The wiring: hooks and files seam at step 8, Host and dispatcher at step 9, the data-port bindings, the catalog freeze |
| [internal/files/formats.go](../../internal/files/formats.go) | `files.Formats`, the seam the generic layer asks a format through: `Classify` for the coordinate of every decision and the patterns (R-EP-014), `ServeCheck` in `Stat` and `ServeFactsKey`, the rows the check decides on, which the lookup of `Stat` reads with the item (R-ARCH-027), `RawDeploy` in `Deploy`, `CheckRemoval` in the transaction of a delete, `Unexposed` for the files a rules endpoint does not expose, by their digest (`PathExposer`, Q-EP-119) or because their path names no version (Q-EP-78360) |

## The package view

A format that has package screens (R-API-029) returns a `formats.ViewAdapter` from `View()`; `Base.View()` is nil, and a format without one is not
listed on the screens. The adapter orders the versions (`Compare`), says which of them is a pre-release (`Prerelease`, the one answer the screens, the stored rows and the
exposure rules read: `CatalogEntry` composes the catalog's `Versioning` of the exposure adapter's ranges and this answer, Q-API-433), gives the
stored sort key of that order (`SortKey`, built with [versionkey](../../internal/formats/versionkey/versionkey.go): bytewise the order of `Compare`, a string that is
no version first, two strings two keys; the host's package writer stores it and the pre-release answer with every version row, Q-API-429), reads what the screens show of a version beyond the generic rows
(`Describe`: description, keywords, licenses, the README flag, the metadata and, when asked, the README; with `ViewFacts`, which the version's own page alone asks,
what is too large for a list, an OCI image's configuration and layers, and a README that is a file of the content (a Hugging Face card), flag included; members read from a file's content beyond the version's document are named in
`ContentMetadata` (`ContentRuns` for `Runs`) with the files' paths in `ContentPaths`, and the core drops them for a caller who may not read every path, as it drops `WikiMetadata`,
[formats/oci.md](../spec/formats/oci.md) Q-OCI-273; a member that names who uploaded a file is given again without the name in `OutsideMetadata`,
which replaces it for a caller who is not internal (nil leaves it out), [signatures.md](../spec/signatures.md) Q-SIG-2251; `ContentKey` names a copy's content by a digest of its bytes (a Hugging Face commit, a crate's
`cksum`, an npm tarball's or an Ollama manifest's SHA-256) and `Incomplete` says that the copy lacks what its kind shows, so the core takes it
from another copy of the same key, [api-and-ui.md](../spec/api-and-ui.md) R-API-029, Q-UI-2413), answers the two searches that need the format's
data (`Find`) and names the stored versions it does not serve (`Withheld`). It runs no SQL: it reaches its tables through the data port the host hands it
(`formats.DataPorts`, the part of `Host` that is `FormatData`). `Validate` refuses a view without package names. The read model that calls the adapter, and
the bridge to it (`formathost.NewViewAdapters`), are in [packages.md](packages.md). To give a format a view: implement the seven methods in `view.go` of the
format, add the statements to the format's data package and the matching methods to its port, and add the port interface the adapter asserts (`viewPort` in
[npm view.go](../../internal/formats/npm/view.go)). `Stored` is the seventh method: what one local or remote repository serves of one package, newest first (arrival for a hosted repository, publish time for a
remote one, otherwise `Compare` descending), and its tags only when the query asks (the catalog says the format has tags). "Serves" means answerable by a request for
the exact version, so unlisted and deprecated versions count and withheld ones do not (Q-EP-67). The dry run of an endpoint's exposure rules calls it when a check
names no versions (R-EP-016, Q-EP-61); the bridge is `formathost.ViewAdapters.Stored`, which is the `authz.StoredPackages` of the rule service, and it asks neither a
virtual repository nor a format without an adapter. Kit check 11 holds the adapter (`Compare` a total order over the fixture's sample versions, `SortKey` ordering them and a string that is no version as `Compare` does with one key per string, no key of a version longer than `versionkey.MaxBytes`, `Prerelease` answering exactly the
fixture's `Prereleases` over the sample, each a version the format ranks, and false for a string that is no version, or the fixture's
`NoPrereleases` saying why the format has none, the fixture's `Lines` read exactly by the format's `formats.VersionLiner` or the
fixture's `NoVersionLine` saying why it has none, the fixture's `Ranges` answered exactly by the format's `formats.DependencyRanges`, with
at least one case of each verdict and one of the range `""`, or the fixture's `NoDependencies` saying why its versions name none,
the fixture's `Runs` answered exactly by `Describe`, or its `RunsNothing` saying why the format's packages run nothing where they are installed,
`Withheld` and `Stored` over an empty repository and over a seeded package, on a local repository, or on a remote one for a format
without the class local).

**The longest sort key** ([Q-API-109820](../spec/api-and-ui.md#q-api-109820--a-versions-sort-key-has-one-bound-held-once-for-every-format)).
The check builds versions of up to 1,024 bytes from the sample. A format whose order ranks strings its upload refuses (RPM, Hex) names the
longest version it stores as the fixture's `LongestVersion`.

**A pre-release of the data** ([architecture.md](../spec/architecture.md) Q-ARCH-1507). `Prerelease(version)` is the number's rule, and the
only one a format writes. A format whose data flags a pre-release its number does not (Open VSX's `preRelease`) declares it once:

1. `catalog.Facts.PrereleaseFlag` names the flag's source in a sentence (VSX: `prereleaseFlag` of [view.go](../../internal/formats/vsx/view.go)).
   `Register` refuses it beside `Exposure.Versions` and without a view.
2. Its commit hands the flag in `formats.NewVersion.Prerelease`; the host's writer stores it or `Prerelease`'s answer.
3. Its catalogue sets `discover.FlagPrerelease`, and its mirror plan `discover.Item.Prerelease`, from the data alone.
4. Its fixture names the flagged versions in `ViewFixture.Flagged` and seeds them flagged.

The view then reads the stored flag (lists, the filter, the latest, the page). Everything else asks one rule, `discover.PrereleaseRule`
of `formats.PrereleaseRuleOf(format)`: the number's answer, and a catalogue's or a plan's flag only where the format declares it
(Q-ARCH-1508). Both engines answer alike: the catalogue's engine adds and drops `FlagPrerelease` by it (the badge, a preview, a
download's `queue.Picker`), the mirror engine marks a plan's items by it (Q-REPO-729), and a plan that leaves versions out before it reads
them asks `discover.BoundsOf(u).LeavesOut(version, flagged)`, which reads it too (Q-REPO-728, Q-REPO-730). The kit's checks 11, 22 and 28
fail a copy of the number's rule, and a flag without the declaration.

```mermaid
flowchart LR
  F[Facts.PrereleaseFlag] --> C[commit: NewVersion.Prerelease]
  P[ViewAdapter.Prerelease] --> W[writer]
  C --> W --> R[(package_versions.prerelease)] --> V[package view]
  K[catalogue: FlagPrerelease of the data] --> E[catalogue's engine] --> Q[queue.Picker]
  M[mirror plan: Item.Prerelease of the data] --> X[mirror engine] --> S[SelectItems]
  PR[PrereleaseRuleOf: the number + the declared flag] --> E
  PR --> X
```

**Cleanup rules: version line and protections** ([storage.md](../spec/storage.md) R-STOR-038, ADR-331). Two optional interfaces in
[cleanup.go](../../internal/formats/cleanup.go) give the cleanup rules what only a format knows. `VersionLiner.VersionLine(version)` reads a
version as its major, minor and patch (decimal digits without a leading zero) and its line ("" for one line, an OCI tag's variant otherwise),
for the conditions "not in the current major" and "older patch of an older minor"; a format without it (the table below) refuses
both with the one problem text `formats.NoVersionLine`, and `Validate` refuses it on a format without a view. `CleanupProtector.CleanupProtected`
names, of the packages of a run's page, the versions a rule never removes beyond the core's protections, by package, each with a
`formats.Protection`, read in one statement (storage.md Q-STOR-829).

A format whose version is a hash no person recognises, a commit, implements `VersionNamer`
([version_names.go](../../internal/formats/version_names.go), Q-UI-128010): `VersionNames` answers the refs and the date that name each of
the versions it is asked about, so that the download queue, the running downloads and the folders of a repository's files name them as the
package's page does (`FolderVersions` of [view.go](../../internal/formathost/view.go) finds the folders by `Classify`, Q-UI-158560). The lists
are read again every few seconds: it asks its data port once for all the versions and bounds what one call reads. Hugging Face implements it.

A format without package names may implement `ModuleLayouter` ([modulelayout.go](../../internal/formats/modulelayout.go), ADR-523): its
`ModuleLayout(config)` returns the layout a repository's setting names, by which a repository's own rules name versions and the
latest-version lookup ranks a module's (generic's `moduleLayout`, R-GENERIC-012); `Validate` refuses it on a format with a view.

| Format | Version line (`VersionLine`) | Protection (`CleanupProtected`) | Files of a version |
|---|---|---|---|
| Generic | none (no view, no versions) | none | each file its own unit |
| npm | SemVer: the three numbers, one line ([cleanup.go](../../internal/formats/npm/cleanup.go)) | every dist-tag target, local only | tarball (lead) and provenance bundle |
| NuGet | the first three numbers, a missing one `0`, a fourth below the patch | none | `.nupkg` (lead), `.nuspec`, `.snupkg` |
| OCI | a tag with two or three numbers; a variant is its line, a pre-release its release's; every other tag (`latest`, `20`, a date, four numbers) none | none: the tag is the version's only file, the manifest goes by the untagged retention | the tag item `_tags/<tag>` (lead) only |
| Debian | none: the upstream part is free text (the owner's answer to O3 of W-82) | the newest version per suite, component and architecture, local only | the package file of every architecture |
| Ansible | SemVer: the three numbers | none | the collection archive (lead) |
| ClamAV | none (a system repository takes no rules) | none | – |
| Terraform | SemVer 2.0.0: the three numbers as stored | none | the module archive (lead); a provider version's zips, `SHA256SUMS` and its signature |
| Hugging Face | none: a version is a commit ([view.go](../../internal/formats/huggingface/view.go)) | every commit a branch, a tag or a named revision of the remote's stored documents names, but for a name the remote learned the upstream deleted (Q-HF-15490); of a local repository every commit a branch or a tag names ([cleanup.go](../../internal/formats/huggingface/cleanup.go)) | the commit's files, any of them the lead; a local commit's files go together (Q-HF-86) |
| Ollama | none: a tag names a size and a quantisation, not a release (Q-OLL-17) | none needed: a list's children are blobs, never versions | the tag item; its manifest and blobs go by the references (R-OLL-005) |
| PyPI | PEP 440: the first three release segments, a missing one `0`; an epoch other than 0 is a line `<epoch>!` of its own | none | every wheel and the sdist, the first stored the lead; a wheel's `.metadata` goes with its wheel (R-PYPI-008) |
| Helm | SemVer as Helm reads it (`v1.2` is 1.2.0), one line | none | the chart archive (lead) |
| Go | the canonical version's three numbers, one line; `/v2` and up is another module | none | the module zip (lead) and its `.mod` |
| Maven | `version.Line`, which a generic repository in the Maven 2 layout reads too; a snapshot is one version with all its builds (Q-MVN-14) | none | every file of the version folder, the POM the lead (the newest build's for a snapshot); checksum files are no items |
| Alpine (apk) | none: the leading numbers are the upstream's free text (Q-APK-57) | none | the package file of every architecture directory |
| Conda | the leading numbers of the first three components after the epoch; an epoch is a line `epoch <n>` of its own (Q-CONDA-60) | none | the package file of every subdir and build |
| RPM | the epoch is the line, the version's first three numbers the numbers; the release does not count ([cleanup.go](../../internal/formats/rpm/cleanup.go), Q-RPM-82) | none | every binary package of the `<EVR>` |
| Cargo | SemVer, one line; a 0.x stays major 0 (Q-CARGO-58) | none | the `.crate` (lead) |
| Composer | the first three of the four numbers; a dev branch is a line `dev-<branch>` of its own | none | the archive (lead) |
| RubyGems | the first three numbers of the release, a missing one `0` | none | the `.gem` of every platform |
| pub | the three numbers, one line; a pre-release and a build count in their release's ([cleanup.go](../../internal/formats/pub/cleanup.go)) | none | the archive (lead) |
| CRAN | the first three numbers, a missing one `0`, one line ([cleanup.go](../../internal/formats/cran/cleanup.go), Q-CRAN-74) | none | every package file of the version, the first stored the lead |
| Hex | the three numbers, one line; a pre-release counts in its release's ([cleanup.go](../../internal/formats/hex/cleanup.go)) | none | the tarball (lead) |
| Conan | the first three numbers of the version part, one line per user and channel (`1.2.3@acme/stable` is line `acme/stable`); a version whose first item is no number has none ([cleanup.go](../../internal/formats/conan/cleanup.go), Q-CONAN-65) | none | every file of every recipe revision and binary, the newest recipe revision's `conanfile.py` the lead |

The files of a version are the items linked to it (`items.version_id`); removing all of them in one `RemoveIn` keeps each format's
documents consistent, which `TestR_<FMT>_…_TheRemovalOf…WithoutARequest…` in the format's integration area shows (npm, NuGet, Debian,
Ansible, OCI; the helpers are in [versionfiles.go](../../test/integration/testenv/versionfiles.go)).

## The registry

`formats.Register(f)` (called from `internal/formats/all`) validates the format, puts its facts into `catalog.Default()` and keeps the format
for `Lookup` and `List`. It panics on:

- an invalid or reserved ID, a duplicate ID;
- a `ContractVersion` that is not the contract's;
- a package view (`View()` not nil) without `Descriptor.VersionFetch`: which downloads are fetches of a version (`FetchLeadFile`, `FetchAnyFile`,
  `FetchDocument`, `FetchLeadName`; R-API-079, ADR-205, ADR-821), the rule the package view counts a version's downloads and its last download by;
- a class without its adapter (`Remote` listed and `Remote()` nil) or an adapter without its class;
- the class `remote` without `Descriptor.Probes` (the requests that name exactly one version or file without fetching it, whose handlers call
  `Host.Remote().Probed`, R-REPO-065, ADR-207) or a `NoProbe` reason, and a probe on a route the format does not have, that serves neither
  the class `remote` nor the class `virtual`, whose method is not GET or HEAD or that says nothing of what it names;
- package names and the class `local` without an `ItemsCopier` or a `NoCopy` reason, or with both, and `CopyRenames` or a `MoveKeeper` without a
  `VersionCopier` ([checkCopy](../../internal/formats/formats.go), R-STOR-019, ADR-480);
- the class `remote` without `Descriptor.Catalogue` (the lookup by exact name, and for search and levels each the call or a one-sentence
  reason, never both) or without `Descriptor.VersionCanon` (the canonical form of a version, `catalog.VersionCanon`), and either of them on
  a format without the class, and a remote adapter that does not implement `formats.Catalogue` ([remote-curation.md](../spec/remote-curation.md)
  R-CUR-006, R-CUR-007, [checkCatalogue](../../internal/formats/catalogue.go)); a format without package names inverts it: its remote
  declares neither and implements no `formats.Catalogue` (Q-REPO-545), and may skip kit check 22;
- a `DataPort` that is no interface type;
- a format whose `Signatures()` is nil, or whose declaration says neither its kinds nor why it has none, says both, or leaves a field of
  a kind empty or outside the roles and schemes of [signatures.md](../spec/signatures.md) R-SIG-001 (R-SIG-022, Q-SIG-43); a format
  without signatures returns `formats.NoSignatures(reason)`;
- a route set that is not servable: a route without name, method, template, handler, kind, action or example; a name used twice; a route
  that does not match its own example; an example that another route of the same method (and an overlapping class set) also matches; routes under a protocol base
  path other than `/api/<id>/{project}/{key}/` (the format that declares `catalog.Facts.RegistryRoot` has `/v2/{project}/{key}/` instead, and the catalog refuses a second one; a format served at `/files/` has `catalog.FilesBasePath`, and each of its routes is a `GET` of the classes remote and virtual alone, without the API-key header, the Token scheme, the Hub spelling, a download grant or an identity); a route of a class the format does not support;
- a format that is system only (`catalog.Facts.SystemOnly`, ADR-225: its one repository is the product's, [clamav.md](clamav.md)) and has
  a route of the kind `Upload`; the catalog refuses one with the class `remote` or `virtual`;
- a bound path (`catalog.Facts.BoundPaths`) that is not literal below `/.well-known/`, is declared twice or by a second format, is declared
  by the registry root's format, or is not the template of a GET route of the format ([below](#a-path-at-the-root-of-a-bound-host));
- a refused key (`catalog.Facts.RefusedKeys`, a key the format's clients read as a part of its protocol, R-REPO-002) that is no repository
  key or stands twice, keys without `RefusedKeysReason` or a reason without keys, or an upstream preset whose id is one;
- every rule of the catalog (class set, layout, pattern subject, name rule, exposure).

`formats.Validate(f)` runs the contract checks without registering. The exposure facts of the catalog come from `Format.Exposure()`: no adapter
means not exposable, and the adapter's `Dimensions` and `catalog.Versioning` are what the decision point reads. The composition root
freezes the catalog ([wire_formats.go](../../internal/app/wire_formats.go) `wireFormats`) before the replica serves.

`Register` also records the format's [`Capabilities`](../../internal/formats/formats.go) once (`CapabilitiesOf`, read back with `CapabilitiesFor`;
the remote adapter's part, `RemoteCaps`, with `RemoteCapabilities(id)`): every optional interface of the contract, which
[the tables of R-ARCH-008](../spec/architecture.md#r-arch-008--format-plug-in-contract) list with their fields and what each is for. From seven
of them `Register` derives a fact of `catalog.Entry`: `Ecosystem`, `ImageEcosystem`, `Spellings`, `SpellingRewrite`, `DocumentRewrite`, `Mirror`
and `Hint`. The host's view bridge (`formathost.NewViewAdapters`) takes `Deprecations`, `ViewRanker`, `ViewWikiFinder` (the package search over wiki text, Q-API-568), `ViewEmbedder` (the management API's
`…/icon` and `…/license`), `DependencyRanges`, `ViewLatest`, `ViewHolderMarks` (the marks of each repository's copy of a version, Q-UI-2184), `FileNames` (the words for a file or a folder named by a content address, the member `label`, Q-UI-2625, Q-UI-143390; its argument `shown` is the caller's own decision, which a format that takes the words from another file, a manifest's from its tags, asks once for all of them, Q-UI-158560) and `ViewCurrent` (the version each remote's stored index lists as current, Q-CRAN-120); `createUploadToken` answers from `ScreenPublisher`; a file's `downloadUrl` takes the path `DownloadPather` answers, and the explanation of a virtual repository reads a client's path as the path `StoredPather` answers ([resolution_api.go](../../internal/api/v1/resolution_api.go), Q-REPO-689); `formathost.NewPackageScripts` takes `Scripts`
([packages_api.go](../../internal/api/v1/packages_api.go)); the files handler
([handler.go](../../internal/api/rawfiles/handler.go)) hands a `PUT` into a repository of a `RawDeployer` to the format dispatcher's route
([files.go](../../internal/api/dispatch/files.go)). A format
whose names group declares `Facts.Namespaces` (`catalog.NamespaceRule`, R-UI-220); a format's audit routes read the scanning through
`Host.Vulnerabilities()` ([vulnerabilities.md](vulnerabilities.md)). The remote adapter must be a stable value, because the instance `Remote()`
returned at `Register` is the one recorded. What the engine does with them is in [proxy.md](proxy.md#what-a-format-adds-to-the-engine).

## The request path of a format route

```text
chain 1-7 (recovery, trace, log, in-flight, address and host, authentication, rate limit)
     authentication asks Dispatcher.APIKeyRoute (steps 1-4 below, then Route.APIKey) where the API-key header decides (Q-AUTH-186),
     and Dispatcher.ConstantRoute where it reads no credential at all (Q-ARCH-1500); Dispatcher.QueryCredentialRefused, a request
     whose query names the format's Descriptor.QueryCredential, is 401 before any credential is read (Q-ARCH-1505)
  -> dispatch.Dispatcher.ServeHTTP
     1  qname.ParseAddress: /api/<id>/<project>/<key>[~cache]/<rest>; one segment, a "%" in a named segment or a project or key of the wrong shape is no address
        (404 repository_not_found in the format's shape, nothing asked); rest stays escaped
     2  a family of its own below the prefix (the exchanges of npm and ovsx) only where the endpoint's surface holds it
     3  repository.CleanPath(rest) -> 400 invalid_path            (before authorization)
     4  Format.Match(method, rest) -> route and params | 404 | 405 with Allow;  the route name labels the request
        a route that declares Constant: formats.ServeConstant, and nothing below runs (Q-ARCH-1500)
     5  edge.Resolve -> the request's holder: subject (with the endpoint), index, the qualified name made known
     6  coarse DecideOn: the route's action on the repository, kind from the route; the exposure ceiling first
     7  Repos.ByName(project, key); deleting or another format -> 404 repository_not_found; disabled -> 404 repository_disabled
     8  a class the route does not serve -> a virtual write goes to Resolver().DeployTarget, else 405 with Allow
     9  formats.Request built (rq.Endpoint: name, Rules, CacheFill, exposure fingerprint and view, from the listener and the index),
        Host.Begin(rq) (state of the request; its finish function closes the spools); formats.ServeRoute (content headers, recovery, WriteError)

rawfiles.Handler.serve (/files/<project>/<key>/<rest>): clean path, Bastion marking files.get, then
  -> dispatch.Dispatcher.ServeFiles   a file's GET or HEAD of a remote or virtual repository of a format served at /files/ (Q-ARCH-1172);
                                      every other request returns false before step 4 and stays the files service's
     4  Format.Match; 5-9 as above, without a second marking, refusals as problem details (filesShaped)
```

`rq.Endpoint` is what a format knows of the endpoint ([endpoints.md](endpoints.md#package-formats-on-an-endpoint-r-ep-018-r-ep-019)):
`Exposure` is the view a format's own filter takes (`Package`, `Version`; npm reads `Tag` through an interface of its own, Q-ARCH-257), read with `ExposureFingerprint` from the request's index, nil where the endpoint does not
restrict; `Rules` forbids member names in answers; `CacheFill` is folded into every populate decision by the core.

**A repository is addressed by project and key (Q-REPO-212).** The key is unique within its project, so every comparison and every cache key in this
path uses the `qname.Repo` (`rq.Repo.Name`, `Request.Addressed()`, `Refusal.Name`), never the bare key. Step 5 and 6 run on the qualified name before the
lookup of step 7: a project the caller cannot see answers exactly like a repository that does not exist (R-AUTHZ-016). Every URL a format returns to a
client (tarball URLs, NuGet `@id`s, registration and flat-container bases, the service index) is built by `Links` ([links.go](../../internal/formathost/links.go))
from the format's `ProtocolBasePath` template (`/api/npm/{project}/{key}/`) through `qname.ProtocolBase`, which escapes each value as one path segment; the
cache view is the same address with `~cache` on the key only. The metrics label `repo` and the audit `repository` hold `Name.String()`, `web/npm-all`.

Every error of steps 1 to 8 is rendered by the format's `WriteError`. The chain's own refusals (401, 421, 429, 503) on the prefix are rendered by
it too: [errors.go](../../internal/api/dispatch/errors.go) registers it with `Router.HandleErrorShape`, and `httpserver.Problem` consults the table by path
prefix ([router.go](../../internal/httpserver/router.go), [context.go](../../internal/httpserver/context.go)). A format's `WriteError` therefore must not call
`httpserver.Problem`. The dispatcher keeps each format behind `challenged`, which hands `WriteError` the error after `httpserver.PackageChallenge`: the
decision point's 401 to a caller without a credential carries the generic `Bearer`, and a format that passes the error's challenge on sends
`Basic realm="quader"` to a package client and `Bearer` to a browser all the same (Q-AUTH-235).

A handler answers an item it does not hold with `errs.NotFoundBecause("<why>")`, never a sentence of its own: the client reads "The resource
does not exist.", as for a hidden item, and the cause goes to the debug log line `a format route answered not found` of `renderError`. A
protocol that names a `404` by the route (OCI's `MANIFEST_UNKNOWN`) derives the code in `WriteError` from `formats.RouteOf(r)`, so the hidden
answer gets it too (`unknownOn` of [oci/errors.go](../../internal/formats/oci/errors.go)). Kit check 30 compares the two (Q-ARCH-1260).

The handler decides on the concrete package or path with `Host.Authorize(ctx, rq, Target{...})`: the host completes the coordinate (repository, class, format, the
request kind of the route), decides on `rq.Index`, then applies the repository's include and exclude patterns to the package name or the path (404 for a read,
403 `not_admitted` for a write). A target that names a package names the canonical path of the document or file the route serves or writes as well
(npm's `documentTarget` and `tarballTarget`, NuGet's `docSpec.path` and the file paths): the decision point refuses a package without a path to every
grant with path patterns, and kit check 13 fails the handler (Q-AUTHZ-250). The same holds for the targets of `CheckOwnership` and `Claim`. A write that
writes or removes several files decides each of their paths, whether or not a file is there: a few with `Authorize` (npm's provenance bundle, NuGet's
`.nuspec` and `.snupkg`), many with `Host.PathsAllowed`, which decides a list without an audit event, followed by the `Authorize` of the first path not
held for the refusal (npm's unpublish, `mayDelete`; Q-AUTHZ-256). What a removal through `PackageWriter.DeleteItems` takes besides
the paths it names (the other files of a folder) the host decides as it removes them: the writer of `Host.Write` passes
`removalAllowed` as `items.RemoveSpec.Check`, which decides every file of the removal with `PathsAllowed` and refuses the whole
removal with the audited refusal of the first file not held (Q-AUTHZ-257).

A version is decided as its package (Q-AUTHZ-255): a format filters a document's versions by the endpoint's exposure view only, and states
no rule of its own for path patterns: `CatalogEntry` derives the test the writers refuse a pattern inside a package by from its
`Classify` and `PackageDocumentPath` ([inpackage.go](../../internal/formats/inpackage.go)). In the kit, `formattest.Resolver` answers `ReadScope` from the host's `Allow`, or from `HostOptions.Reader`, which names the packages a
caller reads and its read set; a test's own resolver embeds it. An allowed write decision is remembered with the request and recorded in the transaction of the write
(`Ingest().Commit` and `Host.Write`), where the generic layer records its own (R-AUTHZ-029). Before that transaction opens, the host
authenticates the request's credential again (`Options.Credentials`, Q-AUTH-612), takes the subject with the groups the principal holds
now as the request's, and decides every remembered write again on a new index
(`Host.recheck`, the commit-time re-check of R-AUTHZ-015, Q-ARCH-225): a token revoked, a session ended, a group left or a grant removed while a body
was arriving refuses the write, the new decisions are the ones recorded, and the request decides on the new index from then on, so
`Claim` and `AutoClaim` in the transaction see it too.

**Ask before you write.** `Commit`, `Link` and `Finalize` need an allowed `deploy` of the request for the lead and every companion, on the
stored path or on the package `Classify` gives it (`Host.decided`), and `Host.Write` any allowed write on the repository; else the request
answers `500` and stores nothing
([Q-ARCH-1580](../spec/architecture.md#q-arch-1580--a-commit-needs-an-allowed-decision-on-its-path-or-its-package)). The kit's Host does the same
([formattest/decided.go](../../internal/formats/formattest/decided.go)): a test that commits with a request of `NewRequest` calls
`h.Authorize` first, one that seeds without a request passes nil, a copy's test uses `h.WriteCopy`.

**Ask for what you serve.** On a route that is no `Download`, `Items().Serve`, `Open` and `OpenRange`, `Ingest().Stored`, the
remote's `Artifact`, document reads and `Query`, and `Resolver().Artifact` hand out a path of the class `Content` only after an
allowed `read` of that path, or of a file of the same package (`requestState.handsOut`); else the request answers `500` and serves
nothing
([Q-ARCH-149870](../spec/architecture.md#q-arch-149870--a-read-of-stored-content-needs-an-allowed-artifact-decision-on-its-path-or-its-package)).
The kit's Host does the same (`mayHandOut` of [formattest/decided.go](../../internal/formats/formattest/decided.go)), so a handler
that decides on a document and serves a file fails your format's own tests. A route that builds a document out of stored content
declares `ContentAsDocument`. A function of a data port that opens a blob needs a line in
[blobreaders.go](../../internal/archtest/blobreaders.go) that names what calls it, and one that calls `Remote().Exchange` a line
there that names what it reads. `ProbeContent` reads what is stored through `u.Artifact` of the upstream it gets, never through
`Items()`.

A link an answer hands a person to a screen of the web interface (npm's `links.npm`, Hugging Face's redirect, NuGet's licence page, a
delivery refusal's "Ask for it at") is `rq.Host.Links(rq).Page(route)`, never `Base()` and a hand-written path: the screens live below
`/ui/` on the web interface's origin, which on a further endpoint is its `ui_base_url` (`server.base_url` by default), not the
response base URL ([Q-EP-111](../spec/endpoints.md#q-ep-111--every-link-to-a-screen-is-built-on-the-web-interfaces-origin-below-ui)).
`Page` answers `""` on an endpoint whose `ui_base_url` is empty: leave the link out, never print an empty address
([Q-EP-113](../spec/endpoints.md#q-ep-113--an-endpoint-that-names-no-page-answers-without-the-link-and-offers-no-browser-login)).

## The storage hooks

The item store ([items.md](items.md)) runs `items.Hooks` inside the transaction of a commit and of a removal. `formathost.Hooks` is the implementation:

1. It finds the format of the event's repository (`RepoRef.Format`); a repository of an unregistered format has no hook.
2. It binds a `PackageWriter` to the transaction (property writes only below the format's `PropertyPrefix`, package rows and item removals only in the event's repository,
   Q-ARCH-260) and fetches the format's data port. The writer attaches the signal `metadata_changed` itself, once per package the transaction raised
   (`packages.Writer` with `packages.WithRaised`, Q-ARCH-259); a format does not call `Notify` for a publish, a tag change, an unpublish or a restore. `Notify` is for the areas
   a descriptor lists in `NotifyAreas` (`catalog.FormatAreas`: today `metadata_changed` alone), for a change that raised no package row: npm's `OnFill` after it replaced a stored remote document.
3. It calls `OnCommit` (with `Origin` upload or fill, the inspection and payload of an upload, `Replaced`) or `OnItemsRemoved` (each removed item with the
   version it belonged to and the SHA-256 of its content, which the item row no longer carries when the hook runs: NuGet's tombstone reads the SHA-512 of the blob by it, Q-NUGET-39).

The task `remote-cache-cleanup` tries the files of a batch that fails one by one, so one its format refuses to let go keeps no other
(Q-STOR-859). Every batch reads the repository's period again under the lock of its settings (`Cleaner.batch`, Q-ARCH-114060). It
removes metadata entries without the item store, so `formathost.Hooks.OnDocumentsRemoved` is called by the
task itself ([cleanup.go](../../internal/remotecache/cleanup.go), `cleanEntries`): once per batch of at most 500 removed entries of one
repository, in the batch's transaction, it binds the writer and the data port as above and calls the remote adapter's `DropDocumentRows`
when the format has one (storage.md R-STOR-045, Q-STOR-787). A Debian index stored as a by-hash file reaches the same drop through
`OnItemsRemoved` of the file part ([deb/remote_rows.go](../../internal/formats/deb/remote_rows.go)). An update that changes a setting the
format names in `Facts.UpstreamEvidence`, or the upstream address of a format with a `NameServer`, reaches it too, through `remotecache.DropDocuments` in the update's transaction, with every
document of the remote and `RemovedDocuments.Evidence` set: the format drops as well what it keeps beside the documents that the old value
checked or the old address answered (Hex's key lists, RPM's roots), and the fills of such a format share the lock of the repository's settings
and take its row before the entry (`proxy.SettingsChecked`, `proxy.AddressBound`, repositories-and-proxy.md Q-REPO-720, Q-REPO-722,
Q-REPO-85600). A format with a `NameServer` that keeps facts of its upstream outside the engine's documents stores them with the address,
or drops them here.

```mermaid
flowchart LR
    T[remote-cache-cleanup] -->|files, batch tx| I[items.Store.RemoveIn] --> R[OnItemsRemoved]
    T -->|entries, batch tx| E[RemoteCacheUnusedEntriesDelete] --> D[Hooks.OnDocumentsRemoved] --> F[DropDocumentRows]
    U[update of an UpstreamEvidence setting] -->|update tx| X[RemoteCacheDocumentsDrop] --> D
```

**A path built from a body is checked before it is stored.** A format that makes a file's path from a name, a version or a document asks
`formats.CheckPath` first and refuses it in its own words. The item store refuses it otherwise, with `400 invalid_path`.

**One request, one transaction.** Everything one client request writes commits in one transaction (R-ARCH-009). A request that stores more than one file passes the lead to
`Ingest().Commit` and the others as `Commit.Companions` (`formats.Companion`: its spool, path, media type, an own payload, and `Generated` for a file the format derived from the
lead, such as a package's generated manifest; npm's provenance bundle is one, NuGet's `.nuspec` will be; a Terraform provider version is a lead zip with its other zips, its signed `SHA256SUMS` and the publisher's files as companions). The item store commits the blobs of all files with one link transaction
(`blob.Store.CommitAll`) and links the lead first, then each companion in order, each with its own `OnCommit` (`CommitEvent.Lead` is the lead item on a companion's event, so the
hook of a companion finds its version through the rows the lead's hook wrote a moment before) and its own audit row; a failure of any of them leaves none of the files, the blob rows
of the written objects included (they are queued for the collector). A companion goes with a lead that changed: when the lead is identical to the content at its path, `Committed.Identical`
is true, nothing is written, the companions included, and `Committed.Companions` is empty. The companions take the lead's `CreateOnly` and `MayOverwrite`: the format decided the write as a whole.
`Commit.MayReplace`, without `MayOverwrite`, names the one content the lead may replace (the SHA-256 the format read and decided for, OCI's
growing attachment tag, Q-OCI-328); companions do not take it.

A route that removes the files of a version calls `PackageWriter.DeleteItems(repo, paths...)` from inside `Host.Write`: the host's writer hands the paths to
`items.Store.RemoveIn` in the same transaction, which tells `OnItemsRemoved` there, so the route's checks and the format's side rows commit with the removal (npm: [npm.md](npm.md), Q-NPM-27).
Only the writer of a request removes (`formathost.ItemRemover` on the host's item store); the writer of a hook answers `errs.Internal`.

The writer is bound to the request when the commit came through `Host.Ingest().Commit`; a fill or the `items-delete` job has no request, so `Claim` and `AutoClaim`
refuse there. The sync delete and every batch of the delete job run the removal hook, which is how a delete of an npm folder through `/files/` raises `rev_seq`.

`files.Formats` ([formats.go](../../internal/files/formats.go)) is the generic layer's seam: `FilesSeam` in [hooks.go](../../internal/formathost/hooks.go) implements it over the
registry. `Classify` gives `/files/` and the items API the coordinate of a path (package and version, and whether the repository's patterns match names,
Q-AUTHZ-160); `ServeCheck` makes the `/files/` GET of a tombstoned tarball a 404; `RawDeploy` lets `/files/` deploy only into a format whose
`ProtocolBasePath` is `/files/{project}/{key}/` (409 for every other format, before the body, Q-ARCH-223); `CheckRemoval` asks the ownership of every
package whose files a delete removes, in the removing transaction (Q-AUTHZ-161). For generic, classification, the check and the raw deploy
change nothing.

## Format settings

A format with settings of its own (npm: `latestGuard`, `serveRemovedVersions`, `latestStrategy`, `distTagStrategy`) keeps them in the member of the repository document that is named
after the format (R-REPO-004). Four pieces make it one mechanism, and none of them is the format's own SQL:

| Piece | Where | What |
|---|---|---|
| The schema | `catalog.Facts.SettingsSchema`, a JSON Schema 2020-12 the format embeds ([npm settings.schema.json](../../internal/formats/npm/settings.schema.json)) | The root is an object with `additionalProperties: false` (a misspelt setting is refused, R-REPO-008); a property may name the classes it applies to in `x-quader-classes`; every property has a `title`, the label of its field in the web UI (sentence case, its unit included), and a property with an `enum` has a label for each value in `x-quader-enum-titles`, which the select shows. The title, the description and the value labels are the texts the form shows to users, so they are plain words: no requirement or decision ID, no HTTP status, no error code, no configuration key or member name, no `null`, a limit in words, and a description of one or two sentences that says what the setting does and when to change it; the wording of the specification stays with the format's spec page and the OpenAPI member (R-UI-088, Q-UI-79; `TestR_UI_088_EverySettingOfAFormatHasATitleAndPlainTexts` checks every schema under `internal/formats`). `Register` compiles it and panics on a schema that does not compile, breaks the first two rules, or marks a member `writeOnly` or `format: password` (a setting is returned in clear; a credential is a sealed secret, H-303) |
| The validator | `catalog.Entry.ValidateSettings(class, raw)` ([settings.go](../../internal/formats/catalog/settings.go)), on `github.com/santhosh-tekuri/jsonschema/v6`, the library `kin-openapi` uses (one version, in `go.mod`) | Reports every violation with a JSON Pointer inside the member (`invalid_value`), and a setting of another class as `not_applicable` |
| The member | `repository.Settings.NPM` and `formatMembers` in [document.go](../../internal/repository/document.go) | Decoded strictly with the rest of the document, stored in `repositories.config` in canonical form (key order, no spacing, so a read-back is byte-equal), validated in `validateFormatSettings` ([validate.go](../../internal/repository/validate.go)) at `/<format>/<pointer>`: 422 `validation_failed`. The member of one format on a repository of another is `invalid_value` with the reason `not_for_kind` |
| The reader | the format reads its member from `rq.Repo.Config` (npm: `settingsOf`, [settings.go](../../internal/formats/npm/settings.go)) | Defaults for what the document leaves out. The format never validates what the service validated |

`formats.Validate` refuses a format that declares a schema and has no `formatMembers` entry, and a format named like another member of the document (`repository.IsReservedMember`). The schema is
served as `settingsSchema` of `GET /api/v1/formats`, and the creation form and the settings page render the member from it, labelled with each member's `title` (R-ARCH-004, [web-ui.md](web-ui.md#the-repository-settings-form-rendered-from-the-formats-schema)):
a setting needs no UI code as long as it uses the rendered subset (objects, booleans, enums, strings, integers, numbers; `title`, `description`,
`default`, `x-quader-classes`, `x-quader-enum-titles`, `x-quader-host-defaults`), and its `description` is the text the form shows, in the reader's language
([The texts in both languages](#the-texts-in-both-languages)). The OpenAPI schema of the
member (`<Format>Settings`, `NpmSettings`) is written by hand and describes each setting for the API reader;
`TestR_ARCH_008_EveryFormatsSettingsSchemaHasItsOpenAPIMember` ([format_settings_test.go](../../internal/api/v1/format_settings_test.go))
fails on any difference to the registered schema. A format with settings adds its member to `repository.Settings` and to
`formatMembers` ([document.go](../../internal/repository/document.go)); which formats have one: the column **Settings of its own**
of [format-capabilities.md](format-capabilities.md#repositories-and-clients).

### The texts in both languages

The form shows a schema's texts in the reader's language (R-UI-088, Q-UI-79 as amended on 2026-12-03). The schema stays the one source of
the English; a generator turns each text into a unit of the web's translation, so a German text is written once, by hand, beside every other.

```mermaid
flowchart LR
  S["each format's<br/>settings.schema.json"] -->|go generate ./internal/formats/all| T["setting-texts.generated.ts<br/>one $localize per text"]
  T -->|make web-i18n| X["messages.xlf"]
  X --> D["messages.de.xlf<br/>German by hand"]
  T --> F["settingNodes:<br/>label, description, value labels"]
```

| Text of a member | Unit ID |
|---|---|
| `title` | `format-setting.<format>.<path>.title` (`format-setting.npm.audit.mode.title`) |
| `description` | `format-setting.<format>.<path>.description` |
| a label of `x-quader-enum-titles`, of the member or of its `items` | `format-setting.<format>.<path>.value.<value>` |

A format that adds or changes a text runs `go generate ./internal/formats/all` ([settingtexts](../../internal/tools/settingtexts/main.go)), then
`make web-i18n`, and writes the German target of each new unit in the formal register ([GLOSSARY.md](../../web/src/locale/GLOSSARY.md)).
`TestR_UI_088_EveryTextOfAFormatsSettingsHasAGermanUnit` fails until the table matches the schemas and every unit has a German text that
translates the schema's English; `make generate-check` and `make web-i18n-check` fail on the same drift.

## The guide of a format

R-UI-049, R-API-053, Q-ARCH-235. `Guide()` returns the sections of the format's guide: what a repository of each class is and how each client
configures, signs in, installs, publishes, maintains, audits and keeps lockfiles through it, what an endpoint with exposure rules changes, and a
troubleshooting table. The API ([guide_api.go](../../internal/api/v1/guide_api.go), [http-api.md](http-api.md#the-guides-of-the-formats-r-api-053))
filters the sections by the class and the client, orders them by topic, runs each through `formats.ExecuteGuide`, rewrites the token references by the
reader's credential mode and renders the Markdown with the README renderer; the setup snippets of the reader's client travel beside the sections
(`Guide.snippets`, R-API-070), and the page **Set up client** places them above the sections. A section that renders to white space only is left out,
which is how a section speaks to some readers only (`{{if .ExposureRules}}`, `{{if not .Anonymous}}`); the guide of a repository also leaves out the
topics `publish` and `maintain` for a reader who may not publish there (`keepsSection`).

| Field of `GuideSection` | Rule |
|---|---|
| `ID` | Stable and unique, `<format>.<name>`; the screen words the heading by it |
| `Title` | The heading in English. The screen shows it in the reader's language from `guideTitle` of [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts), one unit `guide.title.<ID>` per section with this English word for word and its German in `messages.de.xlf`; [guide_titles_test.go](../../internal/formats/all/guide_titles_test.go) fails for a section without them (Q-UI-86) |
| `Topic` | One of `formats.GuideTopics()`; the required ones (`what`, `configure`, `authenticate`, `install`, `troubleshooting`) must cover every class and client |
| `Classes`, `Clients` | Whom the section is written for; empty is everyone |
| `Markdown` | `text/template` over `GuideData`; the text may speak of "the snippet", which the page shows above it (`SetupData` plus `Class`, `Client`, `PublishTarget`, `Anonymous`, `ExposureRules`, `TokenEnvVar`, `CertificateURLs`, `ProjectVirtual`); `.Repository` is empty in the guide of a format, whose addresses carry `<repository>` |

Rules for the text: describe only what the format does as built and name what a user would try and is not built as not available; put a credential
only as a token reference (`${QUADER_TOKEN}`, or the spelling the file expands) in a fenced code block; keep sub-headings (`###`) unique across the sections, because each section's HTML gets its heading
anchors from the README component; pin each fact a test can hold (codes, quoted texts, defaults) in the format's tests (npm:
[guide_test.go](../../internal/formats/npm/guide_test.go)). Every format with clients embeds one Markdown file per section (`internal/formats/<id>/guide/`, [npm guide/](../../internal/formats/npm/guide/)); generic's guide is for its local class and its clients curl, wget and PowerShell, with a section of its own per client for the
topics they do differently (configure, authenticate, install, publish, maintain) and shared ones for the rest (R-GENERIC-016,
R-GENERIC-017, [guide_test.go](../../internal/formats/generic/guide_test.go)). A format whose items are paths writes a file's path, the
name a download is saved under, the local file and the SHA-256 as `SetupPathRef`, `SetupFileNameRef`, `SetupFileRef` and
`SetupSHA256Ref`; the API fills them for a client setup that names `path` (ADR-290).

## Content headers and error shapes

`formats.ServeRoute(f, w, rq, sameOrigin)` is the one function that runs a handler. It wraps the writer for a route of kind `Download` (file headers with
`Content-Disposition`), `Metadata`, `Computed` and `Volatile` (the same set without it, `RouteKind.WrapsContent`); a search may return package-derived bytes (titles,
descriptions) under those headers, but serves no stored item (Q-ARCH-258). On an endpoint with rules it also words the error of every virtual route as the
addressed repository's and removes `Cache-Status` and `Quader-Resolved-From` (R-EP-018, [endpoints.md](endpoints.md#package-formats-on-an-endpoint-r-ep-018-r-ep-019)); a format does nothing for it. A route of kind `Upload`, `Delete` or `Admin` is not wrapped and must return no package-derived bytes
(kit check 7). It also puts the repositories the request may name in the handler's context (`RepositoryAllowed`, Q-ARCH-260): the request's repository and the members below it. It recovers a panic (log with format and route, 500 through `WriteError`, `http.ErrAbortHandler` passes), renders an error returned before the status
line through `WriteError` without `Content-Disposition`, and aborts the connection for an error after it. `sameOrigin` is true when a session cookie authenticated the request.
On an endpoint with exposure rules (`rq.Endpoint.Rules`) its writer removes `Cache-Status` when the status line goes out, from a handler, an engine or an
error's headers alike (`trackWriter.scrub`, Q-EP-60; `TestR_EP_018_NoCacheStatusOnAnEndpointWithRules`), and on every endpoint from a `404`,
which must match a hidden item's; `errs.LogAnswer` logs an error's value as `cache_status` (Q-ARCH-1254).

## What a Bastion needs of a format

A Bastion ([bastion.md](bastion.md)) is a read-only cache in front of a main installation. The main installation marks the
response of a forwarded request without asking the format (R-BAS-013): the dispatcher tells the marking stage the route's kind and
coarse action, the stage derives the class from the kind, the status and the caller's read shape. A format author owes five things
and writes no marking code:

| The Bastion relies on | So |
|---|---|
| `Download` is immutable bytes for a path | a route that serves bytes that change under one path is not `Download` |
| A `Metadata` or `Computed` document is the same for every caller that may read everything (`shared`) | a document that names the caller, lists the caller's groups, or answers `401` to the anonymous caller or carries its token or download grant (Terraform's mirror), is `Volatile` (npm's `-/whoami` and `-/ping`). Kit check 12 sends each such route's content case as three callers and fails on a difference; kit check 38 asks a route that refuses the anonymous caller, or stands in `NoContent`, as two signed-in ones ([Q-BAS-10460](../spec/bastion.md#q-bas-10460--an-answer-that-names-its-caller-is-volatile-and-the-kit-asks-two-signed-in-callers)). Only these two find it |
| It forwards a list of request headers | a route that reads another one gets it from no caller of a Bastion: add it to the list ([bastion.md](bastion.md), "A route that reads a new request header"); kit check 19 fails an answer that names an unlisted header in `Vary`, kit check 12 a document that differs by a forwarded one it does not name there |
| A write has a writing kind or an action other than `read` | `Upload`, `Delete` and `Admin` routes are refused for a Bastion token before the handler runs, in your `WriteError` shape (code `read_only`); nothing to implement, but the shape must render any `*errs.Error`. A read route that takes a body (npm's audit) is `Volatile` with action `read`: the Bastion forwards it after a `204` probe answer |
| `absent` means missing for every subject | look the package up with `rq.Host.Packages().Package`, the item with `rq.Host.Items().Stat` and remote content with `rq.Host.Remote()`: those lookups tell the marking what was missing. A `404` after a lookup through your own data port is `pass` (correct, slower); an `absent` `404` rests on a lookup of the package the request addresses, a file of it or its upstream document, never on an optional row of another package (kit check 25); never add a `Quader-Bastion-` header yourself, the core strips and sets them |

The mechanism is in [bastion.md](bastion.md#marking-the-write-probe-and-the-read-shape-package-3).

A Bastion serves every format through these rules alone, and a format adds no decision of its own about it
([R-BAS-058](../spec/bastion.md#r-bas-058--what-a-format-owes-a-bastion-and-kit-check-19), the owner's decision of 2026-11-22). Three
duties join the four above, and kit check 19 holds them with the first:

| The Bastion relies on | So |
|---|---|
| A `Download` answer carries `Content-Length` and a strong `ETag` that is the SHA-256 of its body, `"<hex>"` or `"sha256:<hex>"` | serve stored items through `rq.Host.Items().Serve`, which sets both; without them the Bastion passes the bytes through on every request |
| A document a `Metadata` or `Computed` route serves carries an `ETag` and answers `If-None-Match` with it `304` | the Bastion revalidates documents with conditional requests; `Items().Serve` answers them for a stored item |
| A response header of a content route's `200`, `206` or `304` is a representation header of the core (`catalog.RepresentationHeaders()`), a per-request header of the core (`catalog.PerRequestHeaders()`) or declared in `catalog.Facts.Bastion.ReplayHeaders` | a cached answer replays the representation headers and the declared ones and drops every other; OCI declares `Docker-Content-Digest`, `Docker-Distribution-Api-Version`, `Oci-Filters-Applied` and `Link`, Ollama `Docker-Content-Digest`, Hugging Face its error, commit, Xet and linked-file headers. Names are in net/http's canonical form, and `Register` refuses a declaration of a header of the core, a hop-by-hop header, `Set-Cookie` or a name with the prefix `Quader-` |
| WriteError answers a rate limit (`errs.RateLimited`) with `catalog.Facts.Bastion.RateLimited()`: `RateLimitedStatus`, 429 when it is 0, otherwise 429 or 503 | the Bastion's own rate-limit refusals of the format take it; the ClamAV definitions and Ansible Galaxy declare `503` (freshclam's cool-down, ansible-galaxy's response cache: [Q-BAS-451](../spec/bastion.md#q-bas-451--ansible-galaxy-answers-a-rate-limit-503-because-ansible-galaxy-does-not-survive-the-retry-of-a-429)) |
| WriteError tells a rate limit's wait in `Retry-After` capped by `catalog.Facts.Bastion.RetryAfterMax` (0: the whole wait; otherwise whole seconds), `BastionFacts.CapRetryAfter` | the Bastion's own refusals of the format tell at most that wait ([R-BAS-091](../spec/bastion.md#r-bas-091--the-longest-wait-a-formats-client-is-told-and-the-interface-version-7)); NuGet, Ansible Galaxy and Conan declare their `maxRetryAfter` of 30 s, declared in the descriptor from the same constant their `WriteError` uses |
| A header the format's client reads on an answer the Bastion only passes on (a refusal, a `Volatile` answer) is a representation header of the core, one of the Bastion's fixed list (the framing, `Retry-After`, `WWW-Authenticate`, `Allow`, `Link`, `Docker-Distribution-Api-Version`, `Location`) or declared in `catalog.Facts.Bastion.ReplayHeaders` | a Bastion passes an answer of the main installation on with that allowlist alone ([R-BAS-099](../spec/bastion.md#r-bas-099--a-bastion-names-nothing-of-the-main-installation) row 5); npm declares `Npm-Notice`, the notice of an audit that left names out, NuGet `X-Nuget-Warning`, the text of a refused download. The kit judges the answers a Bastion keeps and the refusals of a download's checks `WriteError` renders for a forward (`downloadRefusals`); a header only another refusal carries is found by no check |
| WriteError renders the refusal of a write (`403 read_only`, `errs.ReadOnlyDetail`) in the `catalog.Facts.Bastion.ErrorShape` the format declares, as `errs.ReadShape` reads it: the shape's media type and members, the detail and, where the shape carries one, the code | a Bastion refuses a write itself in the declared shape ([R-BAS-095](../spec/bastion.md#r-bas-095--writes-are-refused-by-the-bastion-itself)), and the main installation's backstop refuses one that reaches it through WriteError, so a client reads both alike; declare the shape WriteError renders |
| A document published with a detached signature is declared with it in `catalog.Facts.Bastion.PairedDocuments`, each by the end of its path below the repository (`repodata/repomd.xml`, `repodata/repomd.xml.asc`), and one transaction replaces both | a Bastion fetches and revalidates the two together and never serves an index with another one's signature ([R-BAS-023](../spec/bastion.md#r-bas-023--documents-shared-for-confirmed-full-readers-per-caller-otherwise)); a signature inside the document (`InRelease`) needs no entry |
| WriteError logs a failure at the level `errs.FailureLevel(r, status, e)` names, with the logger of the request (`observability.LoggerFrom`) | a request its client gave up on writes no line at `error`, at the main installation and at a Bastion alike ([R-ARCH-023](../spec/architecture.md#r-arch-023--error-model)) |
| WriteError renders its error with `errs.ProblemFor(r, err, "")`, never `errs.ProblemOf` | the answer to a forward of a Bastion (`errs.WithBastionForward` on the request's context) then names no member repository of a remote's failure, no request ID of the main installation, and has the problem type `about:blank` (R-BAS-099 rows 3, 7 and 15), and the request record says why a `401` or `403` was refused (R-OPS-010); it reads the forward text an error carries and the neutral text of a 5xx ([R-BAS-114](../spec/bastion.md#r-bas-114--a-forwards-problems-name-nothing-of-the-main-installation)) |
| A text a handler writes on a read route that names a repository the caller did not address (a member of a virtual repository), a page of the web interface or an identifier of the installation carries the same sentence without it in `errs.WithForwardDetail`, and such an extension member is added with `errs.WithInstallationExtension`; a 5xx text that names only what the caller asked for vouches for itself with `errs.WithForwardDetail` | a caller of a Bastion reads the forward text, and every other 5xx the neutral text of its status; R-BAS-029's table of what a forward relays lists the places. No check finds a missing forward text of a 4xx (H-2323): the replays' scan of `test/integration/bastion` meets only what its replays reach |

The facts reach every Bastion in the handshake's format table ([R-BAS-057](../spec/bastion.md#r-bas-057--format-facts-at-the-bastion-the-handshakes-format-table-and-bound-hosts)),
with `catalog.Facts.BoundPrefixes()`: `/v2/` for the format that declares the registry root or `BoundRegistry`, then the declared `BoundPaths`; a
Bastion whose host the main installation binds to one of the format's repositories serves them as that repository ([Q-BAS-563](../spec/bastion.md#q-bas-563--a-bastion-serves-a-bound-host-of-every-format-and-reads-a-signed-token-request-and-a-download-grant-as-credentials-it-passes-on)). A route whose answers
cannot meet the content-address or the conditional duty is listed in the fixture's `NoBastion` with the reason. A document rendered per
caller meets the conditional duty with an `ETag` of its body and `304` to `If-None-Match`, as npm's `writeTagged`
([publish.go](../../internal/formats/npm/publish.go)) and OCI's `tagsReply` ([handlers_tags.go](../../internal/formats/oci/handlers_tags.go)) do.
A format that needs a path family INV-6 does not have, or a host root beyond the bound-host prefixes of R-EP-006, needs a decision.

**Read shapes per package: kit check 21.** A Bastion will serve a reader of one package that package's documents and artifacts from its
cache ([R-BAS-080 to R-BAS-088](../spec/bastion.md#read-shapes-per-package); the check is built, the Bastion's and the marking's sides are
not yet). The main installation learns the package of a response from the rights decisions your handlers make through the host, with no code
of yours: `Host.Authorize` with `Target.Package`, `Host.WikiReadable`, `Host.PathsAllowed` and the `MayRead` rows of the read scope (a
read set's names are rows, its fingerprint is a decision without a package)
([R-BAS-081](../spec/bastion.md#r-bas-081--the-package-of-a-response)). Kit check 21
([R-BAS-086](../spec/bastion.md#r-bas-086--what-a-format-owes-kit-check-21), [checks_package.go](../../internal/formats/formattest/checks_package.go))
holds three duties:

| The Bastion relies on | So |
|---|---|
| Every rights decision of a content route is made before its status line | decide through the host first, then write; a decision after the status line fails the check |
| A response that draws on packages other than the one it was decided for also decides a package-less read | call `Host.Authorize` with a target that names no package for such a response (npm's audit and signature handlers do); the response then carries no package and is shared only with readers of the whole repository |
| A reader of only the response's package receives the same status, body, `ETag`, `Content-Type`, `Content-Encoding`, `Vary` and `Cache-Control` as a reader of the whole repository | a document that lists or depends on another package must take the package-less decision above |

The check stores `Fixture.OtherPackage` (a `Name` and a `Seed`) after each case's own seed, serves the case as the fixture's caller, derives the
package from the decisions the kit's host recorded (`h.Decisions()`: one package named by every decision, none package-less), and serves it once
more on the same host as a reader of that package alone: `Allow` refuses every other package and every path in no package, as the decision point does for a reader whose package shape is full (R-BAS-080). A format with package names must set `OtherPackage` and may not skip the check; the seed must store a package row of its name, no
case's answer may belong to it, and at least one case must be compared. Generic skips it with its reason. The testformat defects
`ListsAnotherPackage` and `DecidesAfterItsStatusLine` each fail it alone (`TestR_BAS_086_KitCheck21`).

It reads the `Remote` documents, the `Merge` cases and, through a virtual repository whose one member is the host a case seeds (`it/main`),
every content case again. A handler that calls `Resolver.Plan` owes one of these an answer below `400`:

| The route through the virtual repository | Give the fixture |
|---|---|
| is served by a content case or a `Remote` document | nothing |
| needs another path or another state of the member (apk's index, Terraform's `qdr_member`, Debian's `members/<member tag>/…`) | a case in `Planned.Content` |
| serves what the virtual repository holds or builds itself (Debian's indexes, RubyGems' and Conda's) | `Planned.Seed`, which prepares the virtual host |
| cannot be served by the kit | the route and the reason in `Planned.Unserved`; the entry fails once a read serves it |

Plan a file whose package only a member's rows know with `PathInfo.NameFiltered`, and decide the file on its package in the member (NuGet's
symbol files): a plan at the path itself leaves a reader of one package without members. Ask `Host.PathsAllowed` in the member, which audits
nothing, and answer a refusal as a miss with the sentence of the plan at the path; an anonymous caller keeps the challenge (`401`). Where
the path names the package (an apk file), plan the package alone. The build plan is
[bastion-package-shapes.md](bastion-package-shapes.md).

## A path at the root of a bound host

A client that reads a document at the root of a host (Terraform's `/.well-known/terraform.json`) reaches a repository through a host that
`host_roots` binds to it ([endpoints.md](../spec/endpoints.md) R-EP-006,
[Q-EP-102](../spec/endpoints.md#q-ep-102--a-declared-bound-path-is-a-route-of-its-format-and-every-other-binding-answers-404)). The format
does two things and writes no dispatcher code:

| The format | The core |
|---|---|
| lists the path in `catalog.Facts.BoundPaths`, literal and below `/.well-known/` | mounts it on every endpoint that serves packages, and the route-table check admits it there (`Dispatcher.BoundPaths`, the `CheckRouter` call of [app.go](../../internal/app/app.go)) |
| has a GET route whose template is that path (`Template: "/.well-known/terraform.json"`) | serves the path on a host bound to one of the format's repositories through that route, with the repository fixed (`rq.Endpoint.Bound`), and answers the `404` problem on any other host; the route also answers by path below `/api/<id>/{project}/{key}/` |
| may declare the route `AnswersAnonymous`, when its handler has something for a caller without a credential that names nothing of the repository (`login.v1`) | hands the handler an anonymous caller the coarse check refuses, on the bound host alone; by path that caller hears the `401` for every name. `Register` refuses the flag on any other route ([Q-ARCH-1602](../spec/architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)) |

`Dispatcher.BoundRepository(r, f)` ([bound.go](../../internal/api/dispatch/bound.go)) is the one reading of a binding for a format; it
is false for a repository of another format, so a binding leaves `/v2/` and every other format's routes as they are. A Bastion on a bound
host serves the declared path as the bound repository: the handshake names the binding and its format ([Q-BAS-563](../spec/bastion.md#q-bas-563--a-bastion-serves-a-bound-host-of-every-format-and-reads-a-signed-token-request-and-a-download-grant-as-credentials-it-passes-on)).

A request through a declared path is `rq.Endpoint.Bound`, but only the registry root's routes answer on a bound host without the project
and the key: `Host.Links` drops them for the format that declares `RegistryRoot` alone, so the links a declared path's document hands out
keep the full protocol base path ([links.go](../../internal/formathost/links.go)). Declaring today: Terraform's
`/.well-known/terraform.json`.

### A format's own `/v2/` on its bound host

A client that calls `/v2/<name>/…` on the host of a name and has no setting for a path (Ollama) declares `catalog.Facts.BoundRegistry`
([endpoints.md](../spec/endpoints.md) R-EP-022, [ADR-381](../decisions.md#adr-381--a-format-other-than-the-registry-roots-serves-v2-on-a-host-bound-to-its-repository)):

| The format | The core |
|---|---|
| declares `BoundRegistry` (refused on the registry root's format) | `Dispatcher.RegistryBinding` reads the binding once and names the format that serves `/v2/` there ([registry_target.go](../../internal/api/dispatch/registry_target.go)) |
| has GET routes whose templates start `/v2/` (`formats.IsBoundRegistryRoute`; `Validate` refuses the fact without one) | serves `/v2/<rest>` on the bound host through the route of `v2/<rest>`, repository fixed; `/v2/`, `/v2/_catalog` (empty) and `/v2/_token` stay the core's |
| names a name by `PackageDocumentPath` and its route's `PackageParam` | the token service reads a scope's name in the bound repository; the enforcement point knows the routes (`registry.BoundRegistryRoutes`) and maps each action to a token action ([formats/oci.md](../spec/formats/oci.md) R-OCI-043) |
| takes a mount (`?mount=&from=`) on one of these routes | the enforcement point drops the mount of a token without `pull` on the source, read by the route's parser in `EnforcerOptions.MountSources`, the same function the handler uses ([Q-OCI-920](../spec/formats/oci.md#q-oci-920--the-pull-check-on-a-mounts-source-is-made-for-every-route-that-takes-a-mount)) |
| sets `DownloadGrant`, `RegistryTokenGrant` and a `DownloadGrantTTL` on a route below `v2/` whose URL a client reads without a credential | `Dispatcher.DownloadGrantRoute` answers the stage below `/v2/` by the same match; the registry token's request gets a grant of the credential it narrows ([R-EP-023](../spec/endpoints.md#r-ep-023--a-grant-for-a-registry-tokens-request-with-a-routes-own-life)) |
| builds a URL with `rq.Host.Links(rq)` | on the bound host `Registry()` is the host's `/v2/`, so an upload session's `Location` stays below the path a registry token is accepted on (`protocolBase` in [host.go](../../internal/formathost/host.go)) |

The fixture `testformat.Registry` ([registry.go](../../internal/formats/formattest/testformat/registry.go)) declares it, so the platform's
tests need no real format. A Bastion on the bound host serves `/v2/` as the repository and passes the signed token request and a route's
download grant to the main installation ([Q-BAS-563](../spec/bastion.md#q-bas-563--a-bastion-serves-a-bound-host-of-every-format-and-reads-a-signed-token-request-and-a-download-grant-as-credentials-it-passes-on)).

## A path answered without a credential

A client that reads one fixed path without its credential while its other requests carry one (Mix's daily `installs/hex-1.x.csv`) gets
it from a route that declares `Constant: &formats.ConstantAnswer{ContentType, Body}`, and so does a person who opens in a browser an
address the client prints (`cargo login`'s `me`), with `Constant: &formats.ConstantAnswer{Page}`
([Q-ARCH-1500](../spec/architecture.md#q-arch-1500--a-format-declares-a-constant-answer-on-its-route), [ADR-907](../decisions.md#adr-907--a-format-route-may-declare-a-constant-answer-given-before-the-repository-is-looked-up)).
The dispatcher writes it after the match and before the decision, so every repository name, existing, private, hidden or missing, gets
the same bytes, and the authentication stage reads no credential of it. A route may not answer without a decision in any other way: what
it says would tell which names exist; a client's login route (`Identity`) answers a caller without a credential from the address alone,
without `rq.Repo`'s record, and decides the repository for the credential it is given
([Q-ARCH-14990](../spec/architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents), kit check 37) ([Q-ARCH-1602](../spec/architecture.md#q-arch-1602--a-route-without-an-allowing-decision-answers-every-repository-name-alike-a-login-aside)).

| Rule | Where |
|---|---|
| A `GET` of the kind `Computed` with the action `read` below `/api/<id>/`; a literal `Template` that is its one example; every class; no `Handler`, `Match`, `PackageParam`, credential, grant, probe or decision of its own; a media type and at most 4 KiB of body, or a page (segments of `a-z`, `0-9` and `-`) | `Register` (`checkConstant`, [formats.go](../../internal/formats/formats.go)), so kit check 1 too |
| The fields are constant expressions, written once | archtest `CheckConstantAnswers` ([constanswer.go](../../internal/archtest/constanswer.go)) |
| `200`, the body's strong SHA-256 `ETag`, `Cache-Control: no-cache`, `304` to `If-None-Match`, the headers of R-ARCH-007; with a page `303` to it on the endpoint's web interface, `404` on an endpoint that names no page | `formats.ServeConstant` ([serve.go](../../internal/formats/serve.go)) |
| A Bastion answers it too, from the handshake; the format declares nothing for it | `answerConstant` ([constant.go](../../internal/bastion/engine/constant.go), [R-BAS-019](../spec/bastion.md#r-bas-019--credentials-at-the-bastion)) |
| The stage reads no `Authorization`, cookie or certificate there: a wrong one changes nothing | `Dispatcher.ConstantRoute` → `EndpointRules.CredentialsIgnored` ([wire_identity.go](../../internal/app/wire_identity.go)) |

Declaring today: `hex.installs.get`, `cargo.me`, and `vsx.version.get`, ovsx's `api/version`, without which ovsx puts its token into the
URL ([Q-VSX-110](../spec/formats/vsx.md#q-vsx-110--apiversion-is-one-constant-answer-for-every-repository-and-every-caller)). Declare only an
answer that names nothing of a repository; a client that needs the challenge to send its credential (Cargo's `config.json`, Conan's
`v1/ping`) must not get one.

### A credential a client puts into the query

`Descriptor.QueryCredential` names the query parameter a client of the format has carried its credential in (vsx: `token`, ovsx's
fallback). On an endpoint with anonymous requests the authentication stage answers a request below `/api/<id>/` whose query names it
`401 credentials_required` before it reads any credential, its header included, so the value never authenticates and is never looked up;
a Bastion's forward is decided by its header ([Q-ARCH-1505](../spec/architecture.md#q-arch-1505--the-contract-names-a-formats-query-credential-and-the-port-of-trusted-publishing-loses-its-audience)).
`Register` refuses it of a format served at the root or at `/files/`. Declare it only where no client of the format needs the query.

## What a signed link needs of a format

With the installation's switch on, a download may be answered `307` to a signed link of the object store
([R-STOR-070](../spec/storage.md#r-stor-070--the-conditions-of-one-download-in-the-order-of-the-serve-point), the owner's decision of
2026-11-22), but only on a route that declares `ClientDigest{Checks: true, Against, Evidence}`
([R-STOR-071](../spec/storage.md#r-stor-071--the-format-declares-whether-its-clients-check-a-digest)): every client family the format
supports compares the whole body with a digest it knew before the request. The declaration, its checks, the three declarations and the
serve point that reads them are built ([download-links.md](download-links.md)).

| Rule | Where |
|---|---|
| The zero value is "does not check" and the route streams, so a format that says nothing is safe | `formats.ClientDigest` ([route.go](../../internal/formats/route.go)) |
| Only a `GET` of the kind `Download` declares, and only with `Against` (what the clients compare with) and `Evidence` (the client's source read, or the end-to-end case in the format's own leg in which the real client refuses a link whose object was altered) | `Register` (`checkClientDigest`, [formats.go](../../internal/formats/formats.go)), so kit check 1 too |
| Every `GET` answer `200` of a declaring route is served through `rq.Host.Items().Serve` and is the stored blob under its content address; a route only the remote or the virtual class serves cannot show it in the kit and does not declare | kit check 20 ([checks_links.go](../../internal/formats/formattest/checks_links.go)); `NoContent` and `NoBastion` do not exempt from it ([Q-STOR-295](../spec/storage.md#q-stor-295--kit-check-20-judges-every-200-a-declaring-route-answers-to-a-get-against-the-stored-blob-and-a-skip-while-a-route-declares-is-refused)) |
| Every format has its row of declaring routes | `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` ([all_test.go](../../internal/formats/all/all_test.go)) |

Declaring today: `oci.blob.get` (the digest in the path), `ansible.artifact.get` (`artifact.sha256` of the collection version),
`terraform.provider.zip` (`shasum` and the zip's line of the signed `SHA256SUMS`), `cargo.crate.get` (the `cksum` of the version's
index line), `composer.archive.get` (the `shasum` of a local version's `dist`), `pub.archive.get` (the listing's `archive_sha256`) and
`hex.tarball.get` (the outer checksum of the signed `packages/<name>`);
each declaration sits beside its route with the evidence, and the end-to-end case in the format's own leg shows that every client family
refuses a link whose object was altered in the bucket. `npm.tarball.get` declared until that case
showed Yarn 4 installing such a tarball ([Q-STOR-354](../spec/storage.md#q-stor-354--yarn-4-installs-a-tarball-whose-object-was-altered-so-npms-tarball-route-declares-nothing)).
Every other format declares nothing, each with its reason in `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck`. It follows the pattern of
the Bastion's facts above (a declared fact, held by the kit), with the difference that it is a field of the route, read only at the main
installation's serve point.

## What a download grant needs of a format

A client that fetches a URL without its credential (Terraform and OpenTofu for module archives, provider zips, `SHA256SUMS` and the
signature) reads it through a download grant ([R-EP-021](../spec/endpoints.md#r-ep-021--download-grant-a-tokens-short-lived-url-for-a-client-that-sends-no-credential), ADR-340): the format puts the
grant on the URL it answers with the token, and the route the URL leads to declares that it takes one.

```mermaid
sequenceDiagram
  participant C as Client
  participant D as Discovery route
  participant A as Archive route (DownloadGrant)
  C->>D: GET with Authorization
  D->>D: rq.Host.DownloadGrants().URL(rq, url)
  D-->>C: url?qdr_exp=…&qdr_tid=…&qdr_sig=v1.…
  C->>A: GET url, no credential
  A-->>C: 200, decided as the token's own request
```

| Rule | Where |
|---|---|
| A route takes a grant only where it sets `DownloadGrant: true`; a grant elsewhere is `401 invalid_grant` | `formats.Route.DownloadGrant` ([route.go](../../internal/formats/route.go)), `Dispatcher.DownloadGrantRoute` |
| Only a `GET` of the kind `Download` or `Computed`, and no route of a format whose `RegistryRoot` is set | `Register` (`checkDownloadGrant`, [formats.go](../../internal/formats/formats.go)) |
| `DownloadGrantTTL` gives the grants of the route's answers their life, at most 24 hours; `RegistryTokenGrant` gives a registry token's request a grant for its own path, naming the credential the token narrows, only on a route below `v2/` of a format that declares `BoundRegistry` (R-EP-023) | `checkDownloadGrant` |
| `URL` takes an absolute URL and appends the grant; a request with nothing to give (anonymous, session, certificate, link, a registry token where the route does not declare it, a grant) gets the URL unchanged, so the client sends its own credential | `formats.DownloadGrants` ([grants.go](../../internal/formats/grants.go), [formathost/grants.go](../../internal/formathost/grants.go)) |
| The in-memory host returns the URL unchanged unless `HostOptions.Grants` is set | [formattest/host.go](../../internal/formats/formattest/host.go) |

**The upload grant** ([ADR-486](../decisions.md#adr-486--the-urls-a-hugging-face-client-calls-without-its-credential-take-an-upload-grant-or-a-xet-token))
is the same form under keys of its own for a client that *writes* without its credential: Hugging Face's LFS objects, their parts and their
completion ([R-HF-028](../spec/formats/huggingface.md#r-hf-028--lfs-transfers-into-an-upload-session)).

| Rule | Where |
|---|---|
| A route takes an upload grant only where it sets `UploadGrant: true`: a `PUT` or `POST` of the kind `Upload`, never beside `DownloadGrant`, never in the registry root's format | `formats.Route.UploadGrant`, `Register` (`checkUploadGrant`), `Dispatcher.UploadGrantRoute` |
| `rq.Host.UploadGrants().URL(rq, url)` returns the URL with the grant and its expiry (for an answer's `expires_in`), alive for the rest of `storage.uploads.session_max_age`, at most 24 hours | `formats.UploadGrants` ([grants.go](../../internal/formats/grants.go), [formathost/grants.go](../../internal/formathost/grants.go)), `downloadgrant.NewUploadSigner` |
| The stage verifies it with the upload grant's keys alone; a download grant on an upload route and the reverse are `401 invalid_grant` | `byGrant` ([auth/grant.go](../../internal/auth/grant.go)) |
| The in-memory host returns the URL unchanged unless `HostOptions.UploadGrants` is set | [formattest/host.go](../../internal/formats/formattest/host.go) |

**The Xet token** ([R-HF-029](../spec/formats/huggingface.md#r-hf-029--the-xet-tokens)) is a registry token of the kind Xet that a token
route issues and hf_xet sends to the routes that declare it, in place of the client's own credential: Hugging Face's CAS routes, a read's
(`xet-read-token`) and an upload's (`xet-write-token`).

```mermaid
sequenceDiagram
  participant C as hf_xet
  participant S as auth stage
  participant D as dispatcher
  participant H as format handler
  C->>H: GET xet-write-token (or xet-read-token) with HF_TOKEN
  H-->>C: accessToken (qdr_rgt_, claim x, one entry), casUrl
  C->>S: POST casUrl/... with Bearer accessToken
  S->>S: Dispatcher.XetTokenRoute? verify, kind Xet, Quader token alive
  S->>D: request of the token's principal, grant as ceiling
  D->>D: xetCeiling: pull on a read, push on a write; a write takes the Xet token alone
  D->>H: session ID owned, deploy on the model
```

| Rule | Where |
|---|---|
| A route takes a Xet token only where it sets `XetToken: true`: a `GET` or `POST`, never in the registry root's format | `formats.Route.XetToken`, `Register` (`checkXetToken`), `Dispatcher.XetTokenRoute` |
| `rq.Host.XetTokens().Issue(rq, model, write)` signs one for the PAT, SAT or CI token the request presents, or an anonymous reader's (no anonymous `push`), 900 s, never past that token | `formats.XetTokens` ([xet.go](../../internal/formats/xet.go)), [wire_xet.go](../../internal/app/wire_xet.go), `registrytoken.IssueXet` |
| The stage takes only a Xet token on such a route and refuses one below `/v2/` | `byRegistryToken` ([auth/stage.go](../../internal/auth/stage.go)) |
| The dispatcher holds the request to the token's one entry, and answers 404 to a write route's request without a Xet token | `xetCeiling` ([dispatcher.go](../../internal/api/dispatch/dispatcher.go)) |
| The format writes both forms of the answer, the body and the headers | `writeXetToken` ([xet_token.go](../../internal/formats/huggingface/xet_token.go)) |
| The in-memory host answers 503 unless `HostOptions.XetTokens` is set | [formattest/host.go](../../internal/formats/formattest/host.go) |

A blob a later request reads back, not a commit (a xorb, read by its shard), is a held session under `formats.GroupedBinding(model, upload,
member)`, found by `Uploads().FindBound` and opened by `Uploads().Read`; the sessions of one group count once toward `max_open_sessions`
([ADR-541](../decisions.md#adr-541--upload-sessions-of-one-group-count-once-and-a-session-can-be-found-by-its-binding-and-read-back)),
and each toward the principal's live sessions on every repository ([Q-STOR-1420](../spec/storage.md#q-stor-1420--a-principal-holds-a-bounded-number-of-live-sessions-across-every-repository)).
A route that asks after many blobs at once (an LFS batch) finds their held sessions with one `Uploads().FindMany`, never one `Find` each
([ADR-546](../decisions.md#adr-546--the-upload-session-port-finds-the-sessions-of-many-sha-256s-in-one-statement)).

Declaring today: Terraform's `terraform.module.archive` (the URL of `X-Terraform-Get`), `terraform.provider.zip` and
`terraform.provider.file` (a provider's download answer) and the provider mirror's archive
([format.go](../../internal/formats/terraform/format.go), [mirror_handlers.go](../../internal/formats/terraform/mirror_handlers.go));
Hugging Face's Xet xorb, whose reconstruction route mints the grant as a Xet route
([routes_l3.go](../../internal/formats/huggingface/routes_l3.go)). The mechanism's own test format is in
[grant_test.go](../../internal/api/dispatch/grant_test.go); a registry token's grant is declared by the fixture `testformat.Registry`'s blob
([registry.go](../../internal/formats/formattest/testformat/registry.go)).

## Wiring

[wire_formats.go](../../internal/app/wire_formats.go) is the only wiring:

| Function | Moment | Does |
|---|---|---|
| `wireFormats` | step `formats` | freezes the catalog, binds and checks the data ports (`formatPorts` is where a format with side tables adds its constructor; `bindProcessHooks` binds the process's repository hooks after it), builds the hooks and the files seam; also on a worker, whose delete job runs the hooks |
| `wireFormatHost` | step `formathost` (a role with a listener) | builds the package store, the rendition cache (`cache.rendition_bytes`), the `Host` with the proxy engine as its remote and the virtual engine as its resolver, and the dispatcher; the reading cache (`cache.reading_bytes`) is bound before it with the data ports (`Bindings.KeepReadings`, `wireFormatPorts`); refuses to start without the item store, the decision point, the repository reader, the exposure ceiling or the virtual engine |
| `wirePackagesAPI` | step `packages-api` | the read model and the README renderer behind the package screens ([packages.md](packages.md)); a part that cannot be built stops the start-up |
| `registerFormats` | step 9, from `startClient` | mounts the prefix of every format with routes on each endpoint's router, with its error shape |

The composition root binds `formathost.Ownership` (over `authz.Ownership.EnforceTx`, and `PrecheckWrite` for `Host.CheckOwnership`, the read-only question a writer asks before it reads a body, Q-ARCH-226; the in-memory host takes it from `HostOptions.Precheck`) and `formathost.AutoClaimer` (over `repository.Routing.AutoClaim`, which gets the caller of the
request and returns its `AutoClaimResult`) with two small adapters. It binds the remote engine (`formathost.Options.Engine`) and the resolver (`formathost.NewResolver` over the virtual engine) too, and `wireFormatHost`
refuses a replica that has no virtual engine. A `Host` built without them (a unit test, `formattest`) answers every call of `Remote()` and `Resolver()` with an internal error that says so, and the stub's
`ShadowCheck` is one of them: it **refuses** the first publish, because a check that cannot run must not let a publish through (R-REPO-048). A virtual `DeployTarget` of such a host answers `405 no_deploy_target`.
Each is a field of `formathost.Options` or `Deps`.

The composition root also reads the host at request time in one place, the files seam (`a.host`, a `late` value): the host is built from the item store, which is built with the seam, so the seam
cannot hold the host when it is created (Q-ARCH-210).

## Tests

| Where | What |
|---|---|
| [formats_test.go](../../internal/formats/formats_test.go), [serve_test.go](../../internal/formats/serve_test.go) | `Register`'s start-up checks (R-ARCH-010), `MatchRoutes`, `Template`, `ServeRoute` (R-ARCH-007, R-ARCH-023, R-ARCH-028) |
| [internal/httpserver/content](../../internal/httpserver/content/content_test.go) | The header sets of the three kinds and that the handler cannot weaken them |
| [dispatcher_test.go](../../internal/api/dispatch/dispatcher_test.go), [apikey_test.go](../../internal/api/dispatch/apikey_test.go), [constant_test.go](../../internal/api/dispatch/constant_test.go) | Routing, the order of the checks, the class rules, the chain's refusals in the format's shape; `APIKeyRoute` names exactly the routes the dispatcher then serves that declare `APIKey`; a constant answer is the same for every name and refused by `Register` where it could vary; a query credential is named below its format's prefix alone ([query_credential_test.go](../../internal/api/dispatch/query_credential_test.go)) (fakes, no database) |
| [readings_test.go](../../internal/formathost/readings_test.go) | The reading cache: the weight, the budget, a flush, one read per key in flight, the hand-over when the reading request ends |
| [formathost_test.go](../../internal/formathost/formathost_test.go) | Data-port bindings (Q-ARCH-193), `Authorize`, the fail-closed `Claim`, links, renditions |
| [format_enums_test.go](../../internal/api/v1/format_enums_test.go) | `TestR_ARCH_010_PerClassFormatEnums`: the OpenAPI enums equal the registry |
| [checklist_test.go](../../internal/formats/all/checklist_test.go) | What a format's own package owes of [How to add a format](#how-to-add-a-format), read from its Go files: its registration, the unit tests of its probes and of its `CleanupProtector` (R-ARCH-010, R-REPO-065, R-STOR-038) |
| [formattest](../../internal/formats/formattest/) (`host_test.go`, `kit_test.go`), [testformat](../../internal/formats/formattest/testformat/format_test.go), [crafted](../../internal/formats/formattest/crafted/crafted_test.go) | The in-memory `Host` against the rules of the production writer, the kit's skip and fixture rules, every check failing on its named defect, the generators producing what they claim. The in-memory `Host` runs its transactions one at a time (`Host.Write`): its undo log writes into shared maps, so overlapping transactions would see each other's uncommitted rows and a rollback would take away rows another had built on, which PostgreSQL's row locks and isolation rule out. A test that needs another client's request to finish between a handler's checks outside the transaction and the transaction registers it with `Host.OnNextWrite` (it cannot run inside a transaction, where a second one on the same rows would wait). Concurrency in a unit test therefore exercises the handler's decisions outside the transaction (the retry of `commitTag`), not the database's locking; the locking is proven by the integration tier (the subtest `R-OCI-013_push_refusals_artifacts_and_concurrent_tags` of `TestProtocol` in [protocol_test.go](../../test/integration/oci/protocol_test.go): six concurrent pushes of one tag from three replicas) |
| [internal/formats/untrusted](../../internal/formats/untrusted/) (`readers_test.go`, `internal_test.go`) | The bounded readers against the crafted inputs: 2 GiB manifest, 10 GiB zip, JSON 100,000 deep, a document type declaration |
| [generic/conformance_test.go](../../internal/formats/generic/conformance_test.go) | Generic runs the kit with reasoned skips; checks 2, 3 and 8 run |
| [test/integration/files/formats_test.go](../../test/integration/files/formats_test.go) | Against PostgreSQL and the object store: `rev_seq` once per transaction, the hooks in the item's transaction, the dispatcher end to end, `ServeCheck` on the route and on `/files/`, the removal hook |

[probeformat_test.go](../../test/integration/files/probeformat_test.go) is a complete small format (routes, hooks, data port, exposure adapter, error shape) and the
best example to copy from.

## Keeping what was parsed

A client's install reads one index and then many files, each of which needs its entry. The parsed form is kept in one cache per replica,
`format_readings` ([Q-ARCH-72510](../spec/architecture.md#q-arch-72510--what-a-format-keeps-parsed-of-a-stored-document-lives-in-one-cache-of-the-core)).

```go
ix, err := formats.LoadReading(ctx, rq.Host.Readings(),
	formats.ReadingKey{Format: ID, Kind: "index", Variant: dir, Digest: doc.Digest},
	func(ctx context.Context) (*index, int64, error) {
		// opens the document, charges what it builds to the memory guard (workmem), parses
		return ix, ix.bytes(), nil
	})
```

| Part | Rule |
|---|---|
| `Digest` | The stored document's digest, of a document the caller's repository stores. Never the repository: remotes of one upstream share the reading |
| `Variant` | Everything else the reading depends on: the directory, the form, a part. A dependency left out serves one reading for another |
| The weight | The bytes the reading holds, its text included, as the memory guard counts them |
| The value | Shared between requests: no caller changes it |
| Invalidation | None: a changed document has another digest. The old reading goes with the budget, after one hour, or with the installation-wide flush |
| A value no key can name whole | `Put` replaces it: a virtual Conda repository's choice under changed claims |
| Code that has no `Host` | `formats.ReadingsOf(x)` of the upstream it is lent (`discover.Upstream`: the catalogue, the mirror) or of the data ports; what has no cache keeps nothing |
| An error | Read the stored document inside the function. An error is shared with those who wait and not kept; one that is the reading request's own (`errs.Own`, which the remote engine sets on a read of a lost or damaged document) answers it alone, and the next caller reads. Never retry around `Load` ([Q-ARCH-1360](../spec/architecture.md#q-arch-1360--the-rendition-cache-renders-a-key-once-while-in-flight-and-keeps-its-bound-of-an-eighth)) |
| The charge | `Load` does not charge: the reader does, for as long as it builds. A reading above the budget is not kept and is read for every request |

| Format | Kinds | Page |
|---|---|---|
| CRAN | `index`, `archive`, `catalogue-index`, `catalogue-archive` | [cran.md](cran.md#the-remote) |
| Conda | `shard-index`, `classic-files`, `classic-names`, `choice` | [conda.md](conda.md) |

## Keeping a document filtered for its caller

A document that leaves out the packages its caller may not read is kept only under the caller's read set
([Q-ARCH-80570](../spec/architecture.md#q-arch-80570--a-callers-read-of-a-repository-is-a-value-a-rendition-key-can-carry)):

```go
set, ok := scope.ReadSet(rq.Repo.Name) // scope: Resolver().ReadScope, of the shape ReadRows
if !ok {
	// render with scope.MayRead for this request; keep nothing
}
key.ReadSet, key.Endpoint, key.Exposure = set.Fingerprint(), rq.Endpoint.Name, rq.Endpoint.ExposureFingerprint
// ETag: a hash of every field of key. If-None-Match first, then a kept rendering (Renditions().Get), then:
whole, err := source(ctx, rq) // the caller's own fetches and refusals
body, err := rq.Host.Renditions().Load(ctx, key, func(context.Context) ([]byte, error) { return filter(whole, set.Reads) })
```

| Rule | Why |
|---|---|
| `set.Reads` filters, never `MayRead` beside the fingerprint | One fingerprint is one filter only when that filter is what renders |
| Ask `Fingerprint` only for an answer that is keyed | It is a decision without a package (R-BAS-081); a request of one package asks `Reads` alone |
| No read set, nothing kept | There is no key that says for whom else the document holds |
| A fetch the format makes stands before `Load`, as for Conda's shard index | It is decided for the caller that makes it, and its refusal is not marked as that caller's (Q-CONDA-44240) |
| A read of a stored document may stand within `Load`, as for Conda's classic index | What the read answers one request alone is marked, and the next caller renders (Q-ARCH-1360) |
| Put the fingerprint in the key and hash the key; never hash a pattern, a grant or a name the caller is not shown into a validator | The fingerprint is keyed ([Q-ARCH-88660](../spec/architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)); a hash of your own is not |
| Marks of your own go through `scope.Seal` before they stand in `ReadSet`; where it answers `false`, keep nothing | Only the host holds the key ([Q-ARCH-88660](../spec/architecture.md#q-arch-88660--the-fingerprint-of-a-read-set-is-made-with-a-key-of-the-installation)) |
| A new format picks the form of a list's validator by one rule: of the key where a `304` then needs no document, or the document is streamed; of the shown bytes where the document is made in any case, dated by the newest entry shown, or without a `Last-Modified` | A list says no more of what its caller is not shown than its form costs to avoid ([R-EP-018](../spec/endpoints.md#r-ep-018--package-metadata-on-an-endpoint-filtering-urls-and-cache-keys), [Q-EP-34700](../spec/endpoints.md#q-ep-34700--a-validator-follows-what-the-caller-is-shown-or-the-state-of-its-source-by-where-the-document-is-made)) |
| `Settings`, a validator and a note of your own take `rq.Repo.Serving`, never `rq.Repo.Version` | `config_version` rises with a changed description too, and every client would fetch every document again ([Q-REPO-205630](../spec/repositories-and-proxy.md#q-repo-205630--a-rendered-document-is-keyed-by-what-the-repository-serves)); archtest `CheckServingKeys` and kit check 19 |
| Past the bound of a held document: stream with the same `ETag` | A `304` needs no kept bytes; the writer must give held and streamed the same bytes |

A document made of several members' names holds one mark per member, sealed together by `scope.Seal` into `ReadSet`: the member's
fingerprint, or a mark of the format's own: for a member read whole, for one not read at all, and for a member whose filter decides files, a
digest of the names the caller is shown.

| User | Where |
|---|---|
| Conda: a remote's and a virtual's indexes | [conda.md](conda.md), `kept.go`, `vreads` |
| CRAN: every list of the three classes | [cran.md](cran.md#the-read-path), `callerView`, `vreads` |
| RubyGems: `versions` and `names` of a remote and of a build | [rubygems.md](rubygems.md), `kept.go` |

A stored build may be filtered for its caller only where each of its lines names the member it was made from, as RubyGems' `state` does. It is sent as
stored only to a caller who reads whole every member it was made from, which may be others than the repository has now.

## Conformance kit

[internal/formats/formattest](../../internal/formats/formattest/) is the table-driven test every format runs in its own package (R-ARCH-010). It needs no
PostgreSQL, no object store and no Valkey: `go test ./internal/formats/...` runs it. Decision: [Q-ARCH-216](../spec/architecture.md#decisions) (the kit
imports what the contract imports, so check 7 runs the real `formats.ServeRoute`).

### How a format runs it

```go
// internal/formats/<id>/conformance_test.go
func TestR_ARCH_010_Conformance(t *testing.T) { formattest.Run(t, Format{}, fixture()) }
func FuzzR_ARCH_028_Match(f *testing.F)       { formattest.FuzzMatch(f, Format{}) }
func FuzzR_ARCH_028_Inspect(f *testing.F)     { formattest.FuzzInspect(f, Format{}, "name/-/name-1.0.0.pkg", validUpload) }
```

The kit test is named `TestR_ARCH_010_…` or `TestR_<FORMAT>_<n>_Conformance`: `make test-kit-bounds` selects only these names, and the
architecture test fails on any other ([Q-ARCH-1396](../spec/architecture.md#q-arch-1396--every-formats-kit-test-runs-in-make-test-kit-bounds-and-an-architecture-test-holds-the-names-to-its-pattern)).
`Run` makes one subtest per check, named `R-ARCH-010 check 7 content headers`. `Evaluate(f, fx)` runs the same checks and returns a `Report` without a
`testing.T`; the kit's own tests use it to assert that a defective format fails the check the spec names.
The fixture ([kit.go](../../internal/formats/formattest/kit.go)) holds what only the format can state. Everything else is derived from the format: its routes, their
`Examples`, its descriptor, its adapters, its setup templates.

| Fixture field | Used by | What goes in it |
|---|---|---|
| `Host` | all | `func() HostOptions`, called once per case: the class, the base URL, `Data` (the in-memory twin of the format's data port, bound and checked like the composition root does), `Allow`, `Claim`, `Precheck`, `AutoClaim` (what `PackageWriter.AutoClaim` answers; nil answers that auto-claim is off, and check 27 fails it in its place), `Remote`, `Resolver` (a format that asks the shadowing check gives one whose `ShadowCheck` proceeds; check 27 refuses in its place), `Uploads` (the upload-session port, for a content case of an upload route: OCI's) |
| `Rejects` | 2 | Further escaped paths `Match` must refuse |
| `Paths` | 3 | Escaped path and the `PathInfo` `Classify` must say; root, folder and a scoped or odd name belong here |
| `Protocol` | 10 | Maps the escaped canonical package-document path to the path a client requests it at; nil when they are one string |
| `HandedOn` | 3 | A `Download` route whose files a repository of another format stores, with the reason (npm's external dependencies, Q-NPM-130): `StoredPath` refuses its examples. An entry for another kind, without a reason, for a format without `StoredPath` or for a route whose example `StoredPath` reads as stored fails |
| `Remote` | 4 | The upstream origin, upstream documents (`RemoteDoc`), and `DownloadLinks(doc)`; at least one document must link to the upstream |
| `Merge` | 5 | Member documents in the core's order, one source marker per part, `Versions(doc)` and `VersionSource(merged, v)` to read the marker back |
| `Held` | 6, 39 | The reason what a read charges to the memory guard stays charged when it returns: the format hands out what it charged for |
| `Inspect` | 6 | Crafted uploads: `InspectTarGz(path, manifestEntry)`, `InspectZip`, `InspectJSON`, `InspectXML` give the standard cases; add your own `InspectCase` with a `crafted.Input` |
| `Content` | 7 | A request per `Download`, `Metadata`, `Computed` and `Volatile` route, with a `Seed` that stores what it reads; each such route needs one case it serves (a status below 400), since the headers are checked on what it serves. A write that changes no package row (an upload session and a blob's delete of OCI, npm's unpublish of a tarball) is a content case with its `Method` and `Status` too, so that check 13 reaches its route. A `Path` may carry a query after `?` (OCI's finish of an upload names its digest there), which the request carries as the dispatcher's does |
| `NoContent` | 7 | A route of those kinds whose cases only refuse (an operation not built yet, a refusal by design), with the reason; an entry for a route a case serves fails (Q-ARCH-281) |
| `NoBastion` | 19 | A `Download`, `Metadata` or `Computed` route whose answers cannot meet the content-address or the conditional duty, with the reason; never the header duty. An entry without a reason, for another kind, for a route no case served or for a route whose answers meet both duties fails (Q-BAS-184) |
| `Forms` | 12, 19 to 21, 23, 30, 35, 38 | By header, the values by which the format's own clients ask for another form of a document (npm's abbreviated type, PyPI's two page types). Check 12 holds each to `Vary`; the seven others, which judge what a document says, run once more per value that changes a content case's answer, and a failure names the form ([Q-BAS-37530](../spec/bastion.md#q-bas-37530--check-12-asks-for-a-document-again-with-other-values-of-the-forwarded-headers)) |
| `Changes` | 9 | A `ChangeCase` per storage hook and per `Upload`, `Delete` or `Admin` route; `Do` drives the host (`h.Serve`, `h.Ingest().Commit`, `h.Remove`, `h.Restore`). The kit records the hooks each case ran (`h.HooksRun()`) |
| `NoRevision` | 9 | A route of those kinds that changes no package row, or a hook (`OnCommit`, `OnItemsRemoved`, `OnItemsRestored`) no change can drive, with the reason |
| `NoLocalDocument` | 9 | The reason the merged-metadata cache never asks `VirtualAdapter.LocalDocument` (its virtual handlers never ask `Resolver.Metadata`, as OCI's); `LocalDocument` must then render no document |
| `Actions` | 13 | By route name, with the reason (`Why`): the action the route is decided with when its kind implies another (`Own`; npm's routes of what it does not implement are `read`), and the actions its handler asks `Authorize` for besides its own (`Extra`), and the status the route answers a refusal of its own decision with on purpose (`Refused`; OCI's finish of an upload answers `404 BLOB_UPLOAD_UNKNOWN`, Q-ARCH-1103). An extra action no case asks fails, and so does a stated status that is the decision point's own, no refusal, or met by no case |
| `Names` | 10 | Spellings of one package name: they must normalize to one name and lead to one document path, or to none for a format whose `Facts.NoPackageDocument` says why its packages have no document (an APT archive, Q-REPO-270, Q-AUTHZ-343) |
| `OptionNames` | 8 | Literal client option names a template may spell although they contain `token`, `password` or `_auth` |
| `Signatures` | 18 | A `SignatureCase` per kind the format declares at least: the kind's name, the stored path, a `Commit` that stores the signed sample through the host (or the `Body` of a remote's stored document) and the candidates `Detect` must name ([signatures.md](signatures.md#check-18)); for a signature that follows its subject (OCI), `RemoveSubject` removes the subject the way a client does and the kit holds that the sample went with it (R-SIG-025) |
| `OtherPackage` | 21 | A package beside the one each content case reads: its normalized `Name` and a `Seed` that publishes it the way a client does, so that the host holds its package row; required with package names, and no case's answer may belong to it (R-BAS-086) |
| `Planned` | 21 | The reads of a virtual repository that plans its members itself which no content case and no `Remote` document serves: `Seed` for the virtual host, further `Content`, `Unserved` routes with the reason (R-BAS-086) |
| `GateCases` | 18 | A `GateCase` per row of the format's classification for the signature gate (R-SIG-063): a `Seed` that stores the item (and what `Gate` reads of the data port), its `Path`, the `GateKind` it wants and, for an artifact covered by another, the stored paths of what covers it (`Covering`), and whether Quader's receipt attestation is about it (`Attested`, R-SIG-044). Required of a format that declares signature kinds, with at least one `Attested` case when the declaration attests something; a format without signatures is held to `GateNone` and to no attestation subject over its content cases |
| `Probes` | 28 | Escaped requests of the format's declared probes (`Descriptor.Probes`) that name the Delivery fixture's `Refused` version or a file of it, besides its `Artifact`: a GET and a HEAD of each |
| `UnsentProbes` | 28 | By "METHOD route", a declared probe of the class remote that no request of the fixture reaches, with the reason (a layout the Delivery fixture's upstream does not have) |
| `Delivery` | 17, 23, 24, 28 | The remote's fake upstream (`Remote`, a `MemRemote` that records what it is asked), the package and its versions `Refused` and `Kept`, the escaped `Documents` and `Passthrough` documents, `Listings` (documents that list every package of the repository, such as Helm's `index.yaml`: a rule that refuses the package leaves it out with `200` instead of answering `404`, and checks 23 and 24 read them as `Documents`), `Artifact` (a file of `Refused`) and `KeptArtifact` (a file of `Kept`, which check 23 serves in mode `onlyAllowed` and check 17 loses), `Seed`, and check 24's `Held` or `NoHeld`; `NoLists` for a format whose remote serves no version-listing document (its `Documents` stay empty and check 24's held case is skipped, Ollama), `NoRange` for a format that ranks no version (check 23's range case is skipped), `Queries` (the requests that carry the package's name to the upstream in a query), with `Named` (the stored documents of no package whose upstream request carries such a name, Ansible's role lookup), or `NoQueries` (why there are none) for a format whose adapter builds queries. A format without package names (`catalog.Facts.PackageNames` false) runs check 23's path variant instead: its own upstream with `blocked/x.bin`, `ok/x.bin` and `other/x.bin`, a `section` block and a `section` allow in mode `onlyAllowed`; it reads no package of the fixture ([checks_delivery.go](../../internal/formats/formattest/checks_delivery.go)) |
| `Download` | 28 | Escaped requests a client sends, besides the Delivery fixture's `Artifact`, to download its `Refused` version, for a format whose version is more than one file (OCI's config and layer) |
| `Unchecked` | 28 | By canonical path, a planned file of the Delivery fixture's `Refused` version that no digest binds, with the `H-<n>` of the documented gap (NuGet v3's `.nupkg`, H-35; Go's `.mod` and `.zip` without a checksum database, H-3386): its other bytes may be stored or refused by what the format parses; an entry whose other bytes are refused as integrity fails, since a digest then binds it |
| `Exposure` | 29 | For a format whose exposure adapter narrows versions: `Ranges` of its syntax, each with versions `In` and `Out`, and `Refused` texts; none for any other format |
| `Again` | 36 | `First` and `Second`: the same coordinates stored through the format's own publish with different content (a file at a path, a tag, a version). Required of a format that takes the coordinates of a deleted file again |
| `Reread` | 39 | For a format that declares `MarksUnread`: the `Path` of a remote's file, `Taken`, bytes the reader takes, `Unread`, bytes it marks at the same path, a `Seed` for what the fill needs, and `Rows`, what the format wrote for the file, which the check compares |
| `Scripts` | 40 | For a format that implements `ScriptCarrier`: a `Seed` that stores a package file of `Package` and `Version`, the file's `Label`, the scripts it must yield (`Want`) and, for a format that reads its files in a job, the job's reader (`Read`) |
| `NameAnswers` | 42 | For a format with a `NameServer`: a `Seed` that stores an index of everything the question reads, the `Query` for a name it does not list and the paths `Stored`; `Edit` for the options of the remote's host |
| `Skip` | all | The checks that do not apply, each with the reason |

### The checks (1 to 13, 15 and 17 to 43; check 14, the vulnerability corpus, runs in the vulnerability tests; check 16 is in [usage-and-limits.md](usage-and-limits.md))

| # | The kit does | Fails when |
|---|---|---|
| 1 | `formats.Validate` and the catalog's rules (what `Register` runs), then `Match(method, example)` for every example of every route | An example is unmatched, matched by two routes (`/{package}` and `/{scope}/{name}` without a disambiguating rule), or resolves to another route |
| 2 | The traversal inputs (`..`, `%2e%2e`, `%2E%2e%2f`, NUL, `%00`, `\x01`, backslash, malformed escapes, a path over the bound, a 256-byte segment), `Rejects`, and every route example mutated with them, through `Match`; runs for a format without routes too | Any of them resolves to a route, or `Match` panics |
| 3 | `Classify` over every example, mapped by the format's `StoredPath` where it has one (a `Download` route is `Content`, a `Metadata` or `Computed` route is never `Content`, a `Volatile` route is `PathVolatile`), and over `Paths`; an example mapped to no path is left to checks 7 and 9. A path the remote adapter names by a document (`DocumentNamedArtifacts`) is content, and its naming document another path that is no content. For every format with the class virtual, every `GET` example is sent to a virtual repository whose resolver records what the handler plans: a planned path of a package is in the package of the example's stored path (the example itself without `StoredPath`), as the explanation reads it (R-REPO-019, Q-REPO-690) | A missing kind, a wrong kind, a path case that differs, a `Download` example that addresses no canonical path and is not `HandedOn`, a path named by a document that is no artifact, or whose document is itself, no path or content; a virtual handler that plans another package than the explanation reads |
| 4 | `Rewrite` twice on a copy of each document, then on its own output | A different output, a changed input, an output that rewriting changes again, an upstream host left in a download link; a fixture without an upstream link |
| 5 | `Merge` twice; for each version, the source must be the lowest (tier, position) part that holds it. Then, for every remote part that supplies a version, once `Restricted` with nothing cached and once with one version cached: the part supplies its cached versions only (Q-EP-97). A member that cannot be asked (R-REPO-020): `Merge` without each remote part in turn, and the case's request on a virtual host whose resolver answers the merge without the last remote part, marked partial (`Cache-Status: quader; detail=partial`), and whose members are the repositories the parts name (`withMembers`, Q-ARCH-1305) | Another member wins a version, the output differs, or a version a restricted part has not cached is listed; `Merge` fails or leaves a source out without a part (`testformat.MergeNeedsEveryMember`); the answer to a partial merge does not carry the core's `Cache-Status` (`DropsPartialMark`), or a handler that asked for the merge answers it with `400` or more (`testformat.AbandonsMerge`) |
| 6 | Every crafted input through `Inspect` with the effective limits (`untrusted.DefaultLimits` tightened by the descriptor): `413` or `422` within 5 s (stretched fivefold in a build under the race detector; `make test-kit-bounds`, in the job `build-no-node`, runs every format's kit test without it and holds the 5 s), heap sampled with `runtime/metrics` within 512 MiB of the baseline. A format whose remote adapter is a `FillInspector` runs every input its `InspectsFill` takes through `InspectFill` too, under the same bounds, whatever it answers (Q-ARCH-281), with the host's data port bound as the engine binds it. A format whose remote adapter is a `Discoverer` runs the kit's crafted discovery documents and the fixture's `Discovery` cases (at least one `Valid`) through `ParseDiscovery` under the same bounds ([checks_discovery.go](../../internal/formats/formattest/checks_discovery.go)); the check cannot be skipped for either. The first crafted input is read once more with a `Deadline` of a nanosecond that has passed when the read begins, and once with a request that has ended: the first is a refusal at the bound `read_seconds` that names the time, the second none. A format whose `Inspect` reads nothing says so in `Fixture.Timeless`; a format that marks files (check 39) also fills its file past the reader's time, in a bubble. Without room: the first three charges of a read are refused once each, in turn, with room for those before it; a reader with charges of its own tests the later ones itself (`withoutRoom` of [checks.go](../../internal/formats/formattest/checks.go), Q-ARCH-169330) | Success, another kind, a timeout (the kit cancels the context), the heap bound, a panic; for the fill hook a timeout, the heap bound or a panic; for both a charge the read did not give back, but for a format that names the reason in `Fixture.Held`, and any other end than the guard's refusal where it has no room; for the discovery parser a crafted document accepted, a valid one refused, a timeout, the heap bound, a panic, or a discovery document that is no metadata path |
| 7 | Every content case through `formats.ServeRoute`, once with and once without a session cookie, with the handler wrapped so that it deletes the content headers before and while it writes; the headers are read at the status line and compared with `content.Headers`; then `WriteError` renders a refusal without a credential that carries a Basic and a Bearer challenge (`challenge` in [checks.go](../../internal/formats/formattest/checks.go)), and for a format with the class virtual the 404 of a member of the project `upstream` that is not in use (`placeholder`, R-REPO-072, ADR-819) | A header missing or weakened; a refusal without a credential answered with another status than 401 or without `WWW-Authenticate` (`testformat.DropsChallenge`); a placeholder's 404 with another status, or without its sentence as the message of the declared error shape (`testformat.HidesPlaceholder`); `Content-Disposition` on a document; a route of kind `Upload`, `Delete` or `Admin` whose body holds package bytes it read, a route that is no `Download`, `Metadata` or `Computed` route and served an item (a `Volatile` one included); a route without a case; a route whose cases only refuse and that `NoContent` does not list; a `NoContent` entry without a reason, for a route a case serves or for no content route |
| 8 | Every client has a `configure` and an `install` template; every template parses and executes over `SetupData`; no template text matches `(?i)token\|password\|_auth` outside the whitelisted option names. Then the guide ([guide.go](../../internal/formats/formattest/guide.go), Q-ARCH-236): every section has an ID, a known topic, a title, classes and clients of the descriptor and a valid `Snippets`; it executes over `GuideData` for every class and client it applies to and every reader variant (a named repository and none, with and without a publish target, signed in and anonymous, with and without exposure rules); its fenced code blocks match the credential pattern only in the option names, the token references and the variable name; no output holds `qdr_(pat\|sat\|cit)_`; every class and client has the required topics, which say something in every variant, and the `configure` and `install` topics attach those snippets | A missing section or template, an unknown client, a duplicate ID, a bad language or section, a credential; a class or client without a required topic, a required topic that says nothing, a section that attaches a section its client has no template of, a guide without clients |
| 9 | Each `ChangeCase` against the in-memory host: `rev_seq` of its package before and after, the routes and hooks it ran, and the revision `LocalDocument` answers after it; every removal a case's route began, replayed on a fresh host after the seed without a request (`h.Remove(ctx, nil, "delete", …)`, as a cleanup rule removes) ([checks_removal.go](../../internal/formats/formattest/checks_removal.go), Q-ARCH-1090); that removal replayed once more into the trash as a backup's replay of the platform's journal does, and restored from the trash after it (`replayJournal`, [Q-STOR-792](../spec/storage.md#q-stor-792--the-platform-journals-every-formats-removal-and-restore-and-its-replay-goes-through-the-trash-can)); in a format with claims, the name a restore checks and claims each trashed file by (`trashedNames`, R-STOR-023). A format with `Yanker`: the fixture's `Yank` version yanked, its reason changed, unyanked, each twice, and an absent version yanked ([checks_yank.go](../../internal/formats/formattest/checks_yank.go), R-API-085). A format that declares `VersionsFixed`: each case with `Mark`, the `Yank` and the `Deprecation`, on a version of the repository's own without `manage`, and on a copy of an upstream's without and with it ([checks_marks.go](../../internal/formats/formattest/checks_marks.go), [Q-REPO-233980](../spec/repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)) | The revision did not rise; a route of kind `Upload`, `Delete` or `Admin`, or a hook the format has (`OnCommit` and `OnItemsRemoved` with package names, `OnItemsRestored` with `ItemsRestorer`), without a case or a `NoRevision` entry; a route marked `UploadStep` without a `NoRevision` entry (Q-LIM-34980); `LocalDocument` answers another revision than `rev_seq`; the replay fails (a hook that claims or removes needs the request), runs no `OnItemsRemoved`, raises no revision or takes other versions away than the route's removal; the journal's replay leaves a file live, takes other versions or its restore is refused; the path of a trashed file names another package than its version's, or a trash that took versions holds no file of one; a yank's change that raises no revision or reports no change, a repeat that does, a version that holds another yank than asked, an absent version not `NotFound`, a format that yanks without `Yank`; the mark of a copy changed without `manage`, a refusal that does not say so, `manage` asked for an own version's, a format that deprecates versions without `Deprecation` |
| 10 | For each spelling: normalize, `PackageDocumentPath`, escape, `Protocol` when the fixture has one, `Match("GET", …)`; all spellings of one name | A name the format rejects, spellings that normalize differently or lead to two paths, a path that matches no `GET` route, a `Fold` whose key is empty, not its own key, loses a `*` or, without `Exact`, drops a character |
| 11 | The view adapter over `Fixture.View` ([checks_view.go](../../internal/formats/formattest/checks_view.go)): `Compare` over every pair and triple of the sample versions and a string that is no version; `SortKey` against `Compare`; `Prerelease` against the fixture's `Prereleases` or `NoPrereleases`; `VersionLine` against `Lines` or `NoVersionLine` (R-STOR-038); `RangeHolds` against `Ranges` or `NoDependencies` (R-API-086); `ViewData.Runs` against `Runs`, versions as the format's store holds them, or `RunsNothing` (R-UI-221); `Withheld` and `Stored` over an empty repository of each class; then the `View` seed in a local repository (a remote one for a format without the class local): `Stored` with and without tags and with the limits 2 and 0, `Withheld`, and `ViewSizes` and `ViewLatest` where the format has them | No view adapter; a sample of fewer than three versions or a version given twice; a `Compare` that is not a total order or that does not sort a string that is no version first; two strings with one sort key or keys ordered against `Compare`; a `Prerelease`, `VersionLine`, `RangeHolds` or `Runs` answer the fixture does not state, a kind of `Runs` that `formats.RunKinds` does not list or that is named twice, a version of the seeded package that runs something where the fixture says `RunsNothing`, or a fixture that names both the answers and the reason; a `Stored` that is not newest arrival first, ignores its limit, returns tags it was not asked for, names a tag of a version the repository does not serve or fails for a package the repository does not hold; a `Withheld` that fails or lists a served version; a size below zero or an answer for an ID not asked about. The defects are the in-memory view's flags of [kit_view_test.go](../../internal/formats/formattest/kit_view_test.go); a stored pre-release flag that is neither `Prerelease`'s answer nor, for a format that declares `PrereleaseFlag`, that or the data's; a format that declares the flag without seeding a version only its data flags (`ViewFixture.Flagged`), or that seeds one without declaring it |
| 12 | Every content case that a `Metadata` or `Computed` route serves, sent once to one seeded Host as a user, a service account and the anonymous caller ([checks_shared.go](../../internal/formats/formattest/checks_shared.go); the callers are derived from the Host's own subject, the seed is made once so only the rendering is compared) | The status, the bytes or `ETag`, `Content-Type`, `Content-Encoding`, `Vary` or `Cache-Control` differ between the callers; a `Metadata` or `Computed` route without a case that serves a document and without a `NoContent` entry. The message says to render the route `Volatile` or to take the caller out of the document. The first caller then asks again with other values of `Accept`, `Accept-Encoding` and `SymbolChecksum`, one at a time ([checks_forms.go](../../internal/formats/formattest/checks_forms.go)): an answer that differs must name the header in `Vary`, on both forms. A media type of the format's own is asked with once `Fixture.Forms` names it (npm, PyPI) |
| 13 | Every content case and every change case again, each on a fresh Host of the local class with the targets of its seed forgotten, every document of the `Remote` fixture on a remote Host and every case of the `Merge` fixture on a virtual one, each at its protocol path (`RemoteDoc.Request`, `MergeCase.Request`; NuGet names them, npm's are its canonical paths); the package rules apply to every answer that was served or asked the decision point anything; reads the targets of `Authorize`, `CheckOwnership` and `Claim` (`h.Authorizations()`, `h.OwnershipChecks()`, `h.Claims()`) and the paths of the items a route served (`h.ServedPaths()`) ([checks_authz.go](../../internal/formats/formattest/checks_authz.go), Q-AUTHZ-250) | A target names a package and no path; a path that is not canonical, or that `Classify` places in another package than the target names; a file a route served and did not authorize for `read` at its own path; a request whose canonical path `Classify` places in a package and that authorized no target naming that package at a path (a repository-level `Authorize` for a package's document); a `Remote` document or `Merge` case that matches no route; content cases served or change cases ran and no target with a path was handed over (a fixture whose every case refuses by design, as the OCI skeleton's, has nothing to judge yet), or the fixture has no content and no change case. The action ([checks_actions.go](../../internal/formats/formattest/checks_actions.go), Q-AUTHZ-425): a route whose `Action` is not its kind's (`read` for the kinds that serve, `deploy` for `Upload` and `Admin`, `delete` for `Delete`) or `Actions`' `Own`; an `Authorize` target that asks another action than the route's or an `Extra`; a request that decided a package or a path never with the route's action; the served request again with that decision refused (`Host.refuse`), on a fresh Host its case's seed prepared, answering other than 404 for `read` or 403 for another action (or the status `Actions` states), or changing what the Host holds (`testformat.RemovesDespiteRefusal`, Q-ARCH-1103), or a change case raising its revision with it refused; an `Actions` entry without a reason, for an unknown route, stating the kind's own action, or with an extra action no case asks |
| 15 | `Route.Wiki` is a `Metadata` or `Computed` route with the action `read`, and only a format whose facts say it has wiki content (`catalog.Facts.Wiki`, the format's row of R-AUTHZ-034, held by [wiki_test.go](../../internal/formats/all/wiki_test.go)) declares one; a format with wiki content has `Fixture.WikiSamples`; every content case is served again on a host with `HostOptions.WikiDenied` (`WikiReadable` false, `Authorize` of a wiki target refused), a `Wiki` route included, and no answer holds a byte of a sample, but a case of a `Download` route that names why its file holds the text as written (`ContentCase.WikiInArtifact`: Go's zip, PyPI's core metadata, H-880) ([checks_wiki.go](../../internal/formats/formattest/checks_wiki.go)); the handler of a `Wiki` route asks `Host.WikiReadable` for its package, on a virtual repository for each member's request, since the dispatcher's coarse check names no package ([Q-AUTHZ-473](../spec/authorization.md#q-authz-473--a-wiki-route-decides-the-wiki-of-the-package-it-serves-and-the-kit-serves-it-to-a-caller-without-the-wiki)), and a case of the route shows a reader of the wiki a sample; a test closes one member's wiki with `HostOptions.WikiDeniedIn`; a format with a package view searches each seeded repository by each sample through `Find`, which finds nothing (a wiki text is found through `FindWiki` alone; a twin that selects by key, as Ansible's and NuGet's, is bound to the host's repository and generic rows first, `BindView`; the statements are held in the integration area `search`, [Q-API-570](../spec/api-and-ui.md#q-api-570--the-description-search-is-held-to-the-artifacts-on-the-in-memory-port-and-on-the-statement)) | A `Wiki` route that is not a read, a `Wiki` route in a format without wiki content, no sample, a document or file that holds the README for a caller who may not read the wiki (`testformat.LeaksWiki`), a `Wiki` route that does not ask (`LeaksWiki` with `DeclaresWikiRoute`) or whose cases show no sample, `WikiInArtifact` on a route that is no `Download`, a `Find` that matches the README (`testformat.FindsWikiText`, `ansibletest.Store.FindsReadme`, `nugettest.Store.FindsReadme`) |
| 17 | Every content case of a `Download` route the fixture serves with `GET`, again on a host whose `Serve` answers each of the malware gate's three answers, the signature gate's two and the vulnerability block's two refusals (`HostOptions.Admit`, `gateRefusals`; [checks_malware.go](../../internal/formats/formattest/checks_malware.go), [malware.md](malware.md#the-gate)). Lost content (R-STOR-012, R-REPO-025): the same cases on a host whose `Serve` finds the stored object missing (`503 content_unavailable`, `Retry-After`) or every stored copy damaged (`500 blob_unreadable`), each with its sentence and a request ID (Q-STOR-847) as `errs.ContentMissing` and `errs.BlobUnreadable` build them for the product (Q-STOR-849), and, for a format with the class remote, the Delivery fixture's `KeptArtifact` on a remote whose engine cannot fill its lost copy | Another status than `403` for a refusal and `503` for a pending check; no `Cache-Control: no-store`; no `Retry-After` on the `503`; the item served after the refusal (`testformat.WritesOwnDownload`, `testformat.RendersBareErrors`); an answer outside the declared error shape, or without the gate's code or text (`testformat.RewordsGateRefusals`, R-VULN-016, Q-ARCH-1105); a lost object answered with another status than `503` or `500`, the `404` of a file that does not exist among them (`LostAsNotFound`), a `503` without `Retry-After`, an answer outside the declared error shape or without the sentence that says why (`HidesLostReason`), or a byte of the item |
| 18 | Every kind of the format's signature declaration has a case of `Fixture.Signatures`; each case is stored through a fresh host (or handed over as a remote's document), the kit builds the `SignatureEvent` from what was stored and runs `Detect`; every wanted candidate is named with its source, location, part, role, subject and object, and every named one has a valid role, source and scheme, a location, a subject and at most `MaxSignatureRaw` bytes; no live version's lead item is a carrier the case names (a signature embedded in its subject's own file excepted); a format that declares none detects nothing over the items its content cases seed; each `GateCase` is seeded on a fresh host and `Gate` must name its kind and the covering items' digests and `AttestationSubjects` attest it exactly when the case says (under a name), and a format without signatures answers `GateNone` and no attestation subject over the items its content cases seed ([checks_signatures.go](../../internal/formats/formattest/checks_signatures.go)) | A kind without a case, a candidate not named, a signature that became a version (`testformat.SignatureVersion`), no declaration (`testformat.NoSignatureDeclaration`), no gate case, a signature file named an artifact (`testformat.GatesAttachment`), an artifact named `GateNone` (`testformat.PassesArtifact`), a signature file attested (`testformat.AttestsSignature`) |
| 19 ([R-BAS-058](../spec/bastion.md#r-bas-058--what-a-format-owes-a-bastion-and-kit-check-19)) | Every content case of a `Download`, `Metadata` or `Computed` route again, on a fresh seeded host, for a Bastion ([checks_bastion.go](../../internal/formats/formattest/checks_bastion.go)): every header of a `200`, `206` or `304` against `catalog.RepresentationHeaders()`, `catalog.PerRequestHeaders()` and `catalog.Facts.Bastion.ReplayHeaders`; the names in its `Vary` against `formattest.ForwardedHeaders()`; a `Download` answer's `Content-Length` and content-address `ETag` against its body; a document served again with its own `ETag` in `If-None-Match`, at once and after `config_version` alone rose; the format's `WriteError` of a rate limit against `catalog.Facts.Bastion.RateLimited()`, and its `Retry-After` for a wait of a second and of a day against `catalog.Facts.Bastion.CapRetryAfter`; the format's `WriteError` of a remote's failure for a request marked `errs.WithBastionForward`: no member repository, no request ID, no problem type of the management API ([R-BAS-099](../spec/bastion.md#r-bas-099--a-bastion-names-nothing-of-the-main-installation)); the log's line of a failure the format's `WriteError` answers, at `ERROR` while the client waits and at `DEBUG` once it has left (R-ARCH-023); the format's `WriteError` of a `401` and a `403` with a reason (`errs.WithReason`): the request record learns it, the answer does not hold it ([R-OPS-010](../spec/operations-and-observability.md#r-ops-010--request-log)); the `NoBastion` entries (Q-BAS-184) | An undeclared header (`testformat.UndeclaredReplayHeader`), a `Vary` by a request header a Bastion does not forward (`VariesByUnforwarded`), an error shape rendered without the request's context (`IgnoresTheForward`), a failure logged at `ERROR` whoever still waits (`LogsEveryFailure`), a refusal whose reason the request record does not learn (`HidesTheRefusal`), a `Download` answer without a content address (`DownloadWithoutContentAddress`, and a format that writes its downloads itself, `WritesOwnDownload`), a document without an `ETag` or that answers its own `200` (`DocumentIgnoresConditional`), a validator that follows `config_version` (`KeysByConfigVersion`), another status for a rate limit (`RateLimitedStatusDiffers`), a cap of the wait not declared or declared and not applied (`CapsRetryAfterUndeclared`, `DeclaresRetryAfterCap`), a route of those kinds without a case that served, an exemption it does not need |
| 20 ([R-STOR-071](../spec/storage.md#r-stor-071--the-format-declares-whether-its-clients-check-a-digest)) | Every `GET` content case of a route that declares `Route.ClientDigest.Checks` again, on a fresh seeded host ([checks_links.go](../../internal/formats/formattest/checks_links.go), Q-STOR-295): each `200` against the items `Items().Serve` served (`h.ServedPaths()`), its body, its `ETag` and the SHA-256 of the stored item; a format that declares nothing passes | A declaring route without a `GET` case answered `200` (`testformat.DeclaresUnservedBody`, whose route `NoContent` lists), a `200` not served through `Items().Serve`, without a body, whose `ETag` is no content address of its body (`DeclaresUnaddressedBody`, whose route `NoBastion` lists) or whose body is not the stored blob |
| 21 ([R-BAS-086](../spec/bastion.md#r-bas-086--what-a-format-owes-kit-check-21)) | Every `GET` and `HEAD` content case below `400` of a `Download`, `Metadata` or `Computed` route again, on a fresh host seeded with the case and `OtherPackage` ([checks_package.go](../../internal/formats/formattest/checks_package.go)): the decisions the request made (`h.Decisions()`: `Authorize`, `WikiReadable`, each path of `PathsAllowed`, each `MayRead` row) and where the status line fell among them; when one package P is named by every decision and none is package-less (R-BAS-081), the case again on the same host, renditions forgotten, as a reader of P alone (`Allow` refuses every other package and every path in no package, `NoPathPatterns`); the same, without `OtherPackage`, for every `Remote` document on a remote host whose upstream (a `MemRemote`) holds the fixture's documents and every `Merge` case on a virtual host whose resolver answers what the format's virtual adapter merges (`mergeResolver`); every content case with `OtherPackage`, every `Remote` document and the `Planned` reads through a virtual host whose one member is a host of its own ([checks_planned.go](../../internal/formats/formattest/checks_planned.go), Q-BAS-22810) | A decision after the status line (`testformat.DecidesAfterItsStatusLine`, and `DecidesLateOffLocal` off the local class); the status, the bytes or `ETag`, `Content-Type`, `Content-Encoding`, `Vary` or `Cache-Control` differ between the two readers (`testformat.ListsAnotherPackage`); with package names, no `OtherPackage`, a seed that stores no package row of its name, a case whose status changes with it stored, a case whose answer belongs to it, or no case compared; a `Remote` fixture none of whose documents is served; a `Merge` case that asked the resolver for the merge, or seeds its members, and was not served whole (`testformat.AbandonsMerge`, Q-ARCH-1305); through a planned member a late decision (`DecidesLatePlanned`) or another answer for the reader of the package (`PlansWithoutThePackage`); a planned route no read served and `Planned.Unserved` does not name, or an entry there that is served or plans nothing |
| 22 ([R-CUR-007](../spec/remote-curation.md#r-cur-007--the-upstream-catalogue-a-port-of-the-format-contract)) | For a format with the class remote, each case of `Fixture.Catalogue` against a fake upstream in process that answers the case's canned `Answers` and `Documents` ([checks_catalogue.go](../../internal/formats/formattest/checks_catalogue.go)): `CatalogueCaps`, every call the capabilities offer paged with the case's `Limit` (`Search`, `Children` of `Level`, `Package` of a name with two versions or more), the lookup of `Absent`, the `UnknownLevel`, an answer above the catalogue's bound, the README of a format whose upstream serves them, and `Malformed` on `/name`, the case's names read first through the format's `discover.LookupReader` where it has one | No remote adapter that implements `formats.Catalogue`, or no fixture; a call the capabilities do not offer, or the declaration gives a reason for, that answers other than `discover.ErrNotOffered`; a page above the limit, a page that is not `Done` and has no cursor, a case whose calls never page; a hit or a package the format's name rule does not take; a version that is not canonical (`testformat.CatalogueRawVersions`, R-CUR-006); an unknown level that lists something, does not say `Unknown` or reads the upstream more than three times (Q-CUR-165); a read of a host neither the upstream's nor one the capabilities declare; a search hint, sizes or guide outside their sets, or a site beside a search of its own (R-CUR-029); a reader that does not read the case's `Package` as itself; `Absent` answered `Indexed` without `IndexesRead` or the reverse (Q-CUR-287); a catalogue that flags `prerelease` by the version's number, which is the engine's to add, or by its data without `PrereleaseFlag` (`CatalogueFlagsPrereleases`) |
| 23 ([R-CUR-003](../spec/remote-curation.md#r-cur-003--where-the-rules-decide-before-a-fill-at-the-serve-point-in-documents)) | For a format with the class remote, the package of `Fixture.Delivery` on remote repositories over its fake upstream ([checks_delivery.go](../../internal/formats/formattest/checks_delivery.go)): with a rule that refuses `Refused`, with one that refuses the package whole, in mode `onlyAllowed` with an allow of `Kept` alone and with no rule, and with an allow whose range holds `Kept` and not `Refused` (R-CUR-026); each time the `Documents` and `Listings` and the versions' files, and what the in-memory remote was asked (`MemRemote.Asked`). A format without package names runs the path variant over files of its own (R-GENERIC-024) | A document that lists a refused version or answers a refused package; a refused file that is not `403` with `Cache-Control: no-store` in the format's shape, or whose refusal names no `outsideRange` under a range; `Kept`'s file not served in mode `onlyAllowed`; a listing of the repository that names a refused package; a request the rules refuse that asked the upstream anything (`testformat.AsksUpstreamBeforeRules`); a request of `Queries` that sends a query while the rules deliver nothing of the package, or none without rules; a format that builds queries and names neither `Queries` nor `NoQueries`; rules applied in mode `allExceptBlocked` alone (`testformat.IgnoresOnlyAllowed`) |
| 24 ([R-REPO-029](../spec/repositories-and-proxy.md#r-repo-029--upstream-failure-handling-and-the-assumed-offline-circuit)) | For a format with the class remote, the package of `Fixture.Delivery` on a remote whose engine hands every document over as the stored copy of a document the upstream deleted (`GoneAt`, Cache-Status detail `upstream-gone`), once with every file in the cache and once with none ([checks_gone.go](../../internal/formats/formattest/checks_gone.go)); and the `Held` case: lists of an upstream that dropped `Refused`, without and with the remote holding it (Q-REPO-494) | No `Delivery` fixture with documents or `NoLists`, and `Artifact`; a document that is not `200` with the stored copy (`testformat.HidesDeletedPackage`, which takes the engine's `EntryState.GoneAt` for a missing package); a cached file that is not `200`, or that the format's gate served after asking the upstream for a document; a file the cache does not hold that is not `404`; no `Held` case and no `NoHeld` reason; a list that names `Refused` when the remote holds nothing of it, or does not list it when the remote holds it; a `VersionLister` whose `PrepareFill` returns a document's versions with nothing charged for them and no `SmallData` reason, or a reason where something is charged ([Q-ARCH-192340](../spec/architecture.md#q-arch-192340--what-a-fetch-keeps-until-its-commit-is-charged-until-then-and-a-stored-document-the-cache-does-not-keep-is-charged-by-the-engine)) |
| 25 ([R-BAS-024](../spec/bastion.md#r-bas-024--negative-cache)) | Every `GET` and `HEAD` content case of a read route on a host that holds nothing, every case that expects `404` on its seed, and every `Remote` document on an upstream that holds nothing ([checks_absent.go](../../internal/formats/formattest/checks_absent.go)); a `404` is `absent` when the host's notes (`h.Absence()`: what `Packages().Package`, `Items().Stat` of a local repository and the remote's upstream `404` found missing, a refused decision, a serve-time refusal) say so, as the marking does | An `absent` `404` of a request that addresses a package rests on no lookup of that package, a file of it, its canonical path or its upstream document (`testformat.AbsentAfterAnotherLookup`); no read route answered `404` |
| 26 ([R-STOR-010](../spec/storage.md#r-stor-010--checksum-files-beside-a-file)) | A format that declares `ChecksumSidecars`: `Classify` of `<path>.sha256` and its kind for the fixture's content paths; for a `/files/` protocol the shared answer of `internal/sidecar` over a file the host stored, otherwise `Fixture.Sidecars` read through the routes ([checks_sidecars.go](../../internal/formats/formattest/checks_sidecars.go)) | A checksum file classified apart from its file; a declaring format with its own protocol and no sidecar case; a wrong answer; sidecar cases of a format that does not declare the fact |
| 27 ([R-AUTHZ-018](../spec/authorization.md#r-authz-018--package-ownership), [R-REPO-048](../spec/repositories-and-proxy.md#r-repo-048--shadowing-check-on-the-first-publish-of-a-name)) | Every change case once as the fixture states it, noting whether it asked `PackageWriter.Claim`, `Host.CheckOwnership` and `Resolver.ShadowCheck`; then, on a fresh host after its seed, once per refusal of what it asked: the claim at the commit (`403 package_owned_by_other_owner`), the claim and the early check, the shadowing check refusing (`403 shadows_remote_package`), undetermined (`503 shadow_check_unavailable`, `Retry-After` 30 s) and failing with an error. The host keeps each answer with its state before and after the request ([checks_refusals.go](../../internal/formats/formattest/checks_refusals.go)) | The request that met the refusal answers below `400` (`testformat.AnswersRefusedClaimOK`), another status, outside the declared error shape (`RendersClaimRefusalBare`), another code or detail, or another `Retry-After` than the capped wait (`ShadowWithoutRetryAfter`); an item, a package row or its `rev_seq`, a version or a notification differs after that request (`StoresDespiteRefusedClaim`, `IgnoresShadowRefusal`, `IgnoresShadowCheckError`); a refusal met outside a request does not end the case; with package names and a route that writes, no case asked `Claim`; with `PinsAndClaims`, no case asked `ShadowCheck`. Also the shadowing check undetermined without a refusal of its own (`Refusal` nil: the format's fallback answers `503 shadow_check_unavailable`, `ProceedsWithoutRefusal`) and `PackageWriter.AutoClaim` failing (`IgnoresAutoClaimError`); and the ownership calls of every case: `FirstVersion` asked for a name that held a live (neither trashed nor deleted) version before the request (`TellsEveryVersionFirst`), a publish of a name without one asked without `FirstVersion`, with `PinsAndClaims` a first version claimed without `AutoClaim` in the same request (`ClaimsWithoutAutoClaim`), or `AutoClaim` for a name with an own live version; with a copier and `PinsAndClaims`, a case that adds a version or a file to a name of the seed, run again with the seed's versions marked as an upstream's (`Host.MarkUpstream`), that asks no `ShadowCheck`, no `AutoClaim` or says `FirstVersion` (`CountsCopiesAsOwn`), or no such case; and a package a case asked `CheckOwnership` for, or whose files, versions or revision a request changed, without a `Claim` of it (`JoinsWithoutClaim`, Q-ARCH-1565) |
| 28 ([R-CUR-011](../spec/remote-curation.md#r-cur-011--the-download-queue-of-a-remote-repository), [R-REPO-051](../spec/repositories-and-proxy.md#r-repo-051--what-a-mirror-discovers-and-what-bounds-it), [R-REPO-065](../spec/repositories-and-proxy.md#r-repo-065--a-probe-starts-the-background-download-of-its-version)) | Over the Delivery fixture's upstream and its `Refused` version, on a remote repository of the in-memory host ([checks_plan.go](../../internal/formats/formattest/checks_plan.go)): `VersionProbe` then `ProbeContent` (the download ahead) and, where the format mirrors, `MirrorPlan` (a mirror pass, and once more under bounds without pre-releases); each plan stored as the engine stores it (the documents it read through `PrepareFill` and `OnFill` with their aliases, each file through `BeforeArtifact`, `InspectFill` and `Host.FillHeld` with the digests the gate announced where they bind, a commit of the origin `fill`, Q-ARCH-1388); the download ahead once more with each planned file first served with one byte changed at its start, its middle and its end, each alone ([checks_tamper.go](../../internal/formats/formattest/checks_tamper.go), Q-ARCH-1390); a later download of the version (`Artifact` and `Fixture.Download`) with the upstream's files out of reach; the version's files removed one after another without a request, then the plan stored again (Q-ARCH-205420); `VersionProbe` of 9.9.9; a GET and a HEAD of the version's file and of each `Fixture.Probes` request and a GET of each document, with what each hands `Host.Remote().Probed` | A plan with no file, more than `MaxProbeFiles`, a file twice, a file of another version or that is no `Content` path of the package (`testformat.PlanNamesEveryVersion`); storing it stores another version's file or raises another version (`PlanReadsAnotherVersion`); with `FetchLeadFile` or `FetchAnyFile`, the version is not listed after it (`FillListsNoVersion`); a later download that asks the upstream for a file or answers another status than `200`; a version still listed once no live file is linked to it (`KeepsEmptiedVersions`), one that goes without raising its package's revision, or that storing the plan again does not list; the download ahead and the mirror pass store different sets; 9.9.9 found or an error; a gate that announces a digest the upstream's file does not have (`GateAnnouncesOtherBytes`), or no SHA-256 or stronger of a format that declares neither `ChecksumRequireUnsupported` nor `ChecksumFormatChecked` and does not bind the file by `FillBinder` (`AdmitsRequireUnannounced`, Q-ARCH-1389), a file that `FillBinder` binds and that is declared staged or unlisted (`BindsUnreadFill`, ADR-957); other bytes stored under a planned file's name that `Unchecked` does not name (`FillTakesOtherBytes`), a refusal of them that stored something, a refusal of them that the download queue does not classify integrity (failure `R-CUR-034 a tampered file is integrity`, `FillRefusesAsUpstream`, Q-ARCH-1450), an `Unchecked` entry without an `H-<n>`, of a file the plan does not fetch, or whose other bytes were refused as integrity; a request whose method and route are no declared probe hands over a probe (`GetIsAProbe`), a declared one hands over none, two, another package's, or files that are not its version's plan; a probe of the version (`ProbeRoute.File` false) that names no version or leaves a file of the plan out (`VersionProbeTakesOneFile`), a probe of one file that names more than its first file's content (`FileProbeTakesTheVersion`, ADR-552); a declared probe of the class remote no request reaches and no `UnsentProbes` reason names; a mirror plan's item marked a pre-release without a flag the format declares (`PlanFlagsPrereleases`, Q-ARCH-1509), a mirror plan that reads the bounds and plans a version that is not pinned under bounds that call every version a pre-release and include none (`PlanFiltersByOwnRule`, Q-REPO-730) |
| 29 ([R-EP-018](../spec/endpoints.md#r-ep-018--package-metadata-on-an-endpoint-filtering-urls-and-cache-keys)) | Over `Fixture.Exposure` ([checks_exposure.go](../../internal/formats/formattest/checks_exposure.go)): `ValidateRange` of each range and refused text, `InRange` of each version, a refused text admits nothing, and each admitted version is a version to the catalog's versioning | A range refused or a refused text accepted; a version on the wrong side; a version admitted that the versioning calls none (the decision point would refuse it under every rule); no fixture for an adapter that narrows versions, or one for a format without one (`TestR_EP_018_KitCheck29`) |
| 30 ([R-AUTHZ-016](../spec/authorization.md#r-authz-016--denial-responses-and-hidden-existence)) | Over every `GET` and `HEAD` content case ([checks_hidden.go](../../internal/formats/formattest/checks_hidden.go)): the request on an empty repository and on the seeded one whose host refuses the read answer the same `404`, body and headers; a remote twice, the upstream's `404` and a negative entry (`MemRemote.NegativeMisses`) | A `404` text that says why the item is missing; a protocol code decided by the handler instead of the route (`formats.RouteOf`); a header only one side sets; no read that answers `404` (`TestR_AUTHZ_016_KitCheck30`) |
| 31 ([R-STOR-019](../spec/storage.md#r-stor-019--copy-and-move), [R-STOR-119](../spec/storage.md#r-stor-119--copy-a-version-to-another-repository)) | A format with `ItemsCopier` and `Fixture.Copy` ([checks_copy.go](../../internal/formats/formattest/checks_copy.go)): the seeded version's closure (its `VersionClosure`, else the items of the version) is linked into a second repository on the same bytes with the format's own properties, `OnItemsCopied` runs in the target's transaction, and the target holds the package's display name, the version's display version and attributes, the lead at its target path, every copied item linked to the version, a raised revision and a `Claim` of the target package as a first version; a `PackagesLocker` locks, for this copy and `Fixture.OtherPackage` together, what the copier locks and the other package, in name order, and nothing for one package; a `NameIndexer` names an index for the unit's first target path and a remote that stores nothing; `NoCopy` skips with its reason | A format with package names and the class local with neither a copier nor `NoCopy`; a copier without a fixture; target rows that differ from the source's (`TestR_STOR_019_TheKitCopiesAVersionIntoASecondRepository`); a lock pass for one package, with a package less or in another order (`TestR_STOR_019_TheKitHoldsALockPassToTheCopier`); a `NameIndexer` that names nothing for a copied unit's path (`TestR_STOR_019_TheKitHoldsACopysPathToTheNameIndexer`) |
| 32 ([R-REPO-044](../spec/repositories-and-proxy.md#r-repo-044--pass-through-mode)) | A format that declares `catalog.Facts.PassThrough`: on a remote with `cache.storeArtifacts: false`, seeded with documents alone (`PassSeed`, else the fixture's `Seed`), a `GET` of the `Delivery` fixture's `PassArtifact`, or its `Artifact` when it names none (a tag's manifest, which a remote keeps as metadata, is no artifact to pass: OCI and Ollama name a manifest by digest and a layer) ([checks_passthrough.go](../../internal/formats/formattest/checks_passthrough.go)) | The engine was not asked; an answer other than `200` with the upstream's bytes; a stored copy read after the engine answered; a live item afterwards. The gate and the fill check run as the engine runs them; a fill check that reads a stored file fails. A remote format that neither declares it nor says in `NoPassThrough` why it needs a stored copy; one that says so skips with its reason |
| 33 ([R-STOR-020](../spec/storage.md#r-stor-020--item-properties)) | A format that declares `FileProperties` ([checks_properties.go](../../internal/formats/formattest/checks_properties.go)): each key below `PropertyPrefix`, none twice, the catalog entry carrying them as declared | A key outside the namespace (also check 1, as Register refuses it), a key declared twice. A format that declares none skips with that reason |
| 34 ([R-STOR-045](../spec/storage.md#r-stor-045--unused-remote-cache-expiry)) | A format that states `Descriptor.DocumentRows` or whose remote adapter is a `DocumentRowsDropper` ([checks_documents.go](../../internal/formats/formattest/checks_documents.go)): `DropDocumentRows` on the kit's remote repository in a transaction with the `Remote` fixture's documents, twice, and with a path that names no document | The statement without the hook (`testformat.KeepsDocumentRows`), the hook without the statement (`DropsUndeclaredRows`), no remote adapter or no `Remote` documents, an error of the hook. A format that states neither skips with that reason |
| 35 ([R-EP-018](../spec/endpoints.md#r-ep-018--package-metadata-on-an-endpoint-filtering-urls-and-cache-keys)) | A format whose exposure adapter narrows versions ([checks_exposed.go](../../internal/formats/formattest/checks_exposed.go), Q-ARCH-1304): the local documents of `Fixture.Exposure.Documents` over the `View` seed with `Exposure.Hidden` hidden, the remote `Delivery` documents and listings with `Refused` hidden, and `Exposure.Remote`'s documents with its own `Hidden` (Q-ARCH-1307), and the merged document of every `Merge` case that names a `MergeCase.Hidden` version, with its `MergeCase.Documents`, on a virtual host whose resolver answers the case's merge and plans its parts as the members (`plannedMerge`, `MergeCase.Seed` for a read that walks its members itself, OCI's tags list), each on a host whose endpoint has one rule (`SetEndpoint`) and once without rules; the host decides each target on the rule with the decision point's code (Q-ARCH-1359) | With the rule: an answer other than `200`, the hidden version's text in the body (`testformat.IgnoresExposure`, on the three classes), a version named without the rule and missing with it; no document of a class names the hidden version without the rule; a fixture without documents, a `Merge` fixture without a case that names a hidden version, a hidden version that is no version of the `View` fixture or of the case's parts or is part of another, documents or a hidden version given for a format whose adapter narrows none (`TestR_EP_018_KitCheck35`) |
| 36 ([R-STOR-022](../spec/storage.md#r-stor-022--trash-can)) | What a content case seeds, or `Again`, stored, trashed and stored again on a fresh host; then the two deletions purged and restored in five orders, and a version's files deleted apart; every host has the same fixed clock (`HostOptions.Now`), which the twin of the data port takes too (`Clocked`), since a checksum hides a publish time from the comparison and Composer's minified document leaves out a time equal to the one before it ([checks_twice.go](../../internal/formats/formattest/checks_twice.go), Q-ARCH-1548) | The rows, the routes' answers or the page's facts differ from the same history without the detour; a purge or a restore fails; a format takes the coordinates again and has no `Again` |
| 37 ([Q-ARCH-14990](../spec/architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)) | Every route that declares `Identity`, by its content cases or its examples and without a credential: on the seeded repository with its record and at a name no repository has ([checks_identity.go](../../internal/formats/formattest/checks_identity.go)) | The two answers differ in status, headers or body, or in the members of a JSON body with random values (`testformat.TellsLoginNames`). A format without such a route is skipped with that reason |
| 38 ([R-BAS-013](../spec/bastion.md)) | The routes check 12 leaves out, a login and every `Volatile` one, served to two signed-in callers who may both read the whole repository ([checks_caller.go](../../internal/formats/formattest/checks_caller.go)) | An answer that depends on who asks comes from a route that is not `Volatile`, so a Bastion could keep one caller's answer for another. A format that answers both alike is skipped with that reason |
| 39 ([R-STOR-019](../spec/storage.md#r-stor-019--copy-and-move), [Q-STOR-8750](../spec/storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)) | A format that declares `MarksUnread`, over `Fixture.Reread` ([checks_reread.go](../../internal/formats/formattest/checks_reread.go)): a file the reader takes, filled, then marked as an older release would have left it, and read again; the same file read twice; a file the reader refuses, read again; a fill of the file with each of its charges refused once, in turn | The rows, the version, the facts or the properties differ from a fresh fill's; a file refused still changes more than its stamp; the hook claims a name, publishes or fetches; the fill keeps what it charged, or ends otherwise than with the guard's refusal (`testformat.RereadKeepsFacts`, `testformat.RereadDropsVersion`). A hook that writes the mark without the declaration fails wherever it writes it (`testformat.MarkUndeclared`) |
| 40 ([R-UI-221](../spec/api-and-ui.md#r-ui-221--a-versions-general-properties-read-the-same-in-every-format)) | A format that implements `ScriptCarrier`, over `Fixture.Scripts` ([checks_scripts.go](../../internal/formats/formattest/checks_scripts.go)): the package file stored, read by the job's reader where the format has one, and answered as the API does | The file answered has another label, says something before the job ran, or yields other scripts than the fixture's (`testformat.CutsScripts`); a text `scripttext` does not make; the interface without the fixture, or the fixture without the interface |
| 41 ([R-EP-018](../spec/endpoints.md#r-ep-018--package-metadata-on-an-endpoint-filtering-urls-and-cache-keys), [R-BAS-114](../spec/bastion.md)) | For a format with the class virtual, on virtual repositories whose members have keys of the kit's own: every `GET` content case and the `Planned` fixture, the `Merge` fixture's documents and the `Exposure` fixture's virtual case, the documents on an endpoint without rules and on one whose rule exposes everything ([checks_membernames.go](../../internal/formats/formattest/checks_membernames.go)) | A `2xx` holds a member's key in its body, in what `Reach` reads from it or in a header, `Quader-Resolved-From` without rules apart; a virtual case has no members; no case was answered. What the kit's host does not serve is held by the format's own tests: the metadata a job builds (Debian, RPM) and Ansible's role ids. A format without the class is skipped with that reason |
| 42 ([R-REPO-048](../spec/repositories-and-proxy.md#r-repo-048--shadowing-check-on-the-first-publish-of-a-name)) | For a format with a `NameServer`, over `Fixture.NameAnswers` ([checks_nameanswers.go](../../internal/formats/formattest/checks_nameanswers.go)): a name no stored index lists, asked of the remote and of the same remote offline | The name is served or not known; `Rests` names no document (`testformat.RestsOnNothing`), or one the remote does not store; the offline answer names one (`testformat.RenewsOffline`); the interface without the fixture, or the fixture without the interface |
| 43 ([R-REPO-025](../spec/repositories-and-proxy.md#r-repo-025--remote-request-path), [Q-REPO-15560](../spec/repositories-and-proxy.md#q-repo-15560--what-a-document-the-object-store-did-not-take-names-is-refused-as-not-stored-and-its-addresses-are-recorded)) | The `Delivery` fixture's documents, listings and files on a remote that stores nothing and marks every document as not taken by the object store ([checks_neverstored.go](../../internal/formats/formattest/checks_neverstored.go)); `Bind` prepares the repository | A `404`, a list without a version the stored document lists (`testformat.EmptiesUnstored`), another error than `507` (`testformat.MissesUnstored`), unless `NeverStored` names the path with the `H-<n>` of its gap; an entry of it that is not needed |

#### The scripts of a package file

A format whose package files carry scripts that run on the machine that installs or builds
([R-UI-221](../spec/api-and-ui.md#r-ui-221--a-versions-general-properties-read-the-same-in-every-format)) adds a reader and its words; the
rest is the host's:

```mermaid
flowchart LR
  file[package file] --> reader[the format's reader]
  reader -->|each script| of[scripttext.Of]
  of --> hook[commit hook: PackageWriter.SetScripts]
  of --> job[job: packages/scripts.Beside]
  hook --> rows[(item_scripts, item_script_reads)]
  job --> rows
  rows --> op["GET …/versions/{version}/scripts"] --> page["&lt;quader-package-scripts&gt;"]
  rows --> runs[runs of the version]
```

| The format | Where |
|---|---|
| reads the scripts of its package file within its bounds and makes each with `scripttext.Of`; it never cuts or cleans a text itself | its reader: [debfile/scripts.go](../../internal/formats/deb/debfile/scripts.go), [rpmfile/scripts.go](../../internal/formats/rpm/rpmfile/scripts.go), [apkfile/scripts.go](../../internal/formats/apk/apkfile/scripts.go), [condapkg/scripts.go](../../internal/formats/conda/condapkg/scripts.go) |
| hands them over in the format's order, with `read` false for a file it could not read to the end; the host cleans names and interpreters (`scripttext.Kept`) and counts a file past 64 scripts or 512 KiB of kept text as unread | `SetScripts` in `OnCommit`, or `packages/scripts.Beside` in its job's transaction with the SHA-256 it read, which holds the item before the format's own row ([database.md](database.md#the-scripts-of-every-formats-package-files-00400-00414-to-00416-00437)); RPM does both, for an upload and for a cached file; Alpine reads both at the commit; Conda hands over the names at the commit and the texts in its job |
| names a script before its text is read, or without one: the kind `scripttext.Awaited` until its job wrote the text, `NotRead` or `Missing` where there is none; the state is `read`, so the version names the script | Conda alone; check 40 holds that a file waits as a whole or names every script as awaited |
| hands over a file of a kind that carries no scripts as read with none, for a version's `runs` waits for every file | the same call; RPM reads a source package like any other, and one as `rpmbuild` writes it has none |
| implements `ScriptCarrier`: the package files of a version, each with its label; `src`, alone or before a space, is a source package, which `PickScriptFile` puts after the others | its `view.go` or `scripts.go` |
| says what the version runs: `scripts.Names` in its data port, `formats.ScriptRuns` in `Describe` | nothing is said until every file is read |
| adds its words: when each script runs, what it calls them | [script-words.ts](../../web/src/app/views/packages/script-words.ts); the note under the links is `RUNS` of [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) |
| fills `Fixture.Scripts` of its kit | check 40 |

A copy of a version writes no scripts for the new file: Debian's job reads it again, and a format that reads at the commit sets them in its
`OnItemsCopied`, as Conda does with what is known of the source's. RPM and Alpine take no copy (`Descriptor.NoCopy`).

#### The second read of an unread file

A fill hook that marks a file (`<prefix>unread`) runs again over the stored file when another release or other limits read it
([Q-STOR-8750](../spec/storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).

| The format | The platform |
|---|---|
| states `Descriptor.MarksUnread`; its entry in the task `describe` follows from that | [internal/packages/reread](../../internal/packages/reread/reread.go): which files are due, the job `remote-reread`, the stamp |
| `InspectFill` reads the spool alone where `RemoteContext.Reread` is set: no question to the upstream or to today's index | [formathost/reread.go](../../internal/formathost/reread.go): opens the stored object as a spool, runs `InspectFill` and `CommitReread`, stamps a file refused still |
| `OnCommit` with `CommitEvent.Reread` ends as a fresh fill does, over the rows the first fill left: it replaces the facts, keeps what clients set or the platform counts, and queues no work a fill queues for a new file | takes the format's properties off before the hook runs and rolls all of it back on any refusal |
| fills `Fixture.Reread` of its kit | check 39 |

npm marks in its job `npm-remote-describe`, not in a commit hook: it states nothing and shares the stamp alone.

A skip without a reason fails the check. So does a skip the format contradicts: checks 1, 3, 7, 12, 13, 19, 21 and 25 with routes, 4, 22 (unless the format has no package names), 23, 24, 28 and 43 with a remote adapter, 5 with a virtual
adapter that merges a path the format knows of (`mergedPath`: `Strategy` answers `Merge` for a route's example or a `Paths` case), 6 with an `Upload` route, 8 with clients, setup templates or a guide, 9 with package names or a route that writes, 10 and 21 with package names, 11 with a
view adapter, 15 with wiki content, 16 and 17 with a `Download` route, 20 with a route that declares `ClientDigest.Checks`, 26 with `ChecksumSidecars` declared, 27 with package names and a route that writes or `PinsAndClaims`, 34 with `DocumentRows` stated, 36 with local repositories, 39 with `MarksUnread` declared, 42 with a `NameServer`, and checks 2, 18, 29 and 35 always. npm and NuGet skip nothing (`TestR_ARCH_010_NoCheckIsSkipped` in each package); Debian's fixture declares no skip either ([conformance_test.go](../../internal/formats/deb/conformance_test.go), the merge check 5 runs over its virtual adapter), though no test of its own pins that. A check with nothing to run over and no skip fails: that is how a later generic remote
class cannot pass vacuously ([generic's test](../../internal/formats/generic/conformance_test.go) shows the skips of a format with no routes).

### The in-memory host

[`formattest.NewHost(f, HostOptions)`](../../internal/formats/formattest/host.go) implements `formats.Host`: items ([store.go](../../internal/formats/formattest/store.go)), package rows
with `rev_seq`, links on a fixed base URL (`DefaultBaseURL`), renditions, readings and notifications as logs, an authorization table (`Allow`, with every call recorded),
the format's data port, and `Remote` and `Resolver` from the options (`MemRemote` is a ready remote over fixed documents; unset, they answer "not supported" like the
production host before an engine is bound). `h.Decisions()` returns the rights decisions of the last request `ServeRequest` ran, in order, each with whether the status
line was out (`ServeRequest` hands the route a writer that tells the host), for check 21. It mirrors production where a format can tell the difference:

- the package writer raises `rev_seq` once per package per transaction, however many calls touch it; `EnsureLocked` of a new package starts at 1 and does not bump an
  existing one; `KeepVersion` leads a version whose lead was removed by the first file left; `BumpRevision` is idempotent within the transaction (Q-ARCH-212); it attaches `metadata_changed` once per raised package, `Notify` accepts the areas of
  `Descriptor.NotifyAreas` only and attaches one (area, payload) once (Q-ARCH-259);
- the read stores and the writer refuse a repository outside the request's scope with an internal error (Q-ARCH-260);
- a transaction (`Write`, `Ingest().Commit`, `Remove`, `Restore`, `Seed`) is undone as a whole when its function or a `Before` hook fails: rows and notifications vanish;
  a commit sends the notifications and runs the `After` hooks;
- `Claim` on a writer bound to no request (`Seed`) answers an internal error; `SetProperties` refuses a key outside the descriptor's
  `PropertyPrefix`. Hand a property's text over whole: the platform's writer cuts it at 2,400 characters (Q-STOR-70210), the kit's keeps it;
- a commit (its lead and its companions), a link and a fill at a path the item store refuses answer `400 invalid_path` ([Q-ARCH-1960](../spec/architecture.md#q-arch-1960--the-item-store-holds-every-path-it-writes-to-the-rules-of-a-requests-own-path));
- `Ingest().Commit` of the same content at the same path is an identical commit that runs no hook; other content without `MayOverwrite` is refused, unless it is the content `MayReplace` names;
- `Authorize` asks with the request kind of `formats.DecisionKind`, which `h.Authorizations()` lists as `Kind`; `HostOptions.RefuseArtifacts` refuses every read asked as an
  artifact, as the decision point does for a caller who reads metadata alone (R-AUTHZ-010, Q-ARCH-140600);
- the host hands a route that is no `Download` stored content only after `Authorize` allowed a read of it, and answers an internal error
  otherwise (Q-ARCH-149870);
- `HostOptions.Now` is the clock of the items, versions and revisions the host stores; unset, it is the wall clock;
- `HostOptions.Endpoint` is the endpoint of every request the host builds; with `Rules`, `HostOptions.ExposureRules` are its exposure
  rules as an administrator writes them, checked as the API checks them, and the host decides every target of `Authorize`,
  `PathsAllowed`, `WikiReadable` and the read scope on them with the decision point's own code (`authz.RepositoryExposure`, Q-ARCH-1359):
  a hidden read is a missing resource, a write `endpoint_read_only`, and the endpoint's view (`Exposure`) is built from the same rules.
  `SetEndpoint(e, rules...)` (`UseEndpoint` in a test) changes both for the requests after it, so a test seeds through an endpoint
  without rules and reads through one with rules; an endpoint that brings its own view is refused, and `ServeRequest` panics on a
  request whose endpoint with rules is not the host's. `ForgetRenditions` empties the rendition cache and the reading cache as a replica's are after its
  start;
- `Readings()` keeps every reading, whatever it weighs, and reads one once for all who ask meanwhile, as a replica does
  (`ReadingsInFlight` of [readings.go](../../internal/formats/formattest/readings.go) holds both to one table): `Held(kind)` says how
  many of a kind it holds and what they weigh, `Forget` drops them;
- `HostOptions.Members` are a virtual repository's members; checks 5 and 21 give the repositories a `Merge` case's parts name;
- `Fill` commits a file as the engine's fill does, with the origin `fill` and the fill inspection, and runs `OnCommit`; the same content at the
  path is an identical commit that runs no hook. `FillHeld` is `Fill` of a file the engine held to digests: the hook reads them as
  `CommitEvent.Verified`, and a file that does not have them is refused as the engine refuses it (check 28);
- a stored document is read outside a transaction only: the host marks the context of every hook that runs in one, and
  `formattest.StoredDocument` ([stored_document.go](../../internal/formats/formattest/stored_document.go)), by which a format's in-memory
  port answers, fails with it, so every check that fills or copies a file holds the format to it. `StoredDigest` is the row's digest,
  `HeldDigest` the one of a port that holds the row, which a hook that locked a package already does not get,
  `FillAcrossAReplacement` the one case per format, `FillContext` what the engine hands an adapter. Without an inspection of the caller's,
  `Fill` runs the format's own where the commit asks for one, and repeats it as the engine does. An inspection that read a document runs
  again as for a file the remote passes through (`RemoteContext.PassesThrough`), and reads none then;
- `FillUpstream(ctx, path)` runs the format's `PrepareFill` and `OnFill` on the document the host's fake upstream holds at the path,
  without counting an ask: the seed of a format whose remote answers from rows a fill wrote, such as Helm's index
  ([fill.go](../../internal/formats/formattest/fill.go));
- `Serve` runs the format's `ServeCheck`, answers `If-None-Match` that names the item's content address `304` without the body before the
  admission (as `edge.ServeItem` does), and `Host.Serve(ctx, method, path, body, sameOrigin)` runs a request the way the dispatcher does
  (`Match`, the request, `ServeRoute`); the request's URL is the one a server parses from the client's request line, so an encoded `/`
  stays encoded in `URL.EscapedPath()`.

A seed that stores state without a hook: `h.PutItem(path, mediaType, data)`. A seed that goes through the hooks: `h.Ingest().Commit` or the format's own upload route.
Reads see the effects of a transaction as it runs (there is no isolation between a running transaction and a reader); production reads the committed state.

### Crafted inputs

[crafted](../../internal/formats/formattest/crafted/crafted.go) generates each input from a few bytes on demand, so a test holds none of the gigabytes it pretends to carry:
`TarGzEntry(name, size)` (a regular file that declares and holds `size` zeros), `TarGzEntries(n)`, `TarGzDuplicates(name)`, `TarGzSymlink(name, target)`, `ZipBomb(name, size)`
(a zip64 archive with a correct CRC, addressed by offset and never held in memory; it is 10.6 MB long for 10 GiB), `TarGzBomb(name, size)` (`TarGzEntry`'s
archive built from one compressed block repeated and held in memory, about 10 MB for 10 GiB, for a container that states its member's length, such as a `.deb`), `ZipEntries(n)`, `DeepJSON(depth)`, `WideJSON(n)`, `XMLDoctype()` (entities that expand
into each other), `DeepXML(depth)`. An `Input` is a stream (`Open`) and, for an archive, a `ReaderAt`; `formattest.SpoolOf(in)` serves it as the spool of an upload.

To add a crafted input: write the generator in `crafted.go` (a `pull` reader or a `segments` reader keeps it streaming), test in `crafted_test.go` that it is what it claims (the
standard library reads it, the size and CRC are right), then add an `InspectCase` to the standard set in [kit.go](../../internal/formats/formattest/kit.go) if every format of that archive type
should meet it, or to one format's fixture if it is specific. A format-specific ambiguity (`TarGzDuplicates`, `TarGzSymlink`) is not in the standard set: the spec asks 413 or 422 of the
kit's cases, and a format may answer such an input with its own 400.

### The test format and its defects

[testformat](../../internal/formats/formattest/testformat/format.go) is a complete small format that passes the checks (`testformat.New()` with `testformat.Fixture()`; it has no package screens, so check 11 is skipped there and the kit's own tests give it a view adapter, `kit_view_test.go`), and a named
`Defect` per check that breaks the rule the check exists for (`AmbiguousRoutes`, `CleaningMatch`, `ContentMetadata`, `NondeterministicRewrite`, `UpstreamLeak`, `MergeLastWins`,
`InspectAccepts`, `InspectWrongKind`, `InspectHeap`, `TarballVolatile`, `TemplateCredential`, `NoInstallTemplate`, `NoGuide`, `GuideCredential`, `TagWithoutRevision`,
`NamesCaseSensitive`, `WrongDocumentPath`, `AdminReadsPackages`, `NotifiesUndeclared`, `ReadsOtherRepository`, `SignatureVersion`, `NoSignatureDeclaration`,
`DownloadWithoutContentAddress`, `UndeclaredReplayHeader`, `DocumentIgnoresConditional`, `RateLimitedStatusDiffers`, `CapsRetryAfterUndeclared`, `DeclaresRetryAfterCap`, `LogsEveryFailure`, `DeclaresUnservedBody`, `DeclaresUnaddressedBody`,
`ListsAnotherPackage`, `DecidesAfterItsStatusLine`, `StoresDespiteRefusedClaim`, `JoinsWithoutClaim`, `AnswersRefusedClaimOK`, `RendersClaimRefusalBare`, `IgnoresShadowRefusal`,
`IgnoresShadowCheckError`, `ShadowWithoutRetryAfter`, `FindsWikiText` (with `Searching`, which gives the format a package view);
the options `SearchReadsPackages`, `DeclaresClientDigest`, a declaration on the tarball route, and `ChecksShadowing`, a tarball route that asks the shadowing check of a first version, are conforming variants).
Its documents carry the SHA-256 of their bytes as `ETag` and answer it `304`, as check 19 asks. Every way a declaring route can miss check 20 is one checks 16 and 19
catch as well, unless the route carries their exemption, so each defect of check 20 is tested with the fixture entry such a format would carry, `NoContent` or
`NoBastion`, and fails check 20 alone ([Q-STOR-296](../spec/storage.md#q-stor-296--each-defect-of-check-20-takes-the-exemption-another-check-grants-its-route-so-that-it-fails-check-20-alone)). [format_test.go](../../internal/formats/formattest/testformat/format_test.go) asserts that each defect fails the check the spec names, plus the checks that cannot
stand without it (routes that are not told apart cannot be served), and no other: these are the acceptance criteria of R-ARCH-010 and R-ARCH-007. To add a rule to the kit, add the defect first
and watch the test fail.

### Fuzzing

`FuzzMatch(f, format)` seeds from the route examples, their traversal mutations and the kit's inputs; for any method and path `Match` must not panic, answer only not found, method not
allowed (with `Allow`) or invalid path, never resolve a path that `repository.CleanPath` refuses, and answer the same twice (what a format's client sends in front of a path, APT's `./`, is a
further argument: what follows it has to be clean). `FuzzInspect(f, format, path, seeds...)` runs `Inspect` with the
kit's tightened limits: it must not panic, finish within its deadline, fail only with a client error (never `Internal`, never unclassified) and return properties below the descriptor's
`PropertyPrefix` only. Run one with `go test -run '^$' -fuzz FuzzR_ARCH_028_Match -fuzztime 2m ./internal/formats/formattest/testformat/`.

Every `go test` runs the seeds. New inputs are searched for every night by the job `fuzz-readers` of
[performance.yml](../../.github/workflows/performance.yml) ([Q-ARCH-33440](../spec/architecture.md#q-arch-33440--the-formats-fuzz-targets-run-every-night-in-one-job-of-a-fixed-budget-a-share-of-them-a-night)):

```mermaid
flowchart LR
  F["every func Fuzz… below internal/,<br/>without the stored format's"] --> O["one order,<br/>by package and name"]
  O --> S["the day's share:<br/>the next 15"]
  S --> B["12 minutes, builds included,<br/>shared equally: about 40 s each"]
  B -->|"a crash, a hang, no input run"| R["red, with the command<br/>that repeats it"]
```

- **A new format or target needs no entry.** [fuzzrotation](../../internal/tools/fuzzrotation/main.go) finds it by its name; it lengthens
  the round (129 targets: nine nights), not the night. The readers of the stored format have
  [a job of their own](stored-content-encryption.md#tests-and-their-cost).
- **By hand:** `make fuzz-readers`; `READERS_FUZZ_DAY=2026-12-27` repeats that day's share, `READERS_FUZZ_TARGETS` and
  `READERS_FUZZ_BUDGET` change its size.
- **A crash** is uploaded as the artifact `fuzz-readers` (14 days). The fix brings the smallest input that shows it as a seed: a file in the
  package's `testdata/fuzz/<target>/` or an `f.Add`, so every later `go test` runs it.
- **A hang:** Go kills the workers at the end of the run and answers green. The job fails a target that ended no input in its last 12
  seconds. A hang that holds only some of the eight workers is not seen.

### What the kit does not see

- Which hooks a format implements: `formats.Base` supplies no-op hooks, so the kit cannot tell an overridden `OnCommit` from the default. The fixture must hold a change case for each hook the
  format overrides; a hook with no case is a gap nobody reports.
- The action of a route no case reaches: check 13 holds every route's `Action` to its kind, but a handler's `Authorize` targets and its stop at a refusal
  only for the routes a content or change case serves. The routes listed in `NoContent` and `NoRevision` that no case reaches (npm's routes of what it
  does not implement) keep that half in the format's own tests or its integration area.
- What a route `NoContent` lists that no other read of check 21 serves, and a `Remote` document that needs one the fixture does not hold
  (Ansible Galaxy's role versions), decide for a reader of one package
  ([H-1383](../spec/bastion.md#h-1383--per-package-sharing-rests-on-the-cores-notes-and-kit-check-21)).
- Whether a client really checks what a route declares (`Route.ClientDigest`): check 20 holds the route's answers to the stored blob, never
  the client; the declaration rests on its `Evidence`, and the table test makes every change of it a reviewed one.
- What a refused write leaves outside the in-memory host: check 27 compares its items, package rows, versions and notifications, not the
  format's own rows in the twin of its data port, the audit events, or what the ownership rule and the shadowing check decide (owners,
  reservations, manage, the exposure set, a remote member's probe). Those are the [authz](../../test/integration/authz/) and
  [virtual](../../test/integration/virtual/) integration areas' and, for a write path of a format's own (a push through a virtual
  repository, Debian's names from the remote's indexes), that format's area.
- The dispatcher's order of checks and the error shapes of the chain: [dispatcher_test.go](../../internal/api/dispatch/dispatcher_test.go).
- Retried transactions: `Write` runs the function once; a format with a non-transactional twin of its data port must not depend on a rollback.
- A leak of package bytes through an `Upload`, `Delete` or `Admin` route that the kit detects only when the bytes appear unchanged in the body or the route served an item; a `Volatile` route is allowed to return them (Q-ARCH-258), so what a search puts in its answer is the format's to review.
- A format that reads a member it took from `rq.Repo.Members()` instead of `rq.Member`: the stores accept every member of the request's repository, so the per-member read check of R-AUTHZ-009 rule 2 is skipped without anyone noticing (Q-ARCH-260, [H-329](../security/repository-model.md#h-329--a-format-that-reads-a-member-without-rqmember-skips-the-per-member-read-check)).

## Untrusted content

[internal/formats/untrusted](../../internal/formats/untrusted/) is the one place that enforces R-ARCH-028 for every format. It is a leaf (`errs`, `openpgp`, the decoders of xz and Zstandard, `golang.org/x/text`); a format may import it.
Every reader takes a `Limits` and treats an unset field as the default (`DefaultLimits().Tighten(l)`), so a zero `Limits` is never unbounded; a format can only tighten
(`Descriptor.Limits`, `Tighten`). A `Limits` field that is crossed is `untrusted.TooLarge` (413); a structure the readers refuse is `untrusted.Refused` (422, code `content_refused`).
A format maps both to the codes of its protocol; `IsTooLarge` and `IsRefused` classify. Decision: [Q-ARCH-217](../spec/architecture.md#decisions).
A failure of the source under an archive is neither: an error other than `io.EOF`, or a zip read or a tar stream (`SourceSize`) that ends
inside the size the caller named, is answered as that failure, so a caller retries an object store that broke off instead of judging the
content (the signature checks do, [artifact-signatures.md](../security/artifact-signatures.md#what-a-verdict-rests-on)).

| File | Responsibility |
|---|---|
| [limits.go](../../internal/formats/untrusted/limits.go) | `Limits`, `DefaultLimits`, `Tighten` (never loosens), `Bound` (the document cap: `DocumentBytes`, else `ManifestEntryBytes`) |
| [bounded.go](../../internal/formats/untrusted/bounded.go) | `Limit` and `ReadAll` (fail with `TooLarge` instead of cutting), `WithContext`, `Limits.Context` (the deadline), `Ended`, `Interrupted` and `EndedBy` (whose time was up) |
| [json.go](../../internal/formats/untrusted/json.go) | `CheckJSON` (one pass over the bytes for nesting depth and number of values, strings skipped), `CheckJSONLevels` (counts only the values of the first levels, for a decoder that keeps the rest as bytes, [Q-IMP-5040](../spec/import.md#q-imp-5040--a-sources-document-is-decoded-within-a-bound-on-its-nesting-and-on-the-values-the-importer-keeps)), `DecodeJSON`, `UnmarshalJSON`; `JSONObject` returns an object's members by exact names and refuses one used twice, for a caller that decides an identity, a right or an address on a document a client reads too ([Q-ARCH-1587](../spec/architecture.md#q-arch-1587--a-document-quader-decides-on-is-read-by-exact-names)); `CompactJSON` is for a value the caller writes into a document of its own: it refuses, at every level, what two parsers read differently ([Q-ARCH-1593](../spec/architecture.md#q-arch-1593--a-foreign-json-value-quader-passes-on-is-refused-where-two-parsers-read-it-differently)) |
| [walk.go](../../internal/formats/untrusted/walk.go) | The parts of a document one at a time, counted before anything is allocated for them: `WalkText(doc, sep, max, fn)` for lines (`"\n"`) or paragraphs (`"\n\n"`), with `PieceBytes(max)` for the length of one; `WalkArray(dec, max, fn)` and `WalkObject(dec, max, fn)` over a `json.Decoder`; `SkipValue(dec)` passes a value and keeps nothing of it |
| [listing.go](../../internal/formats/untrusted/listing.go) | `ReadListing[T](doc, Listing, meter)`: an answer that holds one list, as a search of an upstream's catalogue does. It decodes the first entries, as many as were asked for, each charged before, counts the others without decoding them, and reads the members the caller names ([Q-NUGET-66300](../spec/formats/nuget.md#q-nuget-66300--a-mirror-reads-a-catalog-within-200000-pages-and-5000-items-a-page-entry-by-entry)). `formattest.CheckSearchAnswer` holds a format's search to it |
| [msgpack.go](../../internal/formats/untrusted/msgpack.go) | `CheckMsgpack` (one walk: the document bound, nesting and number of values by the JSON bounds, every declared length against what is left), `NewMsgpackReader` and `DecodeMsgpack` (a cursor: `Peek`, `ReadMapHeader`, `ReadString`, `ReadInt`, `Skip` hands out a value's bytes), `MsgpackWriter` (the shortest encodings; `JSON` converts a JSON value as conda's indexer does, R-CONDA-006) |
| [xml.go](../../internal/formats/untrusted/xml.go) | `CheckXML` (any declaration, so any document type declaration, is refused; nesting depth; well-formedness; UTF-8 only), `DecodeXML`, `UnmarshalXML` |
| [tar.go](../../internal/formats/untrusted/tar.go), [tar_codec.go](../../internal/formats/untrusted/tar_codec.go) | `NewTarGz` (options `ContainedSymlinks`, whose link targets count together against 16 MiB and which brings the rule of `tar_links.go`, `GlobalHeaders` for an archive `git archive` wrote ([Q-ARCH-1599](../spec/architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it)), `SourceSize`, `StopBefore` to end a walk before an entry it never hands out; `ReservedNames` for the members the format finds by name; `EqualCopies` for an archive its client reads though it holds a file twice, `EqualCopiesAndModes` where that client runs files of it; `PassBounds` for a pass that digests each entry, keeps nothing and needs more entries or inflated bytes; `Uncompressed`, `ZstdCompressed` (by need, below), `Bzip2Compressed`, `XzCompressed` (its checks verified) for a tar that is not gzip-compressed, every bound alike, `ZstdCompressed` with a window of its own or 0 for `UncompressedBytes`), `TarReader` (`Next`; `Read` and `ReadEntry` for what is kept, `Stream` for what is not, `Close`); `OnlyZeros`, the padding after a gzip stream for a reader of a format's own (npm's) |
| [tar_headers.go](../../internal/formats/untrusted/tar_headers.go) | `GuardedTar`: `archive/tar`'s reader behind a guard over the header blocks, which refuses an entry whose extension headers two readers read differently ([Q-ARCH-1600](../spec/architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind)), and a PAX header with a record they do not cut or apply alike ([Q-ARCH-48930](../spec/architecture.md#q-arch-48930--a-pax-header-is-refused-in-the-forms-that-readers-of-a-tar-do-not-read-alike)). `TarReader` always reads through it, so a format does nothing for it; a reader of a format's own takes `NewGuardedTar` in the place of `tar.NewReader`, or its archive has two readings; `AdmitGlobalHeader` makes it hand out the one global header of Q-ARCH-1599, which the reader passes over and counts (npm's). The option `NoExtensionHeaders` is for a format whose packages hold none (a gem's outer tar, CRAN). `Type` is an entry's type byte as the archive holds it, for a format that admits only some (Alpine's package and index). Every `Next` of the inner reader goes through `GuardedTar.Next`: the guard learns there where the next header block lies |
| [tar_copies.go](../../internal/formats/untrusted/tar_copies.go) | `fileCopies`, behind `EqualCopies` and `EqualCopiesAndModes`: hashes each regular file as it passes, also one the caller leaves unread. `Next` passes over an equal copy; one that differs refuses the archive under `CopiesDiffer`, which names the file ([Q-HELM-46](../spec/formats/helm.md#q-helm-46--a-file-a-chart-archive-holds-twice-with-the-same-content-counts-once)) |
| [tar_links.go](../../internal/formats/untrusted/tar_links.go) | `archiveLinks`: the links so far as a tree of their folded names. An entry a client would write through one refuses the archive under `ErrThroughLink`, which a caller asks for with `errors.Is` ([Q-ARCH-1597](../spec/architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links)). Each link is followed through the others, the earlier ones again when a later link lies on their way, and refused when it leaves the archive or cannot be followed ([Q-ARCH-56650](../spec/architecture.md#q-arch-56650--a-link-is-followed-through-the-other-links-of-its-archive-and-refused-when-its-way-leaves-it)). A format does nothing for either |
| [tar_hardlinks.go](../../internal/formats/untrusted/tar_hardlinks.go) | `HardLinks`: a hard link to an earlier regular file is handed out with `Entry.Hard` and the file as `Entry.Target`, without content: the caller has seen the content or walks again for it. For a format whose own tool writes such links ([Q-ARCH-10800](../spec/architecture.md#q-arch-10800--a-hard-link-to-an-earlier-file-reads-as-that-file-for-a-format-that-asks)) |
| [xz.go](../../internal/formats/untrusted/xz.go), [xzblocks.go](../../internal/formats/untrusted/xzblocks.go), [zstd.go](../../internal/formats/untrusted/zstd.go), [zstdframes.go](../../internal/formats/untrusted/zstdframes.go), [work.go](../../internal/formats/untrusted/work.go) | `NewXZReader`, `NewZstdReader` and their `…Max` forms with a cap in bytes: a stream of its own, its checks verified, with a dictionary or window of at most `MaxWindow` (64 MiB); `NewZstdReaderWindow` with a window bound of the caller's; `NewZstdReaderByNeed` refuses a frame for the window its content needs, not for the one it declares ([Q-ARCH-1598](../spec/architecture.md#q-arch-1598--a-packages-zstandard-tar-is-held-to-the-window-its-content-needs)), for content no other decoder of Quader's reads again, with `MaxNeededWindow` (128 MiB) where the reader is sized for it; `NewXZBlocksReader`, `NewXZStreamsReader` for stored files, whose checks are not verified; `NewXZHeadReader` for the first bytes of one alone, in a dictionary of 4 KiB; `NewBzip2Reader`. Each takes the context of its work first and charges what it allocates to it, below. A crossed bound of the window is `TooLarge` under `ErrWindow`. No format opens the modules' decoders itself (`CheckDecoders`, Q-ARCH-1560) |
| [lz4.go](../../internal/formats/untrusted/lz4.go), [lzip.go](../../internal/formats/untrusted/lzip.go), [lzw.go](../../internal/formats/untrusted/lzw.go) | `NewLZ4Reader`, `NewLzipReader` (every frame or member, a dictionary of at most `MaxWindow`; what follows the last stays in the reader), `NewCompressReader` (`.Z`, 256 KiB), each with a cap in bytes and beside `LZ4Header`, `LzipHeader` and `CompressHeader`, which tell the format by its first bytes; used by the malware walk, lz4 by the model check too |
| [zstdpieces.go](../../internal/formats/untrusted/zstdpieces.go) | `ZstdPieces`: the pieces of a container that compresses each into a Zstandard frame of its own, all with one dictionary (zchunk). A frame is refused unless it states the size and the dictionary its container gives it and a window within the caller's bound ([Q-RPM-214](../spec/formats/rpm.md#q-rpm-214--the-zchunk-form-of-a-list-is-read-by-a-reader-of-its-own)) |
| [zip.go](../../internal/formats/untrusted/zip.go) | `NewZip`, `NewZipDeclared`, `ZipReader` (`Entries`, `CheckEntry`, `ReadEntry`, `StreamEntry`, `OpenEntry`, `Close`); `StreamEntry` copies an entry to a writer without holding it (a provider's executable through SHA-256, R-TF-006), `OpenEntry` hands it out as a stream held to its declared size (a `.conda`'s info member, R-CONDA-004); `CheckEntry` judges the bounds of one entry (declared size, ratio) from its declaration and reads nothing, so a caller that can go on without the entry tells them from the bounds of the whole archive, which only `ReadEntry` meets; `Limits.DeclaredEntryCap` lets such a caller count a rejected entry at its bound toward the declared total (R-VULN-004, Q-VULN-116) |
| [zipkept.go](../../internal/formats/untrusted/zipkept.go) | `ZipDirectory`: the checked directory of an archive, to keep (`ZipReader.Directory`, `Bytes`) and to open the same bytes again without reading it (`Open`); an entry's bytes are held to its checksum |
| [reserved.go](../../internal/formats/untrusted/reserved.go) | `Reserve(names...)`: the members a format finds by name, `*` for a part of one segment, and `ReserveName(name)` for one name the caller found in the archive, taken literally; `ZipReader.CheckNames` and the tar option `ReservedNames` refuse an archive that spells one of them, or a folder above it, a second way ([Q-ARCH-1586](../spec/architecture.md#q-arch-1586--a-member-a-format-reads-by-name-has-one-spelling-in-its-archive)). `ZipEntry.Names` are the names a client may take for an entry |

What the archive readers enforce, and what stays with the format:

| Rule | tar.gz | zip |
|---|---|---|
| Entry count | `Entries`, at the header | `Entries`, from the end record, before the standard library parses the directory |
| Declared bytes of all files | `StreamBytes`, at the header | `StreamBytes`, at open |
| Bytes read into memory | `UncompressedBytes` in total; `ReadEntry(max)` refuses a declared size above `max` (default `ManifestEntryBytes`) before inflating | the same, per `ReadEntry`; the size of one entry is also `CheckEntry`'s; `StreamEntry` holds nothing and refuses a declared size above `max` (default `StreamBytes`) |
| Inflated bytes | capped at `StreamBytes` plus a per-entry overhead, skipped content included | cut at the declared size; a stream that disagrees is refused |
| Ratio | `Ratio` against the compressed bytes the inflater consumed: of the archive so far for every byte it inflates, whatever the caller does with it, beyond `RatioAllowance` (64 MiB, [Q-ARCH-219290](../spec/architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)); of the entry in `Read` and `ReadEntry`, beyond 128 KiB of read-ahead. `WithoutArchiveRatio()` leaves the archive's ratio out of a walk; the entry's ratio stays. It is conda's, for `info/`, and no other reader's. A test lowers `RatioAllowance` to keep its archive small, through a format's remote with `LowerRatioAllowance` | `Ratio` on the declared sizes, before inflating (`CheckEntry`, and `ReadEntry` after the size and the memory bound) |
| Deadline | The end of the context ends the read at the next read of decompressed bytes, whatever the compression ([Q-ARCH-41240](../spec/architecture.md#q-arch-41240--the-shared-tar-reader-asks-its-context-before-every-read-of-decompressed-bytes)). Take the reader's context from `Limits.Context` and return `untrusted.Ended(ctx)`, which is the refusal at `read_seconds` when the reader's own time is up and the context's error when the request ended; never compare `context.DeadlineExceeded`, and give the read of a body that is still arriving no such context ([Q-ARCH-159670](../spec/architecture.md#q-arch-159670--the-time-of-a-reader-is-a-bound-and-travels-as-its-refusal)) | The same for an entry, and between the headers of the directory |
| Names | A name used twice (a directory's trailing slash is no second name) is refused, but for an equal copy of a file under `EqualCopies` (charts) or `EqualCopiesAndModes` (PyPI's source distributions: executable alike too); so is a reserved name spelled a second way, under the option `ReservedNames`. At most 16 MiB together | The same, the 16 MiB too unless a declared pass sets `NameBytes` (Go: 32 MiB), and 16 MiB for the extra fields and comments `archive/zip` keeps; the central directory's name must equal the local header's; a reserved name spelled a second way is refused by `CheckNames`, which the format calls |
| What an entry's headers state | One extension header of a kind, below | The local header states the directory's method, and its sizes unless it leaves them to a data descriptor ([Q-ARCH-7331](../spec/architecture.md#q-arch-7331--the-shared-zip-reader-refuses-a-member-with-two-sizes)); a data descriptor it announces follows the data and states the directory's checksum and sizes; neither header marks the entry as encrypted ([Q-ARCH-20740](../spec/architecture.md#q-arch-20740--the-shared-zip-reader-refuses-a-member-whose-headers-or-data-descriptor-disagree)) |
| Entry types | Hard links (but one to an earlier file under `HardLinks`), devices, sparse files, PAX global headers refused, and an entry with two extension headers of a kind, a PAX header beside a GNU one, or an empty or doubled record; a PAX record with a line break, a `size` other than the header's, `SCHILY.realsize` and `SUN.holesdata`; a symbolic link too, but under `ContainedSymlinks`, which admits one that stays in the package, also through its other links, and no entry written through one; under `GlobalHeaders` the global header `git archive` writes first is passed over | Links and methods other than store and deflate refused |
| After the archive | Only zero padding, held to the ratio of an entry ([Q-ARCH-1395](../spec/architecture.md#q-arch-1395--the-zeros-after-a-tars-end-are-held-to-the-ratio-of-an-entry-and-compared-a-chunk-at-a-time)), a clean gzip trailer, and up to the end of the file zero padding again and no second member ([Q-ARCH-1601](../spec/architecture.md#q-arch-1601--only-zero-padding-may-follow-the-gzip-stream-of-an-archive)); after another compression, nothing; after a plain tar's zeros, under `LineBreakAtEnd` (gems), one CR LF ([Q-GEMS-67](../spec/formats/rubygems.md#q-gems-67--one-cr-lf-may-end-a-gem)) | No bytes in the central directory its entries do not account for, none between it and its end record, and no second end record: the directory the scan bounded is the one `archive/zip` reads ([Q-ARCH-1573](../spec/architecture.md#q-arch-1573--a-zips-central-directory-ends-where-its-end-record-begins), [Q-ARCH-1574](../spec/architecture.md#q-arch-1574--a-zip64-record-counts-whenever-its-locator-is-there)) |

What a format still does itself: the rules of its own protocol (npm's single first path component, case-folded `package.json`, link targets: [tarball](../../internal/formats/npm/tarball/tarball.go) implements them with
its own finite limits, as R-ARCH-028 allows a streaming pass) and the charge of what a reader of its own keeps (Q-NPM-33570, Q-NUGET-52770), which entry is the manifest and the call that reserves its name, and the mapping of the two error kinds to its codes. Names are never file-system paths: nothing in the package writes to disk.

**Close the reader.** `NewTarGz`, `NewZip` and `NewZipDeclared` charge the entries they keep to the request's work memory
([Q-ARCH-169330](../spec/architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads)). Defer `Close` where you open one:
until then the entries of a zip, and of a tar whose walk you leave early, stay charged. A name a reader keeps is a string of its own, so its
length is what it holds. Never turn the guard's refusal (`untrusted.NoRoom`)
into a refusal of the file: return it as it is, before you map any other error. Checks 6 and 39 hold every format to both, and a read of the
kit's own where every charge waits longer than the reader's time.

**Pass the context to the decoder.** A decoder of this package charges its dictionary or window to the work memory of the context it is opened
with, before it allocates it ([Q-ARCH-219300](../spec/architecture.md#q-arch-219300--a-decoder-charges-what-it-is-about-to-allocate-by-itself)); a format
charges nothing for it. Give it the context `Limits.Context` or `PassContext` returned, never `context.Background()`. The charge ends with
the stream; call `untrusted.CloseDecoder` where you leave a stream before its end and go on with other work. In a transaction, which must not
wait, pass `workmem.AtOnce(ctx, refusal)`.

**Count first, then take apart.** A foreign text is never split whole and counted afterwards: 16 MiB of line feeds become 256 MiB of string
headers ([Q-ARCH-1555](../spec/architecture.md#q-arch-1555--a-foreign-documents-parts-are-counted-first-and-read-one-at-a-time)). Use a
walk, or `SplitSeq` where a bound on the count is not needed. `CheckWholeSplits`
([wholesplit.go](../../internal/archtest/wholesplit.go)) refuses `strings.Split(text, "\n")` in a format's code; an exception enters
`WholeSplitAllowed` with its reason and leaves it with the code.

**Each once, by a map.** A list from outside is read with `WalkArray` and a bound on its entries, and an entry seen before is found in a map,
never with `slices.Contains` over the result: 90,000 versions in 1 MB took 7.9 s that way
([Q-ARCH-1582](../spec/architecture.md#q-arch-1582--an-entry-of-a-foreign-list-is-found-again-in-a-map-at-each-place-that-looks)). Models:
`parseJSON` of [parse.go](../../internal/formats/pypi/index/parse.go), `listReader` of
[upstream_list.go](../../internal/formats/terraform/upstream_list.go). `null` is no list to `WalkArray`, and `UnmarshalJSON` hides a bound that
an `UnmarshalJSON` method inside it raises: walk instead. `cputime.Linear` holds a reader to its growth.

**A bound of a remote's download carries a key.** A format that refuses what an upstream sent because it crossed a bound of Quader's
marks the error with `errs.WithBound(errs.BoundX, limit, value)` ([R-CUR-034](../spec/remote-curation.md#r-cur-034--a-failure-says-whose-it-is-and-whether-another-attempt-can-change-it)),
so the queue's failure is class `bound` with `{"key", "limit", "value"}`. The key is a value of [bounds.go](../../internal/errs/bounds.go)
and nothing else: `errs.BoundKey` cannot be made outside `errs`, and `TestR_CUR_034_EveryBoundNamesAKeyOfTheList` refuses a call that
names none ([Q-CUR-330](../spec/remote-curation.md#q-cur-330--a-bound-is-named-by-a-key-of-a-closed-list-and-worded-by-the-screen)).
A new key says who raises it (`raisedBy`) and with which setting, and ends in its unit: `_bytes`, `_ratio`, or what it counts
([Q-CUR-56420](../spec/remote-curation.md#q-cur-56420--a-reader-names-the-bound-it-means-and-the-last-word-of-a-key-is-its-unit)). The words of a key of
bytes name the thing that has the size ("a model's manifest"), those of a count follow the number ("layers of a model's manifest"). A format whose archive limit is a setting says so at its mark
(`errs.RaisedBy`, [Q-CUR-27530](../spec/remote-curation.md#q-cur-27530--a-failed-download-names-a-remedy-only-where-its-bound-says-who-raises-it)).
The archive readers of `untrusted` mark their own bounds, and a wrapper keeps the cause. A raise of `upstream_item_too_large`, or a
`untrusted.TooLarge`, without a mark or a cause fails the same test.
A new bound adds, in the same change: its `BoundKey` with English words to `bounds.go` and to `BoundKeys()`; the key to the enum
`RemoteDownloadBoundKey` of `api/openapi.yaml` (`make generate`; `TestR_CUR_034_TheBoundKeysOfTheAPIAreTheCodes` holds both lists equal);
its English and German words to `boundWords` of
[download-words.ts](../../web/src/app/features/repositories/downloads/download-words.ts) and `messages.de.xlf` (the web build fails on
a key without words). A bound that means the same as one listed takes that key.
The readers of `untrusted` set theirs themselves: `upstream_document_lines`, `upstream_document_line_bytes`, `upstream_list_entries`,
`upstream_document_values`, `upstream_document_depth`, `read_bytes`, `decoder_window_bytes`, `signature_bytes` and `signature_packets`. Ask
`errs.BoundIs` for the bound you mean. A reader that takes any mark for its own says something untrue of the next bound. A
format keeps the cause when it wraps their refusal (`errs.WithCause`), or marks its wrapper with a more specific key, which is found
first (Terraform's `sha256sums_lines`).

What is not covered: an archive in several parts is refused, not read; the zip reader inflates no entry to check what its headers state ([H-5124](../spec/architecture.md#h-5124--a-zips-members-are-not-inflated-at-the-upload-to-check-what-their-headers-state)) and does not compare
the checksum of the local header, the flag bits 3 and 11, or what lies between two entries; an entry whose compressed stream is longer than the central directory says is read only up to the declared compressed size by the standard library and refused as damaged (this path is not covered by a
test of its own).

## Signatures on the wire

The optional capabilities of the formats' wire behaviour of signatures ([signatures.md](signatures.md#package-3-built)), read by
`CapabilitiesOf` like every other: `RemoteCaps.Signatures` (`formats.SignatureFetcher`, a remote adapter that fetches its signatures in the
background: OCI, npm, PyPI, generic), `RemoteCaps.SignatureTargets` (`formats.SignatureTargeter`, a format whose fetches a gate asks for: generic, ADR-921), `Capabilities.SignatureCoverage` (`formats.SignatureCoverage`, a format whose signatures cover an index:
Debian, Terraform), `Capabilities.SignatureCarriers` (`formats.SignatureCarriers`, a format whose signature object is read with another blob it names:
OCI's signature manifest and its layer, asked at every commit, Q-SIG-474) and `Capabilities.SignaturePublishers` (`formats.SignaturePublishers`, a format whose publisher statement is in its own rows: npm's
version `repository`, read after `Detect` in the recording transaction, ADR-445). `Host.Signatures()` answers what a format asks of the verdicts before it serves a signature (`formats.SignatureVerdicts`;
`formats.NoSignatureVerdicts` until the trust step is wired), `Host.Signatures().CheckAttestations` checks an upload's attestations while
it waits and writes the publisher statement from the uploading CI job (R-SIG-081, R-SIG-082; the kit's double is `formattest.Attestations`,
[signatures.md](signatures.md#an-uploads-attestations-r-sig-081-to-r-sig-083)), and `Host.Signatures().Refuse` applies the gate per repository to a stored
document the format serves without the item store (a remote OCI repository's tag, R-SIG-064); every item served through `Items().Serve`
passes the gate without a line of the format. A format with a background fetch queues its targets through its data port from the storing
transaction. Quader's own registry signatures (stage 2: npm's `dist.signatures` of a local version and the keys of a local repository)
reach the format through its data port as well, not through the contract ([signatures.md](signatures.md#package-2-of-stage-2-built),
Q-SIG-156): a future format whose clients check a registry's signature reads them the same way.

## Changing the contract

The contract is frozen ([ADR-141](../decisions.md#adr-141--the-format-contract-is-frozen-at-version-1)): it only grows.
An addition is a decision block (`Q-`) of the specification or an ADR; a breaking change is an ADR (R-ARCH-025, Q-ARCH-256, Q-ARCH-280).

The additions of [ADR-161](../decisions.md#adr-161--the-format-contract-gains-the-registry-root-the-upstream-handshake-head-revalidation-and-upload-sessions)
show the three kinds: `Host.Uploads()` and `Ingestor.Link` are services (the production host implements both over `internal/uploads` and
the item store, [oci.md](oci.md#upload-sessions-r-stor-011); the in-memory host implements `Link` and takes an `UploadSessions` in `HostOptions.Uploads`),
`Authenticator` and `Revalidator` are optional interfaces, and `catalog.Facts.RegistryRoot`, `UpstreamPresets`
([ADR-198](../decisions.md#adr-198--the-format-catalog-names-a-formats-upstream-presets-and-the-contract-is-at-version-4)),
`Refusal.Base` and `SetupData.ImagePrefix` are facts that every layer reads.

Ordered steps for a new behaviour:

1. Ask first whether it is a service a format calls (a method of `Host`, `PackageWriter` or a store): adding one breaks no format. Do that, with the in-memory twin in
   [store.go](../../internal/formats/formattest/store.go) and the production implementation in `internal/formathost`, and stop.
2. If a format must implement it, and every format answers it, add the method to `Format` (or to an adapter) together with its default in `Base` (or `RemoteBase`).
3. If only some formats have it, or the core cannot call it yet, declare an optional interface in `internal/formats`, add a field to `Capabilities` and the assertion to
   `CapabilitiesOf` ([formats.go](../../internal/formats/formats.go)): that function is the one place the architecture test allows to assert to an interface of the package.
   The core reads `formats.CapabilitiesFor(id)`.
4. Write the block into R-ARCH-008 or R-ARCH-009 of [architecture.md](../spec/architecture.md) in the same change (`TestR_ARCH_008_TheWrittenContractEqualsTheCode` fails otherwise);
   an optional interface also gets its row in the table of its side under "Optional behaviour" and the count above it
   (`TestR_ARCH_008_TheTablesOfOptionalInterfacesNameWhatCapabilitiesOfReads` fails otherwise).
5. Add the kit check, or extend one, with a named defect in `testformat` that fails it.
6. Raise `ContractVersion` only if the meaning of an existing method changed, a signature changed or a member left, and apply that to every format in the same change.
7. Write the decision block, or the ADR of a breaking change, and regenerate the surface file in the same change: `go test ./internal/formats -run TestR_ARCH_025 -update-contract`. Until then
   `TestR_ARCH_025_TheFrozenContractChangesOnlyWithItsSurfaceFile` fails with one `-`/`+` line per changed member of
   [testdata/contract.txt](../../internal/formats/testdata/contract.txt); an exported function or value also needs its name on a spec page
   (`TestR_ARCH_008_EveryExportedFunctionAndValueOfTheContractIsNamedInTheSpec`).

## How to add a format

The one checklist; [repositories.md](repositories.md#how-to-add-a-format) and [e2e.md](e2e.md#what-a-new-format-adds-to-the-tests) point here.
Each step ends with what fails when it is missed. **Held** names the test, the kit check, the build or the refusal of `Register` (a refusal panics
at init, so every test binary that imports `formats/all` fails); a kit check holds a format only through its conformance test of step 6.
**Not held** fails nothing, and each mark says why ([Q-ARCH-1099](../spec/architecture.md#q-arch-1099--a-step-of-how-to-add-a-format-is-held-by-a-test-over-the-registry-the-tables-of-the-documents-stay-unheld));
a table of a document is read by a person and checked by the review of the format's phase, since a test of its rows would hold the page's form.
A format's phase states what it costs per tier against [the budget of today's formats](test-cost.md#17-what-a-format-costs-per-tier-2026-12-09)
and writes its row there.

1. Write the spec page `docs/spec/formats/<id>.md` (routes, grammar, error shape, hooks, tables) and its decisions, in the numbers the owning plan assigns,
   and add the page to the table in [spec/README.md](../spec/README.md).
   **Held:** `coverage -check` once a test names the page's requirement IDs (an unknown ID fails). **Not held:** the row of the spec README's table, a table of a document.
2. Create `internal/formats/<id>/` with a type that embeds `formats.Base`, implements `Signatures()` (the format's row of
   [signatures.md](../spec/signatures.md) R-SIG-002, a detector and `Gate`, the classification of what the signature gate of a repository
   judges (R-SIG-063: an artifact with what covers it, a carrier of signatures, a signature file, or nothing), and `AttestationSubjects`, the
   stored items Quader's receipt attestation is about with the declaration's `Attests` (R-SIG-044: the artifacts a client fetches, never a
   carrier of a signature), or `formats.NoSignatures(reason, attestsNone)`, plus its cases of kit check 18 (`Signatures` and `GateCases` with
   `Attested`), its row in the table, which
   `TestR_SIG_002_EveryFormatDeclaresItsRowOfTheSpecification` holds, and its row in R-SIG-063's table; [signatures.md](signatures.md)) and `Descriptor` (facts, `ContractVersion: formats.ContractVersion`,
   `Names` if it has package names, `Fold` if a local repository holds one spelling of a name (R-AUTHZ-018 rule 1, ADR-955), `PropertyPrefix`, `FileProperties` if a version's files carry keys of their own (a platform, Q-UI-2065), `DataPort` if it has side tables, `VersionFetch` if it has package screens: what a client
   fetches to install a version, and add the format with its rule to the test of [all_test.go](../../internal/formats/all/all_test.go)), `Routes`, `Match` (one call of `formats.MatchRoutes`), `Classify` and
   `PackageDocumentPath`. Authorize the path you serve: a route that is no `Download` and names a content path is decided as a download; declare
   `ContentAsDocument` only with a decision of the spec (Q-ARCH-140600). Mark each route that is a step of an upload with `UploadStep`
   ([Q-LIM-34980](../spec/usage-and-limits.md#q-lim-34980--the-route-says-that-it-is-a-step-of-an-upload-not-the-path)) and list it in the
   fixture's `NoRevision` with its reason: kit check 9 refuses the mark on a route that changes package rows. **Not
   held:** without the mark each step counts as a publish. Then add what it needs of the hooks, the adapters (`Remote()` exactly when `Classes` lists `Remote`, `Virtual()` likewise), `Exposure()` and `WriteError`.
   A format with the class `remote` declares its probes in `Descriptor.Probes` (`File` for a probe of one file, ADR-552), calls `rq.Host.Remote().Probed` in each probe's handler once
   it answered (with the files the answer names, a probe of one file its file first), implements `RemoteAdapter.ProbeContent` (`formats.ProbeFiles(p)` when a version is one
   file), adds its row to `TestR_REPO_065_EveryFormatDeclaresItsProbes` in [all_test.go](../../internal/formats/all/all_test.go) and a unit
   test of its probes, `TestR_REPO_065_WhatAProbeOf<Format>Is` in its `probe_test.go`, with `formattest.MemRemote`, whose `ProbesSeen`
   lists what the handlers told it ([proxy.md](proxy.md#a-probe-starts-the-download)).
   With the class `virtual` too, its virtual handlers call `Probed` on the same requests with the virtual request (or a member's, when they
   answered from a member's own handler); `ProbedOnSeen` says which, in `TestR_REPO_065_WhatAProbeOf<Format>IsThroughAVirtualRepository`,
   and `TestR_REPO_065_AProbeIsAProbeThroughAVirtualRepositoryToo` holds that every probe route serves the class `virtual` (Q-REPO-367).
   Where a job builds the virtual's index, the build's fingerprint takes `Repository.Serving` of the repository, its nested ones and its
   members, never `Version`, and each member's `Delivery().Fingerprint()`, since a rule's write raises no serving version and enqueues the
   build by itself (`buildsOnRules` of [wire_delivery_rules.go](../../internal/app/wire_delivery_rules.go),
   [Q-RPM-114730](../spec/formats/rpm.md#q-rpm-114730--a-remote-members-delivery-rules-are-an-input-of-a-virtual-repositorys-build)). The
   hook of a repository's change that enqueues it asks `repository.ServingChanged` first ([Q-REPO-45790](../spec/repositories-and-proxy.md#q-repo-45790--a-second-counter-says-which-changes-of-a-repository-a-built-index-must-follow)).
   **Not held:** a build on `Version` gives the same index, only more often; its `BuildsOfChanges` case of [served.go](../../test/integration/testenv/served.go) shows it.
   A format with the class `remote` keeps every version its remote holds in the version lists it serves, also after the upstream dropped it
   (the stored document plus its own rows of the cached version, one statement per request, part of the validator; npm's and NuGet's
   `held.go`), and gives kit check 24 the `Held` case of its `Delivery` fixture: the upstream without `Refused`, a `Hold` that writes its
   twin's rows of the cached version, and the `Lists` that must name it ([repositories-and-proxy.md](../spec/repositories-and-proxy.md)
   Q-REPO-494).
   Where its packages have no document of their own (`Facts.NoPackageDocument`), the remote adapter implements `formats.NameServer`, and
   `Register` refuses the classes `remote` and `virtual` without it. A `NameAnswer` that is not served names in `Rests` the stored documents
   it goes by, and none for `NameQuery.Offline`: the check has those past their period renewed before the answer counts
   ([Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)). Where the
   indexes stand beside the packages it also implements `formats.NameIndexer` and answers with `formats.AnswerOfSets`. Where the names lie in
   lists a stored document names, it implements `formats.NameRenewer`, whose `RenewNames` queues the format's parse job with the
   documents to renew, and names in `Former` the lists that wait for their parse with the time of their last one. **Held:** kit check 42, by
   its `NameAnswers` fixture. **Not held:** a `Former` that is always empty; a first publish then waits for the parse.
   A question with `NameQuery.StoredOnly` queues nothing, whatever it finds unread ([ADR-954](../decisions.md#adr-954--a-question-for-a-name-can-ask-for-the-rows-there-are-alone)). **Held:** kit check 42, by the
   fixture's `Unread`, which counts what the format queues; a format with a `NameIndexer` queues nothing at all and has none.
   Where the files of a published version never change under its number, the virtual class lists a name's versions from all its members and
   takes what it says of the name as a whole (a tag, a mark, a search hit) from no copy (`VersionRow.Upstream`) while a remote member says
   it, declare `Facts.VersionsFixed`: a copy out of a remote is then not checked against that remote
   ([Q-REPO-233980](../spec/repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
   Leave it false where one of the three is not shown. Every write of a version's mark then asks `formats.AuthorizeMark` in its transaction,
   before it stores the mark: a copy's takes `manage`. **Held:** `TestR_REPO_048_TheFormatsInWhichACopyHidesNothing` lists the formats that
   declare it; kit check 9 runs each `ChangeCase` with `Mark`, the `Yank` and the `Deprecation` of the fixture on an own version and on a
   copy. **Not held:** a route that changes a mark and whose case does not say `Mark`.
   Where a virtual repository's settings say what it serves of its remote members (Debian's suites, components and architectures, RPM's
   paths), name them in `Facts.NameScope`: lists of strings for the class `virtual`, each with a `default` in the settings schema, which
   `Register` checks. A change that adds an entry then asks about the local names
   ([Q-REPO-205360](../spec/repositories-and-proxy.md#q-repo-205360--a-virtual-repository-that-serves-more-of-its-remote-members-asks-first)). Give the format the unit case that the scope of an empty member is what its name server reads
   (`TestR_REPO_048_TheNameScopeIsWhatTheNameServerReads` of Debian and RPM). **Not held:** a list the format's name server reads and does not name:
   widening it asks nothing, and an answer in one value of it counts for another.
   Where its upstream's documents say which versions it offers, the remote adapter implements `formats.VersionLister` in its
   `upstream_versions.go` (R-REPO-079): `ListedVersions` reads what its `PrepareFill` returned as `Prepared.Data` (return the parsed list
   there, not only the rows `OnFill` writes) and says `Partial` for a document of some versions, `Every` for one of every package and a
   `Covers` where its list speaks for only some versions; `DeletedVersions` names what a document's 404 took with it, and
   `formats.StoredDeletion` what the 404 of a document the cache held took, where a 404 of one it never held says nothing (Cargo's
   spellings, Q-REPO-661); a version of revisions the upstream drops one by one marks them in its rows, from its `OnFill` and
   `formats.RevisionDeletion` (Conan's, Q-REPO-727). A fill hook that read the package's document for its file, and holds it, sets
   `formats.NewVersion.Unlisted` where the document speaks for every version and leaves this one out (Q-REPO-131280). Kit check 24 then
   holds the same `Delivery` fixture to it. A format whose upstream cannot say it implements nothing and says why on its spec page.
   Where a remote's screens show a state its fills write from an upstream's page (a yank, a deprecation), the remote adapter
   implements `formats.ViewRefresher` in its `view_refresh.go`: `ViewPages` names those pages of a package and, with a version, those of
   the version (a tag's manifest, a version's own document), and `RefreshPage` is
   `formats.RefreshDocument` unless the page is read in more than one request (NuGet's registration), which then reads every further
   document through `PageRefresh.StoredUpstream`, never through `Up`, so a screen fills nothing the remote does not store; add the format's row to
   `TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever` and its row to the table of Q-REPO-627; a format whose screens
   show no such state implements none and says why on its spec page.
   A format with the class `remote` also declares its upstream catalogue (`Descriptor.Catalogue`) and its version canon
   (`Descriptor.VersionCanon`), implements `formats.Catalogue` on its remote adapter in its `catalogue.go` (`Register` refuses a remote
   adapter without it), gives kit check 22 its `Catalogue` fixture of answers its real upstream gave (one case per upstream whose
   capabilities differ, in `testdata/catalogue/`; where it has levels and its upstream tells a level it does not have from an empty one,
   the case's `UnknownLevel` with the recorded answers, [Q-CUR-165](../spec/remote-curation.md#q-cur-165--a-level-the-upstream-does-not-have-says-so-with-the-formats-naming-rule-and-one-suggestion-built-from-it)),
   names the hint under the search field for each of its upstreams as a code (a `discover.SearchHint` constant and its place in
   `discover.SearchHints`, the API's enum `UpstreamCatalogue.searchHint` and the sentence in English and German in `searchHintText` of
   [upstream-words.ts](../../web/src/app/features/repositories/upstream/upstream-words.ts),
   [Q-CUR-166](../spec/remote-curation.md#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)), names
   the guide under the lookup per upstream (`CatalogueCaps.Guide`, a `discover.NameGuide` constant in `discover.NameGuides`, the API's
   enum `UpstreamCatalogue.guide` and the steps and shapes in `nameGuideText` of
   [name-guide.ts](../../web/src/app/features/repositories/upstream/name-guide.ts)), and for a well-known upstream without a search the
   site's search (`CatalogueCaps.Sites`, an address checked with `curl` without a session); its `discover.LookupReader` in
   `catalogue_read.go` reads its clients' install commands, its sites' package pages and the forms the site shows, and answers
   `formats.NameShapeError` for a name of no shape, which kit check 22 asks of the case's `Malformed`
   ([remote-curation.md](remote-curation.md#a-first-lookup-finds-what-the-upstream-offers-r-cur-007-r-cur-029))
   ([R-CUR-029](../spec/remote-curation.md#r-cur-029--where-the-upstream-answers-no-search-the-tab-upstream-links-the-providers-own-search-and-says-how-to-enter-a-name)), and adds its rows to `TestR_CUR_007_EveryRemoteFormatDeclaresItsCatalogue` and
   `TestR_CUR_006_EveryRemoteFormatHasItsVersionCanon` in [catalogue_test.go](../../internal/formats/all/catalogue_test.go)
   ([remote-curation.md](../spec/remote-curation.md) R-CUR-023). Where its clients' documented root is often mistyped, its remote adapter
   implements the optional `formats.ProbeHinter` in `probe_hint.go` with a unit test beside it; its code fails the upstream test's stage
   Format, goes into the list of reasons of `ConnectionTestStage.reason` in the API (`TestEveryFormatsProbeHintCodeIsInTheAPIEnum`) and,
   in English and German, into `REASONS` of [connection-test-words.ts](../../web/src/app/shared/ui/connection-test-words.ts) (ADR-329). Where its upstreams have no file at one place, it implements `formats.ProbeCandidates`: the files the test asks in order, from the form's settings. Where the probe's answer alone does not show that a remote works, it implements `formats.ProbeStager` for stages of its own after Format (architecture.md Q-ARCH-1462): their names into `STAGES`, their codes into the API's reasons and `REASONS`, their facts into `FACTS`. Its `Package` fills `PackageInfo.About` with the newest version's
   facts its answers hold (licence, links, dependencies, deprecation) and `Keywords`, and where its upstream serves a README it
   implements `discover.Documented.Readme` (one request at most, an address the lent upstream refuses answered with
   `formats.UnreachedHost`; a README the lookup read anyway handed over on `PackageInfo.Readme`), and its kit case names `License` and
   `Readme` or `NoReadme` ([R-CUR-028](../spec/remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored), ADR-291).
   A format with the class `remote` whose `OnFill` writes rows it parsed from a document (npm's package records, Helm's index entries,
   Debian's index rows, Ansible's flags, digests, documentation and role facts) states `Descriptor.DocumentRows` and implements `formats.DocumentRowsDropper` on its remote adapter: the task
   `remote-cache-cleanup` calls it in the transaction that removes the documents, and the format drops the rows they produced that no
   stored document or file needs ([storage.md](../spec/storage.md) Q-STOR-787, Q-STOR-788). **Held:** kit check 34, either half alone.
   **Not held:** a format that writes such rows and states nothing.
   A format with the class `remote` declares what one download from an upstream is for its clients (`Descriptor.DownloadUnit`:
   `DownloadUnitFile`, `DownloadUnitVersion`, or `DownloadUnitImage` where a version's files name no version, as an image's blobs do;
   `Register` refuses a remote format without it), writes its row into the table "The unit per format" of
   [operations-and-observability.md](../spec/operations-and-observability.md) R-OPS-049 (the owner's rule of 2026-11-26: a download is
   the unit a person asked for, never one of its files) and into `TestR_OPS_053_EveryRemoteFormatDeclaresWhatOneDownloadIs` in
   [all_test.go](../../internal/formats/all/all_test.go) ([upstream-downloads.md](upstream-downloads.md)). A format whose files name no
   version also needs the version of a client's unit resolved, as the OCI data port's `DownloadVersions` does.
   It also declares `Descriptor.MaxDocumentBytes`, the largest document it reads (`Register` refuses a remote format without it): the engine
   stops a larger one while its bytes arrive, so `PrepareFill` needs no size check of its own (R-ARCH-028, R-REPO-040).
   At its fill it handles every member of an upstream's document that can name another host, at any depth: an address left as it came
   sends a client past the record, the scans and the gates.

   | The client gets | What to do | Example |
   |---|---|---|
   | the document as Quader renders it | put the repository's own address in the member's place; fetch the file from a further host only where `remote.extraHosts` allows it | npm's `dist.tarball` ([R-NPM-025](../spec/formats/npm.md#r-npm-025--tarball-urls-and-tarball-fetching)), Conda's `base_url` of a shard index (R-CONDA-012) |
   | the upstream's bytes unchanged | refuse the document before it is stored | Conda's classic index ([Q-CONDA-79](../spec/formats/conda.md#q-conda-79--a-remote-reads-a-changed-classic-index-to-its-end-before-it-stores-it), Q-CONDA-80), RPM's metadata ([Q-RPM-212](../spec/formats/rpm.md#q-rpm-212--a-repository-whose-metadata-send-its-clients-to-another-server-is-refused)), Alpine's `pkgname-spec` (Q-APK-84), an image's foreign layer (R-OCI-056) |

   Name the members and their treatment on the format's spec page, and give each a case in a unit test. **Not held.**
   What `Prepared.Data` holds beyond a few names is charged with `workmem.Hold`: the fetch ends the charge. Kit check 24 asks for it, or for
   the reason in `Fixture.SmallData`.
   A format's own bound on what an upstream sends (bytes of a document, descriptors, entries, lines) is marked with `errs.WithBound`
   (what was counted, the bound, the count: exact where known, else where the reader stopped), and a wrapper of its fill keeps the cause
   (`%w` or `errs.WithCause`): the download queue then says that Quader refused it and does not retry
   ([R-CUR-034](../spec/remote-curation.md#r-cur-034--a-failure-says-whose-it-is-and-whether-another-attempt-can-change-it), Q-CUR-317).
   A reader's refusal of what an upstream sent needs only its cause kept in the same way. A rule of the format's own that has no reader's
   error as its cause (an address in an index, a type Quader does not serve) is marked with `errs.WithOwnRule()`
   ([Q-CUR-46470](../spec/remote-curation.md#q-cur-46470--what-a-reader-of-quaders-refuses-is-quaders-refusal-whatever-its-wrapper-says));
   a wrapper that says "another package" does it only where the package is another one, and then leaves the cause out. A format that reads
   the body while it arrives hands the body's own failure on as it came, without a type (`arriving` of
   [module_transcode.go](../../internal/formats/terraform/module_transcode.go)): it is the transfer's, not the file's.
   Other bytes of a file it fetched are refused with an integrity code of `proxy.Describe`, never as the upstream's failure.
   **Held:** kit check 28 for the integrity code. **Not held:** the mark of a bound and of a rule, which only the format's unit test of each site asks.
   Give every route at least one example; a name that two routes could both match needs a `Route.Match` that tells them apart.
   A `Download` route whose clients all check a digest declares it in `Route.ClientDigest`, with its evidence, and gets its row in
   `TestR_STOR_071_EveryFormatDeclaresWhetherItsClientsCheck` ([What a signed link needs of a format](#what-a-signed-link-needs-of-a-format));
   without evidence it declares nothing, and every format has its row either way.
   If it has settings: embed the schema, set `Facts.SettingsSchema`, add the member to `repository.Settings` and to `formatMembers`, the schema to `api/openapi.yaml`
   (`<Format>Settings`, referenced from `Repository`) and read the member with defaults ([Format settings](#format-settings));
   `validateFormatSettings` runs the schema, so `validate.go` needs no change (Q-REPO-122); run
   `go generate ./internal/formats/all` and write the German of each new `format-setting.*` unit into `messages.de.xlf`
   ([The texts in both languages](#the-texts-in-both-languages)).
   `Names.Normalize` is the widest rule the format accepts anywhere (a remote may serve a name a local repository would refuse): `!ok` means the string is no name of the
   format, and routing then refuses it instead of looking up the spelling as written ([virtual.md](virtual.md)); a rule only local repositories apply belongs in `Inspect`.
   It refuses a name of more than 1,024 bytes, the longest a claim holds (Q-REPO-746); `TestR_REPO_023_NoFormatsNameIsLongerThanAClaim`
   ([name_length_test.go](../../internal/formats/all/name_length_test.go)) asks every format and fails until one of its `nameShapes` is a name of the new one.
   A route of kind `Upload` must not accept a write to a path that `Classify` marks computed (`Register` refuses it, R-ARCH-012); a change of rows that no client uploaded, such as a dist-tag, is an `Admin` route.
   Each publish asks `Resolver.ShadowCheck` before the commit and `AutoClaim` in it where `formats.OwnVersions` counts none of the
   package's live versions, and says `OwnershipWrite.FirstVersion` where there is no live version at all: copies of fetched versions are
   not the repository's own (Q-REPO-8610). Check 27 holds both.
   A `RawDeployer` whose path (or file name) names the package and the version asks `Host.Authorize` on them before it spools the body, with
   the very target its publish asks later: the package as the archive writes it, the version in the format's canonical form, the path the
   file is stored at. The host then records the coordinate once. A path that names no package is read first, since the answer names the
   canonical path. One unit case holds it: a refusing `Allow`, and `Host.SpooledBytes()` is 0 (Q-HELM-80).
   A format whose versions declare a runtime (a range of a language runtime, a target framework, a required tool version) writes it where
   the version's facts are written: an extractor `Runtimes` and its `RuntimeSource` in `internal/formatdata/<id>` with one unit case,
   `runtimes.Put` beside `dependents.Put`, its entry in `runtimeSources()` of [wire_remote_describe.go](../../internal/app/wire_remote_describe.go), and its row in
   `runtimes.declarations` and in `TestR_VULN_038_EveryFormatDeclaresTheRuntimeItsVersionsNeed`
   ([runtimes_test.go](../../internal/formats/all/runtimes_test.go)), which fails for a format it does not list, with the products or
   with none and the reason. A runtime the end-of-life table does not know yet adds its row to `products()` of
   [runtimeeol](../../internal/vuln/runtimeeol/runtimeeol.go) and one case of `TestR_VULN_038_TheVerdictOnARuntime`
   ([vulnerability-scanning.md](../spec/vulnerability-scanning.md) R-VULN-056, [vulnerabilities.md](vulnerabilities.md#the-end-of-life-of-a-runtime-r-vuln-038-r-vuln-056)).
   A format with a package view says whether its versions have a major and minor order: it implements `formats.VersionLiner` in its
   `cleanup.go` with a table test and names the `Lines` of its kit sample, or names `NoVersionLine` in its View fixture (kit check 11
   fails otherwise). Where some of its versions must outlive every cleanup rule (a tag clients resolve, the newest an index lists), it
   implements `formats.CleanupProtector` (one statement for all the packages it is asked about) with a unit test that runs
   `formattest.CheckCleanupProtector` on two packages or more, and adds its row to the table of [The package view](#the-package-view) and to
   the format's spec page ([storage.md](../spec/storage.md) R-STOR-038, ADR-331).
   A format with a package view says whether its versions name dependencies on its own packages: it implements
   `formats.DependencyRanges` in its `dependencies.go` with a table test (`RangeHolds` as its client reads a range when it resolves,
   checked against that client, and `RangeUnknown` for what its grammar does not read) and names four to eight `Ranges` of its kit
   sample, or names `NoDependencies` in its View fixture (kit check 11 fails otherwise). With dependencies it also adds its extractor and
   `DependencySource` in `internal/formatdata/<id>`, the `Source` in `dependencySources` of
   [wire_remote_describe.go](../../internal/app/wire_remote_describe.go) (`TestR_API_086_EveryFormatWithDependenciesHasItsRangeAndItsSource`
   fails otherwise), and its value `true` in `LINKED_DEPENDENCIES` of
   [package-version-view.ts](../../web/src/app/views/packages/package-version-view.ts), the formats whose Dependencies block links and
   whose version page shows **Used by** ([packages.md](packages.md#who-depends-on-a-package), api-and-ui.md R-API-086, ADR-333).
   A format that implements `formats.Yanker` or `formats.Deprecator` puts the act's journal entry on its audit event and registers its part of
   the replay in `journal_marks.go` of `internal/formatdata/<id>` ([marks](../../internal/formatdata/marks/marks.go), ha-and-helm.md
   Q-HA-63450); it adds its entries to `TestR_HA_054_AnEntryOfNoMarkIsSkipped` and one row to
   `TestR_HA_054_AMarkSetAfterTheBackupIsRepeated`. `TestR_HA_054_EveryFormatThatMarksAVersionRepeatsItAfterARestore` fails otherwise.
   A format with a package view says what its packages run on the machine that installs them or builds with them: `Describe` sets
   `ViewData.Runs` with the details, from what Quader holds of the version (nil while it is not known, an empty list for nothing), and the
   View fixture names two to six `Runs`, or `RunsNothing` with the reason (kit check 11 fails otherwise). A kind the format is the first to
   have is a constant of [runs.go](../../internal/formats/runs.go), a word of `PackageRunKind` in [openapi.yaml](../../api/openapi.yaml), an
   entry of `RUNS` in [version-metadata.ts](../../web/src/app/views/packages/version-metadata.ts) with its sentence in both languages, and
   the format's row in the table of api-and-ui.md R-UI-221 (ADR-948).
   A format whose client reads a document at the root of its registry's host lists that path in `Facts.BoundPaths` with a GET route of
   that template ([A path at the root of a bound host](#a-path-at-the-root-of-a-bound-host)); one whose client calls `/v2/` there
   declares `Facts.BoundRegistry` with its routes below `/v2/` ([A format's own `/v2/`](#a-formats-own-v2-on-its-bound-host)), and
   gives a route of them that takes a mount its parser of `from` in `MountSources` of
   [wire_registry.go](../../internal/app/wire_registry.go): without one a registry token's `pull` on the source is not asked.
   Add the package's line to the tree of R-ARCH-003 ([architecture.md](../spec/architecture.md)).
   **Held:** the refusals of `Register` and the tests named above, each ranging over the registry (`TestR_CUR_006_EveryRemoteFormatHasItsVersionCanon`
   wants the cases of every format with a canon); the schema `<Format>Settings` by
   `TestR_ARCH_008_EveryFormatsSettingsSchemaHasItsOpenAPIMember`, the runtimes' source in `runtimeSources()` by
   `TestR_VULN_038_EveryFormatThatDeclaresRuntimesHasItsSource`, a `ProbeHinter` code in the API's enum by
   `TestEveryFormatsProbeHintCodeIsInTheAPIEnum` (from the enum on, the TypeScript build fails without its sentence); `LINKED_DEPENDENCIES`
   by the web's build (step 9); kit checks 11, 18, 22 and 24; the unit tests of its probes by `TestR_REPO_065_EveryRemoteFormatTestsItsProbes`
   (a test of each name above, for the class `remote` and with `virtual`) and of a `CleanupProtector` by
   `TestR_STOR_038_EveryCleanupProtectorHasItsUnitTest` (a test that calls `formattest.CheckCleanupProtector`), both in
   [checklist_test.go](../../internal/formats/all/checklist_test.go), which hold that the test exists, not what it asserts.
   **Not held:** the tables of the documents (R-ARCH-003's tree, R-SIG-063's table, R-OPS-049's "The unit per format",
   [The package view](#the-package-view), the cleanup text of the spec page).
3. If it has side tables: add the migration ([database.md](database.md)), the port interface in the format package, the implementation in
   `internal/formatdata/<id>` (domain layer, sqlc statements in `queries/`), and its constructor in `formatPorts` in
   [wire_formats.go](../../internal/app/wire_formats.go). With side tables or without, a format with the class `remote` registers a purger in `internal/backup/fixup`
   (`fixup.RegisterPurger`, its `PurgeRemoteCaches` in `internal/formatdata/<id>`): a restore from a backup without the remote caches
   empties them through it ([backup.md](backup.md), R-BAK-008).
   A write of the format that reads a setting of the repository from the database, in its body or in a pre-commit step: say how it is
   ordered with a save ([settings_readers_test.go](../../internal/meta/postgres/settings_readers_test.go),
   [Reading a setting in a write](database.md#reading-a-setting-in-a-write)); a read from the request's repository needs nothing.
   **Held:** `TestR_REPO_011_EveryReaderOfTheSettingsSaysHowItIsOrderedWithASave` refuses a statement that reads a setting and is not in its
   list, not a caller that uses a listed one in a write; sqlc compiles the statements against the migrations (`generate-check`); `quader migrate` and `TestTableRegistry` refuse a
   table without a backup class; a declared `DataPort` without its constructor fails the start and
   `TestR_ARCH_009_AMissingDataPortBindingIsAStartupError`; `TestR_BAK_008_TheFormatsRegisterTheirPurgers` fails for a remote format
   without a purger.
4. Register it in [internal/formats/all/all.go](../../internal/formats/all/all.go).
   **Held:** `TestR_ARCH_010_EveryFormatPackageIsRegistered` ([checklist_test.go](../../internal/formats/all/checklist_test.go)) reads the
   directories under `internal/formats`: a package with a type that embeds `formats.Base` is a format, and `all.go` registers it under the
   package's name.
5. Add the format's enum entries to `api/openapi.yaml` (`FormatName` and the schemas of its classes, the block `# >>> WP2.1 formats`);
   `TestR_ARCH_010_PerClassFormatEnums` fails until they match, then `make generate`.
   **Held:** `TestR_ARCH_010_PerClassFormatEnums`, then `generate-check`.
6. Write the conformance test with the kit (`formattest.Run`), the fixture of the format and its fuzz targets ([Conformance kit](#conformance-kit)), and the integration tests against the real stack.
   A format with clients writes its setup templates and its guide ([The guide of a format](#the-guide-of-a-format)) in the same change: check 8 fails without them.
   A template with a `File` says whether it is the whole file or a part of it (`FileIs`).
   An install template places `<package>` and `<version>` without quotes, as a word of its command: the API quotes them. A shell template that
   must write them inside quotes of its own (`Rscript -e '…("<package>")'`) sets `InString`, and one of a build file, a script or a directive
   (`text`, `python`, `yaml`, `ini`) is a string without it: the API writes plain values there and refuses any other
   ([Client setup](packages.md#client-setup)). `TestR_API_030_AHostileValueIsOneArgumentOfEveryInstallCommand` runs every shell
   template and fails for one with quotes of its own that does not say so.
   Each section's heading gets its entry in [guide-titles.ts](../../web/src/app/features/guides/guide-titles.ts) and its German unit (`make web-i18n`, then the
   target by hand): `TestR_UI_049_EveryGuideHeadingHasAUnitInBothLanguages` fails without them.
   Every format, a system-only one too, names its client IDs in `TestR_API_053_EveryFormatNamesItsClients`
   ([clients_test.go](../../internal/formats/all/clients_test.go)), which fails for a registered format it does not list; the subtest
   "the formats list names the clients" of `TestR_API_053_TheGuideThroughTheStack` ([guide_test.go](../../test/integration/packages/guide_test.go))
   reads them from the registry, so run the integration area `packages` once.
   Its integration areas are `test/integration/<id>local`, `<id>remote` and `<id>virtual`: each lands in a shard by its weight, the median
   until the next `weights.sh` measures it, without a list being edited ([build-and-test.md](build-and-test.md#integration-shards)).
   **Held:** kit check 8, `TestR_UI_049_EveryGuideHeadingHasAUnitInBothLanguages`, `TestR_API_053_EveryFormatNamesItsClients`,
   `TestAFormatsIntegrationAreasCarryTheSuffixes` (an area named after the format without the suffix),
   `TestR_ARCH_010_EveryFormatRunsTheKitAndItsFuzzTarget` (no test of the package calls `formattest.Run` or `formattest.FuzzMatch`).
   **Not held:** the integration areas themselves: a behaviour is tested once, at the cheapest tier that shows it, so an area holds only what
   the format's protocol does differently and may be absent (generic and ClamAV have none).
7. Its e2e leg ([e2e.md](e2e.md#what-a-new-format-adds-to-the-tests) says when it runs and what it costs):

   | Where | What | Held |
   |---|---|---|
   | [deploy/dev/e2e.sh](../../deploy/dev/e2e.sh) | its set: the run pattern, its clients' variable (`<F>_CLIENTS=1`) and its stub's switch; its stub's block is the switch, `stub_up <f>stub "<title>"` and the hosts it exports; client pods of one image per release are `named_clients_up <client> <Title> <name...>` | **Held:** `TestEveryFormatHasItsSetInE2ESh` (an unknown set would run as a pattern of its own name, without client pods or a stub) |
   | [.github/scripts/client-images.sets](../../.github/scripts/client-images.sets) | the rows of its clients images' set: `dir` (`test/e2e/<set>clients`, whose `build.sh` without arguments builds the images under the names `e2e.sh` loads), `images`, `pins`, and `scripts` where its Dockerfiles fetch; none for a set whose client runs on the runner (Helm's `helm`, Go's go command). Nothing in `client-images.sh`: the rows rebuild this set and no other | **Held:** `TestTheRowsOfAClientImageSetNameWhatItsBuildReads` (the pins are the ones `build.sh` reads); the workflow tests read the sets from this file and fail where a set of `e2e.sh` loads `<F>_CLIENTS=1` without one ([caches_test.go](../../internal/tools/ciworkflows/caches_test.go)) |
   | [.github/scripts/e2e-legs.sh](../../.github/scripts/e2e-legs.sh) | `<f>` in `FORMATS` | **Held:** the number of legs comes from `e2eFormats` ([e2elegs_test.go](../../internal/tools/ciworkflows/e2elegs_test.go)) |
   | `e2e-legs.sh` | its list in `format_paths`: its package, its data port, its name as a word in shared packages (Go's: its package clause `gomod`), its test upstream and client manifests, `test/e2e/<f>_`, its client images' directory, and whatever else is its alone, each with the reason in the comment above the lists (a package another format imports is never its alone, but shared code: `internal/openpgp`, held by `TestE2ELegsCountAPackageSeveralFormatsImportAsSharedCode`); a format ID that is a common word (`go`) gets explicit paths, and a test upstream named otherwise (Hugging Face's `test/hfstub/`) is named explicitly | **Held** by `TestE2ELegsAFormatsPathsMatchOnlyItsOwnFiles`: the files of its package and its data port, its test upstream (`test/<f>stub/`) and its manifest (`deploy/dev/<f>stub.yaml`), `test/e2e/<f>_` and `web/e2e/formats/<f>/` start its leg alone, a directory of `client-images.sets` exactly one format's. **Not held:** a file of a shared package named after it and a path that is its alone otherwise (NuGet's `tools/nugetvectors`, Hugging Face's `test/hfstub/`): which files those are is judgement (the word rule would take every `.go` file for an ID such as `go`); a forgotten one starts npm's leg as shared code, and the nightly runs its set |
   | `e2e-legs.sh` | its job `e2e-<f>` in `workflow_job_owner`, the prefix of its client pins in `pin_owner` | **Held:** `TestE2ELegsOwnEveryFormatsJobAndClientsPins` (without them an edit of its job would start no leg, a change of its pins npm) |
   | [e2elegs_test.go](../../internal/tools/ciworkflows/e2elegs_test.go) | `<f>` in `e2eFormats` (which then checks its job in both workflows and its paths) | **Held:** `TestEveryRegisteredFormatHasAnE2ELeg` (generic and clamav have none, each with the reason). It needs no case of its own in `TestE2ELegsOfAPush`: the paths' test classifies its files through the function the decision uses |
   | [release.yml](../../.github/workflows/release.yml) | its job `e2e-<f>` (name `e2e (<f>)`, [written out](releasing.md#the-names-of-the-jobs)), `needs: [image, client-images, e2e-scope]`, `if: ${{ !cancelled() && needs.image.result == 'success' && needs.e2e-scope.outputs.<f> == 'true' }}`, no matrix, and one call of the [leg template](releasing.md#a-formats-e2e-leg) (`uses: ./.github/workflows/e2e-leg.yml` with `set: <f>`, its `port`, `format: <f>`, `clients` and, with browser journeys, `journeys: true`; a set without a client pod leaves `clients` out and needs no `client-images`, as `e2e-helm` does); the output `<f>` of `e2e-scope`, and the job in the `needs` of `coverage-evidence`, not in those of `semantic-release` | **Held:** `TestEveryFormatsLegCallsTheLegTemplate` (the call and the job's name), `TestTheE2ELegsTakeTheirRunFromTheDecision`, and every rule of the workflow tests on the expanded call |
   | [performance.yml](../../.github/workflows/performance.yml) | its row in the nightly: a job `format-<f>` (name `e2e (<f>)`) that is the same call with `nightly-job: format-<f>` and `sets: ${{ inputs.sets }}` (the template puts select-leg in front and records the neighbours), appended to the lane that ends first, or outside the lanes on a GitHub-hosted runner where its clients image needs the disk; its minutes in `nightlyMinutes` of [lanes_test.go](../../internal/tools/ciworkflows/lanes_test.go); at the end of a lane, it replaces the lane's old last job in the `needs` of `latency` | **Held:** `TestEveryFormatsLegCallsTheLegTemplate` (the call and the job's name), a job that runs the set; the lane tests (three lanes, its minutes, no lane with a format's set longer than the longest without, `latency` and `vuln-perf` after every lane job) |
   | [.github/scripts/nightly-images.sets](../../.github/scripts/nightly-images.sets) | `format-<f>` and `<f>` in a row `quader` and in a row of its clients images' set, so that a dispatch of its leg makes these two and no others | **Held:** `TestTheTableOfTheNightlysImagesIsWhatItsJobsLoad` |
   | `web/e2e/formats/<f>/` (only if it has browser journeys) | its journeys, run by `runFormatJourney(t, "<f>", "<file>")` from a test its set's run pattern matches; its call in both workflows passes `journeys: true`, so the template sets up Node.js and starts `journeys-install.sh` before `make dev-up` and waits for it before `make e2e` ([e2e.md](e2e.md#a-formats-browser-journeys)) | **Held:** `TestAFormatsBrowserJourneysRunInItsOwnLeg` (a journey outside its format's directory, one no test of its set runs, or a leg without the install fails) |
   | [selection.ts](../../web/e2e/renders/selection.ts) and `e2e-legs.sh` | its ID in `FORMATS` and in `SCREEN_FORMATS`, and its `BUDGET` of screens a push renders (at most 12 pairs of screen and kind of user: creation form, setup, settings, package, version); without a leg, its package in `screen_format_paths` ([web-ui.md](web-ui.md#which-screens-a-push-renders)) | **Held:** `TestTheRenderSetKnowsEveryRegisteredFormat`, and the load of the render set, which fails for a format with screens and no budget or a budget over 12 |

8. The Bastion side ([What a Bastion needs of a format](#what-a-bastion-needs-of-a-format)) is facts in `catalog.Facts.Bastion` and,
   only for a client with an error shape of its own, its constant in `catalog.ErrorShapes` and in `internal/bastion/iface` (with
   `ErrorShape.Valid`, raising `InterfaceVersion`), its reader in `errs.ReadShape` and its case in
   [engine/shape.go](../../internal/bastion/engine/shape.go). Nothing in `internal/bastion/**` or `cmd/quader-bastion` imports a format's
   package: `CheckBastionBinary` of the archtest names the chain if anything does, whatever the format
   ([bastion.md](bastion.md#what-to-have-in-your-head-first)); the Bastion's built-in format table is data, written by
   `go generate ./internal/bastion/settings` (part of `make generate`).
   **Held:** `CheckBastionBinary`, `TestR_BAS_050_EveryFormatsReadRoutesReachTheReadFlow`,
   `TestR_BAS_095_TheBuiltInFormatTableIsTheHandshakesOfThisRelease`; the shape by `Register` (a shape outside
   `catalog.ErrorShapes`), kit check 19 (`WriteError` read by `errs.ReadShape`) and `TestR_BAS_095_TheBastionRendersEveryFormatsErrorShape`
   (every declared shape is a constant of the interface, and `writeShaped` renders it as `errs.ReadShape` reads it).
9. The lists of the screens. In [web/src](../../web/src) every table and switch over a format's key is typed by the API's enum of
   step 5 (`FormatName`, or `RemoteFormatName` for an upstream's words) through [per-format.ts](../../web/src/app/shared/per-format.ts),
   so the web's build fails until each names the format: `FORMAT_CLIENTS` of `features/setup/clients.ts`, `shared/format-icon.ts`,
   `formatAccent` of `shared/format-accent.ts`, `EXAMPLES` of `features/repositories/repository-names.ts`, `capsOf` of
   `features/cleanup/cleanup-model.ts`, `notCoveredText`, `sectionExample` and `mirrorExample` of `features/repositories/upstream/upstream-words.ts`, the
   README table and the dependencies' headings of `features/repositories/upstream/upstream-docs.ts`, `notScannedText` of
   `views/repositories/content-shape.ts`, `CLIENTS` of `views/packages/used-by.ts`, the linked dependencies, the dependencies and the
   facts of `views/packages/package-version-view.ts`, `views/repositories/leads-with-documentation.ts`, `CASE_FOLDED` of
   `views/packages/version-metadata.ts`. The Bastion needs no line: its pages read the formats from the catalogue (bastion.md Q-BAS-590). A format with nothing of its
   own writes so: `[]`, `false`, `null`, or a `case` that falls to the general answer. A format with `catalog.Facts.RefusedKeys` gives
   `refusedKeyText` of `features/repositories/repository-model.ts` its case, the unit `repo.key.refused.<id>` in English and German.
   **Held:** these lists by `ng build` of `make web-embed` (job `web (Angular)`; `ng test` does not check types); the snippet IDs of every
   registered format, which `TestR_API_030_RenderedSnippetIdsMatchTheUIFixture` renders into the UI's fixture (`-update-snippet-ids`);
   the cases of `TestR_AUTHZ_005_EveryFormatTellsAPatternInsideAPackage` and `TestR_AUTHZ_005_EveryFormatSaysWhetherItsPackagesHaveAPath`
   and the rows of `TestR_UI_052_TheFormatListSaysWhichFormatsAreScanned`, which fail for a registered format they do not list;
   `TestR_UI_086_EveryFormatThatRefusesKeysSaysWhyInTheReadersLanguage` for the case of `refusedKeyText`.
10. The documentation, in the same change:

    | Page | What |
    |---|---|
    | `docs/developer/<id>.md` | the format's developer page, with its row in the [pages table](README.md#pages) |
    | `docs/security/<id>*.md` | the security page of a mechanism of its own the format brings, with its row in [docs/security/README.md](../security/README.md); without one, the section *Security notes* of its spec page |
    | `docs/manual/formats/<page>.md` | the manual's page, with its entry in the section `formats` of [nav.yaml](../manual/nav.yaml) |
    | [format-capabilities.md](format-capabilities.md) and the manual's [What works with which format](../manual/reference/formats.md) | nothing by hand: `go generate ./internal/manual` writes the format's rows from its descriptor and `CapabilitiesOf`; a new capability gets its column there (`TestR_ARCH_008_EveryCapabilityIsShownOrLeftOutByName`) |
    | `HELP_TOPICS` of [help-topics.ts](../../web/src/app/core/help-topics.ts) | the line `['/guides/<id>', 'formats/<page>']`, which `TestR_UI_050_EveryFormatsGuideOpensItsPage` asks |
    | every page that tables formats per mechanism with something of each format's own | the format's row where its descriptor or `CapabilitiesOf` puts it, for a table that gives a reason or a detail per format; a list that only names the formats with a capability links the generated page instead: this page's tables, [repositories.md](repositories.md) (the format registry), [signatures.md](signatures.md), [vulnerabilities.md](vulnerabilities.md), [naming-conventions.md](naming-conventions.md), the security pages of [permissions](../security/permissions.md), [visibility](../security/visibility.md) and [remote repositories](../security/remote-repositories.md) among them. `git grep -l -w -e <Neighbour> -- docs/developer docs/security docs/manual`, with a format that shares the mechanism, lists the candidates; a statement that holds for every format says "every format" and needs no row |

    Name the requirement IDs in the tests, run `make coverage` and `go run ./internal/tools/coverage -links`.
    **Held:** `coverage -check` fails on stale output, `-links` on a broken link; the tests of [internal/manual](../../internal/manual/)
    on the manual's tree. **Not held:** the developer and security pages and the tables of every page; a requirement no test names,
    which the coverage report lists as a gap, not as a failure: the specification is written before its test.

## What this page does not cover

- The kit does not run the dispatcher, the authorization decision or the real item store: it runs the format against an in-memory `Host`. That the production host
  behaves like the in-memory one is tested by the integration tests of `test/integration/files`, not by the kit.
- The remote engine, package ownership, the namespace auto claim and the virtual engine are built and bound by the composition root ([wire_formats.go](../../internal/app/wire_formats.go)). The virtual engine exists ([virtual.md](virtual.md)) and the Host takes it as `Options.Resolver`
  through `formathost.NewResolver`; `MemberDocument.Restricted` and `ShadowOutcome.Refusal`/`Shadowed` are the two fields it added to the contract.
- What the contract lacked for NuGet (a hook on a remote fill, discovery documents, a pass-through for volatile requests, validation of remote settings, an `Inspect` on the raw routes) was the work package of
  roadmap M3, "Contract additions before the freeze" ([roadmap.md](../coverage/roadmap.md)), whose every row is built or decided. A format never approximates such a seam over `rq.Repo.Members()` and the stores: that skips the per-member read check (R-AUTHZ-009 rule 2) and the pin and claim rules.
- The dormant methods that could not be implemented as frozen (`IndexBuilder.Rebuild`, `RemoveVersion`, `VersionGroup`, `Enqueue`, the `RepositoryIndex` descriptor field) are not in the frozen contract, and `OnItemsRestored` is an optional interface (Q-ARCH-256); they join it by the rule below.
