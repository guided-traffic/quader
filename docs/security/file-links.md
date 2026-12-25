# Links to one stored file: a credential in a path

Status: built on 2026-12-01 at the main installation ([storage.md](../spec/storage.md) R-STOR-112, R-STOR-113,
[authorization.md](../spec/authorization.md) R-AUTHZ-044, [api-and-ui.md](../spec/api-and-ui.md) R-API-088) and at a Bastion
([bastion.md](../spec/bastion.md) R-BAS-139); bound to its creator on 2026-12-09 (Q-STOR-644 to Q-STOR-647).

The perspective of this page is what changes when a file is opened by whoever holds an address: what the address is, what it opens and
under which ceilings, what keeps it out of other hands, and what a holder, a guesser and a taken-over component can do.

## What a link is and opens

| Fact | Where it holds |
|---|---|
| A token of the type `lnk` in the format of every token: 256 random bits, 232 after the public hint, a CRC-32 that a scanner and a Bastion check offline ([identity-and-authentication.md](../spec/identity-and-authentication.md) R-AUTH-022) | [format.go](../../internal/auth/token/format.go) |
| The database knows it by its SHA-256 and keeps it sealed by the key ring, so its creator is shown it again ([Q-STOR-535](../spec/storage.md#q-stor-535--a-link-is-stored-sealed-and-shown-again)) | [filelinks.go](../../internal/filelinks/filelinks.go), column `file_link.sealed_secret` registered with `internal/secrets` |
| Only a person in a session with a recent sign-in makes one; every token, a CI token included, is `403 session_required` before anything is read ([Q-STOR-644](../spec/storage.md#q-stor-644--only-a-person-makes-a-link-through-a-session-with-a-recent-sign-in)) | [file_links_api.go](../../internal/api/v1/file_links_api.go) `linkSession`, `x-quader-recent-auth` of `createFileLink` |
| Only its creator is shown it again, in a session with a recent sign-in and the creation's rights now ([Q-STOR-646](../spec/storage.md#q-stor-646--a-link-is-shown-again-to-its-creator-only)); the list and the read have no member for it, so only the creation's and the reveal's answers hold it and stay uncompressed against a guess from their length ([Q-API-576](../spec/api-and-ui.md#q-api-576--the-list-and-the-read-of-links-answer-a-schema-without-the-link)) | [file_links_api.go](../../internal/api/v1/file_links_api.go) `RevealFileLink`, [pg.go](../../internal/filelinks/pg.go) `Sealed`, `FileLink` and `RevealedFileLink` of [openapi.yaml](../../api/openapi.yaml) |
| It opens only while its creator is an active user whose own decision allows `deploy` on the file's path, decided at every request; a creator who is not a user, or unknown, opens nothing ([Q-STOR-645](../spec/storage.md#q-stor-645--a-link-opens-only-while-its-creator-may-deploy-to-its-path)) | [auth/link.go](../../internal/auth/link.go) `linkCreator`, [authz/link.go](../../internal/authz/link.go) `creatorMayDeploy` |
| It is a credential of its route's path only: in `Authorization` it is an unknown token, refused without a lookup | [validate.go](../../internal/auth/token/validate.go) |
| On the route, the stage reads the link and nothing else: `Authorization`, the session cookie, the API-key header and a client certificate are ignored, valid or not | [link.go](../../internal/auth/link.go) `byLink` |
| The link subject reads the artifact at one path of one local repository; no listing, no description, no other path, no write, no fill | [authz/link.go](../../internal/authz/link.go) |
| Every ceiling that binds a caller binds it: the endpoint's `auth.token_types` and exposure, a Bastion's distribution, the patterns, the format's serve-time check, the malware gate, the vulnerability block, the signature gate, the limits | [rawfiles/link.go](../../internal/api/rawfiles/link.go) `serveLink`, which calls the `Stat` of every download |
| A revoke and the delete of the file end it at their commit on every replica (no cache), and both are journaled for a restore and a Bastion's feed | [pg.go](../../internal/filelinks/pg.go), [items/delete.go](../../internal/items/delete.go), [feed.go](../../internal/bastionmain/feed.go) |
| A Bastion that distributes the file's repository serves it at its own address: it checks the link's form offline, keeps the answer and the bytes under the link's SHA-256 and drops them at the feed's `token` entry of the revoke or the delete | [linkflow.go](../../internal/bastion/engine/linkflow.go) (R-BAS-139) |

## The cases

| Channel | What holds it |
|---|---|
| Guessing | 2²³² values. A value that fails the checksum is refused without a statement; a well-formed wrong one costs one indexed statement and counts as a failed credential of the address (`auth.credential_failures`, R-AUTH-038): after the limit the address is answered `429` without a lookup, except for a link that opened its file within the marker's window (H-2490) |
| A leak | Whoever finds a link hands it in at `POST /api/v1/tokens/revoke`, where secret scanners hand in tokens; it is revoked at the commit and the event names the reason `leaked` with the finder's address ([Q-STOR-541](../spec/storage.md#q-stor-541--a-leaked-link-is-handed-in-where-a-leaked-token-is)) |
| Existence oracles | One answer for every refusal: the `404 not_found` of a missing resource with the route's headers and the `instance` `/files/-/` ([Q-STOR-537](../spec/storage.md#q-stor-537--every-refusal-of-a-link-is-one-answer)). The address names no project and no repository, so the timing of an unknown repository key (H-155) does not reach it. An unknown, a revoked and a deleted file's link cost the same one statement; a refusal after a live link costs more (H-2489) |
| `Referer` | `Referrer-Policy: no-referrer` on every answer; the file is an attachment under the sandbox policy, so no page at the address loads anything |
| Shared caches and search engines | `Cache-Control: private, no-store` and `X-Robots-Tag: noindex` on every answer, the refusals included, at the main installation and at a Bastion |
| A Bastion | Every refusal is the main installation's, byte for byte, never a challenge; a malformed link costs no request and counts nothing, a well-formed one that opens nothing is a failed authentication (R-BAS-036). Its cache is keyed by the link's SHA-256: only that link's own answers reach the entry, and nothing it keeps or reports (Valkey, the cache store, a download event) holds the link |
| Request logs, spans, audit details | The scrubber redacts `qdr_lnk_…` in a path as every token and keeps the hint ([redact.go](../../internal/observability/redact.go)); a download's audit actor is the link by its ID and hint ([R-OPS-016](../spec/operations-and-observability.md)) |
| Ingress access logs | Quader does not control them (H-2488) |
| Browser history, shell history, chat | The link is a bearer for its life (H-2487) |
| Redirect to the object store | `/files/` hands a client no signed link; a handover per blob goes to a Bastion only and carries the object's link, never the file's |
| The malware and signature gates | A file a gate refuses or waits for is the one refusal: through a link a file behind a strict gate is not available until its check passed |
| A token, a CI job, a narrow token | Makes no link and is shown none: a leaked or short-lived credential mints no permanent public one (R-AUTH-027) |
| Another publisher of the repository | Lists and revokes every link of the files it may deploy to, and is shown none of them again: one credential no longer collects every publisher's links |
| A creator removed from the project, a group or a policy, disabled or deleted | The link opens nothing from the next request on, the one refusal; it is listed `creatorWithoutAccess` and opens again when the access returns ([Q-STOR-647](../spec/storage.md#q-stor-647--a-link-whose-creator-lost-access-stays-and-comes-back-with-the-access)); a Bastion's kept answer lags (H-2878) |
| A taken-over Bastion | It sees the links that pass through it and can mint none: no key that makes links leaves the main installation ([Q-STOR-533](../spec/storage.md#q-stor-533--a-link-is-a-token-in-the-path-of-a-route-of-its-own-not-a-signed-address)) |
| A holder of the database and the key ring | Reads every live link, as every stored secret ([Q-STOR-535](../spec/storage.md#q-stor-535--a-link-is-stored-sealed-and-shown-again)) |

```
 GET /files/-/qdr_lnk_…/x.msi
   │ stage: checksum ──bad──▶ link subject without a file, failure counted
   │        endpoint accepts lnk? ──no──▶ the same
   │        address throttled and the link not marked recently? ──yes──▶ 429, no lookup
   │        one statement by SHA-256 ──unknown/revoked/gone──▶ the same, failure counted
   │        its creator in the principal cache ──none/unknown──▶ the same, failure counted
   ├─ route: name is the file's? ──no──▶ 404
   ├─ decision: exposure, distribution, the link's one file ──no──▶ 404
   │           its creator an active user who may deploy there ──no──▶ 404
   ├─ Stat: patterns, the item, the format, the gates ──no──▶ 404
   └─ limits, then 200 with the link's headers
```

## What this does not cover

- [H-385](../spec/bastion.md#h-385--a-withdrawal-the-feed-does-not-carry-reaches-the-bastion-within-the-artifact-revalidation-period): a
  link's revoke and its file's delete are in the feed; what else changes a file (an overwrite) reaches a Bastion's kept copy within its
  revalidation.

### H-2487 · A link is a bearer credential for as long as it lives

Component: the link route (R-STOR-113). Subject: every holder of a link. Live for every link. Whoever obtains the link downloads the file,
from any address, until it is revoked or the file is deleted: a browser's history, a shell's history, a chat, a ticket or a forwarded mail
keep it, and nothing binds it to a person or a client. There is no expiry ([Q-STOR-539](../spec/storage.md#q-stor-539--not-there-expiry-folders-versions-a-budget-a-landing-page)).
What makes it real: a link sent where others read. The publisher's lever is the revoke, which ends it at its commit.

### H-2488 · An ingress access log keeps the link in the clear

Component: the ingress in front of the main installation (and of a Bastion once it serves links). Subject: every link that passes it. Live
unless the operator configured the ingress not to log paths. Quader redacts the link in its own logs, spans and audit details; an access log
of an HAProxy or nginx ingress records the request line as received. Whoever reads those logs downloads the files. What makes it real: logs
shipped to a system with readers who may not read the files.

### H-2489 · A holder of a live link learns from the timing of a refusal that its file is held

Component: `serveLink` (R-STOR-113). Subject: a holder of a live link. Live. Every refusal is the same answer, and a link that opens nothing
(unknown, revoked, its file gone, or a wrong name after it) costs the one lookup by its hash. A live link whose file the patterns, the format
or a gate refuse costs the file's lookup and the gates' work besides, so its holder can tell "my link is live and its file is held" from "my
link opens nothing" by the time of the answer. He learns only that his own link is live, which a successful download would tell him later.
What makes it real: a holder who must not learn that a publisher's file is held by a gate (a malware find).

### H-2490 · A link not used recently from an address in the failed-credential timeout is refused

Component: the throttle of R-AUTH-038 on the link route. Subject: every holder behind a shared address. Live, narrowed on 2026-12-01
([Q-STOR-542](../spec/storage.md#q-stor-542--a-link-that-opened-its-file-recently-passes-a-throttled-address)). Once an address passed
`auth.rate_limit.failures_per_address` failed credentials in a minute (300 by default; wrong links and wrong tokens alike), a link from it
is looked up only if it opened its file within `auth.rate_limit.recent_token_window` (10 minutes by default) on any replica; every other
link answers `429` for the rest of the window, and without Valkey the marker is not kept. What makes it real: many people behind one NAT,
one of whom guesses, and a link none of them used in the last ten minutes.

### H-2498 · The publisher sees how often a link was used, not by whom

Component: the downloads' count of the links (R-STOR-113). Subject: the publisher. Live. The list shows a link's downloads and its last use,
counted per replica and written every 30 seconds; a replica that ends without its flush loses its last count, and a Bastion's downloads from
its cache arrive with its batches of download events, which it drops when its buffer is full (R-BAS-039, R-BAS-139). Who downloaded is in the audit's
downloads (with `audit.record_downloads`) and the request log, by client address, which only an auditor and an operator read. What makes it
real: a publisher who must know whether a link leaked; he revokes and creates a new one. A download that leaves out the file's first byte,
or one the client cuts, counts as no use ([H-5064](audit.md#h-5064--a-download-that-leaves-out-the-first-byte-or-is-cut-writes-no-download-event)).

### H-2502 · A Bastion that cannot reach the main installation serves a link revoked meanwhile until its grace ends

Component: the Bastion's answers (R-BAS-139, R-BAS-027). Subject: a link revoked, or its file deleted, while a Bastion cannot poll the
feed. Live while the Bastion is cut off. The revoke ends the link at the main installation at its commit, but the `token` entry reaches a
Bastion only with its next feed poll; a Bastion cut off from the main installation keeps serving the link from its cache for as long as a
token's answer would be served, at most `bastion.answers.grace_period` (15 minutes by default) past the answer's period. What makes it
real: a link revoked because it leaked while the Bastion is cut off; the operator who must end it at once stops the Bastion's replicas.

### H-2877 · A link opens every later version of its file written in place while its creator may deploy

Component: the link's item ([Q-STOR-536](../spec/storage.md#q-stor-536--a-link-follows-its-item-and-a-delete-ends-it)). Subject: a link to
a file that is overwritten in place. Live for every link of a repository that allows an overwrite. A link opens the item it was made for,
and an overwrite keeps the item, so its holder downloads the new bytes too, also those another publisher wrote, for as long as the link's
creator may deploy to the path. That is the publisher's purpose (a stable download address); what makes it a risk: a link sent for one
release of a file that later holds something its holder must not read. The publisher's lever is the revoke, or a new path per release.

### H-2878 · A Bastion serves a link whose creator lost access until its kept answer ends

Component: the Bastion's link flow ([linkflow.go](../../internal/bastion/engine/linkflow.go), R-BAS-139, R-BAS-020). Subject: a link
served through a Bastion whose creator was removed from the project or a group, lost a policy, or was disabled. Live while the Bastion
holds the link's answer. The main installation decides the creator at every request; a Bastion serves the link from its cache while the
link's kept answer allows it and the entry is fresh, and while it cannot reach the main installation within the answer's grace. A change of
the creator's access is no feed entry that names the link, as its revoke is. A change that raises a `grants` entry drops every kept
permission answer, the link's too, so the next request asks again; one that raises a `principal` entry names the creator, which no answer
of the link carries, so the Bastion learns it only when it asks again: at most after the kept answer's period,
`bastion.answers.grace_period` (15 minutes by default) past it while the main installation is unreachable
(`TestR_BAS_139_APermissionEntryDropsAKeptLinkAnswerAndAPrincipalEntryDoesNot`):

| The creator's change | Feed entry | The link's kept answer at the Bastion |
|---|---|---|
| A policy changed or deleted, a project member removed or re-roled, a group deleted, the repository disabled or deleted | `grants` | dropped at the next feed poll |
| The creator disabled or deleted, removed from a group, a role unbound from the creator | `principal`, naming the creator | served on until the answer's period ends |

What makes it real: a publisher removed for cause whose links must stop at once; whoever ends them revokes the links, which reaches the
Bastion with the feed (H-2502 for a Bastion cut off).

### H-5025 · The links of a repository are not counted, and its list shows the newest 1,000

Component: the links' rows and their list (`Create` and `List` of [filelinks.go](../../internal/filelinks/filelinks.go), R-STOR-112,
R-API-088). Subject: whoever looks through a repository's links to revoke some. Live for every repository with more than 1,000 links. A person who may deploy creates links without a limit. Ended links are kept, and the list is cut at the newest 1,000, ended ones
included, so a live link can stand behind newer ones and not be listed. The list of one file shows it, unless that file alone has more.

What limits it: only a person in a session creates a link, never a token or a CI job; each creation is an audit event; a link ends with
its file and opens nothing while its creator may not deploy. A bound on live links would refuse a real use, a link per customer or ticket
over years. What makes it real: a publisher who creates links by the thousand before leaving; taking the right to deploy away stops them
all at once.
