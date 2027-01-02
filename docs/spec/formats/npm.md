# npm registry

Status: built; R-NPM-034 (the external dependency rewrite, built on 2026-12-14), R-NPM-022 (trusted publishing, built on 2026-12-14), R-NPM-035 (the recalculation of npm metadata, built on 2026-12-14),
R-NPM-039 (the build-tool lookup, built on 2026-12-14), R-NPM-037 (search, built on 2026-12-13), R-NPM-049 (the upstream catalogue and the delivery rules of a remote,
[remote-curation.md](../remote-curation.md)) and R-NPM-036 (a deploy of a tarball without the npm client, through `/files/` and the
screen's **Upload package**) are built

This page specifies how Quader speaks the npm registry protocol for local, remote and virtual
npm repositories: the endpoints below `/api/npm/<projectKey>/<repoKey>/`, how the npm format plug-in classifies
requests, how package documents are generated, cached and merged, how publish, dist-tags,
deprecation and unpublish change state, how a remote repository fetches and validates npm
metadata, how a virtual repository merges members, how npm behaves when requests reach `web`
replicas at random, while Valkey is unavailable and across a backup and restore, and the client
acceptance tests that gate the format. It is the npm half of the format plug-in contract: generic
semantics live on the owner pages and are referenced, not repeated.

| Topic | Owner |
|---|---|
| Repository model, include/exclude patterns, virtual resolution, merged-metadata cache, deployment target, priority members, pin rules and namespace claims, every remote setting (cache periods, negative cache, refresh timeout, circuit, egress, redirects, size limits, integrity policy, URL rewriting, upstream credentials) | [repositories-and-proxy.md](../repositories-and-proxy.md) |
| Blob store, packages, versions and items tables, upload pipeline, trash can, garbage collection | [storage.md](../storage.md) |
| Credential sources, 401 challenges, tokens, anonymous access, npm web login, legacy login and logout | [identity-and-authentication.md](../identity-and-authentication.md) |
| Actions per npm operation, virtual gate, 403/404 decisions, package ownership | [authorization.md](../authorization.md) |
| GitLab ID-token validation and identity mappings | [ci-federation.md](../ci-federation.md) |
| Audit event storage, jobs, metrics conventions | [operations-and-observability.md](../operations-and-observability.md) |
| Client setup dialog, management API conventions | [api-and-ui.md](../api-and-ui.md) |
| Format plug-in interface, configured public base URL, trusted reverse proxies, process roles, in-process caches and the change log, Valkey usage and degradation, cross-replica request collapsing, no state between requests, graceful shutdown | [architecture.md](../architecture.md) |
| Backup contents, export classes, revision columns, restore fix-ups | [backup-and-restore.md](../backup-and-restore.md) |
| Node drain, role split and web pools, transaction-mode pooler, revocation journal | [ha-and-helm.md](../ha-and-helm.md) |
| Endpoints: per-endpoint hosts and base URLs, accepted credentials, exposure rules and the exposure adapter that R-NPM-048 implements | [endpoints.md](../endpoints.md) |

Covers: every MVP and P1 entry of the npm format catalog
[features/formats/npm.md](../../features/formats/npm.md), and the npm-specific parts of
[features/remote-repositories.md](../../features/remote-repositories.md),
[features/repositories.md](../../features/repositories.md),
[features/formats/README.md](../../features/formats/README.md),
[features/identity-and-access.md](../../features/identity-and-access.md),
[features/access-tokens.md](../../features/access-tokens.md),
[features/oidc-ci-integration.md](../../features/oidc-ci-integration.md),
[features/search-and-query.md](../../features/search-and-query.md) and
[features/ui-inventory.md](../../features/ui-inventory.md).

Conventions on this page:

- `https://quader.example.com` is the public base URL *(example)*; `web` is an example project key, and
  `npm-local`, `npm-remote` and `npm-all` (virtual, members `npm-local` then `npm-remote`, deployment target
  `npm-local`) are example repository keys of that project; `@acme` is an example internal scope;
  `${QUADER_TOKEN}` is a Quader token (INV-8). A repository named outside its project is written
  `<projectKey>/<repoKey>` (`web/npm-local`).
- The *registry URL* of a repository is `<public base URL>/api/npm/<projectKey>/<repoKey>/`, always with a
  trailing slash. Paths in tables are relative to it unless marked **host root**.
- `{name}` is a package name; in request paths it may arrive as `@scope%2fname`, `%40scope%2fname`
  or `@scope/name` (R-NPM-002).
- External references: npm's registry documentation
  ([REGISTRY-API.md](https://github.com/npm/registry/blob/main/docs/REGISTRY-API.md),
  [package-metadata.md](https://github.com/npm/registry/blob/main/docs/responses/package-metadata.md)),
  [npmrc](https://docs.npmjs.com/cli/configuring-npm/npmrc),
  [npm config](https://docs.npmjs.com/cli/using-npm/config),
  [pnpm settings](https://pnpm.io/settings),
  [Yarn settings](https://yarnpkg.com/configuration/yarnrc),
  [SemVer 2.0.0](https://semver.org/spec/v2.0.0.html),
  [Subresource Integrity](https://www.w3.org/TR/SRI/),
  [RFC 9110](https://www.rfc-editor.org/rfc/rfc9110). Client behavior stated on this page was
  checked against the linked client sources on 2026-10-28.

## Protocol surface

### R-NPM-001 · Registry endpoint, routing and repository classes
Priority: **MVP** · Covers: PKG-NPM-001, PKG-NPM-002, PKG-NPM-056, REPO-005

Every npm repository, whatever its class, MUST answer the npm registry protocol under its registry
URL `/api/npm/<projectKey>/<repoKey>/` (INV-6). A request for a project or a repository key that does not
exist, for a project the caller cannot see, or for a repository whose format is not npm, answers 404 with the
npm error body (R-NPM-005); a hidden project answers exactly like a missing repository. `/api/npm/<projectKey>`
alone (one segment after the format) answers 404. A `%` in the project or repository segment is refused
before any lookup ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-002).

- The router MUST work on the escaped request path (Go: `URL.EscapedPath()`), never on a path in
  which `%2f` has already become `/` or that has been cleaned, so `@scope%2fname` and
  `@scope/name` reach the same handler (R-NPM-002).
- The first two segments after `/api/npm/` are the project key and the repository key; the paths below
  are relative to the registry URL behind them. A first path segment of `-` is reserved for protocol operations (`-/ping`, `-/whoami`, `-/v1/…`,
  `-/package/…`, `-/user/…`, `-/npm/v1/…`, `-/external/…`). Anything else is a package name: one
  segment for an unscoped name; for a name starting with `@`, two segments or one segment
  containing `%2f`.
- Behind the name the suffixes are: none (package document), `/{version-or-tag}` (single-version
  document), `/-/{file}.tgz` (tarball), `/-rev/{rev}` and `/-/{file}.tgz/-rev/{rev}` (revisioned
  writes).
- `GET` on the registry URL itself answers 200 `{}`. Every `GET` route also answers `HEAD`.
- One prefix at the **host root** of the public base URL belongs to the npm plug-in (INV-6,
  Q-NPM-1): `/-/npm/v1/oidc/token/exchange/package/` (R-NPM-022, P1). npm builds that URL against
  the host root of the registry URL, not its path, so it cannot live below `/api/npm/<projectKey>/<repoKey>/`;
  it needs no project or repository key, because the exchange is bound to a package by its path. The same
  exchange is also served below every registry URL (`-/npm/v1/oidc/token/exchange/package/{name}`),
  where Yarn 4 and current pnpm releases post it. Quader owns the host root of `server.base_url`,
  which is an origin without a path ([operations-and-observability.md](../operations-and-observability.md)
  R-OPS-005). Any other host-root path, npm's attestation path `/-/npm/v1/attestations/…` included,
  answers the generic 404 of [architecture.md](../architecture.md) R-ARCH-005; attestations are
  served below the registry URL ([signatures.md](../signatures.md) R-SIG-028, built).
- An operation the repository class cannot perform answers 405 with a reason (for example a
  publish to a remote repository).
- Endpoints npm defines but Quader does not implement answer **404** for `GET`, `PUT` and
  `DELETE`, and **501** for `POST`. npm's fetch layer retries `GET` and `PUT` on any 5xx and never
  retries `POST` ([make-fetch-happen](https://github.com/npm/make-fetch-happen/blob/main/lib/remote.js)),
  so a 5xx on a `GET` would cost the user retries, while 501 on a `POST` costs nothing and says
  what it means. This holds for npm. pnpm 10, 11 and 12 retry a 501 answer to their audit `POST` after
  10 seconds and after a minute (measured, Q-NPM-49); through a forwarding repository pnpm 11 and 12
  get the provider's answer (R-NPM-038), and pnpm 10, which asks npm 6's audit endpoints, keeps the
  501 (Q-NPM-65). A metadata `PUT` that is not built answers 404 for the same reason as any other
  `PUT`.

<details>
<summary>Endpoint map</summary>

| Method | Path | Requirement | local | remote | virtual |
|---|---|---|---|---|---|
| GET, HEAD | `{name}` | R-NPM-010, R-NPM-011 | yes | yes | merged |
| GET, HEAD | `{name}/{version-or-tag}` | R-NPM-014 (P1) | yes | yes | merged |
| GET, HEAD | `{name}/-/{basename}-{version}.tgz` | R-NPM-015 | yes | yes | resolved |
| PUT | `{name}` with a `.tgz` attachment | R-NPM-007 | yes | 405 | deployment target |
| PUT | `{name}` without a `.tgz` attachment | R-NPM-018 (P1) | yes | 405 | deployment target |
| PUT | `{name}/-rev/{rev}` | R-NPM-017 | yes | 405 | deployment target |
| DELETE | `{name}/-rev/{rev}`, `{name}/-/{file}.tgz/-rev/{rev}` | R-NPM-017 | yes | 405 | deployment target |
| GET | `-/package/{name}/dist-tags` | R-NPM-016 | yes | yes | merged |
| PUT, DELETE | `-/package/{name}/dist-tags/{tag}` | R-NPM-016 | yes | 405 | deployment target |
| GET | `-/ping`, `-/whoami` | R-NPM-019 | yes | yes | yes |
| POST | `-/v1/login` | R-NPM-020 (identity route `npm.login.web`) | yes | yes | yes |
| PUT, GET | `-/user/org.couchdb.user:{username}` | R-NPM-021 (identity routes `npm.login.legacy`, `npm.user.get`) | yes | yes | yes |
| DELETE | `-/user/token/{token}` | R-NPM-021 (identity route `npm.logout`) | yes | yes | yes |
| GET | `-/v1/search` | R-NPM-037 (P1) | yes | cached only | merged |
| POST | `-/npm/v1/security/advisories/bulk` | R-NPM-038 | 501 | yes | via member |
| POST | `-/npm/v1/security/audits/quick`, `-/npm/v1/security/audits` | R-NPM-038 | 501 | 501 | 501 |
| GET | `-/external/{remoteKey}/{path}` | R-NPM-034 (P1) | 404 | 404 | yes |
| POST | `/-/npm/v1/oidc/token/exchange/package/{name}` (**host root**) | R-NPM-022 (built, [Q-NPM-108](#q-npm-108--the-exchange-routes-are-the-composition-roots-and-look-up-no-repository)) | — | — | — |
| POST | `-/npm/v1/oidc/token/exchange/package/{name}` | R-NPM-022 (built; below any two keys, [Q-NPM-108](#q-npm-108--the-exchange-routes-are-the-composition-roots-and-look-up-no-repository)) | yes | yes | yes |
| GET | `-/npm/v1/keys`, `-/npm/v1/attestations/{name}@{version}` | [signatures.md](../signatures.md) R-SIG-028 (built; routes `npm.keys.get`, `npm.attestations.get`) | `{"keys": []}`; the stored provenance bundle when it verified against the public Sigstore, also one held to another repository (R-SIG-084), else 404 | the upstream's, stored for the metadata period | the union of the members' keys; the attestations of the first member that has them, in resolution order |
| GET | `-/npm/v1/tokens…`, `-/npm/v1/user`, `-/org/…`, `-/team/…`, `-/package/{name}/access`, `-/package/{name}/visibility`, `-/package/{name}/collaborators`, `-/all` | Deferred | 404 | 404 | 404 |
| POST | `-/stage/package/{name}` | Deferred | 501 | 501 | 501 |

The web-login poll URL lives outside the registry URL (R-NPM-020). The registry URL's `{}`, a local repository's dist-tags, the keys and
the attestations carry a strong `ETag` of their body and answer `If-None-Match` with `304` (`writeTagged`), as the package document does with
its own validator, so a client or a Bastion revalidates them ([bastion.md](../bastion.md) R-BAS-058).

</details>

Acceptance criteria:

- `curl -s https://quader.example.com/api/npm/web/npm-all/` answers 200 `{}`;
  `curl -s -o /dev/null -w '%{http_code}' https://quader.example.com/api/npm/web/does-not-exist/lodash`,
  the same request for a project that does not exist (`…/api/npm/nope/npm-all/lodash`) and
  `…/api/npm/web` each print `404`.
- `npm view lodash version` with `--registry` set to `…/npm-local/` (holding lodash, published
  there by a `manage` holder because the test upstream serves it,
  [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048), `…/npm-remote/` and
  `…/npm-all/` succeeds in each case.
- `npm publish --registry https://quader.example.com/api/npm/web/npm-remote/` fails with `E405` and
  a message naming the repository as remote.
- A `HEAD` on a package document returns the same `ETag` as the `GET`.

### R-NPM-002 · Package names and scoped-name encoding
Priority: **MVP** · Covers: PKG-NPM-003, PKG-NPM-004

- Every path that carries a package name MUST accept the scope separator as `/`, `%2f` and `%2F`,
  and a leading `%40` as `@`. The name is percent-decoded exactly once and then matched exactly
  and case-sensitively; legacy upstream names with capitals are served unchanged. The normalized
  name (scoped as `@scope/name`) is the package name of the request descriptor
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-003) and the coordinate of
  [authorization.md](../authorization.md) R-AUTHZ-005.
- A decoded name with an empty, `.` or `..` segment, a NUL byte or another control character, a bidirectional control,
  a backslash, a `%`, more than one `/`, bytes that are not valid UTF-8, more than 512 bytes, or
  the single character `-` MUST be rejected with 400 before any lookup (Q-NPM-14). No npm name contains `%`; a name that still
  carries one after the single decoding step is a second layer of escapes aimed at an upstream
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-025).
- Names of **newly published** packages (R-NPM-007, R-NPM-036) MUST satisfy npm's rules for new
  names ([validate-npm-package-name](https://github.com/npm/validate-npm-package-name)): 1 to 214
  characters including the scope; lower case; URL-safe (each of scope and name unchanged by
  `encodeURIComponent`); none of `~'!()*`; neither the scope nor the name starts with `.`, `_` or
  `-` (Q-NPM-14); no leading or trailing whitespace; an unscoped name is not a Node.js core module
  name, `node_modules` or `favicon.ico`. Violations answer 400. The implementation is
  [internal/formats/npm/name](../../../internal/formats/npm/name/name.go).
- A new name that equals an existing name of the same local repository once both are lower-cased
  and stripped of `-`, `_` and `.`, without being that name, MUST be rejected with 400. This keeps
  look-alikes from appearing next to an internal package; remote and virtual repositories serve
  upstream names unchanged. The scope is compared the same way: `@ac-me/kit` and `@acme/kit` are one name to this rule, to an
  owner and to a reservation of the exact name; a reservation `@acme/*` covers the scope as it is written. A reservation of an exact name and an owner of a name decide who starts its
  look-alikes; a reservation with `*` covers names as they are written
  ([Q-NPM-59780](#q-npm-59780--an-exact-reservation-covers-the-look-alikes-of-its-name),
  [authorization.md](../authorization.md) R-AUTHZ-018 rule 1).

Acceptance criteria:

- `curl …/npm-all/@acme%2fui`, `…/npm-all/@acme/ui` and `…/npm-all/%40acme%2Fui` return
  byte-identical bodies with the same `ETag`, also through the Helm chart's Ingress.
- `npm publish` of `Acme-UI` fails with 400; publishing `acme_ui` fails with 400 when `acme-ui`
  exists in the target repository.
- `npm view JSONStream version` through `npm-remote` succeeds.
- `curl …/npm-remote/a%2525b` answers 400, and the test upstream records no request.

### R-NPM-003 · Request classification
Priority: **MVP** · Covers: PKG-NPM-034, PKG-NPM-047

The npm plug-in produces the request descriptor of
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-003 for every npm request. This
table is the normative answer to "which npm paths are metadata":

| Request | Canonical path | Kind | Variant | Package, version |
|---|---|---|---|---|
| `GET {name}` | `<name>` | `metadata` | `full` or `abbreviated` (R-NPM-011); `?write=true` is `write-read` and never cached | name |
| `GET {name}/{version-or-tag}` | `<name>/<version-or-tag>` | `metadata` | `full` | name, version if canonical |
| `GET {name}/-/{basename}-{version}.tgz` | `<name>/-/<basename>-<version>.tgz` | `artifact` | — | name, version; expected digests from the serving document (R-NPM-025) |
| `GET -/package/{name}/dist-tags` | `<name>` | `metadata` | `dist-tags` | name |
| publish, metadata `PUT`, `-rev` writes, dist-tag `PUT`/`DELETE`, tarball `DELETE` | `<name>` or the tarball path | `write` | — | name, version where present |
| `GET -/v1/search` | — | `search` | — | — |
| `POST -/npm/v1/security/advisories/bulk`, npm 6's `…/security/audits[/quick]` | — | `search`: forwarded, never cached (Q-NPM-62) | — | — |
| `GET -/external/{key}/{path}` | `-/external/<key>/<path>` | `artifact` of the generic remote it is handed to, which decides and serves it (R-NPM-034) | — | — |
| `-/ping`, `-/whoami`, login, logout | — | `other` | — | — |

Consequences:

- Repository include/exclude patterns (R-REPO-005) have the `name` subject on npm: they match the
  normalized package name, not the path. `@acme/*` admits the document, every tarball and the
  dist-tags of every `@acme` package; `acme-*` admits unscoped `acme-…` packages. Permission
  patterns (R-AUTHZ-005) use the same package-name syntax. Either way one rule covers a package's
  metadata and files, so the catalog's trap of a policy that admits the tarball but not the
  separately stored metadata (PKG-NPM-047) cannot occur.
- Permission path patterns (R-AUTHZ-005) are matched against the path the route decides on: `<name>` for the package
  document, a version document, the dist-tags and every write of the package as a whole, the tarball's path for a tarball
  (Q-NPM-80). `@acme/**` covers both. A version is decided as its package, and a pattern inside a package (`<name>/-/…`) is
  refused at the save ([authorization.md](../authorization.md) Q-AUTHZ-255); a write is decided on every file it writes or
  removes, the provenance bundle included (Q-NPM-83).
- Every stored tarball is an item at its canonical path (storage.md); raw access through
  `/files/<projectKey>/<repoKey>/<path>` (INV-6) uses the same path, and is refused wherever the npm tarball
  route refuses the tarball: a tombstoned version (R-NPM-015, R-NPM-047), or a version removed
  upstream in a remote with `serveRemovedVersions: false` (R-NPM-026), answers 404 on `/files` and on the cache view as well. Package documents are
  generated and have no item.
- The package document's canonical path `<name>` is the package-document path the npm catalog
  entry registers (R-REPO-003, written `n` there; R-NPM-023): upstream gone-marking (R-REPO-029)
  and the shadowing check's stored-state lookup and probe (R-REPO-048) use it.

Acceptance criteria:

- The resolution trace (`GET /api/v1/projects/web/repositories/npm-all/resolution?path=@acme/ui/-/ui-1.2.0.tgz`)
  reports kind `artifact` and package `@acme/ui`; for `path=@acme/ui` it reports `metadata`.
- With `excludePatterns: ["@acme/**"]` on `npm-remote`, neither `npm view @acme/ui` nor a tarball
  request for an `@acme` package reaches the test upstream.

### R-NPM-004 · Credentials, challenges and permissions on npm endpoints
Priority: **MVP** · Covers: PKG-NPM-005, PKG-NPM-006, PKG-NPM-007, TOK-033, TOK-034, IAM-005, IAM-021, IAM-022, IAM-023, IAM-024

Authentication is [identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-001,
R-AUTH-002, R-AUTH-033 and R-AUTH-037: a token as `Bearer` (npm `_authToken`, Yarn
`npmAuthToken`) or as Basic password with any username (npm keyed `_auth` or `username` plus
`_password`, Yarn `npmAuthIdent`); 401 with `WWW-Authenticate: Basic realm="quader"`, never with
the element `otp` or `ipaddress` (npm and pnpm switch to a one-time-password prompt or an
IP-restriction message on those). Authorization is [authorization.md](../authorization.md):
R-AUTHZ-007 is the normative action map for npm operations (`read`; `deploy` for a new version;
`delete` for unpublish; `deploy` for dist-tags and deprecation, because both change what clients
install; ownership checks per
R-AUTHZ-018), R-AUTHZ-008 the cache-fill rule, R-AUTHZ-009 the virtual gate and per-member reads,
R-AUTHZ-016 the 401/403/404 choice. This requirement adds what npm clients need on top:

- Clients attach credentials only to URLs under the registry URL they were configured with
  (npm and pnpm: longest `//host/path/:` key that prefixes the request URL; Yarn 1: same prefix
  plus `always-auth` or a scoped package; Yarn 2+: `npmAlwaysAuth`, or a scoped package). Every
  URL Quader places into an npm response (tarball URLs, rewritten external dependencies) MUST
  therefore lie under the registry URL of the repository that served the response, built from the
  configured public base URL ([architecture.md](../architecture.md)), never from a `Host` header
  that did not come through a trusted reverse proxy.
- Client setup instructions (R-NPM-041) MUST emit only keyed credential forms and add
  `always-auth=true` (Yarn 1) or `npmAlwaysAuth: true` (Yarn 2+) when the repository is not
  anonymously readable.
- The tag cleanup that follows an unpublish (R-NPM-016) is part of the `delete` and needs no
  `deploy`.

Acceptance criteria:

- With `registry=https://quader.example.com/api/npm/web/npm-all/` and
  `//quader.example.com/api/npm/web/npm-all/:_authToken=${QUADER_TOKEN}` in `.npmrc`, `npm install
  lodash` succeeds against a repository without anonymous read; without the second line it fails
  with `E401` and never prompts for a one-time password.
- `curl -u anything:${QUADER_TOKEN} …/npm-all/lodash` returns 200.
- A request with `Host: evil.example` gets a document whose `dist.tarball` URLs all start with
  `https://quader.example.com/api/npm/web/npm-all/`.
- The acceptance criteria of R-AUTHZ-007 to R-AUTHZ-009 pass with every gate row of R-NPM-045.

### R-NPM-005 · Error bodies and protocol headers
Priority: **MVP** · Covers: PKG-NPM-060

- Every error response on npm endpoints MUST carry `Content-Type: application/json` and
  `{"error": "<human-readable text>", "message": "<same text>", "code": "<code>"}`. npm prints
  `error` first ([npm-registry-fetch](https://github.com/npm/npm-registry-fetch/blob/main/lib/errors.js)),
  other clients read `message`; the status is authoritative.
- `code` carries the code the owning page defines (`credentials_required`, `invalid_token`,
  `path_not_admitted`, `no_deploy_target`, `populate_not_permitted`,
  `upstream_integrity_mismatch`, `egress_denied`, `foreign_host_denied`, `shadows_remote_package`,
  `shadow_check_unavailable`, …); the table lists the npm-specific codes and the generic
  `quota_exceeded` and, from M4b, vulnerability codes, whose npm behavior this page fixes:

| Status | `code` | When |
|---|---|---|
| 400 | `npm_invalid_name`, `npm_invalid_version`, `npm_invalid_tag`, `npm_bad_publish`, `npm_manifest_mismatch` | R-NPM-002, R-NPM-007, R-NPM-016 |
| 400 | `invalid_path` (generic) | A name and a version whose file name is longer than 255 bytes (R-NPM-007) |
| 403 | `vulnerability_blocked`, `vulnerability_data_missing` (generic, from M4b) | A download refused by [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-015, with `Cache-Control: no-store` and the text of R-VULN-016 |
| 405 | `npm_class_not_writable` | write to a remote repository |
| 409 | `npm_version_exists`, `npm_version_unpublished`, `npm_stale_rev` | R-NPM-008, R-NPM-009 |
| 413 | `npm_too_large` | The limits of R-NPM-007, R-NPM-017 and R-NPM-038 |
| 501 | `npm_audit_unavailable`, `npm_not_implemented` | R-NPM-038, unimplemented `POST` endpoints |
| 502 | `npm_invalid_upstream_document` | R-NPM-024 |
| 503 | `vulnerability_data_unavailable` (generic, from M4b) | An audit in mode `local` before Quader's npm advisory data is complete ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017) |
| 507 | `quota_exceeded` (generic, [storage.md](../storage.md) R-STOR-029) | A publish or raw deploy would exceed the target repository's or its project's storage quota, or the installation's capacity guard is at its refusal level (storage.md Q-STOR-7, R-STOR-029: `quota` and `scope` `system`). The `error` text names the limit: the repository (`<projectKey>/<repoKey>`) or the project, the bytes held and the quota. A publish is admitted with the length of its publish document, so it is refused slightly early at the quota's edge. npm retries the publish `PUT` on a `5xx` twice by default (after 10 s and 60 s), so `npm publish` reports it after about 70 s |

- `npm-notice` (a response header npm prints on any response,
  [npm-registry-fetch](https://github.com/npm/npm-registry-fetch/blob/main/lib/check-response.js);
  Yarn 2+ prints it only on error responses) is set only where this page says so (R-NPM-007,
  R-NPM-016, R-NPM-038) and, from M4b, where
  [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017 says so. npm declares it as a replay header of its
  Bastion facts (`Npm-Notice`), so that a Bastion, which passes an answer on with an allowlist of headers, passes the notice of
  an audit on ([bastion.md](../bastion.md) R-BAS-099 row 5).
- Request headers `npm-command`, `npm-session`, `npm-scope`, `npm-in-ci` and `npm-auth-type` are
  logged (R-NPM-044) and never used for decisions.

Acceptance criteria:

- `npm publish` of an existing version prints the Quader error text, not a bare `409 Conflict`.
- A contract test over all npm routes finds no `otp` element in any `WWW-Authenticate` header and
  no error response without the three body fields.

## Local repositories

### R-NPM-006 · Storage model
Priority: **MVP** · Covers: PKG-NPM-033, PKG-NPM-034, REPO-029, FMT-008

- A published version is a `packages` row, a `package_versions` row and one item, the tarball at
  its canonical path, as lead item ([storage.md](../storage.md) R-STOR-003). Tarball bytes live
  only in the blob store (INV-4). A provenance bundle sent with a publish is a second item of the
  version at `<name>/-/<basename>-<version>.sigstore`, committed in the same transaction as the tarball (Q-NPM-58).
- npm-owned state lives in the tables below. Package documents are not stored; they are rendered
  from these rows (R-NPM-010) and cached (R-NPM-013).
- The package's revision counter is `rev_seq` on storage.md's generic `packages` row
  ([architecture.md](../architecture.md) R-ARCH-009), not an npm column. npm keeps no second
  counter: the core reads only the generic column for read-your-writes and for the merged-metadata
  check (R-ARCH-012, R-ARCH-015), so every npm write that changes a package increments
  `packages.rev_seq` in its transaction.
- Because an npm file can only ever live on its canonical path, REPO-029's strict layout is
  permanently on and has no setting. REPO-029's signing-key settings per repository have no counterpart: Quader signs every local
  npm repository with the installation's one signing identity (PKG-NPM-037, [signatures.md](../signatures.md) R-SIG-050, built).
- The format properties `npm.name`, `npm.version` and, for scoped names, `npm.scope` are exposed
  read-only on every stored or cached tarball (FMT-008), derived from these rows.
- All npm state is in these PostgreSQL tables and in the blob store (INV-3, INV-4). Nothing npm
  needs is held only in Valkey or on a replica's disk; the replica-local spool holds the body of
  the request that is running and nothing else (INV-13, INV-18). Backup export classes and restore
  behavior of these tables are R-NPM-047.

Data model (sketch; `packages`, `package_versions`, `items`, `repositories` are storage.md's):

```sql
CREATE TABLE npm_packages (
  package_id     bigint      PRIMARY KEY REFERENCES packages (id) ON DELETE CASCADE,
  repo_id        bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name_fold      text        NOT NULL,            -- lower(name) without '-', '_', '.' (R-NPM-002)
                                                  -- no rev_seq here: packages.rev_seq (R-NPM-009)
  dist_tags      jsonb       NOT NULL DEFAULT '{}'::jsonb,  -- {"latest": "1.2.0", "next": "2.0.0-rc.1"}
  modified_at    timestamptz NOT NULL DEFAULT now(),
  search_vector  tsvector,                        -- R-NPM-037: folded name, keywords, description of
                                                  -- latest; NULL until written (ADR-488)
  search_scope   text        NOT NULL DEFAULT '', -- folded scope without '@', '' unscoped
  search_keywords text[]     NOT NULL DEFAULT '{}', -- folded keywords of latest
  UNIQUE (repo_id, name_fold)
);

CREATE TABLE npm_versions (
  version_id         bigint      PRIMARY KEY REFERENCES package_versions (id) ON DELETE CASCADE,
  manifest           jsonb       NOT NULL,        -- stored manifest (R-NPM-007), without dist.tarball
  integrity          text        NOT NULL,        -- 'sha512-<base64>'
  shasum             char(40)    NOT NULL,        -- SHA-1 hex
  deprecated         text,                        -- NULL = not deprecated
  file_count         integer     NOT NULL,
  unpacked_size      bigint      NOT NULL,
  has_install_script boolean     NOT NULL,
  has_shrinkwrap     boolean     NOT NULL,
  readme             text,                        -- R-NPM-010, extracted from the tarball at publish or by the description
                                                  -- of a version a remote cached, at most 64 KiB (R-NPM-051)
  readme_filename    text,                        -- the tarball's first top-level README, NULL without one
  publish_tag        text        NOT NULL,        -- dist-tag the publish request carried (R-NPM-007 step 4); '' for a
                                                  -- version a remote cached (R-NPM-050)
  published_at       timestamptz NOT NULL         -- PostgreSQL clock (R-NPM-012); the upstream's time[version] for a
                                                  -- version a remote cached
);
-- A version a remote repository cached has its row too (R-NPM-050), from its entry in the stored document; it is told
-- from a published one by the class of its repository, and it has no npm_packages row and no tombstone.

CREATE TABLE npm_tombstones (                     -- outlives trash and permanent removal (R-NPM-008)
  repo_id        bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name           text        NOT NULL,
  version        text        NOT NULL,
  integrity      text        NOT NULL,
  source         text        NOT NULL CHECK (source IN ('unpublish', 'move')),
  unpublished_at timestamptz NOT NULL,             -- time of the unpublish or the move out
  unpublished_by uuid        NOT NULL,             -- its actor
  PRIMARY KEY (repo_id, name, version)
);
```

Acceptance criteria:

- After `npm publish` of `@acme/ui@1.2.0` to `npm-local`,
  `curl -sI https://quader.example.com/files/web/npm-local/@acme/ui/-/ui-1.2.0.tgz` returns 200 and
  the item API shows properties `npm.name=@acme/ui`, `npm.version=1.2.0`, `npm.scope=@acme`.

### R-NPM-007 · Publish
Priority: **MVP** · Covers: PKG-NPM-015, PKG-NPM-057

`PUT {name}` whose `_attachments` holds a `.tgz` entry publishes one version (`npm publish`,
`pnpm publish`, Yarn 1 `yarn publish`, Yarn 2+ `yarn npm publish`; request shape from
[libnpmpublish](https://github.com/npm/cli/blob/latest/workspaces/libnpmpublish/lib/publish.js)):

```json
{
  "_id": "@acme/ui",
  "name": "@acme/ui",
  "dist-tags": { "latest": "1.2.0" },
  "versions": {
    "1.2.0": {
      "name": "@acme/ui", "version": "1.2.0", "dependencies": { "react": "^19.0.0" },
      "dist": { "integrity": "sha512-…", "shasum": "…", "tarball": "http://…/@acme/ui/-/@acme/ui-1.2.0.tgz" }
    }
  },
  "access": null,
  "_attachments": {
    "@acme/ui-1.2.0.tgz": { "content_type": "application/octet-stream", "data": "<base64>", "length": 48213 },
    "@acme/ui-1.2.0.sigstore": { "content_type": "application/vnd.dev.sigstore.bundle+json;version=0.3", "data": "…", "length": 5012 }
  }
}
```

Processing:

1. Authorize per R-AUTHZ-007 (`deploy` and ownership) on the target: the local repository, or a
   virtual repository's deployment target (R-NPM-029). Remote repositories answer 405. The
   target's include patterns apply (R-REPO-005, 403 `not_admitted`). The first publish of a
   name that a remote member of a containing virtual repository serves is subject to the
   shadowing check of [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-048
   (403 `shadows_remote_package`, 503 `shadow_check_unavailable`); the canonical path it checks
   and probes is the package document `<name>`, npm's registered package-document path (R-NPM-003).
   The ownership rule of R-AUTHZ-018 is asked here too, before a byte of the body is read, as a
   read-only question that claims nothing (Q-NPM-56); the commit transaction decides again under
   the claim row lock, and that decision is the one that counts. A publish that finds a live
   version at the shadowing check and a first version at the commit, because an unpublish took
   the last version in between, answers 503 `shadow_check_unavailable` and the client retries
   (Q-REPO-118).
2. Stream the body through the upload pipeline ([storage.md](../storage.md) R-STOR-004): the
   attachment's base64 MUST be decoded straight into the spool while all digests are computed;
   the decoded tarball MUST NOT be held in memory. `npm.publish.max_tarball_size` caps the tarball,
   the body is capped at the base64 form of it plus the metadata budget of the scanner (768 KiB)
   and the base64 form of the largest provenance bundle (256 KiB, 342 KiB encoded), 1,110 KiB in
   all (Q-NPM-53); beyond: 413. From P1, admission also refuses a
   publish over the target repository's or its project's storage quota with 507
   `quota_exceeded` ([storage.md](../storage.md) R-STOR-029, R-NPM-005).
3. Validate (400 unless noted):
   - `name` equals the decoded path name and satisfies R-NPM-002;
   - `versions` holds exactly one entry, `dist-tags` exactly one entry pointing to it; the tag is
     not a valid SemVer range and matches `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`;
   - the version is valid SemVer 2.0.0 and equal to its canonical form without build metadata
     (`semver.Parse` on the version after `semver.Clean`, Q-NPM-15);
   - the file names `<basename>-<version>.tgz` and `.sigstore` have at most 255 bytes, as every segment of a path (R-ARCH-005): a name
     and a version that are too long together answer 400 `invalid_path`, which says so with the length, also for a deploy (R-NPM-036);
   - exactly one attachment ends in `.tgz`, its decoded length equals `length`; at most one more,
     ending in `.sigstore` (stored, not interpreted; PKG-NPM-024 is deferred);
   - `dist.integrity` and `dist.shasum`: at least one present; every `sha512` entry of the SRI
     value and the SHA-1 MUST match the computed digests (mismatch: 409, R-STOR-004);
   - the tarball is a tar, gzip-compressed or plain (Q-NPM-7690): what starts with gzip's magic is read as gzip alone, anything else as a
     plain tar if its first header carries the magic `ustar`. An entry's *install path* is its name without the first path component, as npm's
     extractor computes it: it removes that component as it is written and resolves the rest against the target folder
     ([pacote](https://github.com/npm/pacote/blob/main/lib/fetcher.js), `strip: 1`;
     [node-tar](https://github.com/isaacs/node-tar/blob/main/src/unpack.ts)). So that Quader checks the package a client installs,
     each of these answers 400 `npm_bad_publish` when broken (Q-NPM-18, Q-NPM-141, Q-NPM-7690):
     - a name is relative and holds no backslash, no empty and no `..` component; a folder's may end in one `/`;
     - all entries MUST share one first component, taken as it is written; it is not `.`: npm installs `./package/package.json` as
       `package/package.json` inside the package, not as its manifest;
     - after the first component a `.` is left out: `package/./dist/a.js` has the install path `dist/a.js`. A folder's name may also end
       in one, a file's may not. Every later rule works on the install path so cleaned, that of a hard link's target included;
     - the install path `package.json` is there and is a regular file, no link; its `name` and `version` equal the manifest's;
     - an install path has one entry, but a regular file may come again with the same size and SHA-256: whichever copy an extractor keeps,
       it is the file Quader read. A copy that differs is refused, because readers do not agree on which copy they keep: the file a
       validator read could be another than the one installed; so is a second link, and any two entries of different types. An
       equal copy counts against every bound below and in `dist.fileCount` and `dist.unpackedSize`, as on npmjs.com, and once in what
       Quader reads from the files. A folder may come again, the package folder too: it is one folder, and each entry counts as one;
   - further archive rules, so that two readers cannot resolve the archive differently (Q-NPM-18), each answering 400
     `npm_bad_publish`: a compressed file is one gzip member, and nothing but zero padding follows it
     ([Q-ARCH-1601](../architecture.md#q-arch-1601--only-zero-padding-may-follow-the-gzip-stream-of-an-archive)) or the end of the tar
     archive; an entry is a regular file, a directory, a symbolic link or a hard link (no device, FIFO or sparse file); a PAX global header is
     refused but for the one `git archive` writes first, which is passed over and counts as an entry
     ([Q-ARCH-1599](../architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it)); before an entry
     stands at most one PAX header, or one GNU long name and one GNU long link
     ([Q-ARCH-1600](../architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind)), the PAX header in a form every
     reader reads alike ([Q-ARCH-48930](../architecture.md#q-arch-48930--a-pax-header-is-refused-in-the-forms-that-readers-of-a-tar-do-not-read-alike)); a name is valid UTF-8
     without control characters; a symbolic link has a relative target that stays
     inside the package, a hard link names another entry below the same first component, no
     entry lies below a link, and no link target passes through another link of the archive
     (a link may name another link as the last component of its target; Q-NPM-55); no entry lies below a regular file, and no regular file has the
     install path of a folder; an entry at the top that some file system takes for `package.json` (another letter case, a dot or a
     space at its end, a letter of another script that folds to one of its own, its data stream `package.json::$DATA`) is refused; a named
     stream such as `package.json:Zone.Identifier` is a file of its own ([Q-NPM-46410](#q-npm-46410--packagejson-has-one-spelling-at-the-top-of-a-tarball));
   - reading stops at `npm.publish.max_unpacked_size` or `npm.publish.max_tar_entries` (413). Both
     bound a streaming pass that counts entries and sums their sizes without keeping content, and
     it additionally bounds what a stream can cost (Q-NPM-17): the decompressed bytes (a header
     that declares more than the limit is refused before its content is inflated, and a stream
     that inflates beyond it is cut off), the bytes of entry names kept, a name of more than
     1,024 bytes, and a gzip header of more than 64 KiB. `package.json` is read into memory only
     within the limits of [architecture.md](../architecture.md) R-ARCH-028: 1 MiB (413 when the
     header declares more, before a byte is read), a JSON nesting depth of 64, and a compression
     ratio of 100:1 (413). The whole archive may inflate to at most 100 times the compressed
     bytes the inflater has consumed plus 64 MiB (413; Q-NPM-54, Q-NPM-3460). The README is read up to 64 KiB,
     the rest is skipped. What the reader keeps of the archive's entries is charged to the replica's memory guard before it is kept;
     without room the request ends with `503 server_busy` and nothing is stored
     ([Q-NPM-33570](#q-npm-33570--npms-pass-over-a-tarball-charges-what-it-keeps-of-the-entries-itself));
   - manifest consistency (`npm.publish.manifest_consistency`, Q-NPM-6): `dependencies`,
     `optionalDependencies`, `peerDependencies`, `peerDependenciesMeta`, `bundleDependencies`,
     `bin`, `os`, `cpu`, `engines` and the scripts `preinstall`, `install`, `postinstall` MUST be
     equal in the request manifest and the tarball's `package.json`. Clients send a normalized
     manifest while the tarball carries the raw file: npm runs `@npmcli/package-json` `fix()` and
     then `prepare()` on a directory, and `prepare()` alone on a tarball, which is how pnpm 10
     publishes (it packs and runs `npm publish <tarball>`); Yarn 1 applies its own normalization
     ([npm publish](https://github.com/npm/cli/blob/latest/lib/commands/publish.js),
     [normalize.js](https://github.com/npm/package-json/blob/main/lib/normalize.js), verified in
     npm 11.17.0 with `@npmcli/package-json` 7.0.5, pnpm 10.34.9 and Yarn 1.22.22). Quader therefore
     applies the union of these steps, each idempotent, to **both** sides and compares the results;
     the stored manifest stays the request's (below). The steps that touch the compared fields:
     - `name` trimmed and `version` cleaned as semver's loose `clean()` does (`v1.2.3` becomes
       `1.2.3`), also for the `name` and `version` check above; a `name` or `version` of the
       tarball's `package.json` that differs from the request's answers 400
       `npm_manifest_mismatch` in `reject` and in `warn` mode alike (Q-NPM-19);
     - `bundledDependencies` renamed to `bundleDependencies`; `true` expanded to the names of
       `dependencies`; an object reduced to its keys; `false`, an empty list and absence equal;
       non-string members dropped; a bundled name missing from `dependencies` added there with
       range `*`;
     - `bin` given as a string (key: the name) or an array (keys: base names) turned into an
       object; keys reduced to their base name; targets made relative and cleaned the way npm does
       (backslashes to `/`, `./`, `..` and repeated `/` resolved); non-string or empty entries
       dropped; `directories.bin` expanded from the tarball's entries when `bin` is absent;
     - in `scripts`, non-string entries dropped and a leading `node_modules/.bin/` (also with `./`
       or backslashes) removed; an `install` script `node-gyp rebuild` added when the tarball
       holds a top-level `*.gyp` file, there is neither `install` nor `preinstall` and `gypfile` is
       not `false` (npm), or when it holds a top-level `binding.gyp` and there is no `install`
       (Yarn 1, which ignores `preinstall` and `gypfile`);
     - `dependencies` and `optionalDependencies` given as a string or array turned into objects;
       in `dependencies`, non-string ranges removed and hosted-git shorthands (`github:`,
       `gitlab:`, `bitbucket:`, `sourcehut:`, `user/repo`) expanded to npm's canonical form.
       Optional dependencies are not copied into `dependencies`: `@npmcli/package-json` no longer
       does that;
     - `engines` given as an array of `"<engine> <range>"` strings turned into an object (Yarn 1).

     Three conventions complete the steps (Q-NPM-19). A compared field that is absent, `null`,
     an empty object, an empty array or the empty string equals an absent one, and the
     `bundleDependencies` list is compared sorted and without duplicates: none of these changes
     what a client installs. A hosted-git range is written in the canonical form of
     hosted-git-info's `toString()` for `github`, `gitlab`, `bitbucket` and `sourcehut`
     (`user/repo` becomes `github:user/repo`, `https://github.com/user/repo` becomes
     `git+https://github.com/user/repo.git`, `git@github.com:user/repo.git` becomes
     `git+ssh://git@github.com/user/repo.git`); any other range stays as it is.

     With `warn` a mismatch is audited and accepted. A false rejection found later is fixed by
     adding the missing step, never by dropping the field from the check. A step may only erase
     differences that change nothing a client installs or runs, apart from the `node-gyp rebuild`
     script above, which builds the package's own `binding.gyp` and is visible in the document.
4. Immutability (R-NPM-008): existing version 409 `npm_version_exists`, tombstone 409
   `npm_version_unpublished`. One exception, the **acknowledged retry** (Q-NPM-11): the request is
   a client's retry of a publish whose answer was lost when all of these hold for the existing,
   live version:
   - it was published by the same principal;
   - `now() − published_at` is less than `npm.publish.retry_window`, both on PostgreSQL's clock
     (R-NPM-012), never on the receiving replica's;
   - its stored tarball has the SHA-512 just computed;
   - the request carries a `.sigstore` attachment exactly when the version has a stored one, with
     the same SHA-256;
   - the request's dist-tag equals the `publish_tag` the original request carried.

   Quader changes nothing (no row, no tag, no `rev_seq`, no object) and answers 201 as in step 6,
   with `npm-notice: <name>@<version> was already published by you at <time>; nothing changed`.
   Every fact the rule reads is in PostgreSQL, so the replica that receives the retry decides it
   exactly as the one that committed the original would (INV-18).
5. Commit through R-STOR-005. Inside the commit transaction (`OnCommit` hook): lock or create the
   package rows, re-check immutability (the acknowledged retry of step 4 included, so a retry that
   overtakes its slow original on another replica ends in 201 as well), insert `package_versions`,
   the item and `npm_versions` (with `publish_tag`, and the README of R-NPM-010), apply the tag
   under R-NPM-016 against the `latest` read under that lock, increment `packages.rev_seq`, set
   `published_at` and `modified_at` from PostgreSQL's clock after the lock is held (R-NPM-012),
   update the search vector, write the audit event (R-NPM-044). No correctness depends on a
   message to other replicas after the commit: every replica reads the new revision on its next
   document request (R-NPM-010), and merged entries check it (R-NPM-030). Since 2026-10-28 Quader
   issues no `NOTIFY` ([architecture.md](../architecture.md) R-ARCH-018, Q-ARCH-15).
   A provenance bundle is a companion file of the same commit (Q-NPM-58): its hook runs after the tarball's, in the
   same transaction, and links the bundle to the version the tarball's hook inserted; a failure of either leaves neither.
6. Answer 201 `{"ok": true, "id": "<name>", "rev": "<rev>"}` once the blob is durable and the
   transaction committed; npm ignores the body. A replica that shuts down never cuts a publish
   between its commit and this status line ([architecture.md](../architecture.md) R-ARCH-024).

Stored manifest = the request's version manifest with server-controlled fields replaced:

- removed: `_npmUser`, `_npmOperationalInternal`, `_rev`, `_revisions`, `_attachments`, every
  other `_`-prefixed key except `_id`, `_nodeVersion` and `_npmVersion`, and `dist.tarball`,
  `dist.signatures`, `dist.attestations`;
- set by Quader: `_id` (`name@version`), `_npmUser` (`{"name": "<principal name>"}`, no e-mail; served to internal callers only,
  R-NPM-010),
  `dist.integrity`, `dist.shasum`, `dist.fileCount`, `dist.unpackedSize`, `hasInstallScript`
  (`preinstall`, `install` or `postinstall` present, or a top-level `binding.gyp`) and
  `_hasShrinkwrap` (top-level `npm-shrinkwrap.json`). `dist.tarball` is added when rendering;
  `access` is ignored, because permission policies decide visibility.

Concurrent publishes of different versions of one package serialize on the package row and both
succeed. This holds whichever replicas receive them, because the lock is a PostgreSQL row lock
taken in the commit transaction. The look-alike rule of R-NPM-002 is enforced by the
`UNIQUE (repo_id, name_fold)` constraint of `npm_packages`, not by a read before the insert: the
row is created with `INSERT … ON CONFLICT DO NOTHING` and then locked
([INSERT … ON CONFLICT](https://www.postgresql.org/docs/current/sql-insert.html#SQL-ON-CONFLICT)),
so of two concurrent first publishes of `acme-ui` and `acme_ui` through different replicas one
commits and the other answers 400 `npm_invalid_name`, and two concurrent first publishes of one
new name both succeed.

Notes on the implementation (Q-NPM-20, Q-NPM-22, Q-NPM-24): the body is read by a scanner that does not assume the order of its members; outside the attachment data it
may hold 768 KiB, a provenance bundle 256 KiB. The bundle is committed with the tarball in one transaction (Q-NPM-58), so a publish with a bundle raises `rev_seq` once. An upload to an npm
repository through `/files/` is a publish of the tarball's `package.json` (R-NPM-036, Q-NPM-96), which runs steps 1 and 3 to 6 without the
comparison with a request manifest. The answer of an acknowledged retry carries the current `rev`.

Configuration (`quader.yaml`):

```yaml
npm:
  publish:
    max_tarball_size: 256MiB       # default (proposed); bounded by storage.upload.max_size
    max_unpacked_size: 2GiB        # default (proposed)
    max_tar_entries: 100000        # default (proposed)
    manifest_consistency: reject   # default (proposed); reject | warn
    retry_window: 10m              # default (proposed); acknowledged retry of step 4, 0s turns it off (Q-NPM-11)
```

Acceptance criteria:

- `npm publish`, `pnpm publish`, `yarn npm publish` (Yarn 2+) and `yarn publish` (Yarn 1.22), in
  every gate row of R-NPM-045, each publish a scoped and an unscoped package to `npm-local` and
  through `npm-all`; `npm view <pkg>@<version> dist.integrity` equals the integrity the client
  computed.
- A fixture corpus with one package per normalization step above (string `bin` on a scoped name,
  `directories.bin`, `bundledDependencies: true`, a bundled name absent from `dependencies`,
  `version: "v1.0.0"`, a `binding.gyp` without `install` script, a `binding.gyp` with a
  `preinstall` script, a `node_modules/.bin/` script prefix, a `github:` dependency, an
  `optionalDependencies` entry also listed in `dependencies`) publishes without rejection from
  every gate row.
- A request whose `dist.integrity` does not match the attachment stores nothing; one whose
  manifest omits a dependency the tarball's `package.json` declares answers 400
  `npm_manifest_mismatch`.
- A request manifest carrying `_npmUser.trustedPublisher` is stored with `_npmUser` =
  `{"name": "<publisher>"}`.
- Two concurrent publishes of `1.0.1` and `1.0.2` of one package, sent to two different replicas,
  both succeed. Two concurrent first publishes of `acme-ui` and `acme_ui`, sent to two different
  replicas, end in one 201 and one 400 `npm_invalid_name`, never in a 5xx.
- A fault-injecting edge resets the client connection of a committed `npm publish` of
  `@acme/ui@1.0.3` after Quader has sent its status line. npm retries the `PUT`, the retry reaches
  another replica, and `npm publish` exits 0 with the `npm-notice`. `@acme/ui` has version `1.0.3`
  once, its `rev_seq` grew by one, and the audit log holds one `npm.publish` event with outcome
  `success` and one with outcome `retry_acknowledged`. The same request sent by another principal,
  with another tarball, with another dist-tag, without the `.sigstore` attachment the original
  carried, or after `npm.publish.retry_window` answers 409 `npm_version_exists`.
- A tarball with two `package/package.json` entries, the second adding a `postinstall` script,
  answers 400 `npm_bad_publish`; so do one whose `package/package.json` is a symbolic link, one
  whose entries are named `./package/…`, one holding both `package/package.json` and
  `other/package.json`, and one holding `package/a.js` and `package/./a.js` with different content.
- A tarball that names a file `package/./…`, one that holds a file twice with the same content, one that holds a folder twice, and one that
  starts with the PAX global header of `git archive` are published (`TestR_NPM_007_AnArchiveOfOneReadingIsRead`,
  `TestR_NPM_007_TheTarballsOfRealPackersAreRead`). A plain tar is published as its gzip is (`TestR_NPM_007_APlainTarIsReadAsItsGzipIs`).
- A tarball with a symbolic link to `../../etc/passwd`, a hard link to `other/package.json`, an
  entry below a link, any other PAX global header, an entry with two PAX headers, a `Package.json` next to `package.json`, or a byte
  that is not zero after its gzip stream or its tar end blocks answers 400 `npm_bad_publish`; a tarball
  whose `package.json` declares 2 GiB answers 413 `npm_too_large` without reading or allocating
  it, and so does one whose `package.json` compresses by more than 100:1.

### R-NPM-008 · Version immutability and tombstones
Priority: **MVP** · Covers: PKG-NPM-016

- A name and version once published to a local repository MUST never be accepted again with
  other bytes in that repository: not by a second publish, not after unpublish or a move out, not
  by a raw upload, not by a copy or move into the repository (P1, refused per item,
  [storage.md](../storage.md) R-STOR-019), not for a principal holding `overwrite` (R-AUTHZ-006
  lets formats refuse regardless). Lockfiles pin `integrity` per version. A client's retry of a
  publish whose answer was lost is not a second publish: R-NPM-007 step 4 acknowledges it only
  for the same bytes and the same principal, and changes nothing (Q-NPM-11).
- Unpublish writes an `npm_tombstones` row with the version's integrity. So does, from P1, a move
  of the version out of a local repository (R-STOR-019): the source repository's hook writes the
  row in the move transaction. Clients of the source repository may have cached the version, so a
  rebuilt version under the same number there would diverge exactly as after an unpublish; moving
  the version back is refused like a republish. A copy writes none, because the version stays.
  The row survives the trash can and permanent removal (R-STOR-022, R-STOR-023). No API, UI or
  `quader admin` operation removes a tombstone of a version whose bytes are gone, and a republish of
  identical bytes is refused like any other (Q-NPM-8). Only the trash-can restore below, which
  brings back the version's own bytes, and the deletion of the whole repository remove one.
- From P1, restoring a version from the trash can (R-STOR-023) brings back its original bytes;
  that is not a reuse. The restore removes the tombstone and the version reappears in documents.
  The trash can is P1 (R-STOR-022): in the MVP an unpublish deletes the version permanently, and
  only its tombstone remains.
- A provenance bundle restored without its tarball comes back as a file and brings no version back: the version stays in the trash can
  until its tarball is restored ([Q-NPM-136](#q-npm-136--a-provenance-bundle-alone-brings-no-version-back)).
- A restore of a backup (INV-19) returns the tombstones, like every other table, to the backup's
  snapshot. The journal replay repeats the unpublishes and the trash-can restores made
  after the snapshot: a number the source kept taken stays taken, also one the backup never held
  (R-NPM-047, [Q-NPM-134](#q-npm-134--npms-files-follow-the-platforms-journal-and-its-own-events-mirror-the-numbers-and-the-tags)). H-51 names what a restore still loses.
- Remote and virtual repositories serve upstream versions as they are; changed upstream digests
  for a cached version are handled by R-REPO-041.
- **A copy is a publish of the same tarball.** Built (package M8-2): `OnItemsCopied` of
  [copy.go](../../../internal/formats/npm/copy.go) stores a version copied into a local repository from the source's row, in the copy's
  transaction ([Q-NPM-97](#q-npm-97--a-copied-version-is-stored-from-the-sources-row-and-recorded-as-a-publish-with-the-reason-copied)):

  | Target holds | Outcome |
  |---|---|
  | the version, same tarball | `unchanged`, nothing written |
  | the version without the provenance bundle the source has | gains it, by who may publish the package ([storage.md](../storage.md) Q-STOR-861) |
  | the version, other bytes of the tarball or the bundle | `npm_version_exists`, also with `overwrite` (Q-STOR-862) |
  | a tombstone of the number | `npm_version_unpublished` |
  | the package, owned by another | `package_owned_by_other_owner` (R-AUTHZ-018) |
  | nothing of the name, or only copies of fetched versions | the first own version; auto-claimed for the caller; a version a remote fetched claims nothing (R-REPO-023) |

  The source is a local or a remote repository: a remote's version is copied with its row of R-NPM-050, its README's text included
  (R-NPM-051); one whose row is not written yet is refused with `not_described_yet`
  ([Q-NPM-133](#q-npm-133--a-copy-refused-until-the-remote-has-described-the-version-answers-a-code-of-its-own)), "Copy it again in a
  moment" ([Q-NPM-131](#q-npm-131--a-cached-versions-readme-is-stored-so-that-a-copy-of-it-is-a-publish-of-the-same-tarball)), and the
  refusal queues the version's description in a transaction of its own, so that this holds also after a job that failed
  ([Q-NPM-132](#q-npm-132--a-copy-refused-for-a-version-without-its-row-queues-its-description-again)). A local version without its
  row is refused with `conflict`, "it is not copied".

  `latest` moves to the copied version under the target's `npm.latestGuard`, as a publish's implicit move does
  ([Q-NPM-101](#q-npm-101--a-copy-moves-latest-by-the-targets-latest-guard)).

Acceptance criteria:

- A second `npm publish` of `@acme/ui@1.2.0` with another tarball, by another principal, or after
  `npm.publish.retry_window` fails with 409 `npm_version_exists`.
- After `npm unpublish @acme/ui@1.2.0`, publishing `1.2.0` fails with 409
  `npm_version_unpublished`, also after the item is permanently removed from the trash;
  publishing `1.2.1` succeeds. The same holds for a principal with `overwrite`.
- From P1, restoring the unpublished version from the trash makes
  `npm view @acme/ui@1.2.0 dist.integrity` print the original integrity.
- After moving `@acme/ui@1.3.0` from `npm-local` to another local repository (P1), publishing a
  rebuilt `1.3.0` to `npm-local` fails with 409 `npm_version_unpublished`.

### R-NPM-009 · Document revisions and read-for-write
Priority: **MVP** · Covers: PKG-NPM-057

- A local package document carries `_rev` = `<rev_seq>-<first 32 hex characters of
  SHA-256(repository id, package id, rev_seq)>`; clients treat it as opaque. `rev_seq` is the
  package's `packages.rev_seq` ([storage.md](../storage.md), [architecture.md](../architecture.md)
  R-ARCH-009), the one counter the core also reads; npm keeps no counter of its own.
- Every path containing `-rev/{rev}` MUST compare `{rev}` with the current revision inside the
  write transaction and answer 409 `npm_stale_rev` on mismatch, so two read-modify-write clients
  cannot lose each other's changes.
- **A stale revision whose request changes nothing succeeds.** When `{rev}` (or a body's `_rev`,
  R-NPM-018) is stale but applying the request to the current rows would change nothing (every
  version it removes is already removed, every deprecation it sets is already set), Quader answers
  as for a successful write, with the current `_rev`, and writes nothing. npm retries a `PUT` or
  `DELETE` whose answer was lost (Q-NPM-11), and the retry reaches any replica with the revision of
  the attempt that already committed; without this rule it would fail with 409 although its
  effect is in force. No change is lost by it, because the request changes nothing.
- `GET {name}?write=true` MUST return the full document regardless of `Accept`, read from
  PostgreSQL inside the request, without `_attachments`; it carries no ETag and `Cache-Control:
  no-store` (Q-NPM-26). On a virtual repository it returns the
  deployment target's own document (R-NPM-029). `write=true` is the client's to set, so the README members follow R-NPM-010 as in
  the plain read, except that a caller who may publish to the package (`deploy` on it, asked without an audit event) gets them
  whatever its wiki answer: it sends the document back, and a document without them would drop the README. A read-modify-write client (`npm deprecate`,
  `npm unpublish`) may send its read and its write to different replicas; both see the same
  `packages.rev_seq`, because neither reads it from a replica's memory (INV-18). The publishers follow R-NPM-010 too; what the client
  sends back is never read for them.
- Remote documents carry the upstream's `_rev` if any; virtual documents carry the synthetic `_rev`
  `0-<first 32 hex characters of the merge fingerprint of R-NPM-013>`, so every replica gives one merged document the
  same `_rev`. Neither can be written through. `rev_seq` starts at 1, so no local revision starts with `0-`: a write through a
  virtual repository whose `{rev}` or body `_rev` has that form answers **400 `npm_virtual_rev`** at once, before the
  transaction, with the deployment target's registry address in the message, instead of the 409 below (Q-NPM-68 (d)). Every other
  revision keeps the exact check; a virtual repository without a deployment target keeps its 405 `no_deploy_target`.

Acceptance criteria:

- `curl '…/npm-local/@acme%2fui?write=true'` with an abbreviated `Accept` header returns
  `Content-Type: application/json` and a `_rev`.
- `PUT …/@acme%2fui/-rev/<old rev>` after a newer publish answers 409.
- `npm unpublish @acme/ui@1.0.0` succeeds; replaying its `PUT …/-rev/<rev>` with the same body
  through another replica answers 200 with the current `_rev` and changes nothing.

### R-NPM-010 · Full package document
Priority: **MVP** · Covers: PKG-NPM-025, PKG-NPM-029, FMT-011

- Local package documents are computed from the rows of R-NPM-006; clients never upload one.
- A publish, unpublish, deprecation or dist-tag change MUST be visible on every replica as soon as
  its request has returned 2xx. Each document request reads the package's `packages.rev_seq` (one
  indexed lookup, R-ARCH-012) and renders, or reuses the rendering for, that revision from the
  replica's in-process rendition cache (R-ARCH-018, Q-NPM-10). No message between replicas is
  involved: a cached local document is keyed by its revision and has no invalidation to miss, so a
  CI job that publishes and immediately installs through any replica never sees the old document,
  with or without Valkey.
- The full document is served for `Accept: application/json`, a missing `Accept`, and
  `?write=true`:

```json
{
  "_id": "@acme/ui",
  "_rev": "7-3f2a9c0d4e5b6a7c8d9e0f1a2b3c4d5e",
  "name": "@acme/ui",
  "description": "Acme UI kit",
  "dist-tags": { "latest": "1.2.0", "next": "2.0.0-rc.1" },
  "versions": {
    "1.2.0": {
      "name": "@acme/ui", "version": "1.2.0", "_id": "@acme/ui@1.2.0",
      "dependencies": { "react": "^19.0.0" },
      "hasInstallScript": false,
      "_npmUser": { "name": "alice" },
      "dist": {
        "tarball": "https://quader.example.com/api/npm/web/npm-local/@acme/ui/-/ui-1.2.0.tgz",
        "integrity": "sha512-…", "shasum": "…", "fileCount": 42, "unpackedSize": 123456
      }
    }
  },
  "time": { "created": "2026-09-01T08:00:00.000Z", "modified": "2026-10-28T09:12:44.512Z", "1.2.0": "2026-10-28T09:12:44.512Z" },
  "maintainers": [ { "name": "alice" } ],
  "readme": "# Acme UI …",
  "readmeFilename": "README.md"
}
```

- `versions` and `time` list every version that is not trashed or tombstoned.
- `dist.tarball` is `<registry URL of the serving repository><name>/-/<basename>-<version>.tgz`
  with an unencoded scope separator: the conventional shape that Yarn 2+ recognises (R-NPM-042).
- Top-level `description`, `keywords`, `license`, `homepage`, `repository`, `bugs` and `author`
  come from the version `latest` points to; `readme` and `readmeFilename` from that version's
  manifest or, if absent, from the tarball's first top-level `README*` file, cut at 64 KiB. The
  README is extracted once, at publish (R-NPM-007 step 5, `npm_versions.readme`), so a rendering
  on any replica reads rows only and never fetches a tarball from the object store.
  `maintainers` lists the distinct principal names that published the versions present, by name and
  without e-mail; it is informational (ownership is R-AUTHZ-018). The versions and the `time` map
  are in SemVer order, and no version object carries a `readme` (Q-NPM-31).
- **Who published is told to people of the company alone** ([Q-NPM-1830](#q-npm-1830--who-published-a-local-version-is-shown-only-to-people-of-the-company),
  [signatures.md](../signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)). `_npmUser` of a local repository's versions and
  `maintainers` MUST be present only for an internal caller at the main installation's own door; an anonymous visitor, an external user,
  public CI and a request through a Bastion get the document without them, in the read for a write and in the single-version document
  too. The rendition key and the `ETag` carry the answer. Unit: `TestR_NPM_010_ALocalVersionsPublisherIsForInternalCallersOnly`.
- **A package leads with its README on the screens** (the owner, 2026-11-25,
  [R-UI-218](../api-and-ui.md#r-ui-218--a-package-leads-with-the-documentation-its-format-carries)): a package's name opens its newest
  version's page on the tab **README** (the version's `npm_versions.readme`); the head switches between the versions, and the table of
  every version is `…/<name>/-/versions`. A version without a README, or a caller who may not read the wiki, gets the page on its first
  tab with content and a README tab that says there is none to show
  ([Q-UI-1245](../api-and-ui.md#q-ui-1245--a-version-without-documentation-opens-on-its-first-tab-with-content-and-its-readme-tab-says-so)).
- **The README is wiki content** ([authorization.md](../authorization.md) R-AUTHZ-034). `readme` and `readmeFilename` are
  present only for a caller who may read the wiki of the repository that supplies the version `latest` points to, asked
  through `Host.WikiReadable` (the read for a write of R-NPM-009 also to a caller who may publish to the package); for any other
  caller both members are absent and the rest of the document is unchanged. The wiki content
  of a packument is the top-level `readme` and `readmeFilename` and the same two members of every version manifest in `versions`
  (a remote or virtual document passes the manifests of an upstream through, and a manifest may carry a `readme`; a local manifest keeps
  `readmeFilename`), and the same two members of the single-version document (`GET /<package>/<version>`, R-NPM-014), which is one such
  manifest; the abbreviated document picks the fields an installer reads and has none. The tarball's own README file is not covered (H-880)
  ([Q-NPM-87](#q-npm-87--a-caller-who-may-not-read-the-wiki-gets-the-full-document-without-readme-and-readmefilename)). The
  rendition key and the `ETag` of R-NPM-013 carry that answer, so a cached document with the README never reaches a caller
  without it, also on a virtual repository (the answer of the member that supplies `latest`). The abbreviated document
  (R-NPM-011) has no README and is not affected.
- An unknown package, or one without a live version, answers 404.

Acceptance criteria:

- `npm publish` followed directly by `npm view @acme/ui@<new version> version`, in the `scatter`
  profile of [architecture.md](../architecture.md) R-ARCH-032 (three `web` replicas, every request
  to another one, no session affinity), prints the new version in 100 of 100 runs, with Valkey
  running and with Valkey stopped.
- `npm view @acme/ui readme` shows the README of the version tagged `latest`.
- In a repository whose artifacts are `public` and whose wiki is `internal`, `npm view @acme/ui readme` without a credential
  prints nothing and `npm install @acme/ui` succeeds; with an internal user's token the README is shown. The two callers get
  different `ETag` values for the same document.
- The full document of a package with 1,000 versions renders in under 200 ms on a miss and is
  served from cache in under 10 ms *(targets, proposed)*. Test note: `TestR_NPM_010_ThousandVersions`
  enforces these two targets, and 50 ms for a `304` of the same document, only with
  `QUADER_PERF_GATE=1` (`make test-performance`, the nightly performance run on the reference
  environment, [Q-ARCH-293](../architecture.md#q-arch-293--where-a-wall-clock-target-of-a-functional-test-is-enforced));
  per change it asserts that the cache serves (the median hit is not slower than the median miss) and that a miss stays
  within `200 ms` plus 100 times a `304` of the same document under the same load (medians of 5).

### R-NPM-011 · Abbreviated document and content negotiation
Priority: **MVP** · Covers: PKG-NPM-026

- When `Accept` gives `application/vnd.npm.install-v1+json` a higher quality value than
  `application/json` (npm, pnpm and Yarn 1 send
  `application/vnd.npm.install-v1+json; q=1.0, application/json; q=0.8, */*`), Quader MUST serve
  the abbreviated document with `Content-Type: application/vnd.npm.install-v1+json`; otherwise the
  full document with `Content-Type: application/json`. pnpm decides from `Content-Type` which form
  it received, so label and body must agree.
- Abbreviated document: top-level `name`, `modified`, `dist-tags`, `versions`, and with
  `npm.abbreviated_time` the `time` map (R-NPM-012). Per version: `name`, `version`, `dist`
  (complete, including `signatures` and `attestations`) and, where present, `deprecated`,
  `dependencies`, `optionalDependencies`, `devDependencies`, `bundleDependencies`,
  `peerDependencies`, `peerDependenciesMeta`, `acceptDependencies`, `bin`, `directories`,
  `engines`, `cpu`, `os`, `libc`, `funding`, `_hasShrinkwrap`, `hasInstallScript`
  ([abbreviated format](https://github.com/npm/registry/blob/main/docs/responses/package-metadata.md#abbreviated-metadata-format);
  `libc` is not in npm's list and is ignored by clients that do not read it).
- Remote repositories derive the abbreviated form from the stored full document (R-NPM-024);
  virtual repositories from the merged one.

Configuration (`quader.yaml`):

```yaml
npm:
  abbreviated_time: true  # default (proposed): add the time map to abbreviated documents
```

Acceptance criteria:

- `curl -H 'Accept: application/vnd.npm.install-v1+json; q=1.0, application/json; q=0.8, */*'`
  returns `Content-Type: application/vnd.npm.install-v1+json`, no `readme`, no `_rev`; with
  `Accept: application/json` it returns the full document.
- `npm install`, `pnpm install` and Yarn 1 `yarn install` of a 200-package tree through `npm-all`
  issue only abbreviated document requests (access log).

### R-NPM-012 · Publish times and release-age policies
Priority: **MVP** · Covers: PKG-NPM-027

npm (`before`, `min-release-age`), pnpm (`minimumReleaseAge`, `trustPolicy`) and Yarn 2+
(`npmMinimalAgeGate`) decide on the client, from `time[<version>]`, whether a version is old
enough to install. Quader cannot override them; it MUST make them work:

- Full documents of every class MUST contain `time.created`, `time.modified` and an ISO 8601 UTC
  timestamp with milliseconds for every listed version: the commit time of the publish for local
  versions, the upstream's value for remote versions, the winning member's value for virtual
  versions (R-NPM-030). A remote version without an upstream time is listed without one; Quader
  never invents upstream times.
- Local times (`published_at`, `modified_at`, hence `time` and `Last-Modified`) come from
  PostgreSQL's clock, never from the clock of the replica that received the publish. They are
  taken with `clock_timestamp()` after the package row lock is held, not with `now()`, which is
  the start of the transaction
  ([current date/time](https://www.postgresql.org/docs/current/functions-datetime.html#FUNCTIONS-DATETIME-CURRENT)):
  two writes of one package serialize on that lock, so their times follow their commit order even
  when the later one started first. Every write that increments `packages.rev_seq` (publish,
  unpublish, dist-tag change, deprecation, reindex, a restore's replay, Quader's signing and a
  verdict of a version's provenance, [signatures.md](../signatures.md) R-SIG-050, R-SIG-028) sets `modified_at` to
  `greatest(modified_at + 1 ms, clock_timestamp())`, so `time.modified` never moves backwards.
  Versions published through different replicas are therefore ordered by one clock, which
  release-age policies and the `newest-published` strategies of R-NPM-031 compare, and a
  downstream proxy's stale-copy check (R-NPM-024 run against Quader) never mistakes a newer
  document for an older one.
- With `npm.abbreviated_time`, abbreviated documents carry the same map, so pnpm with
  `registrySupportsTimeField` (pnpm versions that know the setting;
  [pnpm settings](https://pnpm.io/settings/other#registrysupportstimefield)) applies its check
  without full documents.
- Client setup instructions (R-NPM-041) emit the client's exemption list for the patterns of the
  virtual repository's pin rules and of the manual namespace claims in effect in it (R-NPM-033:
  `global` claims of any npm local repository, `members` claims of its local members; automatic
  claims are exact names and are not listed): internal packages are typically installed minutes
  after their publish. npm `min-release-age-exclude[]=@acme/*`, pnpm
  `minimumReleaseAgeExclude`, Yarn 2+ `npmPreapprovedPackages` where supported.

Acceptance criteria:

- With `min-release-age=1` in `.npmrc`, `npm install @acme/ui@latest` right after a publish does
  not pick the new version; with `min-release-age-exclude[]=@acme/*` added it does.
- pnpm with `minimumReleaseAge: 1440` and `registrySupportsTimeField: true` resolves a 200-package
  tree through `npm-all` with abbreviated requests only and refuses a version published 5 minutes
  earlier.
- For a remote package, `npm view lodash time --json` through Quader equals the upstream's map.

### R-NPM-013 · Conditional requests and cache headers
Priority: **MVP** · Covers: PKG-NPM-032

- Package documents MUST carry a weak `ETag` and `Last-Modified` (= `time.modified`) and answer
  `If-None-Match` with 304 ([RFC 9110 §13](https://www.rfc-editor.org/rfc/rfc9110#section-13)).
  The ETag is derived from inputs, so a 304 needs no rendering: local (repository, package,
  `packages.rev_seq`, variant, public base URL, rendering settings, the signing identities whose
  signatures the statement read, [signatures.md](../signatures.md#q-sig-28270--a-local-npm-documents-validator-names-the-identities-its-statement-read)
  Q-SIG-28270); remote (stored document
  digest, serving address, variant, settings, as R-REPO-043 requires); virtual (merge fingerprint,
  variant); and, for every class, the endpoint of the request and its exposure fingerprint
  (R-NPM-048, [endpoints.md](../endpoints.md) R-EP-018). The in-process rendition and
  merged-metadata caches key their entries by the same tuple, so a replica never serves cached
  bytes under a validator computed from other inputs.
- **`If-Modified-Since` never produces a 304 on a package document.** It is ignored when
  `If-None-Match` is present, as RFC 9110 §13.1.3 requires, and also when it arrives alone. A
  document's date does not move with every change of its bytes: a restore returns
  `time.modified` to the snapshot while clients may hold later dates from the old installation,
  and a member, permission or setting change, or a new `npmRenderVersion`, changes the bytes
  without a new date. A date could therefore validate bytes that differ, on one replica or
  across a restore. Every package document carries an ETag (the `?write=true` read of R-NPM-009
  excepted), which a client's HTTP cache sends back
  as `If-None-Match` (Yarn 2+ does, R-NPM-042; npm and pnpm revalidate through the HTTP caches of
  their fetch layers, PKG-NPM-032); a client that sends only a date receives 200, which costs
  bytes, never correctness.
  Tarballs keep date validation (R-STOR-012), because their bytes never change.
- **The same validator on every replica.** The Service sends a conditional request to any `web`
  replica, usually not the one that issued the ETag (INV-18). Every input of an ETag is therefore
  a value each replica reads from PostgreSQL or from the shared configuration, plus
  `npmRenderVersion`, a constant of the plug-in that a release increments whenever it changes the
  bytes rendered from the same inputs. No input is per replica: no cache-entry time, no replica
  identity, no random value. Every replica issues the same ETag for the same bytes and answers 304
  only when it would serve those bytes ([RFC 9110 §8.8.3](https://www.rfc-editor.org/rfc/rfc9110#section-8.8.3));
  during a rolling upgrade ([ha-and-helm.md](../ha-and-helm.md) R-HA-020), replicas of two
  releases that render differently never share an ETag. In detail:
  - "rendering settings" are the `npm` keys of `quader.yaml` that change rendered bytes
    (`npm.abbreviated_time`) and the `serving_version` of the serving repository, which covers its
    repository settings;
  - the *merge fingerprint* of a virtual document is: the member fingerprint of R-REPO-020 (which
    already reflects patterns, pin rules, claims, the caller's readable members, whether the caller
    may fill each remote member and the endpoint, Q-REPO-110), each contributing member's revision
    (local: `packages.rev_seq`, 0 when absent; remote: the stored document digest), for each
    remote member the versions whose tarballs are cached (the engine's `Merged.MergeFingerprint`
    covers these three and the digest of the merged bytes, which every member's setting that alters the merge moves:
    `latestStrategy`, `distTagStrategy`, `externalDependencies` and `serveRemovedVersions`), the `serving_version` of the
    virtual repository, the key and
    upstream URL of every remote `externalDependencies` uses (R-NPM-034), the public base URL and `npmRenderVersion`;
  - after a restore, `rev_seq` and `serving_version` have grown by 2^32 (R-BAK-022, R-NPM-047), so
    no ETag of the old installation matches a restored document.
- Package documents MUST carry `Vary: Accept, Accept-Encoding` and `Cache-Control: private,
  max-age=<npm.document_max_age>, must-revalidate`. They are always `private`: a merged document
  depends on the caller's readable members (R-AUTHZ-009 rule 4), a full one on who asks (the README and the publishers, R-NPM-010), and a shared HTTP cache must
  never hand one caller's view to another.
- Tarballs MUST carry a strong `ETag` and `Cache-Control: private, max-age=31536000, immutable`.
  The ETag is the one of [storage.md](../storage.md) R-STOR-012, `"<sha256 hex>"`, the same on
  `/files/` and on the npm route; the response is always `private`, because the anonymous
  principal's read cannot be asked at response time (Q-NPM-28). Ranges and conditional requests on
  tarballs follow R-STOR-012.
- Responses MAY be compressed per `Accept-Encoding`.

Configuration (`quader.yaml`):

```yaml
npm:
  document_max_age: 0s # default (proposed), a duration (Q-REPO-85); clients revalidate every time, which a 304 makes cheap
```

Acceptance criteria:

- A second Yarn 4 `yarn install` with a warm Yarn cache receives 304 for every package document.
- After `npm dist-tag add`, a conditional request with the old ETag returns 200 with a new ETag.
- A request with `If-Modified-Since` set to the document's own `Last-Modified` and no
  `If-None-Match` answers 200; the same request with a matching `If-None-Match` and an
  `If-Modified-Since` in the past answers 304.
- No package document response in the test suite carries `Cache-Control: public`.

### R-NPM-014 · Single-version document
Priority: **P1** · Covers: PKG-NPM-028

`GET {name}/{version-or-tag}` returns one version's manifest exactly as it appears in the full
document of the same repository (same `dist`, same `deprecated`). `{version-or-tag}` is a
canonical version or a dist-tag of that document (merged for virtual repositories); otherwise 404.
Headers as R-NPM-013; permission `read`. On an endpoint with exposure rules a tag names the version of the filtered document
(R-NPM-048).

Acceptance criteria:

- `curl …/npm-all/@acme%2fui/latest` returns the manifest of the version `npm view @acme/ui
  dist-tags.latest` prints; `…/@acme%2fui/9.9.9` returns 404 with the npm error body.

### R-NPM-015 · Tarball download
Priority: **MVP** · Covers: PKG-NPM-062

- `{file}` MUST be `<basename>-<version>` with `<basename>` the name without scope; the version is
  what remains after removing `<basename>-` and `.tgz` and MUST be canonical. Otherwise 404.
- Local: the item at the canonical path, streamed per R-STOR-012 (`HEAD`, single ranges,
  conditional requests); trashed or tombstoned versions answer 404, and so does `/files` for their items
  (R-NPM-003); both by `ServeCheck`, which reads the tombstone (Q-NPM-28). Deprecated versions are
  served normally.
- Remote: R-NPM-025. Virtual: resolved by R-REPO-019; the member that serves the tarball is the
  one whose version entry the merged document carries (R-REPO-020, R-NPM-030), so the bytes match
  the advertised `dist.integrity`. npm, pnpm and Yarn abort with `EINTEGRITY` on any mismatch.
- Download redirects to the object store (REPO-019) are P2 and owned by storage.md.

Acceptance criteria:

- `npm ci` with a lockfile whose `resolved` URLs point at `npm-all`, with an empty client cache,
  installs local and remote packages without requesting any package document.
- `curl -sI …/@acme%2fui/-/ui-1.2.0.tgz` and `…/@acme/ui/-/ui-1.2.0.tgz` return 200 with the same
  strong ETag; `…/@acme/ui/-/other-1.2.0.tgz` returns 404.

### R-NPM-016 · Dist-tags and the `latest` rule
Priority: **MVP** · Covers: PKG-NPM-021, PKG-NPM-031

| Method | Path | Request | Response | Permission (R-AUTHZ-007) |
|---|---|---|---|---|
| GET | `-/package/{name}/dist-tags` | — | 200 `{"latest": "1.2.0", "next": "2.0.0-rc.1"}`, the tags of the endpoint's filtered document (R-NPM-048); 404 unknown | `read` |
| PUT | `-/package/{name}/dist-tags/{tag}` | JSON string, e.g. `"1.2.0"` | 200 `{"ok": true}`; 400 `npm_invalid_tag` or version not live; 404 unknown package | `deploy`, ownership |
| DELETE | `-/package/{name}/dist-tags/{tag}` | — | 200 `{"ok": true}`; 400 for `latest`; 404 unknown tag | `deploy`, ownership |

- Tag names follow R-NPM-007's rule; a tag that is a valid SemVer range (`1.x`, `v1.4`) is rejected,
  matching the clients' own check (`semver.ValidateTag`; strict range syntax, as `npm dist-tag add`
  tests it, Q-NPM-15).
- `latest` cannot be deleted; it can be moved to any live version, older ones included (moving it
  back after a broken release is legitimate).
- A publish applies the tag of its body. **Latest guard**
  (`npm.latestGuard`): when a publish
  carries `latest` and the new version is lower than the current `latest`, or is a pre-release
  while the current `latest` is not, the version is stored, `latest` stays, and the 201 carries
  `npm-notice: latest stays at <version>; move it with npm dist-tag add`; the guard is asked only
  for a `latest` the publisher may read, so the version it names is one the publisher sees. npm 11 refuses such
  implicit tags on the client
  ([npm source](https://github.com/npm/cli/blob/latest/lib/commands/publish.js)); pnpm and Yarn
  do not, and a maintenance release from an old branch would otherwise silently become `latest`.
- A package with live versions MUST always have `latest`: a first publish under another tag also
  sets `latest`; when the version `latest` points to is unpublished or trashed, also by a
  restore's replay (R-NPM-047), `latest` moves to the highest remaining non-pre-release version, or the highest
  version if all are pre-releases, whoever removed it and whatever that caller may read
  ([Q-NPM-86](#q-npm-86--when-a-removal-moves-latest-the-rule-picks-the-highest-remaining-version-regardless-of-who-removed-it));
  other tags pointing to it are removed.
- Every tag change, by a publish, a tag write or a removal, runs under the package row lock of
  R-NPM-007 step 5 and applies the guard and the rules above to the values read under that lock.
  Concurrent publishes and tag writes through different replicas therefore cannot leave a package
  without `latest`, or with a tag that points to a removed version.
- Remote repositories serve the upstream's tags; writes answer 405. Virtual repositories merge
  (R-NPM-031) and route writes (R-NPM-029).
- Every change increments `packages.rev_seq` and emits an audit event; a write that changes nothing
  (the tag points to that version already) answers 200 and does neither (Q-NPM-29).

Configuration (`npm` section of a local repository):

```yaml
npm:
  latestGuard: true   # default (proposed); a member of the repository document, validated against the format's schema (Q-NPM-59, Q-NPM-60)
```

Acceptance criteria:

- `npm dist-tag add @acme/ui@1.1.0 latest`, `npm dist-tag ls @acme/ui`, `npm dist-tag rm @acme/ui
  next`; `yarn npm tag add @acme/ui@1.1.0 stable`, `yarn npm tag list @acme/ui`, `yarn npm tag
  remove @acme/ui stable`; `pnpm dist-tag add @acme/ui@1.1.0 beta` behave as specified.
- `npm dist-tag rm @acme/ui latest` fails with 400.
- `yarn npm publish` of `1.1.5` after `2.0.0` leaves `latest` at `2.0.0`; the 201 response
  carries the `npm-notice` header and the `npm.publish` audit event records the guard. Yarn 2+
  prints `npm-notice` only on error responses
  ([npmHttpUtils.ts](https://github.com/yarnpkg/berry/blob/master/packages/plugin-npm/sources/npmHttpUtils.ts)),
  so the test reads the header, not Yarn's output.

### R-NPM-017 · Unpublish
Priority: **MVP** · Covers: PKG-NPM-019

npm's unpublish sequence ([npm unpublish](https://docs.npmjs.com/cli/commands/npm-unpublish),
[libnpmpublish](https://github.com/npm/cli/blob/latest/workspaces/libnpmpublish/lib/unpublish.js))
maps to three operations. Each needs `delete` and ownership (R-AUTHZ-007) and the current `{rev}`
(R-NPM-009):

| Method | Path | Body | Effect | Response |
|---|---|---|---|---|
| PUT | `{name}/-rev/{rev}` | full document without the versions to remove | Each live version absent from `versions` is deleted through [storage.md](../storage.md) R-STOR-018 (to the trash can from P1, permanently in the MVP) and tombstoned | 200 `{"ok": true, "rev": "<new rev>"}`; 400 if `versions` is missing, names a version twice or names one Quader does not hold, or `npm_virtual_rev` for a merged document's `{rev}` (R-NPM-009); 403 when the caller may not delete the tarball or the provenance bundle path of a removed version (Q-NPM-83); 409 stale rev, unless the request changes nothing (R-NPM-009); 413 above 128 MiB or 100,000 versions |
| DELETE | `{name}/-/{file}.tgz/-rev/{rev}` | — | No-op for a version already removed by the `PUT` (npm sends it next); the revision is not compared (Q-NPM-30) | 200; 400 `npm_bad_publish` if the version is still live |
| DELETE | `{name}/-rev/{rev}` | — | Every live version deleted and tombstoned; the dist-tags follow R-NPM-016, so none is left when no version stays | 200; 403 as for the `PUT`; 409 stale rev, unless every version is already removed (R-NPM-009) |

- `delete` on the name, the merged document's `{rev}` and the package's existence are decided before a byte of the body is read
  ([Q-NPM-137](#q-npm-137--an-unpublish-is-decided-before-its-body-is-read-and-names-a-version-once)).
- On the `PUT` path Quader applies removals only: dist-tags are recomputed by R-NPM-016, not taken
  from the body, and every other difference is ignored. A body without `versions` (npm's partial
  maintainer update, PKG-NPM-022) answers 400 `npm_bad_publish` with "maintainer lists are not
  supported; ownership is managed in Quader".
- A raw `DELETE /files/<projectKey>/<npm local>/<tarball path>` (R-STOR-018) unpublishes that version the same
  way (`OnItemsRemoved`). So does the `PUT` and the `DELETE` above: they remove the files of the
  versions through the package writer in the transaction that checked ownership and the revision,
  and the same hook writes the tombstone, the tags and the audit event (Q-NPM-27).
- A raw delete, through `/files/` or the items API, of a tarball, a package folder or a scope asks
  the ownership question for every package whose files it removes, under the package row lock in
  the removing transaction (or the one that queues the job `items-delete`, and again in each batch of
  that job), and needs `delete` on each file's package and version; a deleter who does not own one of
  the packages gets `403 package_owned_by_other_owner` and nothing is removed, or, in a batch of the
  job, the job fails and keeps what is left ([authorization.md](../authorization.md) R-AUTHZ-018,
  Q-AUTHZ-161, [storage.md](../storage.md) Q-STOR-190).
- Remote repositories answer 405; their cached items are removed through the cache API of
  [repositories-and-proxy.md](../repositories-and-proxy.md). Virtual repositories route to the
  deployment target (R-NPM-029). No time window applies.
- pnpm 11 before 11.28.12 and pnpm 12 before 12.20.0 unpublish at the deployment target, not through a virtual repository: they
  send back the merged document's `_rev`, which the write refuses at once with 400 `npm_virtual_rev` and the target's registry
  address (R-NPM-009). npm, pnpm 10 and the later pnpm 11 and 12 read with `?write=true` and unpublish through the virtual
  repository (Q-NPM-49 point 5, Q-NPM-68); every row of R-NPM-045 does so in the end-to-end matrix.

Acceptance criteria:

- `npm unpublish @acme/ui@1.0.0` removes exactly that version; `npm view @acme/ui versions` and
  `npm view @acme/ui dist-tags` no longer show it.
- `npm unpublish @acme/ui --force` removes the package; `npm view @acme/ui` answers 404.
- `pnpm unpublish @acme/ui@1.0.1` behaves like npm.
- A principal with `deploy` but not `delete` gets `E403`.

### R-NPM-018 · Deprecate and undeprecate
Priority: **P1** · Covers: PKG-NPM-020

`npm deprecate <pkg>@<range> "<message>"` reads the document with `?write=true` and sends it back
as `PUT {name}` without a `.tgz` attachment, with `versions[v].deprecated` set
([npm deprecate](https://docs.npmjs.com/cli/commands/npm-deprecate)).

- Such a `PUT` is a metadata update. Quader applies exactly one kind of change from it:
  `versions[v].deprecated` of live versions (a non-empty string sets the message; an empty string,
  or a missing key on a deprecated version, clears it). Versions absent from the body and all other
  fields are left unchanged.
- If the body carries `_rev`, it MUST equal the current revision (409 otherwise), unless the
  request changes nothing (R-NPM-009); a merged document's `_rev` sent through a virtual repository answers 400
  `npm_virtual_rev` at once, as pnpm 11 before 11.28.12 and 12 before 12.20.0 send it (R-NPM-009, Q-NPM-68 (d)).
- Messages are at most 1,024 characters (400 beyond).
- Permission per R-AUTHZ-007: `deploy` and ownership (Q-NPM-9), and `manage` too for a version that is a copy of an upstream's
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)):
  one such version among the changed ones without it refuses the whole request. Virtual repositories route
  to the deployment target; remote repositories answer 405.
- The message appears in full, abbreviated and single-version documents.
- The changed versions are written in one transaction with one revision, through the store write of the management operation of
  [api-and-ui.md](../api-and-ui.md) R-API-085, an event `npm.deprecate` per version
  ([Q-NPM-95](#q-npm-95--npm-deprecate-and-the-management-operation-write-one-npm-deprecation)). The answer is 200
  `{"ok":true,"id","rev"}`. A message is trimmed as the operation trims it.

```mermaid
sequenceDiagram
  participant C as npm deprecate
  participant Q as Quader
  C->>Q: GET {name}?write=true
  Q-->>C: document with _rev
  C->>Q: PUT {name} (versions[v].deprecated set)
  Q->>Q: lock package, compare each live version's message
  alt nothing changes
    Q-->>C: 200, current rev (whatever _rev)
  else _rev stale
    Q-->>C: 409 npm_stale_rev
  else
    Q->>Q: deploy per version, one revision, npm.deprecate per version
    Q-->>C: 200, new rev
  end
```

Acceptance criteria:

- `npm deprecate @acme/ui@"<1.2.0" "use 1.2.x"` marks every lower version; `npm install
  @acme/ui@1.1.0` prints the warning; the same command with `""` clears it.
- A crafted metadata `PUT` that also changes `dependencies` leaves them unchanged.
- `TestR_NPM_018_NpmDeprecateSetsAndClearsTheMessage` (unit): the set, the ignored dependency, the stale `_rev` with and without a
  change, the 1,024-character bound, the clear; the client matrix's `deprecate` case (e2e) with npm and pnpm.

## Identity and login

### R-NPM-019 · whoami and ping
Priority: **MVP** · Covers: PKG-NPM-011, PKG-NPM-058

| Method | Path | Response | Permission |
|---|---|---|---|
| GET | `-/whoami` | 200 `{"username": "<name>"}`, the name rendered per R-AUTH-033 (user name; `sa:<name>` for a service account of no project, `sa:<projectKey>/<name>` for a project's; `ci:<CI issuer name>/<mapping name>` for a mapping of the system tier, `ci:<CI issuer name>/<projectKey>/<mapping name>` for one of a project's tier); 401 for anonymous callers | authenticated subject who can read the repository, 404 for one who cannot (R-AUTHZ-007, Q-AUTHZ-167) |
| GET | `-/ping` (query `write=true` accepted and ignored) | 200 `{}`; 401 for anonymous callers, also where the repository is anonymously readable (Q-NPM-29) | authenticated subject who can read the repository, 404 for one who cannot (R-AUTHZ-007, Q-AUTHZ-167) |

Acceptance criteria:

- `npm whoami`, `pnpm whoami` and `yarn npm whoami` against `npm-all` print the principal name;
  without credentials npm fails with `E401`.
- `npm ping` with a valid token succeeds. After the token is revoked through another replica,
  `npm ping` fails with `E401` on every replica within 2 s
  ([architecture.md](../architecture.md) R-ARCH-018, R-AUTH-023), with Valkey running and with
  Valkey stopped.

### R-NPM-020 · Web login
Priority: **P1** · Covers: PKG-NPM-008, PKG-NPM-058

The flow, its data model and its settings are
[identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-034. The npm side:

- `POST -/v1/login` answers as R-AUTH-034 step 1 (`loginUrl` under `/ui/cli-login/`, `doneUrl` under `/auth/cli/`, both absolute
  `https`), the same for every repository name. It is an identity route
  ([Q-ARCH-14990](../architecture.md#q-arch-14990--a-login-route-decides-the-repository-for-the-credential-the-login-presents)): the approval page
  says where the address names no npm repository the approver can see
  ([Q-AUTH-8180](../identity-and-authentication.md#q-auth-8180--the-approval-of-npms-web-login-checks-the-address-the-start-does-not)). A
  Bastion refuses it as a write (R-BAS-095), so no login reaches a Bastion.
- With web login switched off, or on an endpoint that does not offer it
  ([endpoints.md](../endpoints.md#q-ep-113--an-endpoint-that-names-no-page-answers-without-the-link-and-offers-no-browser-login) Q-EP-113),
  the start answers 404, which makes npm and pnpm fall back to the legacy flow (R-NPM-021); [npm-profile](https://github.com/npm/npm-profile/blob/main/lib/index.js)
  treats any 4xx or 500 on the start that way.
- Yarn 2+ uses web login only with `--web-login` for registries other than the public ones; the
  same endpoints serve it.
- The start, the approval page's requests and every poll are separate requests that the Service
  spreads over the replicas of two roles (the start on `packages`, the approval
  page and the poll on `api`) and their pools ([ha-and-helm.md](../ha-and-helm.md)
  R-HA-062): the start lies below the registry URL, the poll under
  `/auth/cli/`. Their only shared state is the `cli_login` row in PostgreSQL (INV-18, R-AUTH-034),
  so each request may reach a different replica. The start is limited cluster-wide (R-AUTH-038,
  [architecture.md](../architecture.md) R-ARCH-034).
- One approval yields one token, whichever replicas the polls reach: the poll that mints the token
  moves the row from `approved` to `consumed` in the minting transaction, on the condition that it
  is still `approved`, and a concurrent poll on another replica then finds it consumed and gets 404
  (R-AUTH-034).

Acceptance criteria:

- `npm login --registry=https://quader.example.com/api/npm/web/npm-all/ --auth-type=web`, `pnpm login
  --auth-type=web` and `yarn npm login --web-login` (Yarn 4) each complete after approval in the
  browser and write a working token into the client's file (`~/.npmrc`; pnpm 11 and 12: `~/.config/pnpm/auth.ini`; Yarn: `~/.yarnrc.yml`); also in the `scatter`
  profile of [architecture.md](../architecture.md) R-ARCH-032, where the access logs show the
  start, the approval page's requests and the polls on all three replicas.
- After an approval, two polls of the same `doneUrl` sent at the same moment to two replicas yield
  one 200 with a token and one 404, and the user owns one new PAT.

### R-NPM-021 · Legacy login and logout
Priority: **P1** · Covers: PKG-NPM-009, PKG-NPM-010

The flows are R-AUTH-035: `PUT -/user/org.couchdb.user:{name}` with an existing PAT or SAT as
password returns that same token (201), never 409, never a new token; `DELETE -/user/token/{token}`
revokes that token and answers 200 whatever it is. Neither reads the `Authorization` header. The npm side:

- Both routes serve npm repositories of every class. The legacy login decides the password by the endpoint's rules and then the
  repository for it: one 401 for every name while the password is no usable token, 404 where the token may not see the repository. The
  logout answers every name alike.
- `GET -/user/org.couchdb.user:{name}` answers 200 `{"_id": "org.couchdb.user:<name>", "name":
  "<name>"}` only for the caller's own rendered name and 404 otherwise, so the endpoint cannot
  enumerate users.
- The three routes and the start of R-NPM-020 are identity routes, which the format host's command-line login answers
  (ADR-334, Q-ARCH-14990); the legacy `PUT` is reachable without a credential (R-AUTH-037).
- `yarn npm login` (Yarn 2+ without `--web-login`) and pnpm 10's login (npm's, with `--auth-type=legacy`) use the same route.
  pnpm 11 and 12 start their own web login and ask for a password only when the start answers 404 or 405, which it never does
  while the command-line login is on. Both ways were run with pnpm 11.29.1 and 12.29.0 on 2027-01-02, the 404 put in by a proxy: the
  stored token installs and publishes. Yarn 4 writes the token into an entry of `npmRegistries` in `~/.yarnrc.yml` whose
  `npmAlwaysAuth`, false unless set, outweighs the project's: the guide tells the user to set it there (R-NPM-041).
- The logout path carries a token; its redaction is R-AUTH-001.

Acceptance criteria:

- `yarn npm login` (Yarn 4) with any user name and a PAT as password writes `npmAuthToken`;
  `yarn npm whoami` prints the PAT's owner.
- `npm login --auth-type=legacy` (pnpm 10's login is npm's) and Yarn 4's login with a wrong password fail with `401` and the text
  "use an access token as password".
- With a token in `~/.npmrc` that ran out, `npm login`, in the browser and with `--auth-type=legacy`, stores the new one.
- `npm logout` removes the token from `~/.npmrc`, and within 2 s the token answers 401 on every
  replica (R-AUTH-023, [architecture.md](../architecture.md) R-ARCH-018).

### R-NPM-022 · Trusted publishing through CI OIDC exchange
Priority: **P1** · Covers: PKG-NPM-013, CIOIDC-018, CIOIDC-030

Built on 2026-12-14: [trusted_publishing.go](../../../internal/formats/npm/trusted_publishing.go) (the two patterns and the one
handler), [wire_trusted_publishing.go](../../../internal/app/wire_trusted_publishing.go) (the registration and the exchange over
`internal/ci`), the package binding of the CI exchange (`ci.PackageBinding`, `bindPackage` in
[exchange_scope.go](../../../internal/ci/exchange_scope.go), `CIScope.DeploysPackage` in
[ci_scope.go](../../../internal/authz/ci_scope.go)), `npm.trusted_publishing` in [npm.go](../../../internal/config/npm.go), and
since FC-43 the role `packages` answering the route below a registry URL (`servesExchangeBelowRegistry` in
[surface.go](../../../internal/httpserver/surface.go)); where they are served is
[Q-NPM-108](#q-npm-108--the-exchange-routes-are-the-composition-roots-and-look-up-no-repository), the answers while it is switched
off [Q-NPM-109](#q-npm-109--switched-off-each-route-answers-as-a-path-without-it). The handler calls the format contract's
`formats.TrustedPublishing` since VSX-TRUST, which ovsx's exchange shares ([vsx.md](vsx.md) R-VSX-027).

```mermaid
sequenceDiagram
    participant C as npm / pnpm / Yarn 4 in a GitLab job
    participant E as edge
    participant A as api
    participant P as packages
    C->>E: POST …/-/npm/v1/oidc/token/exchange/package/@acme%2fui<br/>Authorization: Bearer <NPM_ID_TOKEN>
    E->>A: host root through "/" (npm)
    E->>P: below a registry URL through "/api" (pnpm, Yarn 4)
    Note over A,P: one handler: name rules of a new name, CI exchange (issuer, audience, mappings),<br/>deploy of @acme/ui in an npm local repository?
    A-->>C: 201 {"token": "qdr_cit_…"} (scope: read, deploy of @acme/ui on @any:npm)
    C->>E: PUT /api/npm/web/npm-all/@acme%2fui, Bearer qdr_cit_…
    E->>P: /api
```

npm, pnpm and Yarn 4, run inside GitLab CI with a GitLab ID token in `NPM_ID_TOKEN`, post that
token to an exchange endpoint and use the returned token for the rest of the command. Every failure
is silent: the command goes on with whatever credential is configured. Verified on 2026-10-28 in
the published packages:

| Client | Commands that exchange | Where the exchange is posted | Audience check on `NPM_ID_TOKEN` |
|---|---|---|---|
| npm 11.5.1 and later (none in 10.9.9) | `npm publish`; `npm dist-tag` from 11.21.1 and 12.2.1 (not in 11.20.0 or 12.0.0) | **host root**: `new URL('/-/npm/v1/oidc/token/exchange/package/<escaped name>', registry)` ([oidc.js](https://github.com/npm/cli/blob/latest/lib/utils/oidc.js)) | none |
| pnpm 10 | none of its own; it packs and runs `npm publish <tarball>`, so npm's row applies | as npm | as npm |
| pnpm 11 and 12 | `pnpm publish`; `pnpm dist-tag` from 12.12.1 | below the registry URL from 11.28.7 and 12.15.0 (`new URL('-/npm/v1/oidc/token/exchange/package/<escaped name>', registry)`), the host root before | `aud` must equal or contain `npm:<registry host name>`, from 11.28.6 and 12.12.1 |
| Yarn 4 (4.18.1 checked) | `yarn npm publish`, only when neither `npmAuthToken` nor `npmAuthIdent` is configured | below the registry URL: `<registry>/-/npm/v1/oidc/token/exchange/package/<escaped name>`, scope separator as `%2f` | none |

Read again on 2026-12-14 in the published packages npm 11.21.3 (`lib/utils/oidc.js`), pnpm 11.29.1 and `@yarnpkg/cli-dist` 4.19.0
[V-code], for what the routes receive:

- **npm** exchanges only where `ci-info` names GitHub Actions, GitLab CI (`GITLAB_CI`) or CircleCI, and in GitLab CI reads
  `NPM_ID_TOKEN`. It posts no body, with the ID token as the registry's credential (`Authorization: Bearer`), and reads `token` of
  the answer; a failure is logged at the level verbose only. It adds provenance by itself only for a public GitLab project with
  `SIGSTORE_ID_TOKEN` set.
- **pnpm** posts an empty body (`Content-Length: 0`) with `Accept: application/json` and `Authorization: Bearer`, expects
  `{"token": "<string>"}` and skips the exchange with a warning on any failure; it checks the audience of an `NPM_ID_TOKEN` it is
  given and asks nothing of the CI system.
- **Yarn 4** reads `NPM_ID_TOKEN` only with `GITLAB_CI` (or CircleCI's variable) set, posts no body with `Authorization: Bearer`,
  reads `token` of the JSON answer and swallows every failure.

- Quader MUST serve `POST /-/npm/v1/oidc/token/exchange/package/{name}` at the host root of the
  public base URL and `POST -/npm/v1/oidc/token/exchange/package/{name}` below the registry URL of
  every npm repository of every class (R-NPM-001; INV-6 lists the host-root prefix, Q-NPM-1). Both
  routes run the same handler and issue the same token; the registry-relative route uses neither
  the repository's class nor its permissions. The ID token arrives as `Authorization: Bearer <ID
  token>`: npm sends the registry's credential to any URL on the registry's host
  ([npm-registry-fetch auth.js](https://github.com/npm/npm-registry-fetch/blob/main/lib/auth.js)),
  pnpm and Yarn set the header themselves. Like `POST /api/v1/auth/oidc/token`, both routes are
  exchange endpoints: the ID token is their input, not a credential of the authentication stage
  ([identity-and-authentication.md](../identity-and-authentication.md) R-AUTH-001 exempts them).
- Both routes belong to the family `ci_exchange`: an endpoint whose surface leaves it out serves neither. The host-root route
  reaches `api` through the edge's catch-all; the route below a registry URL lies inside the `/api` prefix, and the role `packages`
  answers it there with the same handler, on every edge and without a rule of its own ([ha-and-helm.md](../ha-and-helm.md) R-HA-037,
  Q-HA-72, the owner's choice of 2026-12-14). The composition root registers both routes, not the format dispatcher, which `api`
  does not build ([Q-NPM-108](#q-npm-108--the-exchange-routes-are-the-composition-roots-and-look-up-no-repository)); the router
  keeps the host-root route where the role serves `ci_exchange` and the other where it serves `packages`.
- Quader owns the host root of `server.base_url`, which is an origin without a path
  ([operations-and-observability.md](../operations-and-observability.md) R-OPS-005, INV-6). The
  exchange URL npm derives from a registry URL on that host therefore always reaches Quader. npm
  posts the ID token whenever `NPM_ID_TOKEN` is set in GitLab CI, so this is what keeps it from
  reaching another service on a shared host.
- Validation and identity mappings are exactly those of the generic exchange
  ([ci-federation.md](../ci-federation.md), INV-10); this is a second entry point into the same
  code, not a second trust path. The audience is checked against the CI issuer's
  `allowed_audiences`, whose default holds the base URL and `npm:<host name of the base URL>`
  ([ci-federation.md](../ci-federation.md)). The second value is the audience pnpm requires on
  `NPM_ID_TOKEN` and the one npm requests itself on GitHub Actions
  (`npm:${new URL(registry).hostname}`); like the base URL, it names this installation and no
  other recipient. The setup instructions use it, so one GitLab job works with npm, pnpm and Yarn
  (R-NPM-041).
- The issued `qdr_cit_` token is **package-bound**: its scope (R-AUTHZ-013) carries one grant
  with the package include pattern equal to `{name}` and the actions `read` and `deploy`, so the
  token can publish and tag that one package and nothing else. `{name}` MUST satisfy the rules for
  new names of R-NPM-002 (400 otherwise) and is inserted as a literal pattern, escaped as
  [ci-federation.md](../ci-federation.md) R-CI-014 escapes claim values, so a path such as
  `@acme%2F*` cannot widen the token to a whole scope. If the mapping's grants do not allow
  `deploy` on `{name}` in any npm local repository, the answer is 403 and no token is issued. The scope is a ceiling under the
  mapping's grants, so a publish through a virtual repository passes its gate only where the mapping grants `read` on it, as for
  every credential ([authorization.md](../authorization.md) R-AUTHZ-009 rules 1 and 5); with `deploy` on the target alone it
  answers 403 there and publishes at the target.
- Response 201 `{"token": "qdr_cit_…"}`, `Cache-Control: no-store` on every answer; errors in npm's shape: 400 for a path that is
  no new name (`npm_invalid_name`), 401 without a Bearer credential or for an ID token the exchange refuses (format, issuer,
  signature, audience, lifetime, required claims, replay), 403 when no mapping matches or none grants `deploy` of the package, and
  the exchange's 429 and 503 with `Retry-After`. The exchange's limiter per client address runs first; the message names the
  exchange's reason unless `ci.exchange.expose_reason` is false, as on the generic route (R-CI-008). The body is not read. Lifetime:
  `npm.trusted_publishing.token_ttl`, bounded by every term of R-CI-016 (mapping, CI issuer, global ceiling, remaining ID-token
  lifetime); the configuration refuses a `token_ttl` below `ci.token.min_ttl`, which would refuse every exchange.
- The exchange writes `ci.exchange.succeeded`, whose details carry `package` (format and name), and `npm.trusted_publishing.exchange`
  (R-NPM-044: package, mapping, CI issuer) in the transaction of the token row.
- Quader MUST NOT set `_npmUser.trustedPublisher` on such publishes: pnpm's trust policy treats that field together with
  provenance as the strongest trust level, and the field would be Quader's claim about the publisher, which stage 1 of
  [signatures.md](../signatures.md) does not make (Q-SIG-12); the provenance itself is served at the attestations endpoint, and named in
  `dist.attestations` of the local document, once the public Sigstore verified it (R-SIG-028, Q-SIG-103 revised).
- Clients without a native exchange (npm 10, pnpm 10 on top of npm 10, Yarn 1) publish from GitLab
  CI through the generic exchange as a pipeline step (R-NPM-041).

Configuration (`quader.yaml`):

```yaml
npm:
  trusted_publishing:
    enabled: true     # default; false: the host root answers 404, the registry URL 501 (Q-NPM-109)
    token_ttl: 15m    # default; 1s to 6h, not below ci.token.min_ttl
```

Acceptance criteria:

- A GitLab job with `id_tokens: { NPM_ID_TOKEN: { aud: "npm:quader.example.com" } }`, the
  registry set to `https://quader.example.com/api/npm/web/npm-all/`, no configured token, and a
  mapping that grants `deploy` on `@acme/*` in its deployment target and `read` on it in `npm-all` publishes `@acme/ui` with `npm publish` (npm 11 and 12
  gate rows, host-root route), `pnpm publish` (pnpm 11 and 12 rows, registry-relative route) and
  `yarn npm publish` (Yarn 4 row, registry-relative route); the audit log shows the exchange and
  the publish under the CI identity each time.
- The same job publishing `left-pad` fails, and no token was issued.
- The returned token gets 404 or 403 on any package other than `{name}`.
- `POST /-/npm/v1/oidc/token/exchange/package/@acme%2F*`, and the same path below
  `…/api/npm/web/npm-all/`, answer 400 and issue no token.
- An ID token whose only audience is `https://other.example.com` answers 401 on both routes.

## Remote repositories

### R-NPM-023 · Upstream registries and credentials
Priority: **P1** · Covers: PKG-NPM-040, RMT-006

Remote settings are [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-024; the
format catalog entry for npm (MVP, like R-REPO-003) has one upstream preset ([R-REPO-062](../repositories-and-proxy.md#r-repo-062--upstream-presets-of-a-format)), npm public registry
(`npmjs`, `https://registry.npmjs.org/`, the default, no extra hosts), 7,200 s metadata period and 1,800 s negative period, priority members and pins
and claims supported (`pinsAndClaims`), and registers the package document `<name>` (R-NPM-003;
`n` in R-REPO-003) as the package-document path that R-REPO-029 and R-REPO-048 use. Upstream
credentials and extra hosts are the generic `remote.*` members of R-REPO-024; npm defines no
members of its own for them (repositories-and-proxy.md Q-REPO-5). npm-specific guidance:

- For a private npm upstream, `remote.authMode: bearer` with the npm token in `remote.password` is
  the form every npm registry accepts; with `basic`, the public registry requires in
  `remote.username` the real account name that owns the token (R-REPO-033 stores either).
- Credentials go only to the upstream origin and `remote.extraHosts` entries with
  `sendCredentials: true` (R-REPO-033).
- The upstream test probes `-/ping` (R-REPO-024). A web page below `500` there gives the hint `npm_registry_expected`
  ([ADR-329](../../decisions.md#adr-329--the-upstream-test-asks-the-format-what-the-probes-answer-says-of-the-address)): the address is a website, not a registry (`https://www.npmjs.com/` answers one with `403`).

Acceptance criteria:

- A remote pointing at a test registry that requires a bearer token installs a private package;
  with a wrong token `npm install` fails with a 502 naming the remote, and the test registry saw
  the credential only on requests to its own host.

### R-NPM-024 · Package document fetch and validation
Priority: **MVP** · Covers: PKG-NPM-038, PKG-NPM-039, RMT-001, RMT-018, RMT-019, RMT-020, RMT-026

The remote request path, freshness, refresh timeout, negative cache, circuit, offline modes,
invalidation and single-flight are R-REPO-025 to R-REPO-031 and R-REPO-045, without npm
exceptions. This requirement fixes what an npm remote fetches and how it is checked.

- For a metadata request of either variant, the remote fetches and stores only the **full**
  document from the upstream (`GET <upstream>/<name with %2f>`, `Accept: application/json`,
  `Accept-Encoding: gzip`, conditional per R-REPO-027) as one cache entry with variant `full`; the
  abbreviated variant is derived from it (Q-NPM-5). `time` and `_npmUser` exist only in the full
  form (the public registry's abbreviated document carries per version only `name`, `version`,
  `dist` and install fields, checked 2026-10-28), release-age and trust policies need them, and two
  independently refreshed representations could disagree about which versions exist.
- Both request variants use the flight key of the `full` entry (R-REPO-026). Concurrent
  abbreviated and full requests for one package therefore collapse into one upstream fetch: across
  replicas through the flight lock in Valkey (INV-11, [architecture.md](../architecture.md)
  R-ARCH-033), within a replica through its single-flight while Valkey is unavailable.
- A received document MUST pass these checks before it replaces the stored one, otherwise 502
  `npm_invalid_upstream_document` and the previous entry stays: valid JSON within
  the document limit (R-REPO-040); `name` equals the requested name; every `versions[v].version`
  equals `v` and every `versions[v].name` equals the name; every `dist.tarball` is an absolute
  `http` or `https` URL; every `dist.integrity` parses as SRI; at most 50,000 `versions` and at most
  100,000 entries in each of `time`, `dist-tags`, `maintainers` and `keywords`, bounds of Quader's own that a failed download names as
  `upstream_list_entries` ([remote-curation.md](../remote-curation.md) R-CUR-034,
  [Q-NPM-139](#q-npm-139--what-npm-reads-of-a-foreign-document-is-counted)).
- Members are read by their exact names, as npm, pnpm and Yarn read them, and one that is read is named once: a second `name`, `version`,
  `dist`, `repository` or `_npmUser` of an entry, a second `tarball`, `integrity` or `shasum` of its `dist`, and a second top-level member
  of any name refuse the document. Another spelling (`Name`, `Integrity`) is an unknown member, which decides nothing and passes on
  ([Q-NPM-850](#q-npm-850--an-upstreams-package-document-is-read-by-its-members-exact-names-each-once)).
- A key of `versions` that is no SemVer version in its canonical form (build metadata, a leading `v`, free text) is no version of the
  remote: its entry is read past before anything of it is checked, leaves no record and is in no document Quader serves, the merged one of
  a virtual repository included. It counts in the bound. The dist-tags and `time` stay as the upstream wrote them
  ([Q-NPM-180](#q-npm-180--a-key-of-an-upstreams-versions-that-is-no-canonical-version-is-not-listed)).
- A received document whose `time.modified` is older than that of the stored document is a stale
  copy (a lagging CDN edge or mirror). It does not replace the stored document, marks no version
  removed (R-NPM-026), renews the stored entry's freshness as a 304 would, and increments
  `quader_npm_stale_upstream_documents_total`. Without this rule, one stale answer would hide every
  version published after it until the next refresh. The stored value used for the comparison
  (`npm_remote_packages.doc_modified`) is capped at the time Quader stored that document, taken from
  PostgreSQL's clock in the storing transaction, so neither a document dated in the future (a
  skewed upstream clock) nor a replica with a fast clock can block every later refresh. When either
  document lacks a parseable `time.modified`, the rule does not apply and the received document
  replaces the stored one. `time.modified` orders documents of one upstream address only: where the stored document was asked at another
  `remote.url` ([R-REPO-027](../repositories-and-proxy.md#r-repo-027--metadata-freshness-and-refresh-timeout)), the one fetched later is
  stored with its records, whatever either says of its time.
- When a document is stored, the plug-in records per version the facts that tarball serving
  needs, so no tarball request parses a large document: upstream digests, upstream time, and the
  tarball URL in `remote_url_map` when it is not the upstream base plus the canonical path
  (R-REPO-043); and the normalized `repository` the version's provenance is held to
  ([signatures.md](../signatures.md) R-SIG-084). The same pass records versions that disappeared (R-NPM-026).
- **One stored document, one set of records, also under duplicate fills.** Two fills of one
  document run at once whenever the cross-replica lock was lost in a Valkey failover or Valkey is
  unavailable (R-ARCH-033), and the fill that commits last may carry the older document. The
  records above (the `remote_url_map` rows included, Q-REPO-119) and the removal marks of R-NPM-026 are therefore written in the transaction that
  upserts the cache entry (R-REPO-026 step 5), after it has created (`INSERT … ON CONFLICT DO
  NOTHING`) and locked the package's `npm_remote_packages` row, and only when that upsert replaces
  the stored document. The stale-copy rule above is evaluated in that same transaction, under that
  lock, against the `doc_modified` of the document stored at that moment, not against the one
  that was stored when the fetch began: a fill whose document is older than one that another fill
  committed meanwhile is a stale copy by the time it commits. A document with a later `time.modified`
  replaces the stored one even when the stored entry was fetched later, and the cache entry follows
  it (Q-NPM-57, Q-REPO-120). When the core keeps the newer stored entry
  (R-REPO-026: documents of the same or an unknown `time.modified`, or of two upstream addresses), or the stale-copy rule applies, the fill keeps the stored document, renews its
  freshness and changes no npm row. The stored document and its records then describe the same
  document, the newest one received, whichever fill commits last, so a lost Valkey lock costs one
  upstream request and never a tarball 404 for a version the served document lists (INV-3).
- Upstream 404 for a document enters the negative cache (R-REPO-028), which lives in Valkey
  behind a bounded per-replica L1 ([architecture.md](../architecture.md) R-ARCH-030).
- The rows of `npm_remote_packages` and `npm_remote_versions` describe the remote's stored
  documents. Where the core deletes a remote repository's cache entries instead of expiring them
  (the restore of a backup that excluded remote caches, R-BAK-008), these rows of that repository
  go with them (R-NPM-047).

Data model (sketch; `remote_cache_entries` and `remote_url_map` are repositories-and-proxy.md's):

```sql
CREATE TABLE npm_remote_packages (
  repo_id        bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
  name           text        NOT NULL,
  doc_sha256     bytea       NOT NULL,            -- digest of the stored upstream document
  doc_modified   timestamptz,                     -- its time.modified, capped at the store time
                                                  -- (PostgreSQL clock); NULL if absent or unparseable
  search_vector  tsvector    NOT NULL DEFAULT ''::tsvector, -- R-NPM-037, of the document's latest
  search_scope   text        NOT NULL DEFAULT '',
  search_keywords text[]     NOT NULL DEFAULT '{}',
  search_hit     jsonb,                           -- the hit the search answers; NULL until the next fill
  PRIMARY KEY (repo_id, name)
);
-- "Gone from the upstream" is not an npm column: it is the core's upstream_gone_at on the package
-- document's cache entry (R-REPO-029), set and cleared by the core alone (R-NPM-026).

CREATE TABLE npm_remote_versions (
  repo_id        bigint      NOT NULL,
  name           text        NOT NULL,
  version        text        NOT NULL,
  integrity      text,                            -- upstream dist.integrity
  shasum         text,                            -- upstream dist.shasum
  published_at   timestamptz,                     -- upstream time[version]
  listed         boolean     NOT NULL DEFAULT true,  -- false once the upstream document drops it
  repository     text,                            -- the entry's repository, normalized; NULL: none (signatures.md R-SIG-084)
  PRIMARY KEY (repo_id, name, version),
  FOREIGN KEY (repo_id, name) REFERENCES npm_remote_packages (repo_id, name) ON DELETE CASCADE
);
```

Acceptance criteria:

- `npm view react versions` through `npm-remote` causes one upstream request; repeated within the
  period, none; after it, one conditional request answered with 304.
- 50 concurrent `npm view react` requests, abbreviated and full mixed, over three replicas on a
  cold cache cause one upstream request; with Valkey stopped, at most three.
- With Valkey stopped, two replicas fill `react` at the same time. The test upstream answers the
  first with a newer document and the second with an older one, delayed so that the older one
  commits last. Afterwards the stored document is the newer one, `npm_remote_versions` lists
  exactly its versions as `listed`, every tarball it lists installs, and no
  `npm.remote.version_removed` event was written. The same holds when the older answer is the
  first to arrive and the newer one commits last.
- With the upstream unreachable and the document expired, `npm install react` succeeds from the
  stale document and cached tarballs.
- A test upstream whose document `name` differs from the request produces 502 and the previously
  stored document keeps being served.

### R-NPM-025 · Tarball URLs and tarball fetching
Priority: **MVP** · Covers: PKG-NPM-038, PKG-NPM-062, RMT-022

- In every document a remote serves, each `dist.tarball` is rewritten at serving time to the
  conventional URL under the **serving** repository's registry URL,
  `<registry URL><name>/-/<basename>-<v>.tgz`, `<v>` a canonical version and escaped as one path segment; through a virtual repository the virtual's URL is
  used (R-REPO-043). Clients then fetch every tarball through Quader with credentials, and Yarn 2+
  keeps lockfiles registry-agnostic (R-NPM-042). `dist.attestations.url` and every other URL pass
  through unchanged (R-NPM-027).
- A tarball request for a version not yet cached finds the upstream URL and expected digests from
  the records of R-NPM-024. If the document is not stored or does not list the version, the plug-in
  first fetches or refreshes the document; still unknown: 404. This serves lockfile-driven installs
  (`npm ci`), which request tarballs without documents.
- **A cached tarball** (R-NPM-026, [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)). With
  `serveRemovedVersions: true` (the default) it is served from the cache on every road without asking the upstream, whatever the
  upstream deleted since and however old its package document is; the digests it was verified against are compared with those the
  stored document announces (R-REPO-041).
- **The mark of a version the registry no longer offers** ([R-REPO-079](../repositories-and-proxy.md#r-repo-079--a-version-the-upstream-no-longer-offers-says-so)): a stored full document names every version, so a held version it
  leaves out is marked and one it names again loses the mark; the registry's 404 or 410 for the package's document marks every held
  version.
- **With `serveRemovedVersions: false` a cached tarball waits for a current document** (Q-NPM-13). It is served only
  while its package document's cache entry is current: not expired, and validated (a 200 or 304
  from the upstream, `validated_at`) after the last restore of the installation
  (`system_state.restored_at`, [backup-and-restore.md](../backup-and-restore.md) R-BAK-022), both on
  PostgreSQL's clock. Otherwise the request first revalidates the document (a conditional request
  in one flight, R-REPO-026) and then applies the marks of R-NPM-026 to the outcome. Without this,
  a lockfile install, which never requests documents, would keep receiving a version the upstream
  has withdrawn, and after a restore the restored marks of a version withdrawn later would decide
  until somebody requested its document. When the revalidation cannot reach the upstream (circuit
  open, offline, a failure of R-REPO-029), the stored marks decide, as stale serving does. The
  check is one more indexed row in the lookup that serves the tarball, on any replica, and costs at
  most one conditional upstream request per package and metadata period.
- Before a tarball that is not cached is fetched, a package document that is expired, was validated before the last
  restore or does not list the version is revalidated first (one conditional request in one flight), so the fetch is checked against
  what the upstream announces now; when the upstream cannot be asked, a recorded version's digests decide.
- Expected digests handed to the integrity check (R-REPO-041): the `sha512` entry of
  `dist.integrity`; when it has none, the strongest other entry the blob pass computes (`sha256`, then `sha1`); `dist.shasum`
  (SHA-1) only when `dist.integrity` carries no entry at all, so a legacy or wrong `shasum` next to a valid
  `integrity` refuses nothing. An `integrity` whose strongest entry is `sha384`, with no `sha512` or `sha256`, cannot be compared, because the blob pass computes
  no `sha384`; the tarball is refused with 502 `upstream_digest_missing`, since storing it unchecked is what this rule forbids
  (Q-NPM-79). A mismatch refuses the tarball with 502 `upstream_integrity_mismatch` and stores nothing, whatever
  `remote.integrity.checksumPolicy` says, because clients would otherwise fail with `EINTEGRITY` on bytes Quader had cached
  for good; for that reason the policies `ignore` and `pass-through` are refused on an npm remote, 422 with
  the reason `not_for_kind` at `/remote/integrity/checksumPolicy` (`Facts.ChecksumAlwaysVerified`). A document that announces no digest at all is stored
  and served under every policy but `require`, which refuses it with 502 `upstream_digest_missing`, as it refuses one that announces
  a SHA-1 alone; `require` also refuses a mismatch.
- **The digest is the only check of a fill.** No archive rule of a publish (R-NPM-007 step 3) runs before a fetched tarball is stored and
  served as the upstream gave it ([Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came)). `npm-remote-describe`
  reads it afterwards with the publish's reader; a refusal there changes nothing that is served (R-NPM-050).
- Hosts other than the upstream origin need `remote.extraHosts` (R-REPO-043, `foreign_host_denied`);
  every connection passes the egress policy (R-REPO-038) and the redirect rules (R-REPO-039).
  Cached tarballs never expire.
- **Pass-through** (`catalog.Facts.PassThrough`, [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-044, Q-REPO-595): a
  tarball is answered from the remote engine's answer and never read back from the store, so a remote with `cache.storeArtifacts: false`
  passes it through, verified as above and stored nowhere; the package document is cached as usual. Kit check 32.

Acceptance criteria:

- `npm view lodash@4.17.21 dist.tarball` through `npm-remote` prints
  `https://quader.example.com/api/npm/web/npm-remote/lodash/-/lodash-4.17.21.tgz`; through `npm-all`
  the `npm-all` URL.
- A test upstream serving a tarball that does not match its integrity makes `npm install` fail
  with 502 and leaves no item; once fixed, a retry succeeds.
- `npm ci` with a lockfile against an empty remote cache installs every package.
- The test upstream drops a version whose tarball is cached, and the metadata period passes. A lockfile install of it (no
  document request) is served from the cache, and the test upstream records no request. With `serveRemovedVersions: false` it
  fails with 404, the test upstream records one conditional document request, and `npm_remote_versions` marks the version
  unlisted; repeated within the period, the upstream records no request.

### R-NPM-026 · Versions removed upstream
Priority: **MVP** · Covers: quader-only

By default a remote keeps what it cached (owner, 2026-12-02 and 2026-12-03, [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)):
a version or a package the upstream removes stays served and listed, so that a build that pinned it keeps working, and a malicious
version is stopped by the malware gate, the vulnerability block and the delivery rules. The switch `npm.serveRemovedVersions`
(default `true`) says so; set to `false`, the remote stops serving what the upstream removed.

- When a refreshed document no longer lists a version, the version is marked `listed = false`, and the audit event
  `npm.remote.version_removed` is written in the transaction of the fill that replaces the stored document (R-NPM-024), so
  duplicate fills on several replicas write it once; a version the upstream lists again is marked `listed = true`. A stale
  upstream copy (R-NPM-024, older `time.modified`) never marks a version removed. A refresh that finds more than 100 versions of the
  package gone writes one event for all of them ([Q-NPM-138](#q-npm-138--more-than-100-versions-gone-at-once-are-one-audit-event)).
- **With `true`, the served document keeps what the repository holds.** The document of a remote, and a remote member's part of a virtual
  repository's merge, is the stored upstream document plus every version it no longer lists that the repository holds: a live
  version row of a cached tarball with its row of `npm_versions` (R-NPM-050). Its entry is that row's manifest, the entry the
  stored document had (from the tarball's `package.json` when the job read none), with `dist.integrity` and `dist.shasum` of the
  cached tarball where the manifest has none and `time[<version>]` from its time; `dist.tarball` is rewritten as for every
  version (R-NPM-025). A version cached seconds ago joins the document once the job wrote its row. The versions are read with
  every document request (`NPMRemoteHeldRemoved`, one indexed statement over the unlisted versions of the package), and what they
  add is part of the validator and of the rendition key, so a version that joins changes the ETag.
- **With `true`, a deleted package stays served.** When the upstream answers 404 or 410 for the package document, the core marks
  its entry gone and serves the stored copy (R-REPO-029); its cached tarballs are served, and a tarball that is not cached answers
  404 without an upstream request while the mark's negative entry stands. The cached tarball of a removed version is served on
  every road (the npm routes, `/files`, the cache view, the tiers of a virtual repository, R-NPM-003) and asks the upstream nothing
  (R-NPM-025).
- **With `false`, removed versions are refused.** Unlisted versions disappear from served documents and their tarballs answer 404
  even if cached, also for lockfile-driven requests; a gone package answers 404, its document included, and a virtual
  repository's merge leaves that member's part out. Both hold on every route that serves the tarball: the npm routes, `/files`, the
  cache view and the tiers of a virtual repository (R-NPM-003). A cached tarball waits for a current document (R-NPM-025,
  Q-NPM-13), so the delay between an upstream removal and its effect is bounded by the remote's metadata period (H-33). The marks
  (`npm_remote_versions.listed`, the core's `upstream_gone_at`) are PostgreSQL state read in the lookup that serves the tarball,
  never cached per replica or read from Valkey, so a loss of Valkey's data never makes a removed version servable again (INV-3).
  A build that needs a version the upstream withdrew legitimately keeps it by publishing the tarball to a local repository
  (R-NPM-036) or by the default.

Configuration (`npm` section of a remote repository):

```yaml
npm:
  serveRemovedVersions: true   # default; a member of the repository document (Q-NPM-59)
```

```mermaid
flowchart LR
  U["upstream document without 1.0.1"] --> F["fill: 1.0.1 listed = false, npm.remote.version_removed"]
  F --> D["served document = stored document + held 1.0.1 (npm_versions manifest)"]
  T["GET evil-1.0.1.tgz"] --> C["cached tarball, upstream not asked"]
```

Acceptance criteria:

- The test upstream drops a version whose tarball is cached; after the period the tarball is served without an upstream request,
  the document still lists the version on every replica, through the cache view, `/files` and a virtual repository, and the audit
  log has the event once. With `serveRemovedVersions: false` the document leaves it out and its cached tarball answers 404, through
  `/files` as well and on every replica, also after `valkey-cli FLUSHALL`; a deleted package's document and tarballs answer 404.
- The test upstream then answers one refresh with an older copy of the document (lower `time.modified`) that lacks the newest
  version: Quader keeps listing that version, and `quader_npm_stale_upstream_documents_total` increments.

### R-NPM-027 · Signatures, attestations and publisher fields
Priority: **MVP** · Covers: PKG-NPM-038

- Remote repositories MUST pass through unchanged `dist.signatures`, `dist.attestations`
  (including `url`), `dist.fileCount`, `dist.unpackedSize`, `_npmUser` (including
  `trustedPublisher` and `approver`), `_hasShrinkwrap`, `hasInstallScript`, `deprecated`, and every
  field the plug-in does not rewrite. pnpm's `trustPolicy` reads `_npmUser.trustedPublisher`,
  `_npmUser.approver` and `dist.attestations.provenance` together with `time`, and refuses a
  version whose trust evidence is weaker than that of earlier versions
  ([pnpm's source at v11.0.0](https://github.com/pnpm/pnpm/blob/v11.0.0/resolving/npm-resolver/src/trustChecks.ts), which does not read
  `approver` yet);
  dropping the fields would trip that policy, forging them would defeat it.
- One member is left out: `_attachments`, the inline tarballs of a registry's database form. It is content, which a reader of the document
  may not hold and no check of a download saw; a local and a virtual document carry none either
  ([Q-NPM-23700](#q-npm-23700--the-package-document-a-remote-serves-carries-no-inline-tarball)).
- Local repositories never take these fields from clients (R-NPM-007), and name the publisher of a version, a copied one included, to
  internal callers only ([Q-NPM-1831](#q-npm-1831--a-version-copied-from-a-remote-is-treated-as-any-version-of-the-local-repository)).
- Virtual repositories take all of them from the member whose version entry wins (R-NPM-030),
  never combining two members within one version. An upstream's stay for every caller, a local member's `_npmUser` for internal callers.
- Serving the keys and the attestations is built by [signatures.md](../signatures.md) R-SIG-028; see H-32. `npm audit
  signatures` keeps only the path of `dist.attestations.url` and resolves it against the registry URL (pacote 21.5.1
  `lib/registry.js`, verified again on 2026-11-21: `new URL(new URL(url).pathname, registry)`), so the rewritten URL's path
  reaches the serving repository's endpoint. R-SIG-028 rewrites the URL
  to `<serving registry URL>-/npm/v1/attestations/<name>@<version>`; its path then lies below the
  registry URL, so the request reaches the serving repository with its permissions, and no
  host-root route is needed (Q-NPM-1). `dist.signatures` stays byte for byte; registry signing of local packages is stage 2
  (PKG-NPM-037), built by [signatures.md](../signatures.md) R-SIG-050: while the installation has a signing identity,
  every version of a local repository carries Quader's `dist.signatures` and the local keys endpoint lists Quader's keys; a remote's and a
  virtual's versions keep their upstream's and their winning member's signatures. Quader's receipt attestation of a tarball is served by
  the management API, never in `dist.attestations` (R-SIG-054).
- **A repository's signature gate** (stage 3, built: [signatures.md](../signatures.md) R-SIG-061 to R-SIG-068) passes a
  tarball on its provenance, never on the registry's signature alone, which npmjs puts on every package: in a gated remote of npmjs only
  versions published with a provenance pass. The provenance bundle of a local version passes as a signature file. The package document
  keeps listing the versions the gate refuses, as for the vulnerability block (Q-SIG-89), and a refused tarball answers `E403` with the
  gate's text.

Acceptance criteria:

- Unit (`internal/formats/npm/remote`, `TestR_NPM_027_TheServedDocumentCarriesNoInlineTarball`, microseconds): an upstream document with
  `_attachments` is served without the member and its data, and with an unknown member beside it.
- For a package published upstream with provenance (for example `pnpm`), the full document through
  `npm-remote` and through `npm-all` has the upstream's `_npmUser` and `dist.attestations` for every
  version.
- `pnpm install` with `trustPolicy: no-downgrade` succeeds through `npm-all` for a tree that passes
  the policy against the public registry.

### R-NPM-050 · A version a remote cached is described as a published one
Priority: **P1** · Covers: quader-only

The package screens of a remote repository show for a version it cached what a local repository shows for a published one: the
description, the keywords, the licences, the dependencies, the runtimes, the authors, the links, the deprecation and the README
(R-API-029, R-UI-007). By the owner's rule of 2026-11-25 the documentation a format regularly carries is shown wherever it is present
([Q-NPM-91](#q-npm-91--a-version-a-remote-cached-is-described-by-a-job-from-its-entry-in-the-stored-document-and-one-read-of-its-tarball)).

- **The row.** Every live version a remote holds (a tarball it cached, R-API-081) has a row of `npm_versions` (R-NPM-006). Its
  manifest is the version's entry in the stored package document (R-NPM-024), the member the registry answers `npm view` with, without
  its `readme` and `readmeFilename` (an old document may carry them per version; the README comes from the tarball, R-NPM-051) and
  without the upstream's `dist.tarball`. Its deprecation is the entry's `deprecated`, cut at 1,024 bytes; its time is the document's
  `time[<version>]`; `integrity` and `shasum` are the SHA-512 and SHA-1 of the cached tarball's blob; `publish_tag` is empty.
- **The tarball's facts.** The file count, the unpacked size, the install script (R-NPM-007's rule on the tarball's `package.json`),
  the shrinkwrap and the README (R-NPM-051) come from one read of the cached tarball with the reader of a publish (R-NPM-007 step 3).
  A tarball that reader refuses (an upstream's archive may break a rule Quader applies to a publish) keeps the facts its entry announces
  (`dist.fileCount`, `dist.unpackedSize`, `hasInstallScript` or the entry's `scripts`, `_hasShrinkwrap`) and has no README.
- **The mark.** The reader has the installation's publish limits (`npm.publish.*`). A tarball it refuses, and one whose `package.json` names
  another package or version, is what a publish refuses: the job sets the item property `npm.unread` to the publish's code
  (`npm_bad_publish`, `npm_too_large`, `npm_manifest_mismatch`) in the transaction of the row, and a copy of the version is refused with
  `upload_would_be_refused` ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)).
  Its download does not change. `npm.unreadBy` beside it names the release and the limits that refused the tarball: another release or other
  limits read the stored tarball again, once, and one they take gets its facts and loses both
  ([Q-STOR-8750](../storage.md#q-stor-8750--a-marked-file-is-read-again-once-per-release-and-after-its-limits-changed)).
- **Once, whatever is readable.** A version without a row gets one in the run of the job that first reaches it: from its entry, else
  (the stored document does not list it any more, is lost or is no JSON) from the `package.json` of its tarball, else from its name and
  number alone; so no version is tried again for ever. Only a blob store that fails makes the job try again (5 attempts).
- **The dist-tags.** A remote's version shows the dist-tags of the stored package document that name a version the reader may read: the
  screens read them from the stored document, up to its member `dist-tags`, which the registry writes before the versions (a document
  that holds them after the versions shows none). Nothing is written for them.
- **The job.** The job `npm-remote-describe` (queue `index`, coalesce per repository and package, key
  `npm-describe:<repository id>:<name>`, 5 attempts, 10 minutes) writes the rows of one package: it reads the stored document by
  streaming it, keeps the entries and times of the versions the repository holds, and reads the tarball of each version that has no row
  yet. It holds no transaction while it reads a blob, and it writes no event, no dist-tag, no claim and no tombstone. A row that exists
  keeps the tarball's facts and takes the entry's manifest, deprecation and time again. A row or a mark that changed raises the package's
  revision ([bastion.md](../bastion.md) R-BAS-105); one that stays as it is is not written and raises nothing.
- **When it runs.** The commit of a cached tarball queues it in the fill's transaction; the row exists seconds later, longer while the
  queue `index` is busy with index builds, and a package page that is open reads it again by itself (R-UI-213). The fill that replaces a
  package's stored document (R-NPM-024) queues it while the repository holds a live version of the package, so a deprecation the upstream
  adds later reaches the screens with the next document. A revalidation the upstream answers `304` stores no document and queues nothing. A
  person's package or version screen renews a stored document past its period in the background, so that fill and this job follow the screen
  ([Q-NPM-128](#q-npm-128--a-remotes-screen-renews-the-package-document-its-versions-are-described-from)).
- **A job that failed.** The task `describe` ([operations-and-observability.md](../operations-and-observability.md) R-OPS-019)
  queues the job for every package of an npm (and Debian, R-DEB-037) remote that holds a version without its row: a version whose job
  failed after its 5 attempts (a blob store away for that whole time) is described without a change at the upstream and without a request
  to it ([Q-NPM-92](#q-npm-92--a-version-whose-description-job-failed-is-described-by-a-maintenance-task)); a copy of such a version
  queues its package's job itself (R-NPM-008, Q-NPM-132). A
  worker that starts queues a run while such a package exists; the scheduler runs it once a day (`23 4 * * *`,
  `maintenance.tasks.describe`); an operator runs it with `POST /api/v1/system/tasks/describe/run`. A run selects 100
  packages a batch by id, queues their jobs at priority 200, after the jobs a fill queues (100), and stops after 1,000 jobs, or at once
  while 200 describe jobs wait; the run after it follows in 5 minutes from its cursor. A package whose rows exist is not selected, and the
  jobs coalesce per package, so a run over a described store queues nothing.
- **Before the row.** A version without its row names its content by its stored tarball's SHA-256 and is incomplete: its page shows
  the README, the licences and the manifest's facts of the oldest copy of the identical tarball the reader may read (a local publish of
  the same bytes, another remote), and none where no copy has them, which is what the first screen of a version cached a moment ago shows
  ([api-and-ui.md Q-UI-2413](../api-and-ui.md#q-ui-2413--an-incomplete-copy-is-described-by-a-complete-copy-of-the-same-content)). A local
  package and the public one of its name and version are other bytes and lend nothing.
- **What does not change.** A cached version stays a cached version: no `npm_packages` row, no dist-tags of the repository's own (the
  served document is the upstream's, R-NPM-025), no tombstone, and the code of the local class (the documents of R-NPM-010, the dist-tag
  writes, the unpublish, the signing of R-SIG-050) reads the rows of local repositories only. The row goes with its version when the
  cached tarball is removed (R-API-081).

Acceptance criteria:

- A version of a corpus package installed through `npm-remote` answers, in the package API, the description, the licence, the
  dependencies, the deprecation and the dist-tags of its entry and `hasReadme: true`, and its README renders; with its row removed, as
  a job that failed after its attempts leaves it, a run of `describe` writes it again without a request to the upstream, and the
  run after it queues nothing (`TestR_NPM_050_ACachedVersionIsDescribedByItsEntryInTheStoredDocument`, integration area `npm`).
- With its row removed and a local publish of the same tarball beside it, the version's details show that copy's README and its facts
  (the same test); the content key of a version with and without its row (`TestR_NPM_050_AVersionWithoutItsRowNamesItsTarballsContent`,
  unit).
- The fallbacks of a version (`TestR_NPM_050_AVersionIsDescribedOnceWhateverIsReadable`), the dist-tags of the stored document
  (`TestR_NPM_050_ARemotesVersionShowsTheTagsOfItsStoredDocument`) and the bounds of the task
  (`TestR_NPM_050_TheTaskQueuesWhatIsLeftInBatchesAndStopsAtItsBounds`), unit.

### R-NPM-051 · The README of a version is stored from its tarball
Priority: **P1** · Covers: quader-only

- The first top-level README of a version's tarball that is not empty is stored with its file name, at most 64 KiB cut without a broken
  character (R-NPM-006): by a publish, and for a version a remote cached by the read of its tarball that describes it (R-NPM-050). The
  screens read the stored text; `hasReadme` is true when it is stored (R-API-029).
- A copy into a local repository stores the source's text with the rest of its row, as a publish of the same tarball would
  ([Q-NPM-131](#q-npm-131--a-cached-versions-readme-is-stored-so-that-a-copy-of-it-is-a-publish-of-the-same-tarball)).
- Nothing is fetched from the upstream for a version the repository does not hold.

Acceptance criteria:

- `TestR_NPM_051_ACachedVersionStoresItsREADMEAsAPublishDoes` (unit): the text and the cut, an empty README and an unread tarball; the
  README answers of R-NPM-050's integration test, of the cached version and of its copy in a local repository.

## Mirror discovery

What an npm remote in mode `mirror` discovers and stores ([repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-050 to R-REPO-052; tests name R-REPO-051). The engine, the bounds and the throttling are the core's; this section is
what the npm format contributes through the mirror interface of [architecture.md](../architecture.md) R-ARCH-008
(Q-ARCH-284).

- **What an upstream offers.** The public registry has a replication service at `https://replicate.npmjs.com/`, separate from
  the registry host, since its change of 2025 (the
  [migration notes](https://github.com/orgs/community/discussions/152515) of the
  [deprecation notice](https://github.blog/changelog/2025-02-27-changes-and-deprecation-notice-for-npm-replication-apis/)):
  the root answers `update_seq`; `registry/_changes` answers the changed document ids after `since`, with `limit` at most
  10,000 (default 1,000) and without `include_docs`; `registry/_all_docs` answers the ids sorted, from `startkey` to `endkey`
  with `limit`, without `include_docs` and without `skip`; package documents are not served there but by the registry. Other
  npm registries (a private registry, another Quader) offer no feed and no complete listing.
- **Methods** (Q-NPM-69):
  - `feed`, offered when `remote.url` is the public registry (`https://registry.npmjs.org/`, without query, fragment or user information: `discover.SameUpstream`, Q-NPM-75): a full pass first reads the
    root's `update_seq` and keeps it as the cursor of the next incremental pass, then lists names with `_all_docs`, one key
    range per literal prefix of a pattern of `remote.mirror.include` ([remote-curation.md](../remote-curation.md) R-CUR-017; `startkey` the prefix, `endkey` the prefix followed by `￰`), or the
    whole key space without such patterns, paged by `startkey` after the last id and `limit: 10000`. An incremental pass
    reads `_changes` from the stored sequence with `limit: 10000` and takes the ids of the changes; a change marked
    `deleted` makes the pass refresh that package's document (R-NPM-026) and store nothing. The ids are package names; each
    is checked against the mirror's scope, the delivery rules, the claims and the name rule of R-NPM-002.
  - `listing`: not offered by any npm upstream; `auto` skips it. npm's search (`-/v1/search`) is a ranked text search with
    a capped window, not a listing, and is not used (Q-NPM-70).
  - `names`: the patterns of `remote.mirror.include` without a wildcard, read as package names, the names of the delivery rules that allow a package
    or a version in mode `onlyAllowed` (R-CUR-017), and the npm packages the repository holds.
- **The plan of a package.** The format fills the full package document (`<name>`, variant `full`, R-NPM-024) through the
  remote engine and returns its versions newest first by semver precedence, each with its tarball path (R-NPM-025), the
  announced size where the document has one (`dist.unpackedSize` is not the tarball's size and is not used; Q-NPM-74) and whether it is
  a prerelease (semver: a version with a pre-release part). The version of the `latest` dist-tag always counts, whatever
  `maxVersionsPerPackage` and `includePrereleases` say (Q-NPM-71). Versions marked removed upstream (R-NPM-026) are not in the
  plan (the stored document lists the versions the upstream lists; a package without versions, unpublished or not found
  is an empty plan), and neither is a version whose text is not the canonical form of R-NPM-015, whose tarball no client can
  request under a canonical path (Q-NPM-74). Tarballs are fetched through the format's artifact gate (`BeforeArtifact`), so the document's `integrity` is verified
  as for a client (R-NPM-025).
- **Hosts** (Q-NPM-72). The feed requests go to `replicate.npmjs.com`, a discovery host that the format declares for its
  well-known upstream: they pass the egress address rules, TLS verification and the redirect rules of the remote's client, and
  carry no credential and no `Authorization` header. Every other request of a pass goes to the upstream origin or an
  `extraHosts` entry, as a client's does.
  `extraHosts` does not list `replicate.npmjs.com`; an outbound allow list for a mirror of the public registry names it too.
- **Cursor.** `{"seq": "<update_seq or the last change's seq>"}` for the feed, `{"seq": "<update_seq>", "after": "<last id>",
  "range": n}` within a full pass, so that the sequence read before the listing reaches its last page (Q-NPM-73); at most
  4 KiB, opaque to the core. A sequence is stored and sent back as the service gave it (a number or a string). A page
  holds at most the `limit` the core asked for; a pass that has more continues from the cursor of its last used id or change.
  A replication answer of 404, 410 or 501 ends the method with `discovery_unavailable`; any other failure is a failure of the
  call.

Acceptance criteria (integration, the npm stub of R-REPO-059 serving the replication paths under a second host name):

- A mirror of the stub as public registry with `includePatterns: ["@acme/*"]`: the full pass sends `GET /` and
  `registry/_all_docs?startkey="@acme/"&endkey="@acme/￰"&limit=10000` to the replication host, documents and tarballs of the
  `@acme` packages to the registry host, and nothing else; the replication host never receives an `Authorization` header.
- After the stub's feed adds a change for `@acme/a` and one marked `deleted` for `@acme/b`, the incremental pass sends
  `registry/_changes?since=<stored>&limit=10000`, stores the new tarball of `@acme/a`, refreshes the document of `@acme/b`, which
  the stub now answers with 404, and `npm view @acme/b` through the remote answers `E404`.
- A mirror of a private npm stub with `includePatterns: ["@acme/a", "@acme/*"]` and `discovery: auto` takes the method `names`:
  it stores `@acme/a` and the packages the repository already holds, and sends no request to a replication host.
- With `maxVersionsPerPackage: 1` and `latest` on `1.1.0` while `1.2.0` is the highest version, the pass stores `1.2.0` and
  `1.1.0`.

## Virtual repositories

### R-NPM-028 · npm capabilities of the virtual and priority mechanisms
Priority: **P1** · Covers: REPO-018, RMT-037

The npm plug-in declares support for priority members (R-REPO-022) and for pin rules and
namespace claims (R-REPO-023, catalog member `pinsAndClaims`) in the format catalog (R-REPO-003).
Both take effect in the merge of R-NPM-030 and in tarball resolution exactly as specified there;
npm adds nothing to them. The resolution explanation (R-REPO-019) reads a version's document and the dist-tags as the package
document they are forms of, and refuses a path that names nothing stored
([Q-NPM-129](#q-npm-129--a-version-document-and-the-dist-tags-read-as-the-package-document)).

Acceptance criteria:

- `GET /api/v1/formats` lists npm with `"priorityMembers": true` and `"pinsAndClaims": true`.
- A priority remote that holds `widget` makes `npm-all` serve only its versions of `widget`.

### R-NPM-029 · Writes through the deployment target
Priority: **MVP** · Covers: PKG-NPM-045, REPO-038

Writes through a virtual repository go to `virtual.deployTarget`
([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-021; without a target 405
`no_deploy_target` to a caller with `read` on the virtual repository, [Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)), with the target's
permissions, patterns and ownership (R-AUTHZ-009 rule 5).
npm specifics:

- Publish, metadata `PUT`, `-rev` writes, tarball `DELETE` and dist-tag `PUT`/`DELETE` are all
  routed; responses keep the virtual's registry URL in every URL they contain.
- `GET {name}?write=true` on a virtual returns the deployment target's own document, with tarball
  URLs under the virtual's registry URL, so read-modify-write clients (`npm deprecate`, `npm
  unpublish`) never send merged upstream versions back; a package absent from the target answers
  404 there.

Acceptance criteria:

- With `.npmrc` pointing only at `npm-all`, `npm publish`, `npm dist-tag add`, `npm deprecate`
  and `npm unpublish` of `@acme/ui` all act on `npm-local`.
- `npm deprecate lodash@"<5" "x"` through `npm-all` (lodash only upstream) fails with 404 and
  changes nothing.

### R-NPM-030 · Merged package document
Priority: **MVP** · Covers: PKG-NPM-042, REPO-033, REPO-035, REPO-036, REPO-037

Member selection is R-REPO-019 steps 1 to 5: patterns on the canonical path, pin rules and
namespace claims of local members (R-REPO-023, decided without regard to the caller), per-member
`read` (R-AUTHZ-009), priority order. The npm merge over the remaining members:

1. **Versions**: union over the members that know the package. For each version the entry comes
   from the member that tier resolution would pick for that version's tarball (R-REPO-019): local
   members in order, then remote members that hold the tarball in cache, then remote members in
   order. That member supplies the complete manifest, `dist`, `deprecated`, `_npmUser` and
   `time[version]`; `dist.tarball` is rewritten to the virtual's registry URL.
2. **Dist-tags**: R-NPM-031; tags pointing to a version absent from the merge are dropped.
3. **time**: `created` = earliest and `modified` = latest of the contributing members' values; one
   entry per version from its winning member. A version a local member holds as a copy of an upstream's has the time the remote member
   lists for it. Unit, with the fields of step 4: `TestR_NPM_030_ACopyDescribesNoPackageOfItsUpstream`.
4. **Top-level fields** (`description`, `readme`, `keywords`, `license`, `repository`,
   `homepage`, `bugs`, `author`, `maintainers`) come from the member whose version `latest` points
   to. Where that version is a local member's copy of an upstream's and a remote member lists it, they are that remote member's
   ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
   `_npmUser` of a version a local member supplies, and `maintainers` where it supplies `latest`, are served to internal callers
   only; the merge is cached once and the answer leaves them out
   ([Q-NPM-1832](#q-npm-1832--the-merged-document-notes-which-of-its-publishers-are-the-installations)). Unit:
   `TestR_NPM_030_AMergedDocumentNamesNoPublisherOfALocalMemberOutside`.
5. `_id` and `name` are the requested name; `_rev` is synthetic; `_attachments` and `users` are
   omitted.
6. A version present in two members with different `integrity` increments
   `quader_npm_virtual_version_conflicts_total` and is logged with both members, a signal of
   shadowing or of a confusion attempt.
7. npm has no separate latest-version request kind: every document request is a merge over all
   selected members including upstreams (REPO-036), and `GET {name}/latest` reads the merged
   dist-tags.

With automatic namespace claims on (`local.autoClaim`, R-REPO-023 default), a package present in a
claiming local member never mixes
with upstream versions, so the textbook confusion attack (public `acme-internal@99.0.0` next to an
internal `acme-internal@1.0.0`) cannot make the public version `latest`, and pnpm's trust policy
never sees local versions without trust evidence next to upstream versions with it.

Caching is R-REPO-020: the merged-metadata cache in each replica's memory, never in Valkey
([architecture.md](../architecture.md) Q-ARCH-16, Q-NPM-10), keyed by the fingerprint of the
permission-filtered member list, with an expiry no later than that of the contributing remote
entries. The core's merged-metadata cache also compares the package's `packages.rev_seq` in every
eligible local member, recorded as 0 for a member that does not hold the package
([architecture.md](../architecture.md) R-ARCH-015, one `RevSeqs` query per request), so a publish,
including the first local publish of a name that so far came only from a remote member, is
visible through the virtual on every replica as soon as it has returned, without any message
between replicas. A remote refresh with new content evicts merged entries early through the
`metadata_changed` signal over Valkey ([architecture.md](../architecture.md) R-ARCH-018); its
delivery is at most once, nothing waits for it, and without it a merged entry ends with the remote
entry it was built from. The check needs no npm code; npm's writes only have to increment the
generic column (R-NPM-006).

Acceptance criteria:

- `npm view lodash versions` through `npm-all` lists the upstream versions.
- `acme-internal@1.0.0` in `npm-local` (published by a `manage` holder, R-REPO-048),
  `acme-internal@99.0.0` in the test upstream: `npm install acme-internal` through `npm-all`
  installs `1.0.0`, for a caller who cannot read `npm-local` it answers 404 (R-REPO-023), and
  neither install causes an upstream request for the name.
- A version present in both members with different bytes installs the local bytes, and the
  conflict counter increments.
- Publishing to `npm-local` and immediately reading through `npm-all` on the other replica shows
  the new version in 100 of 100 runs, with Valkey running and with Valkey stopped. Test note: the
  100 runs are a measurement of the tail and run in the nightly (`make test-performance`,
  `TestR_NPM_030_APublishToTheTargetIsVisibleThroughTheVirtualRepositoryOnAnotherReplica`); per change,
  a document the other replica has cached shows four publishes at once with Valkey stopped
  (`TestR_NPM_030_AVirtualDocumentAnotherReplicaHasCachedShowsAPublishAtOnce`), and another replica's
  pool reads the raised `rev_seq` and the document of the same revision right after each publish
  (`TestR_ARCH_015_AnotherReplicaReadsTheRevisionAndTheDocumentOfAPublishAtOnce`).

### R-NPM-031 · Dist-tag merge
Priority: **MVP** · Covers: PKG-NPM-043, PKG-NPM-031

- `latest` (`npm.latestStrategy`): `highest-member-latest` takes the highest SemVer among the
  contributing members' own `latest` values, non-pre-release values preferred. A member keeps
  authority over its `latest` (an upstream that moved `latest` back is respected) while a newer
  `latest` elsewhere wins. `newest-published` takes the member `latest` with the newest `time`, each by its own member's time.
- A local member's value of a tag that names a copy of an upstream's version does not count while a remote member has a value of that
  tag which the merged document holds: the version is the upstream's, and so is the tag
  ([Q-REPO-233980](../repositories-and-proxy.md#q-repo-233980--a-copy-out-of-a-remote-is-not-checked-against-that-remote-where-it-hides-nothing-of-it)).
- Other tags (`npm.distTagStrategy`): `member-order` takes the value of the first contributing
  member in resolution order; `highest-semver` the highest among the members' values;
  `newest-published` the newest by `time`.
- `GET -/package/{name}/dist-tags` on a virtual returns the merged tags.

Configuration (`npm` section of a virtual repository):

```yaml
npm:
  latestStrategy: highest-member-latest   # default (proposed); highest-member-latest | newest-published; a member of the repository document (Q-NPM-59)
  distTagStrategy: member-order           # default (proposed); member-order | highest-semver | newest-published
```

Acceptance criteria:

- Two local members with `latest` `1.4.0` and `2.0.0` of one package: the virtual's `latest` is
  `2.0.0`; a third member's `latest` of `3.0.0-rc.1` does not win.
- A `beta` tag present in both members resolves to the first member's value with `member-order`
  and to the higher version with `highest-semver`.
- A local member with a copy of the upstream's `2.0.0`, which it tags `latest`, beside a remote member with `latest` `1.9.9`: the virtual's
  `latest` is `1.9.9` with either strategy (`TestR_NPM_031_ACopyMovesNoTagOfItsUpstream`).

### R-NPM-032 · Virtual metadata cache period
Priority: **MVP** · Covers: PKG-NPM-044, REPO-037

The catalog's virtual metadata cache period is `virtual.mergedMetadataTtlSeconds` (R-REPO-020,
default 7,200 s). For npm it applies to merged package documents, dist-tag documents and
single-version documents; tarballs are never subject to it; local member changes bypass it
(R-NPM-030); and a merged entry never outlives the remote entries it was built from, so the
virtual period does not add to the remote metadata period.

Acceptance criteria:

- With `mergedMetadataTtlSeconds: 600` and a remote metadata period of 60 s, a version published
  to the test upstream is visible through `npm-all` within about 60 s.
- With `mergedMetadataTtlSeconds: 0`, every request re-merges; a publish to `npm-local` is
  visible immediately for any value.

### R-NPM-033 · Pin rules and global namespace claims for npm
Priority: **MVP** · Covers: PKG-NPM-042, REPO-011, RMT-034

Dependency-confusion protection is [repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-023 (pin rules and namespace claims with scope `members` or `global`, automatic claims
included) together with R-REPO-005 patterns. This page uses R-REPO-023's terms: a *global
namespace claim* is a claim with scope `global`. npm applies them as follows:

- Pin-rule and claim patterns are npm package-name patterns matched against the normalized name:
  `@acme/*` covers scope `@acme`, `acme-*` unscoped names with that prefix. They are limited to the two forms
  of R-REPO-023, an exact name or a literal followed by one trailing `*` or `**`, because only for those is
  "most specific wins" a total order: `@acme/util`, `@acme/*`, `acme-*`, `*` (every unscoped name) and `**` are
  valid, `@*/*` and `a*b` answer 422 `invalid_pattern`. The include and exclude lists of R-REPO-005 take the full
  name-pattern syntax.
- A pinned or claimed name restricts every npm request about the package: documents of both
  variants, single-version documents, tarballs, dist-tags and search hits (R-NPM-037). Audit
  forwarding withholds every name covered by a claim of any scope or a pin rule (R-NPM-038).
- Recommended configuration for an organization that owns `@acme`: a global namespace claim
  `@acme/*` on the npm local repository that publishes it (every virtual repository consults only
  that member for `@acme` names, and with remote refusal no remote ever fetches them, also when
  addressed directly); where several local repositories publish `@acme` packages, a pin rule
  `@acme/*` listing them on each virtual repository.
- The client setup instructions derive release-age exemptions from these patterns (R-NPM-012).

Acceptance criteria:

- Global namespace claim `@acme/*` on `npm-local` (remote refusal on, R-REPO-023), the test
  upstream publishes `@acme/new-thing@1.0.0`: `npm install @acme/new-thing` through `npm-all` and
  through `npm-remote` fails with 404, and the upstream records no request. After
  `@acme/new-thing@0.1.0` is published to `npm-local`, the install through `npm-all` picks
  `0.1.0`.
- `npm search scope:acme` through `npm-all` returns no upstream hit.

### R-NPM-034 · External dependency rewrite
Priority: **P1** · Covers: PKG-NPM-046, REPO-040

Built on 2026-12-14: [external.go](../../../internal/formats/npm/external.go) (the list, the rewrite, the route `npm.external.get`), its
step in `serveFull` of [handlers_remote.go](../../../internal/formats/npm/handlers_remote.go), and the host's hand-over `Host.Files`
([handover.go](../../../internal/api/dispatch/handover.go),
[ADR-525](../../decisions.md#adr-525--a-format-hands-a-request-to-another-repositorys-routes-at-files-for-the-caller)). The setting is
[Q-NPM-111](#q-npm-111--the-setting-is-a-list-of-generic-remotes-empty-rewrites-nothing), how its keys are read
[Q-NPM-112](#q-npm-112--a-key-is-checked-when-it-is-written-and-again-when-a-document-is-served), which URL is rewritten
[Q-NPM-113](#q-npm-113--a-url-is-rewritten-only-when-the-remote-fetches-it-exactly-as-written).

A dependency on a tarball URL makes a client fetch from the internet directly. A virtual repository rewrites such a dependency so the
client fetches it through a generic remote of its project.

- `npm.externalDependencies` of a virtual repository lists generic remote repositories of its project by key. A write whose key names no
  generic remote of the project (missing, another format or class, being deleted) answers `422 unknown` at
  `/npm/externalDependencies/<i>`, on every write (Q-NPM-121). A key whose remote stops serving later (deleted, disabled, changed) is
  skipped and logged once (Q-NPM-122).
- An `http` or `https` URL in `dependencies`, `optionalDependencies` and `peerDependencies` of every version of a served document (full,
  abbreviated, single version) becomes `<virtual registry URL>-/external/<key>/<rest>` when a listed remote fetches it exactly as written;
  of several, the longest upstream path wins. Anything else stays: another host, a query, a fragment, user information, a git URL (Q-NPM-7).
- Not rewritten: `devDependencies`, the document of `?write=true` (a read-modify-write client must not send rewritten specs back), the
  documents of a local or remote repository, the `package.json` inside a tarball.
- The rewrite runs after the merged-metadata cache, onto the serving registry URL. The key and upstream URL of every usable remote are part
  of the document's content, so its ETag and rendition change with the list and with a remote's URL (R-NPM-013).
- `GET` and `HEAD -/external/{key}/{path}` of the virtual repository are handed to that remote's route at `/files/`: the caller's `read`
  of the virtual repository admits the request (the coarse check), the caller's `read` of the remote decides the file (404 or 403,
  R-AUTHZ-016), and the remote fetches, caches and serves it with its egress rules and gates. A key the list does not name or skips, and
  the route on a local or remote repository, answer 404.

```mermaid
sequenceDiagram
  participant C as client
  participant V as npm-all (virtual)
  participant G as ext-tarballs (generic remote)
  participant U as downloads.example.org
  C->>V: GET app
  V-->>C: "widget": "…/npm-all/-/external/ext-tarballs/widget-1.0.0.tgz"
  C->>V: GET -/external/ext-tarballs/widget-1.0.0.tgz
  V->>G: Host.Files: decided for the caller on ext-tarballs
  G->>U: first request only
  G-->>C: the file, cached
```

What the clients do with a tarball URL dependency, read in their sources on 2026-12-14 [V-code]:

| Client | Resolving | Credential on the rewritten URL | Lockfile |
|---|---|---|---|
| npm 11.21 (`pacote` `RemoteFetcher`, `@npmcli/arborist` `shrinkwrap.js`) | fetches the URL and reads the `package.json` of the tarball | yes: `npm-registry-fetch` `getAuth` walks the URL's path up to the registry's `//host/path/:_authToken` | the entry's `version` is the URL, no `resolved`, plus `integrity`; `replace-registry-host` (default `npmjs`) leaves it |
| pnpm 11.29 (`resolving/tarball-resolver`) | a `HEAD`, a `GET` on 405, then the fetch | yes over https: `getAuthHeaderByURI`, the longest registry prefix | `resolution.tarball`: the URL, or the address after redirects when a 2xx answer says `Cache-Control: immutable` |
| Yarn 4 (`plugin-http` `TarballHttpFetcher`) | fetches through `httpUtils.get` | **no**: only `networkSettings` (proxy, CA, client certificate) | the locator `name@<URL>` and its checksum |

A lockfile written before the rewrite keeps the upstream URL and fetches it directly until the dependency is resolved again. Yarn 4
installs a rewritten dependency only where an anonymous caller may read the virtual repository and the remote,
and gets `401` or `404` otherwise; leave the list empty for a repository Yarn 4 installs from.

Configuration (`npm` section of a virtual repository):

```yaml
npm:
  externalDependencies: []   # default; [ext-tarballs] is an example: generic remotes of the same project, bare keys
```

Acceptance criteria:

- A package depending on `"widget": "https://downloads.example.org/widget-1.0.0.tgz"`, with generic remote `ext-tarballs` →
  `https://downloads.example.org/`, installs through `npm-all`; the lockfile records the Quader URL; the second install is served from
  cache.
- A dependency on another host stays unchanged; a remote the setting does not name answers 404; a caller without `read` on the remote
  is refused.

## Search, audit and maintenance

### R-NPM-035 · Recalculate npm metadata
Priority: **P1** · Covers: PKG-NPM-030, FMT-012, REPO-009

Built on 2026-12-14: [formatdata/npm/reindex.go](../../../internal/formatdata/npm/reindex.go) (the job `npm-reindex`, the comparison,
the writes), [npm_reindex.sql](../../../internal/meta/postgres/queries/npm_reindex.sql) (the statements) and
[reindex.go](../../../internal/formats/npm/reindex.go) (the reader with the publish limits), and the section **Package metadata** of a
local repository's page, one panel with NuGet's ([package-reindex.ts](../../../web/src/app/features/repositories/package-reindex.ts)); the checkpoint is
[Q-NPM-106](#q-npm-106--a-reindex-saves-its-checkpoint-right-after-a-step-commits), what it writes and reports
[Q-NPM-107](#q-npm-107--a-reindex-writes-the-tarballs-facts-into-the-columns-and-the-stored-manifest-and-leaves-an-unreadable-version-as-stored).

`POST /api/v1/projects/{projectKey}/repositories/{repoKey}/reindex` ([repositories-and-proxy.md](../repositories-and-proxy.md)
R-REPO-016) on an npm local repository runs the npm rebuild as the job `npm-reindex`: for every live version it re-reads the tarball
from the blob store, recomputes `file_count`, `unpacked_size`, `has_install_script`, `has_shrinkwrap` and the readme source (with the
server's members of the stored manifest npm's clients read), re-checks the dist-tag invariants of R-NPM-016, rebuilds the search vector
(R-NPM-037), and increments `packages.rev_seq` of every changed package. It never changes a stored integrity value; a tarball whose
bytes no longer match it, or whose blob has no readable copy, counts as `damaged` and is left as stored. The job's result and the
repository page are the only places that name it: the reindex writes no audit event, metric or alert for it. Finding and marking a
damaged copy is the work of the blob store's integrity scrub ([storage.md](../storage.md) R-STOR-027). A remote or a virtual repository
answers `422 not_applicable`; a virtual repository's merged cache is dropped by the cache invalidation (R-REPO-045). The repository page
offers it as **Package metadata**, the section NuGet's reindex has (R-UI-213).

```mermaid
flowchart LR
    W[worker] -->|short read| P[next 50 packages after the checkpoint]
    P --> T[each live version's tarball, streamed, no transaction open]
    T -->|differs| X[one short transaction: rows, tags, search, rev_seq under the row locks]
    X --> C[checkpoint = last package ID]
    C --> W
```

The rebuild runs on a `worker` replica (INV-2) and streams each tarball from the object store outside any transaction. It walks
packages in `packages.id` order and writes each batch's changes in one short transaction under the packages' row locks; the last package
ID of the batch is stored in the job's `checkpoint` ([architecture.md](../architecture.md) R-ARCH-016) right after that transaction
commits, so the checkpoint never runs ahead of committed work. A worker that is drained releases the job, a lost one lets its lock
expire, and another worker continues after the checkpoint; repeating a package is harmless, because the rebuild is idempotent and
increments `rev_seq` only for a package whose values changed. The job's result counts the packages and versions read, the packages
rewritten, and the versions left as stored (`damaged`, `refused`), naming up to 20 of each.

Acceptance criteria:

- After the `file_count` of all versions is cleared in a test database, a reindex restores them and `npm view @acme/ui dist.fileCount`
  is correct again.
- A reindex resumed from a checkpoint does not read the packages before it, and a second reindex raises the revision of no package it
  left unchanged. The release of the job at a drain and its resumption with `attempt` unchanged are the job engine's, tested once
  ([architecture.md](../architecture.md) R-ARCH-016).

### R-NPM-036 · Deploy a tarball without the npm client
Priority: **P1** · Covers: PKG-NPM-017, PKG-NPM-018, ART-006

- `PUT /files/<projectKey>/<npm local>/<path>` with a `.tgz` body (also used by the screen's **Upload package**) is a publish: name and
  version come from the tarball's `package.json`, which is also the manifest, and R-NPM-007 (without the manifest comparison),
  R-NPM-008 and R-NPM-016 apply. The tag is `latest` unless the query parameter `distTag` names another. The files handler hands the
  request to the format dispatcher, which decides it as a route of npm's (Q-NPM-96); the answers are those of the files API (R-STOR-007:
  `201` with the item's description, `Location` and `ETag`, problem bodies), with npm's codes for npm's refusals.
- The manifest is what npm publishes of that `package.json`: the normalization steps of R-NPM-007 applied, every `_`-prefixed key
  dropped (no client ran), and the server's fields set as for every publish. `npm.publish.manifest_consistency` does not apply: there is
  no second manifest.
- `<path>` MUST equal the canonical path derived from the tarball; otherwise 400 `npm_deploy_path` naming the canonical path (member
  `canonicalPath`). This is PKG-NPM-018's path enforcement, always on. A path that names a version of a package is decided as a publish
  of that package before the body is read (`deploy` on the package document and the ownership question of R-AUTHZ-018).
- Any other file type, and a folder, in an npm repository answers 400 `npm_deploy_path` before the body is read. A virtual repository
  hands the deploy to its deployment target, where it is that repository's publish (without one, 405 `no_deploy_target`). A remote
  repository answers 405 with `Allow: GET, HEAD, DELETE`, the methods `/files/` serves there (R-STOR-007). Permission as publish.
- The latest guard applies as for `npm publish`: the deploy is a publish (Q-NPM-60), and its `201` carries the guard's `npm-notice`.
  A deploy of the same bytes by the same principal within `npm.publish.retry_window`, under the same tag, is the acknowledged retry of
  R-NPM-007 step 4 and answers `200` with its `npm-notice`; any other deploy of a stored version answers 409 `npm_version_exists`.
- `Repr-Digest` is checked as on every deploy; properties come with the header `Quader-Properties` or as matrix parameters after the repository key ([storage.md](../storage.md)
  R-STOR-009).
- The UI's content route (`PUT …/content/{path}`, role `api`) publishes nothing: it answers 409 naming the npm protocol and `/files/`,
  because a publish asks the upstreams of the shadowing check, which the role `api` does not (R-ARCH-001). The screen uploads with the
  token of `createUploadToken`, whose `publishPath` for npm is the repository's `/files/` address
  ([api-and-ui.md](../api-and-ui.md) Q-UI-1879).

Acceptance criteria:

- `curl -T ui-1.3.0.tgz -H "Authorization: Bearer ${QUADER_TOKEN}"
  https://quader.example.com/files/web/npm-local/@acme/ui/-/ui-1.3.0.tgz` answers 201 and `npm
  install @acme/ui@1.3.0` installs it; uploading the same file to `…/npm-local/misc/ui.tgz` answers
  400 naming `@acme/ui/-/ui-1.3.0.tgz`.
- A user with `deploy` on `web/npm-local` sees **Upload package** in the toolbar of its packages, drops `ui-1.3.0.tgz` there, and reads
  "The package is published: @acme/ui 1.3.0" with **Open version**; a reader sees no such act. When the latest guard kept `latest` where
  it was, or the upload was the acknowledged retry, the result also reads "The server notes:" with the answer's `npm-notice`.
- `PUT …/files/web/npm-all/@acme/ui/-/ui-1.3.0.tgz` into a virtual repository whose deployment target is `npm-local` answers 201 with the
  item of `web/npm-local`; the same `PUT` into a remote repository answers 405 with `Allow: GET, HEAD, DELETE`.

### R-NPM-037 · Search
Priority: **P1** · Covers: PKG-NPM-048, SRCH-050

Built on 2026-12-13: [search.go](../../../internal/formats/npm/search.go) (the route, the qualifiers, the decisions per name, the
answer), [formatdata/npm/search.go](../../../internal/formatdata/npm/search.go) and
[npm_search.sql](../../../internal/meta/postgres/queries/npm_search.sql) (the columns and the statements); the matching and the scores
are [Q-NPM-99](#q-npm-99--a-search-matches-word-prefixes-and-scores-the-exact-name-first), the bounds
[Q-NPM-100](#q-npm-100--size-from-and-the-scans-of-a-search-are-bounded), the writes [decisions.md](../../decisions.md) ADR-488.

`GET -/v1/search?text=<query>&size=<n>&from=<n>` (`npm search`, `pnpm search`):

```json
{
  "objects": [
    {
      "package": {
        "name": "@acme/ui", "scope": "acme", "version": "1.2.0", "description": "Acme UI kit",
        "keywords": ["ui"], "date": "2026-10-28T09:12:44.512Z",
        "links": { "npm": "https://quader.example.com/ui/projects/web/packages/npm/@acme/ui" },
        "publisher": { "username": "alice" }, "maintainers": [ { "username": "alice" } ]
      },
      "score": { "final": 1.0, "detail": { "quality": 1.0, "popularity": 1.0, "maintenance": 1.0 } },
      "searchScore": 1.0
    }
  ],
  "total": 1,
  "time": "2026-10-28T10:00:00.000Z"
}
```

- `size` defaults to 20, maximum 250 (a larger one is cut to 250, one below 1 is 1, an unreadable one is the default); `from` defaults to 0, and
  a `from` beyond 5,000 answers an empty page with the total (Q-NPM-100); `quality`, `popularity` and `maintenance` are accepted and
  ignored. `links.npm` is the package's page in the project of the repository that supplied the hit, on an endpoint with
  `exposure: rules` in the project of the addressed repository for every hit ([endpoints.md](../endpoints.md) R-EP-018), on the web interface's origin
  (a further endpoint's `ui_base_url`, `server.base_url` by default, a Bastion's own host for its forward;
  [Q-NPM-116](#q-npm-116--a-search-links-a-package-at-its-page-of-the-web-interface)); an endpoint whose `ui_base_url` is empty
  leaves `npm` out, and `links` is `{}` ([endpoints.md](../endpoints.md) Q-EP-113).
- A local repository's hit names its `publisher` and `maintainers` to internal callers only; for everyone else `publisher` is absent and
  `maintainers` an empty list, which npm needs on every hit ([Q-NPM-1830](#q-npm-1830--who-published-a-local-version-is-shown-only-to-people-of-the-company)).
- Qualifiers `scope:<scope>` and `keywords:<k1,k2>` MUST be honoured; other qualifiers are free
  text. The free words are prefixes, every one required; a text of qualifiers only lists every package they admit (Q-NPM-99). The
  question is read by the parser that built the vector, so a word it cuts (`00e3f8` is the number `00e3` and the word `f8`) is found by
  itself and by its prefixes ([Q-NPM-115](#q-npm-115--a-searchs-question-is-read-by-the-parser-of-its-vector)); the parts of a cut word
  are a phrase and only the last is a prefix, so `1e5x` finds `1e5xylo` and not `1e55 xylophone`
  ([Q-NPM-124](#q-npm-124--only-the-last-part-of-a-word-the-parser-cuts-is-a-prefix)).
- Index: PostgreSQL full-text over name, description and keywords of each package's `latest`
  version (`search_vector` of R-NPM-006 and R-NPM-024), updated inside the publish, unpublish and
  dist-tag transactions, so a package is searchable as soon as its publish returns. Remote
  repositories search their stored documents only and never send the query upstream; a result whose package the remote's delivery
  rules do not deliver is dropped (R-NPM-049). A package whose `latest` the caller may not see (the exposure, a remote's delivery rules,
  a read decided per version) is answered with the newest version the caller may see, by the rule that moves `latest` in a filtered
  document (R-NPM-016), and left out where there is none; a local package is then shown with that version's text and kept only where
  that text matches, a remote's with the version and its time
  ([Q-NPM-114](#q-npm-114--a-search-answers-a-hidden-latest-with-the-newest-visible-version-read-at-search-time)). Searching the upstream is the upstream catalogue's, a surface of the management API for
  a person, never this route ([remote-curation.md](../remote-curation.md) R-CUR-007). Virtual
  repositories search the members selected as in R-NPM-030, deduplicate by name in member order, a remote member's package in place of a
  local member's that would be shown with a copy of an upstream's version (R-NPM-031), where the caller may fill that remote member,
  and rank by text relevance, returned as score; the order of equal scores is Q-NPM-100's.
- Permission: `read`, results filtered per name (R-AUTHZ-007), with the endpoint's exposure (R-NPM-048) and the claims, pin rules and
  patterns that keep that very name away from a member (R-NPM-033,
  [Q-CUR-2660](../remote-curation.md#q-cur-2660--an-exact-name-is-kept-from-a-member-only-where-it-is-protected-itself)). Where these are decided in the format, a request reads at most 50,000
  matches and answers 400 beyond ([H-3531](#h-3531--a-search-whose-hits-are-decided-name-by-name-reads-at-most-50000-matches)).

Acceptance criteria:

- `npm search acme --registry https://quader.example.com/api/npm/web/npm-all/` lists `@acme/ui`
  immediately after its publish; `npm search scope:acme` lists only `@acme` packages; a caller
  without `read` on `npm-local` gets no hit from it; the test upstream receives no search request; after a block of a remote package's
  `latest`, the search answers it with the version below, and the data port reads a local package's live versions with their own text
  (integration `npm`, `TestR_NPM_037_TheSearchFindsWhatTheRepositoryKeepsAndWhatTheCallerMayRead`, about 0.1 s each of its run, the
  corpus's documents and one publish).
- `e2e-npm12-00e3f8-plain` is found through `npm-all` by `npm12-00e3f8`, `00e3f8`, `00e3f`, `00e3` and `00e`, and `1e5x` finds
  `e2e-npm12-1e5xylo` and not `e2e-npm12-1e55-xylophone` (the same test's subtest, 0.35 s, three publishes of tarballs of bytes).
- Unit (`TestR_NPM_037_AVersionShownForAHiddenLatestIsFoundByItsOwnText`, microseconds): the shown version's own text decides the free
  words and `keywords:`.
- `links.npm` of a search on the endpoint `customers` names `http://quader.test/ui/projects/it/packages/npm/@acme/sdk`, and a browser
  that follows it gets the page (integration `npm`, the subtest `R-NPM-037 R-EP-005 …` of `TestR_NPM_048_DocumentsOnAnEndpointWithRules`,
  three requests); unit `TestR_NPM_037_TheAnswerIsWhatNpmAndPnpmRead`, and that a hit of a member of another project is linked in the
  addressed repository's there, `TestR_EP_018_ASearchLinksNoProjectOfAMemberOnAnEndpointWithRules`.

### R-NPM-038 · Security audit endpoints
Priority: **MVP** · Covers: PKG-NPM-049, PKG-NPM-059

Raised from P1 to MVP and built in M2 (Q-NPM-61). `POST -/npm/v1/security/advisories/bulk` (npm 7+
with a gzip body, pnpm 11 and later uncompressed, `yarn npm audit`); the body is an object of package
names, each with a list of versions:

- Mode `forward` (remote repositories, the default, Q-NPM-3): Quader decompresses the body
  (`npm.audit.maxBodySize` as sent, ten times that decompressed, at most 100,000 names and 500,000 versions in all, 413
  `npm_too_large` beyond; a content coding other than gzip is 415, a body that is no such object
  400, Q-NPM-64, [Q-NPM-139](#q-npm-139--what-npm-reads-of-a-foreign-document-is-counted); a replica answers at most four audits at a time, an audit that finds no slot within 2 s is 503 `server_busy`
  with `Retry-After`) and forwards to the provider (default: the remote's upstream URL), with the
  remote's upstream credentials and `npm.audit.timeout`, through the egress rules of R-REPO-038,
  **only the names that the forwarding remote already holds a stored upstream document for** (an
  `npm_remote_packages` row, R-NPM-024, also one whose package document the core marked gone, since
  withdrawn malware carries advisories; one query for the whole body). Of those it also withholds
  every name that exists in any npm local repository of the installation (a package row or a
  tombstone), is covered by a namespace claim of any scope of any npm local repository, matches a
  pin rule of the requesting virtual repository (R-REPO-023), or is refused by the include and
  exclude patterns of the forwarding remote or of the requesting virtual repository (R-REPO-005,
  Q-NPM-63), or that the caller may not read on the forwarding remote, decided through the repository the client
  addressed with the caller's grants, project role, token scope and endpoint (R-AUTHZ-016; counted as `not_proxied`, so
  the answer does not tell whether the remote fetched a name the caller's grants hide, Q-NPM-81). A name the remote has fetched is one the upstream has already seen from this
  installation, so forwarding discloses which public packages a project combines but no name the
  upstream did not already know; a name it never fetched (a git or file dependency, a package
  installed from elsewhere, an internal name nobody claimed) is withheld. A `providerURL` other than
  the upstream learns the same set of names.
- When names were withheld, the response carries `npm-notice: Quader audited <n> of <m>
  packages; <k> internal or not yet proxied names were not sent to the advisory provider`, and
  `quader_npm_audit_names_withheld_total{reason}` counts them by reason (`local`, `claimed`,
  `pinned`, `not_proxied`: each name once, by the first reason in this order, labelled with the
  forwarding remote, Q-NPM-63). Withheld names are absent from the answer, which clients read as "no
  advisories"; the notice is what tells the user the audit was partial, and only npm prints it on
  a successful answer ([H-302](../../security/data-and-secret-flow.md#h-302--pnpm-and-yarn-do-not-show-that-an-audit-was-partial)).
  When every name is withheld, Quader answers `{}` without contacting the provider.
- The provider's 200 body is returned unchanged, with its `Content-Type` and `Content-Encoding`,
  `Cache-Control: no-store` and at most 128 MiB (`MaxDocumentBytes`); pnpm accepts only an object
  keyed by package name whose advisories carry a numeric `id` and a string `vulnerable_versions`,
  which the public registry's answer satisfies. Provider failure (no answer within the deadline, a
  refused connection, any status other than 200): 502, with the code of the failure
  (`upstream_timeout`, `egress_denied`, `upstream_error`, `upstream_auth_failed`, …). An audit that finds no turn of the remote's pace
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-3270) was not sent: `503 upstream_paced` with `Retry-After`.
- The forward is one request through the forwarding remote's upstream client
  ([repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-033, R-REPO-038, R-REPO-039):
  its egress rules, trust store, redirect rules and credential policy, which sends the remote's
  sealed upstream credentials only to the upstream origin and to `extraHosts` entries with
  `sendCredentials`, so a `providerURL` on another host gets none. It reads no cache entry, takes no
  fetch slot and neither reads nor moves the circuit (Q-NPM-62). `providerURL` is an `https` URL
  without user info, query or fragment (the repository document is shown in clear to every holder of
  `repositories:read-config`, H-303): no credential ever travels in it.
- A virtual repository forwards through its first remote member in resolution order (priority
  members first, R-REPO-022) that is enabled and whose mode is `forward`, whoever asks (Q-NPM-62).
- A local repository has no upstream to forward to: its document takes neither the mode `forward` nor `providerURL` and
  `timeout`, which the schema names for remote and virtual repositories (`x-quader-classes`, `x-quader-enum-classes`,
  [architecture.md](../architecture.md) R-ARCH-008); a create or an update that sets one is refused with the field error
  `not_applicable`, and its settings form does not offer them ([api-and-ui.md](../api-and-ui.md) Q-UI-970).
- Mode `disabled`, every local repository, a virtual repository without a forwarding member, a
  remote that may not contact its upstream (offline, its own mode or `proxy.global_offline`,
  R-REPO-030, R-REPO-031), the cache view `<repoKey>~cache`, and an endpoint that does not fill caches
  or has exposure rules (R-NPM-048) answer **501** `npm_audit_unavailable` with "security audit is
  not available on repository <projectKey>/<repoKey>; it is disabled or no upstream provides advisories". Why 501
  and not 404: the repository and the endpoint exist, and "not found" sends users looking for a
  wrong registry URL; 501 is the HTTP status for a function the server does not support; npm never
  retries a `POST`; `npm install` logs the audit failure and completes; `npm audit` and `pnpm audit`
  print status and text.
- npm 6's `-/npm/v1/security/audits/quick` and `-/npm/v1/security/audits` answer 501
  `npm_audit_unavailable`: with the text above where no repository forwards, else with a text that
  names the bulk endpoint (npm 7 to 10 ask the quick endpoint after a failed bulk request and print
  its answer). pnpm 10 asks only these two endpoints, so `pnpm audit` of pnpm 10 is not served; it
  retries each 501 after 10 seconds and a minute and fails after about 140 seconds (measured,
  Q-NPM-65). Quader does not translate npm 6's audit protocol, and the audit scenario of pnpm 10's
  row of R-NPM-045 is not applicable (owner, Q-NPM-65).
- Permission: `read` on the repository and, for a virtual, on the forwarding member; a caller
  without `read` on the forwarding member gets the refusal of R-AUTHZ-016 and no provider is asked.
- The forward holds no PostgreSQL connection while it waits: its one query runs before the
  provider is called. Its deadline is `min(npm.audit.timeout, server.shutdown_timeout − 1 s)`,
  counted from the arrival of the request, and it is the only bound on the wait for the provider's answer: the remote's
  `readTimeoutMs`, which bounds the silence in a transfer, does not apply to the forward
  ([Q-NPM-77](#q-npm-77--the-wait-for-the-advisory-providers-answer-is-bounded-by-npmaudittimeout-alone)). npm never retries a `POST` (R-NPM-001), so a forward cut
  by its replica's shutdown would fail `npm audit`; with this deadline, a forward that is running
  when its replica starts to drain ends before the shutdown deadline
  ([architecture.md](../architecture.md) R-ARCH-024, R-NPM-046).
- **Mode `local`, from M4b** ([vulnerability-scanning.md](../vulnerability-scanning.md)
  R-VULN-017, Q-VULN-9, Q-ARCH-341). `npm.audit.mode` is the enum `local | forward | disabled`;
  `local` answers from Quader's data. `npm.audit` becomes a
  member of every class: `local` and `disabled` on every class, `forward` on remote and virtual
  repositories (a virtual repository in `forward` forwards through its first forwarding member, as
  above). With `npm.audit.mode: local` ("mode `local`" in the text of this page) Quader answers the bulk endpoint from its own advisory data on local,
  remote and virtual repositories and sends nothing out; a virtual repository answers itself and
  consults no member. Of a claimed name it names the versions copied from an upstream one by one, and a claimed name is counted as
  withheld when none of its requested versions is an upstream's copy
  ([Q-VULN-41130](../vulnerability-scanning.md#q-vuln-41130--an-audit-names-the-upstreams-copies-under-a-claimed-name)). The body bounds and the request handling above apply in every mode;
  `providerURL` and `timeout` apply to `forward` only. A document that sets no `mode` is `local` while the
  installation's `vulnerabilities.enabled` is `true` and its OSV source is not `off` (R-VULN-025);
  otherwise it is the default above: `forward` on remote and virtual repositories, `disabled` on
  local ones. The 501 cases above then hold for modes `forward` and `disabled`; in mode `local`
  only the cache view and an endpoint with exposure rules (R-NPM-048, Q-VULN-19) answer 501, a local
  repository and an offline remote answer, and while Quader's npm advisory data is not complete the
  answer is 503 `vulnerability_data_unavailable` (R-NPM-005). With the installation's
  `vulnerabilities.enabled: false`, `mode: local` answers like `disabled`. npm 6's endpoints keep
  their 501 in every mode, with the text that names the bulk endpoint where it is served.

Configuration (`npm` section of a remote repository, validated by
[settings.schema.json](../../../internal/formats/npm/settings.schema.json); from M4b of every class,
as the mode `local` bullet above says):

```yaml
npm:
  audit:
    mode: forward          # default on remote and virtual repositories while scanning is off; local | forward | disabled; local is the default while scanning is on (R-VULN-017, Q-ARCH-341)
    providerURL: null      # default: the remote's upstream URL; an https URL without user info, query or fragment
    timeout: 30s           # default; 1s to 300s
    maxBodySize: 1MiB      # default (Q-NPM-64); 1KiB to 10MiB, ten times that decompressed
```

Acceptance criteria:

- After `npm install` through `npm-all`, `npm audit` reports the advisories the public registry
  reports for the same lockfile; `pnpm audit` (pnpm 11 and later) and `yarn npm audit` likewise.
- The test provider's request log never contains `@acme/ui` or any other name present in
  `npm-local`, nor a name covered by a claim, nor a name `npm-remote` never fetched.
- A lockfile with one public package that `npm-remote` never fetched: `npm audit` prints the
  `npm-notice` naming 1 withheld name, and the provider does not see that name.
- `npm audit --registry …/web/npm-local/` fails with 501 and the error text; `npm install` against the
  same registry succeeds. (The M2 criterion; from M4b it holds with `npm-local` in mode
  `disabled`.)
- A small gzip body that inflates beyond the limit answers 413.
- A `providerURL` with user info is refused with 422 when the repository document is written.
- The test provider answers after 20 s. The `packages` pod (a `web` pod before phase 6a) that forwards an `npm audit` is deleted
  1 s after the request arrived; `npm audit` succeeds, and the kubelet events show no `SIGKILL`. `TestHASuite_AuditDrain`
  runs it ([Q-NPM-76](#q-npm-76--how-the-drain-criterion-of-the-audit-forward-is-run)).

From M4b, while scanning is on, the forwarding criteria above run with `npm-remote` and `npm-all`
set to `forward`; the criteria of mode `local` are those of
[vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017.

### R-NPM-039 · Build-tool integration surface
Priority: **P1** · Covers: PKG-NPM-055

Built on 2026-12-14: [npm_versions.go](../../../internal/api/v1/npm_versions.go) (the operation),
[lookup.go](../../../internal/formats/npm/lookup.go) (the members and the caller's read) and
[npm_lookup.sql](../../../internal/meta/postgres/queries/npm_lookup.sql) (the stored version); what it answers from is
[Q-NPM-104](#q-npm-104--the-build-tools-lookup-answers-from-what-the-repositories-store).

Quader ships no wrapper around npm, pnpm or Yarn. Build tooling uses the native clients plus one read-only lookup for per-dependency
checksums, a format operation of the management API (`getNpmVersion`):

| Method | Path | Response | Permission |
|---|---|---|---|
| GET | `/api/v1/projects/{projectKey}/repositories/{repoKey}/npm/packages/{packageName}/versions/{version}` | 200 `{"repository": "web/npm-local", "name": "@acme/ui", "version": "1.2.0", "integrity": "sha512-…", "shasum": "…", "sha256": "…", "size": 48213, "publishedAt": "…", "publishedBy": "alice"}` | `read` on the package |

- `packageName` is one path segment, percent-encoded (`@acme%2Fui`), as the other package operations take it.
- The digests and the size are the stored tarball's; `publishedBy` is the name the manifest's `_npmUser` carries, `null` for none
  and, for a version of a local repository, for a caller who is not internal ([Q-NPM-1830](#q-npm-1830--who-published-a-local-version-is-shown-only-to-people-of-the-company)).
- A virtual repository answers from the member it would serve the tarball from among those that store it, and `repository` names
  that member, which may be a repository of the project `upstream` (R-REPO-071); on an endpoint with exposure rules it is the
  addressed repository's name ([endpoints.md](../endpoints.md) R-EP-018).
- A repository the caller may not see answers 404 as an unknown one, a version it may not read as one that does not exist; a
  repository of another format answers 422 `not_applicable`.

The snippets of R-NPM-041 are available through the client setup API of
[api-and-ui.md](../api-and-ui.md). Recording build metadata itself belongs to the build-metadata
capability, which has no spec page yet.

Acceptance criteria:

- For every entry of a `package-lock.json` resolved through `npm-all`, the lookup returns a SHA-512
  equal to the lockfile's `integrity`.
- A version `npm-remote` has not cached answers 404 through `npm-all`, and the upstream is not asked.

## Clients

### R-NPM-040 · Client compatibility: pnpm and Yarn
Priority: **MVP** · Covers: PKG-NPM-051, PKG-NPM-052

pnpm needs, beyond the shared protocol: the abbreviated document labelled by `Content-Type`
(R-NPM-011); `time` in abbreviated documents (R-NPM-012); `_npmUser` and `dist.attestations`
passed through (R-NPM-027) and never mixed across members (R-NPM-030); legacy login with Basic
credentials beside the body (R-NPM-021); the uncompressed audit body and strict audit response of pnpm 11 and later
(R-NPM-038; pnpm 10 asks npm 6's audit endpoints, which answer 501, Q-NPM-65). Yarn 1 reads `.npmrc`, requests abbreviated documents and sends credentials only with
`always-auth=true` or for scoped packages (R-NPM-004); `yarn publish` sends npm's publish request.

Acceptance criteria:

- Every pnpm gate row of R-NPM-045: `pnpm install` of a workspace with 3 internal and 300 public
  packages through `npm-all` succeeds with an empty store and again with a warm store and
  `--frozen-lockfile`; `pnpm publish`, `pnpm dist-tag add`, `pnpm unpublish`, `pnpm whoami`,
  `pnpm search` and `pnpm audit` behave as specified. `pnpm search` sends npm's request (pnpm 10 hands the command to npm, pnpm 11 sends
  `text` and `size` and reads `objects[].package` as npm does), so R-NPM-037's one answer serves both.
- Yarn 1.22: `yarn install` with `always-auth=true` against a repository without anonymous read
  succeeds for scoped and unscoped packages; `yarn publish` publishes.

### R-NPM-041 · Client setup instructions
Priority: **MVP** · Covers: PKG-NPM-050, PKG-NPM-054, UI-024, FMT-006

The client setup dialog and its API belong to [api-and-ui.md](../api-and-ui.md); this requirement
fixes the npm content. Snippets use the selected repository's registry URL with a trailing slash,
the keyed credential form only, the public base URL, and a token newly created in the dialog or a
placeholder.

The templates of the setup API (R-API-030) are the configure and install snippets of every client and
one **publish** snippet per client, for a caller who holds `deploy` on the publish target: npm, pnpm
and Yarn 1 `<client> publish --registry <registry URL>`, Yarn 2 and later `npmPublishRegistry: "<registry
URL>"` in `.yarnrc.yml`. The registry URL is the one of the selected repository, also for a virtual
repository, which forwards the publish to its deployment target; the credential line of the configure
snippet is keyed to that URL, so no second credential is needed (Q-API-180). The GitLab CI snippets
below are not templates. While the installation has a signing identity, the tab `verify` holds `npm audit signatures` for the npm
client and, for every client, the check of a tarball's receipt attestation with cosign ([signatures.md](../signatures.md) R-SIG-055).

<details>
<summary>Snippets per client</summary>

npm (`.npmrc` in the project, `~/.npmrc`, or `%USERPROFILE%\.npmrc` on Windows):

```ini
registry=https://quader.example.com/api/npm/web/npm-all/
//quader.example.com/api/npm/web/npm-all/:_authToken=${QUADER_TOKEN}
; only when pin rules or manual namespace claims apply (R-NPM-012):
min-release-age-exclude[]=@acme/*
```

npm interactive and scoped variant:

```shell
npm login --registry=https://quader.example.com/api/npm/web/npm-all/ --auth-type=web
npm login --registry=https://quader.example.com/api/npm/web/npm-acme/ --auth-type=web --scope=@acme
npm install lodash
npm publish
```

pnpm: the same lines in the user-level `~/.npmrc`, because pnpm 11 and 12 ignore a credential with an
environment variable in a project `.npmrc` (Q-NPM-47); in `pnpm-workspace.yaml`, for pnpm versions that know the settings:

```yaml
registrySupportsTimeField: true
minimumReleaseAgeExclude:
  - "@acme/*"
```

Yarn 2 and later (`.yarnrc.yml`):

```yaml
npmRegistryServer: "https://quader.example.com/api/npm/web/npm-all/"
npmAlwaysAuth: true          # only when the repository is not anonymously readable
npmAuthToken: "${QUADER_TOKEN}"
```

Yarn 2 and later, a scope bound to another repository:

```yaml
npmScopes:
  acme:
    npmRegistryServer: "https://quader.example.com/api/npm/web/npm-acme/"
    npmAuthToken: "${QUADER_TOKEN}"
```

Yarn 1: the npm `.npmrc` lines plus `always-auth=true` when the repository is not anonymously
readable.

Publishing target in `package.json`:

```json
{ "publishConfig": { "registry": "https://quader.example.com/api/npm/web/npm-all/" } }
```

GitLab CI with trusted publishing (R-NPM-022), for npm 11.5.1 and later (the `node:lts` image
bundles npm 11), pnpm 11 and 12, and Yarn 4. The audience `npm:<host>` is the one pnpm requires;
npm and Yarn accept any:

```yaml
publish:
  image: node:lts
  id_tokens:
    NPM_ID_TOKEN:
      aud: "npm:quader.example.com"
  script:
    - npm config set registry https://quader.example.com/api/npm/web/npm-all/
    - npm publish            # or: pnpm publish; Yarn 4: yarn npm publish with npmRegistryServer set
```

GitLab CI for clients without a native exchange (npm 10, pnpm 10 on top of npm 10, Yarn 1): the
generic exchange of [ci-federation.md](../ci-federation.md) R-CI-007 as a pipeline step, with the
ID token in `QUADER_ID_TOKEN`, so a newer npm in the same job does not also exchange it:

```yaml
publish:
  image: node:22
  id_tokens:
    QUADER_ID_TOKEN:
      aud: "https://quader.example.com"
  script:
    - |
      export QUADER_TOKEN="$(printf '%s' "$QUADER_ID_TOKEN" | curl -sSf \
        --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \
        --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \
        --data-urlencode 'subject_token@-' \
        https://quader.example.com/api/v1/auth/oidc/token \
        | node -e 'process.stdout.write(JSON.parse(require("fs").readFileSync(0, "utf8")).access_token)')"
      unset QUADER_ID_TOKEN
    - npm config set registry https://quader.example.com/api/npm/web/npm-all/
    # npm expands ${QUADER_TOKEN} at run time; the token itself is never written to disk.
    - npm config set //quader.example.com/api/npm/web/npm-all/:_authToken '${QUADER_TOKEN}'
    - npm publish
    - |
      printf 'Authorization: Bearer %s\n' "$QUADER_TOKEN" | curl -sS -X DELETE -H @- https://quader.example.com/api/v1/tokens/current
```

</details>

- Snippets MUST NOT append a token to the `registry=` value and MUST NOT emit an unkeyed `_auth`
  or `_authToken`.
- The package details screen shows `npm install <name>@<version>`, `pnpm add <name>@<version>` and
  `yarn add <name>@<version>`.

Acceptance criteria:

- Each snippet, with the placeholder replaced by a valid token, makes its client (matrix of
  R-NPM-045) install `lodash` and `@acme/ui` and publish a test package through `npm-all`.
- A lint test over the generated snippets fails if any contains `registry=…:_authToken` or an
  unkeyed credential line.

**The package view of npm** (a part of R-NPM-041: the same screens show the snippets and the packages). The package screens
(api-and-ui.md R-API-029) read npm through the format's view adapter (Q-API-166). Versions
order by SemVer precedence, build metadata included as the last resort so that no two strings compare equal; a
pre-release is a version with a pre-release tag. The `metadata` of a version holds, from its stored manifest and
only where the member is of the documented type: `distTags` (the package's tags, limited to versions the caller
may read), `dependencies`, `devDependencies`, `peerDependencies`, `optionalDependencies` and `engines` (name to
string), `authors` (the `author` and the `contributors` as `Name <email> (url)`), `homepage`, `repositoryUrl` (the
`repository` string or its `url`) and `bugsUrl` (the `bugs` string or its `url`); the stored deprecation message is the
version's `deprecation` with the summary, not a member of the metadata (api-and-ui.md R-API-085). `licenses` is the `license` member (an SPDX expression, or the `type` of a legacy object) and
the `type`s of the legacy `licenses` list; `description` and `keywords` are the manifest's, the keywords
without blanks and non-string entries. `q` matches a description case-insensitively as a substring and `keyword` a
keyword exactly. A version stored below a tombstone (a restore's replay of an unpublish without its files, R-NPM-047) is withheld and appears
nowhere. The README is the stored README text of the version; the setup snippets of this page are rendered by the
API with the client ids `npm`, `pnpm`, `yarn` and `yarn-classic` (Q-UI-77).

**The guide of npm** (a part of R-NPM-041: the guide of [api-and-ui.md](../api-and-ui.md) R-UI-049, owner 2026-10-31,
Q-NPM-66). npm's `Guide()` ([guide.go](../../../internal/formats/npm/guide.go), the texts in
[guide/](../../../internal/formats/npm/guide/)) covers local, remote and virtual repositories for npm, pnpm, Yarn Berry
and Yarn Classic. Every statement describes the behaviour this page specifies and the code builds; what is not built is
named as not available where a user would try it, never described; trusted publishing is in the section on CI of
`authenticate.md` for npm, pnpm and Yarn 4.

<details>
<summary>Sections per class and client</summary>

| Section | Classes | What it says |
|---|---|---|
| `npm.local.what` | local | Immutability (`npm_version_exists`, the acknowledged retry), tombstones (`npm_version_unpublished`, no time window), the latest guard and its notice, package ownership, the rules for new names and look-alikes, the manifest and integrity checks of a publish |
| `npm.remote.what` | remote | Pull-through of the upstream, rewritten tarball addresses, read-only (`npm_class_not_writable`), the metadata and negative periods (defaults 2 h and 30 min), tarballs cached for good and checked against the upstream's integrity, invalid upstream documents, stale serving while the upstream is down and the `502`/`503`/`504` of what was never cached, an offline repository, versions and packages removed upstream that stay served from the cache, `serveRemovedVersions` and what turning it off refuses, cache invalidation by a holder of `manage`, global claims and remote refusal |
| `npm.virtual.what` | virtual | Members in order; the per-version source rule of R-NPM-030; the dist-tag merge (`latestStrategy`, `distTagStrategy`); read on the members; freshness through the virtual repository; writes through the deployment target (named when the reader may deploy there) and the refusal without one; namespace claims, pin rules and the shadowing check (`shadows_remote_package`, `shadow_check_unavailable`) |
| `npm.configure` (configure snippets) | all | Per client: where the snippet goes (`.npmrc`, `~/.npmrc` for pnpm 11 and 12, `.yarnrc.yml`), the keyed credential line, `${QUADER_TOKEN}` expanded by the client, `npmAlwaysAuth` and `always-auth` and why, how to print the address in use, Yarn's `npmMinimalAgeGate`; the scoped registry (`@your-scope:registry=`, `npmScopes`), and for a local repository the project's virtual repository as the one address for everything else ([Q-UI-2194](../api-and-ui.md#q-ui-2194--a-local-guide-names-the-projects-virtual-repository-for-everything-else)) |
| `npm.authenticate` | all | Personal and service-account tokens and their scope; Bearer or Basic with any user name; `QUADER_TOKEN` and never committing a token; CI with a masked variable, the GitLab CI exchange as coming; `whoami` and `ping`; no one-time password; the client's login command not supported yet. For an anonymous reader only that no credential is needed and that writes need one |
| `npm.install` (install snippets) | all | The install and lockfile commands per client, what the class serves (a local repository's names the project's virtual repository), `EINTEGRITY` |
| `npm.publish` | local, virtual | Per client: the publish command (`--no-git-checks`, pnpm 10 handing the upload to npm, `yarn install` first, `--new-version`), `publishConfig`, scoped packages, the deployment target, the limits (defaults 256 MiB, 2 GiB, 100,000 files, 1 MiB) and `npm_too_large`, the acknowledged retry and its notice, `--provenance` (`--access public`, what Quader keeps and serves of it, R-SIG-028) and `--stage`; or why the reader cannot publish. Left out for an anonymous reader |
| `npm.maintain` | local, virtual | Dist-tag commands per client, the permissions, `latest` (movable, not removable, moved on unpublish), tag names that are ranges; unpublish per client (none in Yarn), `delete` and ownership, no time window; pnpm 11 and 12 through a virtual repository (Q-NPM-49, Q-NPM-68); deprecate per client (none in Yarn), deploy and ownership, the 1,024-character bound. Left out for an anonymous reader |
| `npm.audit` | all | A local repository's `501`; the forward of a remote or the first forwarding member of a virtual repository; the forwarded and the withheld names and npm's notice, which pnpm and Yarn Berry do not show; `501` and `502`; pnpm 10 not served; `yarn audit` never reaches Quader |
| `npm.lockfiles` | all | What each client's lockfile records; moving a `package-lock.json` by replacing the address; Yarn Berry's address-free lockfile (R-NPM-042); valid integrity values; withdrawn versions fail lockfile installs |
| `npm.endpoint` | all | Only on an endpoint with exposure rules: hidden versions are `E404`, `latest` moves, hidden tags are dropped, writes are `403 endpoint_read_only`, the audit is `501`, no fill on an endpoint without fills, the endpoint's own addresses |
| `npm.troubleshooting` | all | A table of status, code, meaning and remedy for `400`, `401`, `403`, `404` (a version hidden by an exposure rule included), `405`, `409`, `413`, `422` (the management API's), `429`, `501`, `502`, `503`, `504` |

</details>

The tests pin the facts the guide names ([guide_test.go](../../../internal/formats/npm/guide_test.go)): every code of
the troubleshooting table exists in `internal/errs` and is listed under the status Quader answers it with; every
snake_case code the guide names exists; the notices and the refusal text it quotes are the format strings the handlers
send; the periods, limits and settings it names are the defaults of the descriptor, the configuration and the settings
schema; an anonymous reader gets no credential steps; the endpoint section appears only with exposure rules. The
snippets of the configure and install sections are the setup templates' (R-API-053).

Acceptance criteria (the guide):

- npm passes kit check 8 with its guide: every class and client has the required topics, the configure and install
  topics attach the setup snippets, and no code block of the guide spells a credential.
- `TestR_UI_049_TheTroubleshootingCodesAreQuaders` and `TestR_NPM_041_TheGuideQuotesWhatQuaderSends` pass.

### R-NPM-042 · Yarn Berry tarball URLs and lockfiles
Priority: **MVP** · Covers: PKG-NPM-053

- Yarn 2+ reads `.yarnrc.yml`, requests **full** documents and revalidates them with
  `If-None-Match` and `If-Modified-Since`, so full-document rendering and 304 handling are on its
  hot path; Quader answers the `If-None-Match` and ignores the date (R-NPM-013).
- Yarn 2+ treats `dist.tarball` as conventional only if it equals
  `<registry>/<name>/-/<basename>-<version>.tgz` (scope separator encoded or not), and then writes
  a registry-agnostic lockfile; any other URL is pinned verbatim. Quader's tarball URLs are
  conventional whenever `npmRegistryServer` uses the public base URL, which the setup instructions
  guarantee.
- Yarn 2+ requests scoped tarballs with `%2f` and retries with `/`; both work (R-NPM-002).
- `yarn npm login` uses the legacy flow unless `--web-login` is given (R-NPM-021, R-NPM-020);
  `yarn npm tag add|remove|list` uses the dist-tag endpoints; `yarn npm audit` the bulk audit
  endpoint.

Acceptance criteria (Yarn 4):

- `yarn install` through `npm-all` produces a `yarn.lock` that contains no Quader URL; switching
  `npmRegistryServer` to `npm-remote` and running `yarn install --immutable` succeeds.
- `yarn npm publish`, `yarn npm tag add`, `yarn npm login`, `yarn npm whoami` and `yarn npm audit`
  behave as specified.

## Operations and verification

### R-NPM-043 · Unimplemented npm endpoints answer predictably
Priority: **MVP** · Covers: PKG-NPM-058, PKG-NPM-060

Every npm endpoint listed as deferred or out of scope (see "Deferred") MUST answer as R-NPM-001
prescribes (404 for `GET`/`PUT`/`DELETE`, 501 for `POST`) with the npm error body, so clients fail
fast with a clear message: `npm token list` and `npm profile get` report the operation as not
supported, `npm owner add` fails on the partial `PUT` (R-NPM-017), `npm publish --stage` fails
with 501, and `npm publish --provenance` needs `--access public` because the visibility lookup
answers 404.

Acceptance criteria:

- `npm token list`, `npm profile get`, `npm owner add someone @acme/ui`, `npm org ls acme`, `npm access get
  status @acme/ui` against `npm-all` fail within one second each, without retries in npm's
  verbose log. (`npm owner ls` is not on the list: it reads the maintainers of the package document
  and succeeds, Q-NPM-49.)

### R-NPM-044 · npm audit events and metrics
Priority: **MVP** · Covers: quader-only

Audit events ([operations-and-observability.md](../operations-and-observability.md), INV-16), with
actor, project, repository (the qualified name `<projectKey>/<repoKey>`), package, version or tag, outcome and
source address:

| Event | When |
|---|---|
| `npm.publish` | R-NPM-007, R-NPM-036; with integrity, the dist-tag and whether the latest guard applied; outcome `success` with the reason `retry_acknowledged` for an acknowledged retry (R-NPM-007 step 4, Q-NPM-25) |
| `npm.unpublish` | R-NPM-017, per version, with its integrity. The registry entry declares `journal: revocation` (R-OPS-014), so a restore re-applies it (R-NPM-047) |
| `npm.version.restored` | R-NPM-047: a version came back from the trash can, with its integrity; journaled, and its replay removes the tombstone of that integrity |
| `npm.dist_tag.set`, `npm.dist_tag.delete` | R-NPM-016; journaled, so a restore repeats them (R-NPM-047). The `latest` a restore from the trash can gives a package is recorded without an entry |
| `npm.deprecate` | R-NPM-018, per version and message change; journaled as well |
| `npm.publish.manifest_mismatch` | R-NPM-007, in both modes |
| `npm.trusted_publishing.exchange` | R-NPM-022, with the matched identity mapping |
| `npm.remote.version_removed` | R-NPM-026, in one of two shapes, told apart by `version` and `count` ([Q-NPM-138](#q-npm-138--more-than-100-versions-gone-at-once-are-one-audit-event)): `package`, `version` and, where the upstream announced one, `integrity`, one event per version, for up to 100 versions one refresh finds gone; `package`, `count` and `versions` (the first 100 in version order), one event, for more |

Login, logout and token events are R-AUTH-041's; integrity and egress events of remote fetches, and
the egress and TLS events of an audit forward (R-NPM-038), are repositories-and-proxy.md's. An audit
forward writes no audit event of its own.

Metrics (prefix `quader_`, INV-16; the label written `repository` below is `repo` in the label list of R-OPS-007, Q-NPM-25,
and its value is the qualified name `<projectKey>/<repoKey>`): `quader_npm_requests_total{class,operation,status}`,
`quader_npm_request_duration_seconds{class,operation}`,
`quader_npm_document_render_seconds{class,variant}`,
`quader_npm_virtual_version_conflicts_total{repository}`,
`quader_npm_removed_upstream_versions_total{repository}`,
`quader_npm_stale_upstream_documents_total{repository}`,
`quader_npm_audit_names_withheld_total{repository,reason}` (R-NPM-038; the repository is the forwarding remote, Q-NPM-63),
`quader_npm_publish_retries_acknowledged_total{repository}` (R-NPM-007),
`quader_npm_tarball_document_revalidations_total{repository,outcome}` (R-NPM-025). Each replica exports its
own counts; dashboards sum them over the replicas of a role. Access logs record `npm-command` and
`npm-session`.

Acceptance criteria:

- Each acceptance test that performs one of the operations above finds exactly one matching audit
  event, whichever replica served it.

### R-NPM-045 · Client acceptance matrix
Priority: **MVP** · Covers: FMT-002, FMT-003

The npm format is accepted when the acceptance criteria of this page pass end to end with real
clients against the Helm chart with its role split (three `web` and two `worker` replicas,
[ha-and-helm.md](../ha-and-helm.md) R-HA-002, Q-HA-16), PostgreSQL, Valkey with Sentinel in the
reference topology of R-HA-056, an S3-compatible store and a deterministic test upstream registry.
The edge runs in the `scatter` profile of [architecture.md](../architecture.md) R-ARCH-032, so
consecutive requests of one client reach different `web` replicas (INV-18). A green full run of
Test and Release on the commit that closes the phase repeats the scenario list with Valkey stopped (R-NPM-046); that run is the
workflow dispatched with `closing=true` on that commit (Q-NPM-46). The node-drain run of R-HA-059 carries npm load
of its own.

The gate rows follow a rule, so the gate tracks what users run (Q-NPM-4):

- **npm**: every major that is bundled with a Node.js release line in active or maintenance LTS,
  plus the major npm's `latest` dist-tag points to.
- **pnpm**: every major whose newest release is at most 6 months old.
- **Yarn Berry**: the major `@yarnpkg/cli-dist`'s `latest` points to, plus the previous major
  while its newest release is at most 6 months old.
- **Yarn Classic**: 1.22.x, always (INV-14).

Rows on 2026-10-28, verified against the public registry's dist-tags and publish times, the
Node.js release index (`https://nodejs.org/dist/index.json`, bundled npm per release) and the
[Node.js release schedule](https://github.com/nodejs/Release/blob/main/schedule.json) (22 in
maintenance until 2027-04-30, 24 in maintenance, 26 active LTS from 2026-10-28):

| Client | Version under test | Why it is a row | Role |
|---|---|---|---|
| npm | 10.x (`10.9.9`) | Bundled with Node.js 22 (maintenance LTS) | gate |
| npm | 11.x (`11.21.1`) | Bundled with Node.js 24 (`11.19.1`) and 26 (`11.20.0`) | gate |
| npm | 12.x (`12.2.1`) | `latest` | gate |
| pnpm | 10.x (`10.34.9`, released 2026-10-25) | Maintained | gate |
| pnpm | 11.x (`11.29.1`, released 2026-12-10) | Maintained | gate |
| pnpm | 12.x (`12.29.0`, `latest`) | Maintained | gate |
| Yarn Berry | 4.x (`4.18.1`, `latest`) | `latest`; Yarn 3's newest release (`3.8.7`, 2024-12-04) is older than 6 months | gate |
| Yarn Classic | 1.22.x (`1.22.22`) | INV-14 | gate |

- Each row pins one exact version once in the test harness; local runs and CI read the same pin.
  A scheduled job raises the pins within each major and re-evaluates the rule at every release;
  a major that leaves the rule stays as a non-blocking row for one more release, then is removed.
  The pin is the npm alias of the row in `test/e2e/clients/package.json` with its
  `package-lock.json` (Q-NPM-44); all eight clients run on the one Node.js of `web/.nvmrc`, which
  every row's `engines` accepts (Q-NPM-45). Renovate raises the aliases within their major and never
  opens a major; changing the rows is a deliberate edit of the table above and of that file.
- The test upstream is a stub registry with recorded documents and tarballs and switches for the
  failure cases of R-NPM-024 to R-NPM-026 and R-NPM-033; the full run of Test and Release on the commit that closes the phase runs the read-only subset
  against `https://registry.npmjs.org`.
- The stub (`test/npmstub`) serves over TLS only, counts every request per path (conditional and
  unconditional apart) and exposes the counters and the switches on a token-protected control API.
  Its data is a synthetic corpus of at least 600 packages, generated by code and byte-for-byte
  reproducible, plus a small set recorded from the public registry for the shapes the corpus cannot
  fake; neither contacts a network during a test run (Q-NPM-41, Q-NPM-42). The reference project
  of exit criterion E2.2 is `perf/npm/reference`: a `package.json` chosen from the corpus and a
  `package-lock.json` of at least 500 packages, resolved by the npm of the pinned Node image against
  the stub and committed; a check regenerates it and fails on any difference (Q-NPM-43).
- Scenario list per client: configure from the R-NPM-041 snippets; install scoped and unscoped,
  local and remote packages through `npm-all`; publish; dist-tag add, list, remove; deprecate and
  unpublish (npm, pnpm); whoami; login (web where supported, legacy otherwise); audit; search
  (npm, pnpm); lockfile reinstall with an empty client cache.
- pnpm 10 and Yarn 1 stay gate rows, and their audit scenario is not applicable, with its reason
  (owner, Q-NPM-65): pnpm 10 speaks only npm 6's audit endpoints, which answer 501 (R-NPM-038), and
  Quader does not translate npm 6's audit protocol; Yarn 1's `yarn audit` always asks
  registry.yarnpkg.com, whatever `.npmrc` says, so it never reaches Quader.
- From M4b the audit scenario runs in mode `local` through `npm-local`, `npm-remote` and `npm-all`
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017, R-VULN-029), and the
  forwarding scenario of M2 keeps running with `npm-remote` and `npm-all` set to `forward`.
- A scenario that depends on a client feature a row's version lacks (for example npm's
  `min-release-age`, or the native trusted-publishing exchange, which npm 10 and Yarn 1 lack and
  which the npm 10, pnpm 10 and Yarn 1 rows therefore test through the generic-exchange snippet of
  R-NPM-041) is marked not applicable for that row in the harness, with the reason; it is never
  silently skipped.

Acceptance criteria:

- The CI job `e2e-npm` runs the scenario list for every row in the `scatter` profile and fails the
  build on any failure. Its run with Valkey stopped, in the full run of Test and Release on the commit that closes the phase, does the same.
- Two generations of the corpus give identical bytes and match a committed digest; the committed
  reference lockfile has at least 500 packages, each present in the corpus with the corpus's
  integrity and the dev profile's `npm-all` address (`TestReferenceLockfileMatchesTheCorpus`).

## Replicas, Valkey and backups

### R-NPM-046 · npm across replicas: no state between requests, Valkey degradation, drain
Priority: **MVP** · Covers: quader-only

The Kubernetes Service sends each request to any `web` replica, without session affinity
(INV-12, INV-18, [architecture.md](../architecture.md) R-ARCH-032). Every npm flow that spans
requests keeps its state in PostgreSQL or in the request itself:

| Flow | Requests | State between the requests | Where it lives |
|---|---|---|---|
| Publish, then install in the next CI step | `PUT {name}`, then document and tarball `GET`s | The new version | The commit; every document request reads `packages.rev_seq` (R-NPM-010, R-NPM-030) |
| Read-modify-write: unpublish, deprecate, `-rev` writes | `GET {name}?write=true`, then `PUT` or `DELETE …/-rev/{rev}`; an unpublish also reads again and deletes the tarball | `_rev` | `packages.rev_seq`, read inside each request (R-NPM-009) |
| A publish retried after a lost answer | The same `PUT` twice | Whether the first attempt committed | The version's publisher, publish time, integrity, provenance digest and `publish_tag` (R-NPM-007 step 4) |
| A revisioned write retried after a lost answer | The same `PUT` or `DELETE …/-rev/{rev}` twice | Whether its effect is in force | The package rows, compared inside the retry (R-NPM-009) |
| Conditional revalidation | `GET` with `If-None-Match` | The validator | Computed from PostgreSQL and configuration, the same on every replica; dates are not used (R-NPM-013) |
| Lockfile install (`npm ci`) | Parallel tarball `GET`s without documents | Expected digests, upstream URLs; with `serveRemovedVersions` false removal marks and document freshness | `npm_remote_versions` and the cache entries (R-NPM-024 to R-NPM-026) |
| Remote miss from many clients | Concurrent `GET`s on several replicas | The running upstream fetch | The flight lock in Valkey; the entry in PostgreSQL (R-NPM-024) |
| Trusted publishing (P1) | Exchange `POST`, then the publish `PUT` | The issued token | Token row (INV-8, R-NPM-022) |
| Web login (P1) | Start `POST`, approval page requests, polls `GET /auth/cli/…` | The login | `cli_login` row (R-NPM-020, R-AUTH-034) |
| Search pages (P1) | `GET -/v1/search?from=…` | The offset | The request (`from`) |
| Legacy login, logout, whoami, ping, audit | One request each | — | — |

Rules:

- The npm plug-in keeps no per-replica state of its own. Its documents are cached only in the
  core's in-process caches (the rendition cache and the merged-metadata cache, R-ARCH-018), under
  keys every replica reads from PostgreSQL (Q-NPM-10). Its only local files are the spool of the
  request or job that is running, on the pod's `emptyDir` or generic ephemeral volume (INV-13); no
  npm state needs a persistent or shared volume. A new kind of per-replica state needs a row in
  R-ARCH-032's table first.
- No npm request holds a PostgreSQL connection or transaction while it receives or sends a body,
  or waits for an upstream, an advisory provider or Valkey. The publish body is spooled and checked
  before step 5 of R-NPM-007 opens its transaction; shadowing probes run outside it
  ([architecture.md](../architecture.md) R-ARCH-014); remote fetches follow R-ARCH-013; audit
  forwarding runs its one query first (R-NPM-038). npm code uses no PostgreSQL session state
  (format packages do not import the driver, R-ARCH-002), so npm runs unchanged behind the
  transaction-mode pooler of [ha-and-helm.md](../ha-and-helm.md) R-HA-058.
- npm uses Valkey only through the core: the flight lock for remote documents and tarballs, the
  negative cache for upstream 404s, the `metadata_changed` signal that evicts merged entries
  early, and the cluster-scoped limiters of the web-login start (R-AUTH-038) and the token
  exchanges (R-CI-021). No document, tarball URL, integrity value or authorization result that npm
  serves is read from Valkey (Q-ARCH-16). While Valkey is unavailable, every npm operation works;
  what changes is:

  | Mechanism | With Valkey | Without Valkey (degraded, R-ARCH-030) |
  |---|---|---|
  | Remote document or tarball miss | One upstream fetch per cluster and flight | At most one per replica and flight |
  | Upstream 404 of a document | Remembered cluster-wide for `notFoundTtlSeconds` | Remembered per replica (L1) |
  | Merged document after a remote refresh | Evicted on every replica within milliseconds | Rebuilt when the merged entry expires, no later than the remote entry it was built from (R-REPO-020) |
  | Rendered or merged document after a local write | Exact on every replica through `rev_seq` | The same |
  | Versions removed upstream: the held versions of a document, and with `serveRemovedVersions` false the removal marks (R-NPM-026) | Read from PostgreSQL by every request | The same |
  | Web-login start and exchange limits | Cluster-wide | A per-replica share of the limit (R-ARCH-034) |

- **Valkey loses its data** (a Sentinel failover that drops acknowledged writes, a flush, a
  restart; R-ARCH-030). npm sees what a short outage shows: a flight lock that vanished lets a
  second replica fetch the same document or tarball, which R-NPM-024's duplicate-fill rule and
  content addressing make harmless; negative entries are gone, so the upstream is asked again;
  limiter windows restart, which allows at most one extra window of web-login starts and
  exchanges. No npm row, mark or document is lost. npm holds no Valkey connection of its own; the
  core finds the new primary through Sentinel and follows the failover (R-ARCH-031).
- **Node drain** ([ha-and-helm.md](../ha-and-helm.md) R-HA-059). Each npm request either ends
  within the shutdown timeout or is safe to repeat on another replica:
  - document and tarball `GET`s are repeated by the clients' own retries (npm and pnpm
    `fetch-retries`; Yarn 2+ `httpRetry`, default 3, [Yarn settings](https://yarnpkg.com/configuration/yarnrc));
    npm repeats the whole request rather than resuming with `Range` (R-ARCH-024), which any
    replica serves. A remote fetch that the draining replica leads keeps running and commits, or
    is released with `failed` 5 s before the deadline so a waiter on another replica takes over
    (R-REPO-026). Yarn 1's retry behavior was not verified; the drain test of R-HA-059 runs npm;
  - a publish whose body has arrived is not cut between its commit and its status line
    (R-ARCH-024), and a retry of a publish whose answer was lost elsewhere is acknowledged
    (R-NPM-007 step 4, Q-NPM-11). A revisioned unpublish or deprecation whose answer was lost
    succeeds on its retry when its effect is in force (R-NPM-009). Dist-tag writes, legacy login
    and logout are idempotent. Two cases remain in which an answer lost outside Quader makes the
    client report a failure, and running the command again succeeds: a dist-tag removal, whose
    retry answers 404 because the tag is gone (`npm dist-tag ls` shows the result), and a `POST`
    that npm never retries (the web-login start and the trusted-publishing exchange, both P1);
  - the audit forward ends before the shutdown deadline (R-NPM-038), because npm never retries a
    `POST`;
  - a web-login poll (P1) is a short read of `cli_login` and a `GET`, which npm's fetch layer
    retries after a connection error. A poll that minted the token cannot be answered again,
    because the secret is never stored (R-AUTH-034): when its answer is lost outside Quader, the
    retry gets 404, npm falls back to the legacy prompt, where a PAT can be entered (R-NPM-021),
    and the minted token stays unused until it expires or is revoked;
  - the reindex job (P1) is released with its checkpoint and continues on another `worker`
    replica (R-NPM-035).
- **Web pools** ([ha-and-helm.md](../ha-and-helm.md) R-HA-062, P1). A pool for `/api/npm/` serves
  every registry URL. The host-root exchange prefix `/-/npm/v1/oidc/token/exchange/package/`
  (R-NPM-022) and the web-login poll under `/auth/cli/` (R-NPM-020) stay on the main `web`
  Deployment unless the pool lists them. Every `web` replica serves every route (INV-2), so both
  placements work.

Acceptance criteria:

- In the `scatter` profile (three `web` replicas, round robin per request, upstream keep-alive
  off), the scenario list of R-NPM-045 passes for every gate row.
- The same run with Valkey stopped passes, every replica's `/readyz` answers `200` with
  `"degraded":["valkey"]`, and the test upstream records at most one request per replica for each
  document or tarball the run fetches.
- In the `scatter` profile, `npm unpublish @acme/ui@1.0.0` succeeds, and the access logs show its
  requests on three different replicas.
- `curl -sI …/npm-all/@acme%2fui` through replica A returns ETag `E`; the request with
  `If-None-Match: E` through B and through C answers `304`. After a publish of `@acme/ui` through
  C, the same conditional request through A answers `200` with a new ETag. The same holds for
  `…/npm-local/@acme%2fui` and for `…/npm-remote/lodash` after an upstream change.
- A test build of the plug-in with `npmRenderVersion` incremented serves next to the current
  build: a conditional request with an ETag from one build, answered by the other, answers `200`.
- With the pooler profile of R-HA-058, the scenario list of R-NPM-045 passes for the npm 11 gate
  row.
- While an `npm publish` of tens of MiB arrives over several seconds, `pg_stat_activity` shows no
  transaction older than a second.
- `valkey-cli FLUSHALL` during the scenario list, and a Sentinel failover forced with
  `SENTINEL FAILOVER` during another run, fail no client operation.
- A fault-injecting edge drops the answer of a committed `npm unpublish` `PUT`; npm's retry reaches
  another replica and `npm unpublish` exits 0.

### R-NPM-047 · npm data in backups and restores
Priority: **MVP** · Covers: quader-only

A backup holds a transactionally consistent snapshot of PostgreSQL and every blob it references
(INV-19, [backup-and-restore.md](../backup-and-restore.md)). For npm this means:

- **Export classes** (R-BAK-004). `npm_packages`, `npm_versions`, `npm_tombstones`,
  `npm_remote_packages` and `npm_remote_versions` are all `data`. None holds transient state.
  `npm_tombstones` in particular must come back with every restore, because it is what refuses a
  reused version number (R-NPM-008).
- **Revision columns** (R-BAK-022). npm keeps no counter of its own. `_rev`, document ETags and the
  merge fingerprint derive from `packages.rev_seq` and `repositories.serving_version`, both
  registered revision columns, so no `_rev` or ETag of the old installation matches a restored
  document (R-NPM-013). npm adds no entry to the registry.
- **Valkey.** Nothing npm needs after a restore is in Valkey; the restored installation starts
  with an empty keyspace (R-ARCH-030).
- **A restore returns npm local repositories to the backup's `snapshotAt`:**
  - versions published after it are gone, and their numbers can be published again. A client
    whose lockfile pinned such a version fails with `EINTEGRITY` if other bytes are published
    under that number; it never installs them silently;
  - unpublishes and trash-can restores made after it are repeated by the journal replay
    ([ha-and-helm.md](../ha-and-helm.md) R-HA-054), which every restore runs
    ([backup-and-restore.md](../backup-and-restore.md) R-BAK-024). Two journals share the work, in the transaction of each
    change ([Q-NPM-134](#q-npm-134--npms-files-follow-the-platforms-journal-and-its-own-events-mirror-the-numbers-and-the-tags)); npm's entry comes first:

    | At the source | npm's entry: the number and the tags | The platform's entry: the files |
    |---|---|---|
    | an unpublish, a deletion of the tarball, a move out | `npm.unpublish`: the tombstone again, the dist-tag rule of R-NPM-016 | `artifact.deleted`, `artifact.moved`: into the trash can again, with the version row |
    | a restore from the trash can | `npm.version.restored`: the tombstone goes | `artifact.restored`: back from the trash can, with the version row and `latest` where the package has none |
    | a deletion or a restore of a provenance bundle alone | — | `artifact.deleted`, `artifact.restored` |

    Both of these entries of npm's are `{repositoryId, package, version, integrity, actorId}`, the first with the tombstone's `source`,
    and carry no secret. An entry whose act the backup holds is `already in effect` and not repeated
    ([Q-ARCH-1524](../architecture.md#q-arch-1524--a-replay-leaves-an-act-the-restored-database-holds)). Otherwise:

    | The restored database holds | `npm.unpublish` | `npm.version.restored` |
    |---|---|---|
    | no tombstone, and no version or one with the entry's integrity | tombstone, tags (`applied`) | `already in effect` |
    | no tombstone, and the version with other bytes | nothing (`subject unknown`) | `already in effect` |
    | a tombstone of the entry's integrity | `already in effect` | the tombstone goes (`applied`) |
    | a tombstone of other bytes | `already in effect` | nothing (`subject unknown`) |

    An entry about anything but a local npm repository is `subject unknown`, an incomplete one `skipped`;
  - an unpublish whose files no entry names (a hand-written entry, a lost journal object) leaves the version stored below its
    tombstone, and no route serves it (R-NPM-003, R-NPM-015). To bring a withdrawn version back, an administrator restores
    it from the trash can, after deleting its tarball where it is still stored;
  - dist-tags set or removed and deprecations set or cleared after it are repeated in the order of the acts, so each ends as the last
    act on it left it ([Q-NPM-14280](#q-npm-14280--a-restore-repeats-npms-dist-tags-and-deprecations-act-by-act)):

    | npm's entry | Holds | Its replay |
    |---|---|---|
    | `npm.dist_tag.set` | `repositoryId`, `package`, `tag`, `version`, `integrity` | the tag points to the version |
    | `npm.dist_tag.delete` | `repositoryId`, `package`, `tag` | the tag goes, whichever version it names; never `latest` |
    | `npm.deprecate` | `repositoryId`, `package`, `version`, `integrity`, `message` | the version carries the message, or none for an empty one |

    An act on a version is repeated only while the package's document holds that version with the entry's integrity, else it is
    `subject unknown`: a tag set on a version the backup does not hold stays where the backup or the last repeated act has it (H-51).
- **A restore returns npm remote repositories to the snapshot as well**, removal marks included. A
  version the upstream withdrew after the snapshot is `listed` again in the restored rows until the
  next fill of its document marks it again. With `serveRemovedVersions` (the default) it is served
  either way, as every cached version is (R-NPM-026). With `false` its cached tarball is not served
  on that basis: every package document validated before `system_state.restored_at` counts as not
  current, so the first tarball request for the package revalidates the document and re-applies the
  marks (R-NPM-025, Q-NPM-13). While the upstream cannot be reached, the restored marks decide (H-51).
- **Remote caches left out of a backup** (R-BAK-008). The npm rows of a remote repository describe
  its stored documents (R-NPM-024). The restore step that deletes a remote repository's cache
  entries also deletes that repository's `npm_remote_packages` rows, and their
  `npm_remote_versions` rows cascade. The first request for a package then fetches its document as
  on an empty remote (R-NPM-025), and audit forwarding withholds a name until the restored remote
  has fetched it again (R-NPM-038).

Acceptance criteria:

- `@acme/ui@1.4.0` is published, a backup is created, `npm unpublish @acme/ui@1.4.0` runs, and
  `backup.revocation_journal.ship_interval` passes. After the restore of that backup with its
  journal replay, `npm view @acme/ui versions` does not list `1.4.0`, its tarball answers 404 on
  the npm route, through `npm-all` and on `/files/web/npm-local/@acme/ui/-/ui-1.4.0.tgz`, publishing
  `1.4.0` again answers 409 `npm_version_unpublished`, and the replay output lists the entry as
  `applied`. Its restore from the trash can brings the version back with its original integrity.
- After `quader admin post-restore` every package shows the versions, tarballs, dist-tags and bundles it shows at the source: deleted
  after the backup, restored after it, also where the backup held the version in the trash can, never in the backup, and deleted and
  restored inside the replay margin (`TestR_NPM_047_APostRestoreShowsEveryVersionAsTheSourceDid`, area `npm`; the table of the numbers:
  unit `TestR_NPM_047_TheReplayTakesAndFreesANumberByWhatIsStored`).
- In the same test, a dist-tag moved or removed after the backup and a deprecation set or cleared after it are after the restore as at the
  source; a tag set and followed by a newer publish inside the replay margin stays on the newer version (the table of the outcomes: unit
  `TestR_NPM_047_ATagAndADeprecationAreRepeatedOnlyOnTheEntrysBytes`).
- A hand-written `npm.unpublish` journal object for a live version with its correct integrity is
  replayed: no route serves the version and nothing is deleted
  (`TestR_NPM_047_AnUnpublishWithoutItsFilesIsServedOnNoRoute`, area `backup`).
- `evil@1.0.1` is cached in `npm-remote`, a backup is created, and the test upstream then drops the
  version. After the restore, `npm ci` with a lockfile pinning `evil@1.0.1` fails with 404, and the
  test upstream records one document request.
- With `backup.exclude.remote_caches: true`, `npm_remote_packages` holds no row of `npm-remote`
  after the restore, and `npm ci` of a lockfile through `npm-remote` succeeds with one document
  request per package to the test upstream.
- R-BAK-022's criterion (an ETag kept from the old installation answers `200` after the restore
  and one publish) passes for a full, an abbreviated and a merged document.

## Endpoints

### R-NPM-048 · npm documents on an endpoint with exposure rules
Priority: **MVP** · Covers: quader-only

The npm plug-in implements the exposure adapter of [endpoints.md](../endpoints.md) R-EP-018. On an
endpoint with `exposure: rules`, after the merge of a virtual repository and the rewrite of a remote
document and before compression:

- **Versions.** `versions` and `time` of the full and the abbreviated document list only the
  versions the endpoint exposes (R-EP-012). A package without an exposed version answers 404, like
  an unknown package. `time.created` and `time.modified` keep the values of the unfiltered document,
  because `modified` must never move backwards for a downstream proxy (R-NPM-012); what that reveals
  is [endpoints.md](../endpoints.md) H-60.
- **Where.** A local document is filtered on its rows, after they are read and before it is
  rendered; a merged or rewritten document is filtered on its bytes (npm's own `filterDocument`, which the contract no longer has, Q-ARCH-257). One
  decision serves both, so a document lists the same versions and tags whatever class served it
  ([Q-NPM-38](#q-npm-38--where-a-document-is-filtered)). `filterDocument` filters the package
  document (`{name}`, full and abbreviated) and the single-version document of a version
  (`{name}/{version}`); the dist-tag map and the version a tag names are read from the filtered
  package document, and any other document is refused rather than served unfiltered.
- **Dist-tags.** A tag other than `latest` is kept when the rules admit its name and the version it
  points to is exposed, and dropped otherwise; it is never moved to another version. `latest` is not
  subject to `distTags`: it keeps its version when that version is exposed, and otherwise moves to
  the highest exposed version that is not a pre-release, or to the highest exposed version when all
  are pre-releases, the rule of R-NPM-016. A document without `latest` gets one by the same rule
  ([Q-NPM-40](#q-npm-40--how-the-filter-reads-a-document-it-did-not-render)).
- **Top-level fields** (`description`, `readme`, `keywords`, `license`, `homepage`, `repository`,
  `bugs`, `author`) come from the version the filtered `latest` points to (R-NPM-010): when the
  filter moves `latest`, a field the new `latest` does not carry is removed, and the README is the
  one that version's entry carries, else none
  ([Q-NPM-39](#q-npm-39--the-readme-when-the-filter-moves-latest)); `maintainers` lists only the
  publishers of exposed versions, by name, and of those only the ones the caller is told (R-NPM-010).
- **Other documents.** `GET -/package/{name}/dist-tags` returns the filtered tags. The
  single-version document (R-NPM-014, P1) answers 404 for a hidden version or a dropped tag, and a
  tag names the version of the filtered tags, so `{name}/latest` is the moved `latest`. Search
  (R-NPM-037, P1) returns only exposed packages; a package whose stored `latest` the rules hide is listed with the version the filter
  moves `latest` to ([Q-NPM-114](#q-npm-114--a-search-answers-a-hidden-latest-with-the-newest-visible-version-read-at-search-time)).
- **Tarballs** of hidden versions answer the 404 of R-EP-013; the version is the one R-NPM-015
  parses from the file name.
- **No writes.** `?write=true`, publish, dist-tag writes, deprecation and unpublish answer 403
  `endpoint_read_only` (R-EP-013).
- **Upstream contact.** On an endpoint with `cache_fill: false` (R-EP-019), the audit endpoint
  (R-NPM-038) answers 501 `npm_audit_unavailable`, as in mode `disabled`, because forwarding
  would contact an upstream. It does so on an endpoint with exposure rules as well, because the
  split into forwarded and withheld names tells which names a remote has fetched, the fact
  `Cache-Status` is hidden for there (Q-EP-60, Q-NPM-62). From M4b, mode `local` (`npm.audit.mode: local`, Q-ARCH-341)
  ([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017) contacts no upstream, so
  an endpoint with `cache_fill: false` answers audits in that mode; an endpoint with exposure rules
  keeps the 501 in every mode, because in mode `local` the withheld names tell which names the
  claims the repository reaches cover (R-VULN-010), which a hidden package must not reveal (Q-VULN-19).
- **Validators.** The ETag of R-NPM-013 includes the endpoint and its exposure fingerprint, so a
  rule change makes every cached copy of the document fail revalidation.
- **Version ranges** in rules use node-semver range syntax; `ValidateRange` refuses what npm's own
  range parser refuses in its strict mode, never the loose mode that dependency specifiers use, and
  pre-releases follow `prereleases`, not the range's pre-release rule: a range is evaluated with
  node-semver's `includePrerelease`, so `>=2.0.0 <4` contains `2.1.0-beta` and not `4.0.0-rc.1`,
  and the rule's `prereleases` flag decides whether a pre-release is exposed. A range of more than
  4096 bytes is refused (Q-NPM-16; `semver.ParseForExposure`).

Acceptance criteria (fixture of [endpoints.md](../endpoints.md) R-EP-012, with `latest` on 2.1.0 and
`next` on 2.1.0-rc.1 in `npm-internal`):

- On `customers`, `npm view @acme/sdk versions` prints `[ '2.0.0', '2.1.0' ]`,
  `npm view @acme/sdk dist-tags` prints `{ latest: '2.1.0' }`, and the abbreviated document lists the
  same versions; through `default` every version and both tags are listed.
- After `npm dist-tag add @acme/sdk@1.9.0 latest` on `default`, the document on `customers` has
  `latest: '2.1.0'`, the highest exposed release, and `npm install @acme/sdk` there installs 2.1.0.
- `npm install @acme/sdk@1.9.0` on `customers` fails with `E404`, and `npm ci` with a lockfile
  that resolves 2.0.0 succeeds with npm, pnpm and both Yarn lines of R-NPM-045.
- After a rule update that hides 2.0.0, a conditional request with the earlier ETag on any replica
  answers 200 with a document without 2.0.0.

## Curation of a remote

### R-NPM-049 · The upstream catalogue and the delivery rules of an npm remote
Priority: **P1** · Covers: quader-only

What an npm remote answers to the catalogue and the rules of [remote-curation.md](../remote-curation.md) (R-CUR-003, R-CUR-007),
from the protocol research of 2026-11-23 (the public registry's documentation and single live requests):

| Capability | npm |
|---|---|
| Search | `upstream`: `GET -/v1/search?text=&size=50&from=`; the public registry ranks names, descriptions, keywords and maintainers; `text` takes 2 to 64 characters (a shorter text is not sent, the screen asks for two); the window is 5,250 hits (from `from=5000` on the registry answers its first page again, so Quader stops at 5,250 with `Truncated`); qualifiers are sent as typed. A registry that answers `404`, `405` or `501` to the route has `search: none` for the cache period. The hint under the search field ([Q-CUR-166](../remote-curation.md#q-cur-166--the-hint-under-the-upstream-search-is-a-code-the-screen-says-in-its-language)) is `npmRegistry`, and `npmNoSearch` while the search is off |
| Levels | `scope`, only for the preset of the public registry: the members of a scope are the key range `startkey="@<scope>/"`, `endkey="@<scope>/￰"` of `_all_docs` on the replication host the mirror reads (`replicate.npmjs.com`, declared in `MirrorHosts`, Q-NPM-72), at most 1,000 names a page, without a credential. The scopes themselves are not listable: a scope is entered by its name. A scope whose key range is empty is unknown when `HEAD /-/org/{scope}/package` on the registry answers 404 ("Scope not found"; an organization's and a user's scope answer 200, [Q-CUR-165](../remote-curation.md#q-cur-165--a-level-the-upstream-does-not-have-says-so-with-the-formats-naming-rule-and-one-suggestion-built-from-it)). Other npm registries: none ("This npm registry lists no scopes.") |
| Lookup and versions | the full package document: versions, `time` of each, `deprecated`, the dist-tags, `dist.integrity`; the stored document when the remote holds one. Bounded by `proxy.catalogue.max_document_bytes` (the largest seen, `typescript`, 2.0 MB with 3,893 versions) |
| Sizes | `unknown`: the document carries no tarball size; `dist.unpackedSize` is shown as the unpacked size |
| Documentation ([R-CUR-028](../remote-curation.md#r-cur-028--an-opened-package-of-the-tab-upstream-shows-its-documentation-and-the-facts-of-its-newest-version-read-through-and-not-stored)) | the full package document the lookup reads: the top-level `readme` (the README of the latest version, which the registry writes for that version only; `ERROR: No README data found!` is none), and the facts of the version the `latest` dist-tag names: `license` (or the legacy `licenses`), `homepage`, `repository`, `bugs`, `keywords`, `dependencies`, `peerDependencies`, `optionalDependencies`, `deprecated`. No further request: the lookup hands the README to the catalogue's cache, and the README call reads it from there |
| Version canon | the version as the document writes it (SemVer) |
| One version's download | the tarball the document's `dist.tarball` names, at the remote's path (R-NPM-025) |

- **Documents** follow the rules as R-NPM-048 follows an endpoint's exposure, after the rewrite of R-NPM-024: `versions` and `time` of
  the full and the abbreviated document list the delivered versions; a tag other than `latest` whose version is refused is dropped;
  `latest` moves to the highest delivered version that is no prerelease (else the highest delivered); the top-level fields come from the
  moved `latest`; a package without a delivered version answers the refusal of R-CUR-004, with the reason `outsideRange` where none of
  its versions lies in the range of its allow ([remote-curation.md](../remote-curation.md) R-CUR-026). The single-version document of a refused
  version and its tarball answer the refusal. The search of the protocol (R-NPM-037) drops a result whose package is not delivered.
  One filter serves the endpoint's view and the rules' view, so a document lists what both let through.
- **What `npm` shows:** `npm install <name>@^1` resolves within the delivered versions; a refused tarball fails with `npm error 403 403
  Forbidden - GET … - <name> <version> is not allowed in …`.
- The public registry states no rate limit for its search; the catalogue's budget (R-CUR-008) is Quader's own.

Acceptance criteria:

- Unit (kit checks 22 and 23, milliseconds): the search, the scope level and the package call against the fixture's canned answers; a
  refused `2.0.0` is absent from every document and `latest` moves to `1.9.0`.
- End-to-end (the leg `npm`, about 10 s): with `version left-pad@1.1.3 allow` in mode `onlyAllowed`, `npm install left-pad@^1` installs
  1.1.3 from the stub's three versions, and `npm install left-pad@1.3.0` prints the refusal's text.

## Used by

"Used by" of a version's page ([api-and-ui.md](../api-and-ui.md) R-API-086, Q-API-490, [ADR-333](../../decisions.md#adr-333--the-format-contract-gains-how-a-formats-client-reads-a-dependencys-range)) holds each dependent's range against the version as npm does when it installs
(`RangeHolds` of [dependencies.go](../../../internal/formats/npm/dependencies.go)): npm-package-arg reads a spec node-semver's
`validRange` reads in loose mode as a range, and npm-pick-manifest picks with `satisfies` in loose mode without `includePrerelease`, so a
pre-release holds only beside a comparator of its own release that names one (`^2.1.0-beta.0` holds `2.1.0-beta.1`, `^2.0.0` does not).
An empty range is `*`. A spec that is no range, a dist-tag (`latest`, `next`), a git, file or URL address, is **range not read**: which
version the tag names is the registry's at the time of the install. Verified against npm 11.20.

## Cleanup rules

A cleanup rule ([storage.md](../storage.md) R-STOR-038, [ADR-331](../../decisions.md#adr-331--the-format-contract-gains-the-version-line-and-the-protections-of-the-cleanup-rules)) reads an npm version's line as SemVer: major, minor and patch, one line, a pre-release in its release's
numbers (`VersionLine` of [cleanup.go](../../../internal/formats/npm/cleanup.go)). In a local repository every version a dist-tag names
is protected (R-NPM-016): `latest`, `next`, `beta` keep their targets. A rule removes a version's tarball and provenance bundle through the
item store, which unpublishes it as a person's delete does (R-NPM-017: the tombstone, the dist-tags without it).

## Deferred

| Catalog ID | Priority | Note |
|---|---|---|
| PKG-NPM-012 | P2 | One-time-password challenge on writes. Users sign in through OIDC, where the identity provider enforces a second factor; Quader never emits `otp` (R-NPM-004). |
| PKG-NPM-014 | P2 | `npm token` and `npm profile` endpoints; 404 until then (R-NPM-043); tokens are managed through Quader's API and UI. |
| PKG-NPM-022 | P2 | `npm owner` maintainer changes; the partial `PUT` is rejected (R-NPM-017); ownership is R-AUTHZ-018/019. |
| PKG-NPM-023 | Later | Staged publishing (`npm publish --stage`); the `POST` answers 501. |
| PKG-NPM-024 | P2 | Provenance bundles: stored on publish (R-NPM-006); serving them below the registry URL at `-/npm/v1/attestations/<name>@<version>`, with `dist.attestations.url` rewritten to it, is built by [signatures.md](../signatures.md) R-SIG-028 (Q-NPM-1, H-32); a local version's bundle is served, and named in its document, when the trust step vouches for it (Q-SIG-103). |
| PKG-NPM-035 | P2 | Strict layout setting; Quader stores only canonical paths, so it is permanently on (R-NPM-006). |
| PKG-NPM-036 | P2 | Strict-layout conversion; nothing to convert. Relevant only to an import from another system. |
| PKG-NPM-041 | P2 | FHIR package registry as upstream, with its rule against mixing it with ordinary npm members. |
| PKG-NPM-061 | Out of scope | Public-registry account endpoints (organizations, teams, access, visibility, collaborators, hooks, stars); 404. |

## Security notes

- **Manifest confusion.** Clients install the dependencies the registry document lists, not those
  inside the tarball. Rejecting publishes whose manifest disagrees with the tarball on dependency,
  binary and install-script fields (R-NPM-007) keeps document and tarball in step.
- **Forged trust evidence.** `_npmUser`, `dist.signatures` and `dist.attestations` are set only by
  Quader or an upstream, never taken from a publishing client (R-NPM-007, R-NPM-027); pnpm's trust
  policy relies on them.
- **Per-caller documents.** Merged documents depend on the caller's readable members; documents
  are always `Cache-Control: private` (R-NPM-013) so no shared HTTP cache hands one caller's view
  to another, in addition to R-AUTHZ-009 rule 4.
- **Upstream removals** (R-NPM-026, owner's Q-REPO-494). By default a version an upstream removes stays served from the cache on
  every route; a malicious one is refused by the malware gate, the vulnerability block or the delivery rules, which apply to cached
  tarballs on every road (H-33). With `serveRemovedVersions: false` removed versions stop being served on every route including
  `/files`, and a cached tarball waits for a current document once the metadata period has passed or a restore happened
  (R-NPM-025, Q-NPM-13), so lockfile installs and restored marks do not bypass a takedown while the upstream is reachable.
- **Audit forwarding** sends a dependency name to the provider only if the forwarding remote has
  already fetched it from its upstream and no local repository, claim, pin rule or pattern marks it
  internal (R-NPM-038); see H-34. The forward runs through the remote's upstream client, so the
  egress rules apply and the remote's sealed credentials reach only the upstream origin and
  `sendCredentials` hosts; `providerURL` refuses user info, so no credential sits in the repository
  document (H-303). What remains open is [H-300](../../security/data-and-secret-flow.md#h-300--the-advisory-providers-answer-is-trusted-as-it-is)
  to [H-302](../../security/data-and-secret-flow.md#h-302--pnpm-and-yarn-do-not-show-that-an-audit-was-partial).
- **ID tokens stay on Quader's host.** Quader owns the host root of its base URL (R-OPS-005 refuses a
  base URL with a path), so the host-root exchange URL npm derives from the registry URL always
  reaches Quader and never another service on a shared host (R-NPM-022).
- **Bounded parsing.** Publish bodies, tarball scans, audit bodies, the document of an unpublish and upstream documents are bounded in bytes
  and in what is counted of them, while they are read (R-NPM-007, R-NPM-017, R-NPM-024, R-NPM-038, R-REPO-040, Q-NPM-139), so one request
  cannot exhaust a replica's memory or spool.
- **Encoded names.** Names are decoded once and validated before any lookup (R-NPM-002); storage is
  content-addressed, so a name never becomes a file-system path.
- **Valkey stays outside npm's trust path.** No document, tarball URL, integrity value or
  authorization result that npm serves is read from Valkey (R-NPM-046, Q-NPM-10,
  [architecture.md](../architecture.md) Q-ARCH-16). Whoever can write to Valkey can at most hide a
  remote package for a negative-cache period (H-49) or cause extra upstream requests; takedown
  marks live in PostgreSQL (R-NPM-026).
- **Validators across replicas.** ETags are computed from shared inputs plus the plug-in's
  rendering version (R-NPM-013), so no replica answers 304 for bytes it would not serve, and
  replicas of two releases never share a validator during a rolling upgrade. Dates never validate
  a package document, so a restore cannot turn a client's old `If-Modified-Since` into a 304.
- **Acknowledged publish retries change nothing.** The retry rule of R-NPM-007 step 4 answers 201
  only for the same principal, identical bytes and the same dist-tag, inside a short window, and
  writes no row, so it cannot be used to replace a version or move a tag (Q-NPM-11). A stale
  revision succeeds only for a request that changes nothing (R-NPM-009), so it cannot overwrite a
  concurrent change.
- **Unpublish through `/files/`.** The unpublish routes ask the ownership question under the package row lock; a raw delete through `/files/` or the items API asks it too, for
  every package whose files it removes, in the removing transaction, before the removal hook unpublishes the versions (Q-NPM-27, [authorization.md](../authorization.md) Q-AUTHZ-161).
  `/files/` takes no file and no folder into an npm repository ([architecture.md](../architecture.md) Q-ARCH-223), so no raw path can block a version's tarball path.
- **Takedowns and restores.** Unpublishes made after a backup's snapshot are re-applied from the
  journal after a restore: the number is taken and the files go to the trash can. Only signed entries are replayed (R-HA-054); one that a
  holder of the key ring made up can take a number for good
  (R-NPM-047, [H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)). With `serveRemovedVersions: false`, upstream withdrawals made
  after the snapshot are re-checked against the upstream before a cached tarball is served (Q-NPM-13). A dist-tag moved off a bad version
  and a deprecation are repeated as well; what a restore still loses is H-51.

## Decisions

Each question below was decided by the development agent from the listed options, unless its status names the owner; the choices stand until the owner objects.

### Q-NPM-1 · Host-root routes next to INV-6

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Verified on 2026-10-28 in the published client packages. npm (11.5.1 and later) posts the
trusted-publishing exchange to the host root of the registry URL:
`new URL('/-/npm/v1/oidc/token/exchange/package/…', registry)`
([oidc.js](https://github.com/npm/cli/blob/latest/lib/utils/oidc.js)). Yarn 4.18.1, pnpm 11.28.7
and later, and pnpm 12.15.0 and later post the same exchange *below* the registry URL. pnpm 11.28.6
and 12.12.1 and later use `NPM_ID_TOKEN` only when its `aud` is `npm:<registry host name>`. For
attestations, pacote keeps only the path of `dist.attestations.url` and resolves it against the
registry URL (pacote 21.5.1 `lib/registry.js`). A URL whose path lies below the registry URL
therefore reaches the repository, and only the upstream's unchanged URL points at the host root.
INV-6 and other pages already assume that Quader owns its host root: the session cookie is
`__Host-qdr_session` with `Path=/` (Q-AUTH-2), `GET /{$}` redirects to `/ui/` (R-ARCH-005), the
chart routes the whole host (R-HA-037), and `/v2/` is reserved for OCI (Q-HA-4).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two host-root prefixes | `/-/npm/v1/oidc/token/exchange/package/` and `/-/npm/v1/attestations/` at the host root, nothing below the registry URL | npm's native GitLab flow works; neither route needs a repository key | Yarn 4 and current pnpm post the exchange below the registry URL and fail silently; a host-root attestation route would have to guess the repository and its permissions from `name@version` |
| (b) No host-root routes | GitLab jobs call `POST /api/v1/auth/oidc/token` (R-CI-007) and write the token into `.npmrc` | INV-6 unchanged; works with every client version | A native client feature of npm, pnpm and Yarn becomes pipeline boilerplate in every project |
| (c) Host-root prefixes plus a path-prefix fallback | (a); when `server.base_url` has a path, the setup instructions emit (b) with the ID token in `QUADER_ID_TOKEN` | Covers an installation below a path prefix of a shared host | That deployment mode exists nowhere else in the spec, and is unsafe with the decided session cookie: `__Host-qdr_session` with `Path=/` would go to every service on the shared host. A second snippet, a startup warning and a test for an unsupported mode; Yarn and pnpm still fail |
| (d) Every entry point the clients use | The exchange at the host root (npm) and below every registry URL (Yarn, pnpm), one handler. Quader owns its host root: `server.base_url` is an origin without a path (R-OPS-005). Attestations are served later below the registry URL, through a rewritten `dist.attestations.url`. The generic exchange stays as the snippet for clients without a native exchange | npm, pnpm and Yarn work natively; one host-root prefix instead of two; attestations keep their repository context; the ID-token leak to a co-hosted service cannot arise from a valid configuration | Two routes for one handler; a base URL with a path is refused at startup instead of tolerated |

**Choice:** (d) — serve the exchange at npm's host-root path and below every registry URL, make
host-root ownership explicit through `server.base_url`, and serve attestations later below the
registry URL instead of reserving a host-root prefix for them.

**Rationale:** The clients fix the paths. Verified in the published packages, they disagree: npm
uses the host root, Yarn 4 and current pnpm use the registry URL. Only (d) lets all three INV-14
clients use their native exchange; (b) works everywhere but gives that feature up for all of them.
(a) and (c) leave Yarn and pnpm posting the ID token to an unimplemented route and publishing
without credentials. (c) also builds a fallback for a deployment mode that INV-6, the
`__Host-` session cookie, `/v2/` and the chart all rule out. Its security worry, npm sending the ID
token to a co-hosted service, is closed more simply and for every client by refusing a base URL
with a path. The host-root attestation prefix is dropped, and (b)'s former "Against" claim that
attestations can never be served without it does not hold: pacote resolves only the path of
`dist.attestations.url`, so a URL rewritten under the registry URL is fetched there, with the
repository known for permissions and upstream selection. A host-root route would know neither. The
audience `npm:<host>` is added to the issuer default because pnpm requires it, and npm requests it
itself on GitHub Actions (R-CI-025). Like the base URL, it names this installation only. The
development agent would revisit this if npm moves its exchange below the registry URL (the
host-root prefix could then go), or if path-prefixed deployments become a requirement (that needs
cookie, UI and OCI work first; (c)'s fallback would come back with it).

**Applied in the spec:** R-NPM-001: one host-root prefix plus the registry-relative exchange,
host-root ownership through R-OPS-005, the attestation path left to the generic 404; endpoint map
row added and the attestation row moved below the registry URL. R-NPM-022: the verified client
table (commands, URL, audience check per version), both routes as one handler with R-AUTH-001's
exemption, host-root ownership instead of the path-prefix fallback, the `npm:<host>` audience, and
acceptance criteria for npm, pnpm and Yarn and for a foreign audience. The startup warning and the
path-prefix criterion are removed. R-NPM-027 and the Deferred row PKG-NPM-024: attestations below
the registry URL through a rewritten URL. R-NPM-041: the native snippet uses `aud:
"npm:quader.example.com"`, and the generic-exchange snippet now serves clients without a native
exchange. R-NPM-045: the not-applicable rule names those rows. The Security notes, H-31 and H-32
follow. Cross-page: INV-6 on [README.md](../README.md), R-OPS-005, R-AUTH-001, the CI issuer
audience default, R-ARCH-005, R-HA-037 and Q-HA-4.

### Q-NPM-2 · Serve versions the upstream removed

Status: **Default changed by the owner** in [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted) (2026-12-02, corrected 2026-12-03): `serveRemovedVersions` stays and defaults to `true`, so a remote serves and lists what it cached; `false` behaves as chosen here. Was: decided by the development agent with the default `false`.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice is unchanged. Its premise, that hiding reaches lockfile installs, now holds on n replicas and across a restore: every request reads the marks from PostgreSQL, the gone mark is the core's single `upstream_gone_at`, the stale-copy cap uses PostgreSQL's clock, and Q-NPM-13 makes a cached tarball wait for a current document.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Hide by default | `serveRemovedVersions: false`: a version the upstream no longer lists disappears from documents, and its cached tarball answers 404 | A takedown reaches every client, including lockfile installs | A build pinned to a legitimately withdrawn version breaks until the tarball is published locally or the switch is set |
| (b) Serve by default | `serveRemovedVersions: true`: whatever was once cached stays served | Maximum availability; no build ever breaks because of the upstream | The proxy keeps distributing exactly what the upstream withdrew, which is mostly malware |
| (c) Hide from documents, serve cached tarballs | New resolutions no longer pick the version; requests by exact tarball URL still succeed | Lockfile builds keep working; ranges stop resolving to the version | `npm ci` fetches tarballs by URL without reading documents, so every project that already pinned a malicious version keeps installing it |

**Choice:** (a) — hide removed versions and their tarballs by default, with the per-remote switch for availability-first repositories.

**Rationale:** Most upstream removals are takedowns, and the client path that matters after a
takedown is the lockfile: `npm ci` asks for tarballs by URL (R-NPM-025), so (c) keeps the payload
flowing to every project that already pinned it, and (b) to everyone. The cost of (a) is a loud 404
with two documented fixes. To keep (a) from producing false removals, a stale upstream copy (older
`time.modified`, as a lagging CDN edge serves) never marks a version removed. The development agent
would revisit this if `quader_npm_removed_upstream_versions_total` shows removals that the upstream
reverses within one period (a sign of false positives the stale-copy rule misses), or once a
curation capability can quarantine versions with an allow list.

**Applied in the spec:** R-NPM-024 adds the stale-copy rule and the metric
`quader_npm_stale_upstream_documents_total`. The stored `time.modified` is capped at its receive
time, so one future-dated document cannot freeze the cache and with it every later takedown; the
rule is skipped when a document has no `time.modified`. R-NPM-026 states the default, covers
lockfile requests explicitly, re-lists a version the upstream lists again, names the fixes for a
legitimately withdrawn version, and gains an acceptance criterion for the stale copy. R-NPM-044
lists the new metric. Since 2026-10-28: R-NPM-024 caps the stored value at the store time on
PostgreSQL's clock and evaluates the rule inside the storing transaction; R-NPM-026 reads the marks
per request, uses the core's gone mark instead of an npm column, and applies them on `/files` and
the cache view; R-NPM-025 and R-NPM-047 carry Q-NPM-13.

### Q-NPM-3 · Audit forwarding on by default

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Forward, minus recognised internal names | Default `forward`; names present in local repositories, claims or pin rules are removed, everything else is sent | Complete audits for every lockfile | An internal name that nothing marks as internal (a git dependency's package name, a package from another registry) is disclosed to the provider |
| (b) Disabled by default | `disabled`; operators opt in per remote | Nothing leaves the installation | `npm audit` fails and `npm install` reports an audit error on every run; developers lose a security signal by default |
| (c) Forward only names already proxied | Default `forward`; send only names the forwarding remote has fetched from its upstream, minus names local repositories, claims or pin rules mark internal; an `npm-notice` header reports withheld names | No name leaves that the upstream has not already seen from this installation; audits stay on | A lockfile resolved elsewhere is audited partially until its packages have passed through Quader; one extra query per audit |

**Choice:** (c) — forward by default, but only names the forwarding remote already holds a document for, and say so when names were withheld.

**Rationale:** (b) trades a security signal for a disclosure that (c) shows is avoidable. (a) depends
on recognising every internal name, and the only names it can recognise are those Quader has been
told about; (c) inverts the test so the property (a) argues for, "no new names leave", holds by
construction: a name the remote has fetched is already known to the upstream. The
partial-audit cost is small in practice (any install through Quader caches every public package of
the tree), and it is visible: npm prints `npm-notice` on every response (verified in
[check-response.js](https://github.com/npm/npm-registry-fetch/blob/main/lib/check-response.js)).
Withdrawn packages stay forwardable, because malware advisories are exactly what an audit should
find. The development agent would revisit this if `quader_npm_audit_names_withheld_total{reason="not_proxied"}`
stays high for real users, which would call for an opt-in per remote to forward unproxied names.

Revisited 2026-10-31: from M4b the default is `npm.audit.mode: local` (Q-VULN-74, superseded by Q-ARCH-341) while scanning is on
([vulnerability-scanning.md](../vulnerability-scanning.md) Q-VULN-9): the audit is answered from
Quader's own advisory data and nothing is sent out, so forwarding becomes opt-in per remote and
virtual repository. Choice (c) stays the rule of mode `forward`, and its default where scanning is
off or the OSV source is `off`.

**Applied in the spec:** R-NPM-038 rewritten: the proxied-names rule, withholding of names covered
by any claim scope, the `npm-notice` text, the `{}` answer when every name is withheld, and two new
acceptance criteria. R-NPM-005 lists R-NPM-038 as a user of `npm-notice`. R-NPM-033 and R-NPM-044
(metric `quader_npm_audit_names_withheld_total`) follow. The Security notes and H-34 describe the
remaining disclosure.

### Q-NPM-4 · Current client majors in the acceptance gate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Verified on 2026-10-28: npm `latest` is `12.2.1`, the 11 line `11.21.1`, the 10 line `10.9.9`
(published 2026-07-29); pnpm `12.16.1`, `11.28.9` and `10.34.9` were all published in the last week;
Yarn Berry `4.18.1`, Yarn 3's newest release is from 2024-12-04. Node.js 22 (maintenance LTS until
2027-04-30) bundles npm `10.9.9`, Node.js 24 bundles `11.19.1`, Node.js 26 (active LTS from
2026-10-28) bundles `11.20.0`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Fixed list with the 12 lines | Gate on npm 11 and 12, pnpm 10 and 12, Yarn 4, Yarn 1.22 | Covers the majors new installations get; six rows | Misses npm 10, which every Node.js 22 image runs, and pnpm 11, which still ships; the list goes stale with each release |
| (b) Fixed list, 12 lines non-blocking | Gate on npm 11, pnpm 10, Yarn 4, Yarn 1.22; npm 12 and pnpm 12 as non-blocking rows | Cheapest; fewest flaky failures | A registry regression for the clients new installations use does not block a release |
| (c) Rule-based rows | npm: every major bundled with a Node.js LTS line plus `latest`; pnpm: every major released within 6 months; Yarn Berry: `latest` plus the previous major while released within 6 months; Yarn 1.22 always. Today: npm 10, 11, 12; pnpm 10, 11, 12; Yarn 4; Yarn 1.22 | Gates what users actually run; stays correct as Node.js lines end and majors appear, without a spec change | Eight rows instead of four to six, run in parallel on the same scenario list; scenarios that a row's client cannot run must be marked per row |

**Choice:** (c) — derive the gate rows from Node.js LTS bundling and release recency, resolved today to npm 10, 11, 12, pnpm 10, 11, 12, Yarn 4 and Yarn 1.22.

**Rationale:** The verified data shows that any fixed list written today is already wrong in one
direction: (a) leaves out npm 10 although it is the npm of every `node:22` CI image until April 2027,
and (b) leaves out the majors new installations get. A rule keeps "conformant with the real clients"
true over time, and the extra rows are CI minutes, not development effort. Each row still pins one
exact version (no unpinned tool versions). The development agent would revisit this if the npm
job's wall time per release becomes the bottleneck; the middle pnpm major would then move out of the
per-change run first.

**Applied in the spec:** R-NPM-045 rewritten with the rule, today's rows and their reasons, pin
maintenance, and per-row "not applicable" marking. R-NPM-004, R-NPM-007 and R-NPM-040 refer to the
gate rows instead of single versions.

### Q-NPM-5 · Upstream representation for remote repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice is unchanged and gains two arguments. One stored representation means one flight per package across replicas, because both request variants collapse into the `full` entry, and one set of npm records that a duplicate fill under a lost Valkey lock cannot split from the stored document. With (b), two entries refreshed by different replicas at different times could disagree, and consecutive requests of one client, which now reach different replicas, would see both views. R-NPM-024 states both rules.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Full document only | Fetch and store the full document; derive the abbreviated one (R-NPM-024) | One stored view of which versions exist; `time` and `_npmUser` always present for release-age and trust policies; one conditional request per refresh | More bytes on a cold cache for packages with large documents |
| (b) Both variants | Fetch the abbreviated document for abbreviated requests and the full one for full requests, storing both | Smaller transfers for install traffic (on the wire about 15 to 20 % less for the largest documents measured) | Two independently refreshed entries can disagree about which versions exist; the abbreviated entry cannot serve `time` or `_npmUser`, so release-age and trust checks need the full one anyway |

**Choice:** (a) — fetch and store only the full document and derive the abbreviated form.

**Rationale:** The public registry's abbreviated document carries no `time` map and no `_npmUser`
(checked on 2026-10-28), so (b) cannot serve pnpm's `registrySupportsTimeField` or trust policy from
its abbreviated entry and ends up fetching both anyway, with the added risk of two entries
disagreeing. The bandwidth cost of (a) is small where it counts, on the wire. Measured on
2026-10-28 with gzip, `next` transfers 2.4 MB full against 2.0 MB abbreviated (31.5 MB against
25.7 MB unpacked), and `@types/node` 1.4 MB against 1.1 MB (11.2 MB against 2.3 MB unpacked). Both
are far below the 256 MiB `max_metadata_bytes` default of R-REPO-040, and a refresh is a
conditional request. The development agent would revisit this if upstream transfer volume or
document parse time shows up as a bottleneck in the fetch and render metrics.

**Applied in the spec:** No change to the rule; the requirement text already follows this option.
R-NPM-024 now states the verified fact that the upstream abbreviated form lacks `time` and
`_npmUser`. Since 2026-10-28, R-NPM-024 also states that both variants use the flight key of the
`full` entry, and that the npm records and removal marks are written in the cache-entry
transaction, only when it replaces the stored document, with the stale-copy rule evaluated in that
transaction against the document stored at that moment; R-NPM-026 writes its audit event once.

### Q-NPM-6 · Manifest consistency: verify or derive

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Verify and reject | Compare the install-relevant fields of the request manifest with the tarball's `package.json` after applying the clients' publish-time normalization steps to both sides; 400 on mismatch, `warn` mode as escape hatch | Closes manifest confusion; a normalization gap shows up as a visible 400 naming the field | Needs Quader to port the normalization steps that touch the compared fields, for npm and Yarn 1 |
| (b) Derive from the tarball | Ignore the request manifest; build the stored manifest from `package.json` | No comparison logic | Needs every client's full normalization reproduced exactly, and silently changes what the publisher sent when it is not |
| (c) Overlay without rejecting | Take the compared fields from the tarball, everything else from the request | No false rejections | The same normalization dependency as (b) for those fields, failing silently: for example dropping npm's implicit `install: node-gyp rebuild` changes what installs |

**Choice:** (a) — verify and reject, comparing both sides after the union of the clients'
normalization steps for the compared fields, spelled out in R-NPM-007.

**Rationale:** Verified on 2026-10-28 in npm 11.17.0 (`@npmcli/package-json` 7.0.5), pnpm 10.34.9
and Yarn 1.22.22. npm publishes a manifest normalized by `fix()` and `prepare()`, pnpm 10 inherits
npm's `prepare()` through `npm publish <tarball>`, and Yarn 1 applies its own rules, while the
packed `package.json` stays the raw file. Any option has to model these normalizations. (a) is the
only one where an incomplete model fails loudly and is fixed by adding a step. (b) and (c) would
store a manifest that differs from what installs. The previous list held only npm's `prepare()`
steps and would have rejected ordinary packages. npm adds a bundled name that is missing from
`dependencies` with range `*`, and cleans `v1.2.3` to `1.2.3`. Yarn 1 adds `install: node-gyp
rebuild` for a `binding.gyp` even when a `preinstall` exists. Applying the union to both sides
keeps every step idempotent and client-independent. pnpm 11 and 12 and Yarn 2+ build the publish
body from the packed manifest, so they agree with the tarball by construction (not verified line
by line; the fixture corpus confirms it per gate row). The development agent would revisit this if
the fixture corpus or field reports show rejections that no missing normalization step explains.

**Applied in the spec:** R-NPM-007 states which client normalizes how, applies the union of steps
to both sides, and lists the steps: name and version cleaning; bundle dependencies, including the
`*` entry for bundled names; `bin` and `directories.bin`; script cleaning and both gyp rules;
dependency shapes and hosted-git shorthands; and Yarn 1's `engines` arrays. It notes that optional
dependencies are no longer copied into `dependencies`, and states which differences a step may
erase. The fixture-corpus criterion covers the new steps.

### Q-NPM-7 · Git dependencies in the external dependency rewrite

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) HTTP(S) tarball URLs only | P1 rewrites only `http`/`https` tarball dependencies (R-NPM-034); git dependencies stay unchanged | What Quader serves is byte-for-byte what the client would have fetched | Git dependencies still reach the internet directly |
| (b) Also commit-pinned hosted-git dependencies | Rewrite git dependencies pinned to a full commit SHA to the host's archive download | More external traffic goes through Quader | npm installs a git dependency by cloning, running its `prepare` script and applying its `files` rules; an archive skips all three, so packages that build on install silently get different content |

**Choice:** (a) — rewrite only HTTP(S) tarball URLs in P1.

**Rationale:** (b) changes what gets installed for exactly the packages that build on install, and
branch references cannot be cached safely at all. Correctness of what a client installs outranks
covering more traffic. The development agent would revisit this in P2 for commit-pinned
dependencies whose archive's `package.json` has no `prepare` script, which Quader can check before
rewriting.

**Applied in the spec:** No change; the requirement text already follows this option.

### Q-NPM-8 · Purging tombstones

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Revisited on 2026-10-28 after the owner added the Valkey, horizontal-scale, backup and storage-class constraints: the choice is unchanged. A restore of a backup (INV-19) returns `npm_tombstones` to the backup's snapshot and would so remove every tombstone written after it, which is exactly the purge this decision rules out. The journal re-applies those unpublishes after a restore (R-NPM-047); H-51 names what a restore still loses.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) No purge | A tombstone outlives trash and permanent removal; only a restore from the trash or deleting the repository removes it | Lockfile integrity can never be broken by a version reuse | A version number withdrawn by mistake after the trash is emptied stays unusable; the next patch version serves |
| (b) Administrator purge | A system-administrator-only operation removes a tombstone, with an audit event | Recovers from mistakes | Reopens the integrity hazard for whoever holds the role; a reused version installs different code under a lockfile that pinned the old integrity |
| (c) Republish of identical bytes | A publish whose integrity equals the tombstone's is accepted | Integrity is preserved, so lockfiles stay valid | A rerun of an old release pipeline silently re-releases a version someone withdrew on purpose (a leaked secret, a broken build), which a 409 would have stopped |

**Choice:** (a) — no purge and no identical-bytes exception in MVP and P1.

**Rationale:** (c) is the serious alternative, because it keeps the integrity guarantee, but it
removes the second thing a tombstone does: making a withdrawal stick against automation that
republishes. The deliberate path back, a restore from the trash, already exists while the trash
holds the version, and after that the next patch version costs nothing. (b) makes the guarantee
depend on a role. The development agent would revisit this if an import from another system needs
to bring tombstoned versions back.

**Applied in the spec:** R-NPM-008 states that no API, UI or `quader admin` operation removes a
tombstone and that a republish of identical bytes is refused. Since 2026-10-28, R-NPM-008 also
states how a backup restore treats tombstones and points to R-NPM-047. The acknowledged retry of
Q-NPM-11 is not a republish: it applies only to a live version, never to a tombstone, and changes
nothing. R-NPM-008 marks the trash-can restore as
P1, because the trash can is (R-STOR-022).

### Q-NPM-9 · `annotate` or `deploy` for dist-tags and deprecation

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Both operations change what clients install: `npm install <pkg>` follows `latest`, and npm's
version picker avoids deprecated versions whenever a non-deprecated one satisfies the range, so
deprecating `1.2.4` makes `^1.2.0` resolve to `1.2.3`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `annotate` | Dist-tags and deprecation need `annotate` plus ownership | Lets metadata tooling manage tags without publish rights | A principal given `annotate` for property tooling can redirect what every client installs |
| (b) `deploy` | Moving dist-tags and deprecation need `deploy` plus ownership; `annotate` stays for item properties | `deploy` already means "may change what gets installed"; one action for every install-changing write | Tag-management tooling needs `deploy` on the package |

**Choice:** (b) — `deploy` plus ownership for dist-tags and deprecation.

**Rationale:** Both operations redirect installs, so they belong to the action that already
authorizes changing what gets installed; ownership narrows who holds it per package.
[authorization.md](../authorization.md) R-AUTHZ-006 and R-AUTHZ-007, which own the action map,
require exactly this, and this page follows them. The development agent would revisit this only if
a tag-only workflow appears that cannot be served by a package-scoped `deploy` grant.

**Applied in the spec:** No change; R-NPM-004, R-NPM-016 and R-NPM-018 already require `deploy` per
R-AUTHZ-007.

### Q-NPM-10 · Where npm documents are cached when n replicas serve them

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Requests reach `web` replicas at random, and the load needs several of them (INV-12, INV-18). npm
documents are the most expensive responses Quader renders: the full document of a large upstream
package is tens of megabytes (`next`: 31.5 MB unpacked, measured for Q-NPM-5), and Yarn 2+
revalidates full documents on every install (R-NPM-042). INV-3 lists shared caches among Valkey's
uses; [architecture.md](../architecture.md) Q-ARCH-16 decided for every format that rendered and
merged documents stay in process. This block records the npm check of that line.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Per replica, self-validating keys | Rendered local documents, abbreviated forms of remote documents and merged documents live in each replica's rendition and merged-metadata caches, keyed by `rev_seq`, stored document digest and merge fingerprint; ETags are computed from the same inputs | Exact on every replica without any message; a revalidation (`304`) costs one indexed query on any replica and no rendering; Valkey's content cannot change what a client installs | Each replica renders each package revision once, so n renders per revision; caches are cold after a rollout |
| (b) Shared second level in Valkey | Rendered and merged documents stored in Valkey and read by every replica | One render per revision per cluster | Whoever can write to Valkey could serve a changed `dist.tarball` or `integrity` (ruled out by Q-ARCH-16); values of megabytes against R-ARCH-030's 1 KiB limit and Valkey's network; losing Valkey turns into a render burst on every replica at once |
| (c) Renderings in object storage | Each rendering stored once in S3 under repository, package, revision, variant and settings, read by every replica | Shared, in Quader's own store, survives restarts | One object write per publish and refresh, plus garbage collection of superseded renderings; an S3 GET costs tens of milliseconds, about what rendering a typical document costs; a second copy of what the rows already say |

**Choice:** (a) — npm documents are cached per replica in process, under keys that every replica
reads from PostgreSQL, and the ETag is computed from the same inputs.

**Rationale:**
- Random distribution hurts a cache only where its key depends on the replica. Under (a) none
  does: each request reads `rev_seq` or the entry's digest from PostgreSQL, so every replica gives
  the same answer and the same validator, with or without Valkey.
- The cost of n renders is small at npm's write rates. An internal package published every 10 s,
  with ten `web` replicas, costs at most one render per replica per publish, and R-NPM-010's target
  is 200 ms for 1,000 versions. A remote document is rendered again per replica only after a
  refresh, by default every 7,200 s.
- Repeat installs mostly revalidate, and the ETag needs no rendering (R-NPM-013). (b) and (c) would
  mostly save work that (a) does not do.
- (b) would put Valkey into the supply chain, which Q-ARCH-16 rules out. (c) is the only shared
  tier that could be acceptable, and it buys little until rendering shows up in profiles.
- The development agent would revisit this if the reference load test (R-HA-050) shows document
  rendering (P-4, P-5 of R-ARCH-027) as the limit on scale-out, or cold caches after a rollout as a
  latency problem; (c), with the digest of each rendering checked on read, would then be the next
  step.

**Applied in the spec:** R-NPM-010 and R-NPM-030 name the in-process caches and drop the
notification wording; R-NPM-010 stores the README at publish, so no rendering reads the object
store. R-NPM-013 requires the same validator on every replica, defines its inputs, including
`npmRenderVersion` and the merge fingerprint, keys the caches by the same tuple, and stops dates
from validating a document: a date is the one validator input that a restore moves backwards and
that settings and member changes leave unchanged. R-NPM-012 takes local times from PostgreSQL's
clock after the row lock. R-NPM-009 derives the virtual `_rev` from that fingerprint. R-NPM-046
lists these caches as npm's only per-replica state. The Security notes follow.

### Q-NPM-11 · A publish retried after its answer was lost

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

npm's fetch layer retries every request other than a `POST` after a connection error and on 408,
420, 429 and any 5xx ([make-fetch-happen `lib/remote.js`](https://github.com/npm/make-fetch-happen/blob/main/lib/remote.js),
read on 2026-10-28). A publish `PUT` whose answer is lost is therefore sent again, and the Service
delivers the retry to any replica. [architecture.md](../architecture.md) R-ARCH-024 keeps Quader's
own shutdown from cutting a publish between its commit and its status line. An answer can still be
lost after Quader has sent it: at an edge proxy instance on a drained node, through a reset between
edge and client, or by npm's `fetch-timeout` on a large publish whose commit completed. R-NPM-008
then answered the retry with 409, although the publish had succeeded.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Always 409 | Rely on R-ARCH-024 for the cuts Quader makes itself | Simplest; every 409 means "this version existed before you asked" | A publish that succeeded fails its CI job when the answer is lost outside Quader; the rerun fails with 409 again and needs a version bump |
| (b) Acknowledge an identical retry | Same principal, identical tarball and provenance bundle, same dist-tag, within `npm.publish.retry_window` (10 min) on PostgreSQL's clock: 201 with an `npm-notice`, nothing changed | A lost answer costs nothing; the decision reads PostgreSQL only, so any replica takes it alike (INV-18); no state changes, so R-NPM-008's guarantee stands | A rerun of the same pipeline within the window, with a reproducible build, succeeds instead of failing with 409; one more column (`publish_tag`) |
| (c) Acknowledge any identical republish | No principal or time condition | Reruns become idempotent too | Removes the loud signal that a version already exists; another principal would "publish" what someone else released |
| (d) Idempotency key from a request header | Match retries by `npm-session` | Exact for npm | Not verified that pnpm 11 and 12 or Yarn 4 send it; R-NPM-005 keeps `npm-*` headers out of decisions; a header is only the client's claim |

**Choice:** (b) — a retry by the same principal with identical bytes and the same dist-tag within
`npm.publish.retry_window` is answered 201 with an `npm-notice` and changes nothing.

**Rationale:**
- The owner requires drains without outage, and a publish reported as failed although it
  succeeded is an outage for the pipeline that ran it. R-ARCH-024 closes the case Quader causes; (b)
  closes the rest without touching integrity.
- Every fact (b) reads (publisher, `published_at`, integrity, the stored provenance digest,
  `publish_tag`) was committed with the original, and the window is measured on PostgreSQL's clock,
  so the replica that receives the retry decides as any other would. The same check runs again
  under the package row lock, so a retry that overtakes its slow original ends in 201 as well.
- The dist-tag is part of the identity because a 201 that says "nothing changed" must not answer a
  request that asked for a different tag: `npm publish --tag next` of bytes just published as
  `latest` is not a retry, and answering it 201 would let automation believe `next` points to the
  version. It answers 409 as before.
- The same lost answer hits the revisioned writes of unpublish and deprecation, which npm retries
  too. There the retry is recognised by its effect, without a window: a stale `{rev}` whose request
  would change nothing succeeds (R-NPM-009). It cannot lose a concurrent change, because it makes
  none.
- (b) writes nothing: no version, no tag, no `rev_seq`, no object. It cannot replace bytes, move a
  tag or revive a tombstoned version, because it applies to live versions only. Lockfiles and
  Q-NPM-8 are untouched.
- The window covers npm's retry schedule (two retries, after 10 s and 60 s, each attempt bounded by
  the five-minute `fetch-timeout`) with margin, and keeps a rerun hours later loud. (c) gives that
  up. (d) depends on a header the other clients may not send.
- The development agent would revisit this if `quader_npm_publish_retries_acknowledged_total` shows
  acknowledgements long after the original (reruns rather than retries), which would argue for a
  shorter window, or if a client is found that retries a publish with a changed body.

**Applied in the spec:** R-NPM-007 step 4 (the rule and its five conditions), step 5 (the
re-check under the lock, `publish_tag`), step 6 (the reference to R-ARCH-024), the setting
`npm.publish.retry_window` and an acceptance criterion; R-NPM-006 (`npm_versions.publish_tag`);
R-NPM-008 (a retry is not a second publish; its acceptance criterion is qualified); R-NPM-009,
R-NPM-017 and R-NPM-018 (a stale revision that changes nothing succeeds); R-NPM-005 (the
`npm-notice` list); R-NPM-044 (outcome `retry_acknowledged` and its metric); R-NPM-046; the
Security notes. Cross-page: [architecture.md](../architecture.md) R-ARCH-024 step 5.

### Q-NPM-12 · Unpublishes made after a restored backup's snapshot

Status: **Decided by the development agent**; that `npm.unpublish` is journaled stands. What its replay does is superseded on 2026-12-22 by
[Q-NPM-134](#q-npm-134--npms-files-follow-the-platforms-journal-and-its-own-events-mirror-the-numbers-and-the-tags): the files go to the
trash can, a number the backup never held stays taken, and `quader admin npm reinstate` is gone.

INV-19 makes backup and restore a core function. A restore returns every table to the backup's
`snapshotAt`, `npm_tombstones` included, so an unpublish made between the snapshot and the loss of
the old database is undone: the version is live again and its tombstone is gone. Unpublish is how
a version that leaked a secret or carried malicious code is withdrawn, and with a daily backup the
window is up to a day. For access removals, the revocation journal of
[ha-and-helm.md](../ha-and-helm.md) R-HA-054 solves the same problem, and it takes further event
types through a flag in the event registry (R-OPS-014). R-HA-054 keeps a mistaken or forged entry
reversible: a deleted user is disabled on replay, not deleted. The trash can is P1
([storage.md](../storage.md) R-STOR-022), so in the MVP every deletion is permanent.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Document, repeat by hand | A gap item; operators repeat the unpublishes from the audit log stream | No new mechanism | A manual step after a disaster, easy to miss; until it runs, the withdrawn version installs again |
| (b) Journal `npm.unpublish`, replay deletes | The event carries `journal: revocation`; replay deletes the version and tombstones it when the restored repository holds it live with the journaled integrity | Automatic on both restore paths; the restored installation holds exactly what the old one held; one row in R-HA-054 | Without the trash can (MVP) the deletion is permanent, so a forged or mistaken entry destroys a version that the backup had restored, with no way back short of another restore. Against R-HA-054's reversibility rule |
| (c) Journal `npm.unpublish`, replay withholds | As (b), but replay only tombstones the version: its items stay stored and no route serves them; `quader admin npm reinstate` reverses it, deleting the items confirms it | Automatic on both restore paths; replay deletes nothing, so a forged or mistaken entry is reversible in the MVP as well, as R-HA-054 requires; a withdrawn version stops installing at once | A withheld version occupies storage until an administrator deletes it; one admin subcommand; `/files` must apply npm's tombstone (R-NPM-003); the flag's definition widens from access removals to content withdrawals; dist-tag moves and deprecations stay reverted (until [Q-NPM-14280](#q-npm-14280--a-restore-repeats-npms-dist-tags-and-deprecations-act-by-act)) |
| (d) Journal every npm change | Publishes, dist-tag moves and deprecations too, replayed after the restore | Brings back the whole npm state of the lost interval | Replaying a publish adds content, which a replay must never do; blobs published after the snapshot are not in the backup; the journal would become a second system of record |

**Choice:** (c) — `npm.unpublish` is journaled, and replay withholds a restored version that is
live with the journaled integrity: it tombstones the version, deletes nothing, and an administrator
confirms or reverses each withdrawal.

**Rationale:**
- A withdrawn version is what a restore must not bring back. (c) keeps that property without a
  manual step, with a mechanism both restore paths already run: from the replay on, no client
  installs the version, on any route.
- Replay stays inside the journal's rules. The integrity check ties an entry to one build, a
  version the restored database does not hold is left alone, and nothing is deleted, so a mistaken
  or forged entry costs availability until an administrator reinstates the version, never data.
  (b) would need the trash can to undo a forged entry, but the trash can is P1; in the MVP (b)
  would let whoever can write journal objects with the runtime S3 credential delete restored
  versions for good, in the one procedure meant to recover from damage.
- The reinstate does not reopen Q-NPM-8: it brings back the bytes the tombstone names, which are
  still stored, as a trash-can restore does, and never admits other bytes.
- (d) would make replay add content the backup does not hold. (a) leaves a security property to an
  operator's memory after a disaster.
- Tombstone-only entries for versions the restored database does not hold were considered and left
  out. A forged entry could then burn version numbers for good, while the case they cover (a
  version published and unpublished after the snapshot) is narrow and fails loudly with
  `EINTEGRITY` if its number is reused.
- [formats/nuget.md](nuget.md) Q-NUGET-10 answers the same question for NuGet. Since 2026-12-22 both move a version the backup
  holds into the trash can and back through the platform's journal (Q-NPM-134, Q-NUGET-259). They differ in the number of a version
  published after the snapshot: NuGet reserves it for its journaled bytes, npm leaves it free (previous bullet).
- Both points this decision left open are settled: the replay moves the files into the trash can (Q-NPM-134), and dist-tags and
  deprecations joined the journal ([Q-NPM-14280](#q-npm-14280--a-restore-repeats-npms-dist-tags-and-deprecations-act-by-act)).

**Applied in the spec:** R-NPM-044 (the flag on `npm.unpublish`), R-NPM-047, R-NPM-003 and R-NPM-015 (no route serves a tombstoned
version, `/files` included), R-OPS-014, R-HA-054, [architecture.md](../architecture.md) R-ARCH-008 (the serve-time check).

### Q-NPM-13 · Removal marks after a restore and for cached tarballs

Status: **Decided by the development agent**, since the owner's [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted) for `serveRemovedVersions: false` only: with the default `true` a cached tarball is served without waiting for a current document.

A restore returns `npm_remote_versions` and the core's gone marks to the backup's snapshot like
every other table (INV-19). A version the upstream withdrew after the snapshot is `listed` again,
and its cached tarball, which the backup holds, would be served until a refresh of its document
marks it again. Lockfile installs (`npm ci`) request tarballs without documents, so they never
trigger that refresh. The same blind spot exists without a restore: a cached tarball was served on
its stored marks however old the document was, so a takedown reached lockfile installs only after
someone else requested the document, which Q-NPM-2 assumed would happen.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Leave it to document requests | Marks change only when a document request refreshes the document | No extra upstream request | A lockfile-only workload keeps installing a withdrawn version indefinitely; after a restore, every takedown made since the snapshot is undone until the document is requested |
| (b) Journal `npm.remote.version_removed` | The removal event joins the revocation journal; replay sets `listed = false` again | Re-applies removals after a restore even while the upstream is unreachable | Only covers restores; a version the upstream listed again after its removal stays hidden after the replay, because a later `304` does not rewrite the records (R-NPM-024); forged entries could hide public versions until the upstream document changes; one journal object per removal |
| (c) A cached tarball waits for a current document | A cached tarball is served only while its package document is unexpired and was validated after the last restore; otherwise the request revalidates the document first, in one flight | The upstream's current state decides, on every replica, after a restore and for lockfile installs alike; nothing new to journal or forge; reads two PostgreSQL values the request already touches | One conditional upstream request per package and metadata period for lockfile-only traffic; while the upstream is unreachable, the stored or restored marks decide |

**Choice:** (c) — a cached tarball is served only while its package document's cache entry is
current: unexpired and validated after `system_state.restored_at`. Otherwise the request
revalidates the document first.

**Rationale:**
- The upstream is the authority on what it withdrew. (c) asks it, as a document request would,
  instead of keeping a second record of its decisions that can go stale (b).
- The decision reads `expires_at`, `validated_at` and `system_state.restored_at`, all on
  PostgreSQL's clock, so every replica decides the same way (INV-18), with or without Valkey.
- The cost is what a document request already pays, once per package and period, collapsed across
  replicas by the flight lock; with the default period of 7,200 s it is negligible next to the
  tarball traffic itself.
- While the upstream is unreachable, refusing every cached tarball would turn an upstream outage
  into an install outage. (c) keeps stale serving and names the residual in H-51.
- The development agent would revisit this if
  `quader_npm_tarball_document_revalidations_total` shows the revalidations as a noticeable share of
  upstream traffic, or if an upstream outage right after a restore turns out to be a common case;
  (b) would then be added for the restore case only.

**Applied in the spec:** R-NPM-025 (the rule, its cost and an acceptance criterion); R-NPM-026
(marks read per request; the delay bound); R-NPM-047 (remote repositories after a restore, an
acceptance criterion); R-NPM-044 (the metric); the revisit of Q-NPM-2; H-33 and H-51; the Security
notes. Cross-page: [backup-and-restore.md](../backup-and-restore.md) R-BAK-022 (formats read
`system_state.restored_at`).

### Q-NPM-14 · Package-name rules the reference validator leaves open

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-002 names validate-npm-package-name as the rule for new names and lists what a lookup refuses,
but four points are left to the implementation ([internal/formats/npm/name](../../../internal/formats/npm/name/name.go)):
whether a looked-up name has a length bound and may hold control characters; whether the leading
character rule reaches the scope and the part after it; whether a leading `-` is refused; and what
the look-alike fold covers. Verified on 2026-10-30 by reading validate-npm-package-name 8.0.0 and
running it on 110 names: it tests a leading `.` and `_` on the whole string (so `@a/_b` and `@_a/b`
pass) and a leading `.` on the part after the scope, it refuses a leading `-`, and it counts capitals,
`~'!()*`, more than 214 characters and core-module names as reasons a name is not valid for new
packages. Not verified: whether the public registry accepts `@a/_b`; the validator is the client-side
rule, and Quader cannot ask the registry.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Mirror the validator exactly | New names pass exactly when the validator says so; a lookup refuses only the R-NPM-002 list | No name a client's own check accepts is ever refused by Quader | `@a/_b`, `@_a/b` and `@-a/b` pass although the unscoped `_b` does not: an accident of where the validator tests the start of the string, not a rule anyone chose. A lookup name can hold control characters and any length |
| (b) The validator, with the leading rule on every part, plus lookup hygiene | A new name's scope and name each start with a letter or digit; a lookup also refuses control characters, bytes that are not UTF-8, a name of more than 512 bytes and the single character `-` | One rule for scoped and unscoped names; a name that cannot be a path segment, a log line or a metric label never reaches a lookup; the bound keeps client-chosen names from growing cache and store keys | Refuses `@a/_b`-style names the client-side validator lets through (none known to exist; not verified) |
| (c) As (b), and lookups also refuse capitals | Legacy mixed-case names are not served | Names become uniformly lower case | Breaks `npm view JSONStream` through a remote, which R-NPM-002 requires |

**Choice:** (b).

**Rationale:**
- The leading-character rule exists so a name cannot be taken for a hidden file, a private module or
  an option. Those readings apply to the scope and to the name alike, so (a)'s exemption of the
  second part is an accident; (b) states the rule once.
- The lookup bound of 512 bytes is not an npm rule. It is twice the longest name a new package may
  have and exists to bound key sizes; no upstream name longer than 214 characters is known.
  Control characters and invalid UTF-8 cannot belong to a package name that a client typed in a URL.
- The fold removes `-`, `_` and `.` from the whole canonical name, scope included, and lower-cases
  ASCII only. R-NPM-002 describes "the name" and the column `name_fold`; a scope that differs only
  by those characters is the same look-alike risk. Names that pass the new-name rules are ASCII, so
  nothing is lost, and an ASCII-only mapping is stable across PostgreSQL locales.
- The development agent would revisit this if a customer must publish a name that (b) refuses and the
  public registry is shown to accept it (relax the rule for the second part first), or if an
  upstream name longer than 512 bytes appears.

**Applied in the spec:** R-NPM-002 (the lookup list and the new-name rule). Code: `name.Parse`,
`name.ParseEscaped`, `name.ValidateNew`, `name.Fold`.

### Q-NPM-15 · Which version grammar applies where, and how identifiers compare

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-007 requires a published version to be valid SemVer 2.0.0 and equal to its canonical form, and
to be cleaned the way npm's `clean()` does before it is compared with the tarball's manifest.
node-semver, which every npm client calls, is more tolerant than the specification: its strict
parser trims the text and accepts a leading `v`; its loose parser accepts `=`, spaces, leading zeros
and a pre-release without a hyphen; its range test for a dist-tag name (R-NPM-016) is strict. Its
comparison turns a numeric pre-release identifier into a floating-point number, so two identifiers
above 2^53 can compare equal although they differ. Verified on 2026-10-30 against node-semver
7.8.5 (source read, and run on 40,000 version texts and 20,000 compared pairs: no difference except
as stated below).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) node-semver's strict grammar everywhere | One parser; `v1.2.3` and ` 1.2.3 ` are versions | Exactly what clients accept | A published version `v1.2.3` would have two texts for one version; the "equal to its canonical form" check of R-NPM-007 could not be stated |
| (b) Three entry points | `Parse`: SemVer 2.0.0 as written, for what Quader decides (a published version after `Clean`, a tag's value). `ParseNode(s, loose)`: node-semver's own parse, for versions that arrive in upstream documents and file names. `Clean`: npm's `clean()`. Loose only on request, no caller yet | Each place uses the grammar its requirement states; loose mode exists for a later caller and is verified now | Three names to choose from; the developer page says which to use |
| (c) SemVer 2.0.0 only | An upstream version with a `v` is not a version | Simplest | A remote repository would drop upstream versions that every client installs |

Exact comparison: the pre-release rule of SemVer 2.0.0 compares numeric identifiers as numbers of any
size. The package compares them exactly (by length, then digit by digit) instead of converting to a
float. The two agree on every identifier up to 2^53; above it node-semver cannot order versions it
sees as different.

**Choice:** (b), with exact numeric comparison.

**Rationale:**
- A requirement states a grammar once; (b) gives each requirement the entry point that implements
  it, and no caller has to remember which string was already cleaned.
- Exact comparison keeps one total order consistent with SemVer 2.0.0 item 11, where a float
  conversion makes `1.0.0-9007199254740993` equal to `1.0.0-9007199254740992`. Nobody publishes such
  versions; the difference exists only so that sorting never depends on rounding.
- A numeric pre-release identifier of at least 2^53-1 keeps its text, as in node-semver; in loose mode
  its leading zeros are kept too, so a version never changes meaning between parses.
- The dist-tag test uses the strict range grammar because the client that sets a tag
  (`npm dist-tag add`) tests it strictly; a tag valid in one and rejected in the other would be set
  by one client and be unusable for another.
- The development agent would revisit this if an upstream registry serves versions the strict entry
  points refuse and clients install them (the remote would then need the loose entry point).

**Applied in the spec:** R-NPM-007 step 3 (the version check names `Clean` and `Parse`); R-NPM-016
(the tag rule names `ValidateTag`). Code: `semver.Parse`, `semver.ParseNode`, `semver.Clean`,
`semver.Compare`, `semver.ValidateTag`.

### Q-NPM-16 · Version ranges of exposure rules: strictness, pre-releases, bound

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-048 says `ValidateRange` refuses what npm's own range parser refuses, and that pre-releases
follow the rule's `prereleases` flag, not the range's pre-release rule. Three points are open: which
mode of npm's parser is "its own", how a range is evaluated so that the flag decides, and whether
a range has a size bound. Verified on 2026-10-30 against node-semver 7.8.5 and npm-package-arg
(`semver.validRange(spec, true)`, line 462 of `lib/npa.js` in the current release): npm itself
reads dependency specifiers in loose mode, and its loose mode drops a comparator it cannot parse
instead of refusing the range; for example `>=2.0.0 <4..0` is refused in strict mode and becomes
`>=2.0.0` in loose mode. Without `includePrerelease`, `>=2.0.0 <4` does not contain `2.1.0-beta`; with
it, it does, and `4.0.0-rc.1` stays outside because the x-range's ceiling is `<4.0.0-0`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Loose acceptance, node's pre-release rule | A rule accepts what a dependency specifier accepts | Same text as in a `package.json` | A typo silently widens a rule: the ceiling of `>=2.0.0 <4..0` is dropped, and everything from 2.0.0 up is exposed. With node's pre-release rule `prereleases: true` exposes nothing the range does not name with a pre-release, so the flag does not do what R-EP-012 says |
| (b) Strict acceptance, node's pre-release rule | Typos are refused | No silent widening | The `prereleases` flag still has no effect on `>=2.0.0 <4`, so a rule cannot expose `2.1.0-beta` by any setting |
| (c) Strict acceptance, evaluation with `includePrerelease`, the flag decides | A range is a numeric interval; whether a pre-release inside it is exposed is the rule's `prereleases` flag | One place decides pre-releases, as R-EP-012 states; typos are refused; the ceiling `<4` still excludes the pre-releases of 4.0.0 | A rule's range does not behave like the same text in `npm install` for pre-releases (it is wider); the admin UI must say so |

**Choice:** (c), with a bound of 4096 bytes on the range text, and acceptance checked in both option
sets (`semver.ParseForExposure`).

**Rationale:**
- Exposure is a ceiling (R-EP-012): a rule that exposes more than its author wrote is a leak, and a
  rule that is refused is a visible error. That is why (a) is out, whatever dependency specifiers do.
- R-EP-012 gives the rule two independent dimensions, `range` and `prereleases`. Only (c) makes both
  mean something.
- Desugaring differs between the two option sets only at the largest version numbers (an upper bound
  of `<=1.0.9007199254740991` needs 2^53 once pre-releases are included, which no version can
  represent), so a range is accepted only if it parses in both; the rule then never meets a range it
  can save and cannot evaluate.
- node-semver has no size bound. A rule is typed by an administrator; 4096 bytes is far above any
  rule and keeps parsing cost independent of what an API client sends. Only text that node-semver
  would also parse and is longer than that is refused.
- The development agent would revisit this if administrators need a range that only loose mode
  accepts (they can then be shown the strict form of it) or if the rule dialog shows the evaluated
  range and the difference to `npm install` for pre-releases turns out to surprise people.

**Applied in the spec:** R-NPM-048 (version ranges: strict mode, `includePrerelease`, the bound).
Code: `semver.Validate`, `semver.ParseForExposure`, `semver.Options`.

### Q-NPM-17 · Limits of the streaming tarball pass and of manifest reading

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-ARCH-028 gives the limits of an entry read into memory (1 MiB, 100:1) and lets a format add a
streaming pass with its own finite limits. R-NPM-007 names two of them. A stream can still cost
more than those two bound: a tiny gzip that inflates for minutes, a header that declares a size
the stream never delivers, a million-entry name table, a JSON document nested 100,000 deep.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The two limits of R-NPM-007 only | `max_unpacked_size` and `max_tar_entries` on the declared sizes and the entry count | Nothing to explain | The declared size is not what is inflated (a padded or PAX-heavy stream costs more); entry names are kept without a bound; a gzip header may be megabytes; no depth limit on JSON |
| (b) Those two plus a bound on every resource the pass touches | Decompressed bytes capped at `max_unpacked_size + max_tar_entries × 2 KiB + 1 MiB`; a declared size over the limit refused before inflation; names of at most 1,024 bytes and at most 32 MiB kept; a gzip header of at most 64 KiB; `package.json` 1 MiB, depth 64, 100:1 with a 128 KiB allowance; README 64 KiB; compressed bytes capped as the publish body is | Every byte count the pass can reach is finite, and the 2 GiB `package.json` of the conformance kit is refused by its header | Six constants to maintain; the ratio check is approximate |
| (c) Add a whole-stream compression ratio | (b) plus a ratio over all entries | Cuts an inflation bomb early | A package of generated or sparse data legitimately compresses by 1,000:1; `max_unpacked_size` already bounds the CPU a bomb gets, and the request deadline cuts it off |

**Choice:** (b).

**Rationale:** (b) is the only option where each of memory, CPU and bookkeeping has its own number,
so a limit that is reached names itself in the error (413 `npm_too_large`, or 400
`npm_bad_publish` for a JSON depth, which no honest client produces). The per-entry ratio applies
where R-ARCH-028 puts it, to the entry read into memory. Its allowance of 128 KiB covers
the inflater reading ahead of the entry (the compressed position is measured per entry, and a
small entry may already be paid for), and with the 1 MiB cap it still refuses a `package.json` of
zeros. The defaults of `max_unpacked_size` (2 GiB) and `max_tar_entries` (100,000) stay the
configuration's (R-NPM-007). The development agent would revisit the constants if a real package
of the public registry exceeds one of them, or if a bomb crafted below them costs a replica
more than its deadline allows.

**Applied in the spec:** R-NPM-007 step 3 (the bullet on reading limits), the acceptance
criterion on oversize and over-ratio `package.json`. Code: `internal/formats/npm/tarball`
(`Limits`) and `internal/formats/npm/manifest` (`Limits`).

### Q-NPM-18 · Tarball archives that two readers could resolve differently

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-007 refuses duplicates, unclean names, two first components and a non-regular
`package.json`. A tar archive offers more room for ambiguity than that: a global PAX header
changes later entries in some readers, a sparse file expands to zeros that no byte count
shows, links can redirect a later write, a file system without case sensitivity installs
`Package.json` over `package.json`, and a second gzip member or trailing bytes are read by some
decompressors and ignored by others.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The rules of R-NPM-007 only | Everything else is accepted if Go's reader accepts it | No false rejection | The manifest Quader checks need not be the one a client installs |
| (b) Refuse every archive feature a reader could resolve differently, allow in-tree links | One gzip member and no trailing bytes; zero padding only after the tar end; no PAX global header, sparse file, device or FIFO; UTF-8 names without control characters; a link that stays inside the package; nothing below a link or a file; no case variant of `package.json` | The check and the install see one archive; each rule closes a named variant | A rare archive from an unusual packer is refused with a message that names the entry |
| (c) Refuse every link | No link of any kind | Simplest to explain | `npm pack` and Yarn write none, but other packers do, and pacote ignores links anyway; the refusal would break a package npm installs |

**Choice:** (b).

**Rationale:** The rule behind R-NPM-007 is that the validator must read what the installer
installs. (b) applies it to every feature the standard library reader resolves in a way another
reader may not (verified on 2026-10-30 in node-tar 7.5.16 `parse.js`: a global extended
header is passed to the header of every later entry, while Go's reader ignores it; the
other features follow the tar formats, not a client run). Links that stay inside the package are accepted because pacote skips them and a
refusal would change nothing for npm, while a link that leaves the package or a write through
a link is the shape of an extraction attack on the extractors that do follow links. The case
rule covers `package.json` only: a general case-fold collision check would refuse packages that
carry `Makefile` and `makefile`, which install differently on each platform but do not decide
what Quader checks. Unicode normalization collisions are not checked (standard library only);
this is the residual of the rule. The development agent would revisit (b) if a gate-row client
publishes an archive it refuses.

Extended on 2026-12-24 by [Q-ARCH-1600](../architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind): the reader
runs behind the guard of `untrusted`, which refuses an entry whose extension headers two readers read differently.

Narrowed on 2026-12-24 by [Q-NPM-141](#q-npm-141--a-tarball-with-one-reading-is-read-a--inside-a-name-an-equal-copy-of-a-file-the-header-of-git-archive):
real packages hold a `./` inside a name, a file twice with the same content, and the global header of `git archive`. Each has one reading.
Narrowed the same day by [Q-ARCH-1601](../architecture.md#q-arch-1601--only-zero-padding-may-follow-the-gzip-stream-of-an-archive): zeros after the
gzip member are padding, which older versions of npm wrote. Narrowed on 2026-12-26 by
[Q-NPM-7690](#q-npm-7690--a-folder-entry-that-comes-again-and-a-plain-tar-have-one-reading-and-are-read): a folder that comes again, and a tar that is not compressed.

**Applied in the spec:** R-NPM-007 step 3 (the bullet on further archive rules) and its
acceptance criterion. Code: `internal/formats/npm/tarball`.

### Q-NPM-19 · How the manifest normalization is built and verified

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Q-NPM-6 chose to compare both manifests after the union of the clients' steps and left their
implementation open. The steps must follow npm exactly where a difference would reject a
package that npm itself published, and must stay idempotent.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A port of the steps, replayed against npm's own `prepare()` | One function per step on a generic JSON tree; a committed corpus (`testdata/prepare/corpus.json`) is run through `@npmcli/package-json` by `generate.js` and the result stored; the test requires that npm's output and the raw `package.json` compare equal | The model is checked against the program that produces the request manifests; a missing step shows as a failing corpus case | The expectation file is generated outside the build and must be regenerated when npm changes a step |
| (b) A list of tolerated differences | Compare raw and subtract known differences by field | Little code | Every client change is a new exception; it does not model the added `node-gyp rebuild` script |
| (c) Run npm's code | Shell out to node | Exact | A JavaScript runtime in the replica; untrusted input into it |

**Choice:** (a).

**Rationale:** The corpus caught a difference while the code was written: npm lists the
folders below `directories.bin` as bin entries, which a port from reading the source had missed.
It runs on every `go test`, so a step that drifts from npm fails there. Beyond npm's steps, three conventions keep the comparison from rejecting what
installs identically: an empty or absent compared field is the same, the bundled list is
compared as a set, and a hosted-git range is written in the canonical form of
hosted-git-info for the four hosts the spec names (verified against its 9.0.3 on 80 ranges,
one of which, `github:u`, npm writes as `github:null/u` and Quader leaves alone). A `name` or
`version` mismatch between request and tarball is `npm_manifest_mismatch` in both modes,
because it is not an install-relevant field that `warn` may accept but the identity of the
version. `hasInstallScript` is stored only when true, as the registry does, and
`_hasShrinkwrap` always. What is **not verified**: Yarn 1's steps (the `binding.gyp` rule and
`engines` arrays) follow the spec text, since no Yarn runs in the development environment;
`directories.bin` cannot see an empty folder of the source tree, which npm lists; the
gist host and ranges that need percent-decoding stay unchanged. The development agent would
revisit (a) if the fixture corpus of the gate rows shows a rejection no step explains, which is
the revisit condition of Q-NPM-6, or if more than a handful of steps are missing.

**Applied in the spec:** R-NPM-007 step 3 (the name and version bullet, the three
conventions after the step list). Code: `internal/formats/npm/manifest`; corpus:
`internal/formats/npm/manifest/testdata/prepare/`.

### Q-NPM-20 · How the publish body is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-007 step 2 forbids holding the decoded tarball in memory, and the base64 form of a 256 MiB
tarball is a JSON string of 341 MB. `encoding/json` returns a string as one value, so a decoder
holds all of it. The order in which libnpmpublish writes the members of the body was **not
verified**, and pnpm and Yarn build their own bodies.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `encoding/json` with a custom reader | Decode the document with `Decoder.Token` | Standard library | A string token is a whole string: the attachment is in memory before the first byte is decoded |
| (b) A scanner over the byte stream | `internal/formats/npm/publish`: every member is read within a byte budget and a depth limit, the value of `data` is decoded from base64 while it streams into the caller's writer | Memory is bounded by the buffers; the order of the members is not assumed (the manifest with its digests may follow the data) | About 400 lines of parser that must be fuzzed |
| (c) Require an order | Refuse a body whose metadata follows the attachments | A simple pass | Fails any client that writes the other order, which was not verified for four clients |

**Choice:** (b).

**Rationale:**
- It is the only option that holds R-NPM-007 step 2 for every client. `FuzzPublishScanner` and a test that
  streams a 96 MiB attachment and asserts that the scan allocated less than 16 MiB pin the property.
- The scanner is strict where two JSON readers could differ: a member twice, data after the document, a control
  character inside a string, an escape other than the ones a base64 string can carry (`\/` and `\u00XX`).
- The bounds: the body outside the attachment data is at most 768 KiB (the manifest with its README, the
  descriptors and the dist-tags), and a provenance bundle of at most 256 KiB adds 342 KiB of base64 outside that
  budget, so that R-NPM-007 step 2 adds 1,110 KiB to the base64 of the tarball (Q-NPM-53; the sum was
  once written as "below 1 MiB", which 768 KiB and 342 KiB do not give), nesting at most 64 levels, a member name at
  most 1,024 bytes, at most 4 attachments. A README that does not fit the budget makes the publish a 413.
- The tarball is spooled first and validated from the spool (`Inspect`'s way, the pass of `tarball.Validate` reading the
  spool), not validated while it streams: the digests a client announces may follow the data, and the contract's
  `Ingestor.Spool` takes a reader.
- The development agent would revisit the 768 KiB budget if a client sends manifests with larger READMEs
  (npm itself truncates none), and (c) never.

**Applied in the spec:** R-NPM-007 steps 2 and 3 (the order of the members is not assumed; the budget). Code:
`internal/formats/npm/publish`.

### Q-NPM-21 · How the format reaches the core and its own tables

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The architecture test lets a format import the contract, `errs`, `config`, `observability`, `untrusted` and its own tree
(R-ARCH-008). npm needs more: it writes its own tables (D-1), records audit events in the transaction of a write, takes
the `npm.*` configuration and exports metrics, and a process may hold several replicas that each have their own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Widen the allowlist | npm may import `audit`, `meta` and the metrics registry | No new seam | A format could then write SQL and every other format could ask for the same |
| (b) The data port carries it | Audit events are recorded by the data package in the transaction, the values cross in a leaf (`internal/formats/npm/rows`); settings and metrics are bound per Host by the composition root (`Format.Bind`) | The allowlist stays; one place per replica holds the replica's state; two replicas in one process do not share metrics | One more leaf package and one layer row |
| (c) Package variables | The format keeps its configuration and metrics in variables set at start-up | Shortest | R-ARCH-032 forbids package-level state, and two replicas in one test process would overwrite each other |

**Choice:** (b). `internal/formats/npm/rows` is a leaf (layer table row, no import of the module) that the format and
`internal/formatdata/npm` share; the data port persists what the format decided, so the SemVer order stays in the format
(the latest rule and the latest guard are computed there and the store receives the complete tag map).

**Rationale:**
- The audit event of a write is part of its transaction (R-OPS-015): the port is where the transaction is.
- Binding per Host is what the request already carries (`rq.Host`); a Host nobody bound runs on the defaults without
  metrics, which is what the conformance kit's Host is.
- Two contract details followed: `PackageWriter.AutoClaim` returns the `AutoClaimResult`, which the audit event of the publish
  records, and `SetupData` gained `RegistryKey` and `RequiresAuth`, because the keyed credential line of R-NPM-041 is the registry URL without its
  scheme and the always-auth switches depend on anonymous read.
- The development agent would revisit it if a second format needs the same, which would argue for a generic port base.

**Applied in the spec:** R-NPM-044 (the metric label is `repo`, the name R-OPS-007 allows; see Q-NPM-25). Code: `internal/formats/npm/{store.go,bind.go}`, `internal/formats/npm/rows`,
`internal/formatdata/npm`, `internal/app/wire_formats.go`; contract: [architecture.md](../architecture.md) R-ARCH-009.

### Q-NPM-22 · The provenance bundle of a publish

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. **Superseded by Q-NPM-58**: option (c) was built once the item store could commit several files in one transaction (Q-ARCH-228).

A publish with a provenance bundle stores two items, the tarball and `<name>/-/<basename>-<version>.sigstore` (R-NPM-006). The item
store commits one item per transaction, and a commit of an item runs the format's hook.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Tarball first, bundle second | The bundle's commit links it to the live version | The version becomes visible with the first commit, and nothing refused can leave an item; no path is held by an unfinished publish | If the second commit fails, the version exists without its bundle |
| (b) Bundle first | The tarball's commit links it | The version never exists without it | A publish that is refused (ownership, a conflict) after the first commit leaves an item at a path of a version that does not exist, and the next publish of that number with another bundle (re-signed bundles always differ) is refused |
| (c) A second transaction mechanism in the item store | Commit several items in one transaction | Atomic | Changes the item store for one format |

**Choice:** (a). The answer to the request is the 201 only after both commits; a failure of the second is a 500 that says the version is published and
its bundle is not stored, and a retry of that request is the 409 of R-NPM-008 (the retry conditions of step 4 name the bundle, so it does not match).

**Rationale:**
- A version without a bundle is the lesser harm; an item at a version's path that blocks the legitimate publish is the greater, and an attacker with `deploy` could plant it.
- The window is the time between two commits of one request, and there is no repair path in the MVP: the bundle is stored, not interpreted (PKG-NPM-024 is deferred).
- `rev_seq` grows twice for a publish with a bundle, once for each commit that changes the package rows.
- The development agent would revisit (a) when attestations are served (R-NPM-027), because then a half-published version is visible to `npm audit signatures`; (c) would be the answer.

**Applied in the spec:** R-NPM-007 steps 5 and 6. Code: `internal/formats/npm/{hooks.go,publish.go}`.

### Q-NPM-23 · Dist-tag decisions, the latest guard setting and what `warn` stores

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-016 puts the latest rule and the latest guard in the transaction of the write, and R-NPM-007 says the stored manifest stays the request's. Two
statements need an owner: who computes the tags, and what is stored in `warn` mode (the configuration description said the tarball's values).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The store computes | SQL compares versions | Next to the data | SemVer in SQL, or a second implementation of the order |
| (b) The format computes | `tagAfterPublish` and `tagsAfterRemoval` use `semver` on the tags read under the package row lock; the store writes the map | One order, tested as a table | The format reads the tags (`Store.Tags`) before it writes them |

**Choice:** (b). `warn` accepts the publish, records `npm.publish.manifest_mismatch` and stores the request's manifest, as R-NPM-007 says; the
description of `npm.publish.manifest_consistency` is corrected. `npm.latestGuard` is on for every repository: the repository document has no
format section yet, so the setting of R-NPM-016 cannot be written, and a published version never moves `latest` backwards. *Update:* the format section exists (Q-NPM-59), and the guard is a setting of local repositories, on by default.

**Rationale:**
- The guard exists to stop a maintenance release from becoming `latest`; leaving it on until the setting exists errs towards the safe side, and the
  rows' `LatestKept` flag is in the audit event, so the day the setting exists nothing changes for existing data.
- Storing the tarball's values in `warn` would change what the document lists against what the publisher sent.
- The development agent would revisit it when a format section of the repository document is built (not planned). It is built (Q-NPM-59).

**Applied in the spec:** R-NPM-016 (the guard is always on until the setting exists), R-NPM-007 (the description of `warn`). Code: `internal/formats/npm/tags.go`.

### Q-NPM-24 · What an npm repository takes through `/files/` and what `Inspect` answers

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

An item that reaches an npm repository through the raw view would be a file no document lists, at a path R-NPM-008 cannot protect. Separately, the
conformance kit asks `Inspect` for 413 or 422 and the core's `untrusted` limits (10,000 entries, 64 MiB read into memory) are lower than npm's
publish limits (100,000 entries, 2 GiB unpacked).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Accept raw uploads | The hook ignores an item that comes without a publish | Nothing to build | A tarball can bypass every rule of R-NPM-007 and R-NPM-008 |
| (b) Refuse them | `OnCommit` of an upload without the publish's payload is 400 `npm_bad_publish` until the raw deploy of R-NPM-036 is built | R-NPM-008 holds without exception | `/files/` cannot add to an npm repository |
| (c) Inspect with the publish limits | One limit set | One set | Fails the kit's crafted inputs, and a caller of `Inspect` gets 2 GiB |

**Choice:** (b), revisited with R-NPM-036 (Q-NPM-96): a tarball deployed through `/files/` is a publish and reaches `OnCommit` with the
publish's payload; (b) holds for every other road. `Inspect` uses the limits of the inspection (`untrusted`, tightened by the descriptor: 1 MiB `package.json`, depth 64, ratio 100:1) and answers 422
`content_refused` where the publish answers 400 `npm_bad_publish` and 413 where a bound is crossed. A publish validates with `npm.publish.*`, which are the format's own.

**Rationale:** R-NPM-007 states 400 for a malformed or ambiguous archive, so the publish keeps it; `Inspect` is the contract's path for content that is not a publish, which the kit
holds to 413 or 422. Since [architecture.md](../architecture.md) Q-ARCH-223 the generic layer refuses a deploy through
`/files/`, file or folder, with `409` before the body is read, except the deploy of a tarball that R-NPM-036 hands to the format; the
refusal of `OnCommit` stays for any other road that commits an upload without a publish.

**Applied in the spec:** R-NPM-007 (a note after the processing steps), R-NPM-036. Code: `internal/formats/npm/{hooks.go,publish.go,format.go}`.

### Q-NPM-25 · The shape of refusals, audit outcomes and metric labels

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Four statements of the page cannot be built as written: R-NPM-001 and R-NPM-043 want 501 for a `POST`, and the error model has no 501; R-NPM-007 and R-NPM-044 name
the outcome `retry_acknowledged`, and an audit outcome is `success`, `failure` or `denied`; R-NPM-044 names a metric label `repository`, and
R-OPS-007 allows `repo`; R-NPM-005 names the log fields `npm-command` and `npm-session`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Bend the platform | A fourth audit outcome, the label `repository`, a free status in errors | Matches the text | Changes the audit table, the label list and the error kinds for one format |
| (b) Fit the page to the platform | A new error kind `NotImplemented` (501); outcome `success` with the reason `retry_acknowledged`; the label `repo`; the log fields as named | The platform's rules stay | The page is corrected in three places |

**Choice:** (b). `errs.NotImplemented` is the only addition to the error model. The unimplemented endpoints share one matcher, so each family answers GET, PUT and DELETE with 404 and POST with 501
by four routes instead of a route per path; a 404 carries `not_found`, a 501 `npm_not_implemented`. The audit event of the acknowledged retry is `npm.publish` with outcome `success` and
reason `retry_acknowledged`. The metric label is `repo`, capped by the repository limit of the metrics section.

**Rationale:** The statuses and names clients see do not change. The label limiter (`CappedLabels`) has no component that feeds it the repository keys yet, so every `repo` value is `_other` today;
the format asks the limiter and is correct once it is fed.

**Applied in the spec:** R-NPM-005 (501 stands for the not-implemented kind), R-NPM-007 step 4, R-NPM-044 (outcome, label). Code: `internal/errs`, `internal/audit/events_npm.go`, `internal/formats/npm/{routes.go,bind.go}`.

### Q-NPM-26 · How a package document is rendered, cached and validated

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NPM-10 fixed where documents are cached (per replica, in process, under keys every replica reads from PostgreSQL). Left open was what the cached bytes are: R-NPM-010
puts absolute `dist.tarball` links into the document, and the response base URL differs per endpoint and host (R-EP-003). The rendition cache of the core keys by base URL, endpoint and exposure
fingerprint already ([architecture.md](../architecture.md) R-ARCH-018, `formats.RenditionKey`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Cache the rendered bytes with their links | The key holds the base URL, the endpoint and the exposure fingerprint; the bytes hold the absolute links | A hit is a copy of bytes; the validator and the key are the same tuple (R-NPM-013); nothing is rewritten per request | One entry per base URL and endpoint of a package revision |
| (b) Cache the bytes with a placeholder for the registry URL and substitute at serve time | The key has no base URL | One entry for all base URLs | A second pass over megabytes on every hit; a placeholder can collide with package content; cached bytes are not the served bytes |
| (c) Render on every request | No rendition cache for npm | No cache state | 40 to 60 ms per request for 1,000 versions against 3 ms; the load of Yarn 2+, which revalidates documents on every install, falls on the renderer |

**Choice:** (a). Rendering is a pure function of one snapshot: the revision, the tags, the versions and the README of the version `latest` points to are read in one statement
(`NPMLocalDocument`), because an entry keyed by a revision must hold the rows of that revision. Each request reads `packages.rev_seq` (one indexed lookup), derives the ETag from it without
rendering, answers `304` on a match, and otherwise takes the rendering from the cache or renders and stores it. When the rows read are newer than the lookup, the rendering is keyed and
validated by the revision of its own rows. The cache holds the identity form; the gzip form is made from it once and cached under the encoding. An entry starts with the
`time.modified` of its rows (8 bytes), so `Last-Modified` costs no query on a hit. A document above an eighth of `cache.rendition_bytes` is rendered per request, as the core's cache rule says.
`GET {name}?write=true` is read from PostgreSQL in the request and never cached; it carries `Cache-Control: no-store` and no ETag, because a client that writes needs the revision of the
moment and must not revalidate it.

**Rationale:** (a) keeps the one tuple of R-NPM-013 for the validator and the key, and the links in the bytes are those the base URL of the request produced. Measured on the development machine:
rendering 1,000 versions of 2.7 MiB takes 21 ms (benchmark `BenchmarkR_NPM_010_RenderThousandVersions`); over the integration stack a miss takes 37 to 62 ms, a hit 3 ms, a `304` less than that.
The development agent would revisit this if the reference load test (R-HA-050) shows memory of the rendition cache as the limit, since every base URL and endpoint multiplies the entries of a hot package.

**Applied in the spec:** R-NPM-009 (the write-read has no validator), R-NPM-010 (one snapshot), R-NPM-013 (the cached bytes hold the links; the key holds the base URL; the gzip form shares the validator).
Code: `internal/formats/npm/{handlers_document.go,document/}`, `internal/formatdata/npm/read.go`.

### Q-NPM-27 · How an unpublish removes a version

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-017 deletes each removed version "through storage.md R-STOR-018" and tombstones it; R-NPM-008 wants the tombstone to outlive the version and its items; a raw delete of a tarball
through `/files/` must unpublish "the same way" (`OnItemsRemoved`). The format contract had no way for a format's route to remove items, and the item store removes in a transaction of its own.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The route removes the files through the package writer, in its transaction; `OnItemsRemoved` does the rest | New `PackageWriter.DeleteItems`; the item store removes the files in the caller's transaction and calls the hook there | One transaction holds the ownership check, the revision compare, the removal of the files, the tombstone, the tags and the audit event; a raw delete takes the same road | One more method in the contract (`internal/formats`, `internal/formathost`, the kit) and one in the item store |
| (b) The route tombstones and deletes the version row; the files stay stored | Only `Tombstone` and `TrashOrDeleteVersion` | No contract change | The bytes of every unpublished version stay in the object store and in `/files/` listings; R-STOR-018 is not met; storage usage never falls |
| (c) The route calls the item store's own delete first | `Items.Delete` in its transaction, then the format's | No contract change | Two transactions: the ownership check and the revision compare are not atomic with the removal, and a hook that locks the package row waits for the route's lock |

**Choice:** (a). `PackageWriter.DeleteItems(repo, paths...)` removes the files permanently (folders go with their subtree, empty implicit folders above them are cleaned) as the actor of the
request, and `OnItemsRemoved` runs for them in the same transaction with a writer bound to no request. For npm, the removal of a tarball is the unpublish of its version: tags are recomputed
without it (R-NPM-016), the tombstone is written with the integrity of the version row, the version row is deleted (trashed when the reason is `trash`, P1) and `rev_seq` is raised once, with
the audit event and the journal entry of R-NPM-047. The removal of a bundle alone raises the revision and removes no version. A version that is stored and not in the document (its
tombstone set by a replay) loses its row and keeps its tombstone (R-NPM-047). A removal that no principal asked for records the nil UUID as the actor of the tombstone,
because the column is a non-null UUID; the journal entry then carries it as `actorId`. A route that removed all files of a version but found the version still live, because the files were not
there, removes the version all the same.

**Rationale:** (a) is the only option in which the rule of R-NPM-017 "ownership and the current `{rev}` inside the write transaction" and the rule of R-NPM-008 "the tombstone is written with the
removal" hold together, and it gives `/files/` the road for free. The item store's hook already ran inside the removal transaction, so the hook of a format needed no new place to run. The
contract is not frozen before the end of M3 (Q-ARCH-213), so the method was added to every implementation of the writer in the same change. Ownership for a raw delete is the generic layer's
(a coordinate with a package name is checked there); the hook decides none.
The development agent would revisit this if a second format needs to remove items outside a package it owns, or when the trash can (R-STOR-022) lands and restores need the path of the removal.

**Applied in the spec:** R-NPM-017 (the removal is one transaction), R-NPM-008, [architecture.md](../architecture.md) R-ARCH-009 (the writer's method). Code: `internal/items/delete.go`
(`RemoveIn`), `internal/formathost/writer.go`, `internal/formats/hooks.go`, `internal/formats/formattest/store.go`, `internal/formats/npm/{handlers_unpublish.go,hooks_remove.go}`.

### Q-NPM-28 · The tarball response and the serve-time check

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-013 asks tarballs for the strong ETag `"sha256:<hex>"` and `Cache-Control: max-age=31536000, immutable`, `public` only if the anonymous principal may read the package. R-STOR-012 fixes
the ETag of every stored file at `"<sha256 hex>"` and the core sets `Cache-Control: no-cache` (`private, no-cache` for an authenticated request). R-NPM-015 has the tarball route and `/files/`
refuse tombstoned and withheld versions.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep the core's ETag; set `private, max-age=31536000, immutable` on the status line | The format wraps the response writer and sets Cache-Control for 200, 206 and 304 | One validator on `/files/` and on the npm route (the acceptance criterion of R-NPM-015 wants the same ETag on both); clients keep a tarball a year without a request | The format overrides a header of the core's serving |
| (b) Rewrite the ETag to `"sha256:<hex>"` | As the page says | Matches the page | Two validators for one file; the core's conditional handling compares the other form |
| (c) Keep both headers of the core | Nothing set | No override | Every install revalidates every tarball |
| (d) `public` when the anonymous principal may read | A decision per response for the anonymous subject | Shared caches may keep public packages | The host has no call for another subject's decision; a policy change would not reach a cache that holds the response |

**Choice:** (a), always `private`. The ETag stays `"<sha256 hex>"`, which is strong and the same on every route and replica. `ServeCheck` reads the tombstone through the data port (one indexed
lookup per served file, no state in the replica) and answers the 404 of a missing resource for the tarball and the bundle of a tombstoned version. It runs for local repositories only; the
remote class adds its own marks.

**Rationale:** Immutability under a number is the property clients and proxies can use; `private` keeps a shared cache from handing a file to a caller the policies exclude. (d) would need a
decision that nothing outside the decision point should make.
The development agent would revisit `public` if the host gains a way to ask what the anonymous principal may read.

**Applied in the spec:** R-NPM-013 (the tarball bullet), R-NPM-015, R-NPM-047. Code: `internal/formats/npm/{handlers_tarball.go,servecheck.go}`.

### Q-NPM-29 · Dist-tag writes and the identity endpoints

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-016 and R-NPM-019 leave open what a tag write that changes nothing does, what the body is, and who counts as authenticated for `ping`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A write that changes nothing writes nothing | A tag already at the version answers 200, raises no revision, writes no audit event | `rev_seq` and the validator move only with a change; a retry is harmless | A caller cannot use a tag write to force a new validator |
| (b) Every write raises the revision | | Simple | A retried `npm dist-tag add` invalidates every cached document and writes an audit event for nothing |

**Choice:** (a). The body is a JSON string holding a canonical version (400 `npm_invalid_version` otherwise); the tag follows `semver.ValidateTag` (400 `npm_invalid_tag`); the version must be one
the document holds (400 `npm_invalid_tag`); the answer is `{"ok": true}`. The ownership question is asked under the package row lock with the action `deploy` and `firstVersion=false`, before the
version is looked up, so a caller who does not own the name gets 403 whatever the body says. A write never creates a package: an unknown name is 404 before the transaction takes any lock.
`ping` and `whoami` need an identity: an anonymous request, and one whose token the authentication stage no longer accepts (it is anonymous to the chain), get 401 with the challenge of R-NPM-004,
also on a repository that anonymous callers may read. Both answer `Cache-Control: no-store`, and `ping` ignores its query.

**Rationale:** R-NPM-019 names the "authenticated subject" for both endpoints and the acceptance criterion needs `npm ping` to fail after a revocation on every replica; an endpoint that answers
200 to the anonymous subject could not.
The development agent would revisit this if a client is found that pings an anonymously readable registry without credentials and treats a 401 as a failure.

**Applied in the spec:** R-NPM-016 (a write that changes nothing), R-NPM-019 (anonymous callers). Code: `internal/formats/npm/{handlers_disttags.go,handlers_identity.go}`.

### Q-NPM-30 · The rules of the unpublish requests

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-009 and R-NPM-017 define the stale-revision rule and the three requests; the details that decide behavior under retries and replays are open.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decide on the document's versions under the lock | The baseline of a `PUT` is the versions the document holds (not trashed, not tombstoned), read under the package row lock; the revision is compared only when something would be removed | A stale retry that removes nothing is a 200 on every replica; a withheld version (stored and tombstoned) is never removed by a client's `PUT`, which does not list it | Two reads under the lock |
| (b) Decide on the stored versions | The baseline is every version row | One read | A client's `PUT` would remove a withheld version it never saw; an administrator's confirmation (R-NPM-047) would be an accident |
| (c) Compare the revision first | Stale means 409 | Simple | The retry of a request whose answer was lost fails (R-NPM-009) |

**Choice:** (a). In detail: the body is read as a stream and only the keys of `versions` are kept (a document of 1,000 versions is megabytes; 128 MiB and 100,000 versions bound it, 413 beyond, [Q-NPM-139](#q-npm-139--what-npm-reads-of-a-foreign-document-is-counted)); a body without a
`versions` object, a duplicate `versions` member, a version named twice ([Q-NPM-137](#q-npm-137--an-unpublish-is-decided-before-its-body-is-read-and-names-a-version-once)) or one the document does not hold is 400 `npm_bad_publish`; the answer is `{"ok": true, "rev": "<current rev>"}`, the new one after a
removal. `DELETE {name}/-/{file}.tgz/-rev/{rev}` compares no revision, because it changes nothing: 200 when the version is not in the document, 400 `npm_bad_publish` when it is. A package that
has no row is 404 and none is created. The package row stays after the last version, so `rev_seq` never decreases.

**Rationale:** (a) is what makes the retry rule of R-NPM-009 true on any replica, and it keeps the replay's withholding (R-NPM-047) from being undone by an ordinary client.
The development agent would revisit the 400 for a still-published version if a client is found that sends the tarball `DELETE` before the document `PUT`.

**Applied in the spec:** R-NPM-009, R-NPM-017 (the answers). Code: `internal/formats/npm/handlers_unpublish.go`.

### Q-NPM-31 · What the documents derive from the rows

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-010 lists the members of the full document and where they come from; a few derivations are not spelled out.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Derive from the rows, in a fixed order, without per-version READMEs | `versions` and `time` in SemVer order; `deprecated` from the column; `readme` of the version `latest` points to (the manifest's, else the tarball's) and no `readme` in any version object; `maintainers` from the `_npmUser` of the versions present, by name; `time.created` from `packages.created_at` | The bytes depend on the rows alone, so every replica renders the same document; 1,000 versions do not carry up to 64 MiB of READMEs | A client that reads `versions[v].readme` finds none (the public registry strips it as well) |
| (b) Keep what the stored manifests hold | Publish order, READMEs as published | No derivation | The bytes depend on the order of the rows and on what each client sent |

**Choice:** (a). The abbreviated document has the members of R-NPM-011 and `dist` complete; the single-version document is the entry of the full document of the same revision, found by a
canonical number or by a dist-tag (a tag is never a valid version, so the two cannot be mistaken); an unknown reference is 404. A version whose `deprecated` column is empty has no `deprecated`
member, whatever the stored manifest says.

**Rationale:** Equal bytes on every replica are what lets the ETag be a function of the inputs (R-NPM-013).
The development agent would revisit the README rule if a client is found that reads it from the version objects.

**Applied in the spec:** R-NPM-010, R-NPM-011, R-NPM-014. Code: `internal/formats/npm/document/`.

### Q-NPM-32 · Where the stale-copy rule and the newer-entry rule are decided

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-024 wants the stored document and its records to describe one document whichever of two fills commits last. The engine reads the entry before the fetch, so a first fill that a concurrent fill overtook has seen no entry, and the entry lock alone does not serialize the records.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In the engine's upsert, the format is told | The core compares `fetched_at`, the format receives `Replaces` | The core owns the comparison | A fill that saw no entry never learns that one appeared |
| (b) In the data port, after the lock of `npm_remote_packages` | `ApplyFill` locks the package record, reads the cache entry as it is now, and reports `Superseded` (the stored entry was fetched later) or `Stale` (older `time.modified`); `OnFill` keeps the stored document for both (the order of the two rules: Q-NPM-57) | Decides on what is stored at that moment, in the fill transaction, with the same comparison as the upsert | The format repeats the core's `fetched_at` comparison; the engine renews the entry that exists instead of trusting `Replaces` |

**Choice:** (b). `FillEvent` gains `FetchedAt`; the engine renews the stored entry whenever the format keeps it and a row exists to renew.

**Rationale:**
- The two-replica test with Valkey stopped, in both orders, failed under (a): 7 versions listed, 1 unlisted and an `npm.remote.version_removed` event, because the older answer overtook a first fill.
- Revisit if the core takes over the comparison for formats that record per-document facts.

**Applied in the spec:** R-NPM-024 (the two-replica criteria hold in both orders). Code: `internal/formatdata/npm/remote.go`, `internal/proxy/metadata.go`.

### Q-NPM-33 · How tarballs meet the removal marks and the currency of the document

Status: **Decided by the development agent**, since the owner's [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted) for `serveRemovedVersions: false` only: with the default `true` the serve check of a remote refuses nothing, and the gate asks nothing for a cached tarball.

R-NPM-025 and R-NPM-026 apply the marks on every road to a stored tarball: the npm route, `/files/`, the cache view and the tiers of a virtual repository (Q-NPM-13).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Only the npm route | The handler checks the marks | Simple | `/files/` and virtual tiers serve withdrawn versions |
| (b) `ServeCheck` for the stored marks, an artifact gate of the remote adapter for the roads that may ask the upstream | `ServeCheck` reads `TarballFacts` (one statement) and refuses an unlisted version or a gone package unless `serveRemovedVersions`; `BeforeArtifact` first revalidates a document that is not current (expired, or validated before the last restore) in one flight, and returns the announced digests | Every road applies the marks; only roads that may ask the upstream do | Two entry points into one rule |

**Choice:** (b). The gate also runs for the cached tier of a remote member of a virtual repository. When the upstream cannot be asked and the version has a record, the stored marks decide.

**Rationale:**
- The marks are PostgreSQL state, so a loss of Valkey's data changes nothing (INV-3).
- Revisit when a second format needs a gate: the interface then moves into the contract proper.

**Applied in the spec:** R-NPM-025, R-NPM-026. Code: `internal/formats/npm/remote.go`, `servecheck.go`, `internal/formathost/remote.go`.

### Q-NPM-34 · Tarball addresses of merged documents

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-025 and R-REPO-043 put every `dist.tarball` on the serving repository's registry URL. The merged-metadata cache is shared by callers who reach a virtual repository through different hosts.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Merge with the serving URL | A cache entry per base URL | No rewrite after the merge | The key multiplies by endpoints; a host can leak between callers |
| (b) Merge with a neutral address, rewrite after the cache | Local members render with `urn:quader:npm-tarball:`, the merge keeps each member's entry, the handler rewrites every address from the request's base URL | One cached merge for every endpoint; no host in cached bytes | A rewrite per rendering, itself cached by the rendition cache |

**Choice:** (b). The rendition key and the ETag carry the merge fingerprint, the base URL, the endpoint and the exposure fingerprint; the synthetic `_rev` is `1-` and 32 hex characters of the fingerprint.

**Rationale:**
- Revisit if the rewrite shows in the render histogram.

**Applied in the spec:** R-NPM-025, R-NPM-030, R-NPM-013. Code: `internal/formats/npm/virtual.go`, `handlers_remote.go`, `handlers_virtual.go`.

### Q-NPM-35 · serveRemovedVersions and the document (D-16), and where the setting is read

Status: **Superseded in part** by the owner's [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted): with `serveRemovedVersions: true`, now the default, the document lists the versions the repository holds, from their rows of `npm_versions` (R-NPM-050), so option (a) no longer holds for `true`; where the setting is read stands. Was: decided by the development agent.

R-NPM-026 says unlisted versions stay served with `true`; Q-NPM-5 stores only the current upstream document, which has no manifest for a dropped version. The repository document has no format section yet (Q-NPM-23).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Tarballs stay served, documents do not list the version | The cached tarball of an unlisted version, and those of a gone package, are served on every route; a document never lists what the current upstream document lacks | Lockfile installs keep working; no second representation | `npm view` does not show the version |
| (b) Keep each unlisted manifest | A second copy in `npm_remote_versions`, merged back | Documents list it | Rejected by Q-NPM-5 |

**Choice:** (a). The npm member of the stored repository document (`npm.serveRemovedVersions`, `npm.latestStrategy`, `npm.distTagStrategy`) is read as it is, with defaults when absent. *Update:* the repository service accepts and validates the member now (Q-NPM-59).

**Rationale:**
- Revisit when the repository document gets a format section: validation and the OpenAPI schema join, the reading stays. They joined (Q-NPM-59).

**Applied in the spec:** R-NPM-026, R-NPM-031. Code: `internal/formats/npm/settings.go`.

### Q-NPM-36 · Writes to remote and virtual repositories

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-NPM-001 answers 405 for a write to a remote repository, R-NPM-029 routes every write through a virtual repository to its deployment target.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Handlers check the class | Every write handler refuses | No dispatcher change | Twelve checks, one forgotten |
| (b) Write routes list `Classes: local`; the dispatcher redirects every write kind | The 405 is the dispatcher's; npm's `WriteError` words it `npm_class_not_writable` for a remote repository; a virtual repository's writes (publish, tag, `-rev`) go to the target | One place, and the route table says it | A write the decision point refuses first is a 403, not a 405 |

**Choice:** (b). A caller without `deploy` on a remote repository gets 403 before the class is looked at (R-AUTHZ-016); a virtual repository without a target is refused by the decision point (403) before the dispatcher could answer `no_deploy_target`.

**Amended 2026-12-12 ([Q-REPO-549](../repositories-and-proxy.md#q-repo-549--every-formats-write-to-a-virtual-repository-without-a-deploy-target-answers-405)):** the decision point's refusal of a virtual repository without a target is itself the 405 `no_deploy_target`, to a caller past the gate.

**Rationale:**
- R-NPM-029 said 405; the decision point decides first (R-AUTHZ-009 rule 5). Written back.
- Revisit if the decision point should let a write reach the class check.

**Applied in the spec:** R-NPM-001, R-NPM-005, R-NPM-029. Code: `routes.go`, `errors.go`, `internal/api/dispatch/dispatcher.go`.

### Q-NPM-37 · Remote refusal and the cache view in the host

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

R-REPO-023 makes a remote repository refuse a name a global claim covers, also when addressed directly; R-REPO-032 serves `<key>~cache` from storage only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) In the engine | The engine asks the routing | One place | The engine learns claims |
| (b) In `Host.Authorize` for reads of a remote repository, and in the dispatcher for the address | `Authorize` asks `RemoteRefused` and answers the 404 of a missing resource; the dispatcher strips `~cache`, requires a remote repository and sets `Request.CacheView` | Before any cache lookup; the engine stays free of claims | A format that skips Authorize skips the refusal |

**Choice:** (b). The cache view is the remote repository itself, marked; its tarball addresses name `<key>~cache`.

**Rationale:**
- Revisit when a second remote format exists.

**Applied in the spec:** R-NPM-033, R-REPO-032, R-REPO-043. Code: `internal/formathost/host.go`, `internal/api/dispatch/dispatcher.go`.

### Q-NPM-38 · Where a document is filtered

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-048 filters a document after the merge of a virtual repository and the rewrite of a remote document, and the exposure
adapter of R-EP-018 filters bytes (`filterDocument`). A local document is rendered from rows (Q-NPM-26), and its rendition is cached
under a key that holds the endpoint and the exposure fingerprint already.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Rows for local documents, bytes for merged and rewritten ones, one decision | `exposeRows` filters the rows between the read and the rendering; `filterDocument` filters the bytes of the other classes; both call `exposedVersions` and `exposedTags` | The local renderer stays the one place that writes `time`, `maintainers` and the top-level fields, so a filtered and an unfiltered local document follow the same rules; the README of the moved `latest` can come from its rows; no second parse of a local document | Two applications of the rule (a unit test renders the rows both ways and compares) |
| (b) Bytes for every class | Render, then `filterDocument` | One application | Parses and re-encodes every local miss on a rules endpoint; the top-level fields of a moved `latest` can only come from what the rendered version object carries |
| (c) Rows everywhere | Merge and rewrite produce rows | One application | Merged and rewritten documents are bytes by design (D-8, Q-NPM-5); the remote and virtual classes would need a second representation |

**Choice:** (a). `filterDocument` filters the package document and the single-version document of a version; the dist-tag map and the
version a tag names are read from the filtered package document, because only it knows where `latest` moved; any other path is refused
with an internal error rather than served unfiltered. A single-version request for a hidden version is answered before any lookup; a
tag request on a rules endpoint reads the whole document, filters it and takes the tag's version from the filtered tags.

**Rationale:** (a) keeps one renderer and one decision, and the test that renders the fixture's rows through both paths and compares
the parsed documents holds the two applications together. The development agent would revisit this if the remote or virtual handlers
need a filter of the rows as well (then (c) for them), or if profiling shows the extra parse of (b) is negligible and the README of a
moved `latest` is dropped anyway.

**Applied in the spec:** R-NPM-048 ("Where", "Other documents"). Code: `exposeRows`, `filterDocument`, `exposedVersions`,
`exposedTags` in [exposure.go](../../../internal/formats/npm/exposure.go); the marked blocks of the document, dist-tag and tarball
handlers.

### Q-NPM-39 · The README when the filter moves latest

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-010 takes the README of a package from the version `latest` points to, and the local document reads it from the column
of that one version only (Q-NPM-31: no README per version). When the filter moves `latest` to another version, the row holds the
README of a version the endpoint may hide; a merged or rewritten document carries one top-level README only.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The README the new `latest`'s entry carries, else none | The README of the former `latest` is never shown; a local document shows one only when the moved `latest`'s manifest has one | Nothing of a hidden version is shown; no new query; one rule for every class | `npm view` on the endpoint shows no README until the stored `latest` is exposed again |
| (b) Read the README of the new `latest` from its row | An indexed lookup of one column when the filter moved `latest` | The README is the right one for local documents | A query and a store method for a cosmetic field; remote and virtual documents still have none for the moved `latest` |
| (c) Keep the former `latest`'s README | Nothing changes | Simplest | Shows the text of a version the rules hide, which is exactly what exposure exists to prevent |

**Choice:** (a). The same holds for every top-level field of R-NPM-010: a field the moved `latest` lacks is removed.

**Rationale:** The README is presentation, never what an install reads; (c) leaks and (b) buys presentation with a query on the hot
path. The development agent would revisit this if customers rely on the README of an endpoint in a registry browser, then (b) for
local documents.

**Applied in the spec:** R-NPM-048 ("Top-level fields"). Code: `exposeRows` clears the row's README when `latest` moved;
`filterPackageDocument` replaces or removes the fields.

### Q-NPM-40 · How the filter reads a document it did not render

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `filterDocument` runs on merged and rewritten documents whose bytes come from an upstream. JSON allows a member twice, and npm
clients parse with `JSON.parse`, which takes the last value; upstream documents carry members Quader does not render (`users`,
`contributors`), `time` entries of unpublished versions and an `unpublished` record, and may lack `latest` or carry a tag that is not a
string.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Read like the client, filter what names versions, keep the rest | A repeated member counts with its last value at the place of its first; `versions`, `time` (all keys except `created` and `modified` are versions) and `dist-tags` are filtered; a tag whose value is no string is dropped; a missing `latest` is computed; members the filter does not know stay | No duplicate can carry an unfiltered copy past the filter; nothing a client installs from is dropped | A member the filter does not know is passed on as it came |
| (b) Refuse a document with a duplicate member | 500 for such a document | Strict | A remote's document becomes unservable on a rules endpoint for a JSON detail the client accepts |
| (c) Decode into a generic tree and re-encode | One decoder | Simple | Member order and number formatting change; the bytes of a 30 MB document are held twice as a tree (D-8) |

**Choice:** (a).

**Rationale:** The filter must see the document the client will see; `JSON.parse` semantics make that true for duplicates. Unknown
members are package-level, not version-level, in every document form of the registry API; the development agent would revisit this
when an upstream is found whose package-level member names versions, which would then be filtered too.

**Applied in the spec:** R-NPM-048 ("Dist-tags"). Code: `readMembers`, `filterPackageDocument` in
[exposure.go](../../../internal/formats/npm/exposure.go).

### Q-NPM-41 · Where the test upstream gets its packages

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

The counting test upstream (R-NPM-045) must serve at least 600 packages for exit criterion E2.2
(a reference lockfile of at least 500), scoped and unscoped names, prereleases, dist-tags, a few
documents with a thousand versions (the P-4 sizes), and the provenance shapes of R-NPM-027. The
same bytes must come out of every run, because the lockfile pins their integrity values.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Real packages | Download the packages named by a lockfile into a cache and serve them | Real shapes everywhere | Needs the network in CI or a large committed cache; install scripts and licences of third parties; the public registry changes, so the bytes and the lockfile drift |
| (b) Fully synthetic | Generate every document and tarball | Offline, small, deterministic, no install scripts | Cannot fake `_npmUser.trustedPublisher`, `dist.attestations`, `dist.signatures` or a legacy capitalised name faithfully |
| (c) Synthetic corpus plus a small recorded set | The corpus of (b) for scale, 700 packages from a seeded generator; five trimmed real documents with their real tarballs (`left-pad`, `JSONStream`, `lodash`, `react`, `sigstore`, 1.4 MB) for the shapes | Offline and byte-stable where scale matters; real shapes where fidelity matters | Two sources to describe; the recorded set is a snapshot taken by hand |

**Choice:** (c). The corpus is Go code (`test/npmstub/corpus`) over a seeded generator whose output
is fixed by its own algorithm, not by the standard library's. Tarballs have sorted entries, fixed
times and owners and stored (uncompressed) gzip blocks, so a toolchain change cannot alter a byte.
Two generations must give identical bytes, and their digest is committed. The recorded set is
written by `npmstub record` from a live registry, by hand only, and is served as recorded except
that every `dist.tarball` points at the stub; published, dropped and integrity-faulted changes apply
to corpus packages only.

**Rationale:**
- E2.2 and the load tests need volume and stability, which only a generated set gives without a
  network. No synthetic package has an install script, so no run executes foreign code.
- Stored gzip blocks make the integrity values independent of the Go version; a generator change
  shows as a digest change in `TestCorpusIsByteStable`, which is the signal to regenerate the lockfile.
- The recorded shapes are few and fixed; five packages cover the trust-policy, provenance, legacy
  name and widely used cases without growing the repository by more than 1.4 MB.
- The development agent would revisit this if a client scenario needs a shape none of the five
  documents has, or if the recorded snapshot ages so that a client rejects it.

**Applied in the spec:** R-NPM-045 (the stub's data and its acceptance criterion).

### Q-NPM-42 · How the test upstream is reached and controlled

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Go integration tests run the stub in the test process; the e2e suite runs it as one pod; a
person can run it as a container. All of them need the counters, the failure switches and a way to
offer or drop a version at run time, and the owner requires every listener to be TLS.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Plain HTTP in tests, TLS in the container | The library listens on plain HTTP for in-process tests | Least setup in tests | Two code paths; the in-process tests would not exercise Quader's upstream TLS verification, and the owner's rule is not met by the test tooling |
| (b) TLS always; the control API on the same listener below `/-/stub/`, behind a bearer token | One listener; the library has no plain-HTTP start function; without a token the API does not exist | One code path; Quader's outbound TLS verification is exercised in every tier; the in-process tests call Go methods and need no token | Control requests share the port with the registry (no package name can start with `/-/stub/`, and they are not counted) |
| (c) A second listener for control | Registry port and control port | The registry port is exactly a registry | A second certificate, port and Service; more to configure in kind |

**Choice:** (b). `Server.Start` refuses a configuration without a certificate and raises the minimum
to TLS 1.2; the container refuses to start without `-tls-cert`/`-tls-key` or `-self-signed`, reads
the certificate again when its files change (a rotation needs no restart), and enables the control
API only when a token file is given. Counters are kept per method, escaped path, conditionality and
credential scheme (never the credential), so `%2f` and `/` spellings of a scoped name stay apart
while `Counts.Documents(name)` adds them.

**Rationale:**
- One path means a test cannot pass in a mode production never uses.
- The counters are in memory in one process, so the kind deployment has one replica; a second
  replica would split the counts and E2.2's "exactly one" could not be read.
- Keeping the control API off by default makes a stub started without a token a plain registry
  that nobody can steer.
- The development agent would revisit this if a scenario needs the registry and its control on
  different network paths (for example to test a NetworkPolicy), which (c) would give.

**Applied in the spec:** R-NPM-045 (TLS-only stub with a control API).

### Q-NPM-43 · Which npm writes the reference lockfile, and how it is kept honest

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

`perf/npm/reference/package-lock.json` is the lockfile exit criterion E2.2 installs three times at
once. A lockfile written by whichever npm a developer has installed would differ per machine, and
the repository pins one Node (`web/.nvmrc`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The host's npm | Run `npm install --package-lock-only` locally | No container | Differs per machine; contradicts one version per tool |
| (b) The npm bundled in the pinned Node image, in a container, against the stub in a container | `tools/versions.env` pins `NODE_BUILD_IMAGE` by digest, with a tag equal to `web/.nvmrc`; a script resolves with `--package-lock-only --ignore-scripts` on a throwaway Docker network and CA; a Go test checks the committed lockfile against the corpus without Node | One writer, pinned once; reproducible on any machine with Docker; offline | Needs Docker for regeneration |
| (c) A separately pinned npm installed into the image | Install an exact npm version at run time | Independent of the Node image's bundled npm | A second pin for the same tool family and a network fetch at generation time |

**Choice:** (b). The script `perf/npm/reference.sh` refuses an image whose Node version differs
from `web/.nvmrc`. `make npm-reference` writes the files, and `TestReferenceLockfileMatchesTheCorpus` (no Docker, no Node) verifies
that the project is the corpus's reference project and that every locked package is in the
corpus with the corpus's integrity and the dev profile's `npm-all` address.

**Rationale:**
- The lockfile has one writer version: the npm of the Node every other tool in the repository uses.
- The `resolved` addresses are those of the dev profile (`https://localhost:8080/api/npm/e2e/npm-all/`),
  produced by the stub's `-public-url`, so the e2e suite installs the file unmodified.
- The Go test makes every `make test` notice a drift between corpus and lockfile.
- **Revised on 2026-12-09** ([Q-ARCH-1107](../architecture.md#q-arch-1107--the-reference-lockfile-is-held-by-a-unit-test-not-by-a-regeneration-in-docker)): the Docker check `make npm-reference-check`,
  which no CI job ran, is gone. What only it showed, a different byte output of another npm, breaks no install.
- The development agent would revisit this if the clients image of the client matrix pins a
  different Node than `web/.nvmrc`, since both then read one key and would have to be split.

**Applied in the spec:** R-NPM-045 (the reference project and its acceptance criterion).

### Q-NPM-44 · How the end-to-end suite gets the eight clients

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-045 needs npm 10 to 12, pnpm 10 to 12, Yarn 4 and Yarn 1 at exact versions, against
the `scatter` profile in the dev cluster, with the base URL and the TLS behavior of the setup
snippets (R-NPM-041): `https://localhost:<port>` verified against the dev CA.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One pinned image, clients in cluster pods behind a forwarder | `test/e2e/clients/package.json` holds one npm alias per row, `package-lock.json` the integrity; the image has a wrapper per row and a TCP forwarder on `127.0.0.1:<base port>` that relays to the edge or one `web` pod; the dev CA is mounted | Exact, locked versions on any host and in CI; the snippets run verbatim and the certificate is verified for `localhost`; a client can be pinned to one replica; nothing is installed on the host | An image to build and load into kind; the clients do not run on the host's network stack |
| (b) Clients on the host | Install the eight clients on the developer's machine or the runner and call the edge on `localhost:8080` | No image, no forwarder | Eight installs per machine, drift between laptops and CI, a second place for the pins; no way to pin a client to one replica |
| (c) Fetch at run time | Corepack, `npx` or the clients' own self-update download the version when a test starts | Nothing to build | Downloads during the test (network, supply chain, flakiness), versions not locked by integrity, the scheduled raise of the pins has no file to change |

**Choice:** (a).

**Rationale:** The matrix is only meaningful when every row is the version the rule names, and when a
change to one pin is visible as a diff of one file. (a) is the only option where the version, its
integrity and the network path are fixed before the test starts; the forwarder keeps the setup
snippets byte for byte what a user pastes. The development agent would revisit this if kind's node
network ever makes the forwarder a bottleneck for the install loops of the drain run (R-HA-059), or
if a client gains a certificate rule that `NODE_EXTRA_CA_CERTS` does not reach.

**Applied in the spec:** R-NPM-045 (where the pins live).

### Q-NPM-45 · The Node.js the clients run on

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: npm, pnpm 10, pnpm 11, Yarn 4 and Yarn 1 run on Node.js; pnpm 12 ships a native binary.
Verified on 2026-10-30 from the packages' `engines`: npm 10.9.9 `^18.17.0 || >=20.5.0`, npm 11.21.1
`^20.17.0 || >=22.9.0`, npm 12.2.1 `^22.22.2 || ^24.15.0 || >=26.0.0`, pnpm 10.34.9 `>=18.12`,
pnpm 11.28.9 `>=22.13`, pnpm 12.16.1 `>=18`, Yarn 4.18.1 `>=18.12.0`, Yarn 1.22.22 `>=4.0.0`. The
repository's Node.js is 26.14.0 (`web/.nvmrc`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One Node.js, the repository's | One image `FROM node:<web/.nvmrc>-trixie-slim`, pinned by digest in `tools/versions.env`; `make versions-check` compares the tag with `web/.nvmrc` | One Node pin for the repository; every `engines` range accepts 26.14.0; one image, one build; the glibc variant most CI images use | A row runs on a Node it was not bundled with (npm 10 normally meets Node 22) |
| (b) The bundled Node per row | Node 22 for npm 10, Node 24 for npm 11, Node 26 for npm 12, and so on | Each npm runs where users run it | Three or more Node pins and images; the version-per-tool rule is broken for Node; the registry-visible behavior of the clients does not depend on the Node minor |
| (c) Alpine variant | As (a) on musl | Smaller image | pnpm 12 would run its musl binary, which is not the one most users run; the image is a test tool whose size does not matter |

**Choice:** (a), the digest-pinned `node:26.14.0-trixie-slim` (Node.js 26 is the active LTS line since
2026-10-28). The image removes the `npm`,
`npx` and `corepack` that come with Node.js, so the only npm in it is the three npm rows.

**Rationale:** No row needs a different Node: all eight `--version` calls ran on 26.14.0 in the
image (verified 2026-12-09), and npm 12 (`^22.22.2 || ^24.15.0 || >=26.0.0`) and pnpm 12 (native,
`>=18`) accept it. The development agent would
revisit this if a scenario fails on a row only on Node 24 and passes on the Node the row is bundled
with; that row then gets its own image tag and its own pin.

**Applied in the spec:** R-NPM-045 (the Node.js of the clients).

### Q-NPM-46 · What marks the run that closes the phase

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the roadmap (M2, E2.1, E2.2, E2.6) and R-NPM-045 reserve three things for "the full run of Test
and Release on the commit that closes the phase": the scenario list and the cold-cache install with Valkey
stopped, the read-only subset against `https://registry.npmjs.org`, and a fuzz run of `Match` and
`Inspect` of at least 30 minutes. The workflow ran on `push` to `main`, on pull requests and on
`workflow_dispatch` without inputs; nothing told a run on the closing commit from any other.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A dispatch input `closing` | `workflow_dispatch` with the boolean input `closing`; the extra legs run only when it is true; the ref of the run is the closing commit | Explicit and chosen by a person; the run is a full run (every job of the workflow runs on a dispatch); no commit or tag convention to keep; the public registry and 30 minutes of fuzzing never run by accident | Someone has to start it; a run on `push` never carries the legs |
| (b) Every push to `main` | The legs run on each push | Nothing to remember | 30 minutes of fuzzing and a dependency on the public registry on every change; the Valkey-stopped leg doubles the e2e time of every change |
| (c) A tag or branch naming the phase | A `phase-*` tag starts the legs | Visible in the history | A second trigger in the workflow, a naming rule, and a tag that must be pushed before the run exists |
| (d) A marker in the commit message | The legs run when the head commit says so | In the history | A commit message that decides what CI runs; squash merges lose it; a pull request run could carry it by accident |

**Choice:** (a). The jobs are `e2e-npm` (its matrix gains the leg `npm-closing`) and `fuzz-npm` (three legs of 30
minutes: `FuzzKitMatch`, `FuzzInspect`, `FuzzMatch`), both in
[release.yml](../../../.github/workflows/release.yml); the legs are the make targets
`make e2e SET=npm-closing` and `make fuzz-npm`. A dispatch does not release (Semantic Release runs on `push`
only), so the closing run is a pure verification of the commit.

**Rationale:** The closing run is a decision about a commit, and a person makes it. The development
agent would revisit this if the owner wants the closing run to start itself when the last work package
of a phase merges; the trigger is then a `workflow_run` or a label, and the legs stay as they are.

**Applied in the spec:** R-NPM-045 (the closing run), roadmap M2 (E2.1, E2.6). Code:
[release.yml](../../../.github/workflows/release.yml), [e2e.sh](../../../deploy/dev/e2e.sh) (sets `npm`, `npm-closing`).

### Q-NPM-47 · Where the matrix puts the snippets and what it adds through the environment

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E2.8 requires the configure step to use the snippets of R-NPM-041 as they are. The clients
need more than the snippets give: a cache directory of their own, no telemetry, Yarn 4's release-age
quarantine (`npmMinimalAgeGate`, which refuses a package published a moment ago), and a place for the
file. The first run showed that pnpm 11 and 12 ignore a credential with an environment variable in a
project `.npmrc` (their warning: "environment variables are not expanded in registry credentials that
come from a project .npmrc"), and that pnpm 10 runs an `npm` from its `PATH` for `whoami`, `view` and the
upload of `publish`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Snippet verbatim at the place its client reads it; everything else through the environment | The matrix renders the template of `SetupTemplates`, writes it to the file the template names (`~/.npmrc` for pnpm), and sets `HOME`, cache directories, `YARN_NPM_MINIMAL_AGE_GATE=0` and the like as environment variables of the command; pnpm 10 gets the npm 11 row as its `npm` | The snippet users paste is what is tested, byte for byte; a client setting that a snippet should carry shows up as a failing scenario, not as a hidden edit | The environment is a second place that configures the clients (small, in one function) |
| (b) Edit the snippets until every client works | Append settings to the files | Fewer environment variables | The matrix would test a configuration no user is told to write |
| (c) Skip the pnpm rows' credential | Run pnpm anonymously | Nothing to place | The repository requires authentication (the realistic case); the row would test nothing |

**Choice:** (a). The pnpm snippet therefore names `~/.npmrc` (`internal/formats/npm/setup.go`, test
`TestR_NPM_041_PnpmCredentialsLiveInTheUserFile`), the clients image has the shim
`test/e2e/clients/shim/npm` that only `bin/pnpm10` puts on its `PATH`, and the scenario of Yarn 4's
publish installs its package directory first because `yarn npm publish` needs the package in the lockfile
of its project.

**Rationale:** (a) keeps the snippet the unit under test. The development agent would revisit the `~/.npmrc`
choice if pnpm accepts an environment variable in a project file again, and the shim if the pnpm 10 row
leaves the rule of R-NPM-045.

**Applied in the spec:** R-NPM-041 (the pnpm line), R-NPM-045 (scenario table).

### Q-NPM-48 · How the suite pins a client to a replica

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: E2.2, E2.3, E2.9 and E2.10 name the replica a client talks to; the scatter profile otherwise
spreads requests. The client pods run the forwarder `fwd` on the base URL's port, so the clients cannot
tell where their bytes go.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A target file in the forwarder | `fwd -target-file /tmp/target`: while the file holds `host:port` the forwarder relays there instead of the edge; the test writes the pod IP of a web replica and empties the file afterwards | No pod restart, no second base URL, the certificate is the replica's (it names `localhost`); one pod serves any replica | Changes the forwarder (a few lines, unit-tested) |
| (b) One pod per replica started by the script | The target is fixed at pod creation | No forwarder change | Pod IPs change whenever the web pods do; the pods would have to be recreated for each test |
| (c) The clients talk to a port-forward on the host | `kubectl port-forward` per replica | No pod changes | The clients run in pods, not on the host |

**Choice:** (a). A scenario a client cannot run is `not applicable`, with the reason in the log line, in the
report (`.out/e2e/npm-<run>.json`) and in [e2e.md](../../developer/e2e.md#the-matrix-and-what-is-not-applicable); no scenario is skipped
for any other reason. While the remote and virtual classes and the exposure adapter did not exist, a scenario
that needed them failed as pending unless an environment switch reported it as such; the switch and its probes
were removed when WP2.5 and WP2.9 merged.

**Rationale:** The matrix is only a gate when a client that cannot run a scenario says so, and nothing else
goes missing quietly. The development agent would revisit (a) if the kind network makes the forwarder the
bottleneck of the drain run (R-HA-059).

**Applied in the spec:** R-NPM-045 (a scenario a row cannot run is reported, never silently skipped).

### Q-NPM-49 · What the P1 scenarios assert, and what the first run changed

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the scenario list has login, audit, search and deprecate, which are P1: their endpoints answer
as R-NPM-043 prescribes. The first run against the built image found four places where the registry or the
page did not match what the clients do:

1. `npm deprecate` waited 70 seconds: the metadata `PUT` of a deprecation answered 501, which npm's fetch
   layer retries for a `PUT` (R-NPM-001 says exactly that).
2. `pnpm audit` (pnpm 10, 11 and 12) retries a 501 answer to its audit `POST` after 10 seconds and again
   after a minute; the premise of R-NPM-001 that a 501 on a `POST` "costs nothing" holds for npm only.
3. `npm owner ls` succeeds (it reads the maintainers of the document), so it cannot be a command that
   "fails within one second" as the criterion of R-NPM-043 says; `npm owner add` is the command that fails.
4. A client that logs in anonymously (pnpm, Yarn 4, Yarn 1) gets the 401 of the authentication gate at a
   repository that requires authentication, where npm, which sends its credential, gets the 404 or 501 of the
   endpoint.
5. Found when the matrix ran through `npm-all`: pnpm 11 and 12 read the package with a plain `GET` and send its
   `_rev` back in `PUT {name}/-rev/{rev}`. On a virtual repository that `_rev` is the merge's synthetic one
   (R-NPM-009: "neither can be written through"), so the write answers 409 `npm_stale_rev`, which the client retries
   for 70 seconds. npm and pnpm 10 (whose unpublish is npm's) use `?write=true`, which returns the deployment
   target's own `_rev` (R-NPM-029). R-NPM-017 and R-NPM-040 say "`pnpm unpublish` behaves like npm" without
   saying through which repository.
6. A virtual repository is read through the members the caller can read (R-AUTHZ-009 rule 2) and accepts only `read`
   and `manage` in a policy: a token that reads a virtual repository and not its members sees an empty merge and
   404, and a policy that grants `deploy` on a virtual repository is refused. The end-to-end fixtures grant
   `read` on the virtual repository and its members, and the write actions on `npm-local`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Fix 1, document 2 to 6 | The deprecating `PUT` answers 404 `not_found`; the scenarios assert the answer each client can produce (404, 501, or the 401 of the gate), and for `pnpm audit` only the 501 it reports; the criterion names `npm owner add`; the unpublish of pnpm 11 and 12 is run against the deployment target (`npm-local`), the others through `npm-all` | The registry follows its own rule where it can; the suite states what clients do | `pnpm audit` keeps its 70 seconds until audit is built (P1) |
| (b) Assert the spec text as written | Every P1 command must fail within seconds without a retry | One rule | Fails on facts about the clients that Quader does not control |
| (c) Skip the P1 scenarios | Not run | Fast | The criteria R-NPM-043 and E2.1 name them |

**Choice:** (a).

**Rationale:** A `PUT` that is not implemented is the 404 the page already prescribes; a 5xx there
cost a user 70 seconds. The client behaviors are facts to record, not to hide. The development agent would
revisit 2 when audit is built (R-NPM-038): the 501 then no longer occurs.

Revisited 2026-10-31, when audit was built: point 2 holds where Quader answers 501, and only there.
Through a forwarding repository pnpm 11 and 12 get the provider's answer and retry nothing. A
repository without a forwarder (a local repository, mode `disabled`, a virtual repository without a
forwarding remote member) still answers 501, which pnpm retries for 70 seconds per request. pnpm 10
asks npm 6's audit endpoints, which answer 501 everywhere, and reports after about 140 seconds
(Q-NPM-65). The choice stays (a); the scenario now asserts the advisories for every row but pnpm 10
and Yarn 1, and the 501 for pnpm 10. Since the owner's decision of 2026-10-31 (Q-NPM-65) the audit
scenario of pnpm 10 is not applicable, as Yarn 1's is, and asserts no 501.

**Applied in the spec:** R-NPM-018 (the answer until it is built), R-NPM-001 (the 501 note), R-NPM-043 (the
criterion). Code: `internal/formats/npm/handlers_deprecate.go`, `TestR_NPM_043_DeprecateIsRefusedWithoutRetries`.
Open, for the owner, until 2026-10-31: pnpm 11 and 12 cannot unpublish through a virtual repository as the design stands (point 5); letting a
`-rev` write through a virtual repository accept the merge's `_rev` would make it work for packages that exist only in the
deployment target, and would need a rule for versions that only a remote member holds (the `PUT` names them, R-NPM-017 answers 400).
Decided by the owner on 2026-10-31 in [Q-NPM-68](#q-npm-68--pnpm-11-and-12-unpublish-at-the-deployment-target-not-through-a-virtual-repository):
point 5 stays documented as it is, pnpm 11 and 12 unpublish at the deployment target, and the question is examined again in M6.

### Q-NPM-50 · A package or version of the install snippet that a client would read as an option

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the client setup of [api-and-ui.md](../api-and-ui.md) R-API-030 puts `package` and `version` into the install snippets
of npm, pnpm and Yarn (R-NPM-041). The shell quoting let a value that starts with `-` through bare, and the package was not
validated as a name: `package=--registry=https://evil.example` gave `npm install --registry=https://evil.example`, a command
a user pastes from Quader's own UI, which a link to the package page can prefill. Quoting does not help by itself: the shell
removes the quotes, and the client still reads `-…` as an option. `name.Parse`, the rule that looks names up, accepts a legacy
name that starts with `-` (only a new name may not, R-NPM-002).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Refuse a `package` or `version` that starts with `-`; validate `package` with the format's name rule; quote a value that starts with `-` | `400 malformed_request` before any snippet is built; the package is normalized by the format's one name rule (R-AUTHZ-005); `shellQuote` never leaves a leading `-` bare | No snippet of Quader ever hands a client an option it did not offer; a value that is no name of the format never reaches a template | A legacy package whose name starts with `-` gets no install snippet |
| (b) Insert `--` before the package in the templates | `npm install -- <package>` | Every legacy name works | npm, pnpm and Yarn treat `--` differently; the templates of R-NPM-041 change for a case that has no known package |
| (c) Quote only | The review's minimum | Small | The client still reads the option |

**Choice:** (a). The `version` has no format rule of its own in the setup (a version, a tag or a range may be asked for), so
only its first character is refused; the package passes the format's `Names.Normalize`, and the normalized name is what the
snippet holds.

**Rationale:** an install command is a command a user runs as written; the server must not be the one that turns a parameter into
an option. The development agent would revisit (b) if a package whose name starts with `-` turns up in a customer's registry.

**Applied in the spec:** [api-and-ui.md](../api-and-ui.md) R-API-030 (the refusals), R-NPM-041. Code:
`internal/api/v1/packages_api.go` (`clientSetup`), `internal/api/v1/setup_snippets.go` (`shellQuote`).

### Q-NPM-53 · The publish body cap is the sum of the limits of its parts

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-007 step 2 capped the body at the base64 form of the tarball limit plus 1 MiB, and Q-NPM-20 said that 768 KiB of metadata plus the base64 form of a 256 KiB provenance bundle (342 KiB) stay below that MiB. The sum is 1,110 KiB. A tarball within about 85 KiB of `max_tarball_size`, published with a full-size bundle and a large manifest, was cut by the body reader and answered 413 although each part was within its own limit.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The slack is derived from the two limits: `DefaultMaxMetadataBytes` plus the base64 form of `maxSigstoreBytes` | The cap is the sum of what the parts may hold | Cannot drift from the limits; the unit test pins the sum | The documented slack is 1,110 KiB, not a round number |
| (b) Lower the metadata budget to about 680 KiB | The round 1 MiB holds | Spec text stays | Refuses manifests with READMEs that Q-NPM-20 chose to accept |
| (c) Raise the slack to a round 2 MiB | Room to spare | Simple | A cap that says nothing about its parts |

**Choice:** (a). `bodySlack` in `internal/formats/npm/publish.go` is the metadata budget plus the base64 form of the bundle limit; the spec sentence of Q-NPM-20 and R-NPM-007 step 2 state 1,110 KiB.

**Rationale:** a cap that is smaller than the sum of its limits refuses valid requests, and one that is larger admits bytes no limit allows. The development agent would revisit the choice if the metadata budget or the bundle limit becomes configurable: the slack then follows the configured values.

**Applied in the spec:** R-NPM-007 step 2, Q-NPM-20 (the bounds).

### Q-NPM-54 · The whole archive has an inflation ratio cap

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the validation pass bounded the inflated bytes by `max_unpacked_size` (2 GiB by default) and the ratio of `package.json` only. A publish of about 2 MiB of compressed zeros made the server inflate and hash 2 GiB, and it could be repeated without limit (S-4).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A cap of 100:1 over all inflated bytes against the compressed bytes consumed, with 8 MiB of slack | The attacker pays 1 MiB of upload for every 100 MiB of inflation, and a small archive is never judged by its ratio | Needs no configuration, `Limits.MaxTotalRatio` lets a caller tighten or lift it, the pass already counts both | A package of more than 100:1 (a large zero-filled file) is refused with 413 |
| (b) 1,000:1 | Admits nearly everything deflate can express | Refuses nothing legitimate | A DEFLATE stream cannot exceed about 1,032:1, so it limits nothing |
| (c) A configuration key | The operator chooses | Flexible | A security limit that an operator can weaken per installation; one more key to document |

**Choice:** (a). The check is in the inflating reader of `internal/formats/npm/tarball`: output bytes against 100 times the compressed bytes the inflater has consumed, plus 8 MiB. The streaming memory test lifts the cap explicitly, because it feeds 64 MiB of zeros.

**Rationale:** the inflater has consumed at least n/1,032 compressed bytes for n output bytes, so the check is sound for every byte it reports. The development agent would revisit the choice when a legitimate package is refused: the answer is a measured default, or a key, not a removal. Revisited on 2026-12-25: the slack is 64 MiB ([Q-NPM-3460](#q-npm-3460--the-allowance-beside-the-ratio-of-a-tarball-is-64-mib)), since 2027-01-01 the one number of every format ([Q-ARCH-219290](../architecture.md#q-arch-219290--an-archive-is-held-to-one-ratio-as-a-whole-whatever-is-done-with-what-it-unpacks-to)).

**Applied in the spec:** R-NPM-007 step 3 (the resource bounds).

### Q-NPM-55 · A link target may not pass through another link

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the link check cleaned a symbolic link target lexically against the entry's folder. `package/sub/l2 -> ..` stays inside the package, and `package/l1 -> sub/l2/../..` cleans to the package folder, but a file system follows `l2` first and ends two levels above it (S-6). A hard link whose name passes through a symbolic link is the same case.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) After the walk, refuse a link whose target passes through a link entry before its last component | Every resolution step is a folder of the archive | No chain can leave the package; a link to a link stays valid | Needs the whole archive, so it runs at the end of the pass |
| (b) Refuse every link | Nothing to check | Simplest | pacote skips link entries anyway, but other extractors and existing packages use them |
| (c) Resolve chains and compare | Exact | Accepts more | A resolver of its own to get wrong |

**Choice:** (a). `walker.linkChains` in `internal/formats/npm/tarball/tarball.go` walks each target component by component against the kinds of the archive's entries. The bookkeeping of the targets counts against `MaxPathBytes`.

**Rationale:** the rule is local to the archive, and a target that passes through a link has no lexical meaning. The development agent would revisit the choice if a real package is refused for a chain of links that stays inside the package.

**Applied in the spec:** R-NPM-007 step 3 (the further archive rules).

### Q-NPM-56 · The ownership rule is asked before the body is read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: a publish was authorized on the name before the body, but the ownership rule of R-AUTHZ-018 ran only in the commit transaction, after the body was spooled, scanned and validated. A caller who holds `deploy` and does not own the name could make the server do that work without end (S-4).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A read-only question to the host before the body: `Host.CheckOwnership`; the commit decides again | A refusal costs no spool; nothing is locked or claimed early | The commit stays the decision that counts; the rule is one function | A second read of the claim rows per publish |
| (b) Take the claim lock before the body | The decision is final early | One question | A lock held while a body streams (R-NPM-046) |
| (c) Rate limit only | The classes of R-API-016 | Nothing to build | A caller within the limit still costs a full validation per request |

**Choice:** (a). The question is asked as a change of the package, not as a claim (`Publish` false): a claim needs a designated owner that only the commit can know, so the early answer never refuses what the commit would allow. `FirstVersion` comes from the live versions read just before.

**Rationale:** the early answer is advisory by construction. The development agent would revisit the choice if the extra read shows in the cost of a publish.

**Applied in the spec:** R-NPM-007 step 1.

### Q-NPM-57 · time.modified orders two documents before the fetch time does

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NPM-32 reported `Superseded` before it looked at `time.modified`. With Valkey stopped, two replicas fill one document; when the upstream answers the older copy with a later response (a lagging edge), that fill has the later `fetched_at` and commits first, and the newer document that was fetched earlier was discarded as superseded. The stored document listed one version fewer than the upstream, and the URL of the missing version was empty. It showed in about one run in four of the two-replica test in the order where the older answer arrives first.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `time.modified` first: older is `Stale`, later replaces the stored document even when the stored entry was fetched later (`Newer`); only equal or unknown `time.modified` is ordered by fetch time (`Superseded`) | The order of the content decides when the content has one | Matches the stale-copy rule's own reason (a lagging edge); the newest document wins in both orders | The format's answer must reach the upsert (Q-REPO-120) |
| (b) Fetch time first, as before | No change | One order everywhere | The newest document can lose to an older one that arrived later |
| (c) Compare the digests of the documents | No clock | Needs no ordering field | A digest has no order |

**Choice:** (a). `ApplyFill` reports `Newer`, `OnFill` answers "replace whatever the fetch time", the engine's upsert follows and records the URL map of that document.

**Rationale:** a stale answer that overtakes a newer one is exactly the case the stale-copy rule exists for; ordering it by fetch time made the rule depend on which response was slow. The development agent would revisit the choice if upstreams that send a `time.modified` that does not grow with their content show up.

**Applied in the spec:** R-NPM-024 (the paragraph on one stored document), Q-NPM-32 (the order of the two rules).

### Q-NPM-58 · The provenance bundle commits with the tarball, in one transaction

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: Q-NPM-22 committed the tarball first and the bundle second, because the item store committed one file per transaction. The tarball's commit made the version visible, and a failure of the bundle's commit left the version published without it and answered 500. R-ARCH-009
says everything one client request writes goes through one transaction, and Q-ARCH-228 gave the item store the means: companion files in the commit of the lead.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Two commits (Q-NPM-22 (a)) | As built | No change | A version without its bundle is visible until a retry, which answers 409 (the bundle is part of the retry facts) |
| (b) The bundle is a companion of the tarball's commit | `formats.Commit.Companions`: one transaction, the tarball's hook first, then the bundle's, which links the item to the version the tarball's hook created | The window is gone; a refused bundle leaves nothing | The bundle's hook runs in the same transaction as the tarball's |
| (c) Bundle first (Q-NPM-22 (b)) | The tarball's commit links it | The version never exists without it | An item at a version's path that no version owns, plantable by a `deploy` holder |

**Choice:** (b). A bundle that cannot be stored (its path holds other content, the version is not live in the transaction) rolls the tarball back with it: no version, no package rows, no claim, no audit event, no `rev_seq`. The writer raises
`rev_seq` once per package per transaction, so a publish with a bundle raises it once (it was twice). A retry whose tarball is identical to the stored one writes nothing, the bundle included, and is decided from the committed facts as before (R-NPM-008).

**Rationale:** it is the choice Q-NPM-22 named as the answer when attestations are served, made earlier because the window was live for `npm publish --provenance`. The development agent would revisit it if the bundle ever has to be read before it is stored (R-NPM-027): the validation would then run
before the commit, outside the transaction, as the tarball's does.

**Applied in the spec:** R-NPM-006, R-NPM-007 steps 5 and 6 and the notes on the implementation; Q-NPM-22 is superseded. Code: `internal/formats/npm/{publish.go,hooks.go}`; tests: `test/integration/npm/provenance_atomic_test.go`.

### Q-NPM-59 · npm's settings are the `npm` member of the repository document, with a schema and four settings

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the repository document had no format member (Q-NPM-23, Q-NPM-35), so `latestGuard` could not be set, and `serveRemovedVersions`, `latestStrategy` and `distTagStrategy` could be set only by writing the row. Q-ARCH-229 and Q-REPO-122 gave every format that member and the validation.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The settings the code reads, now | `latestGuard` (local), `serveRemovedVersions` (remote), `latestStrategy` and `distTagStrategy` (virtual), each with its class in `x-quader-classes` and its default | The schema says what is in effect; nothing is accepted that is ignored (R-REPO-008) | The rest of the spec's `npm` sections (`externalDependencies`, `audit`, trusted publishing) are not settable yet |
| (b) Every setting the spec names | Schema members for features that are not built | One schema | A setting that is accepted and does nothing |
| (c) Leave the member to SQL | — | Nothing to build | The review's finding |

**Choice:** (a). The schema is [settings.schema.json](../../../internal/formats/npm/settings.schema.json); the settings of the features that arrive later join the schema in the change that builds them. A setting that the document leaves out takes its default (guard on, removed versions hidden, `highest-member-latest`, `member-order`).
The format reads its member from the stored document of the request's repository (`settingsOf`), and `npm_remote.sql` reads `serveRemovedVersions` from the same stored member.

**Rationale:** the format reads one stored document and the service validates it, so the two cannot disagree about a value. The development agent would revisit it when a setting must be validated against another repository (the `remotes` of `externalDependencies` must exist): the schema would then be followed by a hook of the format (roadmap M3, validation of remote configuration).

**Applied in the spec:** R-NPM-016, R-NPM-026 and R-NPM-031 (the `Configuration` blocks); Q-NPM-23 and Q-NPM-35 (the revisit condition they name is met). Code: `internal/formats/npm/{settings.go,settings.schema.json}`; tests: `TestR_ARCH_008_NpmSettingsSchemaEqualsTheOpenAPIMember`, `TestR_NPM_016_LatestGuardSetting`, `TestR_NPM_030_TheMergeAppliesTheStrategiesOfTheVirtualRepositoryAndCountsConflicts`.

### Q-NPM-60 · The latest guard is applied by a publish, and only by a publish

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-016 puts the guard on a publish that carries `latest`; a dist-tag write moves `latest` to any live version deliberately ("moving it back after a broken release is legitimate"). With the setting readable, the question is which writes read it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The publish reads it | The handler reads `npm.latestGuard` once and the hook applies it with the tags read under the package row lock | The guard is about an implicit move; the tag write is explicit | The hook has no request, so the value travels in the commit's payload |
| (b) Every write that can move `latest` reads it | The dist-tag handlers as well | One rule | The deliberate move would be refused with the guard on, which R-NPM-016 says it must not be |

**Choice:** (a). The removal rules (`latest` moves to the highest remaining non-pre-release version when its version goes) are not a setting and always apply.

**Rationale:** the setting names what a publish may do. The development agent would revisit it if a client's tag write is found to move `latest` unintentionally (none does).

**Applied in the spec:** R-NPM-016 (the configuration block). Code: `internal/formats/npm/{publish.go,hooks.go}`.

### Q-NPM-61 · The security audit is part of the beta

Status: **Decided by the owner on 2026-10-31.**

Context: R-NPM-038 was P1 and planned for M6; until then the audit endpoints answered 501 (R-NPM-043), and the matrix
asserted that 501. The teams that will use the beta run `npm audit` routinely, in CI and by hand, and an audit that
always fails takes a security signal away from every one of them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Keep R-NPM-038 at P1 (M6) | The beta answers 501 | Smaller M2 | `npm audit` fails for every user of the beta; `pnpm audit` waits 70 seconds first (Q-NPM-49) |
| (b) Raise R-NPM-038 to MVP and build it in phase 3 (M2) | The audit forward of Q-NPM-3 ships with the npm format | The teams keep their audits | M2 grows by one requirement |

**Choice:** (b).

**Rationale:** the owner's decision: the teams use `npm audit` heavily, so it belongs in the beta. The development
agent records no revisit condition; the priority is the owner's.

**Applied in the spec:** R-NPM-038 (priority MVP); [roadmap](../../coverage/roadmap.md) M2 scope and E2.1, M6 without
R-NPM-038; the beta plan's phase 3; the coverage pages regenerated.

### Q-NPM-62 · Which repository forwards an audit, and how it reaches the provider

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-038 names the forwarding member of a virtual repository ("the first remote member in resolution order
whose mode is `forward`") and the permission on it, but not what happens when the caller cannot read that member, nor
where a forward is impossible besides mode `disabled`, nor how the request reaches the provider: the remote engine had
only cached reads and fetches, and the format contract had no call that sends a request outside the cache.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The first enabled forwarding member, whoever asks; `read` on it or the refusal of R-AUTHZ-016. 501 also for the cache view, an offline remote and an endpoint without cache fills or with exposure rules. One contract call, `RemoteFetcher.Exchange`, through the remote's upstream client, outside the cache, without fetch slot or circuit. The routes are `Volatile` reads | One provider per virtual repository, whoever asks; one decision, audited when it refuses; the egress rules, the trust store and the credential policy of the remote apply unchanged | A caller who reads the virtual repository but not its forwarding member gets a refusal instead of an audit |
| (b) The first forwarding member the caller can read, skipped silently | An audit for more callers | The provider depends on who asks; the question needs a non-audited member check the contract does not have |
| (c) The forward through the engine's fetch path (slots and circuit) | One path for all upstream traffic | The provider may be another host than the upstream: its failures would open the upstream's circuit, and a fetch slot would be held while the provider thinks |

**Choice:** (a). The routes `npm.audit.bulk` and `npm.audit.legacy` are of kind `Volatile` with action `read` and every
class: a write kind would send a virtual repository's audit to its deployment target, and a content kind is for bytes Quader
renders or stores. `Classify` says `volatile` for the two paths, so the descriptor of R-NPM-003 is `search`, not `other`:
the kind that is passed through and never cached. On an endpoint with exposure rules the split into forwarded and withheld
names tells which names a remote has fetched, which R-EP-018 hides by removing `Cache-Status` (Q-EP-60), so the audit is
501 there. `Exchange` answers `ErrOffline` for an offline remote and the format answers 501.

**Rationale:** the egress rules and the credential policy are the reason to go through the remote's client at all, and
`Exchange` keeps them without the cache semantics a provider request does not have. Requiring `read` on the forwarding
member follows R-NPM-038's permission line literally and matches the finding that a virtual repository needs `read` on its
members anyway (Q-NPM-49 point 6). The development agent would revisit (a) if installations grant `read` on virtual
repositories without their remote members on purpose; (b) would then need a non-audited member question in the contract.

**Applied in the spec:** R-NPM-038 (the forwarding member, the 501 cases, the forward), R-NPM-003 (the audit row),
R-NPM-048 (exposure rules), [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-038 (the exchange is a
connection of the remote). Code: `internal/formats/remote.go` (`Exchange`, `ErrOffline`), `internal/proxy/exchange.go`,
`internal/formathost/remote.go`, `internal/formats/npm/{routes.go,match.go,format.go,handlers_audit.go}`.

### Q-NPM-63 · How the forwarded set is decided, and how withheld names are counted

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-038 asks for one query for the whole body and names four reasons for the metric. A name can have several
reasons; claims and pin rules are patterns that the routing matches in memory; and an exclude pattern added after a remote
fetched a name leaves its record behind.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One statement decides every fact: the record of the forwarding remote, a package row or tombstone in any npm local repository, a claim of any scope of an npm local repository, a pin rule of the requesting virtual repository. The patterns of the forwarding remote and of the virtual repository refuse as `not_proxied`. One reason per name, in the order `local`, `claimed`, `pinned`, `not_proxied`; the metric is labelled with the forwarding remote | The committed state at the moment of the audit, also on a replica whose routing index lags; `not_proxied` counts exactly the names an opt-in to forward unproxied names would add (the revisit condition of Q-NPM-3) | The claim pattern match exists twice, in the routing index and in SQL |
| (b) The record in SQL, claims and pins from the replica's routing index | One matcher | A contract addition for the index; a claim made on another replica a moment ago is not seen |
| (c) Every reason counted | Complete counts | The counts no longer add up to the withheld names of the notice |

**Choice:** (a). The SQL match relies on npm's name rule: a stored npm pattern holds no escape, because an npm name holds
no backslash (R-NPM-002), so a pattern is an exact name, or a literal and one trailing `*` (nothing after it holds `/`) or
`**` (R-REPO-023). A name that is no npm name is `not_proxied` without a query.

**Rationale:** withholding has to be at least as strict as routing, so it reads what is committed rather than what a
replica's index holds. A name kept away from a remote by its patterns is one the remote does not proxy, whatever it fetched
before the pattern was set. The development agent would revisit the duplicated matcher if claim or pin patterns gain a form
beyond the two of R-REPO-023; `TestR_NPM_038_TheForwardedSetThroughARemoteAndAVirtualRepository` covers both forms.

**Applied in the spec:** R-NPM-038 (the patterns, the order of the reasons, the label), R-NPM-044 (the label). Code:
`internal/meta/postgres/queries/npm_remote.sql` (`NPMAuditNames`), `internal/formats/npm/handlers_audit.go` (`auditSplit`,
`withheldReason`), `internal/formats/npm/bind.go`.

### Q-NPM-64 · The bounds of an audit body

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-NPM-038 proposed `maxBodySize: 10MiB` as sent and ten times that decompressed. The body is decoded in memory to
decide the set, so the decompressed size is what a request costs, and a body of many tiny names costs more than its bytes.
A lockfile of 10,000 packages sends about 500 KiB uncompressed (pnpm) and about 100 KiB as gzip (npm).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The proposed 10 MiB | 10 MiB as sent, 100 MiB decompressed | Room for any lockfile | Up to 100 MiB decompressed per request on a `web` replica, for every caller with `read`, anonymous ones included where anonymous read is on |
| (b) Default 1 MiB, settable from 1 KiB to 10 MiB, ten times that decompressed, at most 100,000 names and, since Q-NPM-139, 500,000 versions in all; gzip or no coding (415 otherwise); an object of version lists (400 otherwise) | About twenty times the largest lockfile in plain JSON; at most 10 MiB decompressed by default; the names bound the query's parameter | A monorepo beyond about 20,000 packages that audits with pnpm needs a larger setting |
| (c) Spool the body to disk and decide in two passes | Memory bounded by the names | A second pass and a spool file for a request that is small in practice |

**Choice:** (b). The settings are strings of the forms the schema allows (`30s`, `1MiB`), within the schema constructs the
settings form renders.

**Rationale:** the default fits every realistic lockfile with a margin and keeps a burst of audits from exhausting a
replica's memory; an installation that needs more raises it per remote. The development agent would revisit it if
`npm_too_large` answers to audits show up in real use, or if a memory bound per replica for all request bodies arrives
(then (c) or a shared budget).

**Applied in the spec:** R-NPM-038 (the bounds and the configuration block; the default was 10 MiB, proposed). Code:
`internal/formats/npm/{settings.go,settings.schema.json,handlers_audit.go}`; the residual cost is
[H-301](../../security/data-and-secret-flow.md#h-301--a-replica-holds-up-to-four-audit-bodies-in-memory).

### Q-NPM-65 · npm 6's audit endpoints and pnpm 10

Status: **Decided by the owner on 2026-10-31** — option (d): the endpoints answer as in (a), npm 6's audit protocol is not
translated, and pnpm 10 and Yarn 1 stay gate rows whose audit scenario is not applicable. The development agent had chosen (a),
with pnpm 10's audit scenario asserting the 501.

Context: measured on 2026-10-31 with the pinned clients against the bulk endpoint: npm 10, 11 and 12, pnpm 11 and 12 and
Yarn 4 use `-/npm/v1/security/advisories/bulk` and print the advisories. pnpm 10.34.9 (a gate row) does not: it posts npm 6's
audit tree to `-/npm/v1/security/audits/quick` and then to `-/npm/v1/security/audits`, and retries each 501 after 10 seconds
and a minute; it fails after 2 minutes 20 seconds. npm 7 to 10 ask the quick endpoint after a failed bulk request and
print its answer. Yarn 1's `yarn audit` sends its request to registry.yarnpkg.com whatever `.npmrc` says (R-NPM-045), so it
never reaches Quader, and its audit scenario was not applicable from the start. The development agent chose (a), with pnpm 10's
audit scenario asserting the 501 it reports, because pnpm 10 leaves the gate when its newest release is six months old and
pnpm 11 and 12 speak the bulk protocol; it would have revisited (b) if users of the beta stayed on pnpm 10 past its gate row,
or if another supported client spoke npm 6's protocol. The owner decided on 2026-10-31 that pnpm 10 and Yarn 1 stay gate rows
of the client matrix, that their audit scenario is not applicable with its reason, and that npm 6's audit protocol is not
translated.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) npm 6's endpoints answer 501 `npm_audit_unavailable` | R-NPM-038 as written: the text of the bulk endpoint where no repository forwards, else a text that names the bulk endpoint | One protocol to keep right; npm 10's audit at `npm-local` prints the criterion's 501 and text | `pnpm audit` of pnpm 10 is not served and costs 140 seconds |
| (b) Serve npm 6's protocol by translation | Bulk names from the audit tree to the provider, an npm 6 report with findings and paths back | pnpm 10 audits | A second protocol with a second answer format, the paths of every finding computed from the tree, for one client major that leaves the gate rule within months |
| (c) 404 for npm 6's endpoints | pnpm 10 fails at once with its own hint | Fast | Breaks the rule of R-NPM-001 for `POST`; npm 10 at `npm-local` would print a 404 instead of the 501 the criterion asks for |
| (d) The endpoints as in (a); pnpm 10 and Yarn 1 stay gate rows, their audit scenario not applicable with its reason (chosen) | R-NPM-045 | Both clients stay gated for everything else they do; the matrix states what Quader serves instead of spending 140 seconds per run on a refusal; one protocol to keep right | `pnpm audit` of pnpm 10 is not served, and the matrix no longer checks the 501 it gets; the endpoints' answer stays covered by R-NPM-038's tests and by npm 10's audit at `npm-local`, which asks the quick endpoint after the bulk one |

**Choice:** (d). The matrix reports the audit scenario as not applicable with these reasons: pnpm 10 speaks only npm 6's
audit endpoints, which answer 501; Yarn 1's `yarn audit` always asks registry.yarnpkg.com.

**Rationale:** the owner's decision. pnpm 10 still leaves the gate by R-NPM-045's rule when its newest release is six months
old. The development agent records no revisit condition; the scope is the owner's.

**Applied in the spec:** R-NPM-038 (npm 6's endpoints, pnpm 10), R-NPM-040, R-NPM-001 (the pnpm note), Q-NPM-49 (point 2
revisited). Code: `internal/formats/npm/handlers_audit.go` (`handleAuditLegacy`); `test/e2e/npm_matrix_test.go`
(`scenarioAudit`). On 2026-10-31: R-NPM-045 (pnpm 10 and Yarn 1), R-NPM-038 (the note), Q-NPM-49 (the revisited
paragraph); [vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017, R-VULN-029, Q-VULN-9; the
[roadmap](../../coverage/roadmap.md) (E2.1). Not yet in the code: `scenarioAudit` still asserts pnpm 10's 501, and the
scenario's not-applicable rule names Yarn 1 only.

### Q-NPM-66 · What npm's guide says, and how it stays true

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-UI-049 asks for a guide that is accurate for Quader as built, for three classes and four clients. Much of this page is specified and not built (deprecate, logins, trusted publishing, search, the local audit mode), and the clients behave differently in ways the end-to-end suite found (Q-NPM-47, Q-NPM-49).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) One template per topic, written for every class and client with branches where they differ; only built behaviour is described; what a user would try and is not built is named as not available; the facts are pinned by tests | Twelve sections in `guide/*.md` | One text per topic; the tests catch a renamed code, a changed notice or a changed default | Templates with branches are harder to read than prose |
| (b) One text per class and client | Twelve files per topic | Plain prose | Twelve copies of every fact to keep true |
| (c) Describe the specification | Copy this page | Complete | Tells users about behaviour they cannot use |

**Choice:** (a). The notices and the refusal text the guide quotes are format strings shared by the handlers and the test (`latestKeptNotice`, `retryAcknowledgedNotice`, `auditPartialNotice`, `auditUnavailableText`). The troubleshooting table lists codes, not prose, so a test can compare each row with the problem catalog and its status. Example names in code are kept out of the snake_case form of codes, so that every such word is checked as a code.

**Rationale:** A guide that is wrong is worse than none, and the parts that drift fastest are codes, texts and defaults, which a test can hold. What a test cannot hold, the change of the behaviour corrects (R-UI-049). The development agent revisits this when a P1 operation ships: its section changes in the same change.

**Applied in the spec:** R-NPM-041 (the guide of npm); [api-and-ui.md](../api-and-ui.md) R-UI-049.

### Q-NPM-67 · npm's client display names are the setup page's labels

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the format registered its clients as "npm", "pnpm", "Yarn" and "Yarn Classic"; the setup page labels them "Yarn Berry (2 and later)" and "Yarn Classic (1.x)" (Q-UI-70). The formats answer now carries the display names (api-and-ui.md Q-API-177), and the guides area shows them.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The descriptor carries the setup page's labels | "Yarn Berry (2 and later)", "Yarn Classic (1.x)" | Both pages name a client alike; the major lines are in the name, which is what tells the two apart | A display name with a parenthesis |
| (b) Keep "Yarn" and "Yarn Classic" | No change | Short | Two names for one client on two pages |

**Choice:** (a).

**Rationale:** A user who picks a client on one page must find it on the other. The development agent revisits this when the setup page reads the descriptor's clients (Q-UI-70).

**Applied in the spec:** R-NPM-041 (the clients of the descriptor).

### Q-NPM-68 · pnpm 11 and 12 unpublish at the deployment target, not through a virtual repository

Status: **Decided by the owner on 2026-12-14** — option (d): "(d) Sofort klare Ablehnung". He had chosen (a) on 2026-10-31, to be
examined more thoroughly in M6, and kept it earlier the same day when the formats plan (FC-6) examined it again ("Wie heute ist denke
ich erstmal okay."). FC-6 built (d).

Context: Q-NPM-49 point 5: pnpm 11 and 12 read the package with a plain `GET` and send its `_rev` back in
`PUT {name}/-rev/{rev}` (unpublish of versions), `DELETE {name}/-rev/{rev}` (of the package) and the body of `PUT {name}` (deprecate).
Through a virtual repository that `_rev` is the merge's synthetic one, which R-NPM-009 does not accept for a write. npm and pnpm 10 use
`?write=true`, which returns the deployment target's own `_rev` (R-NPM-029), and work through the virtual repository. Read on
2026-12-14 in pnpm 11.28.9 (`registry-access/commands/lib/unpublish.js`, `network/fetch/lib/fetch.js`) and pnpm 12.16.1 (Rust:
`cli_args/unpublish.rs`, `cli_args/deprecate/registry.rs`, `network/src/retry.rs`) [V-code]:

| | pnpm 11 | pnpm 12 |
|---|---|---|
| Retried statuses | 408, 409, 420, 429, 5xx, after 10 s and 60 s | 408, 429, 5xx, after 10 s and 60 s |
| What the user sees of a refusal | 401: the login or one-time-password path; 403: "You do not have permission to unpublish this package" without the body; `DELETE` of the package with 405: a fixed "cannot be completely unpublished" text; any other status: `Failed to unpublish package: <status> <reason>. <body>` | the same, but 403 prints the body too |

So a 409 cost a pnpm 11 user about 70 seconds and pnpm 12 nothing, and 400 ends both at once with the message shown: pnpm prints the
whole JSON body, `{"error": "…", "message": "…", "code": "npm_virtual_rev"}`, whose text names the virtual repository and ends "Run the
command again with --registry https://quader.example.com/api/npm/web/npm-local/, its deployment target."

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Document it as it is: pnpm 11 and 12 unpublish at the deployment target | R-NPM-017, the guide, the matrix | The revision rule of R-NPM-009 stays as it is | A pnpm 11 user who unpublishes through the virtual repository waits 70 seconds for a 409 that says "read it again with ?write=true", which pnpm cannot do |
| (b) A `-rev` write through a virtual repository accepts the merge's `_rev` for packages only the deployment target holds | The virtual repository maps its synthetic `_rev` to the target's | pnpm 11 and 12 unpublish through the virtual repository | Weakens the stale-write check of R-NPM-009 for those packages; needs a rule for versions only a remote member holds |
| (c) The virtual's `_rev` carries the target's `rev_seq` and a hash of the merge | A write through the virtual is accepted while both hold | pnpm unpublishes through the virtual, the check stays exact | A `_rev` of a new shape and a day's work for one client's command |
| **(d) The rule of (a), with an immediate clear refusal (chosen)** | The merged document's `_rev` has a form no local revision has (`0-…`, `rev_seq` starts at 1); a write through a virtual repository that carries it answers 400 `npm_virtual_rev` before the transaction, naming the deployment target's registry address | No wait; the message says where the command works; R-NPM-009 stays exact for every other revision | pnpm 11 and 12 still cannot unpublish or deprecate through the virtual repository |

**Choice:** (d) The rule of (a) with an immediate clear refusal, the owner's. The refusal covers every write that compares a revision: both unpublish routes and the deprecation's body
`_rev`, which pnpm 11 and 12 fill the same way. A write addressed to a local repository with such a revision keeps the 409 of the exact
check, and a virtual repository without a deployment target its 405 `no_deploy_target`. On an endpoint with exposure rules the message
names no repository (R-EP-018); on a host bound to the virtual repository it names the target's key.

*Measured on 2026-12-16* through a virtual repository with a local deployment target on the local profile (`pnpm unpublish <name>@<version>`
and `pnpm deprecate <name>@<version> <message>`, each `--registry` the virtual repository's address):

| pnpm | Read before the write | Unpublish | Deprecate |
|---|---|---|---|
| 11.28.9, 12.16.1 (the e2e matrix's pins until 2026-12-16) | plain `GET` | refused at once (0.47 s, 0.13 s): `400 npm_virtual_rev`, pnpm prints `Failed to unpublish package: 400 Bad Request.` and the whole JSON body, whose sentence names the virtual repository and ends "Run the command again with --registry https://…/api/npm/<project>/npm-local/, its deployment target." | the same, `Failed to deprecate package: 400 Bad Request.` and the body (0.47 s, 0.10 s) |
| 11.29.1, 12.29.0 (the newest) | `GET …?write=true` | done through the virtual repository, "Successfully unpublished 1 version(s)" (0.51 s, 0.17 s) | done, "Successfully deprecated 1 version(s)" (0.48 s, 0.09 s) |

So the owner's "Sofort klare Ablehnung" reaches the person in full with the pnpm versions that send the merge's `_rev`, and pnpm from
11.28.12 and 12.20.0 on ("Fixed `pnpm deprecate`, `pnpm undeprecate`, and `pnpm unpublish` failing with revision conflicts when a registry
cache serves stale package metadata", their changelogs) reads the deployment target's `_rev` as npm does and needs no detour.

**Applied in the spec:** R-NPM-009 (the form of the synthetic `_rev` and the refusal), R-NPM-017 (the table and the pnpm bullet),
R-NPM-018 (the body's `_rev`), R-NPM-041 (the `npm.maintain` row), Q-NPM-49 (the open sentence);
[e2e.md](../../developer/e2e.md#findings-of-the-npm-tests). Code: `refuseMergedRev`, `MergedRev` of
[rev.go](../../../internal/formats/npm/rev.go), the guide's [maintain.md](../../../internal/formats/npm/guide/maintain.md) and
[troubleshooting.md](../../../internal/formats/npm/guide/troubleshooting.md); tests `TestR_NPM_009_TheMergedRevisionIsRecognisedByItsForm`
(unit) and `TestR_NPM_009_TheMergedRevisionIsRefusedAtOnceThroughAVirtualRepository` (integration `npm`). Since 2026-12-16 the matrix
pins pnpm 11.29.1 and 12.29.0 (R-NPM-045) and runs every row's unpublish and deprecation through `npm-all`, as a person would
(`scenarioUnpublish`, `scenarioDeprecate` of [npm_matrix_test.go](../../../test/e2e/npm_matrix_test.go)).

### Q-NPM-69 · An npm mirror discovers through the public registry's replication service, and by exact names elsewhere

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-151](../../decisions.md#adr-151--a-remote-repository-can-mirror-its-upstream-in-the-background).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `_all_docs` key ranges for a full pass and `_changes` for incremental ones on the public registry; exact names and held packages elsewhere (chosen) | What the replication service offers since 2025 | A prefix-bounded mirror lists only its prefixes; an incremental pass costs one request per 10,000 changes; nothing undocumented is used | Upstreams other than the public registry discover only the names an operator gives and the packages clients pulled |
| (b) `_changes` from sequence 0 for the first pass | One method | Simple | Reads the history of every package of the registry for a mirror of `@types/*` |
| (c) The registry's search for listings | `-/v1/search` paging | Works on more registries | A ranked text search with a capped window; never complete; results change between pages |

**Choice:** (a). The full pass's cursor is the root's `update_seq` read before the listing, so the changes during a long listing are
read by the next incremental pass.

**Rationale:** a key range is the exact form of a name prefix, and the feed's sequence is the npm ecosystem's own cursor. The
development agent would revisit it if npm registries other than the public one gain a documented feed (a configurable feed URL
would then be added to the `npm` member).

**Applied in the spec:** the section "Mirror discovery".

### Q-NPM-70 · What of npm's upstream services an npm mirror does not use

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Not used: the search, packuments from the replication host, streaming feeds, `include_docs` (chosen) | Documents from the registry, names from the replication service | Every document is fetched and verified like a client's; nothing removed in 2025 is relied on | One document request per package |
| (b) Documents from the replication service | Fewer hosts | One host | The service no longer serves them (2025) |

**Choice:** (a).

**Rationale:** the plan's document has to be the registry's, which the cache stores and clients receive. The development agent would
revisit it if the replication service offers documents again.

**Applied in the spec:** the section "Mirror discovery".

### Q-NPM-71 · An npm mirror always keeps the version of the latest dist-tag

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The `latest` version always counts, besides the newest n (chosen) | One pinned version per package | `npm install <name>` resolves `latest`, which is often not the highest version (a prerelease or a backport line above it) | One version more than the bound |
| (b) Every dist-tag counts | `next`, `beta`, … | Tags resolve | Tags of long-lived packages name many old lines |
| (c) Only the newest n | The bound as it is | Exact | A mirror bounded to one version may not hold what `npm install` resolves |

**Choice:** (a).

**Rationale:** the mirror's purpose is that clients find what they resolve; `latest` is the one tag every client uses. The development
agent would revisit (b) if mirrors are used for prerelease channels.

**Applied in the spec:** the section "Mirror discovery"; [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-051.

### Q-NPM-72 · The replication host is a discovery host of the format, without credentials

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the remote's client sends only to the upstream origin and the `extraHosts` entries (R-REPO-043); npm's replication service is
`replicate.npmjs.com`, the registry `registry.npmjs.org`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The format declares `replicate.npmjs.com` for its well-known upstream; requests go without credentials, under the egress rules (chosen) | A host per format fact | Works for every mirror of the public registry without editing `extraHosts`; no credential leaves for a second host | A destination that `extraHosts` does not show |
| (b) Add it to the format's proposed `extraHosts` | Visible in the document | Explicit | Changes the canonical document of every new npm remote, mirror or not, and stored remotes would have to be edited by hand |
| (c) A member `npm.feedUrl` | Configurable | Supports other feeds | No other npm registry offers one today; a destination a project administrator could point anywhere |

**Choice:** (a).

**Rationale:** the host belongs to the upstream the operator chose, and sending nothing secret there keeps the credential rule of
R-REPO-033 intact. The development agent would revisit (c) together with Q-NPM-69's condition.

**Applied in the spec:** the section "Mirror discovery"; the security notes of [repositories-and-proxy.md](../repositories-and-proxy.md).

### Q-NPM-73 · The cursor of a full feed pass carries the sequence beside the position in the key ranges

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the section "Mirror discovery" named `{"seq"}` for the feed and `{"after", "range"}` within a full pass. The core hands a
format only the cursor of the page before ([discover.PageRequest](../../../internal/mirror/discover/discover.go)); the cursor of the
last complete pass is `Since`, set for incremental passes only. The `update_seq` read before the listing (Q-NPM-69) therefore has
to travel from the first page to the last.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The full pass's cursor is `{"seq", "after", "range"}`, the final one `{"seq"}` (chosen) | The sequence rides along | No state outside the cursor; a repeated call after a crash reads the same position; the cursor stays far below 4 KiB (a name is at most 214 bytes for a new package, 512 for a lookup) | The cursor of a full pass is a union of the two documented forms |
| (b) Read `update_seq` again at the last page | The sequence is that of the pass's end | Cursor stays `{"after", "range"}` | Changes made during the listing are missed by the next incremental pass |
| (c) A first page that only reads `update_seq` | An empty page, then the listing | The sequence is a page of its own | A page without names for every pass; the same cursor problem for the pages after it |

**Choice:** (a).

**Rationale:** the sequence read before the listing is what makes the next incremental pass lose no change (Q-NPM-69); only the
cursor can carry it. The development agent would revisit it if the core hands the format a second, pass-wide state.

**Applied in the spec:** the section "Mirror discovery" (the cursor bullet).

### Q-NPM-74 · What the plan announces for size and which versions it plans

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the plan's `Size` lets the engine refuse an artifact that would cross `maxBytes` before it fetches it (R-REPO-052); 0
means unknown and the artifact is fetched and counted afterwards. A version entry of the public registry's documents has no
tarball size: `dist` has `unpackedSize` (the unpacked files, not the tarball) and `fileCount`. The registry's database form of a
document, which some registries still serve, has `_attachments["<file>"].length`, the byte size of the tarball.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The size is `_attachments["<basename>-<version>.tgz"].length` where the document has it, else 0; versions in the canonical form only (chosen) | A real tarball size or none | Never a wrong size, so `maxBytes` is never crossed on a figure that is not the tarball's | The public registry's documents announce none today: its mirror counts after each fetch, as R-REPO-052 provides |
| (b) `dist.unpackedSize` as an estimate | A size for every version | The bound can be checked before every fetch | Not the tarball's size: a bound that refuses or admits on a figure several times too large |
| (c) A `HEAD` of each tarball | The real size | Exact | A request of the format's own, which the contract forbids (the format sends nothing through any road but `Upstream`) and one more request per version |

**Choice:** (a). A version key that is no SemVer, or whose text differs from its canonical form (build metadata, a leading `v`), is
not planned: `GET {name}/-/{basename}-{version}.tgz` with such a version answers 404 (R-NPM-015), so no client could request the
artifact the plan would name. Since [Q-NPM-180](#q-npm-180--a-key-of-an-upstreams-versions-that-is-no-canonical-version-is-not-listed)
no document of a remote lists it either.

**Rationale:** the contract says the size is what the upstream announced; an estimate is not that. The development agent could
not verify that any registry still emits `_attachments` in the documents the full variant stores; the field costs nothing
where it is absent. It would revisit (b) with the owner if a mirror of the public registry must be cut before its fetches.
The served document does not carry the member ([Q-NPM-23700](#q-npm-23700--the-package-document-a-remote-serves-carries-no-inline-tarball)); the plan
reads the upstream's.

**Applied in the spec:** the section "Mirror discovery" (the plan bullet).

### Q-NPM-75 · npm's well-known upstream is decided by the shared predicate

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: npm's lister offered `feed` for a `remote.url` that its own check took for the public registry, while the repository model's bound
rule (R-REPO-052) compared strings; `https://registry.npmjs.org/?` passed the first and escaped the second (Q-REPO-194).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `isPublicRegistry` is `discover.SameUpstream(base, "https://registry.npmjs.org/")` (chosen) | The format keeps no rule of its own | The bound rule and the lister cannot disagree; a url with a query or user information offers `names` only and no replication host | A url with a query is no longer the public registry for the feed, which a mirror refuses anyway (Q-REPO-195) |
| (b) Keep the format's own check and tighten it | Two implementations | None | They drift again |

**Choice:** (a). `MirrorHosts` follows it, so a request to `replicate.npmjs.com` is never declared for any other url.

**Rationale:** one predicate, one place. The development agent would revisit it if the catalog's default upstream and the feed's host stop
being the same upstream.

**Applied in the spec:** the section "Mirror discovery" (the methods bullet and the hosts bullet read "the public registry" as this predicate).

### Q-NPM-76 · How the drain criterion of the audit forward is run

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the last acceptance criterion of R-NPM-038 needs a provider that answers after 20 s, the moment the request arrived at the provider, the
pod that forwards it, and a reading of "`npm audit` succeeds". The forward is made by the `packages` pod that the edge gave the client's
`POST` (format traffic is served by the `packages` role, R-ARCH-001); the counting test upstream delays an answer by class (`delay_ms.audit`) and counts the
requests it has open, including those it holds (`/-/stub/inflight`).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The existing switch and counters (chosen) | `delay_ms: {"audit": 20000}`; the request has arrived when the stub reports one open request; the forwarding pod is the `packages` pod whose `quader_http_requests_in_flight{listener="client"}` is above 0 | No new switch; the arrival is the provider's, not the client's | The pod is found a few hundred milliseconds after the arrival, inside the second the criterion allows |
| (b) A new stub switch that answers an audit after a delay and logs the arrival | A second way to delay | The arrival is logged by the stub | The stub already holds the delayed request open and counts it |
| (c) Find the pod from the logs afterwards | Delete the pod after the answer | No race | The criterion is a deletion *during* the forward |

`npm audit` of a package without an advisory exits 0 and prints "found 0 vulnerabilities"; one with an advisory exits 1 with the report, which is a
success of the forward and not of the exit status. The test audits a package of the counting upstream's corpus that has no advisory, so "succeeds" is the exit status.

**Choice:** (a), `TestHASuite_AuditDrain` in [ha_suite_test.go](../../../test/e2e/ha_suite_test.go).

**Rationale:** the criterion is about the pod, the provider and the client, and the stub already exposes what the test needs of the provider. The
development agent would revisit it if the forward moves to another role.

**Applied in the spec:** R-NPM-038, the last acceptance criterion (the `packages` pod).

### Q-NPM-77 · The wait for the advisory provider's answer is bounded by `npm.audit.timeout` alone

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: `TestHASuite_AuditDrain` (R-NPM-038's drain criterion: the provider answers after 20 s) found that the forward ended after 15 s with
`502 upstream_timeout`, whatever the replica did. The forward goes through the remote's upstream client, whose transport waits for response
headers for the remote's `readTimeoutMs` (default 15 s, "longest time without receiving a byte", [repositories-and-proxy.md](../repositories-and-proxy.md)). `npm.audit.timeout` (default 30 s, up
to 300 s) is documented as the longest a forward may take, so with the default `readTimeoutMs` it never was: a provider that answers after 16 s
failed the audit of every default installation, and the setting could only lower the bound.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The forward's own client waits for headers as long as its context allows (chosen) | `upstream.Client` carries a second `http.Client` with the same transport policy and a header timeout of 5 minutes (the largest `npm.audit.timeout`); `Engine.Exchange` uses it | `npm.audit.timeout` is the one bound the schema and the spec name; the egress, TLS, redirect and credential rules are the same | A second connection pool per remote client |
| (b) Tell the operator to raise `readTimeoutMs` of the remote | Documentation only | No code | The setting also governs every fetch of the remote, where a silent upstream should be given up on after 15 s; the default configuration contradicts its own default |
| (c) Make the transport's header timeout a per-request value | The caller sets it on the request | One pool | `net/http` has no per-request response-header timeout; it would need a custom transport |

**Choice:** (a), `ExchangeHTTP` in [client.go](../../../internal/proxy/upstream/client.go), `TestExchangeClientIsBoundByTheCallersContext`.

**Rationale:** the forward is one request whose duration the format bounds with its own context; the repository's read timeout is about stalls in a
transfer, which a provider that is still computing is not. The development agent would revisit it if another format makes an exchange that should
keep the repository's read timeout.

**Applied in the spec:** R-NPM-038 (the deadline bullet).

### Q-NPM-78 · An exchange without a deadline gets the largest bound

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the exchange client of Q-NPM-77 has no overall timeout and no stall bound, so `Engine.Exchange` depended on the caller's deadline. The audit forward sets one
(`npm.audit.timeout`), but a future caller might not (code review of 2026-11-06).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `Exchange` bounds a context without a deadline by `upstream.ExchangeHeaderTimeout` (5 minutes, chosen) | The bound runs until the response body is closed | No caller can hold a request for good | A caller that reads a body for longer than 5 minutes sets its own deadline |
| (b) Document the duty of the caller | Nothing in code | None | The duty is forgotten once |

**Choice:** (a), `boundExchange` and `cancelOnClose` in [exchange.go](../../../internal/proxy/exchange.go), `TestBoundExchange`.

**Rationale:** the largest bound a format sets is the safe default. The development agent would revisit it if a format needs an exchange with a body that streams for longer.

**Applied in the spec:** R-NPM-038 reads unchanged (its forward sets its own deadline).

### Q-NPM-79 · npm always verifies the announced digest, and the policies that would not are refused

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: R-REPO-041 says npm verifies the announced digest whatever `remote.integrity.checksumPolicy` says, and the code followed the repository's policy (no format set `VerifyAnnouncedDigests`), so a remote with `ignore` or `pass-through` stored tarballs unchecked; this page said such remotes SHOULD NOT be used (F-76). The digest taken from `dist.integrity` was the `sha512` entry or, without one, the `shasum`, so a document that announced `sha256` only was checked against the legacy SHA-1.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) npm always verifies and refuses `ignore` and `pass-through` with 422 `not_applicable` (chosen) | `Descriptor.VerifyAnnouncedDigests` and `Facts.ChecksumAlwaysVerified` for npm; the validation answers as it does for NuGet `require` (Q-ARCH-269) | The spec and the code agree; no setting promises what it does not do; the clients' `EINTEGRITY` case cannot be produced by Quader | Two flags that must agree (`Validate` holds them equal) |
| (b) npm always verifies and the two policies stay accepted | They would be accepted and change nothing | One flag | A setting that looks like a choice and is none |
| (c) The policy decides, the spec yields | `ignore` stores unchecked tarballs | Operators can store what a broken upstream serves | Clients fail on bytes Quader cached for good (R-REPO-041) |

**Choice:** (a). The digest handed to the check is the strongest the blob pass computes: `sha512`, then `sha256`, then `sha1` of `dist.integrity`, then `dist.shasum`. An `integrity` with `sha384` as its only usable entry is refused with `upstream_digest_missing`: the blob pass computes no `sha384`, a fifth hash on every blob of every format would cost more than a form no registry publishes, and ignoring it would store the tarball unchecked.

**Rationale:** the policy exists for formats that may announce nothing; npm's protocol addresses tarballs by the digest, so a choice would only produce the failure it is meant to avoid. The development agent would revisit the `sha384` refusal if an upstream announces it (compute it in the blob pass for a request that needs it).

**Applied in the spec:** R-NPM-025 (the digests and the two sentences on a document without digest and on `require`), [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-041 (reference corrected to R-NPM-025), [architecture.md](../architecture.md) R-ARCH-008 (`VerifyAnnouncedDigests`), the manual row of `integrity.checksumPolicy`. The catalog fact is [ADR-160](../../decisions.md#adr-160--the-catalog-says-which-formats-always-verify-the-announced-digest). Code: [format.go](../../../internal/formats/npm/format.go), [remote.go](../../../internal/formats/npm/remote.go) `announcedDigests`, [validate_remote.go](../../../internal/repository/validate_remote.go). Tests: the catalog fact in `TestR_REPO_003_TheCatalogFactsOfNPM`, the digest npm announces in `TestR_REPO_041_TheAnnouncedDigestIsTheStrongestTheSpoolComputes`, the engine's comparison under every policy in `TestVerify` of [internal/proxy](../../../internal/proxy/proxy_test.go), formathost's `TestR_DEB_021_ADigestInThePathBindsTheFillWhateverThePolicy`, and end to end `TestR_REPO_041_*` in [test/integration/npm](../../../test/integration/npm/remote_digest_test.go), [test/integration/mirror](../../../test/integration/mirror/digest_test.go) and [checksum_always_test.go](../../../internal/repository/checksum_always_test.go).

### Q-NPM-80 · The npm routes are decided on the package document's path or on the tarball's

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: every npm handler authorized the package without a path, so a grant's path patterns did not apply to the
protocol: an exclude admitted the excluded package, an include refused every package (F-82,
[authorization.md](../authorization.md) Q-AUTHZ-250, which requires every target that names a package to name a path). The
version document (`GET {name}/{version-or-tag}`) and the dist-tags (`GET -/package/{name}/dist-tags`) are rendered from the
rows of the package document, and R-NPM-003 gives the version document the canonical path `<name>/<version-or-tag>` and
the dist-tags `<name>`.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The package document's path `<name>` for the document and every part of it, the tarball's path for a tarball (chosen) | Reads of the document, a version document and the dist-tags, a dist-tag write, a whole unpublish, the revisioned `PUT` of an unpublish, a publish before its body and the ownership questions use `<name>`; a tarball read, the tarball `DELETE` of an unpublish and a publish once its body named the version use `<name>/-/<file>` | What one document holds is decided once, as `npm view` reads it; a pattern that admits the document admits all of it | A pattern can admit a version document's content only by admitting the whole document |
| (b) The request's canonical path of R-NPM-003 for every read | The version document on `<name>/<version-or-tag>` | A path pattern can single out a version document | The same version entry is readable in the package document under another path, so the narrower pattern hides nothing |

**Choice:** (a). `documentTarget` and `tarballTarget` ([paths.go](../../../internal/formats/npm/paths.go)) build every
target of the handlers, the remote and the virtual routes included; `claim` and `precheckOwnership` name `<name>`.

**Rationale:** a path pattern narrows files and documents; a part of a document is the document. The development agent
would revisit (b) if a version document ever carries something the package document does not.

**Applied in the spec:** R-NPM-003 (the consequences on path patterns), [authorization.md](../authorization.md) R-AUTHZ-007
(the npm rows). Tests: the npm run of kit check 13 and `TestR_AUTHZ_005_APathPatternDecidesAPackageOnItsPath`
([package_path_test.go](../../../internal/authz/package_path_test.go)).

### Q-NPM-81 · A forwarded audit withholds the names the caller may not read

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: the second penetration test of F-82 (2026-11-08). The forwarded set of R-NPM-038 is decided by what the
forwarding remote has fetched and what the installation treats as internal, not by what the caller may read. A caller
whose grant excludes `lodash/**` was refused every read of `lodash` (404), yet an audit naming `lodash` was forwarded and
answered with its advisories, and the notice's count told whether the remote had fetched it: an existence oracle for the
names a grant hides.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Withhold a name the caller may not read, counted as not proxied (chosen) | `readableNames` asks the read scope of the forwarding remote through the addressed repository (`Resolver.ReadScope`); `ReadAll` asks nothing per name | The answer and the notice are the same for a hidden name and one the remote never fetched; a narrowed caller keeps the audit of what it may read | One read-scope decision per name for a caller whose read is decided row by row |
| (b) Answer 501 unless the caller reads the remote whole | The audit is for unrestricted readers | Simplest | A team with an exclude loses its audit altogether |
| (c) Leave it | The provider knows the names anyway | No cost | The caller learns which hidden names the installation fetched |

**Choice:** (a). The decision is the unaudited read of a listing row (R-AUTHZ-016: no client requested a refused
resource), on the path of the package document (Q-AUTHZ-250).

**Rationale:** the audit is a read; a name the caller may not read is no name Quader talks about to it. The development agent
would revisit this if an audit body's size makes the per-name decisions measurable (H-299 is the same cost for the
package list).

**Applied in the spec:** R-NPM-038. Code: [handlers_audit.go](../../../internal/formats/npm/handlers_audit.go)
(`readableNames`). Tests: `TestR_NPM_038_ANameTheCallerMayNotReadIsWithheldLikeOneNeverFetched` (unit),
`TestR_NPM_038_ANameTheCallerMayNotReadIsNotForwarded` (integration).

### Q-NPM-82 · An npm document lists only the versions the caller may read, and a write leaves the others alone

Status: **Superseded by [authorization.md](../authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): no grant hides a version of a package the caller may read, so an npm document is filtered by the endpoint's exposure view alone and every write sees every version. The text below is the record.

Context: finding F-83 ([authorization.md](../authorization.md) Q-AUTHZ-255). With `paths.exclude:
["hidden/-/hidden-2.0.0.tgz"]` the tarball of 2.0.0 answered 404 and the package document listed 2.0.0 with its manifest and
the README of 2.0.0 (its `latest`), the version and tag documents of 2.0.0 answered 200, the dist-tags pointed at it, the
`?write=true` document carried it, and a revisioned `PUT` that the client built from that document could remove it.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The filter of an endpoint with rules (`exposeRows`) applies the caller's versions too (chosen) | A local document (full, abbreviated, single-version by number or tag, dist-tags, `?write=true`) is filtered by the endpoint's view and `formats.CallerVersions`: the hidden versions go, `latest` moves to the highest version left, a tag at a hidden version is dropped, the README of a `latest` that moved goes; the rendition key and the `ETag` carry the hidden fingerprint; a version named by number that is hidden is a missing one; a dist-tag write at a hidden version answers like one at a version that is not published, a `DELETE` of a tag at a hidden version like an unknown tag; an unpublish leaves a hidden version where it is | One filter for both narrowings (Q-NPM-38, Q-NPM-39 keep applying); a client sees a consistent package; the caller cannot probe hidden versions through a write | The document of such a caller needs the version list of the revision (cached per replica, R-ARCH-027) and its renditions are kept per hidden set |
| (b) Answer 404 for the package when any version is hidden | The document is all or nothing | No filter | The caller loses the versions it may read |
| (c) Filter only the full document | The others as before | Smaller | `npm view hidden@2.0.0`, the tags and `?write=true` keep the hidden version |

**Choice:** (a). `callerVersions` and `filterOf` ([versions.go](../../../internal/formats/npm/versions.go)); a filtered
rendition of rows read at another revision than the fingerprinted one is served and not kept. Remote and virtual documents
are filtered by the endpoint only (H-655 in [permissions.md](../../security/permissions.md)).

**Rationale:** what a document says of a version is a copy of its tarball. The development agent would revisit the remote and
virtual classes when their documents keep a version list per revision as the local class does.

**Applied in the spec:** R-NPM-003, R-NPM-014 (a hidden version's document), R-NPM-016 (the tags of the filtered document),
R-NPM-017. Code: [versions.go](../../../internal/formats/npm/versions.go),
[handlers_document.go](../../../internal/formats/npm/handlers_document.go), [handlers_disttags.go](../../../internal/formats/npm/handlers_disttags.go),
[handlers_unpublish.go](../../../internal/formats/npm/handlers_unpublish.go), [handlers_virtual.go](../../../internal/formats/npm/handlers_virtual.go).
Tests: `TestR_AUTHZ_005_AVersionPathPatternHidesTheVersionFromNPMDocuments`
(`version_paths_test.go`, removed with Q-AUTHZ-255), the npm run of kit check 13.

### Q-NPM-83 · A publish and an unpublish are decided on every file they write or remove

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Context: H-586 ([authorization.md](../authorization.md) Q-AUTHZ-256). A publish was decided on `<name>` and the tarball and
stored the provenance bundle too; both unpublish forms were decided on `<name>` and removed every removed version's tarball
and bundle.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Decide the bundle's path for a publish that attaches one, and the tarball's and the bundle's path of every removed version for an unpublish, whether or not the bundle exists (chosen) | `Authorize` on the bundle's path before anything is stored; the unpublish decides its paths with `Host.PathsAllowed` in its transaction, under the package row lock that read the versions, and refuses with the `Authorize` of the first path not held | `/files/` and the protocol refuse the same change; the refusal tells nothing about a bundle the caller may not read | A grant that excludes `**/*.sigstore` from `delete` refuses every unpublish |
| (b) Decide the bundle only where one is stored | The refusal follows the item | Fewer refusals | The answer tells whether a version has a bundle |

**Choice:** (a). The tarball `DELETE` of npm's unpublish sequence stays decided on the tarball's path.

**Rationale:** a file is changed by whoever may change that file. The development agent would revisit (b) if a grant that
withholds bundles from `delete` proves common.

**Applied in the spec:** R-NPM-017, [authorization.md](../authorization.md) R-AUTHZ-007. Code: [publish.go](../../../internal/formats/npm/publish.go),
[handlers_unpublish.go](../../../internal/formats/npm/handlers_unpublish.go) (`mayDelete`), [paths.go](../../../internal/formats/npm/paths.go)
(`sigstoreTarget`). Tests: the removal refused whole on a tarball and on an absent provenance bundle, by the PUT and the DELETE, in the unit test `TestR_AUTHZ_005_AnNpmRemovalIsRefusedWholeWhenTheCallerMayNotDeleteOneOfItsFiles` ([mutations_test.go](../../../internal/formats/npm/mutations_test.go)).

### Q-NPM-84 · Every npm write treats a version the caller may not read as one the package does not hold, and a tag at such a version is not the caller's to move

Status: **Superseded by [authorization.md](../authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): no version is hidden from a caller who may read its package, so no write meets one. The text below is the record.

Context: the code review and the penetration test of F-83 (2026-11-08) found three npm writes that answered a hidden version
otherwise than a missing one. The revisioned `PUT {name}/-rev/{rev}` compared the body's versions with the unfiltered live
versions: a body that named the hidden 1.0.0 answered 200, one that named 9.9.9 answered 400 "which the package does not
hold". The tarball `DELETE {name}/-/{file}/-rev/{rev}` of a caller who may delete a tarball it may not read answered 400
"still published" for the hidden version and 200 for a missing one. A dist-tag at a hidden version answered a `DELETE` with
the 404 of an unknown tag, while a `PUT` moved it to a version the caller sees, `latest` included.

Two rules decide, in this order: a write never changes what the caller may not read ([authorization.md](../authorization.md)
Q-AUTHZ-256), and the answer gives the smallest signal that something hidden exists, which is the answer the caller's own
view predicts wherever that answer changes nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Filter the live versions before a write looks at them; a tag at a hidden version: `DELETE` as an unknown tag, `PUT` refused (chosen) | Both unpublish forms pick among the versions the caller may read (a body that names a hidden one is the 400 of a version the package does not hold); the tarball `DELETE` answers a hidden version as a removed one (200, the current `_rev`); a dist-tag `PUT` to a hidden version is the 400 of a version that is not published; a dist-tag whose version is hidden is answered by `DELETE` as an unknown tag (404) and refused by `PUT` with 403 `forbidden` | Every answer but one is the answer of the caller's view, and none changes a hidden version or a tag at one | A `PUT` over a hidden tag tells that the tag exists (H-686 in [permissions.md](../../security/permissions.md)): it cannot be answered as the new tag the caller's view predicts without moving the hidden one |
| (b) As (a), but a `PUT` over a hidden tag answers 200 and changes nothing | The answer of the caller's view | No signal in the answer | A success that did nothing: the caller's next read of the tags shows the tag missing, so the signal comes one request later, and automation that trusts the answer is misled |
| (c) A `PUT` moves the tag | As before | No refusal | A caller who cannot see the newest release moves `latest` away from it for everyone |
| (d) `PUT` and `DELETE` over a hidden tag both 403 | One answer for both | Simple | The `DELETE` signals what its 404 need not |

**Choice:** (a). The view of the unpublish is taken in its transaction, on the index the commit-time decision moved the
request to, as every other decision there.

**Rationale:** a hidden version is no version of the package for the caller, so every route answers as for one the package
does not hold; where a write would have to change a hidden thing to do what the caller asked, it does not, and the refusal is
the only signal left. The development agent would revisit (b) if clients that tag in pipelines meet the 403 often. The tag a
publish carries follows the same rule; its answer is
[Q-NPM-85](#q-npm-85--a-publish-leaves-a-tag-at-a-version-the-publisher-may-not-read-where-it-is-and-its-notice-names-no-hidden-version).

**Applied in the spec:** R-NPM-016 (the table), R-NPM-017 (the table), [authorization.md](../authorization.md) R-AUTHZ-005
(acceptance). Code: [handlers_unpublish.go](../../../internal/formats/npm/handlers_unpublish.go) (`unpublish`,
`handleUnpublishTarball`), [handlers_disttags.go](../../../internal/formats/npm/handlers_disttags.go). Tests:
`TestR_AUTHZ_005_AVersionPathPatternHidesTheVersionFromNPMDocuments`, `TestR_AUTHZ_005_AnNPMWriteIsDecidedOnEveryFileItWritesOrRemoves`,
`TestR_AUTHZ_005_TheTarballDeleteOfAnUnpublishAnswersAHiddenVersionAsAMissingOne`
(`version_paths_test.go`, removed with Q-AUTHZ-255).

### Q-NPM-85 · A publish leaves a tag at a version the publisher may not read where it is, and its notice names no hidden version

Status: **Superseded by [authorization.md](../authorization.md) Q-AUTHZ-255** (owner, 2026-11-29): a publish applies its tag as R-NPM-016 says; the notice and `tag_held` are gone. The text below is the record.

Context: the review of F-83 (2026-11-08, round 3). A publish applied the tag of its body without the publisher's view: a caller
whose grant hides `keep@1.0.0`, with `beta` and `latest` at 1.0.0, published `keep@1.2.0 --tag beta` (201) and moved `beta`
off the hidden version, the move a dist-tag `PUT` is refused (Q-NPM-84). Its publish of `keep@0.9.0` under `latest` answered
201 with `npm-notice: latest stays at 1.0.0`, the number of a version it may not read. Two rules decide, in the order of
Q-NPM-84: a write never changes what the caller may not read, and the answer gives the smallest signal that something hidden
exists.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version is stored and the tag stays, with a notice that names no version (chosen) | Under the package row lock the publish reads the tags and the publisher's view (`formats.CallerVersions`, in the commit's transaction, on the index the commit-time decision moved the request to); a tag of the body that points to a version the view hides stays, `latest` included and whatever the new version is; the 201 carries `npm-notice: <tag> was not moved: it points to a version you may not read`; the latest guard is asked only for a readable `latest`, so its notice names a version the publisher sees; the `npm.publish` event records `tag_held` | No hidden tag moves; the publisher learns at once that the tag stayed; the version, which the caller may write, is stored | The notice tells that the tag points to a hidden version (H-686 in [permissions.md](../../security/permissions.md)) |
| (b) Refuse the publish (403) | As a dist-tag `PUT` over a hidden tag | One answer for every tag move | Every `npm publish` carries a tag, `latest` by default: a caller whose `latest` is hidden could not publish at all, and a version it may write is refused for a tag it did not name |
| (c) Store the version and leave the tag without a notice | Silent | No signal in the answer | The client reports the tag as moved; the next read of the tags shows otherwise, so the signal comes one request later and automation is misled, as Q-NPM-84 (b) |
| (d) Move the tag | As before | No signal | A caller who cannot see a release moves `latest` or a channel away from it for everyone (Q-AUTHZ-256) |

**Choice:** (a). A new tag, or one at a version the publisher may read, moves as R-NPM-016 says; a package without `latest`
gets it from the publish as before.

**Rationale:** the publish does what the caller may do - store the version - and leaves what it may not change, and says so in
the answer, where the client shows it. A refusal would cost the publish of every caller whose `latest` is hidden for a tag the
default chose. The development agent would revisit (b) if a team asks that a publish under a hidden tag fail instead.

**Applied in the spec:** R-NPM-016 (the publish's tag, the guard, acceptance). Code:
[tags.go](../../../internal/formats/npm/tags.go) (`tagAfterPublish`), [hooks.go](../../../internal/formats/npm/hooks.go)
(`commitVersion`), [publish.go](../../../internal/formats/npm/publish.go) (the notices), `internal/audit/events_npm.go`
(`tag_held`). Tests: `TestR_NPM_016_APublishLeavesATagAtAHiddenVersionWhereItIs`,
`TestR_NPM_016_OnCommitLeavesATagAtAHiddenVersion` (unit),
`TestR_NPM_016_APublishLeavesATagAtAVersionThePublisherMayNotReadWhereItIs`
(`version_paths_test.go`, removed with Q-AUTHZ-255).

### Q-NPM-86 · When a removal moves `latest`, the rule picks the highest remaining version regardless of who removed it

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Since [authorization.md](../authorization.md) Q-AUTHZ-255 (owner, 2026-11-29) no grant hides a version, so the case of its context no longer arises; the rule of (a) stands for every removal.

Context: F-112. A caller whose grant hides some versions unpublishes the version `latest` points to. R-NPM-016 moves `latest` to
the highest remaining version, which may be one the caller may not read; `latest` then leaves the caller's view. Q-NPM-85 keeps a
publish from moving a tag onto or off a hidden version; the question is whether the removal of a readable version is bound the same way.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The package's rule applies as written: highest remaining version, whoever removed (chosen) | `latest` is the same for every reader whoever deletes | One `latest` per package; the outcome does not depend on the deleter's grant; the caller learns only that `latest` left its view, the same signal it gets when anyone else deletes | The caller moved a tag onto a version it cannot see |
| (b) `latest` moves to the highest version the remover may read | The remover's view decides | The remover never sends `latest` out of its own view | Every other reader gets a `latest` below the highest release because of who deleted; two deleters with different grants give two answers |
| (c) Refuse the removal while a hidden version would become `latest` | As a dist-tag `PUT` over a hidden tag (Q-NPM-84) | No move onto a hidden version | A caller could not unpublish a version it may delete, for a reason it cannot see; the refusal itself tells that a hidden version exists |

**Choice:** (a). The removal changes only what the caller may change - the version it removes - and the tag follows the package's
rule, not the caller's view. The caller sees `latest` disappear from its view, which tells no more than a deletion by another user would.

**Rationale:** `latest` belongs to the package, not to one reader; the hidden-version rule of Q-NPM-85 protects a tag at a hidden
version from a caller who cannot see it, and here the tag was readable when the caller acted. The development agent would revisit
(c) if a team asks that a grant which hides versions also stops the move of `latest` onto them.

**Applied in the spec:** R-NPM-016 (the removal sentence). No code change: the rule as built (`tagsAfterRemoval` in
[tags.go](../../../internal/formats/npm/tags.go)).

### Q-NPM-87 · A caller who may not read the wiki gets the full document without `readme` and `readmeFilename`

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

Its entry in the decision log: [ADR-192](../../decisions.md#adr-192--visibility-levels-replace-the-anonymous-switch-and-the-principal-authenticated).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Both members absent; the rendition key and the `ETag` carry the wiki answer (chosen) | R-NPM-010 | npm, pnpm and Yarn read a document without a README as a package without one; `npm install` and the abbreviated document are untouched | Two renditions of one document per wiki answer |
| (b) An empty `readme` | `"readme": ""` | Same shape | npm prints an empty README as if the package had one; a cache shared across callers would mix the two |
| (c) Refuse the full document | 404 for the whole document | Simple | `npm view`, `npm outdated` and every tool that reads the full document break for a caller who may install |

**Choice:** (a). On a virtual repository the answer is the one of the member that supplies the version `latest` points to.

**Rationale:** the owner's example ("artifacts public, wiki internal") demands that installing keeps working, and an absent member
is what a package without a README looks like (Q-AUTHZ-271). The development agent records no revisit condition.

**Applied in the spec:** R-NPM-010; [authorization.md](../authorization.md) R-AUTHZ-034.

### Q-NPM-88 · The README of a virtual repository is decided on the member that supplied it, and the key carries the answer for every member

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The merge names the member that supplied `readme` in a private member of the merged bytes; the response takes it out and asks the wiki check for that member; the validator and the rendition key carry the answer for every member of the virtual repository (chosen) | The merged document stays one shared entry of the merged-metadata cache | A caller without the wiki of the supplying member never gets the README; no document is shared between callers whose answers differ; the key is computed without a rendering | Callers with different wiki rights to unrelated members get different renditions |
| (b) The key carries only the answer for the addressed repository | One bit | Simpler key | The virtual repository's own wiki level says nothing about the member that supplied the README |
| (c) No README through a virtual repository | The member is never asked | Nothing to decide | A virtual repository over local members loses the README `npm view` shows |

**Choice:** (a), for the top level and for the version manifests alike: a caller without the wiki gets a full document and a version document
without `readme` and `readmeFilename` in any manifest, and the validator and the rendition key of the version document carry the answer as
those of the full document do. The private member is `_quaderReadmeMember` of `merge.ReadmeMemberKey`; it is removed from every response and from the
tag, version and abbreviated documents it never reaches. A local or remote repository asks for itself.

**Rationale:** Q-NPM-87 says the answer is the supplying member's; the supplier is known only to the merge.

**Applied in the spec:** R-NPM-010, R-NPM-013.

### Q-NPM-89 · The version document and a HEAD of the tarball are probes

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. That a request
naming exactly one version without fetching it starts its download is the owner's (2026-11-19, W-25,
[repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-065).

Context: npm's protocol names one version in two requests that fetch none of the tarball: the version document `GET /<name>/<ref>`,
by number or dist-tag (tools that check a version; not `npm view lodash@4.17.21`, which reads the package document, Q-NPM-90), and a `HEAD` of the tarball. `npm install` reads the
package document, which lists every version, and then fetches the tarball itself.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The version document (`GET` and `HEAD`, by number or by a dist-tag resolved in the stored document) and a `HEAD` of the tarball; the content is the tarball (chosen) | The owner's rule applied to npm's requests | A version a tool looked at is there when it is installed | The rule fires seldom: `npm install` is no probe |
| (b) Also the package document, for its `latest` | More downloads | Covers `npm install` of the latest version | Names every version; the owner chose "a request that names a package with all its versions starts nothing" |

**Choice:** (a). A version the endpoint hides is no probe. **Applied in the spec:** R-REPO-065. Code: `probeVersion` and `remoteTarball`
in [handlers_remote.go](../../../internal/formats/npm/handlers_remote.go). Through a virtual repository the version document, cut from
the merged document, and a `HEAD` of the tarball are the probes of the member that serves the tarball ([repositories-and-proxy.md](../repositories-and-proxy.md#q-repo-367--a-probe-through-a-virtual-repository-starts-the-download-at-the-member-that-serves-it) Q-REPO-367):
`virtualDocument` and `virtualTarball` in [handlers_virtual.go](../../../internal/formats/npm/handlers_virtual.go). Tests:
`TestR_REPO_065_WhatAProbeOfNpmIs`, `TestR_REPO_065_WhatAProbeOfNpmIsThroughAVirtualRepository` in
[probe_test.go](../../../internal/formats/npm/probe_test.go).

### Q-NPM-90 · `npm view` of a version is no probe; the rule fires for tools that ask the version document

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Found on the
kind cluster on 2026-11-20, when W-25 was first run with the real client.

Context: Q-NPM-89 named `npm view lodash@4.17.21` as a probe. npm 11.21 sends `GET /<name>` for it, the package document with every
version, and picks the version itself; the request log of the packages replicas shows no other request of the command, and no
background download started. No command of the npm client asks for the version document; tools that check one version (a script with
`curl`, a dependency bot) do. By the owner's rule of W-25 a request that names a package with all its versions starts nothing.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) As built: the version document and a `HEAD` of the tarball are the probes; the specification and the manual say that npm's own commands send none (chosen) | A correction of the text, no change of the product | The owner's rule holds as he gave it; the behaviour is what the tests show | npm's users gain nothing from W-25 |
| (b) Treat a package document that a client asks for with a version in mind as a probe | Not possible: the request names no version | — | The protocol carries no such request |
| (c) Treat the package document as a probe of its `latest` | Q-NPM-89 (b) | Covers `npm view <pkg>` and an install of the newest version | The owner decided against it: a request that names every version starts nothing |

**Choice:** (a). **Rationale:** the protocol leaves no request of the npm client that names one version without fetching it; the
remaining probes serve tools that use the registry's version endpoint. Revisit if an npm release asks for the version document.

**Applied in the spec:** Q-NPM-89's context, R-REPO-065's table ([repositories-and-proxy.md](../repositories-and-proxy.md)), the
manual's table of [Downloads a client only asked about](../../manual/administer/remote-downloads.md#downloads-a-client-only-asked-about). W-25
runs on the cluster with a real client in the OCI set only (`TestOCIProbe_R_REPO_065_…`).

### Q-NPM-91 · A version a remote cached is described by a job from its entry in the stored document and one read of its tarball

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Found by W-30
(G1) on 2026-11-25 and reproduced on the integration stack: a version installed through `npm-remote` had no row of `npm_versions`, and
its version answered no licence, no dependencies, no deprecation and `hasReadme: false`, its README `404`. The owner's rule of the same
day: the documentation a format regularly carries is shown wherever it is present.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The commit of the tarball's fill reads the version's entry out of the stored document | The row exists with the commit | One place; no job | A blob of up to 128 MiB read and parsed inside the fill's transaction and under the lock of the package, on the request path of every tarball |
| (b) A fill hook (`InspectFill`) reads the tarball's `package.json` and README, as NuGet and Ansible Galaxy read their archives | The pattern of the other formats | No second read; the row exists with the commit | The engine holds every byte of a tarball with a hook until the whole of it is fetched and inflated (`fillHeld`); `package.json` is not the registry's entry: no deprecation, no links the publishing client derived |
| (c) A job queued by the tarball's commit and by a fill that replaces the stored document reads the entry and, once, the tarball (chosen) | `npm-remote-describe` (R-NPM-050) | No blob is read in a transaction and no tarball is held; the entry is what `npm view` answers; a deprecation the upstream adds later is described with the next changed document | The row exists seconds after the fill; one more job kind |

**Choice:** (c). **Rationale:** the fill path keeps its streaming and its transactions short, and the screens read the upstream's own
description of the version, which a later deprecation updates. The README stays in the tarball and is read when a screen asks
(R-NPM-051), as NuGet and Ansible Galaxy read theirs; the job stores its file name so that `hasReadme` needs no read (revised by
[Q-NPM-131](#q-npm-131--a-cached-versions-readme-is-stored-so-that-a-copy-of-it-is-a-publish-of-the-same-tarball): the job stores
the text). Revisit if the
fill gains a hook outside the transaction that does not hold the stream. It has gained one, and the choice stands
([Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came)).

**Applied in the spec:** R-NPM-006 (the data model), R-NPM-050, R-NPM-051, [api-and-ui.md](../api-and-ui.md) R-API-029 and R-UI-007.
Code: [describe.go](../../../internal/formatdata/npm/describe.go), `commitFill` in [hooks.go](../../../internal/formats/npm/hooks.go),
`OnFill` in [remote.go](../../../internal/formats/npm/remote.go). Tests: `TestR_NPM_050_…` (unit, in `internal/formats/npm` and
`internal/formatdata/npm`, and integration, area `npm`), `TestR_NPM_051_…` (unit).

### Q-NPM-92 · A version whose description job failed is described by a maintenance task

Status: **Decided by the development agent** — selected from the options below; it stands until the owner objects. Asked by the
development agent's coordinator on 2026-11-25: the owner's profile and installation hold npm and Debian packages cached before
R-NPM-050 and R-DEB-037, and a package whose upstream never changes would stay without its description ("metadata that is there is used
and shown"). Revised by the development agent on 2026-12-10: under the pre-alpha rule nothing is kept that only older data needs, so
what was cached before the jobs existed is no reason any more; the task stays for the other: a fill queues the job in its transaction,
and only a job that failed after its attempts leaves a version without its row, which nothing else describes while its upstream does not
change.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) A background data migration of R-HA-022 (the pattern of the sort-key fill, Q-HA-492) | Queued by a starting worker until its completion is recorded and no row is left | Runs by itself after the upgrade; reported by `GET /api/v1/system/migrations` | No operator can start it; its rule "complete when no row is left" queues the run after it every minute while a version no job can describe exists; a description is no schema step |
| (b) The reindex of R-REPO-016 for remote repositories | An operator's `POST …/reindex` per repository | The operation that rebuilds a repository's derived rows | Answers 400 for every remote; nothing runs it after an upgrade; one call per repository |
| (c) A maintenance task (R-OPS-019) that a starting worker queues while something is left, daily by the scheduler and by an operator through the tasks API (chosen) | `describe`: batches, a cap and a pause, the jobs below a fill's priority | Runs by itself after the upgrade and every day after; an operator starts it; bounded on a store of tens of thousands of packages; idempotent | One more task |

**Choice:** (c). **Rationale:** the work is a repair of derived rows that a store may need again (a job that failed for a blob store
that was away), not a one-time step; the task runs by itself when a worker starts and something is left (the start-up rule of
R-HA-022), daily, and when an operator asks, and its bounds keep the queue of `index` free for the fills. The jobs it queues describe a version once whatever
its store holds (R-NPM-050), so a run never loops on a version no job can describe. Revisit if the reindex of R-REPO-016 gains remote
repositories.

**Applied in the spec:** R-NPM-050, R-DEB-037, [operations-and-observability.md](../operations-and-observability.md) R-OPS-019's table of
tasks. Code: [remotedescribe.go](../../../internal/packages/remotedescribe/remotedescribe.go), `QueueUndescribed` and `HasUndescribed` in
[formatdata/npm/describe.go](../../../internal/formatdata/npm/describe.go) and
[formatdata/deb/describe.go](../../../internal/formatdata/deb/describe.go), [wire_remote_describe.go](../../../internal/app/wire_remote_describe.go).

### Q-NPM-95 · `npm deprecate` and the management operation write one npm deprecation

Status: **Decided by the development agent** on 2026-11-26 — selected from the options below; it stands until the owner objects.
Revisited on 2026-11-28: `npm deprecate` is built (R-NPM-018) and calls the same store write per changed version.

Context: R-API-085 sets a deprecation of every format through one management operation and the version's page. npm's own client writes it
with `npm deprecate` (R-NPM-018, P1).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The management operation writes the state R-NPM-018 describes (`npm_versions.deprecated`, the revision, `modified_at`, `npm.deprecate`), decided as `npm deprecate` would be (deploy and the ownership of the name, Q-NPM-9); the protocol's `PUT` stays the 404 of R-NPM-043 (chosen) | One write for the screen and the API now | The document serves the message at once and `npm install` warns; the protocol write, with its `_rev` and its ranges, is its own package of work | Until 2026-11-28, a person who ran `npm deprecate` was refused and had to use the page |
| (b) Build `npm deprecate` in the same change | The client's own way | — | The `_rev` check needs the publish scanner to keep `_rev`, and the e2e matrix's case changes from refused to accepted, a leg this package cannot run |

**Choice:** (a), then (b) on 2026-11-28: the protocol write calls the same store write (`Store.SetDeprecated`) per changed version, in one
transaction with one revision.
**Applied in the spec:** R-NPM-018, [api-and-ui.md](../api-and-ui.md) R-API-085.

### Q-NPM-96 · A tarball deployed through `/files/` is a publish the format runs, answered as the files API answers

Status: **Decided by the development agent** on 2026-12-10 — selected from the options below; it stands until the owner objects.

Context: R-NPM-036 makes a `.tgz` put through `/files/` a publish with every rule of R-NPM-007, R-NPM-008 and R-NPM-016. The files service
is a domain package below the formats and has no `formats.Request`; npm's publish code (the tarball pass, the immutability and its
acknowledged retry, the shadowing check, the commit whose hook stores the version) runs on one, through the Host.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The files handler hands the PUT to the format dispatcher, which decides it as a route of npm's (kind Upload, action `deploy`, a local repository's) and calls the format's `RawDeploy`; the publish code is shared with `PUT {name}` and the answer is written by the files handler (chosen) | `formats.RawDeployer`, `dispatch.ServeDeploy` ([decisions.md](../../decisions.md) ADR-337) | One validator: the publish's own code from the spool on; the coarse check, the read-only mode, a virtual repository's deployment target and a remote's 405 are the dispatcher's as for every route | A contract addition |
| (b) The files service reads the tarball itself through its seam (`files.Formats`) | A method beside `RawDeploy` | No contract change | A second validator and a second commit path, without the Host's gates, signing or shadowing check |
| (c) Store the upload as a raw item and let a job turn it into a version | — | The files path unchanged | A window in which a tarball no document lists sits at a version's path, the gap R-NPM-008 and Q-NPM-24 close |

**Choice:** (a). What the deploy is besides the publish, decided with it:
- the manifest is the tarball's `package.json` normalized by R-NPM-007's steps, without `_`-prefixed keys; the dist-tag is `distTag` or
  `latest`, and the latest guard holds as for a publish, its `npm-notice` on the answer;
- a path that is not the canonical one answers 400 `npm_deploy_path` (a new code), naming the canonical path once the tarball was read; a
  path that cannot be a tarball's answers it before the body; a path that names a package's version is decided before the body as a
  publish of that package;
- the answer is the files API's: `201` and the item's description, `200` for the acknowledged retry, problem bodies with npm's codes;
  `Repr-Digest` is checked by the spool; matrix properties answer 400, the header `Quader-Properties` is read as on npm's own routes;
- the UI's content route keeps refusing with `409`, because the role `api` makes no shadowing probes; the screen sends the tarball to
  `/files/` with the upload token of every screen upload.

**Rationale:** the brief of R-NPM-036 is "the publish's checks, not a second validator", and only (a) gives the deploy the publish's code
from the spool to the commit. The development agent would revisit it if a second format takes deploys through `/files/` in a shape the
route of (a) cannot hold.

**Applied in the spec:** R-NPM-036, R-NPM-007 (the note after the processing steps), Q-NPM-24, [storage.md](../storage.md) R-STOR-007,
[architecture.md](../architecture.md) Q-ARCH-223, R-ARCH-008. Code: `internal/formats/npm/{deploy.go,publish.go}`,
`internal/formats/npm/publish/request.go` (`FromTarball`), `internal/api/dispatch/files.go`, `internal/api/rawfiles/handler.go`.

### Q-NPM-97 · A copied version is stored from the source's row and recorded as a publish with the reason `copied`

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects. Built
(package M8-2).

Context: R-STOR-019 has the target's format decide a copied version as a publish of the same bytes (storage.md Q-STOR-741) without reading
a byte. A publish stores the normalized manifest, the integrity, the tarball facts and the README it read from the tarball
[V, `commitVersion` of [hooks.go](../../../internal/formats/npm/hooks.go)]; the source's `npm_versions` row holds all of them.

| Option | For | Against |
|---|---|---|
| (a) The copier reads the source's row (`Store.CopySource`), writes the target's rows as `commitVersion` does, and records `npm.publish` with `reason: copied` and the source repository (chosen) | The publish's own store step: tombstone, name fold, the shadowed-remote event; no byte read | A source version not described yet (a remote's cache before its description job) is refused with `409` and retried |
| (b) Read the tarball again and run the publish's pass | The tarball checked again | Reads every byte, which R-STOR-019 rules out |
| (c) A copy event of npm's own | Distinct in the audit | A second event type every consumer of `npm.publish` must learn |

**Choice:** (a). The manifest's `_npmUser` keeps the source's publisher; the target's version is created by the copy's caller.
**Applied in the spec:** R-NPM-008; [storage.md](../storage.md) R-STOR-019.

### Q-NPM-98 · A copy moves `latest` with the latest guard on

Status: **Superseded by [Q-NPM-101](#q-npm-101--a-copy-moves-latest-by-the-targets-latest-guard)** (package M8-4): option (b) was built
once the copy event carried the target's settings. Was: decided by the development agent on 2026-12-13, built in M8-2.

Context: a publish applies the tag of its body under the target's `npm.latestGuard` (R-NPM-016). A copy carries no tag and its event names
no repository settings [V, `formats.CopyEvent`].

| Option | For | Against |
|---|---|---|
| (a) The copy tags `latest` with the guard on, whatever the target's setting: `latest` moves unless that moves it backwards or puts a pre-release before a release (chosen) | A promotion of a newer version becomes the default; promoting an older fix leaves `latest` | A target with `latestGuard: false` keeps `latest` on a copied older version |
| (b) The target's `npm.latestGuard` | As a publish | The repository's settings in the contract's copy event |
| (c) No tag moves | Nothing surprising | A first copied version would leave the package without `latest` |

**Choice:** (a). **Applied in the spec:** R-NPM-008.

### Q-NPM-99 · A search matches word prefixes and scores the exact name first

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: R-NPM-037 asks for a text search over name, description and keywords of `latest`, with `scope:` and `keywords:` honoured and
a score per hit, and leaves open how words match, how hits are ranked and what a text without words lists. npm's client sends the
words as typed (lowercased), shows the hits in the order of the answer and reads `score` nowhere; pnpm reads neither. Text is folded in
Go, never by the database (R-HA-013, Q-HA-511).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Every free word is a prefix that must occur in the folded name, keywords or description (`'w1':* & 'w2':*`); the exact name or a text of qualifiers only scores 1, every other hit PostgreSQL's `ts_rank` of the weighted vector (name A, keywords B, description C) normalized below 1; ties by name in byte order (chosen) | One GIN index, the same rule as the package search of the screens | `npm search reac` finds `react` as one types; the package one names stands first; deterministic pages | A popular package ranks with an unknown one of the same words |
| (b) Whole words only | `to_tsquery` without `:*` | Fewer hits | A partial word finds nothing, unlike the public registry |
| (c) Rank by popularity (downloads) as the public registry does | A download count per package | Familiar order | Quader's downloads of a package are not the world's, and the count would be read per hit |

**Choice:** (a). `scope:a scope:b` and `keywords:x,y` are alternatives (any one of them admits a package), the first 32 terms of a
text count, other qualifiers (`author:`, `maintainer:`, `is:`, `not:`) are free text, and the score's `detail` is 1 for `quality`,
`popularity` and `maintenance`, which Quader does not measure.
**Rationale:** the clients show the order and nothing else, so an order a person predicts (the name typed first, then the best text
match) is the whole value of the score; (c) would rank by a number that means something else here.
**Applied in the spec:** R-NPM-037. Code: `parseSearch` in `internal/formats/npm/search.go`, `NPMSearchLocal` and `NPMSearchRemote` in
`internal/meta/postgres/queries/npm_search.sql`.

### Q-NPM-100 · Size, from and the scans of a search are bounded

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects.

Context: R-NPM-037 sets `size` to 20 by default and 250 at most and says nothing of `from`, of the order across the members of a
virtual repository or of a search whose hits have to be decided name by name (a caller who reads some names only, an endpoint's
exposure, a remote's delivery rules, patterns, claims and pin rules): those names cannot be counted by the database.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) `from` up to 5,000 (a later page is empty, with the total); a local repository read whole is counted and paged by the database; every other search reads the matches of its members in resolution order, decides each name, keeps it from the first member that supplies it, orders the kept by score, member and name, and stops at 50,000 matches with a 400 that asks for a narrower text (chosen) | The public registry's window; one bound per request | Every total is exact; the cost of a request is bounded; the virtual order is the resolution order the clients install by | A text that matches more than 50,000 packages through a virtual repository is refused instead of answered |
| (b) Decide only the page's names and estimate the total | — | Any number of matches | A total and a page that disagree; pages that skip or repeat names a caller may not see |
| (c) No bound | — | Never refused | One request reads every package of every member |

**Amended 2026-12-30:** on an endpoint with `exposure: rules` the kept names are ordered by score and name, so the order of equal hits says
nothing about the members ([endpoints.md](../endpoints.md) R-EP-018; unit
`TestR_EP_018_ASearchOrdersEqualHitsByNameOnAnEndpointWithRules`).

**Choice:** (a).
**Rationale:** a page of a search is shown once and seldom followed past a few pages; an exact answer with a bound beats an estimate
without one. The bound is [H-3531](#h-3531--a-search-whose-hits-are-decided-name-by-name-reads-at-most-50000-matches).
**Applied in the spec:** R-NPM-037. Code: `runSearch` in `internal/formats/npm/search.go`.

### Q-NPM-101 · A copy moves `latest` by the target's latest guard

Status: **Decided by the development agent** on 2026-12-13 — selected from the options below; it stands until the owner objects. Built
(package M8-4).

Context: Q-NPM-98 tagged a copy with the guard on, whatever the target's `npm.latestGuard`, because the copy event named no repository
settings. A target that turned the guard off kept `latest` on a newer version after an older one was promoted into it, which a publish of
the same tarball would have moved.

| Option | For | Against |
|---|---|---|
| (a) The copy event carries the target's configuration document (`CopyEvent.TargetConfig`, as a publish's request carries the repository), and the copier tags `latest` under the target's guard (chosen) | A copy decides as a publish into the target decides, for npm's guard and for any setting a later copier reads | A field of the format contract (ADR-489) |
| (b) Keep the guard on for copies | Nothing to build | The target's setting is ignored for promotions only |
| (c) The copier reads the repository row by the target's id through its data port | No contract change | A second read of what the platform holds already, and a copier per format reading repository rows |

**Choice:** (a). **Applied in the spec:** R-NPM-008; [storage.md](../storage.md) R-STOR-019.

### Q-NPM-104 · The build tool's lookup answers from what the repositories store

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.

Context: R-NPM-039 names the answer of the lookup and leaves open where a remote's and a virtual's answer comes from. `sha256` and `size`
exist only for bytes Quader holds; a remote's stored document lists versions it never fetched, with the upstream's `integrity` only.

| Option | For | Against |
|---|---|---|
| **(a) Answer what is stored: a local version, a version a remote cached; through a virtual repository the first member that stores it, local members before remote ones, each in member order, after the plan of the tarball (patterns, claims, pin rules, the caller's read) and a remote's delivery rules (chosen)** | Every member of the answer is known; the member is the one the tarball's download comes from (R-REPO-019 step 6); a management read asks no upstream and fills no cache | A version resolved but not cached (a remote with `storeArtifacts: false`) answers 404 |
| (b) Answer a listed but uncached version with the upstream's `integrity` and `shasum`, `sha256` and `size` null | Answers more versions | Half an answer from bytes Quader never checked; the winner of an uncached tier depends on the upstream's document of the moment |
| (c) Fetch the tarball on the lookup | Always a full answer | A read of the management API that fills caches and needs the populate right; the role `api` asks no upstream (R-ARCH-001) |

**Choice:** (a). The digests are the stored blob's, so a cached version answers before its row of R-NPM-050 is written.
**Rationale:** a build records what it installed, and what it installed through Quader is stored; (b) and (c) answer what was not
installed. **Applied in the spec:** R-NPM-039. Code: `LookupVersion` in `internal/formats/npm/lookup.go`.

### Q-NPM-106 · A reindex saves its checkpoint right after a step commits

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.

Context: R-NPM-035 asked for the last package ID in the step's own transaction. The job engine writes a checkpoint through `SaveCheckpoint`
on the main pool, guarded by the lease, as every reindex (Ansible, NuGet, Terraform) does.

| Option | For | Against |
|---|---|---|
| (a) Write the checkpoint in the step's transaction | Never behind the committed work either | A second way to write the job row, outside the lease check of `SaveCheckpoint`, for one format |
| **(b) `SaveCheckpoint` right after the step commits (chosen)** | The engine's one mechanism; the checkpoint still never runs ahead of the committed work | A worker lost between the commit and the save repeats that step, which writes nothing a second time |

**Choice:** (b). **Rationale:** the rebuild is idempotent, so the only cost of (b) is one step read twice after a lost worker, and
(a) would build a second checkpoint path. **Applied in the spec:** R-NPM-035. Code: `reindexPass` in
`internal/formatdata/npm/reindex.go`.

### Q-NPM-107 · A reindex writes the tarball's facts into the columns and the stored manifest, and leaves an unreadable version as stored

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.

Context: a version's document is its stored manifest, which carries `dist.fileCount`, `dist.unpackedSize`, `hasInstallScript` and
`_hasShrinkwrap` beside the columns of the same facts (`manifest.Stored`). A tarball can no longer be read (no copy, other bytes) or be
refused by today's reader and limits.

| Option | For | Against |
|---|---|---|
| (a) Write the columns only | Smallest write | `npm view … dist.fileCount` reads the manifest, so a repaired column repairs no client |
| **(b) Write the columns and those four members of the stored manifest, nothing else of it; a version whose bytes lack their integrity is `damaged`, one the reader refuses `refused`, both left as stored and counted (chosen)** | Columns and document agree again; the publisher's manifest stays as published | A member a client wrote into its manifest under those names is replaced, as at the publish |
| (c) Rebuild the manifest from the tarball's `package.json` | Repairs everything | The stored manifest is the publish request's, not the tarball's (R-NPM-007); a rebuild would rewrite what was published |

**Choice:** (b). The comparison reads the README's SHA-256, not its text, and a step holds a changed README's text until it writes it
(at most 8 MiB before it writes). Like NuGet's (R-REPO-016), the reindex creates no rows for items without one.
**Rationale:** the four members are the server's (R-NPM-007), the rest is the publisher's; a version the reindex cannot read keeps
serving what it served. **Applied in the spec:** R-NPM-035. Code: `rewriteOf` and `rereadVersion` in `internal/formatdata/npm/reindex.go`.

### Q-NPM-108 · The exchange routes are the composition root's and look up no repository

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.
Amended the same day by the owner's choice of [Q-HA-72](../ha-and-helm.md) (b): the registry-relative pattern is kept where the role
serves `packages` (`packages`, `web`, `all`), where it is more specific than the dispatcher's, and the host-root one where it serves
`ci_exchange`; both still need `ci_exchange` in the endpoint's surface.

Context: both exchange routes belong to `ci_exchange`, which the role `api` serves (R-HA-037). `api` builds no format host and no
dispatcher (those run where packages are served), and the dispatcher serves a path below `/api/npm/` only where the endpoint serves
`packages` and the path's family. A route of npm's table would therefore exist on `web` and `all` and on no split role.

| Option | For | Against |
|---|---|---|
| (a) An identity route of npm's table, dispatched like the login routes | One place for npm's paths | Served on no split role; the dispatcher resolves the repository before the handler, so the answer differs for an unknown key, and an anonymous caller learns which repositories exist |
| (b) Build the format host and the dispatcher on `api` for this route | The route table stays the only source | `api` would build the remote engine's and the format host's areas for one path |
| **(c) The composition root registers `POST /-/npm/v1/oidc/token/exchange/package/{name...}` and `POST /api/npm/{projectKey}/{repoKey}/-/npm/v1/oidc/token/exchange/package/{name...}` with npm's handler on every endpoint that serves `ci_exchange`; the handler looks up no repository (chosen)** | Served by `api`, `web` and `all` alike; the answer is the same below any two keys, so it tells nothing about which repositories exist; the token is bound to the package, which R-NPM-022 already said ("uses neither the repository's class nor its permissions") | Two patterns outside npm's route table; below a key that names no npm repository the exchange answers too |

**Choice:** (c). On `web` and `all` the registry-relative pattern, with its method and longer path, is more specific than the
dispatcher's `/api/npm/{projectKey}/{repoKey}/{rest...}`; on an endpoint without `ci_exchange` the router drops both and the
dispatcher refuses the path as a family it does not serve (H-521). The read-only mode's doors exempt both patterns, as
`POST /api/v1/auth/oidc/token` is allowed there, and they count among the dispatcher's own under `/api/npm/` (R-BAS-013).
**Rationale:** the exchange is an identity operation bound to a package, not to a repository; (a) does not reach the role the
owner put it in, and (b) costs `api` areas it otherwise never needs. **Applied in the spec:** R-NPM-022, the endpoint map.
Code: `registerTrustedPublishing` in `internal/app/wire_trusted_publishing.go`, `ExchangeHandler` in
`internal/formats/npm/trusted_publishing.go`. The interface it calls was npm's until VSX-TRUST lifted it into the format contract as
`formats.TrustedPublishing`, which ovsx's exchange below a VS Code extension repository calls too
([architecture.md](../architecture.md) Q-ARCH-1502, [vsx.md](vsx.md) Q-VSX-105); npm's routes and answers did not change.

### Q-NPM-109 · Switched off, each route answers as a path without it

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.

Context: `npm.trusted_publishing.enabled: false` turns the exchange off. Every client treats any failure of the exchange as "no
exchange" and goes on with its configured credential (R-NPM-022's table).

| Option | For | Against |
|---|---|---|
| (a) 404 on both routes | One answer | Below a registry URL a 404 reads as a package that does not exist in npm's shape |
| **(b) The host root answers the 404 of every host-root path without a route (R-ARCH-005), the registry URL the 501 of an npm endpoint Quader does not implement (R-NPM-043) (chosen)** | Each route answers as its place does without it; the switched-off route below a registry URL answers as it did before R-NPM-022 was built | Two answers |
| (c) 403 | Says that something refused | Reads as a refused job identity in the client's log, which it is not |

**Choice:** (b). `ci.exchange.enabled: false` answers 404 on both routes, as the generic exchange does. **Rationale:** a switch that
removes a route leaves the answer the place has without it. **Applied in the spec:** R-NPM-022's configuration block. Code:
`(*Format).exchange` in `internal/formats/npm/trusted_publishing.go`.

### Q-NPM-111 · The setting is a list of generic remotes; empty rewrites nothing

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.

Context: R-NPM-034's draft proposed `externalDependencies: {enabled, remotes}`.

| Option | For | Against |
|---|---|---|
| (a) `{enabled, remotes}` as drafted | Switching off keeps the list | A switch whose only meaning is "the list is not empty"; two fields to read where one decides |
| **(b) `externalDependencies: [<key>, …]`, `[]` by default (chosen)** | One field, rendered by the settings form as a list behind the advanced settings | Switching off empties the list |
| (c) Every generic remote of the project, without a setting | Nothing to configure | A new remote changes every virtual repository's documents without anyone choosing it |

**Choice:** (b), a virtual repository's setting of at most 32 keys. **Rationale:** the plain path has nothing to set (CLAUDE.md "simple by
default"); an administrator who routes external tarballs through Quader names the remotes that may serve them, and only those.
**Applied in the spec:** R-NPM-034. Code: `settings.go`, `settings.schema.json`, `NpmSettings` of the API.

### Q-NPM-112 · A key is checked when it is written and again when a document is served

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.
**Revised by the development agent on 2026-12-15** (package LO-92): the 2026-12-14 choice was to skip an unusable key at serve time only,
because the repository service had no hook to read other repositories; it has one (`checkInTx`, which already checks an outbound proxy
and a client certificate), and a mistyped key that rewrites nothing and says nothing is the mistake the setting invites.

Context: the keys name other repositories, which may be created, disabled, deleted or changed after the virtual repository's setting
was written. [Q-NPM-59](#q-npm-59--npms-settings-are-the-npm-member-of-the-repository-document-with-a-schema-and-four-settings) named this
setting as the reason to revisit a validation against another repository.

| Option | For | Against |
|---|---|---|
| **(a) Refuse at the write with `422 unknown_reference` a key that names no generic remote of the project, and skip at serve time a key whose remote stops serving later (chosen)** | The typo is refused where it is typed, with the code a missing outbound proxy or client certificate answers; a later change of the remote still needs no write to the virtual repository | One read of the named repositories in the write's transaction |
| (b) Skip at serve time only, silently (the choice of 2026-12-14) | No read at the write | A mistyped key is silent: nothing is rewritten for it, and the document gives no sign why |
| (c) Accept the write with a warning | Nothing is refused | A warning code the screens must translate, for a value that is never right |

**Choice:** (a). The skipped key also answers 404 on the external route. A remote is not locked by the check: a delete that runs after
it is a later change, which serve time handles. **Rationale:** what can only be wrong is refused where it is written; serve time has to
read the remotes in any case. **Applied in the spec:** R-NPM-034, R-REPO-008 of [repositories-and-proxy.md](../repositories-and-proxy.md).
Code: `checkNPMExternal` in [validate_npm.go](../../../internal/repository/validate_npm.go), `externalRemotes` in `external.go`,
`Host.Files().Remote` (ADR-525); tests: `TestR_NPM_034_AnExternalDependenciesKeyThatNamesNoGenericRemoteIsRefused` (unit), the area
`npm`'s `TestR_NPM_034_AVirtualRepositoryServesAnExternalTarballThroughANamedGenericRemote`.

### Q-NPM-113 · A URL is rewritten only when the remote fetches it exactly as written

Status: **Decided by the development agent** on 2026-12-14 — selected from the options below; it stands until the owner objects.

Context: the draft said a dependency is rewritten when "its URL starts with" a remote's upstream URL. A client compares the tarball it
gets with the `integrity` its lockfile holds, so the remote must fetch the same address.

| Option | For | Against |
|---|---|---|
| (a) A string prefix, as drafted | Simple | `https://h/releases` matches `https://h/releasesX/…`; an escape the remote re-encodes (`%2F`, `%2B`) or a query it never sends (Q-GENERIC-21) fetches another address |
| **(b) The parsed URL: the same scheme and host (case and default port aside), a path below the upstream's folder, no user information, query or fragment, and the remote's join of the canonical path gives the same path (chosen)** | The client gets the bytes it would have fetched itself | A URL the remote could serve under another spelling stays the upstream's |
| (c) The host alone | Covers more URLs | Fetches below a folder the administrator did not name |

**Choice:** (b); of several remotes the longest upstream path serves, the first listed on a tie. **Rationale:** an install that fails its
integrity check, or a credential in a URL sent to another place, costs more than a URL that keeps going to the internet. **Applied in the
spec:** R-NPM-034. Code: `externalURL`, `externalRest` in `external.go`; test: `TestR_NPM_034_TheRewriteTakesOnlyTheFilesANamedRemoteFetchesAsWritten`.

### Q-NPM-114 · A search answers a hidden latest with the newest visible version, read at search time

Status: **Decided by the development agent** on 2026-12-15 — selected from the options below, by a measurement; it stands until the
owner objects.

Context: the index holds the text of each package's stored `latest` (R-NPM-006, ADR-488). Where the exposure, a remote's delivery rules
or a read per version hide that `latest`, the search dropped the package, while `npm view` and an install serve it with the moved
`latest` (R-NPM-016). Measured once on PostgreSQL 18.7 (arm64, a laptop, a warm cache), not a test:

| Data | Size |
|---|---|
| A remote | 20,000 packages, 1,118,692 listed versions (5 to 1,996 per package, median 33) |
| A local repository | 5,000 packages × 20 versions, manifests of about 700 B |

| Measured | (a) index every version's text | (b) read the visible versions at search time |
|---|---|---|
| A common word, decided name by name (1,000 matches) | 570 to 590 ms grouped per package | 19 ms the statement of today, plus 15 to 17 ms for the remote versions of 1,000 names (about 56,000 rows) or 30 to 104 ms for 1,000 local names (20,000 rows) |
| A rare word (`react`) | 104 ms | 4 ms, plus 0.5 to 0.8 ms for 20 names |
| Storage | 338 MB per-version table (GIN 17 MB), built in 13.7 s | none: today's 11 MB |
| The write of a document of 1,996 versions | 38 to 63 ms rewriting its vectors | 1.25 ms, one vector as today |

| Option | For | Against |
|---|---|---|
| (a) One text row per version, the search matches the visible versions | The hit is found by the text of the version it shows | 30 times the storage; a search of a word 25 to 30 times slower than the statement of today; every document write rewrites its versions' rows |
| **(b) The index stays per package; a match whose `latest` the caller may not see is answered by one read of the batch's visible versions (chosen)** | Costs only where something is hidden, one statement per batch of 1,000; no migration | A package is found by the text of its stored `latest`; a local package whose shown version's text does not match is left out |
| (c) Leave the package out, as built | Nothing | A package the caller can install is missing from its hits |

**Choice:** (b). It keeps the bound of Q-NPM-100: the read is per batch of the scan, which counts the matches as before. The version
shown is the highest that is no pre-release, else the highest (`highestText`, as R-NPM-016 moves `latest`). A local package shows that
version's description, keywords, time and publisher, the maintainers being the publishers of the visible versions; a remote's stored
versions keep no text of their own, so its hit shows the version and its time. **Applied in the spec:** R-NPM-037, R-NPM-048. Code:
`admits`, `sees`, `newestSeen` and `textMatches` of [search.go](../../../internal/formats/npm/search.go); `SearchVersions` of
[formatdata/npm/search.go](../../../internal/formatdata/npm/search.go) with the statements `NPMSearchLocalVersions` and
`NPMSearchRemoteVersions`.

### Q-NPM-115 · A search's question is read by the parser of its vector

Status: **Decided by the development agent on 2026-12-15** (package SW-52) — selected from the options below, by a measurement; it
stands until the owner objects.

Context: CI's run 49484564083 (`e2e (npm)`) found nothing for `npm12-00e3f8`, the virtual repository's search of
`e2e-npm12-00e3f8-plain`. The vector is `to_tsvector('simple', …)` of the folded words (`textfold.Words`), and PostgreSQL's parser
cuts a word that starts with digits, `e` and digits after the number in scientific notation: `00e3f8` is `00e3` and `f8`, `1e5x` is
`1e5` and `x`. The question `'npm12':* & '00e3f8':*` was cast with `::tsquery`, which keeps `00e3f8` whole, so it matched no lexeme.
Measured once on PostgreSQL 18.7 under `C`, not a test: every word of one to six characters over `0`, `1`, `9`, `e`, `x`, `é` against
each of its prefixes (324,726 pairs) is missed 6,102 times by the cast and never by `to_tsquery('simple', …)`, also with NuGet's
weight `A`.

| Option | For | Against |
|---|---|---|
| **(a) The question goes through the parser of the vector, `to_tsquery('simple', …)`, as Ansible's and the global search already did (chosen)** | A word and each of its prefixes are cut alike: `'00e3f':*` is read `'00e3':* <-> 'f':*` and finds `00e3f8`; whatever a release of PostgreSQL changes in the parser changes both sides; five statements of npm and NuGet change, no stored row | The prefix mark lands on every part: `f8` alone finds `00e3f8`, and `1e5x` finds `1e55 xylophone` (`1e5…` followed by `x…`) |
| (b) Neither side goes through the parser: Go writes the vector as a `tsvector` literal (`'00e3f8':3A`) and the question is cast | Quader alone decides where a word ends; the Bastion's and the tests' models equal the vector | Every writer of a vector changes (npm, NuGet's stored and per-field vectors, Ansible's collections, roles and documentation, the packages' generated `name_words`), with a migration and a rebuild of every stored row; `array_to_tsvector` instead of a literal loses positions and weights, so `ts_rank` ranks every word as `D` and NuGet's phrase operator loses the order |
| (c) `textfold.Words` cuts as the parser does | The vector's lexemes are the words Go sees | Go copies part of PostgreSQL's parser, which a release may change unseen; npm's `&` loses that the two parts are neighbours |

**Choice:** (a). **Rationale:** a question read by the parser that built its vector agrees with it for every word `textfold.Words` can
produce, by construction and on any version of PostgreSQL; the over-match it brings needs a word of this rare shape and a neighbour of the
right letters. Since then no statement casts a question: the case-fold rule of `TestRealTree` names a cast to `tsquery` and a `to_tsquery`
without `simple` ([decisions.md](../../decisions.md) ADR-619). The vectors are built as before, so no stored row is rebuilt.
**Applied in the spec:** R-NPM-037; NuGet's search ([Q-NUGET-198](nuget.md#q-nuget-198--the-searchs-questions-are-read-by-the-parser-of-their-vectors));
[ha-and-helm.md](../ha-and-helm.md) Q-HA-511; [bastion.md](../bastion.md) Q-BAS-418. Code: `NPMSearchLocal` and `NPMSearchRemote` of
[npm_search.sql](../../../internal/meta/postgres/queries/npm_search.sql), `tsqueryScan` of
[casefold.go](../../../internal/archtest/casefold.go). *Amended on 2026-12-16 by the development agent*
([Q-NPM-124](#q-npm-124--only-the-last-part-of-a-word-the-parser-cuts-is-a-prefix)): the prefix mark lands on the last part of a cut
word alone, so `1e5x` no longer finds `1e55 xylophone`; `f8` still finds `00e3f8`.

### Q-NPM-124 · Only the last part of a word the parser cuts is a prefix

Status: **Decided by the development agent on 2026-12-16** (package LO-9) — selected from the options below, by a measurement; it
stands until the owner objects. **Built.**

Context: Q-NPM-115 reads the question with `to_tsquery('simple', …)`, which puts the prefix mark of `'1e5x':*` on every part of the cut
word, `'1e5':* <-> 'x':*`: the parts were already a phrase, but `1e5` as a prefix finds `1e55`, so `1e5x` found `1e55 xylophone`. Only
the last part of a word the question asks for can be cut short; the parts before it are whole. Go cannot mark them: where the parser
cuts is PostgreSQL's (Q-NPM-115 (c)).

| Option | For | Against |
|---|---|---|
| **(a) A database function, `prefix_tsquery` (migration 00287), reads each word of the text Go builds with the vector's parser as a whole word and puts the prefix mark on its last part; every search statement calls it, and `to_tsquery` is called nowhere else (chosen)** | One place for the rule, the parser still PostgreSQL's; Go's text and its builders are unchanged; the case-fold rule of `TestRealTree` names a `to_tsquery` outside the function, so a new statement cannot read a question the old way | A migration; a call costs about 18 µs against about 1 µs of `to_tsquery`, so a statement reads it once (a scalar subquery, a materialized CTE, or a plan made for its text) where a plan would call it per row |
| (b) The same expression written into each of the eleven statements | No migration | Eleven copies of a regular expression over the question; a new statement may miss it |
| (c) Go cuts each word as the parser does and writes the marks itself | No SQL | Go copies part of PostgreSQL's parser, which a release may change unseen (rejected by Q-NPM-115) |

Measured once on PostgreSQL 18.7, UTF-8 under `C`, not a test: of the 324,726 pairs of Q-NPM-115 (every word of one to six characters
over `0`, `1`, `9`, `e`, `x`, `é` against each of its prefixes) `prefix_tsquery` misses none, without a weight and with NuGet's `A`.

**Choice:** (a). **Rationale:** the rule lives where the parser lives, so it holds on any release of PostgreSQL and for every format's
search at once. What stays found beyond the word: a text whose own words are the parts, since its vector is the same (`1e5x` finds
`1e5 xylophone`); only a vector Go writes itself could tell them apart (Q-NPM-115 (b)). **Applied in the spec:** R-NPM-037, Q-NPM-115;
NuGet's search ([Q-NUGET-198](nuget.md#q-nuget-198--the-searchs-questions-are-read-by-the-parser-of-their-vectors)); Ansible's
searches and the global search's statement B ([api-and-ui.md](../api-and-ui.md) R-API-064) read their questions the same way;
[decisions.md](../../decisions.md) ADR-619. Code: [00287_prefix_tsquery.sql](../../../internal/meta/postgres/migrations/00287_prefix_tsquery.sql),
the statements of `npm_search.sql`, `nuget_search.sql`, `ansible_local.sql`, `ansible_roles.sql`, `ansible_docs.sql` and `search.sql`,
`tsqueryScan` of [casefold.go](../../../internal/archtest/casefold.go). Tests: the subtest `a word the database's parser splits …` of
`TestR_NPM_037_TheSearchFindsWhatTheRepositoryKeepsAndWhatTheCallerMayRead` (integration `npm`), `TestR_HA_013_ANewDatabaseFoldFailsWithTheRule`
(unit).

### Q-NPM-121 · Every write checks every key, a key the stored document lists included

Status: **Decided by the development agent on 2026-12-15** (package LO-92) — selected from the options below; it stands until the owner
objects.

Context: a remote named by `npm.externalDependencies` can be deleted after the write that checked it (Q-NPM-112). The next write of the
virtual repository, for any member, carries the key again.

| Option | For | Against |
|---|---|---|
| **(a) Every key on every write (chosen)** | One rule; after any write the stored keys all name a generic remote; the key does nothing in the document, so removing it changes nothing a client sees | A write that changes something else is refused until the stale key is removed |
| (b) Only keys the stored document does not list, as a retired member of the project `upstream` stays (R-REPO-071) | A write of another member is never refused for a remote someone else deleted | A stale key stays for good, and the refusal of a key depends on what was stored before |

**Choice:** (a). **Rationale:** R-REPO-071 keeps a retired member because removing it changes what the virtual repository resolves; a
stale key here resolves nothing, and the refusal names it at its pointer. **Applied in the spec:** R-NPM-034. Code: `checkNPMExternal`.

### Q-NPM-122 · A key whose remote went away is logged once per process and key

Status: **Decided by the development agent on 2026-12-15** (package LO-92) — selected from the options below; it stands until the owner
objects.

Context: a key whose remote is deleted, disabled or changed after the write is skipped when a document is served (Q-NPM-112): the tarball
URLs it served go to the internet again. Every document of the virtual repository reads the keys.

| Option | For | Against |
|---|---|---|
| (a) A line at every read | Nothing is held | One line per served document, the same line thousands of times |
| **(b) One warning per process for a virtual repository and a key, forgotten when the key serves again (chosen)** | An operator hears of it once per replica, and again after a second loss | A replica that restarts logs it again; held in memory per process |
| (c) Once in the cluster, through Valkey | One line | A write to the cluster's store from a read path, for a log line |

**Choice:** (b): level `WARN`, the fields `component` `npm-external` (registered, so an override of R-OPS-012 can raise it), `repo` and `remote`, held in a map of the npm format keyed by the virtual
repository's id and the key; the map holds at most the 32 keys of each virtual repository whose remote went away while the process runs.
**Rationale:** the change is the administrator's to notice, not a failure of a request. **Applied in the spec:** R-NPM-034. Code:
`externalSkipped` in `external.go`; test: `TestR_NPM_034_AKeyWhoseRemoteWentAwayIsLoggedOnce` (unit).

### Q-NPM-116 · A search links a package at its page of the web interface

Status: **Decided by the development agent on 2026-12-15** (package LO-140) — it stands until the owner objects.

Context: `links.npm` was `<response base URL>/projects/<project>/packages/npm/<name>`: without `/ui/`, which the router answers `404`,
and on a further endpoint the host of an endpoint that serves no web interface.

| Option | For | Against |
|---|---|---|
| (a) The link builder's page, `LinkBuilder.Page("projects/<project>/packages/npm/<name>")` (chosen) | The page opens; the origin is the one rule of [endpoints.md](../endpoints.md) Q-EP-111 | A client on a further endpoint's network may not reach `server.base_url`: the endpoint's `ui_base_url` names another address or none ([endpoints.md](../endpoints.md) Q-EP-112) |
| (b) No `links` member | Names nothing a client cannot open | npm prints the link, and pnpm reads the member |

**Amended 2026-12-30:** on an endpoint with `exposure: rules` the project is the addressed repository's for every hit, as in the links of
NuGet, Hex, Cargo and RubyGems: the project of the member that supplied a hit tells which member that was. A link left out for such hits
alone would tell the same. The page opens where the addressed repository's project holds the package.

**Choice:** (a). **Applied in the spec:** R-NPM-037. Code: `packageRoute` of [search.go](../../../internal/formats/npm/search.go).

### Q-NPM-128 · A remote's screen renews the package document its versions are described from

Status: **Decided by the development agent on 2026-12-16** (package LO-63), building the owner's "(b) Ansicht lädt nach" of 2026-12-15
for every remote format whose screens show an upstream's state ([repositories-and-proxy.md](../repositories-and-proxy.md)
[Q-REPO-625](../repositories-and-proxy.md#q-repo-625--a-screens-read-renews-a-remotes-stale-page-of-the-package-in-the-background)) —
it stands until the owner objects. Code: `ViewPages` and `RefreshPage` of [view_refresh.go](../../../internal/formats/npm/view_refresh.go).
Test: the npm row of `TestR_REPO_027_AStalePageAScreenReadsIsRenewedOnceAndAFreshOneNever` (unit, `internal/formathost`).

Context: a remote's version carries the deprecation of its entry in the stored package document (R-NPM-050), and the mark of a version
the upstream no longer lists (R-REPO-079); both change only when that document is filled again, which a client's read after its 7,200 s
does.

| Option | For | Against |
|---|---|---|
| (a) The screens renew the stored package document (variant `full`, the only one a remote stores, R-NPM-024) (chosen) | The fill queues `npm-remote-describe` as a client's fill does; one document per package; a `304` costs no body | A changed document can be megabytes, fetched because a person looks |
| (b) A request of its own for the version's entry (`/<name>/<version>`) | Small | Stores nothing the describe job reads, and says nothing of a version the upstream deleted; a second road beside the fill |

**Choice:** (a). **Rationale:** the full document is what a version's row is written from. A name that is not a valid package name
starts nothing. The deprecation reaches the screen after the fill and its job, so the screen reads once more after `refreshing` ends
([api-and-ui.md](../api-and-ui.md) Q-UI-2206). **Applied in the spec:** R-NPM-050.

### Q-NPM-129 · A version document and the dist-tags read as the package document

Status: **Decided by the development agent** on 2026-12-19 (package STORED-PATH-2) — it stands until the owner objects. Code: `StoredPath`
of [paths.go](../../../internal/formats/npm/paths.go). Tests: npm's kit, check 3 (`storedPlans`,
[repositories-and-proxy.md](../repositories-and-proxy.md) Q-REPO-690); `TestR_REPO_019_EachFormatsExampleIsExplainedAsItsRequestIsDecided`.

Context: through a virtual repository `-/package/lodash/dist-tags` and `lodash/1.2.0` are answered from the package document `lodash`,
which the handler plans and a remote stores; the explanation read the dist-tags path as no package, so a claim or a pin rule of `lodash`
narrowed nothing there.

| Client's path | Stored path the explanation reads |
|---|---|
| `lodash`, `@acme/ui/-/ui-1.2.0.tgz`, `-/npm/v1/keys`, `-/npm/v1/attestations/lodash@1.0.0` | the path itself |
| `lodash/1.2.0`, `lodash/latest`, `-/package/lodash/dist-tags` | `lodash` |
| the root, `-/ping`, `-/whoami`, `-/v1/search`, the audit, the endpoints Quader does not serve (R-NPM-043), `-/external/<remote>/…` ([Q-NPM-130](#q-npm-130--an-external-dependencys-file-names-nothing-a-member-stores)) | none: `400 not_applicable` |

**Choice:** npm states the mapping as `formats.StoredPather`, the one the kit's check 3 holds to the handler's plan. **Applied in the
spec:** R-NPM-028.

### Q-NPM-130 · An external dependency's file names nothing a member stores

Status: **Decided by the development agent** on 2026-12-19 (package EXPLAIN-FOLLOW) — it stands until the owner objects. Code: `StoredPath`
of [paths.go](../../../internal/formats/npm/paths.go), `Fixture.HandedOn` of
[kit.go](../../../internal/formats/formattest/kit.go). Tests: `TestR_REPO_019_EachFormatsExampleIsExplainedAsItsRequestIsDecided`,
`TestResolutionAPI`, `TestR_REPO_019_KitHoldsADownloadToAStoredPathUnlessHandedOn` (unit), npm's kit (check 3).

Context: Q-NPM-129 read `-/external/<remote>/<path>` as the path itself. Its handler hands the request to the generic remote `<remote>`
of the project (R-NPM-034) and asks no member, so the explanation listed every npm member as a miss of a file the client gets. The
kit's check 3 held every download's example to a stored path, which kept the mapping.

| Option | For | Against |
|---|---|---|
| (a) `StoredPath` refuses it: `400 not_applicable`, "answers it without its members"; the kit lists the route in `Fixture.HandedOn` with its reason (chosen) | The explanation says nothing false; the kit still holds every other download | A field of the kit for one route |
| (b) The path as itself, with an example in the kit (the package's brief) | No kit change | A line of misses for a file the client gets |

**Choice:** (a). **Applied in the spec:** [repositories-and-proxy.md](../repositories-and-proxy.md) R-REPO-019;
[architecture.md](../architecture.md) R-ARCH-010 check 3.

### Q-NPM-131 · A cached version's README is stored, so that a copy of it is a publish of the same tarball

Status: **Decided by the development agent** on 2026-12-19 (package NPM-COPY) — it stands until the owner objects. Code: `describedRow`
of [describe.go](../../../internal/formatdata/npm/describe.go), `OnItemsCopied` of [copy.go](../../../internal/formats/npm/copy.go).
Tests: `TestR_NPM_051_ACachedVersionStoresItsREADMEAsAPublishDoes` (unit),
`TestR_NPM_050_ACachedVersionIsDescribedByItsEntryInTheStoredDocument` (integration, area `npm`).

Context: a copy writes the target's row from the source's (Q-NPM-97) and reads no byte (storage.md R-STOR-019). A cached version's row
held the README's file name and no text (Q-NPM-91), and the screens read the text from the tarball for a remote's version only, so a
version copied out of a remote into a local repository had no README on its page and none in its package document, where a publish of
the same tarball has both [V, measured on the integration stack: `hasReadme: false`, `/readme` 404, `readme` empty]. A version without its
row was refused with "try again in a moment", which a description that failed does not make true by itself.

| Option | For | Against |
|---|---|---|
| (a) The description job stores the README's text, as a publish does; the copy repeats the row; a version without its row is refused, saying the remote reads the tarball first (chosen) | One rule for every row; the job reads the tarball once anyway; no screen inflates a tarball per request (the cost Q-NPM-91 accepted) | Up to 64 KiB more per cached version in PostgreSQL |
| (b) The copier reads the README, and for a version without its row the whole tarball, in the copy's transaction | A version without its row is copied | A blob read inside the transaction of a copy of many versions, which Q-NPM-91 ruled out for the fill |
| (c) The target keeps the file name only, and the screens and the package document read the text from the tarball for every class | No more stored text | The package document of a local repository reads a tarball per request; a second way a local version's README exists |

**Choice:** (a). **Applied in the spec:** R-NPM-006 (the data model), R-NPM-008 (the copy),
R-NPM-050, R-NPM-051; Q-NPM-91's README.

### Q-NPM-132 · A copy refused for a version without its row queues its description again

Status: **Decided by the development agent** on 2026-12-19 (package COPY-WORDS) — it stands until the owner objects. Code: `undescribed`
of [copy.go](../../../internal/formats/npm/copy.go), `QueueDescribeAgain` of [describe.go](../../../internal/formatdata/npm/describe.go);
for Debian `undescribed` of [deb/copy.go](../../../internal/formats/deb/copy.go). Tests:
`TestR_NPM_008_ACopyOfAnUndescribedVersionSaysWhatBringsItsRow`, `TestR_NPM_050_ARefusedCopyQueuesTheDescriptionInATransactionOfItsOwn`,
`TestR_DEB_006_ARemotesFilesAreCopiedToTheirCanonicalPoolPaths`, `TestR_DEB_037_ARefusedCopyQueuesTheDescriptionInATransactionOfItsOwn`
(unit).

Context: Q-NPM-131's refusal says "Copy it again in a moment". After a job that failed its 5 attempts only the task `describe` queues it
again, at a worker's start or once a day, so the wait could be a day. The refusal rolls back the copy's unit, the job it would queue
there with it.

```mermaid
flowchart LR
  C["copy of a remote's version"] --> R{"row?"}
  R -- yes --> S["stored in the target"]
  R -- no --> Q["describe job queued, own transaction"] --> X["409: copy it again in a moment"]
  Q --> J["job writes the row"] --> C
```

| Option | For | Against |
|---|---|---|
| (a) The refusal queues the job in a transaction of its own; a waiting job takes it (coalesce) (chosen) | The sentence holds in both cases, a dry run's included; a plain user's second copy works without an administrator | A second connection while the copy's transaction holds one, only for a refused version; a refused copy causes a job |
| (b) Tell the cases apart (a job waits or runs, or none) and name the task `describe` for a failed one | One read, nothing written | A plain user waits up to a day or asks an administrator |
| (c) Queue in the copy's transaction outside the unit, from the unit's rollback hook | One connection, commits with the copy | A dry run rolls it back, so its sentence is false after a failed job; a rollback hook that writes |

**Choice:** (a) The refusal queues the job in a transaction of its own, for npm and for Debian, whose remote describes a cached file the
same way (debian.md R-DEB-037). A local version, and a PyPI or Ansible Galaxy source, whose row is written with the stored file, is
refused "it is not copied", without a promise.
**Applied in the spec:** R-NPM-008, R-NPM-050; debian.md R-DEB-037.

### Q-NPM-133 · A copy refused until the remote has described the version answers a code of its own

Status: **Decided by the development agent** on 2026-12-19 (package COPY-CODE) — it stands until the owner objects. Code:
`CodeNotDescribedYet` of [codes.go](../../../internal/errs/codes.go), `undescribed` of [copy.go](../../../internal/formats/npm/copy.go)
and of [deb/copy.go](../../../internal/formats/deb/copy.go), the schema `CopyCode` of [openapi.yaml](../../../api/openapi.yaml). Tests:
`TestR_NPM_008_ACopyOfAnUndescribedVersionSaysWhatBringsItsRow`, `TestR_DEB_006_ACopyIsRefusedWhatAnUploadOfItsBytesIsRefused`,
`TestR_DEB_006_ARemotesFilesAreCopiedToTheirCanonicalPoolPaths` (unit).

Context: Q-NPM-132's refusal carried `conflict`, so a plain user read the copy dialog's sentence for it, "It conflicts with what the source
or the target holds", and the true one only under **Technical details**. Nothing conflicts: the copy waits for a job the refusal queued.

| Option | For | Against |
|---|---|---|
| (a) `not_described_yet`, kind `Conflict` (409), for both formats (chosen) | The dialog says it plainly and offers the copy again ([api-and-ui.md](../api-and-ui.md) Q-UI-2414); 409 is the API's answer to a state another job changes (`sync_running`, `reindex_running`, `idempotency_in_progress`); it stays a unit refusal, as `copied` of [items/copy.go](../../../internal/items/copy.go) reports only the refusing kinds per unit | A code without a format's prefix |
| (b) The same code, kind `Unavailable` (503 with `Retry-After`) | The status of a pending check (`malware_check_pending`) | A 503 out of `OnItemsCopied` ends the whole copy, every other unit with it; the item's status reaches no caller, whose answer is 200 with per-item codes |
| (c) `npm_not_described` and `deb_not_described` | The prefix of a format's own code | Two codes and two sentences for one case, a third for every format whose remote describes in the background |

**Choice:** (a). A local source's version without its row keeps `conflict`: nothing writes its row later. **Applied in the spec:**
R-NPM-008; debian.md R-DEB-037; [storage.md](../storage.md) R-STOR-019.

### Q-NPM-134 · npm's files follow the platform's journal, and its own events mirror the numbers and the tags

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-NPM) — selected from the options below; it stands until the
owner objects. Supersedes the replay of [Q-NPM-12](#q-npm-12--unpublishes-made-after-a-restored-backups-snapshot) and npm's part of
[Q-STOR-777](../storage.md#q-stor-777--npm-and-debian-journal-a-restore-from-the-trash-and-its-replay-lifts-the-mark-for-the-same-bytes).
**Built:** no `RemovalJournal` in the descriptor ([format.go](../../../internal/formats/npm/format.go)); `replayUnpublish`,
`replayRestored` of [journal_replay.go](../../../internal/formatdata/npm/journal_replay.go); `OnItemsRestored` of
[hooks_remove.go](../../../internal/formats/npm/hooks_remove.go);
[00341_npm_tombstone_source.sql](../../../internal/meta/postgres/migrations/00341_npm_tombstone_source.sql). R-NPM-008, R-NPM-044, R-NPM-047.

Context: npm's replay tombstoned a version and left its files live, moved no file back from the trash can, and passed over a number the
backup did not hold. Measured through `quader admin post-restore` on a copy of the database (sequences whose restored state differs from
the source, whatever the tombstone's `source`; replay margin 1 s / 10 min):

| | Sequences | Before | After |
|---|---|---|---|
| trash can on | 43 | 15 / 16 | 2 / 2 |
| trash can off | 18 | 5 / 5 | 1 / 1 |

| What differed | Before | After |
|---|---|---|
| in the trash can at the backup, restored after it | 404 (8 sequences) | served |
| published, or copied in, and unpublished after the backup | the number is free (3) | taken |
| the provenance bundle deleted after the backup | served again | 404 |
| every version unpublished after the backup, one restored | `latest` on another version | as at the source |
| unpublished, restored and tagged before the backup, inside the margin | the tags are lost | kept |
| published, unpublished and restored after the backup; the target of a move after it | missing: the backup does not hold the file there (2) | the same (H-51) |

| Option | For | Against |
|---|---|---|
| (a) The platform's journal moves the files; npm's two events set and remove the tombstone and apply the tags, also for a number the backup never held (chosen) | Each entry repeats one act of the source; the hooks write and drop the rows as they always do; a withdrawn version leaves the store with the trash can's retention | A made-up entry takes a number for good ([H-4751](../../security/backup-and-restore.md#h-4751--whoever-holds-the-key-ring-can-sign-an-entry-that-a-later-restore-applies)); two entries per unpublish |
| (b) The platform's journal alone | No handler of npm's | A number unpublished after the backup is free where the backup never held it; the platform knows no dist-tag |
| (c) npm's own journal, which moves the files itself | The item store unchanged | A second removal path beside the platform's |
| (d) (a), but a number the backup never held stays free | No number can be forged away | A number the source kept taken is accepted with other bytes: the reuse R-NPM-008 rules out |

**Choice:** (a). `npm.unpublish` is recorded before the file's event in the same transaction, so its replay runs first and the removal hook
finds the tombstone and writes no entry of its own. The serve check stays for an unpublish whose files no entry names. The command
`quader admin npm reinstate`, the event `npm.reinstate`, the source `journal` and the column `journal_entry` are gone: the way back is the
trash can's.

### Q-NPM-135 · npm journals no stored tarball

Status: **Decided by the development agent on 2026-12-22** (package JOURNAL-NPM) — selected from the options below; it stands until the
owner objects.

Context: `StoredJournal` ([Q-ARCH-1523](../architecture.md#q-arch-1523--a-format-may-ask-the-platform-to-journal-each-stored-file)) brings
back a file that was stored again after its deletion. At an npm source that cannot happen: a number once unpublished refuses every publish,
copy and move into the repository, identical bytes included (409, measured), and only a restore from the trash can brings it back, which is
journaled. Measured on the integration stack: a journal object of 357 bytes per tarball; the publish at p50 67 ms without and 66 ms with
it, p90 97 and 91 ms (400 publishes each, alternating in one replica, load 38). Derived: 10,000 versions are 10,000 objects and 3.6 MB, one
`PUT` each, and one `GET` each for a replay whose window holds them.

| Option | For | Against |
|---|---|---|
| (a) Not set (chosen) | No object per publish; no sequence of npm needs it | The rule holds as long as R-NPM-008 lets no number be stored twice |
| (b) `StoredJournal` | Holds also if a number could be stored again | Doubles nothing a client sees; 10,000 objects of an import that no replay ever acts on |

**Choice:** (a). It would be revisited with an operation that frees an unpublished number (Q-NPM-8 (b)).

### Q-NPM-136 · A provenance bundle alone brings no version back

Status: **Decided by the development agent on 2026-12-22** (package TRASH-REST) — selected from the options below; it stands until the
owner objects.

Context: a `.sigstore` file deleted by hand, then its version, then the purge of the tarball alone. The restore of the bundle made the
version live again: the package page listed a version that no client can install (it was the gap H-4736).

| Option | For | Against |
|---|---|---|
| (a) The bundle comes back as a file, its version goes back into the trash can (chosen) | The state a tarball deleted by hand leaves; what is restored with the bundle comes back too; a later restore of the tarball makes the version whole | The file has no use until then |
| (b) The restore refuses the bundle with `409` `npm_version_unpublished` | The person reads why | A restore takes the files of one package and deletion whole or not at all ([Q-STOR-767](../storage.md#q-stor-767--a-restore-and-a-permanent-removal-take-whole-units-of-one-deletion)): a folder deleted with one such bundle in it could never be restored again |

**Choice:** (a). The hook asks for the versions the document holds, under the lock of the package's row: a tarball that left took a tombstone,
so its version is not among them. **Applied in the spec:** R-NPM-008.

### Q-NPM-137 · An unpublish is decided before its body is read, and names a version once

Status: **Decided by the development agent on 2026-12-23** (package SRF-NPM-1) — selected from the options below; it stands until the
owner objects.

Context: the `PUT` of an unpublish read up to 128 MiB before the handler asked for `delete` on the name (SR-014), and a version the
document named twice was kept twice. Permission, the merged revision (Q-NPM-68) and the package's existence need nothing of the body, so
they come first, as for a publish (Q-NPM-56). What stays open is the repeated version.

| Option | For | Against |
|---|---|---|
| (a) 400 `npm_bad_publish` (chosen) | The line the format has: a second `versions` member is refused (Q-NPM-30), and so is an upstream document that lists a version twice (R-NPM-024). npm, pnpm and Yarn serialize a JavaScript object, which holds a key once (from knowledge of the clients, not run) | None known |
| (b) Counted once | Lenient, and removes nothing more: the keys are the versions kept | A broken request that deletes versions passes unnoticed |

**Choice:** (a). **Applied in the spec:** R-NPM-017, Q-NPM-30. Code: `mayUnpublish` and `keptVersions` in
`internal/formats/npm/handlers_unpublish.go`.

### Q-NPM-138 · More than 100 versions gone at once are one audit event

Status: **Decided by the development agent on 2026-12-23** (package SRF-NPM-1) — selected from the options below; it stands until the
owner objects.

Context: a fill wrote one `npm.remote.version_removed` per version the upstream no longer lists. The upstream decides how many those are:
one that alternates a long and a short document would write up to 50,000 rows into the audit trail at every refresh (SR-109).

| Option | For | Against |
|---|---|---|
| (a) Up to 100 one event each; more are one event with their number and the first 100 names (chosen) | The trail says what happened in one line, as the denials of a minute ([ci-federation.md](../ci-federation.md)) and the rejections of Q-VULN-119 do; the ordinary case keeps its event with version and integrity | Whoever needs every name reads the versions' rows, which stay marked `listed = false` until the upstream lists them again |
| (b) One event each, whatever their number | Every name is in the trail | A foreign party decides how many rows a transaction writes, and can drown the trail |

**Choice:** (a), under the same event name, so that a filter on it finds both. The two shapes exclude each other in the event's schema:

| Versions gone in one refresh | Events | Details |
|---|---|---|
| 1 to 100 | one per version | `package`, `version`, `integrity` where announced |
| more | one | `package`, `count`, `versions`: the first 100 in version order, each cut at 256 bytes |

`quader_npm_removed_upstream_versions_total` counts every version in both cases. **Applied in the spec:** R-NPM-026, R-NPM-044. Code:
`removalDetails` in `internal/formatdata/npm/remote.go`.

### Q-NPM-139 · What npm reads of a foreign document is counted

Status: **Decided by the development agent on 2026-12-23** (package SRF-NPM-1) — selected from the options below; it stands until the
owner objects.

Context: three documents were bounded in bytes alone, or counted after they were decoded (SR-014, SR-217, SR-109). An audit body of 17 KB
of gzip took 259 MiB of heap at the default `maxBodySize` (measured, three million empty versions).

| Option | For | Against |
|---|---|---|
| (a) A bound on each count, compared while the document is read (chosen) | The cost of a request follows what is kept of it (R-ARCH-028) | A number that a real document could reach one day is refused, by a constant |
| (b) Smaller byte bounds | Nothing to count | `renovate`'s document is 78.5 MB, and a member of 2 bytes costs many times its text |

**Choice:** (a), with constants far above the largest documents found.

| Document | Bound | Beyond | Largest found |
|---|---|---|---|
| Unpublish: versions the document names | 100,000 | 413 `npm_too_large` | as below |
| Audit body: names; versions over all names; one string | 100,000; 500,000; 64 KiB | 413 `npm_too_large` | an install tree names each package in one to three versions (not measured); a name has at most 214 characters, a version 256 |
| Upstream's package document: versions | 50,000 | 502 `npm_invalid_upstream_document`, bound `upstream_list_entries`, not tried again | on registry.npmjs.org on 2026-12-23: `renovate` 6,226, `wrangler` 4,997, `next` 4,103, `typescript` 3,918, `@firebase/app` 3,785 |

The bound on one string is what keeps a body from being held as a single token. A `versions` member given twice is refused, because each
would have a bound of its own. **Applied in the spec:** R-NPM-017, R-NPM-024, R-NPM-038, Q-NPM-30, Q-NPM-64. Code: `keptVersions`,
`readAuditBody` and `remote.Check` in `internal/formats/npm`; what an audit still holds is
[H-301](../../security/data-and-secret-flow.md#h-301--a-replica-holds-up-to-four-audit-bodies-in-memory).

### Q-NPM-141 · A tarball with one reading is read: a `./` inside a name, an equal copy of a file, the header of git archive

Status: **Decided by the development agent on 2026-12-24** (package SRF-NPMDOT-1) — selected from the options below; it stands until the
owner objects. Built: `splitName`, `file` and `twin` of [tarball.go](../../../internal/formats/npm/tarball/tarball.go),
`GuardedTar.AdmitGlobalHeader` of [tar_headers.go](../../../internal/formats/untrusted/tar_headers.go). Tests: the four of
[real_test.go](../../../internal/formats/npm/tarball/real_test.go) and `TestSplitName` (unit, milliseconds).

Context: Q-NPM-18 refuses what two readers could resolve differently, and is to be revisited when a client publishes an archive it refuses.
Real packages were refused for three forms that have one reading. Among them are the current versions of 19 `@rollup` plugins, `typechain`,
`busboy`, `ssh2` and `streamsearch`: they could not be published, and had no README at a remote.

*A `./` inside an entry's name*

| Option | For | Against |
|---|---|---|
| (a) A `.` after the first component is left out, for a folder also at the end; the first component stays literal; `..`, an empty component and `.` at a file's end stay refused (chosen) | npm's extractor does the same [read]; the shared reader keys an entry by its cleaned name too | Reads almost no real package without the next table's rule |
| (b) Also an empty component and `.` at a file's end | "As the client" in one sentence | The clients read `a.js/.` differently; no real package holds either |
| (c) Also a first component `.` | The widest | The clients read it differently: the case R-NPM-007 gives its reason for |
| (d) Refuse every `./` | Nothing to build | Refuses packages in wide use for a name every client reads one way |

*A second entry of one install path*

| Option | For | Against |
|---|---|---|
| (a) A regular file passes when size and SHA-256 equal the first's, however the two are spelled and wherever they stand; everything else stays refused (chosen; a folder is read since Q-NPM-7690) | Whichever copy an extractor keeps, it is the one Quader read; every real pair is equal but that of `usb` 1.0.1 and 1.0.2 | The pass hashes every file (about a twentieth more time) and keeps 40 bytes for each |
| (b) The last copy counts | No hash | Rests on the order each client writes in; a scanner may read the other copy |
| (c) Only two neighbours, one of them spelled with `./` | The narrowest | Refuses `data-uri-to-buffer` 5.0.0 and `typechain` 8.3.2; equal bytes need no such fence |
| (d) Refuse every second entry | No hash | The same packages stay refused, with another sentence |

*The PAX global header `git archive` writes first*

| Option | For | Against |
|---|---|---|
| (a) Passed over in the one form of [Q-ARCH-1599](../architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it), by the guard that holds the rule (chosen) | A lone comment changes no entry; one rule in one place | None known |
| (b) Refuse every global header | Nothing to build | `busboy`, `ssh2` and six more stay refused in their current versions |
| (c) Pass over every global header | The least code | Its other records change the entries after it in some readers (Q-NPM-18) |

What an npm remote does with a tarball these rules refuse is [Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came).

**Choice:** (a), (a) and (a).

**Rationale:** Q-NPM-18's aim, that the validator reads what the installer installs, is kept: with equal bytes there is no first and last
copy, after the first component a `./` names no other folder, and a comment changes no entry. What has two readings stays refused.

Measured on 2026-12-24 [V], tarballs from npmjs.com:

| Sample | Tarballs | Refused before | Refused now |
|---|---|---|---|
| Popular and random packages, old versions among them | 12,790 | 68 | 30: 22 with zeros after the gzip stream, 3 whose `package.json` is no JSON, 2 above 100:1, one each that is no gzip, has no package folder, or has a first component `.` |
| Latest versions of other packages, up to 1.5 MB | 1,472 | 12 | 0 |
| Latest versions of 1,323 more, 173 of them above 3 MB, the largest 115 MB | 1,323 | not counted; 6 hold a refused form | 0 |

Two real tarballs hold a file twice with different bytes, `usb` 1.0.1 and 1.0.2 (`binding.gyp`, 3,631 and 2,118 bytes): found later
([Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came)), they stay
refused at a publish. None holds a global header of another form. A tarball of 1,001 files, 105 MiB unpacked and 57 MiB as sent, is read in
1.05 to 1.06 s; without the hash in 1.01 s. npm published and installed `@rollup/pluginutils` 5.6.1 (`dist.fileCount` 8, as on
npmjs.com) and `busboy` 1.6.0 on a development instance: into a local repository, through a remote, and after a copy from the remote.

**Applied in the spec:** R-NPM-007 step 3, Q-NPM-18, Q-NPM-91, [Q-ARCH-1599](../architecture.md#q-arch-1599--a-pax-global-header-is-passed-over-only-as-git-archive-writes-it),
[Q-ARCH-1600](../architecture.md#q-arch-1600--an-entry-of-a-tar-has-one-extension-header-of-a-kind).

### Q-NPM-142 · An npm remote stores an upstream's tarball as it came

Status: **Decided by the development agent on 2026-12-24** (package SRF-NPMREMOTELINK-1) — selected from the options below; it stands until
the owner objects. It confirms [Q-NPM-91](#q-npm-91--a-version-a-remote-cached-is-described-by-a-job-from-its-entry-in-the-stored-document-and-one-read-of-its-tarball).
Tests: `TestR_NPM_025_ARemoteStoresATarballWithoutReadingIt` (npm declares no fill hook),
`TestR_NPM_050_AVersionIsDescribedOnceWhateverIsReadable` (the row of a version whose tarball is refused); unit.

```mermaid
flowchart LR
  U[upstream] --> D{"announced digest"}
  D -- differs --> R["502, nothing stored"]
  D -- equal --> S[stored and served as it came]
  S -. "afterwards" .-> J["npm-remote-describe<br/>reads it as a publish does"]
  J -- read --> F["facts and README of the tarball"]
  J -- refused --> E["facts of the upstream's entry, no README"]
```

*What a remote does with a tarball the publish's reader refuses*

| Option | For | Against |
|---|---|---|
| (a) Stored and served as it came, held to the announced digest alone; the job reads it afterwards (chosen) | Every version the registry serves installs through a remote; a large tarball keeps staging and the continuation of a cut fetch; PyPI, Debian, Maven and RubyGems answer the same | A crafted tarball is passed on, and the page of a version does not say that its tarball was not read ([H-5019](#h-5019--an-npm-remote-passes-on-a-tarball-no-archive-rule-was-applied-to)) |
| (b) `502` only for an entry a client would write through a link of the archive | Refuses none of the real tarballs below; the rule of other remotes ([Q-ARCH-1597](../architecture.md#q-arch-1597--an-archive-holds-no-entry-a-client-would-write-through-one-of-its-links)) | The reader stops at the first rule an archive breaks, so the promise holds only where no other rule is broken before; each tarball is read once more before its last bytes leave, and one above `storage.uploads.part_size` is no longer staged |
| (c) `502` for whatever two readers read differently | What is served has the reading the page shows | Stops 19 real versions, 17 of which npm unpacks; a second classification of every rule, kept in step for good |
| (d) `502` for every refusal but an unread `package.json`, as pub | One pass, nothing hides behind the first broken rule | Stops 49, 45 of which npm unpacks |
| (e) `502` for every refusal | One rule for a publish and a fill | Stops 84, 80 of which npm unpacks; each later rule of the reader stops more |
| (f) A second, tolerant walk that looks for an entry through a link alone | (b) without its gap, no real version lost | A twin of the reader for good, with bounds of its own; the costs of (b) |

*Whether the version's page says that its tarball was not read*

| Option | For | Against |
|---|---|---|
| (a) Not decided for npm alone (chosen) | A mark for a file a remote did not read is one for every format, as pub and RubyGems carry it | Until npm carries it, nothing says it |
| (b) A sentence on npm's page | Closes that half of the gap | A second form of the same mark, for about one sampled version in 300 |

*Where this is written*

| Option | For | Against |
|---|---|---|
| (a) A block of its own (chosen) | Found under its own title, with the measurement | One more block |
| (b) A table of Q-NPM-141 | No identifier | Stands under a title about a `./` in a name |

**Choice:** (a), (a) and (a).

**Rationale:** a real, installable version that Quader refuses is a defect, and one such version fails a whole lockfile. Every option that refuses
and keeps its promise takes real versions away; (b) does not keep it. Nothing of Quader's needs the check at the fill: no scan, block or
delivery rule rests on what the reader makes of a remote's tarball. The malware scan walks every entry's bytes whatever its name, a vulnerable
version is blocked by name and number, and the install-script flag, the file count and the README only describe. The author of a tarball
controls every file of the package anyway.

**Opened again when** Quader starts to decide something from the content of a remote's tarball (a rule on install scripts or on files), or when
a client is shown to write outside the package folder from an upstream's tarball. The form is then (d) or (f), not (b), and the real versions
it refuses are counted first.

Measured on 2026-12-24 [V-run], tarballs from npmjs.com read by the publish's reader, with
[Q-ARCH-1601](../architecture.md#q-arch-1601--only-zero-padding-may-follow-the-gzip-stream-of-an-archive). None of the 26,197 holds an entry
below a link. Of the first sample only the versions refused before were read again with the newest reader. The samples favour old and widely
used packages and are no random draw.

| Sample | Tarballs | Refused |
|---|---|---|
| Widely used packages with old versions, a middle group and random names | 12,790 | 8 |
| Latest versions found by keyword, up to 1.5 MB | 1,472 | 0 |
| Latest versions of further packages, 173 above 3 MB | 1,323 | 0 |
| About 900 widely used and long-lived names, versions spread over their history, up to 3 MiB | 6,638 | 24 |
| The oldest versions of 358 widely used and early names, up to 3 MiB | 3,974 | 52 |
| **Together** | **26,197** | **84** |

| Rule | Refused | Versions |
|---|---|---|
| `package.json` is no JSON | 35 | 12 of `seq`, 10 of `optimist`, 4 of `sinon`, 4 of `uglify-js`, `jasmine-node` 1.0.1, `dot` 0.1.0, `formidable` 0.9.9, `restler` 0.2.0, `wrench` 0.1.0 |
| Expands by more than 100:1 | 28, since Q-NPM-3460 4 | 4 of `mongodb`; until then 16 of `jsdom`, 7 of `fast-csv` and `forever` 0.9.0 as well |
| A first component `.` | 7 | `log4js` 0.2.0, 0.2.2 to 0.2.6, 0.3.0 |
| A symbolic link with an absolute target | 4 | `microtime` 0.1.0, 0.1.1, 0.1.3, 0.1.3-1 |
| A backslash or a control character in a name | 3 | `zombie` 2.0.0-alpha1, `racer` 0.0.12, `xmldom` 0.1.0 |
| A file twice, the copies differ | 2 | `usb` 1.0.1, 1.0.2 |
| A folder entry twice | 2, no rule since Q-NPM-7690 | `jasmine-node` 1.0.3, 1.0.4 |
| Not gzip | 2, a plain tar is read since Q-NPM-7690 | `@types/node-fetch` 0.0.1, `@types/react-dom` 0.14.14 |
| No package folder | 1 | a publish test without content |

npm 11.21.3 unpacks 80 of the 84 with their files; the other four are `xmldom` 0.1.0 and the publish test, which land empty, and `jsdom` 0.0.1
and 0.1.10, which their own platform field stops. Through a remote of npmjs.com on a development instance it installed `seq` 0.0.1, `log4js`
0.2.2 and `usb` 1.0.1, and with an empty client cache once more from Quader's cache, no tarball fetched from the upstream. Each version's
details name the authors, the licence and the install script of its entry, and no README.

**Applied in the spec:** R-NPM-025, Q-NPM-91, Q-NPM-141, H-5019, Q-ARCH-1597.

### Q-NPM-180 · A key of an upstream's versions that is no canonical version is not listed

Status: **Decided by the development agent on 2026-12-24** (package SRL-NPMVER-1, SR-108) — selected from the options below; it stands
until the owner objects.

**Built:** `semver.ParseCanonical` of [version.go](../../../internal/formats/npm/semver/version.go), `readVersions` of
[check.go](../../../internal/formats/npm/remote/check.go), `Parse` of [document.go](../../../internal/formats/npm/remote/document.go),
`Entry` and `attestationsAt` of [rewrite.go](../../../internal/formats/npm/remote/rewrite.go).

Context: a version of an upstream's document was only compared with its own entry, and its text went into the addresses of the served
document as it was. The tarball route takes canonical versions only (R-NPM-015), so any other was listed and answered 404.

| Option | For | Against |
|---|---|---|
| (a) Such a version is read past at the fill and in every document, and the addresses escape the version all the same (chosen) | The listing and the tarball route agree; one odd old version costs the package nothing | Who compares with the upstream finds a version missing |
| (b) The document is refused | Shortest | One odd old version blocks a real package |
| (c) Only the addresses escape it | A few lines | Versions no client can fetch stay listed |

**Choice:** (a). It is the rule of the mirror's plan ([Q-NPM-74](#q-npm-74--what-the-plan-announces-for-size-and-which-versions-it-plans))
for a request too. A dist-tag that names such a version passes as the upstream wrote it (R-NPM-027), as one that names no version does.

**Applied in the spec:** R-NPM-024, R-NPM-025, Q-NPM-74.

### Q-NPM-850 · An upstream's package document is read by its members' exact names, each once

Status: **Decided by the development agent on 2026-12-25** (package SRL-JSONMEMBERS-1) — selected from the options below; it stands until
the owner objects.

**Built:** `check`, `readMembers` and `countEntries` of [check.go](../../../internal/formats/npm/remote/check.go), `Parse` of
[document.go](../../../internal/formats/npm/remote/document.go), `Keywords` of
[keywords.go](../../../internal/formats/npm/manifest/keywords.go).

Context: the check took `Name` for `name` and the last of two members, while the served document has every member as it came. An entry
could pass the check of its name and be served with another one, and a second spelling could replace the recorded `integrity` (SR-240).
`time`, `dist-tags`, `maintainers` and `keywords` were bounded in bytes alone and decoded whole.

| Option | For | Against |
|---|---|---|
| (a) Exact names; a member that is read is named once, a top-level one of any name (chosen) | The check, the record and the served document come from one reading | One faulty entry refuses the document, as every check of R-NPM-024 does |
| (b) Refuse a look-alike such as `Name` or `Version` too | Also protects a client that ignores case | An entry holds the author's `package.json`: an odd member there would block a real package, and no known client ignores case |

**Choice:** (a). A member of an entry that Quader does not read may stand twice: Quader writes the served entry anew, with the last one.
Each of the four lists has a bound of its own, 100,000 entries, counted before it is decoded; `time` also names versions that were
unpublished. The top-level members have the same bound.

**Applied in the spec:** R-NPM-024.

### Q-NPM-1830 · Who published a local version is shown only to people of the company

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-2, SR-226) — selected from the options below; it stands
until the owner objects.

**Built:** `Request.Uploaders` of [route.go](../../../internal/formats/route.go), [names.go](../../../internal/formats/npm/names.go),
`OmitPublishers` of [document.go](../../../internal/formats/npm/document/document.go), `hits` of
[search.go](../../../internal/formats/npm/search.go), `LookupVersion` of [lookup.go](../../../internal/formats/npm/lookup.go),
`describeDetail` of [view.go](../../../internal/formats/npm/view.go).

Context: the owner's rule names who uploaded a file to people of the company alone
([Q-SIG-2240](../signatures.md#q-sig-2240--who-is-shown-who-uploaded-a-file)). npm says it in five places: `_npmUser` and `maintainers` of
the package document, the search's `publisher`, `publisher` of a version's metadata and `publishedBy` of `getNpmVersion`. npm 11.21.3
reads `_npmUser` and `maintainers` where they are there, and needs `maintainers` as a list on every search hit [V, its installed source].
pnpm's trust policy reads a missing `_npmUser` as no evidence, which is what a local version's says to it anyway: Quader never sets
`trustedPublisher` or `approver` on one [V, pnpm v11.0.0].

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Leave the members out for everyone else (chosen) | An outside caller's document has no `_npmUser` and no `maintainers`; a hit has no `publisher` and an empty `maintainers`; `publishedBy` is null | Installing, viewing and the trust policy work as before; the pattern of the README (Q-NPM-87) | A second rendition of a full document that outside callers read; `npm owner ls` prints "no admin found" to them |
| (b) A fixed name instead, such as "quader" | The members stay | A client that insisted on them would find them | None does, and the name is a false statement about who published |
| (c) Leave them out for everyone | One document | No second rendition | People of the company lose what the owner's option keeps for them |

**Choice:** (a). The host says it with the request (`Request.Uploaders`): the format cannot tell a caller at a Bastion by the subject alone.
The validator and the rendition key carry the answer. The abbreviated document has neither member and stays one for everybody. What the
publisher wrote into `package.json` itself, `author` and `contributors`, is the package's content and stays.
**Applied in the spec:** R-NPM-009, R-NPM-010, R-NPM-013, R-NPM-014, R-NPM-037, R-NPM-039; [api-and-ui.md](../api-and-ui.md) R-API-058.

### Q-NPM-1831 · A version copied from a remote is treated as any version of the local repository

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-2, SR-226) — selected from the options below; it stands
until the owner objects.

Context: a copy keeps the source's `_npmUser` (Q-NPM-97). Copied out of a remote it is the upstream's public publisher, copied out of a local
repository an account of the installation, and the stored version does not say which.

| Option | What it means | For | Against |
|---|---|---|---|
| (a) Leave it out as for every local version (chosen) | An outside caller reads no publisher of a copied package | No account can slip through; one rule for a repository | An outside caller is not told a name the public registry shows |
| (b) Record at the copy whose name it is | A copied version keeps the upstream's publisher for everybody | Exact | A column, a rule for a copy of a copy, for a name nobody outside needs to install the package |

**Choice:** (a). **Applied in the spec:** R-NPM-010, R-NPM-027.

### Q-NPM-1832 · The merged document notes which of its publishers are the installation's

Status: **Decided by the development agent on 2026-12-25** (package SRL-ORIGIN-2, SR-226) — selected from the options below; it stands
until the owner objects.

**Built:** `LocalNames` of [merge.go](../../../internal/formats/npm/merge/merge.go), `readablePublishers` of
[names.go](../../../internal/formats/npm/names.go).

Context: a virtual repository's merged document is cached once for all callers who read the same members (R-NPM-030). It holds the
publishers of local versions beside those of an upstream, which stay (R-NPM-027).

| Option | What it means | For | Against |
|---|---|---|---|
| (a) The merge writes a private member that names the versions a local member supplied and whether `maintainers` is a local one's; every answer takes it out, and the names with it where the caller is not told them (chosen) | As the README's supplier is noted (Q-NPM-87) | One merge and one cached document; a remote's publishers stay | A private member of the cached bytes that every answer has to remove |
| (b) Make the audience part of the merge's key | | No note | Every merge twice in memory, and the core's cache learns a word of npm's |
| (c) Leave out every publisher of a virtual document | | Shortest | Drops an upstream's trust evidence, which pnpm's policy then refuses as a downgrade |

**Choice:** (a). A merged document without a note that can be read names no publisher to an outside caller.
**Applied in the spec:** R-NPM-030, R-NPM-048.

### Q-NPM-3460 · The allowance beside the ratio of a tarball is 64 MiB

Status: **Decided by the development agent on 2026-12-25** (package SRF-RATIO-2) — selected from the options below; it stands until the
owner objects.

**Built:** `DefaultRatioAllowance` of [limits.go](../../../internal/formats/untrusted/limits.go), read by
[tarball.go](../../../internal/formats/npm/tarball/tarball.go); test `TestResourceLimits` (S-4).

Context: Q-NPM-54 allows a tarball 100 times its compressed bytes and 8 MiB. 28 of 26,197 real tarballs were refused by it
([Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came)), so they could be neither published nor copied out of a
remote.

| Version | As sent | Unpacked | Allowance it needs beside 100:1 |
|---|---|---|---|
| `fast-csv` 0.2.3 | 285 KB | 59 MB | 30.5 MiB |
| `jsdom` 0.1.22 | 1.8 MB | 77 MB | 23.4 MiB |
| `jsdom` 0.2.8 | 870 KB | 34 MB | 9.8 MiB |
| `forever` 0.9.0 | 134 KB | 20 MB | 8.2 MiB |

| Option | For | Against |
|---|---|---|
| (a) 64 MiB (chosen) | 24 of the 28 are read, the largest with twice the room it needs; a publish may unpack 2 GiB anyway, of which this is 3 % | — |
| (b) 32 MiB | 24 of the 28 | 5 % above the largest: a number fitted to one package refuses the next |
| (c) 8 MiB, the ratio against the whole length of the tarball | No new number | 17 of the 28 |
| (d) A higher ratio or a configuration key | Reads `mongodb` too | Q-NPM-54 declined both |

**Choice:** (a). The four versions of `mongodb` stay refused ([H-5085](../architecture.md#h-5085--a-package-that-compresses-by-more-than-1001-as-a-whole-is-refused)):
1.9 MB that unpack to 1.5 GB are what the bound is for. **Applied in the spec:** R-NPM-007 step 3, Q-NPM-54, Q-NPM-142, H-5019.

### Q-NPM-7690 · A folder entry that comes again and a plain tar have one reading and are read

Status: **Decided by the development agent on 2026-12-26** (package SRF-NPMOLD-1) — selected from the options below; it stands until the
owner objects.

**Built:** `openArchive`, `isPlainTar` and `place` of [tarball.go](../../../internal/formats/npm/tarball/tarball.go). Tests: the folder cases of
`TestR_NPM_007_AnArchiveOfOneReadingIsRead` and `TestR_NPM_007_ATwinCountsAgainstEveryBound`, `TestR_NPM_007_APlainTarIsReadAsItsGzipIs`
(unit, milliseconds).

Context: after Q-NPM-3460 the reader refuses 60 of the 26,197 real tarballs of
[Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came), all published from 2010 to 2016. A remote serves each; none can
be published into a local repository or copied there. The measure is Q-NPM-18's: every client that unpacks the file gets the files
Quader read, or it fails.

| Shape | Real versions | Read | Why |
|---|---|---|---|
| A folder entry twice | 2 of `jasmine-node` | **now** | A folder has no content, so there is no copy to keep |
| A tar that is not compressed | `@types/node-fetch` 0.0.1, `@types/react-dom` 0.14.14 | **now** | The same entries as in its gzip |
| `package.json` is no JSON | 35 | no | There is no manifest to read, and a lenient reading would be a second one of the document every statement about a version rests on |
| A first component `.` beside the package folder | 7 of `log4js` | no | Clients do not agree on what they install |
| A symbolic link with an absolute target | 4 of `microtime` | no | Clients do not agree on what they install |
| A backslash or a control character in a name | `racer` 0.0.12, `xmldom` 0.1.0, `zombie` 2.0.0-alpha1 | no | The name is another path on another platform |
| A file twice, the copies differ | `usb` 1.0.1, 1.0.2 | no | Q-NPM-141 |
| Expands by more than 100:1 | 4 of `mongodb` | no | Q-NPM-3460 |
| No package folder | a publish test | no | Nothing to install |

| Option | For | Against |
|---|---|---|
| (a) Read the two shapes with one reading, name the others with their reason (chosen) | No second reading; "why not this one" is answered once | 56 old versions stay out of local repositories |
| (b) Read whatever npm unpacks | Up to 14 more | Quader would list files another client does not install, or miss one it does |
| (c) Keep refusing all | Nothing to build | Two shapes are refused for a reason that does not hold for them |
| (d) A lenient reader of `package.json` | Up to 35 more | A second grammar; Node.js 26 cannot load such a package by name [V] |

**Choice:** (a).

**Rationale:** the reader refuses what has two readings. A repeated folder and a missing compression have one. It reverses Q-NPM-141 for a
folder alone. The two formats never meet: no entry name may hold a control character, so no tar Quader reads starts with gzip's magic.

A repeated folder is an entry against `npm.publish.max_tar_entries` and adds nothing to the names kept. For a plain tar the compressed size is
the unpacked size, so the ratio bounds hold by themselves; every other bound and rule is the one of a compressed file.

Run on a development instance on 2026-12-26 with npm 11.21.3 [V-run], a made-up package of each shape: published, served byte for byte by the
local repository and through a remote of it, copied out of that remote, and installed from the served file.

Read on 2026-12-26 with the default limits, the four real tarballs of the public registry [V-live]: the reader before this decision refused
each, the reader after it takes each, and the name and version of its `package.json` are the published ones. Both of `jasmine-node` name one
folder twice, and six files twice with equal copies (Q-NPM-141); both of `@types` are plain tars with the `ustar` magic. A plain tar without
the magic stays refused.

The importer and the upload from the screens read a plain tar too
([Q-NPM-44605](#q-npm-44605--the-importer-and-the-upload-from-the-screens-tell-a-plain-tar-by-its-first-bytes)).

**Applied in the spec:** R-NPM-007 step 3, Q-NPM-18, Q-NPM-141, Q-NPM-142, H-5019.

### Q-NPM-14280 · A restore repeats npm's dist-tags and deprecations act by act

Status: **Decided by the development agent on 2026-12-27** (package GAP-3) — selected from the options below; it stands until the owner
objects. **Built:** the entries of `SetTag`, `DeleteTag` and `SetDeprecated` in [store.go](../../../internal/formatdata/npm/store.go); their
replay in [journal_replay_tags.go](../../../internal/formatdata/npm/journal_replay_tags.go). Tests: unit
`TestR_NPM_047_ATagAndADeprecationAreRepeatedOnlyOnTheEntrysBytes`, `TestR_NPM_047_AnEntryOfNoTagAndNoMessageIsSkipped`; integration
`TestR_NPM_047_APostRestoreShowsEveryVersionAsTheSourceDid`.

Context: the journal held npm's unpublishes and trash-can restores alone (Q-NPM-12, Q-NPM-134). After a restore a dist-tag moved off a bad
version pointed to it again, a removed tag was back, and a deprecation was gone.

| Option | For | Against |
|---|---|---|
| (a) Each act is journaled with the version's integrity and repeated in the order of the acts (chosen) | The way unpublishes and restores already take, so the acts mix in their true order; an entry is tied to one version's bytes | One journal object per tag change and per deprecated version |
| (b) Each change journals the package's whole tag map; the last entry wins | One entry says the whole state | Names versions the backup does not hold; undoes what the replay of an unpublish between two entries did to the tags |
| (c) Not journaled; an operator repeats the audit events | Nothing to build | A manual step after a disaster, and the bad version is installed again until it is done |

**Choice:** (a). What follows from it:

- **A tag never points to a version the document does not hold,** nor to other bytes than at the source: such an entry is
  `subject unknown`.
- **The `latest` a restore from the trash can gives is not journaled.** The replay of `artifact.restored` runs the same hook, which gives it
  again from the versions that are there; so `npm.dist_tag.set` declares its entry optional (R-OPS-014).
- **Nothing is added.** A repeated act stores no byte and grants nothing; what a wrong entry can do is in
  [backup-and-restore.md](../../security/backup-and-restore.md#what-the-format-handlers-of-the-journal-do-with-an-entry).

**Applied in the spec:** R-NPM-044, R-NPM-047, R-OPS-014, R-HA-054, H-51. NuGet has the same rule for its listing and its deprecations
([Q-NUGET-20170](nuget.md#q-nuget-20170--a-restore-repeats-nugets-listing-and-deprecations-in-their-order)).

### Q-NPM-23700 · The package document a remote serves carries no inline tarball

Status: **Decided by the development agent** on 2026-12-30 (package SRF-NPMATTACH-1), selected from the options below; it stands until the
owner objects.

Context: a registry may answer its database form of a package document, whose `_attachments` holds the tarballs in base64. A remote passes
every member it does not rewrite (R-NPM-027). No upstream is known to put tarballs into the document it answers.

| Option | For | Against |
|---|---|---|
| **(a) The served document leaves the member out, whole (chosen)** | A document is metadata alone; the same form as the local and the virtual document; no client reads the member from a registry's answer | One exception to "every other member" |
| (b) The entries stay without their `data` | A reader sees the tarballs' sizes | A third form of the document, for a figure nobody asks a Quader for |
| (c) The member is cut when the document is received | Nothing downstream sees it | What is stored is the upstream's bytes by their digest, and the mirror's plan reads its sizes there (Q-NPM-74) |

**Choice:** (a). `document.RenderVersion` is 5, so no kept rendition and no validator of another form is answered (R-NPM-013). The stored
document is a cache entry without an item, so the files address does not serve it. **Applied in the spec:** R-NPM-027, Q-NPM-74. Tested by
`TestR_NPM_027_TheServedDocumentCarriesNoInlineTarball` (unit).

### Q-NPM-33570 · npm's pass over a tarball charges what it keeps of the entries itself

Status: **Decided by the development agent on 2026-12-31** (package SRF-OWNREADERS-1) — selected from the options below; it stands until
the owner objects. Built: `Validate` and `charge` of [tarball.go](../../../internal/formats/npm/tarball/tarball.go). Tests (unit):
`TestR_NPM_007_TheWalkChargesWhatItKeepsOfTheEntries`, `TestR_NPM_007_APublishPassesTheGuardsRefusalOn`; kit check 6.

Context: npm reads a tarball with a pass of its own, at a publish and a deploy.
[Q-ARCH-169330](../architecture.md#q-arch-169330--what-an-archive-reader-keeps-of-the-entries-is-charged-while-it-reads) charges what
the shared readers keep.

| Option | For | Against |
|---|---|---|
| **(a) The charge in npm's pass (chosen)** | Every tarball that is read today is read tomorrow | The charge stands in one place more |
| (b) The shared tar reader in its place | One reader | It refuses forms real packages have, which the pass admits (Q-NPM-141, Q-NPM-7690) |

**Choice:** (a), in steps of 64 KiB, each entry before it is kept. What the pass compares by, the paths, the sums and the links, is given
back when it ends. The list of the files is held until the request ends, since the publish compares the manifest with it; a refused tarball
gives it back at once. A job that reads stored tarballs gives it back tarball by tarball ([Q-ARCH-179560](../architecture.md#q-arch-179560--every-process-that-runs-jobs-has-a-memory-guard)).
**Applied in the spec:** R-NPM-007, Q-ARCH-1080, Q-ARCH-169330.

### Q-NPM-44605 · The importer and the upload from the screens tell a plain tar by its first bytes

Status: **Decided by the development agent** on 2026-12-31 (package SRF-NPMPLAINTARUI-1) — selected from the options below; it stands until
the owner objects. R-IMP-004, R-NPM-036, Q-NPM-7690.

Context: a publish takes a package that is a plain tar. The importer reads a package's `package.json` before it publishes, and the upload
from the screens reads it to address the file.

| Option | For | Against |
|---|---|---|
| **(a) Both look at the first bytes: gzip's magic is gzip, anything else is read as a tar (chosen)** | One rule for the server, the importer and the screen; the file goes once, to its own path | None found |
| (b) By the file's name | No byte read | A plain tar of npm is named `.tgz` too |

**Choice:** (a). A file that is neither is refused by the importer ("the file is not a tar archive"); the screen sends it, and the server
refuses it with its reason. The bound of the importer's reading (2 GiB) holds for both. Code: `tarballManifest` of
[npm.go](../../../internal/importer/npm.go), `readTopEntry` of [tar-gz.ts](../../../web/src/app/api/tar-gz.ts), which Helm's and CRAN's
uploads share. Tests: `TestR_IMP_004_APlainTarIsReadAsItsGzipIs`, `R-NPM-036 a package that is a plain tar …` of
[npm-api.spec.ts](../../../web/src/app/api/npm-api.spec.ts).

### Q-NPM-46410 · `package.json` has one spelling at the top of a tarball

Status: **Decided by the development agent on 2026-12-31** (package SRF-TWINNAMES-1) — selected from the options below; it stands until
the owner objects. Built: `spellsManifest` of [tarball.go](../../../internal/formats/npm/tarball/tarball.go) over `SameFile` of
[reserved.go](../../../internal/formats/untrusted/reserved.go). Tests (unit): `TestR_NPM_007_AnArchiveOfTwoReadingsIsRefused`,
`TestR_NPM_007_AnArchiveOfOneReadingIsRead`.

Context: a file system can take two names for one file. The shared archive readers know which
([Q-ARCH-1587](../architecture.md#q-arch-1587--a-document-quader-decides-on-is-read-by-exact-names) and R-ARCH-028); npm reads a tarball with
a pass of its own.

| Option | For | Against |
|---|---|---|
| (a) npm's pass asks the shared readers' comparison for the name `package.json` (chosen) | One definition of "the same file" for every format | — |
| (b) The shared tar reader with its guard of reserved names | The same | It refuses forms real packages have, which npm's pass admits (Q-NPM-141, Q-NPM-33570) |

**Choice:** (a). `package.json5`, `package.json.bak` and a file of a folder below are other files. So is a named stream
(`package.json:Zone.Identifier`), which a tree copied from Windows holds beside a file and which has content of its own; the default stream
(`package.json::$DATA`) is the file itself. **Applied in the spec:** R-NPM-007.

### Q-NPM-59780 · An exact reservation covers the look-alikes of its name

Status: **Decided by the development agent** on 2027-01-01 (package SRF-NAMEFOLD-1) — selected from the options below; it stands until the
owner objects. **Built:** `Fold` of the descriptor in [format.go](../../../internal/formats/npm/format.go) with `NameFold.Exact`. Tests, unit:
`TestR_AUTHZ_018_AClaimUnderAReservationRecordsItsOwners`; integration: `npm`, "a reserved name covers its look-alikes".

Context: a local repository takes one of several names that differ only by case, `-`, `_` and `.` (R-NPM-002). The key that compares them
drops characters.

| Option | For | Against |
|---|---|---|
| **(a) A reservation without `*` and an owner hold for every look-alike; a reservation with `*` covers names as written (chosen)** | Who starts `acme-kit` also decides `acmekit`; a prefix covers what it shows | A team that reserves a prefix reserves a look-alike of it on its own |
| (b) Every reservation by the key | One rule | `ui-*` would cover `uikit-react` and `uint8`, names it does not mean |
| (c) Names as written | Nothing to compare | The first publish of a look-alike takes the reserved name |

**Choice:** (a). Of several exact reservations of one key the one that is the name decides, else the first in byte order; an exact one comes
before a wildcard. **Applied in the spec:** R-NPM-002, [authorization.md](../authorization.md) R-AUTHZ-018.

## What this does not cover

### H-31 · Trusted publishing widens the set of credentials that can publish

The npm exchange routes (R-NPM-022) let every GitLab job whose identity mapping grants `deploy` on
a package publish it without a stored token. The token is package-bound and short-lived, but the
decision rests entirely on the identity mappings of [ci-federation.md](../ci-federation.md); a
mapping that matches too many projects or unprotected refs lets those jobs publish. Quader does
not add a second check (such as protected-ref-only publishing) on top of the mapping. Live since
2026-12-14, on by default (`npm.trusted_publishing.enabled`)
([security/npm.md](../../security/npm.md#trusted-publishing)).

### H-32 · Locally published npm packages carry no registry signature

Component: the npm format's signatures ([signatures.md](../signatures.md) R-SIG-028). Subject: consumers of locally published
packages who run `npm audit signatures`. Live in an installation without a signing identity: R-SIG-028 is built, so upstream signatures and
provenance verify through every class (the keys and the attestations endpoints, `dist.attestations.url` onto the serving repository), and a
local package carries no registry signature (Q-SIG-10): a client reads it as unsigned, and through a virtual repository with a
remote member as missing a signature ([signatures.md](../signatures.md#r-sig-050--npm-registry-signatures-of-local-packages-and-the-keys-endpoint)
R-SIG-050). pnpm's trust policy works on the passed-through fields. Stage 2 (R-SIG-050, built) closes it for an installation with a signing
identity; there a version reads as missing only in the moments before it is signed
(R-SIG-050).

### H-33 · Takedown delay and earlier downloads

With `serveRemovedVersions` (the default, the owner's [Q-REPO-494](../repositories-and-proxy.md#q-repo-494--every-remote-keeps-serving-what-the-upstream-deleted)),
when an upstream removes a malicious version, Quader keeps serving what it cached of it (R-NPM-026): the removal is
recorded (`npm.remote.version_removed`), and stops nothing. Malware scanning ([malware-scanning.md](../malware-scanning.md))
refuses a version whose files the scanner recognises, the vulnerability block one with a blocking advisory, and the delivery rules
one an administrator refuses, whatever the upstream does; a malicious version none of them knows stays served, and every client
that installed it earlier keeps its copy. With `false`, Quader stops serving it only after the remote's metadata period and the
document refresh, which the next document or tarball request after the period triggers (R-NPM-025); until then the version stays
reachable, and while the upstream is unreachable the stored marks keep deciding.

### H-34 · Audit forwarding discloses the dependency set

Component: audit forwarding (R-NPM-038). Subject: the dependency set of every project that runs
`npm audit`, `pnpm audit` or `yarn npm audit` against a repository whose remote forwards (the
default until M4b). Live since R-NPM-038 was built (M2), and from M4b only for repositories in mode
`forward`, which is then opt-in while scanning is on: the default mode `local` sends nothing out
([vulnerability-scanning.md](../vulnerability-scanning.md) R-VULN-017, Q-VULN-9). Quader forwards only names its remote has already fetched
from the upstream and that no local repository, claim or pin rule marks internal, so no internal
name the upstream has not seen leaves the installation. What still leaves it: the combination of
public names and versions per project, which tells the provider (by default the upstream registry)
what a project is built from, and, with a `providerURL` other than the upstream, the same names to a
second party. An internal name that once reached the upstream (an earlier confusion attempt that
found a public package of the same name) counts as fetched and is forwarded unless a claim covers
it. What makes it real: projects whose dependency combination is itself confidential.

### H-51 · A restore loses the npm versions newer than the backup and the acts its journal does not hold

Component: the restore of a backup ([backup-and-restore.md](../backup-and-restore.md) R-BAK-021)
together with the journal replay ([ha-and-helm.md](../ha-and-helm.md) R-HA-054) and the
revalidation of remote documents (R-NPM-025). Subject: the consumers of npm local and remote
repositories after a restore. Live whenever a backup is restored (INV-19). The replay
repeats unpublishes, trash-can restores, dist-tag changes and deprecations (R-NPM-047, Q-NPM-134, Q-NPM-14280).
What a restore still loses or leaves behind:

- a version published after the snapshot, or moved into a repository after it, is lost there, and its number can be
  published again with other bytes unless the source had unpublished it; clients that pinned the lost
  version detect that as `EINTEGRITY`. A dist-tag that named the lost version, by its publish or set on it later, stays where the
  backup or the last repeated act has it;
- an unpublish, a dist-tag change or a deprecation that had not been shipped to the journal when the old database stopped (normally
  less than `backup.revocation_journal.ship_interval`), that was made while the journal was
  disabled, or that a restore with `--skip-revocation-journal` did not replay (R-BAK-024), is
  undone;
- a withdrawn version's bytes stay in the blob store until the trash can's retention has passed or an administrator removes
  them there, so a version unpublished because it leaked a secret is unreachable for clients but still readable to
  object-store principals ([storage.md](../storage.md) H-11) until then;
- with `serveRemovedVersions` false, a version an upstream withdrew after the snapshot is served from the cache again while that
  upstream cannot be reached after the restore, because the restored marks decide until the package document is revalidated
  (R-NPM-025, Q-NPM-13).

What makes it real: a pipeline that builds a lost version again with other bytes; a restore without the journal, or one whose newest
entries were not shipped; or a restore while the upstream is unreachable. Mitigation: publish the lost versions again; after a restore
without the journal, repeat the `npm.unpublish`, `npm.dist_tag.set`, `npm.dist_tag.delete` and `npm.deprecate` events of the
audit log stream between the snapshot and the restore.

### H-3531 · A search whose hits are decided name by name reads at most 50,000 matches

Component: the search (R-NPM-037, Q-NPM-100). Subject: a search through a virtual repository or a remote, by a caller whose read is
decided per name, on an endpoint with exposure rules, or of a repository with patterns. Such a request reads the matches of its members
up to 50,000 and answers 400 "The search matches too many packages to decide which you may see. Narrow the search." beyond, also when
the caller would see few of them. Live; reached by a text of one or two letters, or of qualifiers only, over a large remote cache.

### H-3604 · A rewritten dependency names the remote to every reader of the virtual repository

Component: the external dependency rewrite (R-NPM-034). Subject: a caller who may read the virtual repository and not the remote. Live
while the list is set: the rewritten URL carries the remote's key, which R-AUTHZ-016 otherwise hides from a caller without `read` on it,
and the route's refusal is the remote's (a problem body) where a key the list does not name gets npm's 404. The key, not the remote's files
or upstream URL, is what is shown, and only of a remote an administrator listed for that purpose.

### H-3892 · A git or tarball URL dependency is fetched from where it points

Component: the documents of every class (R-NPM-034, [Q-NPM-7](#q-npm-7--git-dependencies-in-the-external-dependency-rewrite)). Subject:
a version whose `dependencies`, `optionalDependencies` or `peerDependencies` name a git spec (`git+https://…`, `git+ssh://…`,
`github:user/repo`) or a tarball URL. Live for every such version, published or cached. Quader serves the spec as the publish or the upstream
gave it; only a virtual repository rewrites a tarball URL, and only one below the upstream of a generic remote its
`npm.externalDependencies` lists (`externalRemotes` and `externalURL` of [external.go](../../../internal/formats/npm/external.go); the
list is empty by default). Everything else the client fetches from its own host, past Quader's permissions, gates and audit. The address
is the author's content (the owner, 2026-12-15: "(a) Inhalt gehört dem Autor"). For a tarball URL an administrator lists a generic remote
of its host; a git dependency has no such way.

### H-5019 · An npm remote passes on a tarball no archive rule was applied to

Component: the fill of an npm remote (R-NPM-025) and the job `npm-remote-describe` (R-NPM-050). Subject: whoever installs through the remote.
Live, by choice ([Q-NPM-142](#q-npm-142--an-npm-remote-stores-an-upstreams-tarball-as-it-came)): a tarball is held to its announced digest alone.

- **A real old version whose tarball the reader refuses** (56 of 26,197 sampled, listed with the reason in Q-NPM-7690) is served, and described from its entry in the upstream's
  document, without a README. Its page does not say that Quader did not read the tarball, or for which rule.
- **A crafted tarball**, from whoever may publish to the upstream or from the upstream itself, is served as well, also one with an entry a
  client would write through a link of the archive, or with a file held twice differently. What makes it real: a client that keeps a
  tarball's links, or takes another copy than a reviewer read.

What it does not reach: the malware scan reads every entry's bytes whatever its name, a block of a vulnerable version goes by name and number,
and no rule of Quader's rests on the content of a remote's tarball. Nor does it reach a local repository: the job marks the tarball with
`npm.unread`, and a copy of its version is refused ([Q-STOR-2210](../storage.md#q-stor-2210--a-remote-marks-a-file-an-upload-would-refuse-and-no-copy-takes-it)).
A copy asked before the job read the tarball waits for it (`not_described_yet`).
