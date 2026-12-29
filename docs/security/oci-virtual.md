# OCI virtual repositories

Status: built (T-16, WP9): the virtual class of the OCI format (R-OCI-027, R-OCI-028): a pull through an address that combines local and remote repositories, the
lists as unions, and a push that is executed on the deployment target. The routing of virtual repositories (patterns, claims, pin rules) is on
[repository-model.md](repository-model.md), the decision point and the token scope on [permissions.md](permissions.md) and
[tokens-and-credentials.md](tokens-and-credentials.md), the exposure rules on [endpoints-and-exposure.md](endpoints-and-exposure.md), what a remote member's
upstream can make Quader store on [oci-remote.md](oci-remote.md), and the upload sessions on [oci-uploads.md](oci-uploads.md).

A virtual repository holds nothing of its own: every answer is built from members, so on every road the question is which members take part for this caller and
which repository's rules apply. The rules are those of the repository the client addressed, the virtual one (`rq.Addressed()`), for exposure and for the scope of a
token, each read in the names of the member it decides ([Q-OCI-29060](../spec/formats/oci.md#q-oci-29060--a-rule-of-a-virtual-repository-is-read-in-the-names-of-the-member-it-decides));
the member decides the grants. The requirements are R-OCI-027 and R-OCI-028 in [spec/formats/oci.md](../spec/formats/oci.md) and R-AUTHZ-009 in
[spec/authorization.md](../spec/authorization.md); the code is [virtual.go](../../internal/formats/oci/virtual.go),
[virtual_read.go](../../internal/formats/oci/virtual_read.go) and [virtual_write.go](../../internal/formats/oci/virtual_write.go).

## Reads: which members take part

| Step | What is decided | On which repository | Where | Answer |
|---|---|---|---|---|
| 1 | `read` on the virtual repository itself (the gate), before any member is consulted | the virtual repository | the dispatcher's route-level decision | 404 as for a missing repository; 401 for an anonymous caller who cannot read every member |
| 2 | The image name and the path under the endpoint's exposure rules, then the repository's own include and exclude patterns: refused is what no member that takes part could admit. `read` is not asked again with them: on a virtual repository it is the gate of step 1, decided without image name or path (`evaluate` of [decide.go](../../internal/authz/decide.go) asks the gate and skips the read of the addressed virtual repository), so a grant's package or path patterns on the virtual repository narrow nothing; the members' own grants decide the content (step 3, Q-AUTHZ-452) | the virtual repository | `Authorize` at the top of each handler of `virtual_read.go` (`Host.Authorize`: the decision, then `Repo.Admits`) | 404 `MANIFEST_UNKNOWN`/`NAME_UNKNOWN` |
| 3 | The members that take part: the routing (the patterns of the virtual repository, of a nested one on the way and of the member, each read in the member's names; the claims and pin rules, read for the image name as the client typed it, H-5203), then the exposure rules, `read` and the right to fill per member | each member, decided as a read through the virtual repository | `Resolver.Plan` → `members` | a member the caller may not read takes no part, silently (R-AUTHZ-009 rule 2) |
| 4 | The path of the item in each member: a local member's tag or digest, a remote member's cache or upstream, the other spelling of a Docker Hub name | each member, on a request made for the member (`Request.Member`) | the handler of a direct request | a member that refuses the caller is a miss |
| 5 | Every tag and every referrer of a list, once in its member and once on the virtual repository | member, then virtual repository | `PathsAllowed` (the listing form, no audit event per entry) | the entry is not listed and never named in a `Link` |
| 6 | A remote member the caller may not fill contributes only the tags whose manifest it stored (R-OCI-027, Q-EP-97) | the member | `remoteMemberTags` (`HeldTags`), `Merge` (`Restricted`) | a tag the caller could not pull is not listed, and the list does not show what the member's upstream publishes beyond the cache |

Dependency confusion is closed in step 3: a claim of an image name for a local member keeps every remote member from serving it through the virtual address, so a
public image of the same name does not replace an internal one. The claim names the image as the client types it (H-5203).
A first push of a name that a remote member serves is a shadowing decision of the writer (R-REPO-048), made on the deployment target with the same check as for any format; a writer who holds `manage` decides it and the push claims the name (`autoClaim`).

`Quader-Resolved-From` names the member that served an item. It is never sent on an endpoint with exposure rules, and a member's failure is worded as the addressed
repository's there, so the code of a failure does not tell that the virtual repository reaches an upstream beyond what H-294 says for every format.

Each pull's walk is counted in `quader_virtual_resolutions_total` through `Resolver.Resolved` (R-REPO-047, ADR-321):

| Served by | `source` |
|---|---|
| a local member | `local` |
| a remote member whose `Cache-Status` says `fwd=uri-miss`, or `fwd=stale` with a 2xx `fwd-status` | `upstream` |
| any other answer of a remote member (a hit, a revalidation, the cache tier) | `cache` |
| nothing (every member missed or failed) | `none` |

A walk that a member's refusal ends counts nothing, as the engine's own walk; the link step of a push is no resolution and is not counted.

## Writes: where a push goes

The write routes serve the class virtual (ADR-180). The handler resolves the deployment target, decides `deploy` and the ownership of the image name on a request made
for the target, commits there, and calls the upload sessions with the request for the addressed repository: a session records the addressed repository and the target, and
every `Location` of a session and of a blob names the addressed repository. The session port checks the principal, the binding (the image name) and `deploy` on the
target on every call, and a virtual repository whose deployment target changed ends the sessions of the old one (404 `BLOB_UPLOAD_UNKNOWN`).

A manifest push links the blobs and manifests it names that the target lacks from the members that hold them, before the reference check. The source of the link is the
virtual repository by name, so the host resolves it as a read of the virtual repository is resolved (the routing, the per-member read check, the claims, the block of a
finding), and the item found is asked what a pull of it through that address would answer now, without a wait (the member's delivery rules, the
signature gate, the malware gate, the vulnerability block, the format's serve check; a pending check is a refusal); a caller can therefore link only what it
could pull through the same address at that moment. A remote member is looked up under its own other spelling too (a Docker Hub
member keeps `nginx` as `library/nginx`), once the caller may read that spelling on the virtual repository. The commit is the caller's `deploy` on the target's path, decided before the link.
An index's manifests are read from the members' stored copies only (the first two tiers; no upstream request is made for a push).

A virtual repository without a deployment target takes no write: the decision point answers it 405 `UNSUPPORTED` (`no_deploy_target`) to a caller
with `read` on it, and 403 or 404 to every other (Q-REPO-549). A registry token carries `push` for such a caller so that the push reaches the 405;
the token is a ceiling only, and every request is decided again.

A `DELETE` through a virtual repository answers 405 `UNSUPPORTED` and reaches nothing.

## What this does not cover

### H-701 · A tags list the upstream cut is continued only when a client addresses the remote itself

A remote member contributes the tags list it stores. An upstream that cuts its list (Docker Hub and GHCR page at a few hundred tags) leaves a stored part and a mark
(`x-quader-truncated`), and the union through the virtual repository holds the stored part only: a tag beyond it is missing from the listing, never wrong, and a pull by
its tag still resolves. A client that lists the remote repository itself gets the upstream's further pages (R-OCI-024). Live today for every remote member whose upstream
cuts its list.

### H-703 · The union of a tags list reads every tag of every local member, up to 100,000 each, on every request

The tags list of a virtual repository is merged per request from what each member holds and the caller may read, and paged afterwards. A page of ten tags of a name with
100,000 local tags reads, decides and merges all of them. The cost is bounded by `MaxTaglistEntries` per member and by the number of members, and a remote member contributes a stored
document of at most the same size; there is no merged-metadata cache because a cached merge would have to be decided per caller (Q-OCI-160). Live today for a virtual repository over
a local member with a very long list.

### H-704 · A member that refuses the caller on a path is a miss, and its refusal is audited as a direct request's

A member whose path grants or patterns refuse the caller for a tag or a digest answers the walk with the refusal of a direct request, which the walk reads as a miss and
goes on. The caller is therefore told "not found" by the virtual repository for an item that exists in a member it may not read, which is the intended answer (R-AUTHZ-009 rule 8), and
the denied decision of the member is written to the audit trail as for a direct request, once per member consulted. The writer deduplicates it as a direct request's
(`rule` of [dedup.go](../../internal/audit/dedup.go)): one event per principal, action, member repository and path within `audit.denial_dedup_window` (1 minute by
default), then one summary with the count; an anonymous caller's per client address. A busy virtual repository over a member that refuses a name therefore writes
about one event a minute per caller and name, per replica.

### H-755 · The deletion path of a virtual repository is covered by its 405 test only, not by the conformance suite

The conformance suite's content-management category is run through the local address and not through a virtual one, because a delete through a virtual repository is refused by design with 405
`UNSUPPORTED` (R-OCI-028, [Q-OCI-211](../spec/formats/oci.md#q-oci-211--the-conformance-suite-runs-all-four-categories-through-the-local-address-and-pull-push-and-discovery-through-the-virtual-address)).
What keeps the refusal honest are two unit tests: `TestWritesAreServedByLocalAndVirtualRepositoriesOnly` ([format_test.go](../../internal/formats/oci/format_test.go)) holds that every write
route reaches the handler for a virtual repository, and `TestADeleteThroughAVirtualRepositoryAnswers405` ([virtual_test.go](../../internal/formats/oci/virtual_test.go)) that the handler refuses each
delete with 405. No test drives the suite's delete sequence at a virtual address, so a change that let a delete through (to the target or to a member) would be caught by these two and by nothing that
exercises the other specifications of the category. Live today.

### H-5198 · A rule of a virtual repository joins `nginx` and `library/nginx` only for its Docker Hub member

A rule that names a virtual repository (an exposure rule, a token's scope, the repository's include and exclude patterns) reads `nginx` and `library/nginx` as one image
for a member that is a remote of Docker Hub. For every other member they are two images, as they are in that repository addressed by itself. An exclude of `nginx`
therefore does not cover an image a local member stores as `library/nginx`, and an exclude of `library/nginx` not one stored as `nginx`. Who may publish to a local member
can store an image under either name. An author who means both names in every member writes both; the check of an exposure rule says when a name is exposed in one kind of
member only.

### H-5203 · A pin rule and a claim decide an image through a virtual repository under the name as typed

A pin rule of a virtual repository and a claim in effect in it are looked up for the image name as the client typed it, for every member (R-OCI-027). They join `nginx`
and `library/nginx` for no member, the Docker Hub member included: a claim or a pin rule for `nginx` decides a pull of `nginx`, and a pull of `library/nginx` is routed as
a name neither covers, which a Docker Hub member answers with the same official image. While `proxy.claims.remote_refusal` is on (the default), the same remote addressed
by itself refuses both spellings of a name a global claim covers (Q-OCI-279). An author who means both names claims or pins both. Live today for a virtual repository with
a Docker Hub member and a claim or a pin rule for a one-word name or a name below `library/`.
