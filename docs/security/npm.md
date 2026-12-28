# npm

Status: built (M2): the publish, the unpublish and the dist-tags of a local npm repository with the immutability of a version number and
its tombstones, the remote class with its document checks, takedown marks and tarball digests, the merge of a virtual repository, the
audit forward of R-NPM-038, the search of R-NPM-037, the build tool's lookup of R-NPM-039, the reindex of R-NPM-035, the trusted-publishing exchange of R-NPM-022, the external dependency rewrite of R-NPM-034, and the journal entry a restore replays. The local audit (mode `local`, M4b) is on
[vulnerability-scanning.md](vulnerability-scanning.md#client-audits), the mirror passes of a remote (phase 6b) on [mirror.md](mirror.md).
A deprecation is set by `npm deprecate` (R-NPM-018) or the management operation of
R-API-085 ([below](#deprecation)). The registry signatures, the keys and the
attestations of an npm repository are built ([below](#provenance-and-registry-signatures)).

This page describes what a caller can do to an npm repository through the protocol, what an upstream registry can make Quader store and
serve, and what stops either from doing more. The authorization it relies on is on [permissions.md](permissions.md), the credentials on
[tokens-and-credentials.md](tokens-and-credentials.md), the raw `/files/` roads on [file-transfer.md](file-transfer.md), the generic
remote engine (freshness, negative cache, collapsing, circuit, offline modes) on [remote-repositories.md](remote-repositories.md), the
outbound rules on [egress.md](egress.md), the names the audit forward sends and withholds on
[data-and-secret-flow.md](data-and-secret-flow.md#the-audit-forward), the CI identity mappings on [ci-federation.md](ci-federation.md),
the exposure of documents on endpoints with rules on [endpoints-and-exposure.md](endpoints-and-exposure.md#what-a-package-document-reveals),
and the restore on [backup-and-restore.md](backup-and-restore.md). The requirements are in
[spec/formats/npm.md](../spec/formats/npm.md); the code is [internal/formats/npm](../../internal/formats/npm) and its data port
[internal/formatdata/npm](../../internal/formatdata/npm).

## The order of the checks of a publish

`PUT {name}` with a `.tgz` attachment publishes one version ([R-NPM-007](../spec/formats/npm.md#r-npm-007--publish),
[publish.go](../../internal/formats/npm/publish.go) `handlePublish`). A refusal stops the request at its step and nothing after it runs.

| Step | What is decided | Where | Answer |
|---|---|---|---|
| 1 | The route is a write of the class `local`: a remote repository refuses it, a virtual repository hands it to its deployment target; the caller holds `deploy` on the repository at all | the dispatcher's coarse check and `redirectClass` ([dispatcher.go](../../internal/api/dispatch/dispatcher.go)), [routes.go](../../internal/formats/npm/routes.go) | 401, 403, 405 `npm_class_not_writable`, 405 `no_deploy_target` |
| 2 | `deploy` on the name of the path at the package document's path `<name>` (Q-NPM-80), and the read-only form of the ownership rule (R-AUTHZ-018), before a byte of the body is read; a `Content-Length` above the cap | `Host.Authorize`, `precheckOwnership` | 403, 413 `npm_too_large` |
| 3 | The body is read once as a stream, capped at the base64 form of `npm.publish.max_tarball_size` plus 768 KiB of metadata and the base64 form of a 256 KiB provenance bundle; the tarball is decoded straight into the spool; only one `.tgz` and at most one `.sigstore` attachment | [publish/scan.go](../../internal/formats/npm/publish/scan.go) `Scan`, the host's spool | 400 `npm_bad_publish`, 413 `npm_too_large` |
| 4 | The request: `name` equals the path's name and passes the rules for new names (R-NPM-002), `_id` equals `name`, exactly one version and exactly one dist-tag pointing to it, a canonical SemVer version without build metadata, no NUL in the manifest, each attachment's length its data's | [publish/request.go](../../internal/formats/npm/publish/request.go) `Request` | 400 `npm_bad_publish`, `npm_invalid_name`, `npm_invalid_version` |
| 5 | Every `sha512` entry of `dist.integrity` and `dist.shasum` equal the digests computed while the tarball was spooled | `Request.CheckDigests` | 409 |
| 6 | The tarball in one streaming pass: one gzip member with only zero padding after it (Q-ARCH-1601), or a plain tar, told apart by the first bytes (Q-NPM-7690), one first component, taken literally, and clean names after it (a `./` there is left out), exactly one regular `package.json`, no second entry of an install path but an equal copy of a file (Q-NPM-141) and a folder that comes again (Q-NPM-7690), no entry with two extension headers of a kind (Q-ARCH-1600) or a PAX record that readers do not read alike (Q-ARCH-48930), no PAX global header but the comment `git archive` writes first (Q-ARCH-1599), links inside the package, the size, entry and ratio bounds | [tarball.go](../../internal/formats/npm/tarball/tarball.go) `Validate` | 400 `npm_bad_publish`, 413 `npm_too_large` |
| 7 | The `name` and `version` of the tarball's `package.json` are the request's; the compared fields of the request manifest and the `package.json` agree (`npm.publish.manifest_consistency`) | [manifest/compare.go](../../internal/formats/npm/manifest/compare.go) `CheckIdentity`, `Mismatches` | 400 `npm_manifest_mismatch` |
| 8 | `deploy` on the name and the version, at the tarball's path and, when the body attaches a provenance bundle, at the bundle's path, so a grant's path patterns decide every file the publish creates (Q-AUTHZ-250, Q-NPM-83) | `Host.Authorize` | 403 |
| 9 | The number: tombstoned, or live with other bytes; the acknowledged retry (below) | `Store.VersionFacts`, `versionTaken` | 409 `npm_version_unpublished`, 409 `npm_version_exists`, or 201 without a write |
| 10 | For the first version of a name that is no upstream's (Q-REPO-8610): whether a remote member of a containing virtual repository serves it (R-REPO-048) | `shadowCheck` | 403 `shadows_remote_package`, 503 `shadow_check_unavailable` |
| 11 | The commit transaction: the package row is locked, the live versions are read again, the ownership rule decides and claims, the tombstone is read again, the name fold must be free, then the rows, the tags and the audit event are written | [hooks.go](../../internal/formats/npm/hooks.go) `OnCommit`, [store.go](../../internal/formatdata/npm/store.go) `Publish` | 409, 403, 400 `npm_invalid_name`, 503 `shadow_check_unavailable`, or 201 |

A `PUT {name}` whose body carries no attachment is no publish: after steps 1 to 3 it ends in `metadataUpdate`
([handlers_deprecate.go](../../internal/formats/npm/handlers_deprecate.go)). A body without `versions` (the partial update of `npm owner`)
is 400 `npm_bad_publish`, because maintainer lists are not supported and ownership is managed in Quader. A body with `versions` is
`npm deprecate` (R-NPM-018): of the whole body only `versions[v].deprecated` of live versions the caller may read is applied, decided as
below, with the `_rev` check of R-NPM-009.

### Deprecation

`npm deprecate` and the management operation `PUT …/repositories/{repoKey}/packages/{name}/deprecation` (R-API-085) set the message npm's
documents serve as `versions[v].deprecated`, through one store write. Both are decided the same way: deploy on the package document's path and the ownership
of the name ([deprecation.go](../../internal/formats/npm/deprecation.go) `Deprecate`, `claim` with `opDeprecate`), on the index of the
request; a holder of deploy who does not own a claimed name is refused 403. The message is publisher text: at most 1,024 characters, written to the audit event `npm.deprecate` within that
bound, served to npm clients as they serve any manifest member, and shown by the screens as text, never as markup. A remote repository's
messages are its upstream's and cannot be set (409).

Steps 9 and 10 run outside any transaction and are decided again at step 11; the check inside the transaction is the one that protects
the repository. Unlike a NuGet push, an npm publish names its package in the URL, so the permission on the name and the ownership are
decided before the body costs the replica anything (step 2); only a grant that differs per version waits for the body (step 8).

What is stored is the request's manifest with every server-controlled field replaced ([manifest/stored.go](../../internal/formats/npm/manifest/stored.go)
`Stored`): every `_`-prefixed key except `_id`, `_nodeVersion` and `_npmVersion` is removed, `dist.tarball`, `dist.signatures` and
`dist.attestations` are removed, and `_npmUser` (the principal's name, no e-mail), `dist.integrity`, `dist.shasum`, `dist.fileCount`,
`dist.unpackedSize`, `_hasShrinkwrap` and `hasInstallScript` are set by Quader from the validated tarball. A publishing client therefore
cannot forge trust evidence that pnpm's trust policy reads ([R-NPM-027](../spec/formats/npm.md#r-npm-027--signatures-attestations-and-publisher-fields)).

**`manifest_consistency: warn`.** In the default `reject` mode a request manifest whose dependency, binary, engine, platform or
install-script fields differ from the tarball's `package.json` is refused. With `warn` the difference is recorded in the asynchronous
event `npm.publish.manifest_mismatch` and the publish is accepted with the request's manifest, so the document a client resolves its
dependency tree from can list other dependencies than the tarball's `package.json`. `hasInstallScript` is computed from the tarball in
both modes. The `name` and `version` check of step 7 refuses in both modes (Q-NPM-6, Q-NPM-19).

A file that reaches an npm repository by any other road than a publish, a raw upload through the screen's content route included, is
refused by `OnCommit` with 400 `npm_bad_publish`: no raw path can block a version's tarball path or place a tarball that no document lists.

### A tarball deployed through `/files/`

`PUT /files/<project>/<repository>/<path>` into an npm repository is no raw write: the files handler hands it to npm's route of the format
dispatcher ([handler.go](../../internal/api/rawfiles/handler.go) `formatDeploy`, [dispatch/files.go](../../internal/api/dispatch/files.go)
`ServeDeploy`), which runs the coarse `deploy` check, the class rules (a virtual repository's deployment target, `405` for a remote one)
and the write gate as for every protocol write, and then npm's `RawDeploy` ([deploy.go](../../internal/formats/npm/deploy.go),
[R-NPM-036](../spec/formats/npm.md#r-npm-036--deploy-a-tarball-without-the-npm-client), Q-NPM-96):

- Before the body: a path that is no `.tgz`, or a folder, is 400 `npm_deploy_path`; `?distTag=` must be a valid tag; a path that names a
  version of a package asks `deploy` on that package's document and the ownership question of R-AUTHZ-018, as step 1 does.
- The body is spooled with the `Repr-Digest` the caller declared, capped at `npm.publish.max_tarball_size`, and validated as in step 6.
- The manifest is the tarball's `package.json`, normalized as a publish's, with every `_`-prefixed key dropped: a tarball cannot set
  `_npmUser`, `dist` or another field the server writes. `name` passes the rules for new names and the version must be canonical
  SemVer without build metadata, as in step 4; step 7 has no second manifest to compare.
- The path must be the tarball's canonical path, `<name>/-/<basename>-<version>.tgz`; any other is 400 `npm_deploy_path` naming it, so
  the path a grant's patterns decided is the path the version's tarball takes.
- Steps 8 to 11 are the publish's own code (`publishVersion`): the permission on the name, version and tarball path, the immutability
  with its acknowledged retry (answered `200`), the shadowing check, the commit with the ownership claim, the latest guard, the gates
  and the signing of every upload.

The screen's **Upload package** takes this road with the upload token of `createUploadToken` (a personal token of five minutes, scoped
to `read` and `deploy` on the repository, issued only to a browser session and revoked once the upload answered, Q-ANS-140), whose
`publishPath` for npm is the repository's `/files/` address. A session can therefore mint that token for an npm repository; it holds no
right the session does not. The browser reads the tarball's `package.json` only to address the upload and decides nothing
([api-and-ui.md](../spec/api-and-ui.md) Q-UI-1879). The content route of `/api/v1/`, served by the role `api`, which asks no upstream,
keeps refusing with 409 (Q-ARCH-223), because it cannot run the shadowing check.

## A version number is taken for good

A name and version once published to a local repository is never accepted again with other bytes there
([R-NPM-008](../spec/formats/npm.md#r-npm-008--version-immutability-and-tombstones)):

- **Other bytes** under a live number are 409 `npm_version_exists`, for a principal with `overwrite` as well.
- **An unpublish writes a tombstone** with the version's integrity, in the transaction that removes the version
  ([hooks_remove.go](../../internal/formats/npm/hooks_remove.go) `removeVersions`, `Store.Tombstone`). A tombstoned number refuses every
  publish, identical bytes included (409 `npm_version_unpublished`), and the serve check refuses the file of a tombstoned version on
  every route, the npm tarball route, `/files/` and a virtual repository's tiers alike ([servecheck.go](../../internal/formats/npm/servecheck.go)).
- **Nothing removes a tombstone** except the restore of the same bytes from the trash can (P1, `OnItemsRestored`, which clears the
  tombstone only when it holds the integrity of the restored version), the replay of that restore's journal entry, under the same condition,
  and the deletion of the repository.
- **The acknowledged retry** (Q-NPM-11): a publish whose answer was lost and that the client repeats is answered 201 and changes nothing,
  when the same principal sends the same SHA-512, the same dist-tag and a provenance bundle exactly when the version has one, with the same
  SHA-256, within `npm.publish.retry_window` (default 10 minutes, `0s` turns it off) on PostgreSQL's clock (`isRetry`). It writes an
  `npm.publish` event with the reason `retry_acknowledged` and nothing else, so it can neither replace a version nor move a tag.
- **Look-alike names** (case, `-`, `_` and `.` folded) are refused by the unique name fold of `npm_packages`, enforced by the database in
  the commit transaction, so of two concurrent first publishes of `acme-ui` and `acme_ui` one answers 400 `npm_invalid_name`.
- **The provenance bundle** commits as a companion of the tarball in the same transaction (Q-NPM-58): a version is never visible without the
  bundle the client sent, and a bundle whose version is gone rolls the publish back.

## Unpublish

npm removes a version in two requests and a package in one ([R-NPM-017](../spec/formats/npm.md#r-npm-017--unpublish),
[handlers_unpublish.go](../../internal/formats/npm/handlers_unpublish.go)):

| Request | Effect | Needs |
|---|---|---|
| `PUT {name}/-rev/{rev}` with the document | every live version the body's `versions` omits is removed; a version the body names that the package does not hold is 400; nothing else of the body is applied, the tags are recomputed | `delete` on the name, the ownership, the current revision |
| `DELETE {name}/-/{file}/-rev/{rev}` | nothing: 200 for a version that is gone, 400 for one still live | `delete` on the name and the version |
| `DELETE {name}/-rev/{rev}` | every live version is removed, with all dist-tags | `delete` on the name, the ownership, the current revision |

The permission is decided before a byte of the body is read; a name without a package row is 404 before any lock is taken, so an unpublish
never creates a package ([Q-NPM-137](../spec/formats/npm.md#q-npm-137--an-unpublish-is-decided-before-its-body-is-read-and-names-a-version-once)). The ownership rule and the revision are decided inside the transaction under the package row lock. A stale revision
is 409 `npm_stale_rev`, except for a request that removes nothing, which succeeds whatever its revision, so a retry of a request that
already committed cannot overwrite a concurrent change. The body of the `PUT` is read as a stream within 128 MiB and only the keys of
`versions` are kept, each once and at most 100,000 ([Q-NPM-139](../spec/formats/npm.md#q-npm-139--what-npm-reads-of-a-foreign-document-is-counted)); under the lock they are looked up in a set.

The route removes the version's tarball and provenance bundle through the package writer, and the hook `OnItemsRemoved` writes the
tombstone, moves the tags off the version, deletes the version rows (permanently: the trash can is P1) and raises the revision. A raw
delete of a tarball through `/files/` or the items API takes the same hook, after the generic layer asked the ownership of every package
whose files it removes under the package row lock (Q-AUTHZ-161), so no road can unpublish without the tombstone or without the
ownership check (Q-NPM-27).

## Dist-tags

`GET -/package/{name}/dist-tags` is a read; `PUT` and `DELETE -/package/{name}/dist-tags/{tag}` need `deploy` and the ownership of the
name ([R-NPM-016](../spec/formats/npm.md#r-npm-016--dist-tags-and-the-latest-rule),
[handlers_disttags.go](../../internal/formats/npm/handlers_disttags.go)). A tag that is a valid SemVer range is refused, the body of a
`PUT` is a JSON string of at most 1 KiB holding a canonical version, and the version must be live in the package (400 `npm_invalid_tag`).
`latest` cannot be removed; it can be moved to any live version, older ones included. A write that changes nothing writes no event.

Every tag change, by a publish, a tag write or a removal, runs under the package row lock and applies the rules of
[tags.go](../../internal/formats/npm/tags.go) to the tags read under that lock: a package with a live version always has `latest`, a tag
never points to a removed version, and with `npm.latestGuard` (default on) a publish under `latest` of a version lower than the current
`latest`, or of a pre-release while `latest` is a release, stores the version and leaves `latest` where it is, with an `npm-notice` in the
answer.

A virtual repository merges the members' tags ([R-NPM-031](../spec/formats/npm.md#r-npm-031--dist-tag-merge)): `latest` by
`npm.latestStrategy` (`highest-member-latest` by default, `newest-published`), the other tags by `npm.distTagStrategy` (`member-order` by
default, `highest-semver`, `newest-published`); a tag pointing to a version absent from the merge is dropped. Each version entry of the
merged document comes whole from the one member tier resolution picks for it, never combined from two
([R-NPM-030](../spec/formats/npm.md#r-npm-030--merged-package-document)), and a version two members hold with different integrity is
counted in `quader_npm_virtual_version_conflicts_total`. With automatic namespace claims (`local.autoClaim`), a name first published into a local member
never mixes with upstream versions ([repository-model.md](repository-model.md#virtual-repositories-members-claims-and-pin-rules)), so a
public version of an internal name cannot become its `latest`.

## Trusted publishing

The exchange of a GitLab ID token for a package-bound publish token
([R-NPM-022](../spec/formats/npm.md#r-npm-022--trusted-publishing-through-ci-oidc-exchange)) is a second entry into the CI exchange of
[ci-federation.md](ci-federation.md#the-exchange-an-anonymous-endpoint), not a second trust path: the same limiters, issuer
validation, audience check, replay rules, identity mappings, token service and audit
([wire_trusted_publishing.go](../../internal/app/wire_trusted_publishing.go)).

```
 GitLab job (NPM_ID_TOKEN)                         family ci_exchange, one handler
 ─────────────────────────   POST …/oidc/token/   ───────────────────────────────────────────────
 npm  ── host root ─────────▶ exchange/package/  ─▶ address limiter → name is a new name (400)
 pnpm ┐                      {name}  (role api)   → Bearer present (401) → CI exchange: issuer,
 Yarn ┴ below registry URL ─▶ (role packages)       signature, audience, claims, mappings (401/403)
                                                  → deploy of {name} in an npm local repository? (403)
                                                  → qdr_cit_: read+deploy of {name} on @any:npm
```

- **Who may call it.** Anyone: the routes are anonymous, the ID token is their input, not a credential of the authentication stage
  ([stage.go](../../internal/auth/stage.go) `isExchangeRoute`). The limiter per client address of the CI exchange runs before
  anything of the request is read; the body is never read.
- **What the token can do.** Its scope holds one grant, `read` and `deploy` on `@any:npm` for one package pattern, the name escaped as
  claim values are (`claims.EscapeGlob`), so `@acme%2F*` names no scope: the path is refused with 400 as a name no publish could
  create before the exchange is asked. The scope is a ceiling at use time, under the mapping's frozen grants: the token publishes and
  tags that package where the mapping grants it and nowhere else. No token is issued when the mapping's grants allow `deploy` of the
  package in no npm local repository (403, `scope_not_granted`), checked against the job's grants of the moment
  (`CIScope.DeploysPackage` in [ci_scope.go](../../internal/authz/ci_scope.go)).
- **What it tells an anonymous caller.** The route below a registry URL looks up no repository and answers the same below any two keys,
  so it tells nothing about which repositories exist ([Q-NPM-108](../spec/formats/npm.md#q-npm-108--the-exchange-routes-are-the-composition-roots-and-look-up-no-repository)).
  The message of a refusal names the exchange's reason unless `ci.exchange.expose_reason` is false, as on the generic route
  ([H-420](ci-federation.md#h-420--the-reason-of-a-refusal-tells-an-anonymous-caller-which-issuers-quader-trusts)).
- **Where the ID token can go.** Quader owns the host root of its base URL (R-OPS-005), so the exchange URL npm derives from a registry
  URL on that host reaches Quader and no other service. The host-root route is answered by `api`, the route below a registry URL by
  `packages`, whose `/api` prefix holds it ([Q-HA-72](../spec/ha-and-helm.md), no edge rule): both run the same code against the same
  issuers and mappings, and neither needs a login or OIDC client secret, which stay on `api` alone. On an endpoint that does not serve
  `ci_exchange` the paths are no exchange routes, and an ID token in `Authorization` is evaluated and refused like any other unknown
  credential.
- **What is recorded.** `ci.exchange.succeeded` with the bound package and `npm.trusted_publishing.exchange` (package, mapping, issuer),
  in the transaction of the token row; refusals as the CI exchange records them. Neither an answer nor a log line holds the ID token;
  only the 201 holds the issued token, with `Cache-Control: no-store`.
- **Switching it off.** `npm.trusted_publishing.enabled: false` removes both routes' answers (404 at the host root, 501 below a
  registry URL); `ci.exchange.enabled: false` answers 404 on both.

npm, pnpm and Yarn treat a failed exchange as silent and go on with the configured credential; a client without the native exchange
publishes through the generic exchange as a pipeline step.

## Provenance and registry signatures

- **Local repositories** store the `.sigstore` attachment of a publish (at most 256 KiB) as a file of the version and do not interpret it
  (R-NPM-007 step 3). It is served as a stored file through `/files/`, with the response headers of every served file
  ([file-transfer.md](file-transfer.md#content-isolation-r-arch-007)). The stored manifest carries no `dist.signatures` and no
  `dist.attestations`, and `_npmUser` names the publishing principal (above), which a document says to internal callers at the main
  installation's own door only: everyone else gets it without `_npmUser` and `maintainers`, directly and through a virtual repository, with a
  validator of its own ([names.go](../../internal/formats/npm/names.go),
  [Q-NPM-1830](../spec/formats/npm.md#q-npm-1830--who-published-a-local-version-is-shown-only-to-people-of-the-company)). A client's own `dist.signatures` is dropped at the publish;
  the documents render only Quader's own registry signature of the version, made by the job `signing` in the worker with the
  installation's signing identity ([signatures.md](../spec/signatures.md) R-SIG-050; the key and who can use it:
  [artifact-signatures.md](artifact-signatures.md)).
- **Remote repositories** pass `dist.signatures`, `dist.attestations` with its `url`, `_npmUser` with `trustedPublisher` and `approver`,
  `deprecated` and every other member except `dist.tarball` through unchanged ([remote/rewrite.go](../../internal/formats/npm/remote/rewrite.go)
  `Entry`, [R-NPM-027](../spec/formats/npm.md#r-npm-027--signatures-attestations-and-publisher-fields)). Quader does not check any of
  them cryptographically.
- The keys endpoint (`GET -/npm/v1/keys`) answers a remote's upstream keys, a local repository's Quader's own keys while a signing
  identity is current (none otherwise), and a virtual repository the union by keyid; the attestations endpoint a remote's upstream document
  and a local version's provenance only when it verified against the public Sigstore ([signatures.md](../spec/signatures.md) R-SIG-028,
  R-SIG-050); a local document names `dist.attestations` for exactly those versions, and the signature job raises the package's revision
  with every verdict it writes of one, and once per change of anchors or blocks with every provenance held to another repository, whose
  block the endpoint reads when it answers, so no cached rendition names what the endpoint no longer serves (Q-SIG-103,
  revised on 2026-12-13). A key in a virtual repository's union vouches for nothing but the packages it signed: npm checks each signature against the
  key its keyid names, so a remote's upstream key cannot make a local package verify, nor Quader's key an upstream's (H-32).

## What an upstream registry can make an npm remote store and serve

The upstream is a party Quader does not trust. The engine's request path, freshness, negative cache, collapsing and circuit are on
[remote-repositories.md](remote-repositories.md); what npm adds is in [remote.go](../../internal/formats/npm/remote.go) and
[internal/formats/npm/remote](../../internal/formats/npm/remote).

**Where an address comes from.** A package document is fetched from `<upstream>/<name with %2f>`, a tarball from the upstream base plus
its canonical path; every segment is escaped as one path segment, and a segment that is empty, a dot, a dot-dot or holds a NUL never
reaches the wire ([remote/upstream.go](../../internal/formats/npm/remote/upstream.go) `URL`). A tarball URL a document names that differs
from that address is kept as a URL-map row (R-REPO-043) and passes the engine's host rule when it is used: the upstream's origin or a
`remote.extraHosts` entry, and the credential only to hosts with `sendCredentials` ([egress.md](egress.md#which-hosts-receive-credentials)).

**What is read of an upstream document** ([R-NPM-024](../spec/formats/npm.md#r-npm-024--package-document-fetch-and-validation),
[remote/check.go](../../internal/formats/npm/remote/check.go) `Check`). Only the full document is fetched and stored; the abbreviated form
is derived from it. The document is bounded while it is received by the smallest of the remote's
`limits.maxMetadataBytes`, `proxy.max_metadata_bytes` and 128 MiB, and read once as a stream before anything is
stored: one JSON object, `name` equal to the requested name, each version listed once and at most 50,000 of them, each entry's `version` and `name` equal to its key and the name, a `dist` with an absolute `http` or `https` `tarball`, and a
`dist.integrity` that parses as a subresource integrity string where one is given. Members are read by their exact names, as a client
reads them, and a document that names one of them twice is refused, so what is checked is what is served
([Q-NPM-850](../spec/formats/npm.md#q-npm-850--an-upstreams-package-document-is-read-by-its-members-exact-names-each-once)). A version whose text is not canonical SemVer is
neither recorded nor listed, and the version is escaped in every address Quader writes, so no text of an upstream shapes one
([Q-NPM-180](../spec/formats/npm.md#q-npm-180--a-key-of-an-upstreams-versions-that-is-no-canonical-version-is-not-listed)). A document that fails is 502
`npm_invalid_upstream_document` and the previous entry stays. A `dist.shasum` that is no SHA-1 in hex is dropped, not refused. A stored
document is rendered within 128 MiB held in memory (`MaxDocumentBytes`), else 502 `upstream_item_too_large`.

**One stored document, one set of records.** The facts of every version (the upstream's integrity, shasum and publish time, the listed
mark) are written in the transaction that stores the document, under the lock of the package's record
([internal/formatdata/npm/remote.go](../../internal/formatdata/npm/remote.go) `ApplyFill`). A document whose `time.modified` is older than
the stored one is a stale copy (a lagging edge): it replaces nothing, marks no version removed, and counts in
`quader_npm_stale_upstream_documents_total`. The stored `time.modified` is capped at PostgreSQL's clock in that transaction
(`npm_remote.sql`, `LEAST(…, clock_timestamp())`), so a document dated in the future cannot block every later refresh.

**What a client is served.** Every `dist.tarball` is rewritten to the serving repository's registry URL, built from the response base URL
of the request and never from the upstream's address or a `Host` header (`TarballPrefix`); through a virtual repository it is the virtual
repository's URL. Every other member passes as the upstream wrote it.

**Which bytes a cached tarball must have.** The expected digest is the `sha512` of the document's `dist.integrity`, else its `dist.shasum`
([R-NPM-025](../spec/formats/npm.md#r-npm-025--tarball-urls-and-tarball-fetching), `BeforeArtifactWith`); the engine compares it under the
remote's `integrity.checksumPolicy` (default `verify-if-available`, 502 `upstream_integrity_mismatch`, nothing stored). npm declares no
fill inspection: a cached tarball is not opened before it is stored and served, so the announced digest is the one tie between the
document and the bytes, and no archive rule of a publish is applied to it
([Q-NPM-142](../spec/formats/npm.md#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came),
[H-5019](../spec/formats/npm.md#h-5019--an-npm-remote-passes-on-a-tarball-no-archive-rule-was-applied-to)). After the fill the job `npm-remote-describe` reads it once with the reader of a publish (the bounds of
Q-NPM-17) and stores its facts and its README; they describe the version on the screens and in a copy into a local repository, decide
nothing that is served, and a tarball the reader refuses is one without those facts, marked `npm.unread`, which no copy takes into a local repository (Q-STOR-2210);
another release or other limits read it once more, from the store (Q-STOR-8750)
([R-NPM-050](../spec/formats/npm.md#r-npm-050--a-version-a-remote-cached-is-described-as-a-published-one),
[R-NPM-051](../spec/formats/npm.md#r-npm-051--the-readme-of-a-version-is-stored-from-its-tarball)). The README is
rendered and sanitized as a published one's (R-UI-008). The task `describe` queues those jobs again for a version whose job
failed, and so does a copy refused for it, coalesced per package as the fill's (Q-NPM-132); neither it nor the jobs send a
request to an upstream, and its bounds (100 packages a batch, 1,000 a run, none while 200 jobs
wait, Q-NPM-92) keep a store of many cached packages from filling the queue of the fills. Under the
default policy a version whose document announces neither digest is stored as the upstream sent it; `require` refuses it before a byte is
fetched, because it asks for a SHA-256 or stronger digest ([internal/proxy/integrity.go](../../internal/proxy/integrity.go) `admitsDigests`).

**Versions removed upstream** ([R-NPM-026](../spec/formats/npm.md#r-npm-026--versions-removed-upstream)). A refreshed document that no
longer lists a version marks it unlisted and writes `npm.remote.version_removed` in the storing transaction, one event for all when more than
100 versions went, so an upstream cannot flood the trail; an upstream 404 or 410 for a
stored document is the engine's `upstream_gone_at`. With `npm.serveRemovedVersions: true`, the default since the owner's
[Q-REPO-494](../spec/repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted), neither refuses
anything: a cached tarball is served on every route without asking the upstream, and the served document keeps the versions the repository
holds (`NPMRemoteHeldRemoved`, [handlers_remote.go](../../internal/formats/npm/handlers_remote.go) `heldOf`); an upstream's takedown of a
malicious version does not reach the cache, and the malware gate, the vulnerability block and the delivery rules refuse it on every road.
With `false` an unlisted version and every version of a gone package answer 404, cached or not, on every route (`refuseRemoved`, called
from `BeforeArtifactWith` and `ServeCheck`), and the documents leave them out. The marks are PostgreSQL rows read in the lookup that serves
the tarball, never cached per replica or in Valkey, so a lost Valkey changes nothing. With `false` a cached tarball is served only while its
package document is current, not expired and validated after the last restore; otherwise the request first revalidates the document in one
conditional request (Q-NPM-13), so a lockfile install that never asks for documents does not bypass a takedown. When the upstream cannot be
reached the stored marks decide (H-33). The cache view never contacts the upstream.

## The audit forward

`POST -/npm/v1/security/advisories/bulk` ([R-NPM-038](../spec/formats/npm.md#r-npm-038--security-audit-endpoints),
[handlers_audit.go](../../internal/formats/npm/handlers_audit.go)) is answered by mode, `npm.audit.mode` of the repository document:

- **`local`** answers from Quader's own advisory data and sends nothing out ([vulnerability-scanning.md](vulnerability-scanning.md#client-audits)).
  A document that leaves the mode out is `local` when `vulnerabilities.enabled` is on and the OSV source is not off; otherwise it is
  `forward` for a remote or virtual repository and `disabled` for a local one, and `forward` on a local repository is `disabled`
  ([handlers_audit_local.go](../../internal/formats/npm/handlers_audit_local.go) `auditModeOf`).
- **`forward`** sends the names to the advisory provider of the forwarding remote: the remote itself, or for a virtual repository its
  first enabled remote member in resolution order whose mode is `forward`, on which the caller needs `read` (Q-NPM-62). Nothing is
  forwarded on a remote's cache view, on an endpoint that does not fill caches, on an endpoint with exposure rules (the split would tell
  which names the remote has fetched), or for an offline remote: these answer 501 `npm_audit_unavailable`.
- **`disabled`** answers 501 `npm_audit_unavailable`, and so do npm 6's endpoints `-/npm/v1/security/audits[/quick]` in every mode.

The body is bounded before it is parsed (Q-NPM-64): `npm.audit.maxBodySize` as sent (default 1 MiB, 1 KiB to 10 MiB), ten times that
decompressed, gzip or no content coding, at most 100,000 names and 500,000 versions in all, counted while the stream is read
(Q-NPM-139). One statement decides which names leave and which are withheld as
local, claimed, pinned or not proxied (Q-NPM-63; the table is on [data-and-secret-flow.md](data-and-secret-flow.md#the-audit-forward)),
and a name the caller may not read on the forwarding remote is withheld as not proxied too, so the answer and its notice do not tell
whether the remote fetched a name the caller's grants hide (Q-NPM-81; until 2026-11-08 they did).
The provider is `npm.audit.providerURL`, `https` without user info, query or fragment, else the remote's upstream URL; the request goes
through the remote's upstream client with its egress, TLS, redirect and credential rules, within `npm.audit.timeout` (default 30 s, 1 to
300 s, shortened to the replica's shutdown bound). The engine's exchange takes no fetch slot and neither reads nor moves the remote's
circuit ([internal/proxy/exchange.go](../../internal/proxy/exchange.go)). The provider's answer is passed to the client within 128 MiB with
`Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, and an `npm-notice` naming the count of withheld names.

## The search

`GET -/v1/search` ([R-NPM-037](../spec/formats/npm.md#r-npm-037--search), [search.go](../../internal/formats/npm/search.go)) needs `read` on
the repository addressed and tells a caller only of names it could fetch there. Every match is decided before it is counted, so neither
the hits nor `total` tell of a name the caller may not see:

```mermaid
flowchart LR
  Q[text, scope:, keywords:] --> M[matches of each member<br/>in resolution order]
  M --> V{exposure and<br/>delivery rules admit<br/>name and latest?}
  V -- no --> X[dropped]
  V -- yes --> R{caller reads<br/>the name there?}
  R -- no --> X
  R -- yes --> K{patterns, claims,<br/>pin rules keep it away?}
  K -- yes --> X
  K -- no --> H[hit, from the first member<br/>that supplies it]
```

- A remote searches only the documents it stores and never sends the text upstream; the upstream catalogue is the management API's
  ([remote-curation.md](remote-curation.md)).
- The text never reaches the database as text: it is folded in Go into words of letters and digits, so no operator of PostgreSQL's
  query syntax passes ([textfold](../../internal/textfold/textfold.go) `PrefixQuery`). At most 32 terms count, `size` is at most 250 and
  `from` beyond 5,000 reads nothing (Q-NPM-100).
- A search decided name by name reads at most 50,000 matches and answers 400 beyond
  ([H-3531](../spec/formats/npm.md#h-3531--a-search-whose-hits-are-decided-name-by-name-reads-at-most-50000-matches)); only a local
  repository the caller reads whole, without a view or patterns, is counted and paged by the database.
- The answer carries `Cache-Control: no-store`: it is per caller.

## The build tool's lookup

`GET /api/v1/projects/{p}/repositories/{r}/npm/packages/{name}/versions/{version}`
([R-NPM-039](../spec/formats/npm.md#r-npm-039--build-tool-integration-surface), [lookup.go](../../internal/formats/npm/lookup.go)) needs
`read` on the package before the repository is looked up, so an invisible repository answers as an unknown one. It then decides as the
tarball's download does: the virtual repository's plan of the tarball (patterns, claims, pin rules, the members the caller reads), the
read scope per member and a remote's delivery rules. A version that fails any of them answers the same 404 as one that does not exist,
and `repository` names only a member the caller may read. It reads stored rows only: no upstream request, no cache fill.

## The reindex

`POST …/reindex` needs `manage` on the repository ([R-NPM-035](../spec/formats/npm.md#r-npm-035--recalculate-npm-metadata),
[reindex.go](../../internal/formatdata/npm/reindex.go)). On a local repository the job reads every live version's stored tarball with a
publish's reader and limits, on a `worker` and outside any transaction, and writes only what a publish derived from it: the file count,
the unpacked size, the install-script and shrinkwrap flags, the README and the server's members of the stored manifest. It never writes
an `integrity` or stored bytes; a tarball whose bytes lack their integrity, or that the reader refuses, is left as stored and reported
([Q-NPM-107](../spec/formats/npm.md#q-npm-107--a-reindex-writes-the-tarballs-facts-into-the-columns-and-the-stored-manifest-and-leaves-an-unreadable-version-as-stored)).
A remote or virtual repository is refused (`422 not_applicable`). One reindex per repository waits or runs at a time
(409 `reindex_running`), so a holder of `manage` cannot queue more than one pass of reads.

## External dependencies

A virtual repository whose `npm.externalDependencies` names generic remotes of its project rewrites the tarball URL dependencies those
remotes fetch exactly as written to its own `-/external/<key>/…` route
([R-NPM-034](../spec/formats/npm.md#r-npm-034--external-dependency-rewrite), [external.go](../../internal/formats/npm/external.go)).

| Step | What is decided | By whom | Answer |
|---|---|---|---|
| 1 | `read` on the virtual repository | the dispatcher's coarse check of `npm.external.get` | 404 or 403 |
| 2 | The key is in the list and names a generic remote of the project that serves today | `handleExternal` | npm's 404 |
| 3 | `read` on the remote, for the caller, with the endpoint's exposure; the Bastion marks the answer as `files.get` of the remote | `Host.Files().ServeFile` → `Dispatcher.ServeFiles` ([handover.go](../../internal/api/dispatch/handover.go), ADR-525) | the remote's 404 or 403, a problem body |
| 4 | The fetch, the cache, the egress rules, the gates and the download limits of the remote | the generic format's route | as for `/files/` |

A write refuses a key that names no generic remote of the project (`422 unknown`,
[Q-NPM-112](../spec/formats/npm.md#q-npm-112--a-key-is-checked-when-it-is-written-and-again-when-a-document-is-served)); a key whose
remote goes away later is skipped, its URLs go to their upstream again, and each replica logs that once
([Q-NPM-122](../spec/formats/npm.md#q-npm-122--a-key-whose-remote-went-away-is-logged-once-per-process-and-key)).

The virtual repository's own grants never stand in for the remote's: a reader of the virtual repository who may not read the remote gets
the rewritten URL in the document and a refusal on it. Only URLs below an upstream an administrator gave a remote are rewritten, and the
remote sends no query or user information (Q-NPM-113), so the rewrite reaches no host the remote's own configuration does not.

## What the audit trail and the journal record

The state changes are written in the transaction of the change ([R-NPM-044](../spec/formats/npm.md#r-npm-044--npm-audit-events-and-metrics),
[events_npm.go](../../internal/audit/events_npm.go), [store.go](../../internal/formatdata/npm/store.go)):

| Event | Written by | Journal |
|---|---|---|
| `npm.publish` (with `tag`, `latest_guard`, the claim of a first version; the reason `retry_acknowledged` for an acknowledged retry) | the publish commit | no |
| `repository.remote_package_shadowed` | a first version published on the strength of `manage` over a name a remote member serves | no |
| `npm.publish.manifest_mismatch` (asynchronous; outcome `failure` in `reject` mode) | step 7 of a publish | no |
| `npm.unpublish` | the removal of a version by any road | yes: `{"repositoryId", "package", "version", "integrity", "source", "actorId"}`, identifiers and a digest, no secret |
| `npm.version.restored` | a restore from the trash can | yes: the same without `source` |
| `npm.dist_tag.set`, `npm.dist_tag.delete` (with the previous version) | a tag write | yes: `{"repositoryId", "package", "tag"}`, a set with `version` and `integrity`; none for the `latest` a restore from the trash can gives |
| `npm.remote.version_removed` | a fill that unlists versions: one event each, or one with `count` and the first 100 names (`versions`) for more than 100 ([Q-NPM-138](../spec/formats/npm.md#q-npm-138--more-than-100-versions-gone-at-once-are-one-audit-event)) | no |

A restore's replay applies only signed entries
([backup-and-restore.md](backup-and-restore.md#the-revocation-journal)) and checks both against the restored database ([journal_replay.go](../../internal/formatdata/npm/journal_replay.go),
[R-NPM-047](../spec/formats/npm.md#r-npm-047--npm-data-in-backups-and-restores),
[Q-NPM-134](../spec/formats/npm.md#q-npm-134--npms-files-follow-the-platforms-journal-and-its-own-events-mirror-the-numbers-and-the-tags)):

| Entry | Acts on | A wrong one costs |
|---|---|---|
| `npm.unpublish` | a local npm repository; takes the number, unless it is stored with other bytes than the entry names | the number, for good where no version holds it; a stored version until an administrator deletes its tarball and restores it from the trash can |
| `npm.version.restored` | the tombstone of exactly the integrity it names | a number that is free, or the bytes stored below it served again; never other bytes |
| `npm.dist_tag.set` | a version the package's document holds with the bytes the entry names | a tag, `latest` included, on another version the repository serves, until somebody sets it again |
| `npm.dist_tag.delete` | a tag other than `latest` | the tag, until somebody sets it again |
| `npm.deprecate` | a version as for a tag | a message set, changed or cleared |

The files follow the platform's entries ([backup-and-restore.md](backup-and-restore.md#what-the-format-handlers-of-the-journal-do-with-an-entry)).
What a restore still loses is H-51.

## What this does not cover

- [H-31](../spec/formats/npm.md#h-31--trusted-publishing-widens-the-set-of-credentials-that-can-publish): trusted publishing widens the set of credentials that can publish; live, the exchange is on by default.
- [H-32](../spec/formats/npm.md#h-32--locally-published-npm-packages-carry-no-registry-signature): locally published packages carry no registry signature in an installation without a signing identity; with one, only in the moments before the job signs a version ([signatures.md](../spec/signatures.md) R-SIG-050).
- [H-33](../spec/formats/npm.md#h-33--takedown-delay-and-earlier-downloads): with the default, an upstream's takedown never reaches the cache and a malicious version none of the gates knows stays served; with `serveRemovedVersions` false a takedown takes effect after the metadata period; earlier downloads stay.
- [H-34](../spec/formats/npm.md#h-34--audit-forwarding-discloses-the-dependency-set): audit forwarding discloses the dependency set.
- [H-51](../spec/formats/npm.md#h-51--a-restore-loses-the-npm-versions-newer-than-the-backup-and-the-acts-its-journal-does-not-hold): a restore loses the npm versions newer than the backup and the acts its journal does not hold.
- [H-4751](backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies): whoever holds the key ring can sign a journal entry that takes or frees a version number at the next restore.
- [H-3531](../spec/formats/npm.md#h-3531--a-search-whose-hits-are-decided-name-by-name-reads-at-most-50000-matches): a search whose hits are decided name by name reads at most 50,000 matches.
- [H-3571](../spec/formats/npm.md#h-3571--a-tarball-whose-bytes-lack-their-integrity-is-reported-only-in-the-reindexs-result): a tarball whose bytes lack their integrity is reported only in the reindex's result.
- [H-3603](../spec/formats/npm.md#h-3603--yarn-4-fetches-a-rewritten-external-dependency-without-a-credential): Yarn 4 fetches a rewritten external dependency without a credential.
- [H-3604](../spec/formats/npm.md#h-3604--a-rewritten-dependency-names-the-remote-to-every-reader-of-the-virtual-repository): a rewritten dependency names the remote to every reader of the virtual repository.
- [H-3892](../spec/formats/npm.md#h-3892--a-git-or-tarball-url-dependency-is-fetched-from-where-it-points): a git or tarball URL dependency is fetched from where it points, unless a listed generic remote covers the tarball URL.
- [H-5019](../spec/formats/npm.md#h-5019--an-npm-remote-passes-on-a-tarball-no-archive-rule-was-applied-to): an npm remote passes on a tarball no archive rule was applied to, a crafted one included; the page of a version whose tarball the reader refuses does not say so.
- [H-300](data-and-secret-flow.md#h-300--the-advisory-providers-answer-is-trusted-as-it-is): the advisory provider's answer is trusted as it is.
- [H-301](data-and-secret-flow.md#h-301--a-replica-holds-up-to-four-audit-bodies-in-memory): a replica holds up to four audit bodies in memory.
- [H-302](data-and-secret-flow.md#h-302--pnpm-and-yarn-do-not-show-that-an-audit-was-partial): pnpm and Yarn do not show that an audit was partial.
