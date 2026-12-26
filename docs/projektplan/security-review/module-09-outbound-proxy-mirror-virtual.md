# Security review · module 9: Outbound requests, proxy, mirror, virtual

Part of the [security review report](../SECURITY_REPORT.md): what 4 rounds of review found in this module at the code of commit
`4cbed434e1`. Static reading only; nothing was built, run or changed. A finding stands as its reviewer wrote it and was not
checked a second time.

## Scope

Scope:
`internal/{outbound,outboundproxies,upstreamurl,hostpattern,proxy,remotecache,fills,cache,mirror,remotecuration,virtual}`,
`internal/api/v1/conntest_stream.go` and what it calls;
`docs/security/{egress,remote-repositories,remote-curation,mirror,upstream-downloads}.md`.
Focus: every outbound request built through the outbound factory (list the bypasses: `http.Client{}`, `http.DefaultClient`,
`http.Get`, `net.Dial`, `tls.Dial` outside tests); the egress policy (check on the resolved address at dial time, IPv4-mapped
IPv6, link-local, metadata addresses, the default); redirects (re-checked per hop, credentials dropped across hosts); behaviour
through an outbound proxy; who may set an upstream URL; connection tests and error messages as an oracle; upstream credentials
(storage, returned, sent to another host); cache keys, negative caching, a reader causing a fill that others are served,
upstream header passthrough; limits on upstream reads; TLS verification and who may switch it off; resolution order of virtual
repositories; URL lists from upstream documents in mirror and curation jobs; header injection into upstream requests.

## Findings

3 Medium · 6 Low · 4 Info.

| ID | Severity | Status | Title |
|---|---|---|---|
| [SR-027](#sr-027) | Medium | Confirmed | Kept `remote.sources` keys stay stored when a write changes `remote.url` |
| [SR-028](#sr-028) | Medium | Confirmed | A remote's `limits.maxMetadataBytes` and `limits.maxArtifactBytes` have no ceiling and replace the system value |
| [SR-029](#sr-029) | Medium | Confirmed | Upstream response headers are stored without a length bound (`ETag`, `Content-Type`, the answered address) |
| [SR-126](#sr-126) | Low | Confirmed | A `sendCredentials` host pattern may be a bare wildcard, so the credential follows any host an upstream names |
| [SR-127](#sr-127) | Low | Confirmed | Outbound proxy keeps its stored password across a change of scheme or port |
| [SR-128](#sr-128) | Low | Confirmed | SSH module sources accept a sign-in key of any type and size and a SHA-1 host-key signature |
| [SR-129](#sr-129) | Low | Suspicion | A failed connection-test stage shows a redirect's `Location` with the values of its query |
| [SR-130](#sr-130) | Low | Confirmed | The automatic claim of a first publish is skipped at 1000 claims and the publish goes on |
| [SR-131](#sr-131) | Low | Confirmed | The shadowing check asks a remote member's upstream for a name the member's delivery rules block |
| [SR-274](#sr-274) | Info | Suspicion | The address policy reads an embedded IPv4 address only from IPv4-mapped and configured NAT64 forms |
| [SR-275](#sr-275) | Info | Confirmed | A remote's client certificate is also offered to an `https://` outbound proxy that asks for one |
| [SR-276](#sr-276) | Info | Confirmed | A proxy's own address is exempt from a remote's private-address refusal also when it is dialled as a target |
| [SR-277](#sr-277) | Info | Confirmed | The blocked-content-type check passes an answer whose `Content-Type` has a malformed parameter |

<a id="sr-027"></a>

### SR-027: Kept `remote.sources` keys stay stored when a write changes `remote.url`

- **Severity / CWE:** Medium / CWE-441
- **Status:** Confirmed (traced: the write rule `remoteWriteRules` -> `credentialMoves.of` -> `checkKeptCredential`
  and `checkDelegatedRemote`; the use path `moduleSourceRequest` -> `withAccess` -> `fetcher.buildRequest` ->
  `Client.AllowedSource` -> `Client.SourceContext`. Not run.)
- **Fixed:** 2026-12-24, by the change "a Terraform remote asks for its stored SSH, S3 and Google keys again when its address or
  the hosts they reach change" (package SRF-KEEP-1; R-REPO-033, R-TF-017, Q-REPO-740, Q-TF-120). For every writer a changed
  `url` asks for all three keys again, another pinned host for the SSH key, and a new further host for the S3 or the Google key
  where that key can go to it. The settings say so at each stored key before the save. The builder's unit tests hold the table.
  What stays is H-3738, a hostile upstream that was given a key, and an SSH host already pinned whose host key changes: it does
  not ask again (read, not tested).
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/repository/delegated.go:57-61` (`remoteWriteRules`), `:81-93` (`credentialMoves.of`),
  `:96-102` (`checkKeptCredential`), `:133-143` (`checkDelegatedRemote`);
  `internal/proxy/upstream/source.go:144-156` (`AllowedSource`), `:187-227` (`SourceContext`), `:236-244`
  (`s3Host`); `internal/formats/terraform/remote_modules.go:414-487` (`moduleSourceRequest`, `withAccess`)
- **Description:** A kept sealed secret (`{"set": true}`) is refused when the write moves where it goes. For the
  upstream's password and sensitive headers "moves" includes `next.URL != stored.URL` (`credentialHostsWiden`).
  The three keys of `remote.sources` follow other flags: the SSH key moves only when `knownHosts` gains a host
  (`knownHostsWiden`), the S3 secret only when an extra host with `sendCredentials` is added (`sendHostsWiden`),
  and the Google service-account key never (`case FieldSourcesGCSKey: return false`). A write that changes only
  `remote.url` therefore keeps all three. Which repository, bucket or object those keys fetch is decided by the
  download answer of the registry at `remote.url`: `withAccess` takes the kind (`sourceS3`, `sourceGCS`, Git over
  SSH) from the location the upstream named, and `SourceContext` then signs with the remote's own key for any
  pinned SSH host, any AWS S3 host or Google's storage hosts. The comment "the service account's tokens go to
  Google's hosts alone and never move" is true of the host and misses that the upstream picks the object.
  `docs/security/egress.md:198` states "No write moves a stored sealed credential to another host"; the host stays,
  the party that directs the credential changes.
- **Trigger condition:** a Terraform remote on which an administrator stored a source key. A project Owner (the
  restricted path) or any holder of `repositories:write-config` who cannot read the sealed key writes the remote
  with another `url` (a registry of their own) and `{"set": true}` for the key; `knownHosts` and the
  `sendCredentials` hosts stay as stored. An S3 or GCS host that is not yet an extra host can be added without
  `sendCredentials`, which no flag counts. Then they ask for a module version of their registry.
- **Impact:** the writer's registry names any repository the SSH key reads on the pinned hosts, any object the
  S3 key reads on AWS, any object the service account reads in Google storage; Quader fetches it with the stored
  key, stores it as a module version and serves it to the writer and every reader of the remote. The key's
  whole reach is read by somebody who was never given the key: the confused deputy the password rule closes.
- **Fix recommendation:** count a changed `url` as a move of every source key, and a new extra host as a move of
  the S3 key and (for `www.googleapis.com`, `storage.googleapis.com`) of the GCS key:
  `m := credentialMoves{..., ssh: urlMoved || knownHostsWiden(..), s3: urlMoved || pathHostsWiden(..),`
  `gcs: urlMoved || pathHostsWiden(..)}` with `urlMoved := stored != nil && next.URL != stored.URL`; let
  `credentialMoves.of` return `m.gcs` for `FieldSourcesGCSKey`; update Q-REPO-503, `docs/security/egress.md:198`
  and `docs/security/terraform.md` with it.
- **Regression test:** `internal/repository`, unit beside the delegated write tests: a stored Terraform remote
  with the three source secrets; an update with another `url` and `{"set": true}` for each, once restricted and
  once unrestricted, answers `422 secret_value_required` at each field. Bytes, milliseconds.
- **Dependencies:** [SR-127](#sr-127) (the same rule
  missed for another secret); Q-REPO-503; H-3738 (`docs/security/terraform.md`) covers a hostile upstream, not a
  writer who replaces the upstream. First reported as SEC-044.

<details>
<summary>The same flaw as module 3 (Authorization core) reported it: "A kept source key of a remote survives a change of the upstream that decides what it fetches"</summary>

The duplicate check's note: Same gap in `credentialMoves` (internal/repository/delegated.go:57-61, :81-93): a changed url moves
none of the three source keys; the kept one is confirmed down to the use path in proxy/upstream/source.go, and takes over only
the `secretKeep` place (secrets_store.go:173-188) and the exact pointers of the regression test
(`/remote/sources/ssh/privateKey`).

- **Severity / CWE:** Low / CWE-441
- **Status:** Suspicion (verified: the rule that asks for a kept credential again looks at the pinned SSH hosts
  and the extra hosts only, and an Owner may change the url; not verified in code: that the remote fetches,
  with the kept key, whatever location the new upstream names, which `docs/security/terraform.md` H-3738
  states and `internal/proxy/upstream/source.go` implements, a file of another module that was not read)
- **Module:** Authorization core
- **Location:** `internal/repository/delegated.go:57-61` (`credentialMoves`), `:83-93` (`of`), `:104-128`
  (`knownHostsWiden`, `sendHostsWiden`), `:133-143` (`checkDelegatedRemote`),
  `internal/repository/secrets_store.go:173-188` (`secretKeep`)
- **Description:** Q-REPO-503 keeps a stored credential only while the places it goes to stay, and an Owner
  may not send an administrator's credential to a host it picks. For the password and the sensitive headers
  a changed `url` asks for the value again. For `remote.sources` (Terraform) `of` answers from
  `knownHostsWiden` (SSH key), `sendHostsWiden` (S3 key) and `false` (service-account key): a changed `url`
  alone moves none of them. But for these keys the upstream is not where the key goes, it is what decides
  which repository, bucket or object the key fetches (H-3738). An Owner who sends the stored document back
  with another `url` and `{"set": true}` for the three keys keeps them and names the upstream itself.
- **Trigger condition:** A remote repository of a format with `SourceAccess` whose source key an administrator
  (or an earlier Owner) stored. A caller with the role Owner of its project, without
  `repositories:write-config`, replaces the document with a `url` of a registry it controls and the keys kept.
- **Impact:** If the fetch path is as H-3738 says: the Owner's upstream names private repositories on the
  pinned SSH hosts, private buckets on AWS or objects of Google's storage that the stored key reads; Quader
  stores them as module versions and the Owner downloads them. The key itself is not disclosed.
- **Fix recommendation:** Treat a changed upstream as a move of every source key for a kept value:

  ```go
  moved := stored != nil && next.URL != stored.URL
  m := credentialMoves{upstream: ..., ssh: moved || knownHostsWiden(...), s3: moved || sendHostsWiden(...),
      gcs: moved}
  ```

  and let `of(FieldSourcesGCSKey)` return `m.gcs`.
- **Regression test:** `internal/repository` (the service test of the delegated rules), milliseconds: a
  Restricted caller's replace that changes `/remote/url` and keeps `/remote/sources/ssh/privateKey` as
  `{"set": true}` answers 422 `secret_value_required` at that pointer; the same for the S3 and the GCS key.
- **Dependencies:** H-3738 (`docs/security/terraform.md:603`), Q-REPO-503

</details>

<a id="sr-028"></a>

### SR-028: A remote's `limits.maxMetadataBytes` and `limits.maxArtifactBytes` have no ceiling and replace the system value

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed for the missing bound and for the reads of a whole document into memory (validation,
  `fetcher.limit`, `fillDocument` and `bytesOf` read). Not verified: how far the spool's budget, the fetch
  slots and the server's memory guard hold a replica below its memory limit; nothing was run.
- **Fixed:** 2026-12-24, with SR-029, by the change "an odd header of an upstream no longer fails a download, and a remote
  cannot raise the installation's document limit" (package SRF-PROXY-1; R-REPO-040, R-ARCH-028, R-CUR-034, Q-REPO-742). The
  smallest of the repository's, the installation's and the format's limit holds for a metadata document, and the refusal names
  which one it was and who raises it; a remote format that declares no limit of its own is refused at the start.
  `limits.maxArtifactBytes` keeps its meaning on purpose, also above the installation's value: OCI, Hugging Face and Ollama
  store 150 GiB there. What bounds a remote's storage is the capacity guard. `limits.maxMetadataBytes` has no field in the UI;
  the sentence sends an Owner to the API.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/repository/validate_remote.go:535-558` (`remoteResolver.limits`),
  `internal/proxy/fetch.go:811-829` (`fetcher.limit`), `internal/proxy/metadata.go:613` (`PrepareFill`), `:639`
  (`io.ReadAll(sp.Reader())` in `fillDocument`), `:450` (`bytesOf`), `:654` (`unstoredDocument`);
  `internal/repository/delegated.go:133-161` (`checkDelegatedRemote`, no rule for `limits`)
- **Description:** The two size limits of a remote are checked only for `>= 1`. `fetcher.limit` takes the
  repository's value in place of `proxy.max_metadata_bytes` (256 MiB) and `proxy.max_artifact_bytes` (10 GiB),
  also when it is larger: the system value is a default, not a ceiling. `limits` is not among the members a
  project Owner may not set. A metadata document is not streamed: after the spool, `PrepareFill` gets the
  document for the format to parse, `fillDocument` then reads the spooled document whole with `io.ReadAll`
  before `keepBytes` decides that anything above an eighth of the cache budget is not kept, and every later read
  of the stored document is `io.ReadAll(io.LimitReader(rc, size+1))`. The only bounds left on one document
  are the spool's budget (disk) and, for some formats, `Request.MaxBytes`.
- **Trigger condition:** a project Owner (or a holder of `repositories:write-config`) saves a remote of a format
  without a `MaxBytes` of its own with `limits.maxMetadataBytes` of many GiB and an upstream of their own that
  answers a metadata path with a document as large as the spool admits and that the format's `PrepareFill`
  accepts; several paths at once multiply it (`limits.maxConcurrentFetches`, up to a quarter of the replica's
  fetches). With the default 256 MiB the same holds in smaller: 64 parallel fetches of one remote.
- **Impact:** memory exhaustion of the `packages` replicas that fetch, by a role that is meant to configure one
  project: restarts and refused requests for every project. With `maxArtifactBytes` the Owner also lifts the
  installation's artifact ceiling for their remote (storage growth; the capacity guard and quotas still apply).
- **Fix recommendation:** make the system values ceilings (`min(repository, system)` in `fetcher.limit`, and a
  422 at the write above them), or reserve values above the system's for `repositories:write-config`
  (`checkDelegatedRemote`). In `fillDocument` check the size before reading:
  `if sp.Size <= int64(e.o.Config.MetadataCacheBytes)/8 { b, _ := io.ReadAll(sp.Reader()); e.keepBytes(..) }`.
- **Regression test:** `internal/repository`, unit: a restricted write with `limits.maxMetadataBytes` above the
  configured system value answers 422 at `/remote/limits/maxMetadataBytes`. `internal/proxy`, unit: a fill of a
  document larger than an eighth of `MetadataCacheBytes` (set to 8 KiB in the test) does not call the bytes cache
  and reads the spool once (a counting reader). Kilobytes, milliseconds.
- **Dependencies:** R-REPO-040; H-1730 (`docs/security/remote-curation.md`) names the same hold for a catalogue
  call only; none

<a id="sr-029"></a>

### SR-029: Upstream response headers are stored without a length bound (`ETag`, `Content-Type`, the answered address)

- **Severity / CWE:** Medium / CWE-770
- **Status:** Confirmed for the missing bound (traced by reading: the transport's literal -> `resp.Header.Get` ->
  the fill statements -> the columns -> the read of the entry on every request). Not verified: the effect on a
  running PostgreSQL and replica (nothing was run), whether the storage quota counts row text (not read), and
  which item listings select `items.media_type` besides the single-item read.
- **Fixed:** 2026-12-24, by the change "an odd header of an upstream no longer fails a download, and a remote cannot raise the
  installation's document limit" (package SRF-PROXY-1; R-ARCH-022, R-REPO-025, R-REPO-029, Q-ARCH-1594, Q-REPO-743). At most 256
  KiB of an answer's head are read; a longer one is refused with 502 `upstream_item_too_large` and the bound
  `upstream_head_bytes`, as Quader's own refusal: not retried, not counted toward the circuit. What is kept of a head is cut in
  one place before anything reads it: an `ETag` above 1 KiB or not ASCII is dropped, a `Content-Type` above 255 bytes keeps its
  type alone, an address above 8 KiB its scheme and host. Run by the builder before the fix: an `ETag` or a `Content-Type` in
  Latin-1, or a very long `Content-Type`, failed the fill with a 500. When an `ETag` is dropped, a cut download starts again
  instead of being continued. Over HTTP/2 a longer head can end as a broken connection, which is retried and counted. Not
  verified: that no real registry sends a head above 256 KiB. What stays: the connection test does not name this bound
  (SRF-HEADSTAGE-1).
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/factory.go:447` (`transport`: the `http.Transport` literal sets no
  `MaxResponseHeaderBytes`); `internal/proxy/metadata.go:540` (`notModified`), `:728`, `:750-761` (`fillLink`),
  `:803-808` (`finalAddress`), `:858` (`enterAliases`); `internal/proxy/artifact.go:525` (`artifact`:
  `MediaType: resp.Header.Get("Content-Type")`), `:781` (`artifactEntry`); `internal/proxy/resume.go:284-285`
  (the facts of a staged fill); `internal/meta/postgres/migrations/00014_remote_proxy.sql:38-39`
  (`upstream_url text`, `upstream_etag text`), `00002_storage_core.sql:73`, `:82` (`items.media_type text`,
  `items.upstream_url text`); `internal/meta/postgres/queries/proxy.sql:31` (`ProxyEntryGet` returns
  `upstream_etag`); `internal/api/edge/content.go:90` (the item's media type as the answer's `Content-Type`)
- **Description:** Every body an upstream sends is read behind a limit (round 1 lists those bounds and called
  them sound; they hold, but they are bounds of bodies only). The response head has none of Quader's own: no
  client of the factory sets `MaxResponseHeaderBytes`, so Go's default of 10 MiB per answer applies
  (`net/http/transport.go:337-340`, the same for HTTP/2). From that head the engine copies three values into
  rows as they came: the `ETag` into `remote_cache_entries.upstream_etag` (a fill, a 304's renewal, an alias, an
  artifact's entry), the raw `Content-Type` of an artifact into `items.media_type`, and the address the answer
  came from after redirects (`finalAddress`, query values cut, names and path kept) into `upstream_url` of the
  entry and of the item, the stage's facts and the `artifact.cached` event. None of the columns has a `CHECK`
  on its length (only `remote_cache_entries.media_type` has one, 255), and no code cuts or refuses a long
  value. A stored `ETag` is then read with the entry on every request of the path (`getEntry` ->
  `ProxyEntryGet`) and sent back as `If-None-Match` or `If-Range`; a stored media type is written as the
  `Content-Type` of every download of the item.
- **Trigger condition:** whoever answers for an upstream: a hostile or compromised registry, an on-path party
  of an `http://` upstream, or a project Owner who points a remote at a server of their own (the delegated
  write, `checkDelegatedRemote`). The server answers small documents or files with header values of megabytes
  (an `ETag`, a `Content-Type`, a redirect to a long address). Any caller who may fill the cache asks for the
  paths; afterwards any reader's request of a stored path reads the row.
- **Impact:** resource exhaustion outside the bounds the product has for upstream data: up to about 10 MiB of
  row text per cached path, in PostgreSQL, the audit trail and the stage rows, for a body of one byte (the
  size limits, the spool's budget and the fetch slots count bodies); each cache hit of such a document loads
  the megabytes from the database into the replica although the document is tiny, so cheap reads of one
  remote load the shared database and the `packages` replicas of every project; a download of such an item
  answers with a header of megabytes, which clients and proxies in front refuse.
- **Fix recommendation:** bound the head at the transport and the values where they are taken. In `transport`:
  `tr.MaxResponseHeaderBytes = 256 << 10` (configurable; a registry's head is a few KiB). In the engine one
  helper for what is stored: an `ETag` above 1 KiB is stored as "" (the document is then fetched whole, never
  conditionally), an artifact's media type is `mediaType(...)` cut to 255 as the documents' is, an address
  above 8 KiB fails the fetch as `upstream_invalid`. Add `CHECK (length(...) <= n)` to `upstream_etag`,
  `upstream_url` and `items.media_type`, `items.upstream_url` so a miss fails closed.
- **Regression test:** `internal/outbound`, unit with `httptest`: a stub whose answer carries a 1 MiB header
  fails the request with the transport's header-limit error. `internal/proxy`, unit with `proxytest`: a
  document answered with an `ETag` of 64 KiB is stored with an empty validator and its next refresh sends no
  `If-None-Match`; an artifact answered with `Content-Type: text/plain; x=<64 KiB>` is stored as `text/plain`.
  Kilobytes, milliseconds.
- **Dependencies:** [SR-028](#sr-028) (the same class: a bound a delegated writer's upstream is not held to);
  R-REPO-040, R-ARCH-028; none of the `H-` gaps names it

<a id="sr-126"></a>

### SR-126: A `sendCredentials` host pattern may be a bare wildcard, so the credential follows any host an upstream names

- **Severity / CWE:** Low / CWE-183
- **Status:** Confirmed (validation and the match read: `hostpattern.Check` admits a lone `*` and `*.<tld>`,
  `outbound.HostIn` matches with `path.Match`, whose `*` also spans dots; no rule ties `sendCredentials` to a
  pattern's width for a typed, sealed secret. Not run.)
- **Fixed:** 2026-12-25, by the change "an upstream's credential, a proxy's password and the assistant's key no longer reach a
  receiver they were not given for" (package SRL-CREDHOST-1; R-REPO-024, R-REPO-033, Q-REPO-1401). A further host that receives
  the credential is one host or a pattern below one domain; `*` or `*.com` is `422` at the entry, in a repository and in a
  registry preset. Unit tests hold it. A pattern below a public suffix of two labels still passes, which
  [remote-repositories.md](../../security/remote-repositories.md) says.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/repository/validate_remote.go:210-230` (`remoteResolver.url`),
  `internal/hostpattern/hostpattern.go` (`Check`), `internal/outbound/hop.go:52-60` (`HostIn`,
  `CredentialPolicy.hostAllowed`), `internal/proxy/upstream/client.go:104` (`Client.Allowed`)
- **Description:** An `extraHosts` entry is checked only for the pattern's characters. With `sendCredentials: true` a
  pattern `*`, `*.com` or `*.io` is stored as given. The same list is the host rule of `Client.Allowed` and the
  credential rule of `CredentialPolicy`: every https host that matches is a host the upstream's documents, its
  token realm (`WWW-Authenticate`) and its redirects may name, and the repository's credential is sent there on
  the first hop. Only a `secretRef` is bound to a domain (`ref.BindsPattern`); a typed secret has no such bound.
  The documented gap H-610 ("the credential goes to any `sendCredentials` host it names") assumes a short list;
  with a wildcard the list is the internet.
- **Trigger condition:** a holder of `repositories:write-config`, or a project Owner who types the secret, saves a
  remote whose `extraHosts` holds a wildcard entry with `sendCredentials: true` (a convenience entry, a typo such
  as `*` for `*.example.com`). After that a hostile or compromised upstream, or anything that can answer for it,
  names a token service or a redirect on a host of its own.
- **Impact:** the upstream account's password or token reaches a host the writer never meant; the write itself
  looks valid and no warning is given (plain http upstreams get one, this does not).
- **Fix recommendation:** refuse `sendCredentials: true` on a pattern whose wildcard is not confined below a
  registrable domain: at least two literal labels after the last wildcard and no `*`/`?` in them, and never a
  lone `*`. Sketch:
  `if h.SendCredentials && !hostpattern.Confined(p) { v.add(".../pattern", ReasonCredentialHost, ...) }`.
  Hosts without `sendCredentials` may stay wide.
- **Regression test:** `internal/repository`, unit: validate a remote with `extraHosts`
  `[{pattern:"*",sendCredentials:true}]`, `*.com` and `*.example.com`; the first two answer 422 at
  `/remote/extraHosts/0/pattern`, the third is stored. Bytes, milliseconds.
- **Dependencies:** H-610 (`docs/security/remote-repositories.md`); R-REPO-024, R-REPO-033

<a id="sr-127"></a>

### SR-127: Outbound proxy keeps its stored password across a change of scheme or port

- **Severity / CWE:** Low / CWE-522
- **Status:** Confirmed (read `Store.Update` -> `patched` -> `resolve` -> `checkPassword`; the choice is written
  down in Q-REPO-572 as "a port or scheme change keeps it". Not run.)
- **Fixed:** 2026-12-25, by the same change as SR-126 (package SRL-CREDHOST-1; R-REPO-037, Q-REPO-572 amended). A stored
  password is kept only while the proxy's scheme, host and port stay; otherwise the save and the connection test ask for it
  again. Unit tests hold it.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outboundproxies/proxies.go:209-213` (`checkPassword`),
  `internal/outboundproxies/store.go:178-266` (`Store.Update`, `patched`)
- **Description:** A merge patch that changes `proxyUrl` and leaves `password` out keeps the sealed password
  unless the hostname differs (`strings.EqualFold(old.Hostname(), u.Hostname())`). Two changes pass that send the
  password somewhere it was not given for: `https://proxy:3128` to `http://proxy:3128` (the password then
  crosses the network in clear as `Proxy-Authorization: Basic`, the condition of H-3534, without having been
  typed for it), and another port of the same host (another listener, possibly another tenant of a shared
  host). The rule for an upstream's secret is stricter: any change of `remote.url` asks for the secret again
  (`credentialHostsWiden`, Q-REPO-503).
- **Trigger condition:** a holder of `settings:write` who cannot read the stored password patches the proxy's
  URL to plain http or to a port where a listener of their own (or an observer on the path) waits; the next
  request of any replica through the proxy carries the password.
- **Impact:** disclosure of the proxy account's password to an on-path observer or to another service of the
  same host, by a writer who was never shown it. Bounded by the role needed and by the audit of the change.
- **Fix recommendation:** compare scheme, host and effective port, as the origin rule of upstream secrets does:
  `if old.Scheme != u.Scheme || !strings.EqualFold(old.Host, u.Host) { f.add("/password", ReasonValueNeeded, ...) }`
  (with the default port made explicit). At least refuse the kept password on https to http.
- **Regression test:** `internal/outboundproxies`, unit beside the existing host case: a proxy with a sealed
  password, patch `proxyUrl` to the same host with scheme http, then with another port; both answer
  `secret_value_required` at `/password`. Bytes, milliseconds.
- **Dependencies:** Q-REPO-572, Q-REPO-503; H-3534 (`docs/security/egress.md`)

<a id="sr-128"></a>

### SR-128: SSH module sources accept a sign-in key of any type and size and a SHA-1 host-key signature

- **Severity / CWE:** Low / CWE-327
- **Status:** Confirmed in code (the key check and the algorithm list read). Not verified: which key types the
  vendored `golang.org/x/crypto/ssh` still parses (DSA), and whether a later check narrows the key.
- **Fixed:** 2026-12-25, by the change "module sources over SSH no longer accept or make RSA signatures with SHA-1, and an RSA
  sign-in key shorter than 2048 bits is refused" (package SRL-SSH-1; R-TF-017, Q-TF-790). A host that offers SHA-1 only answers
  `502` with a sentence that says so. The length of the host's own pinned key is not judged: its server owns it. Unit tests hold
  it.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/ssh.go:233-254` (`hostKeyAlgorithms`), `internal/outbound/ssh.go:78-84`
  (`sshTransport.RoundTrip`), `internal/repository/remote_sources.go:147-160` (`checkSSHKey`)
- **Description:** Policy finding (the owner's rule: no RSA where the ecosystem does not force it). `checkSSHKey`
  takes whatever `ssh.ParsePrivateKey` reads: an RSA key of any modulus size is stored as the remote's sign-in
  key. For a pinned RSA host key the client offers `rsa-sha2-512`, `rsa-sha2-256` and also `ssh-rsa`, the
  RSA signature over SHA-1, so a server (or whoever answers for it) may prove the pinned key with a SHA-1
  signature of the exchange hash. Git hosts that matter accept Ed25519 keys and `rsa-sha2-*`; neither the weak
  key nor the SHA-1 signature is forced.
- **Trigger condition:** a holder of `repositories:write-config` (or an Owner) stores a short RSA key, or pins an
  RSA host key in `remote.sources.ssh.knownHosts`; a Terraform module source then goes over `ssh://`.
- **Impact:** no practical break known today; the host's authentication and the sign-in rest on an algorithm
  the policy excludes, and a 1024-bit sign-in key is accepted without a word.
- **Fix recommendation:** drop `ssh.KeyAlgoRSA` from `hostKeyAlgorithms`; in `checkSSHKey` accept Ed25519 and
  ECDSA, and RSA only from 3072 bits with a warning on the write (or refuse RSA outright, pre-alpha).
- **Regression test:** `internal/outbound`, unit: `hostKeyAlgorithms` of a pinned RSA key holds no `ssh-rsa`;
  `internal/repository`, unit: `checkSSHKey` refuses a generated 1024-bit RSA key. Milliseconds (generate the key
  once in the test, or keep a throwaway test key in testdata).
- **Dependencies:** Q-TF-105; none

<a id="sr-129"></a>

### SR-129: A failed connection-test stage shows a redirect's `Location` with the values of its query

- **Severity / CWE:** Low / CWE-598
- **Status:** Suspicion (verified: `probe.answered` records every hop's response head through `headFacts`,
  `sensitiveHeader` does not name `Location`, `exchangeOf` replaces only the test's own secrets; the request URL
  is shown "without the values of its query". Not verified: that a stage which ends on a refused redirect hands
  this exchange to the API answer unchanged; no run.)
- **Fixed:** 2026-12-25, by the change "a failed connection test no longer shows the signed values of an address the server
  redirected to" (package SRL-CONNTEST-1; R-OPS-013, R-UI-288, Q-OPS-1230). The flaw was there: the builder's test failed for
  this reason before the fix. The head, the body and the error's sentence keep the host, the path and the names of the query,
  and every value reads `[REDACTED]`; a redirect's own body is not shown. A unit test holds it. What an endpoint echoes in
  another form stays the "live, unlikely" point of [egress.md](../../security/egress.md).
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/probe.go:203-213` (`probe.answered`), `internal/outbound/probe.go:244-276`
  (`sensitiveHeader`, `headFacts`), `internal/outbound/conntest.go:327-343` (`exchangeOf`)
- **Description:** The exchange of a failed stage cuts the query values of the request's URL, because a signed
  URL's query is a credential. The answer's headers are copied whole except those `sensitiveHeader` names.
  When the last answer of a stage is a 3xx whose target `CheckRedirect` refuses (https to http, the hop limit, a
  request whose credential is in its body, a same-host rule), the exchange is that 3xx, and its `Location`
  stands in the head with every query value: a pre-signed storage URL the upstream issued to the account of the
  stored credential. H-3925 names only echoes of the test's own secret.
- **Trigger condition:** a project Owner or a holder of `repositories:write-config` runs the upstream test of a
  repository whose stored credential they cannot read, against an upstream that answers with a signed redirect
  the client does not follow.
- **Impact:** a short-lived capability made with the stored account is shown to a caller who may test but not
  read the credential. Bounded: the same caller reads artifacts through the repository anyway; the URL may
  reach objects outside the repository's paths only where the upstream signs such.
- **Fix recommendation:** in `headFacts` pass `Location`, `Content-Location`, `Link` and `Refresh` values through
  the same cut the request URL gets (keep scheme, host, path and the query's names).
- **Regression test:** `internal/outbound`, unit with `httptest`: an https stub answers 302 to an `http://` URL
  with a query; the failed stage's exchange holds the `Location` path and no query value. Bytes, milliseconds.
- **Dependencies:** H-3925, H-282 (`docs/security/egress.md`)

<a id="sr-130"></a>

### SR-130: The automatic claim of a first publish is skipped at 1000 claims and the publish goes on

- **Severity / CWE:** Low / CWE-693
- **Status:** Confirmed (`decideAutoClaim` read; the behaviour is the decision Q-REPO-106 of the spec, option (a),
  "decided by the development agent", with the cost named there; it has no H-id under `docs/security`.
  Not traced: how each format's merge treats a name that has a local version and no claim.)
- **Fixed:** 2026-12-24, by the change "a repository keeps protecting newly published names against a public package of the same
  name beyond its first thousand, and says so when it no longer can" (package SRL-AUTOCLAIM-1; R-REPO-023, R-REPO-061,
  Q-REPO-747). Automatic claims are counted apart from the ones made by hand, 10,000 to a repository, so a claim by hand is
  never refused because of them, and at that number the section **Names** says that new names are no longer claimed and what
  protects them. Its builder measured the claim index of a full repository at 27 ms to load and the first publish's read beside
  10,000 claims at 3 ms. What stays is H-5045: a name first published at that bound is not claimed.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/repository/routing.go:1059-1061` (`decideAutoClaim`), `:832-842` (`AutoClaimLimit`);
  `internal/repository/claims.go:36-37` (`MaxClaims`)
- **Description:** The first publish of a name into a local repository writes an exact claim, which keeps the
  remote members of every virtual repository that contains it from serving that name. When the repository holds
  `MaxClaims` (1000) claims, manual and automatic together, `decideAutoClaim` answers `AutoClaimLimit`: no claim
  is written, the publish commits, and only the audit event says `autoClaim: limit`. Nothing warns the
  publisher or the repository's owner, and no screen state was found for it (grep for `AutoClaimLimit`: the
  constant and this return only).
- **Trigger condition:** a local repository with 1000 claims that is a member of a virtual repository with a
  remote member; any publisher deploys a new name. Reached by ordinary use: one automatic claim per unscoped
  package.
- **Impact:** from the 1001st name on, the dependency-confusion guard is the resolution order alone. Where a
  format merges the members' versions, a higher version of the same name at the upstream is offered beside the
  private one, for exactly the installations with the most private packages, and without a sign.
- **Fix recommendation:** do not count automatic exact claims against `MaxClaims` (bound them by the number of
  package rows instead), or refuse the publish at the limit unless a claim covers the name (option (c) of
  Q-REPO-106), or at least return a warning with the publish and show the state on the repository.
- **Regression test:** `internal/repository`, unit on `decideAutoClaim`: a state with `MaxClaims` patterns and a
  new name answers a created claim or a refusal, never `AutoClaimLimit` without a warning. Microseconds (the
  patterns are built in memory).
- **Dependencies:** Q-REPO-106, R-REPO-023; H-10 (`docs/spec/repositories-and-proxy.md`). First reported as
  SEC-046.

<a id="sr-131"></a>

### SR-131: The shadowing check asks a remote member's upstream for a name the member's delivery rules block

- **Severity / CWE:** Low / CWE-200
- **Status:** Confirmed (traced by reading: `resolver.shadowCheck` -> `Resolver.ShadowCheck` ->
  `Routing.ExposureSet` -> `routeOf` -> `Resolver.serves` -> `vremotes.Probe` -> `Engine.Probe` ->
  `probeDocument`; the rule side: `memberUndelivered`, `Routing.KeepsAway`. Not run. Not verified: which formats
  answer through `Names.ServesName` instead of a probe, and what that path sends.)
- **Fixed:** 2026-12-25, by the change "publishing a new package no longer tells a remote's upstream a name that the remote's
  rules block" (package SRL-PUBLISHPROBE-1; R-CUR-002, R-REPO-048, Q-REPO-1440). A remote member whose rules do not deliver the
  name counts as not serving it, and its upstream is not asked, at a first publish and at a change of the configuration. A unit
  test holds it. A block that is lifted later asks nothing, as H-10 says.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/formathost/virtual_remotes.go:243-265` (`vremotes.Probe`), `:87-117` (`request`),
  `:122-140` (`memberUndelivered`); `internal/virtual/shadow.go:207-260` (`Resolver.serves`), `:86-200`
  (`ShadowCheck`); `internal/repository/routing.go:786-820` (`ExposureSet`), `:202-262` (`routeOf`), `:390-395`
  (`admits`); `internal/proxy/probe.go:32-65` (`Engine.Probe`); for comparison
  `internal/repository/withheld.go:20-44` (`KeepsAway`)
- **Description:** A remote repository has no include and exclude patterns any more; a `section` or `package`
  rule with `block` (or the mode `onlyAllowed` without an allow) says what an exclude pattern said (R-CUR-002).
  The exposure set of the shadowing check is still built by `routeOf`, which drops a member by its patterns
  (`admits`), a pin rule and the claims; for a remote member `admits` has nothing left to read, and neither
  `ExposureSet` nor `Resolver.serves` asks the member's delivery rules. `vremotes.Probe` does build the request
  that carries the rules' refusal (`request` sets `Undelivered: memberUndelivered(...)`), but then calls
  `v.o.Engine.Probe(ctx, rq.Remote, rc.Path, rq.Adapter)`, which takes only the remote, the path and the adapter:
  the refusal is dropped, and `Engine.Probe` sends the GET of the package document with the remote's client and
  credential. The read path through the same virtual repository counts the same member as a miss without asking
  its upstream (step 5a, `memberUndelivered`), and the search guard withholds the same name
  (`Routing.KeepsAway`: "the delivery rules of a remote member keep it away"). So the one request that still
  carries a blocked name to the upstream is the probe of a first publish. R-CUR-002 states "a remote never asks
  its upstream for a name that its rules do not deliver, on a client's request", and
  `docs/security/remote-curation.md:38-40` states that "an internal name a block protects is not sent upstream".
  `docs/spec/repositories-and-proxy.md:2086-2087` says that a remote's delivery rules "are no part of the
  exposure set (as at a publish)": that the member counts is decided; that its upstream is told the name is
  written down nowhere, and no `H-` gap holds it (H-1720 covers searches only).
- **Trigger condition:** a local repository and a remote repository are members of one virtual repository of
  the same format; the remote blocks the internal names (for example a `section` rule with `block` over the
  organisation's namespace) and no claim of the local repository covers them. Any holder of `deploy` publishes a
  name the local repository holds no version of. No special input is needed: the ordinary first publish is the
  trigger, once per new name (the automatic claim covers the name afterwards).
- **Impact:** the upstream's operator learns each new internal package name at its first publish, from the
  installation's address and under the remote's account: the information the block was configured to keep in
  (the reconnaissance step of a dependency-confusion attack). Second, fail closed and no gain for an attacker:
  a member that delivers the name to nobody still counts as serving it, so a `deploy` holder without `manage`
  is refused with `shadows_remote_package`, or with `shadow_check_unavailable` while that upstream is down.
- **Fix recommendation:** decide the rules before the probe and send nothing for a name they do not deliver.
  In `Resolver.serves`, after the stored-state read and before `Remotes.Probe`:
  `kept, err := r.o.Router.KeepsAway(ctx, &x.Virtual, x.Remote, name)`, an error answers `Undetermined`,
  `if kept { return shadowResult{outcome: NotServed} }`
  (the stored-state answer stays, so what the cache holds still counts). If the owner wants a blocked member to
  keep counting, answer `Undetermined` there instead; either way no request leaves. State the choice in
  R-REPO-048 and in `docs/security/remote-curation.md` beside the search guard.
- **Regression test:** `internal/virtual`, unit, with the fakes of `virtualtest` (no upstream, bytes,
  milliseconds): a virtual repository with a local member and a remote member whose rule set blocks the name,
  nothing stored; `ShadowCheck` for that name must not call the fake `Remotes.Probe` (a counter stays 0). A
  second case with a rule set that delivers the name: the probe is called once.
- **Dependencies:** R-REPO-048, R-CUR-002, R-CUR-003, Q-CUR-278; H-1720 (the same disclosure for searches);
  H-10 (what the shadowing check allows or cannot see); or `none` among the findings of rounds 1 and 2

<a id="sr-274"></a>

### SR-274: The address policy reads an embedded IPv4 address only from IPv4-mapped and configured NAT64 forms

- **Severity / CWE:** Info / CWE-918
- **Status:** Suspicion (verified: `check` unmaps `::ffff:a.b.c.d`, refuses zones, reads the last 32 bits of the
  `nat64_prefixes`, and the default deny list holds `::/96`. Not verified: that a pod network routes any of the
  forms below; without a tunnel or translator the kernel has no route and the dial fails.)
- **Fixed:** 2026-12-25, by the same change as SR-275 (package SRI-OUTBOUND-1; R-REPO-038, Q-REPO-10). The default deny list
  holds `2002::/16`, `2001::/32` and `::ffff:0:0:0/96` too, and an address of `64:ff9b:1::/48` is refused while no listed prefix
  of `nat64_prefixes` holds it. Unit tests hold it. Whether a cluster routes one of these forms was not checked.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/policy.go:64-89` (`addressPolicy.check`), `internal/outbound/policy.go:109-140`
  (`privatePrefixes`, `checkPrivate`), `internal/config/outbound.go:108-112` (defaults)
- **Description:** Other IPv6 forms that carry an IPv4 address are judged as plain IPv6 and pass: 6to4
  `2002::/16` (bits 16 to 47), Teredo `2001::/32`, IPv4-translated `::ffff:0:0:0/96`, the local-use NAT64
  prefix `64:ff9b:1::/48` (an operator must list each /96 of it by hand). On a node with a 6to4 or SIIT
  interface, a name that resolves to such an address reaches a denied IPv4 address (loopback, link-local, the
  metadata addresses) and, for a remote with `privateAddresses` off, a private one. Beside H-78, which names only
  NAT64 prefixes shorter than /96.
- **Trigger condition:** whoever may set an upstream URL (Owner upward) plus a DNS name under their control, on a
  cluster whose nodes translate or tunnel one of these forms. Dormant on a cluster without them.
- **Impact:** the egress deny list and the private-address refusal are passed for the embedded address.
- **Fix recommendation:** add `2002::/16`, `2001::/32`, `::ffff:0:0:0/96` and `64:ff9b:1::/48` to the default
  `deny_cidrs` (an operator who needs one allows it), or extract and check the embedded address as for NAT64.
- **Regression test:** `internal/outbound`, table test of `addressPolicy.check` with the default configuration:
  one address of each form embedding `169.254.169.254` is refused. Microseconds.
- **Dependencies:** H-78, H-6 (`docs/security/egress.md`)

<a id="sr-275"></a>

### SR-275: A remote's client certificate is also offered to an `https://` outbound proxy that asks for one

- **Severity / CWE:** Info / CWE-295
- **Status:** Confirmed by reading (Quader's transport and Go 1.27.5 `net/http/transport.go:1781-1790`,
  `:1920-1934`: the handshake with an https proxy is `addTLS` with a clone of `TLSClientConfig`, the same
  configuration the target's handshake uses). Not run against a proxy that requests a certificate.
- **Fixed:** 2026-12-25, by the change "a remote's client certificate is no longer offered to an https outbound proxy, and the
  proxy's own address is no longer reachable as a target" (package SRI-OUTBOUND-1; R-REPO-034, Q-REPO-2270). Quader makes the
  TLS connection to an https proxy itself, with a configuration that holds no client certificate. A unit test holds it, with a
  proxy and an upstream in process. A proxy that insists on a certificate cannot be used, and a connection test shows that as
  the proxy's failure.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/factory.go:457-484` (`transport`: `TLSClientConfig`, `presentingFirstFit`,
  `namedCertGetter`), `internal/outbound/certificates.go:57-70` (`namedCertGetter`), `:88-101`
  (`certChoice.presents`), `internal/outbound/roundtripper.go:67-70`
- **Description:** `certChoice.presents` decides by the request's target (the hop policy and the certificate's
  host patterns) which of the two pools a request uses. In the pool that presents, `GetClientCertificate`
  answers every handshake of the transport. Behind an `https://` outbound proxy the first handshake of a
  connection is the proxy's, not the target's: a proxy that sends a certificate request receives the named
  certificate and a handshake signature made with its key, although the proxy's host is not among the
  certificate's hosts (Q-REPO-593) and `noteCertificate` then reports the subject as presented to the target.
- **Trigger condition:** a remote with `clientCertificate`, an `https://` outbound proxy (named, default or
  from the environment) that requests a client certificate, and a request to a host the certificate names.
- **Impact:** the proxy learns the certificate chain and that the key signs for it; it gets no key and nothing
  it can replay to the upstream. A deviation from the rule "only to the hosts stored with the certificate".
- **Fix recommendation:** give the handshake of a proxy no certificate: in the getters compare the peer with the
  target, e.g. carry the target's host in the request context and return `new(tls.Certificate)` when
  `info.Context()` names a proxy hop, or build the proxy connection in `DialTLSContext`-style code with a
  configuration that has no getter.
- **Regression test:** `internal/outbound`, unit: a TLS listener that answers CONNECT with
  `ClientAuth: tls.RequestClientCert` records the peer certificates of its own handshake; a client with
  `WithClientCertificate` and that proxy sends one request; the proxy saw none. Bytes, milliseconds.
- **Dependencies:** Q-REPO-593, Q-REPO-594. First reported as SEC-048.

<a id="sr-276"></a>

### SR-276: A proxy's own address is exempt from a remote's private-address refusal also when it is dialled as a target

- **Severity / CWE:** Info / CWE-918
- **Status:** Confirmed (the dial path read, and the step the earlier run left open: `checkBypass` has no rule
  that keeps a bypass pattern from matching the proxy's own host). Not run.
- **Fixed:** 2026-12-25, by the same change as SR-275 (package SRI-OUTBOUND-1; R-REPO-037, Q-REPO-2270): the exemption belongs
  to the connection to the proxy a request takes and no longer to its address, so the same address as a target is refused. A
  proxy from the environment on a private address works for such a remote now. Unit tests hold it.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/outbound/factory.go:429-446` (`transport`: `seen`, `toProxy`, `dial`),
  `internal/outbound/proxies.go:166-183` (`proxyAddrs`), `:228-239` (`use`),
  `internal/outboundproxies/proxies.go:221-240` (`checkBypass`)
- **Description:** A client built with `WithoutPrivateAddresses` keeps the set of proxy addresses its selector
  handed out, as `host:port` strings, and dials any address of that set with the dialer that has no
  private-range check. The exemption is by the address string, not by the role of the connection. A request
  whose target is the same `host:port` and whose host a bypass pattern of the proxy matches is sent directly,
  and `dial` finds the string in the set: the private-range refusal is skipped for a target. The set is filled
  by any earlier proxied request of the same client, for example the first hop of a redirect chain.
- **Trigger condition:** a generic remote with `privateAddresses` off (an Owner's default), a proxy on a private
  address, an administrator's bypass pattern that also matches the proxy's host (`*.corp.example` with the
  proxy at `egress.corp.example`), and a URL or redirect that names the proxy's `host:port`.
- **Impact:** an origin-form request reaches the proxy's own port and its answer is read through the remote:
  the proxy's error page or a management page it serves there. Nothing else on the private range is reached.
- **Fix recommendation:** mark the proxy dial instead of matching strings: let `checkedProxy` set a context
  value when it returns a proxy and have `dial` take `toProxy` only then; or refuse at the write a bypass
  pattern that matches the proxy's own host.
- **Regression test:** `internal/outbound`, unit with the test resolver: a client with
  `WithoutPrivateAddresses` and a proxy on `10.0.0.5:3128` whose bypass list matches its host; after one proxied
  request a direct request to `http://<proxy host>:3128/` fails with `ErrEgressDenied`. Milliseconds.
- **Dependencies:** R-GENERIC-033; H-6. First reported as SEC-049.

<a id="sr-277"></a>

### SR-277: The blocked-content-type check passes an answer whose `Content-Type` has a malformed parameter

- **Severity / CWE:** Info / CWE-20
- **Status:** Confirmed (the function read; `mime.ParseMediaType` returns the media type together with
  `ErrInvalidMediaParameter`, Go 1.27.5 `mime/mediatype.go:98-110`). Not run.
- **Fixed:** 2026-12-24, with SR-029, by the change "an odd header of an upstream no longer fails a download, and a remote
  cannot raise the installation's document limit" (package SRF-PROXY-1; R-REPO-042, Q-REPO-743): the type counts although its
  parameter is malformed, so `text/html; charset` is refused as `text/html` is.
- **Module:** Outbound requests, proxy, mirror, virtual
- **Location:** `internal/proxy/fetch.go:787-807` (`contentTypeBlocked`), called from `:834-845` (`admitBody`)
  and `internal/proxy/query.go:334`; `internal/proxy/metadata.go:819-825` (`mediaType`, the same pattern for
  the stored type)
- **Description:** R-REPO-042 refuses an answer whose media type is on `proxy.blocked_content_types`
  (`text/html`, `application/xhtml+xml`) unless the format expects it: an error page, a login page or a captive
  portal in place of a package must not be stored. `contentTypeBlocked` returns "not blocked" on any error of
  `mime.ParseMediaType`. For a value such as `text/html; charset` (a parameter without a value) the parser
  returns `text/html` and an error, so the check is skipped although the type is known. For a format or a path
  without an announced digest (`verify-if-available` with nothing announced, `ignore`, a generic remote) the
  page is then stored as the artifact, and an artifact's entry is never replaced (R-REPO-041).
- **Trigger condition:** an upstream or an intermediary (a proxy's error page, a portal) that answers 200 with a
  blocked type and a parameter Go cannot parse; any caller who may fill the cache asks for the path.
- **Impact:** the availability and integrity check of R-REPO-042 does not apply to such an answer: a wrong body
  is cached for good under a file's name where no digest holds it. The served copy still carries `nosniff`, the
  sandbox CSP and `attachment`, so no script runs from it. A hostile upstream gains nothing it could not do by
  naming another type.
- **Fix recommendation:** decide on the type whenever the parser returned one:
  `mt, _, err := mime.ParseMediaType(ct); if mt == "" { return false }` (drop the `err != nil` return), and the
  same in `mediaType`.
- **Regression test:** `internal/proxy`, unit beside the test of R-REPO-042 with `proxytest`: the stub answers a
  tarball path with `Content-Type: text/html; charset`; the client gets `502 upstream_content_type_blocked` and
  nothing is stored. Bytes, milliseconds.
- **Dependencies:** R-REPO-042, R-REPO-041; none

## Documented gaps the review met again

Gaps the project has already written down (an `H-` id, a decision), met again in the code. They are not findings.

| Documented as | What | Severity | Where |
|---|---|---|---|
| H-6 (`docs/spec/repositories-and-proxy.md`, `docs/security/egress.md`) | private ranges are not denied by default; only a remote with `privateAddresses` off refuses them | Medium | `internal/config/outbound.go:108`, `internal/outbound/policy.go:109-140` |
| H-40 (`docs/spec/operations-and-observability.md`) | through a proxy the target is resolved and checked by Quader, then resolved again by the proxy | Low | `internal/outbound/factory.go:512` (`checkedProxy`) |
| H-56 (`docs/spec/architecture.md`) | the object-store client runs without the address policy | Low | `internal/outbound/factory.go:332-338` |
| H-53 (`docs/spec/operations-and-observability.md`) | the OTLP exporter does not use the factory | Low | `internal/observability/otlp.go:87` |
| H-446 (`docs/spec/bastion.md`) | the Bastion's link to the main installation is not under the address policy | Low | `internal/bastion/mainclient/client.go:112` |
| H-78 (`docs/security/egress.md`; closed by GAP-10 on 2026-12-26) | a NAT64 prefix shorter than /96 is not read | Low | `internal/outbound/policy.go:79-87` |
| H-282, H-3924 (`docs/security/egress.md`) | a connection test tells its caller what the replica sees of an address (stages, certificate, 1 KiB of the answer) | Low | `internal/outbound/conntest.go`, `internal/proxy/upstream/probe.go` |
| H-971 (`docs/security/egress.md`) | the upstream test says whether a stored credential is accepted | Low | `internal/api/v1/upstream_api.go` (`TestRepositoryUpstream`) |
| H-3925 (`docs/security/egress.md`) | the exchange hides a secret only in the forms it knows | Low | `internal/outbound/conntest.go:320-343` |
| H-3534 (`docs/security/egress.md`) | a password to an `http://` proxy crosses the network in clear | Low | `internal/outbound/proxies.go` (`Proxy.address`), `internal/outboundproxies/proxies.go:60-89` |
| H-610 (`docs/security/remote-repositories.md`) | the upstream names the token service; the credential goes to any `sendCredentials` host it names, also after a 401 of a redirect target | Medium | `internal/proxy/authenticator.go` (`token`, `authenticate`) |
| H-611, H-612, H-613 (`docs/security/remote-repositories.md`) | handshake tokens in process memory, no circuit for a failing token service, one shared token cache | Low | `internal/proxy/authenticator.go:174`, `:300-335` |
| H-504, H-524 (`docs/spec/repositories-and-proxy.md`, `docs/security/egress.md`) | a format's discovery hosts are contacted without an `extraHosts` entry (never with the credential) | Low | `internal/proxy/upstream/client.go:218-231` (`AllowedMirror`), `internal/proxy/get.go` |
| H-1023 (`docs/security/egress.md`) | an address override of a well-known repository moves every project's traffic | Medium | not re-read in code this round |
| H-10 (`docs/spec/repositories-and-proxy.md`) | a virtual repository's merge can let a publish shadow a public package; pin rules and claims are the defence | Medium | `internal/virtual/engine.go`, `internal/virtual/artifact.go` |
| H-6, H-282, H-393, H-516 (`docs/spec/repositories-and-proxy.md`, `docs/security/egress.md`, `docs/spec/authorization.md`) | private ranges are reachable by default for every format with package names; a project Owner points a remote or the upstream test at an internal HTTP service and reads its answers (the cache, the first KiB of a failed stage); the chart renders no egress policy. Judged Medium here (a delegated role is needed, the metadata addresses are denied), so no finding. First reported as SEC-043 | Medium | `internal/config/outbound.go:108`, `internal/repository/validate_remote.go:423-433`, `internal/proxy/upstream/clients.go:546-548`, `internal/repository/delegated.go:157` |
| H-3738 (`docs/security/terraform.md`) | a remote's source keys read whatever its upstream names on their hosts | Medium | `internal/proxy/upstream/source.go:187-227` |
| H-40 (`docs/spec/operations-and-observability.md`) | behind a proxy Quader resolves and checks the target, the proxy resolves again | Low | `internal/outbound/factory.go:512-557` |
| `remote-repositories.md:105` (running text, no H-id) | a redirect may lead to any host the address policy admits; only the credential is held back | Low | `internal/outbound/factory.go:376-393`, `internal/proxy/upstream/clients.go:529-533` |
| H-7 (`docs/spec/repositories-and-proxy.md`) | the resolution explanation names the claim or pin pattern that decided, to every reader of the virtual repository | Low | `internal/virtual/explain.go:128-141` |
| H-1844 (`docs/security/upstream-downloads.md`) | a holder of `content:metadata-read` sees every repository's running and finished downloads with the principal | Low | `internal/api/v1/upstream_downloads_api.go:27-35`, `:140-153` |
| H-3925 (`docs/security/egress.md`) | the test's exchange replaces a credential only in the forms `encodedForms` builds | Low | `internal/proxy/upstream/probe_body.go:10-66` |
| H-1023 (`docs/security/egress.md:347`) | an address override of a well-known repository moves every project's traffic to a host the administrator chose; a project's own patch of such a member cannot move the address | Medium | `internal/repository/upstream_managed.go:93-109` |
| H-4035 (`docs/spec/formats/alpine.md:2281`) | a connection test reads an upstream's index outside the memory guard; a stage's fetch is bounded at 1 GiB | Low | `internal/proxy/upstream/probe_own.go:14`, `internal/proxy/upstream/probe.go:431-436` |
| H-1720 (`docs/security/remote-curation.md:342`) | a search tells the upstream's operator what people look for | Low | `internal/repository/withheld.go:38-58` |
| H-4481, H-4482 (`docs/security/remote-curation.md:563`, `:572`) | the starter of a row reads an upstream's words; a secret the scrub does not know reaches who reads them | Low | `internal/proxy/failure.go:92-110`, `:256`, `:523-533` |
| H-3535 (`docs/security/egress.md:480`) | a replica uses the outbound proxies it read until the change reaches it | Low | `internal/outboundproxies/snapshot.go` |
| H-1727, H-1729, H-3701 (`docs/security/remote-curation.md:400`, `:412`, `:512`) | what an examination stores and what a reader or an asker learns of it | Low | `internal/remotecuration/requests/requests.go:344-460`, `internal/remotecuration/withheld.go:9-16` |
| H-282, H-3924 (`docs/security/egress.md`) | the stages of a connection test name to its caller, also a project Owner, the addresses the replica's resolver found, the address policy's verdict per address, the outbound proxy's host and name, the CA file that verified the chain and the certificate's names | Low | `internal/outbound/conntest.go:502-576`, `:579-611`, `:667-719`, `:754-774` |
| H-4035 (`docs/spec/formats/alpine.md`) | a format's own stage of the upstream test streams up to 1 GiB per fetch | Low | `internal/proxy/upstream/probe_own.go:22`, `:62-103` |
| H-3611 (`docs/security/remote-repositories.md`) | a remote that passes through sends the upstream one request per download, outside every flight | Low | `internal/proxy/passthrough.go:45-55` |
| H-3610 (`docs/security/malware-scanning.md:278`) | a body passed through is judged by its digest's row only and never scanned afterwards | Low | `internal/proxy/passthrough.go:69-96`, `:137-145` |
| H-49 (`docs/spec/architecture.md`) | a writer on Valkey can set negative entries; a reader trusts the entry's own time within the repository's period | Low | `internal/proxy/negative.go:54-97` |
| H-529 (`docs/security/mirror.md:119`) | the message of a failed mirror attempt is reduced for URLs only | Low | `internal/mirror/end.go:197-211` |
| H-1844 (`docs/security/upstream-downloads.md:46`) | the tracker records the principal of every running download for the list an auditor reads | Low | `internal/fills/tracker.go:300-325`, `internal/proxy/downloads.go:137-160` |
| R-CUR-015 text (`docs/spec/remote-curation.md:315`, `:1523`, no H-id) | refused names of clients fill the request list up to `proxy.delivery.max_client_entries`, the oldest entry without an asker goes first: a reader who asks for many refused names pushes other clients' entries out | Info | `internal/remotecuration/rules/store/record.go:94-131`, `:210-227` |

## Checked and found sound

| Defence | Where |
|---|---|
| The address policy runs in the dialer's `Control`, on the resolved address of every connection, redirect hops included; zoned addresses refused, IPv4-mapped unmapped, allow before deny, NAT64 /96 read | `internal/outbound/policy.go:64-160`, `internal/outbound/factory.go` (`transport`, `dial`) |
| Default deny list holds loopback, `0.0.0.0/8`, `::/96`, link-local v4 and v6, the cloud metadata addresses, multicast, broadcast | `internal/config/outbound.go:108` |
| Redirects: hop limit over the whole chain, https to http refused, a request with its credential in the body follows none, same-host and within-origin marks | `internal/outbound/factory.go:376-393` (`CheckRedirect`), `internal/outbound/follow.go` |
| Credentials per hop: `Authorization` and every credential or custom header deleted on each hop and re-added only for the origin, a `sendCredentials` host, or a redirect with `forwardAuthOnRedirect`; never over http for an https origin | `internal/outbound/hop.go` (`CredentialPolicy.Decorate`, `Refuse`, `allowed`) |
| A handshake token goes to the origin only; the credential to the token realm on the first hop only; the realm must be http/https, without userinfo and pass the host rule | `internal/proxy/authenticator.go` (`token`, `requestToken`), `internal/outbound/hop.go` (`WithAuthorization`, `WithCredentialsOnTheFirstHopOnly`) |
| The format's upstream request loses any `Authorization` of its own before it is sent | `internal/proxy/fetch.go:440`, `internal/proxy/query.go:307` |
| A URL from an upstream document must be http/https and on the upstream's host or an `extraHosts` entry; an https upstream is never left for http | `internal/proxy/fetch.go:425-438` (`buildRequest`), `internal/proxy/upstream/client.go:104` (`Allowed`), `internal/proxy/query.go:164` |
| Mirror and catalogue requests of a format go through the lent upstream (`Engine.Get`, `AllowedMirror`); a discovery host gets no credential and only same-host redirects | `internal/mirror/discover/discover.go` (`Upstream`), `internal/proxy/get.go`, `internal/proxy/upstream/client.go:218` |
| An `ssh://` request needs a signer and pinned host keys in its context and is refused before any dial otherwise (a redirect to `ssh://` is a dead end); no trust on first use | `internal/outbound/ssh.go:54-84`, `:221-231` |
| TLS: Go's verification, system roots plus `ca_files`, minimum TLS 1.2 (1.3 by configuration); no switch turns verification off for an outbound client | `internal/outbound/factory.go:165`, `:457-461`, `internal/config/outbound.go` (`OutboundTLS`) |
| A named proxy that the replica does not hold fails the request; it is never sent directly; only the proxy addresses the selector handed out are exempt from the private check | `internal/outbound/proxies.go` (`selector`, `proxyAddrs`), `internal/outbound/factory.go:437-446` |
| Proxy URL: http/https, host and port, no userinfo, path or query; password without CR, LF, NUL; a kept sealed password refused on a host change; a reference bound to the host's domain | `internal/outboundproxies/proxies.go` (`ParseURL`, `checkPassword`) |
| Upstream URL: http/https only, no userinfo, query or fragment; path segments percent-encoded, `.`/`..`/NUL/backslash refused | `internal/repository/validate_remote.go`, `internal/upstreamurl/upstreamurl.go` (`Join`) |
| Custom upstream headers: token names, no CR/LF/NUL in values, framing and hop headers refused (`Host`, `Content-Length`, `Transfer-Encoding`, `Connection`, `Proxy-Authorization`, `Cookie`, ...) | `internal/repository/validate_headers.go` (`refusedHeader`) |
| A secret is never returned: `{"set":true}` or the reference; `{"set":true}` is refused as an input of an unsaved test | `internal/repository/remote.go` (`SecretField.MarshalJSON`), `internal/repository/upstream.go` (`UpstreamTestUnsaved`) |
| A kept upstream secret is refused when where it goes widens (URL, `forwardAuthOnRedirect`, a new `sendCredentials` host); an Owner cannot name a foreign `secretRef`, a proxy, a client certificate, a source network or private addresses | `internal/repository/delegated.go` (`credentialHostsWiden`, `checkDelegatedRemote`) |
| A `secretRef` resolves only below `secrets_dir`, under 8 KiB, without CR/LF/NUL, and is bound to its folder's domain | `internal/proxy/upstream/secret.go` (`resolver.resolve`), `internal/outbound/hop.go` (`Bound`) |
| Upstream tests: central permission (`repositories:write-config` or project Owner), 60 per hour per principal, exchange limited to 1 KiB, sensitive headers and the test's secrets redacted, the token answer's body concealed | `api/openapi.yaml:19913-20010`, `internal/api/v1/upstream_api.go` (`mayTestUpstream`), `internal/outbound/conntest.go`, `internal/proxy/upstream/probe.go` |
| Bounds on upstream reads: 64 KiB token and probe answers, 32 MiB discovery documents, per-kind limits through `limitReader`, 512-byte cleaned excerpts of failures, catalogue `max_document_bytes` and timeout | `internal/proxy/authenticator.go`, `internal/proxy/get.go`, `internal/proxy/failure.go:92-151`, `internal/remotecuration/catalogue/catalogue.go:760-800` |
| A fill needs the caller's populate permission before the flight is joined; followers are served from the stored entry after their own read decision; the flight key is repository, path, variant | `internal/proxy/artifact.go:116-118` (`mayFill`, `denyFill`), `internal/proxy/flight.go:259-264` |
| Negative entries only for an upstream 404/410 (and the format's "stood missing" 401), keyed by repository, path, variant; the query cache keyed by repository, configuration version and upstream URL; the token key holds the credential's digest | `internal/proxy/negative.go`, `internal/proxy/query.go:167`, `internal/proxy/authenticator.go:311-335` |
| Upstream headers reach a client only as `Content-Type`, `Content-Length`, `ETag`, `Last-Modified`, `Accept-Ranges`; every response carries `nosniff`, file content a sandbox CSP and `attachment` | `internal/proxy/passthrough.go`, `internal/httpserver/chain.go:220`, `internal/httpserver/content/content.go:60-110` |
| Loop mark (`Via`) refused before a flight is joined; the own mark overrides a custom `Via` | `internal/proxy/flight.go:260`, `internal/outbound/roundtripper.go` |
| Virtual repositories: route independent of the caller, then read and fill decided per member; local members before remote caches before upstream fetches; merged-document cache keyed by plan fingerprint (member, class, may-fill, delivery) | `internal/virtual/engine.go:140-230`, `internal/virtual/artifact.go`, `internal/virtual/mcache.go:1-195` |
| The catalogue's search guard withholds protected names and namespaces from the upstream and keeps withheld pages under a key of their own; per-person and per-repository budgets before each request | `internal/remotecuration/catalogue/catalogue.go:223-312`, `:396-416`, `:838-852` |
| A cut fill is continued only with `If-Range` on a strong validator or a bound digest, an exact `Content-Range`, and the same address and account (`sourceKey`) | `internal/proxy/resume.go:133-183`, `:273-345` (function comments and the range check read, not every line) |
| Factory bypasses in production code are confined to the documented ones (list in Notes); `WithDialOverride` is reached only from a test option of the composition root | grep over `internal/`, `cmd/`, `tools/`; `internal/app/wire_keys.go:29-30` |
| A source's own credential (location user info, SigV4, Google token) is applied on the first hop only, to the source's origin, over https; a request with one never gets the repository's credential or headers; headers set in the round tripper are set on a clone, so `net/http` copies none of them to a redirect | `internal/outbound/hop.go:115-144`, `internal/outbound/roundtripper.go:56-66`, `internal/proxy/upstream/source.go:187-232` |
| The remote's S3 key goes only to AWS S3 host names or a `sendCredentials` extra host, the Google token only to `www.googleapis.com` and `storage.googleapis.com`; the token request goes to a fixed address, without the repository's credential and follows no redirect; a key's `token_uri` other than Google's is refused | `internal/proxy/upstream/source.go:236-305`, `internal/repository/remote_sources.go:181-205` |
| SigV4: host, date, payload digest and session token are signed; the secret is never sent; path and query are canonicalised from the URL as sent | `internal/proxy/upstream/sigv4.go:20-114` |
| A source URL needs the upstream's host or an extra host; `ssh://` needs a pinned host key for host and port; `http://` only where the format marked the source cleartext | `internal/proxy/fetch.go:430-439`, `internal/proxy/upstream/source.go:144-177` |
| Rate-limit answers: the wait is capped at 6 h whatever header names it, negative and unparsable values count as absent, only an allow-list of limit headers is kept, each cut to 200 bytes | `internal/proxy/upstream/ratelimit.go:58-121`, `:159-270` |
| Connection test: the test runs on a copy of the real client (`rt.again`), the request URL is shown without query values and user info, credential and session headers are redacted by name, the test's secrets are replaced in URL, headers, body and sentences (also a secret cut at the body limit), an offer that holds a secret is dropped, the body is cut at 1 KiB | `internal/outbound/conntest.go:153-169`, `:238-359`, `internal/outbound/probe.go:189-276` |
| The stream of a connection test only maps the recorder's fields to events; it adds no data of its own | `internal/api/v1/conntest_stream.go` |
| Address policy (read again): zone refused first, IPv4-mapped unmapped, allow before deny, NAT64 /96 embedded address checked, `Control` fails closed on an address it cannot parse; behind a proxy every resolved address of the target must pass | `internal/outbound/policy.go:64-186`, `internal/outbound/factory.go:512-557` |
| A trust store that does not load fails every request of its clients; a rotated bundle builds a new transport and the old one loses its idle connections; verification stays `crypto/tls`'s | `internal/outbound/trust.go:63-111`, `internal/outbound/factory.go:398-410` |
| `FollowPastOrigin` sends the hop past the origin without credentials, through the client's own `CheckRedirect`, with the hop count of the whole chain | `internal/outbound/follow.go` |
| Credential exchange at a sign-on realm: the realm must be http or https without user info, pass `Allowed` and be a host that may receive the credential; the request follows no redirect; the token goes to the origin only | `internal/proxy/credential_exchange.go:89-137` |
| Metadata path: a caller who may not fill gets the stored copy or the refusal and causes no fetch; URL-map rows are taken only from a document of the path's own package or its naming document, http/https only, user info and fragment dropped; the recorded address has no query values | `internal/proxy/metadata.go:162-195`, `:800-808`, `:870-910` |
| Artifact path: the cache-fill check and the vulnerability gate run before any upstream request, HEAD included; the body is verified against every announced digest before the commit; an entry is never replaced by other content (`errDigestChanged`); a mismatch stores nothing and aborts the streamed client; the last 64 KiB wait for verification | `internal/proxy/artifact.go:109-135`, `:480-565`, `:797-822`, `internal/proxy/integrity.go:54-72`, `:124-220` |
| Size and time: announced length and running count both against the limit, the idle timer cancels a silent transfer | `internal/proxy/fetch.go:834-859`, `:903-909`, `internal/proxy/body.go` |
| A cut fill is continued only for the same address and account, below the maximum age, with `If-Range` on a strong validator or a bound digest, and a `Content-Range` that is exactly the rest of a file of the recorded length; the whole is verified again | `internal/proxy/resume.go:133-183`, `:277-347` |
| Virtual merge: every remote member is asked with the member's own `MayFill`; a partial merge is never cached; a cached merge is validated against the local members' revisions on each hit | `internal/virtual/metadata.go:33-108`, `:133-224`, `:250-300` |
| Resolution explanation: a member the caller cannot read is counted, not named (the fixed keys of the project upstream excepted); claimants are filtered by readability unless the caller reads the configuration | `internal/virtual/explain.go:85-141` |
| Shadowing check: fails closed (403 or 503) without `manage` when a remote serves the name or cannot be asked; probes store nothing; the error names only virtual repositories the caller reads; a configuration change's check is bounded (10000 stored reads, 50 probes) and what it leaves open counts as unchecked | `internal/virtual/shadow.go:86-201`, `:262-289`, `internal/virtual/shadow_config.go:43-83` |
| The downloads panel shows an upstream's words only to a manager of the repository or the row's starter, addresses also to a reader of the configuration | `internal/api/v1/upstream_downloads_api.go:62-86` |
| Factory bypasses: the grep of round 1 repeated with the same result; the AWS SDK, the model client and the TUF updater are handed a client (`config.WithHTTPClient`, `option.WithHTTPClient`, an own `fetcher.Fetcher`), seen by grep, their modules not read | `internal/blob/s3/credentials.go:46`, `internal/agent/model.go:72`, `internal/signatures/shipped/refresh.go:96-102` |
| A token realm is sent to only after its scheme (http, https), the absence of userinfo and `Client.Allowed` passed; an `http://` realm of an `https://` upstream is refused (`insecure_redirect`) before anything is sent | `internal/proxy/authenticator.go:268-300`, `internal/proxy/upstream/client.go:104-111` |
| The connection test's token login repeats scheme check, `Allowed` and `CredentialHost`; the credential rides the first hop only; the token answer is concealed and read within 64 KiB | `internal/proxy/upstream/probe.go:478-775` |
| A fill refuses in the order gone, offline, circuit, negative entry, populate check, format gate before any fetch; a nil `Populate` refuses | `internal/proxy/fill.go`, `internal/proxy/engine.go:225-696` |
| The refill of a lost item repeats offline, circuit, negative entry, populate check and gate, and keeps the recorded digest | `internal/proxy/lost.go` |
| A revalidation request a format builds passes `Allowed`; a client's `Authorization` never reaches the upstream; no client-chosen header is copied into an upstream request | `internal/proxy/revalidate.go`, `internal/proxy/types.go:150-420` |
| A pass-through query sends only path, parameters and package of the format (`formats.Query` has no headers), passes `Allowed`, and reads the answer behind the limit reader | `internal/proxy/query.go`, `internal/formathost/query.go` |
| A tail refresh takes only an exact tail (`Content-Range`), checks the overlap byte and the SHA-256 of the whole document, and bounds the whole | `internal/proxy/append.go` |
| Linking a shared blob needs a strong expected digest that matches the stored digests, and passes the populate check and the gate | `internal/proxy/shared.go` |
| Collapsing refuses a loop mark before a caller joins a flight; the flight key is repository, path and variant | `internal/proxy/flight.go:1-330` |
| Staged fills reserve per caller and per replica; a call without a charge is the system's | `internal/proxy/staged.go`, `internal/proxy/staged_bound.go` |
| The shadowing probe stores nothing, reads its body within `maxBody+1` and counts every unclassified failure as undetermined (fail closed) | `internal/proxy/probe.go`, `internal/virtual/shadow.go:207-260` |
| `Retry-After` of an upstream is capped at the configured maximum; a rate limit holds a repository's queue for at most 6 hours | `internal/proxy/classify.go`, `internal/remotecuration/queue/limit.go:14`, `:44-58` |
| An upstream's words in a failure are cut to 512 bytes, non-printables replaced, queries cut, then scrubbed; a binary body gives no excerpt; the attempt log holds no header | `internal/proxy/failure.go:92-110`, `internal/proxy/attemptlog.go` |
| The client cache is keyed by repository and configuration version; an unsaved test builds an ephemeral client and leaves source credentials out | `internal/proxy/upstream/clients.go` |
| An unsaved upstream test runs the write rules of a create (`remoteWriteRules(v, c, nil, &d)`), so a restricted caller is held to them | `internal/repository/upstream.go:95-200` |
| On a member of a project-upstream repository only `cacheFillAction`, `availability.mode` and `delivery` can be patched | `internal/repository/upstream_managed.go:1-135` |
| An outbound proxy's password is sealed with the row's name as key context; a `secretRef` is checked again against the proxy's host at read; a definition that cannot be loaded fails every request that names it | `internal/outboundproxies/store.go`, `internal/outboundproxies/snapshot.go`, `internal/outbound/proxies.go:60-242` |
| An invalidation prefix is at most 256 bytes, valid UTF-8, without control characters, empty or dot segments, and covers by whole segments | `internal/proxy/invalidation/prefix.go`, `internal/proxy/invalidation/service.go:51-205` |
| A mirror takes an upstream's names only within its scope and the rules, non-empty, at most 1024 bytes, valid UTF-8; the cursor, the pending names (10,000) and a stalled page are bounded; every fill goes through the remote engine | `internal/mirror/engine.go`, `internal/mirror/discovery.go`, `internal/mirror/fill.go`, `internal/mirror/pass.go:60-483`, `internal/mirror/bounds.go` |
| A web address of an upstream's package is http or https, without userinfo, at most 2048 bytes; texts and READMEs are cut (1 MiB) | `internal/mirror/discover/about.go`, `internal/mirror/discover/page.go` |
| Requests (ask, allow, decline, withdraw) read and lock by repository ID and UUID; a person's open requests are bounded; an ask sends no withheld name upstream | `internal/remotecuration/requests/requests.go:195-854`, `internal/remotecuration/requests/list.go:1-125` |
| A rule write folds name, version and pattern by the format, refuses wildcards and control characters in a name, bounds lengths (1024, 256, note 1000 runes) and counts under the revision's row lock (100 sections, `max_rules`) | `internal/remotecuration/rules/store/store.go:157-376`, `internal/repository/pattern.go:119` |
| A rule delete and read are scoped by repository ID and a parsed UUID | `internal/remotecuration/rules/store/store.go:384-426` |
| The narrowest rule decides, a block wins at equal width; a version range compares by the format's order | `internal/remotecuration/rules/rules.go:40-595`, `internal/remotecuration/version_range.go` |
| The download queue adds, retries and cancels under the repository's lock, by repository ID and row ID; waiting rows, retries (10,000 per call) and attempts are bounded | `internal/remotecuration/queue/service.go` |
| A bulk's expansion is bounded by its `maxVersions`, `maxBytes`, the waiting bound and the storage bounds; a cursor that does not read starts again without queueing twice | `internal/remotecuration/queue/bulk.go` |
| A client's failed fetch is recorded at most once a minute per name and version and 60 times a minute per repository; the throttle's maps hold at most 10,000 keys | `internal/remotecuration/queue/client.go` |
| Deleting, dropping and serving jobs of the remote cache take their arguments from the job row only | `internal/remotecache/delete.go`, `internal/remotecache/drop.go`, `internal/remotecache/served.go` |
| Every `io.ReadAll` and `io.Copy` of the scope reads behind a limit (the two of `metadata.go` follow the remote's own limits, see round 2) | grep over the scope's packages |
| A take-over of a background fetch is reached only from a client's request that joined the flight (after the populate check) or from the signal of another replica that names the flight's key; it cuts that one fetch, never another | `internal/proxy/takeover.go:87-153`, `internal/proxy/background.go:194-222`, `internal/proxy/flight.go:281`, `:451` |
| The background check of file credentials reads through the same resolver as a fetch, keeps only "resolved or not" and the reason without the content, and fails nothing | `internal/proxy/upstream/secret_check.go:140-237` |
| The catalogue's unstored read builds the format's own request, takes a mapped address only as http or https and sends it through `Engine.Get`, which checks the host (`AllowedMirror`) before the slot and the request | `internal/proxy/catalogue_upstream.go:26-70`, `internal/proxy/get.go:69-108` |
| A discovery request to a mirror or catalogue host carries no credential, no handshake and no exchanged token and follows same-host redirects only; a mirror host is compared as a whole name, never as a pattern | `internal/proxy/get.go:110-170`, `internal/proxy/upstream/client.go:211-231` |
| The circuit's state is read per repository from PostgreSQL; the failed-path key is 8 bytes of SHA-256, the query circuit holds at most 100 keys per remote; an open circuit refuses before a slot is taken | `internal/proxy/state.go:55-363`, `internal/proxy/querycircuit.go` |
| The negative L1, the state cache and the bytes cache are registered with a bound (entries or bytes) and a safety age; the use buffer holds one key per stored document served | `internal/proxy/engine.go:303-316`, `internal/cache/cache.go:20-62`, `internal/proxy/uses.go` |
| After a wait for another replica's flight the checks of steps 4 to 8 run again (entry, circuit, negative entry) before a fetch; a hold is released on every way out, a panic included | `internal/proxy/flight.go:330-580` |
| The read-only view of the engine has no method that fetches, fills or probes | `internal/proxy/view.go` |
| The plan of a virtual repository: the route is caller-independent, each candidate is decided with `MemberUsableOn` at the member's own coordinate, a member the caller cannot read never enters `Members`, `MayFill` only for a remote member; the fingerprint takes the endpoint, each member's id, class, fill right and delivery fingerprint with terminators | `internal/virtual/engine.go:134-242`, `internal/virtual/types.go:129-203` |
| The placeholder a 404 names is one the caller would read, and no member is named on an endpoint with exposure rules | `internal/virtual/engine.go:196-202`, `:283-321` |
| The shadowing check of the formats without a package document reads stored index rows and queues the index's fill; no name is sent upstream (helm and rpm read; answers round 3's open question for them) | `internal/formats/helm/names_server.go:18-31`, `internal/formats/rpm/remote_catalogue.go:249-290` |
| `Engine.Exchange` has no host check of its own, and its two callers give it an address a hostile upstream cannot choose: npm's `providerURL` is repository configuration (https, a host, no user info, query or fragment), Terraform's service base must keep the upstream's scheme and host | `internal/proxy/exchange.go:32-71`, `internal/formats/npm/settings.go:113-114`, `internal/formats/terraform/mirror_docs.go:301-315` |
| The catalogue's kept documents and pages: keyed by repository, upstream address, evidence, call and arguments; bounded by `CacheBytes` (LRU, one form at most a quarter); a withheld call is lent no keeper; one read per key at a time | `internal/remotecuration/catalogue/kept.go`, `internal/remotecuration/catalogue/cache.go`, `internal/remotecuration/catalogue/catalogue.go:760-803`, `:986-993`, `internal/formathost/catalogue_upstream.go:226-264` |
| The stored-versions read of a page is one statement over at most 500 names, by repository id | `internal/remotecuration/catalogue/stored.go` |
| What an examination withholds compares versions without case and also withholds a version not stored yet | `internal/remotecuration/withheld.go:100-124` |
| A refusal's text names the package, the version, the repository and the reason, never a rule's note or another repository; a Bastion's caller gets "this repository" | `internal/remotecuration/rules/refusal.go:55-112` |
| A sync is created, run, edited, paused and deleted under the repository's lock, by repository id and its own id, at most `MaxSyncs` per repository, one per subject; a run is refused while the last one is active | `internal/remotecuration/queue/sync.go:160-360` |
| A row's retry waits 30 s doubled to at most an hour, or the upstream's (capped) wait; attempts are bounded by the row's `MaxAttempts` | `internal/remotecuration/queue/decide.go:20-90` |
| The early fill of a mirror's index step offers at most 1024 indexes, admits each name through the pass's admission and fills through the host's `Fill`; a format's panic is contained | `internal/mirror/indexes.go:31-250` |
| A mirrored artifact a format opens is streamed (`OpenArtifact`), not read into memory | `internal/mirror/discover/discover.go:218-233`, `internal/mirror/indexes.go:275-285` |
| A client bound to a source network dials from an address of the prefix or fails; the address policy's `Control` still runs | `internal/outbound/source.go:52-128` |
| The download tracker keeps at most `MaxFinished` ended units, publishes at most `MaxPublished` running ones and takes a principal or a queue row only when it is a UUID | `internal/fills/tracker.go:300-325`, `:395-401`, `:420-460` |
| The re-seal of proxy passwords walks by name in locked batches and writes only a value that opens to the same password | `internal/outboundproxies/reseal.go` |
| No SQL is built from strings in the scope's stores (sqlc statements only) | grep over `internal/{proxy,mirror,fills,remotecuration,virtual,outboundproxies,remotecache}` |
| Factory bypasses: the grep of rounds 1 and 2 repeated with the same result | grep over `internal/`, `cmd/`, `tools/` |

## Not reviewed

What was still unread when the last round ended.

| Not read | Why |
|---|---|
| `internal/proxy/slots.go`, `internal/proxy/background.go` (function lists and the take-over's callers only), `internal/proxy/metrics.go`, `internal/proxy/engine.go:1-225` | time; slot accounting and signals between replicas, no caller's or upstream's data parsed |
| `internal/proxy/offline/offline.go:140-425`, `internal/proxy/invalidation/{fold.go,set.go}` (function lists only) | time; an administrator's switch and the replica's copy of invalidation rows |
| `internal/remotecuration/queue/{sync.go:1-125,sync_pg.go,store.go,store_pg.go,queue.go,range.go}` | time; sqlc-backed stores of the download queue |
| `internal/remotecuration/rules/store/{switch.go:200-497,range.go,store.go:500-626}`, `internal/remotecuration/rules/narrowing.go` | time; the write of a switch and of the mode by a caller the API authorized |
| `internal/remotecuration/retention/*`, `internal/remotecuration/contracts.go` (function and type lists only) | time; what the retention task removes of an examination |
| `internal/mirror/{throttle.go,window.go,store.go,store_pg.go,metrics.go,mirror.go}`, `internal/mirror/end.go` outside 180-220 | time; the pass's window and its store |
| `internal/fills/{merge.go,store_pg.go,window.go,metrics.go}`, `internal/fills/publisher.go:120-208`, `internal/remotecache/cleanup.go`, `internal/cache/{cache.go,registry.go}` (function lists and options only) | time; background jobs and the in-process cache |
| Whether a merged or cached document of a `NameFiltered` path is filtered per caller after the cache, per format (rubygems has a filter by its test's name; not traced) | the filter lives in the formats' modules |
| `Names.ServesName` of apk, conda, cran and deb (their comments say stored rows; bodies not read) | other module (formats) |
| Who may call this module's services and who reads a credential check's detail, a failure's detail and the catalogue: `internal/api/v1/{delivery_requests_api.go,delivery_rules_api.go,remote_downloads_api.go,mirror_api.go,upstream_catalogue_api.go,upstream_readme_api.go,outbound_proxies_api.go,repositories_api.go}` | other module |
| The bodies of `docs/security/remote-curation.md`, `docs/security/upstream-downloads.md`, `docs/security/mirror.md:64-127` and `docs/security/remote-repositories.md:1-96`, `:308-684` beyond the gap headings | time |
| Every runtime behaviour, among it the database's and the replica's load under the first finding | the brief forbids building and running |

## Notes

**Round 1.**

**Factory bypasses outside tests** (grep for `http.Client{`, `http.DefaultClient`, `http.Get`, `net.Dial`,
`tls.Dial`, `&http.Transport{`, `InsecureSkipVerify`):

- `internal/outbound/link.go:45,60` `LinkClient`: own transport, mutual TLS with the internal CA, follows no
  redirect, no address policy; links inside the installation (scanner, scan listener).
- `internal/outbound/dialer.go` `NewDialer`, used by `internal/cluster/kv/valkey_auth.go:117-120`,
  `valkey_tls.go:84` and `internal/meta/postgres/connect.go:205`: Valkey and PostgreSQL, operator configuration,
  no address policy; `InsecureSkipVerify` there only with an own `VerifyConnection`.
- `internal/observability/otlp.go:87`: the span exporter (H-53).
- `internal/malware/clamd/clamd.go:118` (unix socket), `internal/malware/scanner/client.go:58` and
  `internal/api/v1/bound_host.go:46` (DNS lookups only).
- `internal/tfprovider/api.go:84,102`, `internal/tfprovider/gen/client.gen.go:4885`: the Terraform provider, a
  client-side program, clones `http.DefaultTransport`.
- `tools/neighbours/main.go:378`, `tools/bastionmeasure/*`: developer tools (`InsecureSkipVerify` in the latter).
- `internal/outbound/factory.go` `WithDialOverride`: a test seam, set in production wiring only from
  `app.Options.DialOverride` (`internal/app/wire_keys.go:29-30`), which no command passes.
- Purpose `objectstore` has the address policy off (H-56); the Bastion's factories are H-446.

**TLS facts:** verification is Go's, against the system roots plus `proxy.outbound.tls.ca_files`; minimum 1.2,
1.3 by configuration; no cipher or curve list is set; there is no per-repository or global switch that turns
verification off, for nobody. Client certificates are named ones an administrator stores, sent only where the
credential policy allows (`AllowClientCertificate`, two transport pools). SSH: pinned host keys only.

**Smaller observations, no finding:**

- `internal/proxy/upstream/client.go:104-111` (`Allowed`) compares the scheme only for an https origin; with an
  http origin any scheme passes this check. `buildRequest` limits mapped URLs to http/https and `ssh://` needs
  `SourceAccess`, so no path was found; an explicit scheme allow-list in `Allowed` would make it local.
- `CredentialPolicy` matches a `sendCredentials` host by name, not by port: the credential goes to every https
  port of such a host (same family as the proxy port finding, covered by H-610's wording).
- `internal/proxy/upstream/secret.go:259-265` (`fingerprint`) digests only `Authorization`: with `authMode` none
  and the credential in a sensitive custom header, a rotated reference does not re-key cached handshake tokens
  (bounded by the token's lifetime, at most 1 h).
- A proxy bypass pattern that matches the proxy's own private host lets a remote with `privateAddresses` off
  dial that address as a target (`internal/outbound/factory.go:437-446`): the exemption is by address, not by
  role. Needs an administrator's own bypass entry.
- The environment's proxy (`HTTP_PROXY`) is not added to the exempt addresses: a remote with `privateAddresses`
  off fails closed behind an environment proxy on a private address (availability only).
- `internal/outbound/ssh.go`: the remote command is `git-upload-pack` with the shell-quoted path of the source;
  a path that begins with `-` is an option to the remote program, the remote host's concern. The body read
  after the exchange has no deadline but the request's context. SSH goes through no outbound proxy, as
  `docs/spec/formats/terraform.md:2994` says.
- The CheckRedirect of the factory does not restrict a redirect target's scheme; only http, https and (with
  access in the context) ssh have a transport, so nothing else is reachable.

**Round 2.**

**The earlier run's Suspicion on the `Location` header, traced to its end.** Round 1 reports
[SR-129](#sr-129) as a Suspicion and
left open whether the exchange reaches the API answer. It does: `roundTripper.RoundTrip` calls `probe.sent` and
`probe.answered` for every hop (`internal/outbound/roundtripper.go:85-97`), so the last 3xx is the stage's
exchange; when `CheckRedirect` refuses the next hop the stage's function returns an error, `ConnectionTest.Run`
sets `st.Exchange = ex` (`internal/outbound/conntest.go:260-270`), and `connectionStageRep` copies
`ex.Header` into the event (`internal/api/v1/conntest_stream.go:55-60`). `exchangeOf` replaces only the test's
own secrets. The path is complete in code; not run.

**Smaller observations, no finding:**

- `internal/proxy/metadata.go:165` and `internal/proxy/artifact.go:110`: the negative entry (step 8) answers
  before the cache-fill check (step 9), so a reader who may not fill can tell "the upstream said 404 lately"
  from "not cached". The order is the specified one (R-REPO-025).
- `internal/proxy/body.go:41-79`: `readTimeoutMs` is an idle bound per read and a remote client has no overall
  timeout, so an upstream that sends one byte per interval holds a fetch slot for as long as it likes; the
  per-repository slots bound it to its own repository.
- `internal/outbound/proxies.go:220-222`: the environment's proxy is never added to the exempt addresses, and
  `WithProxyURL` clients have no `seen` set either; both fail closed for a client that refuses private ranges.
- `internal/proxy/upstream/client.go:170-176` (`sameHost`): a default port equals the other scheme's default,
  so a document of an `http://host` upstream may name `https://host`; the way back is refused in `Allowed`.
- `docs/security/egress.md:198` ("No write moves a stored sealed credential to another host") should be
  reworded with the fix of the first finding: today it is true of the host and silent about the source keys.

**Round 3.**

**SEC-032 answered (the open question for this module).** The Ollama adapter's `TokenRequest` does not compare
the realm's scheme (`internal/formats/ollama/remotekey.go:128-200`, `sameHost`), but the engine does before it
sends: `Engine.token` refuses a realm that is not http or https or carries userinfo and then asks
`h.cl.Allowed(treq.URL)` (`internal/proxy/authenticator.go:268-300`), and `Client.Allowed` refuses an `http://`
address for an `https://` origin with `insecure_redirect` (`internal/proxy/upstream/client.go:104-111`). A signed
token request therefore never goes to a cleartext realm of an https upstream. For an `http://` upstream nothing
is protected in the first place. Comparing the scheme in `sameHost` too would be defence in depth only.

**Smaller observations, no finding:**

- `internal/proxy/failure.go:256`: the scrubbed text of an internal error (300 bytes) becomes a failure's
  `Detail`, and `describeDetail` (`:523-533`) writes the answered address (after redirects, without its query)
  into the sentence. Who reads both is decided in the API handlers (H-4481, H-4482); not traced here.
- `internal/proxy/exchange.go:32-71` (`Engine.Exchange`) sends without `Client.Allowed`: the address is the
  upstream's or a format's configured `providerURL`; the hop policy withholds the credential from another host
  and the address policy applies at the dial. Whether every format validates its `providerURL` was not read.
- `internal/proxy/query.go:133-170`: a pass-through query answers from the replica's cache before the populate
  check, by design ("what a caller may see of it is for the format to filter").
- `internal/virtual/shadow.go:86-200`: the shadowing check runs "without regard to the caller" (R-REPO-048). A
  `deploy` holder so learns whether a remote member, also one the holder cannot read and with a credentialed
  upstream, serves a name, and makes Quader send one upstream request per publish attempt of a new name. Only
  the virtual repositories the caller may read are named in the answer. Specified behaviour.
- `internal/remotecuration/rules/rules.go` (`Canon`): a name or version the format's canon refuses is compared
  as given and meets no stored rule, so the mode decides. Whether a format can serve such a spelling of a
  blocked version was not traced (formats).
- `internal/remotecuration/queue/client.go:108-113`: a name is cut at 1024 bytes, not at a rune boundary; a cut
  inside a rune fails the insert and the failure is only logged. Robustness, no security effect.
- `internal/remotecuration/queue/bulk.go:306-318` (`endBulk`) calls `f.Fit()` on a failure every caller passes
  non-nil today; a nil would depend on `Fit` accepting a nil receiver.

**Round 4.**

**Open questions of the earlier rounds, answered.**

- Round 3 left open what `Names.ServesName` sends upstream: for helm and rpm nothing; the check reads the rows of
  the stored index and queues the index's fill (`internal/formats/helm/names_server.go:18-31`,
  `internal/formats/rpm/remote_catalogue.go:249-290`). The other four are named under Not covered.
- Round 3 left open whether a format validates the address it hands to `Engine.Exchange`: npm and Terraform do
  (see Checked and found sound). `Engine.Exchange` itself still sends without `Client.Allowed`; a third caller
  that passes an address from an upstream's document would pass the host rule. A check in `Exchange` (the
  origin, an extra host, or a configured provider) would make that local.
- Round 2 left the plan's construction unread: `plan` and `memberCoordinate` are read now and hold.

**Smaller observations, no finding:**

- `internal/proxy/artifact.go:746-756` and `:668-676`, `internal/proxy/metadata.go:690-696`: the event
  `proxy.integrity_mismatch` is written for every fetch that ends in a mismatch, without the throttle the events
  `proxy.upstream_digest_changed`, `proxy.egress_denied` and `proxy.tls_untrusted` have. A mismatch stores no
  negative entry and counts nowhere toward the circuit, so every request of the path downloads the body again
  (up to the size limit) and writes one event. Bounded by the caller's download budget and the fetch slots.
- `internal/proxy/engine.go:533-548` (`throttle`): above 4096 keys the map drops the keys older than the ttl of
  the call at hand, so a call with a minute's ttl drops the hourly keys of `digest_changed` after a minute, and
  nothing bounds the map when keys arrive faster than they age. The keys are repository, path and digests of
  events that need a stored item each; no path was found that grows it cheaply.
- `internal/proxy/artifact.go:525`: the media type an upstream gave an artifact is served again as the item's
  `Content-Type` (`internal/api/edge/content.go:90`) and as the type of a pre-signed download link
  (`internal/downloadlinks/links.go:323`). The edge adds `nosniff`, the sandbox CSP and `attachment`; whether the
  pre-signed link always carries an attachment disposition is the download links' module to confirm.
- `internal/proxy/upstream/secret_check.go:210-213`: the detail of an unresolved credential is the resolver's
  error text (the file and why). Who is shown it is decided in `internal/api/v1/repositories_api.go:137-139`
  (not read).
- `internal/remotecuration/catalogue/catalogue.go:986-993`: a catalogue page is keyed by repository, upstream
  address and evidence, not by the credential in effect: after a change of the remote's account the pages of the
  old account are answered for the rest of the catalogue's period (`CacheTTL`).
- `internal/proxy/downloads.go:167-185` (`unitOf`): a unit's key joins the name, the version and the principal
  with `|` and no escaping. Two units can share a key only for one caller of one repository; the effect is one
  row in the downloads list in place of two.
- `internal/proxy/fetch.go:544`, `internal/proxy/get.go:150-157`: `If-None-Match` and `If-Range` carry a stored
  validator back to the upstream that set it; `net/http` refuses a value with a control character, and the
  length is the first finding's.
