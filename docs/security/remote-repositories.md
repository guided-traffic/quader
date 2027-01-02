# Remote repositories

Status: built. The generic engine of the remote repositories ([internal/proxy](../../internal/proxy)) serves every format that has
a remote adapter, every format but ClamAV; [internal/formathost](../../internal/formathost) (`remote.go`) adapts a format to it and computes
the populate check per request.
The global offline mode (R-REPO-031) is the configuration key `proxy.global_offline` or the runtime switch of
`/api/v1/system/proxy-offline` ([internal/proxy/offline](../../internal/proxy/offline/offline.go)).

This page describes what the engine lets a caller, an upstream and a writer of Valkey make Quader do: when Quader asks an upstream, what it
stores of the answer, what it remembers as missing, how concurrent requests share one fetch, what a failing or offline upstream costs, and
what one repository or one caller can take of the fetch slots. The rules it relies on are on other pages: the address policy every
connection passes on [egress.md](egress.md) (which hosts receive the credential, the addresses taken from upstream documents, the upstream
test), the upstream credentials on [data-and-secret-flow.md](data-and-secret-flow.md#upstream-credentials-of-remote-repositories), the TLS
verification on [transport-encryption.md](transport-encryption.md), the patterns and claims that decide which paths reach the engine at all on
[repository-model.md](repository-model.md), the format specifics on [nuget-remote.md](nuget-remote.md) and [npm.md](npm.md), the background
passes of the mirror mode on [mirror.md](mirror.md), and the gate that evaluates a version before it is fetched on
[vulnerability-scanning.md](vulnerability-scanning.md#download-block). The requirements are R-REPO-024 to R-REPO-047 in
[spec/repositories-and-proxy.md](../spec/repositories-and-proxy.md#r-repo-025--remote-request-path) and
[R-AUTHZ-008](../spec/authorization.md#r-authz-008--remote-repositories-who-may-populate-the-cache).

## Who is trusted with what

| Party | What it can make the engine do | What bounds it |
|---|---|---|
| A caller with `read` on the remote | be served what the cache holds, an expired document included | nothing reaches the upstream for it unless it also passes the populate check |
| A caller who may populate (`read` plus the action of `cacheFillAction`) | make Quader ask the upstream for any path the patterns and claims admit, and store the answer | the fetch slots and the caller's part of them (below), the circuit, the negative cache, the size limits |
| A caller with `deploy` on a local member that stands beside the remote in a virtual repository | at the first publish of a name the local member neither holds nor claims: one request for the name's package document, or, for apk and Conda, requests for the indexes of the directories the format names, each of which the remote then stores if it is there | the probe stores nothing; an index is fetched as the system and not as the caller, and one that is stored is not asked for again. Per directory, on each replica: one the upstream lacks is not asked for again for `notFoundTtlSeconds` (with `0`: at every first publish of a new name); one that was not settled, asked for or cut off before it was asked, not for the time its answer named, 10 s at least; an index Quader itself refuses, by a rule or a bound, is fetched again after five minutes (Q-REPO-744); for apk the directories are the upload's and at most the 64 the remote names. Over all directories: the remote's fetch slots, its pace where one is set, and its circuit. These requests count on no caller's part of the slots and on no budget |
| The upstream | decide which bytes and documents Quader stores, which paths are missing, which hosts its documents name, how fast it answers | the digest check, the content-type block, the size limits, the format's checks, the host rules of the client, the stall bound |
| A writer under Quader's Valkey prefix | write negative entries and hold flight locks | a negative entry can only refuse, and a held lock only delays: by at most `proxy.fetch_wait_timeout_seconds`, or, with the marks of a background fetch that lets a client wait, an artifact while the lock stands, and with the mark of a client's fetch that moves unpaced, a part far into one ([H-49](../spec/architecture.md#h-49--write-access-to-valkey-denies-service)) |
| A holder of `repositories:write-config`, or the role `owner` of the repository's project (R-AUTHZ-026) | choose the upstream, its timeouts, its limits and its fetch budget | the address policy; an Owner cannot move a stored credential, the outbound path or the mirror mode ([delegated.go](../../internal/repository/delegated.go)); whatever budget it sets, its repository takes at most a quarter of a replica's fetch slots ([the fetch slots](#the-fetch-slots)) |

The engine knows no format and no permission: the dispatcher decides steps 1 to 3 of R-REPO-025 (the repository is enabled, the patterns and
claims admit the coordinate, the caller may read) before the engine is called, the format's gate (`BeforeArtifact`) decides the format's own
marks and names the digests the upstream announced for an artifact, and the engine asks the populate check through the interface
`proxy.Populate` that the format host implements over the decision point ([types.go](../../internal/proxy/types.go),
[formathost/remote.go](../../internal/formathost/remote.go) `Artifact`, `populate`).

## When Quader asks the upstream

Built ([remote-curation.md](remote-curation.md)): besides a client's miss, a probe's background download and a mirror's pass, Quader asks
the upstream for a person's download ahead of a client and for the upstream catalogue's calls; a remote's delivery rules decide a client's
miss before the steps below, and a catalogue call stores nothing. A person's package or version screen of a remote of any format with view
pages (`formats.ViewRefresher`, the column **Renewed when a screen reads** of
[format-capabilities.md](../developer/format-capabilities.md#mirror-versions-and-the-stored-copy)) renews the stored pages of the package (and of the
version) that are past their period, in the background
([Q-REPO-625](../spec/repositories-and-proxy.md#q-repo-625--a-screens-read-renews-a-remotes-stale-page-of-the-package-in-the-background),
the pages per format in [Q-REPO-627](../spec/repositories-and-proxy.md#q-repo-627--every-remote-format-names-the-pages-its-screens-show-the-upstreams-state-from)).

A request for an artifact passes these checks in this order before anything is sent ([artifact.go](../../internal/proxy/artifact.go)
`Artifact`; a metadata document the same in [metadata.go](../../internal/proxy/metadata.go) `metadata` and `beforeFetch`):

| Step | Check | Answer when it decides |
|---|---|---|
| 4 | a stored artifact, or a fresh document that no invalidation covers | served from the cache; a stored artifact is served through the format's serve check and the verdict of the scanning |
| gone | the package is marked gone upstream and the entry is not stored (a stored document of it is served as stored) | `404`; the mark heals when the package document has no valid negative entry and the upstream serves it again (`goneGate`) |
| 5 | the cache view `<key>~cache`, or `Cache-Control: only-if-cached` | the stored entry, else `404`, or `504 not_cached_only_if_cached` |
| 6 | `availability.mode: offline`, or the global offline mode | the stored entry (an expired document as stale), else `404 not_cached_offline` |
| 7 | the circuit is open | a stored document as stale within `cache.maxStaleSeconds`, else `503 upstream_assumed_offline`, or `503 upstream_pause` after a `429`, with `Retry-After` |
| 8 | a valid negative entry | `404`; its `Cache-Status: quader; hit; detail=negative` goes to the log only, as every `404`'s ([Q-ARCH-1254](../spec/architecture.md#q-arch-1254--no-404-carries-cache-status)) |
| 9 | the populate check ([R-AUTHZ-008](../spec/authorization.md#r-authz-008--remote-repositories-who-may-populate-the-cache)) | a stored document as stale, else `403 populate_not_permitted`, audited as `deny.populate`; no negative entry is written |
| scan | the version the path maps to is blocked (R-VULN-015, `Enforce.GateMiss`) | the refusal of the scanning; nothing is fetched. A provisional answer, and a block on a version only an RPM's file name says, let the fetch run and hold its body until the stored file is judged |
| refused | this replica refused the file less than 5 minutes ago ([refused.go](../../internal/proxy/refused.go), [Q-REPO-744](../spec/repositories-and-proxy.md#q-repo-744--a-replica-remembers-for-five-minutes-that-it-refused-a-file)) | the same refusal, `detail=refused`; a stored document as stale within `cache.maxStaleSeconds`; nothing is fetched |
| 10 | the collapsing protocol, then the fetch | below |

Around these steps:

- A request authenticated by the session cookie never populates, so a link or an image in a page cannot make a browser bring a package into
  the cache; a request on an endpoint with `cache_fill: false` never populates either, and the refusal is counted in
  `quader_endpoint_cache_fill_refused_total{endpoint}` ([endpoints-and-exposure.md](endpoints-and-exposure.md#upstream-contact-from-an-endpoint)).
- One exception to the cookie's refusal: a screen's read of a package or a version asks the populate check without it
  ([Q-REPO-626](../spec/repositories-and-proxy.md#q-repo-626--a-screens-refresh-asks-the-remotes-populate-check-without-the-session-cookies-refusal),
  `MayPopulateOnView` of [access.go](../../internal/api/edge/access.go)). What another site that makes a person's browser read a
  package's or a version's API address can cause is exactly this: for each page the format names (one to three per screen,
  Q-REPO-627) that the remote already stores past its period, one revalidation, conditional where the stored copy has an `ETag` or
  `Last-Modified`, at most once per page on each replica in every pause of 30 s (so at most one per replica that serves such reads),
  joined with a fetch of the page already running, and at most 32 at once on a replica. For NuGet the registration index brings the
  registration pages it does not inline that hold a version the remote holds, of those only the ones the remote stores. A refresh reads
  through the background upstream restricted to what the remote stores (`PageRefresh.StoredUpstream` of
  [view_refresh.go](../../internal/formats/view_refresh.go)), and a remote that does not store its format's discovery document renews
  nothing: never a page the remote does not store, also none the renewed page links to, an artifact, or a package it does not hold, and
  nothing for an offline remote: no new fill. The renewed page's fill queues what every fill of it queues, within those jobs' own bounds:
  npm's fetch of the upstream's signing keys (once per `signatures.remote.refresh_after`) and OCI's fetch of the signatures of a manifest
  a moved tag now names. `cacheFillAction`, `cache_fill: false` and the Bastion's refusal of an anonymous caller still decide.
- A document that lists many names, asked by a caller whose read depends on the name (a Conda subdir's index and its shards), has step 9
  decided on the repository level, directly and through a virtual repository whose plan decides the member so (Q-AUTHZ-456): such a caller
  fills it when it may fill the remote anywhere, and is served only the names it reads
  (`formats.Request.WithRepositoryFill`, `populate.on`,
  [Q-CONDA-68](../spec/formats/conda.md#q-conda-68--a-caller-whose-read-depends-on-the-name-fills-a-remotes-indexes-and-shards-when-it-may-fill-the-remote-anywhere));
  the fill is recorded at the document's path. A caller who reads no name is refused before the engine.
- A `HEAD` for an uncached artifact passes the same steps and then asks the upstream with `HEAD`, storing nothing (`head`).
- A format whose addressing follows a discovery document (NuGet's service index) resolves that document as an ordinary metadata entry of the
  repository under the caller's populate check before the fetch; a caller who may not populate gets the stored one or the refusal
  ([fetch.go](../../internal/proxy/fetch.go) `discover`).

A fetch that stores something writes the allowed populate event and the event `artifact.cached` in the transaction that commits the cache
entry, so no fill exists without its event; a request that joined another request's fetch writes none
([artifact.go](../../internal/proxy/artifact.go) `artifactEntry`).

## The request Quader sends

| Rule | Where | Effect |
|---|---|---|
| One client per repository and configuration version, built from the outbound factory with purpose `remote`: the egress address policy at connect time, the trust store, `connectTimeoutMs`, `readTimeoutMs` as the wait for response headers, `proxy.max_redirects`, the hop policy of the credentials | [upstream/clients.go](../../internal/proxy/upstream/clients.go) `build` | a changed configuration or secret is a new client; a client is built only for the stored configuration version, with the secrets read together with that version, and a request that holds an older one answers `503` to be sent again; a credential that cannot be resolved fails the request with `502 upstream_secret_unavailable` before it is sent (`guard`), remembered for 5 s so a flood costs one resolution per interval |
| The URL is the repository's URL with every segment percent-encoded again, in every format, through one builder; an empty, `.` or `..` segment or one with a NUL or a backslash is refused | [upstreamurl.go](../../internal/upstreamurl/upstreamurl.go) `Join` | no client path decodes to a dot segment upstream, and a `;` is sent as `%3B`, so a server that drops path parameters before it resolves dot segments cannot be led above the URL's path (`TestR_REPO_025_TheUpstreamURLBuilder`, `TestR_DEB_019_AClientPathCannotClimbAboveTheUpstreamBaseThroughAPathParameter`); a Galaxy's announced API prefixes go through it too |
| A URL recorded by a document (the URL map) is used only for a path of the package the document was fetched for | [metadata.go](../../internal/proxy/metadata.go) `recordMappings` | a document of package A cannot steer the fetch of package B |
| The first URL's host is the upstream's or an `extraHosts` entry, and an `https` upstream is never left for `http` | [upstream/client.go](../../internal/proxy/upstream/client.go) `Allowed` | `502 foreign_host_denied`, `502 insecure_redirect`; nothing is sent |
| Redirects: at most `proxy.max_redirects` hops, none from `https` to `http`, each hop through the address policy and the TLS verification | [outbound/factory.go](../../internal/outbound/factory.go) `CheckRedirect` | `502 too_many_redirects`, `502 insecure_redirect`; a redirect may lead to any host the address policy admits, of a VS Code extension remote only to the upstream's or an `extraHosts` host (`RedirectsHeldToHosts`, `502 foreign_host_denied`), and the credential follows it only with `forwardAuthOnRedirect` ([egress.md](egress.md#which-hosts-receive-credentials)) |
| The caller's `Authorization` is removed and the body is asked for without content coding | [fetch.go](../../internal/proxy/fetch.go) `request` | the client's hop policy alone adds the repository's credential; the caller's identity reaches the upstream log only |
| Every request carries the installation's loop mark in `Via`, after the marks of the client request that caused it; the edge refuses more than 8 marks, and a request that carries the own mark is refused where it would go upstream again: before a fetch joins a flight, and before the remote client sends anything | [roundtripper.go](../../internal/outbound/roundtripper.go), [chain.go](../../internal/httpserver/chain.go) `RefuseLoops`, [flight.go](../../internal/proxy/flight.go) `collapse`, [hopmark.go](../../internal/hopmark/hopmark.go) `Self.Refuse` | a remote whose `url` leads back to a remote of the installation, directly or through other installations, ends at its second hop with `502 upstream_loop` and costs one refused request, not a slot held until the read timeout; a remote whose `url` is a local repository of the installation is served (`TestR_REPO_025_TheLoopMark`); the mark is a hash of the incarnation and names nothing an upstream could look up ([H-2511](#h-2511--a-loop-through-a-hop-that-drops-via-ends-only-at-the-timeouts), [H-2512](#h-2512--a-caller-can-hand-a-fetch-the-mark-of-the-installation-it-goes-to)) |
| The `User-Agent` is `quader/<version>`, or the remote's own custom header; the installation's contact address stands in it only for a registry whose provider asks every client for one | [roundtripper.go](../../internal/outbound/roundtripper.go) `userAgent`, [upstream/clients.go](../../internal/proxy/upstream/clients.go) `contact` | an upstream learns Quader's version; the address reaches Packagist's own hosts and no other ([egress.md](egress.md#the-contact-address-for-registries-that-ask), `TestR_REPO_11280_TheContactGoesOnlyToTheRegistryThatAsks`) |
| One retry, 250 ms later, of a connection failure that happened before a request byte was written; no other retry inside a request | [fetch.go](../../internal/proxy/fetch.go) `send`, [classify.go](../../internal/proxy/classify.go) `retryable` | |

**How long a fetch can run.** The clients of remote repositories have no overall timeout ([outbound/factory.go](../../internal/outbound/factory.go)
`defaults`). A body is bounded by its silence, `readTimeoutMs` without a byte (1 to 600 s, 15 s by default), which an idle timer enforces while
a read waits for the upstream ([body.go](../../internal/proxy/body.go) `idleBody`, `TestIdleBody`), and by the size limit. An upstream that keeps
sending a little before each silence ends holds its fetch, its flight and its slot until the limit is reached, within the repository's
capped share ([the fetch slots](#the-fetch-slots)). A shadowing-check probe is bounded by
`connectTimeoutMs + readTimeoutMs + 5 s` ([probe.go](../../internal/proxy/probe.go)), and an exchange outside the cache (the advisory request of an
npm audit) by its caller's deadline or 5 minutes ([exchange.go](../../internal/proxy/exchange.go) `boundExchange`).

## What is stored, and what it must pass first

Nothing of an answer is stored or completed to a client before these checks ([fetch.go](../../internal/proxy/fetch.go) `admitBody`,
[artifact.go](../../internal/proxy/artifact.go) `artifact`, [integrity.go](../../internal/proxy/integrity.go)):

| Check | Answer, and what is left behind |
|---|---|
| `checksumPolicy: require` and no announced SHA-256 or stronger digest, before any byte is fetched | `502 upstream_digest_missing` |
| `checksumPolicy: require` and a Helm provenance file that does not name its archive's SHA-256, the stored archive's or else the announced one ([Q-HELM-46060](../spec/formats/helm.md#q-helm-46060--under-require-a-provenance-file-is-held-to-the-digest-the-index-announces-for-its-archive)) | `502 upstream_integrity_mismatch`, nothing stored, not remembered |
| The format's check of status and headers (`AcceptResponse`), which for some documents reads the body | its refusal; nothing stored; remembered (below) where the body was read |
| A media type of `proxy.blocked_content_types` (`text/html`, `application/xhtml+xml` by default; a malformed parameter does not hide the type) while `integrity.blockUnexpectedContentTypes` is on (the default), unless the format expects the type or the repository allows it | `502 upstream_content_type_blocked`; counts toward the circuit |
| An announced length above the effective limit (`limits.maxArtifactBytes`, else `proxy.max_artifact_bytes`, 10 GiB by default; for a document the smallest of `limits.maxMetadataBytes`, `proxy.max_metadata_bytes`, 256 MiB by default, and the format's bound, so a repository never raises what the operator set), or a body that crosses it | `502 upstream_item_too_large`; a body that crossed it is remembered (below), and a raised limit applies at once |
| The announced digests (SHA-256, SHA-512, SHA-1, and MD5 where an index names no other, as CRAN's: compared alike, never counted as strong for `require`, [Q-ARCH-1458](../spec/architecture.md#q-arch-1458--a-remotes-file-is-held-to-an-announced-md5-and-the-search-hint-cranindex-is-added)) against those computed while spooling, under `verify-if-available` (the default) and `require`; under `ignore` and `pass-through` only for a format whose descriptor sets `VerifyAnnouncedDigests` (**always verified** in [format-capabilities.md](../developer/format-capabilities.md#mirror-versions-and-the-stored-copy); such a format therefore refuses those two policies) and for a path named by its digest (Debian's by-hash files, `DigestAddressed`); a NuGet remote, or a Debian remote's other files, with `ignore` stores what came whatever its upstream announced | `502 upstream_integrity_mismatch`, the event `proxy.integrity_mismatch`, `quader_remote_integrity_failures_total`; nothing stored, remembered once the same bytes were refused twice (below) |
| A metadata document: the format's validation outside any transaction (`PrepareFill`); a Hex remote checks there the signature of the upstream's package and key lists, the freshness, the name and the repository ([formats/hex.md](../spec/formats/hex.md) R-HEX-016); an apk remote the signature of an index and that its `pkgname-spec` does not send apk to another server ([Q-APK-84](../spec/formats/alpine.md#q-apk-84--an-index-whose-pkgname-spec-leaves-its-directory-is-refused)); a Conda remote reads a classic index to its end and refuses one that names an address for its files ([formats/conda.md](../spec/formats/conda.md) R-CONDA-013), and serves its indexes without what they say of other channels ([Q-CONDA-83](../spec/formats/conda.md#q-conda-83--no-index-quader-serves-names-another-channel)); a Maven remote reads an `archetype-catalog.xml` to its end within 128 MiB and serves each entry as coordinates and description only, and a client resolves it from the repository it asked ([R-MVN-4900](../spec/formats/maven.md#r-mvn-4900--the-archetype-catalogue)) | the previous entry stays |
| The number of entries of a list, counted while it is read, before one is built: 100,000 files of a PyPI page, 20,000 versions of a Terraform module or provider; 500,000 JSON values of an Ansible role document ([Q-ARCH-1583](../spec/architecture.md#q-arch-1583--a-pypi-page-is-read-up-to-100000-files-a-terraform-list-up-to-20000-versions)) | `502` in Quader's name, not tried again |
| An artifact the format inspects and refuses (`InspectFill`): the identity of an Ansible collection, a NuGet package, an apk package (against its signed index), a pub archive and a `.gem` against its path (a `.gem`'s name, its version and the last part of its file name: its platform, that platform as the gem wrote it, or a content address that begins its SHA-256; [formats/rubygems.md](../spec/formats/rubygems.md) R-GEMS-004); a pub archive Quader could not read to its end within every rule and bound of a publish ([formats/pub.md](../spec/formats/pub.md) R-PUB-016, Q-PUB-62); an archive of Conda, Hex, Ansible or Conan with an entry a client would write through one of its links ([Q-ARCH-1597](../spec/architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links)); a Conan revision's manifest against the revision in its path and every other file of it against that manifest ([formats/conan.md](../spec/formats/conan.md) R-CONAN-018; an archive past the check's bounds is stored with a mark, H-4391); a `.vsix` against the extension, version and platform of its path and against Open VSX's signature where the version lists one, its bytes held to the `.sha256` before, and one that an editor could unpack to another `package.json` than the one checked ([formats/vsx.md](../spec/formats/vsx.md) R-VSX-014, R-VSX-015, Q-VSX-118; the bytes stream to the client and a refusal cuts the answer); Go's `h1:` against the checksum database where one is set; a Hugging Face file in git against its git blob SHA-1; a Conda shard against the name its index gives it, and one that names an address for a file ([formats/conda.md](../spec/formats/conda.md) Q-CONDA-80); a Terraform provider zip checked as an upload; an R package's DESCRIPTION name and version against its path, after the engine held its bytes to its index entry's `SHA256`, else its `MD5sum` ([formats/cran.md](../spec/formats/cran.md) R-CRAN-017; an archived file has no entry and is stored unchecked, H-4559); a Hex tarball's inner checksum, name and version against its release, after the engine held its bytes to the outer checksum of the signed package ([formats/hex.md](../spec/formats/hex.md) R-HEX-017); an OCI or Ollama manifest by digest, and an Ollama blob a list names as its child, that does not read. Maven and PyPI inspect to describe and refuse nothing; Debian reads a package file's control data, and its commit refuses a file whose index row of the same digest names another package or version (R-DEB-036) | `502` to every request of the fetch; nothing stored; a held fill reaches no client before the hook ran, a streamed one reaches its leader cut ([below](#what-the-first-client-receives-before-the-checks-end)) |
| The cache entry already holds another digest for the path (a duplicate fetch on another replica committed first) | the committed artifact is served to everyone; the leader's own client is aborted; the event `proxy.upstream_digest_changed` |

**A refused file is not fetched at every request** ([refused.go](../../internal/proxy/refused.go),
[Q-REPO-744](../spec/repositories-and-proxy.md#q-repo-744--a-replica-remembers-for-five-minutes-that-it-refused-a-file)). A client that
asks again after a `502` would make Quader transfer the whole file each time, at the cost of the upstream's rate limit and the remote's
account. For 5 minutes the replica answers with its refusal instead: at once after a refusal of one of its readers, rules or bounds,
after the second refusal of the same bytes where the cause may be a damaged transfer. A note can only refuse, it stands in the replica's memory where
nobody else can write one, and it ends with a changed setting, another announced digest, cleared misses and a restart. An upstream's
`401` or `403` of a file is not remembered, nor is a digest mismatch only the format's own check can see (a Go module, a chart's provenance file):
each such request is a fetch within its caller's upstream requests.

**What a replica notes of a `403`.** A Conda or an Alpine remote notes that the upstream refused one form of a folder's index while it
served another ([refused_forms.go](../../internal/formats/refused_forms.go),
[Q-CONDA-69390](../spec/formats/conda.md#q-conda-69390--a-refused-form-of-a-subdirs-index-is-passed-over-and-is-missing-only-with-a-proof)):
per replica, for at most `notFoundTtlSeconds`, at most 4,096 notes a format. The 4,096 are shared by the format's remotes on the
replica; a remote whose note is pushed out asks its upstream for that form once more. A note can only make Quader read the folder's
other index.

The upstream catalogue notes a folder the upstream refuses or does not have
([Q-CUR-18550](../spec/remote-curation.md#q-cur-18550--the-catalogue-remembers-a-folder-the-upstream-refuses-or-does-not-have),
[folder_notes.go](../../internal/formathost/folder_notes.go)): per replica, for at most `notFoundTtlSeconds`, at most 4,096 notes, for
the remote and its `config_version`. The 4,096 are shared by the remotes of the replica; a remote whose note is pushed out asks its
upstream for that folder once more. What one person's search learned spares the next person's the request. A note holds what the
upstream answered and nothing of who asked. It can only leave a folder out of a search or a lookup, and of what reads the lookup: the
check of an ask or an allow and the preview of a download answer `404`, or the refusal, for a version that only a noted folder lists.
Nothing takes a noted folder as leave: the shadowing check, a mirror pass and a download's run never read one.

**The head of an answer.** 256 KiB of it are read, a constant for every outbound request
([Q-ARCH-1594](../spec/architecture.md#q-arch-1594--the-head-of-an-answer-is-read-up-to-256-kib)). What is kept of it is cut in one place
before anything reads it, `keepHead` of [head.go](../../internal/proxy/head.go): an `ETag` of 1 KiB, a `Content-Type` of 255 bytes, both
printable ASCII, and an address of 8 KiB
([Q-REPO-743](../spec/repositories-and-proxy.md#q-repo-743--what-is-kept-of-an-upstreams-head-is-bounded-in-the-engine)).

**A remote that stores too much.** An Owner may set `limits.maxArtifactBytes` above the installation's value. What an operator has against
it is the capacity guard ([storage.md](../spec/storage.md) R-STOR-029), the spool's admission and [the fetch slots](#the-fetch-slots); the
project's quota stops only background additions (mirror, sync, bulk), never a client's fill (Q-STOR-575).

**Other bytes under a file's name.** Kit check 28 serves each format's planned files with one byte changed and wants every fill refused by
one of these checks, with nothing stored ([Q-ARCH-1390](../spec/architecture.md#q-arch-1390--check-28-serves-each-planned-file-with-other-bytes-of-its-size-and-wants-them-refused),
which names the check per format). Two documented gaps store them, and the kit fails once either is closed: a NuGet v3 package
([H-35](../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest)) and a Go module without
`checksumDatabase` ([H-3386](../spec/formats/go.md#h-3386--a-remote-of-another-upstream-checks-nothing-until-its-database-is-set), shown on
its `.mod`: a changed byte of its zip breaks the zip's own CRC).

**Immutable stays immutable.** When refreshed metadata announces another digest for an artifact that is cached, the cached artifact is served
unchanged and the event `proxy.upstream_digest_changed` names both digests, at most once an hour per item and pair of digests on a replica
(`checkAnnounced`). A client then fails its own integrity check instead of receiving other bytes for the same version. One exception, the
owner's: a Hex remote whose upstream's verified `Package` names another outer checksum for a held release removes the held tarball for good
in the transaction that stores the `Package`, writes `proxy.upstream_replaced` with both checksums, and fetches the new file at the next
request, held to the new checksum ([formats/hex.md](../spec/formats/hex.md) Q-HEX-74, Q-HEX-108). Only a signature checked with the remote's
keys can make it do that; a fetch of the old file that runs meanwhile is refused.

A **generic** remote's paths are no versions, so its stored file follows the upstream's: whoever controls the upstream decides what the path
answers, as without Quader. A read after `cache.metadataTtlSeconds` compares digest, length, date and tag by one `HEAD`; another file removes
the stored one with the checksum and signature files beside it, and `proxy.upstream_replaced` names both sides. No answer of the question
refuses the read, `generic.followChanges` off keeps the first copy, and the new file passes every check and gate a fill passes
([formats/generic.md](../spec/formats/generic.md) R-GENERIC-021, [H-3231](../spec/formats/generic.md#h-3231--a-generic-remote-can-serve-a-file-its-upstream-has-replaced)).

Fetched artifacts become items of the remote through the commit of an upload (origin `fill`, the final URL without user info as
`upstream_url`); documents are cache entries whose bytes are blobs. While the object store is unavailable or full a verified artifact is streamed to the
leader's client and nothing is stored. A body its client receives whole, stored or not (this one, a pass-through below), is an
`artifact.downloaded` of the audit trail under `audit.record_downloads`, with the caller, the path and the SHA-256 (`deliveredUnstored`,
[Q-REPO-605](../spec/repositories-and-proxy.md#q-repo-605--a-body-a-remote-delivers-without-storing-it-is-a-download-of-the-audit-trail));
one that is cut is none.

**Pass-through** (`cache.storeArtifacts: false`, R-REPO-044, [passthrough.go](../../internal/proxy/passthrough.go)). Every check of the table
runs, the store is skipped: the body streams through a hash to its one client, the last 64 KiB withheld until the digests match and the gate of
an unstored body ([malware-scanning.md](malware-scanning.md)) let it pass; a body the host holds, the format inspects, that fits in the tail or
announces no length is spooled whole first and refused before its first byte. Nothing of it is kept, so it is never scanned afterwards
([H-3610](malware-scanning.md#h-3610--an-artifact-passed-through-is-never-scanned)). The save refuses the setting for a format that does not
declare it, with that format's reason, a mirror, and a repository whose own malware or signature gate needs the stored copy
([Q-REPO-595](../spec/repositories-and-proxy.md#q-repo-595--pass-through-is-a-formats-choice-and-a-gate-that-needs-the-stored-copy-refuses-it)).

```mermaid
flowchart LR
  U[upstream body] --> H[hash] --> T[client, all but the last 64 KiB]
  H --> V{digests match, gate passes?}
  V -- yes --> R[tail released]
  V -- no --> X[connection cut]
```

## What the first client receives before the checks end

The request that fetches (the leader) may get the body while it arrives, and so may every other `GET` of the same replica for the file,
whole or with one range ([artifact.go](../../internal/proxy/artifact.go) `artifactBody`, `fillHeld`, `tailAtVerification`;
[integrity.go](../../internal/proxy/integrity.go) `stream` for a staged file; [arriving.go](../../internal/proxy/arriving.go) for a spooled one and for the window the spool keeps of a staged one). **The file's last
64 KiB never leave before its checks**, to whichever request: the end a client gets is a checked file's. A part that ends before them is a
complete answer of unchecked bytes, of the same standing as the head of a whole answer
([H-5111](#h-5111--parts-of-a-refused-fetch-and-of-a-later-one-can-meet-in-one-client),
[Q-REPO-13410](../spec/repositories-and-proxy.md#q-repo-13410--everything-but-a-files-last-64-kib-may-leave-before-the-checks-to-a-part-as-to-the-whole)).
A reader the window of a staged file has let go, or that was in it when the file was stored, goes on from the blob of the digest its own
fetch computed, once that is committed and the gate of the body's digest has let it pass
([Q-REPO-77140](../spec/repositories-and-proxy.md#q-repo-77140--a-staged-file-is-read-from-a-window-of-the-spool-and-from-the-stored-file-where-the-fetch-passed-the-reader)).
The requests that wait are served from the stored item, through the format's serve check and the gates.

```mermaid
flowchart LR
  B["bytes before the last 64 KiB"] -- "as they arrive" --> C[every client that reads the file]
  L[the last 64 KiB] --> K{"digests, hook,<br/>gate, commit"}
  K -- pass --> C
  K -- refuse --> X["cut, or the refusal<br/>where no byte was sent"]
```

A fill takes one of three roads:

| Road | When | What a client that reads the arriving file receives when a check refuses |
|---|---|---|
| Held whole | the malware gate is strict, a signature gate applies, or the vulnerability check before the fetch leaves the answer to the stored file (`HoldFill`, R-VULN-015); the format's hook reads the path and does not stream it; the body fits in 64 KiB or announces no length; the first client's whole `GET` of a resumed staged fill; a place of a staged file its window has passed | no byte; the answer every request of the flight gets (`502`, the gate's refusal) |
| Streamed | every other `GET` | the status line, the announced length and at most all but the file's last 64 KiB (a part that ends before them whole), then the connection is closed (HTTP/2: the stream reset), so the client's own length check fails |
| Streamed, tail at verification | the address fixes a SHA-256 the body is verified against (R-REPO-078 rule 2: OCI and Ollama by digest, Debian's by-hash files, a Hugging Face LFS file, a Conda shard, an RPM repodata file) | as streamed; the last 64 KiB leave after the hook and the gate below, before the commit |

On both streamed roads these run before the last 64 KiB leave, and a refusal cuts the answer: the announced digests, the format's hook
(`InspectFill`), the gate of the body's digest (`BodyGate`, asked for each request: a digest already known `infected` is refused,
[Q-REPO-726](../spec/repositories-and-proxy.md#q-repo-726--the-streamed-first-answer-of-a-miss-passes-the-gate-of-its-digest-before-its-tail)),
and, unless the tail left at verification, the commit (another digest committed first, a format's commit hook such as Debian's). Measured
with a client: a `.vsix` of 97 KiB whose identity or known-infected digest is refused reaches it as `200` with its length and its first
32 KiB (`TestR_REPO_041_AStreamedFillACheckRefusesReachesItsClientCut`, area `vsxremote`). A cut answer is never a complete file. What runs
only after a client has the whole file:

| Check | Who gets the file before it | What the next client gets |
|---|---|---|
| The malware scan where the gate is not strict | every client until the scan's verdict | `403 malware_found` once it is `infected` ([H-1110](malware-scanning.md#h-1110--with-the-switch-off-new-content-is-served-before-it-is-scanned)) |
| The vulnerability scan of an image | the first pulls, unless `onMissingData: block` | the block of its findings ([H-814](image-scanning.md#h-814--the-first-pull-of-a-remote-image-is-served-before-it-is-scanned)) |
| An RPM package against its root's rows, when it was fetched before the parse | every client until the parse | a fresh fetch held to the rows, the stored file removed when it differs ([H-4120](../spec/formats/rpm.md#h-4120--a-package-is-held-to-its-row-only-once-a-parse-names-it)) |

A write to a client that stalls is bounded by `server.transfer_stall_timeout`, after which that client is dropped and the fetch goes on
([Q-REPO-13420](../spec/repositories-and-proxy.md#q-repo-13420--a-reader-holds-the-spooled-file-until-it-ends-each-write-within-a-minute)).
A client that reads slowly keeps the spooled file. How much one caller keeps, as the client of a fetch or as a reader, is bounded with its
uploads by its share of the replica's spool: beyond it a fetch answers `503` with `Retry-After`, and a reader waits for the stored file
([Q-STOR-21380](../spec/storage.md#q-stor-21380--a-callers-share-of-the-spool-covers-what-it-uploads-fetches-and-reads-while-it-arrives)).
A file above one part holds one part on that share for as long as its fetch runs
([Q-STOR-104190](../spec/storage.md#q-stor-104190--a-staged-fill-holds-one-part-on-its-callers-share-from-its-start-to-its-end)), and is bounded
as a whole by its caller's share of the staged fills ([upload-sessions.md](upload-sessions.md#a-remotes-fill));
the window the spool keeps of it, `proxy.staged_fills.read_window`, counts on the shares of the callers that fetch and read it until the
file is stored; it gives way to a body that finds no room, and to a caller's own body for that caller alone
([Q-REPO-77150](../spec/repositories-and-proxy.md#q-repo-77150--the-window-of-a-staged-file-holds-its-newest-256-mib-and-gives-way-where-the-spool-is-short)).

<details>
<summary>Per format: what is held, what streams, and what checks a file before its last bytes leave</summary>

An artifact the table does not name as held takes a streamed road. Each is held to its announced digest before its tail as the column
**Announced digest** of [format-capabilities.md](../developer/format-capabilities.md#mirror-versions-and-the-stored-copy) says; the hook
is the format's `InspectFill`, its paths `InspectsFill` and `StreamsFill` in `internal/formats/<format>/`. A file marked `<format>.unread` is
read again by the same hook from the store, never the upstream, once per release
([file-transfer.md](file-transfer.md), [Q-STOR-8750](../spec/storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).

| Format | Held whole, its hook before the first byte | Streamed, its hook before the last 64 KiB | Never checked (its gap) |
|---|---|---|---|
| `ansible` | a collection's or a role's archive: identity | – | – |
| `apk` | – | a package: identity against its signed index; one an upload would refuse for its entry is marked `apk.unread`, and its row keeps none of its texts but a valid origin | – |
| `cargo`, `composer`, `generic` | – | – (no hook; the digest alone) | – |
| `conan` | a revision's manifest: against its revision; its other files: against the manifest | an archive: against the manifest | an archive past the check's bounds ([H-4391](../spec/formats/conan.md#h-4391--a-remotes-archive-past-the-bounds-of-the-check-is-not-compared-with-its-manifest)) |
| `conda` | a shard: the name its index gives it, no address for a file | a package file: against its record | a file no record lists, or whose record does not read ([H-4042](../spec/formats/conda.md#h-4042--a-remote-stores-a-file-its-upstreams-index-does-not-list-without-checking-it)) |
| `cran` | – | a package file: its DESCRIPTION against its path | an archived file ([H-4559](../spec/formats/cran.md#h-4559--a-remotes-file-without-an-entry-is-stored-unchecked)) |
| `deb` | – | `.deb`, `.udeb`, `.ddeb`: read; the commit refuses one its index row contradicts and marks one an upload would refuse `deb.unread` | – |
| `go` | a `.mod`: against the checksum database | a `.zip`: its rules and `h1:` against the checksum database; under `require` no route serves a stored file without the version's verified record ([Q-GO-10790](../spec/formats/go.md#q-go-10790--the-formats-serve-check-holds-every-route-to-require)) | without `checksumDatabase` ([H-3386](../spec/formats/go.md#h-3386--a-remote-of-another-upstream-checks-nothing-until-its-database-is-set)) |
| `helm` | – | a chart archive: read, nothing refused; one an upload would refuse is marked in the chart's row | a `.prov`, until a copy brings it or, under `require`, at its fetch ([Q-HELM-900](../spec/formats/helm.md#q-helm-900--a-copy-holds-the-provenance-file-it-brings-to-the-archive)) |
| `hex` | a tarball: inner checksum, name, version | – | – |
| `huggingface` | – | every file: its size, a file in git its blob SHA-1 | – |
| `maven` | a POM: read, nothing refused; one a deploy would refuse is marked `maven.unread` | a main JAR: read, nothing refused | – |
| `npm` | – | – (no hook; the digest alone) | a tarball's archive ([H-5019](../spec/formats/npm.md#h-5019--an-npm-remote-passes-on-a-tarball-no-archive-rule-was-applied-to)) |
| `nuget` | a `.nupkg`, a symbol file with checksums: identity | – | its bytes, no digest announced ([H-35](../spec/formats/nuget.md#h-35--cached-nuget-packages-are-not-checked-against-an-upstream-digest)) |
| `oci` | a manifest by digest: it reads | – (blobs: the digest alone) | – |
| `ollama` | a manifest by digest: it reads | a blob: a list's child reads | – |
| `pub` | an archive: read to its end within every rule and bound, identity; a listed version: its pubspec states the same package and version, else it is left out (Q-PUB-310) | – | the pubspec of an archive whose pubspec alone Quader does not take, stored with a mark ([formats/pub.md](../spec/formats/pub.md) R-PUB-016) |
| `pypi` | – | a wheel or an sdist: read, nothing refused; one an upload would refuse is marked `pypi.unread` | – |
| `rpm` | a metadata file whose name carries no digest: the folder's `repomd.xml` names it, else `404` without asking the upstream, and it names no other server; a form of `primary` beside the other: the same text; `repomd.xml.key` and an other file of the tree: a file of public key blocks, of which the blocks alone are served, or the text `.treeinfo` or `.discinfo`, else `404`; `comps.xml`, `updateinfo.xml`, `modules.yaml`: of their kind, as an upload | a metadata file whose name carries its digest: the same two. A package no parsed row names: its header is read for its version, nothing refused; one an upload would refuse for its header is marked `rpm.unread` | a package's checksum until the parse ([H-4120](../spec/formats/rpm.md#h-4120--a-package-is-held-to-its-row-only-once-a-parse-names-it)); a form of `primary` stored while no snapshot held it ([H-5002](../spec/formats/rpm.md#h-5002--a-form-of-primary-stored-while-no-snapshot-held-it-is-served-as-stored)); the content of the lists' SQLite form, which no supported client reads ([H-5022](../spec/formats/rpm.md#h-5022--a-remote-passes-the-sqlite-form-of-the-package-lists-on-without-reading-it)). Held to SHA-1 alone where the upstream names no other checksum ([H-5063](../spec/formats/rpm.md#h-5063--a-file-whose-upstream-names-only-a-sha-1-checksum-is-held-to-sha-1)) |
| `rubygems` | – | a `.gem`: its specification against its path, and its SHA-256 against a content address there | the rest of a `.gem` Quader does not read, stored with `gem.unread` as the version its path names ([H-5024](../spec/formats/rubygems.md#h-5024--a-gem-a-remote-stored-unread-is-a-version-without-facts)) |
| `terraform` | a provider zip, a module archive: checked as an upload | – | – |
| `vsx` | – | a `.vsix`: identity and Open VSX's signature, by a key of `vsx.upstreamKeys` where the remote has some | – |

</details>

## The negative cache

A negative entry remembers an upstream `404` or `410` for one path of one repository ([negative.go](../../internal/proxy/negative.go)).

- **Who writes one.** Only a fetch that reached the upstream, so only a request that passed the populate check, and only for `404` and `410`,
  before the flight is released (`notFound`). Refusals of the patterns and claims, populate refusals, integrity and size refusals, other statuses,
  a probe of the shadowing check and a pass-through query write none.
- **Where it lives.** In the replica's bounded L1 (`proxy.negative_l1_entries`, 100,000 by default) and in Valkey under the key of
  (repository id, `remote.url`, path, variant), with the status and the time the request was sent. It counts for the address that answered
  and no other. It is the same for every caller: it is not keyed by the caller.
- **Who sees it.** Every caller whose request reaches step 8, that is every caller the dispatcher let read the path, whether it may populate or
  not; the answer is the one `404` of a missing or hidden resource, header for header (Q-ARCH-1254).
- **What a reader accepts.** An entry counts only while its sent time lies between now minus the repository's current `notFoundTtlSeconds`
  and now plus 5 s, and no invalidation of scope `negative` or `all` covering the path is newer than that time minus 5 s (`valid`,
  `TestNegativeReaders`). The key's own expiry is not trusted. `notFoundTtlSeconds: 0` turns the cache off.
- **What it can do.** Refuse and nothing else: it never serves content and never admits a write; the shadowing check and its probe do not read
  it ([probe.go](../../internal/proxy/probe.go)).
- **Who can poison it.** The upstream, with its own `404`, for up to `notFoundTtlSeconds` (at most 86,400 s), and a writer on Valkey
  ([H-49](../spec/architecture.md#h-49--write-access-to-valkey-denies-service)). A holder of `manage` on the repository clears either with an
  invalidation of scope `negative` (`POST …/cache/invalidate`, audited as `repository.cache_invalidated`,
  [cache_api.go](../../internal/api/v1/cache_api.go)).

**Gone marks.** A `404` or `410` for a stored document marks its entry gone instead of deleting it and writes `proxy.upstream_gone`. What
the cache holds stays served, for every format, on the remote, its cache view and in every virtual repository (the owner's
[Q-REPO-494](../spec/repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)): an upstream's
takedown never reaches the cache, and a malicious package is stopped by the malware gate, the vulnerability block and the delivery rules
alone. When the document is a package document, a request for anything of the package the cache does not hold answers `404` without an
upstream request; each replica holds the gone set in memory, reloaded through the change area `upstream_state`
([engine.go](../../internal/proxy/engine.go) `goneGate`, which runs after the cache lookup).

**The mark of a version the upstream no longer offers** ([R-REPO-079](../spec/repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)).
The same `404` or `410`, and a stored document that leaves a held version out, mark that version in `version_upstream_gone`; a document
that names it again clears the mark. The mark is what the upstream said and nothing more: it gates no request and no delivery, and the
stored copy stays served as above. An upstream decides what it lists, so a hostile one can set or clear the mark of its own versions at
will; it reaches no other remote's versions, since a remote marks only versions it holds. Quader sends no request for it, so it is learned
late or never ([H-3920](#h-3920--a-version-the-upstream-deleted-shows-no-mark-until-something-else-fetches-its-document)).

## One fetch for many requests

Concurrent misses of one entry cause one upstream fetch per cluster ([flight.go](../../internal/proxy/flight.go)).

- **The key is the entry, not the caller:** (repository id, path, variant). A request joins a flight only after it has passed steps 1 to 9 and
  the scanning's gate itself, so a caller who may not populate never joins and never waits for a fetch: it gets the stored copy or the `403`.
- **What a request that joined receives.** For an artifact, the stored entry, served through its own serve function, so the format's serve
  check and the scanning's verdict are decided for that request ([artifact.go](../../internal/proxy/artifact.go) `artifactAnswer`,
  `serveStored`); for a document, the stored document, which the format renders for that request; or the flight's error or negative outcome.
  On the replica that fetches, it reads the file while it arrives, behind the same checks
  ([above](#what-the-first-client-receives-before-the-checks-end)); it never receives the leader's stream. Its answer carries `collapsed` in `Cache-Status`.
- **What it never receives.** An outcome that only a mirror's background request understands (a pre-emption, a wait for the circuit or the
  spool, a rate limit) is carried apart (`flightResult.own`): a client that joined such a flight finds the result empty and fetches for itself,
  at most three rounds, then outside any flight (`collapse`, `fetchDirect`). So is a refusal that is the leader's own, of its upstream budget
  or its part of the fetch slots, also where it met the discovery document. The loads the formats join, parsed documents and renderings,
  follow the same rule: a caller that waited is not answered with a refusal the engine marks as another request's own; any other
  error is shared (`leadersOwn` of [flights.go](../../internal/formathost/flights.go), [Q-ARCH-1360](../spec/architecture.md#q-arch-1360--the-rendition-cache-renders-a-key-once-while-in-flight-and-keeps-its-bound-of-an-eighth)).
- **Cancellation.** The fetch runs detached from the client that started it: a client that goes away stops receiving and does not stop a fetch
  others wait for (`detached`). Until it holds its slot, a fetch whose last waiter lost its client gives its place up, sends nothing and
  gives its upstream request back (`flight.leave`, `commit`): the fetches that queue are bounded by the clients that wait, which
  `max_in_flight` and the memory guard bound, so callers from many addresses that leave at once leave nothing queued
  (`TestR_REPO_026_AFetchWhoseClientsLeftBeforeItsSlotGivesItsPlaceUp`: 200 such callers left 200 fetches queued for the 30 s of the
  queue timeout before, none after). A fetch that holds its slot outlives its clients, bounded by the slots
  ([the fetch slots](#the-fetch-slots)). A request that fetches outside any flight leaves its fetch in the same way, so its handler ends with
  its client (`fetchDirect`). Fetches still running 5 s before the shutdown deadline are cancelled and their flights released with `failed`,
  so waiters on other replicas take over (`Quiesce`); a draining replica leads no new cross-replica flight (`Drain`).
- **A panic.** The flight runs on a goroutine of its own, outside the recovery of the handler. A panic of the format's code under it
  (`Discover`, `AcceptResponse`, `PrepareFill`, `OnFill`, a document hook) on what a hostile upstream or package sent ends the flight with
  the internal error that the leader and every waiter answer (`500`), logged with its stack; the flight and its lock are released as
  failed, and no negative entry or circuit failure is recorded, since the upstream did not fail (`contained`, `runFlight`,
  [panics](../../internal/panics/panics.go)). Without it one name would end the leading replica, and the next request for it the next
  replica, until every replica of the serving tier was down. The member slots of a virtual repository's merge, the shadowing check, the
  NuGet member searches and page reads, a mirror pass's requests and every other goroutine of the request path are held the same way; the
  architecture test fails a bare `go` statement there. Of what requests join on the handler's own goroutine, a pass-through query
  and the catalogue's kept documents and lists end their entry too when the code panics, so its key is free for the next request (`leadQuery`,
  `end` of [kept.go](../../internal/remotecuration/catalogue/kept.go)) ([R-ARCH-028](../spec/architecture.md#r-arch-028--resource-limits-for-untrusted-package-content)).
  The same input still panics on every request for it: the cost is a `500` and a log line each time, never the replica.
- **Across replicas.** The flight lock in Valkey (`kv.FlightLock`, [R-ARCH-033](../spec/architecture.md#r-arch-033--cross-replica-request-collapsing-through-valkey-flightlock));
  a waiter repeats the checks of steps 4 to 8 after every wait and fetches without the lock after `proxy.fetch_wait_timeout_seconds` (120 s by
  default), so a stuck or foreign lock delays a request by that bound and answers none with an error; the waits past it are for a lock that
  carries the marks of a background fetch that lets a client wait, and, for a part that begins at or after `storage.uploads.part_size`, for
  one whose holder says that its fetch moves and that no client paces it ([H-49](../spec/architecture.md#h-49--write-access-to-valkey-denies-service)). A client's
  fetch that will take longer than the bound marks its lock, and a whole download on another replica then fetches beside it; every
  request but these keeps the bound ([R-REPO-026](../spec/repositories-and-proxy.md#r-repo-026--collapsing-concurrent-misses-single-flight-and-valkey-flight-lock) step 4). Without Valkey each replica fetches under its own single flight.
- **Pass-through joins no flight.** A remote with `cache.storeArtifacts: false` fetches every artifact request on its own, under the
  client's context, since nothing is left for another request to read (`passArtifact`); its metadata still collapses
  ([H-3611](#h-3611--a-remote-that-passes-through-sends-the-upstream-one-request-per-download)).
- **Duplicates are correct.** A bypass, a lost lock or an unavailable Valkey can fetch one entry twice: blob commits are idempotent by content,
  the metadata upsert keeps the later fetch, and the artifact upsert refuses a different digest (above).

## A failing upstream, the circuit, and offline

The classification of R-REPO-029 decides what counts toward the circuit ([classify.go](../../internal/proxy/classify.go) `classifyStatus`): `429`,
`500`, `502`, `503` and `504`, connection failures, timeouts and a blocked content type count; `401` and `403` (`502 upstream_auth_failed`), every
other status, other `5xx` answers included (`502 upstream_unexpected_status`), certificate failures (`502 tls_untrusted`), a TLS alert of the upstream (`502 upstream_tls_failed`), the TLS of the outbound proxy (`502 outbound_proxy_tls_failed`), egress refusals (`502 egress_denied`), redirect violations, size
and integrity refusals do not. Neither does a body that broke off after its fetch had waited for its own client for most of the time
(`stream.slowed`, [Q-REPO-31370](../spec/repositories-and-proxy.md#q-repo-31370--a-transfer-its-own-client-slowed-does-not-count-toward-the-circuit)), nor a
request Quader ended itself (`ownEnd`, [Q-REPO-53350](../spec/repositories-and-proxy.md#q-repo-53350--a-request-quader-ended-itself-counts-toward-no-circuit)). A `429`
opens the circuit at once for its `Retry-After`, capped at `circuitOpenSeconds`. Egress and TLS refusals write the events `proxy.egress_denied`
and `proxy.tls_untrusted` (of the outbound proxy's certificate with `via: outbound_proxy`), at most once a minute per repository, kind and host ([engine.go](../../internal/proxy/engine.go) `securityEvent`).

- **The circuit is per repository and shared by all replicas**: a row of `remote_upstream_state`, counted with one statement while it is
  closed, opened at `failureThreshold` (5 by default) for `circuitOpenSeconds` (300 by default; 0 turns it off), and announced through the
  change area `upstream_state` ([state.go](../../internal/proxy/state.go)). It counts distinct paths: a path whose failure counted counts again
  only after a success, so a caller who repeats one failing path cannot open it for everyone; opening it takes `failureThreshold` distinct failing
  paths in a row, or a `429` (`TestCircuit`;
  [Q-REPO-498](../spec/repositories-and-proxy.md#q-repo-498--the-circuit-counts-distinct-paths-and-pass-through-queries-have-a-circuit-and-a-slot-share-of-their-own)).
  The row keeps at most 100 path keys. After the period the first request on each replica probes; the others answer as open until it ends. A
  mirror's background requests never count, reset or probe.
- **Pass-through queries have a circuit of their own**, per replica in memory, with the same rules over distinct upstream URLs
  ([querycircuit.go](../../internal/proxy/querycircuit.go)). They read the repository's circuit and never move it, so a search host that fails
  or rate-limits degrades search, which answers from the cache, and not the downloads
  (`TestR_ARCH_013_AFailingSearchHostOpensTheCircuitOfTheSearchesAlone`).
- **While it is open** an uncached path answers `503 upstream_assumed_offline`, or `503 upstream_pause` after a `429`, with `Retry-After`; a
  stored document is served stale within `cache.maxStaleSeconds`.
- **Offline.** With `availability.mode: offline` or the global offline mode, no request of the repository reaches its upstream, the format's
  exchanges included (`ErrOffline`): stored entries are served whatever their age, an uncached path answers `404 not_cached_offline`
  ([engine.go](../../internal/proxy/engine.go) `offline`). The global mode is on when `proxy.global_offline` is true or the runtime
  switch is on; the configuration's key wins, so the API cannot turn it off (`409 offline_by_configuration`). The switch is written by
  the holder of `settings:write`, never by a CI token, also in read-only maintenance; each replica holds it in memory and reads it again
  on the note its change writes into the PostgreSQL change log, so it holds within the poll also without Valkey. Switching it on is
  journaled and comes back after a restore ([backup-and-restore.md](backup-and-restore.md)); the mirror engine and the upstream test
  stop with it. It also cuts what runs: the moment a replica puts it in force, every upstream exchange running there ends and a fill
  that has not committed stores nothing (`Switch.Cut`, `fetcher.cutOff`,
  [Q-REPO-606](../spec/repositories-and-proxy.md#q-repo-606--the-switch-cuts-the-fetches-running-on-a-replica-at-its-epoch-there));
  another replica gets there within its poll, and what it receives in that second may still be stored. Read-only maintenance with
  `cacheFill: false` cuts the same way (`Switch.Hold`,
  [Q-OPS-495](../spec/operations-and-observability.md#q-ops-495--read-only-maintenance-without-cache-filling-cuts-the-fetches-already-running)).

```mermaid
flowchart LR
  K["proxy.global_offline (configuration)"] --> On{"global offline"}
  S["proxy_offline_switch (runtime, PUT with If-Match)"] --> On
  On --> E["proxy engine: cache or 404 not_cached_offline"]
  On --> C["running fetches: cut, nothing stored"]
  On --> M["mirror engine: pass ends offline"]
  On --> T["upstream test: offline, nothing sent"]
```
- **Lost content.** A cached item whose object is missing or damaged is a miss that is filled again; a request that cannot fill it gets
  `503 content_unavailable`, never the `404` of an uncached item (Q-REPO-202 to Q-REPO-205, [lost.go](../../internal/proxy/lost.go)). Where
  a format reads the document for others who wait, the answer is that request's alone (`errs.Own`); a loss of the discovery document
  inside a fetch, and a loss a format reads from a local object, are shared with those who wait.

## What fills the cache, and what removes from it

| Fill | Stored |
|---|---|
| A client's miss that passed the populate check | the artifact as an item, the document as a cache entry |
| A copy out of the remote, for a file the version lacks: the caller's read through the format's route, with its populate check; in the `worker` where the copy runs as a job, as every such copy sent to `api` does ([Q-STOR-808](../spec/storage.md#q-stor-808--a-copy-out-of-a-remote-fetches-what-its-format-names-through-the-remote-as-the-callers-read-before-the-transaction)) | the artifact as an item, a document (a Conan revision's list of files and its `metadata/` files) as a cache entry |
| A pass of a remote in mode `mirror`, as the system ([mirror.md](mirror.md)) | the same, through the same fetch |
| The background download a probe started (R-REPO-065): a caller that asked for one version without fetching it and may populate the repository | the content of that version, through a pass's fetch, charged to the caller's upstream budget and the remote's ceiling; at most 10,000 files and `limits.maxArtifactBytes` per version, one per version at a time, `limits.maxConcurrentFetches` per repository; the repository's patterns apply to every file; off with `remote.downloadOnProbe: false`. A probe through a virtual repository fills the member that serves the version, under the member's settings and the caller's populate permission on it (Q-REPO-367) |
| A person's package or version screen of a remote that may populate it, every format with view pages (Q-REPO-625, Q-REPO-627) | a page of the package or the version the remote already stores, past its period, renewed as a background request recorded as the mirror's fill; nothing new |
| A `HEAD` of an uncached artifact | nothing |
| A probe of the shadowing check (R-REPO-048); a configuration change's is sent with the remote's stored settings and credentials ([Q-REPO-8370](../spec/repositories-and-proxy.md#q-repo-8370--a-configuration-change-asks-a-remote-member-as-it-is-stored-or-not-at-all)) | nothing, but for the discovery document of a format that has one |
| The index fetch of the shadowing check (R-REPO-048, apk and Conda): a first publish into a local member beside the remote, where the remote stores no index of a directory the format names | that directory's index as a cache entry, fetched as the system with the remote's verification and bounds and recorded as the mirror's fill, whatever `cacheFillAction` and an endpoint's `cache_fill` say |
| The renewal of the shadowing check (R-REPO-048, [Q-REPO-192010](../spec/repositories-and-proxy.md#q-repo-192010--the-check-renews-a-stored-index-before-it-answers-not-served)): a first publish beside the remote, or a configuration change, whose answer "not served" would rest on a stored index past its period or covered by an invalidation | that index, as a client's read past its period stores it, by one conditional request of the system; for Debian and RPM the release or `repomd.xml` and the lists it names, by the parse job |
| A pass-through query (NuGet's forwarded search) | the answer in the replica's memory only (`proxy_query_results`, at most one hour, within `proxy.query_cache_bytes`), served to every caller of the repository while current; the format filters it per caller ([query.go](../../internal/proxy/query.go)) |
| An exchange outside the cache (the advisory request of an npm audit forward) | nothing; it takes no fetch slot and neither reads nor moves the circuit ([exchange.go](../../internal/proxy/exchange.go)) |

Nothing is removed on its own unless an operator sets `unusedRetentionHours` above 0: the task `remote-cache-cleanup` then removes the cached
files and documents no client used for that period (R-STOR-045, R-REPO-046), and what the upstream no longer has does not come back. Without it the cache grows with
every path a populating caller asks for, bounded per item by the size limit and not in total. A cached artifact is an item of the remote and is
removed through the item operations, which decide `delete` on every path ([files/delete.go](../../internal/files/delete.go)); its cache entry
goes with it. An invalidation needs `manage`, makes metadata or negative entries count as expired, and deletes nothing.

**A change of the keys a format checks its upstream with** deletes, unlike an invalidation, every metadata document of the remote and the
rows the format read from them, in the transaction of the update (R-REPO-011,
[Q-REPO-720](../spec/repositories-and-proxy.md#q-repo-720--a-format-declares-the-settings-its-remotes-documents-are-checked-with-their-change-drops-the-documents)):
Hex's `upstreamRootKeys`, `upstreamPublicKey` and `upstreamRepositoryName`, the settings its descriptor names as `UpstreamEvidence`. A
failing upstream then answers its failure instead of a stale answer the old key checked; the cached artifacts stay. A fill checked with the
old keys that commits after the update is refused: its transaction shares the lock of the repository's settings, which the update takes exclusively, before the entry and reads
the keys again ([Q-REPO-722](../spec/repositories-and-proxy.md#q-repo-722--the-fill-of-such-a-format-takes-the-repositorys-row-before-the-entry)). The
catalogue keeps its pages under the keys' values, so its search misses after the change too. Debian's, RPM's and apk's keys check every
stored index again instead ([Q-REPO-721](../spec/repositories-and-proxy.md#q-repo-721--only-hex-declares-settings-its-documents-are-checked-with)).

**Another upstream address** does the same for the formats whose stored indexes the shadowing check reads names from: apk, Conda, CRAN,
Debian, Helm and RPM ([Q-REPO-85600](../spec/repositories-and-proxy.md#q-repo-85600--what-a-name-server-reads-is-of-the-address-the-remote-has-now)).

| After a change of `remote.url` | |
|---|---|
| Stored indexes and their rows | deleted in the update's transaction |
| An index fetched from the address before that arrives later | not stored; `503` with `Retry-After`, and no stored copy in its place |
| Debian's records of a release or of a suite the upstream lacks | kept; they count for the check only at the address they name |
| A `404` of the address before | no answer for a request of the new address, and no document is marked gone by it |
| Cached artifacts | kept, with Debian's index copies stored by their hash and the rows of those copies |

Until the new address answered, the remote serves no index at its own path, and the check reads no name from the index of the address before.
A name of which the remote still stores a file (apk, Conda, CRAN, Helm) or such a row (Debian) counts as served. An index read with another
credential or header stays ([H-10](../spec/repositories-and-proxy.md#h-10--a-publish-the-shadowing-check-allows-or-cannot-see-shadows-public-packages-for-every-consumer)).

```mermaid
sequenceDiagram
  participant A as Administrator
  participant U as Update (one transaction)
  participant F as Fill of a document
  A->>U: PATCH hex.upstreamPublicKey
  U->>U: lock the repository's row
  U->>U: invalidate (scope all), delete the documents and the format's rows
  F->>F: take the repository's row (waits for the update)
  F->>F: keys read again differ from those it checked with
  F-->>A: 503, try again; the next fetch checks with the new key
```

## The fetch slots

Every upstream request of a fetch, a `HEAD`, a probe or a pass-through query takes a fetch slot of the replica it runs on
([slots.go](../../internal/proxy/slots.go), [R-REPO-040](../spec/repositories-and-proxy.md#r-repo-040--size-and-concurrency-limits)):

- **The replica's limit**, `proxy.max_concurrent_fetches` (256 by default), over all repositories, held until the fetch ends: the
  upstream exchange, the verification, the format's inspection and the commit.
- **The repository's share**, `ceil(limits.maxConcurrentFetches ÷ n)` (64 by default, 1 to 4096), with n the live replicas that fill client
  misses (`cluster.FillCount`, Q-ARCH-297), read at every acquisition (Q-REPO-97), and capped at `max(1, floor(proxy.max_concurrent_fetches ÷ 4))`
  whatever the budget says (`repoLimit`, [Q-REPO-496](../spec/repositories-and-proxy.md#q-repo-496--a-repositorys-share-of-a-replicas-fetch-slots-is-capped-at-a-quarter-of-them)).
  It is held only for the upstream exchange: it goes back
  when the body has been read into the spool, when the answer has no body the fetch reads, or when the request failed
  ([Q-REPO-235](../spec/repositories-and-proxy.md#q-repo-235--the-repositorys-share-of-a-fetch-slot-ends-with-the-upstream-exchange-the-replicas-slot-with-the-fetch),
  `slotHold.exchanged`). The installation-wide total of a repository's upstream exchanges therefore stays within
  `maxConcurrentFetches + n − 1`, with or without Valkey. For a spooled file both end with what the upstream and Quader need, however slowly
  a client reads, also where the remote passes the file through; the first client of a staged file paces its fetch beyond the window and so
  holds them ([H-5145](../spec/repositories-and-proxy.md#h-5145--the-first-client-of-a-staged-fill-above-the-window-paces-it)). Each copy, move or restore that runs as a job on a `worker` adds at most one
  ([Q-ARCH-26810](../spec/architecture.md#q-arch-26810--a-workers-jobs-ask-the-one-format-host-the-worker-has)).
- **One caller's part** of both, `proxy.max_caller_fetch_percent` (75 by default, 100 sets none), at least one slot
  ([caller_slots.go](../../internal/proxy/caller_slots.go),
  [Q-REPO-38290](../spec/repositories-and-proxy.md#q-repo-38290--the-client-fetches-of-one-caller-hold-a-part-of-a-repositorys-fetches-and-of-the-replicas-slots)).
  The caller is the one of the spool's share; background fetches and the installation's own requests count on nobody.
- **Waiting.** A request that joined a flight takes none. One that finds no free slot waits up to `proxy.queue_timeout_seconds` (10 s by default)
  and then answers `503 fetch_queue_timeout` with `Retry-After: 5`. A slot that comes free goes to the request that came first among those
  that can run; one that waits for its repository's share or its caller's part holds no other request back. One that waits for its caller's
  part alone pre-empts no background fetch, raises no signal, and gives way at once when another caller waits for the same file.
- **The mirror's background share** is `min(mirror.concurrency, max(1, floor(maxConcurrentFetches ÷ 4)))` of the repository
  (`BackgroundShare`, R-REPO-055, Q-REPO-140), returned with the share when its exchange ends. A client fetch that finds no free slot pre-empts
  the youngest background fetch of the repository that is still in its exchange (one that is storing is not pre-empted, Q-REPO-235), or of any
  repository when only the replica's limit is spent, and raises the signal `mirror_yield`, which makes other processes pre-empt theirs
  ([isolation-and-coordination.md](isolation-and-coordination.md#the-signal-that-makes-a-mirror-yield)). Client fetches never pre-empt each
  other.
- **More worker slots do not raise it.** An administrator chooses how many downloads and mirror passes a worker runs at once (architecture.md
  R-ARCH-016); the workers divide the background share of a repository by the jobs each runs of it
  ([Q-HA-585](../spec/ha-and-helm.md#q-ha-585--the-workers-divide-a-remotes-background-share-by-the-jobs-they-run-of-it)), so h workers
  fetch at most B + h − 1 of it at a time, but for the 2 s until a worker that joins is counted.
- **The pace.** The slots bound how many requests run at once. A remote with `limits.maxUpstreamRequestsPerMinute` also bounds how many
  start in a minute, shared with the paced remotes of its upstream host ([R-REPO-3270](../spec/repositories-and-proxy.md#r-repo-3270--the-pace-of-a-remotes-upstream-requests)):
  a request beyond it is served from what is stored, waits within the same `proxy.queue_timeout_seconds`, or answers `503 upstream_paced`.

What one party can take on a replica:

| Party | At most | With the defaults | Test |
|---|---|---|---|
| one caller who may populate | its part of a repository's share, and of the replica's slots | 48 of 64, 192 of 256 | `TestR_REPO_040_OneCallersFetchesHoldAPartOfTheSlots` |
| one remote, whoever set its budget and however slow its upstream | a quarter of the replica's slots | 64 of 256 | `TestR_REPO_040_ARepositorysShareIsCappedAtAQuarterOfTheReplicasLimit` |
| the pass-through queries of a remote | a quarter of its share | 16 of 64 | `TestR_REPO_040_QueriesHoldAtMostAQuarterOfTheRepositorysShare` |

Several callers together still fill a repository's share ([H-5150](../spec/repositories-and-proxy.md#h-5150--a-callers-part-of-the-fetch-slots-is-each-replicas-own)), and four
remotes at their cap every slot. `quader_remote_fetch_slot_refusals_total` counts the refused fetches by what was short; the alert `QuaderFetchQueueFull` reads it.

## The token handshake and the credential hosts

Status: built in the engine ([authenticator.go](../../internal/proxy/authenticator.go), [revalidate.go](../../internal/proxy/revalidate.go),
[formathost/remote.go](../../internal/formathost/remote.go)); no registered format has a remote adapter that implements it yet, so the
generic test adapter of [proxytest](../../internal/proxy/proxytest) is what runs it until the OCI remote adapter (R-OCI-021) registers. This
section extends this page; the OCI format has no page of its own for it.

A container registry answers a request without a token with `401` and a challenge that names a token service, and the upstream chooses that
service's host. The engine therefore applies the host and credential rules of R-REPO-033 to an address that comes from the party it does not
trust, before a byte is sent:

| Rule | Where | Effect |
|---|---|---|
| The token request's host is the upstream origin or an `extraHosts` entry, an `https` upstream is never left for `http`, and the address names no user | [authenticator.go](../../internal/proxy/authenticator.go) `token` calls [upstream/client.go](../../internal/proxy/upstream/client.go) `Allowed` | `502 foreign_host_denied`, `502 insecure_redirect`; the service sees no request (`TestHandshake`, `TestR_REPO_033_RealmOnAnotherHostNeedsAnExtraHostsEntry`) |
| The repository's credential goes to the token service only by the hop policy: to the origin and to `extraHosts` entries with `sendCredentials: true`, each one host or a pattern below one domain (`hostpattern.Confined`, else 422 `credential_pattern`); an entry without it is asked anonymously, and `authMode: none` sends none; the credential goes to the service's host and to no redirect target of it, also with `forwardAuthOnRedirect` | [outbound/hop.go](../../internal/outbound/hop.go) `CredentialPolicy` | the credential reaches the hosts the operator named for it and no other (`TestHandshake`) |
| The token goes to the upstream origin only, in place of the credential: not to an `extraHosts` entry (with or without `sendCredentials`), not to a redirect target, not over a downgrade to `http`; a request marked without credentials gets none | [outbound/hop.go](../../internal/outbound/hop.go) `Decorate`, `WithAuthorization` | a registry that redirects to a blob host does not hand the token on (`TestR_REPO_033_HandshakeTokenGoesToTheOriginOnly`, `TestHandshake`) |
| At most 64 KiB of the service's answer is read; a larger one is `502 upstream_error` and nothing is kept | [authenticator.go](../../internal/proxy/authenticator.go) `requestToken` | an upstream cannot make the engine buffer an unbounded answer |
| The `Authorization` value the format returns is non-blank, at most 8 KiB and a valid header field value (`httpguts.ValidHeaderFieldValue`: no control character, no DEL) | `requestToken` | a service cannot inject a header, and cannot cache a token the transport refuses |
| A token lives until 10 s before the lifetime the format read (60 s when it read none), at most one hour; it is cached per replica in the registered cache `proxy_upstream_tokens`, never in PostgreSQL or Valkey. The key is the repository, its configuration version and a digest of the format's key (refused above 1 KiB), the token service (scheme, host, port, path, service) and the credential in effect | `registerTokens`, `tokenKeyOf`; [architecture.md](../spec/architecture.md) R-ARCH-032 | a changed credential, `extraHosts` or URL (a new configuration version), a rotated secret behind a reference (a new credential fingerprint) and another token service never meet the old token; a token service cannot seed another service's entry; the cache is bounded by count and each key by 32 bytes |
| The last challenge of a repository is remembered per configuration version (at most 8 KiB) and handed to the format before a request, so that the credential goes to the registry once and a token is sent with the request | `rememberChallenge`, `preemptive` | a challenge is a hint and never the answer: it is learned only from the origin and after its token was accepted, kept 5 minutes, forgotten when the pre-emptive step fails or its token is refused, and then the request is sent without a token so its own `401` is followed; a hostile or retired challenge costs one request, not the repository; the credential does not go to the registry on every request ([Q-OCI-82](../spec/formats/oci.md)) |
| A rejected token is dropped by comparing its value, and a token the transport refused is dropped | `dropToken` | a request cannot drop the fresh token another stored |
| The request to the token service runs in a goroutine of its own, ended by the engine's shutdown or after 30 s; a caller that leaves gets `503 unavailable` and counts toward no circuit; a panic of the format is the request's failure | `tokenOnce`, `leadToken` | a stuck or panicking format cannot hold a call forever |
| One request to the token service for the concurrent requests of a replica that need the same token | `tokenOnce` | a burst of pulls is one request to the service |
| `authMode: bearer` runs no handshake: the stored secret is the token | `token` | the secret is sent to the origin as it is |
| The upstream test applies the same two checks before its login at the token service: `Allowed` (a foreign realm fails the stage Credential with `token_service_not_allowed` and is not asked) and the hop policy (the credential goes only to the origin or a `sendCredentials` entry, `credential_withheld` otherwise); it sends one scope-less request with the Basic credential, reads at most 64 KiB, keeps no token and shows no body of an accepting answer | [upstream/probe.go](../../internal/proxy/upstream/probe.go) `tokenLogin` (R-REPO-064) | a test reaches no host a pull could not reach; what it tells the caller is [H-971](egress.md#h-971--the-upstream-test-tells-its-caller-whether-a-credential-is-accepted-from-quaders-address) |
| A failure of the token service is the answer of the request and counts toward no circuit; an egress or TLS refusal at its host writes `proxy.egress_denied` or `proxy.tls_untrusted` naming that host and counts `quader_remote_egress_denied_total`; for a mirror's request a `429` is the rate limit of R-REPO-054 | [classify.go](../../internal/proxy/classify.go) `classifyError` | see [H-612](#h-612--a-failing-token-service-is-asked-by-every-request) |

**What an upstream can make Quader send where.** It can name any host on the repository's own list as the token service, so the repository's
credential can be sent to every `extraHosts` entry that has `sendCredentials: true` and to the origin, and to no other host
([H-610](#h-610--a-hostile-upstream-can-direct-the-credential-to-every-sendcredentials-host)). It cannot make Quader send the credential or
the token to a host the repository does not list, to a cleartext address of an `https` upstream, or to the host of a redirect of the token service (also with `forwardAuthOnRedirect`) or of the registry (the token never follows a redirect). The format
builds the token request from the challenge's service and scope, so those strings come from the upstream as well; what the format does with
them is on its own page.

**Presets.** A format's upstream presets ([R-REPO-062](../spec/repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format))
name, for each well-known registry, the hosts a repository of it needs and which of them receives the credential; a create whose URL
is a preset's and that omits `extraHosts` stores that preset's hosts
([Q-REPO-322](../spec/repositories-and-proxy.md#q-repo-322--a-presets-hosts-come-with-its-url)). The presets are the format's code,
checked at registration ([catalog.go](../../internal/formats/catalog/catalog.go) `checkPresets`, `formats.Validate`): each names its
`sendCredentials` hosts explicitly, and only a host of the registry's own operator is one (`auth.docker.io` for Docker Hub, `gitlab.com`
for GitLab). Any other URL stores no host, so a private upstream never gets a credential host it did not ask for. The hosts are copied
into the stored document, not looked up later ([H-970](#h-970--a-presets-credential-host-is-fixed-in-the-repository-when-it-is-created)).

**The installation's registry presets.** An administrator's list of the company's own registries
([R-REPO-076](../spec/repositories-and-proxy.md#r-repo-076--the-installations-registry-presets)) names, per registry, an address and
the further hosts a repository of it needs, each with whether it receives the credential. What it can do and what it cannot:

| Question | Answer | Where |
|---|---|---|
| Who writes it | Only a holder of `repositories:write-config` (`admin`, `repository-admin`) | `setRegistryPresets`, declaration in [api/openapi.yaml](../../api/openapi.yaml) |
| Who reads it | A holder of `repositories:read-config`; for one format, whoever may create a remote repository in a project (its Owner), through `getRepositoryDefaults`. A reader who may create nothing never sees an internal registry's address | [defaults.go](../../internal/repository/defaults.go) |
| Can it carry a credential | No: a preset has four members, and the body is read strictly, so `password`, `authMode` or `username` is `400 malformed_request` before anything is stored | [registry_presets_api.go](../../internal/api/v1/registry_presets_api.go), `TestR_REPO_076_APresetCarriesNoCredential` |
| Where can it send a project's credential | Nowhere by itself. A button puts the address and the hosts into the form; the project member sees them under **Further hosts** and in the line that names every host the credential goes to before the create, and enters the credential. The server applies no installation preset to a create by its URL ([Q-REPO-418](../spec/repositories-and-proxy.md#q-repo-418--a-registry-preset-is-a-value-put-into-the-form-and-nothing-follows-it)) | [upstream-model.ts](../../web/src/app/features/repositories/upstream-model.ts) |
| Does an edit reach existing repositories | No. A repository holds its address and hosts as its own; an administrator who changes or removes a preset changes no stored repository, so a later edit cannot redirect a credential a project entered for another host | `SetRegistryPresets` writes the one row of `registry_presets` |
| Does it widen what its writer can do | No. A holder of `repositories:write-config` can already change any repository's address and hosts directly (R-REPO-011); the preset only proposes the same to the project | |

A wrong `sendCredentials` host in a preset reaches the repositories created from it while it stood, and a corrected preset does not
reach them: the same case as the catalog's presets, under
[H-970](#h-970--a-presets-credential-host-is-fixed-in-the-repository-when-it-is-created).

**Revalidation.** A format that gives its own revalidation request ([revalidate.go](../../internal/proxy/revalidate.go)) has that request
sent like any other (the host check, the hop policy, the handshake on a `401`). A `404` or `410` to it marks the document gone and a `429` or
`5xx` follows the stale rules and the circuit, as for a conditional `GET`; only a `2xx` goes to the format, whose verdict renews the
freshness without a body or makes the engine fetch ([Q-OCI-81](../spec/formats/oci.md#q-oci-81--a-head-that-is-not-a-2xx-is-the-engines-answer-and-a-2xx-that-is-not-unchanged-is-a-get)).

## What this does not cover

- [H-4](../spec/repositories-and-proxy.md#h-4--malicious-content-from-a-legitimate-upstream): verification proves only that the bytes are what the upstream announced; a malicious package of a legitimate upstream is fetched and stored like any other.
- [H-6](../spec/repositories-and-proxy.md#h-6--remote-repositories-reach-private-networks): a remote repository can be pointed at an internal service, whose answers then come back through the cache.
- [H-14](../spec/storage.md#h-14--one-principal-holds-its-share-of-every-replicas-spool-and-many-principals-together-the-whole): the share is per replica, and several callers together can fill a replica's spool.
- [H-11](../spec/storage.md#h-11--object-store-principals-bypass-quaders-authorization-and-integrity-checks): cached artifacts and documents are blobs that a principal of the bucket can read or replace past every check above.
- [H-49](../spec/architecture.md#h-49--write-access-to-valkey-denies-service): a writer on Valkey can hide paths with forged negative entries and delay fetches with held flight locks.
- [H-282](egress.md#h-282--the-upstream-test-tells-its-caller-what-it-sees-of-an-address): the upstream test reports what the probing replica sees of an address.
- [H-484](vulnerability-scanning.md#h-484--a-block-that-arrives-while-a-fetch-is-running-does-not-stop-that-fetch): a block that arrives while a fetch runs does not stop that fetch.
- [H-526](isolation-and-coordination.md#h-526--whoever-can-publish-on-the-valkey-signal-channel-can-hold-a-mirror-back): whoever can publish on the signal channel can keep a mirror's background fetches from running.
- [H-610](#h-610--a-hostile-upstream-can-direct-the-credential-to-every-sendcredentials-host): the upstream names the token service, and the credential goes to any `sendCredentials` host it names.
- [H-611](#h-611--handshake-tokens-sit-in-the-memory-of-a-replica-until-they-expire): a token sits in process memory until it expires.
- [H-612](#h-612--a-failing-token-service-is-asked-by-every-request): a failing token service is asked by every request, and no circuit protects it.
- [H-613](#h-613--one-upstream-can-evict-the-tokens-of-other-repositories-from-a-replicas-cache): the token cache is shared, with no cap per repository.
- [H-970](#h-970--a-presets-credential-host-is-fixed-in-the-repository-when-it-is-created): a preset's credential host is copied into a repository when it is created, and a later correction of the preset does not reach it.
- [H-3574](#h-3574--the-offline-switch-stops-the-remotes-not-the-installations-other-outbound-clients): the global offline switch stops the remotes, not the installation's other outbound clients.
- [H-3610](malware-scanning.md#h-3610--an-artifact-passed-through-is-never-scanned): an artifact passed through is never scanned.
- [H-1110](malware-scanning.md#h-1110--with-the-switch-off-new-content-is-served-before-it-is-scanned): where the malware gate is not
  strict, a fill's first clients get the whole file before it is scanned.
- [H-814](image-scanning.md#h-814--the-first-pull-of-a-remote-image-is-served-before-it-is-scanned): the first pull of a remote image is
  served before it is scanned.
- [H-5117](../spec/formats/go.md#h-5117--a-mod-is-compared-when-it-is-stored-and-at-a-lookup-not-when-it-is-served): a Go remote compares a
  `.mod` with the checksum database when it is stored and at a lookup, not when it is served.
- [H-4120](../spec/formats/rpm.md#h-4120--a-package-is-held-to-its-row-only-once-a-parse-names-it): an RPM package fetched before its
  root's parse is checked against its row only by that parse.
- [H-5022](../spec/formats/rpm.md#h-5022--a-remote-passes-the-sqlite-form-of-the-package-lists-on-without-reading-it): an RPM remote passes the
  SQLite databases some upstreams offer beside their package lists on without reading them; no supported client reads them.
- [H-5063](../spec/formats/rpm.md#h-5063--a-file-whose-upstream-names-only-a-sha-1-checksum-is-held-to-sha-1): an RPM
  file whose upstream names only a SHA-1 checksum is held to SHA-1.
- [H-3611](#h-3611--a-remote-that-passes-through-sends-the-upstream-one-request-per-download): a remote that passes through sends the upstream one request per download.
- [H-4645](../spec/formats/hex.md#h-4645--a-package-served-stale-during-an-outage-is-not-checked-against-a-key-the-upstream-revoked-since): a Hex package served stale while the upstream is down is not checked against a key the upstream revoked since; a change of the settings' keys ends it.
- [H-3920](#h-3920--a-version-the-upstream-deleted-shows-no-mark-until-something-else-fetches-its-document): a version the upstream deleted shows no mark until something else fetches its document.
- [H-5013](#h-5013--a-refused-file-is-fetched-again-after-five-minutes-by-each-replica-for-itself): a file Quader refuses is fetched again after five minutes, by each replica for itself, and a repaired one is seen up to five minutes late.
- [H-5094](#h-5094--a-pace-holds-the-minute-of-the-remotes-that-have-one): a pace holds the minute of the remotes that have one, not the hour.
- [H-5111](#h-5111--parts-of-a-refused-fetch-and-of-a-later-one-can-meet-in-one-client): a client that joins parts of a refused fetch
  with parts of a later one holds bytes of both.
- [H-5217](#h-5217--a-background-run-goes-on-with-what-it-had-read-when-its-upstream-address-changes): a background run goes on with
  what it had read when the upstream address of its remote changes, and the new one is asked for the packages the repository holds.
- [H-5145](../spec/repositories-and-proxy.md#h-5145--the-first-client-of-a-staged-fill-above-the-window-paces-it): the first client of a staged file paces its fetch beyond the
  window (`proxy.staged_fills.read_window`), or from the start where it has none, and holds a fetch slot and the upstream connection
  meanwhile, within its caller's part of the slots.
- [H-5150](../spec/repositories-and-proxy.md#h-5150--a-callers-part-of-the-fetch-slots-is-each-replicas-own): a caller's part of the fetch slots is each
  replica's own, and several callers together fill a repository's share.
- [H-5218](#h-5218--a-file-that-asked-the-old-upstream-is-stored-after-the-upstreams-address-changed): a file that asked the old
  upstream is stored after the address changed.
- [H-5305](#h-5305--a-document-served-unstored-is-held-in-memory): a document served unstored is held in memory.
- [H-5309](#h-5309--what-a-format-answers-from-a-document-that-was-never-stored): what a format answers from a document that was never
  stored.

### H-610 · A hostile upstream can direct the credential to every `sendCredentials` host

Component: the choice of the token service by the upstream's challenge ([authenticator.go](../../internal/proxy/authenticator.go) `token`),
bounded by `Allowed`, the hop policy ([outbound/hop.go](../../internal/outbound/hop.go)) and the rule that a `sendCredentials` pattern
stays below one domain ([Q-REPO-1401](../spec/repositories-and-proxy.md#q-repo-1401--a-pattern-that-receives-the-credential-stays-below-one-domain)).

Subject: the upstream credential of a repository with `authMode: basic` (a `bearer` repository runs no handshake) and the hosts the operator
listed with `sendCredentials: true`.

Live today in the engine, for a remote whose adapter implements the handshake (the OCI format, [oci-remote.md](oci-remote.md)). The upstream's `401` names the realm;
the engine sends the token request there with the repository's credential when the realm is the origin or a `sendCredentials` entry.
A hostile or compromised upstream can therefore make Quader send the credential to any of those hosts, with a path and a query of the
upstream's choosing, as often as it can make Quader ask (once per token). Hosts without `sendCredentials`, and every host not on the list,
get no credential.

What makes it real: an operator who lists more than one `sendCredentials` host for an upstream, one of which is not run by the upstream's
operator, and an upstream that is compromised; or a pattern below a domain where anyone gets a name (a hosting provider's, `*.co.uk`), which the
save does not recognise. Each OCI preset proposes at most one `sendCredentials` host, run by the registry's own
operator: `auth.docker.io` (Docker Hub), `gitlab.com` (GitLab).

### H-611 · Handshake tokens sit in the memory of a replica until they expire

Component: the registered cache `proxy_upstream_tokens` ([authenticator.go](../../internal/proxy/authenticator.go) `registerTokens`).

Subject: the tokens of the repositories' upstream handshakes.

Live today in the engine. A token is an `Authorization` value in a plain string, kept in the process for at most an hour (usually the
lifetime the service named, minus 10 s) and not wiped when it expires or when the cache is flushed; it is in the memory of every replica
that used it. Whoever can read the process memory (a core dump, a debugger, a heap profile exposed by mistake) reads the tokens that are
live, with the rights the repository's credential gave them at the upstream. The credential itself is in the process anyway
([data-and-secret-flow.md](data-and-secret-flow.md#upstream-credentials-of-remote-repositories)); the token adds nothing a holder of the
credential does not have, but it outlives a revocation of the credential at the upstream by its remaining lifetime.

What makes it real: a credential revoked at the upstream and a token issued just before; the token is then valid at the upstream for up to the
rest of its lifetime. A rotation on Quader's side does not reach it: the credential in effect is part of the key, so the old token is unreachable at
once (on a replica within the 10 s a changed secret file takes), and so is the token of an older configuration version after a change; an
unreachable token stays in memory until it expires or the cache evicts it, also one that was stored after the change handler had run.

### H-612 · A failing token service is asked by every request

Component: the handshake outside the circuit ([classify.go](../../internal/proxy/classify.go) `classifyError`, [authenticator.go](../../internal/proxy/authenticator.go) `tokenOnce`).

Subject: the token service's host (for the well-known OCI upstream `auth.docker.io`) and the callers whose requests need a token.

Live today in the engine. A failure of the token service is the answer of the request and counts toward no circuit, because the circuit
describes the registry. Concurrent requests of a replica share one token request, and a failed one answers the requests of the same token
on that replica for 5 s (`tokenFailHold`): the service is asked once per token, replica and 5 s, not by every request. Each window still
holds that one request under a fetch slot for the length of the failure (up to 30 s), the registry still answers each request's attempt
without a token with a `401`, and callers get a `502` per request instead of `503 upstream_assumed_offline`.

What makes it real: an outage or a rate limit of the token service while clients keep pulling, on many replicas or for many scopes (each
scope is a token of its own).

### H-613 · One upstream can evict the tokens of other repositories from a replica's cache

Component: the registered caches `proxy_upstream_tokens` and `proxy_upstream_challenges` ([authenticator.go](../../internal/proxy/authenticator.go)
`registerTokens`).

Subject: the tokens and challenges of every other remote repository on the replica.

Live today in the engine. Each cache is bounded by count (4096 entries, about 33 MiB at the largest entry size, about 65 MiB for both) and
shared by all repositories. The token cache holds one entry per key, and the key holds the scope, which comes from the upstream's requests, and
the token service's path and `service`, which come from its challenge: an upstream whose repository is asked for many distinct scopes (distinct
image names), or one that varies the token service's path or `service` (up to two keys per request), fills `proxy_upstream_tokens` and evicts
the least recently used entries of other repositories. The challenge cache holds one entry per repository and configuration version, so
the eviction applies to the token cache only. The effect is more requests to those repositories' token services, never a wrong token: a
missing token is fetched again.

What makes it real: a repository that is pulled with very many distinct scopes within a token lifetime (a mirror pass over a large registry),
next to repositories whose tokens the replica would otherwise keep. No cap per repository exists.

### H-970 · A preset's credential host is fixed in the repository when it is created

Component: the presets of the catalog (`catalog.Facts.UpstreamPresets`) and the create of
[R-REPO-062](../spec/repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format), which copies a preset's `extraHosts` into the
stored `remote` section.

Subject: the upstream credential of a remote created from a preset with a `sendCredentials` host (GitLab: `gitlab.com`; Docker Hub:
`auth.docker.io`), and the host that receives it.

Live once R-REPO-062 is built. The hosts are the format's knowledge of the registry on the day the format was written. A registry
that moves its token service to another host makes the remote fail closed (`foreign_host_denied`), never send the credential to the
new host; but a preset corrected in a later release does not reach repositories created earlier, which keep the stored hosts, so a
wrong `sendCredentials` host stays until an administrator edits the repository. What makes it real: a preset whose credential host
is not run by the registry's operator, which the table of R-REPO-062 rules out for the presets listed.

The installation's registry presets ([R-REPO-076](../spec/repositories-and-proxy.md#r-repo-076--the-installations-registry-presets))
are the same case: a form copies an administrator's preset into the repository it creates
([Q-REPO-418](../spec/repositories-and-proxy.md#q-repo-418--a-registry-preset-is-a-value-put-into-the-form-and-nothing-follows-it)), so a
`sendCredentials` host the administrator corrects later stays in the repositories made from it until each project edits its own. What
makes it real there: an administrator who names a host that is not the company registry's token service; the project member sees the
host before the create, in the line that names where the credential goes.

### H-2511 · A loop through a hop that drops `Via` ends only at the timeouts

Component: the loop mark of [R-REPO-025](../spec/repositories-and-proxy.md#r-repo-025--remote-request-path)
([hopmark.go](../../internal/hopmark/hopmark.go), [chain.go](../../internal/httpserver/chain.go) `RefuseLoops`,
[flight.go](../../internal/proxy/flight.go) `collapse`).

Subject: the fetch slots and the request slots of the replicas a loop passes, and the client of its first miss.

Live when a remote's `url` leads back to the installation through something that does not pass `Via` on: another repository
manager, a caching proxy that sends its own request, a script. Quader's own hops pass it on; a reverse proxy in front of the
installation that adds its own entry does not hide the mark. Without the mark the inner request joins the outer one's flight on the
same replica, or waits for its lock on another, and the client's miss ends at the remote's `readTimeoutMs`; the detached fetch of
each hop can outlive its client and send the next. What makes it real: a project Owner who configures such a chain, by mistake or
to hold slots, which the repository's capped share bounds ([the fetch slots](#the-fetch-slots)).

### H-2512 · A caller can hand a fetch the mark of the installation it goes to

Component: the marks a client request carries into its context ([chain.go](../../internal/httpserver/chain.go) `RefuseLoops`) and the
flight that sends them on ([roundtripper.go](../../internal/outbound/roundtripper.go)).

Subject: the other callers of the same flight, and the circuit of the remote.

Live today. The marks of the request that leads a flight are passed on, and a mark is a pseudonym, not a proof: a caller who knows the
mark of the installation a remote fetches from (its operator, or a party that sees that installation's requests) can send it in its
own request; when the remote's `url` names a remote of that installation, it answers the fetch `502 upstream_loop`, which every
request joined to the flight gets, and the circuit counts it as a failure of that path, once until a success (Q-REPO-498): opening the
circuit takes `failureThreshold` distinct paths, as for any caller who may populate. A caller who sends the mark of the installation it
calls only has its own fetch refused, before it joins a flight. The caller gains no read and no write.

### H-3574 · The offline switch stops the remotes, not the installation's other outbound clients

Component: `globalOffline` of [wire_keys.go](../../internal/app/wire_keys.go), handed to the proxy engine, the mirror engine and the
upstream test only.

Subject: the installation's outbound requests that are no remote repository's: the advisory sources of the vulnerability scanning
(`vuln_source`), a CI issuer's keys (`ci_provider`), the OIDC discovery and its keys, the signature trust roots.

Live today, for every installation that uses one of them. R-REPO-031 calls the switch the kill switch of upstream traffic; it stops
what remote repositories fetch, not those clients, which keep their own settings. What makes it real: an operator who expects the
switch to cut every connection Quader opens, for example in an incident of the network rather than of a registry; the egress
policy of [egress.md](egress.md) is the place that stops every client. Accepted by the owner on 2026-12-15 ("(a) So lassen").

### H-3611 · A remote that passes through sends the upstream one request per download

Component: the pass-through path of the remote engine ([passthrough.go](../../internal/proxy/passthrough.go) `passArtifact`), which joins no
flight (R-REPO-044).

Subject: the upstream of a remote with `cache.storeArtifacts: false`, and the installation's standing with it. Live from the setting on.
A burst of N clients for one artifact is N upstream requests and N transfers; only the fetch slots (`limits.maxConcurrentFetches`, the
replica's share of [the fetch slots](#the-fetch-slots)) and the download limits of
[usage-and-limits.md](usage-and-limits.md) bound it. What makes it real: a CI fleet that installs one large artifact at once through such a
remote, against an upstream that rate-limits or bills per transfer. A remote that stores keeps the one fetch per cluster of
[one fetch for many requests](#one-fetch-for-many-requests).

### H-3920 · A version the upstream deleted shows no mark until something else fetches its document

Component: the mark of R-REPO-079 ([upstream_versions.go](../../internal/formathost/upstream_versions.go),
[upstream_gone.go](../../internal/packages/upstream_gone.go)), which reads only what the remote fetches anyway (the owner, 2026-12-15;
[Q-REPO-621](../spec/repositories-and-proxy.md#q-repo-621--the-fact-is-read-from-the-documents-a-fill-stores-and-the-upstreams-404-for-a-document)).

Subject: a reader of the packages API or the UI who takes the missing mark as "the upstream still offers this version". Live for every
remote. What makes it real: a takedown upstream (a malicious npm version removed by the registry) while the remote's clients install
from a lock file, which fetches the cached tarball and never the package's document; the mark then appears only when a client, a mirror
pass, a background download or a person's screen of the package or the version
([Q-REPO-625](../spec/repositories-and-proxy.md#q-repo-625--a-screens-read-renews-a-remotes-stale-page-of-the-package-in-the-background))
next fetches the document, and never where nothing does. A format without a `VersionLister` (a dash under **Versions the upstream
offers** in [format-capabilities.md](../developer/format-capabilities.md#mirror-versions-and-the-stored-copy)) never shows it, nor does Maven or Helm for an upstream's 404. The mark is no takedown signal: what stops a malicious version is the
malware gate, the vulnerability block and the delivery rules ([remote-curation.md](remote-curation.md)).

### H-5013 · A refused file is fetched again after five minutes, by each replica for itself

Component: what a replica remembers of its refusals ([refused.go](../../internal/proxy/refused.go), R-REPO-040).

Subject: the upstream of a remote and the installation's standing with it, and a client of a file the upstream has just repaired. Live
for every remote, whenever Quader refuses what the upstream serves.

| Case | What still happens |
|---|---|
| Several replicas | Each learns for itself: n replicas fetch a refused file n times, or 2n where two refusals of the same bytes are needed |
| The file is asked for all day | One fetch more after every 5 minutes, per replica |
| A refusal that needs the same bytes twice, and a transfer longer than 5 minutes | Fetched at every request, since the first refusal is forgotten when the second comes |
| A Go module or a chart's provenance file whose digest the format's own check does not accept | Fetched at every request, since what it is held to may be renewed at any time |
| A manifest refused with `422`; a refusal before the body (an announced length, the head, a media type) | One request each time; no large file is transferred |
| The upstream repaired the file under the same digests, or announces none | A client gets the old refusal for up to 5 minutes; **Retry** on the tab **Downloads**, a changed setting or cleared misses ask at once |
| A format judges a file by a listing beside it, and the listing was renewed after two refusals of the same bytes | The same |

What bounds it: requests at the same time share one fetch, and a refused fetch counts against its caller's upstream requests and uncached
bytes ([usage-and-limits.md](usage-and-limits.md)). What makes it real: a CI fleet that asks for one large refused file, against an upstream
that rate-limits or bills per transfer.

### H-5094 · A pace holds the minute of the remotes that have one

Component: the pace of a remote's upstream requests ([pace.go](../../internal/proxy/pace.go),
[valkey_pace.go](../../internal/cluster/kv/valkey_pace.go), R-REPO-3270).

Subject: the installation's standing with an upstream that limits the requests of one address. Live for every remote: one created on
the host of Chocolatey's preset starts with a pace of 15 ([formats/nuget.md](../spec/formats/nuget.md) R-NUGET-046), any other with none.

| Case | What holds |
|---|---|
| A remote without a pace, also one of the same upstream host beside a paced one | Nothing: it takes no part in the host's turns |
| A remote whose address is changed to the host of a preset with a pace | Nothing by itself: it keeps the pace it has, or none |
| What an upstream allows per hour or per day | The remote's ceilings, where an administrator sets them ([usage-and-limits.md](usage-and-limits.md)); a pace bounds the minute only |
| Remotes of one host with different paces | Each its own value; together the largest |
| Valkey cannot be reached | Each replica its part of the value; a worker that runs a mirror's pass keeps turns of its own |
| Valkey lost its data | The turns start anew |
| Replicas whose clocks differ | A turn moves by as much as they do |

What makes it real: an upstream that turns the whole installation away for a while. Who sets the pace: whoever writes the remote's settings;
for a registry of the project `upstream`, a holder of `repositories:write-config`. Give every remote of such a host a pace.

### H-5111 · Parts of a refused fetch and of a later one can meet in one client

Component: the parts of a file that leave while it arrives ([arriving.go](../../internal/proxy/arriving.go), R-REPO-026, R-REPO-041).

Subject: a client that reads a remote's file in parts, or resumes a cut answer. Live for every remote, for a file that is not held from
its clients. A part that ends before the file's last 64 KiB is complete before the checks. When they refuse the file, Quader stores
nothing and the client keeps the part; a client that joins it with parts of a later fetch holds bytes of both.

| Case | What holds |
|---|---|
| An announced SHA-256 binds the fetch | Every part carries the file's `ETag`, by which a client can ask for parts of one file only (`If-Range`) |
| None is announced, or the policy does not bind it | The parts carry no `ETag`: only a digest the client has from elsewhere tells |
| A strict malware gate, a signature gate or a provisional vulnerability check | No part leaves before the checks |

What makes it real: an upstream whose file is refused and later served with other bytes, and a client that does not check the joined file.
A client that checks it against the file's digest refuses it.

### H-5218 · A file that asked the old upstream is stored after the upstream's address changed

Component: the fill of a remote repository's cache beside an update of `remote.url` (R-REPO-011, R-REPO-041). Subject: the readers of the
repository. Live today, for the files of every format. A document names the address it was asked at and is expired under another one
([Q-REPO-206370](../spec/repositories-and-proxy.md#q-repo-206370--a-cached-document-carries-the-address-it-was-asked-at)); a stored file
has no period and is not asked for again. A download that asked the upstream before the update and ends after it stores its file, and the
repository serves it from then on, as it serves the files stored before the change. What makes it real: a download that is under way in
the moment of the change. What helps: the digest the format's document announces, which a file fetched after the change is held to where
the format has one; for a file already stored, its removal. What would end it: a fill that stores nothing once the address it asked is no
longer the repository's.

### H-5217 · A background run goes on with what it had read when its upstream address changes

Component: the background runs of a remote and the requests for what its repository holds
([background_upstream.go](../../internal/formathost/background_upstream.go), [discovery.go](../../internal/mirror/discovery.go),
[Q-REPO-8400](../spec/repositories-and-proxy.md#q-repo-8400--a-client-of-a-remote-repository-is-built-only-for-the-configuration-version-that-is-stored)).

Subject: the upstream a remote is given, and what the repository stores from it. Live for the background runs of every remote, when
`remote.url` is changed while a run runs, and for every remote whose repository holds packages, after such a change. What a mirror's pass had
read is not carried over: the change ends the pass and clears it (R-REPO-053,
[Q-REPO-131350](../spec/repositories-and-proxy.md#q-repo-131350--another-upstream-address-resets-the-mirrors-state-in-the-save)).

| Case | What holds |
|---|---|
| A step that reads addresses and then asks for them, run as one step | Starts again at the new address |
| Any other step | A request for an address the upstream named fails and its job is retried; a document or a file asked for by its path, and a later request of the same step, go to the new address for what was read at the former |
| The bytes of a file that was fetched in part | Never continued at another address or with another account ([storage.md](../spec/storage.md) R-STOR-118) |
| The names of the packages the repository holds | A full pass of a mirror (R-REPO-051), the first one after the change among them, and any client's read of such a package ask the new address for them, within the patterns and the delivery rules |

What makes it real: an administrator who gives a remote the address of another registry while a run is under way, or gives it to a remote
whose repository holds packages of the former one.

What helps: a new repository for another registry, or delivery rules that name what may be fetched, set before the address is changed.

What would end it: for a run, one that keeps the address it began with and ends when the repository has another; for the held names nothing,
since a held package is kept current by asking for it.

### H-5305 · A document served unstored is held in memory

Component: `unstoredDocument` of [unstored.go](../../internal/proxy/unstored.go) (R-REPO-025, R-STOR-036). Subject: a replica's memory. A
metadata document the object store did not take is read into memory and answered from there, since its spool ends with its fetch (INV-13).
One document holds at most the metadata limit (`proxy.max_metadata_bytes`, 256 MiB by default), once per replica for the requests of one
fetch; each request that reads it is charged its size as for a stored document
([Q-ARCH-1566](../spec/architecture.md#q-arch-1566--what-a-remotes-fetch-reads-counts-against-the-replicas-memory)), so the memory guard
bounds the sum. Live while the object store is unavailable, for documents the upstream serves new or changed, and while it is full, for
documents of which none is stored or the stored one is too old to serve; a stored document is never read this way.

### H-5309 · What a format answers from a document that was never stored

Component: the formats that read a document's rows after the gate. Subject: who reads the answer. While the object store takes nothing,
what only the rows of an unstored document could say is refused as not stored ([Q-REPO-15560](../spec/repositories-and-proxy.md#q-repo-15560--what-a-document-the-object-store-did-not-take-names-is-refused-as-not-stored-and-its-addresses-are-recorded)).
These answers name another cause, and nothing is served by them. Live while the object store is unavailable or full, for a document of
which none is stored; they end once it is stored. Hugging Face's, given twice for the same bytes, is repeated for up to five minutes
([R-CUR-034](../spec/remote-curation.md#r-cur-034--a-failure-says-whose-it-is-and-whether-another-attempt-can-change-it)).

| Format | What is asked | Answer |
|---|---|---|
| Cargo | a `.crate` of an upstream whose `dl` template holds `{sha256-checksum}` (crates.io's does not) | `404` |
| Conan | a file of a revision whose manifest is not stored | `503 unavailable`: the manifest is gone |
| Debian | a package file of a remote with `checksumPolicy: require` whose index is not stored | `502 upstream_digest_missing`: no digest is announced |
| Hugging Face | a file of a commit whose listing is not stored, once the replica no longer holds the listing it read | `502 upstream_failed`: the listing is no longer at hand |
| VS Code extensions | a `.vsix` whose version list is not stored | `503 unavailable`: the list is read again |
| VS Code extensions, virtual | an extension only such a remote member may hold | `502 upstream_failed`: a member could not be read |

Kit check 43 holds the documents, lists and files of every remote format's fixture to the refusal; Conan's and the `.vsix` of VS Code
extensions stand in their fixtures with this number.
