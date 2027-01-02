# Bastion

Status: specified for phase 5b of the [project plan](../coverage/roadmap.md#after-the-beta-p1) and built. The Bastion's own side is
wired into one role ([developer page](../developer/bastion.md#how-the-role-is-wired-package-4c)): the request flow
([internal/bastion/engine](../../internal/bastion/engine)), the guard, the cache backends, the Valkey state and the link to the main
installation. On the main installation's side the registrations and the Bastion token
([below](#the-registration-and-its-token-on-the-main-installation)) and the interface (recognition, check, feed, download intake,
contact; [its section](#the-main-installations-side-of-the-interface)) are built, and so is the read-only web interface for anonymous
visitors (W-35: [the catalogue's wire](#the-public-catalogue-and-the-configuration-on-the-wire), [its builder](#the-builder-of-the-public-catalogue),
[the copy at the Bastion](#the-public-catalogue-at-the-bastion), [the pages](#the-web-interface), [search engines](#search-engines)).
This page describes the code, with links to it, and the threat model of [spec/bastion.md](../spec/bastion.md).

This page says what the internet-facing Bastion can do, what an attacker who reaches it can do, what the Bastion's own token
can do, and where abuse is stopped. The roles and boundaries of the main installation are in
[roles-and-trust-boundaries.md](roles-and-trust-boundaries.md), its tokens in [tokens-and-credentials.md](tokens-and-credentials.md)
and its permissions in [permissions.md](permissions.md); the rules are in the spec page.

## What the Bastion is trusted with

```text
 internet ──► HAProxy Ingress ──► Bastion replicas ──(Bastion token + caller's credential)──► main endpoint
 (anyone)     stage 1: coarse     stage 2: blocks, limits,                                    decides every
              per-address limit   failed-auth timeout, budget                                 answer, renders
                                  │            │                                              every byte
                                  ▼            ▼
                      own bucket or volume   Valkey (optional)
                      (bytes, signed entries) (blocks, counters, signed answers)
```

| The Bastion holds | It does not hold |
|---|---|
| The Bastion token (`qdr_bst_`), read from a mounted Secret and re-read on change (R-BAS-006) | Any user, group, policy, token hash or session of the main installation (R-BAS-020) |
| The main installation's answers about callers, keyed by the SHA-256 of the presented token, for at most `bastion.answers.period` (plus the grace period while the main installation is unreachable) | A caller's token beyond the request: never on disk, never in Valkey (R-BAS-019) |
| Cached artifacts under their SHA-256, shared documents, negative entries, and per-caller documents in memory only (R-BAS-022 to R-BAS-024) | Any credential for the main installation's object store, PostgreSQL or upstream registries (R-BAS-030); the chart does not limit where its pods connect ([H-522](#h-522--the-chart-restricts-no-egress-of-the-bastion-pods)) |
| The signing key for every record it serves from, on a volume, in the bucket and in Valkey (R-BAS-032) | A right to write Kubernetes Secrets or to issue tokens (R-BAS-006, R-BAS-045) |
| The cache key, when its chart gives one (`secrets.cacheKey`): every object of its cache store is then an object of the stored format under keys derived from it ([below](#with-a-cache-key), R-BAS-061; [stored-content-visibility.md](stored-content-visibility.md#h-1318--the-bastions-cache-shows-sizes-counts-and-times-and-stays-plain-without-a-key)) | Any key of the main installation's stored content ([stored-content-keys.md](stored-content-keys.md)) |
| With the handover switched on for its registration, for the length of one read: the link of one object of the main installation's store and, on an encrypted connection, that object's data key (R-BAS-070 to R-BAS-079, built; [bastion-handover.md](bastion-handover.md)) | An account of the main installation's store, a storage key, a name key or anything of the key ring; a data key it was not handed for a caller's fill |

Every decision about a caller is the main installation's. A miss is forwarded with the caller's own credential and decided by
the main installation's own route; a cached artifact is served only after a `full` read answer or a conditional request with the
caller's credential answered `304` through the real route (R-BAS-022, Q-BAS-27); a shared document only to a caller whose `full`
read the main installation confirmed (R-BAS-023). The Bastion carries no format knowledge, so there is no second classifier
whose disagreement with the main installation could serve bytes.

## What an attacker who reaches the Bastion can do

- **Without a credential.** Read what `anonymous` may read at the main installation, exactly when the main installation admits
  anonymous requests (R-BAS-019); otherwise every request answers `401` from the Bastion without reaching the main installation.
  Misses cost the attacker nothing, so they are absorbed: names the main installation does not have are answered from the
  negative cache to callers who read the whole repository (R-BAS-024), anonymous requests have stricter per-address limits and a
  per-address miss budget (R-BAS-035), and anonymous misses can hold only a share of the concurrency budget towards the main
  installation (R-BAS-025). Spread over many addresses, they still take that share (H-388). An anonymous token request is answered by
  the Bastion itself, and a document filtered for the anonymous caller is kept for the metadata period, so neither reaches the main
  installation per request (R-BAS-094). A repository the anonymous caller may not read costs one forward and one check per client
  address and answer period; the Bastion answers that address's challenge in between, and what it answers one address does not depend on
  another's requests. An address is what the Bastion sees: callers behind one NAT are one address, and behind a proxy that
  `server.trusted_proxies` does not list every client is
  ([Q-BAS-560](../spec/bastion.md#q-bas-560--the-anonymous-callers-401-is-learned-by-one-check-and-the-bastion-answers-the-challenge-from-then-on)).
- **With guessed or stolen tokens.** A malformed token is refused without a request (R-AUTH-022's checksum). More than 20 tokens that
  the main installation rejected put their address into a timeout in which unverified credentials are refused without a request, while
  known credentials from that address keep working (R-BAS-036). Behind the Bastion, the main installation still applies its own
  failed-credential throttle to the real client (R-BAS-017).
- **With a valid token.** Read what the token may read at the main installation, no more and no less: a request through a Bastion
  is decided as the same request at the main installation's door ([Q-BAS-148](../spec/bastion.md#q-bas-148--a-request-through-a-bastion-is-decided-as-any-other)).
  For a token of an internal caller - a personal token of a user not flagged external, a service account's technical token, a
  private CI's token - that is every `internal` repository besides its grants; a token of a user flagged external and a public CI's
  token read their grants and what is `public` ([visibility.md](visibility.md#what-a-leaked-credential-reads), H-884, H-1052). The shape of the answer is the decision
  point's (R-BAS-012), a narrowed reader never receives a shared document (R-BAS-023) except, once the read shapes per package are
  built, the document of a package it reads in full ([below](#read-shapes-per-package)), and a revocation at the main installation
  reaches every Bastion replica within the feed's poll interval and one round trip (R-BAS-026). During an outage of the main
  installation a revoked token reads on for the grace period (H-383).
- **Writes.** None reach the main installation: the Bastion refuses every write itself, `403 read_only` in the error shape the format
  declares, before it reads the body or the credential and without a request to the main installation (R-BAS-095, Q-BAS-452); a forward of
  a write that reaches the main installation anyway, a defect of the Bastion, is refused by the backstop of its marking stage.
- **Learn about others.** The Bastion sends no cache state (Q-BAS-40), and negative entries go only to callers who read the whole
  repository, and a `404` that is not `absent` is never kept for anybody, so a narrowed reader cannot time hidden names (Q-BAS-42, Q-BAS-124). The time of a hit still tells whether a readable package
  was fetched recently (H-390).
- **Flood it.** See [Where abuse is stopped](#where-abuse-is-stopped).

## What the Bastion token can do

The token has the type `bst` and belongs to a Bastion registration, a principal that holds no grants (R-BAS-004). Every route of
the main installation except the Bastion interface refuses it by type, before any lookup, as `Authorization`, Basic password or
API key (R-BAS-005).

| On the interface it can | It cannot |
|---|---|
| Run the handshake: learn the interface version, its own expiry, whether anonymous requests read anything (`anonymousReads`) and whether download recording is on | Read a package, a document or a file: on a forwarded request only the caller's credential decides |
| Check one credential and read its shape on one named repository per request, for a client address it names (R-BAS-011) | Write content, change a setting, read the audit trail, issue or rotate a token |
| Read the revocation feed: token IDs, principal IDs, qualified repository names `<projectKey>/<repoKey>` (R-BAS-015) | Reach any route on a further endpoint |
| Submit download events for its cached downloads, marked with its registration (R-BAS-016), and its count of cache hits per content, which moves the download statistics of the content in the repositories its registration distributes (R-BAS-140, [H-2582](#h-2582--a-bastion-token-moves-the-download-statistics-of-the-repositories-its-registration-distributes)) | Submit any other audit event type; move the statistics of a repository its registration does not distribute |
| Make the main installation mark its forwarded responses and refuse a forwarded write (R-BAS-013, R-BAS-095's backstop) | Turn an anonymous forwarded request into anything but anonymous |
| Read its registration's configuration in the handshake (R-BAS-093) and, while the registration's web interface is on, its public catalogue (R-BAS-101) | Read another registration's configuration or catalogue, or a catalogue while `gui` is off |
| Have a forward of a package client's read decided as the caller's own request | Forward a path, a method, a session cookie or an API key that no Bastion forwards (R-BAS-014, [Q-BAS-87320](../spec/bastion.md#q-bas-87320--the-main-installation-refuses-a-forward-with-the-bastions-own-classification)) |

While its registration is disabled (R-BAS-133) the token keeps the handshake, the feed and the download intake, and gets `503
bastion_disabled` for a forward, the check and the catalogue: the Bastion learns its disable over the line it keeps, and gets nothing new
([H-2443](#h-2443--a-disabled-bastions-token-still-answers-the-handshake-the-feed-and-the-download-intake)).

A call that no Bastion makes, the token used as an ordinary credential, work under a name without a handshake and use of what was switched
off open a sign on the registration, with an audit event and a critical alert. With a warning so do taking clearly more than its limits
allow, asking mostly about credentials this installation does not know and a call from an address that is not listed; and, as an attack that passes through
it, being sent clearly more than its throughput allows, many names it does not distribute and many refused credentials
([bastion.md](../spec/bastion.md) R-BAS-9350). List the
networks the Bastion connects from, and after a suspicion replace the token **and** the credentials of the callers who used the Bastion
meanwhile: they went through it.

What its holder can still do with those rights is H-386. It is revoked like every token, journaled, and renewed by hand with an
overlap (R-BAS-006); the Bastion warns 30 days before it expires and alerts when the main installation refuses it (R-BAS-041).

## The registration and its token on the main installation

Built ([R-BAS-004](../spec/bastion.md#r-bas-004--bastion-registrations-and-the-bastion-token-on-the-main-installation),
[R-BAS-005](../spec/bastion.md#r-bas-005--what-the-bastion-token-can-do)). The token's whole security is in the type and in the registration
that owns it:

- **A registration holds no grant.** Every write that would give it a policy entry, a role, an ownership or a membership answers `422
  principal_not_allowed`, and the database refuses the rows when they are written around the API
  ([permissions.md](permissions.md#a-bastion-registration-holds-nothing)).
- **The token is refused everywhere but on the interface.** As `Authorization: Bearer`, as the Basic password and as `X-NuGet-ApiKey` it
  is `401 invalid_token` before any lookup; listing it in an endpoint's `auth.token_types` stops start-up
  ([tokens-and-credentials.md](tokens-and-credentials.md#bastion-tokens)).
- **An issued token always expires and is limited in number** (the declared token of [the next section](#a-registration-the-configuration-declares) does not, and counts against no limit). At most three unrevoked tokens per registration by default, so that an overlap fits and
  a forgotten token does not accumulate; the value is shown once and is in no event, no log line and no list.
- **Who manages it.** `endpoints:write` registers, issues, disables and deletes; `tokens:revoke` alone may revoke an issued token, so a
  security administrator can end a leaked one without managing endpoints (the declared token is revoked only through the values file). Every operation is an audit event with `resource_type`
  `bastion`, a revocation is journaled, and deleting a registration revokes its tokens first.
- **Disabling is not revoking.** A disable is a member of the registration's configuration ([Disabling a Bastion](#disabling-a-bastion)):
  its tokens stay valid, so the Bastion keeps its line and learns the disable within seconds. Revoking a token issued on the screen is the
  act that ends it; the declared token is the values file's and is replaced through its Secret; nothing is deleted by a disable.

### A registration the configuration declares

Built ([R-BAS-127](../spec/bastion.md#r-bas-127--a-bastion-registration-declared-in-the-main-installations-configuration)). The main
installation's configuration may declare a registration and the value of its token (`bastions.declared`), so that it exists again after a
fresh database:

- **What the main installation's pods now read.** The migration Job alone mounts the Bastion's token Secret, read-only and optional, at
  `/var/run/secrets/quader/bastion-tokens/<name>/token` ([_bastions.tpl](../../deploy/helm/quader/templates/_bastions.tpl)); no api,
  packages, worker, scanner, backup or restore pod mounts it. `quader migrate` reads the file, checks the value (the issued format, at most
  1,024 bytes) and forgets it: its errors and the audit events name the token's hint at most, never the value.
- **Stored as an issued token is.** The database keeps the SHA-256 of the value and its hint, in `api_token` like every token, with
  `created_via: configuration`, and the registration points at it (`bastion.declared_token`). The configuration file and its ConfigMaps
  hold the path and the Secret's name, never the value.
- **Who can change it.** Whoever writes the Secret in the main installation's namespace (and whoever writes the values in Git) decides the
  Bastion's credential at the next rollout: they can rotate it, or put in the value of another Bastion they hold, which makes that
  Bastion speak as this registration. That is the right to write a Secret of the namespace, which already decides the database's and the
  key ring's credentials. On the API the declared members (description, networks), a token issued beside the declared one, the declared
  token's revocation (by ID, and by value, which answers everyone but an administrator `202`) and the deletion answer `409
  managed_by_config`: the Secret is the one source of the Bastion's credential, and the values file rules it (the owner's rule,
  [Q-BAS-517](../spec/bastion.md#q-bas-517--the-declared-token-is-not-invalidated-on-the-api-and-no-token-is-issued-beside-it)). An
  administrator keeps the switches, the limits and the disable.
- **A leaked declared token, until the rollout.** It is replaced by a new value in the Secret; the migration of that rollout stores the new
  value and revokes the old one (`rotated`), and every replica refuses it within the revocation bound. Until then its holder can do on the
  interface what the Bastion can ([R-BAS-005](../spec/bastion.md#r-bas-005--what-the-bastion-token-can-do), verified against
  [routes.go](../../internal/bastion/iface/routes.go)), and nothing more: no package is read on it, no write is admitted, and the decision
  point gives it the level `public` alone. It can handshake and learn the registration's configuration
  ([H-2307](#h-2307--a-bastions-configuration-tells-its-holder-the-rules-and-networks-of-its-place)); read the feed's token and principal IDs
  and repository names; ask the check about a credential it holds, the throttle counting against an address it names, and add download
  events in the registration's name ([H-386](../spec/bastion.md#h-386--whoever-holds-the-bastion-token-can-test-credentials-name-client-addresses-and-add-download-events));
  read the public catalogue while the web interface is on; forward requests, anonymous ones reading what is public, with a stolen caller's
  credential what that caller reads, the caller addresses it names believed only from the declared networks; and, while the registration's
  handover is on, collect the data keys of the encrypted blobs it fetches cold ([H-1340](bastion-handover.md#h-1340--a-taken-over-bastion-collects-the-data-keys-of-the-encrypted-blobs-filled-through-it)).
  It does not displace the genuine Bastion: the main installation answers every holder alike, and the card lists the extra replica with
  its client address. A hard disable (the administrator's, R-BAS-133) refuses its forwards, checks and catalogue within 2 s; the
  handshake, the feed and the download intake stay open ([H-2443](#h-2443--a-disabled-bastions-token-still-answers-the-handshake-the-feed-and-the-download-intake)).
- **The values win after a restore** ([Q-AUTHZ-235](../spec/authorization.md#q-authz-235--the-values-file-rules-what-it-declares-quader-migrate-applies-it-over-whatever-a-restore-left)).
  A network the journal's replay removes from a declared registration is declared again by the next `quader migrate`: the networks are
  narrowed in the values file, and an older values file brings back the networks it lists.
- **A retired value comes back with Git** ([Q-BAS-468](../spec/bastion.md#q-bas-468--a-declaration-taken-out-keeps-the-registration-a-value-the-values-file-writes-back-is-valid-again), the owner's rule). A value the
  values file retired (a rotation, a declaration taken out) or that expired becomes the valid declared token again when the values bring it
  back: a revert, an older Secret, a restore with older values. A value retired because it leaked is then valid again, so a leaked value
  is replaced by a new one and never reverted to; the run logs a warning and records `bastion.updated` with `reinstated: true`. Only
  another registration's value stops the run. The value must be a Bastion token in the issued format, so the routing by prefix (R-BAS-005), the Bastion's
  own check and the log redaction hold for it as for every Bastion token.
- **It does not expire** ([H-2366](#h-2366--a-declared-bastion-token-does-not-expire)), and a restore can leave the Bastion refused until the
  next migration when `migrations.mode` is `disabled` ([H-2367](#h-2367--with-migrationsmode-disabled-a-restored-installation-holds-the-restore-points-declared-token-until-quader-migrate-runs)).

## The main installation's side of the interface

What the main installation does with a request that claims to come from a Bastion, in the order the request meets it
([R-BAS-008](../spec/bastion.md#r-bas-008--interface-routes-recognition-and-headers) to
[R-BAS-017](../spec/bastion.md#r-bas-017--the-real-client-and-the-bastions-host-at-the-main-installation)):

| Mechanism | What it guarantees | Code |
|---|---|---|
| Recognition | A request is a Bastion's only with a valid, enabled `bst` token in `Quader-Bastion-Authorization` (a forward) or `Authorization` (an interface call, which carries no `Quader-Bastion-Authorization`); every other `Quader-Bastion-*` header is ignored. The stages behind it get a copy of the request without the Bastion token, so neither the dispatcher nor a remote repository's outbound client can pass it on. | [recognize.go](../../internal/bastionmain/recognize.go) |
| Route-family backstop | A forward reaches only `/api/<format>/`, `/files/` and the registry root `/v2/` (R-BAS-051, whose token service, catalog and repository routes tell the marking their kind before they decide or read a body), judged on the path as the router decodes it segment by segment (`/api/%76%31/tokens` is `/api/v1/tokens`); anything else answers `404 not_found` before authentication, so a forward runs no route of the management API, the login tree or the UI with the caller's credential, and is never answered `bastion_token_invalid` for the caller's credential ([Q-BAS-115](../spec/bastion.md#q-bas-115--a-request-with-quader-bastion-authorization-is-a-forward-and-a-forward-reaches-only-the-package-families)) | [recognize.go](../../internal/bastionmain/recognize.go) |
| Forwarded headers | Each registration lists the networks its Bastion connects from (`egress`, at most 32, no `/0`); they are not in `server.trusted_proxies`. A Bastion's forwarded client address and host count only for a request whose Bastion token was recognized and that came from its own registration's networks; a request with that token from anywhere else - another registration's network included - and every request of a registration with an empty list is the Bastion's own request, from its address, and its request line says `bastion_egress: "unlisted"`, or `"none"` with an empty list; any request without the token from a Bastion's address - a workload sharing the egress - cannot choose its client address (rate limits, throttle, audit) or its response base URL ([Q-BAS-430](../spec/bastion.md#q-bas-430--a-bastion-is-recognized-by-its-token-its-reports-about-its-callers-count-only-from-its-own-registrations-networks), [Q-BAS-116](../spec/bastion.md#q-bas-116--the-bastions-forwarded-headers-count-only-for-a-recognized-request-from-an-address-of-bastionstrusted_proxies), [H-467](../spec/bastion.md#h-467--behind-the-main-installations-own-ingress-the-forwarded-host-is-what-the-ingress-reports)). The networks are read from the replica's snapshot of the registrations, never per request. | [recognize.go](../../internal/bastionmain/recognize.go), [egress.go](../../internal/bastionmain/egress.go), [snapshot.go](../../internal/bastionmain/snapshot.go), [wire_bastion.go](../../internal/app/wire_bastion.go) |
| Throttle of rejected Bastion tokens | The stage runs before the authentication stage with a throttle of its own for the address that sent the token (the size of R-AUTH-038's). The token service counts a rejected `qdr_bst_` token there once per replica and minute and a malformed one not at all; it asks the throttle after its cache and its memory of rejections, so a throttled address is refused a token the replica does not hold without a lookup, and a known one passes ([Q-BAS-65](../spec/bastion.md#q-bas-65--the-recognition-admits-an-interface-route-on-its-own-proof-throttles-tokens-it-cannot-place-and-counts-the-bastion-in-the-read-class), H-440). A Bastion token tried on an ordinary route counts on another budget (Q-BAS-96570). `token.rejected` names the request's source, also for a token whose registration was deleted, until `auth.tokens.retention_after_end` ([Q-BAS-15533](../spec/bastion.md#q-bas-15533--the-tokens-of-a-deleted-registration-stay-known-as-revoked-in-a-table-of-their-own)); the token's last use records the Bastion's own address | [recognize.go](../../internal/bastionmain/recognize.go), [authenticator.go](../../internal/bastionmain/authenticator.go), [bastion.go](../../internal/auth/token/bastion.go) |
| Interface routes | Admitted on the recognition alone, as the registration, which holds no grant and is not internal in the decision point ([Q-AUTHZ-320](../spec/authorization.md#q-authz-320--a-bastion-registration-is-not-internal-a-bastion-reads-for-the-caller-it-forwards-for)): the Bastion reads nothing on its own credential; the registration's requests are charged to the read class under its token ([H-438](../spec/bastion.md#h-438--the-interface-calls-of-a-bastion-share-the-read-budget-of-its-token)) | [bastion_services.go](../../internal/api/v1/bastion_services.go), [index.go](../../internal/authz/index.go) |
| Forwarded write | A Bastion refuses every write itself (R-BAS-095); a forward of one that reaches the main installation anyway is authenticated like a read (`401` without a credential where anonymous requests are refused) and, after the route match, refused `403 read_only` before any decision, handler or body read, unless its route is a read that takes a body ([R-BAS-014](../spec/bastion.md#r-bas-014--writes-through-a-bastion-are-refused-by-the-main-installation); no other route serves below the package families, `httpserver.CheckDoors`). A forwarded `GET` or `HEAD` of a route whose kind writes (`Upload`, `Delete`, `Admin`: Hugging Face's Xet write token, OCI's upload status) is refused the same way, so no write credential is issued through a Bastion ([Q-BAS-571](../spec/bastion.md#q-bas-571--a-xet-upload-through-a-bastion-is-refused-at-its-first-request-the-write-tokens)) | [mark.go](../../internal/api/bastionmark/mark.go) |
| Check | The caller's credential is validated by the authentication stage of the default endpoint as a direct request from the caller's address: the endpoint's token types, the failed-credential throttle and `token.rejected` apply to that address, never to the Bastion's. A subject that is not usable gets no shapes; the shapes of a usable one are decided on the caller's own subject, as at the main installation's door, with no mark of the Bastion (Q-BAS-148). No `authz.denied` is written, and the request log line stays the registration's ([Q-BAS-119](../spec/bastion.md#q-bas-119--the-check-runs-the-credential-through-a-stage-that-records-nothing-in-the-request-log)). | [bastion_check_api.go](../../internal/api/v1/bastion_check_api.go) |
| Feed | Entries carry IDs and qualified repository names only. A cursor that is gone, from the future beyond the lookback or older than the audit retention, or too far behind, answers `reset`, never a truncated list. A synthetic cursor that consumed a late commit names it, so its loss resets too ([Q-BAS-587](../spec/bastion.md#q-bas-587--a-synthetic-cursor-names-the-newest-event-it-returned-behind-it)); a read without entries answers the database's time as the cursor, so no Bastion's clock shortens the lookback for late commits ([Q-BAS-15532](../spec/bastion.md#q-bas-15532--the-feeds-empty-answer-carries-the-main-installations-time)); what a reset cannot see is H-3876. An event's time is taken in the last step before its commit; the lookback covers the commit, and an answer the feed does not end is bounded by its revalidation ([Q-BAS-52670](../spec/bastion.md#q-bas-52670--an-audit-event-is-written-in-the-last-step-before-its-commit-and-carries-the-time-of-that-step)); what the lookback does not cover is H-5182. An event whose target cannot be read drops every answer. Every journaled event is either mapped or listed with the reason it narrows nothing a Bastion keeps, held to the audit registry by a test; moving a repository to another project and removing or re-roling a project member drop every permission answer ([Q-BAS-120](../spec/bastion.md#q-bas-120--unassigning-a-repository-from-a-project-drops-every-permission-answer-and-every-journaled-event-is-classified)). A restore makes the feed answer reset to a Bastion whose cursor lies before it, because the journal replay re-applies narrowings without writing audit events (R-REPO-061). A narrowed repository and a new claim end the cached answers of the repository and of the virtual repositories over it (`content`), a `global` claim every answer (`grants`), so a name that a member removal, a pattern or a claim took away is not served from a Bastion's cache for the entry's period ([Q-BAS-146](../spec/bastion.md#q-bas-146--a-content-narrowing-and-a-claim-of-scope-members-yield-a-content-entry-a-global-claim-yields-grants)). | [feed.go](../../internal/bastionmain/feed.go) |
| Download intake | Events are recorded as `artifact.downloaded` marked `origin: bastion` with the registration's name, a time in the future at the time of receipt; a lost, expired or malformed event is counted in `bastion.downloads.dropped`. A batch is charged to its registration by its events (`bastions.downloads.events_per_second`, in units of 100); beyond it the answer is `429` and nothing is recorded ([Q-BAS-117](../spec/bastion.md#q-bas-117--download-events-are-charged-to-their-registration-by-their-count), [H-468](../spec/bastion.md#h-468--the-download-budget-is-per-registration-so-many-registrations-at-their-budget-still-fill-the-audit-buffer)). The time the Bastion reports is trusted, so an event can land behind the position of a reader that follows the trail by time ([R-BAS-016](../spec/bastion.md#r-bas-016--download-intake)). | [downloads.go](../../internal/bastionmain/downloads.go) |
| Last contact | Written at most once a minute per replica, at most 256 rows per registration, those from outside its listed networks removed first, 7 days after the last contact at the latest except the newest one and those that owe the confirmation of a disable; a change of a reported value is `bastion.contact`, and another token is written with the contact that brings it. The values are what the Bastion says about itself, except the address, which is the one the main installation saw: from outside the listed networks, a contact changes nothing of a replica heard from inside them within the last three minutes, and a state, a goodbye and a confirmation nothing of a row a listed address wrote ([R-BAS-010](../spec/bastion.md#r-bas-010--handshake)). Which replica runs, is silent or was replaced is computed from these rows ([Q-BAS-78240](../spec/bastion.md#q-bas-78240--the-main-installation-says-which-replica-runs-is-silent-or-is-an-earlier-one)), so a goodbye and a confirmation are the Bastion's word too. | [contact.go](../../internal/bastionmain/contact.go) |

`Quader-Bastion-Authorization` is redacted like `Authorization` in every log, span and support bundle: the key rule of R-OPS-013 matches
the word `authorization` in a header name (tested in [redact_bastion_test.go](../../internal/observability/redact_bastion_test.go)). No
`Quader-Bastion-*` request header is echoed; the one header on an answer to a Bastion request is the interface version.

### Who may speak as a Bastion

Two proofs, held apart (built with package E13 on 2026-11-26,
[Q-BAS-430](../spec/bastion.md#q-bas-430--a-bastion-is-recognized-by-its-token-its-reports-about-its-callers-count-only-from-its-own-registrations-networks)):

```text
                       valid bst token of X?
                        │no                 │yes
                        ▼                   ▼
             an ordinary request     X's request (marking, interface routes)
             forwarded headers by           │
             server.trusted_proxies         ▼   came from a network of X's own egress?
             only                     │no                          │yes
                                      ▼                            ▼
                        X's own request, from its      the caller's address and host X
                        address; "unlisted" in the     forwards count, and its check's
                        request line                   clientAddress
```

| Who | May |
|---|---|
| A holder of X's token, from anywhere | be X: its interface routes, its marked forwards, its handshake (the contact records the address it came from) |
| A holder of X's token, from a network X's registration lists | also speak for X's callers: their address for the limits, the throttle, the blocks and the audit (the forward's headers, the check's `clientAddress`, a download event's `clientAddress` and an anonymous usage row's address, decided by `Recognition.Caller`), and the host documents are rendered for |
| Anyone else at a Bastion's address | nothing of the above; a request without the token is an ordinary request from that address |
| A holder of `endpoints:write` | change X's networks on its card or by `PATCH` (`bastion.updated` records the lists before and after, and journals what it removed) |

A token of X used from Y's network is X's request and speaks for no caller: one registration's network never lends its trust to another
registration's token. A removal of networks is journaled and replayed after a restore (R-BAS-017, R-HA-054), so a restore never gives
a token more networks than last allowed. What stays open is a network listed too widely ([H-2291](#h-2291--an-egress-list-that-no-longer-names-a-bastions-address-pools-its-callers))
and a network also in `server.trusted_proxies` ([H-2349](#h-2349--a-bastions-network-that-servertrusted_proxies-covers-is-trusted-for-every-request-and-only-logged)).

## Where abuse is stopped

| Stage | What it knows | What it does | Requirement |
|---|---|---|---|
| Network provider | bandwidth | absorbs volumetric attacks, or does not (H-382) | outside Quader |
| HAProxy Ingress (stage 1, switchable) | the client address | a per-address request and connection limit, set wider than the Bastion's | R-BAS-038 |
| Bastion block list (stage 2) | refusals per address, shared through Valkey | blocks an address that collects too many refusals, with durations doubling to 24 h; IPv6 per `/64` | R-BAS-037 |
| Bastion limits | credential or not, misses, failures | per-address request rates (anonymous stricter), per-address miss budgets, the failed-authentication timeout | R-BAS-035, R-BAS-036 |
| Concurrency budget | requests to the main installation | at most `max_concurrent` across replicas, anonymous at most a share; collapsed misses | R-BAS-025 |
| Cache room | the stored bytes of each area, from its listings and its own commits | a fill that would take its area past `max_bytes` is not kept, and a sweep starts at once above 95 %, so a flood of distinct artifacts cannot fill the cache volume or get the pod evicted; what was served twice is evicted after what was served once, within 80 % of an area, so single requests for distinct artifacts do not evict what others read twice (H-2290) | R-BAS-089, R-BAS-098 |
| The replica's memory | the size of what it keeps of a request | keeps the SHA-256 of a request's target and headers and never the text, and bounds answers, negative entries and private copies in bytes, so long addresses and long refusals evict older entries instead of adding to the memory ([Q-BAS-595](../spec/bastion.md#q-bas-595--a-replica-holds-the-hash-of-a-key-and-counts-kept-values-in-bytes)) | R-BAS-020, R-BAS-023, R-BAS-024 |
| Main installation's populate check | that a forward's caller is anonymous | an anonymous caller through a Bastion reads what a remote repository holds and never makes it fetch from its upstream, so no internet caller spends the upstream's quota (Docker Hub's pull limit); an uncached item is `403 populate_not_permitted` ([Q-BAS-531](../spec/bastion.md#q-bas-531--an-anonymous-caller-through-a-bastion-reads-what-a-remote-holds-and-never-fills-it)). A caller with a token fills as at the main installation's own door: the distribution decides the read, and the action of `cacheFillAction` is asked of the caller's own rights | R-AUTHZ-008, R-BAS-094 |
| Main installation | the real client, through the registration's own networks (`egress`) for a recognized Bastion request | its own rate limits, throttle and audit, applied to the client, not to the Bastion; with an empty list, or from an unlisted address, to the Bastion's address for all its callers (H-2291) | R-BAS-017 |

Without Valkey every counter and block holds per replica at the configured value divided by the chart's replica count ([H-2449](#h-2449--without-valkey-every-limit-and-block-counts-per-replica)).

**What the guard does with an address** ([guard](../../internal/bastion/guard/instance.go), R-BAS-035 to R-BAS-037):

- The address is the one R-ARCH-006 yields with the Bastion's own `server.trusted_proxies`; an IPv6 address counts as its `/64`, so one
  host that owns a whole prefix is one address. `exempt_cidrs` are never limited, timed out or blocked: an entry is a promise that nothing
  behind that network abuses the Bastion.
- **Every request counts, whatever its path** ([Q-BAS-525](../spec/bastion.md#q-bas-525--every-request-past-the-host-and-the-block-list-takes-one-token-of-its-addresss-request-limit)).
  After the host and the block list, every request the client listener answers takes one token of one bucket of its address before
  anything else answers it: the web interface's pages, the files of its bundle and its data the class `gui` (a browser's first load is 17
  to 29 requests against a burst of 100, [Q-BAS-526](../spec/bastion.md#q-bas-526--the-web-interfaces-files-and-data-count-as-pages));
  `robots.txt`, the sitemap and a method the web interface refuses the anonymous class; a request the Bastion answers with its own
  challenge the class `challenge`; every other request the class of its credential,
  a path that is no address (`404`), a refused method, an oversized token form and a disabled replica's `503` included. So a content
  discovery or template scanner is refused `429 rate_limited` after its burst and blocked once its refusals pass the threshold, like any
  other flood, whether it asks a page or not; before, such a path was answered before the limit and a scanner that asked no page was
  never limited or blocked (the authorized attack of 2026-11-27: about 140,000 requests from one address at up to 790 a second, blocked
  only by its 3,002 refusals of the page limit). A request for a foreign host (`421`) takes no token: the chart's Ingress routes only the
  Bastion's hosts ([Q-BAS-527](../spec/bastion.md#q-bas-527--a-request-for-a-foreign-host-takes-no-token)). The count costs a `404` one
  limiter call more, 0.7 µs in memory and with Valkey one round trip until the address is blocked
  ([Q-BAS-528](../spec/bastion.md#q-bas-528--a-not-served-request-costs-one-valkey-round-trip-more-until-its-address-is-blocked)).
- **The class is the credential's form, not its presence** ([Q-BAS-529](../spec/bastion.md#q-bas-529--a-credential-the-bastion-refuses-itself-counts-in-the-anonymous-request-class),
  2026-11-28). A request counts in the authenticated class only when its `Authorization` header, or the token form's
  password, holds a credential the Bastion reads (a scheme it reads, a readable Basic, a known prefix and the checksum); a junk header,
  an unknown prefix, an empty token or a Bastion token counts in the anonymous class and is answered `401 invalid_token` locally. A
  well-formed token stays in the authenticated class until the main installation refuses it, and the failed-authentication timeout
  bounds how many such refusals an address collects. Before, any non-empty header bought the authenticated figures (four times the
  anonymous rate): about 12,000 junk Basic credentials at about 100 a second in the attack of 2026-11-27 were never limited.
- **The class `challenge`** ([Q-BAS-167140](../spec/bastion.md#q-bas-167140--a-request-the-bastion-answers-with-its-own-challenge-counts-in-a-class-of-its-own-and-in-no-budget)).
  A `GET` or `HEAD` without a credential that the Bastion itself answers with `401` has a bucket of its own per address, with the figures
  of the authenticated class, and is charged to no budget. The replica decides the class from its memory before the limit: the version
  check `/v2/`, every read while the main installation admits no anonymous request, a repository whose refusal `401` it holds for that
  address. A challenge costs no request to the main installation, no read of the cache and no byte of content; with Valkey a kept
  refusal costs one look-up in the shared answers. A marked request that is
  answered otherwise is charged to its address before it is answered, and its request to the main installation is a miss of the
  anonymous class like any other (`challenged`, `chargeLate`).
- Each refusal of a request limit, a miss limit or a timeout counts toward one threshold. Above it the address is blocked, for 15 minutes
  and twice as long for each further block within 24 h, up to `max_duration`. A blocked address costs the Bastion one comparison in memory
  and is answered `429 address_blocked`; its requests are not logged one by one, the block is, once.
- The failed-authentication timeout counts a credential the main installation rejects on any read, the token form, an audit and an
  advisory query included ([Q-BAS-598](../spec/bastion.md#q-bas-598--a-read-with-a-body-takes-the-steps-of-a-get)), so passwords cannot
  be tried there outside it. One rejected token counts once per answer period on every route, the registry's sign-in
  included ([Q-BAS-599](../spec/bastion.md#q-bas-599--a-rejected-credential-is-refused-on-the-registrys-core-routes-too)), however many
  requests with it run at once ([Q-BAS-600](../spec/bastion.md#q-bas-600--one-rejected-credential-is-one-failed-authentication-per-answer-period)), so neither a
  client that keeps trying one stale token nor a parallel build with it puts its address into the timeout. A guesser sends another token
  each time and is counted each time.
  The timeout refuses only a credential for which the Bastion holds no usable answer: a partner's known token behind the same address
  keeps working, and the guesser keeps anonymous access (Q-BAS-36).
- A credential the Bastion refuses by its form counts nothing toward that timeout ([Q-BAS-603](../spec/bastion.md#q-bas-603--a-credential-refused-by-its-form-is-no-failed-authentication)).
  The Bastion reads its form and a public checksum and compares it with no secret, so its sender learns nothing and tries nothing at the
  main installation; the count only ever turned away the well-formed tokens of others behind the address. It is answered
  `401 invalid_token` during the timeout too, not `429`, and its address's anonymous request limit and the block bound it. An address that
  sends only such credentials shows in `quader_bastion_refused_total{reason="invalid_token"}` and as a block, not as a timeout ([Q-BAS-530](../spec/bastion.md#q-bas-530--a-malformed-credential-during-the-failed-authentication-timeout-stays-401)).
- A limit admits up to its rate and a refused request or miss consumes nothing, so a client slightly over its limit is not starved and does not
  collect the refusals that block (Q-BAS-127; before, at 330 misses a minute against 300 no miss was admitted from the second minute and the
  address was blocked for 15 minutes, doubling to 24 hours, with its hits, which cut off every partner behind a shared address). A flood of several
  times the limit still reaches the threshold.
- **The defaults and what a flood can still do** (R-BAS-092, set from the measurement of real clients so that one normal command, and two
  at once from one address, never meet them; a `dotnet restore` of 1,000 packages included since 2026-12-04). Anonymous: 50 requests a
  second with a burst of 2,500 and 2,500 misses a minute; with a credential: 200 a second with a burst of 4,000 and 4,000 misses a minute;
  challenges: 200 a second with a burst of 4,000; a
  block after 3,000 refusals a minute; at the ingress 5,000 HTTP requests a second, which holds both halves of a signed-in restore of
  1,000 packages (4,002), and 1,024 in flight, one replica's `server.max_in_flight`,
  so one address that asks for one path can fill the replica the routing by path pins it to (R-BAS-033). One address is admitted at most
  5,500 anonymous requests in its first minute and 3,000 in each further, is answered at most 16,000 challenges in its first and 12,000 in
  each further, sends at most 2,500 anonymous misses a minute toward the main
  installation, and is blocked within about six seconds when it floods at 1,000 a second, about one at the ingress's 5,000. A thousand
  addresses are not bounded by these figures, which are per address: by count they could send 3,000,000 anonymous requests and 2,500,000
  misses a minute (600,000 and 30,000 before R-BAS-092). What bounds them is the Bastion's capacity
  (`server.max_in_flight` per replica, hits served from the cache), the network provider (H-382), and toward the main installation the
  concurrency budget, which lets at most 16 anonymous requests of a Bastion of two replicas reach it at once and answers the rest
  `503 busy` after 2 s; each forward is charged to its caller at the main installation (R-BAS-017). Raising the per-address figures
  therefore widened what one address can do, not what the main installation receives from many. The ingress's figure is per address and per
  replica of the controller ([Q-BAS-151200](../spec/bastion.md#q-bas-151200--the-edges-default-holds-a-signed-in-restore-of-1000-packages-5000-requests-a-second));
  one address at that figure is blocked within about a second and then costs the Bastion a blocked answer from memory for each request (6.0 µs
  in process, measured on 2026-11-27).
- **The budget of one address or one subject** counts after the flood protection. In the profiles of a new registration the requests an hour
  are what the rate admits in an hour, 180,000 for an address without a credential and 720,000 for a signed-in subject, and the anonymous
  burst is the flood protection's, so the rate is the bound of the requests
  ([Q-LIM-60490](../spec/usage-and-limits.md#q-lim-60490--the-hour-of-a-bastion-profile-is-what-its-rate-admits-in-an-hour-and-the-anonymous-burst-is-the-flood-protections)).
  The bytes and transfers of downloads, the requests to the main installation and the refused requests have figures of their own. The bytes a
  fill reads are counted as uncached to the caller that leads it, whether it receives them or not, and a caller whose uncached bytes of the hour
  or bytes of the day are used up starts no fill of a download
  ([Q-BAS-182330](../spec/bastion.md#q-bas-182330--the-caller-that-leads-a-fill-pays-every-byte-it-reads-and-none-starts-for-a-caller-whose-byte-figure-is-used-up)). The
  anonymous ceiling, the slots and the throughput bound what reaches the main installation. A document from the cache is counted in the bytes
  and neither refused nor paced by them (R-LIM-007): the request figures, the flood protection and the replicas' `server.max_in_flight`
  bound it ([H-5302](usage-and-limits.md#h-5302--a-document-from-a-bastions-cache-is-bounded-by-the-request-figures-alone)).
- The address the guard counts is only the client's when the chart's `config.server.trusted_proxies` names the ingress controller's pods; the
  chart refuses a render without it while its Ingress is on (Q-BAS-130). Before, every caller shared the controller's address by default: one
  client's bad tokens put every unverified credential into the timeout and a flood blocked the Bastion for everyone.
- Without Valkey the maps of the counters, buckets and blocks are bounded at 100,000 keys each, sharded, and evict the least recently used entry in
  constant time; a flood of addresses from an IPv6 /47 neither scans a map under a lock every request takes nor holds a lock across Valkey round
  trips (Q-BAS-128).
- The guard never refuses on its own fault. If the shared state fails, the request is admitted; with Valkey unavailable the
  counters and blocks work from memory at the configured value divided by `bastion.replicas`, and `quader_ratelimit_fallback` and
  `quader_valkey_available` say so (Q-BAS-94).
- With Valkey the block list, the timeouts and the counters are shared: a block set by one replica holds on every replica at its next
  request. What Valkey holds is chosen by whoever can write to it; the answers are signed (below), the blocks and counters are not.
  Write access to the Bastion's Valkey therefore lets its holder block an address or reset a counter, which is a denial or a missing limit
  and no grant of access; the ACL rule of the Bastion's user confines it to `quader-bastion:*` and a read of the main installation's
  mark ([below](#the-bastions-valkey-is-never-the-main-installations)).
## What the main installation tells the Bastion about a response

The main installation marks the response of a recognized Bastion request (R-BAS-013) and refuses a forwarded write as R-BAS-095's
backstop; a Bastion sends none. The code is
[internal/api/bastionmark](../../internal/api/bastionmark/mark.go); the lookups that feed `absent` are in `internal/formathost` and
`internal/files`.

- **Only a recognized Bastion sees the marking.** The headers are added to the response of a request that carries a valid Bastion token
  and stripped from every other response, a header a handler set included. A caller learns its own shape from nobody. This is held for the
  default endpoint's chain, the only one that carries the stage; the other endpoints add no such header (nothing sets one) and
  the remote engine copies a fixed list of upstream headers.
- **`absent` is never a hidden item.** A negative entry is replayed to full readers only (R-BAS-024). The class `absent` therefore
  needs a `full` shape, a lookup that found the item missing for every subject, and no refusal, pattern refusal, serve-time check or
  remote member that could not tell on the way; every other `404` is `pass` ([Q-BAS-70](../spec/bastion.md#q-bas-70--absent-is-derived-from-the-notes-of-the-cores-lookups-and-only-for-a-full-reader)).
  A refused wiki question, a refused path of a listing and a hidden row count as refusals, and kit check 25 holds every format's `absent`
  `404`s to a lookup of the package the request addresses (R-BAS-024). What the check's cases do not reach is said in
  [R-BAS-013](../spec/bastion.md#r-bas-013--marking-of-responses-to-bastion-requests).
- **`full` is checked against the decision point.** A full shape never meets a refused read: `TestR_BAS_012_ShapeAgreesWithTheDecisionPoint`
  asks the decision point for every read of its fixture, the wiki of every package included, and `content:metadata-read` alone, a scope
  that narrows, exposure rules and a missing populate right are all `partial`. So are a wiki read and a fill of a frozen mirror that only a
  grant or a scope narrowed by package allows: until the build of R-BAS-080 (2026-11-22) both were asked on a coordinate without a package,
  which such a grant matches, and the repository shape was `full` while the wiki or the fill of another package was refused. A package
  shape (R-BAS-080, `PackageReachOn`) is held the same way by `TestR_BAS_080_PackageShapeAgreesWithTheDecisionPoint`.
- **A shared document is the same for every full reader.** Kit check 12 sends each `Metadata` and `Computed` document as a user, a
  service account and the anonymous caller, each with its own request context and its own credential, client, session and forwarded
  headers except those the answer names in `Vary`; npm's `-/whoami` and `-/ping`, which differed, are `Volatile`.
- **An answer that depends on who asks is never shared.** A route that names its caller, or hands out a token or a grant of the caller's, is
  `Volatile`; kit check 38 asks each such route as two signed-in callers. Before, within a minute of one reader's request
  (`metadata_revalidate_after`), another reader of the whole repository could get that reader's name from Hugging Face's `api/whoami-v2`,
  and from the version document of Terraform's mirror links with the download grant of that reader's token: no more than it could read
  itself, but fetched and recorded as the other. Closed by [Q-BAS-10460](../spec/bastion.md#q-bas-10460--an-answer-that-names-its-caller-is-volatile-and-the-kit-asks-two-signed-in-callers),
  test `TestR_BAS_013_AnAnswerThatDependsOnTheCallerIsEachCallersOwn`.
- **A refused read says nothing about the caller's shape.** The marking learns the decision only once a read was allowed, on `/files/` as
  on the format routes, so a refusal carries no `Quader-Bastion-Read`.
- **The Bastion token cannot write.** A write route (kind `Upload`, `Delete`, `Admin`, or an action other than `read`) is refused before any
  handler runs and before a body is read, as a probe and as a forwarded request; the refusal names the main installation's URL of the
  repository and no secret. `GET` and `HEAD` on those routes are decided as the caller's own request. The probe gets there with anonymous
  access off as well: it is admitted for routing only.
- **The subject header carries IDs and an expiry.** `token=<token ID>; principal=<principal ID>; expires=<unix seconds>`, for a link
  `link=<link ID>; principal=<its creator's ID>` (R-BAS-139), `anonymous` or
  `invalid` (no caller was accepted: a `401` that rejects the credential or asks an anonymous caller to sign in, a throttle's `429`, an
  outage's `503`, a session cookie): no name, no group. Only the `401` rejects a credential (R-BAS-013). A token that was accepted stands
  on a handler's `401`, so a login route's refusal does not make a Bastion refuse a valid token
  ([Q-BAS-604](../spec/bastion.md#q-bas-604--a-handlers-401-to-an-accepted-token-states-the-token)). A handler's `401`
  that means the token has ended is answered on writes only, which a Bastion refuses itself; the feed's `token` entry ends its answers.

## What the request flow enforces

These are properties of [internal/bastion/engine](../../internal/bastion/engine); each has a test named for its requirement.

| Property | Where | Test |
|---|---|---|
| A path outside `/api/<format>/<projectKey>/<repoKey>/…` and `/files/<projectKey>/<repoKey>/…`, a project or key that fails INV-5's rule, and a path with one segment after the format, is refused before any request, after the request limit has counted it | `readPath`, `stepRefusal`, `forwardable.Path` | `TestR_BAS_003_OnlyThePackagePathFamiliesReachTheReadFlow`, `TestR_BAS_035_R_BAS_037_APathThatIsNoAddressCountsAgainstItsAddress` |
| The same repository key in two projects is two repositories: the read-shape answer is keyed by credential and the qualified name `<projectKey>/<repoKey>`, so a caller's answer for one is never used for the other | `shapeKey`, `forwardable.Path` | `TestR_BAS_018_TheAddressedRepositoryIsTheQualifiedName`, `TestR_BAS_018_ARepositoryOfAnotherProjectIsAnotherRepository` |
| A malformed token, a `bst` token and an unknown prefix are refused without a request and are no failed authentications; `X-NuGet-Apikey` and cookies are never read as credentials | `parseCredential` | `TestR_BAS_019_AMalformedTokenAnswers401WithoutARequest`, `TestR_BAS_036_ACredentialRefusedByItsFormIsNoFailedAuthentication`, `TestR_BAS_019_TheNuGetAPIKeyIsNeverAReadCredential` |
| A link is read from the path of `/files/-/` only: malformed it is refused without a request, in `Authorization` it is refused like `bst`; every refusal of the route is the main installation's `404`, never a challenge | `parseLink`, `parseToken` | `TestR_BAS_139_ALinkIsServedAndKeptLikeAToken`, `TestR_BAS_139_TheRefusalIsTheMainInstallationsBytes` |
| No answer is keyed by a token: the key is the SHA-256 of the token string, with the scheme in front of it for a password (Basic or the token form), `Token` and a bare token, so a refused presentation is never the token's answer in another ([Q-BAS-601](../spec/bastion.md#q-bas-601--a-token-presented-as-a-password-is-keyed-apart-from-the-token-as-bearer)), and the string lives in memory for the request | `credentialKey`, H-447 | `TestR_BAS_019_TheCredentialKeyIsTheSHA256AndNoTokenIsKept`, `TestR_BAS_019_AnswersAreKeyedByThePresentation` |
| A cached artifact or document is served only to a caller with a usable `full` answer or a usable URL answer `allowed`; every answer is judged at each use by the four rules of R-BAS-020, so one obtained before a revocation is never used after it, in memory or from Valkey | `fromEntry`, `answerStore.get` | `TestR_BAS_020_AnAnswerObtainedBeforeARevocationIsNeverUsedAfterIt` |
| A forged or moved answer or negative record in Valkey is ignored and deleted by the store that signs and verifies them (the engine hands over plain records and never sees one that failed); an entry rewritten in the bucket is ignored and deleted by the cache | the Valkey `AnswerStore` (Q-BAS-93), `Cache.LookupEntry` through `loadEntry` | `TestR_BAS_034_*` in `test/integration/bastionshared`, `TestR_BAS_032_AnEntryRewrittenToPointAtOtherBytesIsIgnored`, `TestR_BAS_020_AnswersAreSharedThroughTheSharedStoreAndAnUnreadableRecordIsIgnored` |
| A document filtered for a caller is kept in memory only, under that caller's key, and validated with a conditional request on every use; a narrowed reader never receives the shared document and never gets a negative entry; the one exception is a reader the main installation itself validated: its `304` to the shared entry's validator proves that the caller's document is those bytes, and they are served without renewing the entry (Q-BAS-107) | `onPrivate`, `fromNegative` | `TestR_BAS_023_APartialReaderNeverReceivesTheSharedDocumentAndTheSharedEntryStaysUntouched`, `TestR_BAS_024_APartialReaderAsksTheMainInstallationEveryTime` |
| No request header of one caller decides what another is served: a forward carries the listed headers and the loop marks alone, and the cache key holds the forwarded values of the headers `Vary` names, for a filtered copy too | `mainclient.ForwardedHeader`, `keyFor`, `learnVary` | `TestR_BAS_021_AForwardCarriesTheListedHeadersAlone`, `TestR_BAS_018_AKeyHoldsTheHeaderValuesTheMainInstallationReceived`, `TestR_BAS_018_APrivateAnswerTeachesItsVary`; kit check 19 |
| A forged loop mark changes its sender's answer alone: the main installation answers its own mark `pass`, which is never kept | `state.looped` ([mark.go](../../internal/api/bastionmark/mark.go)), `onPass` | `TestR_BAS_013_AnAnswerToTheOwnLoopMarkIsPass`, `TestR_BAS_021_AnAnswerToALoopMarkIsItsSendersAlone` |
| A `304` that gave a caller the shared document allows those bytes only; the next version of the entry is asked for again | `answerVal.allows` | `TestR_BAS_020_ADocumentsURLAnswerHoldsForTheBytesItConfirmed` |
| The headers of the interface, the replica header, `Cache-Status`, cookies and the hop-by-hop headers never reach the caller, and the caller's cookie, conditionals, range and forwarded-for headers never reach the main installation | `replayHeader`, `mainclient.ForwardedHeader` | `TestR_BAS_021_AMissIsForwardedWithTheCallersCredentialAndTheListedHeaders`, `TestR_BAS_021_TheCallerReceivesTheMainInstallationsAnswerWithoutTheInternalHeaders` |
| A write is refused `403 read_only` before its body or its credential is read, and nothing reaches the main installation | `write` | `TestR_BAS_095_AWriteIsRefusedAtTheBastionInTheFormatsShape` |
| Below `/v2/` only the core routes and `/v2/<projectKey>/<repoKey>/…` (on a bound host every path, as the main installation reads it) are classified; any other path answers the Bastion's own `404 NAME_UNKNOWN` without a request; the version check without a credential is the Bastion's own `401` | `forwardable.Path`, `versionChallenge` | `TestR_BAS_051_TheRegistryRootIsAPathFamilyOfTheBastion`, `TestR_BAS_057_ABoundHostIsClassifiedAsItsRepository` |
| On a bound host only the bound format's prefixes are the bound repository, and only while the handshake names the binding with its format: a declared path on an exact match of the path as received, `/v2/` for a format that has it. A handshake whose binding names a format without a bound prefix, or one member without the other, fails, so a Bastion never keys a request by a repository the main installation does not serve there ([Q-BAS-563](../spec/bastion.md#q-bas-563--a-bastion-serves-a-bound-host-of-every-format-and-reads-a-signed-token-request-and-a-download-grant-as-credentials-it-passes-on)) | `forwardable.Path`, `Handshake.ValidateBinding` | `TestR_BAS_057_ADeclaredBoundPathIsServedAsTheBoundRepository`, `TestR_BAS_057_ABoundRegistrysV2IsItsRepository`, `TestR_BAS_057_TheHandshakeCarriesTheFormatTable` |
| What a Bastion keeps of an answer (an entry, a running fill, a URL answer that allows or refuses, a caller's copy of a document, a negative entry) carries the repository the answer's marking names (the request's repository for a refusal whose answer names none) and answers without a request only a read of that repository. On a bound host, whose paths name no repository, a binding that moves opens nothing kept for another repository, also while the main installation's replicas and the Bastion do not agree yet ([Q-BAS-580](../spec/bastion.md#q-bas-580--what-a-bastion-kept-under-a-key-serves-only-the-repository-it-was-kept-for)) | `decidedFor`, `keptFor`, `renewed` | `TestR_BAS_057_AMovedBindingServesNothingKeptForTheOldRepository`, `TestR_BAS_057_AMovedBindingFollowsNoFillOfTheOldRepository`, `TestR_BAS_057_AMovedBindingAnswersWithNoRefusalAndNoCopyOfTheOldRepository`, `TestR_BAS_057_WhatAnAnswerLeavesIsKeptForTheRepositoryItNames` |
| A signed token request (R-AUTH-050) is a credential on `GET /v2/_token` only: checked by its form, refused without a request when malformed, forwarded unchanged, and nothing of its answer kept; the main installation verifies its time, its signature over the Bastion's host and its key | `signedRequest` | `TestR_BAS_057_ABoundRegistrysV2IsItsRepository`, `TestR_AUTH_050_ABastionReadsTheFormOfASignedTokenRequest` |
| A download grant in the query of a request without `Authorization` is the grant's credential, never the anonymous caller's: checked by its form and its expiry (refused without a request), forwarded unchanged, verified by the main installation on every read (a conditional request at least), and no answer kept for it; its bytes are kept apart from the path's reads without a grant, and a `Location` naming one reader's grant reaches that reader only. Before, a grant's read on a Bastion with anonymous reads on left the token's shape as the anonymous caller's (dormant, found while building, [Q-BAS-563](../spec/bastion.md#q-bas-563--a-bastion-serves-a-bound-host-of-every-format-and-reads-a-signed-token-request-and-a-download-grant-as-credentials-it-passes-on)) | `grantCredential`, `grantTarget`, `credential.keeps`, `keepHeader` | `TestR_BAS_019_ADownloadGrantIsACredentialOfItsOwn`, `TestR_BAS_019_ABastionReadsTheFormOfEveryGrantTheMainInstallationMints` |
| The token service's answer is passed on and never kept, collapsed or put into an answer; the form of `POST /v2/_token` is read only for its password's syntax and slot class, at most 16 KiB | `passCore`, `onPassOnly`, `readTokenForm` | `TestR_BAS_051_TheRegistryRootIsAPathFamilyOfTheBastion` |
| The Galaxy clients' `Authorization: Token` is read on `/api/<format>/…` only, checked like any token and forwarded unchanged; its answers are keyed apart from the same token's under Bearer or Basic, so the main installation's refusal of the scheme on one route is never the token's answer on another | `parseCredential` | `TestR_BAS_019_TheGalaxyTokenSchemeIsACredentialOfTheProtocolFamily` |
| A token without a scheme, as Cargo and RubyGems send it, is read on `/api/cargo/…` and `/api/rubygems/…` only, checked like any token before a request, keyed apart from the same token under another scheme and forwarded unchanged; on every other path it is refused without a request. The formats' names are the Bastion's own list, which no format's route may contradict (Q-BAS-589, ADR-740) | `authorization`, `parseCredential` | `TestR_BAS_019_ABareTokenIsReadOnThePathsOfTheFormatsThatDeclareIt` |
| A token in the Hub's spelling `hf_qdr<type><rest>` is read on `/api/huggingface/…` only, as the token it spells and with that token's answers, the header forwarded unchanged; on every other path it fails the syntax step without a request. The format's name is the Bastion's own constant, held equal to the routes that declare `Route.HubTokenSpelling` (ADR-368) | `parseCredential`, `mainclient.FromHubSpelling` | `TestR_BAS_019_ATokenInTheHubsSpellingIsReadOnTheRoutesThatDeclareIt`, `TestR_BAS_019_TheHubSpellingAgreesWithTheMainInstallations` |
| A registry token is a credential below `/v2/` only, checked by its form; one that names the anonymous principal is forwarded without `Authorization`; its read shape is recorded at most `partial` whatever the main installation marks; `insufficient_scope` keeps no `invalid` answer and counts nothing | `parseCredential`, `capRead`, `insufficientScope` | `TestR_BAS_052_RegistryTokensAtTheBastion` |
| A Xet token (a registry token whose unverified claim `x` is true) is a credential on `/api/huggingface/<repo>/api/xet/read/…` only, checked by its form and expiry, forwarded unchanged and verified by the main installation on every use; no answer of it is kept, and on every other path it is a token of unknown prefix. The Bastion mints no token and no grant; the main installation renders every xorb link on the Bastion's host with its own grant ([Q-BAS-570](../spec/bastion.md#q-bas-570--a-bastion-serves-a-xet-read-the-main-installation-answers-the-token-and-the-reconstruction-the-bastion-synthesizes-the-xorbs-from-the-file-it-keeps)) | `xetToken`, `credential.keeps` | `TestR_BAS_019_AXetTokenIsTheCredentialOfAXetRead`, `TestR_BAS_052_AXetTokenIsReadAsTheTokenServiceWritesIt` |
| A xorb is served from the file the Bastion keeps only after the conditional request in which the main installation verifies that xorb's grant; the file is kept once per repository and SHA-256 under a target no request path can name, and only from an answer the main installation marked artifact with that SHA-256 after the file's download checks (`Items.Check`, the malware gate included). From the kept file no byte of a segment leaves before the segment is verified (R-BAS-032, [Q-BAS-60700](../spec/bastion.md#q-bas-60700--a-ranged-read-of-a-kept-object-is-checked-against-segment-digests-taken-from-one-verified-read)); from a running fill the bytes leave without the withheld tail ([H-3648](#h-3648--a-xorb-served-during-its-files-fill-leaves-before-the-file-is-verified)) | `readXet`, `xorbTarget`, `serveXorb`, `xetXorb`, `Cache.OpenRange` | `TestR_BAS_032_AXorbOfAReplacedFileIsServedFromTheMainInstallation`, `TestR_BAS_032_ARangeOfAReplacedObjectIsRefused`, `TestR_HF_034_ABastionSynthesizesAXorbFromTheFileItKeeps`, `TestR_BAS_021_AXorbIsKeptAsTheFileWhateverNamesIt`, `TestR_HF_034_AFileAboveTheThresholdIsReadByXetThroughABastion` |
| A cached answer replays the core's representation headers, the content headers of R-ARCH-007 among them, and the headers its format declares; never a per-request header of the core, a cookie or a header of the interface, whatever a format declares | `keepHeader` | `TestR_BAS_053_TheEnginesHeaderListsAreTheCatalogs`, `TestR_BAS_022_AHitCarriesTheContentHeadersOfRARCH007`, `TestR_BAS_053_ContainerImagesFollowTheRouteKinds` |
| A caller of a running fill is served from its spool only after its own permission (a usable `full` answer, a check, or a conditional request answered `304`); the last 64 KiB of what it asked for wait for the commit, and a fill that fails cuts every follower | `followFill`, `streamFill` | `TestR_BAS_054_LargeArtifacts` |
| A repository disabled at the main installation: its `repository.disabled` is a `grants` entry, so every replica asks again within a feed poll and is refused; the check reads a disabled repository as `none` (404) for everyone and a virtual repository over a disabled member as not `full`, so no answer obtained after the disable lets a replica serve what it keeps of it, not while the main installation is unreachable either. Before, the check read past the switch and answered `full` | `authz.reachOf`, `membersFullOn` | `TestR_BAS_012_ADisabledRepositoryReachesNobody`, the subtest `repository disabled` of `TestR_BAS_015_R_BAS_026_RevocationByEveryFeedKind` (refused within 0.1 s on the stack) |
| The main installation unreachable: cached content for the answers the grace period allows, `503` for everything else, nothing after the grace period; a token past its expiry is refused throughout | `answers.State`, `unreachable` | `TestR_BAS_027_AnswersHeldServeCachedContentForThePeriodAndTheGraceThenNothing`, `TestR_BAS_020_ATokenIsRefusedFromItsExpiryOnAlsoWhileTheMainInstallationIsUnreachable` |
| Requests to the main installation are bounded: the budget per replica with a share for anonymous callers, held until the response body ends or is closed, the per-address miss limit, one fetch per key | `mainclient.SlotBudget`, `forward`, `miss`, every `resp.Body.Close` | `TestR_BAS_025_MissesNeverPutMoreThanTheBudgetOntoTheMainInstallation`, `TestR_BAS_025_EveryPathClosesTheResponseBodyAndSoReleasesItsSlot`, `TestR_BAS_035_AMissLimitedAddressKeepsGettingItsHits` |
| A `HEAD` makes the Bastion send a `GET` only after the main installation answered that `HEAD` `200` for this caller and marked it a document (`shared` or `private`) whose declared length is within the memory bound of its class; the `GET` carries the caller's own credential, so it reads nothing the `HEAD` did not, is kept by the same shared-or-private rule as the caller's own `GET`, and is charged as a forward (a miss of the address, an upstream request, a slot, the anonymous ceiling) after the `HEAD`'s slot is freed; it, and the conditional `GET` that revalidates a kept document for a `HEAD`, is admitted by the caller's uncached bytes of the hour and its body charged to them (a revalidation past the figure is a conditional `HEAD`), so a caller pays what it makes the Bastion read whether it receives it or not ([Q-BAS-549](../spec/bastion.md#q-bas-549--the-get-of-a-head-is-paid-from-the-callers-uncached-bytes)); a `HEAD` of an artifact is never sent as a `GET` (Q-BAS-475 to Q-BAS-478); since interface version 9 the `GET` says that it answers a `HEAD` (`Quader-Bastion-For-Head`), and the main installation records no download for it on a document's route ([Q-BAS-479](../spec/bastion.md#q-bas-479--a-get-a-bastion-sends-for-a-head-says-so-in-a-header-of-the-request)) | `fillForHead`, `admitFill`, `headAsGet`, `rq.asGet` | `TestR_BAS_059_OnlyTheGetOfAHeadSaysItIsForAHead`, `TestR_BAS_021_AHeadMissOfADocumentIsFilledAsAGetAndAnsweredFromIt`, `TestR_BAS_023_AHeadOfADocumentKeepsTheCopyOfACallerWithoutFull`, `TestR_BAS_021_AHeadOfADocumentAboveTheMemoryBoundStaysAHead`, `TestR_BAS_021_AHeadMissOfAnArtifactIsForwardedAsHeadAndKeepsAnswersOnly`, `TestR_BAS_035_TheGetOfAHeadIsAMissAndARefusedOnePassesTheHeadOn`, `TestR_BAS_096_TheGetOfAColdHeadIsPaidFromTheCallersUncachedBytes`, `TestR_BAS_096_TheConditionalGetOfAHeadIsPaidFromTheCallersUncachedBytes` |
| Before the first handshake the replica does not know whether anonymous requests are admitted, and answers them `503` rather than admit them or call the access off (Q-BAS-99) | `stepCredentials` | `TestR_BAS_019_AnAnonymousRequestBeforeTheFirstHandshakeIs503` |
| A request from a blocked address is counted and refused, and kept out of the request log, so a flood does not fill the log; the guard logs one line per block | `Verdict.Quiet`, `engine.WithQuietSlot`, `server.requestLog` | `TestR_BAS_037_ARequestFromABlockedAddressIsCountedButNotLoggedOneByOne` |

## Integrity of what it serves

Artifacts are stored under their SHA-256, verified when they are filled (the withheld tail of R-REPO-041) and again while they are
served (R-STOR-013's verifying reader): a replaced object aborts the transfer and is removed (R-BAS-032). Entries, negative entries
and answers in the bucket and in Valkey are signed with HMAC-SHA-256; write access to either without the key deletes, or puts back a
record signed earlier (the stored configuration: [H-2479](#h-2479--a-writer-of-the-cache-store-can-put-back-an-older-stored-configuration)),
and forges nothing. With the key, it forges (H-387).

What each layer of the cache holds, and what protects it, without a cache key (the default; with one, [below](#with-a-cache-key)):

| Held | Where | Protected by | What write access without the key does |
|---|---|---|---|
| Entries (content address, size, headers, repository, `validatedAt`) | `entries/` | HMAC-SHA-256 over every field and the cache key (`cache.Signer`); a record that fails, or carries no signature, is ignored, deleted and counted as `stale`. The key is required to serve with every backend ([Q-BAS-98](../spec/bastion.md#q-bas-98--every-cache-is-opened-with-a-signer-and-the-signing-key-is-required-for-every-backend)) | Deletes; cannot point an entry at other bytes, move it to another key, or extend its validity |
| Artifact and document bytes | `sha256/`, `documents/` | the content address, checked while served by a verifying reader that withholds the last 64 KiB until the SHA-256 and the length match | Replaces: the next whole read aborts, deletes the object and the entry, and counts `quader_bastion_cache_corrupt_total`; the next request refetches. A range is answered through the verifying read of the whole object (Q-BAS-82, H-449), so it is verified too; the replacement stays until read (H-453) |
| Access markers, modification times | `access/` | nothing | Steers the order of eviction (H-453) |
| Markers of the running replicas | `running/` | nothing; empty | Adds one: the Bastion reports a loss, and "not downloaded for N days" judges nothing in its repositories for the rule's days. Removes one: the end of that replica without a drain goes unseen (R-BAS-140) |
| The audit spool | `audit-spool/` | nothing; the files are events the main installation receives as reports of the Bastion's own token | Deletes events or adds events marked with the Bastion's registration (H-386's capability, from the bucket) |

A fill is spooled to a temporary directory of the volume or the pod's `tmp` and committed under its address only after its digest
was checked (`cache.Fill.Commit`), and the engine releases the last 64 KiB of the transfer to the caller only after that, so a reader never sees a partial
object and a caller never receives a complete corrupt one; a storage that refuses a write during the transfer cuts it, so bytes are never passed on unverified (Q-BAS-123); the backend checks the digest and size of every `PutObject` once more. Every
name that becomes a path or a key (content address, key hash, replica, spool file) is validated as hex or a fixed form before use.
The bucket is reached over `https` with the trust bundle of the chart, and its credential is a file the replica re-reads.
An answer record that Valkey returns is verified by the store (not by the engine) against its kind and key before anything else sees it: a record that is altered,
unsigned, signed with another key or moved to another key is not returned, is deleted and is counted as `bad_signature` (Q-BAS-93). The
engine still judges the content with the validity rules of R-BAS-020, so a valid old record cannot outlive the revocations received after it.

### With a cache key

Built ([R-BAS-061](../spec/bastion.md#r-bas-061--the-cache-encrypted-in-the-stored-format), decisions Q-BAS-212 to Q-BAS-215; code
[crypt.go](../../internal/bastion/cache/crypt.go), [sealed.go](../../internal/bastion/cache/sealed.go),
[foreign.go](../../internal/bastion/cache/foreign.go)). With `secrets.cacheKey` the replica reads the key file at start, derives a storage key,
an identifier `bc-<16 hex>` and a name key from it, and keeps every object below `<prefix>/bc-<id>/`. Every object but the empty access
markers is an object of the stored format of [stored-content-format.md](stored-content-format.md) with a data key of its own, sealed and read
by `internal/blob/blobcrypt` alone; its record lies in front of the body, because neither backend keeps object metadata (Q-BAS-212). The
layout family by family is on the [developer page](../developer/bastion.md#the-cache-backends-package-5).

| Held | With a cache key it is | What write access to the store without the cache key does |
|---|---|---|
| Artifact and document bytes | encrypted, named by an HMAC of their digest under the name key; read as the copy of their content address, so the record must bind that digest before a byte leaves; then the verifying reader as without a key | Replaces or moves: refused at the record or at the first changed segment, before a byte of it leaves; the object and its entry are deleted and counted in `quader_bastion_cache_corrupt_total`. A range authenticates the segments of its window |
| Entries | encrypted, their plaintext the object's name and the signed entry, named by an HMAC of the cache key's hash | Moves or rewrites: refused, deleted, counted as `stale`. The entry is bound to its name besides its signature, so pointing one at other bytes needs the cache key besides the signing key ([H-387](../spec/bastion.md#h-387--the-signing-key-and-write-access-to-the-bastions-valkey-or-bucket-together-forge-answers-and-entries)) |
| Access markers | empty objects named by their object's keyed name | Steers the order of eviction as without a key ([H-453](../spec/bastion.md#h-453--objects-and-markers-are-not-signed-a-replaced-object-is-found-only-when-it-is-read-and-markers-steer-eviction)) |
| Markers of the running replicas | empty objects under `r/<replica>/<UUID of the start>` | As without a key |
| The audit spool | encrypted and bound to its name `s/<replica>/<unix ms>` | Deletes events; a forged or moved file is refused, deleted and counted corrupt, so events can no longer be made up through the store (H-386's capability through the bucket); a copy of a genuine file put back is delivered again and records nothing, since the main installation holds its events' IDs until they expire ([Q-BAS-546](../spec/bastion.md#q-bas-546--a-spooled-download-event-carries-an-id-and-the-main-installation-records-each-id-once)) |
| An object of another key or another tree put into the tree | refused for its key identifier (`unknown_key` counts as a refusal here: the tree holds only what its key wrote) | Deleted when read |

A holder of the store learns sizes, counts, times, the key's identifier and the replica names of the spool's files and the markers
([H-1318](stored-content-visibility.md#h-1318--the-bastions-cache-shows-sizes-counts-and-times-and-stays-plain-without-a-key)). The key file is
read once; no error, log line or metric names a byte of it, and a `sealer` renders its identifier only. With the volume backend the fills in
progress are spooled on the pod's temporary volume, so the cache volume holds ciphertext only (Q-BAS-214). A new key is a new tree: the old
one is a miss, and the sweeps of the new replicas' first hour delete it and the plain layout, and a cache without a key deletes every tree
(Q-BAS-215). What the key does not protect: a taken-over Bastion pod, which holds the key
([H-1327](../spec/bastion.md#h-1327--a-taken-over-bastion-pod-holds-the-cache-key)); the old tree after a key change until it is swept
([H-1326](../spec/bastion.md#h-1326--after-a-key-change-the-old-tree-stays-readable-to-a-holder-of-the-old-key-until-the-sweep-has-deleted-it));
the answers in Valkey, which stay signed only; and the download events a draining replica spooled under the old layout, which a key change
during an outage of the main installation loses ([R-BAS-061](../spec/bastion.md#r-bas-061--the-cache-encrypted-in-the-stored-format)).

## The link to the main installation

The client of the main installation, the standing link and the download buffer are built ([developer/bastion.md](../developer/bastion.md#the-link-to-the-main-installation-package-4a));
this is what they do about the security of the connection and of what flows over it.

| Concern | Mechanism | Code |
|---|---|---|
| Where the token and the callers' credentials go | `https` only; the trust is the system roots plus `bastion.main.ca_file`, read again without a restart; a redirect is returned, never followed, because the Bastion token travels in a header that no redirect policy strips; the address policy of upstream clients is not applied to the main installation (H-446) | [client.go](../../internal/bastion/mainclient/client.go) |
| What a forward sends | the caller's `Authorization` as it came; the Bastion token in `Quader-Bastion-Authorization`; of the caller's other headers the list of [R-BAS-021](../spec/bastion.md#r-bas-021--fetching-on-a-miss-with-the-callers-credential) and nothing else; exactly one client address in both families, replacing the caller's; a write probe carries no credential of the caller and no body | [client.go](../../internal/bastion/mainclient/client.go) |
| What is logged | no header is logged; errors of the client name no URL query and no header; the token file's content is in no error; a token appears as its ID (`token_id`) and as a hint that the log scrubber already reduces to `qdr_bst_[REDACTED]` (R-OPS-013) | [reload.go](../../internal/bastion/mainclient/reload.go), [link.go](../../internal/bastion/link/link.go) |
| Rotation of the Bastion token | the file is re-read every `token_reload_interval` and when its identity changes; a malformed or vanished file keeps the token in use, is logged as an error and counted as refused; a revoked token in use makes the replica unreachable and sets `quader_bastion_main_token_refused`, when the answer to a call of the interface's own says so; the same answer to a forward moves nothing (Q-BAS-121) | [reload.go](../../internal/bastion/mainclient/reload.go) |
| Revocations | every replica polls the feed and records each entry with its receipt time; an answer is refused if a matching entry was received after it was asked for, whatever the order in which the answer and the entry reached the replica (R-BAS-020 rule 3); a reset or a start without history refuses every older answer | [link.go](../../internal/bastion/link/link.go), [answers](../../internal/bastion/answers/answers.go) |
| The main installation cannot be reached | the replica is unreachable at once after a refused token, a version mismatch, a base URL the main installation does not honour or an answer it cannot use, and after `unreachable_after` without an answered handshake or without a successful poll. Only then do held answers live on for the grace period (H-383), so the state that extends answers never begins early. An answer ends `period + grace_period` after it was obtained, whenever the state began. While unreachable, a token the replica has not seen gets a `503`. | [link.go](../../internal/bastion/link/link.go) |
| A main installation that does not know the Bastion's host | the handshake's response base URL must equal `server.base_url`, so no client receives a document with the main installation's URLs | [link.go](../../internal/bastion/link/link.go) |
| The concurrency budget | `ceil(max_concurrent / replicas)` slots per replica, anonymous callers at most their share; a slot is held until the response body ends, and no client's speed decides when that is: a fill reads at the main installation's speed, a pass-through is cut below 64 KiB per second after 30 s or when a chunk takes 10 s (Q-BAS-123, H-471) | [budget.go](../../internal/bastion/mainclient/budget.go), [fill.go](../../internal/bastion/engine/fill.go) |
| Download events | a bounded memory buffer; the excess is counted and reported in the audit; at a drain the buffer is sent or written to the cache backend's audit spool, which any replica delivers; each spooled event carries an ID the main installation records once ([Q-BAS-546](../spec/bastion.md#q-bas-546--a-spooled-download-event-carries-an-id-and-the-main-installation-records-each-id-once)) | [reporter.go](../../internal/bastion/downloads/reporter.go) |

## Findings of the review of the engine, the client and the link

A security review with proofs of concept found the defects below on the Bastion's own side; each is closed by a decision of the spec page and a test that goes through the code path of the proof. The
gaps that remain are the H-items in [What this does not cover](#what-this-does-not-cover).

| Finding | What it allowed | Closed by | Test |
|---|---|---|---|
| P1: an encoded `v1` in the path | `GET /api/%761/users` reached the management API through the Bastion; `GET /api/%761/bastion/handshake` made the main installation answer `401 bastion_token_invalid`, which the Bastion read as a refusal of its own token: one request from anyone made the replica unreachable | the path is classified by what the main installation's router will read, an encoded family, format or key segment and a dot segment are refused ([Q-BAS-121](../spec/bastion.md#q-bas-121--a-path-is-classified-as-the-main-installations-router-will-read-it-and-a-token-refusal-on-a-forward-is-no-statement-about-the-bastions-token)); a token refusal counts only on a call of the interface's own | `TestR_BAS_003_R_BAS_018_APathIsClassifiedAsTheMainInstallationsRouterWillRouteIt`, `TestR_BAS_003_R_BAS_006_AnEncodedSpellingOfTheInterfaceRoutesCannotTurnTheReplicaUnreachable` |
| P2: a withdrawal while unreachable | an artifact withdrawn through the feed was served on while the replica was unreachable and its link still read the feed | a `content` entry ends the service of an entry also then ([Q-BAS-122](../spec/bastion.md#q-bas-122--a-content-entry-ends-the-service-of-a-cached-entry-also-while-the-main-installation-is-unreachable)) | `TestR_BAS_022_R_BAS_027_AWithdrawnArtifactIsNotServedWhileTheMainInstallationIsUnreachable` |
| P3, B4: slots and waiters held by slow clients | seventeen connections that took their tarball one buffer at a time held every anonymous slot; a second caller of the key waited without bound | the fill does not wait for the client, the flight ends at the commit or before a pass-through streams, a waiter is bounded, a pass-through has a floor ([Q-BAS-123](../spec/bastion.md#q-bas-123--the-fill-reads-the-main-installation-at-its-own-speed-and-no-client-holds-a-slot-or-a-waiter)) | `TestR_BAS_025_ClientsThatReadSlowlyDoNotHoldTheBudgetSlots`, `TestR_BAS_025_AWaiterOfACollapsedFetchIsNotHeldByTheLeadersClient`, `TestR_BAS_025_APassThroughHoldsNoOtherCallerOfItsKey` |
| P4: the `404` oracle | a narrowed reader's second request for a name was answered from memory when the name is cached and hidden, and from the main installation when it does not exist | a `404` that is not `absent` is never kept ([Q-BAS-124](../spec/bastion.md#q-bas-124--a-404-that-is-not-marked-absent-is-never-kept-as-a-url-answer)) | `TestR_BAS_024_ANarrowedReaderCannotTellACachedHiddenNameFromAMissingOne` |
| B2: the probe's slot | with `anonymous_share: 0` every write refusal answered `503` | the probe is gone: the Bastion refuses a write itself and takes no slot for it (R-BAS-095) | `TestR_BAS_095_AWriteIsRefusedAtTheBastionInTheFormatsShape` |
| B10: a mark of one caller | a caller without rights could keep collapsing off for a popular key | a mark that depends on the caller's rights is the caller's ([Q-BAS-125](../spec/bastion.md#q-bas-125--a-result-that-depends-on-the-callers-rights-switches-collapsing-off-for-that-caller-only)) | `TestR_BAS_025_ARefusalOfOneCallerDoesNotSwitchCollapsingOffForOthers` |
| B3, B7, B8, B11: the link | a half-read start counted as the start of the history; a burst page of 1,000 entries cost 1,000 passes over the answers; a black-holed call held the tick for `response_header_timeout`; IDs forgotten before the feed stopped re-sending ([Q-BAS-126](../spec/bastion.md#q-bas-126--the-link-applies-a-page-as-a-unit-ends-the-start-read-at-the-end-of-the-feed-and-bounds-each-call), [Q-BAS-152](../spec/bastion.md#q-bas-152--the-id-of-an-applied-entry-is-kept-until-a-read-behind-which-it-lies-no-longer-returns-it)) | see the decision | `TestR_BAS_026_TheHistoryStartsOnlyWhenTheStartReadReachedItsEnd`, `TestR_BAS_026_AFeedPageOfAThousandEntriesIsAppliedAgainstTwoHundredThousandAnswersWithinTheBound`, `TestR_BAS_027_ACallThatTheMainInstallationNeverAnswersIsCutAtUnreachableAfter`, `TestR_BAS_026_AnAppliedIDIsKeptWhileTheFeedSendsItsEntry`, `TestR_BAS_026_AQuietFeedThatReSendsAnEntryPastItsLookbackDoesNotApplyItAgain` |
| B1 (mirror): a `304` marked `shared` against the caller's private copy | the caller, who sent no condition, received an empty `304` | the copy's bytes answer as a `200` | `TestR_BAS_023_A304SharedAgainstThePrivateCopyAnswersTheCallerWithTheCopysBytes` |

## Every format, the registry root and large content

The owner's decision of 2026-11-22 that a Bastion serves every format as the main installation does
([spec/bastion.md](../spec/bastion.md#every-format), R-BAS-050 to R-BAS-060). Both sides are built. The main installation's side: its
backstop admits `/v2/`, a registry token's shape is capped at `partial` at the marking and the check, and the marking tells a Bastion when
a download was counted. The Bastion's side: the rows held by the engine name their tests in the table above, and the Bastion caps a
registry token's shape itself as well (Q-BAS-198). The cap stays on the repository when the read shapes per package let a registry token be
`full` on the images of its grant ([below](#read-shapes-per-package), built). What it changes in the trust boundary:

| Change | What it means for trust | Held by |
|---|---|---|
| `/v2/…` is served at the Bastion's host root | One more path family reaches the read flow. It is classified as the main installation's router reads it (an encoded or dot segment of the family, the project or the key is refused), and the main installation's backstop admits it as a forwarded family; nothing else below the host root is served | R-BAS-051, Q-BAS-121, Q-BAS-165 |
| The registry's token flow passes through the Bastion | A client's Quader token reaches the Bastion in the Basic header or the form of a token request, and the registry token the main installation issues passes back through it. That is the trust the Bastion already holds for every caller's credential in transit; the token's answer is never kept, collapsed or logged, and the Bastion holds no key to issue or verify a registry token. An anonymous token request does not pass: the Bastion answers it with a token of its own that no key signs and every Bastion drops (R-BAS-094, [H-2350](#h-2350--anyone-can-mint-an-anonymous-registry-token-of-a-bastion)) | R-BAS-051, Q-BAS-166, Q-BAS-435 |
| A registry token is a credential the Bastion cannot verify | Its form is checked and every decision about it is the main installation's (a forward, the check presented below `/v2/`). Its read shape is capped at `partial`: the decision point does not see the grant (`authz.Subject` has no member for it, verified by `TestR_BAS_080_TheDecisionPointDoesNotSeeTheGrant`), so an uncapped `full` would let a token granted one image read every cached image of its repository from the Bastion. The cap is built at the marking and at the check, an anonymous registry token's included (`bastionmain.CapRegistryShape`) | R-BAS-052, Q-BAS-167 |
| A token answer's marking names the token service's caller | The marking states the Quader token the token service accepted, not the anonymous caller the chain saw on `/v2/_token`, so a Bastion never takes a narrowed token for the anonymous caller from a token answer | R-BAS-051, Q-BAS-187 |
| The check verifies a registry token on every replica | The check's stage counts its paths as served, so the answer for a registry token does not depend on the families the replica that answers the interface serves | R-BAS-052, Q-BAS-190 |
| The Bastion reads an anonymous registry token's payload without verifying it | The one bit it uses, "anonymous", can only lower what is read: the request is forwarded without a credential, which any client may send | R-BAS-052, Q-BAS-168 |
| `401 insufficient_scope` is no longer `invalid` | A client that reuses a token for another image is not counted toward the failed-authentication timeout of its address; since 2026-12-24 neither is any other `401` to an accepted token (Q-BAS-604) | R-BAS-052 |
| Signed Debian indexes pass through | The Bastion cannot forge an `InRelease`; clients verify it with the key of their source line. It can serve an older genuine one ([H-1246](../spec/bastion.md#h-1246--a-compromised-bastion-can-serve-an-older-genuine-document-of-a-repository)) | R-BAS-055 |
| Signed RPM metadata pass through | The Bastion cannot forge a `repomd.xml.asc`; clients verify it with the repository's key from `signing-key.asc` or `repomd.xml.key`. It keeps the two as one pair, so an index is served with its own signature ([Q-BAS-45060](../spec/bastion.md#q-bas-45060--a-bastion-keeps-a-document-and-its-signature-as-one-pair)), but not across replicas that share no cache ([H-5176](../spec/bastion.md#h-5176--two-replicas-with-a-cache-of-their-own-can-serve-the-halves-of-a-pair-from-two-generations)) | R-BAS-023, R-BAS-141, R-RPM-031 |
| The ClamAV definitions without certificates | No certificate is verified at a Bastion and none is vouched for to the main installation; the certificate subject stays where TLS ends at Quader | R-BAS-056, Q-BAS-176 |
| Larger content | Gigabyte layers make the existing bounds matter more: a fill holds a budget slot and spool for its transfer, a caller of a running fill follows the spool after its own permission check, never on another's | R-BAS-054, Q-BAS-172 |
| A format's facts and a bound host come from the handshake | What headers are replayed, which status a refusal takes and which repository a bound host names are the main installation's statements over the Bastion token's channel, not the Bastion's configuration | R-BAS-057, Q-BAS-170, Q-BAS-178 |

## The handover per blob

The owner's decision 12 (b) of 2026-11-22 ([spec/bastion.md](../spec/bastion.md#the-handover-per-blob), R-BAS-070 to R-BAS-079), built:
with the handover switched on for its registration, a Bastion that misses a large file may be answered with a link of the main
installation's object store and, for a copy on an encrypted connection, that copy's data key, and reads the file from the store itself. It
lifts Q-BAS-10 for that and for nothing else. Its perspective, its boundary and its gaps (H-1340, H-1342, H-1343, H-1345) are on
[bastion-handover.md](bastion-handover.md).

## Read shapes per package

The development agent's decision of 2026-11-22 on Q-BAS-167, option (b) ([spec/bastion.md](../spec/bastion.md#read-shapes-per-package),
R-BAS-080 to R-BAS-088), built on 2026-11-22 (the main installation's side) and 2026-11-23 (the Bastion's side): a registry token, and every
reader narrowed by package, can be `full` on one package of a repository, and the Bastion serves that package's cached entries to it without
asking the main installation. What it changes in the trust boundary:

| Change | What it means for trust | Held by |
|---|---|---|
| A fourth kind of answer, the caller's shape on one package | A package answer is the main installation's statement about the caller, computed by the decision point on the same index as every other (`PackageReachOn`) and dropped by the same feed entries (`token`, `principal`, `grants`; a `content` entry makes the entry stale instead); no copy of a grant or a policy reaches the Bastion (Q-BAS-1 holds). It obeys the four validity rules of a `full` answer on the repository and is renewed only by use, by a request of its holder: the conditional request, or the check when its shape answer ended with it (Q-BAS-270), so its holder is served no longer than a full reader is | R-BAS-080, R-BAS-084, Q-BAS-240, Q-BAS-248, Q-BAS-270 |
| A registry token can be `full` on the images of its grant | The main installation limits the package shape to the grant, and the Bastion records `full` only where the token's grant, read without verifying it, names the repository and the image with pull (`capPackage`); a defect on either side alone cannot open another image, and trusting the unverified grant can only lower what is read. The cap on the repository stays (Q-BAS-198). The answer ends at the earlier of the expiry the main installation reported and the `exp` of the token's claims, so a report that names a later expiry cannot extend it, also in the grace period | R-BAS-052, R-BAS-084, Q-BAS-246, Q-BAS-252 |
| Blobs shared between images | Entries stay per cache key and carry the package of the marking that validated them (`cache.Entry.Package`, signed with the entry, replaced at every renewal and cleared by a marking without one); a package answer serves only the entries of its own package; a blob is reached only through a path that names an image, and a token's answer for any other image is `partial`, so it meets the main installation's `401 insufficient_scope`; no path serves bytes by digest alone | R-BAS-084, R-BAS-085, R-OCI-010 |
| A document is shared with a reader of its package | The main installation marks it `shared` for a reader `full` on its package; kit check 21 holds that such a reader receives what a reader of the whole repository receives. The rule rests on the core's notes of the host's decisions ([H-1383](../spec/bastion.md#h-1383--per-package-sharing-rests-on-the-cores-notes-and-kit-check-21)) | R-BAS-081, R-BAS-082, R-BAS-086, Q-BAS-244 |
| No timing signal | A caller without a package answer for an entry gets a conditional request, not a check, whether its shape on the repository is known and `partial` or not known at all, so a cached and an uncached path cost one request each (`TestR_BAS_085_NoRoundTripTellsACachedPackageFromAnUncachedOne`, `TestR_BAS_022_AFirstReadCostsOneRequestWhetherThePathIsCachedOrNot`). A refusal's shape is learned by one check in the background after either; the first read's signal of a new credential is gone since 2026-12-03 ([Q-BAS-544](../spec/bastion.md#q-bas-544--a-caller-without-a-shape-answer-gets-the-conditional-request-at-once-and-its-shape-is-learned-in-the-background)). A path with a negative entry costs such a caller the forward, as an unknown path does, so no request waits for a check ([Q-BAS-545](../spec/bastion.md#q-bas-545--a-negative-entry-costs-a-caller-without-a-shape-answer-the-forward-and-the-check-asks-no-package), the negative-entry case of the same test) | R-BAS-022, R-BAS-024, R-BAS-085, Q-BAS-245, Q-BAS-544, Q-BAS-545 |
| The gates of the main installation see fewer pulls | A reader `full` on a package meets the gates at the fills and revalidations of the entries, not at every pull; what the feed does not carry reaches it within the revalidation periods ([H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)), and the limits and blocks reach it when its answers end: neither the check nor the conditional request renews them for a blocked or limited subject ([Q-BAS-554](../spec/bastion.md#q-bas-554--the-check-renews-nothing-for-a-blocked-or-limited-subject)) | R-BAS-085 |
| The check answers no package | Since interface version 17 the check has no member `packages`; a package answer comes only from the marking of content the credential receives, so the holder of the Bastion token learns no more per package than the held credential's own request tells ([Q-BAS-545](../spec/bastion.md#q-bas-545--a-negative-entry-costs-a-caller-without-a-shape-answer-the-forward-and-the-check-asks-no-package)) | R-BAS-083, Q-BAS-545 |

An attacker with a token for one image gains reads of that image's cached entries without the main installation seeing each read, for at
most the token's life; its downloads are still reported. It gains no read of another image's entries, no read by digest, no hidden name
(package answers come from grants, never from existence, and there is no `none` per package) and no new timing signal. Every pull costs the
main installation its token request and one request for the new token (the conditional request or the forward whose marking gives the answer) instead of a
request per manifest and blob; measured on 2026-11-23, a warm pull of ten layers fell from 13 to 19 requests to 2 to 6 by client.

## Limits, configuration and throughput from the main installation

The owner's decisions of 2026-11-26 (W-34; [spec/bastion.md](../spec/bastion.md#limits-configuration-and-throughput-from-the-main-installation)
R-BAS-093 to R-BAS-099, [ADR-300](../decisions.md#adr-300--a-bastion-is-a-place-of-the-download-limits-configured-from-the-main-installation-and-names-nothing-of-it)),
built by the packages each row names (the spec's R-BAS-093 to R-BAS-099 say what of each is built; the build plan is
[developer/bastion-limits.md](../developer/bastion-limits.md)). What they change in the trust boundary:

| Change | What it means for trust | Held by |
|---|---|---|
| The configuration comes from the main installation | The Bastion applies what its link delivers: its figures, its switches and its place's rules are the main installation's word, as every answer already is. Whoever can answer as the main installation sets them ([H-2280](#h-2280--whoever-answers-as-the-main-installation-sets-a-bastions-limits-and-switches)); a replica that cannot reach it keeps its last configuration, stored and signed in its cache backend, or fails closed ([H-2285](#h-2285--a-replica-restarted-during-an-outage-without-its-stored-configuration-applies-the-built-in-one)) | R-BAS-093, Q-BAS-327 |
| Less of the internet reaches the main installation | Writes are refused at the Bastion, anonymous token requests and the anonymous catalog are answered there (the catalog from the public catalogue, which lists only what the registration already shows anonymous callers, Q-BAS-565), anonymous documents are kept for the metadata period, and a ceiling bounds what all anonymous callers of a Bastion cause together; a write never reaches the main installation's routing, so Q-BAS-118's admission of probes goes. *Built by E14a:* the anonymous token and the anonymous documents. *Built by E15:* the refusal of writes at the Bastion and the end of the
probes' admission; a write costs the Bastion its request limit and nothing of the main installation. The Bastion issues a token without a key: it is worth a request without a credential, anyone can mint one, and the main installation refuses it ([H-2350](#h-2350--anyone-can-mint-an-anonymous-registry-token-of-a-bastion)); a withdrawal reaches a kept anonymous document through the feed ([H-2351](#h-2351--a-withdrawal-reaches-an-anonymous-callers-kept-document-within-the-feeds-bound-no-longer-at-its-next-read)) | R-BAS-094, R-BAS-095, Q-BAS-435 |
| Budgets per subject at the Bastion | A hit is counted against the caller's budget at the Bastion's place; the subject key and the applying rule come from the main installation, which names more of each caller to the Bastion than the marking did ([H-2281](#h-2281--the-check-answer-names-each-callers-subject-key-and-rule-to-the-bastion)) | R-BAS-096, Q-BAS-328 |
| A cap on the bytes between the two (built, E10) | The Bastion paces every body it reads, from the main installation and from the object store, to its registration's throughput, 200 MB/s by default with a quarter for anonymous callers, so a flood of distinct artifacts fills neither the transfer network nor the store's egress beyond it; a Bastion that was taken over ignores its own cap ([H-2289](#h-2289--a-bastion-that-was-taken-over-ignores-its-throughput-cap)); without Valkey each replica holds its share ([H-2360](#h-2360--without-valkey-the-throughputs-replicas-hold-their-shares-as-bastionreplicas-says)); the hourly volume refuses the next miss, not a running transfer ([H-2361](#h-2361--the-throughputs-hourly-volume-is-checked-when-a-miss-is-admitted-not-while-it-reads)) | R-BAS-097, Q-BAS-455 |
| The Bastion reports usage and state | The main installation stores what a Bastion says it served; it is the Bastion's word ([H-2282](#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word)). A batch carries at most 10,000 usage rows and its body at most about 20 MiB with the defaults (Q-BAS-555), refused `413` beyond before it is decoded; a replica sends a larger report in several batches ([Q-BAS-552](../spec/bastion.md#q-bas-552--a-bastion-sends-its-usage-in-batches-of-at-most-10000-rows)). A block's reason is one of three words, so no free text of it reaches a screen (Q-BAS-851); U+0000 in any text refuses the batch for good (`400`, R-API-003) | R-BAS-016, R-LIM-045, Q-BAS-552, Q-BAS-555, Q-BAS-851 |
| Egress addresses per registration (built, E13) | A Bastion token makes its forwarded client address count only from its own registration's addresses, no longer from any address of one list for all registrations ([who may speak as a Bastion](#who-may-speak-as-a-bastion)) | R-BAS-017, Q-BAS-334 |
| A pair of deployments under one registration (W-41's E, Bastion Valkey P5 and P6) | The deployments that connect with the same token divide the anonymous ceiling, the slots and the throughput equally among those the main installation heard within 3 minutes from the networks the registration lists, so the main installation sees each figure once ([Q-BAS-15531](../spec/bastion.md#q-bas-15531--a-contact-counts-as-a-deployment-only-from-the-networks-its-registration-lists); with no network listed every address counts, [H-2480](#h-2480--a-stolen-bastion-token-counts-as-one-more-deployment-through-another-base-url-of-the-main-installation)); an idle deployment's share stays unused ([H-2454](#h-2454--a-registrations-figures-are-divided-equally-whatever-each-deployments-demand)), a join may pass a figure by one share for about a feed poll ([H-2455](#h-2455--for-about-one-feed-poll-after-a-deployment-joins-the-registrations-figures-may-be-passed-by-its-share)), and each deployment keeps its own flood figures, budgets and blocks ([H-2456](#h-2456--a-caller-that-uses-two-deployments-gets-each-ones-flood-figures-and-budgets-and-a-block-holds-where-it-was-set)) | R-BAS-135, R-BAS-138, Q-BAS-540, Q-BAS-541 |
| Nothing names the main installation | No host, base URL, request ID, rule, place, internal repository name or version in a Bastion's answers; what remains tells that an installation stands behind it, not which ([H-2294](#h-2294--a-bastions-answers-still-tell-that-an-installation-stands-behind-it)). *Since W-35's P8 with E17:* the problems the main installation renders for a forward carry their forward texts, every 5xx of a forward the neutral text of its status, and a registry token names only its anonymity, expiry and grant ([H-2297](#h-2297--a-registry-tokens-readable-grant-tells-its-holder-which-of-the-names-it-asked-for-it-may-pull), [H-2323](#h-2323--a-4xx-text-written-later-reaches-a-forward-as-written-until-it-is-given-its-forward-text)) | R-BAS-099, R-BAS-114, R-BAS-115 |

## Disabling a Bastion

Built on the main installation's side ([R-BAS-133](../spec/bastion.md#r-bas-133--disabling-a-bastion-soft-or-hard-told-over-its-connection),
W-41's A1) and on the Bastion's (its `503`, the pause of its sync and the cut of what it runs, W-41's A2).
The owner's words of 2026-11-27: the Bastion is told at once to stop work, soft (what started finishes) or hard (what runs is cut), not by
a refused token and a grace period.

- **The disable is a member of the configuration**, signed and stored with it at the Bastion, so a replica restarted during an outage keeps
  it ([H-2442](#h-2442--a-replica-restarted-during-an-outage-without-its-stored-configuration-does-not-know-it-was-disabled) for one that
  lost its stored configuration). Every replica learns it within one poll of the feed (about 3 s) and confirms it with its status; the
  registration's state says whether it did.
- **The main installation refuses the disabled Bastion's work.** From every main replica's snapshot (2 s): a forward, the check and the
  catalogue answer `503 bastion_disabled`, a problem the Bastion never passes on; a hard disable cancels the Bastion's forwards in flight on
  every main replica. A Bastion that ignores its disable gets nothing new, but keeps what it holds
  ([H-2440](#h-2440--a-disabled-bastion-that-ignores-the-disable-serves-what-it-holds)).
- **What an outsider sees**: a temporary outage, `503` with `Retry-After`, in the format's shape and the Bastion's page, naming no
  administrator's act (R-BAS-099).
- **The line stays open.** The handshake, the feed and the download intake answer while disabled, so the Bastion confirms and learns the
  enable, and a soft disable's last downloads are reported. That is also what a leaked token of a disabled registration can still do
  ([H-2443](#h-2443--a-disabled-bastions-token-still-answers-the-handshake-the-feed-and-the-download-intake)); revoking the token ends it.
- **Restore.** `bastion.disabled` is journaled with its way and replayed never more lightly; a deletion is replayed as a hard disable, its
  tokens by their own entries. A restore never hands a Bastion back work an administrator stopped.
- **Upgrade.** A registration disabled before by its principal's status became disabled hard with migration 00158, so an upgrade restarted
  no Bastion an administrator had stopped.
- **Without a connection** nothing reaches the Bastion: it serves its cache for its grace period as an unreachable Bastion does, and applies
  the disable at its first handshake ([H-2441](#h-2441--a-disable-reaches-a-bastion-only-over-its-connection)). A soft disable has no
  time bound ([H-2444](#h-2444--a-soft-disable-has-no-time-bound)).
## What a Bastion may distribute

The owner's words of 2026-11-27 ([spec/bastion.md](../spec/bastion.md#what-a-bastion-may-distribute) R-BAS-134, superseding Q-BAS-6):
`public` is the main installation's level, on its network; what leaves it through a Bastion is granted twice. Built: the lists and the
choices, who changes them, and what a restore keeps (W-41's B1); the ceiling that holds every request through a Bastion to them (W-41's
B2, [spec/authorization.md](../spec/authorization.md) R-AUTHZ-043). A Bastion serves nothing until an administrator allows a project and
its Owner chooses the repository.

| Who | Changes what | With |
|---|---|---|
| An administrator (`endpoints:write`) | the projects a Bastion allows; a new Bastion allows none; a session allows one after a recent sign-in (R-API-007) | `PUT`/`DELETE /api/v1/bastions/{name}/projects/{projectKey}` |
| The project's Owner, or `repositories:write-config` | the Bastions among those that allow the project that distribute a repository; never a Maintainer; a session adds one after a recent sign-in ([Q-AUTHZ-1300](../spec/authorization.md#q-authz-1300--a-repository-write-that-widens-asks-for-a-recent-sign-in-inside-the-write)) | the repository document's member `bastions` |
| Nobody around the API | a choice whose project the Bastion does not allow: the database refuses it (`AI011`), deletes the choices with a project taken off a list and with a repository's move | migration `00159` |

- **What narrows.** The decision point holds every subject that came through a Bastion to what it distributes: a forward, the check and
  the public catalogue's renderer carry the registration on the subject (`Subject.Bastion`), set by the one conversion from the
  recognition, never from request data. An administrator's token, `content:bypass` and a leaked internal or CI token read through a
  Bastion only the repositories distributed there; the leaked internal token of
  [H-1052](visibility.md#h-1052--a-technical-token-or-a-private-cis-token-reads-every-internal-repository-not-only-what-it-was-made-for) no longer reads every `internal` repository
  through it. A repository the Bastion does not distribute answers as one that does not exist (`404`, `401` without a credential), so the
  door tells nothing about it. A virtual repository serves through a Bastion only its members distributed there, so a member added later
  does not leak. A Bastion that distributes nothing public answers anonymous callers itself (its handshake's `anonymousReads` is false).
  A narrowing reaches every main replica within the authorization's epoch bound and every Bastion within the feed's (a `grants` entry
  drops its kept permission answers). So does a repository that joins the distribution or a virtual repository: a caller who does not read
  it no longer reads the virtual repositories above it in full (Q-BAS-69350).
- **What an administrator can no longer do by accident**: make a repository Public on the intranet and have it on the internet; allow a
  project and send every repository of it out (the Owner chooses per repository); add a member to a distributed virtual repository and
  send it out with it; allow a project again and bring back its old choices (the removal deleted them).
- **A restore never widens it.** Taking a project off a list and taking a Bastion off a repository are journaled, and the replay deletes
  the restored rows again (Q-BAS-521). An allow and a choice are not journaled: a restore to a point before them takes them back, which
  narrows.
- **Every reader learns it.** A repository's readers see the names of the Bastions that distribute it and their public base URLs
  ([H-2445](#h-2445--a-repositorys-readers-learn-the-names-and-addresses-of-the-bastions-that-distribute-it)).

## The public catalogue and the configuration on the wire

Interface version 8 (built on 2026-11-26 by E7 with W-35's P5; [spec/bastion.md](../spec/bastion.md#the-interface-version-8-the-shared-wire),
R-BAS-101 to R-BAS-103, [ADR-303](../decisions.md#adr-303--the-public-catalogue-travels-on-the-bastion-interface-as-compressed-documents-under-a-change-list)).
What it changes in the trust boundary:

| Change | What it means for trust | Held by |
|---|---|---|
| The Bastion token reads the public catalogue | The catalogue routes admit the Bastion token alone and take the registration from its recognition: a token reads its own registration's catalogue, nothing while the registration's `gui` is off (`404 not_found`), no documentation while `docs` is off. What it reads is what an anonymous visitor reads, stripped of internal identities (W-35's B.10), in bulk ([H-2305](#h-2305--the-bastion-token-reads-its-registrations-public-catalogue-in-bulk)) | R-BAS-101, R-BAS-102, Q-BAS-350 |
| A read of documents costs what it answers | The database hands over the compressed bytes of the documents an answer sends, at most 8 MiB or one document, whatever a batch names, and the replica charges each read to its memory guard before it reads. All reads of one registration hold at most a quarter of the replica's work memory, however slowly they are read: a flood with a stolen token waits and is refused with `503 server_busy`, and the other callers keep the rest ([H-4886](#h-4886--the-bastion-tokens-of-several-registrations-add-up-in-a-replicas-work-memory)) | R-BAS-101, Q-BAS-597, Q-BAS-37540 |
| A document's address is checked by the Bastion | A document's SHA-256 is of its raw bytes; a Bastion decompresses what it receives, at most to the size it was told, and verifies the SHA-256 before it keeps it. A path has one spelling, no dot segment and no encoded slash, so a path cannot name a file outside the catalogue's tree of the store (W-35's P7 keeps the documents by their address) | R-BAS-101, R-BAS-103, Q-BAS-346, Q-BAS-348 |
| The feed's catalogue entries and configuration changes name no registration | Every Bastion learns that some registration's catalogue or configuration changed, and when ([H-2306](#h-2306--every-bastion-learns-when-some-catalogue-or-some-configuration-changed)) | R-BAS-015, Q-BAS-349 |
| A configuration in the handshake | A Bastion learns the figures, the rule IDs, the address rules and the exempt networks of its place; whoever holds its token or takes over a pod learns them too ([H-2307](#h-2307--a-bastions-configuration-tells-its-holder-the-rules-and-networks-of-its-place)). Since E8 the main installation sends each registration's own configuration | R-BAS-093, Q-BAS-440 |
| No probe | Until E15 a probe was a forward of a writing method without a body and without a caller's credential, which the main installation admitted as the anonymous caller for routing only. E15 removed it: the main installation admits no forward for routing alone, a forwarded write is the authentication stage's and then the backstop's, and a read route with a body that a format does not declare is refused at the Bastion (H-2293) | R-BAS-095, Q-BAS-351 |

Interface version 9 (built on 2026-11-26 by W34-E19; [spec/bastion.md](../spec/bastion.md#the-interface-version-9-a-head-is-no-download-and-a-replica-says-whose-cache-it-reports)) adds two members:

| Change | What it means for trust | Held by |
|---|---|---|
| A forwarded `GET` may say that it answers a `HEAD` | `Quader-Bastion-For-Head: true` makes the main installation record no download for the answer and charge no download figure: no statistics, no activity, no `artifact.downloaded`, no cached bytes, admission or parallel lease. Only a recognized forward's statement counts (an ordinary request's header is removed and means nothing), and only on a metadata or computed route, the route of a document ([Q-BAS-482](../spec/bastion.md#q-bas-482--the-main-installation-honours-the-statement-of-a-head-on-a-documents-route-only)): on a download route, and wherever a stored file is served ([Q-BAS-96610](../spec/bastion.md#q-bas-96610--a-stored-file-is-the-download-it-is-whatever-a-bastion-states)), the `GET` counts as it always did, so whoever holds a Bastion token cannot take an artifact out of the count, the audit log's downloads or the caller's download figures. What a token holder can still do: fetch a counted document without a download for it ([H-2370](#h-2370--a-bastion-token-takes-a-counted-documents-download-out-of-the-count)) | R-BAS-021, R-BAS-059, Q-BAS-479, Q-BAS-481, Q-BAS-482 |
| The status says whether the cache is shared | `cache.shared` is the Bastion's word like every figure of its state ([H-2282](#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word)): a Bastion that lies about it makes the card add or not add its cache figures, nothing else | R-LIM-045, Q-BAS-480 |

Interface version 10 (built on 2026-11-27 by W35-P9e; [spec/bastion.md](../spec/bastion.md#r-bas-128--the-interface-version-10-a-packages-grade-per-version-the-projects-names-and-the-installations-form-of-a-time)) adds three members:

| Change | What it means for trust | Held by |
|---|---|---|
| A package's open findings per version are a document | The anonymous answer of the main installation, open findings only (no dismissed or resolved one, W-35's B.4b), through the strip: what an anonymous visitor of the main installation reads of the package's grades, nothing more; the time of a check is taken out and kept nowhere | R-BAS-128, Q-BAS-403 |
| The public set names a project | The key, the display name and the description an anonymous caller of the main installation reads, their links rewritten to the Bastion's (R-BAS-107); no owner, no member count, no size | R-BAS-128, Q-BAS-423 |
| The configuration carries the installation's form of a time, its theme and its language | A word of six values and two of two (`cold`, `warm`; `en`, `de`) the Bastion's rules accept or refuse (a configuration with another fails the handshake); they say nothing of the installation but how its public pages look anyway; the theme reaches the page's root element, and the language a redirect, only as one of these words; a change of the form or the theme is a `settings` entry of the feed, which names no registration ([H-2306](#h-2306--every-bastion-learns-when-some-catalogue-or-some-configuration-changed)) | R-BAS-093, R-BAS-128, Q-BAS-402 |

Interface version 40 (built on 2026-12-30 by SRF-BASTIONTRANSFER-1;
[Q-BAS-106140](../spec/bastion.md#q-bas-106140--a-stored-file-a-documents-route-answers-is-a-transfer-and-stays-a-document)) adds one member:

| Change | What it means for trust | Held by |
|---|---|---|
| The marking says that a document's answer is a transfer | A Bastion checks such an answer, a hit included, against the caller's byte figures, paces it and counts it as a parallel transfer, as it does an artifact. The mark is the main installation's word about its own answer; a Bastion that ignores it serves its hits unchecked, as it can ignore every figure of its place ([H-2282](#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word)). It changes no right: who is served the entry is decided as for every document | R-BAS-013, R-BAS-023, R-BAS-096 |

Interface version 41 (built on 2026-12-31;
[Q-BAS-115890](../spec/bastion.md#q-bas-115890--a-bastion-is-told-whether-a-token-is-accepted-as-a-password-and-refuses-one-by-its-form)) adds one member:

| Change | What it means for trust | Held by |
|---|---|---|
| The configuration says whether a token is accepted as a password | `auth.clients.basic.enabled` of the main installation holds at every Bastion: off, a replica refuses a password by its form, for what it keeps too, without a request and without a failed authentication; the token as Bearer is not concerned. The member says one bit of the configuration, which a refused sign-in at the main installation shows anyway | R-BAS-019, R-BAS-093 |

## The builder of the public catalogue

W-35's package P6, built on 2026-11-26 ([spec/bastion.md](../spec/bastion.md#the-builder-of-the-public-catalogue), R-BAS-104 to R-BAS-108).
The main installation renders what its anonymous caller reads into the documents a Bastion mirrors. What it means for trust:

| Mechanism | What it means for trust | Held by |
|---|---|---|
| The anonymous caller decides | The builder reads the management API as the anonymous caller of the default endpoint, through the decision point and the exposure ceiling, so the catalogue holds what an anonymous visitor reads today and nothing a level or a grant closes; it never reads as a user or with the Bastion token | R-BAS-104, Q-BAS-355 |
| The strip | Who uploaded (which the anonymous answer withholds already, [Q-SIG-2240](../spec/signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)), the kind of account a receipt states (its details there read "Uploaded", its bytes state the kind), who released or triaged, a CI job's claims, an internal anchor's title, a state code, an upstream that is no public registry, a principal's reference and every download count leave every document before it is kept ([H-2309](#h-2309--the-strip-knows-the-members-the-main-installation-writes-today)) | R-BAS-106, Q-BAS-364 |
| Nothing names the main installation | Every link is the Bastion's; an origin of the main installation in any text becomes the Bastion's base URL, in a text quoted from a package's file the mark `[internal address]`, which the page counts; a link of the management API becomes the Bastion's data path or nothing ([H-2308](#h-2308--a-bare-host-name-of-the-main-installation-in-author-text-is-not-rewritten)). An address added later is taken out at the next run of the builder, by default within the hour. A signature object is kept as its bytes are, since its signature covers them: an address that its signer wrote into it stands there | R-BAS-105, R-BAS-107, Q-BAS-363, Q-BAS-365, Q-BAS-115920, Q-BAS-137440 |
| The base URL is the installation's word | A registration's documents are rendered only on a base URL `server.additional_base_urls` lists; what a Bastion reports alone never decides a host the documents name | R-BAS-104 |
| A narrowing is a change | A level lowered, a grant removed, a block set or a repository disabled changes the fingerprint or the public set (a disabled repository, which the management API still lists, is left out of it), and the next run deletes what fell out; the run starts 5 s after the change ([H-2311](#h-2311--a-narrowing-stays-in-the-catalogue-until-the-next-run), [H-2314](#h-2314--a-narrowing-the-builder-renders-late-reaches-a-bastions-pages-at-the-next-poll)) | R-BAS-105 |

## The public catalogue at the Bastion

W-35's package P7, built on 2026-11-26 ([spec/bastion.md](../spec/bastion.md#the-public-catalogue-at-the-bastion), R-BAS-109 to
R-BAS-113). A replica mirrors its registration's catalogue into its cache backend and serves the web interface from it alone. What it
means for trust:

| Mechanism | What it means for trust | Held by |
|---|---|---|
| No page view reaches the main installation | The reader answers from the replica's memory and its cache backend; the only requests to the main installation are the sync's, which the Bastion token makes, which take no slot of the callers' budget and are paced in the throughput's class `catalogue`, below the callers' misses. A visitor, a crawler or a scraper costs the Bastion and never the main installation | R-BAS-109, R-BAS-113, Q-BAS-381 |
| Every document is verified, on the way in and on every read | A document is decompressed to at most the size its change named and held to the SHA-256 of its raw bytes before it is kept, and again whenever it is read; one that fails is not served, is deleted and is fetched again by the next round (W-35's D6) | R-BAS-109, R-BAS-113, Q-BAS-372 |
| The state record is signed | The record that names the cursor, the public set, the switches and the shards of the manifest is signed with the signing key in the domain `catalogue` and, with a cache key, sealed and bound to its name, so a write to the bucket or the volume without the keys cannot make a replica serve another catalogue | R-BAS-110, Q-BAS-374 |
| The public set hides at once | A feed entry of a narrowing makes the replica read the public set before anything else, and a package none of whose repositories is in it is no longer answered; its documents go at the builder's run ([H-2321](#h-2321--a-package-still-public-in-another-repository-shows-what-a-narrowed-one-held-until-the-run)). A Bastion's searches choose the similar words from the names they show: a package or a documentation entry that is not public gives no word, no place in a cursor and no hit | R-BAS-112, Q-BAS-376, Q-BAS-377, Q-BAS-137430 |
| The switch gui off | Every read answers off at once, the sync stops and the catalogue's tree is deleted; a replica that does not know its switches (the built-in configuration without a stored state) answers not ready, never off | R-BAS-102, R-BAS-112, Q-BAS-379 |
| Serving on during an outage | The owner's choice (W-35's B.2b): the pages serve their last state whatever its age and say how old it is, so a narrowing made during an outage stays visible until the link returns ([H-2319](#h-2319--a-narrowing-made-during-an-outage-stays-on-the-pages-until-the-link-returns)) | R-BAS-111 |
| The catalogue's share | The documents count against `bastion.gui.max_bytes`, which comes off the artifacts' room; a catalogue above it is kept and alerted, never evicted ([H-2317](#h-2317--a-catalogue-above-its-share-is-kept-and-the-cache-may-pass-its-size)) | R-BAS-110, Q-BAS-380 |
| A pair of deployments serves one catalogue on its own address (W-41's E) | The catalogue is rendered once on the first listed base URL of the registration's deployments, which the state document names; a replica whose own `server.base_url` is another replaces that origin with its own in what it serves, whole origins only, after the document was verified against the SHA-256 the main installation wrote. The rewrite swaps one of the registration's own listed addresses for another; it adds no host the main installation did not render, and the copy kept stays the verified one | R-BAS-135, Q-BAS-524 |

## The web interface

W-35's packages P9 to P11 with P9b, P9d and P9e, built on 2026-11-26 and 2026-11-27 ([spec/bastion.md](../spec/bastion.md#the-bastions-web-interface),
R-BAS-116 to R-BAS-126, R-BAS-128, R-BAS-129; the administrator's side is the manual's
[The web interface for visitors](../manual/bastion/web-interface.md)). Anonymous visitors from the internet read
the public catalogue in a browser at the Bastion's own host, while the registration's switch `gui` is on (off for a new registration).

**What a visitor can read.** Exactly what the main installation answers its anonymous caller of the default endpoint, through the
decision point and the exposure ceiling (R-BAS-104): the projects that hold a public package or a public repository of files, with their
key, display name and description; every repository whose artifacts are `public`, of every class, a remote with what its cache holds;
per package and version its facts, files (size, SHA-256, a download link on the Bastion's package routes), malware verdict, signatures
(kind, signer, issuer, time proof, log, trust state), the signature objects and the anchors to verify them offline, and its grade with
the open findings only (`needs_triage`, `confirmed`, `blocked`); with `docs` on and a public wiki the README, the documentation and
Debian's changelog and copyright; a public generic repository's folders and files; every public repository's client set-up with
`credentials=none`; the Bastion's own imprint and privacy notice; and the time of the replica's last round.

**How that is bounded:**

- **Public only.** The builder reads as the anonymous caller and never with a user's or the Bastion's credential, and the replica
  hides at once what falls out of the public set (R-BAS-104, R-BAS-112). The anonymous caller's reads are the rule; the catalogue has
  none of its own. While the default endpoint admits no request without a credential (`auth.anonymous: false`), the builder builds every
  catalogue empty and records why (R-BAS-104, Q-BAS-495;
  [H-2330](#h-2330--for-seconds-after-the-default-endpoint-is-closed-the-catalogue-still-answers-what-it-held) for the seconds after the change).
- **The strip.** Who published, released, uploaded or triaged, a CI job's claims, every principal's reference, download counts, an
  internal anchor's title, a state code, the scanner's engine and replica, an upstream that is no public registry, and every origin of
  the main installation leave every document before it is kept (R-BAS-106, R-BAS-107; [H-2309](#h-2309--the-strip-knows-the-members-the-main-installation-writes-today)).
- **No request to the main installation.** Every answer comes from the replica's catalogue and its legal pages; an architecture rule
  keeps the client, the handover and the engine out of the web interface's closure (R-BAS-116).
- **The flood class `gui`.** Every request of a page, a file of the bundle or the data asks the block list and the class `gui` per
  address (20 requests a second, a burst of 100, by default), never a miss and never the anonymous class's budget (R-BAS-117);
  `robots.txt`, the sitemap and a method other than `GET` and `HEAD` ask the anonymous class instead, before the method's `405` and a
  disabled replica's `503` are answered, so nothing the web interface answers goes uncounted (Q-BAS-525).
- **The CSP and the headers.** A page runs only the Bastion's own scripts under Trusted Types, frames and forms are refused, no
  referrer leaves, no cookie is set and no `Server` or `Quader-` header is sent (R-BAS-117).
- **The bundle.** The application is built apart from the main installation's, and its build fails when the main installation's API
  client (its write methods), its session, a screen of its own or a dialog put a byte into it (R-BAS-119, R-UI-228): a page has no way to
  write, to sign in or to hold a session.

What it means for trust, mechanism by mechanism:

| Mechanism | What it means for trust | Held by |
|---|---|---|
| Read-only by construction | Every address of the web interface answers `GET` and `HEAD` alone; any other method is `405` before anything is read. There is no act on any page, no form, no session, no cookie and no state per visitor | R-BAS-116, R-BAS-117 |
| Nothing behind the Bastion | The web interface reads the replica's catalogue and its legal pages only; an architecture rule keeps the client of the main installation, the handover and the engine out of its dependency closure, and the route test over the whole replica counts no forward and no check for any of its addresses. A visitor, a crawler or a scraper costs the Bastion alone ([H-2326](#h-2326--many-addresses-cost-a-bastions-cpu-and-bandwidth-through-its-pages)) | R-BAS-116 |
| The Bastion's own bundle | The application is built and embedded apart from the main installation's; the main installation's bundle is a package the Bastion may not import, so none of its screens (sign-in, administration) is in the role's closure. Its build fails when the main installation's API client, its session, a screen of its own or a dialog put a byte into it, read from the build's metafile | R-BAS-116, R-BAS-119, R-UI-228 |
| Authors' HTML on the page | READMEs, documentation and changelogs are the main installation's sanitized HTML, bound through Angular's sanitizer under Trusted Types ([H-2327](#h-2327--authors-html-is-shown-on-the-bastions-origin)) | R-UI-229, R-BAS-117 |
| A page runs only its own code | The page's policy admits scripts and styles by the page's nonce alone, so no package file of the same origin is one, images, fonts and requests of the Bastion's own origin, no form target, no frame ancestor and Trusted Types; every other answer runs nothing (`default-src 'none'`); frames are refused twice (`frame-ancestors 'none'`, `X-Frame-Options: DENY`), and no referrer leaves the page (W-35's D7) | R-BAS-117 |
| The request class `gui` | Every request of the application asks the block list and the class `gui` per address, never the anonymous class's budget and never a miss; `robots.txt`, the sitemap and a refused method ask the anonymous class; nothing is answered uncounted | R-BAS-117, Q-LIM-307, Q-BAS-525 |
| One origin with the package API | A browser that answered a `401` of the package API holds Basic credentials for the origin ([H-2325](#h-2325--the-web-interface-shares-its-origin-with-the-package-api)) | — |
| A rolling upgrade | A replica answers a file of another release's bundle `404`; the page loads itself again ([H-2324](#h-2324--a-page-of-one-release-asks-a-replica-of-another-for-a-file-its-bundle-lacks)) | R-BAS-116 |
| A generic repository's files | A public generic repository's folders and files are the main installation's views without an act (W-35's P9d): a file downloads through the Bastion's own package route, its commands are the catalogue's set-up of its path, and no upload, delete or statistic is in the bundle. A signed file's report of its signatures (signer, anchor, time proof, origin) is a document of the catalogue through the strip, as a version's is, and the page's section Signatures shows it (R-BAS-103); its malware verdict carries its check's time and set and is classed as its folder's row is (Q-BAS-493) | R-UI-229, R-BAS-118 |
| The documentation (W-35's P11) | A version's README and documentation travel only while the registration's `docs` is on and a public repository that holds the version has a public wiki; without them the version announces none (`hasReadme` false). With `docs` off the data path answers no documentation, no hit of the documentation's search and no Debian changelog or copyright at once, before the builder's next run. The search inside a version runs in the browser over the tree; the search across packages reads the replica's index, whose memory `bastion.gui.docs_index_max_bytes` bounds ([H-2338](#h-2338--a-search-of-the-documentation-across-packages-for-a-common-word-reads-every-entry-that-holds-it)) | R-BAS-124 to R-BAS-126 |
| A package's grades per version (W-35's P9e) | The document `packages/<id>/vulnerabilities` is the main installation's anonymous answer, open findings only, through the strip, which takes each grade's `checkedAt` and `database` out: a list's grade names neither, a version's page both ([R-BAS-103](../spec/bastion.md#r-bas-103--the-grammar-of-a-documents-path)) | R-BAS-128, Q-BAS-403 |
| Set up client (W-35's P9e) | The snippets are the catalogue's set-up documents, rendered with `credentials=none` and `bastion=<name>`: the Bastion's address, no login line, no publish step, no token field and no guide of the main installation; a repository the public set does not hold gets none. The clients offered are the catalogue's document `formats` (interface version 30): the product's facts of every format, the same for every visitor and every registration; of `GET /api/v1/formats` it keeps no preset, default or schema and not the installation's base URL | R-BAS-129, R-BAS-104, Q-BAS-590 |
| The age | A replica serves its copy whatever its age and every page says how old it is; a narrowing made during an outage stays visible until the link returns ([H-2319](#h-2319--a-narrowing-made-during-an-outage-stays-on-the-pages-until-the-link-returns)) | R-BAS-111, R-BAS-120 |
| Hide repositories (W-40's P2) | The replica applies the switch at once and keeps it in its signed state record: no repository's index, no list of repositories, a single repository's name and format alone, and no repository in the crawler's text or the sitemap. It hides the presentation, not the facts: the data keep each version's holders with their keys and classes, and every command names a key ([H-2439](#h-2439--with-hide-repositories-the-pages-name-no-repository-but-the-data-a-browser-reads-keep-each-versions-holders-and-every-command-names-a-key)) | R-BAS-131, R-BAS-112, R-BAS-118, R-BAS-132 |

## Search engines

W-35's package P10, built on 2026-11-26 ([spec/bastion.md](../spec/bastion.md#search-engines-find-the-bastions-pages), R-BAS-121 to
R-BAS-123, R-UI-231). A crawler reads a page's head and text, `robots.txt` and the sitemap at the Bastion's host. What it means for trust:

| Mechanism | What it means for trust | Held by |
|---|---|---|
| From the catalogue alone | The head, the text, `robots.txt` and the sitemap are written from the replica's catalogue and its legal pages, on the Bastion's own `server.base_url`; the integration case counts no request at the main installation for a crawler's reads and scans what it reads for the main installation's names | R-BAS-121, R-BAS-122, R-BAS-120 |
| No format's metadata | Only the members of the main installation's shapes that are the same for every format are decoded; a sentinel in a version's `metadata` reaches no page in the unit test | R-BAS-121 |
| JSON-LD cannot close its element | The encoder escapes `<`, `>` and `&`; a description with `</script>` stays inside the data block, and the page's policy runs no script without the page's nonce anyway | R-BAS-121 |
| The findings stay out of search results | The findings' documents are disallowed, an address that opens them is `noindex`, and the grade and the findings are `data-nosnippet` on the pages; the text carries no finding at all | R-BAS-121, R-BAS-122, R-UI-231 |
| A crawler costs the main installation nothing | `robots.txt` disallows the package API's families and the download links are `nofollow`; a crawler that ignores both is an anonymous client under the class `gui` and the miss limits. The file names only the Bastion's own public paths, which the pages' download links and the commands name anyway, and only the lines that change what a crawler fetches ([Q-BAS-532](../spec/bastion.md#q-bas-532--robotstxt-keeps-only-the-lines-a-crawler-needs)) ([H-2337](#h-2337--a-page-a-crawler-reads-costs-the-bastion-its-reads-and-a-crawler-that-ignores-robotstxt-reaches-the-package-api)) | R-BAS-122, R-UI-231 |
| What became private leaves the index | A page the catalogue no longer shows answers `404`, which a search engine reads at its next visit ([H-2334](#h-2334--a-search-engine-keeps-a-page-after-its-content-became-private-until-it-visits-again)) | R-BAS-121 |
| A refusal is a page that loads nothing | A page's address over the class `gui` is a page with its styles under its own nonce and no script; it cannot cascade into refused files | R-BAS-123 |

## The Bastion's Valkey is never the main installation's

Built on 2026-11-28 ([spec/bastion.md](../spec/bastion.md#r-bas-136--a-bastion-never-uses-the-main-installations-valkey), R-BAS-136). The
owner's reason: no further path between the two kinds of instance. In his cluster the Bastion runs in the namespace of the main installation,
whose Valkey Secret is in reach of the Bastion's chart.

```mermaid
flowchart LR
    M["Main installation"] -->|"SET quader:installation:v1 main<br/>24 h, every probe"| MV[("Main installation's Valkey")]
    B["Bastion"] -.->|"1. ingress policy: main pods only"| MV
    B -.->|"2. GET the mark before any write;<br/>found: closed for good, per replica"| MV
    B -->|"its own keys"| BV[("The Bastion's own Valkey")]
```

| Layer | What it holds | What passes it |
|---|---|---|
| The network | The main installation's Valkey admits only the main installation's pods (its ingress policy, the operator's manifest); a Bastion's connection is dropped | A cluster-wide allow ([H-2451](#h-2451--the-mark-refuses-a-mistaken-valkey-not-an-operator-who-means-it)) |
| The mark | A Bastion that reaches a marked Valkey writes nothing to it, cuts its connections, closes its client for the life of the process and counts per replica; one ERROR, `foreign_installation`, `quader_bastion_shared_state{state="refused"}` | An operator who means it ([H-2451](#h-2451--the-mark-refuses-a-mistaken-valkey-not-an-operator-who-means-it)); a Valkey not marked yet ([H-2452](#h-2452--a-valkey-the-main-installation-has-not-marked-yet-is-used-until-its-first-mark)) |
| Prefixes and ACL users | Where a path exists anyway, the keys stay apart (`quader-bastion:*`; the Bastion's user only reads the mark) | The guided-traffic operator has no ACL users |

The refusal is one way. The main installation never reads a Bastion's keys and never refuses anything a Bastion writes: a mark a Bastion
could plant would be a lever from the DMZ against the main installation. Nor does a refusal stop a Bastion: a mark planted in the Bastion's
own Valkey costs it the sharing, never its service ([Q-BAS-535](../spec/bastion.md#q-bas-535--a-bastion-that-finds-the-mark-closes-its-client-for-the-life-of-the-process-and-counts-per-replica)).

## What this does not cover

The gaps of the Bastion's mechanisms are recorded on the spec page, where the mechanisms are, and only linked here. The one gap
that no mechanism of the Bastion holds, because the chart leaves it to the cluster operator, is recorded on this page:
[H-522](#h-522--the-chart-restricts-no-egress-of-the-bastion-pods). The gaps of the owner's decisions of 2026-11-26 (W-34)
are recorded on this page as well, each with the package whose mechanism has it: H-2280 to H-2283, H-2285, H-2289 to H-2297,
H-2349 to H-2351, H-2355 (H-2291 and H-2349 are E13's, built; H-2281 to H-2283 and H-2355 E8's, live); so are the gaps of the public catalogue's wire (W-35, interface version 8),
H-2305 to H-2307 and H-4886, of its builder (W-35's P6), H-2308, H-2309, H-2311 to H-2314 and H-5306, of the catalogue at the Bastion (W-35's P7), H-2315, H-5301 and H-2317 to H-2321, of the web interface (W-35's P9), H-2324 to H-2327, of what the web interface shows (W-35's P12), H-2330, and of its search engines (W-35's P10), H-2334 to H-2337; so are the gaps of the packages built since: H-2356
(E9a), H-2360 and H-2361 (E10), H-2362 (E11), H-2323 (W-35's P8 with E17), H-2370 (E19), H-2582 (W82-E);
and of a registration the configuration declares (R-BAS-127), H-2366 and H-2367; and of the documentation of the web interface (W-35's
P11), H-2338; and of what a Bastion may distribute (R-BAS-134, W-41's B1), H-2445; and of the mark that keeps a Bastion off the main installation's Valkey (R-BAS-136), H-2451
and H-2452; and of the Bastion's own Valkey (R-BAS-034, Bastion Valkey P3), H-2453; and of the deployments' share of a registration's
figures (R-BAS-138, Bastion Valkey P5 and P6), H-2454 to H-2456; and of the security pass before the beta, H-2479 and H-2480;
and of the Xet read (Q-BAS-570, FC-45), H-3648 and H-3649;
those of a Bastion's budgets are on [usage-and-limits.md](usage-and-limits.md#what-this-does-not-cover) (H-2286, H-2287, H-2369, H-5302). Numbers
marked [derived] are calculated from the defaults, not measured.

- [H-382](../spec/bastion.md#h-382--a-volumetric-attack-on-bandwidth-is-not-absorbed-by-the-bastion): volumetric attacks on
  bandwidth;
- [H-383](../spec/bastion.md#h-383--during-the-grace-period-a-token-revoked-at-the-main-installation-reads-on-at-the-bastion):
  revocations, and a repository disabled, during an outage of the main installation;
- [H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period):
  the withdrawals the feed does not carry (a deleted, moved or overwritten file, the vulnerability enforcement switched on), for registry
  tokens and readers narrowed by package too;
- [H-1102](../spec/bastion.md#h-1102--the-bastion-serves-what-it-cached-for-up-to-ten-minutes-after-the-switch-is-turned-on):
  the malware scanning's switch turned on, until the cached artifact's next revalidation;
- [H-386](../spec/bastion.md#h-386--whoever-holds-the-bastion-token-can-test-credentials-name-client-addresses-and-add-download-events):
  what the holder of the Bastion token can do;
- [H-387](../spec/bastion.md#h-387--the-signing-key-and-write-access-to-the-bastions-valkey-or-bucket-together-forge-answers-and-entries):
  the signing key together with write access to Valkey or the bucket;
- [H-388](../spec/bastion.md#h-388--anonymous-misses-from-many-addresses-take-the-anonymous-share-of-the-budget): distributed
  anonymous miss floods;
- [H-390](../spec/bastion.md#h-390--the-time-of-an-answer-tells-a-caller-whether-others-fetched-a-package-recently): what the
  timing of a hit tells;
- [H-428](../spec/bastion.md#h-428--the-ops-listener-of-a-bastion-serves-its-metrics-without-authentication): the ops listener's
  metrics carry no authentication by default (`config.metrics.auth: static` asks for a token);
- [H-432](../spec/bastion.md#h-432--the-edge-limit-counts-per-tcp-peer-address-and-has-no-burst): the edge limit keys on the TCP
  peer address, counts at each controller replica on its own and has no burst;
- [H-434](../spec/bastion.md#h-434--a-controller-that-ignores-the-annotations-turns-the-edge-limit-and-routing-off-silently): a
  controller that ignores the Ingress annotations turns the edge limit and routing off silently;
- [H-438](../spec/bastion.md#h-438--the-interface-calls-of-a-bastion-share-the-read-budget-of-its-token): the interface calls of a
  Bastion share the read budget of its token;
- [H-440](../spec/bastion.md#h-440--an-address-that-sends-rejected-bastion-tokens-is-refused-its-valid-bastion-token-for-a-minute): an
  address that sends rejected Bastion tokens is refused its valid one for a minute;
- [H-446](../spec/bastion.md#h-446--the-connection-to-the-main-installation-is-not-under-the-egress-address-policy): the
  connection to the main installation is not under the egress address policy;
- [H-447](../spec/bastion.md#h-447--a-background-refresh-keeps-the-token-string-beyond-its-request): a background refresh keeps the
  token string beyond its request;
- [H-449](../spec/bastion.md#h-449--a-range-request-costs-a-read-of-the-whole-object): a range request costs a read of the whole
  object;
- [H-450](../spec/bastion.md#h-450--a-large-file-for-which-the-temporary-storage-has-no-room-is-served-and-not-kept-and-a-volume-something-else-fills-is-not-watched):
  a large file for which the temporary storage has no room is served and not kept, and a volume something else fills is not watched;
- [H-452](../spec/bastion.md#h-452--the-entries-of-evicted-bytes-stay-until-they-are-read-and-are-not-counted-in-the-cache-size):
  entries of evicted bytes stay until read and are not counted in the size;
- [H-453](../spec/bastion.md#h-453--objects-and-markers-are-not-signed-a-replaced-object-is-found-only-when-it-is-read-and-markers-steer-eviction):
  objects and markers are not signed;
- [H-455](../spec/bastion.md#h-455--every-request-costs-the-bastions-valkey-round-trips-and-an-unblocked-flood-from-many-addresses-costs-it-per-request):
  the load a flood from many addresses puts on the Bastion's Valkey;
- [H-456](../spec/bastion.md#h-456--a-block-or-a-timeout-set-without-valkey-or-while-it-is-unavailable-is-forgotten-when-the-replica-restarts):
  blocks set without Valkey are forgotten at a restart;
- [H-458](../spec/bastion.md#h-458--the-address-a-registration-reports-chooses-among-the-listed-addresses-and-the-name-is-testable):
  the reported address chooses among the listed addresses, and the name is testable;
- [H-461](../spec/bastion.md#h-461--the-suites-front-reaches-the-main-installations-replica-in-plain-http): the suite's front reaches the main installation's replica in plain HTTP;
- [H-462](../spec/bastion.md#h-462--a-main-installation-that-reports-a-higher-interface-version-in-its-own-problem-body-is-not-exercised): a main installation that reports a higher interface version in its own problem body is not exercised;
- [H-463](../spec/bastion.md#h-463--the-bound-on-the-upload-body-a-bastion-reads-is-shown-by-the-answer-not-by-a-counter): the bound on the upload body a Bastion reads is shown by the answer, not by a counter;
- [H-467](../spec/bastion.md#h-467--behind-the-main-installations-own-ingress-the-forwarded-host-is-what-the-ingress-reports): behind the main installation's own ingress the forwarded host is what the ingress reports;
- [H-468](../spec/bastion.md#h-468--the-download-budget-is-per-registration-so-many-registrations-at-their-budget-still-fill-the-audit-buffer): the download budget is per registration;
- [H-471](../spec/bastion.md#h-471--a-pass-through-body-at-the-floor-rate-holds-its-budget-slot-for-the-length-of-the-transfer): a pass-through body at
  the floor rate holds its budget slot for the length of the transfer;
- [H-472](../spec/bastion.md#h-472--a-fill-goes-on-after-its-client-has-left): a fill goes on after its client has left;
- [H-2585](../spec/bastion.md#h-2585--the-bastions-binary-carries-the-main-installations-configuration-types-and-their-validation): the
  Bastion's binary carries the main installation's configuration types and their validation (live; read once at start from the chart's
  file, reached by no request; since the split of the other platform packages on 2026-12-09 the only code of the main installation in
  the binary);
- [H-474](../spec/bastion.md#h-474--the-sliding-estimate-of-a-limit-admits-more-than-the-limit-in-a-minute-that-spans-a-boundary): the sliding
  estimate of a limit admits more than the limit in a minute that spans a boundary;
- [H-1242](../spec/bastion.md#h-1242--every-pull-with-a-registry-token-costs-the-main-installation-its-token-request-and-one-check):
  every pull with a registry token costs the main installation its token request and the first read of the new token, two requests for a
  warm Docker pull since the anonymous `HEAD` is answered at the Bastion (live for every image pulled with a registry token; a load and not
  a confidentiality matter);
- [H-1244](../spec/bastion.md#h-1244--cold-fills-of-large-blobs-hold-budget-slots-and-spool-for-the-length-of-their-transfer):
  cold fills of large blobs hold budget slots and spool for their transfer (live where large layers are readable through a Bastion);
- [H-1245](../spec/bastion.md#h-1245--a-caller-on-another-replica-waits-for-a-running-fill-without-a-byte-up-to-fill_wait_max):
  a caller on another replica waits for a running fill without a byte (live on the bucket backend with Valkey and several replicas);
- [H-1246](../spec/bastion.md#h-1246--a-compromised-bastion-can-serve-an-older-genuine-document-of-a-repository): a compromised Bastion
  can serve an older genuine document (live for a taken-over pod);
- [H-1296](../spec/bastion.md#h-1296--a-bastion-asks-the-main-installation-for-each-databases-cld-once-per-negative-period-and-replica):
  a Bastion asks the main installation for each database's `.cld` once per negative period and replica (live, a load and not a
  confidentiality matter);
- [H-1326](../spec/bastion.md#h-1326--after-a-key-change-the-old-tree-stays-readable-to-a-holder-of-the-old-key-until-the-sweep-has-deleted-it):
  after a key change the old tree stays readable to a holder of the old key until the sweep has deleted it (live after every key change;
  it matters for a leaked key);
- [H-1327](../spec/bastion.md#h-1327--a-taken-over-bastion-pod-holds-the-cache-key): a taken-over Bastion pod holds the cache key (live
  wherever a cache key is set);
- [H-1383](../spec/bastion.md#h-1383--per-package-sharing-rests-on-the-cores-notes-and-kit-check-21): sharing per package rests on the
  core's notes and kit check 21 (dormant while every format passes check 21);
- [H-2270](../spec/bastion.md#h-2270--a-replica-learns-another-replicas-writes-to-a-shared-bucket-only-at-its-own-listings): a replica
  learns another replica's writes to a shared bucket only at its own listings, so the bucket's bound is an estimate (live with the bucket
  backend and several replicas; storage, not a pod);
- [H-2271](../spec/bastion.md#h-2271--a-sweep-the-size-asks-for-costs-a-listing-of-the-area-at-most-one-a-second-per-replica): a sweep the
  size asks for costs a listing of the area, at most one a second per replica (live under a sustained churn; a load on the bucket);
- [H-2276](../spec/bastion.md#h-2276--a-dotnet-restore-of-more-than-1000-packages-from-one-address-meets-the-edges-defaults):
  a `dotnet restore` holds one request in flight per package and resends a refusal at once; the defaults hold one of 1,000 packages
  (measured), not more, and a restore the Bastion refuses in part can have its address blocked for everybody behind it (live, a refusal
  of legitimate clients, not a weakness against a flood);
- [H-2277](../spec/bastion.md#h-2277--many-clients-with-credentials-behind-one-address-are-held-to-one-persons-figures):
  many clients with credentials behind one address are held to one person's figures, and the remedy, `exempt_cidrs`, takes every limit off
  that address.

This page does not describe the main installation's own mechanisms that the Bastion relies on (the decision point, token
validation, the revocation journal); their pages and gaps are linked above.

### H-522 · The chart restricts no egress of the Bastion pods

Stage: the pod network of the Bastion pods. The chart's NetworkPolicy holds ingress rules only
([networkpolicy.yaml](../../deploy/helm/quader-bastion/templates/networkpolicy.yaml),
[R-BAS-047](../spec/bastion.md#r-bas-047--network-policy)), by the owner's decision of 2026-11-05 that
[ADR-154](../decisions.md#adr-154--network-policies-are-ingress-rules-between-the-charts-pods-each-with-its-port) governs this
chart as well. Until then the chart rendered an egress policy, on by default, that let the pods reach DNS, the main installation,
Valkey, the cache bucket and the span collector and nothing else.

Live wherever a Bastion shares a cluster or a routed network with the main installation and the cluster operator sets no egress
policy of their own; dormant where the Bastion's network reaches nothing but the main installation's public address. Subject:
every address the pod network reaches from a Bastion pod, reached by a process that took over a Bastion pod, the component of
Quader built to face the internet. Per case, in the kind profile, where the Bastions run in the namespace `quader-bastion` next to the
main installation in `quader`:

- the main installation's PostgreSQL Service `quader-db-rw:5432` and `registry.npmjs.org:443`. Until 2026-11-05
  `TestBastion_R_BAS_049_NetworkPolicy` ([bastion_scenarios_test.go](../../test/e2e/bastion_scenarios_test.go)) asserted that the
  chart's former egress policy refused a Bastion pod's connections to both, and that a client pod of `quader`, which no egress
  policy restricts, reached both. No NetworkPolicy of the profile selects the PostgreSQL pods, so without the chart's policy a
  Bastion pod reaches them as well;
- the profile's Keycloak (`quader-keycloak:8443`), to which the same test found a Bastion pod's connection refused while that
  policy was in force; no NetworkPolicy of the profile selects Keycloak either;
- not the main installation's Valkey: its own ingress policy `quader-valkey-clients` admits only Quader's serving pods of `quader`
  ([deploy/dev/valkey.yaml](../../deploy/dev/valkey.yaml)). A target that fences itself with an ingress policy stays fenced, and a
  Bastion that reached it anyway refuses it by its mark ([above](#the-bastions-valkey-is-never-the-main-installations)).

What does not change: the Bastion holds no credential for PostgreSQL, the main installation's object store or upstream registries
(R-BAS-030), so a connection to them is a network path, not access; the Bastion token and the callers' credentials in transit are
what a taken-over pod holds (H-386). Beyond the targets that fence themselves, the in-cluster services, on a cloud node its
metadata endpoint (`169.254.169.254`), and the internet are reachable, so the taken-over pod is a foothold for scanning and for
attacking services that trust the pod network.

What makes it real: a flaw that lets an attacker run code in a Bastion process, in a cluster or network without an egress policy
for the Bastion pods. What closes it is the cluster operator's own egress policy for the Bastion pods, admitting what R-BAS-047
lists: DNS; the main installation's addresses (`bastion.main.url`, and `bastion.main.packages_url` where set) on their ports;
Valkey and its Sentinels while Valkey is configured; the cache bucket with the bucket backend, and its credential endpoint with
`credentials.source` `webIdentity` or `default`; the span collector while tracing is enabled; and, once the handover is built and switched on
for the registration, the public address of every connection of the main installation a handover may name
([bastion-handover.md](bastion-handover.md)). The chart's counterpart for the main installation's pods is
[H-516](egress.md#h-516--the-chart-restricts-no-egress-of-its-pods).

### H-2280 · Whoever answers as the main installation sets a Bastion's limits and switches

Stage: the handshake's member `configuration` (R-BAS-093; packages E7 and E9a). Subject: every figure, switch and rule a Bastion applies.
The member travels since E7 (interface version 8), and since E9a (2026-11-26) a replica applies all of it: the flood figures, the exempt
networks, the slots and the anonymous ceiling. Live wherever an attacker can answer a Bastion's handshake: a certificate for the main installation's host
from a CA the Bastion trusts (the system roots or `bastion.main.ca_file`) together with a position on the path, or a main installation
taken over. What it gains beyond today's forged answers: the web interface switched on, Unlimited figures, no ceiling and no throughput cap
at that Bastion. What still holds: every forward is decided and charged at the real main installation, which a forged handshake does not
reach (two budgets, Q-LIM-306), and the configuration a replica stores for an outage is signed, on a volume as in a bucket (R-BAS-032).
No package closes it; TLS verification of the link is the mechanism.

### H-2281 · The check answer names each caller's subject key and rule to the Bastion

Stage: the check answer's `subject.limits` and the marking's `Quader-Bastion-Limits` (R-BAS-096, Q-BAS-328; packages E7 and E8). Subject:
the users, technical tokens and CI projects whose credentials pass through a Bastion, and the rules that name them. The member and the
header are on the wire since E7 and carry the key and the rule since E8 (2026-11-26). Live.
Today the marking names a presented token's ID and its principal's ID ([H-386](../spec/bastion.md#h-386--whoever-holds-the-bastion-token-can-test-credentials-name-client-addresses-and-add-download-events));
the key adds a technical token's ID and a CI project's issuer and project ID, and the rule's ID tells which callers have a rule of their own
at the Bastion place. What makes it real: the holder of the Bastion token, or a process that took over a Bastion pod, collecting the keys of
the credentials it checks. Accepted with Q-LIM-302: the alternative sends the groups' members instead.

### H-2282 · The usage and the state a Bastion reports are its word

Stage: the reporting batch's `usage` and `status` (R-BAS-016, R-LIM-045; package E8). Subject: the usage overview's rows at a Bastion's
place and the card's live state. Live since E8 (2026-11-26). The holder of the Bastion token, or a taken-over pod, writes rows for any subject key at
its own place (a user who downloaded nothing appears to), leaves its real consumption out, and reports any cache and throughput state and
any block, its reason one of the three known words (Q-BAS-851). The same holds for the counts of the shared state, the revision it applies,
its smallest number of replicas, its goodbye and its confirmation of a disable: a Bastion that was taken over can read as whole, up to date
or **Disabled** and serve on ([H-2440](#h-2440--a-disabled-bastion-that-ignores-the-disable-serves-what-it-holds)). What
it does not reach: the main installation's counters, which never read these rows, so no caller is refused because of them; another
Bastion's place, since the place is the registration of the token; and the writing of any other row. A count above what one bucket of a
Bastion can hold refuses the batch, and a row the usage store still refuses, a sum past the range of `bigint` from many reports of one
row, is set aside with `limits.usage.set_aside`; it never holds the replica's flush, a read of the overview or `limits-cleanup`
(R-LIM-028, R-LIM-045; until 2026-11-30 a report of the largest counts stopped every flush of the replica until a restart and, 30 days
on, the cleanup). Bounded by 100,000 keys a flush (Q-LIM-308), sent in batches of at most 10,000 (Q-BAS-552), and those counts a row; the event budget (R-BAS-016) charges only a
batch's events, so batches of usage alone come at any rate. No package closes it: the place names the Bastion, so a reader can tell whose
word a row is. A batch sent again after a lost answer counts once, its events and its usage alike
([Q-BAS-30161](../spec/bastion.md#q-bas-30161--a-batch-of-a-bastions-report-is-numbered-and-the-main-installation-takes-each-number-once)).

### H-2582 · A Bastion token moves the download statistics of the repositories its registration distributes

Stage: the reporting batch's `served` (R-BAS-140, [Q-BAS-561](../spec/bastion.md#q-bas-561--a-bastion-reports-its-cache-hits-per-content-once-a-minute-and-the-cleanup-condition-waits-for-its-reports);
package W82-E, built on 2026-12-05). Subject: `item_download_stats` of the items in the repositories the registration distributes, and the
cleanup condition `notDownloadedForDays` there. Live on every main installation with a Bastion since interface version 24.

The holder of the Bastion token, or a taken-over pod, can

- **raise the download counts** of any content in those repositories: at most 2^32 per content and report, 10,000 contents a report, and
  one report with rows per unit of the registration's events budget (Q-BAS-117; 200 events a second by default, so two such reports a
  second, about 8.6 × 10^13 downloads a second at the bounds) [derived]. The statistics screens then show figures that are the Bastion's
  word, as its usage is (H-2282);
- **keep content from the condition**: a report that names a content now moves its last download to the receipt, so a rule with
  `notDownloadedForDays` never selects it; not reporting, or reporting a loss, holds the condition back in every repository the
  registration distributes, and each run names the registration in its `skipped` row.

What it does not reach: a repository its registration does not distribute (the statement joins `repository_bastion` for the token's own
registration, through a virtual repository only the distributed members); another registration's time of report; the downloader of an item
(a Bastion's report sets none); a time after the receipt (a report places a time only back from it); the conditions `olderThanDays`,
`keepNewest` and the release lines, which read no downloads, and every protection of R-STOR-038. A resend counts nothing twice (the report's
ID). The effect is that content stays stored: no deletion is caused, and the figures are attributable, since `bastion_served` and the run's
reason name the registration. What would close it: nothing planned; the statistics of a Bastion's cache hits are, like its usage, the word
of the one party that saw them. Revoking the token or disabling the registration ends it.

### H-2283 · The main installation keeps the addresses of a Bastion's blocks

Stage: the transient table `bastion_status` (R-LIM-045; package E8). Subject: the client addresses a Bastion blocked, which are personal
data. Live since E8 (2026-11-26), narrowed by [Q-BAS-443](../spec/bastion.md#q-bas-443--a-replicas-state-is-kept-an-hour-after-its-last-report-without-the-blocks-that-ended):
each replica's report replaces its row and keeps only its blocks that have not ended, at most 100 with their addresses; a row not reported
again for an hour is deleted ([report.go](../../internal/bastionmain/report.go) `statusRetention`), and a read leaves out every block that
ended since. An address therefore stays as long as its block (at most `maxDurationSeconds`, a day by default) and at most an hour after its
replica's last report. The Bastion's own Valkey holds it once more, in the set that counts the blocks
([Q-BAS-78250](../spec/bastion.md#q-bas-78250--the-replicas-that-share-their-state-count-its-blocks-and-refused-callers-in-two-sorted-sets)): it goes
within seconds of the block's end while a replica runs, and with the whole set after 720 hours where none does. Only the number leaves that set. Readers are the holders of `endpoints:read` or `limits:read`; the table is transient and never in a backup. What remains: a block's
address is kept for the block's whole length, which the card needs to show it.

### H-2355 · The usage a deleted registration's Bastion reported stays in the usage store, named by its ID

Stage: the usage store's rows at the place `bastion:<id>` (R-LIM-045; package E8). Subject: the callers whose use through a Bastion was
reported before its registration was deleted. Live since E8. A deleted registration's rules go with it (the cascade of `limit_assignment`)
and its replicas' states with their contacts, but its usage rows stay for their retention (R-LIM-027: five-minute rows a day, hourly rows
30 days, then daily sums by repository and caller kind) like every row; the overview names their place by the registration's ID, since the
name is gone, and the place filter cannot select them by name (Q-LIM-313). What makes it real: a reader of the overview who expects a
deleted Bastion's callers to disappear with it. What holds: the rows hold what R-LIM-027 allows any row to hold, and the daily task erases
a deleted user's rows (R-LIM-028).

### H-2285 · A replica restarted during an outage without its stored configuration applies the built-in one

Stage: R-BAS-093, Q-BAS-327 (package E9a, built: `settings.Holder.LoadStored`, `configuration/current.json`). Subject: the figures and
switches of a Bastion whose replica restarts while the main installation
cannot be reached. Live with the volume backend on an ephemeral volume (the chart's default) and wherever the stored object's signature does
not hold, during an outage of the link at the restart. The built-in configuration is the preset Internet with every switch off and Enforce:
an administrator's figures stricter than the preset are loosened until the link returns, looser ones tightened, and the web interface is
off. What closes it for an installation: the bucket backend or persistent volumes, which keep the stored object across a restart.

### H-2289 · A Bastion that was taken over ignores its throughput cap

Stage: R-BAS-097 (package E10, built: `throughput.Pacer`), the owner's option (a) of k8, which enforces the cap at the Bastion. Subject: the
network between a Bastion and the main installation, and the object store's egress through handovers. Live for a Bastion that does not run
its own code: since E10 the cap holds for every Bastion that does. A process that took
over a Bastion pod reads at the speed the main installation and the object store give it, bounded by the callers' budgets at the main installation (each forward is its caller's request there) and by the main
installation's own limits; the main installation notices it above twice the figure and 1 GiB for each slot (the sign
`over_throughput`, which does not say whether the Bastion or its clients caused it), except for what is read from the object store directly, and does not stop it; a handover's direct read still needs a forward per blob. What would close it: the owner's option (c) of k8, a cap
at the main installation as well, not chosen.

### H-2290 · The protected markers are neither signed nor hard to earn

Stage: R-BAS-098 (package E11, built 2026-11-26). Subject: what a churn of distinct artifacts evicts, so the hit rate of legitimate callers
and the network between the Bastion and the main installation. Live on every Bastion. What was served once has no protection: a stream of
single requests for more distinct content than the cache holds evicts it, and each such request is a fill over the transfer network. The
protection is the access marker itself
([Q-BAS-460](../spec/bastion.md#q-bas-460--the-access-marker-is-the-protection-because-a-fill-writes-none)): a writer of the bucket or the
volume sets or removes markers and steers the sweep, as it steered it with access markers before
([H-453](../spec/bastion.md#h-453--objects-and-markers-are-not-signed-a-replaced-object-is-found-only-when-it-is-read-and-markers-steer-eviction)).
An attacker who requests each distinct artifact twice protects it: the churn costs twice the requests and twice the bytes from the cache
[derived], within the 80 % bound, ranked by recency, so the attacker's reads displace a working set read longer ago than they are
(`TestR_BAS_098_AnAttackerWhoReadsEveryObjectTwiceDoesNotProtectEverything` shows both sides: the attacker holds at most 80 %, and a working
set read twice after it takes the place of its oldest). What bounds it beyond: the subject's budgets and the anonymous ceiling (R-BAS-094,
R-BAS-096) and the throughput (R-BAS-097). What would close it: a protection that a single caller cannot earn alone, for example two serves
to different callers, which needs a caller's identity at the cache and was not in the owner's options.

### H-2362 · A refill by another replica of a shared bucket can stay unprotected for up to an hour

Stage: R-BAS-098, [Q-BAS-462](../spec/bastion.md#q-bas-462--served-twice-means-filled-once-and-served-from-the-same-store-once-more) and
[Q-BAS-464](../spec/bastion.md#q-bas-464--a-replicas-own-commit-lets-the-next-serve-write-the-marker-again). Subject: what a churn evicts on
a Bastion with the bucket backend and several replicas. Live there, dormant on the volume backend. A replica writes an object's marker at
most once per `access_resolution` (one hour by default) and forgets that only for its own commits. When replica B served an object, the sweep
evicted it (it had fallen out of the protected share) and replica A filled it again, B's serves in the rest of B's hour write no marker, and
the object is evicted like one fetched once if no other replica serves it. Two replicas that miss the same artifact at once both fill it,
and neither fill protects it. What makes it real: a working set that had been pushed out of the protected share by more recent reads (H-2290)
and is read again on the same replica within the hour. What would close it: the serve comparing the object's own time with its throttle
(option (b) of Q-BAS-464).

*Kept on 2026-12-02 by the development agent (decision #92):* the cost is a fetch again from the main installation, not a wrong answer, so
Q-BAS-464 (a) stands.

### H-2370 · A Bastion token takes a counted document's download out of the count

Stage: R-BAS-059, [Q-BAS-482](../spec/bastion.md#q-bas-482--the-main-installation-honours-the-statement-of-a-head-on-a-documents-route-only)
(package W34-E19, built on 2026-11-26). Subject: the main installation's download count, statistics and `artifact.downloaded` of the
documents it counts when it serves them: an OCI tag's manifest (Q-OCI-222), Debian's index files, the documents the item store serves.
Live on every main installation with a Bastion since interface version 9. Whoever holds a Bastion token can send
`Quader-Bastion-For-Head: true` on a forwarded `GET` of such a document, and the main installation then records no download for it and
charges it no cached bytes; the request log still records the request with its caller. It cannot do so for an artifact: on a download
route, and wherever a stored file is served, the statement is ignored. What makes it real: a stolen Bastion token, used to read counted documents unseen by the download
reports; a Bastion itself already decides which of its own serves it reports ([H-2282](#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word)), so a taken-over Bastion gains nothing new. What
would close it: none planned; the request log is the record of what was asked.

### H-2291 · An egress list that no longer names a Bastion's address pools its callers

Stage: R-BAS-017, R-UI-243 (package E13). Subject: the callers of one Bastion at the main installation. Live on every main installation
with a Bastion whose registration lists no network (a new registration's default), or none that holds the address it connects from now (a
cloud NAT, a new node). Every caller through it then counts as the Bastion's address: one anonymous budget, one failed-credential
throttle, one block, and the audit log names the Bastion's address. Narrowed: the card warns and offers to add the address (Q-UI-1482),
the main chart's alert `QuaderBastionCallersPooled` fires after 15 minutes of forwards while no network is listed, and an address missing
from a list opens the sign `address` (R-BAS-9350); the list is each registration's, so an address trusted for one Bastion never
speaks for another. What is left: the pooling lasts until an administrator adds the address; while the registration itself is changed
every few minutes, no time window is judged and the sign `address` does not open; and a list that is too wide - one node range
in two registrations, or a wide prefix in one - lets the token forward any client address from anywhere in it, which is H-386's power
within the range.

### H-2349 · A Bastion's network that server.trusted_proxies covers is trusted for every request, and only logged

Stage: R-BAS-017, R-ARCH-006 (package E13). Subject: every request from an address that is both in a registration's networks and in
`server.trusted_proxies` of the default endpoint. Live where an operator lists the Bastion's address in `server.trusted_proxies` as well
(the older setup of [Q-BAS-21](../spec/bastion.md#q-bas-21--internet-exposure-limits-blocking-failed-sign-in-timeouts-and-a-configurable-cache)).
Its forwarded headers then count for every request from it, a Bastion token or not, as for any trusted proxy: a workload sharing the
Bastion's egress chooses its client address and its response base URL. The replica logs the overlap once when its snapshot first holds the
network ([Q-BAS-433](../spec/bastion.md#q-bas-433--the-networks-live-in-the-replicas-snapshot-of-the-registrations-with-a-change-area-of-their-own));
the API cannot refuse it, since `server.trusted_proxies` is the configuration file's and the registration knows nothing of it. Removing
the address from `server.trusted_proxies` closes it.

### H-2292 · Anonymous documents are kept for the metadata period

Stage: R-BAS-094, R-BAS-023 (package E14a, built). Subject: anonymous callers of a repository whose metadata changes. Live on every
Bastion whose main installation admits anonymous reads. A narrowing the feed does not carry reaches anonymous callers within
`metadata_revalidate_after` (1 minute by default), as it reaches full readers of a shared document
([R-BAS-023](../spec/bastion.md#r-bas-023--documents-shared-for-confirmed-full-readers-per-caller-otherwise),
[H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period)), and
so does a new version. Before E14a an anonymous private document was revalidated on every use. What the feed carries (an unpublish, a
deletion, a download block, a lowered visibility) ends the copy within the feed's bound ([H-2351](#h-2351--a-withdrawal-reaches-an-anonymous-callers-kept-document-within-the-feeds-bound-no-longer-at-its-next-read)).

### H-2293 · A read route with a body that a format does not declare is refused

Stage: R-BAS-095, kit check 19 (package E15). Subject: a client feature through a Bastion, availability only. Live since E15
(2026-11-26). The refusal fails closed: a route with a writing method whose kind is a read and that the format does not list in
`readWithBody` answers `403 read_only` at the Bastion. Kit check 19 holds the routes a format declares; a client that uses a route the
format does not have reaches nothing either way.

### H-3678 · A replica without a stored format table knows its own release's formats until its first handshake

Stage: the Bastion's own answers before the first handshake (R-BAS-095, Q-BAS-577). Subject: what a client prints while a replica has never
reached the main installation, readability only. Live for a replica without a stored configuration (its first start, an empty volume, a
forged or refused object) in front of a main installation of another release. It starts with the format table built into its binary; a
format only the main installation's release has is answered in problem details and its read routes with a body are refused `403 read_only`,
and a format whose shape changed between the releases takes the old shape. Nothing is forwarded on the table's word before the first
handshake: the link is not reachable until then. Same release, or a stored table: no gap. Before Q-BAS-577 such a replica answered every
format in problem details. What makes it real: a new Bastion of another release that starts while the main installation is unreachable.
Accepted by the owner on 2026-12-15 ("(a) So lassen").

### H-2294 · A Bastion's answers still tell that an installation stands behind it

Stage: R-BAS-099 (package E16). Subject: what an internet caller learns of the main installation's existence, not of its identity. Live,
inherent: a miss takes longer than a hit, a `503 unavailable` follows an outage of the link, the address of a repository carries its
project's key (INV-5), and the registry token's grant names the repositories a caller asked for. The owner's rule hides the main
installation's name, address and structure; that a Bastion is a cache in front of something is its purpose. Since E16 the texts say "this
service" and "this address" and the problem type is `about:blank`; since E7 the codes are named by their status (`unavailable`,
`bad_gateway`, `gateway_timeout`, `busy`, `not_found`, `read_only`), and a `502` or `504` still says, as any gateway's does, that
something stands behind the address.

### H-2296 · An administrator's or an author's words in content are passed on

Stage: R-BAS-099 rows 10 and 11. Subject: names an administrator or a package's author wrote into content. Live: a repository's Debian
`Origin` (default `quader`), a package's homepage and repository links, an image's labels and a README are content the main
installation serves as written; an internal host written there reaches every caller of a Bastion. Content is not filtered by design (W-35
keeps the authors' links); what an installation keeps out of its public content is its own decision.

### H-2297 · A registry token's readable grant tells its holder which of the names it asked for it may pull

Stage: R-OCI-005's payload version 3, Q-BAS-339, R-BAS-115 (package E17, built on 2026-11-26 with W-35's P8). Subject: a caller with a
registry token, about its own grant. Live: the grant `g` stays readable, so a caller learns which of the repositories and images it asked
for the token service granted, which a pull with the token tells as well; the Bastion reads it to bound what a token's answer opens
(Q-BAS-246). Every other claim is sealed under a key of the ring and the key ID is opaque
([Q-BAS-388](../spec/bastion.md#q-bas-388--the-sealed-part-of-a-registry-token-is-encrypted-under-a-key-of-the-ring-not-a-reference)).

### H-2323 · A 4xx text written later reaches a forward as written until it is given its forward text

Stage: R-BAS-114 (W-35's P8). Subject: the problems of a status below 500 that the main installation's formats and core write on the
routes a Bastion forwards. Live by design: a 4xx keeps its own text for a caller of a Bastion, because the client needs it (the package
and version that were not found or refused), so a text added after P8 that names a member, a page or an identifier of the installation
reaches the internet until it is given `errs.WithForwardDetail`. What holds it: the replays' scan of R-BAS-099 row 10 for the texts a
replay meets, and the review of a new text against R-BAS-029's table; no test fails for a text no replay reaches.

### H-2350 · Anyone can mint an anonymous registry token of a Bastion

Stage: R-BAS-094, Q-BAS-335, Q-BAS-435 (package E14a, built). Subject: what an anonymous registry token is worth, and what the main
installation counts of anonymous pulls. Live on every Bastion whose main installation admits anonymous reads. The token's MAC is random
bytes that nobody verifies, so whoever writes `1:bastion:{"a":true,…}` in the registry token's form, or any token whose readable claim
`a` is true, has one, at any Bastion; and any Bastion drops it and serves the anonymous caller (Q-BAS-168). What it gains: exactly what a
request without a credential gains there, nothing more: the anonymous caller's answers, its limits and slots, its ceiling (since E9a);
an expired one with a grant and a MAC of zeros or of all `A` included (`TestR_BAS_052_RegistryTokensAtTheBastion`, 2026-11-30).
At the main installation the key ID `bastion` names no key, so the token is refused `401` there. What it costs the operator: the main
installation's `quader_oci_registry_tokens_total{outcome="anonymous"}` and its request log no longer count the anonymous pulls through a
Bastion; the Bastion's `quader_bastion_requests_total{class="pass",result="hit"}` counts them with its other own `pass` answers. What would
close the counting: a series of the Bastion's own for its tokens, not added because every token request already shows in the Bastion's
request log with its path.

### H-2351 · A withdrawal reaches an anonymous caller's kept document within the feed's bound, no longer at its next read

Stage: R-BAS-094, R-BAS-023, Q-BAS-437 (package E14a, built). Subject: anonymous callers of a repository the main installation filters for
them (for example one whose artifacts are public and whose wiki is not, Q-BAS-149). Live on every Bastion whose main
installation admits anonymous reads. Before E14a the anonymous caller's document was revalidated on every use, so an unpublish, a deletion,
a block set in triage or a lowered visibility reached it at its next read. Now the content and grants entries of the feed end the copy
(rule 3 of R-BAS-020, `freshFor`), which reaches every replica within the feed's poll interval and one round trip, the bound of the
revocations (R-BAS-026: within 5 s); a full reader's shared document has the same bound. A withdrawal the feed
does not carry is H-2292's. What makes it real: an anonymous `npm install` through a Bastion within the seconds after an unpublish.

### H-3876 · A failover that lost commits is seen only through the event a Bastion's cursor names

Stage: R-BAS-015, R-BAS-026, Q-BAS-587 (built). Subject: every Bastion replica's answers. Live while the main installation's PostgreSQL can
fail over with lost commits; a point-in-time restore is not this gap, because it sets `restored_at` and every cursor before it resets. The
feed answers `reset` when the event the cursor names is gone; it cannot see a lost commit behind a surviving cursor event (a late commit
with an earlier `occurred_at` that the replica applied), nor a lost widening, which writes no feed entry and which the replica met only as
an answer it obtained and keeps. Such an answer stays usable for its period (R-BAS-020). What makes it real: an asynchronous failover that
loses the last commits while a Bastion holds answers that one of them allowed.

### H-5182 · An entry whose commit becomes visible later than the look-back covers is not returned

Stage: the feed (R-BAS-015, [Q-BAS-52670](../spec/bastion.md#q-bas-52670--an-audit-event-is-written-in-the-last-step-before-its-commit-and-carries-the-time-of-that-step);
built). Subject: the answers and cached artifacts a Bastion replica holds when a block, a revocation or another narrowing commits. An entry
whose commit becomes visible later than the look-back covers is not returned by the feed; the Bastion's answer then ends with its
revalidation (R-BAS-020, R-BAS-022). The main installation itself applies the change from its commit on. Live for every Bastion that reads
the feed. What makes it real: a single commit that stalls in the database between the transaction's last step and its end; the length of
the transaction before that step plays no part. It is left because closing it needs an order given at the commit itself, under a lock every
revoking write of the installation would wait for in one line (option (d) of Q-BAS-52670).

### H-2305 · The Bastion token reads its registration's public catalogue in bulk

Stage: the catalogue routes (R-BAS-101, R-BAS-102; W-35's P5, built; the builder P6 fills them). Subject: the public packages, versions,
open findings, signatures, documentation and set-up snippets of the repositories a registration's catalogue shows. Live wherever a registration's `gui` is
on and its Bastion token is (P6 builds the catalogue since 2026-11-26). Its holder reads the whole
catalogue at once, with the change list as an index, where an anonymous visitor reads the same pages one at a time through the main
installation's public reads or the Bastion's pages; nothing in the catalogue is closed to the anonymous caller, so the gain is speed and
completeness, and, with public remotes in the catalogue, the company's dependency footprint in one pull (W-35's D3). What makes it real: a
leaked token Secret or a taken-over Bastion pod. What holds: the token reads no other registration's catalogue and nothing while `gui` is
off; revoking the token ends it.

### H-4886 · The Bastion tokens of several registrations add up in a replica's work memory

Stage: the reads of the catalogue routes (R-BAS-101). Subject: the availability of the main installation's replicas that serve the Bastion
interface, not what a caller may read. Live wherever a registration's `gui` is on.

*Narrowed on 2026-12-27 by [Q-BAS-37540](../spec/bastion.md#q-bas-37540--what-the-catalogue-reads-of-one-registration-hold-is-a-share-of-the-replicas-work-memory):*
the reads of one registration hold at most a quarter of a replica's work memory together. What is left, per case:

- **The shares add up.** Each registration has its own, so whoever holds the tokens of several can hold as many quarters.
- **The registration itself.** Whoever reads with its token can keep its share taken; the Bastion's own rounds are then refused and its
  catalogue ages, which its metrics and alerts show.
- **An answer has no deadline.** `server.transfer_stall_timeout` ends only a transfer that moves nothing, so the share stays taken as long
  as the reads go on.

What makes it real: a leaked token Secret or a taken-over Bastion pod. What holds: the replica does not run out of memory, the refused reads
are counted under `reason="work_share"`, and revoking the token or disabling the registration ends new reads.

### H-2306 · Every Bastion learns when some catalogue or some configuration changed

Stage: the feed entries of the kinds `catalogue` and `settings` (R-BAS-015, R-BAS-093, R-BAS-101; Q-BAS-349). Subject: the times at which
the main installation published into a public repository or changed a Bastion's configuration. Live for `settings` since phase 5b (since
W-35's P9e also for a change of the installation's default form of a time, `system.time_format_changed`, since THEME-FU also for a change of its theme, `system.theme_changed`, and since LO-84 for a rollout
that changed the default endpoint's `host_roots`, `endpoint.host_roots.changed`, or turned its `auth.anonymous` or `auth.clients.basic.enabled` off, `endpoint.access.changed`); dormant for `catalogue`, since
the main installation writes no entry of that kind (Q-BAS-378). An entry names no registration, so a Bastion reads the times of changes that concern other
registrations, and from the catalogue entries the times of publishes into public repositories of any registration's catalogue. What makes it
real: a holder of any Bastion token reading the feed. What holds: an entry carries no repository, package or registration, and the publish
itself is public once it is in a catalogue. Naming the registration would tell every Bastion the others' IDs instead.

### H-2307 · A Bastion's configuration tells its holder the rules and networks of its place

Stage: the handshake's `configuration.limits` (R-BAS-093, R-BAS-096; the wire since E7, the content since E8). Subject: the figures of each
rule of the Bastion's place, its rule IDs, its address rules (prefixes such as a partner's network) and its exempt networks. Live since E8
(2026-11-26) wherever the Bastion token is, or a Bastion pod is taken over. Its holder learns which networks the administrator exempts or treats differently and how
much each kind of caller may take, which helps an attacker size a flood below the figures and pick an address range that is exempt. What
holds: a configuration names no user, group or profile (Q-BAS-320 sends each rule's effective figures, not the profiles), and the figures
bound only what this Bastion admits; the main installation charges every forward to the caller there (Q-LIM-306).

### H-2308 · A bare host name of the main installation in author text is not rewritten

Stage: the link rewrite of the builder (R-BAS-107, Q-BAS-365). Subject: a README, a docs entry or a package's metadata, or a script a package
carries, whose author wrote the main installation's host without a scheme (`quader.corp.example/team`), or a host of it no base URL names. The rewrite replaces origins
(`scheme://host[:port]`) of `server.base_url`, `server.additional_base_urls` and the further endpoints; a bare host name passes. Live
wherever an author names the internal host in a public package's text; what makes it real is the author, not the builder. What holds: the
links the main installation renders itself are on the Bastion's base URL; the integration test scans every document for the origins.

### H-2309 · The strip knows the members the main installation writes today

Stage: the strip of the builder (R-BAS-106). Subject: a member a later change of an answer adds that names an internal identity or the
infrastructure under another name than the strip's (`releasedBy`, `origin`, the triage members, `upstreamUrl`, a principal's reference).
Dormant: no answer the builder reads carries one today (the unit and the integration tests scan for the fixtures' principals and hosts).
What makes it real: a new member in a package, version or signatures answer. What holds: a principal's reference is removed wherever it
stands, whatever the member's name; the review of a change to these answers is the strip's other half.

### H-2311 · A narrowing stays in the catalogue until the next run

Stage: the trigger and the job (R-BAS-105). Subject: a document of a package whose repository's level was lowered, whose grant was removed
or whose version was blocked. The catalogue still holds it from the change's commit until the run that the change starts 5 s later has
written its deletion; a run that is already rendering a large registration takes the change only when it ends (the times of newer checks, which come last,
add about 5 s, Q-BAS-44950). A package or a file repository that is public no longer is deleted before the run renders anything; a version
or a file withdrawn from one that stays waits for that one's turn. What the public set loses (a project, a repository, a public wiki) leaves the stored set at the run's start,
and with it the set-ups and the indexes of that project or repository; a Bastion hides what the stored set does not name
([Q-BAS-376](../spec/bastion.md#q-bas-376--the-public-set-hides-a-package-while-none-of-its-repositories-is-in-it)). Until the run's end stay the rows of a deleted package in the
indexes of everything else, and until its package's turn the set-up of a version of a package that another public repository holds too. A
narrowed public set changes the salt, so that run renders every unit again; one that ends early leaves these two to the next. A run that
cannot read the projects and repositories or the index takes no narrowing; the next one comes after 1, 5 and then every 15 minutes, and the
card names the list. A unit whose render
fails keeps what was withdrawn inside it for an hour after the first render that left its content behind and until the next run reaches it,
and has no document then ([H-5306](#h-5306--a-package-whose-render-keeps-failing-has-no-page-on-the-bastion)); the Bastion's card names it
with its cause, and
`QuaderBastionCatalogueFailing` reports it. Live with every narrowing;
the window is the debounce plus a run (measured 0.9 to 1.7 s for three packages in the integration suite; derived, under 1.2 h for a first
build of 100,000 versions). A signal missed (Valkey
unavailable) leaves a change to the hourly reconciliation, but a level, a grant and a block arrive through change areas (`repo_config`,
`authz`), whose poll does not lose one. What holds: the package API of a Bastion decides every download at the main installation (R-BAS-011);
the catalogue only shows.

### H-5306 · A package whose render keeps failing has no page on the Bastion

Stage: the builder's units (R-BAS-105, [Q-BAS-182335](../spec/bastion.md#q-bas-182335--a-package-whose-render-fails-is-shown-without-what-failed-for-at-most-an-hour-as-it-was-and-then-not-at-all)).
Subject: the pages of a public package, of a Terraform version's documentation or of a repository's files whose render fails on a read
other than the open findings, or on its write. The unit keeps its documents for an hour after the first render that left its content
behind, so that what was withdrawn inside it has a bound ([H-2311](#h-2311--a-narrowing-stays-in-the-catalogue-until-the-next-run)); the
first run after that hour deletes them, and a unit that never stood whole has none from its first failure. A package's page, the page of its
newest version and its documentation then say that the page is not available at the moment, to a search engine with `503` and
`Retry-After: 900`; the address of another version answers `404` meanwhile; the two other kinds read as a unit that is not built yet. It
lasts until a render succeeds: the builder tries after 1, 5 and 15 minutes, then every hour, and in the run that sees a change of the unit,
without an end; where the attempts of a run end alike, it leaves some to the next. The hour is ended by a run: one that ends before the
unit's turn, or whose deletion cannot be written, leaves the documents to the next. Dormant while no render fails. What holds: every
download, the package's row in the index, the lists and the search stay; a failure of the open findings alone takes only them away; a unit
of which only the times of its checks are behind keeps its page; the Bastion's pages say neither why nor since when; the registration's
card names each unit with what failed and its next attempt to a holder of `endpoints:read`, and `QuaderBastionCatalogueFailing` reports it.

### H-2312 · What the fingerprint does not see waits for another change of the package

Stage: the fingerprint (R-BAS-105, Q-BAS-360). Subject: a change of a document that none of the fingerprint's facts records: a rebuild of
an Ansible version's documentation that keeps its generator, its number of entries and its bytes (`BastionCataloguePackageFacts`), a
release of the signature gate, a change of a repository's settings that
shows in a set-up of a version (the set-ups per repository are rendered every run), a validation of a Hugging Face model's stored document
that turns which document names a branch or a tag without changing a document's bytes
([Q-BAS-566](../spec/bastion.md#q-bas-566--a-hugging-face-models-stored-documents-that-name-its-commits-are-part-of-its-fingerprint)). Live but narrow; the documents follow at the package's
next change, or at a full render when the salt changes (the public set, `docs`, the base URL, the main installation's addresses, the README policy). What holds: none of these
widens what a visitor reads beyond what the anonymous caller reads; a narrowing of access is a change of the public set or of the facts.

### H-5048 · A public file with a very long path has no page on a Bastion

Stage: the public catalogue (R-BAS-103, [Q-BAS-602](../spec/bastion.md#q-bas-602--a-catalogue-row-is-keyed-by-the-sha-256-of-its-path-and-a-path-stays-at-most-4-kib)).
Subject: a public generic file, whose bytes and access do not change. Live wherever a registration's `gui` is on. What makes it real:
`files/<project>/<repo>/file/<path>` is longer than 4,096 bytes once every byte of the path outside `A-Z a-z 0-9 - . _ ~` is written as
`%XX`, for instance about 1,350 bytes of text that is all non-ASCII. The Bastion then answers `404 not_found` for the file's page, its
status badge there reads not found, and a folder whose own path is that long has no list. For a few bytes below the bound the page is
there without its set-up and its signatures, whose paths are a little longer. What holds: the download through the Bastion works, the main
installation shows the file, and every other file of the repository has its pages.

### H-2313 · A disabled registration's catalogue is kept, and a deleted one's documents go at the next sweep

Stage: the builder (R-BAS-104, R-BAS-108). Subject: the documents of a registration that was disabled or deleted. A disabled registration's
catalogue is built on, so that an enable finds it current (R-BAS-133); its routes answer `503 bastion_disabled` meanwhile, so nothing is
served from them. A deleted registration takes its rows at once (the foreign key), its documents with the next sweep. Live for a disabled
registration as long as it is disabled: the rows exist, read by nobody.

### H-2314 · A narrowing the builder renders late reaches a Bastion's pages at the next poll

Component: the change list (R-BAS-101, Q-BAS-369). Subject: a package's page a narrowing took from the public. The feed's entry of a
narrowing starts a round of the replica at once and a second one 8 s later, after the builder's debounce and run
([Q-BAS-378](../spec/bastion.md#q-bas-378--no-feed-entry-of-the-kind-catalogue-the-follow-up-round-after-the-builders-debounce-carries-a-change)).
A run that ends later than that writes its deletion after the second round, and the page stays until the replica's next poll (10 s by
default). Live for a registration whose run takes longer than about 3 s. Accepted: a download is decided at the main installation, so only
the page is late.

### H-2315 · A replica holds the catalogue's map of paths and its index in memory

Stage: the sync and the reader (R-BAS-109, R-BAS-113, Q-BAS-373). Subject: the memory of a replica whose registration has a large
public catalogue. Each replica keeps which path names which document (about 150 bytes a path) and the index of the public packages in
memory, and a change list after a reset or a first start is read whole before the round swaps. Derived from the measurement of
2026-11-26 (14 documents per version): about 200 MB of map for 100,000 public versions; not measured at that size. Since W-40's P2 it
also holds the index of every public project and repository (R-BAS-130): derived from W-40's figures, about 0.93 KiB per package per
scope, so a package in one project and one repository adds about 1.9 KiB (about 56 MiB for 30,000 public packages), less where two
scopes' pages are the same bytes, which share their entries. Dormant until a
catalogue of that size; the pod's memory limit is the operator's. What holds: the map is cloned only in the shards a round changed, so a
round of one publish costs a shard, not the map. The catalogue itself has no bound over all
([H-5301](#h-5301--the-public-catalogue-has-no-bound-over-all)).

### H-2317 · A catalogue above its share is kept, and the cache may pass its size

Stage: the store (R-BAS-110, Q-BAS-380). Subject: the disk or the bucket of a Bastion whose public catalogue grew beyond
`bastion.gui.max_bytes`. The catalogue is kept whole (the web interface serves it whole), so the cache's three parts may hold more than
`cache.max_bytes`; `QuaderBastionCatalogueOverBound` fires. Dormant: the default of 4 GiB holds about 290,000 public versions of the
measured mix (derived, developer/bastion.md). What holds: the artifacts and the documents keep their limits; the volume's size is
checked against `max_bytes` plus the spool by the chart, so a catalogue far above its share fills the volume's headroom first. The main
installation's side is [H-5301](#h-5301--the-public-catalogue-has-no-bound-over-all).

### H-5301 · The public catalogue has no bound over all

Stage: the builder and its tables (R-BAS-104, R-BAS-105, [Q-BAS-166520](../spec/bastion.md#q-bas-166520--the-builder-writes-a-unit-in-pieces-and-the-catalogue-has-no-bound-over-all)).
Subject: the PostgreSQL of the main installation, the builder's run time and the memory of the worker that runs it: every public version
adds documents derived from it, for every registration whose web interface is on, and no quota counts them. Live wherever `gui` is on;
what makes it real is a large public content, not one request.

What grows:

| What | Figure |
|---|---|
| The documents | 2,670 versions are 37,376 documents and 45 MiB compressed; a version is 14 documents and 15.2 KiB on the mean (measured 2026-11-26). 100,000 versions are about 1.45 GiB for each registration (derived) |
| The rows of deleted paths | They stay until the registration's catalogue is dropped, without a document |
| The run time of a first build | At most 12 ms a document (measured); under 1.2 h for 100,000 versions with four workers (derived) |
| What a worker holds besides the documents in hand | The rows of a list up to the bound of a document, and the names of all of them; the paths and the compressed lists of the package or the file repository in hand; the index of the public packages and the fingerprints of all packages, for the whole run. The chart's memory check counts none of them (read in the code, not measured). A unit that ends the worker is left out by the next attempt, which writes the indexes and ends, and is tried again alone ([Q-BAS-182340](../spec/bastion.md#q-bas-182340--a-unit-that-ended-a-worker-is-left-out-by-the-next-attempt-and-tried-again-alone)); each of its attempts can cost the worker's other jobs an attempt. An index that ends the worker is no unit: it stays as it was, and the next run meets it again |
| A list above 16 MiB, about 65,000 versions of one package or files of one folder (derived) | It is not on the Bastion though its package is in the index; each version's own page is there, the page says that the main installation shows the list, and the list is counted in `quader_bastion_catalogue_lists_left_out_total` |

No measurement at 100,000 versions exists. What shows it: `quader_bastion_catalogue_bytes` at the Bastion,
`quader_jobs_duration_seconds{kind="bastion-catalogue"}`, `quader_bastion_catalogue_failed_units_total` and
`quader_bastion_catalogue_lists_left_out_total` at the main installation. What holds: a document, a page and a batch have bounds; a unit
is written in pieces, so the documents a worker holds do not grow with it; documents with the same bytes are kept once; and the
quotas of the public repositories bound the content the documents come from, where they are set. The Bastion's side is
[H-2315](#h-2315--a-replica-holds-the-catalogues-map-of-paths-and-its-index-in-memory) and
[H-2317](#h-2317--a-catalogue-above-its-share-is-kept-and-the-cache-may-pass-its-size).

### H-2318 · A replica without a kept catalogue shows nothing after a restart during an outage

Stage: the start (R-BAS-111, W-35's D14). Subject: the visitors of a Bastion on the chart's default ephemeral volume. A replica restarted
while the main installation is unreachable finds no state and answers every page not ready until the link returns; other replicas serve
on. Live with the ephemeral volume. The manual says it where the cache is chosen; the registration's card shows no line for it since
2026-11-28 (a standing fact of the deployment, api-and-ui.md Q-UI-1661), and `GET /api/v1/bastions/{name}` shows each replica's
`Quader-Bastion-Catalogue-Kept` as `catalogueKept`. `QuaderBastionCatalogueMissing` fires after 15 minutes. What holds: the bucket backend
and a persistent volume keep the state.

### H-2319 · A narrowing made during an outage stays on the pages until the link returns

Stage: serving on (R-BAS-111, the owner's B.2b, W-35's D10). Subject: a package whose level was lowered while the Bastion cannot reach
the main installation. The pages serve their last state whatever its age, so the package stays visible until the first round after the
link returns. Live during any outage, by the owner's choice against a grace period. What holds: every page says how old it is,
`QuaderBastionCatalogueStale` fires after `stale_after`, and a download of the package is decided at the main installation, so it fails
once the package API's grace period ends (R-BAS-027).

### H-2320 · A replica of a shared bucket whose state is an hour behind can find its documents swept

Stage: the sweep of the catalogue's tree (R-BAS-110, Q-BAS-375). Subject: a replica of a bucket without Valkey that could not sync for
more than an hour while another replica could. The other replica's sweep deletes the documents no state it knows names once they are an
hour old, which may be documents the lagging replica still names; it answers those not found and fetches them at its next round. Dormant:
it needs replicas of one Bastion that reach the main installation differently for an hour. What holds: the documents are content-addressed,
so nothing wrong is served, only nothing.
*Narrowed on 2026-11-28 (R-BAS-137, as H-2449):* each replica's status carries `sharedState`, and the card's **Replicas** line says "limits
per replica" or warns when the Valkey is unreachable or refused as the main installation's, so the setup this needs is visible. Open: a
replica of a bucket without Valkey that lags for more than an hour can still find its documents swept.

*Kept on 2026-12-02 by the development agent (decision #56, as H-2449):* Valkey stays optional for a Bastion (the owner, 2026-11-28), so no
chart rule requires it. The documents are content-addressed, so the cost is a fetch again, not a wrong answer.

### H-2321 · A package still public in another repository shows what a narrowed one held until the run

Stage: the reader's hiding (R-BAS-112, Q-BAS-376). Subject: a package held by two public repositories of which one is narrowed. The
reader hides by package: the package stays shown because one of its repositories is public, and its documents still list the versions only
the narrowed repository held until the builder's run renders the package again, which the replica takes at its round 8 s after the feed's
entry or at its poll. Live for those seconds. What holds: the package's downloads are decided at the main installation per version
(R-BAS-084), and a package whose render fails shows them for at most an hour ([H-2311](#h-2311--a-narrowing-stays-in-the-catalogue-until-the-next-run)).

### H-2324 · A page of one release asks a replica of another for a file its bundle lacks

Stage: the web interface's files (R-BAS-116, W-35's P9). Subject: a visitor whose page was loaded while the Bastion's replicas roll from
one release to the next. The main installation keeps every release's hashed files in a shared store (R-HA-020); a Bastion has none: a
replica answers a hashed file its own bundle lacks `404`. Live during every rolling upgrade of a Bastion with more than one replica: a
screen the page has not loaded yet (a lazy chunk) fails to load from a replica of the other release, and the application loads the page
again from the server (the main installation's rule of a screen whose script is gone, Q-UI-1370), which then comes from either release.
What would close it: W-35's plan named a store in the cache backend (`catalogue/assets/<locale>/…`) that every replica publishes its
bundle to at start, as the main installation's keeper does; it was not built, since the reload already ends in a working page and a
second store under the catalogue's tree would need its own sweep.

### H-2325 · The web interface shares its origin with the package API

Stage: the client listener (R-BAS-116, W-35's D2). Subject: a visitor whose browser answered the Bastion's `WWW-Authenticate: Basic` for a
path of the package API that is not public. The browser keeps those credentials for the origin and sends them with every later request to
it, the web interface's included. Dormant: the web interface reads no credential and sends none on (it reads the catalogue only), and a
script of the page's own origin cannot read them; it would take author HTML that runs on the page (D1, which the sanitizer, Angular's and
Trusted Types hold) to make a top-level navigation carry the visitor somewhere with them. What would close it: a host of its own for the
web interface, which needs several base URLs per Bastion (deferred).

### H-2326 · Many addresses cost a Bastion's CPU and bandwidth through its pages

Stage: the class `gui` (R-BAS-117, Q-LIM-307, W-35's D9). Subject: the availability of a Bastion's web interface and package API. The
class bounds each address (20 requests a second, a burst of 100); a scraper or a crawler spread over many addresses is bounded only by
`server.max_in_flight` and the network in front (H-382). Live against the Bastion alone: every answer comes from the replica's memory and
its cache backend, so the main installation pays nothing (R-BAS-116), and a document is sent compressed as stored (Q-BAS-397). The search is
a scan of the index in memory per request (Q-BAS-383).

### H-2327 · Authors' HTML is shown on the Bastion's origin

Stage: the pages of a version (R-UI-229, W-35's D1). Subject: a publisher of a public package, or an upstream author behind a public
remote, whose README, documentation or changelog the Bastion's pages show. The HTML is the main installation's sanitized output
(R-UI-008's allowlist on the server), stored in the catalogue as it was rendered; the page binds it through Angular's sanitizer and under
the page's Trusted Types policy (R-BAS-117), so a script, a handler or a frame does not run. Dormant: it takes a flaw in all three layers.
A tightened server allowlist reaches the catalogue only when the builder renders the document again: the policy's hash, the README
renderer's version and the Ansible markup converter's version are in the salt of every unit, so a change of any of them renders every
document at the builder's next run (R-BAS-124, Q-BAS-419). The policy's hash names the rendering libraries' versions from the build
information, so their upgrade renders again by itself; the two versions of Quader's own code are raised by hand with their output. What makes it real:
the same origin serves the package API (H-2325), so a script that ran would act with what the browser holds for the origin.

### H-2338 · A search of the documentation across packages for a common word reads every entry that holds it

Stage: `/ui/data/v1/search/documentation` (R-BAS-125, Q-BAS-421, W-35's D9). Subject: the CPU of a Bastion's replica. Narrowed: the index
holds every search word in byte order, so a search reads only the entries its rarest word begins a word of, and keeps the best page in a
bounded heap instead of sorting every match. What is left: a word that most entries hold still reads each of them. Measured once on
2026-11-26, before the index (Apple M-series, in process, 100,000 entries of 2,000 collections): such a word took 59 ms, one that few hold
8 to 17 ms; not measured since. Live against the Bastion alone, as H-2326: the class `gui` bounds each address (20 requests a second);
many addresses are bounded only by `server.max_in_flight` and the network in front. The index's own bound (R-BAS-125) bounds the entries.
The main installation pays nothing.

### H-2330 · For seconds after the default endpoint is closed, the catalogue still answers what it held

Stage: the builder's renderer (R-BAS-104, Q-BAS-355; `catalogueRenderer` of
[wire_bastion_catalogue.go](../../internal/app/wire_bastion_catalogue.go)). Subject: the public repositories of an installation whose
default endpoint changes to `auth.anonymous: false`. While that setting is `false` the builder builds every catalogue empty and records
why ([Q-BAS-495](../spec/bastion.md#q-bas-495--while-the-default-endpoint-refuses-anonymous-requests-every-catalogue-is-empty-with-its-reason)).
Live but bounded: from the restart that closes the endpoint until the builder's run (the debounce and the run, seconds) the catalogue
routes answer the old catalogue, and each replica of a Bastion empties its copy at its next round (`bastion.gui.poll_interval`, 10 s) or,
cut off from the main installation, when the link returns
([H-2319](#h-2319--a-narrowing-made-during-an-outage-stays-on-the-pages-until-the-link-returns)). During a rolling restart that changes
the setting, a replica that claims jobs with the old configuration may build the catalogue again after one with the new; the next run of
a new replica empties it, at the latest the hourly reconciliation. What makes it real: an operator who closes the default endpoint to take
`public` repositories off the Bastions' pages at once.

### H-2334 · A search engine keeps a page after its content became private, until it visits again

Stage: the pages' status and the sitemap (R-BAS-121, R-BAS-122, W-35's D15). Subject: a package or a project whose level an administrator
lowered, or a version deleted, after a search engine indexed its page. The Bastion hides it within seconds of the builder's run (R-BAS-112)
and answers its address `404`, and the sitemap of the next revision no longer lists it; the search engine's index, its snippet and its
cached copy keep the name, the description and the README's start until the crawler visits the address again, days to weeks for a page of
little traffic. Live, inherent to indexing: nothing the Bastion answers can reach into an index. What makes it real: making public what was
meant to be internal, even for an hour. What would narrow it: the search engines' removal tools, used by the operator for the address.

### H-2335 · The README in a page's text is the catalogue's stored HTML, inserted as it was rendered

Stage: the page's text (R-BAS-121, W-35's D1). Subject: a publisher of a public package, or an upstream author behind a public remote. The
text inside the root element carries the README the main installation rendered and sanitized (R-UI-008's allowlist), as the catalogue
stored it: the Bastion does not sanitize it again, and Angular's sanitizer, which binds it on the application's page (H-2327), does not run
for the text. Dormant: the page's policy runs no script without the page's nonce and no handler, and Trusted Types hold, so markup
the server's allowlist let through would show, not run; the text is hidden in a browser that runs the application. What makes it real: a
flaw in the main installation's allowlist together with a way past the page's policy; a tightened allowlist reaches the catalogue only when
the builder renders the document again.

### H-2336 · The sitemap lists every public package for anyone in one fetch

Stage: the sitemap (R-BAS-122, W-35's D3). Subject: the company's public packages and, with a public remote, the dependency footprint of its
builds. The catalogue's search and the pages already enumerate what is public; the sitemap lists it in one file of up to 50,000 addresses,
and a search engine makes it findable by a web search. Live by the owner's answer that public remotes are part of the catalogue: a public
npmjs.com or Docker Hub remote lists everything internal builds pulled. The only mitigation is not to make such a remote public; the manual says so
([What becomes public](../manual/bastion/web-interface.md#what-becomes-public), W-35's P12), and so does the help of the switch **Web
interface** (`bastion.help.gui`: "a remote's page lists what your builds fetched through it").

### H-2337 · A page a crawler reads costs the Bastion its reads, and a crawler that ignores robots.txt reaches the package API

Stage: the pages' head and text and the class `gui` (R-BAS-121, R-BAS-117, W-35's D9, D12). Subject: the availability of a Bastion. A page's
head and text read two or three documents of the catalogue per request and keep nothing per address
([Q-BAS-410](../spec/bastion.md#q-bas-410--a-pages-head-and-text-are-written-per-request-without-a-cache)); the sitemap is built once per
revision. A crawler spread over many addresses is bounded by the class per address and `server.max_in_flight` alone (H-2326). A crawler that
ignores `robots.txt` and `nofollow` follows a version's download links into the package API, where it is an anonymous client under the miss
limits and the anonymous ceiling (R-BAS-094): it can make the main installation fill what the Bastion does not hold yet. Live against the
Bastion's CPU for the first; dormant for the second while the anonymous limits hold.

### H-2439 · With Hide repositories the pages name no repository, but the data a browser reads keep each version's holders, and every command names a key

Stage: the switch Hide repositories at the Bastion (R-BAS-131, W-40's P2,
[Q-BAS-504](../spec/bastion.md#q-bas-504--hide-repositories-hides-every-repository-a-visitor-reads-and-keeps-the-key-a-client-needs)).
Subject: an operator who switches it on to keep the company's repository layout (which repositories exist, which are remotes or virtual,
what each is called) from visitors. The pages, the crawler's text and the sitemap name no repository, and the data's list of
repositories, their indexes, a repository's class and description and a remote's upstream are gone at once. What stays readable to
anyone who reads the data below `/ui/data/v1/` instead of the page: a version's document lists its holders with their keys and classes
(the shared views' rules read them to pick a command), a single repository's data answer its name and format, and every command, set-up
snippet and download address carries the project's and the repository's key, since the Bastion mirrors the main installation's address
space (Q-BAS-17). A visitor who wants the layout learns the keys and classes of every repository that holds a public version. Live
whenever the switch is on: it hides the presentation, not the facts. What would close it: documents without the holders' classes and a
command order that needs none (W-40's D14 option (b), rejected for forking the views per mode), and client addresses without a
repository's key, which need a binding per host the owner has not asked for.

### H-2440 · A disabled Bastion that ignores the disable serves what it holds

Stage: the disable (R-BAS-133). Subject: a Bastion that was taken over, or that runs a release without the disable. The main installation
refuses its forwards, checks and catalogue reads and cuts its forwards in flight, but the bytes of its cache and its stored catalogue are
its own: it can serve them on to anyone who reaches it. Live for every disabled Bastion whose replicas do not confirm (the state reads
`disableUnconfirmed`). What holds: nothing new leaves the main installation for it. What would close it: an act on its deployment (scale it
to zero, take its ingress or its DNS away), which the main installation cannot do.

### H-2441 · A disable reaches a Bastion only over its connection

Stage: the disable (R-BAS-133). Subject: a Bastion cut off from the main installation when it is disabled. It is unreachable already
(R-BAS-027): it serves its cache for `answers.period` plus `grace_period` (5 m and 15 m by default) and then nothing, and applies the disable
at its first handshake, before it serves a request through the main installation, which refuses those anyway. Live during an outage of the
link; the state reads `disableUnconfirmed` meanwhile. What would close it: nothing on the main installation's side; an act on the Bastion's
deployment.

*Narrowed on 2026-12-30:* one replica that was cut off before the disable counts as unconfirmed, also where the others confirmed, and no
age ends that ([Q-BAS-78241](../spec/bastion.md#q-bas-78241--an-unconfirmed-disable-does-not-end-by-age)). The page then says **Disable not
confirmed** until the replica confirms or says goodbye, until its deployment runs its full number without it, or until the registration is
enabled; a replica that arrives ends it for none. Only the bound of 256 names per registration can take such a row, once more names than
that were reported since ([H-5256](#h-5256--a-cut-off-replica-leaves-the-page-after-7-days-where-the-wanted-number-is-not-known)).

### H-2479 · A writer of the cache store can put back an older stored configuration

Stage: the stored configuration (R-BAS-093, Q-BAS-327; `LoadStored` of [holder.go](../../internal/bastion/settings/holder.go), the record's
signature in [store.go](../../internal/bastion/cache/store.go) and [sign.go](../../internal/bastion/cache/sign.go)). Subject: the figures,
exempt networks and switches of a replica that restarts while the main installation cannot be reached. Live with the bucket backend and
with a volume that outlives a restart. The signature covers the domain, the fixed name and the configuration, not a time or the revision
last applied, so a copy kept from before an administrator's change (a disable, tighter figures, the web interface off, a narrowed exempt
network) verifies when it is put back; a replica that restarts during an outage applies it until its first handshake, where
[H-2442](#h-2442--a-replica-restarted-during-an-outage-without-its-stored-configuration-does-not-know-it-was-disabled) applies the
built-in one. Confirmed by the security pass on 2026-11-30, signed and sealed alike. The public catalogue's state record is built the same
way (not tested). What makes it real: a writer of the bucket or the volume without the signing key (the store's operator, a leaked bucket
credential), and an outage at a restart.

### H-2442 · A replica restarted during an outage without its stored configuration does not know it was disabled

Stage: the stored configuration (R-BAS-093, R-BAS-133), the extension of
[H-2285](#h-2285--a-replica-restarted-during-an-outage-without-its-stored-configuration-applies-the-built-in-one). Subject: a replica
restarted while it cannot reach the main installation and without the configuration its cache backend keeps (a new volume, a lost bucket
object). It applies the built-in configuration, which is not disabled, and serves its cache for its grace period until its first
handshake. Live only with both an outage and a lost stored configuration. What would close it: a built-in configuration that is disabled,
which would keep every new Bastion from serving before its first handshake.

### H-2443 · A disabled Bastion's token still answers the handshake, the feed and the download intake

Stage: the main installation's refusal (R-BAS-133, Q-BAS-513). Subject: the holder of a disabled registration's token, the Bastion or
whoever took it. They read the feed's IDs (token and principal IDs, qualified repository names), learn their configuration and can report
download events and usage for the registration until the token is revoked. Live by design: the line stays open so that the Bastion confirms
and learns the enable. What closes it: revoking the token, which a disable deliberately does not do. Forwards, checks and catalogue reads
that go on for three minutes, more than five minutes after the disable, open the sign `switched_off` (R-BAS-9350); each one is counted in
`quader_bastion_refused_requests_total{reason="disabled"}`.

### H-2444 · A soft disable has no time bound

Stage: the soft disable (R-BAS-133). Subject: a slow download running through a softly disabled Bastion. It runs until it ends; the state
reads `disabling` with the requests still running. Live for every soft disable while a long download runs. What would close it: the hard
disable, which cuts it, or a bound after which soft turns hard, which the owner's words do not ask for.

### H-2408 · The Bastion's class ignores demand

Stage: the malware mark of the Bastion's web interface ([api-and-ui.md](../spec/api-and-ui.md) R-UI-258,
[malware-scanning.md](../spec/malware-scanning.md) R-MAL-042). Subject: a visitor who reads from the mark's colour how current a check of a
public artifact is. The main installation classes a check by its scan pressure: the signatures' age plus the demand since the check plus a
request (R-MAL-037). The catalogue keeps neither the class nor the downloads (Q-MAL-133, Q-BAS-358), so the Bastion classes by the
signatures' dates and the bounds alone ([Q-MAL-138](../spec/malware-scanning.md#q-mal-138--a-bastion-classes-a-check-by-the-dates-of-the-signatures-alone)):
a much-downloaded artifact whose check the main installation calls due reads "under older signatures" at the Bastion, and the part that
decides a unit's word is the main installation's choice, made with demand. Live by design for every public artifact that is downloaded. The
mark never says more than the dates show: "Checked" and "No malware found" are the main installation's verdict either way, and the details
name the set then and today with their dates. Every list's row and a generic file's page carry their check and are classed like a
version's page (Q-MAL-133). What would close it: the main installation's class in each version's state, which changes every public version's state at every new
set and carries a trace of demand to the Bastion (W-36's B.15, option b).

### H-2356 · The anonymous ceiling is a share per replica without Valkey, and requests in flight pass its hour

Stage: R-BAS-094, Q-BAS-445 (package E9a, built: `guard.Ceiling`). Subject: the requests all anonymous callers of a Bastion cause at the main
installation. Live on every Bastion without Valkey, and on every Bastion for the hour's figure. Without Valkey each replica holds the
ceiling divided by `bastion.replicas` (Q-BAS-34): two replicas allow the figure together while the load is spread over both, a replica that
takes the whole load allows half, and with autoscaling `bastion.replicas` is the maximum, so a Bastion running fewer replicas than its
maximum allows that share of the figure; routing by path (R-BAS-033) concentrates a path's requests on one replica. While Valkey is
unavailable a replica falls back to its share as well. The hour is read before a request and counted after its second's bucket admitted it,
so requests decided at the same instant may each pass a full hour: at most the requests in flight on behalf of anonymous callers, the
anonymous slots (16 by default), beyond the figure. What makes it real: an operator who sizes the ceiling from the main installation's
capacity and runs several replicas without Valkey errs toward less, never toward more, except for the in-flight overshoot. Valkey closes
the first; the second is the cost of counting without a script (the Bastion's Valkey user runs none).
*Narrowed on 2026-11-28 (R-BAS-137, as H-2449):* a Bastion's own Valkey is a documented setup, each replica's status carries `sharedState`, and the card says under **Now** whose the limits are, and warns when the Valkey is unreachable or refused as the main installation's. Open: without Valkey the ceiling is still a share per replica; the in-flight overshoot of the hour stays with Valkey too.

*Kept on 2026-12-02 by the development agent (decision #56, as H-2449):* Valkey stays optional for a Bastion (the owner, 2026-11-28), so no
chart rule requires it.

### H-2360 · Without Valkey the throughput's replicas hold their shares as bastion.replicas says

Stage: R-BAS-097, Q-BAS-456 (package E10, built: `shared.Bytes`). Subject: the bytes a Bastion reads from the main installation and the
object store. Live on every Bastion without Valkey, and for a slice in which Valkey becomes unavailable. Without Valkey each replica counts
its own slices and takes `bytesPerSecond ÷ bastion.replicas`: two replicas read 2 × 100 MB/s = 200 MB/s together at the default while both
carry load, a replica that carries all of it reads at half the figure, and with autoscaling `bastion.replicas` is the maximum, so a Bastion
running fewer replicas reads below the figure, never above it. While Valkey cannot be used a replica claims its share in memory in addition
to what it already claimed of the same slice in Valkey: during the slice of the failure, at most its share more than the figure [derived].
What makes it real: an operator who sizes the figure to the link and runs several replicas without Valkey errs toward less, except for the
slice of a failure. Valkey closes it, as for the anonymous ceiling (H-2356).
*Narrowed on 2026-11-28 (R-BAS-137, as H-2449):* a Bastion's own Valkey is a documented setup, each replica's status carries `sharedState`, and the card says under **Now** whose the limits are, and warns when the Valkey is unreachable or refused as the main installation's. Open: without Valkey the shares still hold per replica, and the slice of a Valkey failure still allows a share more.

*Kept on 2026-12-02 by the development agent (decision #56, as H-2449):* Valkey stays optional for a Bastion (the owner, 2026-11-28), so no
chart rule requires it.

### H-2361 · The throughput's hourly volume is checked when a miss is admitted, not while it reads

Stage: R-BAS-097, Q-BAS-459 (package E10, built). Subject: the hourly volume per class (`bytesPerHour`), unlimited by default, so dormant
until an administrator sets one. A miss is refused once its class's sliding hour reached the figure; a transfer that runs is never refused,
and its bytes are added to the hour as it reserves its next chunk and at its end. The transfers in flight when the hour fills pass the figure
by what they still read: at most the class's transfers in flight times their sizes, for the anonymous class its 16 slots and the direct reads
of the handovers they started, each up to `max_object_bytes` (2 GiB by default) [derived]. Misses admitted at the same instant may each pass
the check, as the anonymous ceiling's hour does (H-2356). What makes it real: an administrator who sets an hourly volume as a hard budget of
the link; the per-second figure is the bound that holds at every moment.

### H-2366 · A declared Bastion token does not expire

Stage: R-BAS-127, [Q-BAS-466](../spec/bastion.md#q-bas-466--the-declared-token-does-not-expire-its-lifetime-is-its-declarations). Subject:
the token a registration's configuration declares. Live wherever `bastions.declared` is used. An issued Bastion token always expires, so a
token nobody renews ends by itself; the declared one ends only when its Secret holds another value or the declaration is removed, and
nothing at either side reminds anyone to rotate it (the Bastion's metric of the remaining lifetime is `+Inf`). What makes it real: a value
copied out of the Secret (a backup of the namespace, a support bundle, a laptop) stays a working Bastion credential for as long as nobody
changes the Secret. What it can do is still only what a Bastion token can (R-BAS-005), from the networks of the registration's `egress` for
anything a caller's address decides (R-BAS-017). Rotating the Secret on a schedule of the operator's closes it for each rotation; the card's
**Last used** shows whether a copy is used beside the Bastion.

### H-2367 · With `migrations.mode: disabled` a restored installation holds the restore point's declared token until `quader migrate` runs

Stage: R-BAS-127, R-HA-054, [backup-and-restore.md](../spec/backup-and-restore.md). Subject: a registration the configuration declares, after
a restore. The restore Job applies no declaration: the registration, its mark and its declared token are the restore point's, and the
journal's replay revokes a declared token a rotation revoked after that point. Only `quader migrate` stores the Secret's current value
([declared.go](../../internal/bastionmain/declared.go)), and it makes the Secret's value the valid declared token whatever revoked it
(Q-BAS-468). Dormant under
`migrations.mode: hook`, the default: the migration Job is a `pre-install,pre-upgrade` hook, and the chart refuses every replica while
`restore.enabled` or the post-restore is set, so after either kind of restore the migration runs with the values in force before a replica
serves. Live with `migrations.mode: disabled` (R-HA-019) between the replicas' start and the operator's `quader migrate up`: a restore of the
same release needs no schema step, so the pods are ready at once; until the run the Bastion holding the current value is refused, and a
value the Secret held at the restore point but replaced since is accepted unless its rotation's revocation reached the journal (H-37). What
closes it: running `quader migrate up` before the replicas, as the hook does.

### H-2445 · A repository's readers learn the names and addresses of the Bastions that distribute it

Stage: R-BAS-134, the repository document's member `bastions` in every view ([repositories-and-proxy.md](../spec/repositories-and-proxy.md)
R-REPO-004, Q-REPO-491). Subject: the names of Bastion registrations and the base URLs of their deployments. Live since W-41's B1 wherever a
repository is distributed through a Bastion. Every caller who reads the repository, its consumer view and the lists included, reads each
distributing Bastion's name, whether it is disabled, and the base URLs its deployments reported within the last 24 hours that are entries
of `server.additional_base_urls`. The base URLs are the Bastion's public addresses, which its users are meant to use; what is new is that a
reader on the intranet learns which registration serves which repository, and that a registration is disabled. What makes it real: a
reader of a public repository who should not know the names an administrator gave the Bastions; no secret, network or token is in it. The
owner asked for it ("Es muss für die Viewer von Repos … direkt ersichtlich sein, ob das Repo zusätzlich auch über einen Bastion (per
Tooltip auch welcher Bastion) verteilt wird"), so it is not closed; an administrator who minds names a registration for its users. Since
W-41's D1 every screen that shows the repository's level shows it in the tooltip of the distribution mark ([api-and-ui.md](../spec/api-and-ui.md)
R-UI-271), and since W-41's D2 **Set up client** and every command panel offer each address as a place to install from; a well-known
repository's item of the admin area carries the same member, for the readers of `repositories:read-config` only.

### H-2482 · A caller with a credential fills a remote through a Bastion as at the main installation

Stage: the populate check of a forward ([bastion.md](../spec/bastion.md) Q-BAS-531, R-AUTHZ-008). Subject: the upstream's allowance of a
remote repository a Bastion distributes (Docker Hub's pull limit, a vendor's rate limit), the stored bytes and the scanner's work of
each fill. Live by the owner's decision of 2026-12-01: whoever may fill a remote at the main installation may fill it through a Bastion
that accepts his credential, at the same figures (the signed-in limits of the Bastion and of the remote); only the anonymous caller is
kept from it. What makes it real: a token that leaves its holder's hands, or a holder who asks for many names that are not stored,
against an upstream with a small allowance; every caller of that remote, the internal ones too, then gets what the remote already holds
and an error for the rest until the allowance is back. The owner's own Docker Hub account has no pull limit by its plan (his statement,
not verified here). Revoking the token ends it at the Bastion within one poll of the revocation feed.

### H-2449 · Without Valkey every limit and block counts per replica

Stage: R-BAS-034 to R-BAS-037 with the state of `local` (the chart without `valkey`). Subject: the per-address limits, the
failed-authentication timeout and the block list, so how fast a flood or a guesser is stopped on every replica. Live in every installation
without Valkey, and while its Valkey is unavailable or refused. Each replica keeps its own buckets, failure counts and blocks at the
configured value divided by `bastion.replicas`
([Q-BAS-34](../spec/bastion.md#q-bas-34--without-valkey-budgets-divide-by-the-charts-replica-count)), so the total stays near the configured
figure; but a block or a timeout one replica sets does not hold at the others until each has counted enough itself. What makes it real: a
flood or a guesser against several replicas and no Valkey; in the test of 2026-11-27 one replica set the failed-authentication timeout after
20 failures while the other had not. Configuring Valkey closes it; this page does not require it.
*Narrowed on 2026-11-28 (R-BAS-137):* the setup is visible: each replica's status carries `sharedState`, and the card says under
**Now** that each replica has its own limits, or warns when the Valkey is unreachable or refused as the main installation's. *Since
2026-12-30* **Now** shows the highest of one replica and never a sum, and **Replicas** what each holds alone, its share of the throughput
included. A deployment scaled by hand above `bastion.replicas` admits more than the configured figure in total; the card and its folded
head say so 10 minutes later (R-BAS-137, Q-BAS-115930), and nothing prevents it.

*Kept on 2026-12-02 by the development agent (decision #56):* Valkey stays optional for a Bastion (the owner, 2026-11-28), so no chart rule
requires it.

### H-5256 · A cut-off replica leaves the page after 7 days where the wanted number is not known

Stage: the replicas of the Bastions card and its line for fewer replicas than the minimum (R-BAS-133, R-UI-240). Subject: an
administrator's sight of a replica that lost the main installation and may still serve at the edge with an older configuration. A silent
replica is warned of for 7 days after it was last heard; then its row goes, and only the reported minimum can say that one is missing. Three
cases are not covered:

- **An autoscaled deployment that runs at or above its minimum.** A cut-off replica above the minimum leaves the page after the 7 days,
  because the main installation does not know what the autoscaler wants.
- **A deployment of which no replica is heard.** Nobody reports a minimum, so its silent replicas are warned of for 7 days, and then only
  **Contact lost** speaks, where it was the registration's only deployment.
- **A deployment that a replica joins while none left.** A scale-up, or the replacement of a pod that went without a goodbye, is taken
  for the successor of the silent replica heard last
  ([Q-BAS-78240](../spec/bastion.md#q-bas-78240--the-main-installation-says-which-replica-runs-is-silent-or-is-an-earlier-one)): a cut-off
  replica then stands among the earlier ones, without its warning, for as long as more replicas arrived than left since it was last heard.

A disable is not ended by any of this: the row of a replica that has not confirmed it stays while the registration is disabled, no
replica that arrives stands for it, and the state reads `disableUnconfirmed`. What is left there: a deployment that runs its full
number without the replica calls it an earlier one, which is so while a new pod runs beside an old one, in a rollout or for the 5
minutes a killed pod still counts as running, and where two clusters answer under one base URL; more than 256 replica names since
then push the oldest row out; and a confirmation is the Bastion's word, so one that was taken over can confirm and serve on
([H-2440](#h-2440--a-disabled-bastion-that-ignores-the-disable-serves-what-it-holds)). Live for every Bastion with autoscaling and
for every registration with two deployments; a Bastion with a fixed number of which one replica is heard is covered for the first
two cases. The minimum is the Bastion's word like every figure of its status
([H-2282](#h-2282--the-usage-and-the-state-a-bastion-reports-are-its-word)). What makes it real: a network fault between one pod and
the main installation that the cluster does not see, left alone for a week. The first contact of every replica stays in the audit
log (`bastion.contact`).

### H-2451 · The mark refuses a mistaken Valkey, not an operator who means it

Stage: the mark of R-BAS-136. Subject: the path between a Bastion and the main installation's Valkey. A filtering proxy that hides
`quader:installation:v1`, or a patched binary, passes the mark; the fence is the main installation's ingress policy. Dormant in the owner's
cluster: a Bastion pod labelled `gnp/egress-any` passes that fence through the cluster's own default policy, and the Bastion carries no such
label (verified on 2026-11-28). What makes it real: that label in the Bastion's `podLabels`, or an operator who builds the path on purpose.

### H-2452 · A Valkey the main installation has not marked yet is used until its first mark

Stage: the mark of R-BAS-136. Subject: a fresh Valkey before the main installation's first connection, or one whose main installation was
away for longer than the mark's 24 h. Live in that window: the Bastion writes its keys there until its first probe after the mark (5 s by
default), then refuses. What it wrote expires by its TTLs (a block at most 720 h) and is read by nobody: another prefix, and another ACL
user where the server has users. What makes it real: a Bastion configured with the main installation's Valkey before that installation
first starts.

### H-2453 · The Bastion's Valkey grows with the addresses of a flood

Stage: the Bastion's own Valkey (R-BAS-034, Q-BAS-533). Subject: its memory under a flood of distinct addresses. Each address costs a
handful of keys under 200 bytes (the request and miss limiters, the refusal counters, a block and its level) and, while it is blocked, one
entry of about 100 bytes in the set that counts the blocks (R-BAS-037), which has no bound of its own, so 100,000 addresses within a
window take about 50 to 100 MB [derived]. The guided-traffic valkey-operator sets no `maxmemory` (its resource has no field for it), so the
data pods grow to their container limit; an OOM kill fails over, and while both data pods are gone the replicas count per replica (H-2449).
Live for every Bastion with Valkey from that operator. What makes it real: a flood from many addresses, an IPv6 range for example, against
data pods with a small limit. The manual's example gives them 256 MiB.

### H-2454 · A registration's figures are divided equally, whatever each deployment's demand

Stage: the count of a registration's live deployments (R-BAS-138, Q-BAS-540). Subject: the capacity a registration's figures give its
busy deployment. Every deployment heard within 3 minutes counts the same, so an idle deployment's share stays unused while the busy one
refuses at its own; an administrator who raises the figure for the busy one raises the idle one's too. Live for every registration with
more than one deployment. What makes it real: a pair whose load is lopsided, a main site and a
standby, for example.

### H-2480 · A stolen Bastion token counts as one more deployment through another base URL of the main installation

Stage: the count of live deployments (`BastionLiveDeployments` of [bastion_contact.sql](../../internal/meta/postgres/queries/bastion_contact.sql),
R-BAS-138). Subject: the anonymous ceiling, the slots and the throughput of a registration's real deployments. Live for a registration that
lists no network, as a new one does. A deployment is a distinct base URL of the main installation among the contacts of the last 3 minutes.
Once the registration lists the networks its Bastion connects from, a contact from any other address is shown on the card, with its
address, and counts neither as a deployment (Q-BAS-15531) nor as a replica
([Q-BAS-152060](../spec/bastion.md#q-bas-152060--a-contact-from-outside-the-listed-networks-is-shown-as-unlisted-and-counts-as-no-replica));
while it lists none, a holder of the token who handshakes by another base URL than the real deployment's adds a deployment, and the real
one's figures are divided by one more. Bounded by the number of base URLs the holder reaches. What closes it is the list, which the card
asks for while it is empty. What makes it real: a stolen Bastion token
([H-386](../spec/bastion.md#h-386--whoever-holds-the-bastion-token-can-test-credentials-name-client-addresses-and-add-download-events)),
and a main installation with more than one base URL. Where networks are listed, a call from any other address opens the sign `address`
(R-BAS-9350); where none is, nothing tells it.

### H-2455 · For about one feed poll after a deployment joins, the registration's figures may be passed by its share

Stage: the join of R-BAS-138 and the feed's `settings` entry (R-BAS-015). Subject: the main installation's capacity behind the
registration. The joining deployment takes its share at its first handshake; the others keep the larger share until the feed's entry makes
them handshake again, one feed poll and one handshake later (about 3 s at the defaults [derived]). Within that window the deployments
together may admit up to one share above each figure. Live for every join. What makes it real: a flood that reaches both deployments in
the seconds a second deployment starts; a feed the others cannot read (an outage) keeps the window open until their next scheduled
handshake. The bound of the sign `over_limits` (R-BAS-9350) is twice the figure, so a join opens none.

### H-2456 · A caller that uses two deployments gets each one's flood figures and budgets, and a block holds where it was set

Stage: the division of R-BAS-138, which leaves the flood figures (R-BAS-035 to R-BAS-037), the subjects' budgets (R-BAS-096) and the blocks
to each deployment (Q-BAS-541). Subject: the deployments of a registration and the main installation behind them. A caller that reaches
both deployments gets each one's request and miss figures and each one's budget, so up to twice each; a block or a failed-authentication
timeout set at one deployment does not hold at the other. The anonymous ceiling, the slots and the throughput still bound what both cause
at the main installation together. Live for every registration with more than one deployment. What makes it real: a caller that can reach
both addresses, as a client of the internet usually can, and spreads its requests over them.

### H-3648 · A xorb served during its file's fill leaves before the file is verified

Component: the Bastion's Xet read (R-BAS-021, R-BAS-054,
[Q-BAS-572](../spec/bastion.md#q-bas-572--a-xorb-leaves-the-bastion-unverified-and-without-a-withheld-tail)). Subject: the integrity of the
bytes a Hugging Face client receives. A xorb read from a running fill, or from a body the cache did not take, is synthesized from bytes
whose SHA-256 is checked only when the fill ends; there is no withheld tail. A transfer changed between the main installation and the
Bastion (a fault, or someone inside the TLS connection) reaches hf_xet, which checks no hash of Quader's synthesized xorbs
([formats/huggingface.md](../spec/formats/huggingface.md#h-3517--a-hf_xet-that-checks-hashes-on-download-refuses-quaders-synthesized-xorbs)
H-3517); the fill then fails and drops the entry, so the next reader is served the right bytes. A xorb read
from the kept file is verified segment by segment (R-BAS-032). Live for the first reader of every Xet-read file
through a Bastion. What makes it real: a corrupted or altered transfer on the connection to the main installation, which TLS (R-BAS-030)
makes unlikely; the client's own check of the downloaded file's SHA-256 against the commit's listing, where it makes one, catches it.

### H-3649 · A Xet-read file above the Bastion's largest object is read from the main installation for every xorb

Component: the Bastion's cache of a Hugging Face file (R-BAS-021, R-BAS-054). Subject: the load a large model puts on the main installation,
not who reads. The Bastion keeps a file only up to `bastion.cache.max_object_bytes`; a larger one is passed through for every reader, by
plain HTTP or xorb by xorb. The defaults stay by the owner's decision
([Q-BAS-575](../spec/bastion.md#q-bas-575--a-bastion-keeps-a-hugging-face-file-above-2-gib-only-when-its-operator-sizes-the-cache-for-it)),
and the chart's values and the manual's Bastion sizing say what to raise. What stays:

| Case | With the defaults (2 GiB) | Sized for the models |
|---|---|---|
| A shard of 2 to 50 GB, read by plain HTTP | Passed through for every reader | Kept |
| A file above `huggingface.xet_read_threshold` (50 GB), read by Xet | Passed through xorb by xorb for every reader | Kept, with `max_object_bytes` above 50 GB |

A file kept from a plain `GET` answers its `HEAD` with both Xet signals and `X-Linked-Etag` and `X-Linked-Size`, since the main installation's `200` carries them
([formats/huggingface.md](../spec/formats/huggingface.md#q-hf-132--a-files-get-carries-the-xet-signals-of-its-head) Q-HF-132). Live for
every file above 2 GiB read through a Bastion with the defaults. What makes it real: large models read through a Bastion by many readers.

### H-5259 · A Bastion that was taken over and keeps to its configuration looks like a healthy one

Stage: the signs of R-BAS-9350. Subject: the content the registration distributes and the callers' credentials that pass through the Bastion.
Live for every Bastion. The signs name what no release does; a taken-over Bastion that asks only for what its callers may read, at the pace it
is allowed, does nothing of the kind, and what it reads or changes in the answers that pass through its memory is not seen at the main
installation. What it does not reach: writes, other registrations, and what neither its callers nor the anonymous caller may read. What holds:
the caller's own rights on every forward (R-BAS-012), the disable, the token's end. What would close it: nothing at the main installation; a
client that verifies signatures notices changed content. What makes it real: a compromise of the Bastion's pod.

### H-5260 · A Bastion token used in a Bastion's way from elsewhere opens no sign while no network is listed

Stage: the signs of R-BAS-9350. Subject: the rights of
[H-386](../spec/bastion.md#h-386--whoever-holds-the-bastion-token-can-test-credentials-name-client-addresses-and-add-download-events). Live
for a registration that lists no networks, as a new one does. A holder of the token who introduces itself like a replica is a replica to the
main installation; the card shows its name and address. What it does not reach: what H-386 names as out of reach. What holds: the list of the
replicas on the card, and the networks once listed: a call from elsewhere then opens the sign `address`. What would close it: a proof of the pod beside the token. What makes it real: a leaked Secret
of the Bastion's namespace.

### H-5261 · What a Bastion does towards others is not seen at the main installation

Stage: the signs of R-BAS-9350. Subject: the network the Bastion stands in, and the object store it reads directly. Live for every Bastion.
The main installation sees the calls it gets itself. What it does not reach: the main installation's own content beyond the rights above. What
holds: the network policy of the Bastion's chart, the monitoring of its cluster. What would close it: nothing at the main installation. What
makes it real: a compromise of the Bastion's pod.

### H-5297 · Below twice its limits and a reserve a Bastion goes unnoticed, and requests with a credential and direct reads from the object store are not measured

Stage: the signs `over_limits` and `over_throughput` of R-BAS-9350. Subject: the network between the Bastion and the main installation, and
the object store's egress. Live for every Bastion. The bound stands at twice the figure and a reserve (32 slots, 1 GiB for each slot, 1,000
requests), because a rollout and a restart pass the figure itself; with a small figure the reserve is most of the bound. Requests are counted
only where they carry no credential: one that carries a credential, whatever the main installation makes of it, and a request for a registry
token count with their bytes and their time in flight alone. Of the calls of the Bastion interface only the check about the anonymous caller
is counted. A direct read (R-BAS-074) is a forward whose bytes are not counted.
What it does not reach: what a caller may read. What holds: the caller's own limits at the main installation (each forward is its caller's
request there) and the installation's own. What would close it: a cap at the main installation, not chosen
([H-2289](#h-2289--a-bastion-that-was-taken-over-ignores-its-throughput-cap)). What makes it real: a Bastion that does not run its own code.

### H-5298 · An attack through a Bastion and one by the Bastion look the same

Stage: the signs `names_walked`, `credentials_tried` and `over_throughput` of R-BAS-9350. Subject: the names of repositories, the callers'
credentials and the bytes sent. Live for every Bastion. The main installation sees the forward, not who caused it; the client address a
Bastion names is its own word. So these signs say that something passes through and never whose act it is
([Q-BAS-182400](../spec/bastion.md#q-bas-182400--an-attack-that-passes-through-a-bastion-is-a-kind-of-its-own)). A pace below the bounds, a
credential that is valid, and a link that opens nothing are not counted. What it does not reach: what the caller's own rights do not reach; a
name that is not distributed answers as one that does not exist. What holds: the flood limits and blocks at the Bastion (R-BAS-035 to
R-BAS-037), the failed-credential throttle at the main installation. What would close it: nothing at the main installation. What makes it
real: a client that searches, or a Bastion that does not run its own code.

### H-5267 · A Bastion reports a read of metadata alone that it answers from a counted entry as a download

Stage: the documents a Bastion keeps (R-BAS-023) and the downloads it reports (R-BAS-059). Subject: the download statistics, the
last download and the event `artifact.downloaded` of the main installation, not who reads. A caller who reads metadata alone is
asked of the main installation at every read. Where the main installation answers the Bastion's own condition with `304`, the
Bastion answers with the shared entry's bytes, and an entry whose fill was counted reports that answer as a download; the three then
name a caller who may not download. Live with a Bastion in front, for a document that counts as a download, the manifest of an
image's or a model's tag. No byte beyond the document that caller may read is served, and no limit or verdict is passed. What holds:
the main installation counts none of its own answers to such a caller
([Q-AUTHZ-42960](../spec/authorization.md#q-authz-42960--a-download-is-counted-for-a-caller-who-may-download-the-item)), and a
caller's own copy is reported only where that caller's own answer was counted. A `304` names no count (R-BAS-059), so the Bastion
cannot tell this caller from one who may download. What would close it: a statement about the caller on a `304`. What makes it real:
an entry filled by a caller who may pull, and a token that holds `content:metadata-read` alone.
