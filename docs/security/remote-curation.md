# Curating a remote repository

Status: specified on 2026-11-23 ([remote-curation.md](../spec/remote-curation.md)); the delivery rules (R-CUR-001 to R-CUR-006,
R-CUR-017), the downloads ahead with their queue (R-CUR-010 to R-CUR-013), and the examination, the requests and the retention
(R-CUR-014 to R-CUR-016) and the catalogue (R-CUR-007 to R-CUR-009, R-CUR-028) are built.
The perspective of this page is what the curation of a remote repository lets a person make Quader do and show: what a search of the
upstream tells its operator and shows its caller, which hosts it reaches, what a delivery rule keeps from a client and what it does not,
who can make Quader download how much, and what is kept of content that no client may get.

## The parties

```
 person (session + CSRF, or token) ──management API──▶ api: catalogue, rules, requests, downloads ahead
        │                                                │ reads through the repository's upstream client (egress policy, TLS,
        │                                                │ credential policy, background slot, circuit read only), stores nothing
        │                                                ▼
        │                                         upstream registry, and the catalogue hosts its preset declares
        │                                                ▲
        └── a POST queues rows ──▶ worker: remote-download ┘ stores through the remote engine: the format's gate,
                                                             the vulnerability miss gate, integrity checks, the item store
 client (token) ──package protocol──▶ packages: the rules decide before a fill (no upstream request), at the serve point
                                                  (the fourth check of the one decision) and in documents
```

| Party | Trusted with | Not trusted with |
|---|---|---|
| A reader of the repository (signed in) | browsing the catalogue (in mode `onlyAllowed`: what is delivered; a lookup of anything else names it without its versions), asking for an allow of what they may download, downloading one delivered version at its own charge | the rules' notes; examination fetches; bulks; what a request's examination found, its own included |
| A holder of `manage` (Maintainer, Owner) and the administrator | the rules, requests, examination fetches and bulks within their bounds | the mode and the repository's switches (configuration: Owner, `repositories:write-config`); a gate's release (triage) |
| The upstream and the hosts its preset declares | the answers the catalogue shows, as text within bounds | anything stored by a catalogue call; a host a person names |

## What a search tells the upstream, and what it shows

- A search sends the person's text, the page and the filters to the upstream, from Quader's address, with the repository's credential
  where the upstream receives it (the upstream origin and `extraHosts` entries with `sendCredentials`); a catalogue host of a preset
  receives no credential unless its preset says so, and none of the five formats' presets does (R-CUR-008, R-OCI-038). The upstream's
  operator therefore learns what the installation's people look for, under the installation's account ([H-1720](#h-1720--a-search-tells-the-upstreams-operator-what-people-look-for)).
- The search guard (`Routing.Protects`) withholds a term a blocking rule, an exclude pattern, their stems or a global claim covers, and a
  namespace one of them covers whole (`acme` of `acme/*`; `@acme` and `acme` of `@acme/*`), so an internal name a block protects is not
  sent upstream (R-CUR-002, R-CUR-008, Q-CUR-278):

  | What the catalogue would send | Asked of the guard | Withheld |
  |---|---|---|
  | a search | the query, each word, the level searched in and each level above it | an empty page with the note `guarded` |
  | the listing of a level | the level and each level above it | answered from what the repository holds, with the note `guarded` |
  | a lookup by exact name, its versions, a version's README | the name and each level above it | answered from what the repository holds, with the note `guarded`, or `guardedPart` where that is a part of the version list; never "the upstream has no such name" (Q-CUR-280) |
  | the link to a provider's site | not per term: the guard cannot see the typed text | the link carries no text wherever something can be protected (Q-CUR-279) |
  | a reader's ask for an allow | the name and each level above it | neither checked at the upstream nor examined; the ask answers `201` (Q-CUR-282) |
  | the check of an allow, a download ahead's preview | not asked: a decider's explicit act | sent |
  | the shadowing check of a first publish or a configuration change | not the guard: the rules' decision on the name itself, as at a client's read | nothing sent, the member counts as not serving the name ([Q-REPO-1440](../spec/repositories-and-proxy.md#q-repo-1440--a-name-a-remotes-rules-do-not-deliver-is-not-served-and-its-upstream-is-not-asked)) |

  A client's own query is held to the same guard, on a remote and through a virtual repository
  ([Q-CUR-1350](../spec/remote-curation.md#q-cur-1350--a-query-names-no-package-the-remote-keeps-from-its-upstream-and-a-search-text-is-read-word-by-word)):

  | What a client sends | Asked of the guard | Withheld |
  |---|---|---|
  | a query about one package: a version range, a Conan pattern of one name, a branch, a page of tags | the rules' decision on the package; on a remote addressed directly the global claims | answered from what the remote holds; Go answers `403` with the reason |
  | the lookup of an Ansible role by owner and name | that name exactly: blocks, claims, pin rules ([Q-ANS-1360](../spec/formats/ansible.md#q-ans-1360--a-role-lookup-of-a-protected-name-is-not-sent)); in mode `onlyAllowed` with rules on role numbers, whether it is the name of an allowed role ([Q-ANS-30180](../spec/formats/ansible.md#q-ans-30180--a-remote-that-allows-roles-by-number-looks-up-those-roles-alone)) | no role found |
  | one exact name in a search: NuGet's `packageid:` and autocomplete's `id` | that name exactly: blocks, claims, pin rules, exclude patterns (those of the virtual repository included); not the stem of a protected prefix ([Q-CUR-2660](../spec/remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)) | what the remote holds |
  | a free text: NuGet, VS Code, Cargo, Conan's pattern over several names, Ansible's role search | each word that is a name of the format | what the remote holds, or an empty page |

  A client's search also withholds, in mode `onlyAllowed`, every term no allowing rule covers (`Routing.KeepsAway`); the catalogue does not, since a reader finds there what is not allowed yet and asks for it (R-CUR-009). A
  download ahead's preview of a section and the check of an allow are not held back: each is a decider's explicit act for what the
  rules keep away (R-CUR-014, Q-CUR-281). A reader's ask tells no more than the reader's lookup: in mode `onlyAllowed` it asks the
  upstream nothing, in either mode nothing for a withheld name, and answers `201` whether the upstream has the name or not; the allow
  checks it (Q-CUR-282). A block of part of a namespace (`acme/internal-*`) protects its names, not the namespace, which stays browsable.
- The catalogue and the download queue tell a caller only names the caller may read ([Q-CUR-343](../spec/remote-curation.md#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)):

  | Caller | Queue, bulks, syncs of a package | Bulks and syncs of a sub-section | Catalogue |
  |---|---|---|---|
  | reads the whole repository | all | all | every hit the rules show |
  | reads some names (a token's packages, an endpoint's exposure), with or without `manage` | those names; the rest `404` | with `manage`, or the caller's own | those names; a lookup of another is "not found" and asks the upstream nothing |
  | reads an unlisted generic remote by its level | `404` | `404` | `404` |

  A read of the index names a level, no package, and shows to every reader of the queue. A request's examination stays the deciders'
  (Q-CUR-283). What still shows: [H-4859](#h-4859--a-reader-of-some-names-learns-that-others-exist).
- With an upstream credential the catalogue shows what that credential sees: a private registry's packages to every signed-in reader of
  those names in mode `allExceptBlocked`, and to its deciders in mode `onlyAllowed`
  ([H-1722](#h-1722--the-catalogue-shows-what-the-upstream-credential-sees)). In mode `onlyAllowed` a reader's search and levels list
  what is delivered and count the rest, and a reader's lookup hides what the search hides: a package that is not delivered answers its
  name, its state and `note: notAllowed`, with no version, no description and no README, and nothing is asked of the upstream
  (R-CUR-009, Q-CUR-280):

  | Caller in mode `onlyAllowed` | Search, levels | Lookup of a delivered package | Lookup of one not delivered |
  |---|---|---|---|
  | reader | delivered hits, a count of the rest | versions, README | name and state, `notAllowed`; README `404` |
  | `manage` (who decides) | every hit | versions, README | versions, README |
- Every text the upstream sends (a description, a version's flags) is shown as plain text, cut at 1,000 characters; no markup of an
  upstream is rendered. The search requires a signed-in caller: an anonymous caller cannot drive upstream searches through Quader.

## Which hosts the catalogue reaches

- The upstream's origin and its `extraHosts`, and the catalogue hosts a format's preset declares (`hub.docker.com` for Docker Hub,
  `gitlab.com` for GitLab, the replication host of the public npm registry that the mirror already reads, `ollama.com` for a model's
  tags page at a person's lookup alone, [formats/ollama.md](../spec/formats/ollama.md) Q-OLL-65, Q-OLL-75). A person never names a host:
  a repository whose URL is no preset's has no catalogue host, so a second host cannot be used for a request forgery (R-CUR-008,
  Q-CUR-15). Every host passes the egress address policy at connect time ([egress.md](egress.md)).
- A bulk download's expansion reads the same catalogue and reaches the same hosts but `ollama.com`, whose page it never reads: it plans an
  Ollama model from the tags the last lookup kept and the tags the remote holds (Q-OLL-76), a catalogue host without the repository's
  credential, also where an `extraHosts` entry with `sendCredentials` names the same host (GitLab's `gitlab.com`); the fetch of a
  queued version's files reaches only the upstream, its `extraHosts` and the format's mirror hosts, so a catalogue host never serves an
  artifact (Q-CUR-167).
- A redirect of a request to a catalogue host follows the redirect rules of the remote (R-REPO-039) and, as a discovery request of a
  mirror, only to the same host name ([egress.md](egress.md#requests-of-a-mirrors-discovery)).
- Docker Hub's repository search is an endpoint its operator does not document; it is used with a fallback that turns the search off
  when its answer is not of the expected shape ([H-1723](#h-1723--docker-hubs-search-is-an-endpoint-its-operator-does-not-document)).

## The bounds on what an upstream answers

- A document the catalogue reads is at most 64 MiB and parsed as a stream; a call ends after 20 s; a page holds at most 50 hits, 200
  entries of a level or 100 versions; a text is cut at 1,000 characters (R-CUR-008). The catalogue's cache keeps parsed pages, 32 MiB per
  replica, never a document's bytes, and nothing it keeps is served to a client. A page that found nothing is kept only when the call
  asked the upstream, so the period still spares an upstream's budget; a not-found answered from Quader's own rows (Debian) is asked
  again, against the database and not the upstream (Q-CUR-164).
- A whole document a format reads for every call (a Helm remote's index while the remote stores none) is kept parsed per replica within
  another 32 MiB, a form above a quarter of it not kept, and read again after the period only conditionally (Q-CUR-296). The keeper is
  shared by the people who browse the repository, as the cache is; a call the search guard withholds is lent none, so a guarded lookup
  never answers from it. A list a format gathers page by page (an image's tags) is kept there too, the part of a read the budget stopped
  included ([Q-CUR-299](../spec/remote-curation.md#q-cur-299--a-list-the-budget-stops-is-answered-in-part-and-read-on-where-it-stopped)):
  whoever may look a package up fills it, every page paid from their budget and the repository's, and a part is never cached as a page
  nor taken for the whole list by a bulk or an allow's check.
- A catalogue call stores nothing in the repository's cache, its rows or the negative cache: browsing never populates, so the rule that a
  session cookie never fills a cache (R-AUTHZ-008) holds for it unchanged. The one request that asks whether an upstream which refused a
  folder still serves a stale copy of another stores nothing either
  ([Q-CONDA-69390](../spec/formats/conda.md#q-conda-69390--a-refused-form-of-a-subdirs-index-is-passed-over-and-is-missing-only-with-a-proof)).
  Which folders are refused or missing is kept in the replica's memory alone
  ([Q-CUR-18550](../spec/remote-curation.md#q-cur-18550--the-catalogue-remembers-a-folder-the-upstream-refuses-or-does-not-have)).
- A failure's excerpt in the download queue is the first 512 bytes of the upstream's answer as printable text with known secret shapes
  scrubbed (`observability.Scrub`), and the address is kept without its query, because a CDN's signed address carries a credential in it
  (R-CUR-011). The tab **Downloads** shows them as text (Angular's interpolation into a `pre` and a `code`), never as markup, so an
  upstream's error page cannot put an element or a script into the screen (R-CUR-018).
- A rate-limit answer keeps, besides its excerpt, only the headers of a fixed list (`Retry-After`, the `RateLimit` fields and the
  `X-RateLimit-` three, each at most 200 bytes): a registry's own header of its limit can name the address the limit counts, which is the
  installation's address on the internet, and is never kept (Q-CUR-174).
- What the upstream wrote goes only to who can act on it; the API decides it per reader, the screen renders what it gets
  ([Q-CUR-268](../spec/remote-curation.md#q-cur-268--what-an-upstream-wrote-into-a-failure-is-shown-to-who-manages-the-repository-or-started-the-row)):

  | Part of a failure | A holder of `manage` | The row's or bulk's starter | A reader of the configuration | Any other reader |
  |---|---|---|---|---|
  | class, step, code, file, status, Retry-After, the limit's times | yes | yes | yes | yes |
  | the attempt's details of DL-WHY: side, retry decision, bound, bytes received and expected, the exchanges' method, status, content type, bytes and time, the trace and job IDs, the earlier attempts, the stages | yes | yes | yes | yes |
  | the address asked and the exchanges' addresses; the limit's `upstream` of an upstream that is no preset | yes | yes | yes | no, `addressWithheld`; the preset's name (`upstreamName`) or "the upstream" in their place |
  | Quader's sentence | yes | yes | yes | where it names one of those hosts, composed again without them and without the engine's words |
  | the excerpt, the limit's headers, the address the upstream named (`target`) of a row or a bulk, the host a redirect ended at | yes | yes | no, `upstreamWithheld` | no, `upstreamWithheld` |
  | the same of the list's limit and of a preview's `failure` (no starter) | yes | — | no, `upstreamWithheld` | no, `upstreamWithheld` |

  A reader of the configuration holds `repositories:read-config` or is an Owner of the repository's project, the reader of the full
  document (R-REPO-010). So the settings, a bulk's line and a failure name an internal host to the same people
  ([Q-CUR-325](../spec/remote-curation.md#q-cur-325--the-address-a-failure-names-follows-the-configurations-consumer-view), the owner's,
  built by DL-WHY-8). Quader's sentence never repeats a refused address. A reader still learns that the limit holds and until when
  ([H-1883](#h-1883--a-reader-of-the-queue-sees-that-the-upstreams-quota-is-used-up-and-when-it-returns)).
- **The address a stored file came from** follows the same line
  ([Q-CUR-344](../spec/remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view)):
  every reader is told it where the remote's upstream was a preset of its format when the file was fetched and the remote asked without a credential
  of its own, since a registry's host can hold private content beside the public. That is decided once, at the fetch, and stored with the file, so a copy, a move, a restore and a later change of the upstream keep the answer
  ([Q-CUR-93310](../spec/remote-curation.md#q-cur-93310--whether-every-reader-may-be-told-a-files-address-is-decided-at-the-fetch-and-stored-with-the-file)).
  Any other address is told only in the remote itself, to who manages it or reads its configuration, and to nobody at a copy in a local
  repository. The upstream decides and not the address's host, so an organization's private path on a public host such as ghcr.io is
  withheld; and so is an address a document named on a host that neither is the preset's nor is named by it, where the repository's own
  `extraHosts` let the request go. One question, `tellsUpstreamAddress` of [upstream_address.go](../../internal/api/v1/upstream_address.go), answers
  for the file's description and for the origin of its signatures, and by itself leaves no refusal in the audit log; a receipt
  attestation, one signed document for every reader, names only an address every reader is told (`originOf` of
  [attest.go](../../internal/signing/attest/attest.go)). Open:
  [H-5042](#h-5042--a-receipt-issued-before-the-rule-keeps-the-address-it-names).
- **The details of an attempt** (R-CUR-035, R-CUR-036; decided in
  [Q-CUR-314](../spec/remote-curation.md#q-cur-314--what-quader-knows-of-an-attempt-goes-to-every-reader-what-the-upstream-wrote-to-who-acts-on-it)).
  Built: kept by DL-WHY-1 and DL-WHY-2, answered since DL-WHY-3 by one function for every answer that carries a failure, `failureView` of
  [remote_downloads_api.go](../../internal/api/v1/remote_downloads_api.go), so a row, the list, a bulk, the limit and a preview draw the
  same line (`TestR_CUR_036_TheDetailsGoToTheirReaders`, `TestR_CUR_036_APreviewThatCouldNotReadTheVersionsSaysWhy`). The holder of
  `manage` of the table includes the system role `admin`; reading the configuration alone (`repositories:read-config`) lifts the line of
  the addresses, never that of the upstream's words.
  - What Quader measured or decided goes to every reader of the queue, because it says why and holds no word of the upstream's: the bytes,
    the times, the status, the stages, the trace ID. A trace ID opens nothing by itself; the logs it finds are the administrators'
    (R-OPS-018), so it lets a reader hand a case over without the log.
  - What the upstream wrote stays on the line of Q-CUR-268, now with the host a redirect ended at, which a CDN or a mirror network names
    and the remote's configuration does not.
  - **No credential is kept.** An exchange keeps its method, its address without the query, its status, its content type (at most 100
    bytes), its bytes and its time; no request header (so no `Authorization`, no cookie, no token), no request body, no answer header but
    the limit's of Q-CUR-174. The engine's record of an attempt's last answer ([attemptlog.go](../../internal/proxy/attemptlog.go)) has
    no field for a header or a body, and the address it keeps is parsed without its query. The excerpt, kept now also of a success the
    format refused, has the query and fragment of every URL in it cut to `?…` before `observability.Scrub`, whatever the parameters are
    called, so a signed address inside a document loses its signature as the address member does
    (`TestR_CUR_035_AnAttemptRecordsItsExchanges` sends a header, a cookie, a token, a body and a query and finds none in the failure).
  - **The upstream's answer is untrusted text**: at most 512 bytes, printable ASCII, shown by interpolation into a `pre` (never as HTML or
    Markdown), wrapped in its row (R-UI-299). A failure's document is bounded at 8 KiB: the excerpt goes first, then the oldest earlier
    attempts, then every free text is cut to 512 bytes (`Failure.Fit`).
  - Open: [H-4481](#h-4481--the-starter-of-a-row-reads-an-internal-upstreams-words-without-reading-the-configuration),
    [H-4482](#h-4482--a-secret-the-scrub-does-not-know-reaches-who-reads-the-upstreams-words). The version row and the top bar's
    downloads answer a failure drawn by the same line, and the tab Upstream names the upstream of a level it does not have by the same
    rule ([Q-CUR-331](../spec/remote-curation.md#q-cur-331--the-version-row-and-the-top-bar-answer-a-failure-as-the-queues-list-does),
    [Q-CUR-332](../spec/remote-curation.md#q-cur-332--the-tab-upstream-names-an-upstream-that-is-no-preset-as-a-failure-does)).

## An upstream's README, read through

What the tab Upstream shows of a package that is not stored (R-CUR-028): the facts of its newest version and its README.

- **Content.** The README is the upstream's: Markdown goes through the README renderer and its sanitizer, an upstream's HTML (the
  Galaxy's docs-blob, a role's content) through the sanitizer as it is (R-UI-008, R-ANS-039), on the server; the screen binds the result
  as a stored README's, where Angular's sanitizer and the Trusted Types policy are further layers. An external image becomes a link, so
  no request leaves the reader's browser for the upstream or a host it names, except the origins an operator lists in
  `ui.readme.external_image_origins`, as for every README. The facts are plain text; an address is a link only for http and https and
  leaves Quader with `rel="nofollow noopener noreferrer"`.
- **Hosts.** The README is asked through the catalogue's lent upstream: the upstream's host, an `extraHosts` entry or a declared
  catalogue host, never from https to cleartext, within the egress rules (R-CUR-008). An address the upstream names that the repository
  does not reach (NuGet's `ReadmeUriTemplate` on another host) is not asked; the screen names the host. A redirect of the request is
  followed as a discovery request's is ([egress.md](egress.md#requests-of-a-mirrors-discovery)).
- **The wiki.** The README is wiki content (R-AUTHZ-034): the handler asks the wiki of the repository for the package before anything is
  sent, and a reader who may not read it gets the `404` of a package without one; the facts, which are no wiki content, show to every
  reader of the tab. The delivery rules decide what is delivered, not what is read: a blocked package shows its README to who may
  decide on it (Q-CUR-267). In mode `onlyAllowed` a reader asking the README of a package that is not delivered gets the same `404`, and a
  name the search guard protects is answered from what the repository holds, never asked upstream (Q-CUR-280).
- **Nothing is stored.** No cache entry, no item, no row, no audit event; the README's text is kept in the catalogue's per-replica cache for
  its period, at most 1 MiB each within its 32 MiB, and served only to a reader the handler let through. It spends the catalogue's budget
  like every request, and waits while the upstream's rate limit holds the queue.

## What an upstream's rate limit holds back

- A rate-limit answer longer than 10 s ends a run of the queue and holds the repository's queue until the upstream's time, or the queue's
  back-off of up to an hour (R-CUR-011, Q-CUR-170 to Q-CUR-172): no row starts and a bulk's expansion asks nothing, so the installation does
  not send a request per waiting row into a limit, and after the time one row asks first. The attempt is not counted, so a limit cannot
  end a row `failed`. A mirror pass of the repository shares the hold: its waits write it, and no pass starts while it holds, so the two
  learn one limit once; a client's fetch does not read it ([H-1882](#h-1882--a-clients-fetch-asks-an-upstream-whose-limit-holds-the-queue)), and a limit without a time is probed with one request per
  hold ([H-1881](#h-1881--a-limit-without-a-time-is-probed-about-twelve-times-in-six-hours)).

## What a rule keeps from a client, and what it does not

- A rule binds every caller on the package protocols and `/files/`, administrators included, and a link that takes stored content into
  another repository (an OCI mount, a push through a virtual repository) asks it as a pull of that content would (R-STOR-008, `Host.linkable`).
  On a client's request it decides before
  any upstream request, so a name the rules do not deliver is never asked of the upstream by a client: the dependency-confusion
  protection of the former patterns holds (R-CUR-002, R-CUR-003).
- What the rules refuse gives no digest either: the checksum file of a stored file asks the rules for that file, on a remote and for each
  member of a virtual repository ([Q-CUR-440](../spec/remote-curation.md#q-cur-440--the-digest-of-a-stored-file-is-told-only-where-the-rules-deliver-the-file)).
- Through a virtual repository a remote member's rules answer before its cache is read, so neither a download nor the explanation of a
  path tells whether a refused file is stored ([Q-REPO-2271](../spec/repositories-and-proxy.md#q-repo-2271--a-remote-members-delivery-rules-answer-before-its-cache-is-read)); a package file no index lists is the exception, and the explanation of one
  whose name does not carry its version ([H-5065](#h-5065--a-file-whose-name-does-not-carry-its-version-still-tells-a-reader-who-may-not-fill-whether-it-is-stored)).
- At the serve point it is the fourth check of the one decision, after what was found in the content; through a virtual repository the
  walk goes on to the next member; through a Bastion the main installation decides, and a narrowing reaches a Bastion's cache as a
  `content` entry of `repository.narrowed` (R-CUR-004).
- A file is held against the version the rules hold, never a spelling of it: a Debian pool file's name has no epoch, so a stored one is
  decided by the version with epoch its own control data declares, which its fill wrote as its version row, and one not stored by the
  version its parsed index lists; one not stored that no parsed index lists is refused with a 404 while its package's decision depends
  on the version (R-DEB-036). A file whose control data and the index row of its digest disagree is not stored. The architecture and the
  extension of a pool file's name are read whatever their case, so `hello_1.0_amd64.DEB` is held to the rules of `hello`. A package file
  whose name has another form is decided by the package its index row or, once stored, its control data names; one that nothing names is
  refused in `onlyAllowed`, and with any other rule no byte of it leaves before its control data was read
  ([Q-DEB-17210](../spec/formats/debian.md#q-deb-17210--a-package-file-of-another-name-is-decided-by-the-package-its-index-or-its-control-data-names)).
  An RPM package file is decided the same way, by its row in the parsed `primary` or by its header. One no row lists is held until its header
  was read, in both modes, and refused at once only where the rules refuse the package its name says whole
  ([Q-RPM-85330](../spec/formats/rpm.md#q-rpm-85330--the-rules-and-the-check-of-a-remotes-package-go-by-its-row-else-by-its-header)).
- A remote of a format without package names is decided on the file's path (R-CUR-001): its `section` rules are path patterns whose `*`
  stays within one segment, matched on the cleaned path the dispatcher hands the format (`Request.Path`); `repository.CleanPath`
  answers `400` for a `.`, `..` or empty segment and decodes escapes once, so no spelling of a path goes around a block. Nothing else names such a file: a rule, request, bulk or sync that names a package answers `422`.
- A remote created from a preset may start with rules: the preset's sections, or those its creator names, are written once, in the
  create's transaction together with the mode, so no such remote exists with one and without the other; the well-known repository gets
  them from the reconcile that creates it. Afterwards only who may write rules changes them (R-CUR-005), and no write of the document
  carries them ([R-REPO-062](../spec/repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)).
- A replica that cannot read a repository's rules decides nothing on them: the operations of the queue, the catalogue and the requests
  answer `503`, and a step of a sync queues nothing and is repeated ([Q-CUR-110](../spec/remote-curation.md#q-cur-110--the-ports-of-the-domain-package-speak-in-a-repositorys-id-and-the-decider-reads-no-database)).
  A client's request is decided on the rules of the repository it loaded, so without the snapshot it is not served at all.
- A rule is no security check: it says what a repository delivers, not that delivered content is safe. The malware gate, the
  vulnerability block and the signature gate judge a delivered version as before, and an allow lifts none of them (R-CUR-014).
- What a rule does not reach: content by digest of an image whose tags are partly allowed ([H-1724](#h-1724--a-blob-of-a-refused-tag-can-be-fetched-by-its-digest-when-the-image-is-partly-allowed));
  the indexes of a Debian remote addressed directly, which list what its rules refuse ([H-1726](#h-1726--a-debian-remote-addressed-directly-lists-what-its-rules-refuse));
  the metadata of an RPM remote addressed directly ([H-5281](#h-5281--an-rpm-remote-addressed-directly-lists-what-its-rules-refuse));
  another file than the listed one from a remote that neither compares checksums nor stores packages ([H-5282](#h-5282--a-remote-that-compares-no-checksum-and-stores-no-packages-decides-by-the-upstreams-list));
  a replica that has not rebuilt its snapshot ([H-132](repository-model.md#h-132--a-replica-enforces-the-previous-repository-settings-until-its-snapshot-is-rebuilt)).
- A narrowing (a block added, an allow removed, a range of versions set on a package's allow, the mode set to `onlyAllowed`) is
  journaled, so a restore keeps it; a widening is not. The replay of a range keeps the narrower of the restored and the journaled one and
  never widens: a removed allow with a range is not replayed where the package would then be delivered whole (R-CUR-026, Q-CUR-225).
- A range of versions (R-CUR-026) is compared in the format's own order, the one every list of the format shows; a string the format
  does not rank as a version (an image's `latest`, a branch tag) lies outside every range, so a range cannot be passed by a tag name that
  points at an image outside it (Q-CUR-223). A manifest by digest of an image with a range is decided by the stored tags that name it, as
  with version rules (Q-CUR-230); a blob stays reachable by its digest
  ([H-1724](#h-1724--a-blob-of-a-refused-tag-can-be-fetched-by-its-digest-when-the-image-is-partly-allowed)). A bound the store cannot have
  written (on a block, in a format without an order, a bound the format does not rank) makes the snapshot load the repository disabled
  (fail closed).
- A switch (R-CUR-024) is decided by the server in its own transaction, under the rule set's row lock, against the rules and the mode as
  stored; it is a rule's write for who may (`manage`, the administrator) and journals its narrowings as one. The change of the mode to
  `onlyAllowed` writes its allows first (`allow-stored`, R-CUR-025), a widening that is not journaled
  ([H-2020](#h-2020--a-restore-to-a-point-before-allow-stored-refuses-the-packages-it-allowed)).

## Who can make Quader download how much

| Who | What | Bound | Charged to |
|---|---|---|---|
| A reader who may populate | one delivered version, through the management API | the person's upstream budget and the remote's ceiling (R-LIM-037), one row per version, the waiting rows of the repository | the person |
| A reader of the package who asks for an allow | the examination of the version asked (of a package, its newest) | 20 open requests per person and repository; the person's budget | the person |
| A reader who may populate, or a holder of `manage` | the index of one level of a Debian, RPM or apk remote (Read the index, [remote-curation.md](../spec/remote-curation.md) Q-CUR-270), by a click on it or on the button a lookup offers, or by the screen at once when the person asks a lookup with the tab's field that no read index answers (Q-CUR-297, Q-CUR-301) | the person's upstream budget, one row per level while it waits or runs (`409 already_queued` otherwise) and none for an hour after it failed (`409 index_read_failed`) unless the person sends **Try again**, the waiting rows of the repository, the format's bounds of an index (R-DEB-023, R-RPM-016, R-APK-015); the screen reads the levels the remote names, one after the other, each once: a name no level lists reads them all, once per remote. Measured on 2026-12-19, compressed: Debian's `stable` 20,699,584 bytes (one suite); Rocky's four roots 12,575,659, Alma's 18,902,014, CentOS Stream's three 6,167,279, openSUSE's three 17,614,542, Fedora's one 16,301,442, EPEL's one 4,608,607; Alpine's two directories 3,052,440, OpenWrt's seven 1,392,584 | the person |
| A holder of `manage` | one version for examination; every version of a package; a sub-section | per bulk 10,000 versions and 100 GiB, the waiting rows (10,000) and at most four running rows per repository, never more than its background share, the background share of the fetch slots, the upstream's throttling | nobody: system work, recorded with the person ([H-1725](#h-1725--a-holder-of-manage-can-make-quader-fetch-up-to-a-bulks-bound-without-a-ceiling)) |
| A holder of `manage` | a sync: every version of a package or a sub-section again at every interval ([remote-curation.md](../spec/remote-curation.md) R-CUR-027) | a bulk's bounds per run, one run of a sync at a time, the repository's interval (at least five minutes, an hour by default), 100 syncs per repository, `remote.syncs.maxBytes` and `remote.syncs.paused` (configuration), only what the rules deliver | nobody: system work, the run's event names `system:download-sync` ([H-2030](../spec/remote-curation.md#h-2030--a-syncs-reads-of-the-upstream-have-no-budget-over-time)) |
| An administrator | a mirror's scope | `remote.mirror.include`, `maxBytes` | nobody (Q-LIM-19) |

- A lookup itself fetches nothing for the index: it is a GET with the session cookie, which never fills (R-AUTHZ-008). The read is the
  screen's `POST …/downloads` with the CSRF token and the populate right a click sends, started only by an act in Quader's own page: the
  person's submit of the tab's field, or a click. A lookup opened from an address, which a link of another site can be, offers the read
  as a button and starts nothing, so a link, a prefetch or an image never makes a browser fill what the remote does not store
  (Q-REPO-626 of [repositories-and-proxy.md](../spec/repositories-and-proxy.md)). A reader without the right is told how an index is
  read and offered no button; the server decides the right again at the start. A read that failed holds its level for an hour: a start
  answers `409 index_read_failed` with the failed row, and only `"again": true`, the person's **Try again**, starts it sooner; a lookup goes
  on to the next level the remote names, so a failure makes no lookup read a level twice. A root or directory the remote does not name is
  read only when a person enters its path in the tab's field or an API client names it: the format accepts a path below the upstream's
  address alone
  ([H-4265](#h-4265--a-failed-read-of-the-index-is-fetched-again-by-try-again-or-by-a-lookup-after-an-hour)).

```mermaid
sequenceDiagram
  participant B as Browser (may populate)
  participant A as API
  participant Q as Download queue
  participant U as Upstream
  B->>A: GET …/upstream/package?name=curl (session cookie: fills nothing)
  A-->>B: 404 catalogue_not_indexed, index "stable" (the next level not read)
  Note over B: the person submitted the field: start at once;<br/>opened from an address: offer the button, start on its click
  B->>A: POST …/downloads {level: index, section: stable} + CSRF
  A->>Q: row "stable", charged to the person (409 already_queued while one waits or runs,<br/>409 index_read_failed for an hour after one failed)
  Q->>U: release and Packages of stable (the row's upstream, its budget)
  B->>A: GET …/downloads/{id} every 3 s, then the lookup again
  Note over B,A: a miss that names the next level repeats this, until a level lists the name or none is left
```

- A probe's background download keeps its charge and bounds (R-REPO-065), as a row of the queue.
- A retry fetches again, so it asks the right a start of the row asks, decided at the retry: the person who started a row retries it
  while it may populate a delivered version, or with `manage`; a starter demoted to Reader retries none of its bulk's versions the rules
  do not deliver (`mayActOnRow`, `TestR_CUR_005_ARetryAsksTheRightAStartAsks`). A cancel only stops work and keeps the starter's path.
  Each row of the list says whether the caller may act on it (`mayAct`), decided by the same function and without an audit event.
- A download ahead writes no download statistics and no usage download, so the figures of downloads stay the clients'.
- A client's failed fetch writes a row of origin `client` at most once per download and at most 60 times per repository, replica and
  minute, whatever the number of files that fail (Q-CUR-19); at most 1,000 such rows stay per repository.

## What is kept of content no client may get

- A download ahead stores what it names whatever the rules say, so the installation's object store holds content that no client may
  get, possibly malicious: the vulnerability miss gate still refuses what the advisories name as malicious or a triager blocked, and
  the malware gate refuses what ClamAV finds at every serve point, but a format the advisories do not cover (a dash under **Vulnerabilities** in
  [format-capabilities.md](../developer/format-capabilities.md#vulnerabilities); OCI before its analysis) stores it unexamined by them ([H-1727](#h-1727--content-fetched-for-examination-lies-in-the-object-store-until-it-is-discarded)).
- It is removed by a discard, by a decline, or after the repository's days without a decision (30 by default), each journaled, so a
  restore removes it again (R-CUR-016): the replay makes the version due and queues the retention task, whose run on a worker removes it
  while the rules still do not deliver it (Q-CUR-144); until that run, which waits for the end of a deletion pause (R-HA-025), the restored
  copy is stored and not served. What a removal takes is what the version's runs recorded and the package rows link to it, and of an image's manifests and layers those only the examination
  fetched and no client downloaded: a layer another stored image shares stays (Q-CUR-140).
- Who removes it: the holders of `manage` and the administrator (a discard, a decline), and the task as `system:examination-cleanup`.
  A reader of the package who asks for an allow starts an examination charged to the reader's own budget, at most one per entry it opens
  and 20 open entries per repository; none for a name the search guard withholds. A caller who reads metadata alone starts none
  ([Q-CUR-36950](../spec/remote-curation.md#q-cur-36950--an-ask-needs-read-of-the-artifact-it-asks-for)).
- Who sees it: whoever reads the repository sees a version a person downloaded ahead as not delivered, with its verdicts
  ([H-1729](#h-1729--a-reader-learns-what-is-being-examined)). What a request's examination stored, its rows and bulks and the entry's
  examination are the deciders' alone until an allow delivers it or a decline discards it (R-CUR-015,
  Q-CUR-283), so an ask tells its asker no more of the upstream than a lookup:

  ```mermaid
  flowchart LR
    ask[reader's ask] --> exam[examination stores a version]
    exam --> d["manage / admin: entry, rows, version, verdicts, files"]
    exam -. "withheld (rc.Withheld)" .-> r["other readers, the asker: Waiting for a decision"]
  ```

  | Surface | Withheld from a reader who does not decide | Where |
  |---|---|---|
  | an entry (ask, list) | `examination`, `examined`, `examinationRefused` | `requestView` |
  | the queue | rows and bulks of origin `request`, their counts; a read, retry or cancel answers `404` | `hiddenOrigin`, `rowHidden`, `bulkHidden` |
  | the tab Upstream | the stored versions and verdicts, rows `queued` of origin `request` | `storedOf`, `packageRow` |
  | the packages API, package page, embedded documents | the versions, and the package while none is delivered (a row filter; the pages of one package's versions by its name, [Q-CUR-123680](../spec/remote-curation.md#q-cur-123680--a-package-withheld-whole-is-answered-like-a-missing-one)) | `Scope.withhold`, `Scope.packageRead` |
  | the search field's suggestions | the same, by the versions' ids | `view.Suggest` (Q-API-632) |
  | the files view, its search, a download through the API, a checksum file | the files, of an image or a model also what no delivered tag holds, and a folder that holds nothing else (its first 200 files are read) | `files.keptFrom` |
  | the findings lists, detail, summary, trend, export, advisory page, version and package reports, the list's and a hit's grades, badges | the findings of a withheld version (of an image, the manifests no delivered tag holds), not listed and not counted | `report.withhold` (R-VULN-019, Q-VULN-374) |
  | the malware finds, a blob's status, the file named in the scan controller's queue and the oldest checks; the signature findings, the refused downloads, the gate's preview and releases, a signature's original | the files of a withheld version, of an image or a model also what no delivered tag holds, not listed and not counted; content held only by them answers `404` | `malwareScope.withholds` (R-MAL-022, Q-MAL-178) |
  | the last failure on the image scanning's page | the repository, the image, the digest and the failure's text; the code, the attempts and the time stay | `lastScanFailure` (R-VULN-053, Q-VULN-79610) |

  What is withheld is read per request from the open entries with an asker and the requests' examination rows, the stored versions
  of their names and the files their examinations recorded, against the rules of the answering replica; a system subject and a
  decider read everything. A manifest and a blob of an image or a model are stored under their digest and name no tag: of a name with a request
  whose tags the rules decide one by one, a reader who does not decide is shown them only while a delivered tag of the name holds them,
  directly, through an index or as an attachment ([Q-CUR-108150](../spec/remote-curation.md#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)). What still tells
  an asker of its examination: [H-3701](#h-3701--an-asker-learns-of-its-examination-through-what-the-examination-is-not).

## The link to a provider's own search

Where an upstream answers no search, the tab Upstream links the provider's own site (R-CUR-029): an address the format names in code for a
well-known upstream, never one an administrator or an upstream's answer supplies. The engine passes on only https addresses with a host,
without a user or a fragment, and a query parameter of letters alone (`discover.ValidSiteSearch`). The link opens in a new tab with
`rel="nofollow noopener noreferrer"`, so the site gets no handle on Quader's page and no `Referer`.

```text
 person's browser ──(typed text as ?q=)──▶ the provider's site      Quader sends nothing; no credential, no egress rule
 person's browser ──(lookup)──▶ Quader ──▶ upstream                 as every catalogue call (R-CUR-008)
```

- The text in the field travels to the site from the person's browser, with the person's address and the site's own cookies
  ([H-3484](#h-3484--the-site-link-sends-the-typed-text-from-the-persons-browser-to-the-providers-site)).
- The search guard cannot see the typed text, so wherever the configuration can protect a term from the upstream (a blocking rule, an
  exclude pattern, a global claim under the remote refusal) the engine drops the site's parameter and the link opens the site's search
  empty (`siteText`, Q-CUR-279).
- The format reads a lookup's text before the search guard and before any request
  ([Q-CUR-286](../spec/remote-curation.md#q-cur-286--a-lookup-reads-what-a-person-copies-as-the-name-it-holds)): a pasted install
  command or a page's address reaches the guard and the upstream only as the package name it holds, so pasting a blocked package's
  install command is withheld as its name is. A text of no shape the format reads is refused before a request leaves Quader
  (`422 validation_failed`), so a host of another registry reaches no upstream. Only the lookup reads copied text; a download, a
  preview and a request take the package's name.

```text
 "docker pull acme/secret:1.0" ──▶ format's reader ──▶ acme/secret, 1.0 ──▶ search guard ──▶ upstream (or what the repository holds)
```

## What this does not cover

- [H-132](repository-model.md#h-132--a-replica-enforces-the-previous-repository-settings-until-its-snapshot-is-rebuilt): a replica decides
  on its snapshot of the rules until it is rebuilt.

### H-1720 · A search tells the upstream's operator what people look for

Component: the upstream catalogue (R-CUR-008). Subject: the people of an installation who search a remote's upstream. Live for every
remote whose upstream answers a search. The query, from Quader's address and with the repository's
credential where the upstream receives it, reaches the upstream's operator, who learns the names and words an organisation looks for. The
search guard withholds only terms a rule protects. What makes it real: an operator that logs queries per account, and a search for an
internal project's name that no rule protects.

### H-1722 · The catalogue shows what the upstream credential sees

Component: the catalogue (R-CUR-008, R-CUR-009). Subject: every reader of a remote whose upstream credential reads more than the readers
should see. Live. The catalogue asks with the repository's credential, so its answers are that account's view; in mode
`allExceptBlocked` every signed-in reader browses the part of it whose names they may read. Each of those packages the reader could already
fetch through the remote in that mode, so the catalogue adds the listing, not the access; a name the reader may not read is not told
([Q-CUR-343](../spec/remote-curation.md#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)).
What makes it real: an account of a hosted registry that sees packages of several organisations.

### H-1723 · Docker Hub's search is an endpoint its operator does not document

Component: the OCI format's catalogue for the preset `docker-hub` (R-OCI-038). Subject: every Docker Hub remote. Live.
`GET /v2/search/repositories/` of the Hub API is not in its reference; it may change or disappear without notice. The fallback turns the
search off for the cache period when the answer is not of the expected shape, so a change shows as "search unavailable", never as a
wrong answer, but an answer that keeps the shape and changes its meaning (a different ranking, a cut window) is shown as it comes. What
makes it real: a change of the Hub API.

### H-1724 · A blob of a refused tag can be fetched by its digest when the image is partly allowed

Component: the delivery rules for OCI (R-OCI-038, Q-CUR-10). Subject: an image of a remote with version rules (some tags allowed or
blocked) or with a range of versions of its allow (R-CUR-026, Q-CUR-230: a tag outside the range is refused like a blocked one). Live since the delivery rules are built. A blob by digest is delivered when some version of the image is, because a blob names no tag; a client
that knows the digest of a layer of a refused tag fetches it, through the remote and from the upstream. Manifests by digest are decided by
the stored tags that name them, so a client cannot pull the refused tag's image as a whole. What makes it real: a layer that a refused tag
holds and an allowed one does not, and a client that learned its digest elsewhere; the signature gate made the same cut (H-1196). Of a tag
that waits for a decision Quader names no such digest to a reader who does not decide
([Q-CUR-108150](../spec/remote-curation.md#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)). A
referrers tag (`sha256-<hex of a manifest>`) is no version since [Q-CUR-160](../spec/remote-curation.md#q-cur-160--an-oci-referrers-tag-is-no-version-it-follows-its-subject):
it is decided by the manifest it names, as that manifest by digest is, and adds nothing to this gap.

### H-1725 · A holder of `manage` can make Quader fetch up to a bulk's bound without a ceiling

Component: the downloads ahead (R-CUR-010, Q-CUR-17). Subject: the upstream's quota of the installation, its object store, and the
upstream's operator. Live since the download queue (R4) is built: a package's bulk runs now, a sub-section's once the catalogue lists
levels (R3). A bulk is system work: no ceiling of the remote counts it. A Maintainer can start bulks one after
another, each up to 10,000 versions and 100 GiB, bounded by the waiting rows and the four running rows per repository, the background
share of the fetch slots and the upstream's throttling, not by a budget. On Docker Hub anonymously, 100 manifest pulls a window are used
up by one bulk of 50 two-platform tags, and every client of the installation's address waits for the window. What makes it real: a
Maintainer who downloads a large section, or several, of a registry with a pull limit.

*Kept on 2026-12-02 by the development agent (decision #73):* Q-CUR-17 (a) stands, and its revisit condition, bulks that exhaust an
upstream's quota in practice, has not been met. Charging a bulk to the person (its option (b)) would stop cache-building at a developer's
hourly limits.

### H-1726 · A Debian remote addressed directly lists what its rules refuse

Component: the delivery rules for Debian (R-DEB-036, Q-CUR-9). Subject: an APT client that uses a Debian remote directly instead of a
virtual repository over it. Live since the delivery rules are built. The upstream's signed indexes pass unchanged, so `apt` lists every package and is
refused the file with a status line that carries no reason; the refused content is not served, but the listing shows what the rules
were meant to keep out of view. Under a range of a package's allow (R-CUR-026) APT also picks the highest version listed, which lies
outside the range when the upstream moved past it, and the install fails. What makes it real: a client set up against the remote while
it has rules that refuse a version (the mode `onlyAllowed`, a block, a range); the remote's guide names the virtual repository instead
(Q-CUR-227).

### H-5281 · An RPM remote addressed directly lists what its rules refuse

Component: the delivery rules for RPM (R-RPM-016, R-CUR-003). Subject: a client that uses an RPM remote directly instead of a virtual
repository over it. Live. The upstream's metadata and its signature, where it has one, pass unchanged, so `dnf` and `zypper` list every
package and are refused the file; the refused content is not served. What makes it real: a client set up against a remote with rules that
refuse a version. A virtual repository over the remote lists only what the rules deliver, from its next build on. A folder whose build
fails keeps its last list until it builds again; a refused package is not delivered, whatever a list names.

### H-5282 · A remote that compares no checksum and stores no packages decides by the upstream's list

Component: the delivery rules and the vulnerability check of an RPM or a Debian remote (R-RPM-016, R-DEB-036, R-VULN-015). Subject: a
client of a remote with `integrity.checksumPolicy` `ignore` or `pass-through` and `cache.storeArtifacts: false`. Dormant: neither is the
default. The file passes to the client as it arrives, so nothing reads its header or control data, and no digest holds it to the row
that lists it: the row alone decides. What makes it real: a mirror that answers a listed path with another file. dnf, zypper and APT
compare the file with the list and refuse it; a plain download does not. What would end it: refusing `storeArtifacts: false` together
with such a policy for a repository with rules.

### H-1727 · Content fetched for examination lies in the object store until it is discarded

Component: the examination (R-CUR-014, R-CUR-016). Subject: the installation's object store and every process that reads blobs from it
(the scanners, the replicas). A download ahead stores a version that no client may get, which may be malicious: the
vulnerability miss gate refuses only what the advisories of a covered format name (`Capabilities.Vulnerability`, by format in
[format-capabilities.md](../developer/format-capabilities.md#vulnerabilities)), ClamAV's verdict follows the store, and the content of a format
without it is not analysed for vulnerabilities at all. It stays until a discard, a decline or the days of the repository pass
(30 by default). It is never served while the rules refuse it, nor linked into another repository by a mount or a virtual push, and the
malware gate refuses what ClamAV finds once it is delivered. Live
since the examination (R2b) is built. What makes it real: a malicious package fetched for examination whose malware no signature describes, later allowed by a decider who reads
"No malware found" as "safe" (R-MAL-003).

### H-1729 · A reader learns what is being examined

Component: the listing of a remote (R-API-081, R-CUR-014, Q-CUR-26). Subject: what a project's deciders are considering. Live since the
examination (R2b) is built. A stored version that the rules do not deliver because a person downloaded it ahead is listed to every reader
of the repository, marked not delivered, with its verdicts; a request's examination is not (Q-CUR-283). A reader therefore learns which
packages a decider is looking at before a decision. What makes it real: an examination that is confidential to its deciders, such as a
package considered for a security product.

### H-1800 · A replica loses up to five seconds of refusal counts at a crash

Component: the record of a client's refusal (R-CUR-004, Q-CUR-40). Subject: the request list's figure "refused to clients N times".
Live. A replica sums the refusals per subject in memory and writes them every 5 s, and once more when it stops; a replica that crashes
loses what it summed since its last write, and a replica that cannot write keeps at most 8,192 subjects. The event
`remote.delivery.refused` and the metric are not affected. What makes it real: a crash of a replica that answers many refusals; the
figure is a decider's hint, never a control.

### H-1841 · The usage overview does not name who started a bulk

Component: the charge of a bulk (R-CUR-010, Q-CUR-17, Q-CUR-85). Subject: an administrator who reads the usage overview to find out
who used an upstream's quota. Live since the download queue (R4) is built. A bulk is system work, recorded in the usage store under
`system` with no person; the person stands in the bulk's and its rows' `started_by`, which go after the queue's retention (7 days for
done rows, 30 for failed ones), and in the audit event `remote.download.started`, which stays as long as the audit log keeps it. What
makes it real: a quota of an upstream used up by bulks, looked into after the rows are gone, by someone without the audit log.

*Kept on 2026-12-02 by the development agent (decision #73):* Q-CUR-85 (a) stands, and its revisit condition, an administrator who needs the
usage overview to name the person, has not been met. The person stays in the rows' `started_by` and in the event `remote.download.started`.

### H-1881 · A limit without a time is probed about twelve times in six hours

Component: the queue's back-off ([Q-CUR-171](../spec/remote-curation.md#q-cur-171--a-run-waits-out-a-limit-of-at-most-10-s-a-longer-one-ends-its-attempt),
[Q-CUR-172](../spec/remote-curation.md#q-cur-172--the-limits-time-is-the-upstreams-else-the-queues-back-off-then-one-row-asks-first)).
Subject: the upstream's quota of the installation's address. Live. Where the upstream names no time (Docker Hub's `429` of 2026-11-25),
each hold ends in a probe of one request, and the run ends at its answer; the holds grow from 30 s to an hour, so about twelve requests fall
into the first six hours of a limit. Whether a refused request counts against a registry's limit is not known for Docker Hub. A limit
counts per address, so these requests are taken from every caller behind it. What makes it real: a registry that counts refused requests
and names no time, and neighbours behind the installation's address.

### H-1882 · A client's fetch asks an upstream whose limit holds the queue

Component: the client's fill (R-REPO-029) beside the queue's limit (R-CUR-011). Subject: the upstream's quota and the clients of the
remote. By design: a client's miss is never held by the background's state, and it gets the upstream's answer as R-REPO-029 classifies it
(`upstream_rate_limited` with its `Retry-After`). A client that retries at once spends the limit the queue waits out. What makes it real: a
build that pulls through the remote while a bulk waits for the same limit.

### H-2020 · A restore to a point before allow-stored refuses the packages it allowed

Component: the change of the delivery mode (R-CUR-025, Q-CUR-204) and the journal's replay (R-CUR-006). Subject: the clients of a remote
whose mode went to `onlyAllowed` with its stored packages allowed. Dormant until a restore to a point between the allows and the mode's
change, or before both with the mode's entry after it. `allow-stored` widens and is not journaled; the mode's change narrows and is. A
restore to a point before `allow-stored` replays the mode and has no allows, so the packages that stayed delivered are refused (fail
closed) until a holder of `manage` allows them again. What makes it real: a restore after a change of the mode of a remote that clients
use.

### H-2021 · A large allow-stored writes as many audit events and webhook deliveries

Component: `allow-stored` (R-CUR-025, Q-CUR-208). Subject: the audit log and the webhooks of an installation. Live. Every rule it writes
records `remote.rule.created`, 50,000 at the bound, in one transaction (measured 4.8 s on the development machine); a subscription to
the event receives as many deliveries. Not measured: how the webhooks' deliveries scale. What makes it real: a change of the mode of a
remote that stores tens of thousands of packages, with a subscription to `remote.rule.*`.

### H-1883 · A reader of the queue sees that the upstream's quota is used up and when it returns

Component: the list's `limit` and a row's failure ([Q-CUR-174](../spec/remote-curation.md#q-cur-174--a-limits-failure-keeps-the-upstreams-answer-and-the-headers-of-the-limit-and-no-other),
[Q-CUR-175](../spec/remote-curation.md#q-cur-175--the-list-answers-the-limit-beside-its-counts-for-every-reader)). Subject: the installation's
use of an upstream. Live, per case:

- **Every reader of the repository** reads that the limit holds, since when, until when, whether that time is the upstream's, the waits
  in a row, the status `429` and the upstream's `Retry-After`: that the installation's quota is used up and when it returns, not its size.
- **A holder of `manage`** reads the limit's headers as well (`RateLimit-Limit: 100;w=3600`, `RateLimit-Remaining: 0`).
- **The starter of a row that met the limit** reads that row's headers without `manage` (Q-CUR-268).

The address the limit counts is not kept. What makes it real: an upstream account whose quota or window is a commercial figure.

### H-3484 · The site link sends the typed text from the person's browser to the provider's site

Component: the links of the tab Upstream ([name-guide.ts](../../web/src/app/features/repositories/upstream/name-guide.ts), R-CUR-029).
Subject: the people of an installation who use a remote whose upstream answers no search and has a known site: Terraform's two registries,
proxy.golang.org, Maven Central, Google's Maven repository, the Gradle Plugin Portal, pypi.org, Ollama's two presets, ghcr.io and GitLab.
Live. A click carries the field's text to the site's operator from the person's own address, with that site's cookies, past the egress
rules and the logs of Quader. What makes it real: a person who types an internal package's name into the field and then clicks the
link, and an operator that logs searches per visitor.

### H-3701 · An asker learns of its examination through what the examination is not

Component: the examination at once of a request (R-CUR-015, Q-CUR-283). Subject: a reader of a remote in mode `onlyAllowed` whose
upstream is private, with `remote.delivery.examineOnRequest` on (the default). Live. The entry, the queue, the tab Upstream, the packages
API, the suggestions, the files view and the findings lists (vulnerabilities, malware, signatures) keep what the examination found
from the asker; four channels stay:

| Channel | What it tells | Why it stays |
|---|---|---|
| the asker's own usage (`GET /api/v1/users/me/usage`, R-LIM-034) | a background download and its bytes, charged to the asker in the repository | a person's charges are shown to that person |
| a client's request for the examined version | `malware_found` before `not_allowed_in_repository` where the stored copy has malware (Q-CUR-7) | the finding comes first so nobody asks for malware |
| the packages list sorted by grade (`sort=grade`, Q-UI-373) | a package whose stored grade names a withheld version sorts as one without a grade, so a reader sees that a version newer than the latest it sees was graded | the stored grade is computed once for every caller (R-VULN-038); a grade per caller would grade at every read |
| the repository's used bytes, and its project's (`GET …/storage-quota`) | that something was stored and how many bytes, to every reader of the repository: the figure counts what waits for a decision | it is the repository's real use and the figure the quota acts on; a figure per reader would differ from what the quota refuses at |

Each answers one guess per entry, at most 20 open entries per person and repository, each an audited entry the deciders see.
Turning `examineOnRequest` off on such a remote closes it, at the cost of the verdicts before a decision. What makes it real: a private
registry whose names are confidential to its deciders, and an asker who reads their own usage or a client's error to probe it. The
owner kept the first three channels on 2026-12-15 ("(a) Alle drei lassen"); the fourth stays by the decision of 2027-01-01
([Q-CUR-108150](../spec/remote-curation.md#q-cur-108150--of-an-image-with-a-request-what-no-delivered-tag-holds-is-withheld)).

### H-4261 · A Helm index the catalogue cannot keep is read whole at each call

Component: the catalogue's kept documents (R-CUR-008, [Q-CUR-296](../spec/remote-curation.md#q-cur-296--a-helm-remote-that-stores-no-index-reads-the-upstreams-index-once-and-keeps-it-parsed)).
Subject: the upstream of a Helm remote that stores no index, and the replica that answers the catalogue. Live in three cases, dormant
otherwise. The index is read whole once per replica and after each change upstream (prometheus-community's: 7,004,706 bytes, a parse of
273 ms allocating 137 MB, measured on 2026-12-19), and then only conditionally. It is read whole at every period (300 s) for an upstream
that sends neither `ETag` nor `Last-Modified`; at every call for an index whose kept form is above a quarter of
`proxy.catalogue.cache_bytes` (8 MiB by default; prometheus-community's form counts 2,979,520 bytes) or with `cache_bytes: 0`; and once
more whenever the replica's other kept forms push it out. The budget still bounds each case to 120 reads a minute per repository. What
makes it real: an index of tens of megabytes, or a chart repository behind a server without validators.

### H-4265 · A failed read of the index is fetched again by Try again, or by a lookup after an hour

Component: the lookup's reads of the index ([remote-curation.md](../spec/remote-curation.md) Q-CUR-297, Q-CUR-301, Q-UI-2391 of
[api-and-ui.md](../spec/api-and-ui.md)). Subject: the upstream of a Debian, RPM or apk remote and the budget of the person who looks a
package up. Live. Within an hour of a failure, a start of the same level answers `409 index_read_failed`, so no lookup, reload, tab or
other person fetches it again. A **Try again** (`"again": true`) starts it at once, by whoever may start the read; so does the first
lookup after the hour. A read that fails before the index (a release or a `repomd.xml` no key verifies, a top of the tree with no
`repomd.xml`) costs a few kilobytes each time; one that fails after it (an index over the format's bound, a connection cut mid-file)
fetches the index again, up to megabytes. Each start is charged to the person and bounded by the person's upstream budget and the
queue's waiting rows; nothing bounds the explicit retries of several people. What makes it real: people who press **Try again** on a
level whose index exceeds the bound.

### H-4272 · A list above a quarter of the catalogue's bytes is read from its first page at each call

Component: the catalogue's gathered lists (R-CUR-008, [Q-CUR-299](../spec/remote-curation.md#q-cur-299--a-list-the-budget-stops-is-answered-in-part-and-read-on-where-it-stopped)).
Subject: the upstream of an OCI remote and the budget of the person who looks an image up. Dormant by default, live in three cases. A
part is kept only while it counts at most a quarter of `proxy.catalogue.cache_bytes` (8 MiB by default, about 90,000 tags of 75 to 91
bytes, the shape of a cosign-signed image's tags; the tags list's own bound is 100,000): an image near that bound, any image that needs
more than one call's budget with `cache_bytes: 0`, and one whose part another replica holds (a part is per replica, so calls that alternate
between replicas progress at the pace of each). Then each call reads from the first page until the budget stops it, and the view, which
asks again every 3 s while the answer is a part (Q-UI-2392), shows the same part and spends up to the person's 30 requests a minute while
it is open. What makes it real: a registry with an image of tens of thousands of tags, or an installation that turns the cache off.

### H-4481 · The starter of a row reads an internal upstream's words without reading the configuration

Component: the excerpt, the target and the answered host of a row (R-CUR-036, Q-CUR-268). Subject: a person who started a download of a
version the rules deliver with the populate right alone (R-CUR-005), without `manage` or `repositories:read-config`. Live where such a
person starts a download through a remote whose upstream is internal: the first 512 bytes of the upstream's error page and the host a
redirect named reach them. Known secret shapes are scrubbed; an internal host name, an account or a path is no shape. The owner chose
the starter as a reader of these words (Q-CUR-268's "b") so that whoever retries sees why. What makes it real: an internal registry
whose error pages name internal hosts or accounts.

### H-4482 · A secret the scrub does not know reaches who reads the upstream's words

Component: `cleanExcerpt` of [failure.go](../../internal/proxy/failure.go) and `observability.Scrub` (R-CUR-035). Subject: a holder of
`manage`, an administrator and the row's starter. Live only where an upstream writes a credential into an answer's body in a shape the
scrub does not know: a token without a known prefix, a signature written as text outside a URL (a URL's query is cut whole), or a
header of its own it echoes back in a debug page. Quader sends its credential only in headers, which
the scrub's `Bearer` and `Basic` patterns catch where an upstream echoes them. Since DL-WHY the excerpt is kept also of a success the
format refused (a document of up to 512 bytes shown), where before only error answers were. What makes it real: an upstream whose error
or document body carries a live credential of its own.

### H-4859 · A reader of some names learns that others exist

Component: the queue's and the catalogue's answers to a caller who reads only some names of a remote
([Q-CUR-343](../spec/remote-curation.md#q-cur-343--a-reader-of-some-names-sees-the-queue-and-the-catalogue-of-those-names)).
Subject: the names such a caller may not read. Live wherever a token or an endpoint narrows the read of a remote. No name, count or state of
a hidden entry is told, but:

| Where | What shows |
|---|---|
| a page of the search or of a level | fewer hits than its `limit` before the end: something was left out, not what |
| the levels of the upstream | every level's name, such as an npm scope or an image namespace |
| a start, a retry or a sync that meets a hidden one | `409`: the name typed waits, runs or is kept in sync |
| a start or a preview by a holder of `manage` whose token does not read the name | the fresh row, the preview's counts: the right to start is the repository's, not the name's |
| an ask for an allow of a version a rule blocks, in mode `allExceptBlocked` | whether the upstream has the name typed |

Each answers one guess, or a structure the upstream shows anyone. What makes it real: a private registry whose namespaces are confidential
to some of the remote's readers, or a manager who hands out a narrowed token of their own to hide names from its holder.

### H-5042 · A receipt issued before the rule keeps the address it names

Component: the receipt attestations signed before an address was judged by
[Q-CUR-344](../spec/remote-curation.md#q-cur-344--the-address-a-file-was-fetched-from-follows-the-configurations-consumer-view) and
[Q-CUR-93310](../spec/remote-curation.md#q-cur-93310--whether-every-reader-may-be-told-a-files-address-is-decided-at-the-fetch-and-stored-with-the-file).
Subject: the address of an internal upstream. Live where such a receipt is stored: every reader of the file reads the address in it, through
the API's decoded statement and the bundle, until the receipt is made again
([Q-SIG-2248](../spec/signatures.md#q-sig-2248--a-receipt-signed-before-keeps-what-it-states)). An address opens nothing: the credential is
never part of it. What makes it real: an internal host name or path that must stay unknown to the readers of the file. An operator who wants
none left installs a new signing identity, which makes every receipt again.

### H-5065 · A file whose name does not carry its version still tells a reader who may not fill whether it is stored

Component: `undelivered` of [delivery_file.go](../../internal/formathost/delivery_file.go) and `memberUndelivered` of
[virtual_remotes.go](../../internal/formathost/virtual_remotes.go)
([Q-REPO-2271](../spec/repositories-and-proxy.md#q-repo-2271--a-remote-members-delivery-rules-answer-before-its-cache-is-read)). Subject: a Debian or RPM package file whose package has a rule on versions or a range, or whose name does not say its package. The version with
epoch, or the package, is known only from the stored file or a parsed index (R-DEB-036, R-RPM-016), so before the cache is read the rules
decide the package alone, which they deliver, or nothing. A file an index lists is refused by that index when it is not stored.

| Who asks through a virtual repository | Refused and stored | Refused and not stored |
|---|---|---|
| A reader who may not fill the member's cache, for a file no index lists | `403` | `404` |
| The explanation | `hit` | `miss` or `no-cache-fill` |

What it tells is one bit per name asked, and no digest. What makes it real: a Debian or RPM remote with such a file and a rule for it behind a virtual
repository, and an examined version whose existence there must stay unknown.
