# Endpoints and exposure

Status: implemented in M1 for the credential rules of an endpoint, endpoint-bound tokens, exposure rules as the ceiling of
the decision point, the rate-limit class of an endpoint and the operations that manage exposure rules. M2 adds the package
formats on an endpoint: the filter of npm's local documents, member names in the virtual engine and the cache-fill policy in
the remote and virtual engines; npm's and NuGet's local, remote and virtual documents are filtered too. A restore replays the
journaled exposure changes ([journal_replay_exposure.go](../../internal/authz/journal_replay_exposure.go)): a deleted rule is deleted
again, an update that narrows the restored rule is applied, one that only added exposure is skipped, one whose after-state the rule is already
within changes nothing, and any other update suspends the rule (the update rule of R-HA-054, [journal/replay.go](../../internal/journal/replay.go), `ApplyUpdate`).

This page says what an audience that reaches a further endpoint can present, what it can retrieve, what a refusal tells it,
and how fast a change of what it may retrieve takes effect. The listener, host and surface rules that decide which endpoint a
request belongs to are in [roles-and-trust-boundaries.md](roles-and-trust-boundaries.md); the mechanics are in
[developer/endpoints.md](../developer/endpoints.md); the rules are in [spec/endpoints.md](../spec/endpoints.md). Which client certificates
an endpoint's listener admits is in [transport-encryption.md](transport-encryption.md#listener-tls).

## Two ceilings, one decision point

```text
 customers listener ──► host check (421) ──► credential rules of the endpoint ──► stage 7 ──► content route
                                              (type, binding, anonymous: 401)       │ edge.SubjectFrom
                                                                                    ▼  (Subject.Endpoint)
                         authz.Engine.DecideOn ─► anonymous gate ──► EXPOSURE (addressed repository, every action)
                                                                     ──► repository facts ──► grants ∩ token scope
```

| Ceiling | What it bounds | Where | Fails |
|---|---|---|---|
| Credential rules (R-EP-010) | Which credentials the endpoint accepts: token types, binding to the endpoint, anonymous | `endpointRules` ([m1_convert.go](../../internal/app/m1_convert.go)), the stage ([stage.go](../../internal/auth/stage.go)) | closed: a refused credential is the `401` of an unknown token and never falls through to anonymous |
| Exposure (R-EP-013) | What any subject may read through the endpoint, administrators and `content:bypass` included; no write | `ExposureCeiling` ([exposure.go](../../internal/authz/exposure.go)), `ceilingRefuses` ([decide.go](../../internal/authz/decide.go)) | closed: an endpoint name the configuration does not hold, a format without exposure support, a version list without the format's versioning, and a rule that does not compile admit nothing |

The endpoint a request belongs to is the listener's (R-EP-002); the one conversion `edge.SubjectFrom` copies its name into
`Subject.Endpoint`, and the decision point reads the ceiling from the subject, so neither a client nor a content route can
choose another endpoint's ceiling and a decision on a detached context keeps it (Q-EP-20). The architecture test
(`CheckSubjectConstruction`, [subject.go](../../internal/archtest/subject.go)) names a `Subject` built or edited outside
`internal/authz` and `internal/api/edge`, and an exported function of `internal/api/edge` that hands out one for an endpoint it is given. A token bound to `customers` is refused on every other endpoint and an unbound token or a PAT is refused on
`customers` by default, so a leaked customer token works only on its endpoint and an employee token not on the customer's.

## What a refusal reveals

- A credential the endpoint does not accept answers like an unknown token: the body does not tell that the token is valid
  elsewhere. A type refusal makes no database lookup. The reason is recorded in `token.rejected` (`endpoint_not_accepted`)
  and in `quader_endpoint_credentials_refused_total`, never in the answer.
- A read the exposure does not admit answers the `404` of a missing resource, decided before the repository is looked up:
  a hidden file, a missing file, an unknown repository and a repository that requires authentication give the same bytes
  apart from `X-Request-Id`, for every subject (Q-EP-4, Q-EP-21). The audit event is `authz.denied` with reason
  `deny.exposure` and the endpoint's name.
- The list of formats names other endpoints of the installation to a signed-in caller only, and only where the endpoint asked takes no
  publish of a format: the hosts that take one, never an endpoint with exposure rules (Q-EP-25990;
  `TestR_EP_005_TheFormatListSaysWhereAScreenUploadIsServed`). An anonymous caller reads that the upload is not served here, and no host.
- A client setup, a guide and a repository's `boundHost` name another endpoint only where the one asked does not serve the format, only to a
  signed-in caller, and never on an endpoint with exposure rules, to the certificate subject or through a Bastion. An endpoint with
  exposure rules is named only where its rules show the caller the repository, so never by the guide of a class. A token bound to endpoints
  is told of those alone, here and in the list of formats (Q-EP-64020; `TestR_EP_005_TheClientSetupNamesAHostThatServesPackages`).
- A repository's `addresses`, a file's `downloadUrl`, the `url` of a file's link, the address ClamAV installations update from
  (`clients.address`), a format's `clientsBaseUrl` and a CI snippet name another endpoint by the same rule and to the same callers
  (`toldEndpoints` of [clients_host.go](../../internal/api/v1/clients_host.go)). Where none may be named, an address is missing and a CI
  snippet answers `409 ci_host_unknown`; neither says whether no endpoint serves it or the caller may not be told of one. Through a
  Bastion every address stays the Bastion's own (Q-EP-65420; `TestR_EP_005_EveryAddressForAClientNamesAHostThatServesIt`).
- A write on an endpoint with exposure rules answers `403 endpoint_read_only` whether or not its target exists, so the
  refusal reveals nothing either.
- A raw path of an npm repository under `/files/`, and an item of the items API, passes the ceiling with the package and the
  version the format gives it, so a rule's versions, range and pre-release setting hold for a tarball as for the npm route, and a
  listing of `<package>/-/` shows the exposed versions only. A path the format places in no package (a scope folder) is not
  exposed (R-EP-014, Q-EP-59; `TestR_EP_014_FilesOnAnEndpointWithRules`).
- A stored path that names a digest and no version (an image's manifest or layer) is asked of the format after the decision point
  ([kept.go](../../internal/files/kept.go), [Q-EP-119](../spec/endpoints.md#q-ep-119--a-file-stored-under-a-digest-is-exposed-as-the-format-exposes-the-digest)),
  so the raw files, their listing and search, the checksum files and the items operations hide what the registry hides:

  | Path of an image, rule exposes `1.x` | `/v2/` | `/files/`, items operations |
  |---|---|---|
  | tag `1.0`, its manifest and layers | served | served |
  | tag `2.0`, a manifest or a layer only `2.0` reaches | `404` | the `404` of a missing file, in no listing |
  | the tags list a remote stored | cut to the exposed tags | the `404` of a missing file |

  The same holds for the documents of every other format: a stored document that names no version is a missing file under `/files/` on an
  endpoint with rules (`FilesSeam.Unexposed`, [Q-EP-78360](../spec/endpoints.md#q-ep-78360--a-stored-file-whose-path-names-no-version-is-not-exposed)).
  An RPM's file name carries no epoch, so the format is asked too, and a package file is decided by the version of its row, its epoch
  included ([exposed_files.go](../../internal/formats/rpm/exposed_files.go), [formats/rpm.md](../spec/formats/rpm.md) R-RPM-029). A Composer
  archive whose address holds a hash in the version's place is decided by the version of its row too, and is a missing file where the row
  names none ([formats/composer.md](../spec/formats/composer.md) R-COMPOSER-027).

  An endpoint whose rules cannot be read exposes nothing, and a process without the ceiling does not start.
- A rule of a format without the versions dimension (the ClamAV definitions) admits every version of what its packages and paths
  name: the format cannot narrow versions, so its `prereleases` default narrows nothing either ([Q-EP-117](../spec/endpoints.md#q-ep-117--a-rule-of-a-format-without-the-versions-dimension-refuses-no-version)).
- Go's relayed `supported`, `latest` and tiles of the checksum database name no module and are decided on the repository
  (`catalog.Exposure.RepositoryPaths`, [Q-EP-118](../spec/endpoints.md#q-ep-118--a-path-that-names-nothing-the-repository-holds-is-decided-on-the-repository)):
  they are the public database's, the same whatever the repository holds, so they tell nothing of a hidden module, and a lookup is
  decided on its module. The grants decide them on the repository too ([Q-AUTHZ-460](../spec/authorization.md#q-authz-460--a-path-that-names-nothing-the-repository-holds-matches-every-grant-of-the-repository)).
- A listing on such an endpoint holds only the repositories with an enabled rule (`Readable`). A holder of
  `repositories:read-config`, who needs no read grant to list or read a repository's configuration, is bound by the
  exposure alone (`Decider.ExposedOn` in [ceiling.go](../../internal/authz/ceiling.go), through `edge.Access.Exposed`, used by
  [repositories_api.go](../../internal/api/v1/repositories_api.go) `visibleKeys`): on such an endpoint it lists the exposed
  repositories only, and `GET /api/v1/projects/{projectKey}/repositories/{repoKey}` of another one answers the `404` of a missing one, decided before the
  lookup (R-EP-014; `TestR_EP_014_ExposedBindsConfigurationReaders`, `TestR_EP_014_ConfigurationReadersAreBoundByTheCeiling`).
- The decision explanation (`POST /api/v1/authz/explain`) asked on such an endpoint describes a repository it hides as a missing one,
  byte for byte, for every caller, administrators included, and whatever `endpoint` the question names (`Engine.explains` in
  [explain_service.go](../../internal/authz/explain_service.go),
  [Q-AUTHZ-472](../spec/authorization.md#q-authz-472--the-endpoint-an-explanation-is-asked-on-decides-whether-the-repository-exists);
  `TestR_AUTHZ_024_AnEndpointThatHidesARepositoryExplainsItAsMissing`). Inside an exposed repository it answers a package or a path
  the endpoint hides with the exposure alone, does not name a deployment target the endpoint hides, and does not read the ownership of
  a name (`traceHidden` and `hideTarget` in [explain.go](../../internal/authz/explain.go);
  `TestR_AUTHZ_024_AnEndpointExplainsNoMoreOfAnExposedRepositoryThanItShows`,
  `TestR_AUTHZ_024_AnEndpointThatHidesADeploymentTargetDoesNotNameIt`).

## What a package document reveals

The ceiling decides a request; a package document lists many versions in one answer, so the format filters it with the
same rules (R-EP-018, [developer/endpoints.md](../developer/endpoints.md#package-formats-on-an-endpoint-r-ep-018-r-ep-019)).

- **One set of rules per answer.** The dispatcher reads the exposure view and the exposure fingerprint from the index the
  request decides on, and the view matches as the ceiling does (`ExposureView` in [exposure.go](../../internal/authz/exposure.go)),
  so a version a filtered document lists is one the ceiling lets the same caller download, and a hidden version is refused as
  an artifact. The rendition and the validator are keyed by the endpoint and the fingerprint: a rule change misses every cached
  rendition, and a `304` never confirms a copy that lists a version hidden since (`TestR_EP_018_ARuleChangeFailsTheEarlierValidatorOnEveryReplica`).
- **A version is judged as its package.** The view and check-exposure decide a package and each of its versions on the package
  document's path, and a version apart from its package only by the rule's `versions` dimension. A path pattern the format places
  inside a package (`acme-sdk/-/acme-sdk-2.0.1.tgz`, `acme.sdk/2.0.1/**`) is refused at the save with 422 `validation_failed` and the reason `pattern`
  ([authorization.md](../spec/authorization.md) Q-AUTHZ-255), so no rule hides a file while its version stays listed; a version is
  hidden on an endpoint by `versions`, which the documents and the ceiling apply alike.
- **npm** (R-NPM-048): `versions`, `time`, the dist-tags, `maintainers` and the top-level fields follow the exposed versions;
  `latest` moves to the highest exposed release, and the README of a hidden former `latest` is not shown (Q-NPM-39). A hidden
  version, a dropped tag, a hidden tarball and a package without an exposed version answer the `404` of a missing one, decided
  for a version before any lookup. `?write=true`, which returns the unfiltered document a write starts from, answers `403
  endpoint_read_only`. A merged or rewritten document is read the way `JSON.parse` reads it, so a member repeated in an upstream
  document cannot carry an unfiltered copy past the filter (Q-NPM-40). What stays visible: `time.created`, `time.modified` and
  `Last-Modified` (H-60).
- **NuGet** (R-NUGET-034): the version list and the registrations are narrowed row by row before they are rendered and paged
  (Q-NUGET-63). Their weak `ETag` is derived from the filtered rendering instead of the package's revision, the stored upstream
  digests of a remote or the merge fingerprint, so a push, unlist, relist or delete of a hidden version, and an upstream change that
  touches only hidden versions, leave a polling consumer with a `304` and the value it had
  ([documents.go](../../internal/formats/nuget/documents.go) `serveFiltered`, [handlers_remote.go](../../internal/formats/nuget/handlers_remote.go)
  `serveRemoteFiltered`, [handlers_virtual.go](../../internal/formats/nuget/handlers_virtual.go) `serveVirtualFiltered`, Q-NUGET-87;
  `TestR_NUGET_034_TheValidatorOnAnEndpointWithRulesFollowsOnlyWhatTheEndpointShows`,
  `TestR_NUGET_034_TheValidatorOfARemoteDocumentOnAnEndpointWithRulesFollowsOnlyWhatItShows`). The search decides every version
  by the read scope that holds the same rules, and a term meets only the versions the caller may read, so `totalHits` tells
  nothing of a hidden version (Q-NUGET-74). A package's place and the ID shown follow the latest version the caller may read
  (Q-NUGET-27240, Q-NUGET-27250; `TestR_NUGET_010_AHiddenVersionDecidesNeitherThePlaceNorTheID`). Through a virtual repository the virtual repository's rules
  decide, for the search as for the documents ([nuget-virtual.md](nuget-virtual.md), Q-NUGET-75).
- **Conda, Helm, CRAN**: a local Conda or Helm repository's index for a caller who reads some of its names has a validator and dates made
  from what it lists. A virtual Conda repository's index and a CRAN list made for one request state no time. The kept lists of CRAN and
  RubyGems and the kept indexes of a remote or virtual Conda repository have a validator made from their source's state, so that a `304`
  needs no rendering (H-60).
- **RPM** (R-RPM-029): a local or a virtual root's `repomd.xml`, its signature and the `primary`, `filelists` and `other` it names are
  cut to the exposed packages and versions and signed with the repository's key at the request (Q-RPM-93); the attached documents
  (`comps`, `updateinfo`, `modules`) and any other file of a tree answer the `404` of a missing one, because they name packages the
  endpoint may hide. A root's metadata name no package, so the ceiling decides such a path as the repository's
  (`catalog.Exposure.Documents`, Q-EP-115): any enabled rule of the repository admits it, and the cut is what keeps it to the rules; the
  grants still decide the path itself, so a grant limited to packages reads no root's metadata on any endpoint. A remote, whose metadata
  are its upstream's, is exposed whole, and a rule that would narrow it is refused (Q-RPM-92). The cut is signed with the key of the
  whole tree, so its signature does not say which endpoint it belongs to
  ([H-4178](../spec/formats/rpm.md#h-4178--a-client-cannot-tell-an-endpoints-cut-from-the-whole-tree-by-its-signature)). To a caller
  who may not fill a remote member, every caller of an endpoint that does not fill included, a virtual's cut lists that member's package
  only where the member caches it with the digest the metadata name, on any endpoint
  ([Q-RPM-96](../spec/formats/rpm.md#q-rpm-96--on-an-endpoint-that-does-not-fill-a-virtuals-cut-lists-what-its-remote-members-cache),
  [Q-RPM-98](../spec/formats/rpm.md#q-rpm-98--a-caller-who-may-not-fill-a-remote-member-reads-the-cut-on-every-endpoint)), so it shows
  no package that answers `404` there, nor what the member's upstream publishes beyond the cache. Which members the caller may fill is
  part of the cut's key, so a caller who may fill never reads the cut of one who may not, nor the reverse.
- **apk** (R-APK-025): a local or a virtual directory's `APKINDEX.tar.gz` and `Packages.adb` list the exposed packages and versions,
  cut at the request and signed with the repository's keys through the data port; a virtual's merge lets in of each member only what
  the view exposes, so it is signed once (Q-APK-74). The indexes name no package, so the ceiling decides them as the repository's, as
  RPM's metadata; the keys (`-/keys/`) are served where the repository is, since they verify the cut. A remote, whose indexes carry its
  upstream's signature, is exposed whole, and a rule that would narrow it is refused (Q-APK-75). The cut is signed with the keys of the
  whole directory, so its signature does not say which endpoint it belongs to ([H-4192](../spec/formats/alpine.md#h-4192--a-client-cannot-tell-an-endpoints-cut-from-the-whole-directory-by-its-signature)).
  A caller who may not fill a remote member, on any endpoint, gets of it only the packages it stored (Q-APK-49).
- **Member names.** On an endpoint with rules `formats.ServeRoute` words every error of a virtual repository's route as the addressed
  repository's, whichever format or engine returned it, and removes `Quader-Resolved-From` (Q-EP-56; H-294). The files address words its
  own (`errs.AsAddressed`), and a merged folder's entries carry no `resolvedFrom`. An answer there names the repository the
  caller addressed and no other; the replica's log holds at level `info` the sentence that was replaced, which names the member
  where the member's own sentence did. The management API names the addressed repository too, except in the operations on a
  repository's configuration, for its readers. The endpoint's mode travels with the subject of a request, so the files service, the
  resolution and a format word a member's answer as the addressed repository's whoever calls them. Quader's attestation
  names the repository that holds the file in what it signs, so it is served there through a virtual repository only where a rule of the
  endpoint is on that member, by the API, among an image's referrers and by digest alike (R-SIG-054,
  [H-5273](#h-5273--a-receipt-read-through-a-virtual-repository-tells-which-shown-member-holds-the-file)). One test asks every
  read operation of the API that takes a repository, through an endpoint with rules and through one without
  (`TestR_EP_018_NoReadOfTheAPINamesAVirtualRepositorysMember`, [H-5269](#h-5269--an-operation-that-names-a-member-in-a-state-no-test-builds-is-not-found)).
  Where an answer must tell members apart, on any endpoint, it carries a tag of the member's row ID
  (`formats.MemberTag`, [Q-EP-44290](../spec/endpoints.md#q-ep-44290--an-answer-names-a-member-of-a-virtual-repository-by-a-tag-of-its-row-id);
  what the tag gives away: [H-5270](#h-5270--a-members-tag-gives-its-row-id-to-who-tries-the-numbers)).
- **Cache state.** On an endpoint with rules no answer of a format route carries `Cache-Status`: `formats.ServeRoute` removes it
  when the status line goes out, whoever set it, the npm handlers, the remote engine, the virtual merge or the headers of an error
  ([serve.go](../../internal/formats/serve.go), Q-EP-60). It would tell that the repository proxies an upstream, when an item was
  fetched, and a negative entry's `404` from a hidden item's (`TestR_EP_018_NoCacheStatusOnAnEndpointWithRules`).
- **A format without a filter is not served.** A format without the exposure adapter (a dash in the column **Exposure rules narrow** of
  [format-capabilities.md](../developer/format-capabilities.md#access)) answers every read on an endpoint with rules with the `404` of a missing resource and every
  write with `403 endpoint_read_only`, and its repositories take no rule (Q-EP-57). Generic and ClamAV have an adapter that decides
  paths alone; the other formats narrow versions too (the table of [H-295](#h-295--a-version-list-no-kit-fixture-names-is-filtered-only-where-its-handler-calls-the-filter)).

## Which host a link to a page names

An answer on a further endpoint can link a page of the web interface: npm's search, Hugging Face's model URL, NuGet's link to an
unserved licence file, the "Ask for it at" of a delivery refusal, the "Your limits" and "Details" of the limits' and the gates'
refusals, the hints of the authentication stage, npm's web login and the device grant. The endpoint serves no web interface (Q-EP-13), so
every such link names another host, and a customer who reads it learns that host. `endpoints.<name>.ui_base_url` decides which
([endpoints.md](../spec/endpoints.md) Q-EP-112, Q-EP-113):

| `ui_base_url` | The links name | The browser logins, on an endpoint that takes an unbound personal token |
|---|---|---|
| unset (default) | `server.base_url` (needs `ui` on the default endpoint) | npm's web login, the device grant and Terraform's login open their page there |
| an origin | that origin, e.g. an address of the web interface the endpoint's readers reach | the same, on that origin |
| `""` | no host: each link is left out, the sentence stays | not offered: npm falls back to its legacy login (a token as password), the device grant answers `400 unauthorized_client`, Terraform's discovery lists no `login.v1` |

An endpoint that refuses the token of these logins, as a further endpoint does by default, offers none whatever the address. One that offers
them starts them without a credential, also with `auth.anonymous: false`
([Q-AUTH-3980](../spec/identity-and-authentication.md#q-auth-3980--an-endpoint-offers-a-browser-login-where-it-takes-its-token-and-the-logins-start-then-needs-no-credential)):
that is all such a caller reaches there.

The host is no credential and grants nothing; what it tells is where the web interface and the management API answer. An endpoint
for an audience that must not learn the main host sets `""` or an address meant for that audience. A Bastion names its own pages
whatever the setting (ADR-642).

## Upstream contact from an endpoint

With `cache_fill: false`, the default of a further endpoint, no request on the endpoint makes Quader contact an upstream
(R-EP-019): the subject carries the flag from the listener, the populate check refuses every subject, the remote engine serves
what its cache holds and answers an uncached item `403 populate_not_permitted` without a negative entry, and the virtual engine
treats such a member as a miss. A customer can therefore neither fill Quader's cache with packages of its choosing nor make
Quader's upstream traffic depend on its requests. Every prevented contact is counted in `quader_endpoint_cache_fill_refused_total`
(`TestR_EP_019_TheCacheFillPolicyOfAnEndpoint`).

With `cache_fill: true` the populate check decides as on the default endpoint. The action `cacheFillAction` names is asked of the
caller's own rights; the exposure has decided the read of the same package and path and is not asked again, since the client writes
nothing ([Q-AUTHZ-15390](../spec/authorization.md#q-authz-15390--the-action-of-cachefillaction-is-asked-of-what-the-caller-holds)).
What no rule exposes is fetched by nobody there.

## How long a change takes

A rule is a row of `endpoint_exposure_rule`. Every write runs in one transaction with the change-log note of the area
`authz` and its audit event; every replica rebuilds its grant index from PostgreSQL, so a narrowed or deleted rule stops
exposing within the bound of R-AUTHZ-028 (the integration tests hold it to `cluster.epoch_poll_interval` + 1 s), also with
Valkey stopped, and a replica that cannot confirm its index answers `503 authz_stale` instead of deciding on an old one. A
request that sends the write's `Quader-Authz-Epoch` in `Quader-Authz-Min-Epoch` sees the change at once. No rule is read from
Valkey; a forged change message costs at most an epoch read.

## Who can change what an endpoint exposes

| Capability | Holders (R-AUTHZ-010) | Allows |
|---|---|---|
| `endpoints:read` | `admin`, `security-admin`, `auditor`, `repository-admin` | the endpoint list with configuration and counts, the rules, the dry run (with `read` on the repository) |
| `endpoints:write` | `admin`, `security-admin` | creating, replacing, changing and deleting rules |

Exposure and grants are separate keys: `policies:write` alone cannot open content to an endpoint, and `endpoints:write`
alone cannot give anyone a right, because exposure only narrows. The endpoints themselves are configuration-file data and
have no write operation. The DNS name patterns of the admitted client certificates are answered to an instance administrator only; no
file path and no authority is. Updated and deleted rules carry a revocation-journal entry with the states before and after
(R-EP-020), written in the transaction of the change.

- **A session proves a recent sign-in for every write.** The four rule writes declare `x-quader-recent-auth: true`, and the shared
  authorization step answers `401 reauthentication_required` to a session whose interactive sign-in is older than
  `auth.sessions.recent_auth_window`, after it decided that the caller holds `endpoints:write` (R-API-007, Q-API-40). A token caller is
  not asked; its scope bounds it.
- **A repository takes its rules with it, and the trail says so.** Deleting a repository removes its rules through the foreign key; the
  delete hook records one `endpoint.exposure.deleted` per rule with the cause `repository_deleted` and the journal entry of R-EP-020,
  in the transaction that removes the row (Q-EP-25). The rules stopped exposing when the repository was marked `deleting`.
- **A merge patch does not merge over a concurrent change.** `PATCH` is written conditional on the revision it was computed on, also
  for `If-Match: *` (Q-EP-26).

## Rate limit of an endpoint

The class of `server.endpoint_rate_limits` an endpoint names is a cluster limiter per class, bucketed per endpoint and
token (or client address), in front of the management API's classes. The default, `external`, has the request figures of the profile
Standard. A token request of the registry is moved from the address's bucket to the token's once its credential holds, and is refused
there when that bucket is empty ([Q-EP-6670](../spec/endpoints.md#q-ep-6670--a-further-endpoints-class-has-the-request-figures-of-standard-by-default-and-follows-the-token-services-caller)). While Valkey is unavailable each replica admits its
share, the budget divided by the live replicas of its pool, so the cluster stays within the budget.

## What this does not cover

The gaps of the spec pages whose mechanism this page describes:

- [H-57](../spec/endpoints.md#h-57--a-further-endpoint-runs-with-every-credential-of-a-web-replica): a further endpoint runs with every credential of its role.
- [H-58](../spec/endpoints.md#h-58--exposure-rules-are-bound-to-an-endpoint-name): exposure rules are bound to an endpoint name.
- [H-59](../spec/endpoints.md#h-59--traffic-routed-to-the-default-endpoints-port-bypasses-exposure): traffic routed to the default endpoint's port bypasses exposure.
- [H-60](../spec/endpoints.md#h-60--package-level-metadata-reveals-activity-of-hidden-versions): package-level metadata reveals activity of hidden versions.
- [H-61](../spec/endpoints.md#h-61--exposure-follows-the-members-of-an-addressed-virtual-repository): exposure follows the members of an addressed virtual repository.
- [H-4192](../spec/formats/alpine.md#h-4192--a-client-cannot-tell-an-endpoints-cut-from-the-whole-directory-by-its-signature): a client
  cannot tell an apk endpoint's cut from the whole directory by its signature.

Where several endpoints with exposure rules show a repository, the client setup names the first by name to every signed-in reader of it,
whichever audience the reader belongs to: an installation whose default endpoint serves no packages and that has no endpoint with
`exposure: all` tells a reader of one audience the host of another's.

A CI snippet names the host an endpoint binds to a repository of the mapping (`host_roots`) to whoever may read the mapping's snippet,
whether or not that caller reads the repository.

### H-166 · A job that acts on behalf of a request decides without the request's endpoint

Stage: a background job or a command that decides for a request after the request is over.

Dormant: one job decides today, and it keeps the endpoint. The request-driven work that decides off the request's context, a collapsed fetch and a fan-out
over the members of a virtual repository, decides with the subject it was given, and the subject carries the endpoint, so it keeps
the ceiling; the item-delete job carries the endpoint and its cache-fill policy in the subject it stores (`authz.JobSubject`) and decides
every batch under that ceiling (Q-STOR-190, [file-transfer.md](file-transfer.md#a-delete-and-its-job)). A subject without an endpoint, which a job or a command has,
decides without an exposure ceiling, which is right for a maintenance job and wrong for one that serves a request's content
later. What makes it real: a job that decides on behalf of a request, started by a request on an endpoint with exposure rules,
and whose payload does not record the endpoint and does not put it on the job's subject.

### H-167 · The fallback share counts the replicas of one pool

Stage: the endpoint rate-limit classes while Valkey is unavailable (`replicaCount` of
[replica_count.go](../../internal/app/replica_count.go): the live replicas of this replica's role and pool, and every replica of the
role `all`).

Dormant: live only when replicas run in a pool that no endpoint names. Such replicas serve the endpoints without a pool, as the
replicas without a pool do, but each divides the budget by the replicas of its own role and pool, so the replicas without a pool
compute their share without them and the cluster admits more than the class's budget during the outage, at most by the ratio of all
serving replicas of the role to those without a pool. Subject: the protection of an external endpoint against one token's load. What
makes it real: a pool value without an endpoint, during a Valkey outage.

### H-294 · The code of a member's failure tells that the addressed repository reaches an upstream

Stage: the answer of a virtual repository's route on an endpoint with rules when a remote member fails and nothing else has the item
(`formats.ServeRoute`, Q-EP-56).

Live wherever a virtual repository with a remote member is addressed through an endpoint with rules. The detail names only
the addressed repository, but the kind and the code stay (`502 upstream_error`, `504 upstream_timeout`, `503
upstream_assumed_offline` or `upstream_pause` with `Retry-After`), so a consumer learns that the repository it was given resolves through an upstream
and when that upstream is failing. It learns no member name, no upstream host and nothing of the content; the `Cache-Status` of
the answer, which told the same and more, is removed on such an endpoint (Q-EP-60). Subject: the topology of
the addressed virtual repository. What makes it real: a deployment whose consumers must not know that a repository proxies a public
registry.

### H-295 · A version list no kit fixture names is filtered only where its handler calls the filter

Stage: the document handlers of every class of every format with an exposure adapter that narrows versions (R-EP-018).

Dormant. The filter is the format's call (Q-ARCH-257): nothing in the core stops a handler that serves a document on an endpoint with
rules without the format's filter over `rq.Endpoint.Exposure`, and the ceiling, which decided the package, would let every version of
that document through where the handler does not decide each version. Downloads stay bound by the ceiling. Kit check 35
([architecture.md](../spec/architecture.md) R-ARCH-010, Q-ARCH-1304, Q-ARCH-1306) serves the documents the fixtures name on an endpoint
whose rule hides one version, on the local, the remote and the virtual class, and fails a document that names it. Each narrowing
format fails the check with its filter taken out and passes it as built:

| Format | Virtual documents check 35 serves (local and remote: the `Exposure` and `Delivery` fixtures) | Taken out to show the check fails |
|---|---|---|
| npm | the merged packument, its dist-tags, its `latest` | `exposedDocument`'s filter on the class virtual |
| NuGet | the registration index of the three hives and a registration page, the flat container's version list | `exposes` in `virtualRegistration` and `virtualFlat` |
| Maven | `maven-metadata.xml`, `archetype-catalog.xml` | `readableVersions`; the view and the paths in `fetchable` of [archetypes_parts.go](../../internal/formats/maven/archetypes_parts.go) |
| Go | `@v/list`, `@latest` | `readable` of [filter.go](../../internal/formats/go/filter.go) |
| OCI | the tags list, which walks its members ([R-OCI-057](../spec/formats/oci.md#r-oci-057--the-exposure-rules-of-the-format)) | `exposedMask` and the ceiling of the members' and its own reads |
| RPM | the virtual's own `repomd.xml`, read on to its `primary` (`ExposureFixture.Virtual` and `Reach`, Q-ARCH-1358) | `keep` of [exposed.go](../../internal/formats/rpm/exposed.go) |
| apk | the virtual's `APKINDEX.tar.gz` and `Packages.adb`, read to their entries (`Reach`) | the view in `keep` of [virtual.go](../../internal/formats/apk/virtual.go) |
| Cargo | the merged index file (the `Merge` fixture) | not recorded; the filter is `readable` of [filter.go](../../internal/formats/cargo/filter.go) |
| Composer | the merged document of a package's releases (the `Merge` fixture) | not recorded; the filter is `readable` of [filter.go](../../internal/formats/composer/filter.go) |
| RubyGems | the virtual's built `versions` and the gem's `info` file (`ExposureFixture.Virtual`) | not recorded; the filter is `readable` of [filter.go](../../internal/formats/rubygems/filter.go) |
| pub | the merged listing of a package, a version's document and the advisories (the `Merge` fixture) | `readable` in `memberReadable` of [virtual.go](../../internal/formats/pub/virtual.go) |

NuGet's registration page, whose address names its bounds, is served on the local and the virtual class with a version between them
hidden, and on the remote class by the `Exposure` fixture's own remote case (`ExposureFixture.Remote`, Q-ARCH-1307), since the
`Delivery` fixture's refused version is the page's upper bound; taking the filter out of the remote page fails it.

Subject: what remains is a document route a format adds later without an entry in its `Exposure`, `Delivery` or `Merge` fixture, which
check 35 cannot find by itself, since nothing in a route says that its document lists versions. Every version list the eleven narrowing
formats (the rows above) serve today is in a fixture. What makes it real: such a route without the call. The checklist in
[developer/endpoints.md](../developer/endpoints.md#extension-checklists) asks for the fixture entry, and the check fails a narrowing
format with no virtual case and no local document at all.

### H-5269 · An operation that names a member in a state no test builds is not found

Stage: the answers of the management API on an endpoint with exposure rules, to who reads a virtual repository and not its configuration.

Live where such an endpoint serves the API. No answer names a member; these tell of one:

| Answer | Tells |
|---|---|
| `unreadableMembers` of the resolution | how many members the repository has |
| `decidedBy` of the resolution | the pattern of the claim or the pin rule that decided, without a claimant |
| The file search | two hits at one path where two members hold it; `disabled` where the member that holds the file is disabled |
| `origin.kind` of the two signature reports | `fetched`: the file came from an upstream, as [H-294](#h-294--the-code-of-a-members-failure-tells-that-the-addressed-repository-reaches-an-upstream) tells by a code |
| `cleanup.rule` of a file's or a folder's entry | the key of a cleanup rule of the member that holds it |

Subject: counts, a pattern and states; no name, no upstream host, no content.

Dormant: an operation that names a member only in a state the test does not build is not found by it. The test stops a merge; nothing
checks an answer's body when it is sent. What makes it real: such an operation, or a member that only one format's operation answers, for
which the test has no repository.

### H-5270 · A member's tag gives its row ID to who tries the numbers

Component: `formats.MemberTag`, in the paths, ids and URLs an answer of a virtual repository tells its members apart by.

Live. The tag is a hash without a key of the member's row ID, a number that counts up. Who holds a tag finds the number by trying, and
sees which entries share a member, which member was made first, and that one repository is a member of two virtual repositories. Subject:
numbers and groupings; the tag holds no key, no project and no name, and no operation takes the number in the place of a name or a right.
The number stands beside the repository's name only in an audit event's `resource.id`, in the job list and in the lock list, which the
roles of the instance read. What makes it real: a reader for whom the number of repositories of the installation, or that two virtual
repositories share a member, is confidential; or one who holds a tag and an audit export.

### H-5273 · A receipt read through a virtual repository tells which shown member holds the file

Stage: Quader's attestation read through a virtual repository on an endpoint with exposure rules (R-SIG-054, R-OCI-057).

Dormant until a rule of the endpoint is on a virtual repository and on one of its members. Subject: that the member holds the file, and for
a remote the upstream its receipt names, also where the member's own rule does not expose the file; no content. Among an image's referrers
only a local member's. What makes it real: a member shown for other content than the virtual repository serves.
