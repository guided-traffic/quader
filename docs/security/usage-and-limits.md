# Download limits and usage: what bounds a caller, and what the overview knows about it

Perspective: how much one caller can take from Quader and from the upstreams behind its remote repositories, who can change that,
what the usage overview records about people and addresses, and where the bounds stop. The mechanisms are specified on
[spec/usage-and-limits.md](../spec/usage-and-limits.md) (walk item W-26, the owner's decisions of 2026-11-19) and
[identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-045 and R-AUTH-046 (technical tokens, a
repository's service accounts). All of it is built but [a Bastion as a place](#a-bastion-as-a-place), specified on 2026-11-26: the technical tokens and a repository's service accounts (the code is described
on [tokens-and-credentials.md](tokens-and-credentials.md) and [permissions.md](permissions.md#account-grants)), the accounting, the
enforcement, the usage store and the screens ([developer/usage-and-limits.md](../developer/usage-and-limits.md)). Where the code
differs from what the specification promises, the gap is named below. What was built before on the same paths is on
[api-edge.md](api-edge.md) (the request classes of R-API-016) and [endpoints-and-exposure.md](endpoints-and-exposure.md) (the
endpoint's class).

## What the limits protect, and what they do not

| They protect | How | They do not |
|---|---|---|
| The installation's capacity against one caller | request figures per second and per hour; bytes per second paced, bytes per hour and day refused before a download; parallel transfers (each layer of an image and each package of an install is one), whose waiting holds at most a quarter of an endpoint's request slots, and one subject's at most half of them, so that a caller at its figure or without one cannot make a replica shed another caller's requests ([R-LIM-024](../spec/usage-and-limits.md#r-lim-024--parallel-transfers)); per subject and place ([R-LIM-004](../spec/usage-and-limits.md#r-lim-004--the-figures)) | protect a replica's CPU and memory: that is `max_in_flight` and the memory guard of stage 4 ([R-ARCH-005](../spec/architecture.md#r-arch-005--http-listeners-routing-and-middleware-chain)) |
| The upstream's quota (Docker Hub's pull limit, a partner registry's rate) against all callers of one kind together | the ceilings of a remote for all anonymous and all signed-in callers ([R-LIM-015](../spec/usage-and-limits.md#r-lim-015--the-ceilings-of-a-remote-repository)), of which a remote of Docker Hub without an account starts with the anonymous one, and the upstream figures of each caller, checked before an exchange at step 9a of R-REPO-025 | bound mirror passes and other system work, which have their own bounds (R-REPO-052 to R-REPO-055); a probe's background download is the one system work a ceiling counts: it starts only while the caller and the ceiling of its class have room, and its own exchanges and uncached bytes count in that ceiling and not in the caller's budget, also when they carry it past the ceiling once started (R-LIM-015, R-LIM-037, H-2263) |
| Names that are hidden from a caller | refused requests per hour and the block ([R-LIM-008](../spec/usage-and-limits.md#r-lim-008--a-refused-request), [R-LIM-025](../spec/usage-and-limits.md#r-lim-025--the-block-after-refused-requests)) | decide what a caller may read: the decision point does, before and independently of every figure |

A stored file counts as a transfer whichever route answers it, at the main installation and at a Bastion
([R-LIM-007](../spec/usage-and-limits.md#r-lim-007--a-transfer)).

A limit never grants: a rule can only change how much of what the decision point admits a caller gets. A caller over a limit is
refused with 429 or slowed; it is never given a 403 or a 404 by a limit, so a limit leaks nothing about what exists.

## Whose budget a request spends

| Stage | What decides the subject | What it trusts |
|---|---|---|
| 6, authentication | the principal and the credential; a failed credential is anonymous | the token store and caches of R-AUTH-023 |
| 7, the limits stage | the subject of [R-LIM-001](../spec/usage-and-limits.md#r-lim-001--the-subject-a-request-is-charged-to): a user with all its sessions and personal tokens, a technical token, a CI project, an anonymous address prefix | for an anonymous subject, the client address of R-ARCH-006 |
| `/v2/_token` | the token service's own authentication of its credential; the request is then taken for that caller, in the endpoint's class and the request figures, and refused when one is spent ([R-LIM-003](../spec/usage-and-limits.md#r-lim-003--a-failed-credential-the-registrys-token-service-and-the-bastion)) | the same token store |

- A wrong or revoked token spends its client address's budget, never the budget of the token's owner.
- A registry token spends the budget of the Quader token it was issued for.
- A download through the UI (a `GET` or `HEAD` of the content route) spends the session user's budget, under the same figures, pacing,
  parallel transfers and block as the repository's `/files/` (R-LIM-005).
- What a copy fetches out of a remote spends the budget of who asked for the copy, a large one that runs as a job on a `worker` included
  ([Q-STOR-15190](../spec/storage.md#q-stor-15190--what-a-copys-job-fetches-is-charged-to-who-asked-for-the-copy)).
- A request forwarded by a Bastion with a caller's credential spends that caller's budget; an anonymous one spends the forwarded
  client address, which the main installation reads only from the Bastions it trusts (R-BAS-017).
- A download ahead of a client (specified on 2026-11-23, not built, [remote-curation.md](remote-curation.md)): one version that a person starts, and the
  examination a person's request for an allow starts, spend that person's budget and the ceiling of the person's class; a probe's
  background download spends no budget, only the remote's ceiling of its caller's class (R-LIM-037); a bulk of a holder of `manage` is
  system work and spends no budget
  ([H-1725](remote-curation.md#h-1725--a-holder-of-manage-can-make-quader-fetch-up-to-a-bulks-bound-without-a-ceiling)).

## Trust in the client address

The budget of an anonymous caller is as good as the client address (R-ARCH-006). With `server.trusted_proxies` too wide, a client
names its own address in the forwarded header and picks a fresh budget per request; with it empty behind an edge proxy, every
anonymous caller is the proxy's address and shares one budget, and one abusive caller blocks them all (H-1012). An IPv6 caller is one
subject per `/64`, so a host cannot dodge its budget by rotating within its own prefix; a provider that hands out `/48`s gives a
caller 65,536 budgets (H-1007).

## Lock-out by refused requests

The block of [R-LIM-025](../spec/usage-and-limits.md#r-lim-025--the-block-after-refused-requests) holds one budget key: a subject at
one place. Its cases:

| Who sends the refused requests | What is blocked | What is not |
|---|---|---|
| A caller with a valid token that probes for hidden names | that token's subject (its user, its technical token, its CI project) at the place | every other subject |
| An attacker who sends wrong or revoked tokens from a victim's NAT address | the NAT address's anonymous subject: requests without a credential and with failed credentials from it | every colleague behind the NAT who presents a valid credential: their requests are charged to their own subjects |
| An attacker who probes without a credential | the address's anonymous subject | — |
| A caller that keeps sending past its request figure | nothing: a `429` `rate_limited` is no refused request ([Q-LIM-58](../spec/usage-and-limits.md#q-lim-58--a-429-of-a-request-figure-is-not-a-refused-request), the owner's decision) | every subject, the caller's own included; a request the block refuses counts nothing either, so the block does not lengthen itself |

A refused request fills no request window ([Q-LIM-57](../spec/usage-and-limits.md#q-lim-57--the-request-windows-are-decided-and-counted-in-one-step-by-a-script-in-the-round-trip-of-stage-7)):
a caller that keeps sending gets its figure's rate and nothing more, for as long as it sends, and is never blocked for it. What that
costs the installation is one round trip to Valkey at stage 7 per refused request, the same as a request the block would refuse; a
client whose many connections overflow its burst at once (several installs behind one NAT address) is not shut out for the block's
time.

What remains is H-1010: anonymous colleagues behind the same address (readers of a `public` repository who use no credential) are
blocked for the block's time, repeatably. The failed-credential throttle of R-AUTH-038 is a separate mechanism with its own
exemption of recently validated tokens and is unchanged.

## An anonymous caller on a public remote

A remote repository whose artifacts are `public` with `cacheFillAction: read` lets a request without a credential fill its cache.
Per case:

| Mode | Stage | Subject | What bounds it | Live or dormant |
|---|---|---|---|---|
| `audit` (switched to by an administrator) | 7 | the address prefix | nothing: no request limit, nothing on bytes, upstream requests or parallel transfers; everything is recorded as would-have-been-limited ([R-LIM-026](../spec/usage-and-limits.md#r-lim-026--audit-and-enforce), [Q-LIM-4](../spec/usage-and-limits.md#q-lim-4--in-audit-nothing-on-a-protocol-path-is-refused-or-slowed-the-package-classes-of-r-api-016-included)) | dormant in the default state; live from an administrator's switch to `audit` (H-1015) |
| `enforce` (the default) | 7 | the address prefix | the profile Anonymous: 50 per second with a burst of 2,500, 180,000 per hour, what the rate admits; a request refused there counts in no window and is no refused request of the address | live |
| `enforce` | step 9a of R-REPO-025 | the address prefix and the remote's anonymous ceiling | 3,000 upstream requests and 20 GB from the upstream per hour per address, paced at 50 MB/s; the ceiling for all anonymous callers together: 380 upstream requests an hour on a remote of Docker Hub without an account ([Q-LIM-17251](../spec/usage-and-limits.md#q-lim-17251--a-docker-hub-remote-without-an-account-starts-with-an-anonymous-ceiling)), unset on every other remote ([Q-LIM-16](../spec/usage-and-limits.md#q-lim-16--a-ceiling-is-a-remote-repositorys-for-the-two-upstream-figures-and-none-is-set-by-default)) | live; on another remote the installation's upstream quota is bounded only once a ceiling is set (H-1007), on Docker Hub's as far as requests stand for pulls (H-2263) |
| `enforce` | `edge.ServeItem` | the address prefix | 30 GB from the cache per hour, 200 GB a day from the cache and the upstream together, 64 parallel transfers, paced at 100 MB/s per address | live; many addresses together are bounded by the replicas' capacity only (H-1007) |
| both | the usage store | the address prefix | the per-replica buffer is bounded (100,000 keys, then an overflow row), the Valkey keys expire within 48 hours | Valkey eviction is H-1008 |

An instance starts in `enforce`. What makes the `audit` row real: an administrator switches to `audit` on an installation that
publishes a public remote to the internet; the switch's dialog says in one sentence that nothing is refused or slowed there
afterwards ([R-UI-182](../spec/api-and-ui.md#r-ui-182--the-mode-switch)).

## Who can raise a limit

| Change | Who | Bound |
|---|---|---|
| Profiles, the instance's rules, the mode, the block time, a project's maximum | `limits:write`: the role `admin` only ([R-AUTHZ-040](../spec/authorization.md#r-authz-040--capabilities-for-download-limits-and-usage)) | none: the instance administrator decides (owner, decision 14) |
| A rule at a project or one of its repositories | an Owner of the project | per figure the larger of the instance's value for the same caller and the project's maximum; clamped again at every evaluation, so a lowered maximum binds stored rules at once ([R-LIM-016](../spec/usage-and-limits.md#r-lim-016--who-may-set-what-and-the-projects-maximum)) |
| A remote's ceilings | an Owner, `repositories:write-config`, `limits:write` | a ceiling only narrows |
| Lift a block | `limits:write`; an Owner for the places of its project | — |

An Owner cannot raise a limit for its project above both the instance's value and its maximum, cannot limit the installation's
administrators (they are decided at the instance only), and cannot see or change rules of other projects. A project and its repositories
hold at most 1,000 rules, since every replica keeps all rules in memory
([Q-LIM-661](../spec/usage-and-limits.md#q-lim-661--a-project-and-its-repositories-hold-at-most-1000-rules)). A `security-admin` and an
`auditor` read limits and usage and change nothing.

Whom an Owner may name in a new rule: any user and group, an address, every caller of a kind; a technical token or a CI project only
where the project knows it, because the rule's answer names the token's account and the CI project's path. Known are the tokens of the
project's own accounts and the callers its repositories saw in the last 30 days; everything else, unknown tokens and issuers included,
answers one 404 (`whoToCreate` in [limits_api.go](../../internal/api/v1/limits_api.go),
`TestR_LIM_032_AnOwnersRuleNamesOnlyCallersItsProjectKnows`).

What an Owner learns outside its project: nothing, and what lies outside answers the same whether it exists or not. The functions are in
[usage_api.go](../../internal/api/v1/usage_api.go) and [limits_api.go](../../internal/api/v1/limits_api.go), the tests in
[usage_owner_test.go](../../internal/api/v1/usage_owner_test.go) and
[explain_owner_test.go](../../test/integration/limits/explain_owner_test.go).

| An Owner asks for | It gets | Everything else |
|---|---|---|
| The explanation of a user, a technical token or a CI project (R-LIM-035), which reads roles, groups and the CI project's path | itself, and a subject that used the project's repositories in the last 24 hours (`ownerSeesSubject`) | one 404 |
| A subject's usage detail (R-LIM-034) | itself, and a subject of any kind the project's usage of the last 30 days shows (`ownerOpensSubject`) | one 404 |
| The blocks of a place (R-LIM-033) | the places of its project; the right is decided before the place is looked up (`blockPlaceKeys`) | one 403 |
| The usage list's state `blocked` (R-LIM-034) | a block at a place the subject's usage in the project was counted at, the instance's budget included (`blockedUntil`) | the row carries no mark |
| The profiles (R-LIM-031) | key, name, description, figures | how many rules use one and who wrote it are `null` (`profileRep`) |

## Personal data in the usage store

| Data | Where | How long | Who reads it |
|---|---|---|---|
| A user's consumption, with the personal token's ID per row | five-minute and hourly rows | 25 hours and 30 days | `usage:read` (administrator, security administrator, auditor), the Owner of the project for its repositories' rows and for the rows its virtual repositories took from a well-known repository of `upstream` (`via_repository_id`, Q-LIM-63: only requests through the project's own virtual repositories, never another project's callers of the central repository), the user itself |
| An anonymous caller's address (an IPv4 address, an IPv6 `/64`) | the same rows, `limit_block` | 25 hours, 30 days | the same; a project Owner sees the addresses of its repositories' anonymous callers (H-1011) |
| Sums per day, repository and kind of caller, no person | `usage_daily_summary` | 400 days by default | the same readers |

A deleted user's rows are erased by the daily task within one day ([R-LIM-028](../spec/usage-and-limits.md#r-lim-028--writing-the-usage-store-erasure-and-addresses));
the metrics carry no person (R-OPS-007); the request log carries the subject as it carries the principal and the address today.

## Technical tokens

A technical token's rights are its service account's; its budget is its own. A repository's service account holds actions on its
repository only, is administered by the project's Owners, moves with its repository and is deleted with it; it cannot be named in a
policy, a group, a role binding or a project membership ([R-AUTHZ-039](../spec/authorization.md#r-authz-039--the-actions-of-a-repositorys-service-account)).
Its tokens follow the Owner's token bounds (never non-expiring, no administrator scope, no system item). Rotation and a new secret
keep the token's budget subject, so a leaked secret that is revoked and replaced keeps its system's limit; the leaked secret itself
is dead. A deleted token's rules go with the daily task `limits-cleanup`; a new token never inherits them, since a rule names the
token's ID ([Q-LIM-49](../spec/usage-and-limits.md#q-lim-49--a-deleted-technical-tokens-rules-and-blocks-go-with-the-daily-task-its-usage-stays)).
A registry token issued for a technical token's secret spends the technical token's budget, on the token request and on every
registry request after it (tested on the request path: `TestR_LIM_001_ARegistryTokenOfATechnicalTokenIsChargedToTheTechnicalToken`). Built: the subject is the technical token's ID, which the authentication stage hands on as `Credential.TechnicalTokenID`
([principal.go](../../internal/httpserver/caller/principal.go)); a rotation's successor and a new secret carry the same ID
([rotate.go](../../internal/auth/token/rotate.go), [technical.go](../../internal/auth/token/technical.go)). The tokens of a repository's
accounts are revoked when the repository is marked `deleting` ([permissions.md](permissions.md#account-grants)).

## The precision that remains

While Valkey is reachable, a fixed window admits at most its limit, a rolling interval at most twice, plus the remainder of the
downloads admitted before a byte budget was reached and one second of unflushed bytes
([R-LIM-018](../spec/usage-and-limits.md#r-lim-018--windows-and-their-precision-across-replicas)). While it is not, each replica
counts its share from zero (H-1005).

## A Bastion as a place

The owner's decisions of 2026-11-26 (W-34; [spec/usage-and-limits.md](../spec/usage-and-limits.md#a-bastion-as-a-place) R-LIM-043 to
R-LIM-046, [spec/bastion.md](../spec/bastion.md) R-BAS-096), built by E8 and E9b
([developer/bastion-limits.md](../developer/bastion-limits.md)): each Bastion is a place of the rules, and what it serves, its hits
included, is counted against the caller's budget at that place, in the Bastion's memory or its Valkey
([internal/bastion/budget](../../internal/bastion/budget/budget.go)). What changes for this page's perspective:

- **Two budgets.** A forward of a Bastion is charged at the main installation as before and at the Bastion as well; neither replaces the
  other, so a taken-over Bastion that ignores its own budgets still meets the main installation's for everything it forwards.
- **The Bastion decides a budget with the main installation's words.** The subject key and the applying rules of a signed-in caller come
  with the check answer and the marking (Q-LIM-302); a caller in several groups is named the group rules that give its figures, and the
  Bastion charges their most generous figures, the same the main installation computes ([Q-BAS-555](../spec/bastion.md#q-bas-555--a-caller-in-several-groups-is-charged-at-a-bastion-the-figures-the-main-installation-computes)). A rule created or deleted at the place and a member added to a group reach the
  Bastion's charge at once: the feed drops the answers that name the rules the change displaces, or the member's, and the next request
  asks again ([Q-BAS-553](../spec/bastion.md#q-bas-553--a-rule-created-or-deleted-at-a-bastions-place-and-a-joined-group-stale-the-answers-at-once));
  a rule's new figures come with the handshake, and a group rule's also drop the answers that name a group rule of the place, whose
  callers may take a figure from another of their groups now (Q-BAS-555).
- **A block at the main installation ends a Bastion's hits.** Hits are charged nowhere at the main installation (R-LIM-001), but the answers
  that let a Bastion serve them are renewed only for a signed-in subject that is neither blocked nor at a request figure: the check
  answers such a subject `throttled` and the conditional request is refused `429`, so its hits end within `bastion.answers.period`
  ([Q-BAS-554](../spec/bastion.md#q-bas-554--the-check-renews-nothing-for-a-blocked-or-limited-subject)). An anonymous address's block
  does not reach a Bastion's shared anonymous answers; there the Bastion's own budgets and block by address hold it.
- **Audit at a Bastion is not "nothing refused".** The budgets of its place stop refusing; its flood protection, the anonymous ceiling, the
  slots and the throughput hold (Q-LIM-309), unlike the instance's Audit (H-1015).
- **Personal data.** A Bastion's usage rows hold addresses and subjects like the main installation's (R-LIM-028) and are deleted with them;
  its blocks' addresses are kept with the replica's contact ([security/bastion.md](bastion.md#h-2283--the-main-installation-keeps-the-addresses-of-a-bastions-blocks)).

## What this does not cover

The gaps of a Bastion's budgets (W-34) are recorded on this page, each with the package whose mechanism has it: H-2286, H-2287,
H-2369 and H-5302; those of a Bastion's other mechanisms are on [bastion.md](bastion.md#what-this-does-not-cover).

The gaps of the spec page whose mechanisms this page describes:

- [H-1005](../spec/usage-and-limits.md#h-1005--counters-lost-in-a-valkey-outage-or-failover-give-a-subject-up-to-one-more-window-of-every-budget): counters lost in a Valkey outage or failover give a subject up to one more window of every budget.
- [H-1006](../spec/usage-and-limits.md#h-1006--a-download-admitted-before-its-budget-was-used-up-runs-to-its-end): a download admitted before its budget was used up runs to its end.
- [H-1007](../spec/usage-and-limits.md#h-1007--many-addresses-are-many-anonymous-budgets): many addresses are many anonymous budgets.
- [H-1008](../spec/usage-and-limits.md#h-1008--the-limits-keys-in-valkey-grow-with-the-addresses-that-call-and-can-evict-other-keys): the limits' keys in Valkey grow with the addresses that call and can evict other keys.
- [H-5303](../spec/usage-and-limits.md#h-5303--a-document-is-bounded-by-the-request-figures-alone): a document is bounded by the request figures alone.

### H-1010 · Anonymous callers behind one address are blocked by refused requests another caller sends from it

Component: the block of [R-LIM-025](../spec/usage-and-limits.md#r-lim-025--the-block-after-refused-requests). Subject: readers of
`public` repositories without a credential behind a shared address (a NAT, a CI fleet, a proxy). Dormant in `audit`; live in
`enforce`. What makes it real: anyone behind the same address sends `refusedPerHour` wrong tokens (300 an hour with the profile
Anonymous), or as many anonymous requests for names the address may not read; every anonymous request from the address is then
refused for the block time, again after each block. Requests past the address's request figure do not block it: a `429` is no
refused request ([Q-LIM-58](../spec/usage-and-limits.md#q-lim-58--a-429-of-a-request-figure-is-not-a-refused-request)), so they
only hold the address's anonymous callers to the figure's rate together. Callers with a valid credential are not affected.

### H-1011 · A project Owner reads the addresses of the anonymous callers of its repositories

Component: the usage overview's project scope ([R-LIM-029](../spec/usage-and-limits.md#r-lim-029--who-sees-which-usage),
[Q-LIM-21](../spec/usage-and-limits.md#q-lim-21--a-project-owner-sees-the-addresses-of-the-anonymous-callers-of-its-repositories),
decided by the owner on 2026-11-19). Subject: every person who reads a project's `public` repositories without a credential. Live. What makes it real: an
Owner who is not entitled by the installation's data protection rules to see visitors' addresses reads them for 30 days, and can
export them as CSV.

### H-1012 · The budget of an anonymous caller is as good as the client address

Component: the anonymous subject of [R-LIM-002](../spec/usage-and-limits.md#r-lim-002--the-address-of-an-anonymous-subject) on
the client address of R-ARCH-006. Subject: every anonymous budget and block. Live. What makes it real: a
`server.trusted_proxies` that trusts a network the client controls lets it choose an address per request and never meet a budget or
a block; an empty one behind an edge proxy makes every anonymous caller the proxy's address, so one caller's consumption or block
is everyone's.

### H-1015 · While the mode is Audit an instance has no request limit on its protocol paths

Component: stage 7 on the protocol paths (`/api/<format>/…`, `/files/…`, `/v2/…`) in the mode of
[R-LIM-026](../spec/usage-and-limits.md#r-lim-026--audit-and-enforce), by the owner's [Q-LIM-4](../spec/usage-and-limits.md#q-lim-4--in-audit-nothing-on-a-protocol-path-is-refused-or-slowed-the-package-classes-of-r-api-016-included) (b)
of 2026-11-19: in `audit` no profile figure, no ceiling, no share of an endpoint's request slots, no block and no class of R-API-016 refuses or slows there (`package_write`
holds in `enforce` only). Subject: every caller of a protocol path, above all every remote repository whose artifacts are `public`
on an endpoint the internet reaches. Dormant in the default state, `enforce`; live from the moment an administrator switches to
`audit`. What makes it real: a caller without a credential makes such a remote fetch from its upstream as many artifacts as it asks
for, unbounded, spending the installation's upstream quota (Docker Hub's pull limit) and storage, and a client with a token sends
reads and publishes at any rate, until an administrator switches back to `enforce`. The plan's finding F-155 is open in `audit` by
the owner's decision. The limits of the management API (R-API-016's `read`, `write`, `anonymous`), of the sign-in (R-AUTH-038) and
of the token endpoints are not modes of the download limits and hold in both.

### H-1014 · In Audit mode a block set before the switch stays in Valkey until it expires, unenforced

Component: the block of [R-LIM-025](../spec/usage-and-limits.md#r-lim-025--the-block-after-refused-requests). Subject: every budget
key blocked in `enforce` shortly before an administrator switched to `audit`. Dormant: stage 7 in `audit` records the marker as
`would_limit` and refuses nothing (R-LIM-026), and the overview shows the block as active until its end. What makes it real: a switch
back to `enforce` within the block time refuses the key again for the rest of it, without a new refused request.

### H-5099 · The steps of an upload have no figure of their own

Component: the class `package_write`, which counts a push by its manifest, a model by its commit, its preuploads, its LFS batches and its
card's check, and a Maven file without its checksums
([Q-LIM-34980](../spec/usage-and-limits.md#q-lim-34980--the-route-says-that-it-is-a-step-of-an-upload-not-the-path)),
and the upload figures, which are Later. Subject: a caller with `deploy` on an OCI, Ollama, Hugging Face or Maven repository. Live. The steps
of an upload are bounded by the caller's request figures, by its share of a replica's spool (`storage.spool.max_principal_percent`), by
the bytes its open sessions stage (`storage.uploads.max_staged_bytes`), and by a project's storage quota where one is set. A step that
carries no bytes of a file is bounded in the request alone: a Maven document is read to 4 MiB and not kept, and a caller's checksum files
that wait for their file are at most 10,000 in a repository. How often such a request comes is held by the request figures, and by nothing for
an administrator, whose figures are unlimited. A blob that an OCI or Ollama upload ends, mounts or links is stored and readable by its
digest before a manifest names it. What makes it real: an installation that wants a caller's uploads held tighter than its downloads; a
rule with smaller request figures holds both.

### H-2286 · Without Valkey a Bastion's budgets hold per replica, and a restart forgets them

Stage: R-BAS-096 (package E9b). Subject: every budget key at a Bastion's place. Live since E9b (2026-11-26), on a Bastion without
Valkey. Each
replica counts its share of every figure (the rule of R-ARCH-034), so a caller spread over the replicas by the Service gets its whole budget,
and a caller pinned to one replica its share only; a replica's restart starts its counters empty (the counterpart of H-1005). A replica's
memory holds at most 100,000 counters (`maxLocalCounters` in [bytes.go](../../internal/bastion/shared/bytes.go)), about ten per subject that
moves bytes; a flood from more addresses than that empties them, and every subject starts its windows again. With Valkey the counters are
shared and survive a replica, not Valkey's loss.
*Narrowed on 2026-11-28 (R-BAS-137, as H-2449):* a Bastion's own Valkey is a documented setup, each replica's status carries `sharedState`, and the card says under **Now** whose the limits are, and warns when the Valkey is unreachable or refused as the main installation's. Open: without Valkey every budget still holds per replica and a restart still forgets it.

*Kept on 2026-12-02 by the development agent (decision #56, as H-2449):* Valkey stays optional for a Bastion (the owner, 2026-11-28), so no
chart rule requires it.

### H-2287 · Many addresses are many anonymous budgets at a Bastion too

Stage: R-BAS-096 (package E9b), the anonymous subject by address. Subject: everything an anonymous caller can read through a Bastion. Live
since E9b (2026-11-26), as [H-1007](../spec/usage-and-limits.md#h-1007--many-addresses-are-many-anonymous-budgets) is at the main installation: a
caller with many IPv4 addresses or IPv6 `/64` prefixes gets a budget per prefix. What bounds them together: the anonymous ceiling for what
reaches the main installation (R-BAS-094), the throughput's anonymous share for what crosses the link (R-BAS-097), and for hits nothing but
the replicas' `max_in_flight` and the network (the Bastion's own H-382).

*Kept on 2026-12-02 by the development agent (decision #60):* bounding many addresses together is flood defence, which belongs to the coarse
limit at the ingress (R-BAS-038) and the network in front, as H-1007 does at the main installation; the anonymous ceiling and the
throughput's anonymous share already bound what reaches the main installation, and the Bastion keeps its smallest footprint.

### H-2369 · A Bastion charges a caller it does not know yet only after the main installation's answer

Stage: R-BAS-096, Q-BAS-470 and Q-BAS-471 (package E9b; `learnSubject` in [budget.go](../../internal/bastion/engine/budget.go),
`budget.SubjectOf`). Subject: a caller with a token the Bastion holds no answer for, and a caller the main installation names no limits for.
Live since E9b, in Enforce. A token's first request within the answer period (`bastion.answers.period`, 5 minutes by default) is counted when
the main installation's answer names its subject and is refused by none of the request figures; a download it starts is checked before its
first byte. A caller whose answer names no key and rule (a registration the main installation's index does not hold yet, a replica without
the limits' index) is charged by the users' kind rule under `user:<principal ID>`, so a technical token or a CI project is charged and
reported as a user meanwhile. What makes it real: a client that presents a new token for each command (a signed-in registry client takes a
registry token per pull, R-BAS-052) passes the first request of each command past the request figures; the flood protection per address
and the main installation's own budget for every forward hold it (two budgets, Q-LIM-306).

*Kept on 2026-12-02 by the development agent (decision #61):* it rests on the owner's two budgets (Q-LIM-306, decided by him on 2026-11-26):
the main installation's budget holds every forward, the first request of a token the Bastion does not know yet included.

### H-5302 · A document from a Bastion's cache is bounded by the request figures alone

Stage: R-BAS-096 with R-LIM-007 (`serveSource` in [serve.go](../../internal/bastion/engine/serve.go) checks only a transfer before it
starts, and only an admitted transfer is paced). Subject: the bytes one address or one subject takes from a Bastion's cache as documents.
Live on every Bastion in Enforce. A document (an index, a package document, a database of ClamAV) counts in `cachedBytesPerHour` and
`bytesPerDay` and is neither refused nor slowed by them
([Q-LIM-6](../spec/usage-and-limits.md#q-lim-6--documents-count-their-bytes-only-content-downloads-are-checked-before-they-start-slowed-and-counted-as-parallel)):
the request figures bound it. In the profiles "Bastion: anonymous" and "Bastion: signed-in" the hour is what the rate admits
([Q-LIM-60490](../spec/usage-and-limits.md#q-lim-60490--the-hour-of-a-bastion-profile-is-what-its-rate-admits-in-an-hour-and-the-anonymous-burst-is-the-flood-protections)),
so the bound is 50 documents a second for an address and 200 for a subject, whatever their size. Read at that rate, documents of more than
167 kB and 222 kB each pass the profiles' 30 GB and 160 GB of cached bytes an hour [derived]. Each read costs the replica one read of its
cache. What else holds: the flood protection's figure of the address (R-BAS-035), the replica's `server.max_in_flight`,
`bastion.cache.max_object_bytes` for one document, and the network in front
([H-382](../spec/bastion.md#h-382--a-volumetric-attack-on-bandwidth-is-not-absorbed-by-the-bastion)). What makes it real: large documents in
the cache that are read at the rate. A lower `requestsPerSecond` of the profile bounds it; a byte check for documents would close it, and
Q-LIM-6 declined that because it breaks a resolution in the middle of an install.
